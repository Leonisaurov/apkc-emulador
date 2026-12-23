// Package javase inspects a deliberately bounded Java 8 entrypoint profile.
package javase

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// MaxJarBytes is the maximum compressed JAR size accepted by this preview.
const MaxJarBytes = 16 << 20

const (
	maxArchive  = MaxJarBytes
	maxEntries  = 512
	maxManifest = 32 << 10
	maxClass    = 1 << 20
)

type Plan struct {
	MainClass string `json:"mainClass"`
	Major     uint16 `json:"major"`
	CodeBytes int    `json:"codeBytes"`
}

// InspectJar checks the manifest and selected class only. It does not verify
// JVM bytecode, resolve dependencies, initialize classes, or execute anything.
func InspectJar(r io.ReaderAt, size int64) (Plan, error) {
	plan, _, err := loadJar(r, size)
	return plan, err
}

func loadJar(r io.ReaderAt, size int64) (Plan, *mainCode, error) {
	if r == nil || size <= 0 || size > maxArchive {
		return Plan{}, nil, errors.New("JAR size outside profile")
	}
	z, err := zip.NewReader(r, size)
	if err != nil {
		return Plan{}, nil, err
	}
	if len(z.File) > maxEntries {
		return Plan{}, nil, errors.New("too many JAR entries")
	}
	entries := make(map[string]*zip.File, len(z.File))
	aliases := make(map[string]bool, len(z.File))
	var total uint64
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		folded := strings.ToLower(name)
		if len(name) > 512 || name == "" || name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) || path.Clean(name) != name || strings.ContainsAny(name, "\\:\x00\r\n") || aliases[folded] || (!f.Mode().IsRegular() && !f.Mode().IsDir()) || f.Mode().IsDir() != strings.HasSuffix(f.Name, "/") {
			return Plan{}, nil, fmt.Errorf("unsafe or ambiguous JAR path %q", f.Name)
		}
		if folded == "module-info.class" || folded == "meta-inf/versions" || strings.HasPrefix(folded, "meta-inf/versions/") {
			return Plan{}, nil, errors.New("module or multi-release JAR outside profile")
		}
		if f.UncompressedSize64 > maxArchive-total {
			return Plan{}, nil, errors.New("JAR expansion outside profile")
		}
		total += f.UncompressedSize64
		entries[f.Name] = f
		aliases[folded] = true
	}
	manifest, err := readEntry(entries["META-INF/MANIFEST.MF"], maxManifest)
	if err != nil {
		return Plan{}, nil, fmt.Errorf("manifest: %w", err)
	}
	main, err := entrypoint(manifest)
	if err != nil {
		return Plan{}, nil, err
	}
	internal := strings.ReplaceAll(main, ".", "/")
	data, err := readEntry(entries[internal+".class"], maxClass)
	if err != nil {
		return Plan{}, nil, fmt.Errorf("entry class: %w", err)
	}
	code, err := parseMain(data, internal)
	if err != nil {
		return Plan{}, nil, err
	}
	return Plan{MainClass: main, Major: 52, CodeBytes: len(code.instructions)}, code, nil
}

