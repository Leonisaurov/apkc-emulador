package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func TestVariantesPantallaPrioridadYRechazo(t *testing.T) {
	p := perfilVariantesPantalla{menor: 600, ancho: 960, alto: 600, sdk: 34, orientacion: 2}
	// Build binary resources through APKC's writer, including a missing entry;
	// w450+h500 outranks w900 because Android uses the sum, not width first.
	configs := []string{"", "port", "land", "w900dp", "w450dp-h500dp", "sw600dp", "sw720dp", "sw600dp-v35"}
	tb := tablaEscribir{idPaquete: 0x7f, nombrePaquete: "com.hola.pantalla", globalUTF8: true, global: configs,
		nombresTipo: []string{"string"}, claves: []string{"principal", "solo_base"}, tipos: []tipoEscribir{{id: 1, specFlags: []uint32{0, 0}}}}
	for i, c := range configs {
		e := []entradaEscribir{{clave: 0, valor: valorEscribir{tipo: tipoCadena, datos: uint32(i)}}, {clave: 1, valor: valorEscribir{tipo: tipoCadena, datos: 0}, falta: i > 0}}
		tb.tipos[0].bloques = append(tb.tipos[0].bloques, bloqueEscribir{config: c, entradas: e})
	}
	b, e := escribeTablaRecursos(tb)
	if e != nil {
		t.Fatal(e)
	}
	tabla, e := leeTabla(b)
	if e != nil {
		t.Fatal(e)
	}
	_, v, e := entradaDeIdPorPantalla(tabla, 0x7f010000, p)
	if e != nil || v.valor.datos != 5 {
		t.Fatalf("sw precedence: %v %+v", e, v)
	}
	_, v, e = entradaDeIdPorPantalla(tabla, 0x7f010001, p)
	if e != nil || v.valor.datos != 0 {
		t.Fatalf("sparse base: %v %+v", e, v)
	}
	p.sdk = 35
	_, v, e = entradaDeIdPorPantalla(tabla, 0x7f010000, p)
	if e != nil || v.valor.datos != 7 {
		t.Fatalf("SDK precedence: %v %+v", e, v)
	}
	p.sdk = 34
	p.menor = 360
	_, v, e = entradaDeIdPorPantalla(tabla, 0x7f010000, p)
	if e != nil || v.valor.datos != 4 {
		t.Fatalf("sum precedence: %v %+v", e, v)
	}
	p.ancho, p.alto, p.orientacion = 360, 640, 1
	_, v, e = entradaDeIdPorPantalla(tabla, 0x7f010000, p)
	if e != nil || v.valor.datos != 1 {
		t.Fatalf("orientation: %v %+v", e, v)
	}
	for _, q := range []string{"es", "night", "mdpi", "ldrtl", "round", "small", "long", "finger", "qwerty", "widecg"} {
		c := configDe(q)
		if _, e := leerVariantePantalla(c); e == nil {
			t.Errorf("qualifier %q unexpectedly parsed", q)
		}
	}
	c := configDe("land")
	c[0] = 255
	if _, e := leerVariantePantalla(c); e == nil {
		t.Error("declared size out of bounds")
	}
	for _, n := range []int{0, 4, 27, 29, 31, 33, 35} {
		c := configDe("land")[:n]
		if _, e := leerVariantePantalla(c); e == nil {
			t.Errorf("truncated %d", n)
		}
	}
	c = configDe("land")
	c[12] = 3
	if _, e := leerVariantePantalla(c); e == nil {
		t.Error("square orientation not modeled")
	}
	if _, _, e := entradaDeIdPorPantalla(tabla, 0x7f010002, p); e == nil {
		t.Fatal("missing id accepted")
	}
	if _, _, e := entradaDeIdPorPantalla(tabla, 0x7f010000, perfilVariantesPantalla{}); e == nil {
		t.Fatal("invalid profile accepted")
	}
	// Add a genuine second best with the same precedence. Unknown tie must not
	// depend on block order or silently select arbitrary resource bytes.
	ambigua := *tabla
	ambigua.bloques = append(append([]bloqueTipo(nil), tabla.bloques...), tabla.bloques[1])
	if _, _, e := entradaDeIdPorPantalla(&ambigua, 0x7f010000, p); e == nil || !strings.Contains(e.Error(), "ambiguas") {
		t.Fatalf("tie: %v", e)
	}
}

