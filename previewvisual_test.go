package main

// La fidelidad visual de la Fase E4: lo que el modelo tiene que decir para que el dibujo se parezca
// al diseño. Se arma un apk en memoria con los escritores del fork (regla 2) y se comprueba el JSON
// que sale, no solo la estructura en Go:
//   - un TextView `gone` no ocupa sitio ni con su margen; el siguiente empieza en el origen;
//   - un TextView con `textSize` de 24 sp escala su alto y el ancho de cada carácter;
//   - `textColor` por `@color/x` de la tabla y `textStyle`/`background` por un `style="@style/x"`;
//   - un `background="#rrggbb"` escrito en el layout;
//   - un ImageView con un PNG o JPEG propio del apk, con sus píxeles decodificados en Go;
//   - `layout_gravity="end"` coloca en el borde derecho.
//
// La geometría no tiene oráculo de aparato en esta máquina: lo que se fija es la cuenta declarada
// (tamaño del texto proporcional al declarado, media línea de 1,5 el tamaño) y los rectángulos que
// salen de esa cuenta.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ajinasokan/apkc/nativearm64"
)

// pngDeDosPorDos arma un PNG de 2x2 con cuatro colores distintos en orden de filas: rojo, verde,
// azul y blanco. Es el mínimo que distingue una imagen decodificada de una caja vacía.
func pngDeDosPorDos(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 0xff, A: 0xff})
	img.Set(1, 0, color.RGBA{G: 0xff, A: 0xff})
	img.Set(0, 1, color.RGBA{B: 0xff, A: 0xff})
	img.Set(1, 1, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		t.Fatalf("el PNG de prueba: %v", err)
	}
	return buf.Bytes()
}

// tablaVisual es la tabla del apk de la prueba: color propio, drawable con el PNG, id, layout y un
// estilo propio con textStyle y background. Los ids salen del orden alfabético de los tipos, como
// los numera aapt2: color 1, drawable 2, id 3, layout 4, style 5.
func tablaVisual() tablaEscribir {
	return tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.hola.apkcstudio",
		global:        []string{"res/layout/main.xml", "res/drawable/punto.png"},
		globalUTF8:    true,
		nombresTipo:   []string{"color", "drawable", "id", "layout", "style"},
		nombresUTF8:   false,
		claves:        []string{"acento", "punto", "raiz", "main", "Titulo"},
		clavesUTF8:    true,
		tipos: []tipoEscribir{
			{id: 1, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 0, valor: valorEscribir{tipo: tipoColor, datos: 0xff336699}},
			}}}},
			{id: 2, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 1, valor: valorEscribir{tipo: tipoCadena, datos: 1}},
			}}}},
			{id: 3, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 2, flags: 0x0004, valor: valorEscribir{tipo: tipoBooleano, datos: 0}},
			}}}},
			{id: 4, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 3, valor: valorEscribir{tipo: tipoCadena, datos: 0}},
			}}}},
			{id: 5, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{
					clave:    4,
					flags:    0x0001,
					compleja: true,
					registros: []registroEscribir{
						{nombre: idVistaTextStyle, valor: valorEscribir{tipo: tipoEnteroDec, datos: 1}},
						{nombre: idVistaBackground, valor: valorEscribir{tipo: tipoColor, datos: 0xff102030}},
					},
				},
			}}}},
		},
	}
}

// layoutVisual es el layout de la prueba: un `gone`, el TextView con tamaño y color, el ImageView y
// un `invisible` con layout_gravity="end" y fondo propio.
func layoutVisual() documentoAXML {
	return documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "LinearLayout",
			linea:  2,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "orientation", id: idAttrOrientation, tipo: tipoEnteroDec, datos: 1},
				{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
			},
			hijos: []*elementoEscribir{
				{
					nombre: "TextView",
					linea:  8,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
						atributoDim("layout_height", idAttrLayoutHeight, tipoDimension, 0x00002801, ""),
						{ns: "android", nombre: "visibility", id: idVistaVisibility, tipo: tipoEnteroDec, datos: 8},
						atributoDim("layout_marginBottom", idAttrLayoutMarginAb, tipoDimension, 0x00000801, ""),
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Oculto"},
					},
				},
				{
					nombre: "TextView",
					linea:  16,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						atributoDim("textSize", idVistaTextSize, tipoDimension, 0x00001802, ""),
						{ns: "android", nombre: "textColor", id: idVistaTextColor, tipo: tipoReferencia, datos: 0x7f010000},
						{ns: "android", nombre: "gravity", id: idVistaGravity, tipo: tipoCadena, texto: "center_vertical|end"},
						{ns: "", nombre: "style", tipo: tipoReferencia, datos: 0x7f050000},
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Aviso"},
					},
				},
				{
					nombre: "ImageView",
					linea:  24,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "src", id: idVistaSrc, tipo: tipoReferencia, datos: 0x7f020000},
					},
				},
				{
					nombre: "TextView",
					linea:  32,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "visibility", id: idVistaVisibility, tipo: tipoEnteroDec, datos: 4},
						{ns: "android", nombre: "layout_gravity", id: idAttrLayoutGravity, tipo: tipoEnteroHex, datos: 0x00800005},
						{ns: "android", nombre: "background", id: idVistaBackground, tipo: tipoCadena, texto: "#00ff00"},
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Fantasma"},
					},
				},
			},
		},
	}
}

// TestElPreviewRespetaVisibilidadTextoColorEImagen es el criterio de aceptación de E4: el JSON del
// modelo con rectángulos, el `gone` sin ocupar espacio, el texto con su tamaño y color y el nodo
// `imagen` con los cuatro píxeles del PNG.
func TestElPreviewRespetaVisibilidadTextoColorEImagen(t *testing.T) {
	manifiesto, err := escribeAXML(manifiestoDelStudio())
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutVisual())
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaVisual())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml":    manifiesto,
		"resources.arsc":         arsc,
		"res/layout/main.xml":    layout,
		"res/drawable/punto.png": pngDeDosPorDos(t),
	})

	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatalf("el apk de la prueba no se deja leer: %v", err)
	}
	raiz := m.Raiz
	if raiz == nil || len(raiz.Hijos) != 4 {
		t.Fatalf("la raíz trae %d hijos y son cuatro", len(raiz.Hijos))
	}
	oculto, aviso, imagenView, invisible := raiz.Hijos[0], raiz.Hijos[1], raiz.Hijos[2], raiz.Hijos[3]

	// GONE: rectángulo a cero y sus 40 dp de alto y 8 de margen no desplazan a nadie
	if oculto.Rect != (rectVista{}) {
		t.Errorf("el TextView gone ocupa %+v: no debería ocupar nada", oculto.Rect)
	}
	if aviso.Rect.Y != 0 {
		t.Errorf("el TextView visible empieza en y=%d: el gone ocupó espacio", aviso.Rect.Y)
	}
	// 5 caracteres x 12 dp (24 sp / 16 de referencia x 8) + 16 de relleno = 76; alto 24 x 1,5 = 36
	if aviso.Rect != (rectVista{X: 0, Y: 0, Ancho: 76, Alto: 36}) {
		t.Errorf("el TextView de 24 sp se coloca en %+v: se esperaba {0 0 76 36}", aviso.Rect)
	}
	if imagenView.Rect != (rectVista{X: 0, Y: 36, Ancho: 2, Alto: 2}) {
		t.Errorf("el ImageView se coloca en %+v: se esperaba {0 36 2 2}", imagenView.Rect)
	}
	// el invisible sí ocupa: 8 caracteres x 8 + 16 = 80, con layout_gravity end va a 360-80
	if invisible.Rect != (rectVista{X: 280, Y: 38, Ancho: 80, Alto: 24}) {
		t.Errorf("el TextView invisible se coloca en %+v: se esperaba {280 38 80 24}", invisible.Rect)
	}

	if aviso.TamTexto != "24sp" || aviso.Color != "#336699" {
		t.Errorf("el texto dice tamTexto=%q color=%q", aviso.TamTexto, aviso.Color)
	}
	if aviso.EstiloTexto != "bold" || aviso.Fondo != "#102030" {
		t.Errorf("el estilo propio no se resolvió: estiloTexto=%q fondo=%q", aviso.EstiloTexto, aviso.Fondo)
	}
	if invisible.Fondo != "#00ff00" {
		t.Errorf("el background escrito en el layout se lee como %q", invisible.Fondo)
	}
	if imagenView.Imagen == nil || imagenView.Imagen.Ancho != 2 || imagenView.Imagen.Alto != 2 {
		t.Fatalf("el ImageView no trae su imagen: %+v", imagenView.Imagen)
	}
	// `gravity` fino en una hoja: las dos mitades se leen de la misma tabla de bits
	if !strings.Contains(aviso.Gravity, "center_vertical") || !strings.Contains(aviso.Gravity, "end") {
		t.Errorf("gravity=\"center_vertical|end\" se lee como %q", aviso.Gravity)
	}

	// y lo mismo en el JSON, que es lo que consume la pestaña
	salida, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("el modelo no se serializa: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(salida, &doc); err != nil {
		t.Fatalf("el JSON del modelo no se relee: %v", err)
	}
	hijos := doc["raiz"].(map[string]any)["hijos"].([]any)
	goneJSON := hijos[0].(map[string]any)
	if goneJSON["visibilidad"] != "gone" {
		t.Errorf("el JSON del gone dice visibilidad=%v", goneJSON["visibilidad"])
	}
	rectGone := goneJSON["rect"].(map[string]any)
	if rectGone["ancho"].(float64) != 0 || rectGone["alto"].(float64) != 0 {
		t.Errorf("el JSON del gone lleva rectángulo %v", rectGone)
	}
	avisoJSON := hijos[1].(map[string]any)
	for campo, esperado := range map[string]string{
		"tamTexto": "24sp", "color": "#336699", "estiloTexto": "bold", "fondo": "#102030",
	} {
		if avisoJSON[campo] != esperado {
			t.Errorf("el JSON del aviso trae %s=%v: se esperaba %q", campo, avisoJSON[campo], esperado)
		}
	}
	imagenJSON, ok := hijos[2].(map[string]any)["imagen"].(map[string]any)
	if !ok {
		t.Fatalf("el JSON del ImageView no trae nodo imagen: %v", hijos[2])
	}
	pixeles, ok := imagenJSON["pixeles"].([]any)
	if !ok || len(pixeles) != 4 {
		t.Fatalf("la imagen del JSON trae %v píxeles y son cuatro", imagenJSON["pixeles"])
	}
	for i, esperado := range []string{"#ff0000ff", "#00ff00ff", "#0000ffff", "#ffffffff"} {
		if pixeles[i] != esperado {
			t.Errorf("el píxel %d es %v: se esperaba %q", i, pixeles[i], esperado)
		}
	}
	if imagenJSON["ancho"].(float64) != 2 || imagenJSON["alto"].(float64) != 2 {
		t.Errorf("la imagen del JSON mide %vx%v", imagenJSON["ancho"], imagenJSON["alto"])
	}
}

// TestElJSONDelPreviewAplicaElPisoDeLosMinimos: el JSON que consume la pestaña debe traer el rect
// ensanchado solo en los nodos que declaran el mínimo. Se prueban las dos formas de Res_value que
// escribe el repo: TYPE_DIMENSION de aapt2 (0x0000c801 = 200dp) y la cadena "200dp" del enlazador en
// Go, medida esta última con `aapt2 dump xmltree` sobre un APK construido con --linker go.
func TestElJSONDelPreviewAplicaElPisoDeLosMinimos(t *testing.T) {
	doc := documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "LinearLayout",
			linea:  2,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "orientation", id: idAttrOrientation, tipo: tipoEnteroDec, datos: 1},
				{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
			},
			hijos: []*elementoEscribir{
				hojaEnvolvente(),
				hojaEnvolvente(atributoDim("minWidth", idAttrMinWidth, tipoDimension, 0x0000c801, "")),
				hojaEnvolvente(atributoDim("minWidth", idAttrMinWidth, tipoCadena, 0, "200dp")),
			},
		},
	}
	m, err := modeloVistaDeAPK(apkConLayout(t, doc), "")
	if err != nil {
		t.Fatalf("el apk con los mínimos no se deja leer: %v", err)
	}
	salida, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("el modelo no se serializa: %v", err)
	}
	var docJSON map[string]any
	if err := json.Unmarshal(salida, &docJSON); err != nil {
		t.Fatalf("el JSON del modelo no se relee: %v", err)
	}
	hijos := docJSON["raiz"].(map[string]any)["hijos"].([]any)
	for i, querido := range []map[string]any{
		{"x": float64(0), "y": float64(0), "ancho": float64(32), "alto": float64(24)},
		{"x": float64(0), "y": float64(24), "ancho": float64(200), "alto": float64(24)},
		{"x": float64(0), "y": float64(48), "ancho": float64(200), "alto": float64(24)},
	} {
		rect := hijos[i].(map[string]any)["rect"].(map[string]any)
		for clave, valor := range querido {
			if rect[clave] != valor {
				t.Errorf("el hijo %d trae rect[%s]=%v: se esperaba %v (rect %v)", i, clave, rect[clave], valor, rect)
			}
		}
	}
	// El mínimo es estado interno de medida: no se publica, así que los cinco APK de control siguen
	// serializando exactamente el mismo JSON que antes del cambio.
	if strings.Contains(string(salida), "minAncho") || strings.Contains(string(salida), "minWidth") ||
		strings.Contains(string(salida), "minAlto") || strings.Contains(string(salida), "minHeight") {
		t.Errorf("el JSON publica el mínimo como campo nuevo: %s", salida)
	}
}

// TestElColorRGB8DeAapt2SeLeeComoColor cierra la condición H4 del crítico de E4: aapt2 escribe
// TYPE_INT_COLOR_RGB8 (0x1d) para un `#rrggbb` de res/values/colors.xml, no ARGB8 (0x1c).
// Medido con `aapt2 dump resources` sobre un proyecto con `<color name="probe">#336699</color>`.
func TestElColorRGB8DeAapt2SeLeeComoColor(t *testing.T) {
	c := &contextoVista{}
	valor := valor{tipo: 0x1d, datos: 0xff336699}
	if obtenido := c.colorDe(valor); obtenido != "#336699" {
		t.Fatalf("colorDe con tipo 0x1d dio %q: se esperaba %q", obtenido, "#336699")
	}
}

// Se usan los tipos y palabras ARGB de Res_value exactos que emite AAPT2 para
// #345, #fed y #8abc. El color blanco del decor no oculta el fondo del layout.
func TestColoresCortosDeAapt2EnEstilos(t *testing.T) {
	tabla := tablaDeListasConTema()
	estilos := &tabla.tipos[len(tabla.tipos)-1]
	tema := &estilos.bloques[0].entradas[0]
	tema.registros[0].valor = valorEscribir{tipo: 0x1f, datos: 0xffffeedd}
	estilos.specFlags = append(estilos.specFlags, 0)
	tabla.claves = append(tabla.claves, "Superficie")
	estilos.bloques[0].entradas = append(estilos.bloques[0].entradas, entradaEscribir{
		clave: len(tabla.claves) - 1, flags: 0x0001, compleja: true,
		registros: []registroEscribir{
			{nombre: idVistaBackground, valor: valorEscribir{tipo: 0x1f, datos: 0xff334455}},
		},
	})
	doc := layoutDeLaLista()
	doc.raiz.attrs = append(doc.raiz.attrs, atributoEscribir{
		nombre: "style", tipo: tipoReferencia, datos: 0x7f040001,
	})
	pie := doc.raiz.hijos[1]
	pie.attrs = append(pie.attrs, atributoEscribir{
		ns: "android", nombre: "background", id: idVistaBackground, tipo: 0x1e, datos: 0x88aabbcc,
	})
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatal(err)
	}
	main, err := escribeAXML(doc)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := escribeAXML(manifiestoDeListasConTema())
	if err != nil {
		t.Fatal(err)
	}
	m, err := modeloVistaDeAPK(zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifest,
		"resources.arsc":      arsc,
		"res/layout/main.xml": main,
	}), "")
	if err != nil {
		t.Fatal(err)
	}
	if m.Raiz == nil || len(m.Raiz.Hijos) != 2 {
		t.Fatal("modelo sin raíz o sin sus dos hijos")
	}
	if m.Raiz.Fondo != "#334455" {
		t.Errorf("fondo del estilo RGB4 = %q, se esperaba #334455", m.Raiz.Fondo)
	}
	n := m.Raiz.Hijos[1]
	if n.Fondo != "#88aabbcc" || n.Color != "#ffeedd" {
		t.Errorf("fondo ARGB4 / texto RGB4 del tema = %q / %q", n.Fondo, n.Color)
	}
}

