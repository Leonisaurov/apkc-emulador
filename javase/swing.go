package javase

import (
	"errors"
	"io"
)

const (
	jFrame             = "javax/swing/JFrame"
	jButton            = "javax/swing/JButton"
	jSlider            = "javax/swing/JSlider"
	jTextField         = "javax/swing/JTextField"
	jList              = "javax/swing/JList"
	listDescriptor     = "(Ljavax/swing/event/ListSelectionEvent;)V"
	jCombo             = "javax/swing/JComboBox"
	changeDescriptor   = "(Ljavax/swing/event/ChangeEvent;)V"
	jCheckbox          = "javax/swing/JCheckBox"
	actionDescriptor   = "(Ljava/awt/event/ActionEvent;)V"
	runnableDescriptor = "()V"
	swingUtilities     = "javax/swing/SwingUtilities"
	maxSwingText       = 160
)

// ErrNotSwing allows the browser to preserve the ordinary preview's diagnostic
// when a JAR does not declare the minimal Swing window type at all.
var ErrNotSwing = errors.New("no Swing JFrame in the entry class")

type SwingView struct {
	Title       string                `json:"title"`
	Button      string                `json:"button"`
	Interactive bool                  `json:"interactive"`
	Checkbox    bool                  `json:"checkbox"`
	Slider      bool                  `json:"slider"`
	TextField   bool                  `json:"textField"`
	List        bool                  `json:"list"`
	ListItems   [maxComboItems]string `json:"listItems"`
	ListCount   int32                 `json:"listCount"`
	ListIndex   int32                 `json:"listIndex"`
	Combo       bool                  `json:"combo"`
	ComboItems  [maxComboItems]string `json:"comboItems"`
	ComboCount  int32                 `json:"comboCount"`
	ComboIndex  int32                 `json:"comboIndex"`
	Text        string                `json:"text"`
	Columns     int32                 `json:"columns"`
	Minimum     int32                 `json:"minimum"`
	Maximum     int32                 `json:"maximum"`
	Value       int32                 `json:"value"`
	Selected    bool                  `json:"selected"`
	Width       int32                 `json:"width"`
	Height      int32                 `json:"height"`
}

// DisplayLabel is the fixed-font X11 presentation, separate from Java getText.
func (v SwingView) DisplayLabel() string {
	if !v.Checkbox {
		return v.Button
	}
	if v.Selected {
		return "[x] " + v.Button
	}
	return "[ ] " + v.Button
}

// SwingSession runs one bounded, local-only window and one control. The host
// renders the committed snapshot; the model and guest bytecode apply actions.
type SwingSession struct{ state swingState }

type swingState struct {
	SwingView
	windowAllocated, buttonAllocated                    bool
	windowReady, buttonReady, attached, packed, visible bool
	listener, startup                                   *mainCode
	changeBudget                                        int
	changeOnEDT                                         bool
	actionText                                          string
	comboFiring                                         bool
	comboOnEDT                                          bool
	arrayAllocated, listSingle, listOnEDT               bool
	listAnchor                                          int32
	listBudget                                          int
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
	s := &SwingSession{state: swingState{changeBudget: 8, listBudget: 8}}
	if _, err := executeJava(m, maxSteps, nil, &s.state, value{kind: arguments}); err != nil {
		return nil, SwingView{}, err
	}
	if s.state.startup != nil {
		s.state.changeOnEDT = true
		if _, err := executeJava(s.state.startup, maxSteps, nil, &s.state, value{kind: swingStartup}); err != nil {
			return nil, SwingView{}, err
		}
	}
	if !s.state.visible || !s.state.attached || s.state.List && !s.state.listSingle {
		return nil, SwingView{}, errors.New("expected a visible Swing JFrame with one JButton, JCheckBox, horizontal JSlider, JTextField or JComboBox or single-selection JList")
	}
	return s, s.state.SwingView, nil
}

// Click runs the guest callback transactionally. A rejected handler does not
// publish any partial view, and the host can discard the session on error.
func (s *SwingSession) Click() (SwingView, error) {
	draft := s.state
	if !draft.Interactive || draft.Slider || draft.TextField || draft.Combo || draft.List {
		return SwingView{}, errors.New("no interactive Swing control")
	}
	if draft.Checkbox {
		draft.Selected = !draft.Selected
	}
	if draft.listener != nil {
		if _, err := executeJava(draft.listener, maxSteps, nil, &draft, value{kind: swingAction}); err != nil {
			return SwingView{}, err
		}
	}
	s.state = draft
	return draft.SwingView, nil
}

