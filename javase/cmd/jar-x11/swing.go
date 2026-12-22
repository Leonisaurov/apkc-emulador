//go:build !js && !wasip1

package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

// Bounds of the only button, relative to the X window rather than the desktop.
type buttonRect struct{ x, y, w, h int }

func (b buttonRect) contains(x, y int) bool {
	return x >= b.x && y >= b.y && x < b.x+b.w && y < b.y+b.h
}

func swingSize(v javase.SwingView) (int, int, buttonRect, error) {
	width, height := int(v.Width), int(v.Height)
	if width == 0 && height == 0 {
		width, height = 320, 100 // bounded host pack policy
	}
	if width < 64 || width > 1024 || height < 40 || height > 1024 || !printable(v.Title) || !printable(v.Button) {
		return 0, 0, buttonRect{}, errors.New("X11 Swing requires a 64×40–1024×1024 window and printable ASCII labels of up to 160 bytes")
	}
	bw, bh := min(width-16, 992), min(height-16, 44)
	return width, height, buttonRect{(width - bw) / 2, (height - bh) / 2, bw, bh}, nil
}

func printable(s string) bool {
	if len(s) > 160 {
		return false
	}
	for _, c := range []byte(s) {
		if c < ' ' || c > '~' {
			return false
		}
	}
	return true
}

func swingLabel(text string, width int) string {
	n := min(160, max(0, (width-12)/6)) // X server fixed 6x13 ASCII font
	if len(text) <= n {
		return text
	}
	if n >= 3 {
		return text[:n-3] + "..."
	}
	return text[:n]
}

type xControl struct {
	window, pixmap, gc, font uint32
	wmProtocols, wmDelete    uint32
	width, height            int
	button                   buttonRect
}

func (w *wire) reply() ([]byte, []byte, error) {
	var r [32]byte
	if _, err := io.ReadFull(w.c, r[:]); err != nil {
		return nil, nil, err
	}
	if r[0] == 0 {
		return nil, nil, fmt.Errorf("X11 error %d on opcode %d", r[1], r[10])
	}
	if r[0] != 1 || le.Uint16(r[2:]) != w.n || le.Uint32(r[4:]) > 4096 {
		return nil, nil, errors.New("unexpected X11 reply")
	}
	body := make([]byte, int(le.Uint32(r[4:]))*4)
	if _, err := io.ReadFull(w.c, body); err != nil {
		return nil, nil, err
	}
	return r[:], body, nil
}

func (w *wire) atom(name string) (uint32, error) {
	if err := w.send(16, 0, 8+padded(len(name)), func(p []byte) { // InternAtom
		le.PutUint16(p[4:], uint16(len(name)))
		copy(p[8:], name)
	}); err != nil {
		return 0, err
	}
	r, body, err := w.reply()
	if err != nil {
		return 0, err
	}
	if len(body) != 0 || le.Uint32(r[8:]) == 0 {
		return 0, errors.New("X11 window manager atom missing")
	}
	return le.Uint32(r[8:]), nil
}

func (w *wire) keyboard(s setup, checkbox bool) ([256]bool, error) {
	var keys [256]bool
	count := int(s.maxKey) - int(s.minKey) + 1
	if s.minKey < 8 || count < 1 || count > 248 {
		return keys, errors.New("invalid X11 keyboard range")
	}
	if err := w.send(101, 0, 8, func(p []byte) { // GetKeyboardMapping
		p[4], p[5] = s.minKey, byte(count)
	}); err != nil {
		return keys, err
	}
	r, body, err := w.reply()
	if err != nil {
		return keys, err
	}
	per := int(r[1])
	if per == 0 || len(body) != count*per*4 {
		return keys, errors.New("invalid X11 key symbol table")
	}
	for i := range count {
		switch le.Uint32(body[i*per*4:]) {
		case 0x20: // Space
			keys[int(s.minKey)+i] = true
		case 0xff0d, 0xff8d: // Return, KP_Enter
			keys[int(s.minKey)+i] = !checkbox
		}
	}
	return keys, nil
}

