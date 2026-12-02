package main

import (
	"archive/zip"
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ajinasokan/apkc/nativearm64"
)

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

func TestPuenteJNICubreNulosYRechazaRetornosAntesDeEjecutar(t *testing.T) {
	var typedNil *arregloDalvik
	if !esNuloFloatArrayJNI(nil) || !esNuloFloatArrayJNI(typedNil) {
		t.Fatal("JNI float[] must map both untyped and typed nil to the null handle")
	}
	if esNuloFloatArrayJNI(&arregloDalvik{tipo: "[F"}) {
		t.Fatal("non-null JNI float[] was classified as null")
	}
	for _, retorno := range []string{"V", "Z", "B", "C", "S", "I", "J", "F"} {
		if err := validaRetornoJNI(retorno); err != nil {
			t.Errorf("supported return %s: %v", retorno, err)
		}
	}
	for _, retorno := range []string{"D", "Ljava/lang/Object;", "[F"} {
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
		if name != "libandroidx.graphics.path.so" {
			t.Fatalf("unexpected System.loadLibrary target %q", name)
		}
		return data, nil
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
