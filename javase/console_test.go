package javase

import (
	"bytes"
	"strings"
	"testing"
)

func TestConsoleIntegerOutput(t *testing.T) {
	// ldc pushes the INT_MAX constant; JVM signed int overflow is defined.
	m := &mainCode{
		instructions: []byte{0xb2, 0, 6, 0x12, 7, 0x04, 0x60, 0xb6, 0, 13, 0xb1}, stack: 3, locals: 1,
		pool: []constant{
			{},
			{tag: 1, text: "java/lang/System"}, {tag: 7, index: 1},
			{tag: 1, text: "out"}, {tag: 1, text: "Ljava/io/PrintStream;"}, {tag: 12, index: 3, second: 4}, {tag: 9, index: 2, second: 5},
			{tag: 3, word: 0x7fffffff},
			{tag: 1, text: "java/io/PrintStream"}, {tag: 7, index: 8},
			{tag: 1, text: "println"}, {tag: 1, text: "(I)V"}, {tag: 12, index: 10, second: 11}, {tag: 10, index: 9, second: 12},
		},
	}
	got, err := execute(m, 100)
	if err != nil || got != "-2147483648\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	bad := *m
	bad.instructions = append(append([]byte{}, m.instructions[:len(m.instructions)-1]...), 0xb6, 0, 12, 0xb1)
	if out, err := execute(&bad, 100); out != "" || err == nil || !strings.Contains(err.Error(), "method outside") {
		t.Fatalf("partial stdout on rejection: %q %v", out, err)
	}
}

func TestConsoleNegatives(t *testing.T) {
	cases := []struct {
		code []byte
		want string
	}{
		{[]byte{0xa7, 0, 0}, "budget"},
		{[]byte{0xa7, 0, 1}, "branch destination"},
		{[]byte{0xa7, 0, 3}, "branch destination"},
		{[]byte{0xbb, 0}, "truncated"},
		{[]byte{0xff}, "unsupported"},
		{[]byte{0x1a, 0xb1}, "local"},
		{[]byte{0x04, 0x04, 0x04, 0xb1}, "bounds"},
		{[]byte{0x60, 0xb1}, "bounds"},
		{[]byte{0x04, 0xb1}, "void return"},
		{[]byte{0x04, 0x3b}, "fell through"},
		{[]byte{0xb2, 0xff, 0xff, 0xb1}, "field access"},
	}
	for _, row := range cases {
		m := &mainCode{instructions: row.code, stack: 2, locals: 1}
		if got, err := execute(m, 20); got != "" || err == nil || !strings.Contains(err.Error(), row.want) {
			t.Fatalf("code %x wanted %s got %q %v", row.code, row.want, got, err)
		}
	}
}

func TestRunConsoleJar(t *testing.T) {
	b := jar(t, file{"META-INF/MANIFEST.MF", []byte("Main-Class: demo.Main\n")}, file{"demo/Main.class", original(0, 52, 9)})
	if out, err := RunConsole(bytes.NewReader(b), int64(len(b))); out != "" || err != nil {
		t.Fatalf("%q %v", out, err)
	}
}

// The same String.equals descriptor works in a non-Swing execution,
// comparing values rather than constant-pool identity and rejecting a
// malformed primitive operand.
func TestConsoleStringEquals(t *testing.T) {
	m := &mainCode{instructions: []byte{0xb2, 0, 6, 0x12, 9, 0x12, 11, 0xb6, 0, 15, 0xb6, 0, 21, 0xb1}, stack: 3, locals: 1, pool: []constant{
		{},
		{tag: 1, text: "java/lang/System"}, {tag: 7, index: 1},
		{tag: 1, text: "out"}, {tag: 1, text: "Ljava/io/PrintStream;"}, {tag: 12, index: 3, second: 4}, {tag: 9, index: 2, second: 5},
		{tag: 1, text: "java/lang/String"}, {tag: 1, text: "uno"}, {tag: 8, index: 8}, {tag: 1, text: "uno"}, {tag: 8, index: 10},
		{tag: 7, index: 7}, {tag: 1, text: "equals"}, {tag: 12, index: 13, second: 16}, {tag: 10, index: 12, second: 14},
		{tag: 1, text: "(Ljava/lang/Object;)Z"},
		{tag: 1, text: "java/io/PrintStream"}, {tag: 7, index: 17}, {tag: 1, text: "println"}, {tag: 12, index: 19, second: 22}, {tag: 10, index: 18, second: 20}, {tag: 1, text: "(I)V"},
	}}
	if got, err := execute(m, 100); err != nil || got != "1\n" {
		t.Fatalf("equal %q %v", got, err)
	}
	m.pool[10].text = "dos"
	if got, err := execute(m, 100); err != nil || got != "0\n" {
		t.Fatalf("unequal %q %v", got, err)
	}
	m.pool[11] = constant{tag: 3, word: 7}
	if got, err := execute(m, 100); err == nil || got != "" {
		t.Fatalf("primitive accepted %q %v", got, err)
	}
}