func (w *wire) prepareSwing(s setup, v javase.SwingView, x xControl) error {
	font := "6x13"
	if err := w.send(45, 0, 12+padded(len(font)), func(p []byte) { // OpenFont
		le.PutUint32(p[4:], x.font)
		le.PutUint16(p[8:], uint16(len(font)))
		copy(p[12:], font)
	}); err != nil {
		return err
	}
	if err := w.send(53, 24, 16, func(p []byte) { // CreatePixmap
		le.PutUint32(p[4:], x.pixmap)
		le.PutUint32(p[8:], s.root)
		le.PutUint16(p[12:], uint16(x.width))
		le.PutUint16(p[14:], uint16(x.height))
	}); err != nil {
		return err
	}
	if err := w.send(55, 0, 20, func(p []byte) { // CreateGC
		le.PutUint32(p[4:], x.gc)
		le.PutUint32(p[8:], x.pixmap)
		le.PutUint32(p[12:], 1<<14) // GCFont
		le.PutUint32(p[16:], x.font)
	}); err != nil {
		return err
	}
	if err := w.paint(x, v); err != nil {
		return err
	}
	if err := w.send(1, 0, 40, func(p []byte) { // CreateWindow
		le.PutUint32(p[4:], x.window)
		le.PutUint32(p[8:], s.root)
		le.PutUint16(p[12:], 20)
		le.PutUint16(p[14:], 20)
		le.PutUint16(p[16:], uint16(x.width))
		le.PutUint16(p[18:], uint16(x.height))
		le.PutUint16(p[22:], 1)
		le.PutUint32(p[28:], 1|1<<11) // CWBackPixmap + CWEventMask
		le.PutUint32(p[32:], x.pixmap)
		le.PutUint32(p[36:], 1|1<<1|1<<2|1<<3|1<<17|1<<21) // keys, buttons, structure, focus
	}); err != nil {
		return err
	}
	hints := make([]byte, 72)      // ICCCM XSizeHints, 18 32-bit elements
	le.PutUint32(hints, 1<<4|1<<5) // PMinSize | PMaxSize
	for _, slot := range []int{5, 7} {
		le.PutUint32(hints[4*slot:], uint32(x.width))
		le.PutUint32(hints[4*(slot+1):], uint32(x.height))
	}
	for _, name := range []struct {
		key, typ uint32
		value    []byte
		format   byte
	}{
		{39, 31, []byte(v.Title), 8},                             // WM_NAME / STRING
		{x.wmProtocols, 4, le.AppendUint32(nil, x.wmDelete), 32}, // WM_PROTOCOLS / ATOM
	} {
		if err := w.send(18, 0, 24+padded(len(name.value)), func(p []byte) {
			le.PutUint32(p[4:], x.window)
			le.PutUint32(p[8:], name.key)
			le.PutUint32(p[12:], name.typ)
			p[16] = name.format
			le.PutUint32(p[20:], uint32(len(name.value))*8/uint32(name.format))
			copy(p[24:], name.value)
		}); err != nil {
			return err
		}
	}
	return w.barrier()
}

func (w *wire) colors(x xControl, fg, bg uint32) error {
	return w.send(56, 0, 20, func(p []byte) { // ChangeGC
		le.PutUint32(p[4:], x.gc)
		le.PutUint32(p[8:], 1<<2|1<<3)
		le.PutUint32(p[12:], fg)
		le.PutUint32(p[16:], bg)
	})
}

func (w *wire) rect(x xControl, b buttonRect) error {
	return w.send(70, 0, 20, func(p []byte) { // PolyFillRectangle
		le.PutUint32(p[4:], x.pixmap)
		le.PutUint32(p[8:], x.gc)
		le.PutUint16(p[12:], uint16(b.x))
		le.PutUint16(p[14:], uint16(b.y))
		le.PutUint16(p[16:], uint16(b.w))
		le.PutUint16(p[18:], uint16(b.h))
	})
}

func (w *wire) paint(x xControl, v javase.SwingView) error {
	if !printable(v.Button) {
		return errors.New("X11 Swing cannot paint non-ASCII button text")
	}
	if err := w.colors(x, 0x172333, 0x172333); err != nil {
		return err
	}
	if err := w.rect(x, buttonRect{w: x.width, h: x.height}); err != nil {
		return err
	}
	buttonColor := uint32(0x86bbfc)
	if !v.Interactive {
		buttonColor = 0xa0a7b1
	}
	if err := w.colors(x, buttonColor, buttonColor); err != nil {
		return err
	}
	if err := w.rect(x, x.button); err != nil {
		return err
	}
	if err := w.colors(x, 0x101624, buttonColor); err != nil {
		return err
	}
	label := swingLabel(v.DisplayLabel(), x.button.w)
	return w.send(76, byte(len(label)), 16+padded(len(label)), func(p []byte) { // ImageText8
		le.PutUint32(p[4:], x.pixmap)
		le.PutUint32(p[8:], x.gc)
		le.PutUint16(p[12:], uint16(x.button.x+(x.button.w-6*len(label))/2))
		le.PutUint16(p[14:], uint16(x.button.y+x.button.h/2+4))
		copy(p[16:], label)
	})
}

