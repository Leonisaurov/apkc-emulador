package javase

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComboBoundedModel(t *testing.T) {
	s := &SwingSession{state: swingState{SwingView: SwingView{Combo: true, Interactive: true, ComboIndex: -1}, buttonReady: true}}
	if !s.state.addComboItem("A") || !s.state.addComboItem("B") || !s.state.addComboItem("A") {
		t.Fatal("items")
	}
	if s.state.ComboIndex != 0 {
		t.Fatal("first selection")
	}
	for i := int32(3); i < maxComboItems; i++ {
		if !s.state.addComboItem("Z") {
			t.Fatal("bounded items")
		}
	}
	if s.state.addComboItem("overflow") || s.state.addComboItem(strings.Repeat("é", 81)) {
		t.Fatal("over limit")
	}
	for i, c := range []struct{ requested, want int32 }{{1, 1}, {2, 0}, {-1, -1}, {0, 0}} {
		v, err := s.SelectCombo(c.requested)
		if err != nil || v.ComboIndex != c.want {
			t.Fatalf("case %d %+v %v", i, v, err)
		}
	}
	if _, err := s.SelectCombo(-2); err == nil || s.state.ComboIndex != 0 {
		t.Fatal("invalid index")
	}
	if _, err := s.Click(); err == nil {
		t.Fatal("wrong action")
	}
	// Copy semantics: published snapshots and rejected callbacks cannot
	// mutate item storage or selection in the committed state.
	v, _ := s.SelectCombo(1)
	v.ComboItems[0] = "changed"
	if s.state.ComboItems[0] != "A" {
		t.Fatal("snapshot aliases state")
	}
	s.state.listener = &mainCode{instructions: []byte{0xff}, stack: 1, locals: 1}
	if _, err := s.SelectCombo(0); err == nil || s.state.ComboIndex != 1 {
		t.Fatal("rollback")
	}
}
func TestComboRealJAR(t *testing.T) {
	dir := os.Getenv("APKC_COMBO_JARS")
	if dir == "" {
		t.Skip("set APKC_COMBO_JARS")
	}
	load := func(n string) *SwingSession {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, n+".jar"))
		if err != nil {
			t.Fatal(err)
		}
		s, v, err := StartSwing(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		if !v.Combo || v.Checkbox || v.Slider || v.TextField || !v.Interactive {
			t.Fatalf("wrong control %+v", v)
		}
		return s
	}
	s := load("JavaPreviewCombo")
	if s.state.ComboIndex != 0 || s.state.ComboCount != 3 || s.state.ComboItems[1] != "Dos" {
		t.Fatal("initial")
	}
	for i, c := range []struct{ requested, want int32 }{{1, 1}, {2, 0}, {0, 1}, {1, 1}, {-1, -1}} {
		v, err := s.SelectCombo(c.requested)
		if err != nil || v.ComboIndex != c.want {
			t.Fatalf("case %d %+v %v", i, v, err)
		}
	}
	plain := load("JavaPreviewComboPlain")
	if plain.state.ComboIndex != -1 {
		t.Fatal("unselected")
	}
	if v, err := plain.SelectCombo(2); err != nil || v.ComboIndex != 0 {
		t.Fatalf("duplicate %+v %v", v, err)
	}
	bad := load("JavaPreviewComboRollback")
	if _, err := bad.SelectCombo(0); err == nil || bad.state.ComboIndex != 1 {
		t.Fatal("failed handler escaped")
	}
}