// The authored field styled through @style owns its background; the
// other field uses the framework drawable and inherits independent tints.
func TestEditTextPistaYDrawableDeTema(t *testing.T) {
	tabla := tablaDeListasConTema()
	estilos := &tabla.tipos[len(tabla.tipos)-1]
	tema := &estilos.bloques[0].entradas[0]
	tema.registros = append(tema.registros,
		registroEscribir{nombre: 0x01010429, valor: valorEscribir{tipo: tipoColor, datos: 0xff718c20}},
		registroEscribir{nombre: 0x01010435, valor: valorEscribir{tipo: tipoColor, datos: 0xff8746b9}})
	estilos.specFlags = append(estilos.specFlags, 0)
	tabla.claves = append(tabla.claves, "Campo")
	estilos.bloques[0].entradas = append(estilos.bloques[0].entradas, entradaEscribir{
		clave: len(tabla.claves) - 1, flags: 0x0001, compleja: true,
		registros: []registroEscribir{
			{nombre: idVistaBackground, valor: valorEscribir{tipo: tipoColorRGB4, datos: 0xff333333}},
			{nombre: 0x0101009a, valor: valorEscribir{tipo: tipoColorARGB4, datos: 0x99eeeeee}},
		},
	})
	doc := layoutDeLaLista()
	creaCampo := func() *elementoEscribir {
		return &elementoEscribir{nombre: "EditText", linea: 2, attrs: []atributoEscribir{
			{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
			{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
			{ns: "android", nombre: "hint", id: 0x01010150, tipo: tipoCadena, texto: "Pista de ejemplo"},
		}}
	}
	propio := creaCampo()
	propio.attrs = append(propio.attrs, atributoEscribir{nombre: "style", tipo: tipoReferencia, datos: 0x7f040001})
	doc.raiz.hijos = []*elementoEscribir{propio, creaCampo()}
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatal(err)
	}
	main, err := escribeAXML(doc)
	if err != nil {
		t.Fatal(err)
	}
	manifiesto, err := escribeAXML(manifiestoDeListasConTema())
	if err != nil {
		t.Fatal(err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto, "resources.arsc": arsc, "res/layout/main.xml": main,
	})
	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatal(err)
	}
	a, b := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	if a.Pista != "Pista de ejemplo" || !a.FondoCampoPropio || a.Fondo != "#333333" ||
		a.ColorPista != "#99eeeeee" || a.TinteCampo != "" || a.TinteCampoActivo != "" {
		t.Fatalf("campo propio sin recursos exactos: %+v", a)
	}
	if b.FondoCampoPropio || b.TinteCampo != "#718c20" || b.TinteCampoActivo != "#8746b9" || b.Fondo != "" {
		t.Fatalf("campo stock sin tintes del tema: %+v", b)
	}
}

// La resolución del tema de la Fase E se comprueba con el mismo APK del adaptador: el manifiesto
// elige un estilo del paquete y el modelo tiene que publicar su texto y su fondo en los campos que
// ya existen (`color` y `fondo`), también en las filas que devuelve el adaptador. El nombre del
// estilo se eligió con prefijo ofuscado a propósito: la resolución va por id de atributo.

// tablaDeListasConTema añade un color y un estilo al final de la tabla de listas, sin mover los ids
// de `id` y `layout` que las pruebas anteriores ya usan.
func tablaDeListasConTema() tablaEscribir {
	t := tablaDeListas()
	t.nombresTipo = append(append([]string{}, t.nombresTipo...), "color", "style")
	t.claves = append(append([]string{}, t.claves...), "tinta", "abc_TemaOfuscado")
	t.tipos = append(append([]tipoEscribir{}, t.tipos...),
		tipoEscribir{id: 3, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
			{clave: 5, valor: valorEscribir{tipo: tipoColor, datos: 0xff123456}},
		}}}},
		tipoEscribir{id: 4, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
			{clave: 6, flags: 0x0001, compleja: true, registros: []registroEscribir{
				{nombre: idAtributoTextoTema, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f030000}},
				{nombre: idAtributoFondoVentana, valor: valorEscribir{tipo: tipoReferencia, datos: idColorBlanco}},
			}},
		}}}},
	)
	return t
}

func manifiestoDeListasConTema() documentoAXML {
	m := manifiestoDeListas()
	aplicacion := m.raiz.hijos[0]
	aplicacion.attrs = append(aplicacion.attrs, atributoEscribir{
		ns: "android", nombre: "theme", id: idAtributoTema,
		tipo: tipoReferencia, datos: 0x7f040000,
	})
	return m
}

func apkDeListasConTema(t *testing.T) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoDeListasConTema())
	if err != nil {
		t.Fatalf("el manifiesto con tema: %v", err)
	}
	main, err := escribeAXML(layoutDeLaLista())
	if err != nil {
		t.Fatalf("el layout main: %v", err)
	}
	fila, err := escribeAXML(layoutDeLaFila())
	if err != nil {
		t.Fatalf("el layout fila: %v", err)
	}
	tabla := tablaDeListasConTema()
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatalf("la tabla con tema: %v", err)
	}
	r, err := rDeTabla(tabla)
	if err != nil {
		t.Fatalf("el R.java: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": main,
		"res/layout/fila.xml": fila,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: r},
			fuenteJava{nombre: "MainActivity.java", contenido: fuenteMainListas},
			fuenteJava{nombre: "Adaptador.java", contenido: fuenteAdaptador}),
	})
}

// TestElModeloTraeElTemaYLasFilasDelAdaptador es el criterio falsable de la Fase E del lado Go: el
// color del texto del tema (una referencia a un `@color` ofuscado) y el fondo windowBackground
// (una referencia a un color del framework) llegan a los nodos, y las filas del adaptador traen su
// texto real. No se añade ninguna clave al JSON.
func TestElModeloTraeElTemaYLasFilasDelAdaptador(t *testing.T) {
	modelo, err := modeloVistaDeAPKConPulsos(apkDeListasConTema(t), "", true, nil)
	if err != nil {
		t.Fatalf("el apk con tema no se lee: %v", err)
	}
	if modelo.Raiz == nil {
		t.Fatal("el modelo no trae raíz")
	}
	if modelo.Raiz.Fondo != "#ffffff" {
		t.Errorf("el fondo del tema no llegó a la raíz: %q", modelo.Raiz.Fondo)
	}
	if len(modelo.Raiz.Hijos) != 2 {
		t.Fatalf("la pantalla no tiene sus dos hijos: %+v", modelo.Raiz.Hijos)
	}
	if pie := modelo.Raiz.Hijos[1]; pie.Color != "#123456" {
		t.Errorf("el color del tema no llegó al TextView: %q", pie.Color)
	}
	lista := modelo.Raiz.Hijos[0]
	if lista.Tipo != "ListView" || len(lista.Hijos) != 3 {
		t.Fatalf("la lista no trae tres filas: %s, %+v", lista.Tipo, lista.Hijos)
	}
	esperados := []string{"Fila 0: Alfa", "Fila 1: Beta", "Fila 2: Gama"}
	for i, fila := range lista.Hijos {
		if texto := textoDeLaFila(fila); texto != esperados[i] {
			t.Errorf("la fila %d dice %q y se esperaba %q", i, texto, esperados[i])
		}
		if fila.Color != "#123456" {
			t.Errorf("la fila %d no heredó el color del tema: %q", i, fila.Color)
		}
	}
	crudo, err := json.Marshal(modelo)
	if err != nil {
		t.Fatalf("el modelo no se serializa: %v", err)
	}
	if strings.Contains(string(crudo), `"tema"`) {
		t.Error("el JSON añadió un campo `tema`: el criterio exige reutilizar color/fondo")
	}
}

// TestElModeloNoInventaColorSinTema falsa el respaldo del tema: un apk sin `android:theme` y sin
// colores declarados en estilos no puede publicar `color` ni `fondo` calculados. El pintor del
// navegador conserva sus propios defectos, pero el modelo no debe mentir sobre lo que la app declaró.
func TestElModeloNoInventaColorSinTema(t *testing.T) {
	modelo, err := modeloVistaDeAPKConPulsos(apkDeListas(t), "", true, nil)
	if err != nil {
		t.Fatalf("el apk sin tema no se lee: %v", err)
	}
	if modelo.Raiz == nil {
		t.Fatal("el modelo no trae raíz")
	}
	if modelo.Raiz.Fondo != "" {
		t.Errorf("sin tema la raíz inventó fondo %q", modelo.Raiz.Fondo)
	}
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Color != "" {
			t.Errorf("sin tema el nodo %s inventó color %q", n.Tipo, n.Color)
		}
		for _, h := range n.Hijos {
			recorre(h)
		}
	}
	recorre(modelo.Raiz)
}

// TestTemaColoresPropiosDelGestor falsa la lectura de los cuatro atributos que el manifiesto del
// gestor elige para su tema. El estilo declara background, buttonBackground y topbarbg como
// literales y el texto como `?attr/foreground` (TYPE_ATTRIBUTE), que debe resolverse al literal del
// atributo propio. Ningún color se inventa: los cuatro salen de la tabla escrita aquí.
func TestTemaColoresPropiosDelGestor(t *testing.T) {
	tabla := tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.martinmimigames.simplefileexplorer",
		global:        []string{"", "0x7f010002"},
		globalUTF8:    true,
		nombresTipo:   []string{"attr", "style"},
		claves:        []string{"fondo", "boton", "texto", "barra", "tema"},
		clavesUTF8:    true,
		tipos: []tipoEscribir{
			{id: 1, specFlags: []uint32{0, 0, 0, 0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 0, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xff2c2c2c}},
				{clave: 1, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xff5f5f5f}},
				{clave: 2, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xffededed}},
				{clave: 3, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xff3c3c3c}},
			}}}},
			{id: 2, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 4, flags: 0x0001, compleja: true, registros: []registroEscribir{
					{nombre: idAtributoFondoApp, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xff2c2c2c}},
					{nombre: idAtributoBotonApp, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xff5f5f5f}},
					{nombre: idVistaTextColor, valor: valorEscribir{tipo: tipoAtributo, datos: idAtributoTextoApp}},
					{nombre: idAtributoBarraApp, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xff3c3c3c}},
				}},
			}}}},
		},
	}
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatalf("la tabla con el tema: %v", err)
	}
	leida, err := leeTabla(arsc)
	if err != nil {
		t.Fatalf("la tabla escrita no se lee: %v", err)
	}
	ctx := &contextoVista{tabla: leida}
	colores := ctx.coloresDelTema(0x7f020000)
	if colores.Fondo != "#2c2c2c" || colores.Boton != "#5f5f5f" ||
		colores.Texto != "#ededed" || colores.Barra != "#3c3c3c" {
		t.Fatalf("los cuatro colores del tema no se resolvieron: %+v", colores)
	}

	barra := &nodoVista{Tipo: "RelativeLayout", Rect: rectVista{X: 0, Y: 0, Ancho: 360, Alto: 68},
		Hijos: []*nodoVista{{Tipo: "Button"}}}
	raiz := &nodoVista{Tipo: "RelativeLayout", Rect: rectVista{Ancho: 360, Alto: 640},
		Hijos: []*nodoVista{barra, {Tipo: "TextView"}}}
	aplicaColoresDelTema(raiz, colores, true)
	if raiz.Fondo != "#2c2c2c" {
		t.Errorf("el fondo de la pantalla no llegó a la raíz: %q", raiz.Fondo)
	}
	if barra.Fondo != "#3c3c3c" {
		t.Errorf("el topbarbg no llegó a la barra superior: %q", barra.Fondo)
	}
	if texto := raiz.Hijos[1]; texto.Color != "#ededed" {
		t.Errorf("el foreground no llegó al TextView: %q", texto.Color)
	}
	if boton := barra.Hijos[0]; boton.Fondo != "#5f5f5f" {
		t.Errorf("el buttonBackground no llegó al Button: %q", boton.Fondo)
	}
}

// apkRealDeFidelidad lee una de las tres APK reales con las que se midió la fidelidad de los iconos.
// Sin el fichero la prueba se salta en vez de fingir un sustituto: el aserto es sobre esa APK.
func apkRealDeFidelidad(t *testing.T, nombre string) []byte {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("sin directorio de usuario: %v", err)
	}
	ruta := filepath.Join(home, "Downloads", nombre)
	datos, err := os.ReadFile(ruta)
	if err != nil {
		t.Skipf("sin la APK real %s: %v", ruta, err)
	}
	return datos
}

// compruebaIconoReal verifica el icono del manifiesto y su imagen decodificada contra el APK: el id,
// el nombre del resources.arsc, la densidad elegida y el nombre que viaja en los píxeles.
func compruebaIconoReal(t *testing.T, m *modeloVista, id, nombre string) {
	t.Helper()
	if m.Icono == nil {
		t.Fatal("la app no publica el icono real del manifiesto")
	}
	if m.Icono.Recurso != id || m.Icono.Nombre != nombre || m.Icono.Densidad != 160 {
		t.Errorf("icono: recurso %q, nombre %q, densidad %d; esperados %q, %q, 160",
			m.Icono.Recurso, m.Icono.Nombre, m.Icono.Densidad, id, nombre)
	}
	if m.Icono.Imagen == nil || m.Icono.Imagen.Nombre != nombre {
		t.Errorf("imagen.nombre del icono: %+v, esperado %q", m.Icono.Imagen, nombre)
	}
}

// TestFidelidadIconosGestor comprueba que los ids capturados en ejecución llegan a las dos filas del
// gestor: `setImageResource` gana sobre la deducción por extensión, y en la APK real la segunda fila
// pide `file` (0x7f020002), no `unknown`. El valor erróneo venía de que `String.hashCode()` no estaba
// en los stubs: el `sparse-switch` con el que la app elige el tipo MIME caía en el comodín. El
// emparejamiento es por identidad de objeto, dentro de la ImageView que el proveedor colgó de cada
// fila.
func TestFidelidadIconosGestor(t *testing.T) {
	apk := apkRealDeFidelidad(t, "com.martinmimigames.simplefileexplorer_20.apk")
	guion := []eventoUsuario{
		{Tipo: ordenPulsarTipo, Dato: "id/menu_quick_switch"},
		{Tipo: ordenPulsarTipo, Dato: "id/drive_list:0"},
		{Tipo: ordenPulsarTipo, Dato: "id/list:3"},
	}
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{
		permisos: []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"}, guion: guion})
	if err != nil {
		t.Fatalf("el preview del gestor falló: %v", err)
	}
	compruebaIconoReal(t, m, "0x7f020003", "drawable/folder")

	recursos := m.Ejecucion.Recursos
	if len(recursos) != 2 {
		t.Fatalf("los drawables capturados en ejecución son %d, esperados 2: %+v", len(recursos), recursos)
	}
	for i, esperado := range [][2]string{{"0x7f020002", "drawable/file"}, {"0x7f020003", "drawable/folder"}} {
		if recursos[i].Recurso != esperado[0] || recursos[i].Nombre != esperado[1] {
			t.Errorf("recurso %d: %+v, esperado %q/%q", i, recursos[i], esperado[0], esperado[1])
		}
	}

	var filas []*nodoVista
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.ID == "id/list" {
			for _, h := range n.Hijos {
				if h.Oyente {
					filas = append(filas, h)
				}
				if strings.HasPrefix(h.Texto, "Available size:") && (h.Imagen != nil || h.Recurso != "" || h.Tipo != "TextView") {
					t.Fatal("pie informativo convertido en icono")
				}
			}
		}
		for _, h := range n.Hijos {
			recorre(h)
		}
	}
	recorre(m.Raiz)
	if len(filas) != 2 {
		t.Fatalf("el gestor no pinta dos filas: %d", len(filas))
	}
	// las filas van en orden de lista (fotos, leeme.txt), no en el orden de id de `recursos`
	for i, esperado := range [][2]string{{"0x7f020003", "drawable/folder"}, {"0x7f020002", "drawable/file"}} {
		if filas[i].Recurso != esperado[0] {
			t.Errorf("fila %d: recurso %q, esperado %q (no deducido del texto)", i, filas[i].Recurso, esperado[0])
		}
		if filas[i].Imagen == nil || filas[i].Imagen.Nombre != esperado[1] {
			t.Errorf("fila %d: imagen.nombre %+v, esperado %q", i, filas[i].Imagen, esperado[1])
		}
	}
}

// TestTermuxPrivateFilesDoNotRaiseStorageHelper verifica que las consultas tempranas a
// java.io.File sobre el sandbox de la app no se interpreten como acceso a almacenamiento externo.
// Termux consulta termux.properties durante el arranque; el paquete del manifiesto debe fijarse
// antes de onCreate, antes incluso de que haya un layout que preparar.
func TestTermuxPrivateFilesDoNotRaiseStorageHelper(t *testing.T) {
	ruta := os.Getenv("APKC_TERMUX_APK_FIXTURE")
	if ruta == "" {
		t.Skip("set APKC_TERMUX_APK_FIXTURE to the official Termux 0.118.3 APK")
	}
	apk, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("leer APK real de Termux %s: %v", ruta, err)
	}
	modelo, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview de Termux falló: %v", err)
	}
	if modelo.Paquete != "com.termux" {
		t.Fatalf("el manifiesto publicó %q y se esperaba com.termux", modelo.Paquete)
	}
	if modelo.Ejecucion == nil {
		t.Fatal("Termux no publicó el resultado de onCreate")
	}
	for _, p := range modelo.Ejecucion.SolicitudesPermisos {
		if p.Helper && slices.Contains(p.Permisos, "android.permission.READ_EXTERNAL_STORAGE") {
			t.Errorf("un archivo privado de Termux produjo un helper READ externo: %+v", p)
		}
	}
}

