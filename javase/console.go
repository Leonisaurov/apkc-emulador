package javase

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type symbol struct{ owner, name, descriptor string }

const maxSteps = 100_000
const maxText = 64 << 10

// RunConsole interprets the initial Java 8 console profile. The argument array
// exists but its opcodes are not admitted. Output is returned only on a
// successful void return, with no access to the host from bytecode.
func RunConsole(r io.ReaderAt, size int64) (string, error) {
	m, err := loadRunnable(r, size)
	if err != nil {
		return "", err
	}
	return execute(m, maxSteps)
}

func loadRunnable(r io.ReaderAt, size int64) (*mainCode, error) {
	_, m, err := loadJar(r, size)
	if err != nil {
		return nil, err
	}
	if m.super != "java/lang/Object" || m.interfaces != 0 || m.fields != 0 || m.hasClassInit || m.handlers != 0 || m.access&^0x0089 != 0 ||
		m.locals > 128 || m.stack > 128 || len(m.instructions) > 8192 {
		return nil, errors.New("class initialization, fields, handlers, flags or declared code limits outside console profile")
	}
	return m, nil
}

const (
	invalid = iota
	integer
	stringValue
	outputStream
	stringBuilder
	arguments
	imageValue
	graphicsValue
	colorValue
	imageReference // Operand category, never stored as a value.
	swingWindow
	swingButton
	swingCheckbox
	swingSlider
	swingChange
	swingChangeListener
	swingAction
	swingListener
	swingStartup // Execution origin, not an object.
	swingRunnable
	swingTextField
	swingCombo
	swingList
	swingListListener
	swingListEvent
	stringArray
)

type builder struct {
	constructed bool
	text        strings.Builder
}

func accepts(kind, have int) bool {
	return have != invalid && (kind == invalid || kind == have ||
		kind == imageReference && (have == imageValue || have == graphicsValue || have == colorValue ||
			have == swingWindow || have == swingButton || have == swingCheckbox || have == swingSlider || have == swingTextField || have == swingCombo || have == swingList || have == swingListListener || have == swingListEvent || have == stringArray || have == swingChange || have == swingChangeListener || have == swingAction || have == swingListener || have == swingRunnable))
}

type value struct {
	kind      int
	num       int32
	text      string
	builder   *builder
	color     *previewColor
	callback  *mainCode
	array     *boundedStringArray
	eventLast int32
}

type operandStack struct {
	values []value
	limit  int
	bad    bool
}

func (s *operandStack) push(v value) {
	if len(s.values) >= s.limit {
		s.bad = true
		return
	}
	s.values = append(s.values, v)
}
func (s *operandStack) pop(kind int) value {
	n := len(s.values)
	if n == 0 {
		s.bad = true
		return value{}
	}
	v := s.values[n-1]
	s.values = s.values[:n-1]
	if !accepts(kind, v.kind) {
		s.bad = true
		return value{}
	}
	return v
}

func instructionSize(op byte) int {
	switch {
	case op >= 0x02 && op <= 0x08, op >= 0x1a && op <= 0x1d, op >= 0x3b && op <= 0x3e, op >= 0x2a && op <= 0x2d, op >= 0x4b && op <= 0x4e:
		return 1
	case op >= 0x99 && op <= 0xa4:
		return 3
	}
	switch op {
	case 0x53, 0x57, 0x59, 0x60, 0x64, 0x68, 0xb1:
		return 1
	case 0x10, 0x12, 0x15, 0x19, 0x36, 0x3a:
		return 2
	case 0x11, 0x13, 0x84, 0xa7, 0xb2, 0xb6, 0xb7, 0xb8, 0xbb, 0xbd, 0xc0:
		return 3
	}
	if op == 0xba {
		return 5
	}
	return 0
}
func branch(op byte) bool { return op >= 0x99 && op <= 0xa4 || op == 0xa7 }

func execute(m *mainCode, budget int) (string, error) {
	return executePreview(m, budget, nil)
}

func executePreview(m *mainCode, budget int, frame *Frame) (string, error) {
	return executeJava(m, budget, frame, nil, value{kind: arguments})
}