// SetValue applies one complete user change to a draft, including any
// synchronous nested ChangeListener calls. No partial model can escape.
func (s *SwingSession) SetValue(n int32) (SwingView, error) {
	draft := s.state
	if !draft.Slider || !draft.Interactive {
		return SwingView{}, errors.New("no interactive JSlider")
	}
	draft.changeBudget = 8
	draft.changeOnEDT = true
	if err := draft.setSliderValue(n); err != nil {
		return SwingView{}, err
	}
	s.state = draft
	return draft.SwingView, nil
}

func (s *swingState) setSliderValue(n int32) error {
	if n < s.Minimum {
		n = s.Minimum
	}
	if n > s.Maximum {
		n = s.Maximum
	}
	if n == s.Value {
		return nil
	}
	s.Value = n
	if s.listener != nil {
		if s.changeBudget <= 0 {
			return errors.New("Swing change callback budget exceeded")
		}
		s.changeBudget--
		if _, err := executeJava(s.listener, maxSteps, nil, s, value{kind: swingChange}); err != nil {
			return err
		}
	}
	return nil
}

func resolveSwingTask(m *mainCode, i uint16, constantAt func(uint16) constant, utf func(uint16) string, member func(uint16, byte) symbol) value {
	if m.entry != nil {
		m = m.entry
	}
	const metafactory = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodHandle;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;"
	entry := constantAt(i)
	if entry.tag != 18 || int(entry.index) >= len(m.bootstraps) {
		return value{}
	}
	sam := constantAt(entry.second)
	if sam.tag != 12 {
		return value{}
	}
	var descriptor string
	var kind int
	switch {
	case utf(sam.index) == "actionPerformed" && utf(sam.second) == "()Ljava/awt/event/ActionListener;":
		descriptor, kind = actionDescriptor, swingListener
	case utf(sam.index) == "valueChanged" && utf(sam.second) == "()Ljavax/swing/event/ListSelectionListener;":
		descriptor, kind = listDescriptor, swingListListener
	case utf(sam.index) == "stateChanged" && utf(sam.second) == "()Ljavax/swing/event/ChangeListener;":
		descriptor, kind = changeDescriptor, swingChangeListener
	case utf(sam.index) == "run" && utf(sam.second) == "()Ljava/lang/Runnable;":
		descriptor, kind = runnableDescriptor, swingRunnable
	default:
		return value{}
	}
	row := m.bootstraps[entry.index]
	if len(row) != 4 {
		return value{}
	}
	bootstrap, a, impl, b := constantAt(row[0]), constantAt(row[1]), constantAt(row[2]), constantAt(row[3])
	if bootstrap.tag != 15 || bootstrap.word != 6 ||
		member(bootstrap.index, 10) != (symbol{"java/lang/invoke/LambdaMetafactory", "metafactory", metafactory}) ||
		a.tag != 16 || b.tag != 16 || utf(a.index) != descriptor || utf(b.index) != descriptor ||
		impl.tag != 15 || impl.word != 6 {
		return value{}
	}
	sym := member(impl.index, 10)
	if sym.owner != m.owner || sym.descriptor != descriptor {
		return value{}
	}
	code := m.callbacks[sym.name+sym.descriptor]
	if code == nil || len(code.instructions) == 0 || len(code.instructions) > 8192 ||
		code.handlers != 0 || code.locals > 128 || code.stack > 128 {
		return value{}
	}
	return value{kind: kind, callback: code}
}

func (s *swingState) allocate(owner string) (int, error) {
	switch owner {
	case jFrame:
		if !s.windowAllocated {
			s.windowAllocated = true
			return swingWindow, nil
		}
	case jButton, jCheckbox, jSlider, jTextField, jCombo, jList:
		if !s.buttonAllocated {
			s.buttonAllocated = true
			s.Checkbox = owner == jCheckbox
			s.Slider = owner == jSlider
			s.TextField = owner == jTextField
			s.Combo = owner == jCombo
			s.List = owner == jList
			return s.controlKind(), nil
		}
	}
	return invalid, errors.New("only one JFrame and one JButton, JCheckBox, horizontal JSlider, JTextField or JComboBox supported")
}

func (s *swingState) controlKind() int {
	if s.List {
		return swingList
	}
	if s.Slider {
		return swingSlider
	}
	if s.TextField {
		return swingTextField
	}
	if s.Combo {
		return swingCombo
	}
	if s.Checkbox {
		return swingCheckbox
	}
	return swingButton
}

