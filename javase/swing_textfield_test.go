package javase

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextFieldBoundedModel(t *testing.T) {
	s := &SwingSession{state: swingState{SwingView: SwingView{TextField: true, Interactive: true, Text: "initial", Columns: 12}, buttonReady: true}}
	for _, text := range []string{"", "hola", "edición", "🙂"} {
		v, err := s.EditText(text, false)
		if err != nil || v.Text != text {
			t.Fatalf("edit: %+v %v", v, err)
		}
	}
	for _, text := range []string{"\n", "\t", "bad\x00", strings.Repeat("é", 81), string([]byte{0xff})} {
		if _, err := s.EditText(text, false); err == nil || s.state.Text != "🙂" {
			t.Fatal("invalid edit escaped")
		}
	}
	if _, err := s.Click(); err == nil {
		t.Fatal("click accepted")
	}
	if _, err := s.SetValue(1); err == nil {
		t.Fatal("range accepted")
	}
	s.state.listener = &mainCode{instructions: []byte{0xff}, stack: 1, locals: 1}
	if _, err := s.EditText("submit", true); err == nil || s.state.Text != "🙂" {
		t.Fatal("failed submit escaped")
	}
	if v, err := s.EditText("edit", false); err != nil || v.Text != "edit" {
		t.Fatal("ordinary edit invoked action")
	}
}
func TestTextFieldRealJAR(t *testing.T) {
	dir := os.Getenv("APKC_TEXTFIELD_JARS")
	if dir == "" {
		t.Skip("set APKC_TEXTFIELD_JARS to compiled fixtures")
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
		if !v.TextField || !v.Interactive || v.Checkbox || v.Slider {
			t.Fatalf("wrong control %+v", v)
		}
		return s
	}
	s := load("JavaPreviewTextField")
	if s.state.Text != "inicio" || s.state.Columns != 12 {
		t.Fatal("wrong initial field")
	}
	if v, err := s.EditText("edición", false); err != nil || v.Text != "edición" {
		t.Fatalf("edit %+v %v", v, err)
	}
	for _, c := range []struct{ text, want string }{{"edición", "enviado:edición:mutado"}, {"", "enviado::mutado"}} {
		v, err := s.EditText(c.text, true)
		if err != nil || v.Text != c.want {
			t.Fatalf("submit %+v %v", v, err)
		}
	}
	plain := load("JavaPreviewTextFieldPlain")
	if plain.state.Text != "hola" || plain.state.Columns != 8 {
		t.Fatal("wrong initial plain field")
	}
	if v, err := plain.EditText("mundo", true); err != nil || v.Text != "mundo" {
		t.Fatalf("plain submit %+v %v", v, err)
	}
	bad := load("JavaPreviewTextFieldRollback")
	if _, err := bad.EditText("nueva", true); err == nil || bad.state.Text != "original" {
		t.Fatalf("rollback escaped %+v %v", bad.state, err)
	}
}
