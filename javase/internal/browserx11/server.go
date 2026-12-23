// Package browserx11 implements a closed, single-client X11 core protocol
// subset for displaying the bounded Java SE Swing preview inside the browser.
// It exposes neither a listener nor browser networking to guest bytecode.
package browserx11

import (
	"encoding/binary"
	"errors"
)

var xle = binary.LittleEndian

const (
	rootWindow uint32 = 0x100
	base       uint32 = 0x200000
	resMask    uint32 = 0x1fffff
	windowID   uint32 = base | 1
	gcID       uint32 = base | 2
	fontID     uint32 = base | 3
	rootVisual uint32 = 0x102
	inputMask         = 15 // KeyPress/KeyRelease/ButtonPress/ButtonRelease
)

type Rect struct {
	X, Y, W, H int
	Color      uint32
}

type Text struct {
	X, Y, W           int
	Label             string
	Color, Background uint32
}

type Frame struct {
	Title         string
	Width, Height int
	Rects         []Rect
	Text          Text
	Wire          uint32 // accepted X11 request count; independent of repaint count
}

// server is byte-oriented. It neither knows about the Java VM nor calls a
// guest callback. Browser compositor data comes solely from decoded X11.
type server struct {
	connected, created, mapped, gcReady, fontReady bool
	hasFocus                                       bool
	foreground, background                         uint32
	requestCount                                   uint32
	frame                                          Frame
	eventMask                                      uint32
}

func align(n int) int { return (n + 3) &^ 3 }

func (s *server) setup(h []byte) ([]byte, error) {
	if s.connected || len(h) != 12 || h[0] != 'l' || h[1] != 0 ||
		xle.Uint16(h[2:]) != 11 || xle.Uint16(h[4:]) != 0 ||
		xle.Uint16(h[6:]) != 0 || xle.Uint16(h[8:]) != 0 || xle.Uint16(h[10:]) != 0 {
		return nil, errors.New("X11 browser transport accepts only local X11 11.0 setup, without external credentials")
	}
	// Server setup reply: one 24-bit TrueColor screen, one BGRX pixmap format,
	// no extension negotiation, no configurable or externally supplied auth.
	vendor := "APKC-Minimal-X11"
	p := make([]byte, 8+32+align(len(vendor))+8+40+8+24)
	p[0], p[2] = 1, 11
	xle.PutUint16(p[6:], uint16((len(p)-8)/4))
	body := p[8:]
	xle.PutUint32(body, 1)
	xle.PutUint32(body[4:], base)
	xle.PutUint32(body[8:], resMask)
	xle.PutUint16(body[16:], uint16(len(vendor)))
	xle.PutUint16(body[18:], 256)
	body[20], body[21], body[24], body[25], body[26], body[27] = 1, 1, 32, 32, 8, 255
	copy(body[32:], vendor)
	f := body[32+align(len(vendor)):]
	f[0], f[1], f[2] = 24, 32, 32
	r := f[8:]
	xle.PutUint32(r, rootWindow)
	xle.PutUint32(r[4:], 0x101)
	xle.PutUint32(r[8:], 0xffffff)
	xle.PutUint16(r[20:], 1024)
	xle.PutUint16(r[22:], 1024)
	xle.PutUint16(r[24:], 270)
	xle.PutUint16(r[26:], 270)
	xle.PutUint16(r[28:], 1)
	xle.PutUint16(r[30:], 1)
	xle.PutUint32(r[32:], rootVisual)
	r[37], r[38], r[39] = 1, 24, 1
	d := r[40:]
	d[0], d[2] = 24, 1
	visual := d[8:]
	xle.PutUint32(visual, rootVisual)
	visual[4], visual[5] = 4, 8
	xle.PutUint16(visual[6:], 256)
	xle.PutUint32(visual[8:], 0xff0000)
	xle.PutUint32(visual[12:], 0x00ff00)
	xle.PutUint32(visual[16:], 0x0000ff)
	s.connected = true
	return p, nil
}

func printable(z []byte) bool {
	if len(z) > 160 {
		return false
	}
	for _, c := range z {
		if c < ' ' || c > '~' {
			return false
		}
	}
	return true
}

