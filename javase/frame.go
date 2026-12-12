package javase

import "io"

const maxFrameSide = 128
const bufferedImage = "java/awt/image/BufferedImage"

// Frame stores opaque RGBA pixels row-major with origin at the upper left.
type Frame struct {
	Width, Height int
	RGBA          []byte
}

func newFrame(width, height int) Frame {
	f := Frame{Width: width, Height: height, RGBA: make([]byte, width*height*4)}
	for i := 3; i < len(f.RGBA); i += 4 {
		f.RGBA[i] = 255
	}
	return f
}

// RunPreview adds one bounded software image to the console profile. No image
// or console text is returned unless execution succeeds.
func RunPreview(r io.ReaderAt, size int64) (string, *Frame, error) {
	m, err := loadRunnable(r, size)
	if err != nil {
		return "", nil, err
	}
	var frame Frame
	out, err := executePreview(m, maxSteps, &frame)
	if err != nil {
		return "", nil, err
	}
	if frame.Width == 0 {
		return out, nil, nil
	}
	return out, &frame, nil
}
