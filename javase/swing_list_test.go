package javase

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestListRealJAR(t *testing.T) {
	dir := os.Getenv("APKC_LIST_JARS")
	if dir == "" {
		t.Skip("set APKC_LIST_JARS")
	}
	load := func(name string) (*SwingSession, SwingView, error) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name+".jar"))
		if err != nil {
			t.Fatal(err)
		}
		return StartSwing(bytes.NewReader(b), int64(len(b)))
	}
	s, v, err := load("JavaPreviewList")
	if err != nil || !v.List || v.ListIndex != -1 || v.ListCount != 3 || v.ListItems[0] != v.ListItems[2] {
		t.Fatalf("initial %+v %v", v, err)
	}
	for i, p := range [][2]int32{{0, 0}, {0, 0}, {2, 1}, {1, 1}, {0, 0}} {
		got, e := s.SelectList(p[0])
		if e != nil || got.ListIndex != p[1] {
			t.Fatalf("%d %+v %v", i, got, e)
		}
	}
	clear, v, err := load("JavaPreviewListClear")
	if err != nil || v.ListIndex != 1 {
		t.Fatalf("clear start %+v %v", v, err)
	}
	got, err := clear.SelectList(2)
	if err != nil || got.ListIndex != -1 {
		t.Fatalf("clear result %+v %v", got, err)
	}
	bad, v, err := load("JavaPreviewListRollback")
	if err != nil || v.ListIndex != 0 {
		t.Fatalf("rollback start %+v %v", v, err)
	}
	if _, err = bad.SelectList(1); err == nil || bad.state.ListIndex != 0 {
		t.Fatal("rollback escaped")
	}
	if _, err = bad.SelectList(-1); err == nil {
		t.Fatal("negative user index")
	}
	for _, name := range []string{"JavaPreviewListIncomplete", "JavaPreviewListArrayBounds", "JavaPreviewListArrayMutation"} {
		if _, _, err = load(name); err == nil {
			t.Fatalf("unsupported array fixture %s accepted", name)
		}
	}
}

func TestListModel(t *testing.T) {
	s := swingState{SwingView: SwingView{List: true, ListIndex: -1, ListCount: 3}, listSingle: true, listAnchor: -1}
	for _, n := range []int32{1, 1, 2, 0, -1, 99} {
		if err := s.setListIndex(n, false); err != nil {
			t.Fatal(err)
		}
	}
	if s.ListIndex != 0 || s.listAnchor != 0 {
		t.Fatal("invalid programmatic indices must be no-op")
	}
	if err := s.setListIndex(-1, true); err != nil || s.ListIndex != -1 || s.listAnchor != 0 {
		t.Fatal("clear must keep anchor")
	}
}