func readEntry(f *zip.File, max int64) ([]byte, error) {
	if f == nil || f.UncompressedSize64 > uint64(max) {
		return nil, errors.New("entry missing or exceeds limit")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max || uint64(len(b)) != f.UncompressedSize64 {
		return nil, errors.New("entry size mismatch")
	}
	return b, nil
}

func entrypoint(data []byte) (string, error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if bytes.ContainsAny(data, "\r\x00") {
		return "", errors.New("malformed manifest")
	}
	attrs := map[string]string{}
	current := ""
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			break
		}
		if strings.HasPrefix(line, " ") {
			if current == "" {
				return "", errors.New("orphan manifest continuation")
			}
			attrs[current] += line[1:]
			continue
		}
		key, value, ok := strings.Cut(line, ": ")
		key = strings.ToLower(key)
		_, dup := attrs[key]
		if !ok || key == "" || dup {
			return "", errors.New("malformed or duplicate manifest attribute")
		}
		attrs[key] = value
		current = key
	}
	if _, ok := attrs["class-path"]; ok {
		return "", errors.New("external manifest Class-Path outside profile")
	}
	if _, ok := attrs["multi-release"]; ok {
		return "", errors.New("multi-release manifest outside profile")
	}
	main := attrs["main-class"]
	if len(main) > 512 {
		return "", errors.New("Main-Class exceeds limit")
	}
	for _, part := range strings.Split(main, ".") {
		if part == "" {
			return "", errors.New("missing or invalid Main-Class")
		}
		for i, ch := range part {
			if !(ch == '_' || ch == '$' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || i > 0 && ch >= '0' && ch <= '9') {
				return "", errors.New("Main-Class outside ASCII identifier profile")
			}
		}
	}
	return main, nil
}

type cursor struct {
	b   []byte
	bad bool
}

func (p *cursor) take(n int) []byte {
	if n < 0 || n > len(p.b) {
		p.bad = true
		return nil
	}
	out := p.b[:n]
	p.b = p.b[n:]
	return out
}
func (p *cursor) u1() byte {
	b := p.take(1)
	if b == nil {
		return 0
	}
	return b[0]
}
func (p *cursor) u2() uint16 {
	b := p.take(2)
	if b == nil {
		return 0
	}
	return binary.BigEndian.Uint16(b)
}
func (p *cursor) u4() uint32 {
	b := p.take(4)
	if b == nil {
		return 0
	}
	return binary.BigEndian.Uint32(b)
}
func (p *cursor) attr() []byte {
	n := p.u4()
	if uint64(n) > uint64(len(p.b)) {
		p.bad = true
		return nil
	}
	return p.take(int(n))
}

type constant struct {
	tag    byte
	text   string
	index  uint16
	second uint16
	word   uint32
}

type mainCode struct {
	instructions       []byte
	pool               []constant
	stack, locals      uint16
	handlers           uint16
	hasClassInit       bool
	access             uint16
	super              string
	interfaces, fields uint16
	owner              string
	callbacks          map[string]*mainCode
	bootstraps         [][]uint16
	entry              *mainCode
}

func classMain(data []byte, expected string) (int, error) {
	m, err := parseMain(data, expected)
	if err != nil {
		return 0, err
	}
	return len(m.instructions), nil
}

