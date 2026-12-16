package javase

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func original(minor, major, flags uint16) []byte {
	var b bytes.Buffer
	u1 := func(v byte) { b.WriteByte(v) }
	u2 := func(v uint16) { binary.Write(&b, binary.BigEndian, v) }
	u4 := func(v uint32) { binary.Write(&b, binary.BigEndian, v) }
	utf := func(s string) { u1(1); u2(uint16(len(s))); b.WriteString(s) }
	u4(0xcafebabe)
	u2(minor)
	u2(major)
	u2(8)
	utf("demo/Main")
	u1(7)
	u2(1)
	utf("java/lang/Object")
	u1(7)
	u2(3)
	utf("main")
	utf("([Ljava/lang/String;)V")
	utf("Code")
	u2(0x21)
	u2(2)
	u2(4)
	u2(0)
	u2(0)
	u2(1)
	u2(flags)
	u2(5)
	u2(6)
	u2(1)
	u2(7)
	u4(13)
	u2(0)
	u2(1)
	u4(1)
	u1(0xb1)
	u2(0)
	u2(0)
	u2(0)
	return b.Bytes()
}

type file struct {
	name string
	data []byte
}

func jar(t *testing.T, files ...file) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range files {
		f, err := w.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestInspect(t *testing.T) {
	header := "Manifest-Version: 1.0\r\nMain-Class: demo.\r\n Main\r\n\r\n"
	good := original(0, 52, 9)
	mf := func(s string) file { return file{"META-INF/MANIFEST.MF", []byte(s)} }
	cl := func(d []byte) file { return file{"demo/Main.class", d} }
	tests := []struct {
		name, want string
		files      []file
	}{
		{"good", "", []file{mf(header), cl(good), {"demo/", nil}}},
		{"mismatch", "name mismatch", []file{mf(strings.ReplaceAll(header, "demo.", "other.")), {"other/Main.class", good}}},
		{"version", "version 52", []file{mf(header), cl(original(0, 53, 9))}},
		{"private main", "public static", []file{mf(header), cl(original(0, 52, 10))}},
		{"native main", "concrete", []file{mf(header), cl(original(0, 52, 0x109))}},
		{"truncated", "malformed", []file{mf(header), cl(good[:len(good)-3])}},
		{"duplicate class", "ambiguous", []file{mf(header), cl(good), cl(good)}},
		{"case alias", "ambiguous", []file{mf(header), cl(good), {"DEMO/MAIN.CLASS", good}}},
		{"path escape", "unsafe", []file{mf(header), cl(good), {"../other", nil}}},
		{"duplicate manifest attr", "duplicate", []file{mf("Main-Class: demo.Main\nmain-class: demo.Main\n"), cl(good)}},
		{"manifest class path", "outside profile", []file{mf("Main-Class: demo.Main\nClass-Path: x.jar\n"), cl(good)}},
		{"multi release", "multi-release", []file{mf(header), cl(good), {"META-INF/versions/9/demo/Main.class", good}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := jar(t, tc.files...)
			p, e := InspectJar(bytes.NewReader(b), int64(len(b)))
			if tc.want != "" {
				if e == nil || !strings.Contains(e.Error(), tc.want) {
					t.Fatalf("want %s, got %+v %v", tc.want, p, e)
				}
				return
			}
			if e != nil || p != (Plan{MainClass: "demo.Main", Major: 52, CodeBytes: 1}) {
				t.Fatalf("got %+v %v", p, e)
			}
		})
	}
}

func TestSizeLimit(t *testing.T) {
	if _, err := InspectJar(bytes.NewReader(nil), maxArchive+1); err == nil {
		t.Fatal("archive limit not enforced")
	}
}

func FuzzClassMetadata(f *testing.F) {
	f.Add(original(0, 52, 9))
	f.Add([]byte{0xca, 0xfe, 0xba, 0xbe})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) <= maxClass {
			_, _ = classMain(b, "demo/Main")
		}
	})
}

func TestSelectedEntryChecksum(t *testing.T) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range []file{{"META-INF/MANIFEST.MF", []byte("Main-Class: demo.Main\n\n")}, {"demo/Main.class", original(0, 52, 9)}} {
		f, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	off, err := z.File[1].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	raw[off] ^= 1
	if _, err = InspectJar(bytes.NewReader(raw), int64(len(raw))); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("wanted CRC failure, got %v", err)
	}
}