// TestFidelidadIconosTermux y TestFidelidadIconosNewPipe comprueban que el mipmap del manifiesto se
// resuelve por densidad y se decodifica del APK, y que el mapa por identidad no inventa drawables en
// apps que no llaman a setImageResource.
func TestFidelidadIconosTermux(t *testing.T) {
	apk := apkRealDeFidelidad(t, "termux-app_v0.118.3+github-debug_x86_64.apk")
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview de Termux falló: %v", err)
	}
	compruebaIconoReal(t, m, "0x7f0d0000", "mipmap/ic_launcher")
	if len(m.Ejecucion.Recursos) != 0 {
		t.Errorf("Termux publicó drawables que no pidió: %+v", m.Ejecucion.Recursos)
	}
}

// TestTermuxAPKIniciaYEnlazaSuServicio usa la APK ARM64 oficial para recorrer la cadena real de
// TermuxActivity.startService/bindService, TermuxService.onCreate/onStartCommand/onBind y
// TermuxActivity.onServiceConnected. El inicializador DEX real de HiddenApiBypass debe completar
// sus consultas de Unsafe virtuales; el recorrido puede cortar luego en otra API de bootstrap.
func TestTermuxAPKIniciaYEnlazaSuServicio(t *testing.T) {
	apk := os.Getenv("APKC_TERMUX_APK_FIXTURE")
	if apk == "" {
		t.Skip("set APKC_TERMUX_APK_FIXTURE to the official Termux 0.118.3 ARM64 APK")
	}
	datosAPK, err := os.ReadFile(apk)
	if err != nil {
		t.Fatalf("leer APK real de Termux: %v", err)
	}
	perfilSistema := os.Getenv("APKC_ANDROID_SYSTEM_PROFILE_FIXTURE")
	modelo, err := modeloVistaDeAPKConOpciones(datosAPK, opcionesPreview{perfilSistema: perfilSistema})
	if err != nil {
		t.Fatalf("preview de la APK real de Termux: %v", err)
	}
	if modelo.Ejecucion == nil || modelo.Ejecucion.maquina == nil {
		t.Fatalf("Termux no publicó la máquina Dalvik: %+v", modelo.Ejecucion)
	}
	maquina := modelo.Ejecucion.maquina
	if len(maquina.apkCertificate) == 0 {
		t.Fatal("no se extrajo el certificado v2 de firma de la APK real")
	}
	const unixClase = "Lcom/termux/shared/file/filesystem/UnixConstants;"
	unix := maquina.prog.clases[unixClase]
	if unix == nil || unix.clinitEstado != 2 || unix.estaticos[unixClase+".S_IFDIR"] != int32(0x4000) {
		t.Fatalf("el <clinit> de UnixConstants no recibió OsConstants del framework: clase=%+v", unix)
	}
	const servicioClase = "Lcom/termux/app/TermuxService;"
	servicio := maquina.prog.servicios[servicioClase]
	if servicio == nil {
		t.Fatalf("TermuxService no se creó desde startService/bindService: avisos=%v error=%q",
			modelo.Ejecucion.Avisos, modelo.Ejecucion.Error)
	}
	if !servicio.creado || !servicio.iniciada || !servicio.bindPreparado || servicio.binder == nil ||
		len(servicio.ligados) != 1 {
		t.Fatalf("ciclo del servicio Termux incompleto: %+v; error=%q avisos=%v",
			servicio, modelo.Ejecucion.Error, modelo.Ejecucion.Avisos)
	}
	if modelo.Ejecucion.maquina.actividad == nil {
		t.Fatal("Termux perdió su Activity después de entregar onServiceConnected")
	}
	const bypassClase = "Lorg/lsposed/hiddenapibypass/HiddenApiBypass;"
	bypass := maquina.prog.clases[bypassClase]
	if bypass != nil && bypass.clinitEstado == 0 {
		pasosBaseAnterior := maquina.pasosBase
		maquina.pasosBase = maquina.pasos
		if err := maquina.inicializaClaseConError(bypass); err != nil {
			maquina.pasosBase = pasosBaseAnterior
			t.Fatalf("el <clinit> real de HiddenApiBypass no pudo inicializarse con metadatos virtuales: %v", err)
		}
		maquina.pasosBase = pasosBaseAnterior
	}
	if bypass == nil || bypass.clinitEstado != 2 {
		t.Fatalf("el <clinit> real de HiddenApiBypass no completó sus metadatos virtuales: clase=%+v error=%q",
			bypass, modelo.Ejecucion.Error)
	}
	if strings.Contains(modelo.Ejecucion.Error, "Unsafe.getUnsafe") ||
		strings.Contains(modelo.Ejecucion.Error, "virtual ART metadata model") {
		t.Fatalf("HiddenApiBypass conservó el error que este corte debía retirar: %q", modelo.Ejecucion.Error)
	}
	conectado := modelo.Ejecucion.maquina.actividad.campos["Lcom/termux/app/TermuxActivity;.mTermuxService"]
	if conectado != servicio.instancia {
		t.Fatalf("onServiceConnected dejó mTermuxService=%v; instancia=%v; error=%q avisos=%v",
			conectado, servicio.instancia, modelo.Ejecucion.Error, modelo.Ejecucion.Avisos)
	}
	terminalView := maquina.vistas[0x7f080191]
	if terminalView == nil {
		t.Fatal("el inflado real de Termux no registró su TerminalView")
	}
	session, ok := terminalView.campos["Lcom/termux/view/TerminalView;.mTermSession"].(*objetoDalvik)
	if !ok || session == nil {
		t.Fatal("Termux infló TerminalView pero no creó TerminalSession")
	}
	fd := session.campos["Lcom/termux/terminal/TerminalSession;.mTerminalFileDescriptor"]
	pid := session.campos["Lcom/termux/terminal/TerminalSession;.mShellPid"]
	t.Logf("Termux ARM64 Activity creó TerminalView %dx%d y conservó sesión fd=%v pid=%v; perfil=%t",
		terminalView.anchoVista, terminalView.altoVista, fd, pid, perfilSistema != "")
	virtualExecutions := maquina.prog.nativeGuest.VirtualSubprocessExecutions()
	var login *nativearm64.VirtualSubprocessExecution
	for index := range virtualExecutions {
		execution := &virtualExecutions[index]
		t.Logf("Termux proceso invitado: %s exit=%d stderr=%q ELF=%+v", execution.Executable,
			execution.ExitCode, execution.Stderr, execution.GuestELFAttempts)
		if execution.Executable == "/data/data/com.termux/files/usr/bin/login" {
			login = execution
		}
	}
	if login == nil || login.ExitCode != 0 || !login.Running {
		t.Fatalf("Termux login no quedó vivo en el prompt con código 0: %+v", login)
	}
	loginOutput := append(append([]byte(nil), login.Stdout...), login.Stderr...)
	if !bytes.Contains(loginOutput, []byte("$")) {
		t.Fatalf("login terminó sin publicar el prompt de shell: stdout=%q stderr=%q", login.Stdout, login.Stderr)
	}
	guest := maquina.prog.nativeGuest
	ptySessions := guest.VirtualPTYSessions()
	if len(ptySessions) != 1 || !ptySessions[0].Running {
		t.Fatalf("Termux login no conservó su PTY con el proceso vivo: %+v", ptySessions)
	}
	masterFD, shellPID := ptySessions[0].FD, ptySessions[0].PID
	startupOutput, err := guest.ReadVirtualPTYOutput(masterFD, 64<<10)
	if err != nil || !bytes.Contains(startupOutput, []byte("$")) {
		t.Fatalf("Termux PTY no publicó el prompt: output=%q err=%v", startupOutput, err)
	}
	commandInput := []byte("printf APKC_PTY_RESUMED\r")
	if accepted, writeErr := guest.WriteVirtualPTYInput(masterFD, commandInput); writeErr != nil || accepted != len(commandInput) {
		t.Fatalf("Termux PTY accepted %d/%d command bytes, err=%v", accepted, len(commandInput), writeErr)
	}
	commandOutput, err := guest.ReadVirtualPTYOutput(masterFD, 64<<10)
	if err != nil || !bytes.Contains(commandOutput, []byte("printf APKC_PTY_RESUMED")) ||
		!bytes.Contains(commandOutput, []byte("APKC_PTY_RESUMED")) || !guest.VirtualChildRunning(shellPID) {
		t.Fatalf("Termux PTY input result output=%q running=%v err=%v; want command echo, printf output and a live Bash",
			commandOutput, guest.VirtualChildRunning(shellPID), err)
	}
	updatedExecutions := guest.VirtualSubprocessExecutions()
	var liveLogin *nativearm64.VirtualSubprocessExecution
	for index := range updatedExecutions {
		if updatedExecutions[index].Executable == "/data/data/com.termux/files/usr/bin/login" {
			liveLogin = &updatedExecutions[index]
		}
	}
	if liveLogin == nil || !liveLogin.Running || liveLogin.ExitCode != 0 {
		t.Fatalf("Termux Bash after first PTY line=%+v; want the interactive process to remain alive", liveLogin)
	}
	t.Logf("Termux Activity PTY executed printf and kept Bash alive for the next prompt")
	for _, aviso := range modelo.Ejecucion.Avisos {
		if strings.Contains(aviso, "bindService-inerte") {
			t.Fatalf("la APK real de Termux aún cayó en el bindService inerte: %v", modelo.Ejecucion.Avisos)
		}
	}
	var workerLanzado bool
	for _, aviso := range modelo.Ejecucion.Avisos {
		if strings.Contains(aviso, "Thread.start encoló run()V de ") {
			workerLanzado = true
			t.Logf("Termux worker: %s", aviso)
		}
	}
	if !workerLanzado || maquina.tareas == 0 {
		t.Fatalf("Thread.start de TermuxInstaller no se drenó en el reloj virtual: tareas=%d avisos=%v",
			maquina.tareas, modelo.Ejecucion.Avisos)
	}
	rom := maquina.romActiva()
	const prefijoBootstrap = "/data/data/com.termux/files/usr/"
	const scriptSegundaEtapa = prefijoBootstrap + "etc/termux/bootstrap/termux-bootstrap-second-stage.sh"
	var procesoBootstrap *nativearm64.VirtualSubprocessExecution
	for indice := range maquina.virtualProcesses {
		if maquina.virtualProcesses[indice].Executable == scriptSegundaEtapa {
			procesoBootstrap = &maquina.virtualProcesses[indice]
			break
		}
	}
	if procesoBootstrap == nil {
		t.Fatalf("Termux no lanzó el script real de segunda etapa: procesos=%+v", maquina.virtualProcesses)
	}
	if procesoBootstrap.GuestUID != 10000 {
		t.Fatalf("el proceso Bash recibió UID invitado %d; se esperaba ApplicationInfo.uid=10000", procesoBootstrap.GuestUID)
	}
	idIndice, lnIndice, dpkgIndice, headIndice, sedIndice, nanoChmodIndice, alternativesIndice := -1, -1, -1, -1, -1, -1, -1
	mkdirIndice, rmIndice, cpIndice := -1, -1, -1
	for indice, comando := range procesoBootstrap.Dispatched {
		if comando.Name == "id" && len(comando.Options) > 0 && comando.Options[0] == "-u" {
			idIndice = indice
		}
		if comando.Name == "ln" && len(comando.Options) > 0 && comando.Options[0] == "-s" {
			lnIndice = indice
		}
		if comando.Name == "dpkg" && len(comando.Options) > 0 && comando.Options[0] == "--version" {
			dpkgIndice = indice
		}
		if comando.Name == "head" && len(comando.Options) > 0 && comando.Options[0] == "-n" {
			headIndice = indice
		}
		if comando.Name == "sed" && len(comando.Options) > 0 && comando.Options[0] == "-E" {
			sedIndice = indice
		}
		if comando.Name == "chmod" && comando.Path == prefijoBootstrap+"var/lib/dpkg/info/nano.postinst" {
			nanoChmodIndice = indice
		}
		if comando.Name == "update-alternatives" {
			alternativesIndice = indice
		}
		if comando.Name == "mkdir" {
			mkdirIndice = indice
		}
		if comando.Name == "rm" {
			rmIndice = indice
		}
		if comando.Name == "cp" {
			cpIndice = indice
		}
	}
	if idIndice < 0 || lnIndice <= idIndice || dpkgIndice <= lnIndice ||
		headIndice <= dpkgIndice || sedIndice <= headIndice || nanoChmodIndice <= sedIndice {
		t.Fatalf("el bootstrap no despachó id -u, ln -s y la pipeline dpkg/head/sed y postinst en ese orden: dispatch=%+v exit=%d stdout=%q stderr=%q",
			procesoBootstrap.Dispatched, procesoBootstrap.ExitCode, procesoBootstrap.Stdout, procesoBootstrap.Stderr)
	}
	const editorLink = prefijoBootstrap + "bin/editor"
	chmodTrace := procesoBootstrap.Dispatched[nanoChmodIndice]
	if len(chmodTrace.Options) != 1 || chmodTrace.Options[0] != "u+x" {
		t.Fatalf("nano.postinst no recibió `chmod u+x`: %+v", chmodTrace)
	}
	if !strings.Contains(string(procesoBootstrap.Stdout), "Running postinst maintainer scripts") ||
		strings.Contains(string(procesoBootstrap.Stderr), "ln: failed") {
		t.Fatalf("ln -s no tuvo éxito: el script no alcanzó postinst; exit=%d stdout=%q stderr=%q",
			procesoBootstrap.ExitCode, procesoBootstrap.Stdout, procesoBootstrap.Stderr)
	}
	var alternativesELF *nativearm64.VirtualGuestELFAttempt
	for indice := range procesoBootstrap.GuestELFAttempts {
		attempt := &procesoBootstrap.GuestELFAttempts[indice]
		if attempt.Executable == prefijoBootstrap+"bin/update-alternatives" && attempt.ExitCode == 0 && attempt.Steps > 0 {
			alternativesELF = attempt
			break
		}
	}
	if !strings.Contains(string(procesoBootstrap.Stdout), "Running 'nano' package postinst") ||
		(alternativesIndice < 0 && alternativesELF == nil) {
		t.Fatalf("el postinst real no ejecutó update-alternatives Go ni el ELF ARM64 invitado: go=%d elf=%+v exit=%d stdout=%q stderr=%q",
			alternativesIndice, alternativesELF, procesoBootstrap.ExitCode, procesoBootstrap.Stdout, procesoBootstrap.Stderr)
	}
	if alternativesIndice >= 0 {
		alternativesTrace := procesoBootstrap.Dispatched[alternativesIndice]
		if alternativesIndice <= nanoChmodIndice || alternativesTrace.Path != editorLink ||
			strings.Join(alternativesTrace.Arguments, "\n") != strings.Join([]string{
				"--install", editorLink, "editor",
				prefijoBootstrap + "bin/nano", "20",
			}, "\n") {
			t.Fatalf("el applet Go de respaldo recibió update-alternatives --install incorrecto: trace=%+v",
				alternativesTrace)
		}
	} else if alternativesELF.ExitCode != 0 || alternativesELF.Steps < 100_000 ||
		!strings.Contains(string(procesoBootstrap.Stdout), "update-alternatives: using "+prefijoBootstrap+"bin/nano") {
		t.Fatalf("el ELF ARM64 real de Termux no completó --install: execution=%+v exit=%d stdout=%q stderr=%q",
			alternativesELF, procesoBootstrap.ExitCode, procesoBootstrap.Stdout, procesoBootstrap.Stderr)
	}
	var mkdirELF, rmELF, cpELF *nativearm64.VirtualGuestELFAttempt
	elfIndices := map[string]int{}
	for indice := range procesoBootstrap.GuestELFAttempts {
		attempt := &procesoBootstrap.GuestELFAttempts[indice]
		switch attempt.Executable {
		case prefijoBootstrap + "bin/mkdir":
			mkdirELF, elfIndices["mkdir"] = attempt, indice
		case prefijoBootstrap + "bin/rm":
			rmELF, elfIndices["rm"] = attempt, indice
		case prefijoBootstrap + "bin/cp":
			cpELF, elfIndices["cp"] = attempt, indice
		}
	}
	goAppletsOrdered := mkdirIndice >= 0 && rmIndice > mkdirIndice && (cpIndice < 0 || cpIndice > rmIndice)
	elfToolsOrdered := mkdirELF != nil && rmELF != nil && cpELF != nil &&
		elfIndices["mkdir"] < elfIndices["rm"] && elfIndices["rm"] < elfIndices["cp"]
	if !goAppletsOrdered && !elfToolsOrdered ||
		(alternativesIndice >= 0 && mkdirIndice >= 0 && mkdirIndice <= alternativesIndice) {
		t.Fatalf("termux-exec no completó mkdir/rm y cp Go o ELF del prefijo: dispatch=%+v ELF=%+v stdout=%q stderr=%q",
			procesoBootstrap.Dispatched, procesoBootstrap.GuestELFAttempts, procesoBootstrap.Stdout, procesoBootstrap.Stderr)
	}
	const libraryDirectory = prefijoBootstrap + "lib"
	const preloadSource = libraryDirectory + "/libtermux-exec-direct-ld-preload.so"
	const preloadDestination = libraryDirectory + "/libtermux-exec-ld-preload.so"
	if mkdirIndice >= 0 {
		mkdirTrace := procesoBootstrap.Dispatched[mkdirIndice]
		if len(mkdirTrace.Options) != 1 || mkdirTrace.Options[0] != "-p" || mkdirTrace.Path != libraryDirectory {
			t.Fatalf("termux-exec Go mkdir trace: %+v", mkdirTrace)
		}
	} else if mkdirELF.ExitCode != 0 || mkdirELF.Steps < 1000 {
		t.Fatalf("termux-exec mkdir ELF ARM64 did not complete: %+v", mkdirELF)
	}
	if rmIndice >= 0 {
		rmTrace := procesoBootstrap.Dispatched[rmIndice]
		if len(rmTrace.Options) != 1 || rmTrace.Options[0] != "-f" || rmTrace.Path != preloadDestination {
			t.Fatalf("termux-exec Go rm trace: %+v", rmTrace)
		}
	} else if rmELF.ExitCode != 0 || rmELF.Steps < 1000 {
		t.Fatalf("termux-exec rm ELF ARM64 did not complete: %+v", rmELF)
	}
	if cpIndice >= 0 {
		cpTrace := procesoBootstrap.Dispatched[cpIndice]
		if len(cpTrace.Options) != 1 || cpTrace.Options[0] != "-a" || cpTrace.Path != preloadDestination {
			t.Fatalf("termux-exec Go cp trace: %+v", cpTrace)
		}
	} else if cpELF.ExitCode != 0 || cpELF.Steps < 30_000 {
		t.Fatalf("termux-exec cp ELF ARM64 did not complete the real copy: %+v", cpELF)
	}
	if procesoBootstrap.ExitCode != 0 || !strings.Contains(string(procesoBootstrap.Stdout), "The termux bootstrap second stage completed successfully") {
		t.Fatalf("Termux second stage did not report success after the Go applets: exit=%d stdout=%q stderr=%q",
			procesoBootstrap.ExitCode, procesoBootstrap.Stdout, procesoBootstrap.Stderr)
	}
	usr := rom.arbol["/data/data/com.termux/files/usr"]
	staging := rom.arbol["/data/data/com.termux/files/usr-staging"]
	if usr == nil || !usr.directorio || staging != nil {
		t.Fatalf("Termux prefix after successful second stage: usr=%+v staging=%+v",
			usr, staging)
	}
	preloadSourceNode, preloadNode := rom.arbol[preloadSource], rom.arbol[preloadDestination]
	if preloadSourceNode == nil || preloadNode == nil || !preloadSourceNode.binario || !preloadNode.binario ||
		preloadNode.modo != preloadSourceNode.modo || !bytes.Equal(preloadNode.bytes, preloadSourceNode.bytes) {
		var sourceMode, destinationMode uint32
		var sourceBytes, destinationBytes int
		if preloadSourceNode != nil {
			sourceMode, sourceBytes = preloadSourceNode.modo, len(preloadSourceNode.bytes)
		}
		if preloadNode != nil {
			destinationMode, destinationBytes = preloadNode.modo, len(preloadNode.bytes)
		}
		t.Fatalf("cp -a did not preserve the guest preload DSO: source mode=%#o bytes=%d destination mode=%#o bytes=%d",
			sourceMode, sourceBytes, destinationMode, destinationBytes)
	}
	t.Logf("cp -a conservó el DSO de LD_PRELOAD en la ROM: %s, %d bytes, modo %#o, sha256=%x",
		preloadDestination, len(preloadNode.bytes), preloadNode.modo, sha256.Sum256(preloadNode.bytes))
	const editorAlternative = prefijoBootstrap + "etc/alternatives/editor"
	const editorState = prefijoBootstrap + "var/lib/dpkg/alternatives/editor"
	if node := rom.arbol[editorLink]; node == nil || node.enlace != editorAlternative {
		t.Fatalf("editor link = %+v, want %s", node, editorAlternative)
	}
	if node := rom.arbol[editorAlternative]; node == nil || node.enlace != prefijoBootstrap+"bin/nano" {
		t.Fatalf("editor alternative = %+v, want nano", node)
	}
	state := rom.arbol[editorState]
	if alternativesELF != nil {
		if state == nil || !state.binario || len(state.bytes) != 94 {
			stateBytes := 0
			if state != nil {
				stateBytes = len(state.bytes)
			}
			t.Fatalf("Termux ELF alternative state bytes=%d node=%+v; want its 94-byte dpkg state", stateBytes, state)
		}
	} else if state == nil || state.contenido != "auto\n"+prefijoBootstrap+"bin/nano\n20\n" {
		t.Fatalf("Go alternative state = %+v", state)
	}
	backendAlternatives := "Go"
	if alternativesELF != nil {
		backendAlternatives = fmt.Sprintf("ELF ARM64 (%d instrucciones)", alternativesELF.Steps)
	}
	t.Logf("Termux completó el bootstrap: id/ln, dpkg/head/sed, postinst nano por %s, postinst termux-exec y cp -a del DSO LD_PRELOAD; proceso exit=%d pasos=%d",
		backendAlternatives, procesoBootstrap.ExitCode, procesoBootstrap.Steps)
	t.Logf("Termux ARM64 ejecutó TermuxService.onCreate, onStartCommand y onBind; Activity actual=%s; pantallas=%v; error=%q; avisos=%d; pasos=%d",
		maquina.claseActividad(), modelo.Ejecucion.Pantallas, modelo.Ejecucion.Error,
		len(modelo.Ejecucion.Avisos), modelo.Ejecucion.Pasos)
}

