package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func apkRecargaDePrueba(t *testing.T, entradas ...[2]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entradas {
		f, err := w.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRecargaLocalDejaSoloRecursos(t *testing.T) {
	normales := [][2]string{{"AndroidManifest.xml", "p"}, {"classes.dex", "first"},
		{"classes2.dex", "second"}, {"assets/script", "asset"}, {"lib/arm64-v8a/libfoo.so", "native"},
		{"resources.arsc", "a"}, {"res/layout/main.xml", "xml"}, {"META-INF/CERT.SF", "key"}}
	a := apkRecargaDePrueba(t, normales...)
	otro := append([][2]string(nil), normales...)
	otro[5][1], otro[6][1], otro[7][1] = "b", "new xml", "new key"
	if err := validaRecargaLocal(a, apkRecargaDePrueba(t, otro...)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		reemplazo := append([][2]string(nil), normales...)
		reemplazo[i][1] += " difference"
		if err := validaRecargaLocal(a, apkRecargaDePrueba(t, reemplazo...)); err == nil {
			t.Fatalf("accepted changed %s", reemplazo[i][0])
		}
	}
	for _, archivo := range [][2]string{{"classes.dex", "first"}, {"res/../classes.dex", "first"},
		{"res//layout/dup.xml", "x"}, {"classes3.dex", "new"}, {"res/layout/main.xml", "duplicate"}} {
		entradas := append(append([][2]string(nil), normales...), archivo)
		if err := validaRecargaLocal(a, apkRecargaDePrueba(t, entradas...)); err == nil {
			t.Fatalf("accepted ambiguous/protected extra entry %q", archivo[0])
		}
	}
	if err := validaRecargaLocal(a, apkRecargaDePrueba(t, normales[1:]...)); err == nil {
		t.Fatal("accepted no manifest")
	}
	if err := validaRecargaLocal(a, nil); err == nil {
		t.Fatal("accepted empty APK")
	}
}
