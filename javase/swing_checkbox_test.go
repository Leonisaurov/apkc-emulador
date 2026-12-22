package javase

import "testing"

func TestCheckboxAtomicToggleAndTypeIsolation(t *testing.T) {
	s := &SwingSession{state: swingState{SwingView: SwingView{Checkbox: true, Interactive: true, Selected: true, Button: "On"}, buttonAllocated: true, buttonReady: true}}
	view, err := s.Click()
	if err != nil || view.Selected || view.DisplayLabel() != "[ ] On" {
		t.Fatalf("toggle: %+v %v", view, err)
	}
	view, err = s.Click()
	if err != nil || !view.Selected || view.DisplayLabel() != "[x] On" {
		t.Fatalf("toggle: %+v %v", view, err)
	}
	s.state.listener = &mainCode{instructions: []byte{0xff}, stack: 1, locals: 1}
	if _, err = s.Click(); err == nil || !s.state.Selected || s.state.Button != "On" {
		t.Fatalf("partial state escaped: %+v %v", s.state, err)
	}
	if _, err = s.state.allocate(jButton); err == nil {
		t.Fatal("accepted second control")
	}
	stack := operandStack{limit: 3}
	stack.push(value{kind: swingCheckbox})
	if handled, err := s.state.call(symbol{jButton, "getText", "()Ljava/lang/String;"}, &stack, false); !handled || err == nil {
		t.Fatal("accepted wrong receiver")
	}
	stack = operandStack{limit: 3}
	stack.push(value{kind: swingCheckbox})
	stack.push(value{kind: integer, num: 2})
	if _, err := s.state.call(symbol{jCheckbox, "setSelected", "(Z)V"}, &stack, false); err == nil || !s.state.Selected {
		t.Fatal("non-boolean selected changed state")
	}
}
