//go:build !js && !wasip1

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

const protocol = "MIT-MAGIC-COOKIE-1"

var le = binary.LittleEndian

func readCookie(path string, display int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, errors.New("cannot read bounded Xauthority file")
	}
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	var cookie []byte
	for len(raw) != 0 {
		if len(raw) < 2 {
			return nil, errors.New("truncated Xauthority family")
		}
		family := binary.BigEndian.Uint16(raw)
		raw = raw[2:]
		var fields [4][]byte
		for i := range fields {
			if len(raw) < 2 {
				return nil, errors.New("truncated Xauthority field")
			}
			n := int(binary.BigEndian.Uint16(raw))
			raw = raw[2:]
			if n > len(raw) {
				return nil, errors.New("invalid Xauthority field")
			}
			fields[i], raw = raw[:n], raw[n:]
		}
		local := family == 0 && bytes.Equal(fields[0], []byte{127, 0, 0, 1}) ||
			family == 256 && string(fields[0]) == host
		if local && string(fields[1]) == strconv.Itoa(display) && string(fields[2]) == protocol && len(fields[3]) == 16 {
			if cookie != nil && !bytes.Equal(fields[3], cookie) {
				return nil, errors.New("ambiguous Xauthority cookies for local display")
			}
			cookie = fields[3]
		}
	}
	if cookie == nil {
		return nil, errors.New("no matching local MIT-MAGIC-COOKIE-1 record")
	}
	return cookie, nil
}

type setup struct {
	base, mask, root uint32
	maxWords         uint16
	minKey, maxKey   byte
}

func padded(n int) int { return (n + 3) &^ 3 }

// setupScreen accepts one deliberately narrow Xorg/Xvfb layout: the first
// screen's default TrueColor visual, with little-endian BGRX at depth 24.
func setupScreen(p []byte) (setup, error) {
	unsupported := errors.New("unsupported X11 pixel format or screen setup")
	if len(p) < 32 || p[20] == 0 || p[22] != 0 {
		return setup{}, unsupported
	}
	vstart := 32 + padded(int(le.Uint16(p[16:])))
	rstart := vstart + int(p[21])*8
	if len(p) < rstart+40 {
		return setup{}, unsupported
	}
	var bgrx bool
	for start := vstart; start < rstart; start += 8 {
		q := p[start:]
		if q[0] == 24 && q[1] == 32 && q[2] == 32 {
			bgrx = true
		}
	}
	r := p[rstart:]
	id := le.Uint32(r[32:])
	if !bgrx || r[38] != 24 {
		return setup{}, unsupported
	}
	q := r[40:]
	for i := 0; i < int(r[39]); i++ {
		if len(q) < 8 {
			return setup{}, unsupported
		}
		depth, n := q[0], int(le.Uint16(q[2:]))
		q = q[8:]
		if n > len(q)/24 {
			return setup{}, unsupported
		}
		for j := 0; j < n; j++ {
			v := q[j*24:]
			if depth == 24 && le.Uint32(v) == id && v[4] == 4 && le.Uint32(v[8:]) == 0xff0000 &&
				le.Uint32(v[12:]) == 0x00ff00 && le.Uint32(v[16:]) == 0x0000ff {
				return setup{le.Uint32(p[4:]), le.Uint32(p[8:]), le.Uint32(r), le.Uint16(p[18:]), p[26], p[27]}, nil
			}
		}
		q = q[n*24:]
	}
	return setup{}, unsupported
}

func handshake(conn net.Conn, cookie []byte) (setup, error) {
	if len(cookie) != 16 {
		return setup{}, errors.New("X11 requires a 16-byte local cookie")
	}
	req := make([]byte, 12+padded(len(protocol))+len(cookie))
	req[0] = 'l'
	le.PutUint16(req[2:], 11)
	le.PutUint16(req[6:], uint16(len(protocol)))
	le.PutUint16(req[8:], uint16(len(cookie)))
	copy(req[12:], protocol)
	copy(req[12+padded(len(protocol)):], cookie)
	if _, err := conn.Write(req); err != nil {
		return setup{}, err
	}
	var head [8]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return setup{}, err
	}
	if head[0] != 1 || le.Uint16(head[2:]) != 11 {
		return setup{}, errors.New("X11 setup rejected (check the display and its authentication)")
	}
	body := make([]byte, int(le.Uint16(head[6:]))*4)
	if _, err := io.ReadFull(conn, body); err != nil {
		return setup{}, err
	}
	return setupScreen(body)
}

type wire struct {
	c net.Conn
	n uint16
}

func (w *wire) send(op, detail byte, size int, put func([]byte)) error {
	p := make([]byte, size)
	p[0], p[1] = op, detail
	le.PutUint16(p[2:], uint16(size/4))
	if put != nil {
		put(p)
	}
	w.n++
	_, err := w.c.Write(p)
	return err
}

