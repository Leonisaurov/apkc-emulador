package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"
)

// atiendeRegex models the regular-expression subset used by Kotlin/AndroidX. Pattern and Matcher
// are runtime values created by the dex, so their state stays attached to those instances.
func (m *maquinaDalvik) atiendeRegex(ref *dexMethod, receptor any, vals []any) (any, bool, error) {
	if ref == nil {
		return nil, false, nil
	}
	proto := descDeProto(ref.proto)
	if ref.owner == "Ljava/util/regex/Pattern;" {
		switch ref.name {
		case "quote":
			if proto != "(Ljava/lang/String;)Ljava/lang/String;" || len(vals) != 1 {
				return nil, false, nil
			}
			return cadenaObjeto(citaRegexJava(textoDe(vals[0]))), true, nil
		case "compile":
			if (proto != "(Ljava/lang/String;)Ljava/util/regex/Pattern;" &&
				proto != "(Ljava/lang/String;I)Ljava/util/regex/Pattern;") || len(vals) != len(ref.proto.params) || len(vals) == 0 {
				return nil, false, nil
			}
			pattern := textoDe(vals[0])
			flags := int32(0)
			if len(vals) == 2 {
				flags, _ = aInt32(vals[1])
			}
			compiled, err := compilaRegexJava(pattern, flags)
			if err != nil {
				return nil, true, fmt.Errorf("Pattern.compile(%q): %w", pattern, err)
			}
			return &objetoDalvik{clase: ref.owner, campos: map[string]any{
				"regex.pattern":  pattern,
				"regex.compiled": compiled,
			}}, true, nil
		case "matcher":
			if proto != "(Ljava/lang/CharSequence;)Ljava/util/regex/Matcher;" || len(vals) != 1 {
				return nil, false, nil
			}
			pattern, ok := receptor.(*objetoDalvik)
			if !ok || pattern == nil {
				return nil, false, nil
			}
			compiled, _ := pattern.campos["regex.compiled"].(*regexp.Regexp)
			if compiled == nil {
				return nil, true, fmt.Errorf("Pattern.matcher: el patrón no se pudo compilar")
			}
			return &objetoDalvik{clase: "Ljava/util/regex/Matcher;", campos: map[string]any{
				"regex.compiled": compiled,
				"regex.pattern":  pattern.campos["regex.pattern"],
				"regex.input":    textoDe(vals[0]),
				"regex.position": int32(0),
			}}, true, nil
		}
		return nil, false, nil
	}
	if ref.owner != "Ljava/util/regex/Matcher;" {
		return nil, false, nil
	}
	matcher, ok := receptor.(*objetoDalvik)
	if !ok || matcher == nil {
		return nil, false, nil
	}
	compiled, _ := matcher.campos["regex.compiled"].(*regexp.Regexp)
	input, _ := matcher.campos["regex.input"].(string)
	if compiled == nil {
		return nil, true, fmt.Errorf("Matcher.%s: falta el patrón asociado", ref.name)
	}
	pos, _ := matcher.campos["regex.position"].(int32)
	switch ref.name {
	case "find":
		if proto != "()Z" && proto != "(I)Z" {
			return nil, false, nil
		}
		if len(vals) == 1 {
			pos, _ = aInt32(vals[0])
		}
		if pos < 0 || int(pos) > len(input) {
			matcher.campos["regex.lastMatch"] = false
			return false, true, nil
		}
		loc := compiled.FindStringSubmatchIndex(input[int(pos):])
		if loc == nil {
			matcher.campos["regex.lastMatch"] = false
			return int32(0), true, nil
		}
		for i := range loc {
			if loc[i] >= 0 {
				loc[i] += int(pos)
			}
		}
		guardaCoincidenciaRegex(matcher, input, loc)
		siguiente := loc[1]
		if loc[0] == loc[1] && siguiente < len(input) {
			siguiente++
		}
		matcher.campos["regex.position"] = int32(siguiente)
		return int32(1), true, nil
	case "matches", "lookingAt":
		if proto != "()Z" || len(vals) != 0 {
			return nil, false, nil
		}
		loc := compiled.FindStringSubmatchIndex(input)
		coincide := loc != nil && loc[0] == 0 &&
			(ref.name == "lookingAt" || loc[1] == len(input))
		if coincide {
			guardaCoincidenciaRegex(matcher, input, loc)
		} else {
			matcher.campos["regex.lastMatch"] = false
		}
		return boolAInt(coincide), true, nil
	case "start", "end":
		grupo := int32(0)
		if len(vals) == 1 && proto == "(I)I" {
			grupo, _ = aInt32(vals[0])
		} else if len(vals) != 0 || proto != "()I" {
			return nil, false, nil
		}
		loc, ok := matcher.campos["regex.groups"].([]int)
		if matcher.campos["regex.lastMatch"] != true || !ok || grupo < 0 || int(grupo)*2+1 >= len(loc) {
			return nil, true, fmt.Errorf("Matcher.%s: no hay una coincidencia/grupo vigente", ref.name)
		}
		idx := int(grupo) * 2
		if ref.name == "end" {
			idx++
		}
		if loc[idx] < 0 {
			return int32(-1), true, nil
		}
		return int32(longitudUTF16(input[:loc[idx]])), true, nil
	case "group":
		grupo := int32(0)
		if len(vals) == 1 && proto == "(I)Ljava/lang/String;" {
			grupo, _ = aInt32(vals[0])
		} else if len(vals) != 0 || proto != "()Ljava/lang/String;" {
			return nil, false, nil
		}
		loc, ok := matcher.campos["regex.groups"].([]int)
		if matcher.campos["regex.lastMatch"] != true || !ok || grupo < 0 || int(grupo)*2+1 >= len(loc) {
			return nil, true, fmt.Errorf("Matcher.group: no hay una coincidencia/grupo vigente")
		}
		start, end := loc[int(grupo)*2], loc[int(grupo)*2+1]
		if start < 0 || end < 0 {
			return nil, true, nil
		}
		return cadenaObjeto(input[start:end]), true, nil
	case "groupCount":
		if proto == "()I" && len(vals) == 0 {
			return int32(compiled.NumSubexp()), true, nil
		}
	case "reset":
		if proto == "()Ljava/util/regex/Matcher;" && len(vals) == 0 {
			matcher.campos["regex.position"] = int32(0)
			matcher.campos["regex.lastMatch"] = false
			return matcher, true, nil
		}
		if proto == "(Ljava/lang/CharSequence;)Ljava/util/regex/Matcher;" && len(vals) == 1 {
			matcher.campos["regex.input"] = textoDe(vals[0])
			matcher.campos["regex.position"] = int32(0)
			matcher.campos["regex.lastMatch"] = false
			return matcher, true, nil
		}
	}
	return nil, false, nil
}