// TestTermuxBootstrapDSOExportaSuZIPPorJNI ejecuta el export JNI del .so real incluido en la APK.
// El ZIP que devuelve contiene el bootstrap ARM64 que Termux instala bajo files/usr.
func TestTermuxBootstrapDSOExportaSuZIPPorJNI(t *testing.T) {
	apk := os.Getenv("APKC_TERMUX_APK_FIXTURE")
	if apk == "" {
		t.Skip("set APKC_TERMUX_APK_FIXTURE to the official Termux 0.118.3 ARM64 APK")
	}
	datosAPK, err := os.ReadFile(apk)
	if err != nil {
		t.Fatalf("leer APK real de Termux: %v", err)
	}
	modelo, err := modeloVistaDeAPKConOpciones(datosAPK, opcionesPreview{})
	if err != nil {
		t.Fatalf("cargar el DEX y las bibliotecas reales de Termux: %v", err)
	}
	if modelo.Ejecucion == nil || modelo.Ejecucion.maquina == nil {
		t.Fatal("Termux no publicó su máquina Dalvik")
	}
	maquina := modelo.Ejecucion.maquina
	const claseNombre = "Lcom/termux/app/TermuxInstaller;"
	clase := maquina.prog.clases[claseNombre]
	if clase == nil {
		t.Fatal("TermuxInstaller no está en los DEXes de la APK real")
	}
	getZip := clase.metodos["getZip()[B"]
	if getZip == nil || getZip.acceso&0x0100 == 0 {
		t.Fatalf("TermuxInstaller.getZip()[B no está declarado nativo: %v", getZip)
	}
	loadZip := clase.metodos["loadZipBytes()[B"]
	if loadZip == nil || loadZip.item == nil {
		t.Fatalf("TermuxInstaller.loadZipBytes()[B no contiene el puente DEX que carga su DSO: %v", loadZip)
	}
	pasosBaseAnterior := maquina.pasosBase
	maquina.pasosBase = maquina.pasos
	valor, err := maquina.ejecutaCuerpo(claseNombre, loadZip, nil, nil)
	maquina.pasosBase = pasosBaseAnterior
	if err != nil {
		t.Fatalf("TermuxInstaller.loadZipBytes del DEX real: %v; native attempts=%+v; cortes=%+v",
			err, maquina.intentosNativos, maquina.cortes)
	}
	var cargada bool
	for _, intento := range maquina.intentosNativos {
		if intento.Biblioteca == "libtermux-bootstrap.so" && intento.Estado == "cargada" {
			cargada = true
		}
	}
	if !cargada || maquina.prog.nativeGuest == nil {
		t.Fatalf("libtermux-bootstrap.so no se cargó en el guest Go ARM64: attempts=%+v",
			maquina.intentosNativos)
	}
	arreglo, ok := valor.(*arregloDalvik)
	if !ok || arreglo == nil || arreglo.tipo != "[B" {
		t.Fatalf("getZip devolvió %T(%v), se esperaba byte[]", valor, valor)
	}
	zipBytes, err := vistaBytesDeArregloDalvik(arreglo)
	if err != nil {
		t.Fatalf("leer byte[] producido por JNI: %v", err)
	}
	if output := os.Getenv("APKC_TERMUX_BOOTSTRAP_ZIP_OUT"); output != "" {
		if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
			t.Fatalf("crear directorio para el ZIP bootstrap de Termux: %v", err)
		}
		if err := os.WriteFile(output, zipBytes, 0o600); err != nil {
			t.Fatalf("exportar el ZIP bootstrap producido por JNI: %v", err)
		}
	}
	archivoZip, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("el byte[] devuelto por el DSO no es el ZIP real del bootstrap: %v", err)
	}
	const scriptBootstrap = "etc/termux/bootstrap/termux-bootstrap-second-stage.sh"
	var fuenteBootstrap []byte
	for _, entrada := range archivoZip.File {
		if entrada.Name != scriptBootstrap {
			continue
		}
		archivo, err := entrada.Open()
		if err != nil {
			t.Fatalf("abrir %s del ZIP del DSO: %v", scriptBootstrap, err)
		}
		fuenteBootstrap, err = io.ReadAll(archivo)
		cierreErr := archivo.Close()
		if err != nil {
			t.Fatalf("leer %s del ZIP del DSO: %v", scriptBootstrap, err)
		}
		if cierreErr != nil {
			t.Fatalf("cerrar %s del ZIP del DSO: %v", scriptBootstrap, cierreErr)
		}
		break
	}
	if fuenteBootstrap == nil {
		t.Fatalf("el ZIP real de Termux no contiene %q", scriptBootstrap)
	}
	if !bytes.Contains(fuenteBootstrap, []byte("\"$script_path\" configure")) {
		t.Fatal("el script bootstrap ya no invoca directamente el path del postinst con el argumento configure")
	}
	const nanoPostinstZIPPath = "var/lib/dpkg/info/nano.postinst"
	var nanoPostinst []byte
	for _, entrada := range archivoZip.File {
		if entrada.Name != nanoPostinstZIPPath {
			continue
		}
		archivo, err := entrada.Open()
		if err != nil {
			t.Fatalf("abrir %s del ZIP del DSO: %v", nanoPostinstZIPPath, err)
		}
		nanoPostinst, err = io.ReadAll(io.LimitReader(archivo, nativearm64.MaxVirtualShellSourceBytes+1))
		cierreErr := archivo.Close()
		if err != nil {
			t.Fatalf("leer %s del ZIP del DSO: %v", nanoPostinstZIPPath, err)
		}
		if cierreErr != nil {
			t.Fatalf("cerrar %s del ZIP del DSO: %v", nanoPostinstZIPPath, cierreErr)
		}
		break
	}
	if nanoPostinst == nil || len(nanoPostinst) > nativearm64.MaxVirtualShellSourceBytes {
		t.Fatalf("el ZIP real no contiene %s como script acotado", nanoPostinstZIPPath)
	}
	primeraLinea := strings.SplitN(string(nanoPostinst), "\n", 2)[0]
	if !strings.HasPrefix(primeraLinea, "#!") {
		t.Fatalf("shebang de %s = %q; se esperaba un script interpretable", nanoPostinstZIPPath, primeraLinea)
	}
	sumaNano := sha256.Sum256(nanoPostinst)
	if len(nanoPostinst) != 338 || hex.EncodeToString(sumaNano[:]) != "43d8fc7d41a65081057c8daa9445109eb30390c73fa554a6f6419ade0f127c76" {
		t.Fatalf("la fixture %s cambió: size=%d sha256=%x", nanoPostinstZIPPath, len(nanoPostinst), sumaNano)
	}
	lineasNano := strings.Split(string(nanoPostinst), "\n")
	if len(lineasNano) > 3 {
		lineasNano = lineasNano[:3]
	}
	t.Logf("postinst real del ZIP: path=%s size=%d sha256=%x shebang=%q primeras líneas=%q; bootstrap lo invoca directamente como \"$script_path\" configure",
		nanoPostinstZIPPath, len(nanoPostinst), sumaNano, primeraLinea, strings.Join(lineasNano, " | "))
	const alternativesZIPPath = "bin/update-alternatives"
	var alternativesEntry *zip.File
	for _, entrada := range archivoZip.File {
		if entrada.Name == alternativesZIPPath {
			alternativesEntry = entrada
			break
		}
	}
	if alternativesEntry == nil {
		t.Fatalf("el ZIP real de Termux no contiene %s", alternativesZIPPath)
	}
	archivoAlternatives, err := alternativesEntry.Open()
	if err != nil {
		t.Fatalf("abrir %s del ZIP: %v", alternativesZIPPath, err)
	}
	contenidoAlternatives, err := io.ReadAll(io.LimitReader(archivoAlternatives, nativearm64.MaxVirtualShellSourceBytes+1))
	cierreAlternatives := archivoAlternatives.Close()
	if err != nil || cierreAlternatives != nil {
		t.Fatalf("leer %s del ZIP: read=%v close=%v", alternativesZIPPath, err, cierreAlternatives)
	}
	if len(contenidoAlternatives) > nativearm64.MaxVirtualShellSourceBytes {
		t.Fatalf("%s excede el límite de inspección (%d bytes)", alternativesZIPPath, len(contenidoAlternatives))
	}
	if output := os.Getenv("APKC_TERMUX_UPDATE_ALTERNATIVES_OUT"); output != "" {
		if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
			t.Fatalf("crear directorio para la fixture %s: %v", output, err)
		}
		if err := os.WriteFile(output, contenidoAlternatives, 0o700); err != nil {
			t.Fatalf("exportar %s del ZIP JNI para inspección ELF: %v", alternativesZIPPath, err)
		}
	}
	primerasAlternatives := contenidoAlternatives
	if len(primerasAlternatives) > 16 {
		primerasAlternatives = primerasAlternatives[:16]
	}
	tipoAlternatives := "no-shebang"
	if bytes.HasPrefix(primerasAlternatives, []byte("#!")) {
		tipoAlternatives = "script"
	} else if bytes.HasPrefix(contenidoAlternatives, []byte{0x7f, 'E', 'L', 'F'}) {
		tipoAlternatives = "ELF"
	}
	sumaAlternatives := sha256.Sum256(contenidoAlternatives)
	if len(contenidoAlternatives) != 42_480 || alternativesEntry.Mode().Perm() != 0700 || tipoAlternatives != "ELF" ||
		hex.EncodeToString(sumaAlternatives[:]) != "48f05e7daa2a947e063bdc6d478eede77619ac7d5aa2114c5bc92cf9c04d43ce" {
		t.Fatalf("la fixture %s cambió: size=%d mode=%#o type=%s sha256=%x", alternativesZIPPath,
			len(contenidoAlternatives), alternativesEntry.Mode().Perm(), tipoAlternatives, sumaAlternatives)
	}
	metadataAlternatives := "header=" + hex.EncodeToString(primerasAlternatives)
	if tipoAlternatives == "script" {
		lineEnd := bytes.IndexByte(contenidoAlternatives, '\n')
		if lineEnd < 0 || lineEnd > 256 {
			lineEnd = min(len(contenidoAlternatives), 256)
		}
		metadataAlternatives = "shebang=" + strconv.Quote(string(contenidoAlternatives[:lineEnd]))
	}
	t.Logf("ejecutable Termux desde ZIP: path=%s size=%d mode=%#o tipo=%s sha256=%x %s",
		alternativesZIPPath, len(contenidoAlternatives), alternativesEntry.Mode(), tipoAlternatives,
		sumaAlternatives, metadataAlternatives)
	if len(fuenteBootstrap) != 17_225 {
		t.Fatalf("el script bootstrap tiene %d bytes; se esperaban los 17,225 bytes de la fixture oficial", len(fuenteBootstrap))
	}
	ast, err := nativearm64.ParseVirtualShellScript(fuenteBootstrap, scriptBootstrap)
	if err != nil {
		t.Fatalf("analizar el script bootstrap obtenido por getZip JNI: %v", err)
	}
	if ast.Statements != 230 || ast.Nodes != 1_540 {
		t.Fatalf("AST del bootstrap Termux = %d sentencias / %d nodos; se esperaban 230 / 1,540",
			ast.Statements, ast.Nodes)
	}
	entradas := map[string]bool{}
	for _, entrada := range archivoZip.File {
		entradas[entrada.Name] = true
	}
	for _, nombre := range []string{"bin/bash", "bin/pkg", "SYMLINKS.txt"} {
		if !entradas[nombre] {
			t.Errorf("el bootstrap real no contiene %q", nombre)
		}
	}
	t.Logf("Termux cargó libtermux-bootstrap.so ARM64 en Go, ejecutó su export JNI getZip y devolvió %d bytes ZIP con %d entradas; el parser aceptó %d bytes del script (%d sentencias, %d nodos)",
		len(zipBytes), len(archivoZip.File), len(fuenteBootstrap), ast.Statements, ast.Nodes)
}