func serveSwing(display int, cookie []byte, session *javase.SwingSession, v javase.SwingView, duration time.Duration) error {
	width, height, button, err := swingSize(v)
	if err != nil {
		return err
	}
	c, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(6000+display), 3*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}
	s, err := handshake(c, cookie)
	if err != nil {
		return err
	}
	if s.base&s.mask != 0 || s.mask&7 != 7 || s.root == 0 || s.maxWords < 64 {
		return errors.New("unsupported X11 Swing request or resource ID range")
	}
	w := wire{c: c}
	keys, err := w.keyboard(s, v.Checkbox)
	if err != nil {
		return err
	}
	x := xControl{window: s.base | 1, pixmap: s.base | 2, gc: s.base | 3, font: s.base | 4, width: width, height: height, button: button}
	if x.wmProtocols, err = w.atom("WM_PROTOCOLS"); err != nil {
		return err
	}
	if x.wmDelete, err = w.atom("WM_DELETE_WINDOW"); err != nil {
		return err
	}
	if err := w.prepareSwing(s, v, x); err != nil {
		return err
	}
	if err := w.send(8, 0, 8, func(p []byte) { le.PutUint32(p[4:], x.window) }); err != nil {
		return err
	}
	if err := w.barrier(); err != nil {
		return err
	}
	end := time.Now().Add(duration)
	if err := c.SetDeadline(end); err != nil {
		return err
	}
	fmt.Printf("X11 Swing window=0x%08x size=%dx%d label=%q\n", x.window, width, height, v.Button)
	var state inputState
	for sequence := 0; sequence < 16384; sequence++ {
		var e [32]byte
		if _, err = io.ReadFull(c, e[:]); err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return nil
			}
			return err
		}
		if e[0] == 0 {
			return fmt.Errorf("X11 Swing error %d on opcode %d", e[1], e[10])
		}
		if e[0]&127 == 35 || e[0] == 1 {
			return errors.New("unexpected non-core X11 event")
		}
		if e[0]&127 == 33 && e[1] == 32 && le.Uint32(e[4:]) == x.window &&
			le.Uint32(e[8:]) == x.wmProtocols && le.Uint32(e[12:]) == x.wmDelete ||
			e[0] == 17 && le.Uint32(e[8:]) == x.window {
			return nil
		}
		if !state.activation(x, keys, e) || !v.Interactive {
			continue
		}
		next, err := session.Click()
		if err != nil {
			return err // fail closed; no guest snapshot was published
		}
		if err := w.paint(x, next); err != nil {
			return err
		}
		if err := w.send(61, 0, 16, func(p []byte) { le.PutUint32(p[4:], x.window) }); err != nil { // ClearArea restores pixmap
			return err
		}
		v = next
		fmt.Printf("X11 Swing label=%q\n", v.Button)
	}
	return errors.New("X11 Swing event budget exhausted")
}

type inputState struct {
	armed bool
	key   byte
}

func (s *inputState) activation(x xControl, keys [256]bool, e [32]byte) bool {
	if e[0] == 10 && le.Uint32(e[4:]) == x.window { // FocusOut
		s.armed, s.key = false, 0
		return false
	}
	if e[0] < 2 || e[0] > 5 || e[30] != 1 || le.Uint32(e[12:]) != x.window {
		return false // no synthetic SendEvent activation and no foreign/same-screen mismatch
	}
	inside := x.button.contains(int(int16(le.Uint16(e[24:]))), int(int16(le.Uint16(e[26:]))))
	switch e[0] {
	case 2: // KeyPress
		if keys[e[1]] && s.key == 0 {
			s.key = e[1]
		}
	case 3: // KeyRelease
		if s.key != 0 && s.key == e[1] {
			s.key = 0
			return true
		}
	case 4: // ButtonPress
		if e[1] == 1 {
			s.armed = inside
		}
	case 5: // ButtonRelease
		if e[1] == 1 {
			armed := s.armed
			s.armed = false
			return armed && inside
		}
	}
	return false
}
