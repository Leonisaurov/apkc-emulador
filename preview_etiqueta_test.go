package main

import "testing"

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