// TestNewPipeSinErrorDeHashCodeNulo cierra el corte observado en la corrida real: una cadena
// nula que Okio consulta por hashCode abortaba la ejecución con «sobre un objeto nulo». El
// stub devuelve el cero y lo declara en avisos, así que la app sigue y el modelo se publica.
func TestNewPipeSinErrorDeHashCodeNulo(t *testing.T) {
	apk := apkRealDeFidelidad(t, "org.schabi.newpipe_1017.apk")
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview de NewPipe falló: %v", err)
	}
	// Sin el stub la corrida se cortaba en 4861 pasos con este error exacto. Con él, la app
	// sigue hasta el siguiente corte conocido (Object.AZ), así que se exige avance, no ausencia
	// total de error: la lista de avisos está acotada a 25 y el de esta aproximación se descarta.
	if strings.Contains(m.Ejecucion.Error, "java.lang.String.hashCode sobre un objeto nulo") {
		t.Errorf("sigue el corte en String.hashCode: %s", m.Ejecucion.Error)
	}
	if m.Ejecucion.Pasos <= 4861 {
		t.Errorf("NewPipe no avanzó del corte de String.hashCode: %d pasos", m.Ejecucion.Pasos)
	}
}

// TestNewPipeSinErrorDeAZ cierra el siguiente corte del banco: el method_id ofuscado "AZ" es
// toString en el dex crudo. Al canonicalizarlo por proto, StringBuilder.AZ devuelve su cadena y
// la ejecución pasa de 5453 a 5457 pasos; el corte siguiente ya es una excepción de la app.
func TestNewPipeSinErrorDeAZ(t *testing.T) {
	apk := apkRealDeFidelidad(t, "org.schabi.newpipe_1017.apk")
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview de NewPipe falló: %v", err)
	}
	if strings.Contains(m.Ejecucion.Error, "Object.AZ sobre un objeto nulo") ||
		strings.Contains(m.Ejecucion.Error, "Object.toString sobre un objeto nulo") {
		t.Errorf("sigue el corte en AZ/toString: %s", m.Ejecucion.Error)
	}
	if m.Ejecucion.Pasos < 5453 {
		t.Errorf("NewPipe retrocedió respecto al corte de AZ: %d pasos", m.Ejecucion.Pasos)
	}
}

// TestNewPipeSinErrorDePerformRestore cierra el corte del lifecycle: `Enum.compareTo` compara los
// ordinales reales, por lo que el guardián de `performRestore` ya no lanza «owner is Lifecycle$State».
// Queda como frontera declarada el siguiente corte (Iterator.hasNext sobre un objeto nulo).
func TestNewPipeSinErrorDePerformRestore(t *testing.T) {
	apk := apkRealDeFidelidad(t, "org.schabi.newpipe_1017.apk")
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview de NewPipe falló: %v", err)
	}
	if strings.Contains(m.Ejecucion.Error, "performRestore cannot be called") {
		t.Errorf("sigue el corte de performRestore: %s", m.Ejecucion.Error)
	}
}

// TestNewPipeSinErrorDeIteradorSet cierra el corte del conjunto concurrente: el `iterator()` de un
// CopyOnWriteArraySet ahora entrega un cursor vacío y la ejecución avanza más allá de 5457 pasos.
func TestNewPipeSinErrorDeIteradorSet(t *testing.T) {
	apk := apkRealDeFidelidad(t, "org.schabi.newpipe_1017.apk")
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview de NewPipe falló: %v", err)
	}
	if strings.Contains(m.Ejecucion.Error, "Iterator.hasNext sobre un objeto nulo") {
		t.Errorf("sigue el corte en el iterador del conjunto: %s", m.Ejecucion.Error)
	}
	if m.Ejecucion.Pasos <= 5457 {
		t.Errorf("NewPipe no avanzó del corte del iterador: %d pasos", m.Ejecucion.Pasos)
	}
}

func TestFidelidadIconosNewPipe(t *testing.T) {
	apk := apkRealDeFidelidad(t, "org.schabi.newpipe_1017.apk")
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview de NewPipe falló: %v", err)
	}
	compruebaIconoReal(t, m, "0x7f100000", "mipmap/ic_launcher")
	if len(m.Ejecucion.Recursos) != 0 {
		t.Errorf("NewPipe publicó drawables que no pidió: %+v", m.Ejecucion.Recursos)
	}
}

// imagenDeCuatroColores dibuja un bitmap cuadrado con cuatro cuadrantes: rojo arriba a la
// izquierda, verde arriba a la derecha, azul abajo a la izquierda y blanco abajo a la derecha.
// Las cuatro esquinas distinguen una imagen muestreada por completo de un recorte de esquina.
func imagenDeCuatroColores(lado int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, lado, lado))
	mitad := lado / 2
	for y := 0; y < lado; y++ {
		for x := 0; x < lado; x++ {
			switch {
			case x < mitad && y < mitad:
				img.Set(x, y, color.RGBA{R: 0xff, A: 0xff})
			case x >= mitad && y < mitad:
				img.Set(x, y, color.RGBA{G: 0xff, A: 0xff})
			case x < mitad && y >= mitad:
				img.Set(x, y, color.RGBA{B: 0xff, A: 0xff})
			default:
				img.Set(x, y, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
			}
		}
	}
	return img
}

// jpegDeImagen y pngDeImagen codifican el mismo bitmap en los dos formatos que el emulador lee.
func jpegDeImagen(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	if err := jpeg.Encode(buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("el JPEG de prueba: %v", err)
	}
	return buf.Bytes()
}

func pngDeImagen(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		t.Fatalf("el PNG de prueba: %v", err)
	}
	return buf.Bytes()
}

// apkConDrawableDePrueba reusa el layout y la tabla de la fidelidad visual con un solo drawable,
// cuyo nombre y bytes se eligen en cada caso. El nombre se cambia en la tabla, no solo en el zip,
// porque es la tabla la que resuelve la ruta del recurso.
func apkConDrawableDePrueba(t *testing.T, nombre string, datos []byte) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoDelStudio())
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutVisual())
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	tabla := tablaVisual()
	tabla.global = append([]string(nil), tabla.global...)
	tabla.global[1] = "res/drawable/" + nombre
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml":    manifiesto,
		"resources.arsc":         arsc,
		"res/layout/main.xml":    layout,
		"res/drawable/" + nombre: datos,
	})
}

// apkConSelectorFondoDePrueba conecta un selector XML al fondo del TextView y deja un item
// pressed antes del fallback, para verificar que el preview no confunde estados con el default.
func apkConSelectorFondoDePrueba(t *testing.T, conDefault bool) []byte {
	t.Helper()
	shape := func(color uint32) *elementoEscribir {
		return &elementoEscribir{nombre: "shape", hijos: []*elementoEscribir{{
			nombre: "solid",
			attrs: []atributoEscribir{{ns: "android", nombre: "color", id: 0x010101a5,
				tipo: tipoColor, datos: color}},
		}}}
	}
	hijos := []*elementoEscribir{{
		nombre: "item",
		attrs: []atributoEscribir{{ns: "android", nombre: "state_pressed", id: 0x010100a7,
			tipo: tipoBooleano, datos: 1}},
		hijos: []*elementoEscribir{shape(0xffff0000)},
	}}
	if conDefault {
		hijos = append(hijos, &elementoEscribir{nombre: "item", hijos: []*elementoEscribir{shape(0xff00ff00)}})
	}
	selector := documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{nombre: "selector", hijos: hijos},
	}
	return apkConDrawableFondoXMLDePrueba(t, selector)
}

func apkConDrawableFondoXMLDePrueba(t *testing.T, fondo documentoAXML) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoDelStudio())
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout := layoutVisual()
	layout.raiz.hijos[1].attrs = append(layout.raiz.hijos[1].attrs,
		atributoEscribir{ns: "android", nombre: "background", id: idVistaBackground,
			tipo: tipoReferencia, datos: 0x7f020000})
	layoutBytes, err := escribeAXML(layout)
	if err != nil {
		t.Fatalf("el layout con background XML: %v", err)
	}
	drawable, err := escribeAXML(fondo)
	if err != nil {
		t.Fatalf("el drawable XML: %v", err)
	}
	tabla := tablaVisual()
	tabla.global = append([]string(nil), tabla.global...)
	tabla.global[1] = "res/drawable/fondo.xml"
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatalf("la tabla del drawable XML: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml":    manifiesto,
		"resources.arsc":         arsc,
		"res/layout/main.xml":    layoutBytes,
		"res/drawable/fondo.xml": drawable,
	})
}

// imagenDelJSONDePrueba pasa el apk por el preview y devuelve el nodo `imagen` del ImageView del
// layout de la fidelidad visual. Es el JSON que consume la pestaña, no el struct de Go.
func imagenDelJSONDePrueba(t *testing.T, apk []byte) (map[string]any, bool) {
	t.Helper()
	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatalf("el apk de la prueba no se deja leer: %v", err)
	}
	salida, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("el modelo no se serializa: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(salida, &doc); err != nil {
		t.Fatalf("el JSON del modelo no se relee: %v", err)
	}
	hijos := doc["raiz"].(map[string]any)["hijos"].([]any)
	imageView := hijos[2].(map[string]any)
	if imageView["tipo"] != "ImageView" {
		t.Fatalf("el tercer hijo no es el ImageView: %v", imageView["tipo"])
	}
	img, hay := imageView["imagen"].(map[string]any)
	return img, hay
}

// canalesDePixel lee `#rrggbbaa` como cuatro bytes.
func canalesDePixel(t *testing.T, pixel string) [4]uint32 {
	t.Helper()
	if len(pixel) != 9 || pixel[0] != '#' {
		t.Fatalf("el píxel no tiene forma de #rrggbbaa: %q", pixel)
	}
	var salida [4]uint32
	for i := 0; i < 4; i++ {
		v, err := strconv.ParseUint(pixel[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatalf("el píxel %q no se lee: %v", pixel, err)
		}
		salida[i] = uint32(v)
	}
	return salida
}

// colorCercano tolera el error de cuantización del JPEG, que no es byte a byte como el PNG.
func colorCercano(t *testing.T, etiqueta, pixel string, esperado [4]uint32, tolerancia uint32) {
	t.Helper()
	obtenido := canalesDePixel(t, pixel)
	for i := range esperado {
		if obtenido[i] > esperado[i]+tolerancia || esperado[i] > obtenido[i]+tolerancia {
			t.Errorf("%s: el canal %d vale %d y se esperaba %d con tolerancia %d en %q",
				etiqueta, i, obtenido[i], esperado[i], tolerancia, pixel)
		}
	}
}

// TestElPreviewDecodificaJPEGYWebP comprueba que el formato se decide por los bytes del drawable:
// PNG y JPEG publican `imagen` con su tamaño intrínseco y sus píxeles, el JPEG aunque se llame .png;
// WebP no publica imagen y deja una nota que nombra la frontera. También falsifica el reescalado a
// 64x64 de la rejilla con una imagen de 302x302: las cuatro esquinas siguen siendo las del bitmap.
func TestElPreviewDecodificaJPEGYWebP(t *testing.T) {
	chico := imagenDeCuatroColores(2)
	jpgChico := jpegDeImagen(t, chico)
	// Un contenedor WebP mínimo: basta para que se reconozca la firma sin inventar un decodificador.
	webp := append(append([]byte("RIFF\x00\x00\x00\x00WEBP"), 'V', 'P', '8', ' '), make([]byte, 8)...)

	casos := []struct {
		etiqueta   string
		archivo    string
		datos      []byte
		conImagen  bool
		colores    bool
		tolerancia uint32
	}{
		{"png", "foto.png", pngDeImagen(t, chico), true, true, 0},
		// El JPEG de 2x2 se cuantiza en un solo bloque de croma: los cuatro colores se vuelven grises.
		// Su color se comprueba en la imagen grande; aquí basta con que decode con sus cuatro píxeles.
		{"jpg", "foto.jpg", jpgChico, true, false, 0},
		{"jpg con nombre de png", "foto.png", jpgChico, true, false, 0},
		{"webp", "foto.webp", webp, false, false, 0},
	}
	for _, caso := range casos {
		t.Run(caso.etiqueta, func(t *testing.T) {
			img, hay := imagenDelJSONDePrueba(t, apkConDrawableDePrueba(t, caso.archivo, caso.datos))
			if hay != caso.conImagen {
				t.Fatalf("¿imagen en el JSON? %t: se esperaba %t; nodo=%v", hay, caso.conImagen, img)
			}
			if !hay {
				return
			}
			if img["ancho"].(float64) != 2 || img["alto"].(float64) != 2 {
				t.Errorf("el bitmap mide %vx%v y son 2x2", img["ancho"], img["alto"])
			}
			pixeles, ok := img["pixeles"].([]any)
			if !ok || len(pixeles) != 4 {
				t.Fatalf("los píxeles son %v: se esperaban cuatro", img["pixeles"])
			}
			if caso.colores {
				colorCercano(t, "rojo", pixeles[0].(string), [4]uint32{0xff, 0, 0, 0xff}, caso.tolerancia)
				colorCercano(t, "verde", pixeles[1].(string), [4]uint32{0, 0xff, 0, 0xff}, caso.tolerancia)
				colorCercano(t, "azul", pixeles[2].(string), [4]uint32{0, 0, 0xff, 0xff}, caso.tolerancia)
				colorCercano(t, "blanco", pixeles[3].(string), [4]uint32{0xff, 0xff, 0xff, 0xff}, caso.tolerancia)
			} else {
				for i, pixel := range pixeles {
					if canalesDePixel(t, pixel.(string))[3] != 0xff {
						t.Errorf("el píxel %d del JPEG salió sin alfa opaco: %v", i, pixel)
					}
				}
			}
		})
	}

	_, nota := decodificaDrawable(webp)
	if nota == nil || !strings.Contains(nota.Error(), "WebP") {
		t.Errorf("la nota de la frontera WebP dice %v: debe nombrar WebP", nota)
	} else {
		t.Logf("frontera WebP: %s", nota)
	}

	grande := imagenDeCuatroColores(302)
	for _, caso := range []struct {
		etiqueta   string
		archivo    string
		datos      []byte
		tolerancia uint32
	}{
		{"reescalado png", "foto.png", pngDeImagen(t, grande), 0},
		{"reescalado jpg", "foto.jpg", jpegDeImagen(t, grande), 32},
	} {
		t.Run(caso.etiqueta, func(t *testing.T) {
			img, hay := imagenDelJSONDePrueba(t, apkConDrawableDePrueba(t, caso.archivo, caso.datos))
			if !hay {
				t.Fatal("el JSON no trae imagen")
			}
			if img["ancho"].(float64) != 302 || img["alto"].(float64) != 302 {
				t.Errorf("el tamaño intrínseco se perdió: %vx%v", img["ancho"], img["alto"])
			}
			pixeles, ok := img["pixeles"].([]any)
			if !ok {
				t.Fatalf("los píxeles son %v", img["pixeles"])
			}
			if len(pixeles) > pixelesDeImagenMaximos || len(pixeles) < 3000 {
				t.Fatalf("la rejilla tiene %d píxeles: debe caber en %d sin recortar",
					len(pixeles), pixelesDeImagenMaximos)
			}
			lado := int(math.Round(math.Sqrt(float64(len(pixeles)))))
			if lado*lado != len(pixeles) || lado > 64 {
				t.Fatalf("la rejilla no es cuadrada o excede 64: %d píxeles, lado %d", len(pixeles), lado)
			}
			colorCercano(t, "esquina superior izquierda", pixeles[0].(string), [4]uint32{0xff, 0, 0, 0xff}, caso.tolerancia)
			colorCercano(t, "esquina superior derecha", pixeles[lado-1].(string), [4]uint32{0, 0xff, 0, 0xff}, caso.tolerancia)
			colorCercano(t, "esquina inferior izquierda", pixeles[(lado-1)*lado].(string), [4]uint32{0, 0, 0xff, 0xff}, caso.tolerancia)
			colorCercano(t, "esquina inferior derecha", pixeles[len(pixeles)-1].(string), [4]uint32{0xff, 0xff, 0xff, 0xff}, caso.tolerancia)
		})
	}
}

func TestDimensionesMuestreoImagenRespetanElPresupuesto(t *testing.T) {
	for _, caso := range []struct {
		ancho, alto int
	}{
		{1, 1}, {10000, 1}, {1, 10000}, {10000, 10000}, {10000, 100},
	} {
		ancho, alto := dimensionesMuestreoImagen(caso.ancho, caso.alto)
		if ancho < 1 || alto < 1 || ancho > caso.ancho || alto > caso.alto ||
			uint64(ancho)*uint64(alto) > uint64(pixelesDeImagenMaximos) {
			t.Errorf("%dx%d produjo una cuadrícula no acotada %dx%d", caso.ancho, caso.alto, ancho, alto)
		}
	}
	if ancho, alto := dimensionesMuestreoImagen(10000, 1); ancho != pixelesDeImagenMaximos || alto != 1 {
		t.Fatalf("panorama 10000x1 produjo %dx%d, debe conservarse dentro del tope", ancho, alto)
	}
}

func TestImageViewReemplazoVacioLimpiaImagenDelLayout(t *testing.T) {
	for _, caso := range []struct {
		nombre, proto string
		valor         any
	}{
		{nombre: "setImageBitmap null", proto: "(Landroid/graphics/Bitmap;)V", valor: nil},
		{nombre: "setImageResource 0", proto: "(I)V", valor: int32(0)},
		{nombre: "setImageDrawable opaco", proto: "(Landroid/graphics/drawable/Drawable;)V",
			valor: &objetoDalvik{clase: "Landroid/graphics/drawable/Drawable;"}},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			const id = uint32(0x7f030000)
			vista := &objetoDalvik{clase: "Landroid/widget/ImageView;", id: id}
			m := &maquinaDalvik{recursos: map[*objetoDalvik]uint32{vista: 0x7f020000}}
			nombre := "setImageDrawable"
			candidatos := []string{"Landroid/widget/ImageView;"}
			if strings.HasPrefix(caso.nombre, "setImageBitmap") {
				nombre = "setImageBitmap"
			} else if strings.HasPrefix(caso.nombre, "setImageResource") {
				nombre = "setImageResource"
			}
			_, atendido, err := m.intentaStub(candidatos, nombre, caso.proto, []any{caso.valor}, vista)
			if err != nil || !atendido {
				t.Fatalf("%s atendido=%t, error=%v", nombre, atendido, err)
			}
			recursos := m.recursosDeVista()
			if len(recursos) != 1 || recursos[0].IDRef != "0x7f030000" ||
				!recursos[0].ReemplazaImagen || recursos[0].Recurso != "" || recursos[0].Imagen != nil {
				t.Fatalf("estado vacío de imagen=%+v", recursos)
			}
			raiz := &nodoVista{IDRef: "0x7f030000", Recurso: "0x7f020000", srcRef: 0x7f020000,
				Imagen:      &imagenVista{Ancho: 2, Alto: 2, Pixeles: []string{"#ff0000ff"}},
				imagenAncho: 2, imagenAlto: 2}
			ejecucion := &resultadoEjecucion{Recursos: recursos}
			anotaRecursos(raiz, ejecucion)
			anotaImagenes(raiz, ejecucion)
			if raiz.Imagen != nil || raiz.Recurso != "" || raiz.srcRef != 0 || raiz.imagenAncho != 0 || raiz.imagenAlto != 0 {
				t.Fatalf("sobrevivió la imagen declarada en XML: %+v", raiz)
			}
		})
	}
}

