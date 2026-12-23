package browserx11

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

type rect struct{ x, y, w, h int }

func (r rect) contains(x, y int) bool { return x >= r.x && y >= r.y && x < r.x+r.w && y < r.y+r.h }

type client struct {
	send   func([]byte) ([]byte, error)
	serial uint16
	w, h   int
	button rect
	armed  bool
	slider bool
	field  bool
	key    byte
}

func (c *client) request(op, detail byte, length int, fill func([]byte)) ([]byte, error) {
	p := make([]byte, length)
	p[0], p[1] = op, detail
	xle.PutUint16(p[2:], uint16(length/4))
	if fill != nil {
		fill(p)
	}
	reply, err := c.send(p)
	if err != nil {
		return nil, fmt.Errorf("X11 core request %d: %w", op, err)
	}
	c.serial++
	return reply, nil
}
func (c *client) command(op, detail byte, length int, fill func([]byte)) error {
	reply, err := c.request(op, detail, length, fill)
	if err == nil && len(reply) != 0 {
		return errors.New("unexpected X11 core reply")
	}
	return err
}

func (c *client) init(v javase.SwingView) error {
	if !printable([]byte(v.Title)) || !printable([]byte(v.Button)) {
		return errors.New("X11 Swing requires bounded printable ASCII labels")
	}
	c.slider = v.Slider
	c.field = v.TextField || v.Combo || v.List
	c.w, c.h = int(v.Width), int(v.Height)
	if c.w == 0 && c.h == 0 {
		c.w, c.h = 320, 100
		if v.List {
			c.h = max(100, min(8, int(v.ListCount))*24+20)
		}
	}
	if c.w < 64 || c.h < 40 || c.w > 1024 || c.h > 1024 || v.List && c.h < 64 {
		return errors.New("invalid X11 Swing window size")
	}
	bw, bh := min(c.w-16, 992), min(c.h-16, 44)
	if v.List {
		bh = c.h - 16
	}
	c.button = rect{(c.w - bw) / 2, (c.h - bh) / 2, bw, bh}
	if err := c.command(1, 0, 36, func(p []byte) {
		xle.PutUint32(p[4:], windowID)
		xle.PutUint32(p[8:], rootWindow)
		xle.PutUint16(p[16:], uint16(c.w))
		xle.PutUint16(p[18:], uint16(c.h))
		xle.PutUint16(p[22:], 1)
		xle.PutUint32(p[28:], 1<<11)
		xle.PutUint32(p[32:], inputMask)
	}); err != nil {
		return err
	}
	if err := c.command(18, 0, 24+align(len(v.Title)), func(p []byte) {
		xle.PutUint32(p[4:], windowID)
		xle.PutUint32(p[8:], 39)
		xle.PutUint32(p[12:], 31)
		p[16] = 8
		xle.PutUint32(p[20:], uint32(len(v.Title)))
		copy(p[24:], v.Title)
	}); err != nil {
		return err
	}
	if err := c.command(45, 0, 16, func(p []byte) {
		xle.PutUint32(p[4:], fontID)
		xle.PutUint16(p[8:], 4)
		copy(p[12:], "6x13")
	}); err != nil {
		return err
	}
	if err := c.command(55, 0, 20, func(p []byte) {
		xle.PutUint32(p[4:], gcID)
		xle.PutUint32(p[8:], windowID)
		xle.PutUint32(p[12:], 1<<14)
		xle.PutUint32(p[16:], fontID)
	}); err != nil {
		return err
	}
	return c.command(8, 0, 8, func(p []byte) { xle.PutUint32(p[4:], windowID) })
}

func (c *client) color(fg, bg uint32) error {
	return c.command(56, 0, 20, func(p []byte) {
		xle.PutUint32(p[4:], gcID)
		xle.PutUint32(p[8:], 1<<2|1<<3)
		xle.PutUint32(p[12:], fg)
		xle.PutUint32(p[16:], bg)
	})
}

