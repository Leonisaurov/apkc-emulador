package browserx11

import (
	"bytes"
	"github.com/Leonisaurov/apkc-emulador/javase"
	"os"
	"path/filepath"
	"testing"
)

func TestComboPrivateX11(t *testing.T) {
	dir := os.Getenv("APKC_COMBO_JARS")
	if dir == "" {
		t.Skip("set APKC_COMBO_JARS")
	}
	load := func(name string) *Session {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name+".jar"))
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
		r, ok := s.ComboBounds()
		if !ok || len(f.Rects) != 3 || r != f.Rects[2] || f.Text.Label != "" {
			t.Fatalf("decoded combo geometry %+v %+v", r, f)
		}
		return s
	}
	s := load("JavaPreviewCombo")
	before := s.server.frame.Wire
	if f, err := s.ComboInput(1); err != nil || f != nil || s.View().ComboIndex != 0 || s.server.frame.Wire != before {
		t.Fatal("unfocused selection escaped")
	}
	if _, err := s.Input("focus", 0, 0); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"dn", "up", "enter-dn", "enter-up", "space-dn", "space-up", "left-dn", "left-up"} {
		if f, err := s.Input(k, 160, 50); err != nil || f != nil || s.View().ComboIndex != 0 || s.server.frame.Wire != before {
			t.Fatal("raw canvas gesture reached combo", k, err)
		}
	}
	for _, c := range []struct{ request, want int32 }{{1, 1}, {2, 0}} {
		wire := s.server.frame.Wire
		f, err := s.ComboInput(c.request)
		if err != nil || f == nil || s.View().ComboIndex != c.want || f.Wire-wire != 9 {
			t.Fatalf("selection %+v %v", s.View(), err)
		}
	}
	wire := s.server.frame.Wire
	// A same-index host change is a no-op. Calling the programmatic Java
	// setter on index 0 would trigger the fixture callback and select 1.
	if f, err := s.ComboInput(0); err != nil || f != nil || s.View().ComboIndex != 0 || s.server.frame.Wire != wire {
		t.Fatal("same-index host action fired")
	}
	if _, err := s.Input("blur", 0, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := s.ComboInput(1); err != nil || f != nil || s.View().ComboIndex != 0 || s.server.frame.Wire != wire {
		t.Fatal("blurred selection escaped")
	}
	for _, n := range []int32{-1, -2, 3, 16} {
		if _, err := s.ComboInput(n); err == nil {
			t.Fatal("invalid host index", n)
		}
	}
	plain := load("JavaPreviewComboPlain")
	if plain.View().ComboIndex != -1 || plain.View().ComboItems[0] != "A" || plain.View().ComboItems[1] != "B" {
		t.Fatal("empty selection")
	}
	plain.Input("focus", 0, 0)
	if f, err := plain.ComboInput(2); err != nil || f == nil || plain.View().ComboIndex != 0 {
		t.Fatalf("duplicate normalization %+v %v", plain.View(), err)
	}
	bad := load("JavaPreviewComboRollback")
	bad.Input("focus", 0, 0)
	wire = bad.server.frame.Wire
	if f, err := bad.ComboInput(0); err == nil || f != nil || bad.View().ComboIndex != 1 || bad.server.frame.Wire != wire {
		t.Fatal("failed callback escaped")
	}
	// The compositor validates UTF-8 before painting, independently of
	// classfile literal decoding.
	unicodeView := s.View()
	unicodeView.ComboItems[0] = "Árbol"
	unicodeView.ComboItems[1] = "日本語"
	unicodeSession, uf, err := New(nil, unicodeView)
	if err != nil || unicodeSession.View().ComboItems[0] != "Árbol" || unicodeSession.View().ComboItems[1] != "日本語" || uf.Text.Label != "" {
		t.Fatal("UTF-8 model boundary", err)
	}
	unicodeView.ComboItems[0] = string([]byte{0xff})
	if _, _, err := New(nil, unicodeView); err == nil {
		t.Fatal("invalid UTF-8 model accepted")
	}
	// A genuine Unicode constant JAR now traverses the shared JVM literal
	// decoder into the same bounded private X11 select model.
	unicodeGuest := load("JavaPreviewComboUnicode")
	if unicodeGuest.View().ComboItems[0] != "Árbol" || unicodeGuest.View().ComboItems[1] != "日本語🙂" || unicodeGuest.View().ComboItems[2] != "Árbol" {
		t.Fatalf("Unicode literal options %+v", unicodeGuest.View())
	}
	unicodeGuest.Input("focus", 0, 0)
	if f, err := unicodeGuest.ComboInput(1); err != nil || f == nil || unicodeGuest.View().ComboIndex != 1 {
		t.Fatal("Unicode option selection", err)
	}
	view := s.View()
	view.ComboCount = 99
	if _, _, err := New(nil, view); err == nil {
		t.Fatal("over-limit combo snapshot accepted")
	}
}
