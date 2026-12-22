package main

import (
	"encoding/json"
	"os"
	"testing"
)

// APK compiled by AAPT2 from laboratorio/pruebas-layoutparams: widths,
// heights, gravity flags, float weights and @dimen from resources.arsc.
func TestEstiloLayoutParamsAPK(t *testing.T) {
	ruta := os.Getenv("APKC_LAYOUTPARAMS_APK")
	if ruta == "" {
		t.Skip("requiere APK AAPT2 del fixture layoutparams")
	}
	bytes, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	m, err := modeloVistaDeAPKCon(bytes, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Raiz == nil || len(m.Raiz.Hijos) != 5 {
		t.Fatal("filas perdidas")
	}
	want := [][]rectVista{
		{{X: 10, Y: 30, Ancho: 40, Alto: 30}, {X: 50, Y: 10, Ancho: 80, Alto: 40}, {X: 130, Y: 0, Ancho: 160, Alto: 20}},
		{{X: 230, Y: 140, Ancho: 70, Alto: 20}, {X: 100, Y: 95, Ancho: 100, Alto: 30}},
		{{X: 4, Y: 160, Ancho: 292, Alto: 40}, {X: 0, Y: 200, Ancho: 32, Alto: 24}},
		{{X: 10, Y: 270, Ancho: 40, Alto: 30}, {X: 50, Y: 250, Ancho: 50, Alto: 40}, {X: 100, Y: 250, Ancho: 190, Alto: 40}},
		{{X: 300, Y: 330, Ancho: 0, Alto: 20}, {X: 230, Y: 350, Ancho: 70, Alto: 0}},
	}
	textos := [][]string{{"A", "B", "C"}, {"D", "E"}, {"F", "W"}, {"G", "H", "I"}, {"J", "K"}}
	anchos := [][]string{{"40dp", "0dp", "0dp"}, {"70dp", "100dp"}, {"match_parent", "wrap_content"}, {"40dp", "50dp", "0dp"}, {"0dp", "70dp"}}
	altos := [][]string{{"30dp", "40dp", "20dp"}, {"20dp", "30dp"}, {"40dp", "wrap_content"}, {"30dp", "40dp", "40dp"}, {"20dp", "0dp"}}
	pesos := [][]float64{{0, 1, 2}, {0, 0}, {0, 0}, {0, 0, 2}, {0, 0}}
	for i, row := range m.Raiz.Hijos {
		if len(row.Hijos) != len(want[i]) {
			t.Fatalf("fila %d hijos perdidos", i)
		}
		for j, n := range row.Hijos {
			if n.Rect != want[i][j] || n.Texto != textos[i][j] || n.Ancho != anchos[i][j] || n.Alto != altos[i][j] || n.Peso != pesos[i][j] {
				t.Fatalf("fila %d hijo %d rect=%+v, texto=%q, ancho=%q alto=%q peso=%v; want %+v %s %s/%s %v", i, j, n.Rect, n.Texto, n.Ancho, n.Alto, n.Peso, want[i][j], textos[i][j], anchos[i][j], altos[i][j], pesos[i][j])
			}
		}
	}
	tema, err := modeloVistaDeAPKCon(bytes, "theme_limits", false)
	if err != nil {
		t.Fatal(err)
	}
	if tema.Raiz == nil || len(tema.Raiz.Hijos) != 1 {
		t.Fatal("tema fixture sin hijo")
	}
	d := tema.Raiz.Hijos[0]
	if d.Texto != "Theme" || d.Ancho != "" || d.Alto != "30dp" || d.Peso != 0 {
		t.Fatalf("no se debe inventar LayoutParams de un theme: %+v", d)
	}
	if out := os.Getenv("APKC_LAYOUTPARAMS_TEMA_MODELO"); out != "" {
		b, err := json.Marshal(tema)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(out, b, 0600); err != nil {
			t.Fatal(err)
		}
	}

	if out := os.Getenv("APKC_LAYOUTPARAMS_MODELO"); out != "" {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(out, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