func (c *client) paintRect(r rect) error {
	return c.command(70, 0, 20, func(p []byte) {
		xle.PutUint32(p[4:], windowID)
		xle.PutUint32(p[8:], gcID)
		xle.PutUint16(p[12:], uint16(r.x))
		xle.PutUint16(p[14:], uint16(r.y))
		xle.PutUint16(p[16:], uint16(r.w))
		xle.PutUint16(p[18:], uint16(r.h))
	})
}

func (c *client) paint(v javase.SwingView) error {
	if !printable([]byte(v.Button)) {
		return errors.New("X11 cannot paint non-ASCII button text")
	}
	if err := c.command(61, 0, 16, func(p []byte) { xle.PutUint32(p[4:], windowID) }); err != nil {
		return err
	}
	if err := c.color(0x172333, 0x172333); err != nil {
		return err
	}
	if err := c.paintRect(rect{0, 0, c.w, c.h}); err != nil {
		return err
	}
	if c.field {
		if err := c.paintNativeInput(); err != nil {
			return err
		}
		return c.barrier()
	}
	if c.slider {
		if err := c.paintSlider(v); err != nil {
			return err
		}
		return c.barrier()
	}
	buttonColor := uint32(0x86bbfc)
	if !v.Interactive {
		buttonColor = 0xa0a7b1
	}
	if err := c.color(buttonColor, buttonColor); err != nil {
		return err
	}
	if err := c.paintRect(c.button); err != nil {
		return err
	}
	if err := c.color(0x101624, buttonColor); err != nil {
		return err
	}
	label := v.DisplayLabel()
	maxText := min(160, (c.button.w-12)/6)
	if len(label) > maxText {
		label = label[:maxText-3] + "..."
	}
	if err := c.command(76, byte(len(label)), 16+align(len(label)), func(p []byte) {
		xle.PutUint32(p[4:], windowID)
		xle.PutUint32(p[8:], gcID)
		xle.PutUint16(p[12:], uint16(c.button.x+(c.button.w-6*len(label))/2))
		xle.PutUint16(p[14:], uint16(c.button.y+c.button.h/2+4))
		copy(p[16:], label)
	}); err != nil {
		return err
	}
	return c.barrier()
}

// The field interior is decoded from the third X11 rectangle. The
// compositor overlays its native UTF-8 input there; ImageText8 retains its
// true ASCII semantics and is not misused as a Unicode drawing protocol.
func (c *client) paintNativeInput() error {
	if err := c.color(0x526070, 0x526070); err != nil {
		return err
	}
	if err := c.paintRect(c.button); err != nil {
		return err
	}
	inner := rect{c.button.x + 2, c.button.y + 2, c.button.w - 4, c.button.h - 4}
	if err := c.color(0xffffff, 0xffffff); err != nil {
		return err
	}
	if err := c.paintRect(inner); err != nil {
		return err
	}
	// An empty ImageText8 packet carries the baseline, not the field text.
	return c.command(76, 0, 16, func(p []byte) {
		xle.PutUint32(p[4:], windowID)
		xle.PutUint32(p[8:], gcID)
		xle.PutUint16(p[12:], uint16(inner.x))
		xle.PutUint16(p[14:], uint16(c.button.y+c.button.h/2+4))
	})
}

