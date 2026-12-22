package browserx11

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

// Fixed byte vectors, independent of client.request or the client-side
// encoders; hex explicitly records the X11 request sizes, IDs, and flags.
func vector(t *testing.T, hexWords string) []byte {
	t.Helper()
	p, e := hex.DecodeString(strings.Join(strings.Fields(hexWords), ""))
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestIndependentX11CoreVectors(t *testing.T) {
	s := server{}
	hello := vector(t, "6c00 0b00 0000 0000 0000 0000")
	reply, e := s.setup(hello)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(reply[:8], vector(t, "0100 0b00 0000 2000")) || !bytes.Equal(reply[12:20], vector(t, "00002000 ffff1f00")) {
		t.Fatalf("bad setup reply prefix: %x", reply[:20])
	}
	packets := []string{
		// CreateWindow 320x100 w/event mask. Window 0x200001; root 0x100.
		"0100 0900 01002000 00010000 00000000 40016400 00000100 00000000 00080000 0f000000",
		// WM_NAME title "X11!".
		"1200 0700 01002000 27000000 1f000000 08000000 04000000 58313121",
		// OpenFont 6x13 0x200003.
		"2d00 0400 03002000 04000000 36783133",
		// CreateGC with GCFont and drawable.
		"3700 0500 02002000 01002000 00400000 03002000",
		"0800 0200 01002000",
		// Foreground and background plus filling one 32x24 rectangle.
		"3800 0500 02002000 0c000000 33221700 00cc6600",
		"4600 0500 01002000 02002000 0a001400 20001800",
		// ImageText8 x=10 y=40, two chars.
		"4c02 0500 01002000 02002000 0a002800 4f4b0000",
	}
	for j, h := range packets {
		p := vector(t, h)
		for i := 0; i < len(p); i++ {
			if _, e = s.packet(p[:i]); e == nil {
				t.Fatalf("accepted truncated request %d at %d", j, i)
			}
			if s.requestCount != uint32(j) {
				t.Fatal("rejected request changed committed sequence")
			}
		}
		if got, e := s.packet(p); e != nil || got != nil {
			t.Fatalf("vector %d: %x %v", j, got, e)
		}
	}
	wantFrame := Frame{Title: "X11!", Width: 320, Height: 100, Rects: []Rect{{10, 20, 32, 24, 0x172233}}, Text: Text{10, 40, 12, "OK", 0x172233, 0x66cc00}, Wire: 8}
	got := s.frame
	if got.Title != wantFrame.Title || got.Width != wantFrame.Width || got.Height != wantFrame.Height ||
		len(got.Rects) != 1 || got.Rects[0] != wantFrame.Rects[0] || got.Text != wantFrame.Text || got.Wire != wantFrame.Wire {
		t.Fatalf("unexpected compositor snapshot: %+v", got)
	}
	ev, e := s.hostInput(5, 1, 24, 35)
	if e != nil || !bytes.Equal(ev, vector(t, "0501 0800 00000000 00010000 01002000 00000000 18002300 18002300 00010100")) {
		t.Fatalf("unexpected prerelease state/event window/coordinates: %x %v", ev, e)
	}
	if _, e = s.packet(vector(t, "7f00 0100")); e == nil {
		t.Fatal("unsupported opcode accepted")
	}
	if _, e = s.packet(vector(t, "0200 0100")); e == nil {
		t.Fatal("unimplemented mutator accepted")
	}
	if s.frame.Wire != 8 || s.frame.Text.Label != "OK" {
		t.Fatal("unsupported protocol mutated frame")
	}
	barrier, e := s.packet(vector(t, "2b00 0100"))
	if e != nil || !bytes.Equal(barrier[:12], vector(t, "0100 0900 00000000 00000000")) {
		t.Fatalf("unknown reply: %x %v", barrier, e)
	}
}

func TestLocalTransportRejectsAuthAndInvalidWindow(t *testing.T) {
	for _, h := range []string{"42000b000000000000000000", "6c000b000000120010000000", "6c000c000000000000000000"} {
		var s server
		if _, e := s.setup(vector(t, h)); e == nil || s.connected {
			t.Fatal("unsupported negotiation accepted")
		}
	}
	if _, _, e := New(nil, javase.SwingView{Width: 1025, Height: 100}); e == nil {
		t.Fatal("oversize window accepted")
	}
	if _, _, e := New(nil, javase.SwingView{Title: "bad\x00"}); e == nil {
		t.Fatal("non-ASCII X11 title accepted")
	}
	x, initial, e := New(nil, javase.SwingView{Title: "T", Button: "A", Interactive: true})
	if e != nil || initial.Wire != 13 {
		t.Fatalf("unexpected setup: %+v %v", initial, e)
	}
	for _, k := range []string{"enter-dn", "enter-up", "up", "dn", "blur", "up"} {
		if f, e := x.Input(k, 15, 30); f != nil || e != nil {
			t.Fatalf("invalid gesture %q activated: %+v %v", k, f, e)
		}
	}
	if _, e := x.Input("bogus", 0, 0); e == nil {
		t.Fatal("unknown input accepted")
	}
	if _, e := x.Input("dn", 5000, 0); e == nil {
		t.Fatal("unbounded coordinate accepted")
	}
}

func TestCheckboxX11PresentationAndEnter(t *testing.T) {
	x, f, err := New(nil, javase.SwingView{Title: "Choice", Button: "On", Checkbox: true, Selected: true, Interactive: true})
	if err != nil || f.Text.Label != "[x] On" || f.Wire != 13 {
		t.Fatalf("incorrect checkbox frame: %+v %v", f, err)
	}
	if _, err = x.Input("focus", 0, 0); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"enter-dn", "enter-up"} {
		if frame, err := x.Input(kind, 0, 0); err != nil || frame != nil {
			t.Fatalf("Enter unexpectedly activated checkbox: %v %v", frame, err)
		}
	}
	_, f, err = New(nil, javase.SwingView{Title: "Choice", Button: "Off", Checkbox: true, Interactive: true})
	if err != nil || f.Text.Label != "[ ] Off" {
		t.Fatalf("incorrect unselected frame: %+v %v", f, err)
	}
}