func TestPreviewPublicaShapePredeterminadoDeSelectorXML(t *testing.T) {
	for _, caso := range []struct {
		name       string
		conDefault bool
		expected   string
	}{
		{name: "publica item default", conDefault: true, expected: "#00ff00"},
		{name: "no elige item pressed si falta default", conDefault: false, expected: ""},
	} {
		t.Run(caso.name, func(t *testing.T) {
			modelo, err := modeloVistaDeAPK(apkConSelectorFondoDePrueba(t, caso.conDefault), "")
			if err != nil {
				t.Fatalf("el apk del selector no se dejó leer: %v", err)
			}
			if len(modelo.Raiz.Hijos) < 2 || modelo.Raiz.Hijos[1].Fondo != caso.expected {
				t.Fatalf("el fondo del TextView es %q; se esperaba %q", modelo.Raiz.Hijos[1].Fondo, caso.expected)
			}
			jsonModelo, err := json.Marshal(modelo)
			if err != nil {
				t.Fatalf("el modelo no se serializó: %v", err)
			}
			var salida map[string]any
			if err := json.Unmarshal(jsonModelo, &salida); err != nil {
				t.Fatalf("el JSON no se releyó: %v", err)
			}
			raiz := salida["raiz"].(map[string]any)
			hijos := raiz["hijos"].([]any)
			fondo, publicado := hijos[1].(map[string]any)["fondo"]
			if caso.expected == "" && publicado {
				t.Errorf("el JSON publica fondo=%v sin item default compatible", fondo)
			} else if caso.expected != "" && fondo != caso.expected {
				t.Errorf("el JSON publica fondo=%v; se esperaba %q", fondo, caso.expected)
			}
		})
	}
	t.Run("conserva shape en la raíz", func(t *testing.T) {
		documento := documentoAXML{
			ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
			utf8: true,
			raiz: &elementoEscribir{nombre: "shape", hijos: []*elementoEscribir{{
				nombre: "solid",
				attrs: []atributoEscribir{{ns: "android", nombre: "color", id: 0x010101a5,
					tipo: tipoColor, datos: 0xff123456}},
			}}},
		}
		modelo, err := modeloVistaDeAPK(apkConDrawableFondoXMLDePrueba(t, documento), "")
		if err != nil {
			t.Fatalf("el apk del shape raíz no se dejó leer: %v", err)
		}
		if fondo := modelo.Raiz.Hijos[1].Fondo; fondo != "#123456" {
			t.Errorf("el fondo del shape raíz es %q y se esperaba #123456", fondo)
		}
	})
}

// D20 actual corpus validation: intentionally opt-in because the original APK is not redistributed.
func TestD20SolitaireOriginal(t *testing.T) {
	ruta := os.Getenv("APKC_SOLITAIRE_APK")
	if ruta == "" {
		t.Skip("set APKC_SOLITAIRE_APK to the original APK")
	}
	data, e := os.ReadFile(ruta)
	if e != nil {
		t.Fatal(e)
	}
	s, e := nuevaSesionPreview(data, "", "")
	if e != nil {
		t.Fatal(e)
	}
	model, e := s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	if model.Ejecucion.Error != "" {
		t.Fatal(model.Ejecucion.Error)
	}
	var nodes []*nodoVista
	var visit func(*nodoVista)
	visit = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Tipo == "ImageView" && strings.HasPrefix(n.IDRef, "vista-dinamica-") && n.Imagen != nil && n.Oyente {
			nodes = append(nodes, n)
		}
		for _, h := range n.Hijos {
			visit(h)
		}
	}
	visit(model.Raiz)
	if len(nodes) != 17 {
		t.Fatalf("expected 17 actual game tiles, got %d", len(nodes))
	}
	unique := map[string]bool{}
	for _, n := range nodes {
		unique[strings.Join(n.Imagen.Pixeles, ",")] = true
	}
	if len(unique) != 17 {
		t.Fatalf("expected 17 distinct bitmap contents; got %d", len(unique))
	}
	t.Logf("17 tiles; %d DEX steps; first %+v", model.Ejecucion.Pasos, nodes[0].Rect)
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: nodes[0].IDRef}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("after tap: activity=%s, error=%s, nodes=%d, steps=%d, warnings=%v", model.Actividad, model.Ejecucion.Error, model.Nodos, model.Ejecucion.Pasos, model.Ejecucion.Avisos)
	for id, v := range s.m.vistas {
		if obs, _ := v.campos["vista.viewTreeObserver"].(*objetoDalvik); obs != nil {
			t.Logf("layout observer %08x class=%s geometry=%dx%d dispatched=%v listeners=%d children=%d", id, v.clase, v.anchoVista, v.altoVista, obs.campos["layout.dispatchedD20"], len(obs.lista), len(v.hijosCodigo))
		}
	}
	for id, children := range s.m.contenedores {
		if len(children) > 0 {
			t.Logf("container %08x children=%d", id, len(children))
		}
	}
	if !strings.HasSuffix(model.Actividad, "GameManager") {
		t.Fatalf("GameManager not reached: %s", model.Actividad)
	}
	if model.Ejecucion.Error != "" {
		t.Fatal(model.Ejecucion.Error)
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "500"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil || model.Ejecucion.Error != "" {
		t.Fatalf("deal: %v / %v", e, model.Ejecucion.Error)
	}
	t.Logf("deal: %d DEX steps, %d nodes clock %d pending %v", model.Ejecucion.Pasos, model.Nodos, model.Ejecucion.Reloj, model.Ejecucion.RelojPendiente)
	var cards []*nodoVista
	var board func(*nodoVista)
	board = func(n *nodoVista) {
		if n == nil {
			return
		}
		if strings.HasPrefix(n.IDRef, "vista-dinamica-") && n.Tipo == "ImageView" && n.Visible && n.Imagen != nil && n.Rect.Ancho > 0 && n.Rect.Alto > 0 {
			cards = append(cards, n)
		}
		for _, h := range n.Hijos {
			board(h)
		}
	}
	board(model.Raiz)
	if len(cards) < 52 {
		t.Fatalf("expected real card bitmap views after scheduled deal, got %d", len(cards))
	}
	t.Logf("%d measured bitmap views; overlapping deck is not a playable board", len(cards))
	before := model.Ejecucion.Pasos
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: cards[len(cards)-1].IDRef}); e != nil {
		t.Fatal(e)
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "1000"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	if model.Ejecucion.Error != "" || model.Ejecucion.Pasos <= before {
		t.Fatalf("deck event: steps=%d error=%s", model.Ejecucion.Pasos, model.Ejecucion.Error)
	}
	t.Logf("deck tap dispatch: %d steps; not a verified card movement", model.Ejecucion.Pasos)
}

// Run original APK (unmodified) and verify actual bitmap views leave the deck.
func TestD21SolitaireDeck(t *testing.T) {
	ruta := os.Getenv("APKC_SOLITAIRE_APK")
	if ruta == "" {
		t.Skip("original Solitaire APK unavailable")
	}
	data, e := os.ReadFile(ruta)
	if e != nil {
		t.Fatal(e)
	}
	s, e := nuevaSesionPreview(data, "", "")
	if e != nil {
		t.Fatal(e)
	}
	model, e := s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	var tiles []*nodoVista
	var visit func(*nodoVista)
	visit = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Tipo == "ImageView" && n.Oyente && n.Imagen != nil && strings.HasPrefix(n.IDRef, "vista-dinamica-") {
			tiles = append(tiles, n)
		}
		for _, h := range n.Hijos {
			visit(h)
		}
	}
	visit(model.Raiz)
	if len(tiles) != 17 {
		t.Fatalf("tiles=%d", len(tiles))
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: tiles[0].IDRef}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	for _, delay := range []string{"500", "1000", "3000"} {
		if e = s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: delay}); e != nil {
			t.Fatal(e)
		}
		s.actualizaRes()
		model, e = s.modeloConResultado()
		if e != nil {
			t.Fatal(e)
		}
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasSuffix(model.Actividad, "GameManager") || model.Ejecucion.Error != "" {
		t.Fatalf("activity=%s error=%s", model.Actividad, model.Ejecucion.Error)
	}
	type point struct{ x, y int }
	scan := func(root *nodoVista) (map[string]point, map[point]int, map[point]string) {
		coords := map[string]point{}
		hist := map[point]int{}
		top := map[point]string{}
		var walk func(*nodoVista)
		walk = func(n *nodoVista) {
			if n == nil {
				return
			}
			if n.Tipo == "ImageView" && n.Imagen != nil && strings.HasPrefix(n.IDRef, "vista-dinamica-") {
				p := point{n.Rect.X, n.Rect.Y}
				coords[n.IDRef] = p
				hist[p]++
				if n.Visible && n.Oyente {
					top[p] = n.IDRef
				}
			}
			for _, h := range n.Hijos {
				walk(h)
			}
		}
		walk(root)
		return coords, hist, top
	}
	// Inspect the original game's actual card lists, not synthetic view paths, which can
	// change when Android bringToFront reorders sibling views.
	piles := func() [][]any {
		t.Helper()
		cl := s.m.prog.clases["Lde/tobiasbielefeld/solitaire/b;"]
		arr, ok := cl.estaticos["Lde/tobiasbielefeld/solitaire/b;.f"].(*arregloDalvik)
		if !ok || arr == nil {
			t.Fatal("original pile array absent")
		}
		var out [][]any
		for _, item := range arr.datos {
			p, ok := item.(*objetoDalvik)
			if !ok || p == nil {
				t.Fatal("original pile absent")
			}
			l, ok := p.campos["Lde/tobiasbielefeld/solitaire/classes/j;.u"].(*objetoDalvik)
			if !ok || l == nil {
				t.Fatal("original pile list absent")
			}
			out = append(out, append([]any(nil), l.lista...))
		}
		return out
	}
	counts := func(p [][]any) []int {
		n := make([]int, len(p))
		for i, l := range p {
			n[i] = len(l)
		}
		return n
	}
	checkCards := func(p [][]any) {
		t.Helper()
		seen := map[any]bool{}
		ids := map[int32]bool{}
		for _, l := range p {
			for _, v := range l {
				c, ok := v.(*objetoDalvik)
				if !ok || c == nil || seen[c] {
					t.Fatalf("duplicate/missing original card: %v", v)
				}
				seen[c] = true
				id, err := aInt32(c.campos["Lde/tobiasbielefeld/solitaire/classes/a;.i"])
				if err != nil || id < 0 || id >= 52 || ids[id] {
					t.Fatalf("duplicate or invalid card id %d: %v", id, err)
				}
				ids[id] = true
			}
		}
		if len(seen) != 52 {
			t.Fatalf("original card total %d", len(seen))
		}
	}
	initialPiles := piles()
	t.Logf("original pile counts initial %v", counts(initialPiles))
	checkCards(initialPiles)
	if !slices.Equal(counts(initialPiles), []int{1, 1, 1, 1, 0, 48}) {
		t.Fatal("initial four columns incorrect")
	}
	before, hist, top := scan(model.Raiz)
	var deck point
	max := 0
	for p, n := range hist {
		if n > max {
			deck, max = p, n
		}
	}
	if max < 40 {
		t.Fatalf("initial deck=%d hist=%v", max, hist)
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: top[deck]}); e != nil {
		t.Fatal(e)
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "1000"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	if model.Ejecucion.Error != "" {
		t.Fatal(model.Ejecucion.Error)
	}
	dealtPiles := piles()
	t.Logf("original pile counts dealt %v", counts(dealtPiles))
	checkCards(dealtPiles)
	if !slices.Equal(counts(dealtPiles), []int{2, 2, 2, 2, 0, 44}) {
		t.Fatal("deal did not move one card to each column")
	}
	after, hist2, _ := scan(model.Raiz)
	moved := 0
	for id, p := range before {
		if q, ok := after[id]; ok && p == deck && q != deck {
			moved++
		}
	}
	if moved < 3 || hist2[deck] >= max {
		t.Fatalf("deck did not deal: moved=%d count=%d -> %d", moved, max, hist2[deck])
	}
	t.Logf("original Solitaire: %d card views moved out of deck, %d -> %d remaining, %d DEX steps", moved, max, hist2[deck], model.Ejecucion.Pasos)
	// The original GameManager timer and score callbacks must publish actual values.
	labels := map[string]string{}
	for _, c := range model.Ejecucion.Capturas {
		labels[c.ID] = c.Texto
	}
	for _, id := range []string{"id/mainTextViewTime", "id/mainTextViewScore"} {
		if labels[id] == "" || strings.Contains(labels[id], "null") {
			t.Fatalf("original label %s=%q", id, labels[id])
		}
		t.Logf("original label %s=%q", id, labels[id])
	}
	oldTime := labels["id/mainTextViewTime"]
	if e = s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "3000"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range model.Ejecucion.Capturas {
		if c.ID == "id/mainTextViewTime" {
			labels[c.ID] = c.Texto
		}
	}
	if labels["id/mainTextViewTime"] == oldTime {
		t.Fatalf("original timer did not advance: %q", oldTime)
	}
	t.Logf("original timer advanced: %q -> %q", oldTime, labels["id/mainTextViewTime"])
	// Load an original flip animator resource and verify the parser respects its float keyframes.
	a, e := s.m.loadScaleAnimatorD21(0x7f020001)
	if e != nil {
		t.Fatal(e)
	}
	cfg, ok := a.campos["animator.scaleD21"].(*scaleAnimationD21)
	if !ok || len(cfg.tracks) == 0 || cfg.duration <= 0 {
		t.Fatalf("animator=%+v", cfg)
	}
	tr := cfg.tracks[0]
	if tr.property != "scaleX" || tr.from != 1 || tr.to != 0 || tr.duration != 100 {
		t.Fatalf("unexpected original animator track: %+v", tr)
	}
	target := objDe("Landroid/widget/ImageView;")
	m := maquinaDeStubs()
	cfg.target = target
	if _, ok, e := m.scaleAnimatorCallD21(a, cfg, "start", "()V", nil); e != nil || !ok {
		t.Fatalf("start animator %v %v", ok, e)
	}
	if v := scaleViewD21(target, "scaleX", 50); v < .499 || v > .501 {
		t.Fatalf("midpoint %f", v)
	}
	for m.vence(100) {
	}
	if v := scaleViewD21(target, "scaleX", 100); v != 0 || cfg.running {
		t.Fatalf("finish %v running=%v", v, cfg.running)
	}
	t.Logf("original animator tracks=%+v duration=%d, midpoint and final scale verified", cfg.tracks, cfg.duration)
	var undo string
	var look func(*nodoVista)
	look = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.ID == "id/mainButtonUndo" && n.Oyente {
			undo = n.IDRef
		}
		for _, h := range n.Hijos {
			look(h)
		}
	}
	look(model.Raiz)
	if undo == "" {
		t.Fatal("original Undo missing")
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: undo}); e != nil {
		t.Fatal(e)
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "1000"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	_, hist3, _ := scan(model.Raiz)
	restored := piles()
	checkCards(restored)
	for i, p := range restored {
		if !slices.Equal(p, initialPiles[i]) {
			t.Fatalf("Undo did not restore actual pile %d and order", i)
		}
	}
	if len(hist3) != len(hist) {
		t.Fatalf("Undo visual histogram %v != %v", hist3, hist)
	}
	for k, v := range hist {
		if hist3[k] != v {
			t.Fatalf("Undo visual histogram %v != %v", hist3, hist)
		}
	}
	t.Logf("original Undo restored all 52 card identities and order: %v; visual deck %d -> %d -> %d", counts(restored), max, hist2[deck], hist3[deck])
	// Exercise the original listener on each legal discard/deal until the deck is exhausted.
	// The test chooses moves; only the APK mutates game state. No game rules are in the runtime.
	clickCard := func(card any, dest ...int) {
		t.Helper()
		v := card.(*objetoDalvik).campos["Lde/tobiasbielefeld/solitaire/classes/a;.d"]
		var id string
		var walk func(*nodoVista)
		walk = func(n *nodoVista) {
			if n == nil {
				return
			}
			if n.Visible && n.Oyente && s.m.vistaTablaD20(n.IDRef) == v {
				id = n.IDRef
			}
			for _, h := range n.Hijos {
				walk(h)
			}
		}
		walk(model.Raiz)
		if id == "" {
			t.Fatal("actual card view not clickable")
		}
		ev := eventoUsuario{Tipo: "pulsar", Dato: id}
		if len(dest) > 0 {
			arr := s.m.prog.clases["Lde/tobiasbielefeld/solitaire/b;"].estaticos["Lde/tobiasbielefeld/solitaire/b;.f"].(*arregloDalvik)
			target := arr.datos[dest[0]].(*objetoDalvik).campos["Lde/tobiasbielefeld/solitaire/classes/j;.t"].(*objetoDalvik)
			source := v.(*objetoDalvik)
			pos := func(o *objetoDalvik, a string) float32 {
				f, _, _ := s.m.viewGeometryD19(false, true, o, "get"+a, "()F", nil)
				n, _ := aFloat32(f)
				return n
			}
			dx := pos(target, "X") - pos(source, "X")
			dy := pos(target, "Y") - pos(source, "Y")
			ev = eventoUsuario{Tipo: "arrastrar", Dato: fmt.Sprintf("%s:%f:%f", id, dx, dy)}
		}
		if err := s.aplicaEvento(ev); err != nil {
			t.Fatal(err)
		}
		if err := s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "1000"}); err != nil {
			t.Fatal(err)
		}
		s.actualizaRes()
		model, e = s.modeloConResultado()
		if e != nil || model.Ejecucion.Error != "" {
			t.Fatalf("game click: %v, %v", e, model.Ejecucion.Error)
		}
	}
	topCard := func(p []any) any {
		if len(p) == 0 {
			return nil
		}
		return p[len(p)-1]
	}
	value := func(card any, key string) int32 {
		n, _ := aInt32(card.(*objetoDalvik).campos["Lde/tobiasbielefeld/solitaire/classes/a;."+key])
		return n
	}
	rank := func(card any) int32 {
		n := value(card, "g")
		if n == 1 {
			return 14
		}
		return n
	}
	// A fixed legal winning route for the deterministically shuffled original APK v71.
	// The test sends only input events and checks the actual DEX-owned lists after each event.
	moves := [][2]int{{2, 4}, {5, 5}, {3, 4}, {5, 5}, {3, 4}, {3, 4}, {5, 5}, {0, 4}, {3, 4}, {5, 5}, {1, 4}, {2, 4}, {2, 4}, {1, 4}, {3, 4}, {1, 3}, {1, 4}, {1, 4}, {2, 1}, {5, 5}, {5, 5}, {3, 4}, {5, 5}, {0, 4}, {0, 4}, {2, 4}, {0, 4}, {0, 4}, {3, 4}, {3, 4}, {5, 5}, {3, 4}, {3, 4}, {5, 5}, {2, 4}, {3, 4}, {0, 3}, {0, 4}, {3, 4}, {0, 3}, {0, 4}, {0, 4}, {3, 0}, {1, 3}, {1, 4}, {5, 5}, {1, 4}, {2, 4}, {2, 4}, {2, 4}, {2, 4}, {2, 4}, {0, 2}, {2, 4}, {0, 2}, {5, 5}, {0, 4}, {1, 0}, {0, 4}, {1, 0}, {1, 4}, {1, 4}, {0, 4}, {5, 5}, {3, 4}, {0, 4}, {2, 0}, {2, 4}, {2, 4}, {3, 2}, {2, 4}, {3, 2}, {1, 4}}
	deals, discards, transfers := 0, 0, 0
	for i, a := range moves {
		p := piles()
		checkCards(p)
		c := topCard(p[a[0]])
		if c == nil {
			t.Fatalf("move %d empty source %v", i, counts(p))
		}
		if a[0] == 5 {
			clickCard(c)
			deals++
		} else {
			clickCard(c, a[1])
			if a[1] == 4 {
				discards++
			} else {
				transfers++
			}
		}
		q := piles()
		checkCards(q)
		if a[0] == 5 {
			if len(q[5]) != len(p[5])-4 {
				t.Fatalf("move %d deal failed %v -> %v", i, counts(p), counts(q))
			}
		} else if len(q[a[0]]) != len(p[a[0]])-1 || len(q[a[1]]) != len(p[a[1]])+1 {
			t.Fatalf("move %d %v %d/%d failed %v -> %v", i, a, value(c, "f"), rank(c), counts(p), counts(q))
		}
	}
	q := piles()
	if !slices.Equal(counts(q), []int{1, 1, 1, 1, 48, 0}) {
		t.Fatalf("not won: %v", counts(q))
	}
	suits := map[int32]bool{}
	for i := 0; i < 4; i++ {
		if rank(q[i][0]) != 14 {
			t.Fatal("not ace")
		}
		suits[value(q[i][0], "f")] = true
	}
	if len(suits) != 4 || deals != 12 || discards != 48 || transfers != 13 {
		t.Fatal("winning state or counts wrong")
	}
	t.Logf("original winning state %v; %d deals, %d discards, %d transfers; all 52 identities conserved", counts(q), deals, discards, transfers)
}