func (c *client) sliderBounds() (int, int) {
	return c.button.x + 6, c.button.x + c.button.w - 7
}
func (c *client) sliderValue(v javase.SwingView, x int) int32 {
	lo, hi := c.sliderBounds()
	x = max(lo, min(x, hi))
	span := int64(v.Maximum) - int64(v.Minimum)
	return int32(int64(v.Minimum) + (int64(x-lo)*span+int64(hi-lo)/2)/int64(hi-lo))
}
func (c *client) paintSlider(v javase.SwingView) error {
	lo, hi := c.sliderBounds()
	center := c.button.y + c.button.h/2
	span := int64(v.Maximum) - int64(v.Minimum)
	thumb := lo
	if span > 0 {
		thumb += int(((int64(v.Value)-int64(v.Minimum))*int64(hi-lo) + span/2) / span)
	}
	if err := c.color(0x526070, 0x526070); err != nil {
		return err
	}
	if err := c.paintRect(rect{lo, center - 2, hi - lo + 1, 4}); err != nil {
		return err
	}
	if err := c.color(0x86bbfc, 0x86bbfc); err != nil {
		return err
	}
	if err := c.paintRect(rect{thumb - 5, center - 8, 11, 16}); err != nil {
		return err
	}
	label := strconv.FormatInt(int64(v.Value), 10)
	if len(label)*6 > c.w-4 || c.h < 48 {
		label = ""
	}
	if err := c.color(0xe6edf3, 0x172333); err != nil {
		return err
	}
	return c.command(76, byte(len(label)), 16+align(len(label)), func(p []byte) {
		xle.PutUint32(p[4:], windowID)
		xle.PutUint32(p[8:], gcID)
		xle.PutUint16(p[12:], uint16((c.w-len(label)*6)/2))
		xle.PutUint16(p[14:], uint16(c.h-3))
		copy(p[16:], label)
	})
}
func (c *client) barrier() error {
	// Wait for a protocol reply before the compositor sees the frame.
	reply, err := c.request(43, 0, 4, nil)
	if err != nil {
		return err
	}
	if len(reply) != 32 || reply[0] != 1 || xle.Uint16(reply[2:]) != c.serial || xle.Uint32(reply[4:]) != 0 {
		return errors.New("X11 compositor barrier failed")
	}
	return nil
}

func (c *client) event(e []byte) bool {
	if len(e) != 32 || e[30] != 1 || xle.Uint32(e[8:]) != rootWindow || xle.Uint32(e[12:]) != windowID ||
		xle.Uint16(e[2:]) != c.serial {
		return false
	}
	inside := c.button.contains(int(int16(xle.Uint16(e[24:]))), int(int16(xle.Uint16(e[26:]))))
	switch e[0] {
	case 2:
		if ((!c.slider && (e[1] == 36 || e[1] == 65)) || (c.slider && sliderKey(e[1]))) && c.key == 0 {
			c.key = e[1]
		}
	case 3:
		if c.key != 0 && c.key == e[1] {
			c.key = 0
			return true
		}
	case 4:
		if e[1] == 1 {
			c.armed = inside
		}
	case 5:
		if e[1] == 1 {
			old := c.armed
			c.armed = false
			return old && (inside || c.slider)
		}
	}
	return false
}

type Session struct {
	server     *server
	client     *client
	vm         *javase.SwingSession
	v          javase.SwingView
	generation uint32
}

// New opens an in-process X11 client and display server. The server has no
// browser fetch or socket integration and never sees the Java JAR.
func New(vm *javase.SwingSession, v javase.SwingView) (*Session, Frame, error) {
	if v.List && !validListView(v) {
		return nil, Frame{}, errors.New("invalid JList X11 preview")
	}
	if v.Combo && !validComboView(v) {
		return nil, Frame{}, errors.New("invalid JComboBox X11 preview")
	}
	if v.TextField && (!v.Interactive || v.Checkbox || v.Slider || v.Columns < 0 || v.Columns > 80 || !javase.ValidSwingFieldText(v.Text)) {
		return nil, Frame{}, errors.New("invalid JTextField X11 preview")
	}
	if v.Slider && (!v.Interactive || v.Checkbox || v.Minimum > v.Value || v.Value > v.Maximum || int64(v.Maximum)-int64(v.Minimum) > 2147483647) {
		return nil, Frame{}, errors.New("invalid JSlider X11 preview range")
	}
	s := &server{}
	c := &client{send: s.packet}
	hello := make([]byte, 12)
	hello[0], hello[2] = 'l', 11
	p, err := s.setup(hello)
	if err != nil {
		return nil, Frame{}, err
	}
	if len(p) < 40 || p[0] != 1 || p[2] != 11 || int(xle.Uint16(p[6:]))*4 != len(p)-8 ||
		xle.Uint32(p[12:]) != base || xle.Uint32(p[16:]) != resMask {
		return nil, Frame{}, errors.New("unexpected local X11 setup reply")
	}
	if err := c.init(v); err != nil {
		return nil, Frame{}, err
	}
	if err := c.paint(v); err != nil {
		return nil, Frame{}, err
	}
	return &Session{server: s, client: c, vm: vm, v: v}, s.frame, nil
}

