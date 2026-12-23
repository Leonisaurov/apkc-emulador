package browserx11

import (
	"errors"
	"github.com/Leonisaurov/apkc-emulador/javase"
)

func validComboView(v javase.SwingView) bool {
	if !v.Combo || !v.Interactive || v.List || v.TextField || v.Slider || v.Checkbox ||
		v.ComboCount < 0 || int(v.ComboCount) > len(v.ComboItems) ||
		v.ComboIndex < -1 || v.ComboIndex >= v.ComboCount {
		return false
	}
	for i := int32(0); i < v.ComboCount; i++ {
		if !javase.ValidSwingFieldText(v.ComboItems[i]) {
			return false
		}
	}
	return true
}

// ComboBounds comes from the same decoded X11 interior used for JTextField.
// The Unicode option labels and native picker are local compositor data, not
// fake ImageText8 text, XIM, or an externally accessible X11 protocol.
func (s *Session) ComboBounds() (Rect, bool) {
	if !s.v.Combo {
		return Rect{}, false
	}
	return s.nativeInputBounds()
}

// ComboInput is the explicit local selector bridge. The select's native
// completed change may originate from keyboard, touch, or a system picker,
// so it carries a selected index rather than synthesizing unsupported X11
// key/button events. Raw canvas gestures never reach this route. Focus is
// required and selecting the currently committed row is a host no-op (unlike
// programmatic Java setSelectedIndex, which deliberately fires an event).
func (s *Session) ComboInput(n int32) (*Frame, error) {
	if !validComboView(s.v) || n < 0 || n >= s.v.ComboCount {
		return nil, errors.New("invalid X11 combo selection")
	}
	if !s.server.hasFocus || n == s.v.ComboIndex {
		return nil, nil
	}
	if s.generation >= 512 {
		return nil, errors.New("X11 preview action budget exhausted")
	}
	if s.vm == nil {
		return nil, errors.New("no Java X11 guest session")
	}
	next, err := s.vm.SelectCombo(n)
	if err != nil {
		return nil, err
	}
	if err := s.client.paint(next); err != nil {
		return nil, err
	}
	s.v = next
	s.generation++
	f := s.server.frame
	return &f, nil
}