func (s *swingState) initialize(owner string, selected bool, stack *operandStack) error {
	initial := int32(0)
	if selected {
		initial = stack.pop(integer).num
	}
	label := stack.pop(stringValue).text
	if owner == jFrame {
		stack.pop(swingWindow)
		if stack.bad || s.windowReady || len(label) > maxSwingText {
			return errors.New("invalid JFrame title or initialization")
		}
		s.Title, s.windowReady = label, true
	} else {
		if owner == jCheckbox {
			stack.pop(swingCheckbox)
		} else {
			stack.pop(swingButton)
		}
		if stack.bad || s.buttonReady || len(label) > maxSwingText || initial < 0 || initial > 1 {
			return errors.New("invalid Swing control text or initialization")
		}
		s.Button, s.buttonReady = label, true
		s.Selected = initial == 1
		s.Interactive = s.Checkbox
	}
	return nil
}

func (s *swingState) initializeSlider(desc string, stack *operandStack) error {
	min, max, n := int32(0), int32(100), int32(50)
	switch desc {
	case "()V":
	case "(II)V":
		max, min = stack.pop(integer).num, stack.pop(integer).num
		n = (min + max) / 2
	case "(III)V":
		n, max, min = stack.pop(integer).num, stack.pop(integer).num, stack.pop(integer).num
	default:
		return errors.New("unsupported JSlider constructor")
	}
	stack.pop(swingSlider)
	if stack.bad || s.buttonReady || min > max || int64(max)-int64(min) > 2147483647 || n < min || n > max {
		return errors.New("invalid JSlider initialization")
	}
	s.Minimum, s.Maximum, s.Value = min, max, n
	s.buttonReady, s.Interactive = true, true
	return nil
}

func (s *swingState) callStatic(ref symbol, stack *operandStack, origin int) error {
	switch ref {
	case (symbol{swingUtilities, "invokeLater", "(Ljava/lang/Runnable;)V"}):
		task := stack.pop(swingRunnable).callback
		if stack.bad || task == nil || origin != arguments || s.startup != nil || s.windowAllocated || s.buttonAllocated {
			return errors.New("only one Swing invokeLater startup task from main is supported")
		}
		s.startup = task
	case (symbol{swingUtilities, "isEventDispatchThread", "()Z"}):
		n := int32(0)
		if origin == swingStartup || origin == swingAction && (!s.Combo || s.comboOnEDT) || origin == swingChange && s.changeOnEDT || origin == swingListEvent && s.listOnEDT {
			n = 1
		}
		stack.push(value{kind: integer, num: n})
	default:
		return errors.New("static method outside Swing preview profile")
	}
	return nil
}