// Input passes host gestures through genuine X11 input response records, then
// invokes the Java callback only if the X client accepts a matching gesture.
func (s *Session) View() javase.SwingView { return s.v }

func sliderKey(detail byte) bool {
	return detail == 110 || detail == 113 || detail == 114 || detail == 115
}
func (s *Session) Input(kind string, x, y int) (*Frame, error) {
	var typ, detail byte
	switch kind {
	case "focus":
		s.server.hasFocus = true
		return nil, nil
	case "cancel":
		s.client.key, s.client.armed = 0, false
		return nil, nil
	case "blur":
		s.server.hasFocus = false
		s.client.key, s.client.armed = 0, false
		return nil, nil
	case "dn", "up":
		if s.v.TextField || s.v.Combo || s.v.List {
			return nil, nil
		}
		typ, detail = 4, 1
		if kind == "up" {
			typ = 5
		}
	case "enter-dn", "enter-up", "space-dn", "space-up":
		if s.v.TextField || s.v.Combo || s.v.List || s.v.Slider || s.v.Checkbox && (kind == "enter-dn" || kind == "enter-up") {
			return nil, nil
		}
		if !s.server.hasFocus {
			return nil, nil
		}
		typ, detail = 2, 36
		if kind == "enter-up" || kind == "space-up" {
			typ = 3
		}
		if kind == "space-dn" || kind == "space-up" {
			detail = 65
		}
	case "left-dn", "left-up", "right-dn", "right-up", "home-dn", "home-up", "end-dn", "end-up":
		if !s.v.Slider || !s.server.hasFocus {
			return nil, nil
		}
		typ = 2
		if kind[len(kind)-2:] == "up" {
			typ = 3
		}
		switch kind[:len(kind)-3] {
		case "left":
			detail = 113
		case "right":
			detail = 114
		case "home":
			detail = 110
		case "end":
			detail = 115
		}
	default:
		return nil, errors.New("unknown X11 host input")
	}
	e, err := s.server.hostInput(typ, detail, x, y)
	if err != nil {
		return nil, err
	}
	if !s.client.event(e) || !s.v.Interactive {
		return nil, nil
	}
	if s.generation >= 512 {
		return nil, errors.New("X11 preview action budget exhausted")
	}
	if s.vm == nil {
		return nil, errors.New("no Java X11 guest session")
	}
	var next javase.SwingView
	if s.v.Slider {
		requested := s.v.Value
		switch typ {
		case 5:
			requested = s.client.sliderValue(s.v, x)
		case 3:
			switch detail {
			case 110:
				requested = s.v.Minimum
			case 115:
				requested = s.v.Maximum
			case 113:
				if requested > s.v.Minimum {
					requested--
				}
			case 114:
				if requested < s.v.Maximum {
					requested++
				}
			}
		}
		if requested == s.v.Value {
			return nil, nil
		}
		next, err = s.vm.SetValue(requested)
	} else {
		next, err = s.vm.Click()
	}
	if err != nil {
		return nil, err
	}
	if err := s.client.paint(next); err != nil {
		return nil, err
	}
	s.generation++
	s.v = next
	f := s.server.frame
	return &f, nil
}