func (s *server) packet(p []byte) ([]byte, error) {
	if !s.connected || len(p) < 4 || len(p) > 1024 || len(p) != int(xle.Uint16(p[2:]))*4 || s.requestCount >= 32768 {
		return nil, errors.New("invalid or over-budget X11 core packet")
	}
	fail := func() ([]byte, error) { return nil, errors.New("unsupported or malformed X11 core request") }
	var reply []byte
	switch p[0] {
	case 1: // CreateWindow, one InputOutput with parent default depth/visual.
		if len(p) != 36 || p[1] != 0 || s.created || xle.Uint32(p[4:]) != windowID ||
			xle.Uint32(p[8:]) != rootWindow || xle.Uint16(p[12:]) != 0 || xle.Uint16(p[14:]) != 0 ||
			xle.Uint16(p[20:]) != 0 || xle.Uint16(p[22:]) != 1 || xle.Uint32(p[24:]) != 0 || xle.Uint32(p[28:]) != 1<<11 ||
			xle.Uint32(p[32:]) != inputMask {
			return fail()
		}
		w, h := int(xle.Uint16(p[16:])), int(xle.Uint16(p[18:]))
		if w < 64 || w > 1024 || h < 40 || h > 1024 {
			return fail()
		}
		s.created, s.eventMask = true, inputMask
		s.frame.Width, s.frame.Height = w, h
	case 8: // MapWindow
		if len(p) != 8 || !s.created || s.mapped || xle.Uint32(p[4:]) != windowID {
			return fail()
		}
		s.mapped = true
	case 18: // ChangeProperty / Replace WM_NAME, ASCII STRING / 8.
		if len(p) < 24 || p[1] != 0 || !s.created || xle.Uint32(p[4:]) != windowID ||
			xle.Uint32(p[8:]) != 39 || xle.Uint32(p[12:]) != 31 || p[16] != 8 {
			return fail()
		}
		n := xle.Uint32(p[20:])
		if n > 160 || len(p) != 24+align(int(n)) || !printable(p[24:24+int(n)]) {
			return fail()
		}
		s.frame.Title = string(p[24 : 24+int(n)])
	case 43: // GetInputFocus (reply is also the client's execution barrier).
		if len(p) != 4 {
			return fail()
		}
		reply = make([]byte, 32)
		reply[0] = 1
		xle.PutUint16(reply[2:], uint16(s.requestCount+1))
		if s.hasFocus {
			xle.PutUint32(reply[8:], windowID)
		}
	case 45: // OpenFont with one fixed server font.
		if len(p) != 16 || s.fontReady || xle.Uint32(p[4:]) != fontID || xle.Uint16(p[8:]) != 4 || string(p[12:]) != "6x13" {
			return fail()
		}
		s.fontReady = true
	case 55: // CreateGC
		if len(p) != 20 || !s.created || !s.fontReady || s.gcReady ||
			xle.Uint32(p[4:]) != gcID || xle.Uint32(p[8:]) != windowID ||
			xle.Uint32(p[12:]) != 1<<14 || xle.Uint32(p[16:]) != fontID {
			return fail()
		}
		s.gcReady = true
	case 56: // ChangeGC / foreground and background
		if len(p) != 20 || !s.gcReady || xle.Uint32(p[4:]) != gcID || xle.Uint32(p[8:]) != 1<<2|1<<3 {
			return fail()
		}
		fg, bg := xle.Uint32(p[12:]), xle.Uint32(p[16:])
		if fg > 0xffffff || bg > 0xffffff {
			return fail()
		}
		s.foreground, s.background = fg, bg
	case 61: // ClearArea / full window (no Expose selection in this profile).
		if len(p) != 16 || p[1] != 0 || !s.mapped || xle.Uint32(p[4:]) != windowID || xle.Uint64(p[8:]) != 0 {
			return fail()
		}
		s.frame.Rects = nil
		s.frame.Text = Text{}
	case 70: // PolyFillRectangle, one bounded rectangle per request.
		if len(p) != 20 || !s.mapped || !s.gcReady || xle.Uint32(p[4:]) != windowID ||
			xle.Uint32(p[8:]) != gcID || len(s.frame.Rects) >= 16 {
			return fail()
		}
		x, y := int(int16(xle.Uint16(p[12:]))), int(int16(xle.Uint16(p[14:])))
		w, h := int(xle.Uint16(p[16:])), int(xle.Uint16(p[18:]))
		if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > s.frame.Width || y+h > s.frame.Height {
			return fail()
		}
		s.frame.Rects = append(s.frame.Rects, Rect{x, y, w, h, s.foreground})
	case 76: // ImageText8, fixed-font printable ASCII.
		n := int(p[1])
		if len(p) != 16+align(n) || !s.mapped || !s.gcReady ||
			xle.Uint32(p[4:]) != windowID || xle.Uint32(p[8:]) != gcID || !printable(p[16:16+n]) {
			return fail()
		}
		x, y := int(int16(xle.Uint16(p[12:]))), int(int16(xle.Uint16(p[14:])))
		if x < 0 || y < 13 || x+n*6 > s.frame.Width || y >= s.frame.Height {
			return fail()
		}
		s.frame.Text = Text{x, y, n * 6, string(p[16 : 16+n]), s.foreground, s.background}
	default:
		return fail()
	}
	s.requestCount++
	s.frame.Wire = s.requestCount
	return reply, nil
}

// hostInput is called by the host compositor, not the Java guest. It emits
// the byte-accurate fixed X11 input-event record as a server would.
func (s *server) hostInput(typ, detail byte, x, y int) ([]byte, error) {
	if !s.mapped || typ < 2 || typ > 5 || s.eventMask&(1<<(typ-2)) == 0 ||
		x < -2048 || y < -2048 || x > 2048 || y > 2048 ||
		(typ <= 3 && detail != 36 && detail != 65 && !sliderKey(detail)) || (typ >= 4 && detail != 1) {
		return nil, errors.New("unsupported X11 host event")
	}
	ev := make([]byte, 32)
	ev[0], ev[1], ev[30] = typ, detail, 1
	xle.PutUint16(ev[2:], uint16(s.requestCount))
	xle.PutUint32(ev[8:], rootWindow)
	xle.PutUint32(ev[12:], windowID)
	xle.PutUint16(ev[20:], uint16(int16(x)))
	xle.PutUint16(ev[22:], uint16(int16(y)))
	xle.PutUint16(ev[24:], uint16(int16(x)))
	xle.PutUint16(ev[26:], uint16(int16(y)))
	if typ == 5 {
		xle.PutUint16(ev[28:], 1<<8) // Button1Mask just before release
	}
	return ev, nil
}
