package javase

import "errors"

// A fixed array makes swingState and SwingView truly value snapshots:
// guest callbacks cannot mutate item storage of a previously committed view.
const maxComboItems = 16

func (s *swingState) initializeCombo(desc string, stack *operandStack) error {
	if desc != "()V" {
		return errors.New("unsupported JComboBox constructor")
	}
	stack.pop(swingCombo)
	if stack.bad || s.buttonReady {
		return errors.New("invalid JComboBox initialization")
	}
	s.ComboIndex = -1
	s.buttonReady, s.Interactive = true, true
	return nil
}

func (s *swingState) addComboItem(item string) bool {
	if s.ComboCount >= maxComboItems || !ValidSwingFieldText(item) {
		return false
	}
	s.ComboItems[s.ComboCount] = item
	s.ComboCount++
	if s.ComboCount == 1 {
		s.ComboIndex = 0
	}
	return true
}

// OpenJDK JComboBox.setSelectedIndex fires an ActionEvent even when the
// current index is requested. Its firingActionEvent flag suppresses a
// nested notification while allowing the nested model change.
func (s *swingState) setComboIndex(n int32) error {
	if n < -1 || n >= s.ComboCount {
		return errors.New("JComboBox index out of range")
	}
	// JComboBox.getSelectedIndex returns the first equal item even when
	// a later equal String was the requested entry.
	if n >= 0 {
		for i := int32(0); i < n; i++ {
			if s.ComboItems[i] == s.ComboItems[n] {
				n = i
				break
			}
		}
	}
	s.ComboIndex = n
	if s.listener == nil || s.comboFiring {
		return nil
	}
	s.comboFiring = true
	_, err := executeJava(s.listener, maxSteps, nil, s, value{kind: swingAction})
	s.comboFiring = false
	return err
}

func (s *SwingSession) SelectCombo(n int32) (SwingView, error) {
	draft := s.state
	if !draft.Combo || !draft.Interactive || !draft.buttonReady {
		return SwingView{}, errors.New("no interactive JComboBox")
	}
	draft.comboOnEDT = true
	if err := draft.setComboIndex(n); err != nil {
		return SwingView{}, err
	}
	s.state = draft
	return draft.SwingView, nil
}
