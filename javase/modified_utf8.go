package javase

import (
	"errors"
	"strings"
)

var errModifiedUTF8 = errors.New("malformed JVM modified UTF-8 string constant")
var errUnpairedSurrogate = errors.New("unpaired UTF-16 surrogate outside JVM scalar string profile")

// modifiedUTF8Unit reads one canonical UTF-16 code unit from the classfile
// CONSTANT_Utf8 byte sequence (JVMS 4.4.7). Raw NUL and ordinary UTF-8
// four-byte sequences are not classfile encodings. The exceptional two-byte
// C0 80 sequence represents U+0000; every other overlong encoding is invalid.
func modifiedUTF8Unit(raw string, i int) (uint16, int, error) {
	if i >= len(raw) {
		return 0, i, errModifiedUTF8
	}
	a := raw[i]
	switch {
	case a >= 1 && a <= 0x7f:
		return uint16(a), i + 1, nil
	case a >= 0xc0 && a <= 0xdf:
		if i+1 >= len(raw) {
			return 0, i, errModifiedUTF8
		}
		b := raw[i+1]
		if b&0xc0 != 0x80 {
			return 0, i, errModifiedUTF8
		}
		u := uint16(a&0x1f)<<6 | uint16(b&0x3f)
		if u < 0x80 && !(a == 0xc0 && b == 0x80) {
			return 0, i, errModifiedUTF8
		}
		return u, i + 2, nil
	case a >= 0xe0 && a <= 0xef:
		if i+2 >= len(raw) {
			return 0, i, errModifiedUTF8
		}
		b, c := raw[i+1], raw[i+2]
		if b&0xc0 != 0x80 || c&0xc0 != 0x80 {
			return 0, i, errModifiedUTF8
		}
		u := uint16(a&0x0f)<<12 | uint16(b&0x3f)<<6 | uint16(c&0x3f)
		if u < 0x800 {
			return 0, i, errModifiedUTF8
		}
		return u, i + 3, nil
	default:
		return 0, i, errModifiedUTF8
	}
}

// decodeModifiedUTF8String turns classfile String literals into canonical
// Unicode scalar UTF-8 used by the existing console/Swing views. Java can
// store lone surrogate code units, but these views cannot carry them without
// replacement; reject that unsupported value explicitly and transactionally.
// Constant-pool symbol/identifier resolution remains unchanged.
func decodeModifiedUTF8String(raw string) (string, error) {
	var out strings.Builder
	out.Grow(len(raw))
	for i := 0; i < len(raw); {
		u, next, err := modifiedUTF8Unit(raw, i)
		if err != nil {
			return "", err
		}
		i = next
		switch {
		case u >= 0xd800 && u <= 0xdbff:
			if i == len(raw) {
				return "", errUnpairedSurrogate
			}
			low, end, err := modifiedUTF8Unit(raw, i)
			if err != nil {
				return "", err
			}
			if low < 0xdc00 || low > 0xdfff {
				return "", errUnpairedSurrogate
			}
			r := rune(0x10000) + ((rune(u) - 0xd800) << 10) + (rune(low) - 0xdc00)
			out.WriteRune(r)
			i = end
		case u >= 0xdc00 && u <= 0xdfff:
			return "", errUnpairedSurrogate
		default:
			out.WriteRune(rune(u))
		}
	}
	return out.String(), nil
}
