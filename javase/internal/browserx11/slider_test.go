package browserx11

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

func TestSliderProtocolGeometry(t *testing.T) {
	v := javase.SwingView{Title: "Slider", Slider: true, Interactive: true, Minimum: -100, Maximum: 100, Value: 0}
	s, f, err := New(nil, v)
	if err != nil || len(f.Rects) != 3 || f.Text.Label != "0" {
		t.Fatalf("bad slider frame %+v %v", f, err)
	}
	lo, hi := s.client.sliderBounds()
	if got := s.client.sliderValue(v, lo-100); got != -100 {
		t.Fatalf("left clamp %d", got)
	}
	if got := s.client.sliderValue(v, hi+100); got != 100 {
		t.Fatalf("right clamp %d", got)
	}
	if got := s.client.sliderValue(v, (lo+hi)/2); got < -1 || got > 1 {
		t.Fatalf("midpoint %d", got)
	}
	if f.Rects[2].X+5 < (lo+hi)/2 || f.Rects[2].X+5 > (lo+hi)/2+1 {
		t.Fatalf("thumb not centered %+v", f.Rects[2])
	}
	if _, _, err = New(nil, javase.SwingView{Title: "Bad", Slider: true, Interactive: true, Minimum: 10, Maximum: 0, Value: 5}); err == nil {
		t.Fatal("accepted reversed range")
	}
	for _, k := range []string{"left-dn", "left-up", "up", "dn", "cancel", "up", "focus", "home-up"} {
		if next, err := s.Input(k, 160, 50); next != nil || err != nil {
			t.Fatalf("unpaired gesture %s: %v %v", k, next, err)
		}
	}
	ev, err := s.server.hostInput(2, 113, 0, 0)
	if err != nil || ev[0] != 2 || ev[1] != 113 {
		t.Fatalf("invalid left arrow record %x %v", ev, err)
	}
	if _, err = s.server.hostInput(2, 200, 0, 0); err == nil {
		t.Fatal("unsupported key accepted")
	}
}

func TestSliderPrivateProtocolRealJava(t *testing.T) {
	dir := os.Getenv("APKC_SLIDER_JARS")
	if dir == "" {
		t.Skip("compile Java fixtures and set APKC_SLIDER_JARS")
	}
	b, err := os.ReadFile(filepath.Join(dir, "JavaPreviewSlider.jar"))
	if err != nil {
		t.Fatal(err)
	}
	vm, v, err := javase.StartSwing(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := New(vm, v)
	if err != nil {
		t.Fatal(err)
	}
	input := func(k string, x, y int) (*Frame, error) { t.Helper(); return s.Input(k, x, y) }
	lo, hi := s.client.sliderBounds()
	if _, err = input("focus", 0, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := input("dn", lo, 50); f != nil || err != nil {
		t.Fatal("mousedown changed model")
	}
	if f, err := input("up", hi+30, 50); err != nil || f == nil || s.View().Value != 80 || f.Text.Label != "80" {
		t.Fatalf("pointer clamp/nested callback: %+v %v", f, err)
	}
	for _, step := range []struct {
		k    string
		want int32
	}{{"left", 79}, {"home", 10}, {"end", 80}} {
		if f, err := input(step.k+"-dn", 0, 0); f != nil || err != nil {
			t.Fatal("keydown changed model")
		}
		if f, err := input(step.k+"-up", 0, 0); err != nil || f == nil || s.View().Value != step.want {
			t.Fatalf("%s: %+v %v", step.k, f, err)
		}
	}
}
