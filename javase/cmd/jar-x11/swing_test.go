//go:build !js && !wasip1

package main

import (
	"strings"
	"testing"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

func TestSwingBoundsAndClipping(t *testing.T) {
	w, h, r, err := swingSize(javase.SwingView{Button: "A", Title: "T"})
	if err != nil || w != 320 || h != 100 || !r.contains(160, 50) || r.contains(0, 0) {
		t.Fatalf("incorrect packed bounds: %d %d %v %v", w, h, r, err)
	}
	for _, v := range []javase.SwingView{
		{Width: 1025, Height: 480}, {Width: 320, Height: 32}, {Width: 0, Height: 1},
		{Title: "Escape\x1b"}, {Button: "GBA ñ"}, {Button: strings.Repeat("x", 161)},
	} {
		if _, _, _, e := swingSize(v); e == nil {
			t.Fatalf("accepted unsupported view %+v", v)
		}
	}
	if got := swingLabel("ABCDEFGHIJK", 48); got != "ABC..." {
		t.Fatalf("label did not clip at six characters: %q", got)
	}
}

func TestSwingInputNeedsMatchingEventAndWindow(t *testing.T) {
	x := xControl{window: 42, button: buttonRect{10, 10, 20, 10}}
	var keys [256]bool
	keys[25] = true
	e := func(typ, detail byte, w uint32, col, row uint16) [32]byte {
		var p [32]byte
		p[0], p[1], p[30] = typ, detail, 1
		le.PutUint32(p[12:], w)
		le.PutUint16(p[24:], col)
		le.PutUint16(p[26:], row)
		return p
	}
	var s inputState
	if s.activation(x, keys, e(5, 1, 42, 15, 15)) || s.activation(x, keys, e(4, 1, 42, 15, 15)) ||
		s.activation(x, keys, e(5, 1, 42, 0, 0)) || s.activation(x, keys, e(5, 1, 42, 15, 15)) {
		t.Fatal("activated on drag outside or unarmed button release")
	}
	if s.activation(x, keys, e(4, 1, 43, 15, 15)) || s.activation(x, keys, e(5, 1, 42, 15, 15)) ||
		s.activation(x, keys, e(4|128, 1, 42, 15, 15)) || s.activation(x, keys, e(5, 1, 42, 15, 15)) {
		t.Fatal("foreign window or synthetic SendEvent armed the action")
	}
	if s.activation(x, keys, e(4, 1, 42, 15, 15)) || !s.activation(x, keys, e(5, 1, 42, 15, 15)) ||
		s.activation(x, keys, e(5, 1, 42, 15, 15)) {
		t.Fatal("one gesture did not activate exactly once")
	}
	if s.activation(x, keys, e(2, 25, 42, 15, 15)) || s.activation(x, keys, e(3, 26, 42, 15, 15)) ||
		!s.activation(x, keys, e(3, 25, 42, 15, 15)) || s.activation(x, keys, e(3, 25, 42, 15, 15)) {
		t.Fatal("keyboard action failed to require a matching press and release")
	}
	s.activation(x, keys, e(2, 25, 42, 15, 15))
	var focus [32]byte
	focus[0] = 10
	le.PutUint32(focus[4:], 42)
	if s.activation(x, keys, focus) || s.activation(x, keys, e(3, 25, 42, 15, 15)) {
		t.Fatal("stale key release activated after focus loss")
	}
}