func (w *wire) barrier() error {
	if err := w.send(43, 0, 4, nil); err != nil { // GetInputFocus
		return err
	}
	for range 64 {
		var r [32]byte
		if _, err := io.ReadFull(w.c, r[:]); err != nil {
			return err
		}
		switch r[0] {
		case 0:
			return fmt.Errorf("X11 error %d on opcode %d (request %d)", r[1], r[10], le.Uint16(r[2:]))
		case 1:
			if le.Uint16(r[2:]) == w.n && le.Uint32(r[4:]) == 0 {
				return nil
			}
			return errors.New("unexpected X11 reply")
		case 35, 163:
			return errors.New("unexpected variable-length X11 event")
		}
	}
	return errors.New("too many X11 events during setup")
}

func present(display int, cookie []byte, f *javase.Frame) (net.Conn, uint32, error) {
	if display < 0 || display > 59535 || f == nil || f.Width < 1 || f.Width > 128 ||
		f.Height < 1 || f.Height > 128 || len(f.RGBA) != f.Width*f.Height*4 {
		return nil, 0, errors.New("invalid local display or framebuffer")
	}
	for i := 3; i < len(f.RGBA); i += 4 {
		if f.RGBA[i] != 255 {
			return nil, 0, errors.New("only opaque X11 frames are supported")
		}
	}
	conn, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(6000+display), 3*time.Second)
	if err != nil {
		return nil, 0, err
	}
	if err = conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		conn.Close()
		return nil, 0, err
	}
	id, err := upload(conn, cookie, f)
	if err != nil {
		conn.Close()
		return nil, 0, err
	}
	return conn, id, nil
}

func upload(c net.Conn, cookie []byte, f *javase.Frame) (uint32, error) {
	s, err := handshake(c, cookie)
	if err != nil {
		return 0, err
	}
	// Input is at most 64KiB and the application never enables BIG-REQUESTS.
	if s.base&s.mask != 0 || s.mask&3 != 3 || s.root == 0 || int(s.maxWords)*4 < 24+len(f.RGBA) {
		return 0, errors.New("unsupported X11 request or resource ID range")
	}
	pixmap, gc, window := s.base|1, s.base|2, s.base|3
	w := wire{c: c}
	if err := w.send(53, 24, 16, func(p []byte) { // CreatePixmap
		le.PutUint32(p[4:], pixmap)
		le.PutUint32(p[8:], s.root)
		le.PutUint16(p[12:], uint16(f.Width))
		le.PutUint16(p[14:], uint16(f.Height))
	}); err != nil {
		return 0, err
	}
	if err := w.send(55, 0, 16, func(p []byte) { // CreateGC
		le.PutUint32(p[4:], gc)
		le.PutUint32(p[8:], pixmap)
	}); err != nil {
		return 0, err
	}
	if err := w.send(72, 2, 24+len(f.RGBA), func(p []byte) { // PutImage (ZPixmap)
		le.PutUint32(p[4:], pixmap)
		le.PutUint32(p[8:], gc)
		le.PutUint16(p[12:], uint16(f.Width))
		le.PutUint16(p[14:], uint16(f.Height))
		p[21] = 24
		for i := 0; i < len(f.RGBA); i += 4 {
			p[24+i], p[25+i], p[26+i] = f.RGBA[i+2], f.RGBA[i+1], f.RGBA[i]
		}
	}); err != nil {
		return 0, err
	}
	if err := w.send(1, 0, 36, func(p []byte) { // CreateWindow, inherited depth/visual
		le.PutUint32(p[4:], window)
		le.PutUint32(p[8:], s.root)
		le.PutUint16(p[12:], 20)
		le.PutUint16(p[14:], 20)
		le.PutUint16(p[16:], uint16(f.Width))
		le.PutUint16(p[18:], uint16(f.Height))
		le.PutUint16(p[22:], 1) // InputOutput
		le.PutUint32(p[28:], 1) // CWBackPixmap
		le.PutUint32(p[32:], pixmap)
	}); err != nil {
		return 0, err
	}
	title := "APKC Java SE (X11 preview)"
	if err := w.send(18, 0, 24+padded(len(title)), func(p []byte) { // ChangeProperty / WM_NAME
		le.PutUint32(p[4:], window)
		le.PutUint32(p[8:], 39)  // WM_NAME
		le.PutUint32(p[12:], 31) // STRING
		p[16] = 8
		le.PutUint32(p[20:], uint32(len(title)))
		copy(p[24:], title)
	}); err != nil {
		return 0, err
	}
	if err := w.barrier(); err != nil {
		return 0, err
	}
	if err := w.send(8, 0, 8, func(p []byte) { le.PutUint32(p[4:], window) }); err != nil { // MapWindow
		return 0, err
	}
	if err := w.barrier(); err != nil {
		return 0, err
	}
	return window, nil
}
