package main

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestTextoDeEtiquetaDistinguePoolsDeAXMLYRecursos(t *testing.T) {
	arsc, err := escribeTablaRecursos(tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.hola.etiqueta",
		global:        []string{"res/drawable-ldpi-v4/ic_call_answer.png", "Etiqueta de tabla"},
		globalUTF8:    true,
		nombresTipo:   []string{"string"},
		claves:        []string{"app_name", "app_name_full"},
		clavesUTF8:    true,
		tipos: []tipoEscribir{{
			id:        1,
			specFlags: []uint32{0, 0},
			bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 0, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f010001}},
				{clave: 1, valor: valorEscribir{tipo: tipoCadena, datos: 1}},
			}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tabla, err := leeTabla(arsc)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &contextoVista{
		axml:  &axml{tabla: tablaCadenas{cadenas: []string{"", "Compose Fixture"}}},
		tabla: tabla,
	}

	// El mismo índice apunta a textos distintos en el AXML y en resources.arsc. Esto reproduce el
	// caso de un manifest con android:label literal junto a recursos de bibliotecas Compose.
	if got := ctx.textoDeEtiqueta(valor{tipo: tipoCadena, datos: 1}); got != "Compose Fixture" {
		t.Fatalf("literal del manifest = %q; se esperaba el pool AXML", got)
	}
	// Las etiquetas que sí son referencias siguen el enlace entre recursos y usan el pool de arsc.
	if got := ctx.textoDeEtiqueta(valor{tipo: tipoReferencia, datos: 0x7f010000}); got != "Etiqueta de tabla" {
		t.Fatalf("referencia del manifest = %q; se esperaba el pool de resources.arsc", got)
	}
}

func TestModeloPublicaEtiquetaDeLaAplicacion(t *testing.T) {
	for _, caso := range []struct {
		nombre   string
		atributo *atributoEscribir
		tabla    bool
		espera   string
	}{
		{"literal", &atributoEscribir{tipo: tipoCadena, texto: "Contador <b>Ω</b>"}, false, "Contador <b>Ω</b>"},
		{"referencia", &atributoEscribir{tipo: tipoReferencia, datos: 0x7f030000}, true, "Hola desde un recurso"},
		{"sin-tabla", &atributoEscribir{tipo: tipoReferencia, datos: 0x7f030000}, false, ""},
		{"referencia-a-layout", &atributoEscribir{tipo: tipoReferencia, datos: 0x7f020000}, true, ""},
		{"referencia-a-id", &atributoEscribir{tipo: tipoReferencia, datos: 0x7f010000}, true, ""},
		{"sin-app-label", nil, false, ""},
		{"límite-unicode", &atributoEscribir{tipo: tipoCadena, texto: "  \u202e" + strings.Repeat("😀", 111)}, false, strings.Repeat("😀", 110)},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			manifiesto := manifiestoDelContador()
			manifiesto.utf8 = true
			app := manifiesto.raiz.hijos[0]
			app.attrs = nil
			if caso.atributo != nil {
				a := *caso.atributo
				a.ns, a.nombre, a.id = "android", "label", 0x01010001
				app.attrs = []atributoEscribir{a}
			}
			app.hijos[0].attrs = append(app.hijos[0].attrs, atributoEscribir{
				ns: "android", nombre: "label", id: 0x01010001, tipo: tipoCadena, texto: "No es la etiqueta de la aplicación",
			})
			man, err := escribeAXML(manifiesto)
			if err != nil {
				t.Fatal(err)
			}
			entradas := map[string][]byte{"AndroidManifest.xml": man}
			if caso.tabla {
				tabla, err := escribeTablaRecursos(tablaDelContador())
				if err != nil {
					t.Fatal(err)
				}
				entradas["resources.arsc"] = tabla
				layout, err := escribeAXML(layoutDelContador())
				if err != nil {
					t.Fatal(err)
				}
				entradas["res/layout/main.xml"] = layout
			}
			modelo, err := modeloVistaDeAPKCon(zipDeEntradas(t, entradas), "", false)
			if err != nil {
				t.Fatal(err)
			}
			datos, err := json.Marshal(modelo)
			if err != nil {
				t.Fatal(err)
			}
			var salida map[string]json.RawMessage
			if err := json.Unmarshal(datos, &salida); err != nil {
				t.Fatal(err)
			}
			if modelo.Nombre != caso.espera || len(utf16.Encode([]rune(modelo.Nombre))) > 220 ||
				(caso.espera == "") != (salida["nombre"] == nil) {
				t.Fatalf("etiqueta visible = %q, se esperaba %q", modelo.Nombre, caso.espera)
			}
			if caso.espera != "" {
				var nombre string
				if err := json.Unmarshal(salida["nombre"], &nombre); err != nil || nombre != caso.espera {
					t.Fatalf("JSON nombre=%q: %v", nombre, err)
				}
			}
		})
	}
}
