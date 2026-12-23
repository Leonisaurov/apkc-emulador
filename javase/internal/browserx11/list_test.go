package browserx11

import (
	"bytes"
	"github.com/Leonisaurov/apkc-emulador/javase"
	"os"
	"path/filepath"
	"testing"
)

func TestListPrivateX11(t *testing.T) {
	dir := os.Getenv("APKC_LIST_JARS")
	if dir == "" {
		t.Skip("set APKC_LIST_JARS")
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
		r, ok := s.ListBounds()
		if !ok || len(f.Rects) != 3 || r != f.Rects[2] || f.Text.Label != "" || r.H < 44 {
			t.Fatalf("geometry %+v %+v", r, f)
		}
		return s
	}
	s := load("JavaPreviewList")
	wire := s.server.frame.Wire
	if f, e := s.ListInput(0); e != nil || f != nil || s.View().ListIndex != -1 || wire != s.server.frame.Wire {
		t.Fatal("unfocused input")
	}
	s.Input("focus", 0, 0)
	for _, k := range []string{"dn", "up", "enter-dn", "enter-up", "space-dn", "space-up", "left-dn", "left-up"} {
		if f, e := s.Input(k, 160, 50); e != nil || f != nil || wire != s.server.frame.Wire {
			t.Fatal("raw canvas input", k, e)
		}
	}
	for _, p := range [][2]int32{{0, 0}, {2, 1}} {
		w := s.server.frame.Wire
		f, e := s.ListInput(p[0])
		if e != nil || f == nil || s.View().ListIndex != p[1] || f.Wire-w != 9 {
			t.Fatal("selection", p, e)
		}
	}
	wire = s.server.frame.Wire
	if f, e := s.ListInput(1); e != nil || f != nil || wire != s.server.frame.Wire {
		t.Fatal("same index")
	}
	s.Input("blur", 0, 0)
	if f, e := s.ListInput(0); e != nil || f != nil || s.View().ListIndex != 1 || wire != s.server.frame.Wire {
		t.Fatal("blurred input")
	}
	for _, n := range []int32{-1, 3, 16} {
		if _, e := s.ListInput(n); e == nil {
			t.Fatal("invalid index", n)
		}
	}
	clear := load("JavaPreviewListClear")
	clear.Input("focus", 0, 0)
	if f, e := clear.ListInput(2); e != nil || f == nil || clear.View().ListIndex != -1 {
		t.Fatal("clear callback", e)
	}
	rollback := load("JavaPreviewListRollback")
	rollback.Input("focus", 0, 0)
	wire = rollback.server.frame.Wire
	if f, e := rollback.ListInput(1); e == nil || f != nil || rollback.View().ListIndex != 0 || wire != rollback.server.frame.Wire {
		t.Fatal("rollback escaped")
	}
	long := load("JavaPreviewListLong")
	long.Input("focus", 0, 0)
	if long.View().ListItems[1] != "日本語🙂" || long.View().ListCount != 16 {
		t.Fatal("Unicode rows")
	}
	if f, e := long.ListInput(15); e != nil || f == nil || long.View().ListIndex != 15 {
		t.Fatal("duplicate index", e)
	}
	bad := long.View()
	bad.ListItems[0] = string([]byte{0xff})
	if _, _, e := New(nil, bad); e == nil {
		t.Fatal("invalid UTF-8")
	}
	bad = long.View()
	bad.Width = 320
	bad.Height = 40
	if _, _, e := New(nil, bad); e == nil {
		t.Fatal("undersized list frame accepted")
	}
}
