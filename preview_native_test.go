package main

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/ajinasokan/apkc/nativearm64"
)

func TestObjetoDalvikComparteCamposConGuestJNI(t *testing.T) {
	object := &objetoDalvik{campos: map[string]any{"Lfixture/NativeBridge;.count": int32(17)}}
	access, ok := any(object).(nativearm64.JNIFieldAccess)
	if !ok {
		t.Fatal("Dalvik object does not implement the guest field adapter")
	}
	value, found, err := access.GetJNIField("Lfixture/NativeBridge;", "count", "I")
	if err != nil || !found || value != int32(17) {
		t.Fatalf("GetJNIField=%#v, found=%v, error=%v", value, found, err)
	}
	if err := access.SetJNIField("Lfixture/NativeBridge;", "count", "I", int32(42)); err != nil {
		t.Fatal(err)
	}
	if value := object.campos["Lfixture/NativeBridge;.count"]; value != int32(42) {
		t.Fatalf("SetJNIField stored %#v, want int32(42)", value)
	}
}

func TestTextoDeStringJNIConservaNullYContenidoDalvik(t *testing.T) {
	const value = "Hola, mundo 👋"
	casos := []struct {
		name  string
		value any
		want  string
		ok    bool
	}{
		{name: "const-string", value: value, want: value, ok: true},
		{name: "objeto String", value: &objetoDalvik{clase: "Ljava/lang/String;", texto: value}, want: value, ok: true},
		{name: "objeto no String", value: &objetoDalvik{clase: "Lexample/Value;", texto: value}},
		{name: "referencia nula tipada", value: (*objetoDalvik)(nil)},
	}
	for _, caso := range casos {
		t.Run(caso.name, func(t *testing.T) {
			got, ok := textoDeStringJNI(caso.value)
			if got != caso.want || ok != caso.ok {
				t.Fatalf("textoDeStringJNI(%T)=(%q,%t), want (%q,%t)", caso.value, got, ok, caso.want, caso.ok)
			}
			if !caso.ok && !esNuloDalvikRef(caso.value) && got != "" {
				t.Fatalf("unexpected text for a rejected reference: %q", got)
			}
		})
	}
	objeto, ok := objetoDalvikDesdeStringJNI(&nativearm64.GuestString{UTF16: []uint16{'H', 'i', ' ', 0xd83d, 0xdc4b}})
	if !ok || objeto.clase != "Ljava/lang/String;" || objeto.texto != "Hi 👋" {
		t.Fatalf("GuestString returned as DEX object=%+v, ok=%t", objeto, ok)
	}
	if _, ok := objetoDalvikDesdeStringJNI(&nativearm64.GuestBitmap{}); ok {
		t.Fatal("native bitmap was accepted as a Java String")
	}
}

func TestDescriptoresFirmaJNI(t *testing.T) {
	params, retorno, err := descriptoresFirmaJNI("([FI[FFF)I")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"[F", "I", "[F", "F", "F"}
	if len(params) != len(want) {
		t.Fatalf("params=%v, want %v", params, want)
	}
	for i := range want {
		if params[i] != want[i] {
			t.Fatalf("param[%d]=%q, want %q", i, params[i], want[i])
		}
	}
	if retorno != "I" {
		t.Fatalf("return=%q, want I", retorno)
	}
	for _, invalid := range []string{"([V)V", "(Ljava/lang/String)V", "(I", "()VV"} {
		if _, _, err := descriptoresFirmaJNI(invalid); err == nil {
			t.Errorf("accepted malformed JNI signature %q", invalid)
		}
	}
}

