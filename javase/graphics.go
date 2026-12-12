package javase

import "errors"

const (
	graphics         = "java/awt/Graphics"
	graphics2D       = "java/awt/Graphics2D"
	awtColor         = "java/awt/Color"
	maxPreviewColors = 128
	maxPaintedPixels = 1 << 20
)

type previewColor struct {
	ready bool
	rgb   uint32
}

type previewGraphics struct {
	open, created bool
	colors        int
	color         *previewColor
	painted       int
}

func (f *Frame) writeRGB(i int, rgb uint32) {
	f.RGBA[i], f.RGBA[i+1], f.RGBA[i+2] = byte(rgb>>16), byte(rgb>>8), byte(rgb)
}

func (g *previewGraphics) fill(f *Frame, x, y, w, h int32) error {
	for _, n := range [...]int32{x, y, w, h} {
		if n < -32768 || n > 32767 {
			return errors.New("fillRect argument outside signed 16-bit graphics preview")
		}
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	left, right := max(0, int(x)), min(f.Width, int(x+w))
	top, bottom := max(0, int(y)), min(f.Height, int(y+h))
	if right <= left || bottom <= top {
		return nil
	}
	area := (right - left) * (bottom - top)
	if g.painted+area > maxPaintedPixels {
		return errors.New("fillRect pixel budget exhausted")
	}
	g.painted += area
	for row := top; row < bottom; row++ {
		for col := left; col < right; col++ {
			f.writeRGB((row*f.Width+col)*4, g.color.rgb)
		}
	}
	return nil
}