func (s *swingState) call(ref symbol, stack *operandStack, clicking bool) (bool, error) {
	fail := errors.New("invalid call for the Swing preview window or action")
	if (ref.owner == jButton && (s.Checkbox || s.Slider || s.TextField || s.Combo || s.List)) || (ref.owner == jCheckbox && !s.Checkbox) || (ref.owner == jSlider && !s.Slider) || (ref.owner == jTextField && !s.TextField) || (ref.owner == jCombo && !s.Combo) || (ref.owner == jList && !s.List) {
		return true, fail
	}
	if handled, err := s.callList(ref, stack, clicking); handled {
		return true, err
	}
	switch ref {
	case (symbol{jCombo, "addItem", "(Ljava/lang/Object;)V"}):
		item := stack.pop(stringValue).text
		stack.pop(swingCombo)
		if stack.bad || clicking || !s.buttonReady || s.listener != nil || s.attached || !s.addComboItem(item) {
			return true, fail
		}
	case (symbol{jCombo, "getItemCount", "()I"}), (symbol{jCombo, "getSelectedIndex", "()I"}):
		stack.pop(swingCombo)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		n := s.ComboCount
		if ref.name == "getSelectedIndex" {
			n = s.ComboIndex
		}
		stack.push(value{kind: integer, num: n})
	case (symbol{jCombo, "getItemAt", "(I)Ljava/lang/Object;"}), (symbol{jCombo, "getSelectedItem", "()Ljava/lang/Object;"}):
		n := s.ComboIndex
		if ref.name == "getItemAt" {
			n = stack.pop(integer).num
		}
		stack.pop(swingCombo)
		// The console profile does not model null object values yet.
		if stack.bad || !s.buttonReady || n < 0 || n >= s.ComboCount {
			return true, fail
		}
		stack.push(value{kind: stringValue, text: s.ComboItems[n]})
	case (symbol{jCombo, "setSelectedIndex", "(I)V"}):
		n := stack.pop(integer).num
		stack.pop(swingCombo)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		if !s.comboFiring {
			s.comboOnEDT = s.changeOnEDT
		}
		if err := s.setComboIndex(n); err != nil {
			return true, err
		}
	case (symbol{jFrame, "setDefaultCloseOperation", "(I)V"}):
		mode := stack.pop(integer).num
		stack.pop(swingWindow)
		if clicking || stack.bad || !s.windowReady || (mode != 2 && mode != 3) {
			return true, fail
		}
	case (symbol{jFrame, "add", "(Ljava/awt/Component;)Ljava/awt/Component;"}):
		button := stack.pop(s.controlKind())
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
	case (symbol{jButton, "addActionListener", "(Ljava/awt/event/ActionListener;)V"}), (symbol{jCheckbox, "addActionListener", "(Ljava/awt/event/ActionListener;)V"}), (symbol{jTextField, "addActionListener", "(Ljava/awt/event/ActionListener;)V"}), (symbol{jCombo, "addActionListener", "(Ljava/awt/event/ActionListener;)V"}):
		listener := stack.pop(swingListener).callback
		stack.pop(s.controlKind())
		if clicking || stack.bad || !s.buttonReady || s.listener != nil || listener == nil {
			return true, fail
		}
		s.listener, s.Interactive = listener, true
	case (symbol{jButton, "getText", "()Ljava/lang/String;"}), (symbol{jCheckbox, "getText", "()Ljava/lang/String;"}):
		stack.pop(s.controlKind())
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		stack.push(value{kind: stringValue, text: s.Button})
	case (symbol{jButton, "setText", "(Ljava/lang/String;)V"}), (symbol{jCheckbox, "setText", "(Ljava/lang/String;)V"}):
		label := stack.pop(stringValue).text
		stack.pop(s.controlKind())
		if stack.bad || !s.buttonReady || len(label) > maxSwingText {
			return true, fail
		}
		s.Button = label
	case (symbol{jCheckbox, "isSelected", "()Z"}):
		stack.pop(swingCheckbox)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		n := int32(0)
		if s.Selected {
			n = 1
		}
		stack.push(value{kind: integer, num: n})
	case (symbol{jCheckbox, "setSelected", "(Z)V"}):
		on := stack.pop(integer).num
		stack.pop(swingCheckbox)
		if stack.bad || !s.buttonReady || on < 0 || on > 1 {
			return true, fail
		}
		s.Selected = on == 1
	case (symbol{jSlider, "addChangeListener", "(Ljavax/swing/event/ChangeListener;)V"}):
		listener := stack.pop(swingChangeListener).callback
		stack.pop(swingSlider)
		if clicking || stack.bad || !s.buttonReady || s.listener != nil || listener == nil {
			return true, fail
		}
		s.listener = listener
	case (symbol{jSlider, "getValue", "()I"}), (symbol{jSlider, "getMinimum", "()I"}), (symbol{jSlider, "getMaximum", "()I"}), (symbol{jSlider, "getValueIsAdjusting", "()Z"}):
		stack.pop(swingSlider)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		var n int32
		switch ref.name {
		case "getValue":
			n = s.Value
		case "getMinimum":
			n = s.Minimum
		case "getMaximum":
			n = s.Maximum
		}
		stack.push(value{kind: integer, num: n})
	case (symbol{jSlider, "setValue", "(I)V"}):
		n := stack.pop(integer).num
		stack.pop(swingSlider)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		if err := s.setSliderValue(n); err != nil {
			return true, err
		}
	case (symbol{"javax/swing/event/ChangeEvent", "getSource", "()Ljava/lang/Object;"}):
		stack.pop(swingChange)
		if stack.bad || !clicking || !s.Slider {
			return true, fail
		}
		stack.push(value{kind: swingSlider})
	case (symbol{jTextField, "getText", "()Ljava/lang/String;"}):
		stack.pop(swingTextField)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		stack.push(value{kind: stringValue, text: s.Text})
	case (symbol{jTextField, "setText", "(Ljava/lang/String;)V"}):
		text := stack.pop(stringValue).text
		stack.pop(swingTextField)
		if stack.bad || !s.buttonReady || !ValidSwingFieldText(text) {
			return true, fail
		}
		s.Text = text
	case (symbol{jTextField, "getColumns", "()I"}):
		stack.pop(swingTextField)
		if stack.bad || !s.buttonReady {
			return true, fail
		}
		stack.push(value{kind: integer, num: s.Columns})
	case (symbol{"java/awt/event/ActionEvent", "getActionCommand", "()Ljava/lang/String;"}):
		stack.pop(swingAction)
		if stack.bad || !clicking || (!s.TextField && !s.Combo) {
			return true, fail
		}
		command := s.actionText
		if s.Combo {
			command = "comboBoxChanged"
		}
		stack.push(value{kind: stringValue, text: command})
	case (symbol{"java/awt/event/ActionEvent", "getSource", "()Ljava/lang/Object;"}):
		stack.pop(swingAction)
		if stack.bad || !clicking || !s.attached {
			return true, fail
		}
		stack.push(value{kind: s.controlKind()})
	default:
		return false, nil
	}
	return true, nil
}
