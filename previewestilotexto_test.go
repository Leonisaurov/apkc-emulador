package main

import (
	"encoding/json"
	"os"
	"testing"
)

// AAPT2 fixture: style parent, resource refs, explicit override, hint alpha,
// unresolved theme attrs and ignored tools namespace.
func TestEstiloTextoAPK(t *testing.T) {
	ruta := os.Getenv("APKC_ESTILOTEXTO_APK")
	if ruta == "" {
		t.Skip("requiere APK AAPT2 del fixture estilo-texto")
	}
	bytes, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	m, err := modeloVistaDeAPKCon(bytes, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Raiz == nil || len(m.Raiz.Hijos) != 6 {
		t.Fatal("seis vistas requeridas")
	}
	want := [][4]string{
		{"24sp", "#123456", "#ffffff", ""},
		{"18dp", "#123456", "#ffffff", ""},
		{"20sp", "#aabbcc", "", ""},
		{"18dp", "#123456", "#ffffff", "#80112233"},
		{"", "", "", ""},
		{"24sp", "#123456", "#ffffff", ""},
	}
	for i, n := range m.Raiz.Hijos {
		got := [4]string{n.TamTexto, n.Color, n.Fondo, n.ColorPista}
		if got != want[i] {
			t.Fatalf("vista %d: got %q want %q", i, got, want[i])
		}
	}
	if !m.Raiz.Hijos[3].FondoCampoPropio || m.Raiz.Hijos[3].Pista != "Hint" {
		t.Fatal("pista y fondo editable perdidos")
	}
	if out := os.Getenv("APKC_ESTILOTEXTO_MODELO"); out != "" {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(out, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
