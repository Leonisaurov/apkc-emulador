package browserx11

import (
	"bytes"
	"github.com/Leonisaurov/apkc-emulador/javase"
	"os"
	"path/filepath"
	"testing"
)

func TestTextFieldPrivateX11(t *testing.T) {
	dir := os.Getenv("APKC_TEXTFIELD_JARS")
	if dir == "" {
		t.Skip("set APKC_TEXTFIELD_JARS")
	}
	load := func(n string) *Session {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, n+".jar"))
		if err != nil {
			t.Fatal(err)
		}
		vm, v, err := javase.StartSwing(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		s, f, err := New(vm, v)
		if err != nil {
			t.Fatal(err)
		}
		r, ok := s.TextFieldBounds()
		if !ok || len(f.Rects) != 3 || r != f.Rects[2] || f.Text.Label != "" {
			t.Fatalf("X11 geometry %+v %+v", r, f)
		}
		return s
	}
	s := load("JavaPreviewTextField")
	if f, err := s.TextInput("unfocused", true); err != nil || f != nil || s.View().Text != "inicio" {
		t.Fatal("unfocused submit escaped")
	}
	if f, err := s.TextInput("unfocused", false); err != nil || f != nil || s.View().Text != "inicio" {
		t.Fatal("unfocused edit escaped")
	}
	if _, err := s.Input("focus", 0, 0); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"dn", "up", "enter-dn", "enter-up", "space-dn", "space-up"} {
		if f, err := s.Input(k, 160, 50); err != nil || f != nil {
			t.Fatal("ordinary canvas gesture reached field", k, err)
		}
	}
	before := s.server.frame.Wire
	if f, err := s.TextInput("edición", false); err != nil || f == nil || f.Wire <= before || s.View().Text != "edición" {
		t.Fatalf("edit %+v %v", s.View(), err)
	}
	if f, err := s.TextInput("edición", false); err != nil || f != nil {
		t.Fatal("same text should be no-op")
	}
	if f, err := s.TextInput("edición", true); err != nil || f == nil || s.View().Text != "enviado:edición:mutado" || s.client.key != 0 {
		t.Fatalf("submit %+v %v", s.View(), err)
	}
	if f, err := s.TextInput("", true); err != nil || f == nil || s.View().Text != "enviado::mutado" {
		t.Fatalf("empty submit %+v %v", s.View(), err)
	}
	if _, err := s.Input("blur", 0, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := s.TextInput("blurred", true); err != nil || f != nil || s.View().Text != "enviado::mutado" {
		t.Fatal("blurred submit escaped")
	}
	if _, err := s.TextInput("\n", false); err == nil {
		t.Fatal("control text accepted")
	}
	plain := load("JavaPreviewTextFieldPlain")
	plain.Input("focus", 0, 0)
	if f, err := plain.TextInput("🙂", true); err != nil || f == nil || plain.View().Text != "🙂" {
		t.Fatalf("UTF-8 bridge %+v %v", plain.View(), err)
	}
	bad := load("JavaPreviewTextFieldRollback")
	bad.Input("focus", 0, 0)
	wire := bad.server.frame.Wire
	if f, err := bad.TextInput("nueva", true); err == nil || f != nil || bad.View().Text != "original" || bad.server.frame.Wire != wire || bad.client.key != 0 {
		t.Fatal("failed transaction escaped")
	}
}
