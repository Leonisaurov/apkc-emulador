package javase

import "errors"

// Only one fully initialized, bounded String array in Swing setup. The
// reference is sealed on consumption by JList: post-construction mutation
// is outside this profile, rather than silently copying a mutable Java model.
type boundedStringArray struct {
	length  int32
	items   [maxComboItems]string
	present [maxComboItems]bool
	sealed  bool
}

func (s *swingState) initializeList(desc string, stack *operandStack) error {
	if desc != "([Ljava/lang/Object;)V" {
		return errors.New("unsupported JList constructor")
	}
	arr := stack.pop(stringArray).array
	stack.pop(swingList)
	if stack.bad || s.buttonReady || arr == nil || arr.sealed {
		return errors.New("invalid JList initialization")
	}
	for i := int32(0); i < arr.length; i++ {
		if !arr.present[i] {
			return errors.New("null JList item outside preview")
		}
	}
	arr.sealed = true
	s.ListCount, s.ListItems, s.ListIndex = arr.length, arr.items, -1
	s.listAnchor = -1
	s.buttonReady, s.Interactive = true, true
	return nil
}

// Single selection uses indices (duplicate strings remain distinct). OpenJDK
// retains anchor/lead when clearing, so the next selection event can span
// the former anchor as well as the newly selected row.
func (s *swingState) setListIndex(n int32, clear bool) error {
	if !s.listSingle {
		return errors.New("JList requires SINGLE_SELECTION")
	}
	if clear {
		n = -1
	} else if n == -1 || n >= s.ListCount {
		return nil
	} else if n < 0 {
		return errors.New("invalid JList index")
	}
	if n == s.ListIndex {
		return nil
	}
	first, last := n, n
	if clear {
		first, last = s.ListIndex, s.ListIndex
	} else {
		if s.listAnchor >= 0 && s.listAnchor < first {
			first = s.listAnchor
		}
		if s.listAnchor > last {
			last = s.listAnchor
		}
		s.listAnchor = n
	}
	s.ListIndex = n
	if s.listener != nil {
		if s.listBudget <= 0 {
			return errors.New("Swing list callback budget exceeded")
		}
		s.listBudget--
		_, err := executeJava(s.listener, maxSteps, nil, s, value{kind: swingListEvent, num: first, eventLast: last})
		return err
	}
	return nil
}

func (s *swingState) callList(ref symbol, stack *operandStack, callback bool) (bool, error) {
	fail := errors.New("invalid JList preview call")
	switch ref {
	case (symbol{jList, "setSelectionMode", "(I)V"}):
		mode := stack.pop(integer).num
		stack.pop(swingList)
		if stack.bad || !s.buttonReady || mode != 0 || callback || s.listener != nil || s.attached {
			return true, fail
		}
		s.listSingle = true
	case (symbol{jList, "addListSelectionListener", "(Ljavax/swing/event/ListSelectionListener;)V"}):
		l := stack.pop(swingListListener).callback
		stack.pop(swingList)
		if stack.bad || !s.listSingle || callback || s.listener != nil || l == nil {
			return true, fail
		}
		s.listener = l
	case (symbol{jList, "getSelectedIndex", "()I"}):
		stack.pop(swingList)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		stack.push(value{kind: integer, num: s.ListIndex})
	case (symbol{jList, "getSelectedValue", "()Ljava/lang/Object;"}):
		stack.pop(swingList)
		if stack.bad || !s.buttonReady || s.ListIndex < 0 {
			return true, fail
		}
		stack.push(value{kind: stringValue, text: s.ListItems[s.ListIndex]})
	case (symbol{jList, "setSelectedIndex", "(I)V"}), (symbol{jList, "clearSelection", "()V"}):
		n := int32(-1)
		if ref.name == "setSelectedIndex" {
			n = stack.pop(integer).num
		}
		stack.pop(swingList)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		if !callback {
			s.listOnEDT = s.changeOnEDT
		}
		return true, s.setListIndex(n, ref.name == "clearSelection")
	case (symbol{"javax/swing/event/ListSelectionEvent", "getSource", "()Ljava/lang/Object;"}):
		stack.pop(swingListEvent)
		if stack.bad || !callback || !s.List {
			return true, fail
		}
		stack.push(value{kind: swingList})
	case (symbol{"javax/swing/event/ListSelectionEvent", "getFirstIndex", "()I"}), (symbol{"javax/swing/event/ListSelectionEvent", "getLastIndex", "()I"}), (symbol{"javax/swing/event/ListSelectionEvent", "getValueIsAdjusting", "()Z"}):
		event := stack.pop(swingListEvent)
		if stack.bad || !callback || !s.List {
			return true, fail
		}
		n := int32(0)
		if ref.name == "getFirstIndex" {
			n = event.num
		} else if ref.name == "getLastIndex" {
			n = event.eventLast
		}
		stack.push(value{kind: integer, num: n})
	default:
		return false, nil
	}
	return true, nil
}

func (s *SwingSession) SelectList(n int32) (SwingView, error) {
	draft := s.state
	if !draft.List || !draft.Interactive || !draft.listSingle || n < 0 || n >= draft.ListCount {
		return SwingView{}, errors.New("invalid interactive JList selection")
	}
	draft.listOnEDT = true
	draft.listBudget = 8
	if err := draft.setListIndex(n, false); err != nil {
		return SwingView{}, err
	}
	s.state = draft
	return draft.SwingView, nil
}