func TestD213SolitaireMenu(t *testing.T) {
	ruta := os.Getenv("APKC_SOLITAIRE_APK")
	if ruta == "" {
		t.Skip("original Solitaire APK unavailable")
	}
	data, e := os.ReadFile(ruta)
	if e != nil {
		t.Fatal(e)
	}
	s, e := nuevaSesionPreview(data, "", "")
	if e != nil {
		t.Fatal(e)
	}
	model, e := s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	var tiles []*nodoVista
	var visit func(*nodoVista)
	visit = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Tipo == "ImageView" && n.Oyente && n.Imagen != nil && strings.HasPrefix(n.IDRef, "vista-dinamica-") {
			tiles = append(tiles, n)
		}
		for _, h := range n.Hijos {
			visit(h)
		}
	}
	visit(model.Raiz)
	if len(tiles) != 17 {
		t.Fatalf("tiles=%d", len(tiles))
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: tiles[0].IDRef}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	for _, delay := range []string{"500", "1000", "3000"} {
		if e = s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: delay}); e != nil {
			t.Fatal(e)
		}
		s.actualizaRes()
		model, e = s.modeloConResultado()
		if e != nil {
			t.Fatal(e)
		}
	}
	s.actualizaRes()
	model, e = s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasSuffix(model.Actividad, "GameManager") || model.Ejecucion.Error != "" {
		t.Fatalf("activity=%s error=%s", model.Actividad, model.Ejecucion.Error)
	}
	// All actions use the genuine XML onClick and DialogInterface listeners.
	press := func(id string) {
		t.Helper()
		if err := s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: id}); err != nil {
			t.Fatal(err)
		}
		if err := s.aplicaEvento(eventoUsuario{Tipo: ordenAvanzarTipo, Dato: "1500"}); err != nil {
			t.Fatal(err)
		}
		s.actualizaRes()
		model, e = s.modeloConResultado()
		if e != nil || model.Ejecucion.Error != "" {
			t.Fatalf("%s: %v / %s", id, e, model.Ejecucion.Error)
		}
	}
	var menu string
	var seek func(*nodoVista)
	seek = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.ID == "id/mainButtonRestart" && n.Oyente {
			menu = n.IDRef
		}
		for _, h := range n.Hijos {
			seek(h)
		}
	}
	seek(model.Raiz)
	if menu == "" {
		t.Fatal("original Menu missing")
	}
	readPiles := func() []int {
		cl := s.m.prog.clases["Lde/tobiasbielefeld/solitaire/b;"]
		arr := cl.estaticos["Lde/tobiasbielefeld/solitaire/b;.f"].(*arregloDalvik)
		var sizes []int
		for _, p := range arr.datos {
			l := p.(*objetoDalvik).campos["Lde/tobiasbielefeld/solitaire/classes/j;.u"].(*objetoDalvik)
			sizes = append(sizes, len(l.lista))
		}
		return sizes
	}
	open := func() {
		t.Helper()
		press(menu)
		if model.Dialogo == nil || model.Dialogo.Titulo != "Aces Up" || len(model.Dialogo.Botones) != 4 {
			t.Fatalf("original menu: %+v", model.Dialogo)
		}
		expected := []string{"Start new game", "Give cards again", "Return to main menu", "Cancel"}
		for i, b := range model.Dialogo.Botones {
			if b.Texto != expected[i] {
				t.Fatalf("menu item %d: %q", i, b.Texto)
			}
		}
	}
	open()
	press("dialogo/negativo")
	if model.Dialogo != nil {
		t.Fatal("cancel failed")
	}
	open()
	press("dialogo/item-1")
	if model.Dialogo == nil || model.Dialogo.Titulo != "Give cards again" {
		t.Fatalf("redeal confirmation: %+v", model.Dialogo)
	}
	press("dialogo/positivo")
	if model.Dialogo != nil || !slices.Equal(readPiles(), []int{1, 1, 1, 1, 0, 48}) {
		t.Fatalf("redeal: %+v %v", model.Dialogo, readPiles())
	}
	t.Log("original menu cancel/reopen and redeal confirmed")
	open()
	press("dialogo/item-0")
	if model.Dialogo != nil {
		if model.Dialogo.Titulo != "Start new game" {
			t.Fatalf("new game dialog: %+v", model.Dialogo)
		}
		press("dialogo/positivo")
	}
	if !slices.Equal(readPiles(), []int{1, 1, 1, 1, 0, 48}) {
		t.Fatalf("new game: %v", readPiles())
	}
	t.Log("original new game confirmed")
	open()
	press("dialogo/item-2")
	if !strings.HasSuffix(model.Actividad, "GameSelector") {
		t.Fatalf("return to main menu: %s", model.Actividad)
	}
	t.Log("original return to GameSelector")
}

// The APK is compiled with aapt2 and d8 from laboratorio/fixtures/d21.
func TestD21VectorAPK(t *testing.T) {
	p := os.Getenv("APKC_D21_VECTOR_APK")
	if p == "" {
		t.Skip("D21 compiled vector fixture unavailable")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	s, e := nuevaSesionPreview(b, "", "")
	if e != nil {
		t.Fatal(e)
	}
	model, e := s.modeloConResultado()
	if e != nil {
		t.Fatal(e)
	}
	if model.Ejecucion.Error != "" {
		t.Fatal(model.Ejecucion.Error)
	}
	var imgs []*imagenVista
	var visit func(*nodoVista)
	visit = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Tipo == "ImageView" && n.Imagen != nil {
			imgs = append(imgs, n.Imagen)
		}
		for _, v := range n.Hijos {
			visit(v)
		}
	}
	visit(model.Raiz)
	if len(imgs) != 3 {
		t.Fatalf("images=%d", len(imgs))
	}
	at := func(im *imagenVista, x, y int) string {
		w, h := im.MuestraAncho, im.MuestraAlto
		if w == 0 {
			w = im.Ancho
		}
		if h == 0 {
			h = im.Alto
		}
		i := y*h/64*w + x*w/64
		if i < 0 || i >= len(im.Pixeles) {
			t.Fatalf("invalid sample %d", i)
		}
		return im.Pixeles[i]
	}
	for _, c := range []struct {
		i, x, y int
		want    string
	}{{0, 4, 4, "#176b91ff"}, {0, 20, 30, "#f2ac32ff"}, {0, 30, 20, "#d6464eff"}, {0, 50, 20, "#176b91ff"}, {0, 32, 54, "#00ff00ff"}, {0, 10, 54, "#176b91ff"}, {1, 8, 8, "#8844cc80"}, {1, 32, 32, "#8844cc80"}} {
		if got := at(imgs[c.i], c.x, c.y); got != c.want {
			t.Fatalf("image %d at %d,%d: %s != %s", c.i, c.x, c.y, got, c.want)
		}
	}
	t.Log("actual compiled XML: nested transform, clip scope, trim stroke, SRC_IN tint and whole-vector alpha verified")
	for _, sample := range []struct {
		x, y int
		want string
	}{{0, 8, "#fd0002ff"}, {32, 8, "#7e0081ff"}, {63, 8, "#0200fdff"}, {32, 32, "#f3f3f3ff"}, {48, 32, "#000000ff"}, {50, 52, "#fb0400ff"}, {32, 60, "#0af500ff"}, {12, 52, "#0004fbff"}, {32, 43, "#fff500ff"}} {
		if got := at(imgs[2], sample.x, sample.y); got != sample.want {
			t.Fatalf("gradient at %d,%d: %s != %s", sample.x, sample.y, got, sample.want)
		}
	}
	t.Log("nine deterministic gradient samples from compiled Android resources verified")
	// Original Activity click changes actual ImageView state. Each of the two
	// independent drawables must resolve the ordered selectors, not the first item.
	for _, stage := range []struct{ label, fill, stroke, tint string }{
		{"STATE DEFAULT", "#336699ff", "#222222ff", "#225588ff"},
		{"STATE SELECTED", "#33aa55ff", "#aa22ddff", "#8844ddff"},
		{"STATE BOTH", "#ee7722ff", "#ffdd00ff", "#ffaa00ff"},
		{"STATE DISABLED", "#7a2233ff", "#ccccccff", "#885522ff"},
		{"STATE RESTORED", "#336699ff", "#222222ff", "#225588ff"},
	} {
		if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: "id/stateButton"}); e != nil {
			t.Fatal(e)
		}
		s.actualizaRes()
		model, e = s.modeloConResultado()
		if e != nil || model.Ejecucion.Error != "" {
			t.Fatalf("state %s: %v %v", stage.label, e, model.Ejecucion.Error)
		}
		imgs = nil
		visit(model.Raiz)
		if len(imgs) != 3 {
			t.Fatalf("state images %d", len(imgs))
		}
		if got := at(imgs[0], 16, 16); got != stage.fill {
			t.Fatalf("%s fill: %s != %s", stage.label, got, stage.fill)
		}
		if got := at(imgs[0], 32, 32); got != stage.stroke {
			t.Fatalf("%s stroke: %s != %s", stage.label, got, stage.stroke)
		}
		if got := at(imgs[1], 32, 32); got != stage.tint {
			t.Fatalf("%s tint: %s != %s", stage.label, got, stage.tint)
		}
		if got := at(imgs[2], 32, 8); got != "#7e0081ff" {
			t.Fatalf("gradient changed: %s", got)
		}
		t.Log(stage.label, stage.fill, stage.stroke, stage.tint)
	}

}

