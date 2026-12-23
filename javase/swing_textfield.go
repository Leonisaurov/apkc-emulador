package javase

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// ValidSwingFieldText accepts ordinary single-line input in the bounded profile. Newlines and control
// characters have a Document/filter policy not covered by this model; reject
// them rather than silently mutate or truncate the guest's text.
func ValidSwingFieldText(text string) bool {
	if len(text) > maxSwingText || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

func (s *swingState) initializeTextField(desc string, stack *operandStack) error {
	var text string
	var columns int32
	switch desc {
	case "()V":
	case "(I)V":
		columns = stack.pop(integer).num
	case "(Ljava/lang/String;)V":
		text = stack.pop(stringValue).text
	case "(Ljava/lang/String;I)V":
		columns = stack.pop(integer).num
		text = stack.pop(stringValue).text
	default:
		return errors.New("unsupported JTextField constructor")
	}
	stack.pop(swingTextField)
	if stack.bad || s.buttonReady || columns < 0 || columns > 80 || !ValidSwingFieldText(text) {
		return errors.New("invalid JTextField text or columns")
	}
	s.Text, s.Columns, s.buttonReady, s.Interactive = text, columns, true, true
	return nil
}

// EditText commits one host input edit without firing ActionListener.
// SubmitText represents Enter: ActionEvent's command is snapshotted before
// the callback, so its value stays unchanged if the listener edits the field.
// The guest may reject an event; neither input nor partial callback escapes.
func (s *SwingSession) EditText(text string, submit bool) (SwingView, error) {
	draft := s.state
	if !draft.TextField || !draft.Interactive || !draft.buttonReady || !ValidSwingFieldText(text) {
		return SwingView{}, errors.New("invalid JTextField input")
	}
	draft.Text = text
	if submit && draft.listener != nil {
		draft.actionText = text
		if _, err := executeJava(draft.listener, maxSteps, nil, &draft, value{kind: swingAction}); err != nil {
			return SwingView{}, err
		}
		draft.actionText = ""
	}
	s.state = draft
	return draft.SwingView, nil
}