func TestVariantesPantallaAAPT2(t *testing.T) {
	ruta := os.Getenv("APKC_VARIANTES_PANTALLA_APK")
	if ruta == "" {
		t.Skip("fixture AAPT2 no proporcionado")
	}
	datos, e := os.ReadFile(ruta)
	if e != nil {
		t.Fatal(e)
	}
	zr, e := zip.OpenReader(ruta)
	if e != nil {
		t.Fatal(e)
	}
	defer zr.Close()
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
	tr, e := leeTabla(archivos["resources.arsc"])
	if e != nil {
		t.Fatal(e)
	}
	casos := []struct {
		p     perfilVariantesPantalla
		marca string
	}{
		{perfilVariantesPantalla{360, 360, 640, 34, 1}, "PORT"},
		{perfilVariantesPantalla{360, 640, 360, 34, 2}, "LAND"},
		{perfilVariantesPantalla{600, 600, 960, 34, 1}, "SW"},
		{perfilVariantesPantalla{600, 960, 600, 34, 2}, "SW_LAND"},
		{perfilVariantesPantalla{360, 960, 600, 34, 2}, "SUM"},
	}
	for _, c := range casos {
		t.Run(c.marca, func(t *testing.T) {
			for _, tipo := range []string{"layout", "string", "dimen", "drawable", "style", "array"} {
				id, ok := tr.idDeNombre(tipo, "probe")
				if !ok {
					t.Fatalf("missing id %s", tipo)
				}
				bl, v, e := entradaDeIdPorPantalla(tr, id, c.p)
				if e != nil {
					t.Fatal(e)
				}
				cfg, e := leerVariantePantalla(bl.config)
				if e != nil {
					t.Fatal(e)
				}
				// Each type must choose the same qualifier, including complex entries.
				switch c.marca {
				case "PORT":
					if cfg.orientacion != 1 || cfg.menor != 0 {
						t.Fatalf("%s cfg: %+v", tipo, cfg)
					}
				case "LAND":
					if cfg.orientacion != 2 || cfg.menor != 0 || cfg.ancho != 0 {
						t.Fatalf("%s cfg: %+v", tipo, cfg)
					}
				case "SW":
					if cfg.menor != 600 || cfg.orientacion != 0 {
						t.Fatalf("%s cfg: %+v", tipo, cfg)
					}
				case "SW_LAND":
					if cfg.menor != 600 || cfg.orientacion != 2 {
						t.Fatalf("%s cfg: %+v", tipo, cfg)
					}
				case "SUM":
					if cfg.ancho != 450 || cfg.alto != 500 {
						t.Fatalf("%s cfg: %+v", tipo, cfg)
					}
				}
				if tipo == "layout" {
					if v.valor.tipo != tipoCadena {
						t.Fatalf("layout ref %+v", v)
					}
					path := tr.global.cadenas[v.valor.datos]
					a, e := leeAXML(archivos[path])
					if e != nil {
						t.Fatal(e)
					}
					ctx := &contextoVista{axml: a}
					arbol, e := ctx.arbol()
					if e != nil {
						t.Fatal(e)
					}
					if s := ctx.textoDeAtributo(arbol, uriDeRecursos, "text"); s != c.marca {
						t.Fatalf("AXML path %s text %q != %s", path, s, c.marca)
					}
				}
				if tipo == "string" && tr.global.cadenas[v.valor.datos] != c.marca {
					t.Fatalf("string mismatch")
				}
				indice := map[string]int{"PORT": 2, "LAND": 3, "SUM": 5, "SW": 6, "SW_LAND": 7}[c.marca]
				switch tipo {
				case "dimen":
					dp, ok := dpDeComplejo(v.valor.datos)
					if v.valor.tipo != tipoDimension || !ok || dp != indice {
						t.Fatalf("dimen mismatch: %v %v", dp, ok)
					}
				case "drawable":
					path := tr.global.cadenas[v.valor.datos]
					a, e := leeAXML(archivos[path])
					if e != nil {
						t.Fatal(e)
					}
					ctx := &contextoVista{axml: a}
					arbol, e := ctx.arbol()
					if e != nil {
						t.Fatal(e)
					}
					if len(arbol.hijos) != 1 {
						t.Fatal("shape lost")
					}
					color, ok := arbol.hijos[0].atributo(uriDeRecursos, "color")
					if !ok || color.datos != 0xff002233|uint32(indice)<<16 {
						t.Fatalf("drawable payload mismatch %#08x", color.datos)
					}
				case "style":
					if len(v.crudo) != 12 || u32re(v.crudo, 8) != 0xff002233|uint32(indice)<<16 {
						t.Fatalf("style payload mismatch %x", v.crudo)
					}
				case "array":
					if len(v.crudo) != 12 || v.crudo[7] != tipoCadena || int(u32re(v.crudo, 8)) >= len(tr.global.cadenas) || tr.global.cadenas[u32re(v.crudo, 8)] != c.marca {
						t.Fatalf("array payload mismatch %x", v.crudo)
					}
				}
				if (tipo == "style" || tipo == "array") && !v.compleja {
					t.Fatalf("complex entry lost")
				}
				t.Logf("%s: %s %+v", c.marca, tipo, cfg)
			}
			id, ok := tr.idDeNombre("string", "only_base")
			if !ok {
				t.Fatal("sparse id absent")
			}
			_, v, e := entradaDeIdPorPantalla(tr, id, c.p)
			if e != nil || tr.global.cadenas[v.valor.datos] != "BASE_ONLY" {
				t.Fatalf("sparse %v", e)
			}
		})
	}
	// The existing live experimental guard must continue rejecting this APK.
	if _, e := modeloVistaDeAPKConOpciones(datos, opcionesPreview{pantallaDp: "960x600"}); e == nil {
		t.Fatal("experimental guard removed")
	}

	if _, e := modeloVistaDeAPKConOpciones(datos, opcionesPreview{pantallaDp: "960x600", variantesPantalla: true}); e == nil || !strings.Contains(e.Error(), "no modelado") {
		t.Fatalf("qualifier ajeno no protegido: %v", e)
	}
	for _, name := range []string{"other_locale", "other_density", "other_night"} {
		id, ok := tr.idDeNombre("string", name)
		if !ok {
			t.Fatal(fmt.Sprintf("missing %s", name))
		}
		if _, _, e := entradaDeIdPorPantalla(tr, id, casos[0].p); e == nil {
			t.Fatalf("unsupported config for %s", name)
		}
	}
}