func citaRegexJava(literal string) string {
	// Java Pattern.quote delimita el literal con \Q/\E y reabre el bloque después de una \E
	// incluida en el texto. compilaRegexJava traduce esos bloques al escape literal de RE2.
	return `\Q` + strings.ReplaceAll(literal, `\E`, `\E\\E\Q`) + `\E`
}

func guardaCoincidenciaRegex(matcher *objetoDalvik, input string, indices []int) {
	matcher.campos["regex.lastMatch"] = true
	matcher.campos["regex.groups"] = indices
	matcher.campos["regex.input"] = input
}

func longitudUTF16(s string) int {
	return len(utf16.Encode([]rune(s)))
}

func compilaRegexJava(pattern string, flags int32) (*regexp.Regexp, error) {
	// Java's quoted literal blocks are translated before Go's RE2 compiler sees the expression.
	var out strings.Builder
	for i := 0; i < len(pattern); {
		if strings.HasPrefix(pattern[i:], `\Q`) {
			end := strings.Index(pattern[i+2:], `\E`)
			if end < 0 {
				out.WriteString(regexp.QuoteMeta(pattern[i+2:]))
				break
			}
			end += i + 2
			out.WriteString(regexp.QuoteMeta(pattern[i+2 : end]))
			i = end + 2
			continue
		}
		out.WriteByte(pattern[i])
		i++
	}
	translated := out.String()
	if flags&0x02 != 0 { // CASE_INSENSITIVE
		translated = "(?i)" + translated
	}
	if flags&0x08 != 0 { // MULTILINE
		translated = "(?m)" + translated
	}
	if flags&0x20 != 0 { // DOTALL
		translated = "(?s)" + translated
	}
	if flags&^int32(0x02|0x08|0x20|0x40|0x04|0x01|0x80|0x100) != 0 {
		return nil, fmt.Errorf("flags Pattern %#x fuera del subconjunto", flags)
	}
	return regexp.Compile(translated)
}