// The probe APK contains 29 unchanged DEX streams from the original Termux plus only
// our adapter and Activity; the compile-time AndroidX signatures are not packaged.
func TestD215RecyclerViewBrowserModel(t *testing.T) {
	ruta := os.Getenv("APKC_RV_PROBE_APK")
	if ruta == "" {
		t.Skip("original AndroidX probe unavailable")
	}
	data, e := os.ReadFile(ruta)
	if e != nil {
		t.Fatal(e)
	}
	s, e := nuevaSesionPreview(data, "", "")
	if e != nil {
		t.Fatal(e)
	}
	if s.res.Error != "" {
		t.Fatal(s.res.Error)
	}
	rv := s.m.vistaCodigoPorRuta("vista-codigo-0.0")
	if rv == nil {
		t.Fatal("RecyclerView instance missing")
	}
	visible := func(first int) map[string]*objetoDalvik {
		model, e := s.modeloConResultado()
		if e != nil {
			t.Fatal(e)
		}
		if model.Ejecucion.Error != "" {
			t.Fatal(model.Ejecucion.Error)
		}
		got := map[string]*objetoDalvik{}
		for _, n := range model.Raiz.Hijos[0].Hijos {
			if n.Clip == nil {
				t.Fatal("child missing viewport clipping")
			}
			c := n.Clip
			r := n.Rect
			if r.Y >= c.Y+c.Alto || r.Y+r.Alto <= c.Y || r.X >= c.X+c.Ancho || r.X+r.Ancho <= c.X {
				continue
			}
			if o := s.m.vistaCodigoPorRuta(n.IDRef); o != nil {
				got[n.Texto] = o
			}
		}
		if len(got) != 6 {
			t.Fatalf("visible rows=%v", got)
		}
		for i := first; i < first+6; i++ {
			if got[fmt.Sprintf("Row %d", i)] == nil && !(i == 2 && got["Row 2 updated"] != nil) {
				t.Fatalf("missing row %d", i)
			}
		}
		return got
	}
	before := visible(0)
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: "vista-codigo-0.1"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	mid := visible(3)
	for i := 3; i < 6; i++ {
		k := fmt.Sprintf("Row %d", i)
		if before[k] != mid[k] {
			t.Fatalf("identity changed %s", k)
		}
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: "vista-codigo-0.2"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	back := visible(0)
	for k, v := range before {
		if back[k] != v {
			t.Fatalf("identity not recovered %s", k)
		}
	}
	// The original RecyclerView.onTouchEvent consumes a captured primary pointer.
	if e = s.aplicaEvento(eventoUsuario{Tipo: "arrastrar", Dato: "vista-codigo-0.0:0:-128:0.5:0.8:3000"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	touch := visible(3)
	for i := 3; i < 6; i++ {
		k := fmt.Sprintf("Row %d", i)
		if back[k] != touch[k] {
			t.Fatalf("touch identity changed %s", k)
		}
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: "arrastrar", Dato: "vista-codigo-0.0:0:128:0.5:0.2:3000"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	restored := visible(0)
	for k, v := range before {
		if restored[k] != v {
			t.Fatalf("touch identity not recovered %s", k)
		}
	}
	if e = s.aplicaEvento(eventoUsuario{Tipo: "pulsar", Dato: "vista-codigo-0.3"}); e != nil {
		t.Fatal(e)
	}
	s.actualizaRes()
	updated := visible(0)
	if updated["Row 2 updated"] == nil {
		t.Fatalf("adapter update missing: %v; warnings=%v", updated, s.res.Avisos)
	}
	for k, v := range before {
		if k != "Row 2" && updated[k] != v {
			t.Fatalf("unaffected identity changed %s", k)
		}
	}
	t.Log("notifyItemChanged rebinds row 2; other visible row identities retained")
	t.Log("original touch callbacks: six initial rows -> 3..8 -> six initial rows")

	t.Log("six original rows -> 3..8 -> six original rows, all visible identities and viewport clipping verified")
}

func TestIconoLocalDePaqueteRespetaDuenioYLimites(t *testing.T) {
	const ruta = "res/mipmap/icon.png"
	pngDe := func(ancho int, col color.NRGBA) []byte {
		i := image.NewNRGBA(image.Rect(0, 0, ancho, 2))
		i.SetNRGBA(0, 0, col)
		var b bytes.Buffer
		if err := png.Encode(&b, i); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	apkDe := func(paquete, duenioTabla, rutaRec string, grafico []byte) []byte {
		m := manifiestoDeListas()
		m.raiz.attrs[0].texto = paquete
		m.raiz.hijos[0].attrs = append(m.raiz.hijos[0].attrs, atributoEscribir{
			ns: "android", nombre: "icon", id: 0x01010002, tipo: tipoReferencia, datos: 0x7f030000,
		})
		manifiesto, err := escribeAXML(m)
		if err != nil {
			t.Fatal(err)
		}
		tabla := tablaDeListas()
		tabla.nombrePaquete = duenioTabla
		tabla.nombresTipo = append(tabla.nombresTipo, "mipmap")
		tabla.global = append(tabla.global, rutaRec)
		tabla.claves = append(tabla.claves, "icon")
		tabla.tipos = append(tabla.tipos, tipoEscribir{id: 3, specFlags: []uint32{0},
			bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 5, valor: valorEscribir{tipo: tipoCadena, datos: 2}},
			}}},
		})
		arsc, err := escribeTablaRecursos(tabla)
		if err != nil {
			t.Fatal(err)
		}
		return zipDeEntradas(t, map[string][]byte{
			"AndroidManifest.xml": manifiesto, "resources.arsc": arsc, rutaRec: grafico,
		})
	}
	const a, b = "org.fixture.a", "org.fixture.b"
	rojo, azul := color.NRGBA{R: 190, A: 112}, color.NRGBA{B: 235, A: 255}
	uno := apkDe(a, a, ruta, pngDe(2, rojo))
	dos := apkDe(b, b, ruta, pngDe(2, azul))
	for _, prueba := range []struct {
		p     string
		apk   []byte
		pixel color.NRGBA
	}{{a, uno, rojo}, {b, dos, azul}} {
		i := iconoLocalDePaquete(prueba.apk, prueba.p, sha256.Sum256(prueba.apk))
		if i == nil || i.Bounds() != image.Rect(0, 0, 2, 2) || i.NRGBAAt(0, 0) != prueba.pixel ||
			i.NRGBAAt(1, 1) != (color.NRGBA{}) {
			t.Fatalf("icono real de %s: %v", prueba.p, i)
		}
	}
	t.Run("revision activa del mismo paquete", func(t *testing.T) {
		h1 := sha256.Sum256(uno)
		rom := &romDalvik{appsDefinidas: true, apps: []appInstaladaSembrada{
			{paquete: a, iconoSHA256: hex.EncodeToString(h1[:]), icono: iconoLocalDePaquete(uno, a, h1)},
			{paquete: b, icono: iconoLocalDePaquete(dos, b, sha256.Sum256(dos))},
		}}
		verde := color.NRGBA{G: 180, A: 255}
		rom.fijaIconoDelApkActivo(a, apkDe(a, a, ruta, pngDe(2, verde)))
		if got := rom.apps[0].icono; got == nil || got.NRGBAAt(0, 0) != verde || rom.apps[0].iconoSHA256 != "" {
			t.Fatal("la revision activa debe pintar verde, no el icono rojo registrado")
		}
		rom.fijaIconoDelApkActivo(a, apkDe(a, a, ruta, []byte("no es PNG")))
		if rom.apps[0].icono != nil || rom.apps[1].icono == nil || rom.apps[1].icono.NRGBAAt(0, 0) != azul {
			t.Fatal("la revision sin icono no puede heredar uno ni tocar el de otro paquete")
		}
	})
	t.Run("preparacion confinada con bytes exactos", func(t *testing.T) {
		m := maquinaDeStubs()
		m.apkPackage = "org.prueba.compartir"
		r := m.romActiva()
		h := sha256.Sum256(uno)
		r.registraFuenteApkInvitada(a, uno, h)
		r.registraFuenteApkInvitada(b, uno, h) // same SHA, different declared owner
		if len(r.apksLocales) != 1 || r.apksLocales[rutaApkInvitada(a)].sha != h {
			t.Fatal("solo debe montar la fuente medida del dueño declarado")
		}
		salida := r.almacen + "/Android/data/" + m.apkPackage + "/files/Prueba APK.apk"
		entrada := objDe("Ljava/io/FileInputStream;")
		out := objDe("Ljava/io/FileOutputStream;")
		llamar := func(obj *objetoDalvik, nombre, proto string, args ...any) (any, error) {
			v, ok, err := m.intentaStub([]string{obj.clase}, nombre, proto, args, obj)
			if !ok {
				t.Fatalf("stub ausente: %s.%s%s", obj.clase, nombre, proto)
			}
			return v, err
		}
		if _, err := llamar(entrada, "<init>", "(Ljava/io/File;)V", objetoDeRuta(rutaApkInvitada(a))); err != nil {
			t.Fatal(err)
		}
		if _, err := llamar(out, "<init>", "(Ljava/io/File;)V", objetoDeRuta(salida)); err != nil {
			t.Fatal(err)
		}
		chunk := &arregloDalvik{tipo: "[B", bytes: make([]byte, 31)}
		for {
			n, err := llamar(entrada, "read", "([B)I", chunk)
			if err != nil {
				t.Fatal(err)
			}
			cantidad, err := aInt32(n)
			if err != nil {
				t.Fatal(err)
			}
			if cantidad <= 0 {
				break
			}
			if _, err := llamar(out, "write", "([BII)V", chunk, int32(0), cantidad); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, _, ok := m.exportacionApkPreparada(salida); ok {
			t.Fatal("no se debe publicar antes de cerrar la salida")
		}
		if _, err := llamar(out, "close", "()V"); err != nil {
			t.Fatal(err)
		}
		if pkg, got, size, ok := m.exportacionApkPreparada(salida); !ok || pkg != a || got != h || size != len(uno) ||
			r.arbol[salida] != nil || bytes.Contains(r.volcado(), []byte("Prueba APK.apk")) {
			t.Fatalf("copia no verificada o persistida inesperadamente: pkg=%s size=%d ok=%v", pkg, size, ok)
		}
		if _, err := llamar(objDe("Ljava/io/FileInputStream;"), "<init>", "(Ljava/io/File;)V",
			objetoDeRuta("/data/app/../app/"+a+"/base.apk")); err == nil {
			t.Fatal("la ruta no canónica accedió a los bytes")
		}
		if _, _, _, ok := m.exportacionApkPreparada(salida); ok {
			t.Fatal("un intento de abrir otra fuente debe invalidar la preparación anterior")
		}
		if m.guardaPreparacionApk(salida, dos) ||
			m.guardaPreparacionApk(r.almacen+"/Android/data/"+m.apkPackage+"/files/../Prueba.apk", uno) {
			t.Fatal("salida alterada o fuera del destino privado aceptada")
		}
	})

	t.Run("fila posterior conserva fuente pero limita raster", func(t *testing.T) {
		r := &romDalvik{appsDefinidas: true}
		archivo := make(map[string][]byte)
		png := pngDe(2, azul)
		for j := 0; j < 15; j++ {
			pkg := fmt.Sprintf("org.prueba.fuente%d", j)
			datos := apkDe(pkg, pkg, ruta, png)
			digest := sha256.Sum256(datos)
			sha := hex.EncodeToString(digest[:])
			archivo[sha] = datos
			r.apps = append(r.apps, appInstaladaSembrada{paquete: pkg, iconoSHA256: sha})
		}
		resuelveIconosLocalesROM(r, strings.Repeat("a", 32), func(_, sha string, limite int64) []byte {
			if b := archivo[sha]; int64(len(b)) <= limite {
				return b
			}
			return nil
		})
		ultima := r.apps[14]
		fuente := r.apksLocales[rutaApkInvitada(ultima.paquete)]
		if len(r.apksLocales) != 15 || len(fuente.bytes) == 0 || ultima.icono != nil || r.apps[7].icono == nil {
			t.Fatal("la fila posterior debe tener fuente verificada sin ampliar el presupuesto de raster")
		}
	})

	h1, h2 := sha256.Sum256(uno), sha256.Sum256(dos)
	shaA, shaB := hex.EncodeToString(h1[:]), hex.EncodeToString(h2[:])
	rom := &romDalvik{appsDefinidas: true, apps: []appInstaladaSembrada{
		{paquete: a, iconoSHA256: shaA}, {paquete: b, iconoSHA256: shaB},
		{paquete: "org.fixture.noicon", iconoSHA256: shaA}, // cannot borrow a different owner's pixels
		{paquete: "org.fixture.staged", iconoSHA256: "../../not-an-id"},
	}}
	cle := strings.Repeat("1", 32)
	lecturas := 0
	resuelveIconosLocalesROM(rom, cle, func(nonce, sha string, limite int64) []byte {
		lecturas++
		if nonce != cle || limite <= 0 {
			t.Fatal("wrong staging key")
		}
		return map[string][]byte{shaA: uno, shaB: dos}[sha]
	})
	if lecturas != 3 || bytes.Contains(rom.volcado(), []byte(shaA)) {
		t.Fatal("stale or persisted icon metadata")
	}
	m := maquinaDeStubs()
	m.rom = rom
	pm := objDe("Landroid/content/pm/PackageManager;")
	receptor := objDe("Landroid/widget/ImageView;")
	receptor.id = 0x7f010003
	retorno := objDe("Landroid/widget/LinearLayout;")
	retorno.vistas = map[uint32]*objetoDalvik{receptor.id: receptor}
	filas := paquetesDelPackageManager(t, m)
	for j, fila := range filas {
		info, _ := fila.campos["Landroid/content/pm/PackageInfo;.applicationInfo"].(*objetoDalvik)
		d, ok, err := m.intentaStub([]string{"Landroid/content/pm/ApplicationInfo;"},
			"loadIcon", "(Landroid/content/pm/PackageManager;)Landroid/graphics/drawable/Drawable;", []any{pm}, info)
		if !ok || err != nil {
			t.Fatalf("loadIcon: %v", err)
		}
		_, ok, err = m.intentaStub([]string{"Landroid/widget/ImageView;"},
			"setImageDrawable", "(Landroid/graphics/drawable/Drawable;)V", []any{d}, receptor)
		if !ok || err != nil {
			t.Fatalf("setImageDrawable: %v", err)
		}
		// Like the real ListView, the app and every row use the same numeric
		// ImageView ID. Materialize the captured row, not the global map.
		filaCopia := filaPintadaDe(retorno, m)
		img := &nodoVista{Tipo: "ImageView", IDRef: "0x7f010003"}
		cuadro := &nodoVista{Tipo: "LinearLayout", Hijos: []*nodoVista{img}}
		aplicaIconosLocalesDeFila(cuadro, filaCopia.iconosLocales)
		p := bitmapRasterD18(receptor.campos["vista.bitmapD18"])
		if j < 2 {
			color := []color.NRGBA{rojo, azul}[j]
			if p == nil || p.NRGBAAt(0, 0) != color || img.Imagen == nil || img.Imagen.Pixeles[0] != imageRasterD18(p).Pixeles[0] {
				t.Fatalf("fila %d sin píxel de su app", j)
			}
		} else if p != nil || img.Imagen != nil {
			t.Fatalf("fila %d heredó píxeles", j)
		}
	}
	if iconoLocalDePaquete(dos, a, sha256.Sum256(dos)) != nil ||
		iconoLocalDePaquete(uno, a, sha256.Sum256(dos)) != nil {
		t.Fatal("paquete o huella cruzada")
	}
	for _, negativa := range [][]byte{
		apkDe(a, b, ruta, pngDe(2, rojo)),
		apkDe(a, a, ruta, pngDe(257, rojo)),
		apkDe(a, a, ruta, append(pngDe(2, rojo), make([]byte, 512<<10)...)),
		apkDe(a, a, "res/mipmap/icon.xml", []byte("<adaptive-icon/>")),
		apkDe(a, a, ruta, []byte("malformed raster")),
	} {
		if iconoLocalDePaquete(negativa, a, sha256.Sum256(negativa)) != nil {
			t.Fatal("recurso no admitido interpretado como icono")
		}
	}
}

func TestImagenConAjusteCentradoExplicito(t *testing.T) {
	for _, tc := range []struct {
		name string
		val  *atributoEscribir
		want bool
	}{
		{"fitCenter", &atributoEscribir{ns: "android", nombre: "scaleType", id: 0x0101011d, tipo: tipoEnteroDec, datos: 3}, true},
		{"fitCenter textual", &atributoEscribir{ns: "android", nombre: "scaleType", id: 0x0101011d, tipo: tipoCadena, texto: "fitCenter"}, true},
		{"centerInside", &atributoEscribir{ns: "android", nombre: "scaleType", id: 0x0101011d, tipo: tipoEnteroDec, datos: 7}, false},
		{"omitted", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			el := &elementoEscribir{nombre: "ImageView", linea: 1}
			if tc.val != nil {
				el.attrs = append(el.attrs, *tc.val)
			}
			compilado, err := escribeAXML(documentoAXML{ns: []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 1}}, raiz: el})
			if err != nil {
				t.Fatal(err)
			}
			ax, err := leeAXML(compilado)
			if err != nil {
				t.Fatal(err)
			}
			ctx := &contextoVista{axml: ax}
			arbol, err := ctx.arbol()
			if err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(ctx.nodoDe(arbol))
			if err != nil {
				t.Fatal(err)
			}
			if got := bytes.Contains(body, []byte(`"imagenAjuste":"fitCenter"`)); got != tc.want {
				t.Fatalf("explicit ImageView scaling selection: got %t, want %t (%s)", got, tc.want, body)
			}
		})
	}
}

func TestBarraDeEstadoOpacaDeclarada(t *testing.T) {
	for _, tc := range []struct {
		name string
		item *valorEscribir
		want string
	}{
		{"referencia local", &valorEscribir{tipo: tipoReferencia, datos: 0x7f030000}, "#123456"},
		{"literal opaco", &valorEscribir{tipo: tipoColor, datos: 0xffd8e7f0}, "#d8e7f0"},
		{"translúcido queda sin aproximar", &valorEscribir{tipo: tipoColor, datos: 0x77d8e7f0}, ""},
		{"no declarado", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tabla := tablaDeListasConTema()
			if tc.item != nil {
				estilo := &tabla.tipos[3].bloques[0].entradas[0]
				estilo.registros = append(estilo.registros, registroEscribir{nombre: 0x01010451, valor: *tc.item})
			}
			man, err := escribeAXML(manifiestoDeListasConTema())
			if err != nil {
				t.Fatal(err)
			}
			lyt, err := escribeAXML(layoutDeLaLista())
			if err != nil {
				t.Fatal(err)
			}
			arsc, err := escribeTablaRecursos(tabla)
			if err != nil {
				t.Fatal(err)
			}
			apk := zipDeEntradas(t, map[string][]byte{"AndroidManifest.xml": man, "res/layout/main.xml": lyt, "resources.arsc": arsc})
			m, err := modeloVistaDeAPKConPulsos(apk, "main", false, nil)
			if err != nil {
				t.Fatal(err)
			}
			jsonModelo, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			var barra struct {
				BarraEstado string `json:"barraEstado"`
			}
			if err := json.Unmarshal(jsonModelo, &barra); err != nil || barra.BarraEstado != tc.want {
				t.Fatalf("statusBarColor en modelo: %q, se esperaba %q; err=%v", barra.BarraEstado, tc.want, err)
			}
			if m.Raiz.Fondo != "#ffffff" {
				t.Fatalf("fondo de ventana no debe ser el color de la banda: %q", m.Raiz.Fondo)
			}
		})
	}
}
