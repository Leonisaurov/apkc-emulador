package javase

import (
	"errors"
	"io"
)

const (
	jFrame           = "javax/swing/JFrame"
	jButton          = "javax/swing/JButton"
	actionDescriptor = "(Ljava/awt/event/ActionEvent;)V"
	maxSwingText     = 160
)

// ErrNotSwing allows the browser to preserve the ordinary preview's diagnostic
// when a JAR does not declare the minimal Swing window type at all.
var ErrNotSwing = errors.New("no Swing JFrame in the entry class")

type SwingView struct {
	Title       string `json:"title"`
	Button      string `json:"button"`
	Interactive bool   `json:"interactive"`
	Width       int32  `json:"width"`
	Height      int32  `json:"height"`
}

// SwingSession runs one bounded, local-only window and one button. The host
// renders the snapshot; only guest bytecode chooses what a click does.
type SwingSession struct{ state swingState }

type swingState struct {
	SwingView
	windowAllocated, buttonAllocated                    bool
	windowReady, buttonReady, attached, packed, visible bool
	listener                                            *mainCode
}

func StartSwing(r io.ReaderAt, size int64) (*SwingSession, SwingView, error) {
	m, err := loadRunnable(r, size)
	if err != nil {
		return nil, SwingView{}, err
	}
	foundWindow := false
	for _, c := range m.pool {
		if c.tag == 7 && int(c.index) < len(m.pool) && m.pool[c.index].tag == 1 && m.pool[c.index].text == jFrame {
			foundWindow = true
			break
		}
	}
	if !foundWindow {
		return nil, SwingView{}, ErrNotSwing
	}
	s := &SwingSession{}
	if _, err := executeJava(m, maxSteps, nil, &s.state, value{kind: arguments}); err != nil {
		return nil, SwingView{}, err
	}
	if !s.state.visible || !s.state.attached {
		return nil, SwingView{}, errors.New("expected a visible Swing JFrame with one JButton")
	}
	return s, s.state.SwingView, nil
}

// Click runs the guest callback transactionally. A rejected handler does not
// publish any partial view, and the host can discard the session on error.
func (s *SwingSession) Click() (SwingView, error) {
	draft := s.state
	if draft.listener == nil {
		return SwingView{}, errors.New("no Swing button listener")
	}
	if _, err := executeJava(draft.listener, maxSteps, nil, &draft, value{kind: swingAction}); err != nil {
		return SwingView{}, err
	}
	s.state = draft
	return draft.SwingView, nil
}

func resolveListener(m *mainCode, i uint16, constantAt func(uint16) constant, utf func(uint16) string, member func(uint16, byte) symbol) *mainCode {
	const metafactory = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodHandle;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;"
	entry := constantAt(i)
	if entry.tag != 18 || int(entry.index) >= len(m.bootstraps) {
		return nil
	}
	sam := constantAt(entry.second)
	if sam.tag != 12 || utf(sam.index) != "actionPerformed" || utf(sam.second) != "()Ljava/awt/event/ActionListener;" {
		return nil
	}
	row := m.bootstraps[entry.index]
	if len(row) != 4 {
		return nil
	}
	bootstrap, a, impl, b := constantAt(row[0]), constantAt(row[1]), constantAt(row[2]), constantAt(row[3])
	if bootstrap.tag != 15 || bootstrap.word != 6 ||
		member(bootstrap.index, 10) != (symbol{"java/lang/invoke/LambdaMetafactory", "metafactory", metafactory}) ||
		a.tag != 16 || b.tag != 16 || utf(a.index) != actionDescriptor || utf(b.index) != actionDescriptor ||
		impl.tag != 15 || impl.word != 6 {
		return nil
	}
	sym := member(impl.index, 10)
	if sym.owner != m.owner || sym.descriptor != actionDescriptor {
		return nil
	}
	code := m.callbacks[sym.name]
	if code == nil || len(code.instructions) == 0 || len(code.instructions) > 8192 ||
		code.handlers != 0 || code.locals > 128 || code.stack > 128 {
		return nil
	}
	return code
}

