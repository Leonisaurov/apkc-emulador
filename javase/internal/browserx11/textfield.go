package browserx11

import (
	"errors"
	"github.com/Leonisaurov/apkc-emulador/javase"
)

// TextFieldBounds exposes only geometry that the local X11 server decoded
// from the rectangle requests. No user text or Java object is in the server.
func (s *Session) TextFieldBounds() (Rect, bool) {
	if !s.v.TextField {
		return Rect{}, false
	}
	return s.nativeInputBounds()
}

func (s *Session) nativeInputBounds() (Rect, bool) {
	if len(s.server.frame.Rects) != 3 {
		return Rect{}, false
	}
	r := s.server.frame.Rects[2]
	want := s.client.button
	if r.X != want.x+2 || r.Y != want.y+2 || r.W != want.w-4 || r.H != want.h-4 {
		return Rect{}, false
	}
	return r, true
}

// TextInput is the private compositor's explicit local UTF-8 text bridge,
// not XIM, a socket, an X11 extension or guest-supplied event data. A
// submitted edit must be focused and passes a matching Enter press/release
// through the same fixed X11 record path as other controls. Plain blur may
// commit a changed document but never fires an ActionListener. The whole
// EditText guest callback remains transactional.
func (s *Session) TextInput(text string, submit bool) (*Frame, error) {
	if !s.v.TextField || !s.v.Interactive || !javase.ValidSwingFieldText(text) {
		return nil, errors.New("invalid X11 text field input")
	}
	if !s.server.hasFocus {
		return nil, nil
	}
	if !submit && text == s.v.Text {
		return nil, nil
	}
	if s.generation >= 512 {
		return nil, errors.New("X11 preview action budget exhausted")
	}
	if s.vm == nil {
		return nil, errors.New("no Java X11 guest session")
	}
	if submit {
		s.client.key = 0
		down, err := s.server.hostInput(2, 36, 0, 0)
		if err != nil {
			return nil, err
		}
		if s.client.event(down) || s.client.key != 36 {
			return nil, errors.New("invalid X11 text field key press")
		}
		up, err := s.server.hostInput(3, 36, 0, 0)
		if err != nil {
			return nil, err
		}
		if !s.client.event(up) || s.client.key != 0 {
			return nil, errors.New("invalid X11 text field key release")
		}
	}
	next, err := s.vm.EditText(text, submit)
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
