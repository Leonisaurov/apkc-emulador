package javase

import (
	"bytes"
	"strings"
	"testing"
)

func TestGraphicsClippingAndBudget(t *testing.T) {
	f := newFrame(3, 2)
	g := previewGraphics{color: &previewColor{rgb: 0x123456}}
	for _, rect := range [][4]int32{{-1, 0, 3, 1}, {2, 1, 10, 10}, {-32768, 0, 32767, 32767}, {0, 1, -3, 9}, {1, 0, 2, 0}} {
		if err := g.fill(&f, rect[0], rect[1], rect[2], rect[3]); err != nil {
			t.Fatal(err)
		}
	}
	c, k := []byte{0x12, 0x34, 0x56, 255}, []byte{0, 0, 0, 255}
	want := bytes.Join([][]byte{c, c, k, k, k, c}, nil)
	if !bytes.Equal(f.RGBA, want) || g.painted != 3 {
		t.Fatalf("%v %d", f.RGBA, g.painted)
	}
	g.color.rgb = 0xaa1122
	g.painted = maxPaintedPixels
	err := g.fill(&f, 0, 0, 1, 1)
	if err == nil || !strings.Contains(err.Error(), "pixel budget") || !bytes.Equal(f.RGBA, want) {
		t.Fatalf("budget rejection changed pixels: %v %v", f.RGBA, err)
	}
	err = g.fill(&f, 32768, 0, 1, 1)
	if err == nil || !strings.Contains(err.Error(), "16-bit") || !bytes.Equal(f.RGBA, want) {
		t.Fatalf("oversized argument changed pixels: %v %v", f.RGBA, err)
	}
}