func (s *swingState) allocate(owner string) (int, error) {
	switch owner {
	case jFrame:
		if !s.windowAllocated {
			s.windowAllocated = true
			return swingWindow, nil
		}
	case jButton:
		if !s.buttonAllocated {
			s.buttonAllocated = true
			return swingButton, nil
		}
	}
	return invalid, errors.New("only one JFrame and one JButton supported")
}

func (s *swingState) initialize(owner string, stack *operandStack) error {
	label := stack.pop(stringValue).text
	if owner == jFrame {
		stack.pop(swingWindow)
		if stack.bad || s.windowReady || len(label) > maxSwingText {
			return errors.New("invalid JFrame title or initialization")
		}
		s.Title, s.windowReady = label, true
	} else {
		stack.pop(swingButton)
		if stack.bad || s.buttonReady || len(label) > maxSwingText {
			return errors.New("invalid JButton text or initialization")
		}
		s.Button, s.buttonReady = label, true
	}
	return nil
}

func (s *swingState) call(ref symbol, stack *operandStack, clicking bool) (bool, error) {
	fail := errors.New("invalid call for the Swing preview window or action")
	switch ref {
	case (symbol{jFrame, "setDefaultCloseOperation", "(I)V"}):
		mode := stack.pop(integer).num
		stack.pop(swingWindow)
		if clicking || stack.bad || !s.windowReady || (mode != 2 && mode != 3) {
			return true, fail
		}
	case (symbol{jFrame, "add", "(Ljava/awt/Component;)Ljava/awt/Component;"}):
		button := stack.pop(swingButton)
		stack.pop(swingWindow)
		if clicking || stack.bad || !s.windowReady || !s.buttonReady || s.attached {
			return true, fail
		}
		s.attached = true
		stack.push(button)
	case (symbol{jFrame, "pack", "()V"}):
		stack.pop(swingWindow)
		if clicking || stack.bad || !s.attached {
			return true, fail
		}
		s.Width, s.Height, s.packed = 0, 0, true
	case (symbol{jFrame, "setSize", "(II)V"}):
		h, w := stack.pop(integer).num, stack.pop(integer).num
		stack.pop(swingWindow)
		if clicking || stack.bad || !s.windowReady || w < 1 || h < 1 || w > 1024 || h > 1024 {
			return true, fail
		}
		s.Width, s.Height, s.packed = w, h, true
	case (symbol{jFrame, "setVisible", "(Z)V"}):
		on := stack.pop(integer).num
		stack.pop(swingWindow)
		if clicking || stack.bad || !s.packed || on != 1 {
			return true, fail
		}
		s.visible = true
	case (symbol{jButton, "addActionListener", "(Ljava/awt/event/ActionListener;)V"}):
		listener := stack.pop(swingListener).callback
		stack.pop(swingButton)
		if clicking || stack.bad || !s.buttonReady || s.listener != nil || listener == nil {
			return true, fail
		}
		s.listener, s.Interactive = listener, true
	case (symbol{jButton, "getText", "()Ljava/lang/String;"}):
		stack.pop(swingButton)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		stack.push(value{kind: stringValue, text: s.Button})
	case (symbol{jButton, "setText", "(Ljava/lang/String;)V"}):
		label := stack.pop(stringValue).text
		stack.pop(swingButton)
		if stack.bad || !s.buttonReady || len(label) > maxSwingText {
			return true, fail
		}
		s.Button = label
	case (symbol{"java/awt/event/ActionEvent", "getSource", "()Ljava/lang/Object;"}):
		stack.pop(swingAction)
		if stack.bad || !clicking || !s.attached {
			return true, fail
		}
		stack.push(value{kind: swingButton})
	default:
		return false, nil
	}
	return true, nil
}
