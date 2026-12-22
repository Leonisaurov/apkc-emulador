package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func TestPantallaVariantesEjecucionAAPT2(t *testing.T) {
	ruta := os.Getenv("APKC_PANTALLA_EJECUCION_APK")
	if ruta == "" {
		t.Skip("fixture AAPT2/D8 no proporcionado")
	}
	datos, e := os.ReadFile(ruta)
	if e != nil {
		t.Fatal(e)
	}
	for _, caso := range []struct {
		medida, marca         string
		w, h, sw, ori, indice int
	}{
		{"400x700", "PORT", 400, 700, 400, 1, 2},
		{"700x400", "LAND", 700, 400, 400, 2, 3},
		{"600x960", "SW", 600, 960, 600, 1, 4},
		{"960x600", "SW_LAND", 960, 600, 600, 2, 5},
	} {
		t.Run(caso.medida, func(t *testing.T) {
			o := opcionesPreview{pantallaDp: caso.medida, variantesPantalla: true}
			comprueba := func(m *modeloVista, n int) {
				t.Helper()
				if m == nil || m.Raiz == nil || m.Pantalla.Ancho != caso.w || m.Pantalla.Alto != caso.h || m.Configuracion == nil || m.Configuracion.NivelAPI != nil {
					t.Fatalf("pantalla incorrecta: %+v", m)
				}
				nodos := map[string]*nodoVista{}
				var recorre func(*nodoVista)
				recorre = func(n *nodoVista) {
					if n == nil {
						return
					}
					nodos[n.ID] = n
					for _, h := range n.Hijos {
						recorre(h)
					}
				}
				recorre(m.Raiz)
				texto := fmt.Sprintf("%s/%s:%dx%d:%d:%d:160:%dx%d:%dx%d:35:%d", caso.marca, caso.marca, caso.w, caso.h, caso.sw, caso.ori, caso.w, caso.h, caso.w, caso.h, n)
				met := nodos["id/metrics"]
				if met == nil || met.TextoDinamico != texto {
					t.Fatalf("métricas/valores: got %+v, want %s; execution=%+v", met, texto, m.Ejecucion)
				}
				for id, espera := range map[string]string{"id/main_probe": caso.marca, "id/inc_probe": "INCLUDE_" + caso.marca} {
					if no := nodos[id]; no == nil || no.Texto != espera {
						t.Fatalf("layout/include %s: %+v != %s", id, no, espera)
					}
				}
				estilo := nodos["id/style_probe"]
				color := fmt.Sprintf("#%02x2233", caso.indice)
				if estilo == nil || !strings.EqualFold(estilo.Color, color) || !strings.EqualFold(estilo.Fondo, color) || estilo.Rect.Alto != caso.indice*10 {
					t.Fatalf("style/dimen/drawable: %+v, color %s alto %d", estilo, color, caso.indice*10)
				}
			}
			m, e := modeloVistaDeAPKConOpciones(datos, o)
			if e != nil {
				t.Fatal(e)
			}
			comprueba(m, 0)
			s, e := nuevaSesionPreviewConOpciones(datos, o)
			if e != nil {
				t.Fatal(e)
			}
			if s.m.prog.proyeccionPantalla == nil || s.m.tabla != s.m.prog.proyeccionPantalla.tabla {
				t.Fatal("máquina no conserva tabla elegida")
			}
			id, ok := s.m.tabla.idDeNombre("layout", "main")
			if !ok {
				t.Fatal("identity lost")
			}
			cfg, e := leerVariantePantalla(s.m.prog.proyeccionPantalla.configPorID[id])
			if e != nil {
				t.Fatal(e)
			}
			if caso.sw >= 600 && cfg.menor != 600 {
				t.Fatalf("original config lost: %+v", cfg)
			}
			if caso.sw < 600 && cfg.orientacion != uint8(caso.ori) {
				t.Fatalf("original orientation lost: %+v", cfg)
			}
			// A future path that accidentally reparses the raw table must
			// not produce a plausibly valid frame using a different selection.
			tabla := s.m.tabla
			falsa := *tabla
			s.m.tabla = &falsa
			if _, e := s.modeloConResultado(); e == nil || !strings.Contains(e.Error(), "incoherente") {
				t.Fatalf("tabla divergente: %v", e)
			}
			s.m.tabla = tabla
			pide := func(args []string, n int) {
				l, c := entrega(t, s, "vista", args)
				if c != 0 {
					t.Fatalf("orden %v: %d %s", args, c, l)
				}
				var m modeloVista
				if e := json.Unmarshal([]byte(l), &m); e != nil {
					t.Fatal(e)
				}
				comprueba(&m, n)
			}
			pide(nil, 0)
			pide([]string{"--pulsar", "id/pulsar"}, 1)
			pide([]string{"--recrear"}, 0)
			if s.m.tabla != s.m.prog.proyeccionPantalla.tabla {
				t.Fatal("recreación no conserva tabla elegida")
			}
			if _, c := entrega(t, s, "sin-cambio", []string{"--variantes-pantalla"}); c == 0 {
				t.Fatal("cambio vivo no rechazado")
			}
		})
	}
	// Existing experimental profile without explicit opt-in still rejects this APK.
	if _, e := modeloVistaDeAPKConOpciones(datos, opcionesPreview{pantallaDp: "960x600"}); e == nil {
		t.Fatal("guard removed")
	}
	if _, e := modeloVistaDeAPKConOpciones(datos, opcionesPreview{pantallaDp: "960x600", variantesPantalla: true, locale: "es"}); e == nil {
		t.Fatal("locale must not be silently combined")
	}
	zr, e := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if e != nil {
		t.Fatal(e)
	}
	archivos := map[string][]byte{}
	for _, f := range zr.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		archivos[f.Name] = b
	}
	archivos["res/layout/ajeno.xml"] = []byte("no se usa")
	if _, e := modeloVistaDeAPKConOpciones(zipDeEntradas(t, archivos), opcionesPreview{pantallaDp: "960x600", variantesPantalla: true}); e == nil || !strings.Contains(e.Error(), "sin entrada ARSC") {
		t.Fatalf("raw path bypass: %v", e)
	}

}
