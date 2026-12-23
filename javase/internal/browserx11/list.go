package browserx11

import (
	"errors"
	"github.com/Leonisaurov/apkc-emulador/javase"
)

func validListView(v javase.SwingView) bool {
	if !v.List || !v.Interactive || v.Combo || v.TextField || v.Slider || v.Checkbox || v.ListCount < 0 || int(v.ListCount) > len(v.ListItems) || v.ListIndex < -1 || v.ListIndex >= v.ListCount {
		return false
	}
	for i := int32(0); i < v.ListCount; i++ {
		if !javase.ValidSwingFieldText(v.ListItems[i]) {
			return false
		}
	}
	return true
}

// The listbox occupies the decoded rectangle, not the whole browser screen.
// UTF-8 row labels stay compositor data; the private core protocol only
// paints the placeholder rectangle and barrier, never fake input records.
func (s *Session) ListBounds() (Rect, bool) {
	if !s.v.List {
		return Rect{}, false
	}
	return s.nativeInputBounds()
}

func (s *Session) ListInput(n int32) (*Frame, error) {
	if !validListView(s.v) || n < 0 || n >= s.v.ListCount {
		return nil, errors.New("invalid X11 list selection")
	}
	if !s.server.hasFocus || n == s.v.ListIndex {
		return nil, nil
	}
	if s.generation >= 512 {
		return nil, errors.New("X11 preview action budget exhausted")
	}
	if s.vm == nil {
		return nil, errors.New("no Java X11 guest session")
	}
	next, err := s.vm.SelectList(n)
	if err != nil {
		return nil, err
	}
	if err = s.client.paint(next); err != nil {
		return nil, err
	}
	s.v = next
	s.generation++
	f := s.server.frame
	return &f, nil
}