func TestNombresSimboloJNIUsanEscapeYFirmaDeParametros(t *testing.T) {
	got, err := nombresSimboloJNI("pkg/Conic_Converter", "a_b", "(Ljava/lang/String;[I)J", true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Java_pkg_Conic_1Converter_a_1b__Ljava_lang_String_2_3I",
		"Java_pkg_Conic_1Converter_a_1b",
	}
	if len(got) != len(want) {
		t.Fatalf("JNI names=%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("JNI name[%d]=%q, want %q", i, got[i], want[i])
		}
	}
	unicode, err := nombresSimboloJNI("pkg/😀", "mé", "(I)I", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(unicode) != 1 || unicode[0] != "Java_pkg__0d83d_0de00_m_000e9__I" {
		t.Fatalf("Unicode or overloaded JNI name=%v", unicode)
	}
}

func TestNativeDispatchResolvesJavaExportWithoutJNIOnLoad(t *testing.T) {
	for _, test := range []struct {
		name       string
		fixture    string
		proto      string
		symbol     string
		overloaded bool
		args       []any
	}{
		{name: "short name for single native", fixture: "short.so", proto: "()I", symbol: "Java_prueba_Nativo_ping"},
		{name: "long name for overload", fixture: "overload.so", proto: "(I)I", symbol: "Java_prueba_Nativo_ping__I", overloaded: true, args: []any{int32(7)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := elfNativeSymbolFixture(test.symbol)
			if directory := os.Getenv("APKC_NATIVE_SYMBOL_FIXTURE_DIR"); directory != "" {
				if err := os.MkdirAll(directory, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(directory, test.fixture), fixture, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			class := "Lprueba/Nativo;"
			method := &metodoDalvik{nombre: "ping", proto: test.proto, retorno: "I", acceso: 0x0108}
			program := &programaDalvik{nativeLibrary: func(name string) ([]byte, error) {
				if name != "libnative_symbol_fixture.so" {
					t.Fatalf("unexpected native library name %q", name)
				}
				return fixture, nil
			}}
			if test.overloaded {
				other := &metodoDalvik{nombre: "ping", proto: "(Ljava/lang/String;)I", retorno: "I", acceso: 0x0108}
				program.clases = map[string]*claseDalvik{class: {
					nombre: class,
					metodos: map[string]*metodoDalvik{
						method.nombre + method.proto: method,
						other.nombre + other.proto:   other,
					},
				}}
			}
			m := nuevaMaquina(program, nil)
			if err := m.cargaBibliotecaNativa("loadLibrary", "native_symbol_fixture"); err != nil {
				t.Fatal(err)
			}
			if got := m.prog.nativeGuest.ClassRef("prueba/Nativo"); got != 0 {
				t.Fatalf("JNI_OnLoad-less DSO unexpectedly initialized class ref %#x", got)
			}
			result, err := m.ejecutaNativoARM64(class, method, test.args)
			if err != nil {
				t.Fatal(err)
			}
			if result != int32(42) {
				t.Fatalf("native result=%v, want 42", result)
			}
			if got := m.prog.nativeGuest.ClassRef("prueba/Nativo"); got == 0 {
				t.Fatal("static Java_* dispatch did not create its JNI jclass handle")
			}
		})
	}
}

func elfNativeSymbolFixture(symbol string) []byte {
	return elfNativeSymbolFixtureCode(symbol, []byte{0x40, 0x05, 0x80, 0x52, 0xc0, 0x03, 0x5f, 0xd6})
}

func elfNativeSymbolFixtureCode(symbol string, code []byte) []byte {
	const (
		textOffset   = 0x1000
		sectionCount = 5
	)
	dynstr := append([]byte{0}, []byte(symbol)...)
	dynstr = append(dynstr, 0)
	shstr := []byte("\x00.text\x00.dynsym\x00.dynstr\x00.shstrtab\x00")
	align := func(offset int) int { return (offset + 7) &^ 7 }
	dynsymOffset := 0x1100
	if end := align(textOffset + len(code)); end > dynsymOffset {
		dynsymOffset = end
	}
	dynstrOffset := 0x1140
	if end := align(dynsymOffset + 48); end > dynstrOffset {
		dynstrOffset = end
	}
	shstrOffset := 0x1180
	if end := align(dynstrOffset + len(dynstr)); end > shstrOffset {
		shstrOffset = end
	}
	sectionTable := 0x1200
	if end := align(shstrOffset + len(shstr)); end > sectionTable {
		sectionTable = end
	}
	file := make([]byte, sectionTable+sectionCount*64)
	copy(file[:4], []byte{0x7f, 'E', 'L', 'F'})
	file[4], file[5], file[6] = 2, 1, 1
	binary.LittleEndian.PutUint16(file[16:], uint16(elf.ET_DYN))
	binary.LittleEndian.PutUint16(file[18:], uint16(elf.EM_AARCH64))
	binary.LittleEndian.PutUint32(file[20:], 1)
	binary.LittleEndian.PutUint64(file[32:], 64)
	binary.LittleEndian.PutUint64(file[40:], uint64(sectionTable))
	binary.LittleEndian.PutUint16(file[52:], 64)
	binary.LittleEndian.PutUint16(file[54:], 56)
	binary.LittleEndian.PutUint16(file[56:], 1)
	binary.LittleEndian.PutUint16(file[58:], 64)
	binary.LittleEndian.PutUint16(file[60:], sectionCount)
	binary.LittleEndian.PutUint16(file[62:], sectionCount-1)
	programHeader := file[64:120]
	binary.LittleEndian.PutUint32(programHeader, uint32(elf.PT_LOAD))
	binary.LittleEndian.PutUint32(programHeader[4:], uint32(elf.PF_R|elf.PF_X))
	binary.LittleEndian.PutUint64(programHeader[32:], uint64(len(file)))
	binary.LittleEndian.PutUint64(programHeader[40:], uint64(len(file)))
	binary.LittleEndian.PutUint64(programHeader[48:], 0x1000)
	copy(file[textOffset:], code)
	dynsym := file[dynsymOffset : dynsymOffset+48]
	binary.LittleEndian.PutUint32(dynsym[24:], 1)
	dynsym[28] = byte(elf.STB_GLOBAL)<<4 | byte(elf.STT_FUNC)
	binary.LittleEndian.PutUint16(dynsym[30:], 1)
	binary.LittleEndian.PutUint64(dynsym[32:], textOffset)
	binary.LittleEndian.PutUint64(dynsym[40:], uint64(len(code)))
	copy(file[dynstrOffset:], dynstr)
	copy(file[shstrOffset:], shstr)
	putSection := func(index int, name uint32, typ elf.SectionType, flags, address, offset, size uint64, link, info uint32, align, entrySize uint64) {
		section := file[sectionTable+index*64 : sectionTable+(index+1)*64]
		binary.LittleEndian.PutUint32(section, name)
		binary.LittleEndian.PutUint32(section[4:], uint32(typ))
		binary.LittleEndian.PutUint64(section[8:], flags)
		binary.LittleEndian.PutUint64(section[16:], address)
		binary.LittleEndian.PutUint64(section[24:], offset)
		binary.LittleEndian.PutUint64(section[32:], size)
		binary.LittleEndian.PutUint32(section[40:], link)
		binary.LittleEndian.PutUint32(section[44:], info)
		binary.LittleEndian.PutUint64(section[48:], align)
		binary.LittleEndian.PutUint64(section[56:], entrySize)
	}
	putSection(1, 1, elf.SHT_PROGBITS, uint64(elf.SHF_ALLOC|elf.SHF_EXECINSTR), textOffset, textOffset, uint64(len(code)), 0, 0, 4, 0)
	putSection(2, 7, elf.SHT_DYNSYM, 0, 0, uint64(dynsymOffset), 48, 3, 1, 8, 24)
	putSection(3, 15, elf.SHT_STRTAB, 0, 0, uint64(dynstrOffset), uint64(len(dynstr)), 0, 0, 1, 0)
	putSection(4, 23, elf.SHT_STRTAB, 0, 0, uint64(shstrOffset), uint64(len(shstr)), 0, 0, 1, 0)
	return file
}

func elfNativeFieldIncrementFixture(symbol, fieldName, fieldType string, wide bool) []byte {
	getFieldSlot, setFieldSlot, increment := 100, 109, uint32(0x11000403)
	if wide {
		getFieldSlot, setFieldSlot, increment = 101, 110, 0x91000403
	}
	return elfNativeFieldIncrementBySlotFixture(symbol, fieldName, fieldType, getFieldSlot, setFieldSlot, increment)
}

func elfNativeFieldIncrementBySlotFixture(symbol, fieldName, fieldType string, getFieldSlot, setFieldSlot int, increment uint32) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                            // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                            // stp x21, x22, [sp, #-16]!
	emit(0xaa0003f3)                            // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                            // mov x20, x1 (this)
	emit(0xaa1e03f6)                            // mov x22, x30 (caller return address)
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9407d08)                            // ldr x8, [x8, #248] (JNIEnv.GetObjectClass)
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(0xaa0003f5)                            // mov x21, x0 (jclass)
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1503e1)                            // mov x1, x21
	adrName = emit(0)                           // adr x2, "count"
	adrSignature = emit(0)                      // adr x3, "I"
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9417908)                            // ldr x8, [x8, #752] (JNIEnv.GetFieldID)
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(0xaa0003f5)                            // mov x21, x0 (jfieldID)
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	emit(0xaa1503e2)                            // mov x2, x21
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9400108 | uint32(getFieldSlot)<<10) // load selected Get*Field slot
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(increment)                             // add w3/x3, w0/x0, #1
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	emit(0xaa1503e2)                            // mov x2, x21
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9400108 | uint32(setFieldSlot)<<10) // load selected Set*Field slot
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	emit(0xaa1503e2)                            // mov x2, x21
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9400108 | uint32(getFieldSlot)<<10) // load selected Get*Field slot
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(0xa8c15bf5)                            // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                            // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                            // ret
	nameOffset := len(words) * 4
	data := append([]byte(fieldName), 0)
	signatureOffset := len(data) + nameOffset
	data = append(data, fieldType...)
	data = append(data, 0)
	adr := func(register int, delta int) uint32 {
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, nameOffset-adrName*4)
	words[adrSignature] = adr(3, signatureOffset-adrSignature*4)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeIntArrayModifyFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3,                   // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                   // stp x21, x22, [sp, #-16]!
		0xa9bf63f7,                   // stp x23, x24, [sp, #-16]!
		0xaa0003f3,                   // mov x19, x0 (JNIEnv)
		0xaa0203f4,                   // mov x20, x2 (int[])
		0xaa1e03f6,                   // mov x22, x30 (caller return address)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xd2800002,                   // mov x2, #0 (isCopy)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(187)<<10, // ldr x8, [x8, #1496] (JNIEnv.GetIntArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xaa0003f5,                   // mov x21, x0 (elements)
		0xb94006a8,                   // ldr w8, [x21, #4]
		0x11001d08,                   // add w8, w8, #7
		0xb90006a8,                   // str w8, [x21, #4]
		0x2a0803f7,                   // mov w23, w8 (result survives release)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xaa1503e2,                   // mov x2, x21
		0xd2800003,                   // mov x3, #0 (JNI_DEFAULT)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(195)<<10, // ldr x8, [x8, #1560] (JNIEnv.ReleaseIntArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0x2a1703e0,                   // mov w0, w23
		0xa8c163f7,                   // ldp x23, x24, [sp], #16
		0xa8c15bf5,                   // ldp x21, x22, [sp], #16
		0xa8c153f3,                   // ldp x19, x20, [sp], #16
		0xd65f03c0,                   // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeLongArrayModifyFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3,                   // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                   // stp x21, x22, [sp, #-16]!
		0xa9bf63f7,                   // stp x23, x24, [sp, #-16]!
		0xaa0003f3,                   // mov x19, x0 (JNIEnv)
		0xaa0203f4,                   // mov x20, x2 (long[])
		0xaa1e03f6,                   // mov x22, x30 (caller return address)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xd2800002,                   // mov x2, #0 (isCopy)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(188)<<10, // ldr x8, [x8, #1504] (JNIEnv.GetLongArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xaa0003f5,                   // mov x21, x0 (elements)
		0xf94006a8,                   // ldr x8, [x21, #8]
		0x91001d08,                   // add x8, x8, #7
		0xf90006a8,                   // str x8, [x21, #8]
		0xaa0803f7,                   // mov x23, x8 (result survives release)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xaa1503e2,                   // mov x2, x21
		0xd2800003,                   // mov x3, #0 (JNI_DEFAULT)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(196)<<10, // ldr x8, [x8, #1568] (JNIEnv.ReleaseLongArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xaa1703e0,                   // mov x0, x23
		0xa8c163f7,                   // ldp x23, x24, [sp], #16
		0xa8c15bf5,                   // ldp x21, x22, [sp], #16
		0xa8c153f3,                   // ldp x19, x20, [sp], #16
		0xd65f03c0,                   // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeBooleanArrayModifyFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3,                   // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                   // stp x21, x22, [sp, #-16]!
		0xa9bf63f7,                   // stp x23, x24, [sp, #-16]!
		0xaa0003f3,                   // mov x19, x0 (JNIEnv)
		0xaa0203f4,                   // mov x20, x2 (boolean[])
		0xaa1e03f6,                   // mov x22, x30 (caller return address)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xd2800002,                   // mov x2, #0 (isCopy)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(183)<<10, // ldr x8, [x8, #1464] (JNIEnv.GetBooleanArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xaa0003f5,                   // mov x21, x0 (elements)
		0x39400aa8,                   // ldrb w8, [x21, #2]
		0x390002a8,                   // strb w8, [x21]
		0x2a0803f7,                   // mov w23, w8 (result survives release)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xaa1503e2,                   // mov x2, x21
		0xd2800003,                   // mov x3, #0 (JNI_DEFAULT)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(191)<<10, // ldr x8, [x8, #1528] (JNIEnv.ReleaseBooleanArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0x2a1703e0,                   // mov w0, w23
		0xa8c163f7,                   // ldp x23, x24, [sp], #16
		0xa8c15bf5,                   // ldp x21, x22, [sp], #16
		0xa8c153f3,                   // ldp x19, x20, [sp], #16
		0xd65f03c0,                   // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNative16BitArrayModifyFixture(symbol string, getSlot, releaseSlot int, load, increment uint32) []byte {
	words := []uint32{
		0xa9bf53f3,                           // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                           // stp x21, x22, [sp, #-16]!
		0xa9bf63f7,                           // stp x23, x24, [sp, #-16]!
		0xaa0003f3,                           // mov x19, x0 (JNIEnv)
		0xaa0203f4,                           // mov x20, x2 (array)
		0xaa1e03f6,                           // mov x22, x30 (caller return address)
		0xaa1303e0,                           // mov x0, x19
		0xaa1403e1,                           // mov x1, x20
		0xd2800002,                           // mov x2, #0 (isCopy)
		0xf9400008,                           // ldr x8, [x0]
		0xf9400108 | uint32(getSlot)<<10,     // load GetChar/ShortArrayElements slot
		0xd63f0100,                           // blr x8
		0xaa1603fe,                           // mov x30, x22
		0xaa0003f5,                           // mov x21, x0 (elements)
		load,                                 // ldrh/ldrsh w8, [x21, #2]
		increment,                            // add w8, w8, #n
		0x790006a8,                           // strh w8, [x21, #2]
		0x2a0803f7,                           // mov w23, w8 (JNI int result before 16-bit store truncation)
		0xaa1303e0,                           // mov x0, x19
		0xaa1403e1,                           // mov x1, x20
		0xaa1503e2,                           // mov x2, x21
		0xd2800003,                           // mov x3, #0 (JNI_DEFAULT)
		0xf9400008,                           // ldr x8, [x0]
		0xf9400108 | uint32(releaseSlot)<<10, // load ReleaseChar/ShortArrayElements slot
		0xd63f0100,                           // blr x8
		0xaa1603fe,                           // mov x30, x22
		0x2a1703e0,                           // mov w0, w23
		0xa8c163f7,                           // ldp x23, x24, [sp], #16
		0xa8c15bf5,                           // ldp x21, x22, [sp], #16
		0xa8c153f3,                           // ldp x19, x20, [sp], #16
		0xd65f03c0,                           // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeDoubleArrayModifyFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3,                   // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                   // stp x21, x22, [sp, #-16]!
		0xa9bf63f7,                   // stp x23, x24, [sp, #-16]!
		0xaa0003f3,                   // mov x19, x0 (JNIEnv)
		0xaa0203f4,                   // mov x20, x2 (double[])
		0xaa1e03f6,                   // mov x22, x30 (caller return address)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xd2800002,                   // mov x2, #0 (isCopy)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(190)<<10, // ldr x8, [x8, #1520] (JNIEnv.GetDoubleArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xaa0003f5,                   // mov x21, x0 (elements)
		0xf94006a8,                   // ldr x8, [x21, #8] (4.0)
		0xd2e00209,                   // movz x9, #0x10, lsl #48
		0xca090108,                   // eor x8, x8, x9 (toggle exponent bit: 4.0 -> 2.0)
		0xf90006a8,                   // str x8, [x21, #8]
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xaa1503e2,                   // mov x2, x21
		0xd2800003,                   // mov x3, #0 (JNI_DEFAULT)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(198)<<10, // ldr x8, [x8, #1584] (JNIEnv.ReleaseDoubleArrayElements)
		0xd63f0100,                   // blr x8
		0x52800020,                   // mov w0, #1 (native completion marker)
		0xaa1603fe,                   // mov x30, x22
		0xa8c163f7,                   // ldp x23, x24, [sp], #16
		0xa8c15bf5,                   // ldp x21, x22, [sp], #16
		0xa8c153f3,                   // ldp x19, x20, [sp], #16
		0xd65f03c0,                   // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeDoubleArrayCreateFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3,                   // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                   // stp x21, x22, [sp, #-16]!
		0xaa0003f3,                   // mov x19, x0 (JNIEnv)
		0xaa1e03f6,                   // mov x22, x30 (caller return address)
		0xaa1303e0,                   // mov x0, x19
		0xd2800041,                   // mov x1, #2 (NewDoubleArray length)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(182)<<10, // ldr x8, [x8, #1456] (JNIEnv.NewDoubleArray)
		0xd63f0100,                   // blr x8
		0xaa0003f4,                   // mov x20, x0 (new double[])
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xd2800002,                   // mov x2, #0 (isCopy)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(190)<<10, // ldr x8, [x8, #1520] (JNIEnv.GetDoubleArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xaa0003f5,                   // mov x21, x0 (elements)
		0xf90002bf,                   // str xzr, [x21] (element 0 = 0.0)
		0xd2e80008,                   // movz x8, #0x4000, lsl #48 (2.0)
		0xf90006a8,                   // str x8, [x21, #8] (element 1 = 2.0)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xaa1503e2,                   // mov x2, x21
		0xd2800003,                   // mov x3, #0 (JNI_DEFAULT)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(198)<<10, // ldr x8, [x8, #1584] (JNIEnv.ReleaseDoubleArrayElements)
		0xd63f0100,                   // blr x8
		0xaa1403e0,                   // mov x0, x20 (return new array)
		0xaa1603fe,                   // mov x30, x22
		0xa8c15bf5,                   // ldp x21, x22, [sp], #16
		0xa8c153f3,                   // ldp x19, x20, [sp], #16
		0xd65f03c0,                   // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringArrayCreateFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3,                   // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                   // stp x21, x22, [sp, #-16]!
		0xaa0003f3,                   // mov x19, x0 (JNIEnv)
		0xaa0203f4,                   // mov x20, x2 (initial jstring)
		0xaa1e03f6,                   // mov x22, x30 (caller return address)
		0xaa1303e0,                   // mov x0, x19
		0xaa1403e1,                   // mov x1, x20
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(31)<<10,  // ldr x8, [x8, #248] (JNIEnv.GetObjectClass)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xaa0003f5,                   // mov x21, x0 (java/lang/String class)
		0xaa1303e0,                   // mov x0, x19
		0xd2800041,                   // mov x1, #2 (NewObjectArray length)
		0xaa1503e2,                   // mov x2, x21 (component class)
		0xaa1403e3,                   // mov x3, x20 (initial element)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(172)<<10, // ldr x8, [x8, #1376] (JNIEnv.NewObjectArray)
		0xd63f0100,                   // blr x8
		0xaa1603fe,                   // mov x30, x22
		0xa8c15bf5,                   // ldp x21, x22, [sp], #16
		0xa8c153f3,                   // ldp x19, x20, [sp], #16
		0xd65f03c0,                   // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeNewObjectAFixture(symbol, className string) []byte {
	words := []uint32{
		0xa9bf53f3,                     // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                     // stp x21, x22, [sp, #-16]!
		0xaa0003f3,                     // mov x19, x0 (JNIEnv)
		0xaa1e03f6,                     // mov x22, x30 (native caller return address)
		0xaa1303e0,                     // mov x0, x19
		0,                              // adr x1, class name
		0xf9400008,                     // ldr x8, [x0]
		0xf9400108 | uint32(6)<<10,     // ldr x8, [x8, #48] (JNIEnv.FindClass)
		0xd63f0100,                     // blr x8
		0xaa1603fe,                     // mov x30, x22
		0xaa0003f5,                     // mov x21, x0 (jclass)
		0xaa1303e0,                     // mov x0, x19
		0xaa1503e1,                     // mov x1, x21
		0,                              // adr x2, "<init>"
		0,                              // adr x3, "(I)V"
		0xf9400008,                     // ldr x8, [x0]
		0xf9400108 | uint32(33)<<10,    // ldr x8, [x8, #264] (JNIEnv.GetMethodID)
		0xd63f0100,                     // blr x8
		0xaa1603fe,                     // mov x30, x22
		0xaa0003f4,                     // mov x20, x0 (jmethodID)
		0xd10043ff,                     // sub sp, sp, #16
		0x52800000 | uint32(73)<<5 | 8, // mov w8, #73 (jvalue.i)
		0xb90003e8,                     // str w8, [sp]
		0xaa1303e0,                     // mov x0, x19
		0xaa1503e1,                     // mov x1, x21
		0xaa1403e2,                     // mov x2, x20
		0x910003e3,                     // mov x3, sp
		0xf9400008,                     // ldr x8, [x0]
		0xf9400108 | uint32(30)<<10,    // ldr x8, [x8, #240] (JNIEnv.NewObjectA)
		0xd63f0100,                     // blr x8
		0x910043ff,                     // add sp, sp, #16
		0xaa1603fe,                     // mov x30, x22
		0xa8c15bf5,                     // ldp x21, x22, [sp], #16
		0xa8c153f3,                     // ldp x19, x20, [sp], #16
		0xd65f03c0,                     // ret
	}
	classOffset := len(words) * 4
	initOffset := classOffset + len(className) + 1
	signatureOffset := initOffset + len("<init>") + 1
	data := append([]byte(className), 0)
	data = append(data, "<init>"...)
	data = append(data, 0)
	data = append(data, "(I)V"...)
	data = append(data, 0)
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI NewObjectA fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[5] = adr(1, 5, classOffset)
	words[13] = adr(2, 13, initOffset)
	words[14] = adr(3, 14, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeNewObjectVariadicFixture(symbol, className string, slot int) []byte {
	words := []uint32{
		0xa9bf53f3,                  // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5,                  // stp x21, x22, [sp, #-16]!
		0xaa0003f3,                  // mov x19, x0 (JNIEnv)
		0xaa1e03f6,                  // mov x22, x30 (native caller return address)
		0xaa1303e0,                  // mov x0, x19
		0,                           // adr x1, class name
		0xf9400008,                  // ldr x8, [x0]
		0xf9400108 | uint32(6)<<10,  // ldr x8, [x8, #48] (JNIEnv.FindClass)
		0xd63f0100,                  // blr x8
		0xaa1603fe,                  // mov x30, x22
		0xaa0003f5,                  // mov x21, x0 (jclass)
		0xaa1303e0,                  // mov x0, x19
		0xaa1503e1,                  // mov x1, x21
		0,                           // adr x2, "<init>"
		0,                           // adr x3, "(I)V"
		0xf9400008,                  // ldr x8, [x0]
		0xf9400108 | uint32(33)<<10, // ldr x8, [x8, #264] (JNIEnv.GetMethodID)
		0xd63f0100,                  // blr x8
		0xaa1603fe,                  // mov x30, x22
		0xaa0003f4,                  // mov x20, x0 (jmethodID)
	}
	switch slot {
	case 28:
		words = append(words,
			0x52800000|uint32(73)<<5|3,  // mov w3, #73 (variadic jint)
			0xaa1303e0,                  // mov x0, x19
			0xaa1503e1,                  // mov x1, x21
			0xaa1403e2,                  // mov x2, x20
			0xf9400008,                  // ldr x8, [x0]
			0xf9400108|uint32(slot)<<10, // ldr x8, [x8, #224] (JNIEnv.NewObject)
			0xd63f0100,                  // blr x8
		)
	case 29:
		words = append(words,
			0xd10303ff,                  // sub sp, sp, #192 (AArch64 register save area + va_list)
			0x52800000|uint32(73)<<5|8,  // mov w8, #73
			0xf9000fe8,                  // str x8, [sp, #24] (saved x3: first variadic jint)
			0x910303e9,                  // add x9, sp, #192
			0xf90043e9,                  // str x9, [sp, #128] (va_list.stack)
			0x910103e9,                  // add x9, sp, #64
			0xf90047e9,                  // str x9, [sp, #136] (va_list.gr_top)
			0x910303e9,                  // add x9, sp, #192
			0xf9004be9,                  // str x9, [sp, #144] (va_list.vr_top)
			0x128004ea,                  // movn w10, #39 (va_list.gr_offs = -40, next x3)
			0xb9009bea,                  // str w10, [sp, #152]
			0x12800fea,                  // movn w10, #127 (va_list.vr_offs = -128)
			0xb9009fea,                  // str w10, [sp, #156]
			0xaa1303e0,                  // mov x0, x19
			0xaa1503e1,                  // mov x1, x21
			0xaa1403e2,                  // mov x2, x20
			0x910203e3,                  // add x3, sp, #128 (va_list)
			0xf9400008,                  // ldr x8, [x0]
			0xf9400108|uint32(slot)<<10, // ldr x8, [x8, #232] (JNIEnv.NewObjectV)
			0xd63f0100,                  // blr x8
			0x910303ff,                  // add sp, sp, #192
		)
	default:
		panic(fmt.Sprintf("JNI NewObject variadic fixture does not support slot %d", slot))
	}
	words = append(words,
		0xaa1603fe, // mov x30, x22
		0xa8c15bf5, // ldp x21, x22, [sp], #16
		0xa8c153f3, // ldp x19, x20, [sp], #16
		0xd65f03c0, // ret
	)
	classOffset := len(words) * 4
	initOffset := classOffset + len(className) + 1
	signatureOffset := initOffset + len("<init>") + 1
	data := append([]byte(className), 0)
	data = append(data, "<init>"...)
	data = append(data, 0)
	data = append(data, "(I)V"...)
	data = append(data, 0)
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI NewObject variadic fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[5] = adr(1, 5, classOffset)
	words[13] = adr(2, 13, initOffset)
	words[14] = adr(3, 14, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeObjectArrayStoreFixture(symbol string) []byte {
	words := []uint32{
		0xf9400008,                   // ldr x8, [x0] (JNIEnv table)
		0xaa0203e1,                   // mov x1, x2 (jobjectArray)
		0xd2800002,                   // mov x2, #0 (first element)
		0xf9400108 | uint32(174)<<10, // ldr x8, [x8, #1392] (JNIEnv.SetObjectArrayElement)
		0xd61f0100,                   // br x8 (tail-call; preserve the native return address)
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeObjectArrayStoreClearFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3,                   // stp x19, x20, [sp, #-16]!
		0xa9bf7bf5,                   // stp x21, x30, [sp, #-16]!
		0xaa0003f3,                   // mov x19, x0 (JNIEnv)
		0xaa0203e1,                   // mov x1, x2 (jobjectArray)
		0xd2800002,                   // mov x2, #0 (first element)
		0xf9400008,                   // ldr x8, [x0] (JNIEnv table)
		0xf9400108 | uint32(174)<<10, // ldr x8, [x8, #1392] (JNIEnv.SetObjectArrayElement)
		0xd63f0100,                   // blr x8
		0xaa1303e0,                   // mov x0, x19 (JNIEnv)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(228)<<10, // ldr x8, [x8, #1824] (JNIEnv.ExceptionCheck)
		0xd63f0100,                   // blr x8
		0xaa0003f4,                   // mov x20, x0 (jboolean pending)
		0xaa1303e0,                   // mov x0, x19 (JNIEnv)
		0xf9400008,                   // ldr x8, [x0]
		0xf9400108 | uint32(17)<<10,  // ldr x8, [x8, #136] (JNIEnv.ExceptionClear)
		0xd63f0100,                   // blr x8
		0xaa1403e0,                   // mov x0, x20 (return jboolean)
		0xa8c17bf5,                   // ldp x21, x30, [sp], #16
		0xa8c153f3,                   // ldp x19, x20, [sp], #16
		0xd65f03c0,                   // ret
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeInstanceCallbackFixture(symbol string) []byte {
	words := []uint32{
		0xa9bf53f3, // stp x19, x20, [sp, #-16]!
		0xa9bf5bf5, // stp x21, x22, [sp, #-16]!
		0xa9bf63f7, // stp x23, x24, [sp, #-16]!
		0xaa0003f3, // mov x19, x0 (JNIEnv)
		0xaa0103f4, // mov x20, x1 (receiver)
		0x2a0203f5, // mov w21, w2 (delta)
		0xaa1e03f8, // mov x24, x30 (native caller return address)
		0xaa1303e0, // mov x0, x19
		0xaa1403e1, // mov x1, x20
		0xf9400008, // ldr x8, [x0]
		0xf9400108 | uint32(31)<<10,
		0xd63f0100,                  // blr x8 (GetObjectClass)
		0xaa0003f6,                  // mov x22, x0 (jclass)
		0xaa1303e0,                  // mov x0, x19
		0xaa1603e1,                  // mov x1, x22
		0,                           // adr x2, "recordNative"
		0,                           // adr x3, "(I)V"
		0xf9400008,                  // ldr x8, [x0]
		0xf9400108 | uint32(33)<<10, // ldr x8, [x8, #264] (GetMethodID)
		0xd63f0100,                  // blr x8
		0xaa0003f7,                  // mov x23, x0 (jmethodID)
		0xd10043ff,                  // sub sp, sp, #16
		0xb90003f5,                  // str w21, [sp] (jvalue.i)
		0xaa1303e0,                  // mov x0, x19
		0xaa1403e1,                  // mov x1, x20
		0xaa1703e2,                  // mov x2, x23
		0x910003e3,                  // mov x3, sp
		0xf9400008,                  // ldr x8, [x0]
		0xf9400108 | uint32(63)<<10, // ldr x8, [x8, #504] (CallVoidMethodA)
		0xd63f0100,                  // blr x8
		0x910043ff,                  // add sp, sp, #16
		0xaa1303e0,                  // mov x0, x19
		0xaa1603e1,                  // mov x1, x22
		0,                           // adr x2, "readNativeValue"
		0,                           // adr x3, "()I"
		0xf9400008,                  // ldr x8, [x0]
		0xf9400108 | uint32(33)<<10, // ldr x8, [x8, #264] (GetMethodID)
		0xd63f0100,                  // blr x8
		0xaa0003f7,                  // mov x23, x0 (jmethodID)
		0xaa1303e0,                  // mov x0, x19
		0xaa1403e1,                  // mov x1, x20
		0xaa1703e2,                  // mov x2, x23
		0xd2800003,                  // mov x3, #0 (no jvalue arguments)
		0xf9400008,                  // ldr x8, [x0]
		0xf9400108 | uint32(51)<<10, // ldr x8, [x8, #408] (CallIntMethodA)
		0xd63f0100,                  // blr x8
		0xaa1803fe,                  // mov x30, x24
		0xa8c163f7,                  // ldp x23, x24, [sp], #16
		0xa8c15bf5,                  // ldp x21, x22, [sp], #16
		0xa8c153f3,                  // ldp x19, x20, [sp], #16
		0xd65f03c0,                  // ret
	}
	data := []byte("recordNative\x00(I)V\x00readNativeValue\x00()I\x00")
	dataOffset := len(words) * 4
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[15] = adr(2, 15, dataOffset)
	words[16] = adr(3, 16, dataOffset+len("recordNative")+1)
	words[33] = adr(2, 33, dataOffset+len("recordNative")+1+len("(I)V")+1)
	words[34] = adr(3, 34, dataOffset+len("recordNative")+1+len("(I)V")+1+len("readNativeValue")+1)
	code := make([]byte, dataOffset+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[dataOffset:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeNoArgCallbackFixture(symbol, methodName, signature string, slot int) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	usesVAList := slot >= 35 && slot <= 62 && slot%3 == 2
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                  // mov x20, x1 (receiver)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f5)                  // mov x21, x0 (jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1503e1)                  // mov x1, x21
	adrName = emit(0)                 // adr x2, callback method name
	adrSignature = emit(0)            // adr x3, callback method descriptor
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f5)                  // mov x21, x0 (jmethodID)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1503e2)                  // mov x2, x21
	if usesVAList {
		emit(0xd10083ff) // sub sp, sp, #32 (empty va_list)
		emit(0x910083e9) // add x9, sp, #32 (valid empty stack/save areas)
		emit(0xf90003e9) // str x9, [sp] (va_list.__stack)
		emit(0xf90007e9) // str x9, [sp, #8] (va_list.__gr_top)
		emit(0xf9000be9) // str x9, [sp, #16] (va_list.__vr_top)
		emit(0xb9001bff) // str wzr, [sp, #24] (va_list.__gr_offs)
		emit(0xb9001fff) // str wzr, [sp, #28] (va_list.__vr_offs)
		emit(0x910003e3) // mov x3, sp (va_list)
	} else {
		emit(0xd2800003) // mov x3, #0 (no jvalue or variadic arguments)
	}
	emit(0xf9400008)                    // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(slot)<<10) // ldr x8, [x8, #slot*8] (CallObjectMethod variant)
	emit(0xd63f0100)                    // blr x8
	if usesVAList {
		emit(0x910083ff) // add sp, sp, #32
	}
	emit(0xaa1603fe) // restore the native caller return address
	emit(0xa8c15bf5) // ldp x21, x22, [sp], #16
	emit(0xa8c153f3) // ldp x19, x20, [sp], #16
	emit(0xd65f03c0) // ret; jobject result remains in x0
	nameOffset := len(words) * 4
	data := []byte(methodName + "\x00" + signature + "\x00")
	signatureOffset := nameOffset + len(methodName) + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI object callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringLengthCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (jstring argument)
	emit(0xaa1e03f5)                  // mov x21, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f6)                  // mov x22, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1603e1)                  // mov x1, x22
	adrName = emit(0)                 // adr x2, "length"
	adrSignature = emit(0)            // adr x3, "()I"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jmethodID)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1703e2)                  // mov x2, x23
	emit(0xaa1f03e3)                  // mov x3, xzr (empty jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(51)<<10) // ldr x8, [x8, #408] (CallIntMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa1503fe)                  // mov x30, x21 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jint result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("length\x00()I\x00")
	signatureOffset := nameOffset + len("length") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringCharAtCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (jstring argument)
	emit(0x2a0303f5)                  // mov w21, w3 (String.charAt index)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "charAt"
	adrSignature = emit(0)            // adr x3, "(I)C"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xb90003f5)                  // str w21, [sp] (jvalue.i)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(45)<<10) // ldr x8, [x8, #360] (CallCharMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jchar result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("charAt\x00(I)C\x00")
	signatureOffset := nameOffset + len("charAt") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.charAt callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringEqualsCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (left jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (right jobject)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "equals"
	adrSignature = emit(0)            // adr x3, "(Ljava/lang/Object;)Z"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.l)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(39)<<10) // ldr x8, [x8, #312] (CallBooleanMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jboolean result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("equals\x00(Ljava/lang/Object;)Z\x00")
	signatureOffset := nameOffset + len("equals") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.equals callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringStartsWithCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (receiver jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (prefix jobject)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "startsWith"
	adrSignature = emit(0)            // adr x3, "(Ljava/lang/String;)Z"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.l)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(39)<<10) // ldr x8, [x8, #312] (CallBooleanMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jboolean result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("startsWith\x00(Ljava/lang/String;)Z\x00")
	signatureOffset := nameOffset + len("startsWith") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.startsWith callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringIndexOfCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (receiver jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (needle jobject)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "indexOf"
	adrSignature = emit(0)            // adr x3, "(Ljava/lang/String;)I"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.l)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(51)<<10) // ldr x8, [x8, #408] (CallIntMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jint result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("indexOf\x00(Ljava/lang/String;)I\x00")
	signatureOffset := nameOffset + len("indexOf") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.indexOf callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringSubstringCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (receiver jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (UTF-16 substring start)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "substring"
	adrSignature = emit(0)            // adr x3, "(I)Ljava/lang/String;"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xb90003f5)                  // str w21, [sp] (jvalue.i)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(36)<<10) // ldr x8, [x8, #288] (CallObjectMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jobject result remains in x0)
	nameOffset := len(words) * 4
	data := []byte("substring\x00(I)Ljava/lang/String;\x00")
	signatureOffset := nameOffset + len("substring") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.substring callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringConcatCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (receiver jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (suffix jstring)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "concat"
	adrSignature = emit(0)            // adr x3, "(Ljava/lang/String;)Ljava/lang/String;"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.l)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(36)<<10) // ldr x8, [x8, #288] (CallObjectMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jobject result remains in x0)
	nameOffset := len(words) * 4
	data := []byte("concat\x00(Ljava/lang/String;)Ljava/lang/String;\x00")
	signatureOffset := nameOffset + len("concat") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.concat callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringCompareToCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (receiver jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (other jstring)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "compareTo"
	adrSignature = emit(0)            // adr x3, "(Ljava/lang/String;)I"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.l)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(51)<<10) // ldr x8, [x8, #408] (CallIntMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jint result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("compareTo\x00(Ljava/lang/String;)I\x00")
	signatureOffset := nameOffset + len("compareTo") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.compareTo callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringContainsCallbackFixture(symbol string) []byte {
	return elfNativeStringBooleanMethodCallbackFixture(symbol, "contains", "(Ljava/lang/CharSequence;)Z")
}

func elfNativeStringBooleanMethodCallbackFixture(symbol, methodName, signature string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (receiver jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (CharSequence jstring)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, nombre del método String
	adrSignature = emit(0)            // adr x3, descriptor del método
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.l)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(39)<<10) // ldr x8, [x8, #312] (CallBooleanMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jboolean result remains in w0)
	nameOffset := len(words) * 4
	data := []byte(methodName + "\x00" + signature + "\x00")
	signatureOffset := nameOffset + len(methodName) + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String boolean callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

// elfNativeStringRegionMatchesCallbackFixture invokes the case-insensitive five-argument
// String.regionMatches overload. The DEX supplies both strings; this ARM64 fixture builds the
// jvalue slots for (true, 0, other, 0, 2) and calls CallBooleanMethodA.
func elfNativeStringRegionMatchesCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (String receiver)
	emit(0xaa0303f5)                  // mov x21, x3 (other jstring)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, method name
	adrSignature = emit(0)            // adr x3, method descriptor
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd100c3ff)                  // sub sp, sp, #48
	for offset := 0; offset <= 40; offset += 8 {
		imm12 := uint32(offset / 8)
		emit(0xf90003ff | imm12<<10) // str xzr, [sp, #offset] (clear each jvalue slot)
	}
	emit(0x52800039)                  // movz w25, #1 (JNI_TRUE)
	emit(0xb90003f9)                  // str w25, [sp] (jvalue.z)
	emit(0xf9000bf5)                  // str x21, [sp, #16] (jvalue.l: other String)
	emit(0x5280005a)                  // movz w26, #2
	emit(0xb90023fa)                  // str w26, [sp, #32] (jvalue.i: length)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(39)<<10) // ldr x8, [x8, #312] (CallBooleanMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x9100c3ff)                  // add sp, sp, #48
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jboolean result remains in w0)
	nameOffset := len(words) * 4
	name, signature := "regionMatches", "(ZILjava/lang/String;II)Z"
	data := []byte(name + "\x00" + signature + "\x00")
	signatureOffset := nameOffset + len(name) + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.regionMatches fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStringEndsWithCallbackFixture(symbol string) []byte {
	return elfNativeStringBooleanMethodCallbackFixture(symbol, "endsWith", "(Ljava/lang/String;)Z")
}

func elfNativeStringLastIndexOfCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0203f4)                  // mov x20, x2 (receiver jstring)
	emit(0xaa0303f5)                  // mov x21, x3 (search jstring)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (String jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "lastIndexOf"
	adrSignature = emit(0)            // adr x3, "(Ljava/lang/String;)I"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f8)                  // mov x24, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.l)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1803e2)                  // mov x2, x24
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(51)<<10) // ldr x8, [x8, #408] (CallIntMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // mov x30, x22 (restore native caller return address)
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jint result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("lastIndexOf\x00(Ljava/lang/String;)I\x00")
	signatureOffset := nameOffset + len("lastIndexOf") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI String.lastIndexOf callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeBooleanCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                  // mov x20, x1 (receiver)
	emit(0x2a0203f5)                  // mov w21, w2 (int argument)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "isPositive"
	adrSignature = emit(0)            // adr x3, "(I)Z"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xb90003f5)                  // str w21, [sp] (jvalue.i)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1703e2)                  // mov x2, x23
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(39)<<10) // ldr x8, [x8, #312] (CallBooleanMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // restore the native caller return address
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jboolean result remains in x0)
	nameOffset := len(words) * 4
	data := []byte("isPositive\x00(I)Z\x00")
	signatureOffset := nameOffset + len("isPositive") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI boolean callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeLongCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                  // mov x20, x1 (receiver)
	emit(0xaa0203f5)                  // mov x21, x2 (long argument)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "addSeven"
	adrSignature = emit(0)            // adr x3, "(J)J"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16
	emit(0xf90003f5)                  // str x21, [sp] (jvalue.j)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1703e2)                  // mov x2, x23
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(54)<<10) // ldr x8, [x8, #432] (CallLongMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // restore the native caller return address
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jlong result remains in x0)
	nameOffset := len(words) * 4
	data := []byte("addSeven\x00(J)J\x00")
	signatureOffset := nameOffset + len("addSeven") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI long callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeDoubleCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                  // mov x20, x1 (receiver)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "readCallbackDouble"
	adrSignature = emit(0)            // adr x3, "()D"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16 (empty jvalue array)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1703e2)                  // mov x2, x23
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(60)<<10) // ldr x8, [x8, #480] (CallDoubleMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // restore the native caller return address
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jdouble result remains in d0)
	nameOffset := len(words) * 4
	data := []byte("readCallbackDouble\x00()D\x00")
	signatureOffset := nameOffset + len("readCallbackDouble") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI double callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeFloatCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                  // mov x20, x1 (receiver)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, "readCallbackFloat"
	adrSignature = emit(0)            // adr x3, "()F"
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16 (empty jvalue array)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1703e2)                  // mov x2, x23
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(57)<<10) // ldr x8, [x8, #456] (CallFloatMethodA)
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // restore the native caller return address
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (jfloat result remains in s0)
	nameOffset := len(words) * 4
	data := []byte("readCallbackFloat\x00()F\x00")
	signatureOffset := nameOffset + len("readCallbackFloat") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI float callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeNarrowCallbackFixture(symbol, methodName, signature string, slot uint32) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                  // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                  // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                  // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                  // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                  // mov x20, x1 (receiver)
	emit(0xaa1e03f6)                  // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(31)<<10) // ldr x8, [x8, #248] (GetObjectClass)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jclass)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1703e1)                  // mov x1, x23
	adrName = emit(0)                 // adr x2, callback name
	adrSignature = emit(0)            // adr x3, callback signature
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(33)<<10) // ldr x8, [x8, #264] (GetMethodID)
	emit(0xd63f0100)                  // blr x8
	emit(0xaa0003f7)                  // mov x23, x0 (jmethodID)
	emit(0xd10043ff)                  // sub sp, sp, #16 (empty jvalue array)
	emit(0xaa1303e0)                  // mov x0, x19
	emit(0xaa1403e1)                  // mov x1, x20
	emit(0xaa1703e2)                  // mov x2, x23
	emit(0x910003e3)                  // mov x3, sp (jvalue array)
	emit(0xf9400008)                  // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | slot<<10)       // load the selected Call*MethodA slot
	emit(0xd63f0100)                  // blr x8
	emit(0x910043ff)                  // add sp, sp, #16
	emit(0xaa1603fe)                  // restore the native caller return address
	emit(0xa8c163f7)                  // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                  // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                  // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                  // ret (integer result remains in x0)
	nameOffset := len(words) * 4
	data := append([]byte(methodName+"\x00"), []byte(signature+"\x00")...)
	signatureOffset := nameOffset + len(methodName) + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI narrow callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStaticIntCallbackFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                   // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                   // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                   // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                   // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                   // mov x20, x1 (jclass)
	emit(0xaa1e03f6)                   // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	adrName = emit(0)                  // adr x2, "sumStatic"
	adrSignature = emit(0)             // adr x3, "(II)I"
	emit(0xf9400008)                   // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(113)<<10) // ldr x8, [x8, #904] (GetStaticMethodID)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa0003f7)                   // mov x23, x0 (jmethodID)
	emit(0xd10043ff)                   // sub sp, sp, #16
	emit(0x52800175)                   // mov w21, #11
	emit(0x528003f8)                   // mov w24, #31 (x22 keeps the caller return address)
	emit(0xb90003f5)                   // str w21, [sp] (jvalue.i)
	emit(0xb9000bf8)                   // str w24, [sp, #8] (jvalue.i)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	emit(0xaa1703e2)                   // mov x2, x23
	emit(0x910003e3)                   // mov x3, sp (jvalue array)
	emit(0xf9400008)                   // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(131)<<10) // ldr x8, [x8, #1048] (CallStaticIntMethodA)
	emit(0xd63f0100)                   // blr x8
	emit(0x910043ff)                   // add sp, sp, #16
	emit(0xaa1603fe)                   // restore the native caller return address
	emit(0xa8c163f7)                   // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                   // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                   // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                   // ret (jint result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("sumStatic\x00(II)I\x00")
	signatureOffset := nameOffset + len("sumStatic") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI static int callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStaticIntVariadicCallbackFixture(symbol string, slot int, useVAList bool) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName, adrSignature := -1, -1
	emit(0xa9bf53f3)                   // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                   // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                   // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                   // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                   // mov x20, x1 (jclass)
	emit(0xaa1e03f6)                   // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	adrName = emit(0)                  // adr x2, "sumStatic"
	adrSignature = emit(0)             // adr x3, "(II)I"
	emit(0xf9400008)                   // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(113)<<10) // ldr x8, [x8, #904] (GetStaticMethodID)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa0003f7)                   // mov x23, x0 (jmethodID)
	if useVAList {
		emit(0xd10203ff) // sub sp, sp, #128
		emit(0x910103e9) // add x9, sp, #64 (stack and save-area base)
		emit(0xf90003e9) // str x9, [sp] (va_list.__stack)
		emit(0xf90007e9) // str x9, [sp, #8] (va_list.__gr_top)
		emit(0xf9000be9) // str x9, [sp, #16] (va_list.__vr_top)
		emit(0xb9001bff) // str wzr, [sp, #24] (va_list.__gr_offs)
		emit(0xb9001fff) // str wzr, [sp, #28] (va_list.__vr_offs)
		emit(0x52800175) // mov w21, #11
		emit(0x528003f8) // mov w24, #31
		emit(0xb90043f5) // str w21, [sp, #64] (first stack argument)
		emit(0xb9004bf8) // str w24, [sp, #72] (second stack argument)
	}
	emit(0xaa1303e0) // mov x0, x19
	emit(0xaa1403e1) // mov x1, x20
	emit(0xaa1703e2) // mov x2, x23
	if useVAList {
		emit(0x910003e3) // mov x3, sp (va_list pointer)
	} else {
		emit(0x52800163) // mov w3, #11 (first variadic argument)
		emit(0x528003e4) // mov w4, #31 (second variadic argument)
	}
	emit(0xf9400008)                    // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(slot)<<10) // load CallStaticIntMethod or MethodV
	emit(0xd63f0100)                    // blr x8
	if useVAList {
		emit(0x910203ff) // add sp, sp, #128
	}
	emit(0xaa1603fe) // restore native caller return address
	emit(0xa8c163f7) // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5) // ldp x21, x22, [sp], #16
	emit(0xa8c153f3) // ldp x19, x20, [sp], #16
	emit(0xd65f03c0) // ret (jint result remains in w0)
	nameOffset := len(words) * 4
	data := []byte("sumStatic\x00(II)I\x00")
	signatureOffset := nameOffset + len("sumStatic") + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI variadic callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStaticNoArgCallbackFixture(symbol, methodName, signature string, slot int) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                   // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                   // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                   // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                   // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                   // mov x20, x1 (jclass)
	emit(0xaa1e03f6)                   // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	adrName = emit(0)                  // adr x2, static method name
	adrSignature = emit(0)             // adr x3, static method descriptor
	emit(0xf9400008)                   // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(113)<<10) // ldr x8, [x8, #904] (GetStaticMethodID)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa0003f7)                   // mov x23, x0 (jmethodID)
	if slot == 115 {
		emit(0xd10083ff) // sub sp, sp, #32 (va_list)
		emit(0x910083e9) // add x9, sp, #32 (valid empty stack/save areas)
		emit(0xf90003e9) // str x9, [sp] (va_list.__stack)
		emit(0xf90007e9) // str x9, [sp, #8] (va_list.__gr_top)
		emit(0xf9000be9) // str x9, [sp, #16] (va_list.__vr_top)
		emit(0xb9001bff) // str wzr, [sp, #24] (va_list.__gr_offs)
		emit(0xb9001fff) // str wzr, [sp, #28] (va_list.__vr_offs)
	} else {
		emit(0xd10043ff) // sub sp, sp, #16 (empty jvalue array)
	}
	emit(0xaa1303e0)                    // mov x0, x19
	emit(0xaa1403e1)                    // mov x1, x20
	emit(0xaa1703e2)                    // mov x2, x23
	emit(0x910003e3)                    // mov x3, sp (argument array or va_list)
	emit(0xf9400008)                    // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(slot)<<10) // load CallStaticObjectMethod variant slot
	emit(0xd63f0100)                    // blr x8
	if slot == 115 {
		emit(0x910083ff) // add sp, sp, #32
	} else {
		emit(0x910043ff) // add sp, sp, #16
	}
	emit(0xaa1603fe) // restore the native caller return address
	emit(0xa8c163f7) // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5) // ldp x21, x22, [sp], #16
	emit(0xa8c153f3) // ldp x19, x20, [sp], #16
	emit(0xd65f03c0) // ret (JNI result register remains intact)
	nameOffset := len(words) * 4
	data := append([]byte(methodName+"\x00"), []byte(signature+"\x00")...)
	signatureOffset := nameOffset + len(methodName) + 1
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI static callback fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeScalarDoubleFixture(symbol string) []byte {
	words := []uint32{
		0x1e22c002, // fcvt d2, s0 (first JNI FP argument: float)
		0x1e612840, // fadd d0, d2, d1 (second JNI FP argument: double)
		0xd65f03c0, // ret (scalar double result remains in d0)
	}
	code := make([]byte, len(words)*4)
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStaticFieldIncrementFixture(symbol, fieldName, fieldType string, wide bool) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	getFieldSlot, setFieldSlot, increment := 150, 159, uint32(0x11000403)
	if wide {
		getFieldSlot, setFieldSlot, increment = 151, 160, 0x91000403
	}
	emit(0xa9bf53f3)                            // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                            // stp x21, x22, [sp, #-16]!
	emit(0xaa0003f3)                            // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                            // mov x20, x1 (jclass)
	emit(0xaa1e03f6)                            // mov x22, x30 (caller return address)
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	adrName = emit(0)                           // adr x2, field name
	adrSignature = emit(0)                      // adr x3, field signature
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9400108 | uint32(144)<<10)          // ldr x8, [x8, #1152] (JNIEnv.GetStaticFieldID)
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(0xaa0003f5)                            // mov x21, x0 (jfieldID)
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	emit(0xaa1503e2)                            // mov x2, x21
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9400108 | uint32(getFieldSlot)<<10) // ldr x8, [x8, #slot] (JNIEnv.GetStatic*Field)
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(increment)                             // add w3/x3, w0/x0, #1
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	emit(0xaa1503e2)                            // mov x2, x21
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9400108 | uint32(setFieldSlot)<<10) // ldr x8, [x8, #slot] (JNIEnv.SetStatic*Field)
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(0xaa1303e0)                            // mov x0, x19
	emit(0xaa1403e1)                            // mov x1, x20
	emit(0xaa1503e2)                            // mov x2, x21
	emit(0xf9400008)                            // ldr x8, [x0]
	emit(0xf9400108 | uint32(getFieldSlot)<<10) // ldr x8, [x8, #slot] (JNIEnv.GetStatic*Field)
	emit(0xd63f0100)                            // blr x8
	emit(0xaa1603fe)                            // mov x30, x22
	emit(0xa8c15bf5)                            // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                            // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                            // ret
	nameOffset := len(words) * 4
	data := append([]byte(fieldName), 0)
	signatureOffset := len(data) + nameOffset
	data = append(data, fieldType...)
	data = append(data, 0)
	adr := func(register int, delta int) uint32 {
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, nameOffset-adrName*4)
	words[adrSignature] = adr(3, signatureOffset-adrSignature*4)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStaticFieldInitReadFixture(symbol, className, fieldName, fieldType string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrClass := -1
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                   // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                   // stp x21, x22, [sp, #-16]!
	emit(0xaa0003f3)                   // mov x19, x0 (JNIEnv)
	emit(0xaa1e03f6)                   // mov x22, x30 (caller return address)
	emit(0xaa1303e0)                   // mov x0, x19
	adrClass = emit(0)                 // adr x1, class name for FindClass
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(6)<<10)   // ldr x8, [x8, #48] (JNIEnv.FindClass)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003f5)                   // mov x21, x0 (jclass)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1503e1)                   // mov x1, x21
	adrName = emit(0)                  // adr x2, field name
	adrSignature = emit(0)             // adr x3, field signature
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(144)<<10) // ldr x8, [x8, #1152] (JNIEnv.GetStaticFieldID)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003f4)                   // mov x20, x0 (jfieldID)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1503e1)                   // mov x1, x21
	emit(0xaa1403e2)                   // mov x2, x20
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(150)<<10) // ldr x8, [x8, #1200] (JNIEnv.GetStaticIntField)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xa8c15bf5)                   // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                   // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                   // ret
	classOffset := len(words) * 4
	nameOffset := classOffset + len(className) + 1
	signatureOffset := nameOffset + len(fieldName) + 1
	data := append([]byte(className), 0)
	data = append(data, fieldName...)
	data = append(data, 0)
	data = append(data, fieldType...)
	data = append(data, 0)
	adr := func(register int, delta int) uint32 {
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrClass] = adr(1, classOffset-adrClass*4)
	words[adrName] = adr(2, nameOffset-adrName*4)
	words[adrSignature] = adr(3, signatureOffset-adrSignature*4)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeStaticFieldLookupFixture(symbol, className, fieldName, fieldType string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrClass, adrName, adrSignature := -1, -1, -1
	emit(0xa9bf53f3)                   // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                   // stp x21, x22, [sp, #-16]!
	emit(0xaa0003f3)                   // mov x19, x0 (JNIEnv)
	emit(0xaa1e03f6)                   // mov x22, x30 (native caller return address)
	emit(0xaa1303e0)                   // mov x0, x19
	adrClass = emit(0)                 // adr x1, class name for FindClass
	emit(0xf9400008)                   // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(6)<<10)   // ldr x8, [x8, #48] (FindClass)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // restore x30 after the callback
	emit(0xaa0003f5)                   // mov x21, x0 (jclass)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1503e1)                   // mov x1, x21
	adrName = emit(0)                  // adr x2, field name
	adrSignature = emit(0)             // adr x3, field signature
	emit(0xf9400008)                   // ldr x8, [x0] (JNIEnv table)
	emit(0xf9400108 | uint32(144)<<10) // ldr x8, [x8, #1152] (GetStaticFieldID)
	emit(0xd63f0100)                   // blr x8; return field id or zero with pending exception
	emit(0xaa1603fe)                   // restore x30 after the callback
	emit(0xa8c15bf5)                   // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                   // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                   // ret
	classOffset := len(words) * 4
	nameOffset := classOffset + len(className) + 1
	signatureOffset := nameOffset + len(fieldName) + 1
	data := append([]byte(className), 0)
	data = append(data, fieldName...)
	data = append(data, 0)
	data = append(data, fieldType...)
	data = append(data, 0)
	adr := func(register, instruction, target int) uint32 {
		delta := int64(target - instruction*4)
		if delta < -(1<<20) || delta >= 1<<20 {
			panic("JNI static field lookup fixture ADR target is out of range")
		}
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrClass] = adr(1, adrClass, classOffset)
	words[adrName] = adr(2, adrName, nameOffset)
	words[adrSignature] = adr(3, adrSignature, signatureOffset)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeObjectFieldRoundTripFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                   // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                   // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                   // stp x23, x24, [sp, #-16]!
	emit(0xaa0003f3)                   // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                   // mov x20, x1 (this)
	emit(0xaa0203f7)                   // mov x23, x2 (payload)
	emit(0xaa1e03f6)                   // mov x22, x30 (caller return address)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9407d08)                   // ldr x8, [x8, #248] (JNIEnv.GetObjectClass)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003f5)                   // mov x21, x0 (jclass)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1503e1)                   // mov x1, x21
	adrName = emit(0)                  // adr x2, "payload"
	adrSignature = emit(0)             // adr x3, "Ljava/lang/Object;"
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9417908)                   // ldr x8, [x8, #752] (JNIEnv.GetFieldID)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003f5)                   // mov x21, x0 (jfieldID)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	emit(0xaa1503e2)                   // mov x2, x21
	emit(0xaa1703e3)                   // mov x3, x23
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(104)<<10) // ldr x8, [x8, #832] (JNIEnv.SetObjectField)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	emit(0xaa1503e2)                   // mov x2, x21
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(95)<<10)  // ldr x8, [x8, #760] (JNIEnv.GetObjectField)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa1703e2)                   // mov x2, x23
	emit(0xaa0003e1)                   // mov x1, x0 (field value)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(24)<<10)  // ldr x8, [x8, #192] (JNIEnv.IsSameObject)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xa8c163f7)                   // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                   // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                   // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                   // ret
	nameOffset := len(words) * 4
	data := []byte("payload\x00Ljava/lang/Object;\x00")
	signatureOffset := nameOffset + len("payload\x00")
	adr := func(register int, delta int) uint32 {
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, nameOffset-adrName*4)
	words[adrSignature] = adr(3, signatureOffset-adrSignature*4)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