func executeJava(m *mainCode, budget int, frame *Frame, ui *swingState, first value) (string, error) {
	code := m.instructions
	word := func(at int) uint16 { return binary.BigEndian.Uint16(code[at : at+2]) }
	valid := make([]bool, len(code))
	for p := 0; p < len(code); {
		n := instructionSize(code[p])
		if n == 0 || p+n > len(code) || ui == nil && (code[p] == 0x57 || code[p] == 0xb8 || code[p] == 0xba || code[p] == 0xc0) {
			return "", fmt.Errorf("unsupported or truncated opcode 0x%02x at %d", code[p], p)
		}
		valid[p] = true
		p += n
	}
	for p := 0; p < len(code); p += instructionSize(code[p]) {
		if branch(code[p]) {
			dest := p + int(int16(word(p+1)))
			if dest < 0 || dest >= len(code) || !valid[dest] {
				return "", fmt.Errorf("invalid branch destination at %d", p)
			}
		}
	}

	constantAt := func(i uint16) constant {
		if int(i) >= len(m.pool) {
			return constant{}
		}
		return m.pool[i]
	}
	utf := func(i uint16) string {
		c := constantAt(i)
		if c.tag != 1 {
			return ""
		}
		return c.text
	}
	name := func(i uint16) string {
		c := constantAt(i)
		if c.tag != 7 {
			return ""
		}
		return utf(c.index)
	}
	member := func(i uint16, tag byte) symbol {
		c := constantAt(i)
		if c.tag != tag {
			return symbol{}
		}
		n := constantAt(c.second)
		if n.tag != 12 {
			return symbol{}
		}
		return symbol{name(c.index), utf(n.index), utf(n.second)}
	}
	locals := make([]value, m.locals)
	if first.kind != swingStartup {
		locals[0] = first
	}
	stack := operandStack{limit: int(m.stack)}
	pushInt := func(v int32) { stack.push(value{kind: integer, num: v}) }
	index := func(n int) bool {
		if n < 0 || n >= len(locals) {
			stack.bad = true
			return false
		}
		return true
	}
	load := func(n, kind int) {
		if index(n) {
			if !accepts(kind, locals[n].kind) {
				stack.bad = true
			} else {
				stack.push(locals[n])
			}
		}
	}
	store := func(n, kind int) {
		v := stack.pop(kind)
		if index(n) {
			locals[n] = v
		}
	}
	var out strings.Builder
	var allocated bool
	var drawing previewGraphics
	for pc, steps := 0, 0; steps < budget; steps++ {
		if pc >= len(code) {
			return "", errors.New("fell through method")
		}
		op := code[pc]
		next := pc + instructionSize(op)
		switch {
		case op >= 0x02 && op <= 0x08:
			pushInt(int32(op) - 3)
		case op >= 0x1a && op <= 0x1d:
			load(int(op-0x1a), integer)
		case op >= 0x2a && op <= 0x2d:
			load(int(op-0x2a), imageReference)
		case op >= 0x3b && op <= 0x3e:
			store(int(op-0x3b), integer)
		case op >= 0x4b && op <= 0x4e:
			store(int(op-0x4b), imageReference)
		case op >= 0x99 && op <= 0xa4:
			b := stack.pop(integer).num
			a := int32(0)
			rel := op - 0x99
			if op >= 0x9f {
				a = stack.pop(integer).num
				rel -= 6
			} else {
				a, b = b, 0
			}
			take := false
			switch rel {
			case 0:
				take = a == b
			case 1:
				take = a != b
			case 2:
				take = a < b
			case 3:
				take = a >= b
			case 4:
				take = a > b
			case 5:
				take = a <= b
			}
			if take {
				next = pc + int(int16(word(pc+1)))
			}
		default:
			switch op {
			case 0x10:
				pushInt(int32(int8(code[pc+1])))
			case 0x11:
				pushInt(int32(int16(word(pc + 1))))
			case 0x12, 0x13:
				i := uint16(code[pc+1])
				if op == 0x13 {
					i = word(pc + 1)
				}
				c := constantAt(i)
				switch c.tag {
				case 3:
					pushInt(int32(c.word))
				case 8:
					str := constantAt(c.index)
					if str.tag != 1 {
						return "", errors.New("bad string constant reference")
					}
					text, err := decodeModifiedUTF8String(str.text)
					if err != nil {
						return "", err
					}
					stack.push(value{kind: stringValue, text: text})
				default:
					return "", errors.New("constant kind outside console profile")
				}
			case 0x15:
				load(int(code[pc+1]), integer)
			case 0x19:
				load(int(code[pc+1]), imageReference)
			case 0x36:
				store(int(code[pc+1]), integer)
			case 0x3a:
				store(int(code[pc+1]), imageReference)
			case 0x84:
				i := int(code[pc+1])
				if index(i) {
					if locals[i].kind != integer {
						stack.bad = true
					} else {
						locals[i].num += int32(int8(code[pc+2]))
					}
				}
			case 0x57:
				if ui == nil {
					return "", errors.New("pop outside Swing profile")
				}
				stack.pop(invalid)
			case 0xb8:
				if ui == nil {
					return "", errors.New("static method outside Swing preview")
				}
				if err := ui.callStatic(member(word(pc+1), 10), &stack, first.kind); err != nil {
					return "", err
				}
			case 0xba:
				if ui == nil || (first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent) || code[pc+3] != 0 || code[pc+4] != 0 {
					return "", errors.New("invokedynamic outside Swing listener profile")
				}
				callback := resolveSwingTask(m, word(pc+1), constantAt, utf, member)
				if callback.kind == invalid || first.kind == swingStartup && callback.kind != swingListener && callback.kind != swingChangeListener && callback.kind != swingListListener {
					return "", errors.New("unsupported Swing task bootstrap or callback")
				}
				stack.push(callback)
			case 0xc0:
				// A String reference cast is valid in every measured profile.
				if name(word(pc+1)) == "java/lang/String" {
					stack.push(stack.pop(stringValue))
					break
				}
				if ui == nil {
					return "", errors.New("cast outside Swing profile")
				}
				switch name(word(pc + 1)) {
				case jButton:
					stack.push(stack.pop(swingButton))
				case jCheckbox:
					stack.push(stack.pop(swingCheckbox))
				case jSlider:
					stack.push(stack.pop(swingSlider))
				case jTextField:
					stack.push(stack.pop(swingTextField))
				case jCombo:
					stack.push(stack.pop(swingCombo))
				case jList:
					stack.push(stack.pop(swingList))
				default:
					return "", errors.New("cast outside Swing profile")
				}
			case 0x59:
				v := stack.pop(invalid)
				stack.push(v)
				stack.push(v)
			case 0x60, 0x64, 0x68:
				b, a := stack.pop(integer).num, stack.pop(integer).num
				switch op {
				case 0x60:
					pushInt(a + b)
				case 0x64:
					pushInt(a - b)
				case 0x68:
					pushInt(a * b)
				}
			case 0xa7:
				next = pc + int(int16(word(pc+1)))
			case 0xb1:
				if stack.bad || len(stack.values) != 0 || allocated && frame.Width == 0 {
					return "", errors.New("invalid void return")
				}
				if drawing.open {
					return "", errors.New("Graphics2D must be disposed before return")
				}
				return out.String(), nil
			case 0xb2:
				if member(word(pc+1), 9) != (symbol{"java/lang/System", "out", "Ljava/io/PrintStream;"}) {
					return "", errors.New("field access outside console profile")
				}
				stack.push(value{kind: outputStream})
			case 0xbd:
				n := stack.pop(integer).num
				if ui == nil || first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent || name(word(pc+1)) != "java/lang/String" || n < 0 || n > maxComboItems || ui.arrayAllocated || stack.bad {
					return "", errors.New("String array outside bounded Swing setup")
				}
				ui.arrayAllocated = true
				stack.push(value{kind: stringArray, array: &boundedStringArray{length: n}})
			case 0x53:
				item := stack.pop(stringValue).text
				i := stack.pop(integer).num
				arr := stack.pop(stringArray).array
				if stack.bad || arr == nil || arr.sealed || i < 0 || i >= arr.length || !ValidSwingFieldText(item) {
					return "", errors.New("invalid bounded String array store")
				}
				arr.items[i] = item
				arr.present[i] = true
			case 0xbb:
				switch name(word(pc + 1)) {
				case "java/lang/StringBuilder":
					stack.push(value{kind: stringBuilder, builder: &builder{}})
				case jFrame, jButton, jCheckbox, jSlider, jTextField, jCombo, jList:
					if ui == nil || (first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent) || first.kind == arguments && ui.startup != nil {
						return "", errors.New("Swing allocation outside window setup")
					}
					kind, err := ui.allocate(name(word(pc + 1)))
					if err != nil {
						return "", err
					}
					stack.push(value{kind: kind})
				case bufferedImage:
					if frame == nil || allocated {
						return "", errors.New("only one BufferedImage in graphics preview")
					}
					allocated = true
					stack.push(value{kind: imageValue})
				case awtColor:
					if frame == nil || drawing.colors >= maxPreviewColors {
						return "", errors.New("Color allocation outside graphics preview")
					}
					drawing.colors++
					stack.push(value{kind: colorValue, color: &previewColor{}})
				default:
					return "", errors.New("allocation outside console profile")
				}
			case 0xb7:
				ref := member(word(pc+1), 10)
				if ref.owner == jList && ref.name == "<init>" {
					if ui == nil || first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent || first.kind == arguments && ui.startup != nil {
						return "", errors.New("Swing constructor outside preview")
					}
					if err := ui.initializeList(ref.descriptor, &stack); err != nil {
						return "", err
					}
					break
				}
				if ref.owner == jCombo && ref.name == "<init>" {
					if ui == nil || first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent || first.kind == arguments && ui.startup != nil {
						return "", errors.New("Swing constructor outside preview")
					}
					if err := ui.initializeCombo(ref.descriptor, &stack); err != nil {
						return "", err
					}
					break
				}
				if ref.owner == jTextField && ref.name == "<init>" {
					if ui == nil || (first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent) || first.kind == arguments && ui.startup != nil {
						return "", errors.New("Swing constructor outside preview")
					}
					if err := ui.initializeTextField(ref.descriptor, &stack); err != nil {
						return "", err
					}
					break
				}
				if ref.owner == jSlider && ref.name == "<init>" {
					if ui == nil || (first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent) || first.kind == arguments && ui.startup != nil {
						return "", errors.New("Swing constructor outside preview")
					}
					if err := ui.initializeSlider(ref.descriptor, &stack); err != nil {
						return "", err
					}
					break
				}
				if ref == (symbol{jFrame, "<init>", "(Ljava/lang/String;)V"}) || ref == (symbol{jButton, "<init>", "(Ljava/lang/String;)V"}) || ref == (symbol{jCheckbox, "<init>", "(Ljava/lang/String;)V"}) || ref == (symbol{jCheckbox, "<init>", "(Ljava/lang/String;Z)V"}) {
					if ui == nil || (first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent) || first.kind == arguments && ui.startup != nil {
						return "", errors.New("Swing constructor outside preview")
					}
					if err := ui.initialize(ref.owner, ref.descriptor == "(Ljava/lang/String;Z)V", &stack); err != nil {
						return "", err
					}
					break
				}
				if ref == (symbol{awtColor, "<init>", "(I)V"}) {
					rgb := uint32(stack.pop(integer).num)
					c := stack.pop(colorValue).color
					if stack.bad || c == nil || c.ready {
						return "", errors.New("invalid Color initialization")
					}
					c.rgb, c.ready = rgb&0xffffff, true
					break
				}
				if ref == (symbol{bufferedImage, "<init>", "(III)V"}) {
					mode, height, width := stack.pop(integer).num, stack.pop(integer).num, stack.pop(integer).num
					stack.pop(imageValue)
					if stack.bad || frame == nil || frame.Width != 0 || mode != 1 || width < 1 || height < 1 || width > maxFrameSide || height > maxFrameSide {
						return "", errors.New("invalid BufferedImage: use one TYPE_INT_RGB image up to 128×128")
					}
					*frame = newFrame(int(width), int(height))
					break
				}
				if ref != (symbol{"java/lang/StringBuilder", "<init>", "()V"}) {
					return "", errors.New("constructor outside console profile")
				}
				v := stack.pop(stringBuilder)
				if v.builder == nil || v.builder.constructed {
					return "", errors.New("invalid StringBuilder initialization")
				}
				v.builder.constructed = true
			case 0xb6:
				ref := member(word(pc+1), 10)
				if ui != nil {
					handled, err := ui.call(ref, &stack, (first.kind == swingAction || first.kind == swingChange || first.kind == swingListEvent))
					if err != nil {
						return "", err
					}
					if handled {
						break
					}
				}
				switch ref {
				case (symbol{bufferedImage, "createGraphics", "()Ljava/awt/Graphics2D;"}):
					stack.pop(imageValue)
					if stack.bad || frame == nil || frame.Width == 0 || drawing.created {
						return "", errors.New("only one Graphics2D for an initialized preview image")
					}
					drawing.created, drawing.open = true, true
					stack.push(value{kind: graphicsValue})
				case (symbol{graphics2D, "setColor", "(Ljava/awt/Color;)V"}), (symbol{graphics, "setColor", "(Ljava/awt/Color;)V"}):
					c := stack.pop(colorValue).color
					stack.pop(graphicsValue)
					if stack.bad || !drawing.open || c == nil || !c.ready {
						return "", errors.New("setColor requires open Graphics2D and initialized Color")
					}
					drawing.color = c
				case (symbol{graphics2D, "fillRect", "(IIII)V"}), (symbol{graphics, "fillRect", "(IIII)V"}):
					h, w, y, x := stack.pop(integer).num, stack.pop(integer).num, stack.pop(integer).num, stack.pop(integer).num
					stack.pop(graphicsValue)
					if stack.bad || !drawing.open || drawing.color == nil {
						return "", errors.New("fillRect requires open Graphics2D and explicit Color")
					}
					if err := drawing.fill(frame, x, y, w, h); err != nil {
						return "", err
					}
				case (symbol{graphics2D, "dispose", "()V"}), (symbol{graphics, "dispose", "()V"}):
					stack.pop(graphicsValue)
					if stack.bad || !drawing.open {
						return "", errors.New("dispose requires open Graphics2D")
					}
					drawing.open = false
				case (symbol{bufferedImage, "setRGB", "(III)V"}), (symbol{bufferedImage, "getRGB", "(II)I"}):
					write := ref.name == "setRGB"
					var rgb uint32
					if write {
						rgb = uint32(stack.pop(integer).num)
					}
					y, x := stack.pop(integer).num, stack.pop(integer).num
					stack.pop(imageValue)
					if stack.bad || frame == nil || x < 0 || y < 0 || int(x) >= frame.Width || int(y) >= frame.Height {
						return "", errors.New("invalid BufferedImage access or pixel coordinates")
					}
					i := (int(y)*frame.Width + int(x)) * 4
					if write {
						frame.writeRGB(i, rgb)
					} else {
						pushInt(int32(0xff000000 | uint32(frame.RGBA[i])<<16 | uint32(frame.RGBA[i+1])<<8 | uint32(frame.RGBA[i+2])))
					}
				case (symbol{"java/lang/String", "equals", "(Ljava/lang/Object;)Z"}):
					// String equality is a JVM value operation, independent of the
					// active UI. This profile has no null object value, and an
					// integer operand is not a reference.
					other := stack.pop(invalid)
					self := stack.pop(stringValue)
					if stack.bad || other.kind == integer {
						return "", errors.New("invalid String.equals reference")
					}
					n := int32(0)
					if other.kind == stringValue && self.text == other.text {
						n = 1
					}
					pushInt(n)
				case (symbol{"java/lang/StringBuilder", "append", "(I)Ljava/lang/StringBuilder;"}),
					(symbol{"java/lang/StringBuilder", "append", "(Ljava/lang/String;)Ljava/lang/StringBuilder;"}):
					var suffix string
					if ref == (symbol{"java/lang/StringBuilder", "append", "(I)Ljava/lang/StringBuilder;"}) {
						suffix = strconv.FormatInt(int64(stack.pop(integer).num), 10)
					} else {
						suffix = stack.pop(stringValue).text
					}
					b := stack.pop(stringBuilder)
					if b.builder == nil || !b.builder.constructed || b.builder.text.Len()+len(suffix) > maxText {
						return "", errors.New("invalid or oversized StringBuilder")
					}
					b.builder.text.WriteString(suffix)
					stack.push(b)
				case (symbol{"java/lang/StringBuilder", "toString", "()Ljava/lang/String;"}):
					b := stack.pop(stringBuilder)
					if b.builder == nil || !b.builder.constructed {
						return "", errors.New("StringBuilder not initialized")
					}
					stack.push(value{kind: stringValue, text: b.builder.text.String()})
				case (symbol{"java/io/PrintStream", "println", "(Ljava/lang/String;)V"}), (symbol{"java/io/PrintStream", "println", "(I)V"}):
					if ui != nil {
						return "", errors.New("console output not available in Swing preview")
					}
					s := ""
					if ref == (symbol{"java/io/PrintStream", "println", "(I)V"}) {
						s = strconv.FormatInt(int64(stack.pop(integer).num), 10)
					} else {
						s = stack.pop(stringValue).text
					}
					stack.pop(outputStream)
					if len(s)+1+out.Len() > maxText {
						return "", errors.New("console output limit exceeded")
					}
					out.WriteString(s)
					out.WriteByte('\n')
				default:
					return "", errors.New("method outside console profile")
				}
			}
		}
		if stack.bad {
			return "", fmt.Errorf("operand stack or local type/bounds mismatch at %d", pc)
		}
		pc = next
	}
	return "", errors.New("console instruction budget exhausted")
}
