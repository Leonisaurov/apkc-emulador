package javase

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSliderBoundedModel(t *testing.T) {
	s := &SwingSession{state: swingState{SwingView: SwingView{Slider: true, Interactive: true, Minimum: -10, Maximum: 30, Value: 0}, buttonReady: true}}
	for i, want := range []int32{30, -10, -10, 7} {
		v, err := s.SetValue([]int32{40, -100, -10, 7}[i])
		if err != nil || v.Value != want {
			t.Fatalf("change: %+v %v", v, err)
		}
	}
	if _, err := s.Click(); err == nil {
		t.Fatal("slider accepted click")
	}
	s.state.listener = &mainCode{instructions: []byte{0xff}, stack: 1, locals: 1}
	if _, err := s.SetValue(8); err == nil || s.state.Value != 7 {
		t.Fatal("failed transaction escaped")
	}
	if v, err := s.SetValue(7); err != nil || v.Value != 7 {
		t.Fatal("no-op executed listener")
	}
	if _, err := (&SwingSession{}).SetValue(1); err == nil {
		t.Fatal("wrong control accepted")
	}
}

func TestSliderRealJAR(t *testing.T) {
	dir := os.Getenv("APKC_SLIDER_JARS")
	if dir == "" {
		t.Skip("set APKC_SLIDER_JARS to the compiled fixtures directory")
	}
	load := func(name string) *SwingSession {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name+".jar"))
		if err != nil {
			t.Fatal(err)
		}
		s, v, err := StartSwing(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		if !v.Slider || v.Checkbox || !v.Interactive {
			t.Fatalf("wrong initial control %+v", v)
		}
		return s
	}
	s := load("JavaPreviewSlider")
	if s.state.Value != 20 || s.state.Minimum != 0 || s.state.Maximum != 100 {
		t.Fatal("wrong initial value")
	}
	count := 0
	for i, want := range []int32{30, 80, 80, 79, 10, 10} {
		v, err := s.SetValue([]int32{30, 100, 80, 79, 0, 10}[i])
		if err != nil || v.Value != want {
			t.Fatalf("step %d: %+v %v", i, v, err)
		}
		count += 8 - s.state.changeBudget
		if count != []int{1, 3, 3, 4, 6, 6}[i] {
			t.Fatalf("step %d: callback count %d", i, count)
		}
	}
	bad := load("JavaPreviewSliderRollback")
	if _, err := bad.SetValue(60); err == nil || bad.state.Value != 50 {
		t.Fatalf("recursive rollback: %+v", bad.state)
	}
}