func elfNativeObjectArrayRoundTripFixture(symbol string) []byte {
	words := []uint32{}
	emit := func(instruction uint32) int {
		words = append(words, instruction)
		return len(words) - 1
	}
	adrName := -1
	adrSignature := -1
	emit(0xa9bf53f3)                   // stp x19, x20, [sp, #-16]!
	emit(0xa9bf5bf5)                   // stp x21, x22, [sp, #-16]!
	emit(0xa9bf63f7)                   // stp x23, x24, [sp, #-16]!
	emit(0xa9bf6bf9)                   // stp x25, x26, [sp, #-16]!
	emit(0xa9bf73fb)                   // stp x27, x28, [sp, #-16]!
	emit(0xaa0003f3)                   // mov x19, x0 (JNIEnv)
	emit(0xaa0103f4)                   // mov x20, x1 (this)
	emit(0xaa1e03f6)                   // mov x22, x30 (caller return address)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9407d08)                   // ldr x8, [x8, #248] (JNIEnv.GetObjectClass)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003f7)                   // mov x23, x0 (jclass)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1703e1)                   // mov x1, x23
	adrName = emit(0)                  // adr x2, "items"
	adrSignature = emit(0)             // adr x3, "[Ljava/lang/Object;"
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9417908)                   // ldr x8, [x8, #752] (JNIEnv.GetFieldID)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003f8)                   // mov x24, x0 (jfieldID)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1403e1)                   // mov x1, x20
	emit(0xaa1803e2)                   // mov x2, x24
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(95)<<10)  // ldr x8, [x8, #760] (JNIEnv.GetObjectField)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003f9)                   // mov x25, x0 (jobjectArray)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1903e1)                   // mov x1, x25
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(171)<<10) // ldr x8, [x8, #1368] (JNIEnv.GetArrayLength)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003fa)                   // mov x26, x0 (array length)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1903e1)                   // mov x1, x25
	emit(0xd2800002)                   // mov x2, #0
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(173)<<10) // ldr x8, [x8, #1384] (JNIEnv.GetObjectArrayElement)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa0003fb)                   // mov x27, x0 (first element)
	emit(0xaa1303e0)                   // mov x0, x19
	emit(0xaa1903e1)                   // mov x1, x25
	emit(0xd2800022)                   // mov x2, #1
	emit(0xaa1b03e3)                   // mov x3, x27
	emit(0xf9400008)                   // ldr x8, [x0]
	emit(0xf9400108 | uint32(174)<<10) // ldr x8, [x8, #1392] (JNIEnv.SetObjectArrayElement)
	emit(0xd63f0100)                   // blr x8
	emit(0xaa1603fe)                   // mov x30, x22
	emit(0xaa1a03e0)                   // mov x0, x26 (return the array length)
	emit(0xa8c173fb)                   // ldp x27, x28, [sp], #16
	emit(0xa8c16bf9)                   // ldp x25, x26, [sp], #16
	emit(0xa8c163f7)                   // ldp x23, x24, [sp], #16
	emit(0xa8c15bf5)                   // ldp x21, x22, [sp], #16
	emit(0xa8c153f3)                   // ldp x19, x20, [sp], #16
	emit(0xd65f03c0)                   // ret
	nameOffset := len(words) * 4
	data := []byte("items\x00[Ljava/lang/Object;\x00")
	signatureOffset := nameOffset + len("items\x00")
	adr := func(register int, delta int) uint32 {
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words[adrName] = adr(2, nameOffset-adrName*4)
	words[adrSignature] = adr(3, signatureOffset-adrSignature*4)
	code := make([]byte, len(words)*4+len(data))
	for index, word := range words {
		binary.LittleEndian.PutUint32(code[index*4:], word)
	}
	copy(code[len(words)*4:], data)
	return elfNativeSymbolFixtureCode(symbol, code)
}

// elfNativeDependencyFixture is a consumer DSO with one DT_NEEDED entry and one JUMP_SLOT
// relocation. Its exported JNI method loads the provider's function pointer and returns it.
func elfNativeDependencyFixture(needed, exported, imported string) []byte {
	const (
		textOffset    = 0x1000
		dynsymOffset  = 0x1100
		dynstrOffset  = 0x1180
		relaOffset    = 0x1240
		dynamicOffset = 0x1280
		shstrOffset   = 0x1340
		sectionTable  = 0x1400
		sectionCount  = 7
	)
	dynstr := []byte{0}
	addString := func(value string) uint32 {
		offset := uint32(len(dynstr))
		dynstr = append(dynstr, value...)
		dynstr = append(dynstr, 0)
		return offset
	}
	neededIndex := addString(needed)
	exportedIndex := addString(exported)
	importedIndex := addString(imported)
	shstr := []byte("\x00.text\x00.dynsym\x00.dynstr\x00.rela.dyn\x00.dynamic\x00.shstrtab\x00")
	file := make([]byte, sectionTable+sectionCount*64)
	copy(file[:4], []byte{0x7f, 'E', 'L', 'F'})
	file[4], file[5], file[6] = 2, 1, 1
	binary.LittleEndian.PutUint16(file[16:], uint16(elf.ET_DYN))
	binary.LittleEndian.PutUint16(file[18:], uint16(elf.EM_AARCH64))
	binary.LittleEndian.PutUint32(file[20:], 1)
	binary.LittleEndian.PutUint64(file[32:], 64)
	binary.LittleEndian.PutUint64(file[40:], sectionTable)
	binary.LittleEndian.PutUint16(file[52:], 64)
	binary.LittleEndian.PutUint16(file[54:], 56)
	binary.LittleEndian.PutUint16(file[56:], 2)
	binary.LittleEndian.PutUint16(file[58:], 64)
	binary.LittleEndian.PutUint16(file[60:], sectionCount)
	binary.LittleEndian.PutUint16(file[62:], sectionCount-1)
	programHeader := file[64:120]
	binary.LittleEndian.PutUint32(programHeader, uint32(elf.PT_LOAD))
	binary.LittleEndian.PutUint32(programHeader[4:], uint32(elf.PF_R|elf.PF_W|elf.PF_X))
	binary.LittleEndian.PutUint64(programHeader[32:], uint64(len(file)))
	binary.LittleEndian.PutUint64(programHeader[40:], uint64(len(file)))
	binary.LittleEndian.PutUint64(programHeader[48:], 0x1000)
	dynamicProgramHeader := file[120:176]
	binary.LittleEndian.PutUint32(dynamicProgramHeader, uint32(elf.PT_DYNAMIC))
	binary.LittleEndian.PutUint32(dynamicProgramHeader[4:], uint32(elf.PF_R|elf.PF_W))
	binary.LittleEndian.PutUint64(dynamicProgramHeader[8:], dynamicOffset)
	binary.LittleEndian.PutUint64(dynamicProgramHeader[16:], dynamicOffset)
	binary.LittleEndian.PutUint64(dynamicProgramHeader[32:], 9*16)
	binary.LittleEndian.PutUint64(dynamicProgramHeader[40:], 9*16)
	binary.LittleEndian.PutUint64(dynamicProgramHeader[48:], 8)
	// Save the caller's LR around the indirect provider call; the literal load reads the relocated
	// JUMP_SLOT at 0x1040 from PC 0x1004.
	copy(file[textOffset:], []byte{
		0xf3, 0x7b, 0xbf, 0xa9, // stp x19, x30, [sp, #-16]!
		0xe8, 0x01, 0x00, 0x58, // ldr x8, 0x1040
		0x00, 0x01, 0x3f, 0xd6, // blr x8
		0xf3, 0x7b, 0xc1, 0xa8, // ldp x19, x30, [sp], #16
		0xc0, 0x03, 0x5f, 0xd6, // ret
	})
	dynsym := file[dynsymOffset : dynsymOffset+72]
	binary.LittleEndian.PutUint32(dynsym[24:], exportedIndex)
	dynsym[28] = byte(elf.STB_GLOBAL)<<4 | byte(elf.STT_FUNC)
	binary.LittleEndian.PutUint16(dynsym[30:], 1)
	binary.LittleEndian.PutUint64(dynsym[32:], textOffset)
	binary.LittleEndian.PutUint64(dynsym[40:], 20)
	binary.LittleEndian.PutUint32(dynsym[48:], importedIndex)
	dynsym[52] = byte(elf.STB_GLOBAL)<<4 | byte(elf.STT_FUNC)
	copy(file[dynstrOffset:], dynstr)
	rela := file[relaOffset : relaOffset+24]
	binary.LittleEndian.PutUint64(rela, 0x1040)
	binary.LittleEndian.PutUint64(rela[8:], uint64(2)<<32|1026) // R_AARCH64_JUMP_SLOT, dynsym 2
	dynamic := file[dynamicOffset : dynamicOffset+9*16]
	putDynamic := func(index int, tag elf.DynTag, value uint64) {
		entry := dynamic[index*16 : (index+1)*16]
		binary.LittleEndian.PutUint64(entry, uint64(tag))
		binary.LittleEndian.PutUint64(entry[8:], value)
	}
	putDynamic(0, elf.DT_NEEDED, uint64(neededIndex))
	putDynamic(1, elf.DT_STRTAB, dynstrOffset)
	putDynamic(2, elf.DT_STRSZ, uint64(len(dynstr)))
	putDynamic(3, elf.DT_SYMTAB, dynsymOffset)
	putDynamic(4, elf.DT_SYMENT, 24)
	putDynamic(5, elf.DT_RELA, relaOffset)
	putDynamic(6, elf.DT_RELASZ, 24)
	putDynamic(7, elf.DT_RELAENT, 24)
	putDynamic(8, elf.DT_NULL, 0)
	copy(file[shstrOffset:], shstr)
	putSection := func(index int, name uint32, typ elf.SectionType, flags, address, offset, size uint64, link, info uint32, align, entrySize uint64) {
		section := file[sectionTable+index*64 : sectionTable+(index+1)*64]
		binary.LittleEndian.PutUint32(section, name)
		binary.LittleEndian.PutUint32(section[4:], uint32(typ))
		binary.LittleEndian.PutUint64(section[8:], flags)
		binary.LittleEndian.PutUint64(section[16:], address)
		binary.LittleEndian.PutUint64(section[24:], offset)
		binary.LittleEndian.PutUint64(section[32:], size)
		binary.LittleEndian.PutUint32(section[40:], link)
		binary.LittleEndian.PutUint32(section[44:], info)
		binary.LittleEndian.PutUint64(section[48:], align)
		binary.LittleEndian.PutUint64(section[56:], entrySize)
	}
	putSection(1, 1, elf.SHT_PROGBITS, uint64(elf.SHF_ALLOC|elf.SHF_EXECINSTR), textOffset, textOffset, 20, 0, 0, 4, 0)
	putSection(2, 7, elf.SHT_DYNSYM, 0, 0, dynsymOffset, 72, 3, 1, 8, 24)
	putSection(3, 15, elf.SHT_STRTAB, 0, 0, dynstrOffset, uint64(len(dynstr)), 0, 0, 1, 0)
	putSection(4, 23, elf.SHT_RELA, 0, 0, relaOffset, 24, 2, 1, 8, 24)
	putSection(5, 33, elf.SHT_DYNAMIC, uint64(elf.SHF_ALLOC|elf.SHF_WRITE), dynamicOffset, dynamicOffset, 9*16, 3, 0, 8, 16)
	putSection(6, 42, elf.SHT_STRTAB, 0, 0, shstrOffset, uint64(len(shstr)), 0, 0, 1, 0)
	return file
}

func TestPuenteJNICubreNulosYRechazaRetornosAntesDeEjecutar(t *testing.T) {
	var typedNil *arregloDalvik
	if !esNuloFloatArrayJNI(nil) || !esNuloFloatArrayJNI(typedNil) {
		t.Fatal("JNI float[] must map both untyped and typed nil to the null handle")
	}
	if esNuloFloatArrayJNI(&arregloDalvik{tipo: "[F"}) {
		t.Fatal("non-null JNI float[] was classified as null")
	}
	for _, retorno := range []string{"V", "Z", "B", "C", "S", "I", "J", "F", "D", "Ljava/lang/Object;", "[F"} {
		if err := validaRetornoJNI(retorno); err != nil {
			t.Errorf("supported return %s: %v", retorno, err)
		}
	}
	for _, retorno := range []string{"Q"} {
		if err := validaRetornoJNI(retorno); err == nil {
			t.Errorf("unsupported return %s was allowed to reach guest execution", retorno)
		}
	}
}

func TestJavaNativeEmiteACCNativeSinCode(t *testing.T) {
	fuentes := []fuenteJava{{nombre: "Nativo.java", contenido: `package prueba;
public class Nativo {
  public static native float valor(int entrada);
}`}}
	clases, err := compilarProyectoJava(fuentes, jarDelSDK(t))
	if err != nil {
		t.Fatal(err)
	}
	var encontrada bool
	for _, clase := range clases {
		if clase.interno != "prueba/Nativo" {
			continue
		}
		cf, err := readClassFull(clase.datos)
		if err != nil {
			t.Fatal(err)
		}
		for _, method := range cf.Methods {
			if method.Name != "valor" || method.Desc != "(I)F" {
				continue
			}
			encontrada = true
			if method.Access&accNative == 0 || method.Access&accAbstract != 0 || method.HasCode {
				t.Fatalf("ClassFile method flags/code are invalid: access=%#x hasCode=%v", method.Access, method.HasCode)
			}
		}
	}
	if !encontrada {
		t.Fatal("the compiler did not emit Nativo.valor(I)F")
	}
}

func TestJavaNativeNoSePropagaAlPuenteCovariante(t *testing.T) {
	fuentes := []fuenteJava{
		{nombre: "Base.java", contenido: `package prueba; public class Base { public Object valor() { return null; } }`},
		{nombre: "Hija.java", contenido: `package prueba; public class Hija extends Base { public native String valor(); }`},
	}
	clases, err := compilarProyectoJava(fuentes, jarDelSDK(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, clase := range clases {
		if clase.interno != "prueba/Hija" {
			continue
		}
		cf, err := readClassFull(clase.datos)
		if err != nil {
			t.Fatal(err)
		}
		var native, bridge bool
		for _, method := range cf.Methods {
			switch method.Desc {
			case "()Ljava/lang/String;":
				native = method.Access&accNative != 0 && !method.HasCode
			case "()Ljava/lang/Object;":
				bridge = method.Access&accBridge != 0 && method.Access&accSynthetic != 0 &&
					method.Access&accNative == 0 && method.HasCode
			}
		}
		if !native || !bridge {
			t.Fatalf("native covariant override/bridge invalid: native=%v bridge=%v methods=%+v", native, bridge, cf.Methods)
		}
		return
	}
	t.Fatal("the compiler did not emit prueba.Hija")
}

func TestJavaNativeRechazaCampoYConstructor(t *testing.T) {
	for name, source := range map[string]string{
		"campo":       `package prueba; public class Nativo { public native int valor; }`,
		"constructor": `package prueba; public class Nativo { public native Nativo(); }`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := compilarProyectoJava([]fuenteJava{{nombre: "Nativo.java", contenido: source}}, jarDelSDK(t))
			if err == nil || !strings.Contains(err.Error(), "native") {
				t.Fatalf("accepted invalid native %s: err=%v", name, err)
			}
		})
	}
}

