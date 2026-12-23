package javase

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

func TestModifiedUTF8Canonical(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"", ""},
		{"ASCII\x7f", "ASCII\x7f"},
		{"a\xc0\x80b", "a\x00b"},
		{"\xc2\x80\xdf\xbf\xe0\xa0\x80\xef\xbf\xbf", "\u0080\u07ff\u0800\uffff"},
		{"é 日本語", "é 日本語"},
		{"\xed\xa0\x80\xed\xb0\x80", "\U00010000"},
		{"\xed\xa0\xbd\xed\xb9\x82", "🙂"},
		{"\xed\xaf\xbf\xed\xbf\xbf", "\U0010ffff"},
		{"a\xc0\x80\xed\xa0\xbd\xed\xb9\x82z", "a\x00🙂z"},
	} {
		got, err := decodeModifiedUTF8String(c.raw)
		if err != nil || got != c.want || !utf8.ValidString(got) {
			t.Fatalf("raw %x got %x %v want %x", c.raw, got, err, c.want)
		}
	}
}
func TestModifiedUTF8RejectMalformed(t *testing.T) {
	for _, raw := range []string{"\x00", "A\x00B", "\x80", "\xc0", "\xc0\x81", "\xc1\xbf", "\xc2A", "\xe0\x80\x80", "\xe0\xa0", "\xe1\x80A", "\xf0\x9f\x99\x82", "\xff", "A\xed\xa0\x80\xc2"} {
		out, err := decodeModifiedUTF8String(raw)
		if out != "" || !errors.Is(err, errModifiedUTF8) {
			t.Fatalf("malformed %x -> %x %v", raw, out, err)
		}
	}
	for _, raw := range []string{"\xed\xa0\x80", "\xed\xb0\x80", "\xed\xa0\x80A", "\xed\xa0\x80\xed\xa0\x80", "\xed\xb0\x80\xed\xa0\x80"} {
		out, err := decodeModifiedUTF8String(raw)
		if out != "" || !errors.Is(err, errUnpairedSurrogate) {
			t.Fatalf("surrogate %x -> %x %v", raw, out, err)
		}
	}
}

// Exercise the shared LDC_W CONSTANT_String path at a real wide constant
// pool index, independently of the javac fixture's compact low indices.
func TestModifiedUTF8LdcWide(t *testing.T) {
	pool := make([]constant, 258)
	copy(pool, []constant{
		{},
		{tag: 1, text: "java/lang/System"}, {tag: 7, index: 1}, {tag: 1, text: "out"}, {tag: 1, text: "Ljava/io/PrintStream;"}, {tag: 12, index: 3, second: 4}, {tag: 9, index: 2, second: 5},
		{tag: 1, text: "java/io/PrintStream"}, {tag: 7, index: 7}, {tag: 1, text: "println"}, {tag: 1, text: "(Ljava/lang/String;)V"}, {tag: 12, index: 9, second: 10}, {tag: 10, index: 8, second: 11},
	})
	pool[256] = constant{tag: 1, text: "wide\xc0\x80\xed\xa0\xbd\xed\xb9\x82"}
	pool[257] = constant{tag: 8, index: 256}
	m := &mainCode{instructions: []byte{0xb2, 0, 6, 0x13, 1, 1, 0xb6, 0, 12, 0xb1}, pool: pool, stack: 2, locals: 1}
	if got, err := execute(m, 100); err != nil || got != "wide\x00🙂\n" {
		t.Fatalf("wide %x %v", got, err)
	}
	pool[256].text = "bad\x00"
	if got, err := execute(m, 100); got != "" || !errors.Is(err, errModifiedUTF8) {
		t.Fatalf("malformed wide %x %v", got, err)
	}
}

func TestModifiedUTF8RealJAR(t *testing.T) {
	dir := os.Getenv("APKC_MUTF8_JARS")
	if dir == "" {
		t.Skip("set APKC_MUTF8_JARS to compiled fixture directory")
	}
	run := func(name string) (string, error) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name+".jar"))
		if err != nil {
			t.Fatal(err)
		}
		return RunConsole(bytes.NewReader(b), int64(len(b)))
	}
	want, err := os.ReadFile(filepath.Join(dir, "jdk-valid.bin"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := run("JavaPreviewModifiedUTF8")
	if err != nil || !bytes.Equal([]byte(got), want) {
		t.Fatalf("APKC %x vs OpenJDK %x err %v", got, want, err)
	}
	for _, n := range []string{"RawNul", "InvalidContinuation", "Overlong", "StandardFourBytes", "Truncated"} {
		if got, err := run("JavaPreviewModifiedUTF8" + n); got != "" || !errors.Is(err, errModifiedUTF8) {
			t.Fatalf("%s emitted %x err %v", n, got, err)
		}
	}
	if got, err := run("JavaPreviewModifiedUTF8Surrogate"); got != "" || !errors.Is(err, errUnpairedSurrogate) {
		t.Fatalf("lone surrogate emitted %x err %v", got, err)
	}
}

func FuzzModifiedUTF8(f *testing.F) {
	for _, s := range []string{"", "ASCII", "é", "\xc0\x80", "\xed\xa0\xbd\xed\xb9\x82", "\xf0\x9f\x99\x82", "\xed\xa0\x80"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		// The classfile UTF8 length is a u2; larger strings aren't a classfile.
		if len(raw) > 65535 {
			return
		}
		got, err := decodeModifiedUTF8String(raw)
		if err != nil && got != "" {
			t.Fatal("partial decoded string")
		}
		if err == nil && !utf8.ValidString(got) {
			t.Fatal("invalid UTF8 output")
		}
	})
}
