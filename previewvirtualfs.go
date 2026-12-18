package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/ajinasokan/apkc/nativearm64"
)

const (
	maxVirtualGuestPathBytes     = 4096
	maxVirtualSymlinkTargetBytes = 4096
	maxVirtualGuestGlobMatches   = 128
	maxVirtualGuestGlobBytes     = 64 << 10
	maxVirtualProcessDirEntries  = 4096
	maxVirtualProcessDirBytes    = 1 << 20
	maxVirtualAlternativeGroups  = 128
	maxVirtualAlternativeBytes   = 64 << 10
	maxVirtualAlternativeRecord  = 16 << 10
	maxVirtualCopiedFileBytes    = 32 << 20
)

// filesystemVirtualDalvik exposes only the active guest ROM to Go-native APIs. It never falls back
// to the host filesystem, so a shell opened by an app cannot read the developer machine.
type filesystemVirtualDalvik struct {
	maquina *maquinaDalvik
}

// Glob enumerates only direct children in the active guest ROM. Patterns are limited to one
// directory component so this cannot walk the host filesystem or traverse a guest tree recursively.
func (f filesystemVirtualDalvik) Glob(pattern string) ([]string, error) {
	if f.maquina == nil {
		return nil, fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	if pattern == "" || len(pattern) > maxVirtualGuestPathBytes || strings.IndexByte(pattern, 0) >= 0 || !path.IsAbs(pattern) {
		return nil, fmt.Errorf("glob guest path: %w", fs.ErrInvalid)
	}
	pattern = path.Clean(pattern)
	parentPath, basenamePattern := path.Dir(pattern), path.Base(pattern)
	if basenamePattern == "." || basenamePattern == "/" || strings.ContainsAny(parentPath, "*?[") {
		return nil, fmt.Errorf("glob guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	if !maquina.esRutaPrivadaPropia(parentPath) {
		return nil, fmt.Errorf("glob guest path %q: %w", pattern, fs.ErrPermission)
	}
	parentCanonico, parent, err := maquina.nodoRom(parentPath, true)
	if err != nil {
		return nil, fmt.Errorf("resolve guest glob parent %q: %w", parentPath, err)
	}
	if !maquina.esRutaPrivadaPropia(parentCanonico) {
		return nil, fmt.Errorf("glob guest path %q: %w", pattern, fs.ErrPermission)
	}
	isDirectory := maquina.existeDirectorioPrivado(parentCanonico)
	if parent != nil {
		isDirectory = parent.directorio
	}
	if !isDirectory {
		if parent == nil {
			return nil, fmt.Errorf("resolve guest glob parent %q: %w", parentPath, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("resolve guest glob parent %q: %w", parentPath, syscall.ENOTDIR)
	}
	rom := maquina.romActiva()
	if rom == nil {
		return nil, fmt.Errorf("glob guest path: %w", fs.ErrNotExist)
	}
	node := rom.arbol[rom.canonica(parentCanonico)]
	if node == nil {
		return nil, nil
	}
	matches := make([]string, 0, min(len(node.hijos), maxVirtualGuestGlobMatches))
	bytesUsed := 0
	for _, child := range node.hijos {
		if !maquina.esRutaPrivadaPropia(child) || path.Dir(child) != parentCanonico {
			continue
		}
		matched, matchErr := path.Match(basenamePattern, path.Base(child))
		if matchErr != nil {
			return nil, fmt.Errorf("glob guest path %q: %w", pattern, fs.ErrInvalid)
		}
		if !matched {
			continue
		}
		if len(matches) >= maxVirtualGuestGlobMatches || len(child) > maxVirtualGuestGlobBytes-bytesUsed {
			return nil, fmt.Errorf("glob guest path exceeds result limit: %w", fs.ErrInvalid)
		}
		matches = append(matches, child)
		bytesUsed += len(child)
	}
	sort.Strings(matches)
	return matches, nil
}

// GetSystemProperty exposes only Android device metadata that the preview itself owns.
func (f filesystemVirtualDalvik) GetSystemProperty(name string) (string, bool) {
	if f.maquina == nil {
		return "", false
	}
	switch name {
	case "ro.build.version.sdk":
		return strconv.Itoa(f.maquina.nivelAPIDelSistema()), true
	default:
		return "", false
	}
}

// ReadPseudoFile returns only explicit guest pseudo-files. The preview does not model SELinux
// process labels and never reads the host's /proc/self/attr/current.
func (f filesystemVirtualDalvik) ReadPseudoFile(ruta string) ([]byte, bool, error) {
	if f.maquina != nil && ruta == "/proc/self/attr/current" {
		return []byte{}, true, nil
	}
	return nil, false, nil
}

func (f filesystemVirtualDalvik) ReadFile(ruta string) ([]byte, error) {
	return f.readFile(ruta, nativearm64.MaxVirtualShellSourceBytes)
}

// ReadProcessFile entrega al proceso ELF archivos de la misma ROM privada con un límite mayor
// que el presupuesto reservado para analizar scripts de shell.
func (f filesystemVirtualDalvik) ReadProcessFile(ruta string) ([]byte, error) {
	return f.readFile(ruta, nativearm64.MaxProcessFileBytes)
}

// WriteProcessFile guarda bytes solo en la ROM privada activa de la app. Sigue el enlace simbólico
// final, como open(2), y rechaza la operación si la ruta resuelta sale del paquete propietario.
func (f filesystemVirtualDalvik) WriteProcessFile(ruta string, data []byte, mode uint32) error {
	if f.maquina == nil {
		return fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 || !path.IsAbs(ruta) {
		return fmt.Errorf("write guest file: %w", fs.ErrInvalid)
	}
	if len(data) > nativearm64.MaxProcessFileBytes {
		return fmt.Errorf("write guest file exceeds %d bytes: %w", nativearm64.MaxProcessFileBytes,
			nativearm64.ErrVirtualShellSourceTooLarge)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	if !maquina.esRutaPrivadaPropia(ruta) {
		return fmt.Errorf("write guest file %q: %w", ruta, fs.ErrPermission)
	}
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("write guest file: %w", fs.ErrNotExist)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return fmt.Errorf("resolve guest file %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return fmt.Errorf("write guest file %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil && maquina.existeDirectorioPrivado(canonica) {
		return fmt.Errorf("write guest file %q: %w", ruta, syscall.EISDIR)
	}
	if nodo != nil && nodo.directorio {
		return fmt.Errorf("write guest file %q: %w", ruta, syscall.EISDIR)
	}
	if nodo == nil {
		parentPath := path.Dir(canonica)
		parentCanonico, parent, parentErr := maquina.nodoRom(parentPath, true)
		if parentErr != nil {
			return fmt.Errorf("resolve guest file parent %q: %w", parentPath, parentErr)
		}
		if !maquina.esRutaPrivadaPropia(parentCanonico) {
			return fmt.Errorf("write guest file %q: %w", ruta, fs.ErrPermission)
		}
		parentIsDir := maquina.existeDirectorioPrivado(parentCanonico)
		if parent != nil {
			parentIsDir = parent.directorio
		}
		if !parentIsDir {
			if parent == nil {
				return fmt.Errorf("write guest file parent %q: %w", parentPath, fs.ErrNotExist)
			}
			return fmt.Errorf("write guest file parent %q: %w", parentPath, syscall.ENOTDIR)
		}
		rom.pone(canonica, false, "")
		nodo = rom.arbol[rom.canonica(canonica)]
		if nodo == nil {
			return fmt.Errorf("create guest file %q: %w", ruta, fs.ErrInvalid)
		}
		nodo.modo = mode & 0o777
	}
	nodo.binario = true
	// Published VFS bytes can be leased by a share offer; always replace
	// backing storage, even on same-size rewrites.
	nodo.bytes = append([]byte(nil), data...)
	nodo.contenido = ""
	rom.modificada = true
	return nil
}

// ChmodProcessFile changes only metadata for a file inside the owning app's private ROM.
func (f filesystemVirtualDalvik) ChmodProcessFile(ruta string, mode uint32) error {
	if f.maquina == nil {
		return fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 || !path.IsAbs(ruta) {
		return fmt.Errorf("chmod guest file: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	if !maquina.esRutaPrivadaPropia(ruta) {
		return fmt.Errorf("chmod guest file %q: %w", ruta, fs.ErrPermission)
	}
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("chmod guest file: %w", fs.ErrNotExist)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return fmt.Errorf("resolve guest file %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return fmt.Errorf("chmod guest file %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil {
		return fmt.Errorf("chmod guest file %q: %w", ruta, fs.ErrNotExist)
	}
	if nodo.directorio {
		return fmt.Errorf("chmod guest file %q: %w", ruta, syscall.EISDIR)
	}
	nodo.modo = mode & 0o7777
	rom.modificada = true
	return nil
}

func (f filesystemVirtualDalvik) readFile(ruta string, maxBytes int) ([]byte, error) {
	if f.maquina == nil {
		return nil, fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	if len(ruta) == 0 || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 {
		return nil, fmt.Errorf("read guest file: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	if !maquina.esRutaPrivadaPropia(ruta) {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrPermission)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrNotExist)
	}
	if nodo.directorio {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrInvalid)
	}
	if nodo.binario {
		if len(nodo.bytes) > maxBytes {
			return nil, fmt.Errorf("read guest file %q: exceeds %d-byte limit: %w", ruta,
				maxBytes, nativearm64.ErrVirtualShellSourceTooLarge)
		}
		return append([]byte(nil), nodo.bytes...), nil
	}
	if len(nodo.contenido) > maxBytes {
		return nil, fmt.Errorf("read guest file %q: exceeds %d-byte limit: %w", ruta,
			maxBytes, nativearm64.ErrVirtualShellSourceTooLarge)
	}
	return []byte(nodo.contenido), nil
}

// Stat follows the final symlink like shell tests and executable dispatch. Callers can inspect only
// paths inside the owning app package, including links whose resolved target remains in the package.
func (f filesystemVirtualDalvik) Stat(ruta string) (nativearm64.VirtualPathInfo, error) {
	if f.maquina == nil {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path: %w", fs.ErrNotExist)
	}
	if len(ruta) == 0 || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	guestUID := uint32(uidInvitadoDeAplicacion(maquina))
	// Android root is modeled as an empty directory so guest scripts may `cd /`. This metadata-only
	// sentinel does not grant reads, globbing, or mutations outside the app-private ROM.
	if ruta == "/" {
		return nativearm64.VirtualPathInfo{IsDir: true, IsExecutable: true, Mode: 0x4000 | 0o555}, nil
	}
	// Coreutils implements `mkdir -p /data/data/<package>/...` by checking each ancestor before
	// creating the app-private descendants. Android owns these two ancestors; expose directory
	// metadata so that walk can continue, while the mutation methods below still reject writes to
	// either path. Without this, a valid Termux setup is rejected at `/data` before it reaches ROM.
	if ruta == "/data" || ruta == "/data/data" {
		return nativearm64.VirtualPathInfo{IsDir: true, IsExecutable: true, Mode: 0x4000 | 0o555}, nil
	}
	if !maquina.esRutaPrivadaPropia(ruta) {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, fs.ErrPermission)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil {
		if maquina.existeDirectorioPrivado(canonica) {
			return nativearm64.VirtualPathInfo{IsDir: true, IsExecutable: true, Mode: 0x4000 | 0o555,
				UID: guestUID, GID: guestUID}, nil
		}
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, fs.ErrNotExist)
	}
	size := len(nodo.contenido)
	mode := uint32(0x8000) | nodo.modo&0o777
	if nodo.binario {
		size = len(nodo.bytes)
	}
	if nodo.directorio {
		size = 0
		mode = 0x4000 | nodo.modo&0o777
	}
	return nativearm64.VirtualPathInfo{
		IsDir: nodo.directorio, IsExecutable: nodo.modo&0100 != 0,
		Size: uint64(size), Mode: mode, UID: guestUID, GID: guestUID,
	}, nil
}

// Lstat reports metadata for the final ROM node without following its symbolic link.
func (f filesystemVirtualDalvik) Lstat(ruta string) (nativearm64.VirtualPathInfo, error) {
	if f.maquina == nil {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest path: %w", fs.ErrNotExist)
	}
	if len(ruta) == 0 || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	guestUID := uint32(uidInvitadoDeAplicacion(maquina))
	if ruta == "/" {
		return nativearm64.VirtualPathInfo{IsDir: true, IsExecutable: true, Mode: 0x4000 | 0o555}, nil
	}
	if !maquina.esRutaPrivadaPropia(ruta) {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest path %q: %w", ruta, fs.ErrPermission)
	}
	parentPath := path.Dir(ruta)
	parentCanonical, parent, err := maquina.nodoRom(parentPath, true)
	if err != nil {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("resolve lstat parent %q: %w", parentPath, err)
	}
	if !maquina.esRutaPrivadaPropia(parentCanonical) {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest path %q: %w", ruta, fs.ErrPermission)
	}
	parentIsDir := maquina.existeDirectorioPrivado(parentCanonical)
	if parent != nil {
		parentIsDir = parent.directorio
	}
	if !parentIsDir {
		if parent == nil {
			return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest parent %q: %w", parentPath, fs.ErrNotExist)
		}
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest parent %q: %w", parentPath, syscall.ENOTDIR)
	}
	canonica := path.Join(parentCanonical, path.Base(ruta))
	if !maquina.esRutaPrivadaPropia(canonica) {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest path %q: %w", ruta, fs.ErrPermission)
	}
	rom := maquina.romActiva()
	if rom == nil {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest path: %w", fs.ErrNotExist)
	}
	nodo := rom.arbol[rom.canonica(canonica)]
	if nodo == nil {
		if maquina.existeDirectorioPrivado(canonica) {
			return nativearm64.VirtualPathInfo{IsDir: true, IsExecutable: true, Mode: 0x4000 | 0o555,
				UID: guestUID, GID: guestUID}, nil
		}
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("lstat guest path %q: %w", ruta, fs.ErrNotExist)
	}
	size := len(nodo.contenido)
	mode := uint32(0x8000) | nodo.modo&0o777
	if nodo.binario {
		size = len(nodo.bytes)
	}
	if nodo.enlace != "" {
		size = len(nodo.enlace)
		mode = 0xa000 | nodo.modo&0o777
	} else if nodo.directorio {
		size = 0
		mode = 0x4000 | nodo.modo&0o777
	}
	return nativearm64.VirtualPathInfo{
		IsDir: nodo.directorio, IsExecutable: nodo.modo&0100 != 0,
		Size: uint64(size), Mode: mode, UID: guestUID, GID: guestUID,
	}, nil
}

// ReadProcessDir exposes only direct ROM children below the active app's private directory.
func (f filesystemVirtualDalvik) ReadProcessDir(ruta string) ([]nativearm64.VirtualProcessDirEntry, error) {
	if f.maquina == nil {
		return nil, fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	if len(ruta) == 0 || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 || !path.IsAbs(ruta) {
		return nil, fmt.Errorf("read guest directory: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	if !maquina.esRutaPrivadaPropia(ruta) {
		return nil, fmt.Errorf("read guest directory %q: %w", ruta, fs.ErrPermission)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return nil, fmt.Errorf("resolve guest directory %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return nil, fmt.Errorf("read guest directory %q: %w", ruta, fs.ErrPermission)
	}
	isDirectory := maquina.existeDirectorioPrivado(canonica)
	if nodo != nil {
		isDirectory = nodo.directorio
	}
	if !isDirectory {
		if nodo == nil {
			return nil, fmt.Errorf("read guest directory %q: %w", ruta, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("read guest directory %q: %w", ruta, syscall.ENOTDIR)
	}
	rom := maquina.romActiva()
	if rom == nil {
		return nil, fmt.Errorf("read guest directory: %w", fs.ErrNotExist)
	}
	nodo = rom.arbol[rom.canonica(canonica)]
	if nodo == nil {
		return nil, nil
	}
	entries := make([]nativearm64.VirtualProcessDirEntry, 0, min(len(nodo.hijos), maxVirtualProcessDirEntries))
	entryBytes := 0
	for _, child := range nodo.hijos {
		if !maquina.esRutaPrivadaPropia(child) || path.Dir(child) != canonica {
			continue
		}
		childNode := rom.arbol[rom.canonica(child)]
		if childNode == nil {
			continue
		}
		name := path.Base(child)
		if name == "" || name == "." || name == ".." || len(name) > 255 || strings.IndexByte(name, 0) >= 0 {
			return nil, fmt.Errorf("read guest directory %q: %w", ruta, fs.ErrInvalid)
		}
		if len(entries) >= maxVirtualProcessDirEntries || len(name)+24 > maxVirtualProcessDirBytes-entryBytes {
			return nil, fmt.Errorf("read guest directory %q exceeds bounded listing: %w", ruta, fs.ErrInvalid)
		}
		entryBytes += len(name) + 24
		mode := uint32(0x8000) | childNode.modo&0o777
		switch {
		case childNode.enlace != "":
			mode = 0xa000 | childNode.modo&0o777
		case childNode.directorio:
			mode = 0x4000 | childNode.modo&0o777
		}
		entries = append(entries, nativearm64.VirtualProcessDirEntry{
			Name: name, Mode: mode,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, nil
}

// ChmodOwnerExecute adds only S_IXUSR to an existing file in the active app's private ROM. chmod
// follows the final symlink, but refuses a link whose resolved target leaves the app package.
func (f filesystemVirtualDalvik) ChmodOwnerExecute(ruta string) error {
	if f.maquina == nil {
		return fmt.Errorf("chmod guest path: %w", fs.ErrNotExist)
	}
	if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 || !path.IsAbs(ruta) {
		return fmt.Errorf("chmod guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	if !maquina.esRutaPrivadaPropia(ruta) {
		return fmt.Errorf("chmod guest path %q: %w", ruta, fs.ErrPermission)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return fmt.Errorf("resolve chmod guest path %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return fmt.Errorf("chmod guest path %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil {
		return fmt.Errorf("chmod guest path %q: %w", ruta, fs.ErrNotExist)
	}
	if nodo.directorio {
		return fmt.Errorf("chmod guest path %q: %w", ruta, syscall.EISDIR)
	}
	nodo.modo |= 0100
	if rom := maquina.romActiva(); rom != nil {
		rom.modificada = true
	}
	return nil
}

// Symlink creates a link only in the owning app's active virtual ROM. The parent must already
// exist, the final component is checked without following it, and the target remains verbatim so
// relative links are resolved later by nodoRom against the link's parent directory.
func (f filesystemVirtualDalvik) Symlink(target, linkpath string) error {
	if f.maquina == nil {
		return fmt.Errorf("create guest symlink: %w", fs.ErrNotExist)
	}
	if target == "" || len(target) > maxVirtualSymlinkTargetBytes || strings.IndexByte(target, 0) >= 0 ||
		linkpath == "" || len(linkpath) > maxVirtualGuestPathBytes || strings.IndexByte(linkpath, 0) >= 0 ||
		!path.IsAbs(linkpath) {
		return fmt.Errorf("create guest symlink: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	base := path.Clean(maquina.baseDatosPrivados())
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("create guest symlink: %w", fs.ErrNotExist)
	}
	linkpath = path.Clean(linkpath)
	if base == "." || base == "/" || !maquina.esRutaPrivadaPropia(linkpath) {
		return fmt.Errorf("create guest symlink %q: %w", linkpath, fs.ErrPermission)
	}

	parentPath := path.Dir(linkpath)
	parentCanonico, parent, err := maquina.nodoRom(parentPath, true)
	if err != nil {
		return fmt.Errorf("resolve guest symlink parent %q: %w", parentPath, err)
	}
	if !maquina.esRutaPrivadaPropia(parentCanonico) {
		return fmt.Errorf("create guest symlink %q: %w", linkpath, fs.ErrPermission)
	}
	parentDirectorio := maquina.existeDirectorioPrivado(parentCanonico)
	if parent != nil {
		parentDirectorio = parent.directorio
	}
	if !parentDirectorio {
		if parent == nil {
			return fmt.Errorf("create guest symlink parent %q: %w", parentPath, fs.ErrNotExist)
		}
		return fmt.Errorf("create guest symlink parent %q: %w", parentPath, syscall.ENOTDIR)
	}

	linkCanonico := path.Join(parentCanonico, path.Base(linkpath))
	if len(linkCanonico) > maxVirtualGuestPathBytes {
		return fmt.Errorf("create guest symlink: %w", fs.ErrInvalid)
	}
	if !maquina.esRutaPrivadaPropia(linkCanonico) {
		return fmt.Errorf("create guest symlink %q: %w", linkpath, fs.ErrPermission)
	}
	_, existente, err := maquina.nodoRom(linkCanonico, false)
	if err != nil {
		return fmt.Errorf("inspect guest symlink path %q: %w", linkCanonico, err)
	}
	if existente != nil || maquina.existeDirectorioPrivado(linkCanonico) {
		return fmt.Errorf("create guest symlink %q: %w", linkCanonico, fs.ErrExist)
	}

	rom.pone(linkCanonico, false, "")
	nodo := rom.arbol[rom.canonica(linkCanonico)]
	if nodo == nil {
		return fmt.Errorf("create guest symlink %q: %w", linkCanonico, fs.ErrInvalid)
	}
	nodo.enlace = target
	nodo.modo = 0777
	rom.modificada = true
	return nil
}

// InstallAlternative models the one update-alternatives operation needed by Termux's real
// nano.postinst. Both links and the small state record live in the active guest ROM; this does not
// execute the package's update-alternatives ELF.
func (f filesystemVirtualDalvik) InstallAlternative(name, link, target string, priority int32) error {
	if f.maquina == nil {
		return fmt.Errorf("install guest alternative: %w", fs.ErrNotExist)
	}
	if name == "" || len(name) > 128 || !nombreAlternativaValido(name) ||
		link == "" || len(link) > maxVirtualGuestPathBytes || !path.IsAbs(link) || path.Clean(link) != link ||
		target == "" || len(target) > maxVirtualGuestPathBytes || !path.IsAbs(target) || path.Clean(target) != target {
		return fmt.Errorf("install guest alternative: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("install guest alternative: %w", fs.ErrNotExist)
	}
	base := path.Clean(maquina.baseDatosPrivados())
	prefix := path.Join(base, "files/usr")
	if base == "." || base == "/" || link != path.Join(prefix, "bin", name) || path.Base(link) != name {
		return fmt.Errorf("alternative link must be this package's PREFIX/bin/name: %w", fs.ErrPermission)
	}
	if len(target) == 0 || !maquina.esRutaPrivadaPropia(target) ||
		(target != prefix && !strings.HasPrefix(target, prefix+"/")) {
		return fmt.Errorf("alternative target must stay inside this package PREFIX: %w", fs.ErrPermission)
	}
	targetCanonical, targetNode, err := maquina.nodoRom(target, true)
	if err != nil {
		return fmt.Errorf("resolve alternative target %q: %w", target, err)
	}
	if targetCanonical != prefix && !strings.HasPrefix(targetCanonical, prefix+"/") {
		return fmt.Errorf("resolved alternative target escapes this package PREFIX: %w", fs.ErrPermission)
	}
	if !maquina.esRutaPrivadaPropia(targetCanonical) || targetNode == nil || targetNode.directorio || targetNode.modo&0100 == 0 {
		return fmt.Errorf("alternative target is not an executable guest file: %w", fs.ErrPermission)
	}
	prefixNode := rom.arbol[rom.canonica(prefix)]
	if prefixNode == nil || !prefixNode.directorio {
		return fmt.Errorf("alternative PREFIX is not a guest directory: %w", fs.ErrNotExist)
	}

	altPath := path.Join(prefix, "etc/alternatives", name)
	stateDirectory := path.Join(prefix, "var/lib/dpkg/alternatives")
	statePath := path.Join(stateDirectory, name)
	if err := validateAlternativeDestination(maquina, rom, path.Join(prefix, "bin"), link); err != nil {
		return err
	}
	if err := validateAlternativeDestination(maquina, rom, path.Dir(altPath), altPath); err != nil {
		return err
	}
	if err := validateAlternativeDestination(maquina, rom, stateDirectory, statePath); err != nil {
		return err
	}

	priorityText := strconv.FormatInt(int64(priority), 10)
	record := "auto\n" + target + "\n" + priorityText + "\n"
	if len(record) > maxVirtualAlternativeRecord {
		return fmt.Errorf("alternative state record exceeds limit: %w", fs.ErrInvalid)
	}
	groups, stateBytes, err := virtualAlternativeStateUsage(maquina, rom, stateDirectory)
	if err != nil {
		return err
	}
	if groups >= maxVirtualAlternativeGroups || len(record) > maxVirtualAlternativeBytes-stateBytes {
		return fmt.Errorf("alternative state limit exceeded: %w", fs.ErrInvalid)
	}

	missingDirectories, err := planVirtualGuestDirectories(maquina, rom,
		path.Dir(altPath), stateDirectory)
	if err != nil {
		return err
	}
	for _, directory := range missingDirectories {
		rom.pone(directory, true, "")
	}
	createAlternativeSymlink := func(linkPath, linkTarget string) {
		rom.pone(linkPath, false, "")
		node := rom.arbol[rom.canonica(linkPath)]
		node.enlace = linkTarget
		node.modo = 0777
	}
	createAlternativeSymlink(altPath, target)
	createAlternativeSymlink(link, altPath)
	rom.pone(statePath, false, record)
	rom.modificada = true
	return nil
}

// MkdirAll creates a bounded directory chain under the active app's private ROM.
func (f filesystemVirtualDalvik) MkdirAll(ruta string) error {
	if f.maquina == nil {
		return fmt.Errorf("mkdir guest path: %w", fs.ErrNotExist)
	}
	if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 ||
		!path.IsAbs(ruta) || path.Clean(ruta) != ruta {
		return fmt.Errorf("mkdir guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	rom := maquina.romActiva()
	if rom == nil || !maquina.esRutaPrivadaPropia(ruta) {
		return fmt.Errorf("mkdir guest path: %w", fs.ErrPermission)
	}
	missing, err := planVirtualGuestDirectories(maquina, rom, ruta)
	if err != nil {
		return err
	}
	for _, directory := range missing {
		rom.pone(directory, true, "")
	}
	if len(missing) != 0 {
		rom.modificada = true
	}
	return nil
}

// RemoveFile removes one final ROM node without following a final symlink.
func (f filesystemVirtualDalvik) RemoveFile(ruta string) error {
	if f.maquina == nil {
		return fmt.Errorf("remove guest file: %w", fs.ErrNotExist)
	}
	if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 ||
		!path.IsAbs(ruta) || path.Clean(ruta) != ruta {
		return fmt.Errorf("remove guest file: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("remove guest file: %w", fs.ErrNotExist)
	}
	if !maquina.esRutaPrivadaPropia(ruta) {
		return fmt.Errorf("remove guest file %q: %w", ruta, fs.ErrPermission)
	}
	canonical := rom.canonica(ruta)
	node := rom.arbol[canonical]
	if node == nil {
		return fmt.Errorf("remove guest file %q: %w", ruta, fs.ErrNotExist)
	}
	if node.directorio {
		return fmt.Errorf("remove guest file %q: %w", ruta, syscall.EISDIR)
	}
	rom.borra(canonical)
	rom.modificada = true
	return nil
}

// RenameProcessPath atomically moves one final ROM node between existing private directories.
func (f filesystemVirtualDalvik) RenameProcessPath(origen, destino string) error {
	if f.maquina == nil {
		return fmt.Errorf("rename guest path: %w", fs.ErrNotExist)
	}
	for _, ruta := range []string{origen, destino} {
		if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 || !path.IsAbs(ruta) {
			return fmt.Errorf("rename guest path: %w", fs.ErrInvalid)
		}
	}
	maquina := f.maquina
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("rename guest path: %w", fs.ErrNotExist)
	}
	origen, destino = path.Clean(origen), path.Clean(destino)
	if !maquina.esRutaPrivadaPropia(origen) || !maquina.esRutaPrivadaPropia(destino) {
		return fmt.Errorf("rename guest path outside the active package: %w", fs.ErrPermission)
	}
	resolveParent := func(ruta string) (string, error) {
		parentPath := path.Dir(ruta)
		parentCanonical, parent, err := maquina.nodoRom(parentPath, true)
		if err != nil {
			return "", fmt.Errorf("resolve rename parent %q: %w", parentPath, err)
		}
		if !maquina.esRutaPrivadaPropia(parentCanonical) {
			return "", fmt.Errorf("rename parent outside the active package: %w", fs.ErrPermission)
		}
		isDirectory := maquina.existeDirectorioPrivado(parentCanonical)
		if parent != nil {
			isDirectory = parent.directorio
		}
		if !isDirectory {
			if parent == nil {
				return "", fmt.Errorf("rename parent %q: %w", parentPath, fs.ErrNotExist)
			}
			return "", fmt.Errorf("rename parent %q: %w", parentPath, syscall.ENOTDIR)
		}
		return parentCanonical, nil
	}
	origenParent, err := resolveParent(origen)
	if err != nil {
		return err
	}
	destinoParent, err := resolveParent(destino)
	if err != nil {
		return err
	}
	origenCanonico := path.Join(origenParent, path.Base(origen))
	destinoCanonico := path.Join(destinoParent, path.Base(destino))
	if !maquina.esRutaPrivadaPropia(origenCanonico) || !maquina.esRutaPrivadaPropia(destinoCanonico) {
		return fmt.Errorf("rename guest path outside the active package: %w", fs.ErrPermission)
	}
	if origenCanonico == destinoCanonico {
		if rom.arbol[rom.canonica(origenCanonico)] != nil {
			return nil
		}
		return fmt.Errorf("rename source %q: %w", origen, fs.ErrNotExist)
	}
	nodoOrigen := rom.arbol[rom.canonica(origenCanonico)]
	if nodoOrigen == nil {
		return fmt.Errorf("rename source %q: %w", origen, fs.ErrNotExist)
	}
	if strings.HasPrefix(destinoCanonico, origenCanonico+"/") {
		return fmt.Errorf("rename directory into itself: %w", fs.ErrInvalid)
	}
	if nodoDestino := rom.arbol[rom.canonica(destinoCanonico)]; nodoDestino != nil {
		if nodoDestino.directorio && !nodoOrigen.directorio {
			return fmt.Errorf("rename over directory: %w", syscall.EISDIR)
		}
		if !nodoDestino.directorio && nodoOrigen.directorio {
			return fmt.Errorf("rename over non-directory: %w", syscall.ENOTDIR)
		}
		if nodoDestino.directorio && len(nodoDestino.hijos) != 0 {
			return fmt.Errorf("rename over nonempty directory: %w", syscall.ENOTEMPTY)
		}
	}
	if !rom.renombra(origenCanonico, destinoCanonico) {
		return fmt.Errorf("rename guest path: %w", fs.ErrInvalid)
	}
	return nil
}

// CopyFile copies one bounded regular file between paths in the active package ROM.
func (f filesystemVirtualDalvik) CopyFile(source, destination string) error {
	if f.maquina == nil {
		return fmt.Errorf("copy guest file: %w", fs.ErrNotExist)
	}
	for _, ruta := range []string{source, destination} {
		if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 ||
			!path.IsAbs(ruta) || path.Clean(ruta) != ruta || !f.maquina.esRutaPrivadaPropia(ruta) {
			return fmt.Errorf("copy guest file path: %w", fs.ErrPermission)
		}
	}
	maquina := f.maquina
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("copy guest file: %w", fs.ErrNotExist)
	}
	sourceCanonical, sourceNode, err := maquina.nodoRom(source, true)
	if err != nil {
		return fmt.Errorf("resolve copy source %q: %w", source, err)
	}
	if !maquina.esRutaPrivadaPropia(sourceCanonical) {
		return fmt.Errorf("copy source escapes package ROM: %w", fs.ErrPermission)
	}
	if sourceNode == nil {
		return fmt.Errorf("copy source %q: %w", source, fs.ErrNotExist)
	}
	if original := rom.arbol[rom.canonica(source)]; original != nil && original.enlace != "" {
		return fmt.Errorf("copy -a symlink sources are not modeled: %w", fs.ErrInvalid)
	}
	if sourceNode.directorio {
		return fmt.Errorf("copy source %q: %w", source, syscall.EISDIR)
	}
	var content []byte
	if sourceNode.binario {
		if len(sourceNode.bytes) > maxVirtualCopiedFileBytes {
			return fmt.Errorf("copy source exceeds byte limit: %w", fs.ErrInvalid)
		}
		content = append([]byte(nil), sourceNode.bytes...)
	} else {
		if len(sourceNode.contenido) > maxVirtualCopiedFileBytes {
			return fmt.Errorf("copy source exceeds byte limit: %w", fs.ErrInvalid)
		}
		content = []byte(sourceNode.contenido)
	}
	parentPath := path.Dir(destination)
	parentCanonical, parent, err := maquina.nodoRom(parentPath, true)
	if err != nil {
		return fmt.Errorf("resolve copy destination parent: %w", err)
	}
	if !maquina.esRutaPrivadaPropia(parentCanonical) {
		return fmt.Errorf("copy destination parent escapes package ROM: %w", fs.ErrPermission)
	}
	if parent != nil && !parent.directorio {
		return fmt.Errorf("copy destination parent is not a directory: %w", syscall.ENOTDIR)
	}
	if parent == nil && !maquina.existeDirectorioPrivado(parentCanonical) {
		return fmt.Errorf("copy destination parent: %w", fs.ErrNotExist)
	}
	destinationCanonical := path.Join(parentCanonical, path.Base(destination))
	if len(destinationCanonical) > maxVirtualGuestPathBytes {
		return fmt.Errorf("copy destination path exceeds limit: %w", fs.ErrInvalid)
	}
	if rom.arbol[rom.canonica(destinationCanonical)] != nil || maquina.existeDirectorioPrivado(destinationCanonical) {
		return fmt.Errorf("copy destination already exists: %w", fs.ErrExist)
	}
	rom.pone(destinationCanonical, false, "")
	destinationNode := rom.arbol[rom.canonica(destinationCanonical)]
	destinationNode.modo = sourceNode.modo
	if sourceNode.binario {
		destinationNode.binario = true
		destinationNode.bytes = content
	} else {
		destinationNode.contenido = string(content)
	}
	rom.modificada = true
	return nil
}

func nombreAlternativaValido(name string) bool {
	for _, char := range name {
		if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' ||
			char == '+' || char == '_' || char == '.' || char == '-') {
			return false
		}
	}
	return true
}

func validateAlternativeDestination(maquina *maquinaDalvik, rom *romDalvik, parent, destination string) error {
	if !maquina.esRutaPrivadaPropia(parent) || !maquina.esRutaPrivadaPropia(destination) {
		return fmt.Errorf("alternative path escapes this package ROM: %w", fs.ErrPermission)
	}
	parentCanonical, parentNode, err := maquina.nodoRom(parent, true)
	if err != nil {
		return fmt.Errorf("resolve alternative parent %q: %w", parent, err)
	}
	if !maquina.esRutaPrivadaPropia(parentCanonical) {
		return fmt.Errorf("alternative parent escapes this package ROM: %w", fs.ErrPermission)
	}
	if parentNode != nil && !parentNode.directorio {
		return fmt.Errorf("alternative parent %q is not a directory: %w", parent, syscall.ENOTDIR)
	}
	canonical := rom.canonica(destination)
	if rom.arbol[canonical] != nil || maquina.existeDirectorioPrivado(canonical) {
		return fmt.Errorf("alternative destination %q already exists: %w", destination, fs.ErrExist)
	}
	return nil
}

func virtualAlternativeStateUsage(maquina *maquinaDalvik, rom *romDalvik, directory string) (int, int, error) {
	if !maquina.esRutaPrivadaPropia(directory) {
		return 0, 0, fmt.Errorf("alternative state directory escapes package ROM: %w", fs.ErrPermission)
	}
	canonical := rom.canonica(directory)
	node := rom.arbol[canonical]
	if node != nil && !node.directorio {
		return 0, 0, fmt.Errorf("alternative state path is not a directory: %w", syscall.ENOTDIR)
	}
	if node == nil {
		return 0, 0, nil
	}
	groups, bytesUsed := 0, 0
	for _, childPath := range node.hijos {
		child := rom.arbol[childPath]
		if child == nil || child.directorio {
			continue
		}
		groups++
		bytesUsed += len(child.contenido) + len(child.bytes)
		if groups > maxVirtualAlternativeGroups || bytesUsed > maxVirtualAlternativeBytes {
			return 0, 0, fmt.Errorf("alternative state limit already exceeded: %w", fs.ErrInvalid)
		}
	}
	return groups, bytesUsed, nil
}

func planVirtualGuestDirectories(maquina *maquinaDalvik, rom *romDalvik, parents ...string) ([]string, error) {
	base := path.Clean(maquina.baseDatosPrivados())
	missing := make([]string, 0, 8)
	seen := make(map[string]bool)
	for _, parent := range parents {
		parent = path.Clean(parent)
		if !maquina.esRutaPrivadaPropia(parent) {
			return nil, fmt.Errorf("alternative directory escapes package ROM: %w", fs.ErrPermission)
		}
		relative := strings.TrimPrefix(strings.TrimPrefix(parent, base), "/")
		current := base
		for _, component := range strings.Split(relative, "/") {
			if component == "" || component == "." || component == ".." {
				continue
			}
			current = path.Join(current, component)
			node := rom.arbol[rom.canonica(current)]
			if node != nil {
				if !node.directorio {
					return nil, fmt.Errorf("alternative parent %q is not a directory: %w", current, syscall.ENOTDIR)
				}
				continue
			}
			if maquina.existeDirectorioPrivado(current) {
				continue
			}
			if !seen[current] {
				missing = append(missing, current)
				seen[current] = true
			}
		}
	}
	return missing, nil
}

// Readlink returns the stored guest target without following the final symlink.
// Lstat enforces the same private-ROM confinement as other native operations.
func (f filesystemVirtualDalvik) Readlink(ruta string) (string, error) {
	if !path.IsAbs(ruta) {
		return "", fs.ErrInvalid
	}
	info, err := f.Lstat(ruta)
	if err != nil {
		return "", err
	}
	if info.Mode&0xf000 != 0xa000 {
		return "", fs.ErrInvalid
	}
	ruta = path.Clean(ruta)
	parent, _, err := f.maquina.nodoRom(path.Dir(ruta), true)
	if err != nil {
		return "", err
	}
	rom := f.maquina.romActiva()
	nodo := rom.arbol[rom.canonica(path.Join(parent, path.Base(ruta)))]
	if nodo == nil || nodo.enlace == "" {
		return "", fs.ErrInvalid
	}
	return nodo.enlace, nil
}

// These sources are selected by the host out of its verified installed APK
// catalog; they never come from ROM JSON, host paths, or a guest pathname.
const (
	maxLecturaApksInvitadas  = 4 << 20
	maxCatalogoApksInvitadas = 8 << 20
	maxFuentesApksInvitadas  = 32
)

type fuenteApkInvitada struct {
	paquete string
	sha     [32]byte
	bytes   []byte
}

type apkPreparadaInvitada struct {
	duenio, ruta string
	fuente       fuenteApkInvitada
}

func rutaApkInvitada(paquete string) string {
	if paquete == "" || len(paquete) > 220 || !strings.Contains(paquete, ".") {
		return ""
	}
	for _, segmento := range strings.Split(paquete, ".") {
		if segmento == "" {
			return ""
		}
		for _, c := range segmento {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
				return ""
			}
		}
	}
	return "/data/app/" + paquete + "/base.apk"
}

func (r *romDalvik) registraFuenteApkInvitada(paquete string, datos []byte, sha [32]byte) {
	ruta := rutaApkInvitada(paquete)
	if ruta == "" {
		return
	}
	// First discard the old revision: if the active bytes cannot be used, the
	// same package must not transparently export the previously installed APK.
	delete(r.apksLocales, ruta)
	if len(datos) == 0 || len(datos) > maxLecturaApksInvitadas || sha256.Sum256(datos) != sha {
		return
	}
	total := len(datos)
	for _, f := range r.apksLocales {
		total += len(f.bytes)
	}
	if total > maxCatalogoApksInvitadas || len(r.apksLocales) >= maxFuentesApksInvitadas {
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil || len(zr.File) > 8192 {
		return
	}
	axml, err := leeAXML(entradaIconoLocal(zr, "AndroidManifest.xml", 256<<10))
	if err != nil {
		return
	}
	ctx := &contextoVista{axml: axml}
	arbol, err := ctx.arbol()
	if err != nil || arbol == nil || arbol.nombre != "manifest" {
		return
	}
	duenio, ok := arbol.atributo("", "package")
	if !ok || duenio.tipo != tipoCadena || ctx.texto(duenio) != paquete {
		return
	}
	if r.apksLocales == nil {
		r.apksLocales = make(map[string]fuenteApkInvitada)
	}
	r.apksLocales[ruta] = fuenteApkInvitada{paquete: paquete, sha: sha, bytes: datos}
}

func (m *maquinaDalvik) destinoApkInvitada(ruta string) bool {
	if m.apkPackage == "" || ruta == "" || ruta != path.Clean(ruta) ||
		strings.ContainsAny(ruta, "\x00\\") || !strings.HasSuffix(strings.ToLower(ruta), ".apk") {
		return false
	}
	return path.Dir(ruta) == m.romActiva().almacen+"/Android/data/"+m.apkPackage+"/files"
}

func (m *maquinaDalvik) guardaPreparacionApk(ruta string, datos []byte) bool {
	r := m.romActiva()
	r.apkPreparada = apkPreparadaInvitada{}
	if !m.destinoApkInvitada(ruta) || len(datos) == 0 || len(datos) > maxLecturaApksInvitadas {
		return false
	}
	sha := sha256.Sum256(datos)
	for _, f := range r.apksLocales {
		if f.sha == sha && bytes.Equal(f.bytes, datos) {
			r.apkPreparada = apkPreparadaInvitada{duenio: m.apkPackage, ruta: ruta, fuente: f}
			return true
		}
	}
	return false
}

func (m *maquinaDalvik) exportacionApkPreparada(ruta string) (paquete string, huella [32]byte, tam int, ok bool) {
	p := m.romActiva().apkPreparada
	if p.duenio != m.apkPackage || p.ruta != ruta || len(p.fuente.bytes) == 0 || !m.destinoApkInvitada(ruta) {
		return "", [32]byte{}, 0, false
	}
	return p.fuente.paquete, p.fuente.sha, len(p.fuente.bytes), true
}
