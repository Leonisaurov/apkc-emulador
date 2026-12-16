package javase

import (
	"bytes"
	"strings"
	"testing"
)

func TestImagePixelProfile(t *testing.T) {
	// new BufferedImage(2,1,TYPE_INT_RGB), store/ref load; then setRGB(1,0,0x03123456).
	base := []byte{0xbb, 0, 2, 0x59, 0x05, 0x04, 0x04, 0xb7, 0, 6, 0x4c, 0x2b, 0x04, 0x03, 0x12, 11, 0xb6, 0, 10, 0xb1}
	pool := []constant{
		{},
		{tag: 1, text: bufferedImage}, {tag: 7, index: 1},
		{tag: 1, text: "<init>"}, {tag: 1, text: "(III)V"}, {tag: 12, index: 3, second: 4}, {tag: 10, index: 2, second: 5},
		{tag: 1, text: "setRGB"}, {tag: 1, text: "(III)V"}, {tag: 12, index: 7, second: 8}, {tag: 10, index: 2, second: 9},
		{tag: 3, word: 0x03123456},
	}
	m := &mainCode{instructions: base, pool: pool, stack: 5, locals: 2}
	var frame Frame
	if out, err := executePreview(m, 50, &frame); err != nil || out != "" {
		t.Fatalf("%q %v", out, err)
	}
	if frame.Width != 2 || frame.Height != 1 || !bytes.Equal(frame.RGBA, []byte{0, 0, 0, 255, 0x12, 0x34, 0x56, 255}) {
		t.Fatalf("unexpected frame: %+v", frame)
	}
	if _, err := execute(m, 50); err == nil {
		t.Fatal("console-only API allocated an image")
	}
	for _, row := range []struct {
		at   int
		op   byte
		want string
	}{
		{4, 0x03, "invalid BufferedImage"}, // width 0
		{6, 0x05, "invalid BufferedImage"}, // TYPE_INT_ARGB rejected
		{12, 0x05, "pixel coordinates"},    // x == width
		{13, 0x02, "pixel coordinates"},    // y == -1
	} {
		changed := bytes.Clone(base)
		changed[row.at] = row.op
		m.instructions = changed
		frame = Frame{}
		if out, err := executePreview(m, 50, &frame); out != "" || err == nil || !strings.Contains(err.Error(), row.want) {
			t.Fatalf("byte %d wanted %s: got %q, %v", row.at, row.want, out, err)
		}
	}
}