func parseMain(data []byte, expected string) (*mainCode, error) {
	p := cursor{b: data}
	fail := errors.New("malformed or unsupported Java 8 entry class")
	if p.u4() != 0xcafebabe || p.u2() != 0 || p.u2() != 52 {
		return nil, errors.New("expected a Java 8 class, version 52.0")
	}
	count := int(p.u2())
	if count < 2 || count > 8192 {
		return nil, fail
	}
	cp := make([]constant, count)
	for i := 1; i < count; i++ {
		tag := p.u1()
		cp[i].tag = tag
		switch tag {
		case 1:
			cp[i].text = string(p.take(int(p.u2())))
		case 3, 4:
			cp[i].word = p.u4()
		case 9, 10, 11, 12, 18:
			cp[i].index = p.u2()
			cp[i].second = p.u2()
		case 5, 6:
			p.take(8)
			i++
			if i >= count {
				return nil, fail
			}
		case 7, 8, 16:
			cp[i].index = p.u2()
		case 15:
			cp[i].word = uint32(p.u1())
			cp[i].index = p.u2()
		default:
			return nil, fail
		}
		if p.bad {
			return nil, fail
		}
	}
	utf := func(i uint16) string {
		if int(i) >= len(cp) || cp[i].tag != 1 {
			return ""
		}
		return cp[i].text
	}
	flags := p.u2()
	this := p.u2()
	super := p.u2()
	if int(this) >= len(cp) || cp[this].tag != 7 || utf(cp[this].index) != expected {
		return nil, errors.New("manifest/class internal name mismatch")
	}
	if flags&0x0200 != 0 {
		return nil, errors.New("interface launch outside profile")
	}
	if int(super) >= len(cp) || super != 0 && cp[super].tag != 7 {
		return nil, fail
	}
	meta := &mainCode{pool: cp, super: utf(cp[super].index), interfaces: p.u2(), owner: expected, callbacks: make(map[string]*mainCode)}
	p.take(2 * int(meta.interfaces))
	discardAttrs := func(p *cursor) {
		n := p.u2()
		for i := uint16(0); i < n && !p.bad; i++ {
			if utf(p.u2()) == "" {
				p.bad = true
			}
			p.attr()
		}
	}
	fields := p.u2()
	meta.fields = fields
	for i := uint16(0); i < fields && !p.bad; i++ {
		p.take(6)
		discardAttrs(&p)
	}
	methods := p.u2()
	mainSeen := false
	codeBytes := 0
	for i := uint16(0); i < methods && !p.bad; i++ {
		access := p.u2()
		name, desc := utf(p.u2()), utf(p.u2())
		if name == "" || desc == "" {
			return nil, fail
		}
		if name == "<clinit>" {
			meta.hasClassInit = true
		}
		main := name == "main" && desc == "([Ljava/lang/String;)V"
		if main {
			if mainSeen || access&0x0009 != 0x0009 || access&0x0500 != 0 {
				return nil, errors.New("expected unique concrete public static void main(String[])")
			}
			mainSeen = true
			meta.access = access
		}
		target := meta
		callback := (desc == actionDescriptor || desc == changeDescriptor || desc == listDescriptor || desc == runnableDescriptor) && access&0x0008 != 0 && access&^0x100f == 0 && name != "<init>" && name != "<clinit>"
		if callback {
			key := name + desc
			if _, exists := meta.callbacks[key]; exists {
				return nil, fail
			}
			target = &mainCode{pool: cp, owner: expected, entry: meta}
			meta.callbacks[key] = target
		}
		attrs := p.u2()
		for j := uint16(0); j < attrs && !p.bad; j++ {
			attr := utf(p.u2())
			if attr == "" {
				return nil, fail
			}
			body := p.attr()
			if (main || callback) && attr == "Code" {
				if target.instructions != nil {
					return nil, fail
				}
				q := cursor{b: body}
				target.stack = q.u2()
				target.locals = q.u2()
				if desc != runnableDescriptor && target.locals < 1 {
					return nil, fail
				}
				code := q.u4()
				if code < 1 || code > 65535 {
					return nil, fail
				}
				target.instructions = q.take(int(code))
				target.handlers = q.u2()
				q.take(8 * int(target.handlers))
				discardAttrs(&q)
				if q.bad || len(q.b) > 0 {
					return nil, fail
				}
				if main {
					codeBytes = int(code)
				}
			}
		}
	}
	attrs := p.u2()
	for i := uint16(0); i < attrs && !p.bad; i++ {
		attr := utf(p.u2())
		if attr == "" {
			return nil, fail
		}
		body := p.attr()
		if attr == "BootstrapMethods" {
			if meta.bootstraps != nil {
				return nil, fail
			}
			q := cursor{b: body}
			count := int(q.u2())
			if count > 8192 || count > len(q.b)/4 {
				return nil, fail
			}
			meta.bootstraps = make([][]uint16, count)
			for row := range meta.bootstraps {
				ref := q.u2()
				n := int(q.u2())
				if n > len(q.b)/2 {
					return nil, fail
				}
				args := make([]uint16, n+1)
				args[0] = ref
				for j := 1; j < len(args); j++ {
					args[j] = q.u2()
				}
				meta.bootstraps[row] = args
			}
			if q.bad || len(q.b) != 0 {
				return nil, fail
			}
		}
	}
	if p.bad || len(p.b) != 0 {
		return nil, fail
	}
	if codeBytes == 0 {
		return nil, errors.New("concrete public static void main(String[]) with Code not found")
	}
	return meta, nil
}