// This exercises the full Go path used by APK preview: loadLibrary -> ELF/JNI_OnLoad ->
// ACC_NATIVE dispatch -> JNI float arrays. Set APKC_NATIVE_ELF_FIXTURE to the real ARM64 AndroidX
// library extracted from navigation-fixture.apk to run it on native Go and Go/WASM.
func TestPreviewDispatchesACCNativeIntoGoARM64Guest(t *testing.T) {
	path := os.Getenv("APKC_NATIVE_ELF_FIXTURE")
	if path == "" {
		t.Skip("set APKC_NATIVE_ELF_FIXTURE to the real AndroidX ARM64 .so")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	program := &programaDalvik{nativeLibrary: func(name string) ([]byte, error) {
		switch name {
		case "libandroidx.graphics.path.so":
			return data, nil
		case "libm.so", "libdl.so", "libc.so":
			return nil, os.ErrNotExist
		default:
			t.Fatalf("unexpected System.loadLibrary target %q", name)
		}
		return nil, os.ErrNotExist
	}}
	m := nuevaMaquina(program, nil)
	m.metodoActual = "androidx.graphics.path.ConicConverter.<clinit>()V"
	if err := m.cargaBibliotecaNativa("loadLibrary", "androidx.graphics.path"); err != nil {
		t.Fatal(err)
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("System.loadLibrary status = %+v", m.intentosNativos)
	}
	method := &metodoDalvik{
		nombre:  "internalConicToQuadratics",
		proto:   "([FI[FFF)I",
		retorno: "I",
		acceso:  0x0108, // ACC_NATIVE | ACC_STATIC
	}
	source := &arregloDalvik{tipo: "[F", datos: []any{float32(0), float32(0), float32(1), float32(2), float32(3), float32(0)}}
	output := &arregloDalvik{tipo: "[F", datos: make([]any, 64)}
	for i := range output.datos {
		output.datos[i] = float32(0)
	}
	result, err := m.ejecutaCuerpo("Landroidx/graphics/path/ConicConverter;", method,
		[]any{source, int32(3), output, float32(0.25), float32(0.5)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != int32(2) {
		t.Fatalf("native result = %v, want 2", result)
	}
	want := []float32{2, 3, 1.6, 2.4, 0.8, 1.2}
	for i, expected := range want {
		got, ok := output.datos[i].(float32)
		if !ok || math.Abs(float64(got-expected)) > 1e-5 {
			t.Fatalf("output[%d]=%v, want %g; output=%v", i, output.datos[i], expected, output.datos[:len(want)])
		}
	}
}

// TestTermuxRealAPKLoadsItsNativeLibraryThroughDex exercises the real JNI class initializer,
// createSubprocess and PTY lifecycle from Termux's shipped DEX against its shipped ARM64 library.
func TestTermuxRealAPKLoadsItsNativeLibraryThroughDex(t *testing.T) {
	path := os.Getenv("APKC_TERMUX_APK_FIXTURE")
	if path == "" {
		t.Skip("set APKC_TERMUX_APK_FIXTURE to the official Termux 0.118.3 ARM64 APK")
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	var dexBytes []byte
	for _, entry := range archive.File {
		if entry.Name != "classes14.dex" {
			continue
		}
		file, openErr := entry.Open()
		if openErr != nil {
			t.Fatal(openErr)
		}
		dexBytes, err = io.ReadAll(file)
		closeErr := file.Close()
		if err != nil {
			t.Fatal(err)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		break
	}
	if len(dexBytes) == 0 {
		t.Fatal("official Termux APK has no classes14.dex containing com.termux.terminal.JNI")
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatalf("read Termux JNI DEX: %v", err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatalf("load Termux JNI DEX: %v", err)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(&archive.Reader)
	machine := nuevaMaquina(program, nil)
	termuxELFPath := os.Getenv("APKC_TERMUX_UPDATE_ALTERNATIVES_FIXTURE")
	libcPath := os.Getenv("APKC_ANDROID_BIONIC_LIBC_FIXTURE")
	if libcPath != "" {
		libc, readErr := os.ReadFile(libcPath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		systemLibraries := map[string][]byte{"libc.so": libc}
		if libmPath := os.Getenv("APKC_ANDROID_BIONIC_LIBM_FIXTURE"); libmPath != "" {
			libm, readErr := os.ReadFile(libmPath)
			if readErr != nil {
				t.Fatal(readErr)
			}
			systemLibraries["libm.so"] = libm
		}
		machine.androidSystemProfile, err = nativearm64.NewAndroidGuestSystemProfile(26,
			nativearm64.AndroidABIArm64V8A, systemLibraries)
		if err != nil {
			t.Fatalf("create Android API 26 ARM64 system profile from Bionic fixture: %v", err)
		}
		program.androidSystemProfile = machine.androidSystemProfile
		t.Logf("Termux JNI guest uses Android system profile %s with libraries %v",
			machine.androidSystemProfile.Identity(), machine.androidSystemProfile.LibraryNames())
	}
	if termuxELFPath != "" {
		termuxELF, readErr := os.ReadFile(termuxELFPath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		machine.apkPackage = "com.termux"
		machine.rom, err = cargaRom("", nil, "")
		if err != nil {
			t.Fatalf("create private Termux guest ROM: %v", err)
		}
		const prefix = "/data/data/com.termux/files/usr"
		for _, directory := range []string{"/data", "/data/data", "/data/data/com.termux",
			"/data/data/com.termux/files", prefix, prefix + "/bin", prefix + "/lib",
			prefix + "/etc", prefix + "/etc/alternatives", prefix + "/var", prefix + "/var/lib",
			prefix + "/var/lib/dpkg", prefix + "/var/lib/dpkg/alternatives", prefix + "/var/log"} {
			machine.rom.pone(directory, true, "")
		}
		const binaryPath = prefix + "/bin/update-alternatives"
		machine.rom.poneBinario(binaryPath, termuxELF)
		machine.rom.arbol[binaryPath].modo = 0755
		const nanoPath = prefix + "/bin/nano"
		machine.rom.pone(nanoPath, false, "#!/system/bin/sh\n")
		machine.rom.arbol[nanoPath].modo = 0755
		if info, statErr := (filesystemVirtualDalvik{maquina: machine}).Stat(binaryPath); statErr != nil || !info.IsExecutable {
			t.Fatalf("seeded Termux ELF metadata = %+v, error=%v", info, statErr)
		}
		if machine.androidSystemProfile != nil {
			_, statErr := (filesystemVirtualDalvik{maquina: machine}).Stat(prefix + "/lib/libc.so")
			if !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("system profile libc leaked into the private Termux ROM: stat error=%v", statErr)
			}
			t.Logf("Termux ELF process uses Android system profile %s; %s remains absent from the private ROM",
				machine.androidSystemProfile.Identity(), prefix+"/lib/libc.so")
		}
	}
	const owner = "Lcom/termux/terminal/JNI;"
	class := program.clases[owner]
	if class == nil {
		t.Fatal("Termux JNI class missing from classes14.dex")
	}
	if err := machine.inicializaClaseConError(class); err != nil {
		t.Fatalf("Termux JNI.<clinit> System.loadLibrary failed: %v; notices=%v", err, machine.avisos)
	}
	if termuxELFPath != "" {
		if info, statErr := (filesystemVirtualDalvik{maquina: machine}).Stat(
			"/data/data/com.termux/files/usr/bin/update-alternatives"); statErr != nil || !info.IsExecutable {
			t.Fatalf("Termux ELF metadata after JNI library load = %+v, error=%v", info, statErr)
		}
	}
	if len(machine.intentosNativos) != 1 || machine.intentosNativos[0].Estado != "cargada" ||
		program.nativeGuest == nil {
		t.Fatalf("Termux class initializer did not load libtermux.so into the Go guest: attempts=%+v", machine.intentosNativos)
	}
	createSubprocess := class.metodos["createSubprocess(Ljava/lang/String;Ljava/lang/String;[Ljava/lang/String;[Ljava/lang/String;[IIIII)I"]
	if createSubprocess == nil || createSubprocess.acceso&0x0100 == 0 {
		t.Fatal("Termux JNI DEX has no native createSubprocess(String,String,String[],String[],int[],IIII)I")
	}
	processIDs := &arregloDalvik{tipo: "[I", datos: []any{int32(0)}}
	guestString := func(value string) *nativearm64.GuestString {
		units := make([]uint16, len(value))
		for index := range value {
			units[index] = uint16(value[index])
		}
		return &nativearm64.GuestString{UTF16: units}
	}
	commandArgs := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{
		guestString("sh"), guestString("-l"),
	}}
	commandEnv := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{
		guestString("PATH=/data/data/com.termux/files/usr/bin:/system/bin"),
	}}
	processFD, err := machine.ejecutaCuerpo(owner, createSubprocess,
		[]any{"/system/bin/sh", "/", commandArgs, commandEnv, processIDs,
			int32(37), int32(113), int32(8), int32(16)},
		[]string{"Ljava/lang/String;", "Ljava/lang/String;", "[Ljava/lang/String;", "[Ljava/lang/String;", "[I",
			"I", "I", "I", "I"})
	if err != nil {
		t.Fatalf("Termux DEX createSubprocess failed: %v", err)
	}
	processFDValue, ok := processFD.(int32)
	if !ok || processFDValue < 0 {
		t.Fatalf("Termux DEX createSubprocess returned fd %T %v, want nonnegative int32", processFD, processFD)
	}
	if len(processIDs.datos) != 1 {
		t.Fatalf("Termux DEX createSubprocess pid array has %d entries, want 1: %v", len(processIDs.datos), processIDs.datos)
	}
	childPID, ok := processIDs.datos[0].(int32)
	if !ok || childPID <= 0 {
		t.Fatalf("Termux DEX createSubprocess pid array=%v, want a positive int32 child PID", processIDs.datos)
	}
	masterFD := int(processFDValue)
	setWindow := class.metodos["setPtyWindowSize(IIIII)V"]
	if setWindow == nil || setWindow.acceso&0x0100 == 0 {
		t.Fatal("Termux JNI DEX has no native setPtyWindowSize(IIIII)V")
	}
	if _, err := machine.ejecutaCuerpo(owner, setWindow,
		[]any{processFDValue, int32(37), int32(113), int32(8), int32(16)},
		[]string{"I", "I", "I", "I", "I"}); err != nil {
		t.Fatalf("Termux DEX native dispatch to setPtyWindowSize failed: %v", err)
	}
	rows, columns, xPixels, yPixels, ok := program.nativeGuest.VirtualPTYWindowSize(masterFD)
	if !ok || rows != 37 || columns != 113 || xPixels != 904 || yPixels != 592 {
		t.Fatalf("real Termux JNI stored winsize %dx%d (%dx%d px), want 113x37 (904x592)",
			columns, rows, xPixels, yPixels)
	}
	if !program.nativeGuest.VirtualChildRunning(int(childPID)) {
		t.Fatalf("Termux interactive process %d exited before receiving PTY input", childPID)
	}
	previewSession := &sesionPreview{m: machine, res: &resultadoEjecucion{}}
	previewSession.actualizaTerminales()
	if len(previewSession.res.Terminales) != 1 || previewSession.res.Terminales[0].FD != masterFD ||
		previewSession.res.Terminales[0].PID != int(childPID) || previewSession.res.Terminales[0].Output != "$ " ||
		!previewSession.res.Terminales[0].Connected {
		t.Fatalf("preview session did not publish the live Termux PTY: %+v", previewSession.res.Terminales)
	}
	resizeArg := []string{"--pty-redimensionar", fmt.Sprintf("%d:%d:31:97:776:496", masterFD, childPID)}
	_, resizeEvents, resizeParseErr := extraeOrdenesPTY(resizeArg)
	if resizeParseErr != nil || len(resizeEvents) != 1 || resizeEvents[0].Tipo != ordenRedimensionarPTYTipo {
		t.Fatalf("parse Termux PTY resize: events=%+v err=%v", resizeEvents, resizeParseErr)
	}
	if err := previewSession.aplicaEvento(resizeEvents[0]); err != nil {
		t.Fatalf("apply Termux PTY resize: %v", err)
	}
	previewSession.actualizaTerminales()
	rows, columns, xPixels, yPixels, ok = program.nativeGuest.VirtualPTYWindowSize(masterFD)
	if !ok || rows != 31 || columns != 97 || xPixels != 776 || yPixels != 496 ||
		previewSession.res.Terminales[0].Rows != 31 || previewSession.res.Terminales[0].Columns != 97 {
		t.Fatalf("preview resize did not update Termux winsize: guest=(%d,%d,%d,%d) terminal=%+v",
			rows, columns, xPixels, yPixels, previewSession.res.Terminales[0])
	}
	enviarPTY := func(input []byte) terminalVista {
		t.Helper()
		argv := []string{"--pty-escribir", fmt.Sprintf("%d:%d:%s", masterFD, childPID, base64.StdEncoding.EncodeToString(input))}
		_, events, parseErr := extraeOrdenesPTY(argv)
		if parseErr != nil || len(events) != 1 {
			t.Fatalf("parse Termux PTY input: events=%+v err=%v", events, parseErr)
		}
		if applyErr := previewSession.aplicaEvento(events[0]); applyErr != nil {
			t.Fatalf("apply Termux PTY input: %v", applyErr)
		}
		previewSession.actualizaTerminales()
		if len(previewSession.res.Terminales) != 1 {
			t.Fatalf("preview session lost Termux terminal: %+v", previewSession.res.Terminales)
		}
		return previewSession.res.Terminales[0]
	}
	input := []byte("printf Termux\r")
	terminal := enviarPTY(input)
	if terminal.Output != "$ printf Termux\r\nTermux$ " || !terminal.Running {
		t.Fatalf("Termux command through preview session produced %+v", terminal)
	}
	if termuxELFPath != "" {
		beforeELF := terminal.Output
		terminal = enviarPTY([]byte("update-alternatives --help\r"))
		elfOutput := strings.TrimPrefix(terminal.Output, beforeELF)
		if !terminal.Running {
			t.Fatalf("Termux shell exited after ELF command: %+v", terminal)
		}
		if os.Getenv("APKC_ANDROID_BIONIC_LIBC_FIXTURE") != "" {
			if !strings.Contains(elfOutput, "Usage: update-alternatives") ||
				!strings.Contains(elfOutput, "Options:") || strings.Contains(elfOutput, "guest ELF link failed") {
				t.Fatalf("real Termux ELF output did not cross the Termux PTY: %q", elfOutput)
			}
			t.Logf("real Termux createSubprocess PTY executed update-alternatives --help: %d output bytes", len(elfOutput))
		} else if !strings.Contains(elfOutput, "guest ELF link failed") || !strings.Contains(elfOutput, "libc.so") {
			t.Fatalf("Termux PTY did not reach the ELF linker or report its missing Bionic library: %q", elfOutput)
		} else {
			t.Logf("real Termux createSubprocess PTY reached the ELF linker and reported the absent guest libc.so: %q", elfOutput)
		}
		if libcPath := os.Getenv("APKC_ANDROID_BIONIC_LIBC_FIXTURE"); libcPath != "" {
			linkPath := "/data/data/com.termux/files/usr/bin/editor"
			installCommand := "update-alternatives --install " + linkPath + " editor " +
				"/data/data/com.termux/files/usr/bin/nano 20\r"
			beforeInstall := terminal.Output
			terminal = enviarPTY([]byte(installCommand))
			installOutput := strings.TrimPrefix(terminal.Output, beforeInstall)
			wantInstall := "update-alternatives: using /data/data/com.termux/files/usr/bin/nano to provide " +
				linkPath + " (editor) in auto mode\n"
			if !terminal.Running || !strings.Contains(installOutput, wantInstall) {
				t.Fatalf("real Termux --install did not return through the PTY: %q", installOutput)
			}
			filesystem := filesystemVirtualDalvik{maquina: machine}
			state, stateErr := filesystem.ReadProcessFile(
				"/data/data/com.termux/files/usr/var/lib/dpkg/alternatives/editor")
			log, logErr := filesystem.ReadProcessFile("/data/data/com.termux/files/usr/var/log/alternatives.log")
			link, linkErr := filesystem.Lstat("/data/data/com.termux/files/usr/etc/alternatives/editor")
			if stateErr != nil || len(state) == 0 || logErr != nil || len(log) == 0 || linkErr != nil ||
				machine.rom.arbol["/data/data/com.termux/files/usr/etc/alternatives/editor"].enlace !=
					"/data/data/com.termux/files/usr/bin/nano" {
				t.Fatalf("real Termux --install guest state: state=%d/%v log=%d/%v link=%+v/%v",
					len(state), stateErr, len(log), logErr, link, linkErr)
			}
			t.Logf("real Termux createSubprocess PTY completed --install and persisted %d state bytes, %d log bytes and the editor symlink",
				len(state), len(log))
		}
	}
	serialized, err := json.Marshal(previewSession.res)
	if err != nil {
		t.Fatal(err)
	}
	var published struct {
		Terminales []terminalVista `json:"terminales"`
	}
	if err := json.Unmarshal(serialized, &published); err != nil || len(published.Terminales) != 1 ||
		published.Terminales[0].Output != terminal.Output || published.Terminales[0].OutputBase64 != "" ||
		published.Terminales[0].FD != masterFD || !published.Terminales[0].Connected {
		t.Fatalf("preview session JSON does not carry its PTY: %s; err=%v", serialized, err)
	}
	exitInput := []byte("exit 7\r")
	beforeExit := terminal.Output
	terminal = enviarPTY(exitInput)
	if strings.TrimPrefix(terminal.Output, beforeExit) != "exit 7\r\n" || terminal.Running {
		t.Fatalf("Termux exit through preview session produced %+v", terminal)
	}
	waitFor := class.metodos["waitFor(I)I"]
	if waitFor == nil || waitFor.acceso&0x0100 == 0 {
		t.Fatal("Termux JNI DEX has no native waitFor(I)I")
	}
	waitResult, err := machine.ejecutaCuerpo(owner, waitFor, []any{int32(childPID)}, []string{"I"})
	if err != nil || waitResult != int32(7) {
		t.Fatalf("Termux DEX native waitFor(%d)=%v, want exit code 7; err=%v", childPID, waitResult, err)
	}
	closeMethod := class.metodos["close(I)V"]
	if closeMethod == nil || closeMethod.acceso&0x0100 == 0 {
		t.Fatal("Termux JNI DEX has no native close(I)V")
	}
	if _, err := machine.ejecutaCuerpo(owner, closeMethod, []any{processFDValue}, []string{"I"}); err != nil {
		t.Fatalf("Termux DEX native dispatch to close failed: %v", err)
	}
	if program.nativeGuest.VirtualFileDescriptorOpen(masterFD) {
		t.Fatalf("Termux DEX native close left guest fd %d open", masterFD)
	}
	previewSession.actualizaTerminales()
	if len(previewSession.res.Terminales) != 1 || previewSession.res.Terminales[0].Connected ||
		previewSession.res.Terminales[0].Running || previewSession.res.Terminales[0].Output != terminal.Output {
		t.Fatalf("preview session did not preserve the closed Termux terminal transcript: %+v", previewSession.res.Terminales)
	}
	staleInput := eventoUsuario{Tipo: ordenEscribirPTYTipo, PTYFD: masterFD, PTYPID: int(childPID), PTYBytes: []byte("stale\r")}
	if err := previewSession.aplicaEvento(staleInput); err == nil {
		t.Fatal("preview session accepted input for a closed Termux PTY")
	}
	t.Logf("Termux 0.118.3 APK DEX classes14.dex created interactive /system/bin/sh: pid=%d fd=%d; preview --sesion transported PTY input 'printf Termux' and 'exit 7' and serialized output; setPtyWindowSize=%dx%d (%dx%d px), waitFor returned %d and close released the PTY through real DEX native methods",
		childPID, masterFD, columns, rows, xPixels, yPixels, waitResult)
}

func TestPreviewSystemProfileZIPSelectsAndroidAPIAndSurvivesMachineRecreation(t *testing.T) {
	libcPath := os.Getenv("APKC_ANDROID_BIONIC_LIBC_FIXTURE")
	if libcPath == "" {
		t.Skip("set APKC_ANDROID_BIONIC_LIBC_FIXTURE to exercise the real Bionic system profile")
	}
	libc, err := os.ReadFile(libcPath)
	if err != nil {
		t.Fatal(err)
	}
	profileManifest, err := json.Marshal(struct {
		Version   int      `json:"version"`
		APILevel  int      `json:"apiLevel"`
		ABI       string   `json:"abi"`
		Libraries []string `json:"libraries"`
	}{Version: 1, APILevel: 26, ABI: nativearm64.AndroidABIArm64V8A, Libraries: []string{"libc.so"}})
	if err != nil {
		t.Fatal(err)
	}
	var profileArchive bytes.Buffer
	profileWriter := zip.NewWriter(&profileArchive)
	for name, data := range map[string][]byte{"profile.json": profileManifest, "lib/libc.so": libc} {
		file, createErr := profileWriter.Create(name)
		if createErr != nil {
			t.Fatal(createErr)
		}
		if _, writeErr := file.Write(data); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if err := profileWriter.Close(); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(t.TempDir(), "android-api26-arm64-v8a.zip")
	if err := os.WriteFile(profilePath, profileArchive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest, err := escribeAXML(manifiestoConActividad(".Main"))
	if err != nil {
		t.Fatal(err)
	}
	dex := dexDeFuentes(t, fuenteJava{nombre: "Main.java", contenido: `package com.hola;
public class Main {
  public static void main(String[] args) {}
}`})
	apk := zipDeEntradas(t, map[string][]byte{"AndroidManifest.xml": manifest, "classes.dex": dex})
	apkPath := filepath.Join(t.TempDir(), "app.apk")
	if err := os.WriteFile(apkPath, apk, 0o600); err != nil {
		t.Fatal(err)
	}
	opciones, rutas, err := parsePreview([]string{"--perfil-sistema", profilePath, apkPath})
	if err != nil || opciones.perfilSistema != profilePath || len(rutas) != 1 || rutas[0] != apkPath {
		t.Fatalf("parse preview system profile: options=%+v paths=%v error=%v", opciones, rutas, err)
	}
	modelo, err := modeloVistaDeAPKConOpciones(apk, opciones)
	if err != nil {
		t.Fatalf("run preview with Android system profile archive: %v", err)
	}
	if modelo.Configuracion == nil || modelo.Configuracion.NivelAPI == nil || *modelo.Configuracion.NivelAPI != 26 ||
		modelo.Ejecucion == nil || modelo.Ejecucion.maquina == nil {
		t.Fatalf("preview model did not carry API 26 and its Dalvik machine: configuration=%+v execution=%+v",
			modelo.Configuracion, modelo.Ejecucion)
	}
	machine := modelo.Ejecucion.maquina
	if machine.androidSystemProfile == nil || machine.androidSystemProfile.Identity() != "android-api26-arm64-v8a" {
		t.Fatalf("Dalvik machine profile=%v", machine.androidSystemProfile)
	}
	sdk, err := machine.leeEstatico(dexField{owner: "Landroid/os/Build$VERSION;", name: "SDK_INT", typeOf: "I"})
	if err != nil || sdk != int32(26) {
		t.Fatalf("Build.VERSION.SDK_INT=%v error=%v; want 26", sdk, err)
	}
	release, err := machine.leeEstatico(dexField{owner: "Landroid/os/Build$VERSION;", name: "RELEASE", typeOf: "Ljava/lang/String;"})
	if err != nil || textoDe(release) != "8.0" {
		t.Fatalf("Build.VERSION.RELEASE=%v error=%v; want 8.0", release, err)
	}
	if property, ok := (filesystemVirtualDalvik{maquina: machine}).GetSystemProperty("ro.build.version.sdk"); !ok || property != "26" {
		t.Fatalf("ro.build.version.sdk=%q, found=%v; want 26", property, ok)
	}
	recreated := nuevaMaquina(machine.prog, machine.tabla)
	if recreated.androidSystemProfile != machine.androidSystemProfile || recreated.nivelAPIDelSistema() != 26 {
		t.Fatalf("new activity machine lost system profile: profile=%v api=%d", recreated.androidSystemProfile,
			recreated.nivelAPIDelSistema())
	}
	output, err := ejecutaPreviewValidado(opciones, rutas)
	if err != nil {
		t.Fatalf("preview CLI serialization with system profile: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(output), &decoded); err != nil {
		t.Fatal(err)
	}
	configuration, ok := decoded["configuracion"].(map[string]any)
	if !ok || configuration["nivelApi"] != float64(26) {
		t.Fatalf("serialized preview configuration=%v; want nivelApi 26", decoded["configuracion"])
	}
	t.Logf("preview loaded %s from %s; Build.VERSION.SDK_INT=%v and system libc remained outside app ROM",
		machine.androidSystemProfile.Identity(), profilePath, sdk)
}

func TestDexLoadLibraryYDespachaMetodoNativoDeAPK(t *testing.T) {
	path := os.Getenv("APKC_NATIVE_ELF_FIXTURE")
	if path == "" {
		t.Skip("set APKC_NATIVE_ELF_FIXTURE to the real AndroidX ARM64 .so")
	}
	native, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dexBytes := dexDeFuentes(t, fuenteJava{nombre: "ConicConverter.java", contenido: `package androidx.graphics.path;
public class ConicConverter {
  public static native int internalConicToQuadratics(float[] src, int count, float[] out, float a, float b);
  public static void main(String[] args) {
    System.loadLibrary("androidx.graphics.path");
    float[] src = new float[6];
    src[0] = 0.0f; src[1] = 0.0f; src[2] = 1.0f;
    src[3] = 2.0f; src[4] = 3.0f; src[5] = 0.0f;
    float[] out = new float[64];
    int count = internalConicToQuadratics(src, 3, out, 0.25f, 0.5f);
    System.out.println(count);
    System.out.println(out[2]);
  }
}`}, fuenteJava{nombre: "ConicActivity.java", contenido: `package androidx.graphics.path;
import android.app.Activity;
import android.os.Bundle;
public class ConicActivity extends Activity {
  public void onCreate(Bundle state) {
    ConicConverter.main(new String[0]);
  }
}`})
	manifest, err := escribeAXML(manifiestoConActividad("androidx.graphics.path.ConicActivity"))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	zw := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libandroidx.graphics.path.so", data: native},
	} {
		entry, err := zw.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if fixturePath := os.Getenv("APKC_NATIVE_APK_FIXTURE_OUT"); fixturePath != "" {
		if err := os.MkdirAll(filepath.Dir(fixturePath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fixturePath, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	zr, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Landroidx/graphics/path/ConicConverter;"
	const signature = "([FI[FFF)I"
	nativeMethod := program.clases[owner].metodos["internalConicToQuadratics"+signature]
	if nativeMethod == nil {
		t.Fatal("the emitted DEX has no internalConicToQuadratics method")
	}
	if nativeMethod.acceso&0x0100 == 0 || nativeMethod.item != nil {
		t.Fatalf("compiler did not emit ACC_NATIVE without a code_item: access=%#x item=%+v", nativeMethod.acceso, nativeMethod.item)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(zr)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("the emitted DEX has no main method")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX + real APK .so execution failed: %v; notices=%v", err, m.avisos)
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("System.loadLibrary was not loaded by the Go guest: %+v", m.intentosNativos)
	}
	var lines []string
	for _, line := range m.consola {
		lines = append(lines, line.Texto)
	}
	if len(lines) < 2 || lines[len(lines)-2] != "2" || lines[len(lines)-1] != "1.6" {
		t.Fatalf("DEX println observed %v, want native output [2 1.6]", lines)
	}
}

func TestDexLoadLibraryYDespachaExportJavaSinJNIOnLoad(t *testing.T) {
	native := elfNativeSymbolFixture("Java_prueba_nativefixture_NativeBridge_ping")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native int ping();
  public static void main(String[] args) {
    System.loadLibrary("native_symbol_fixture");
    System.out.println(ping());
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) {
    NativeBridge.main(new String[0]);
  }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libnative_symbol_fixture.so", data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_NATIVE_SYMBOL_APK_FIXTURE_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	method := program.clases[owner].metodos["ping()I"]
	if method == nil || method.acceso&0x0100 == 0 || method.item != nil {
		t.Fatalf("compiler did not emit ACC_NATIVE without code: %+v", method)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX + APK Java_* dispatch failed: %v; notices=%v", err, m.avisos)
	}
	if len(m.prog.nativeGuest.RegisteredMethods()) != 0 {
		t.Fatalf("fixture unexpectedly registered JNI methods: %+v", m.prog.nativeGuest.RegisteredMethods())
	}
	if got := m.prog.nativeGuest.ClassRef("prueba/nativefixture/NativeBridge"); got == 0 {
		t.Fatal("static Java_* call did not receive a resolved jclass handle")
	}
	if len(m.consola) != 1 || m.consola[0].Texto != "42" {
		t.Fatalf("APK output=%v, want [42]", m.consola)
	}
}

func TestDexNativoStringDevuelveElMismoObjetoDalvik(t *testing.T) {
	native := elfNativeSymbolFixtureCode("Java_prueba_nativefixture_NativeBridge_echo",
		[]byte{0xe0, 0x03, 0x02, 0xaa, 0xc0, 0x03, 0x5f, 0xd6}) // mov x0, x2; ret
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native String echo(String value);
  public static void main(String[] args) {
    System.loadLibrary("native_string_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.echo("Hola ñ"));
    System.out.println(bridge.echo(null));
  }
}`},
	)
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libnative_string_fixture.so", data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const class = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX native String round trip failed: %v; notices=%v", err, m.avisos)
	}
	if len(m.consola) != 2 || m.consola[0].Texto != "Hola ñ" || m.consola[1].Texto != "null" {
		t.Fatalf("native string output=%v, want [Hola ñ null]", m.consola)
	}
}

func TestDexNativoStringConsultaLongitudUTF8PorTablaJNI(t *testing.T) {
	// ldr x8,[x0] ; ldr x8,[x8,#1344] ; mov x1,x2 ; br x8 (tail-call)
	native := elfNativeSymbolFixtureCode("Java_prueba_nativefixture_NativeBridge_length",
		[]byte{0x08, 0x00, 0x40, 0xf9, 0x08, 0xa1, 0x42, 0xf9,
			0xe1, 0x03, 0x02, 0xaa, 0x00, 0x01, 0x1f, 0xd6})
	nativeIntField := elfNativeFieldIncrementFixture(
		"Java_prueba_nativefixture_NativeBridge_bump", "count", "I", false)
	nativeLongField := elfNativeFieldIncrementFixture(
		"Java_prueba_nativefixture_NativeBridge_bumpLong", "ticks", "J", true)
	nativeByteField := elfNativeFieldIncrementBySlotFixture(
		"Java_prueba_nativefixture_NativeBridge_bumpByte", "small", "B", 97, 106, 0x11000403)
	nativeIntArray := elfNativeIntArrayModifyFixture(
		"Java_prueba_nativefixture_NativeBridge_editIntArray")
	nativeLongArray := elfNativeLongArrayModifyFixture(
		"Java_prueba_nativefixture_NativeBridge_editLongArray")
	nativeBooleanArray := elfNativeBooleanArrayModifyFixture(
		"Java_prueba_nativefixture_NativeBridge_editBooleanArray")
	nativeCharArray := elfNative16BitArrayModifyFixture(
		"Java_prueba_nativefixture_NativeBridge_editCharArray", 185, 193, 0x794006a8, 0x11001d08)
	nativeShortArray := elfNative16BitArrayModifyFixture(
		"Java_prueba_nativefixture_NativeBridge_editShortArray", 186, 194, 0x79c006a8, 0x11002908)
	nativeDoubleArray := elfNativeDoubleArrayModifyFixture(
		"Java_prueba_nativefixture_NativeBridge_editDoubleArray")
	nativeDoubleArrayCreate := elfNativeDoubleArrayCreateFixture(
		"Java_prueba_nativefixture_NativeBridge_createDoubleArray")
	nativeStringArrayCreate := elfNativeStringArrayCreateFixture(
		"Java_prueba_nativefixture_NativeBridge_createStringArray")
	nativeNewObjectA := elfNativeNewObjectAFixture(
		"Java_prueba_nativefixture_NativeBridge_createPayload", "prueba/nativefixture/NativePayload")
	nativeNewObject := elfNativeNewObjectVariadicFixture(
		"Java_prueba_nativefixture_NativeBridge_createPayloadVariadic", "prueba/nativefixture/NativePayload", 28)
	nativeNewObjectV := elfNativeNewObjectVariadicFixture(
		"Java_prueba_nativefixture_NativeBridge_createPayloadVAList", "prueba/nativefixture/NativePayload", 29)
	nativeObjectArrayStore := elfNativeObjectArrayStoreFixture(
		"Java_prueba_nativefixture_NativeBridge_storeReference")
	nativeObjectArrayStoreClear := elfNativeObjectArrayStoreClearFixture(
		"Java_prueba_nativefixture_NativeBridge_storeAndClearReference")
	nativeInstanceCallback := elfNativeInstanceCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_callDexCallbacks")
	nativeObjectCallback := elfNativeNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_getPayloadViaCallback", "readPayload", "()Ljava/lang/Object;", 36)
	nativeObjectVariadicCallback := elfNativeNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_getPayloadViaCallbackVariadic", "readPayload", "()Ljava/lang/Object;", 34)
	nativeObjectVAListCallback := elfNativeNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_getPayloadViaCallbackVAList", "readPayload", "()Ljava/lang/Object;", 35)
	nativeCovariantObjectCallback := elfNativeNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_getCovariantPayloadViaCallback", "readCovariantPayload",
		"()Lprueba/nativefixture/CovariantBase;", 36)
	nativeIntVariadicCallback := elfNativeNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_readNativeValueViaCallbackVariadic", "readNativeValue", "()I", 49)
	nativeIntVAListCallback := elfNativeNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_readNativeValueViaCallbackVAList", "readNativeValue", "()I", 50)
	nativeBooleanCallback := elfNativeBooleanCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_checkPositiveViaCallback")
	nativeLongCallback := elfNativeLongCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_addSevenViaCallback")
	nativeDoubleCallback := elfNativeDoubleCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_doubleViaCallback")
	nativeFloatCallback := elfNativeFloatCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_floatViaCallback")
	nativeByteCallback := elfNativeNarrowCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_byteViaCallback", "readCallbackByte", "()B", 42)
	nativeCharCallback := elfNativeNarrowCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_charViaCallback", "readCallbackChar", "()C", 45)
	nativeShortCallback := elfNativeNarrowCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_shortViaCallback", "readCallbackShort", "()S", 48)
	nativeStaticIntCallback := elfNativeStaticIntCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticSumViaCallback")
	nativeStaticIntVariadicCallback := elfNativeStaticIntVariadicCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticSumVariadicViaCallback", 129, false)
	nativeStaticIntVAListCallback := elfNativeStaticIntVariadicCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticSumVAListViaCallback", 130, true)
	nativeStaticObjectCallback := elfNativeStaticNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticObjectViaCallback", "readStaticCallbackObject",
		"()Ljava/lang/Object;", 116)
	nativeStaticObjectVariadicCallback := elfNativeStaticNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticObjectVariadicViaCallback", "readStaticCallbackObject",
		"()Ljava/lang/Object;", 114)
	nativeStaticObjectVAListCallback := elfNativeStaticNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticObjectVAListViaCallback", "readStaticCallbackObject",
		"()Ljava/lang/Object;", 115)
	nativeStaticCovariantObjectCallback := elfNativeStaticNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticCovariantPayloadViaCallback", "readStaticCovariantPayload",
		"()Lprueba/nativefixture/CovariantBase;", 116)
	nativeStaticBooleanCallback := elfNativeStaticNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticBooleanViaCallback", "staticIsReady", "()Z", 119)
	nativeStaticDoubleCallback := elfNativeStaticNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticDoubleViaCallback", "staticCallbackDouble", "()D", 140)
	nativeStaticVoidCallback := elfNativeStaticNoArgCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_staticVoidViaCallback", "markStaticCallback", "()V", 143)
	nativeScalarDouble := elfNativeScalarDoubleFixture(
		"Java_prueba_nativefixture_NativeBridge_mixDouble")
	nativeObjectField := elfNativeObjectFieldRoundTripFixture(
		"Java_prueba_nativefixture_NativeBridge_roundTrip")
	nativeStaticIntField := elfNativeStaticFieldIncrementFixture(
		"Java_prueba_nativefixture_NativeBridge_bumpStatic", "staticCount", "I", false)
	nativeStaticLongField := elfNativeStaticFieldIncrementFixture(
		"Java_prueba_nativefixture_NativeBridge_bumpStaticLong", "staticTicks", "J", true)
	nativeStaticFieldInit := elfNativeStaticFieldInitReadFixture(
		"Java_prueba_nativefixture_NativeBridge_readStaticFields", "prueba/nativefixture/StaticFields", "initialized", "I")
	nativeObjectArray := elfNativeObjectArrayRoundTripFixture(
		"Java_prueba_nativefixture_NativeBridge_arrayRoundTrip")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public int count;
  public long ticks;
  public byte small = (byte)126;
  public Object payload;
  public int callbackValue;
  public static int staticCount;
  public static long staticTicks;
  public static int staticCallbackMarker;
  public static Object callbackObject;
  public Object[] items;
  public native int editIntArray(int[] values);
  public native long editLongArray(long[] values);
  public native int editBooleanArray(boolean[] values);
  public native int editCharArray(char[] values);
  public native int editShortArray(short[] values);
  public native int editDoubleArray(double[] values);
  public native double[] createDoubleArray();
  public native String[] createStringArray(String initial);
  public static native NativePayload createPayload();
  public static native NativePayload createPayloadVariadic();
  public static native NativePayload createPayloadVAList();
  public native void storeReference(Object[] values, Object value);
  public native int storeAndClearReference(Object[] values, Object value);
  public native int callDexCallbacks(int delta);
  public native Object getPayloadViaCallback();
  public native Object getPayloadViaCallbackVariadic();
  public native Object getPayloadViaCallbackVAList();
  public native CovariantBase getCovariantPayloadViaCallback();
  public native int readNativeValueViaCallbackVariadic();
  public native int readNativeValueViaCallbackVAList();
  public native boolean checkPositiveViaCallback(int value);
  public native long addSevenViaCallback(long value);
  public native double doubleViaCallback();
  public native float floatViaCallback();
  public native byte byteViaCallback();
  public native char charViaCallback();
  public native short shortViaCallback();
  public static native int staticSumViaCallback();
  public static native int staticSumVariadicViaCallback();
  public static native int staticSumVAListViaCallback();
  public static native Object staticObjectViaCallback();
  public static native Object staticObjectVariadicViaCallback();
  public static native Object staticObjectVAListViaCallback();
  public static native CovariantBase staticCovariantPayloadViaCallback();
  public static native boolean staticBooleanViaCallback();
  public static native double staticDoubleViaCallback();
  public static native void staticVoidViaCallback();
  public int charCallbackAsInt() { return charViaCallback(); }
  public native double mixDouble(float value, double addend);
  public native int readStaticFields();
  public native int length(String value);
  public native int bump();
  public native long bumpLong();
  public native byte bumpByte();
  public native int roundTrip(Object value);
  public static native int bumpStatic();
  public static native long bumpStaticLong();
  public native int arrayRoundTrip();
  public void recordNative(int delta) { callbackValue += delta; }
  public int readNativeValue() { return callbackValue; }
  public Object readPayload() { return payload; }
  public CovariantBase readCovariantPayload() { return new CovariantChild(); }
  public boolean isPositive(int value) { return value > 0; }
  public long addSeven(long value) { return value + 7L; }
  public double readCallbackDouble() { return 3.125; }
  public float readCallbackFloat() { return 1.625f; }
  public byte readCallbackByte() { return (byte)-128; }
  public char readCallbackChar() { return (char)65535; }
  public short readCallbackShort() { return (short)-32768; }
  public static int sumStatic(int left, int right) { return left + right; }
  public static Object readStaticCallbackObject() {
    if (callbackObject == null) callbackObject = new Object();
    return callbackObject;
  }
  public static CovariantBase readStaticCovariantPayload() { return new CovariantChild(); }
  public static boolean staticIsReady() { return true; }
  public static double staticCallbackDouble() { return 2.875; }
  public static void markStaticCallback() { staticCallbackMarker = 9; }
  public static void main(String[] args) {
    System.loadLibrary("native_string_length");
    System.loadLibrary("native_new_object_fixture");
    System.loadLibrary("native_new_object_variadic_fixture");
    System.loadLibrary("native_new_object_valist_fixture");
    System.loadLibrary("native_int_field_fixture");
    System.loadLibrary("native_long_field_fixture");
    System.loadLibrary("native_byte_field_fixture");
    System.loadLibrary("native_int_array_fixture");
    System.loadLibrary("native_long_array_fixture");
    System.loadLibrary("native_boolean_array_fixture");
    System.loadLibrary("native_char_array_fixture");
    System.loadLibrary("native_short_array_fixture");
    System.loadLibrary("native_double_array_fixture");
    System.loadLibrary("native_double_array_create_fixture");
    System.loadLibrary("native_string_array_create_fixture");
    System.loadLibrary("native_object_array_store_fixture");
    System.loadLibrary("native_object_array_store_clear_fixture");
    System.loadLibrary("native_instance_callback_fixture");
    System.loadLibrary("native_object_callback_fixture");
    System.loadLibrary("native_object_variadic_callback_fixture");
    System.loadLibrary("native_object_valist_callback_fixture");
    System.loadLibrary("native_covariant_object_callback_fixture");
    System.loadLibrary("native_int_variadic_callback_fixture");
    System.loadLibrary("native_int_valist_callback_fixture");
    System.loadLibrary("native_boolean_callback_fixture");
    System.loadLibrary("native_long_callback_fixture");
    System.loadLibrary("native_double_callback_fixture");
    System.loadLibrary("native_float_callback_fixture");
    System.loadLibrary("native_byte_callback_fixture");
    System.loadLibrary("native_char_callback_fixture");
    System.loadLibrary("native_short_callback_fixture");
    System.loadLibrary("native_static_int_callback_fixture");
    System.loadLibrary("native_static_int_variadic_callback_fixture");
    System.loadLibrary("native_static_int_valist_callback_fixture");
    System.loadLibrary("native_static_object_callback_fixture");
    System.loadLibrary("native_static_object_variadic_callback_fixture");
    System.loadLibrary("native_static_object_valist_callback_fixture");
    System.loadLibrary("native_static_covariant_object_callback_fixture");
    System.loadLibrary("native_static_boolean_callback_fixture");
    System.loadLibrary("native_static_double_callback_fixture");
    System.loadLibrary("native_static_void_callback_fixture");
    System.loadLibrary("native_scalar_double_fixture");
    System.loadLibrary("native_object_field_fixture");
    System.loadLibrary("native_static_int_field_fixture");
    System.loadLibrary("native_static_long_field_fixture");
    System.loadLibrary("native_static_field_init_fixture");
    System.loadLibrary("native_object_array_fixture");
    NativeBridge bridge = new NativeBridge();
    Object payload = new Object();
    System.out.println(bridge.length("Hola ñ"));
    System.out.println(createPayload().value);
    System.out.println(createPayloadVariadic().value);
    System.out.println(createPayloadVAList().value);
    System.out.println(bridge.length(null));
    System.out.println(bridge.bump());
    System.out.println(bridge.bump());
    System.out.println(bridge.bumpLong());
    System.out.println(bridge.bumpLong());
    System.out.println(bridge.roundTrip(payload));
    if (bridge.payload == payload) System.out.println(1); else System.out.println(0);
    System.out.println(bumpStatic());
    System.out.println(bumpStatic());
    System.out.println(staticCount);
    System.out.println(bumpStaticLong());
    System.out.println(bumpStaticLong());
    System.out.println(staticTicks);
    System.out.println(bridge.readStaticFields());
    System.out.println(bridge.readStaticFields());
    System.out.println(StaticFields.initialized);
    System.out.println(StaticFields.runs);
    bridge.items = new Object[]{payload, null};
    System.out.println(bridge.arrayRoundTrip());
    if (bridge.items[1] == payload) System.out.println(1); else System.out.println(0);
    Base[] baseValues = new Base[1];
    bridge.storeReference(baseValues, new Child());
    if (baseValues[0] != null) System.out.println(1); else System.out.println(0);
    Marker[] markerValues = new Marker[1];
    bridge.storeReference(markerValues, new Child());
    if (markerValues[0] != null) System.out.println(1); else System.out.println(0);
    String[] incompatibleValues = new String[1];
    System.out.println(bridge.storeAndClearReference(incompatibleValues, new Object()));
    if (incompatibleValues[0] == null) System.out.println(1); else System.out.println(0);
    System.out.println(bridge.bumpByte());
    System.out.println(bridge.bumpByte());
    int[] values = new int[]{4, 10, 2};
    System.out.println(bridge.editIntArray(values));
    System.out.println(values[1]);
    long[] longValues = new long[]{4L, 1099511627786L, 2L};
    System.out.println(bridge.editLongArray(longValues));
    System.out.println(longValues[1]);
    boolean[] booleanValues = new boolean[]{false, false, true};
    System.out.println(bridge.editBooleanArray(booleanValues));
    if (booleanValues[0]) System.out.println(1); else System.out.println(0);
    char[] charValues = new char[]{1, 65530, 2};
    System.out.println(bridge.editCharArray(charValues));
    if (charValues[1] == 1) System.out.println(1); else System.out.println(0);
    short[] shortValues = new short[]{1, -32760, 2};
    System.out.println(bridge.editShortArray(shortValues));
    System.out.println(shortValues[1]);
    double[] doubleValues = new double[]{1.0, 4.0, 8.0};
    System.out.println(bridge.editDoubleArray(doubleValues));
    if (doubleValues[1] == 2.0) System.out.println(1); else System.out.println(0);
    double[] nativeCreated = bridge.createDoubleArray();
    System.out.println(nativeCreated.length);
    if (nativeCreated[0] == 0.0) System.out.println(1); else System.out.println(0);
    if (nativeCreated[1] == 2.0) System.out.println(1); else System.out.println(0);
    String[] nativeStrings = bridge.createStringArray("jni-array");
    System.out.println(nativeStrings.length);
    if (nativeStrings[0] == nativeStrings[1]) System.out.println(1); else System.out.println(0);
    System.out.println(bridge.mixDouble(1.5f, 2.625));
    System.out.println(bridge.callDexCallbacks(37));
    System.out.println(bridge.callbackValue);
    if (bridge.getPayloadViaCallback() == payload) System.out.println(1); else System.out.println(0);
    if (bridge.getPayloadViaCallbackVariadic() == payload) System.out.println(1); else System.out.println(0);
    if (bridge.getPayloadViaCallbackVAList() == payload) System.out.println(1); else System.out.println(0);
    System.out.println(bridge.readNativeValueViaCallbackVariadic());
    System.out.println(bridge.readNativeValueViaCallbackVAList());
    if (bridge.checkPositiveViaCallback(5)) System.out.println(1); else System.out.println(0);
    if (bridge.checkPositiveViaCallback(0)) System.out.println(1); else System.out.println(0);
    System.out.println(bridge.addSevenViaCallback(1099511627786L));
    System.out.println(bridge.doubleViaCallback());
    System.out.println(bridge.floatViaCallback());
    System.out.println(bridge.byteViaCallback());
    System.out.println(bridge.charCallbackAsInt());
    System.out.println(bridge.shortViaCallback());
    System.out.println(staticSumViaCallback());
    System.out.println(staticSumVariadicViaCallback());
    System.out.println(staticSumVAListViaCallback());
    if (staticObjectViaCallback() == callbackObject) System.out.println(1); else System.out.println(0);
    if (staticObjectVariadicViaCallback() == callbackObject) System.out.println(1); else System.out.println(0);
    if (staticObjectVAListViaCallback() == callbackObject) System.out.println(1); else System.out.println(0);
    if (staticBooleanViaCallback()) System.out.println(1); else System.out.println(0);
    System.out.println(staticDoubleViaCallback());
    staticVoidViaCallback();
    System.out.println(staticCallbackMarker);
    try {
      CovariantBase covariant = bridge.getCovariantPayloadViaCallback();
      System.out.println(covariant.value);
      System.out.println(covariant.marker());
      CovariantBase staticCovariant = staticCovariantPayloadViaCallback();
      System.out.println(staticCovariant.value);
      System.out.println(staticCovariant.marker());
      bridge.storeReference(incompatibleValues, new Object());
      System.out.println("ArrayStoreException not caught");
    } catch (ArrayStoreException expected) {
      System.out.println("ArrayStoreException caught by DEX");
    }
  }
}`},
		fuenteJava{nombre: "Base.java", contenido: `package prueba.nativefixture;
public class Base {}`},
		fuenteJava{nombre: "CovariantBase.java", contenido: `package prueba.nativefixture;
public class CovariantBase { public int value = 91; public int marker() { return 1; } }`},
		fuenteJava{nombre: "CovariantChild.java", contenido: `package prueba.nativefixture;
public class CovariantChild extends CovariantBase { public int marker() { return 2; } }`},
		fuenteJava{nombre: "Marker.java", contenido: `package prueba.nativefixture;
public interface Marker {}`},
		fuenteJava{nombre: "Child.java", contenido: `package prueba.nativefixture;
public class Child extends Base implements Marker {}`},
		fuenteJava{nombre: "NativePayload.java", contenido: `package prueba.nativefixture;
public class NativePayload {
  public int value;
  public NativePayload(int value) { this.value = value; }
}`},
		fuenteJava{nombre: "StaticFields.java", contenido: `package prueba.nativefixture;
public class StaticFields {
  public static int initialized = initialize();
  public static int runs;
  private static int initialize() { runs++; return 39; }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) {
    NativeBridge.main(new String[0]);
  }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libnative_string_length.so", data: native},
		{name: "lib/arm64-v8a/libnative_new_object_fixture.so", data: nativeNewObjectA},
		{name: "lib/arm64-v8a/libnative_new_object_variadic_fixture.so", data: nativeNewObject},
		{name: "lib/arm64-v8a/libnative_new_object_valist_fixture.so", data: nativeNewObjectV},
		{name: "lib/arm64-v8a/libnative_int_field_fixture.so", data: nativeIntField},
		{name: "lib/arm64-v8a/libnative_long_field_fixture.so", data: nativeLongField},
		{name: "lib/arm64-v8a/libnative_byte_field_fixture.so", data: nativeByteField},
		{name: "lib/arm64-v8a/libnative_int_array_fixture.so", data: nativeIntArray},
		{name: "lib/arm64-v8a/libnative_long_array_fixture.so", data: nativeLongArray},
		{name: "lib/arm64-v8a/libnative_boolean_array_fixture.so", data: nativeBooleanArray},
		{name: "lib/arm64-v8a/libnative_char_array_fixture.so", data: nativeCharArray},
		{name: "lib/arm64-v8a/libnative_short_array_fixture.so", data: nativeShortArray},
		{name: "lib/arm64-v8a/libnative_double_array_fixture.so", data: nativeDoubleArray},
		{name: "lib/arm64-v8a/libnative_double_array_create_fixture.so", data: nativeDoubleArrayCreate},
		{name: "lib/arm64-v8a/libnative_string_array_create_fixture.so", data: nativeStringArrayCreate},
		{name: "lib/arm64-v8a/libnative_object_array_store_fixture.so", data: nativeObjectArrayStore},
		{name: "lib/arm64-v8a/libnative_object_array_store_clear_fixture.so", data: nativeObjectArrayStoreClear},
		{name: "lib/arm64-v8a/libnative_instance_callback_fixture.so", data: nativeInstanceCallback},
		{name: "lib/arm64-v8a/libnative_object_callback_fixture.so", data: nativeObjectCallback},
		{name: "lib/arm64-v8a/libnative_object_variadic_callback_fixture.so", data: nativeObjectVariadicCallback},
		{name: "lib/arm64-v8a/libnative_object_valist_callback_fixture.so", data: nativeObjectVAListCallback},
		{name: "lib/arm64-v8a/libnative_int_variadic_callback_fixture.so", data: nativeIntVariadicCallback},
		{name: "lib/arm64-v8a/libnative_int_valist_callback_fixture.so", data: nativeIntVAListCallback},
		{name: "lib/arm64-v8a/libnative_boolean_callback_fixture.so", data: nativeBooleanCallback},
		{name: "lib/arm64-v8a/libnative_long_callback_fixture.so", data: nativeLongCallback},
		{name: "lib/arm64-v8a/libnative_double_callback_fixture.so", data: nativeDoubleCallback},
		{name: "lib/arm64-v8a/libnative_float_callback_fixture.so", data: nativeFloatCallback},
		{name: "lib/arm64-v8a/libnative_byte_callback_fixture.so", data: nativeByteCallback},
		{name: "lib/arm64-v8a/libnative_char_callback_fixture.so", data: nativeCharCallback},
		{name: "lib/arm64-v8a/libnative_short_callback_fixture.so", data: nativeShortCallback},
		{name: "lib/arm64-v8a/libnative_static_int_callback_fixture.so", data: nativeStaticIntCallback},
		{name: "lib/arm64-v8a/libnative_static_int_variadic_callback_fixture.so", data: nativeStaticIntVariadicCallback},
		{name: "lib/arm64-v8a/libnative_static_int_valist_callback_fixture.so", data: nativeStaticIntVAListCallback},
		{name: "lib/arm64-v8a/libnative_static_object_callback_fixture.so", data: nativeStaticObjectCallback},
		{name: "lib/arm64-v8a/libnative_static_object_variadic_callback_fixture.so", data: nativeStaticObjectVariadicCallback},
		{name: "lib/arm64-v8a/libnative_static_object_valist_callback_fixture.so", data: nativeStaticObjectVAListCallback},
		{name: "lib/arm64-v8a/libnative_static_boolean_callback_fixture.so", data: nativeStaticBooleanCallback},
		{name: "lib/arm64-v8a/libnative_static_double_callback_fixture.so", data: nativeStaticDoubleCallback},
		{name: "lib/arm64-v8a/libnative_static_void_callback_fixture.so", data: nativeStaticVoidCallback},
		{name: "lib/arm64-v8a/libnative_scalar_double_fixture.so", data: nativeScalarDouble},
		{name: "lib/arm64-v8a/libnative_object_field_fixture.so", data: nativeObjectField},
		{name: "lib/arm64-v8a/libnative_static_int_field_fixture.so", data: nativeStaticIntField},
		{name: "lib/arm64-v8a/libnative_static_long_field_fixture.so", data: nativeStaticLongField},
		{name: "lib/arm64-v8a/libnative_static_field_init_fixture.so", data: nativeStaticFieldInit},
		{name: "lib/arm64-v8a/libnative_object_array_fixture.so", data: nativeObjectArray},
		{name: "lib/arm64-v8a/libnative_covariant_object_callback_fixture.so", data: nativeCovariantObjectCallback},
		{name: "lib/arm64-v8a/libnative_static_covariant_object_callback_fixture.so", data: nativeStaticCovariantObjectCallback},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_NATIVE_STRING_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const class = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("native JNIEnv string-length call failed: %v; notices=%v", err, m.avisos)
	}
	storeReference := program.clases[class].metodos["storeReference([Ljava/lang/Object;Ljava/lang/Object;)V"]
	if storeReference == nil {
		t.Fatal("fixture DEX has no native Object[] store method")
	}
	stringArray := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{nil}}
	plainObject := &objetoDalvik{clase: "Ljava/lang/Object;", claseConcreta: "Ljava/lang/Object;", campos: map[string]any{}}
	_, err = m.ejecutaNativoARM64(class, storeReference, []any{
		&objetoDalvik{clase: class, claseConcreta: class, campos: map[string]any{}}, stringArray, plainObject,
	})
	if exception := excepcionDe(err); exception == nil || exception.tipo != "Ljava/lang/ArrayStoreException;" {
		t.Fatalf("JNI invalid store returned exception %v, want ArrayStoreException", err)
	}
	if stringArray.datos[0] != nil {
		t.Fatalf("rejected incompatible JNI store changed String[]: %#v", stringArray.datos)
	}
	want := []string{"7", "73", "73", "73", "0", "1", "2", "1", "2", "1", "1", "1", "2", "2", "1", "2", "2", "39", "39", "39", "1", "2", "1", "1", "1", "1", "1", "127", "-128", "17", "17", "1099511627793", "1099511627793", "1", "1", "65537", "1", "-32750", "-32750", "1", "1", "2", "1", "1", "2", "1", "4.125", "37", "37", "1", "1", "1", "37", "37", "1", "0", "1099511627793", "3.125", "1.625", "-128", "65535", "-32768", "42", "42", "42", "1", "1", "1", "1", "2.875", "9", "91", "2", "91", "2", "ArrayStoreException caught by DEX"}
	if len(m.consola) != len(want) {
		t.Fatalf("native JNI string + field output=%v, want %v", m.consola, want)
	}
	for i, line := range want {
		if m.consola[i].Texto != line {
			t.Fatalf("native JNI output[%d]=%q, want %q; all=%v", i, m.consola[i].Texto, line, m.consola)
		}
	}
}

func TestDexLoadLibraryResuelveDependenciaDTNeededDeAPK(t *testing.T) {
	const (
		consumerName = "libnative_consumer_fixture.so"
		providerName = "libnative_provider_fixture.so"
		imported     = "native_provider_answer"
	)
	consumer := elfNativeDependencyFixture(providerName, "Java_prueba_nativefixture_NativeBridge_answer", imported)
	provider := elfNativeSymbolFixture(imported)
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native int answer();
  public static void main(String[] args) {
    System.loadLibrary("native_consumer_fixture");
    System.out.println(answer());
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) {
    NativeBridge.main(new String[0]);
  }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + consumerName, data: consumer},
		{name: "lib/arm64-v8a/" + providerName, data: provider},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_NATIVE_DEPENDENCY_APK_FIXTURE_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const class = "Lprueba/nativefixture/NativeBridge;"
	method := program.clases[class].metodos["answer()I"]
	if method == nil || method.acceso&0x0100 == 0 || method.item != nil {
		t.Fatalf("compiler did not emit native answer method: %+v", method)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX + APK DT_NEEDED dispatch failed: %v; notices=%v", err, m.avisos)
	}
	if len(m.consola) != 1 || m.consola[0].Texto != "42" {
		t.Fatalf("transitive native output=%v, want [42] from the provider DSO", m.consola)
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("consumer DSO did not finish System.loadLibrary: %+v", m.intentosNativos)
	}
}

func TestDexNativeDlopenAbrePluginDeLaAPK(t *testing.T) {
	const (
		consumerName = "libguest_dl_fixture.so"
		pluginName   = "libnative_plugin.so"
		symbol       = "Java_prueba_nativefixture_NativeBridge_openPlugin"
	)
	consumer := elfNativeDlopenFixture(symbol, pluginName)
	plugin := elfNativeSymbolFixture("native_plugin_answer")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native long openPlugin();
  public static void main(String[] args) {
    System.loadLibrary("guest_dl_fixture");
    System.out.println(openPlugin());
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + consumerName, data: consumer},
		{name: "lib/arm64-v8a/" + pluginName, data: plugin},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	class := "Lprueba/nativefixture/NativeBridge;"
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := machine.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX -> JNI -> dlopen APK plugin failed: %v; notices=%v", err, machine.avisos)
	}
	if machine.prog.nativeGuest == nil || machine.prog.nativeGuest.Image() == nil {
		t.Fatal("dlopen did not map the APK plugin into the ARM64 guest")
	}
	want := strconv.FormatUint(machine.prog.nativeGuest.Image().Base, 10)
	if len(machine.consola) != 1 || machine.consola[0].Texto != want {
		t.Fatalf("native dlopen returned %v; want plugin handle %s", machine.consola, want)
	}
	if len(machine.intentosNativos) != 1 || machine.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("System.loadLibrary root status=%+v", machine.intentosNativos)
	}
}

func elfNativeDlopenFixture(exported, library string) []byte {
	const (
		textOffset  = 0x1000
		nameAddress = 0x13c0
	)
	data := elfNativeDependencyFixture("libdl.so", exported, "dlopen")
	words := []uint32{
		0xa9bf7bf3, // stp x19, x30, [sp, #-16]!
		0x10001de0, // adr x0, library name at 0x13c0
		0xd2800041, // mov x1, #RTLD_NOW
		0x580001a8, // ldr x8, relocated dlopen pointer at 0x1040
		0xd63f0100, // blr x8
		0xa8c17bf3, // ldp x19, x30, [sp], #16
		0xd65f03c0, // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[textOffset+index*4:], word)
	}
	copy(data[nameAddress:], append([]byte(library), 0))
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func TestDexNativeJNIImportsRealBionicFromSystemProfile(t *testing.T) {
	libcPath := os.Getenv("APKC_ANDROID_BIONIC_LIBC_FIXTURE")
	if libcPath == "" {
		t.Skip("set APKC_ANDROID_BIONIC_LIBC_FIXTURE to an Android ARM64 libc.so")
	}
	libc, err := os.ReadFile(libcPath)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := nativearm64.NewAndroidGuestSystemProfile(26, nativearm64.AndroidABIArm64V8A,
		map[string][]byte{"libc.so": libc})
	if err != nil {
		t.Fatalf("load API 26 Bionic system profile: %v", err)
	}
	const (
		libraryName = "libguest_bionic_fixture.so"
		symbol      = "Java_prueba_nativefixture_NativeBridge_systemStrlen"
	)
	native := elfNativeSystemStrlenFixture(symbol)
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native int systemStrlen();
  public static void main(String[] args) {
    System.loadLibrary("guest_bionic_fixture");
    System.out.println(systemStrlen());
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	program.androidSystemProfile = profile
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	class := "Lprueba/nativefixture/NativeBridge;"
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := machine.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX -> JNI -> APK DSO -> API 26 Bionic strnlen failed: %v; notices=%v", err, machine.avisos)
	}
	if len(machine.consola) != 1 || machine.consola[0].Texto != "9" {
		t.Fatalf("Bionic strlen result=%v; want 9", machine.consola)
	}
}

func elfNativeSystemStrlenFixture(exported string) []byte {
	const nameAddress = 0x13c0
	data := elfNativeDependencyFixture("libc.so", exported, "strnlen")
	words := []uint32{
		0xa9bf7bf3, // stp x19, x30, [sp, #-16]!
		0x10001de0, // adr x0, literal string at 0x13c0
		0x580001c8, // ldr x8, relocated strnlen pointer at 0x1040
		0xd63f0100, // blr x8
		0xa8c17bf3, // ldp x19, x30, [sp], #16
		0xd65f03c0, // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	copy(data[nameAddress:], "bionic-ok\x00")
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func TestDexNativeJNIDlopenAndDlsymResolveBionicSystemProfile(t *testing.T) {
	libcPath := os.Getenv("APKC_ANDROID_BIONIC_LIBC_FIXTURE")
	if libcPath == "" {
		t.Skip("set APKC_ANDROID_BIONIC_LIBC_FIXTURE to an Android ARM64 libc.so")
	}
	libc, err := os.ReadFile(libcPath)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := nativearm64.NewAndroidGuestSystemProfile(26, nativearm64.AndroidABIArm64V8A,
		map[string][]byte{"libc.so": libc})
	if err != nil {
		t.Fatalf("load API 26 Bionic system profile: %v", err)
	}
	openName := "Java_prueba_nativefixture_NativeBridge_openBionicLibrary"
	callName := "Java_prueba_nativefixture_NativeBridge_callBionicStrnlen"
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native long openBionicLibrary();
  public static native int callBionicStrnlen(long handle);
  public static void main(String[] args) {
    System.loadLibrary("guest_bionic_profile_open");
    long handle = openBionicLibrary();
    System.loadLibrary("guest_bionic_profile_dlsym");
    System.out.println(callBionicStrnlen(handle));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libguest_bionic_profile_open.so", data: elfNativeProfileOpenFixture(openName)},
		{name: "lib/arm64-v8a/libguest_bionic_profile_dlsym.so", data: elfNativeProfileDlsymFixture(callName)},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	program.androidSystemProfile = profile
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	class := "Lprueba/nativefixture/NativeBridge;"
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := machine.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX -> JNI -> dlopen(profile libc.so) -> dlsym(strnlen) failed: %v; notices=%v", err, machine.avisos)
	}
	if len(machine.consola) != 1 || machine.consola[0].Texto != "9" {
		t.Fatalf("profile dlsym strnlen result=%v; want 9", machine.consola)
	}
}

func elfNativeNoDependencyImportFixture(exported, imported string) []byte {
	data := elfNativeDependencyFixture("", exported, imported)
	dynamic := data[0x1280 : 0x1280+9*16]
	copy(dynamic[:7*16], dynamic[16:8*16])
	clear(dynamic[7*16 : 8*16])
	binary.LittleEndian.PutUint64(dynamic[7*16:], uint64(elf.DT_NULL))
	binary.LittleEndian.PutUint64(data[120+32:], 8*16)
	binary.LittleEndian.PutUint64(data[120+40:], 8*16)
	binary.LittleEndian.PutUint64(data[0x1400+5*64+32:], 8*16)
	return data
}

func elfNativeProfileOpenFixture(exported string) []byte {
	const nameAddress = 0x13c0
	data := elfNativeNoDependencyImportFixture(exported, "dlopen")
	words := []uint32{
		0xa9bf7bf3, // stp x19, x30, [sp, #-16]!
		0x10001de0, // adr x0, libc.so at 0x13c0
		0xd2800041, // mov x1, #RTLD_NOW
		0x580001a8, // ldr x8, relocated dlopen pointer at 0x1040
		0xd63f0100, // blr x8
		0xa8c17bf3, // ldp x19, x30, [sp], #16
		0xd65f03c0, // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	copy(data[nameAddress:], "libc.so\x00")
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func elfNativeProfileDlsymFixture(exported string) []byte {
	data := elfNativeNoDependencyImportFixture(exported, "dlsym")
	adr := func(register int, delta int) uint32 {
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words := []uint32{
		0xa9bf7bf3,            // stp x19, x30, [sp, #-16]!
		0xaa0203f3,            // mov x19, x2 (JNI long handle)
		0xaa1303e0,            // mov x0, x19
		adr(1, 0x13c0-0x100c), // adr x1, strnlen symbol
		0x58000188,            // ldr x8, relocated dlsym pointer at 0x1040
		0xd63f0100,            // blr x8
		0xaa0003f3,            // mov x19, x0 (real Bionic strnlen pointer)
		adr(0, 0x13c8-0x101c), // adr x0, bionic-ok string
		0xd2800801,            // mov x1, #64
		0xd63f0260,            // blr x19
		0xa8c17bf3,            // ldp x19, x30, [sp], #16
		0xd65f03c0,            // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	copy(data[0x13c0:], "strnlen\x00bionic-ok\x00")
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func TestDexNativeJNIImportsRealBionicSqrtfFromSystemProfile(t *testing.T) {
	libcPath := os.Getenv("APKC_ANDROID_PROFILE_BIONIC_LIBC_FIXTURE")
	libmPath := os.Getenv("APKC_ANDROID_PROFILE_BIONIC_LIBM_FIXTURE")
	if libcPath == "" || libmPath == "" {
		t.Skip("set APKC_ANDROID_PROFILE_BIONIC_LIBC_FIXTURE and APKC_ANDROID_PROFILE_BIONIC_LIBM_FIXTURE to API 26 ARM64 system libraries")
	}
	libc, err := os.ReadFile(libcPath)
	if err != nil {
		t.Fatal(err)
	}
	libm, err := os.ReadFile(libmPath)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := nativearm64.NewAndroidGuestSystemProfile(26, nativearm64.AndroidABIArm64V8A,
		map[string][]byte{"libc.so": libc, "libm.so": libm})
	if err != nil {
		t.Fatalf("load API 26 Bionic libc/libm profile: %v", err)
	}
	const (
		libraryName = "libguest_bionic_libm_fixture.so"
		symbol      = "Java_prueba_nativefixture_NativeBridge_systemSqrtf"
	)
	native := elfNativeSystemSqrtfFixture(symbol)
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native float systemSqrtf();
  public static void main(String[] args) {
    System.loadLibrary("guest_bionic_libm_fixture");
    if (systemSqrtf() == 2.0f) System.out.println("2.0");
    else System.out.println("bad");
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	program.androidSystemProfile = profile
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	class := "Lprueba/nativefixture/NativeBridge;"
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := machine.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX -> JNI -> API 26 Bionic libm sqrtf failed: %v; notices=%v", err, machine.avisos)
	}
	if len(machine.consola) != 1 || machine.consola[0].Texto != "2.0" {
		t.Fatalf("Bionic sqrtf result=%v; want 2.0", machine.consola)
	}
}

func elfNativeSystemSqrtfFixture(exported string) []byte {
	data := elfNativeDependencyFixture("libm.so", exported, "sqrtf")
	words := []uint32{
		0xa9bf7bf3, // stp x19, x30, [sp, #-16]!
		0x52a81000, // movz w0, #0x4080, lsl #16 (IEEE 754 float32 4.0)
		0x1e270000, // fmov s0, w0
		0x580001a8, // ldr x8, relocated sqrtf pointer at 0x1040
		0xd63f0100, // blr x8
		0xa8c17bf3, // ldp x19, x30, [sp], #16
		0xd65f03c0, // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func TestDexNativeJNIExecutesRealBionicLibdlWrappersFromSystemProfile(t *testing.T) {
	libcPath := os.Getenv("APKC_ANDROID_PROFILE_BIONIC_LIBC_FIXTURE")
	libmPath := os.Getenv("APKC_ANDROID_PROFILE_BIONIC_LIBM_FIXTURE")
	libdlPath := os.Getenv("APKC_ANDROID_PROFILE_BIONIC_LIBDL_FIXTURE")
	if libcPath == "" || libmPath == "" || libdlPath == "" {
		t.Skip("set APKC_ANDROID_PROFILE_BIONIC_LIBC_FIXTURE, APKC_ANDROID_PROFILE_BIONIC_LIBM_FIXTURE and APKC_ANDROID_PROFILE_BIONIC_LIBDL_FIXTURE from the same API 26 ARM64 system image")
	}
	libraries := make(map[string][]byte, 3)
	for soname, filename := range map[string]string{
		"libc.so":  libcPath,
		"libm.so":  libmPath,
		"libdl.so": libdlPath,
	} {
		data, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		libraries[soname] = data
	}
	profile, err := nativearm64.NewAndroidGuestSystemProfile(26, nativearm64.AndroidABIArm64V8A, libraries)
	if err != nil {
		t.Fatalf("load API 26 Bionic libc/libm/libdl profile: %v", err)
	}
	const (
		libraryName        = "libguest_bionic_libdl_fixture.so"
		dlsymLibraryName   = "libguest_bionic_dlsym_fixture.so"
		dlerrorLibraryName = "libguest_bionic_dlerror_fixture.so"
		dlcloseLibraryName = "libguest_bionic_dlclose_fixture.so"
		missingLibraryName = "libguest_bionic_missing_fixture.so"
		pluginName         = "libbionic_dlopen_plugin.so"
		symbol             = "Java_prueba_nativefixture_NativeBridge_openPlugin"
		dlsymSymbol        = "Java_prueba_nativefixture_NativeBridge_lookupPlugin"
		dlerrorSymbol      = "Java_prueba_nativefixture_NativeBridge_hasDlerror"
		dlcloseSymbol      = "Java_prueba_nativefixture_NativeBridge_closePlugin"
		missingSymbol      = "Java_prueba_nativefixture_NativeBridge_openMissing"
	)
	native := elfNativeSystemDlopenFixture(symbol, pluginName)
	dlsymNative := elfNativeSystemDlsymFixture(dlsymSymbol, "plugin_answer")
	dlerrorNative := elfNativeSystemDlerrorFixture(dlerrorSymbol)
	dlcloseNative := elfNativeSystemDlcloseFixture(dlcloseSymbol)
	missingNative := elfNativeSystemDlopenFixture(missingSymbol, "libbionic_missing_plugin.so")
	plugin := elfNativeDependencyFixture("libc.so", "plugin_answer", "memcpy")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native long openPlugin();
  public static native long lookupPlugin(long handle);
  public static native int hasDlerror();
  public static native int closePlugin(long handle);
  public static native long openMissing();
  public static void main(String[] args) {
    System.loadLibrary("guest_bionic_libdl_fixture");
    long handle = openPlugin();
    if (handle == 0L) { System.out.println("bionic-dlopen-failed"); return; }
    System.out.println("bionic-dlopen-ok");
    System.loadLibrary("guest_bionic_dlsym_fixture");
    if (lookupPlugin(handle) != 0L) System.out.println("bionic-dlsym-ok");
    else System.out.println("bionic-dlsym-failed");
    System.loadLibrary("guest_bionic_dlerror_fixture");
    System.loadLibrary("guest_bionic_dlclose_fixture");
    System.loadLibrary("guest_bionic_missing_fixture");
    if (openMissing() == 0L) System.out.println("bionic-missing-ok");
    else System.out.println("bionic-missing-failed");
    if (hasDlerror() == 1) {
      if (hasDlerror() == 0) System.out.println("bionic-dlerror-ok");
      else System.out.println("bionic-dlerror-failed");
    } else System.out.println("bionic-dlerror-failed");
    if (closePlugin(handle) == 0) System.out.println("bionic-dlclose-ok");
    else System.out.println("bionic-dlclose-failed");
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
		{name: "lib/arm64-v8a/" + dlsymLibraryName, data: dlsymNative},
		{name: "lib/arm64-v8a/" + dlerrorLibraryName, data: dlerrorNative},
		{name: "lib/arm64-v8a/" + dlcloseLibraryName, data: dlcloseNative},
		{name: "lib/arm64-v8a/" + missingLibraryName, data: missingNative},
		{name: "lib/arm64-v8a/" + pluginName, data: plugin},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	program.androidSystemProfile = profile
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	class := "Lprueba/nativefixture/NativeBridge;"
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := machine.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX -> JNI -> real API 26 Bionic libdl.dlopen -> Go loader bridge failed: %v; notices=%v",
			err, machine.avisos)
	}
	wantOutput := []string{"bionic-dlopen-ok", "bionic-dlsym-ok", "bionic-missing-ok", "bionic-dlerror-ok", "bionic-dlclose-ok"}
	if len(machine.consola) != len(wantOutput) {
		t.Fatalf("real Bionic libdl output=%v; want %v", machine.consola, wantOutput)
	}
	for index, expected := range wantOutput {
		if machine.consola[index].Texto != expected {
			t.Fatalf("real Bionic libdl output[%d]=%q; want %q", index, machine.consola[index].Texto, expected)
		}
	}
	guest := machine.prog.nativeGuest
	if guest == nil {
		t.Fatal("real Bionic libdl left no JNI guest")
	}
	if _, pluginLoaded := guest.LoadedImage(pluginName); pluginLoaded {
		t.Fatal("real Bionic dlclose left the APK plugin mapped after its last reference")
	}
	consumer, ok := guest.LoadedImage(libraryName)
	if !ok {
		t.Fatalf("JNI consumer %s was not retained in the guest", libraryName)
	}
	libdl, ok := guest.LoadedImage("libdl.so")
	if !ok {
		t.Fatal("API 26 system-profile libdl.so was not mapped into the guest")
	}
	realDlopen := libdl.ExportedSymbols["dlopen"]
	if realDlopen == 0 {
		t.Fatal("API 26 Bionic libdl.so does not export dlopen")
	}
	var slot [8]byte
	if err := consumer.Read(consumer.Base+0x1040, slot[:]); err != nil {
		t.Fatalf("read JNI consumer dlopen JUMP_SLOT: %v", err)
	}
	if linkedDlopen := binary.LittleEndian.Uint64(slot[:]); linkedDlopen != realDlopen {
		t.Fatalf("JNI consumer dlopen JUMP_SLOT=%#x; want real Bionic libdl.so export at %#x",
			linkedDlopen, realDlopen)
	}
	dlsymConsumer, ok := guest.LoadedImage(dlsymLibraryName)
	if !ok {
		t.Fatalf("JNI dlsym consumer %s was not retained in the guest", dlsymLibraryName)
	}
	realDlsym := libdl.ExportedSymbols["dlsym"]
	if realDlsym == 0 {
		t.Fatal("API 26 Bionic libdl.so does not export dlsym")
	}
	if err := dlsymConsumer.Read(dlsymConsumer.Base+0x1040, slot[:]); err != nil {
		t.Fatalf("read JNI consumer dlsym JUMP_SLOT: %v", err)
	}
	if linkedDlsym := binary.LittleEndian.Uint64(slot[:]); linkedDlsym != realDlsym {
		t.Fatalf("JNI consumer dlsym JUMP_SLOT=%#x; want real Bionic libdl.so export at %#x",
			linkedDlsym, realDlsym)
	}
	dlerrorConsumer, ok := guest.LoadedImage(dlerrorLibraryName)
	if !ok {
		t.Fatalf("JNI dlerror consumer %s was not retained in the guest", dlerrorLibraryName)
	}
	realDlerror := libdl.ExportedSymbols["dlerror"]
	if realDlerror == 0 {
		t.Fatal("API 26 Bionic libdl.so does not export dlerror")
	}
	if err := dlerrorConsumer.Read(dlerrorConsumer.Base+0x1040, slot[:]); err != nil {
		t.Fatalf("read JNI consumer dlerror JUMP_SLOT: %v", err)
	}
	if linkedDlerror := binary.LittleEndian.Uint64(slot[:]); linkedDlerror != realDlerror {
		t.Fatalf("JNI consumer dlerror JUMP_SLOT=%#x; want real Bionic libdl.so export at %#x",
			linkedDlerror, realDlerror)
	}
	dlcloseConsumer, ok := guest.LoadedImage(dlcloseLibraryName)
	if !ok {
		t.Fatalf("JNI dlclose consumer %s was not retained in the guest", dlcloseLibraryName)
	}
	realDlclose := libdl.ExportedSymbols["dlclose"]
	if realDlclose == 0 {
		t.Fatal("API 26 Bionic libdl.so does not export dlclose")
	}
	if err := dlcloseConsumer.Read(dlcloseConsumer.Base+0x1040, slot[:]); err != nil {
		t.Fatalf("read JNI consumer dlclose JUMP_SLOT: %v", err)
	}
	if linkedDlclose := binary.LittleEndian.Uint64(slot[:]); linkedDlclose != realDlclose {
		t.Fatalf("JNI consumer dlclose JUMP_SLOT=%#x; want real Bionic libdl.so export at %#x",
			linkedDlclose, realDlclose)
	}
	t.Logf("executed Bionic libdl.so wrappers: dlopen=%#x (JUMP_SLOT %#x, loaded and then unloaded %s); dlsym=%#x (JUMP_SLOT %#x, plugin_answer resolved); dlerror=%#x (JUMP_SLOT %#x, error pointer consumed once); dlclose=%#x (JUMP_SLOT %#x, returned 0)",
		realDlopen, consumer.Base+0x1040, pluginName,
		realDlsym, dlsymConsumer.Base+0x1040,
		realDlerror, dlerrorConsumer.Base+0x1040,
		realDlclose, dlcloseConsumer.Base+0x1040)
}

func elfNativeSystemDlopenFixture(exported, pluginName string) []byte {
	const pluginNameAddress = 0x13c0
	data := elfNativeDependencyFixture("libdl.so", exported, "dlopen")
	words := []uint32{
		0xa9bf7bf3, // stp x19, x30, [sp, #-16]!
		0x10000000, // adr x0, plugin SONAME below
		0xd2800041, // movz x1, #2 (RTLD_NOW)
		0x580001a8, // ldr x8, relocated dlopen pointer at 0x1040
		0xd63f0100, // blr x8
		0xa8c17bf3, // ldp x19, x30, [sp], #16
		0xd65f03c0, // ret
	}
	delta := uint32(pluginNameAddress - 0x1004)
	words[1] = 0x10000000 | (delta&3)<<29 | ((delta>>2)&0x7ffff)<<5
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	copy(data[pluginNameAddress:], pluginName+"\x00")
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func elfNativeSystemDlsymFixture(exported, targetSymbol string) []byte {
	const targetSymbolAddress = 0x13c0
	data := elfNativeDependencyFixture("libdl.so", exported, "dlsym")
	adr := func(register int, delta int) uint32 {
		immediate := uint32(delta) & 0x1fffff
		return 0x10000000 | (immediate&3)<<29 | ((immediate>>2)&0x7ffff)<<5 | uint32(register)
	}
	words := []uint32{
		0xa9bf7bf3,                         // stp x19, x30, [sp, #-16]!
		0xaa0203e0,                         // mov x0, x2 (the JNI long handle)
		adr(1, targetSymbolAddress-0x1008), // adr x1, target symbol
		0x580001a8,                         // ldr x8, relocated dlsym pointer at 0x1040
		0xd63f0100,                         // blr x8
		0xa8c17bf3,                         // ldp x19, x30, [sp], #16
		0xd65f03c0,                         // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	copy(data[targetSymbolAddress:], targetSymbol+"\x00")
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func elfNativeSystemDlerrorFixture(exported string) []byte {
	data := elfNativeDependencyFixture("libdl.so", exported, "dlerror")
	words := []uint32{
		0xa9bf7bf3, // stp x19, x30, [sp, #-16]!
		0x580001e8, // ldr x8, relocated dlerror pointer at 0x1040
		0xd63f0100, // blr x8
		0xb4000060, // cbz x0, return false
		0xd2800020, // mov x0, #1
		0x14000002, // b restore
		0xaa1f03e0, // mov x0, xzr
		0xa8c17bf3, // ldp x19, x30, [sp], #16
		0xd65f03c0, // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func elfNativeSystemDlcloseFixture(exported string) []byte {
	data := elfNativeDependencyFixture("libdl.so", exported, "dlclose")
	words := []uint32{
		0xa9bf7bf3, // stp x19, x30, [sp, #-16]!
		0xaa0203e0, // mov x0, x2 (the JNI long handle)
		0x580001c8, // ldr x8, relocated dlclose pointer at 0x1040
		0xd63f0100, // blr x8
		0xa8c17bf3, // ldp x19, x30, [sp], #16
		0xd65f03c0, // ret
	}
	for index, word := range words {
		binary.LittleEndian.PutUint32(data[0x1000+index*4:], word)
	}
	binary.LittleEndian.PutUint64(data[0x1128:], uint64(len(words)*4))
	binary.LittleEndian.PutUint64(data[0x1460:], uint64(len(words)*4))
	return data
}

func TestDexJNIStaticFieldPropagaExceptionInInitializerYNoClassDefFound(t *testing.T) {
	const (
		className   = "prueba/nativefixture/FailedStaticFields"
		libraryName = "libclinit_failure_fixture.so"
	)
	native := elfNativeStaticFieldLookupFixture(
		"Java_prueba_nativefixture_NativeBridge_readFailedStaticField", className, "value", "I")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static native int readFailedStaticField();
  public static void main(String[] args) {
    System.loadLibrary("clinit_failure_fixture");
    try { readFailedStaticField(); System.out.println("first call returned"); }
    catch (ExceptionInInitializerError expected) {
      System.out.println("first EIIE");
      System.out.println(expected.getCause().getClass().getName());
    }
    try { readFailedStaticField(); System.out.println("second call returned"); }
    catch (NoClassDefFoundError expected) { System.out.println("second NCDFE"); }
  }
}`},
		fuenteJava{nombre: "FailedStaticFields.java", contenido: `package prueba.nativefixture;
public class FailedStaticFields {
  public static int value = initialize();
  private static int initialize() { int divisor = zero(); return 1 / divisor; }
  private static int zero() { return 0; }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_CLINIT_JNI_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX + APK DSO did not propagate initializer failures through JNI: %v; console=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	if len(m.consola) != 3 || m.consola[0].Texto != "first EIIE" ||
		m.consola[1].Texto != "java.lang.ArithmeticException" || m.consola[2].Texto != "second NCDFE" {
		t.Fatalf("APK/DSO initializer output=%v, want [first EIIE java.lang.ArithmeticException second NCDFE]", m.consola)
	}
	failed := program.clases["L"+className+";"]
	if failed == nil || failed.clinitEstado != 4 {
		t.Fatalf("failed target class did not remain erroneous: %+v", failed)
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("failure DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringLengthDesdeMetodoJavaExterno(t *testing.T) {
	const libraryName = "libjni_string_method_fixture.so"
	native := elfNativeStringLengthCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_getLength")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native int getLength(String value);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_method_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.getLength("Hola ñ"));
    System.out.println(bridge.getLength("A😀"));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_METHOD_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallIntMethodA did not dispatch String.length: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	if len(m.consola) != 2 || m.consola[0].Texto != "6" || m.consola[1].Texto != "3" {
		t.Fatalf("String.length JNI output=%v, want UTF-16 lengths [6 3]", m.consola)
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringCharAtDesdeMetodoJavaExterno(t *testing.T) {
	const libraryName = "libjni_string_charat_fixture.so"
	native := elfNativeStringCharAtCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_charAtNative")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native char charAtNative(String value, int index);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_charat_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.charAtNative("Hola ñ", 5) == '\u00f1');
    System.out.println(bridge.charAtNative("A😀", 1) == '\ud83d');
    System.out.println(bridge.charAtNative("A😀", 2) == '\ude00');
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_CHARAT_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallCharMethodA did not dispatch String.charAt: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "1"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.charAt JNI output=%v, want three successful comparisons against UTF-16 units", m.consola)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.charAt JNI comparison[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringEqualsDesdeMetodoJavaExterno(t *testing.T) {
	const libraryName = "libjni_string_equals_fixture.so"
	native := elfNativeStringEqualsCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_areEqual")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native boolean areEqual(String left, String right);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_equals_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.areEqual("Hola ñ", "Hola ñ"));
    System.out.println(bridge.areEqual("Hola ñ", "Hola n"));
    System.out.println(bridge.areEqual("A😀", "A😀"));
    System.out.println(bridge.areEqual("Hola ñ", null));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_EQUALS_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallBooleanMethodA did not dispatch String.equals: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "0", "1", "0"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.equals JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.equals JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringStartsWithDesdeMetodoJavaExterno(t *testing.T) {
	const libraryName = "libjni_string_starts_with_fixture.so"
	native := elfNativeStringStartsWithCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_hasPrefix")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native boolean hasPrefix(String value, String prefix);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_starts_with_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.hasPrefix("Hola ñ", "Hola"));
    System.out.println(bridge.hasPrefix("Hola ñ", "ola"));
    System.out.println(bridge.hasPrefix("A😀", "A😀"));
    System.out.println(bridge.hasPrefix("A😀", "😀"));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_STARTS_WITH_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallBooleanMethodA did not dispatch String.startsWith: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "0", "1", "0"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.startsWith JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.startsWith JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringIndexOfDesdeMetodoJavaExterno(t *testing.T) {
	const libraryName = "libjni_string_index_of_fixture.so"
	native := elfNativeStringIndexOfCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_findIndex")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native int findIndex(String value, String needle);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_index_of_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.findIndex("Hola ñ", "ñ") == 5);
    System.out.println(bridge.findIndex("A😀", "😀") == 1);
    System.out.println(bridge.findIndex("Hola", "x") == -1);
    System.out.println(bridge.findIndex("A😀", "") == 0);
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_INDEX_OF_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallIntMethodA did not dispatch String.indexOf: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "1", "1"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.indexOf JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.indexOf JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringSubstringDevuelveObjetoDesdeMetodoJavaExterno(t *testing.T) {
	const libraryName = "libjni_string_substring_fixture.so"
	native := elfNativeStringSubstringCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_substringFrom")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native String substringFrom(String value, int start);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_substring_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.substringFrom("Hola ñ", 5).equals("ñ"));
    System.out.println(bridge.substringFrom("A😀", 1).equals("😀"));
    System.out.println(bridge.substringFrom("Hola ñ", 6).equals(""));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_SUBSTRING_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallObjectMethodA did not return String.substring: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "1"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.substring JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.substring JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringConcatPorCallbackConArgumentoYRetornoObjeto(t *testing.T) {
	const libraryName = "libjni_string_concat_fixture.so"
	native := elfNativeStringConcatCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_concatNative")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native String concatNative(String left, String right);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_concat_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.concatNative("Hola ", "ñ").equals("Hola ñ"));
    System.out.println(bridge.concatNative("A", "😀").equals("A😀"));
    System.out.println(bridge.concatNative("", "fin").equals("fin"));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_CONCAT_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallObjectMethodA did not concatenate external Strings: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "1"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.concat JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.concat JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringCompareToPorCallbackDesdeDSO(t *testing.T) {
	const libraryName = "libjni_string_compare_to_fixture.so"
	native := elfNativeStringCompareToCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_compareNative")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native int compareNative(String left, String right);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_compare_to_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.compareNative("a", "b") < 0);
    System.out.println(bridge.compareNative("b", "a") > 0);
    System.out.println(bridge.compareNative("same", "same") == 0);
    System.out.println(bridge.compareNative("A😀", "A😁") < 0);
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_COMPARE_TO_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallIntMethodA did not dispatch String.compareTo: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "1", "1"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.compareTo JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.compareTo JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringContainsPorCallbackDesdeDSO(t *testing.T) {
	const libraryName = "libjni_string_contains_fixture.so"
	native := elfNativeStringContainsCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_containsNative")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native boolean containsNative(String text, String part);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_contains_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.containsNative("A😀B", "😀"));
    System.out.println(bridge.containsNative("A😀B", "😁"));
    System.out.println(bridge.containsNative("A😀B", ""));
    System.out.println(bridge.containsNative("A😀B", "😀B"));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_CONTAINS_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallBooleanMethodA did not dispatch String.contains(CharSequence): %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "0", "1", "1"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.contains JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.contains JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringEndsWithPorCallbackDesdeDSO(t *testing.T) {
	const libraryName = "libjni_string_ends_with_fixture.so"
	native := elfNativeStringEndsWithCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_endsWithNative")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native boolean endsWithNative(String text, String suffix);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_ends_with_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.endsWithNative("A😀", "😀"));
    System.out.println(bridge.endsWithNative("A😀", "😁"));
    System.out.println(bridge.endsWithNative("A😀", "A😀"));
    System.out.println(bridge.endsWithNative("A😀", "A"));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_ENDS_WITH_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallBooleanMethodA did not dispatch String.endsWith: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "0", "1", "0"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.endsWith JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.endsWith JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringEqualsIgnoreCasePorCallbackDesdeDSO(t *testing.T) {
	const libraryName = "libjni_string_equals_ignore_case_fixture.so"
	native := elfNativeStringBooleanMethodCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_equalsIgnoreCaseNative",
		"equalsIgnoreCase", "(Ljava/lang/String;)Z")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native boolean equalsIgnoreCaseNative(String left, String right);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_equals_ignore_case_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.equalsIgnoreCaseNative("MixedCase", "mIxEdCaSe"));
    System.out.println(bridge.equalsIgnoreCaseNative("Σ", "ς"));
    System.out.println(bridge.equalsIgnoreCaseNative("I", "ı"));
    System.out.println(bridge.equalsIgnoreCaseNative("K", "K"));
    System.out.println(bridge.equalsIgnoreCaseNative("Hello", "world"));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_EQUALS_IGNORE_CASE_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallBooleanMethodA did not dispatch String.equalsIgnoreCase: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "1", "1", "0"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.equalsIgnoreCase JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.equalsIgnoreCase JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringRegionMatchesPorCallbackDesdeDSO(t *testing.T) {
	const libraryName = "libjni_string_region_matches_fixture.so"
	native := elfNativeStringRegionMatchesCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_regionMatchesNative")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native boolean regionMatchesNative(String left, String right);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_region_matches_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.regionMatchesNative("AΣ", "aς"));
    System.out.println(bridge.regionMatchesNative("Iı", "iI"));
    System.out.println(bridge.regionMatchesNative("ab", "ac"));
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_REGION_MATCHES_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallBooleanMethodA did not dispatch String.regionMatches: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "0"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.regionMatches JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.regionMatches JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexJNILlamaStringLastIndexOfPorCallbackDesdeDSO(t *testing.T) {
	const libraryName = "libjni_string_last_index_fixture.so"
	native := elfNativeStringLastIndexOfCallbackFixture(
		"Java_prueba_nativefixture_NativeBridge_lastIndexNative")
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native int lastIndexNative(String text, String part);
  public static void main(String[] args) {
    System.loadLibrary("jni_string_last_index_fixture");
    NativeBridge bridge = new NativeBridge();
    System.out.println(bridge.lastIndexNative("a😀b😀", "😀") == 4);
    System.out.println(bridge.lastIndexNative("leeme.txt", ".") == 5);
    System.out.println(bridge.lastIndexNative("abc", "x") == -1);
    System.out.println(bridge.lastIndexNative("name", "") == 4);
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) { NativeBridge.main(new String[0]); }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/" + libraryName, data: native},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_JNI_STRING_LAST_INDEX_APK_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const owner = "Lprueba/nativefixture/NativeBridge;"
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("JNI GetMethodID/CallIntMethodA did not dispatch String.lastIndexOf: %v; output=%v; notices=%v",
			err, m.consola, m.avisos)
	}
	want := []string{"1", "1", "1", "1"}
	if len(m.consola) != len(want) {
		t.Fatalf("String.lastIndexOf JNI output=%v, want %v", m.consola, want)
	}
	for i, value := range want {
		if m.consola[i].Texto != value {
			t.Fatalf("String.lastIndexOf JNI output[%d]=%q, want %q; all output=%v", i, m.consola[i].Texto, value, m.consola)
		}
	}
	if len(m.intentosNativos) != 1 || m.intentosNativos[0].Biblioteca != libraryName ||
		m.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("String callback DSO did not load: %+v", m.intentosNativos)
	}
}

func TestDexLoadRealGlideWebpRegistersJNIFromAPK(t *testing.T) {
	path := os.Getenv("APKC_NATIVE_GLIDE_WEBP_FIXTURE")
	if path == "" {
		t.Skip("set APKC_NATIVE_GLIDE_WEBP_FIXTURE to the ARM64 DSO extracted from the Watch runtime APK")
	}
	library, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public static void main(String[] args) {
    System.loadLibrary("glide-webp");
    System.out.println("JNI_OK");
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) {
    NativeBridge.main(new String[0]);
  }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libglide-webp.so", data: library},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if output := os.Getenv("APKC_NATIVE_GLIDE_WEBP_APK_OUT"); output != "" {
		if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	const owner = "Lprueba/nativefixture/NativeBridge;"
	main := program.clases[owner].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := machine.ejecutaCuerpo(owner, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}}, []string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("real Glide JNI load failed: %v; notices=%v", err, machine.avisos)
	}
	if len(machine.intentosNativos) != 1 || machine.intentosNativos[0].Biblioteca != "libglide-webp.so" || machine.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("real Glide load attempts=%+v", machine.intentosNativos)
	}
	const expected = "com/bumptech/glide/integration/webp/WebpBitmapFactory"
	if len(machine.prog.nativeGuest.RegisteredMethods()) != 10 {
		t.Fatalf("JNI_OnLoad registered %d methods, want 10: %+v", len(machine.prog.nativeGuest.RegisteredMethods()), machine.prog.nativeGuest.RegisteredMethods())
	}
	if _, ok := machine.prog.nativeGuest.RegisteredMethod(expected, "nativeDecodeByteArray", "([BIILandroid/graphics/BitmapFactory$Options;F[B)Landroid/graphics/Bitmap;"); !ok {
		t.Fatalf("real JNI_OnLoad did not register %s.nativeDecodeByteArray", expected)
	}
	if len(machine.consola) != 1 || machine.consola[0].Texto != "JNI_OK" {
		t.Fatalf("DEX output=%v, want [JNI_OK] after loading the real DSO", machine.consola)
	}
}

func TestDexLoadRealGlideWebpDecodesByteArray(t *testing.T) {
	path := os.Getenv("APKC_NATIVE_GLIDE_WEBP_FIXTURE")
	if path == "" {
		t.Skip("set APKC_NATIVE_GLIDE_WEBP_FIXTURE to the ARM64 DSO extracted from the Watch runtime APK")
	}
	library, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "WebpBitmapFactory.java", contenido: `package com.bumptech.glide.integration.webp;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
public class WebpBitmapFactory {
  public static native Bitmap nativeDecodeByteArray(byte[] data, int offset, int length,
      BitmapFactory.Options options, float scale, byte[] tempStorage);
}`},
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import com.bumptech.glide.integration.webp.WebpBitmapFactory;
public class NativeBridge {
  public static void main(String[] args) {
    System.loadLibrary("glide-webp");
  }
  public static Bitmap decodeSample() {
    byte[] encoded = new byte[36];
    encoded[0] = 82; encoded[1] = 73; encoded[2] = 70; encoded[3] = 70;
    encoded[4] = 28; encoded[5] = 0; encoded[6] = 0; encoded[7] = 0;
    encoded[8] = 87; encoded[9] = 69; encoded[10] = 66; encoded[11] = 80;
    encoded[12] = 86; encoded[13] = 80; encoded[14] = 56; encoded[15] = 76;
    encoded[16] = 15; encoded[17] = 0; encoded[18] = 0; encoded[19] = 0;
    encoded[20] = 47; encoded[21] = 1; encoded[22] = 64; encoded[23] = 0;
    encoded[24] = 0; encoded[25] = 7; encoded[26] = 16; encoded[27] = (byte)-3;
    encoded[28] = (byte)-113; encoded[29] = (byte)-2; encoded[30] = 7; encoded[31] = 34;
    encoded[32] = (byte)-94; encoded[33] = (byte)-1; encoded[34] = 1; encoded[35] = 0;
    return decode(encoded, 0, 36, null, 1.0f, null);
  }
  public static Bitmap decode(byte[] encoded, int offset, int length,
      BitmapFactory.Options options, float scale, byte[] tempStorage) {
    Bitmap bitmap = WebpBitmapFactory.nativeDecodeByteArray(
        encoded, offset, length, options, scale, tempStorage);
    if (bitmap == null) System.out.println("DECODE_NULL");
    else if (bitmap.getWidth() != 2) System.out.println("DECODE_BAD_WIDTH");
    else if (bitmap.getHeight() != 2) System.out.println("DECODE_BAD_HEIGHT");
    else if (bitmap.getRowBytes() != 8) System.out.println("DECODE_BAD_STRIDE");
    else if (bitmap.getPixel(0, 0) != 0xffff0000) System.out.println("DECODE_BAD_PIXEL");
    else System.out.println("DECODE_OK");
    return bitmap;
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.widget.ImageView;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) {
    NativeBridge.main(new String[0]);
    setContentView(0x7f040000);
    ImageView image = (ImageView)findViewById(0x7f030000);
    image.setImageBitmap(NativeBridge.decodeSample());
  }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	arsc, err := escribeTablaRecursos(tablaVisual())
	if err != nil {
		t.Fatalf("write native ImageView resources: %v", err)
	}
	layoutBytes, err := escribeAXML(documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 1}},
		utf8: true,
		raiz: &elementoEscribir{nombre: "ImageView", linea: 1, attrs: []atributoEscribir{
			{ns: "android", nombre: "id", id: idAttrId, tipo: tipoReferencia, datos: 0x7f030000},
			{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
			{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
		}},
	})
	if err != nil {
		t.Fatalf("write native ImageView layout: %v", err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "resources.arsc", data: arsc},
		{name: "res/layout/main.xml", data: layoutBytes},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libglide-webp.so", data: library},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if outputPath := os.Getenv("APKC_NATIVE_GLIDE_WEBP_APK_OUT"); outputPath != "" {
		if err := os.WriteFile(outputPath, apk.Bytes(), 0o600); err != nil {
			t.Fatalf("write generated Glide decode APK %s: %v", outputPath, err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	class := "Lprueba/nativefixture/NativeBridge;"
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("fixture DEX has no NativeBridge.main")
	}
	if _, err := machine.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}}, []string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("real Glide byte-array decode failed: %v; notices=%v", err, machine.avisos)
	}
	sample := program.clases[class].metodos["decodeSample()Landroid/graphics/Bitmap;"]
	if sample == nil {
		t.Fatal("fixture DEX has no NativeBridge.decodeSample()Bitmap")
	}
	if _, err := machine.ejecutaCuerpo(class, sample, nil, nil); err != nil {
		t.Fatalf("real Glide decode from DEX byte-array stores failed: %v; notices=%v", err, machine.avisos)
	}
	encoded, err := base64.StdEncoding.DecodeString("UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAAAcQ/Y/+ByKi/wEA")
	if err != nil {
		t.Fatal(err)
	}
	input := &arregloDalvik{tipo: "[B", datos: make([]any, len(encoded))}
	for i, value := range encoded {
		input.datos[i] = int32(int8(value))
	}
	decode := program.clases[class].metodos["decode([BIILandroid/graphics/BitmapFactory$Options;F[B)Landroid/graphics/Bitmap;"]
	if decode == nil {
		t.Fatal("fixture DEX has no NativeBridge.decode([BIILandroid/graphics/BitmapFactory$Options;F[B)Bitmap")
	}
	decoded, err := machine.ejecutaCuerpo(class, decode,
		[]any{input, int32(0), int32(len(encoded)), nil, float32(1), nil},
		[]string{"[B", "I", "I", "Landroid/graphics/BitmapFactory$Options;", "F", "[B"})
	if err != nil {
		t.Fatalf("real Glide decode call failed: %v; notices=%v", err, machine.avisos)
	}
	bitmapObject, ok := decoded.(*objetoDalvik)
	if !ok || bitmapObject.nativeBitmap == nil {
		t.Fatalf("decoded result=%T %#v, want a Dalvik Bitmap backed by native pixel memory", decoded, decoded)
	}
	bitmap := bitmapObject.nativeBitmap
	if bitmap.Width != 2 || bitmap.Height != 2 || bitmap.Stride != 8 {
		t.Fatalf("decoded bitmap dimensions=%dx%d stride=%d, want 2x2 stride 8", bitmap.Width, bitmap.Height, bitmap.Stride)
	}
	pixels := bitmap.PixelBytes()
	wantPixels := bytes.Repeat([]byte{0xff, 0x00, 0x00, 0xff}, 4)
	if !bytes.Equal(pixels, wantPixels) {
		t.Fatalf("decoded bitmap pixels=%x, want four opaque red RGBA pixels %x", pixels, wantPixels)
	}
	t.Logf("decoded real Glide bitmap: %dx%d RGBA bytes=%x", bitmap.Width, bitmap.Height, pixels)
	if len(machine.consola) != 2 || machine.consola[0].Texto != "DECODE_OK" ||
		machine.consola[1].Texto != "DECODE_OK" {
		t.Fatalf("decoded bitmap output=%v, want [DECODE_OK DECODE_OK]", machine.consola)
	}
	modelo, err := modeloVistaDeAPK(apk.Bytes(), "")
	if err != nil {
		t.Fatalf("preview of the APK with the native ImageView failed: %v", err)
	}
	if modelo.Ejecucion == nil {
		t.Fatal("preview of the native ImageView did not execute the Activity")
	}
	if modelo.Ejecucion.Error != "" {
		t.Fatalf("Activity failed while loading and calling real Glide: %s", modelo.Ejecucion.Error)
	}
	if len(modelo.Ejecucion.Consola) != 1 || modelo.Ejecucion.Consola[0].Texto != "DECODE_OK" {
		t.Fatalf("Activity output=%v, want [DECODE_OK] from the real native decode", modelo.Ejecucion.Consola)
	}
	cargadaEnPreview := false
	for _, intento := range modelo.Ejecucion.IntentosNativos {
		if intento.Biblioteca == "libglide-webp.so" && intento.Estado == "cargada" {
			cargadaEnPreview = true
		}
	}
	if !cargadaEnPreview {
		t.Fatalf("preview did not load the real Glide DSO: %+v", modelo.Ejecucion.IntentosNativos)
	}
	var buscarImagen func(*nodoVista) *nodoVista
	buscarImagen = func(n *nodoVista) *nodoVista {
		if n == nil {
			return nil
		}
		if n.IDRef == "0x7f030000" {
			return n
		}
		for _, hijo := range n.Hijos {
			if encontrado := buscarImagen(hijo); encontrado != nil {
				return encontrado
			}
		}
		return nil
	}
	nodo := buscarImagen(modelo.Raiz)
	if nodo == nil || nodo.Tipo != "ImageView" || nodo.Imagen == nil {
		t.Fatalf("preview node for id/raiz=%+v, want the native bitmap on its ImageView", nodo)
	}
	if nodo.Imagen.Ancho != 2 || nodo.Imagen.Alto != 2 || !reflect.DeepEqual(nodo.Imagen.Pixeles,
		[]string{"#ff0000ff", "#ff0000ff", "#ff0000ff", "#ff0000ff"}) {
		t.Fatalf("preview image=%+v, want a 2x2 grid of opaque red pixels", nodo.Imagen)
	}
}

func TestAABWatchGlideRealDexCargaYDecodificaPorInvokeStatic(t *testing.T) {
	entrada := os.Getenv("APKC_AAB_RUNTIME_NATIVE")
	if entrada == "" {
		t.Skip("requiere el AAB Watch real vía APKC_AAB_RUNTIME_NATIVE")
	}
	apkPath := filepath.Join(t.TempDir(), "watch-sdk32.apk")
	if err := convertirAABConPerfil(entrada, apkPath, 32, nil); err != nil {
		t.Fatal(err)
	}
	apk, err := os.ReadFile(apkPath)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil {
		t.Fatal(err)
	}
	watchDEXes, _, _, err := dexDelApkConNombres(archive)
	if err != nil {
		t.Fatalf("parse Watch DEXes: %v", err)
	}
	const glideClass = "Lcom/bumptech/glide/integration/webp/WebpBitmapFactory;"
	foundGlide := false
	for _, dex := range watchDEXes {
		for _, class := range dex.classes {
			if class.name == glideClass {
				foundGlide = true
			}
		}
	}
	if !foundGlide {
		t.Fatal("the converted Watch AAB does not contain Glide's real DEX class")
	}
	// Compile a caller against a source stub, then remove the stub definition. Its invoke-static
	// reference resolves to Glide's real DEX class from the AAB at runtime.
	bridgeDEXBytes := dexDeFuentes(t,
		fuenteJava{nombre: "WebpBitmapFactory.java", contenido: `package com.bumptech.glide.integration.webp;
import android.graphics.Bitmap;
public class WebpBitmapFactory {
  public static native Bitmap nativeDecodeByteArray(byte[] data, int offset, int length,
      android.graphics.BitmapFactory.Options options, float scale, byte[] tempStorage);
}`},
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.watchjni;
import android.graphics.Bitmap;
import com.bumptech.glide.integration.webp.WebpBitmapFactory;
public class NativeBridge {
  public static Bitmap decode(byte[] data) {
    return WebpBitmapFactory.nativeDecodeByteArray(data, 0, data.length, null, 1.0f, null);
  }
}`},
	)
	bridgeDEX, err := readDex(bridgeDEXBytes)
	if err != nil {
		t.Fatalf("parse generated caller DEX: %v", err)
	}
	classes := bridgeDEX.classes[:0]
	for _, class := range bridgeDEX.classes {
		if class.name != glideClass {
			classes = append(classes, class)
		}
	}
	bridgeDEX.classes = classes
	dexes := append(append([]*dexFile(nil), watchDEXes...), bridgeDEX)
	program, err := cargaPrograma(dexes...)
	if err != nil {
		t.Fatalf("load Watch DEX and caller: %v", err)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	machine := nuevaMaquina(program, nil)
	encoded, err := base64.StdEncoding.DecodeString("UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAAAcQ/Y/+ByKi/wEA")
	if err != nil {
		t.Fatal(err)
	}
	input := &arregloDalvik{tipo: "[B", datos: make([]any, len(encoded))}
	for i, value := range encoded {
		input.datos[i] = int32(int8(value))
	}
	const callerClass = "Lprueba/watchjni/NativeBridge;"
	caller := program.clases[callerClass].metodos["decode([B)Landroid/graphics/Bitmap;"]
	if caller == nil {
		t.Fatal("generated bridge has no decode(byte[]) method")
	}
	decoded, err := machine.ejecutaCuerpo(callerClass, caller, []any{input}, []string{"[B"})
	if err != nil {
		t.Fatalf("real Watch DEX/DSO decode failed: %v; notices=%v", err, machine.avisos)
	}
	bitmapObject, ok := decoded.(*objetoDalvik)
	if !ok || bitmapObject.nativeBitmap == nil {
		glideState := program.clases[glideClass]
		registered := 0
		if program.nativeGuest != nil {
			registered = len(program.nativeGuest.RegisteredMethods())
		}
		t.Fatalf("real Glide returned %T %#v, want a native-backed Dalvik Bitmap; attempts=%+v console=%+v notices=%v clinit=%d registered=%d",
			decoded, decoded, machine.intentosNativos, machine.consola, machine.avisos,
			glideState.clinitEstado, registered)
	}
	bitmap := bitmapObject.nativeBitmap
	if bitmap.Width != 2 || bitmap.Height != 2 || bitmap.Stride != 8 {
		t.Fatalf("Watch DEX/DSO bitmap=%dx%d stride=%d, want 2x2 stride 8", bitmap.Width, bitmap.Height, bitmap.Stride)
	}
	wantPixels := bytes.Repeat([]byte{0xff, 0x00, 0x00, 0xff}, 4)
	if pixels := bitmap.PixelBytes(); !bytes.Equal(pixels, wantPixels) {
		t.Fatalf("Watch DEX/DSO pixels=%x, want %x", pixels, wantPixels)
	}
	if len(machine.intentosNativos) != 1 || machine.intentosNativos[0].Biblioteca != "libglide-webp.so" ||
		machine.intentosNativos[0].Estado != "cargada" {
		t.Fatalf("actual Glide <clinit> load attempts=%+v", machine.intentosNativos)
	}
	if got := len(program.nativeGuest.RegisteredMethods()); got != 10 {
		t.Fatalf("actual Watch JNI_OnLoad registered %d methods, want 10", got)
	}
}

func TestAABWatchGlideRealDexDecodificaEnActividad(t *testing.T) {
	entrada := os.Getenv("APKC_AAB_RUNTIME_NATIVE")
	if entrada == "" {
		t.Skip("requiere el AAB Watch real vía APKC_AAB_RUNTIME_NATIVE")
	}
	convertida := filepath.Join(t.TempDir(), "watch-sdk32.apk")
	if err := convertirAABConPerfil(entrada, convertida, 32, nil); err != nil {
		t.Fatal(err)
	}
	watchBytes, err := os.ReadFile(convertida)
	if err != nil {
		t.Fatal(err)
	}
	watchAPK, err := zip.NewReader(bytes.NewReader(watchBytes), int64(len(watchBytes)))
	if err != nil {
		t.Fatal(err)
	}
	_, _, watchDEXNames, err := dexDelApkConNombres(watchAPK)
	if err != nil {
		t.Fatalf("parse Watch DEXes: %v", err)
	}
	if _, err := entradaDeZip(watchAPK, "lib/arm64-v8a/libglide-webp.so"); err != nil {
		t.Fatalf("read real Watch Glide DSO: %v", err)
	}
	// Build a small Activity caller against a compile-time declaration, then omit that declaration
	// from its DEX. The calls resolve to WebpBitmapFactory and nativeDecodeByteArray in the actual
	// Watch DEXes copied below.
	factoryStub := `package com.bumptech.glide.integration.webp;
import android.graphics.Bitmap;
public class WebpBitmapFactory {
  public static native Bitmap nativeDecodeByteArray(byte[] data, int offset, int length,
      android.graphics.BitmapFactory.Options options, float scale, byte[] tempStorage);
}`
	bridgeActivity := `package prueba.watchjni;
import android.app.Activity;
import android.graphics.Bitmap;
import android.os.Bundle;
import android.widget.ImageView;
import com.bumptech.glide.integration.webp.WebpBitmapFactory;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) {
    byte[] encoded = new byte[36];
    encoded[0] = 82; encoded[1] = 73; encoded[2] = 70; encoded[3] = 70;
    encoded[4] = 28; encoded[5] = 0; encoded[6] = 0; encoded[7] = 0;
    encoded[8] = 87; encoded[9] = 69; encoded[10] = 66; encoded[11] = 80;
    encoded[12] = 86; encoded[13] = 80; encoded[14] = 56; encoded[15] = 76;
    encoded[16] = 15; encoded[17] = 0; encoded[18] = 0; encoded[19] = 0;
    encoded[20] = 47; encoded[21] = 1; encoded[22] = 64; encoded[23] = 0;
    encoded[24] = 0; encoded[25] = 7; encoded[26] = 16; encoded[27] = (byte)-3;
    encoded[28] = (byte)-113; encoded[29] = (byte)-2; encoded[30] = 7; encoded[31] = 34;
    encoded[32] = (byte)-94; encoded[33] = (byte)-1; encoded[34] = 1; encoded[35] = 0;
    Bitmap bitmap = WebpBitmapFactory.nativeDecodeByteArray(encoded, 0, encoded.length,
        null, 1.0f, null);
    setContentView(0x7f040000);
    ImageView image = (ImageView)findViewById(0x7f030000);
    image.setImageBitmap(bitmap);
    System.out.println("WATCH_REAL_DEX_JNI_OK");
  }
}`
	fuentes := []fuenteJava{
		{nombre: "WebpBitmapFactory.java", contenido: factoryStub},
		{nombre: "NativeActivity.java", contenido: bridgeActivity},
	}
	emitidas, err := compilarProyectoJava(fuentes, jarDelSDK(t))
	if err != nil {
		t.Fatalf("compile Watch DEX caller: %v", err)
	}
	clases := make([]classFull, 0, len(emitidas))
	for _, emitida := range emitidas {
		if emitida.interno == "com/bumptech/glide/integration/webp/WebpBitmapFactory" {
			continue
		}
		clase, err := readClassFull(emitida.datos)
		if err != nil {
			t.Fatalf("read compiled class %s: %v", emitida.interno, err)
		}
		clases = append(clases, clase)
	}
	callerDEX, err := dexDeClases(clases)
	if err != nil {
		t.Fatalf("emit Activity caller DEX: %v", err)
	}
	manifest, err := escribeAXML(manifiestoConActividad("prueba.watchjni.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	resources, err := escribeTablaRecursos(tablaVisual())
	if err != nil {
		t.Fatalf("emit synthetic ImageView resources: %v", err)
	}
	layout, err := escribeAXML(documentoAXML{
		ns: []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 1}}, utf8: true,
		raiz: &elementoEscribir{nombre: "ImageView", linea: 1, attrs: []atributoEscribir{
			{ns: "android", nombre: "id", id: idAttrId, tipo: tipoReferencia, datos: 0x7f030000},
			{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
			{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
		}},
	})
	if err != nil {
		t.Fatalf("emit ImageView layout: %v", err)
	}
	var fixture bytes.Buffer
	writer := zip.NewWriter(&fixture)
	add := func(name string, data []byte) {
		t.Helper()
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create fixture APK entry %s: %v", name, err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatalf("write fixture APK entry %s: %v", name, err)
		}
	}
	add("AndroidManifest.xml", manifest)
	add("resources.arsc", resources)
	add("res/layout/main.xml", layout)
	add("classes.dex", callerDEX)
	for i, name := range watchDEXNames {
		data, err := entradaDeZip(watchAPK, name)
		if err != nil {
			t.Fatalf("read Watch DEX %s: %v", name, err)
		}
		add(fmt.Sprintf("classes%d.dex", i+2), data)
	}
	glide, err := entradaDeZip(watchAPK, "lib/arm64-v8a/libglide-webp.so")
	if err != nil {
		t.Fatal(err)
	}
	add("lib/arm64-v8a/libglide-webp.so", glide)
	if err := writer.Close(); err != nil {
		t.Fatalf("close fixture APK: %v", err)
	}
	if output := os.Getenv("APKC_AAB_RUNTIME_NATIVE_APK_OUT"); output != "" {
		if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, fixture.Bytes(), 0o600); err != nil {
			t.Fatalf("write Go/WASM fixture APK %s: %v", output, err)
		}
	}
	model, err := modeloVistaDeAPK(fixture.Bytes(), "")
	if err != nil {
		t.Fatalf("preview Activity using the real Watch DEX/DSO: %v", err)
	}
	if model.Ejecucion == nil || model.Ejecucion.Actividad != "prueba.watchjni.NativeActivity" ||
		model.Ejecucion.Error != "" {
		t.Fatalf("Watch DEX JNI Activity execution=%+v", model.Ejecucion)
	}
	if len(model.Ejecucion.Consola) != 1 || model.Ejecucion.Consola[0].Texto != "WATCH_REAL_DEX_JNI_OK" {
		t.Fatalf("Watch DEX JNI Activity output=%+v", model.Ejecucion.Consola)
	}
	loaded := false
	for _, attempt := range model.Ejecucion.IntentosNativos {
		if attempt.Biblioteca == "libglide-webp.so" && attempt.Estado == "cargada" {
			loaded = true
		}
	}
	if !loaded {
		t.Fatalf("Activity did not load the actual Glide DSO: %+v", model.Ejecucion.IntentosNativos)
	}
	var imageNode func(*nodoVista) *nodoVista
	imageNode = func(node *nodoVista) *nodoVista {
		if node == nil {
			return nil
		}
		if node.IDRef == "0x7f030000" {
			return node
		}
		for _, child := range node.Hijos {
			if found := imageNode(child); found != nil {
				return found
			}
		}
		return nil
	}
	node := imageNode(model.Raiz)
	if node == nil || node.Imagen == nil || node.Imagen.Ancho != 2 || node.Imagen.Alto != 2 ||
		!reflect.DeepEqual(node.Imagen.Pixeles, []string{"#ff0000ff", "#ff0000ff", "#ff0000ff", "#ff0000ff"}) {
		t.Fatalf("Activity ImageView=%+v; want real Glide's 2x2 red WebP", node)
	}
}

func TestGuestDependencyLoadRejectsMissingLibraryAndSymbol(t *testing.T) {
	const (
		consumerName = "libnative_consumer_fixture.so"
		providerName = "libnative_provider_fixture.so"
		imported     = "native_provider_answer"
	)
	consumer := elfNativeDependencyFixture(providerName, "Java_prueba_Native_answer", imported)
	for _, test := range []struct {
		name     string
		provider []byte
		contains string
	}{
		{name: "missing DT_NEEDED", contains: "needs missing APK library " + providerName},
		{name: "unresolved import", provider: elfNativeSymbolFixture("different_export"), contains: `unresolved ELF import "` + imported + `"`},
		{name: "DT_NEEDED cycle", provider: elfNativeDependencyFixture(consumerName, "native_provider_answer", "native_consumer_answer"), contains: "DT_NEEDED dependency cycle"},
	} {
		t.Run(test.name, func(t *testing.T) {
			runtime, err := nativearm64.NewGuest(34)
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = runtime.LoadLibraryWithResolver(consumerName, consumer, func(name string) ([]byte, error) {
				if name == consumerName && test.name == "DT_NEEDED cycle" {
					return consumer, nil
				}
				if name != providerName {
					t.Fatalf("requested dependency=%q, want %q", name, providerName)
				}
				if test.provider == nil {
					return nil, os.ErrNotExist
				}
				return test.provider, nil
			})
			if err == nil || !strings.Contains(err.Error(), test.contains) {
				t.Fatalf("LoadLibraryWithResolver error=%v, want substring %q", err, test.contains)
			}
		})
	}
}

func TestAPKNativeLibraryResolverRejectsDuplicateBasenames(t *testing.T) {
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, data := range [][]byte{{1}, {2}} {
		entry, err := writer.Create("lib/arm64-v8a/libduplicate.so")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cargadorNativoARM64DeAPK(archive)("libduplicate.so"); err == nil || !strings.Contains(err.Error(), "aparece 2 veces") {
		t.Fatalf("duplicate APK library resolver error=%v, want ambiguity", err)
	}
}

func TestGuestTreatsAndroidNDKLibstdcAsSystemDependency(t *testing.T) {
	const library = "libndk_consumer.so"
	data := elfNativeDependencyFixture("libstdc++.so", "Java_fixture_Ndk_answer", "malloc")
	guest, err := nativearm64.NewGuest(34)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = guest.LoadLibraryWithResolver(library, data, func(name string) ([]byte, error) {
		if name != "libstdc++.so" {
			t.Fatalf("requested dependency=%q, want libstdc++.so", name)
		}
		return nil, os.ErrNotExist
	})
	if err != nil {
		t.Fatalf("the Android NDK system libstdc++ import should be linkable through Go stubs: %v", err)
	}
}

func TestGuestBindsKnownDeferredImportToFailClosedTrap(t *testing.T) {
	// Native N10 implements pthread_create. Keep the linker/trap contract
	// on an import that is still explicitly deferred, without invoking the host.
	const library = "libndk_consumer.so"
	data := elfNativeDependencyFixture("libstdc++.so", "Java_fixture_Ndk_answer", "__google_potentially_blocking_region_begin")
	guest, err := nativearm64.NewGuest(34)
	if err != nil {
		t.Fatal(err)
	}
	image, _, err := guest.LoadLibraryWithResolver(library, data, func(name string) ([]byte, error) {
		if name != "libstdc++.so" {
			t.Fatalf("requested dependency=%q, want libstdc++.so", name)
		}
		return nil, os.ErrNotExist
	})
	if err != nil {
		t.Fatalf("known deferred Bionic imports should link: %v", err)
	}
	entry := image.ExportedSymbols["Java_fixture_Ndk_answer"]
	if entry == 0 {
		t.Fatal("fixture export is missing")
	}
	if _, err := guest.Call(entry, nil, nil); err == nil || !strings.Contains(err.Error(), `unimplemented guest import "__google_potentially_blocking_region_begin"`) {
		t.Fatalf("deferred import execution error=%v, want an explicit __google_potentially_blocking_region_begin trap", err)
	}
}

func TestDexLoadLibraryYDespachaNativoDeInstanciaConJobject(t *testing.T) {
	const symbol = "Java_prueba_nativefixture_NativeBridge_same"
	// Calls GetObjectClass, NewLocalRef, IsSameObject(this, alias), DeleteLocalRef(alias), then
	// IsSameObject(this, other). The caller return address survives each indirect JNI call.
	native := elfNativeSymbolFixtureCode(symbol, []byte{
		0xf3, 0x53, 0xbf, 0xa9, // stp x19, x20, [sp, #-16]!
		0xf5, 0x5b, 0xbf, 0xa9, // stp x21, x22, [sp, #-16]!
		0xf3, 0x03, 0x00, 0xaa, // mov x19, x0 (JNIEnv)
		0xf4, 0x03, 0x01, 0xaa, // mov x20, x1 (this)
		0xf5, 0x03, 0x02, 0xaa, // mov x21, x2 (other)
		0xf6, 0x03, 0x1e, 0xaa, // mov x22, x30 (caller return address)
		0xe0, 0x03, 0x13, 0xaa, // mov x0, x19
		0xe1, 0x03, 0x14, 0xaa, // mov x1, x20
		0x08, 0x00, 0x40, 0xf9, // ldr x8, [x0]
		0x08, 0x7d, 0x40, 0xf9, // ldr x8, [x8, #248] (JNIEnv.GetObjectClass)
		0x00, 0x01, 0x3f, 0xd6, // blr x8
		0xfe, 0x03, 0x16, 0xaa, // mov x30, x22
		0xe0, 0x03, 0x13, 0xaa, // mov x0, x19
		0xe1, 0x03, 0x14, 0xaa, // mov x1, x20
		0x08, 0x00, 0x40, 0xf9, // ldr x8, [x0]
		0x08, 0x65, 0x40, 0xf9, // ldr x8, [x8, #200] (JNIEnv.NewLocalRef)
		0x00, 0x01, 0x3f, 0xd6, // blr x8
		0xfe, 0x03, 0x16, 0xaa, // mov x30, x22
		0xec, 0x03, 0x00, 0xaa, // mov x12, x0 (local alias)
		0xe0, 0x03, 0x13, 0xaa, // mov x0, x19
		0xe1, 0x03, 0x14, 0xaa, // mov x1, x20
		0xe2, 0x03, 0x0c, 0xaa, // mov x2, x12
		0x08, 0x00, 0x40, 0xf9, // ldr x8, [x0]
		0x08, 0x61, 0x40, 0xf9, // ldr x8, [x8, #192] (JNIEnv.IsSameObject)
		0x00, 0x01, 0x3f, 0xd6, // blr x8
		0xfe, 0x03, 0x16, 0xaa, // mov x30, x22
		0xe0, 0x03, 0x13, 0xaa, // mov x0, x19
		0xe1, 0x03, 0x0c, 0xaa, // mov x1, x12
		0x08, 0x00, 0x40, 0xf9, // ldr x8, [x0]
		0x08, 0x5d, 0x40, 0xf9, // ldr x8, [x8, #184] (JNIEnv.DeleteLocalRef)
		0x00, 0x01, 0x3f, 0xd6, // blr x8
		0xfe, 0x03, 0x16, 0xaa, // mov x30, x22
		0xe0, 0x03, 0x13, 0xaa, // mov x0, x19
		0xe1, 0x03, 0x14, 0xaa, // mov x1, x20
		0xe2, 0x03, 0x15, 0xaa, // mov x2, x21
		0x08, 0x00, 0x40, 0xf9, // ldr x8, [x0]
		0x08, 0x61, 0x40, 0xf9, // ldr x8, [x8, #192] (JNIEnv.IsSameObject)
		0x00, 0x01, 0x3f, 0xd6, // blr x8
		0xfe, 0x03, 0x16, 0xaa, // mov x30, x22
		0xf5, 0x5b, 0xc1, 0xa8, // ldp x21, x22, [sp], #16
		0xf3, 0x53, 0xc1, 0xa8, // ldp x19, x20, [sp], #16
		0xc0, 0x03, 0x5f, 0xd6, // ret
	})
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "NativeBridge.java", contenido: `package prueba.nativefixture;
public class NativeBridge {
  public native int same(NativeBridge other);
  public native Object echo();
  public static void main(String[] args) {
    System.loadLibrary("native_instance_fixture");
    System.loadLibrary("native_echo_fixture");
    NativeBridge first = new NativeBridge();
    NativeBridge second = new NativeBridge();
    System.out.println(first.same(first));
    System.out.println(first.same(second));
    System.out.println(first.echo() == first);
  }
}`},
		fuenteJava{nombre: "NativeActivity.java", contenido: `package prueba.nativefixture;
import android.app.Activity;
import android.os.Bundle;
public class NativeActivity extends Activity {
  public void onCreate(Bundle state) {
    NativeBridge.main(new String[0]);
  }
}`},
	)
	manifest, err := escribeAXML(manifiestoConActividad("prueba.nativefixture.NativeActivity"))
	if err != nil {
		t.Fatal(err)
	}
	var apk bytes.Buffer
	writer := zip.NewWriter(&apk)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{name: "AndroidManifest.xml", data: manifest},
		{name: "classes.dex", data: dexBytes},
		{name: "lib/arm64-v8a/libnative_instance_fixture.so", data: native},
		{name: "lib/arm64-v8a/libnative_echo_fixture.so", data: elfNativeSymbolFixtureCode(
			"Java_prueba_nativefixture_NativeBridge_echo", []byte{0xe0, 0x03, 0x01, 0xaa, 0xc0, 0x03, 0x5f, 0xd6})},
	} {
		entry, err := writer.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("APKC_NATIVE_INSTANCE_APK_FIXTURE_OUT"); path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, apk.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := zip.NewReader(bytes.NewReader(apk.Bytes()), int64(apk.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	class := "Lprueba/nativefixture/NativeBridge;"
	method := program.clases[class].metodos["same(Lprueba/nativefixture/NativeBridge;)I"]
	if method == nil || method.acceso&0x0100 == 0 || method.acceso&0x0008 != 0 || method.item != nil {
		t.Fatalf("compiler did not emit an instance ACC_NATIVE method without code: %+v", method)
	}
	program.nativeLibrary = cargadorNativoARM64DeAPK(archive)
	m := nuevaMaquina(program, nil)
	main := program.clases[class].metodos["main([Ljava/lang/String;)V"]
	if main == nil {
		t.Fatal("compiled DEX has no NativeBridge.main")
	}
	if _, err := m.ejecutaCuerpo(class, main,
		[]any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}},
		[]string{"[Ljava/lang/String;"}); err != nil {
		t.Fatalf("DEX + APK instance JNI dispatch failed: %v; notices=%v", err, m.avisos)
	}
	if len(m.consola) != 3 || m.consola[0].Texto != "1" || m.consola[1].Texto != "0" || m.consola[2].Texto != "1" {
		t.Fatalf("instance object JNI output=%v, want [1 0 1]", m.consola)
	}
	if len(m.prog.nativeGuest.RegisteredMethods()) != 0 {
		t.Fatalf("fixture unexpectedly registered JNI methods: %+v", m.prog.nativeGuest.RegisteredMethods())
	}
}

func BenchmarkPreviewARM64ACCNativelyConic(b *testing.B) {
	path := os.Getenv("APKC_NATIVE_ELF_FIXTURE")
	if path == "" {
		b.Skip("set APKC_NATIVE_ELF_FIXTURE to the real AndroidX ARM64 .so")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	program := &programaDalvik{}
	program.nativeGuest, err = nativearm64.NewGuest(34)
	if err != nil {
		b.Fatal(err)
	}
	if _, _, err := program.nativeGuest.LoadLibrary("libandroidx.graphics.path.so", data); err != nil {
		b.Fatal(err)
	}
	m := nuevaMaquina(program, nil)
	method := &metodoDalvik{nombre: "internalConicToQuadratics", proto: "([FI[FFF)I", retorno: "I", acceso: 0x0108}
	args := []any{
		&arregloDalvik{tipo: "[F", datos: []any{float32(0), float32(0), float32(1), float32(2), float32(3), float32(0)}},
		int32(3),
		&arregloDalvik{tipo: "[F", datos: make([]any, 64)},
		float32(0.25), float32(0.5),
	}
	for _, arg := range args {
		if array, ok := arg.(*arregloDalvik); ok {
			for i := range array.datos {
				if array.datos[i] == nil {
					array.datos[i] = float32(0)
				}
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := m.ejecutaCuerpo("Landroidx/graphics/path/ConicConverter;", method, args, nil); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(program.nativeGuest.InstructionCount()), "guest-insns/call")
}
