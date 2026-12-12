//go:build !js && !wasip1

package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

func TestXauthorityUsesExactDisplayAndRejectsAmbiguity(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "auth")
	cookie := bytes.Repeat([]byte{0x2a}, 16)
	makeEntry := func(family uint16, address []byte, display, name string, token []byte) []byte {
		p := binary.BigEndian.AppendUint16(nil, family)
		for _, field := range [][]byte{address, []byte(display), []byte(name), token} {
			p = binary.BigEndian.AppendUint16(p, uint16(len(field)))
			p = append(p, field...)
		}
		return p
	}
	write := func(p []byte) {
		t.Helper()
		if e := os.WriteFile(f, p, 0600); e != nil {
			t.Fatal(e)
		}
	}
	ip := []byte{127, 0, 0, 1}
	wrong := []byte{192, 0, 2, 1}
	other := bytes.Repeat([]byte{0x42}, 16)
	entry := makeEntry(0, ip, "174", protocol, cookie)
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	write(append(append(makeEntry(0, wrong, "174", protocol, other), makeEntry(0, ip, "173", protocol, other)...),
		append(makeEntry(256, []byte(host), "174", protocol, cookie), entry...)...))
	got, e := readCookie(f, 174)
	if e != nil || !bytes.Equal(got, cookie) {
		t.Fatalf("expected exact display cookie, got error %v", e)
	}
	if _, e = readCookie(f, 175); e == nil {
		t.Fatal("accepted wrong display")
	}
	write(append(append([]byte(nil), entry...), makeEntry(0, ip, "174", protocol, other)...))
	if _, e = readCookie(f, 174); e == nil {
		t.Fatal("accepted two distinct cookies for the same display")
	}
	write(append(entry, 0))
	if _, e = readCookie(f, 174); e == nil {
		t.Fatal("accepted trailing truncated authority record")
	}
}

func fixtureSetup() []byte {
	p := make([]byte, 112) // fixed + format + screen + depth + visual
	le.PutUint32(p[4:], 0x0200000)
	le.PutUint32(p[8:], 0x01fffff)
	le.PutUint16(p[18:], 65535)
	p[20], p[21] = 1, 1
	p[32], p[33], p[34] = 24, 32, 32
	r := p[40:]
	le.PutUint32(r, 0x4bf)
	le.PutUint32(r[32:], 0x21)
	r[38], r[39] = 24, 1
	r[40] = 24
	le.PutUint16(r[42:], 1)
	le.PutUint32(r[48:], 0x21)
	r[52] = 4
	le.PutUint32(r[56:], 0xff0000)
	le.PutUint32(r[60:], 0x00ff00)
	le.PutUint32(r[64:], 0x0000ff)
	return p
}

func TestSetupRejectsTruncationAndIncompatibleVisuals(t *testing.T) {
	f := fixtureSetup()
	for i := 0; i < len(f); i++ {
		if _, err := setupScreen(f[:i]); err == nil {
			t.Fatalf("accepted truncated setup (%d/%d)", i, len(f))
		}
	}
	for _, offset := range []int{20, 22, 33, 34, 78, 80, 92, 97, 101, 104} {
		q := append([]byte(nil), f...)
		q[offset] ^= 1
		if _, err := setupScreen(q); err == nil {
			t.Fatalf("accepted incompatible setup at %d", offset)
		}
	}
	if s, err := setupScreen(f); err != nil || s.root != 0x4bf || s.maxWords != 65535 {
		t.Fatalf("valid 24-bit setup rejected: %v, %v", s, err)
	}
}

func TestWindowMapsOnlyAfterServerAcceptedPixelUpload(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		r, c := net.Pipe()
		defer r.Close()
		defer c.Close()
		deadline := time.Now().Add(time.Second)
		r.SetDeadline(deadline)
		c.SetDeadline(deadline)
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer r.Close()
			read := func(n int) []byte {
				p := make([]byte, n)
				if _, e := io.ReadFull(r, p); e != nil {
					t.Errorf("wire read: %v", e)
					return nil
				}
				return p
			}
			req := read(48)
			if len(req) == 0 {
				return
			}
			if req[0] != 'l' || le.Uint16(req[2:]) != 11 || !bytes.Equal(req[12:30], []byte(protocol)) ||
				!bytes.Equal(req[32:], bytes.Repeat([]byte{0x77}, 16)) {
				t.Error("incorrect authenticated client handshake")
				return
			}
			body := fixtureSetup()
			header := []byte{1, 0, 11, 0, 0, 0, byte(len(body) / 4), 0}
			r.Write(append(header, body...))
			ops := new(bytes.Buffer)
			for i := 1; i <= 8; i++ {
				head := read(4)
				if len(head) == 0 {
					return
				}
				size := int(le.Uint16(head[2:])) * 4
				if size < 4 || size > 512 {
					t.Errorf("unexpected request length %d", size)
					return
				}
				op := head[0]
				ops.WriteByte(op)
				p := read(size - 4)
				if p == nil {
					return
				}
				switch op {
				case 72:
					if size != 32 || p[17] != 24 || !bytes.Equal(p[20:], []byte{3, 2, 1, 0, 30, 20, 10, 0}) {
						t.Error("incorrect X11 pixel request")
						return
					}
				case 43:
					reply := make([]byte, 32)
					reply[0] = 1
					le.PutUint16(reply[2:], uint16(i))
					if rejected {
						reply[0], reply[1], reply[10] = 0, 8, 72
					}
					r.Write(reply)
					if rejected && i == 6 {
						var one [1]byte
						if _, err := r.Read(one[:]); err != io.EOF {
							t.Errorf("client sent work after upload rejected: %v", err)
						}
						return
					}
				}
			}
			if want := []byte{53, 55, 72, 1, 18, 43, 8, 43}; !bytes.Equal(ops.Bytes(), want) {
				t.Errorf("unexpected X11 request order: %v", ops.Bytes())
			}
		}()
		id, err := upload(c, bytes.Repeat([]byte{0x77}, 16),
			&javase.Frame{Width: 2, Height: 1, RGBA: []byte{1, 2, 3, 255, 10, 20, 30, 255}})
		c.Close()
		<-done
		if rejected && (err == nil || id != 0) || !rejected && (err != nil || id != 0x0200003) {
			t.Fatalf("upload result: rejected=%t id=0x%08x err=%v", rejected, id, err)
		}
	}
}
