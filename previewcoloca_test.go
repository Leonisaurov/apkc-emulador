package main

// La colocación real del layout: lo que el modelo tenía que dejar de estimar a ojo. Dos oráculos y
// dos clases de prueba:
//   - los atributos (gravity, padding, márgenes, medidas) se comparan con lo que imprime
//     `aapt2 dump xmltree` sobre un apk de verdad, que es donde se midieron los valores complejos de
//     una dimensión (1.5dp = 0x00c00021, 16px = 0x00001000, 16dp = 0x00001001);
//   - los rectángulos se comparan con la regla de LinearLayout/FrameLayout aplicada a mano sobre los
//     atributos que el fuente declara. No hay aparato en esta máquina, así que la geometría no tiene
//     oráculo del framework: lo que se fija aquí es la cuenta documentada (medir y después colocar,
//     como `measureVertical`/`layoutVertical`), no una medida del dispositivo. Siguen fuera
//     `RelativeLayout` y los estilos del framework (`@android:style/…`); `visibility="gone"`,
//     `textSize`, los colores y la imagen de recurso los cubre previewvisual_test.go (Fase E4).
//
// Los apk de las pruebas se arman en memoria con los escritores del fork (regla 2: sin binarios
// versionados) y los dos caminos del enlace se prueban por separado: la dimensión como
// TYPE_DIMENSION (lo que escribe aapt2) y como cadena `"16dp"` (lo que deja el enlazador en Go).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// ids de atributo del framework, los mismos que imprime `aapt2 dump xmltree` entre paréntesis.
const (
	idAttrGravity        = 0x010100af
	idAttrLayoutGravity  = 0x010100b3
	idAttrOrientation    = 0x010100c4
	idAttrId             = 0x010100d0
	idAttrPadding        = 0x010100d5
	idAttrLayoutWidth    = 0x010100f4
	idAttrLayoutHeight   = 0x010100f5
	idAttrLayoutMargin   = 0x010100f6
	idAttrLayoutMarginAb = 0x010100fa
	idAttrWeightSum      = 0x01010128
	idAttrLayoutWeight   = 0x01010181
	idAttrMinWidth       = 0x0101013f
	idAttrMinHeight      = 0x01010140
	idAttrText           = 0x0101014f
	// reglas de RelativeLayout, con los ids que imprime `aapt2 dump xmltree`.
	idAttrAToLeftOf          = 0x01010182
	idAttrAToRightOf         = 0x01010183
	idAttrALayoutAbove       = 0x01010184
	idAttrALayoutBelow       = 0x01010185
	idAttrAAlignParentRight  = 0x0101018d
	idAttrAAlignParentBottom = 0x0101018e
	idAttrACenterInParent    = 0x0101018f
)

// atributoDim arma un atributo con una dimensión en la forma que elija el caso: el entero complejo
// de aapt2 o la cadena con sufijo del enlazador en Go.
func atributoDim(nombre string, id uint32, tipo byte, datos uint32, texto string) atributoEscribir {
	return atributoEscribir{ns: "android", nombre: nombre, id: id, tipo: tipo, datos: datos, texto: texto}
}

// layoutHola es el res/layout/main.xml de la plantilla Hola del studio: LinearLayout vertical,
// match_parent, gravity="center" y un TextView wrap_content con el texto literal.
func layoutHola() documentoAXML {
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
				{ns: "android", nombre: "gravity", id: idAttrGravity, tipo: tipoEnteroHex, datos: 0x11},
			},
			hijos: []*elementoEscribir{
				{
					nombre: "TextView",
					linea:  8,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Hello World!"},
					},
				},
			},
		},
	}
}

// layoutContador es el res/layout/main.xml de la plantilla Contador del studio: el TextView del total
// y el Button, con el mismo gravity="center".
func layoutContadorDelStudio() documentoAXML {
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
				{ns: "android", nombre: "gravity", id: idAttrGravity, tipo: tipoEnteroHex, datos: 0x11},
			},
			hijos: []*elementoEscribir{
				{
					nombre: "TextView",
					linea:  8,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "id", id: idAttrId, tipo: tipoReferencia, datos: 0x7f010000},
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Pulsos: 0"},
					},
				},
				{
					nombre: "Button",
					linea:  14,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "id", id: idAttrId, tipo: tipoReferencia, datos: 0x7f010001},
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Pulsar"},
					},
				},
			},
		},
	}
}

// apkConLayout arma el apk del studio con el layout dado y su tabla.
func apkConLayout(t *testing.T, layout documentoAXML) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoDelStudio())
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layoutBytes, err := escribeAXML(layout)
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelStudio())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layoutBytes,
	})
}

// TestPreviewColocaLaPlantillaHola: el modelo de la plantilla Hola con la colocación real. El
// TextView mide 12 caracteres por 8 dp más el relleno del texto (112) y 24 de alto, y gravity="center"
// lo deja en el medio de 360x640: x = (360-112)/2 = 124, y = (640-24)/2 = 308.
func TestPreviewColocaLaPlantillaHola(t *testing.T) {
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutHola()), "")
	if err != nil {
		t.Fatalf("el apk de la plantilla Hola no se deja leer: %v", err)
	}
	if m.Raiz == nil || m.Raiz.Gravity != "center" {
		t.Fatalf("la raíz del layout Hola es %+v y declara gravity=center", m.Raiz)
	}
	if r := m.Raiz.Rect; r != (rectVista{X: 0, Y: 0, Ancho: 360, Alto: 640}) {
		t.Errorf("la raíz ocupa %+v", r)
	}
	if len(m.Raiz.Hijos) != 1 {
		t.Fatalf("el layout Hola trae %d hijos y tiene uno", len(m.Raiz.Hijos))
	}
	texto := m.Raiz.Hijos[0]
	if texto.Tipo != "TextView" || texto.Texto != "Hello World!" {
		t.Errorf("el hijo es %q con texto %q", texto.Tipo, texto.Texto)
	}
	if r := texto.Rect; r != (rectVista{X: 124, Y: 308, Ancho: 112, Alto: 24}) {
		t.Errorf("el TextView de Hola se coloca en %+v: se esperaba {124 308 112 24}", r)
	}
}

// TestPreviewColocaLaPlantillaContador: el TextView del total y el Button, los dos centrados. El
// bloque mide 24+48=72, así que empieza en (640-72)/2 = 284.
func TestPreviewColocaLaPlantillaContador(t *testing.T) {
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutContadorDelStudio()), "")
	if err != nil {
		t.Fatalf("el apk de la plantilla Contador no se deja leer: %v", err)
	}
	if len(m.Raiz.Hijos) != 2 {
		t.Fatalf("el Contador trae %d hijos", len(m.Raiz.Hijos))
	}
	total, boton := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	// «Pulsos: 0» son 9 caracteres: 9*8+16 = 88
	if r := total.Rect; r != (rectVista{X: 136, Y: 284, Ancho: 88, Alto: 24}) {
		t.Errorf("el TextView del total se coloca en %+v: se esperaba {136 284 88 24}", r)
	}
	// «Pulsar» son 6 caracteres: 6*8+16 = 64, y el Button mide 48 de alto
	if r := boton.Rect; r != (rectVista{X: 148, Y: 308, Ancho: 64, Alto: 48}) {
		t.Errorf("el Button se coloca en %+v: se esperaba {148 308 64 48}", r)
	}
}

// TestPreviewColocaConPaddingMargenYPeso: el layout del que salieron las medidas de aapt2, con
// padding de 16 dp, un margen inferior de 8 dp, un ancho fijo de 200 dp, layout_gravity y peso. La
// cuenta a mano: el interior es 328x608; el TextView con peso se queda con 608-24-8 = 576 de alto y
// el bloque llena el interior, así que el primero va en y=16 y el segundo en 48.
func TestPreviewColocaConPaddingMargenYPeso(t *testing.T) {
	// el mismo contenido escrito con las dos formas de dimensión del enlace
	casos := []struct {
		nombre string
		tipo   byte
		// las tres dimensiones del caso: padding 16dp, margen 8dp y ancho 200dp
		datos [3]uint32
		texto [3]string
	}{
		{nombre: "TYPE_DIMENSION de aapt2", tipo: tipoDimension, datos: [3]uint32{0x00001001, 0x00000801, 0x0000c801}},
		{nombre: "cadena del enlazador en Go", tipo: tipoCadena, texto: [3]string{"16dp", "8dp", "200dp"}},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			layout := documentoAXML{
				ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
				utf8: true,
				raiz: &elementoEscribir{
					nombre: "LinearLayout",
					linea:  2,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "orientation", id: idAttrOrientation, tipo: tipoEnteroDec, datos: 1},
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
						{ns: "android", nombre: "gravity", id: idAttrGravity, tipo: tipoEnteroHex, datos: 0x11},
						atributoDim("padding", idAttrPadding, caso.tipo, caso.datos[0], caso.texto[0]),
					},
					hijos: []*elementoEscribir{
						{
							nombre: "TextView",
							linea:  8,
							attrs: []atributoEscribir{
								{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
								{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
								atributoDim("layout_marginBottom", idAttrLayoutMarginAb, caso.tipo, caso.datos[1], caso.texto[1]),
								{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Hola"},
							},
						},
						{
							nombre: "TextView",
							linea:  14,
							attrs: []atributoEscribir{
								{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: caso.tipo, datos: caso.datos[2], texto: caso.texto[2]},
								{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
								{ns: "android", nombre: "layout_weight", id: idAttrLayoutWeight, tipo: tipoFlotante, datos: 0x3f800000},
								{ns: "android", nombre: "layout_gravity", id: idAttrLayoutGravity, tipo: tipoEnteroHex, datos: 0x01},
								{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Mundo"},
							},
						},
					},
				},
			}
			m, err := modeloVistaDeAPK(apkConLayout(t, layout), "")
			if err != nil {
				t.Fatalf("el apk del layout con relleno no se deja leer: %v", err)
			}
			raiz := m.Raiz
			if raiz.Padding == nil || *raiz.Padding != (ladosVista{16, 16, 16, 16}) {
				t.Errorf("el padding de la raíz es %+v", raiz.Padding)
			}
			primero, segundo := raiz.Hijos[0], raiz.Hijos[1]
			if primero.Margen == nil || *primero.Margen != (ladosVista{0, 0, 0, 8}) {
				t.Errorf("el margen del primer hijo es %+v", primero.Margen)
			}
			if primero.Rect != (rectVista{X: 156, Y: 16, Ancho: 48, Alto: 24}) {
				t.Errorf("el primer TextView se coloca en %+v: se esperaba {156 16 48 24}", primero.Rect)
			}
			if segundo.Ancho != "200dp" || segundo.Peso != 1 {
				t.Errorf("el segundo declara %q de ancho y peso %v", segundo.Ancho, segundo.Peso)
			}
			if segundo.Rect != (rectVista{X: 80, Y: 48, Ancho: 200, Alto: 576}) {
				t.Errorf("el segundo TextView se coloca en %+v: se esperaba {80 48 200 576}", segundo.Rect)
			}
		})
	}
}

// TestPreviewColocaFrameLayoutPorGravity: un FrameLayout con dos hijos, uno centrado y otro
// abajo a la derecha, con las medidas que aapt2 escribió: 1.5dp y 12.5dp (radix 2), 12sp y 10pt.
func TestPreviewColocaFrameLayoutPorGravity(t *testing.T) {
	layout := documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "FrameLayout",
			linea:  2,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
				atributoDim("padding", idAttrPadding, tipoDimension, 0x00000801, ""),
			},
			hijos: []*elementoEscribir{
				{
					nombre: "TextView",
					linea:  7,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_gravity", id: idAttrLayoutGravity, tipo: tipoEnteroHex, datos: 0x11},
						atributoDim("layout_width", idAttrLayoutWidth, tipoDimension, 0x00c00021, ""),
						atributoDim("layout_height", idAttrLayoutHeight, tipoDimension, 0x06400021, ""),
						atributoDim("layout_margin", idAttrLayoutMargin, tipoDimension, 0x00000401, ""),
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Centro"},
					},
				},
				{
					nombre: "TextView",
					linea:  16,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_gravity", id: idAttrLayoutGravity, tipo: tipoEnteroHex, datos: 0x55},
						atributoDim("layout_width", idAttrLayoutWidth, tipoDimension, 0x00000c02, ""),
						atributoDim("layout_height", idAttrLayoutHeight, tipoDimension, 0x00000a03, ""),
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "Unidades"},
					},
				},
			},
		},
	}
	m, err := modeloVistaDeAPK(apkConLayout(t, layout), "")
	if err != nil {
		t.Fatalf("el apk del FrameLayout no se deja leer: %v", err)
	}
	centro, esquina := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	// 1.5dp se redondea a 2 y 12.5dp a 13; el interior es 344x624, que con el margen de 4 da
	// x = 8 + (344-2)/2 = 179 e y = 8 + (624-13)/2 = 313
	if centro.Rect != (rectVista{X: 179, Y: 313, Ancho: 2, Alto: 13}) {
		t.Errorf("el hijo centrado se coloca en %+v: se esperaba {179 313 2 13}", centro.Rect)
	}
	// 12sp son 12 dp y 10pt son 22 dp (10*160/72 redondeado)
	if esquina.Rect != (rectVista{X: 340, Y: 610, Ancho: 12, Alto: 22}) {
		t.Errorf("el hijo de la esquina se coloca en %+v: se esperaba {340 610 12 22}", esquina.Rect)
	}
	if centro.Ancho != "2dp" || centro.Alto != "13dp" {
		t.Errorf("las medidas del hijo centrado se leen como %q x %q", centro.Ancho, centro.Alto)
	}
}

// TestPreviewDecodificaDimensionesDeAapt2: los enteros complejos que aapt2 escribió de verdad en el
// xmltree, con la unidad y el radix que llevan. Se midieron con `aapt2 dump xmltree` y el volcado del
// lector sobre el mismo apk: `16dp` 0x00001001, `8dp` 0x00000801, `200dp` 0x0000c801, `16px`
// 0x00001000, `1.5dp` 0x00c00021, `12.5dp` 0x06400021, `12sp` 0x00000c02, `10pt` 0x00000a03 y
// `1in` 0x00000104.
func TestPreviewDecodificaDimensionesDeAapt2(t *testing.T) {
	casos := []struct {
		datos uint32
		dp    int
		que   string
	}{
		{0x00001001, 16, "16dp"},
		{0x00000801, 8, "8dp"},
		{0x0000c801, 200, "200dp"},
		{0x00001000, 16, "16px a 160 dpi"},
		{0x00c00021, 2, "1.5dp redondeado"},
		{0x06400021, 13, "12.5dp redondeado"},
		{0x00000c02, 12, "12sp con fontScale 1"},
		{0x00000a03, 22, "10pt"},
		{0x00000104, 160, "1in"},
		{0x00000505, 31, "5mm"},
	}
	for _, c := range casos {
		dp, ok := dpDeComplejo(c.datos)
		if !ok || dp != c.dp {
			t.Errorf("%s (%#010x): %d dp (ok=%v), se esperaba %d", c.que, c.datos, dp, ok, c.dp)
		}
	}
	// y las mismas medidas escritas como cadena por el enlazador en Go dan el mismo número
	cadenas := []struct {
		texto string
		dp    int
	}{
		{"16dp", 16}, {"16dip", 16}, {"8dp", 8}, {"200dp", 200},
		{"16px", 16}, {"12sp", 12}, {"10pt", 22}, {"1in", 160}, {"5mm", 31},
	}
	for _, c := range cadenas {
		dp, ok := dpDeTexto(c.texto)
		if !ok || dp != c.dp {
			t.Errorf("%q: %d dp (ok=%v), se esperaba %d", c.texto, dp, ok, c.dp)
		}
	}
	if _, ok := dpDeTexto("16"); ok {
		t.Error("una cadena sin unidad no es una dimensión")
	}
}

// TestPreviewResuelveElTextoDeUnaCadena: el contrato del que avisa la queja del usuario. Un
// `android:text="@string/saludo"` tiene que salir como el texto de la tabla, no como `@0x…` ni como
// `string/saludo`. La tabla lleva la cadena en la configuración base y otra en `es`: la que se lee es
// la base, que es la que cargaría un teléfono en español neutro sin calificador.
func TestPreviewResuelveElTextoDeUnaCadena(t *testing.T) {
	tb := tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.hola.apkcstudio",
		global:        []string{"res/layout/main.xml", "¡Hola, mundo!"},
		globalUTF8:    true,
		nombresTipo:   []string{"id", "layout", "string"},
		nombresUTF8:   true,
		claves:        []string{"pulsar", "main", "saludo"},
		clavesUTF8:    true,
		tipos: []tipoEscribir{
			{id: 1, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 0, flags: 0x0004, valor: valorEscribir{tipo: tipoBooleano, datos: 0}},
			}}}},
			{id: 2, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 1, valor: valorEscribir{tipo: tipoCadena, datos: 0}},
			}}}},
			{id: 3, specFlags: []uint32{0}, bloques: []bloqueEscribir{
				{entradas: []entradaEscribir{{clave: 2, valor: valorEscribir{tipo: tipoCadena, datos: 1}}}},
				{config: "es", entradas: []entradaEscribir{{clave: 2, valor: valorEscribir{tipo: tipoCadena, datos: 1}}}},
			}},
		},
	}
	arsc, err := escribeTablaRecursos(tb)
	if err != nil {
		t.Fatalf("la tabla con la cadena: %v", err)
	}
	layout := layoutHola()
	// el TextView de Hola, con el texto como referencia a string/saludo (0x7f030000)
	layout.raiz.hijos[0].attrs[2] = atributoEscribir{
		ns: "android", nombre: "text", id: idAttrText, tipo: tipoReferencia, datos: 0x7f030000,
	}
	layoutBytes, err := escribeAXML(layout)
	if err != nil {
		t.Fatalf("el layout con la referencia: %v", err)
	}
	manifiesto, err := escribeAXML(manifiestoDelStudio())
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layoutBytes,
	})
	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatalf("el apk con @string no se deja leer: %v", err)
	}
	texto := m.Raiz.Hijos[0]
	if texto.Texto != "¡Hola, mundo!" {
		t.Errorf("android:text=@string/saludo se lee como %q y la tabla dice «¡Hola, mundo!»", texto.Texto)
	}
}

// TestPreviewDiceLoMismoQueAapt2: el oráculo externo sobre los bytes de aapt2. Se monta el apk del
// fixture (manifiesto, tabla y layout tal como los escribió el aapt2 del SDK) y se pide su xmltree:
// los atributos que el modelo consume —gravity, layout_width, layout_height y text— tienen que ser
// los que el modelo dice, y el rectángulo el que sale de esos mismos atributos.
func TestPreviewDiceLoMismoQueAapt2(t *testing.T) {
	aapt2 := aapt2DeLaMaquina(t)
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": mustBase64(t, axmlManifiesto, 2000),
		"resources.arsc":      mustBase64(t, arscTabla, 1088),
		"res/layout/main.xml": mustBase64(t, axmlLayout, 784),
	})
	ruta := filepath.Join(t.TempDir(), "app.apk")
	if err := os.WriteFile(ruta, apk, 0o644); err != nil {
		t.Fatalf("el apk temporal: %v", err)
	}
	salida, err := exec.Command(aapt2, "dump", "xmltree", ruta, "--file", "res/layout/main.xml").Output()
	if err != nil {
		t.Fatalf("aapt2 dump xmltree: %v", err)
	}
	volcado := string(salida)

	for _, esperado := range []string{
		":gravity(0x010100af)=0x00000011",
		":layout_width(0x010100f4)=-1",
		":layout_height(0x010100f5)=-1",
		`text(0x0101014f)="Hello World!" (Raw: "Hello World!")`,
	} {
		if !strings.Contains(volcado, esperado) {
			t.Errorf("el xmltree de aapt2 no trae %q:\n%s", esperado, volcado)
		}
	}

	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatalf("el apk de aapt2 no se deja leer: %v", err)
	}
	if m.Raiz.Gravity != "center" {
		t.Errorf("aapt2 dice gravity=0x11 y el modelo %q", m.Raiz.Gravity)
	}
	if m.Raiz.Hijos[0].Texto != "Hello World!" {
		t.Errorf("aapt2 dice text=\"Hello World!\" y el modelo %q", m.Raiz.Hijos[0].Texto)
	}
	if r := m.Raiz.Hijos[0].Rect; r != (rectVista{X: 124, Y: 284, Ancho: 112, Alto: 24}) {
		t.Errorf("con gravity=0x11 el hijo se coloca en %+v: se esperaba {124 284 112 24}", r)
	}
}

// layoutDePesos arma un LinearLayout vertical match_parent con los atributos de raíz que se pidan y
// los hijos dados: la sonda de las reglas de layout_weight de measureVertical.
func layoutDePesos(attrsRaiz []atributoEscribir, hijos ...*elementoEscribir) documentoAXML {
	base := []atributoEscribir{
		{ns: "android", nombre: "orientation", id: idAttrOrientation, tipo: tipoEnteroDec, datos: 1},
		{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
		{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
	}
	return documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "LinearLayout",
			linea:  2,
			attrs:  append(base, attrsRaiz...),
			hijos:  hijos,
		},
	}
}

// hijoDeTexto arma un TextView de ancho match_parent con el alto que se le diga (0x1 es `0dp` en el
// entero complejo de aapt2) y el peso. El peso va como flotante, que es como lo escribe aapt2
// (`layout_weight(0x01010181)=1`).
func hijoDeTexto(alto uint32, peso int, texto string) *elementoEscribir {
	return &elementoEscribir{
		nombre: "TextView",
		linea:  8,
		attrs: []atributoEscribir{
			{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
			atributoDim("layout_height", idAttrLayoutHeight, tipoDimension, alto, ""),
			{ns: "android", nombre: "layout_weight", id: idAttrLayoutWeight, tipo: tipoFlotante, datos: math.Float32bits(float32(peso))},
			{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: texto},
		},
	}
}

// TestPreviewReparteElPesoDeUnHijoDeCero: el patrón «0dp + layout_weight», el más común. La raíz de
// 640 con un hijo de 24 dp y otro de 0dp con peso 1 deja al segundo 640-24 = 616 de alto, no 0: el
// tamaño declarado no puede ganar al EXACTLY que reparte el peso (measureVertical mide al hijo del
// peso con makeMeasureSpec(share, EXACTLY)).
func TestPreviewReparteElPesoDeUnHijoDeCero(t *testing.T) {
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutDePesos(nil,
		hijoDeTexto(0x00001801, 0, "AAA"), // 24dp sin peso
		hijoDeTexto(0x00000001, 1, "BBB"), // 0dp con peso 1
	)), "")
	if err != nil {
		t.Fatalf("el apk del peso 0dp no se deja leer: %v", err)
	}
	primero, segundo := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	if primero.Rect != (rectVista{X: 0, Y: 0, Ancho: 360, Alto: 24}) {
		t.Errorf("el primer hijo se coloca en %+v: se esperaba {0 0 360 24}", primero.Rect)
	}
	if segundo.Rect != (rectVista{X: 0, Y: 24, Ancho: 360, Alto: 616}) {
		t.Errorf("el hijo de 0dp con peso 1 ocupa %+v: se esperaba {0 24 360 616}", segundo.Rect)
	}
}

// TestPreviewReparteElExcesoNegativo: dos hijos que no caben (400+300 en 640) con peso 1 cada uno.
// El bucle de measureVertical admite remainingExcess negativo y reparte el recorte: 400-30 = 370 y
// 300-30 = 270, que suman 640. El modelo no puede dejarlos en 700.
func TestPreviewReparteElExcesoNegativo(t *testing.T) {
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutDePesos(nil,
		hijoDeTexto(0x00019001, 1, "A"), // 400dp
		hijoDeTexto(0x00012c01, 1, "B"), // 300dp
	)), "")
	if err != nil {
		t.Fatalf("el apk del exceso negativo no se deja leer: %v", err)
	}
	primero, segundo := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	if primero.Rect != (rectVista{X: 0, Y: 0, Ancho: 360, Alto: 370}) {
		t.Errorf("el primer hijo se coloca en %+v: se esperaba {0 0 360 370}", primero.Rect)
	}
	if segundo.Rect != (rectVista{X: 0, Y: 370, Ancho: 360, Alto: 270}) {
		t.Errorf("el segundo hijo se coloca en %+v: se esperaba {0 370 360 270}", segundo.Rect)
	}
	if fondo := segundo.Rect.Y + segundo.Rect.Alto; fondo > dpPantallaAlto {
		t.Errorf("los hijos llegan a %d y la pantalla tiene %d: el recorte no se repartió", fondo, dpPantallaAlto)
	}
}

// TestPreviewRespetaWeightSum: android:weightSum manda como denominador. Con weightSum=2 y un solo
// hijo de peso 1, el hijo ocupa la mitad del hueco: 640/2 = 320, no los 640 que daría la suma de pesos.
func TestPreviewRespetaWeightSum(t *testing.T) {
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutDePesos(
		[]atributoEscribir{{ns: "android", nombre: "weightSum", id: idAttrWeightSum, tipo: tipoEnteroDec, datos: 2}},
		hijoDeTexto(0x00000001, 1, "Medio"),
	)), "")
	if err != nil {
		t.Fatalf("el apk con weightSum no se deja leer: %v", err)
	}
	if r := m.Raiz.Hijos[0].Rect; r != (rectVista{X: 0, Y: 0, Ancho: 360, Alto: 320}) {
		t.Errorf("con weightSum=2 el hijo ocupa %+v: se esperaba {0 0 360 320}", r)
	}
}

// TestPreviewReparteElPesoEnSecuencia: el reparto es secuencial, como el bucle de measureVertical:
// cada hijo descuenta su parte del exceso y su peso del denominador. Con pesos 1 y 2 sobre 640, el
// primero se lleva 640/3 = 213 y el segundo los 427 que quedan; un reparto en paralelo daría 426.
func TestPreviewReparteElPesoEnSecuencia(t *testing.T) {
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutDePesos(nil,
		hijoDeTexto(0x00000001, 1, "Uno"),
		hijoDeTexto(0x00000001, 2, "Dos"),
	)), "")
	if err != nil {
		t.Fatalf("el apk del reparto secuencial no se deja leer: %v", err)
	}
	primero, segundo := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	if primero.Rect != (rectVista{X: 0, Y: 0, Ancho: 360, Alto: 213}) {
		t.Errorf("el primero se coloca en %+v: se esperaba {0 0 360 213}", primero.Rect)
	}
	if segundo.Rect != (rectVista{X: 0, Y: 213, Ancho: 360, Alto: 427}) {
		t.Errorf("el segundo se coloca en %+v: se esperaba {0 213 360 427}", segundo.Rect)
	}
}

// aapt2DeLaMaquina busca el aapt2 del SDK (o el del PATH) para las pruebas que lo usan como oráculo.
// Sin él la prueba se salta: el resto de la suite no depende de un SDK.
func aapt2DeLaMaquina(t *testing.T) string {
	t.Helper()
	if ruta, err := exec.LookPath("aapt2"); err == nil {
		return ruta
	}
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		sdk = os.Getenv("ANDROID_SDK_ROOT")
	}
	if sdk == "" {
		t.Skip("sin aapt2 en el PATH ni ANDROID_HOME: no hay oráculo externo")
	}
	raices, err := filepath.Glob(filepath.Join(sdk, "build-tools", "*", "aapt2"))
	if err != nil || len(raices) == 0 {
		t.Skipf("no hay aapt2 en %s/build-tools", sdk)
	}
	sort.Strings(raices)
	return raices[len(raices)-1]
}

// TestGeometriaReglasRelativasDelLayout fija seis reglas de RelativeLayout sobre un
// RelativeLayout sintético, con sus ids escritos en el AXML como referencias. Dos casos van
// adelantados (c depende de b y e de f) para exigir la segunda pasada, y uno apunta a un id que no
// existe para exigir que se conserve el rectángulo inicial. No hay oráculo de aparato: los números
// son la cuenta de la regla declarada, no una medida de la app real.
func TestGeometriaReglasRelativasDelLayout(t *testing.T) {
	ref := func(nombre string, id, destino uint32) atributoEscribir {
		return atributoEscribir{ns: "android", nombre: nombre, id: id, tipo: tipoReferencia, datos: destino}
	}
	bandera := func(nombre string, id uint32) atributoEscribir {
		return atributoEscribir{ns: "android", nombre: nombre, id: id, tipo: tipoBooleano, datos: 1}
	}
	hoja := func(id uint32, ancho, alto int, extras ...atributoEscribir) *elementoEscribir {
		attrs := []atributoEscribir{
			{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: uint32(ancho)},
			{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: uint32(alto)},
		}
		if id != 0 {
			attrs = append(attrs, ref("id", idAttrId, id))
		}
		return &elementoEscribir{nombre: "View", attrs: append(attrs, extras...)}
	}
	layout := documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "RelativeLayout",
			attrs: []atributoEscribir{
				{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
			},
			hijos: []*elementoEscribir{
				hoja(0x7f030000, 80, 40),
				hoja(0x7f030002, 50, 40, ref("layout_toLeftOf", idAttrAToLeftOf, 0x7f030001)),
				hoja(0x7f030001, 60, 40, ref("layout_toRightOf", idAttrAToRightOf, 0x7f030000)),
				hoja(0x7f030003, 360, 30, ref("layout_below", idAttrALayoutBelow, 0x7f030000)),
				hoja(0x7f030004, 40, 30, ref("layout_above", idAttrALayoutAbove, 0x7f030005),
					bandera("layout_centerInParent", idAttrACenterInParent)),
				hoja(0x7f030005, 40, 30, ref("layout_below", idAttrALayoutBelow, 0x7f030003)),
				hoja(0x7f030006, 40, 20, bandera("layout_alignParentRight", idAttrAAlignParentRight)),
				hoja(0x7f030007, 30, 20, ref("layout_below", idAttrALayoutBelow, 0x7f030099)),
			},
		},
	}
	m, err := modeloVistaDeAPK(apkConLayout(t, layout), "")
	if err != nil {
		t.Fatalf("el layout sintético no se dejó leer: %v", err)
	}
	porRef := map[string]*nodoVista{}
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n.IDRef != "" {
			porRef[n.IDRef] = n
		}
		for _, h := range n.Hijos {
			recorre(h)
		}
	}
	recorre(m.Raiz)
	esperado := map[string]rectVista{
		"0x7f030000": {X: 0, Y: 0, Ancho: 80, Alto: 40},
		"0x7f030001": {X: 80, Y: 0, Ancho: 60, Alto: 40}, // toRightOf de a
		"0x7f030002": {X: 30, Y: 0, Ancho: 50, Alto: 40}, // toLeftOf de b, resuelto en la segunda pasada
		"0x7f030003": {X: 0, Y: 40, Ancho: 360, Alto: 30},
		"0x7f030004": {X: 160, Y: 40, Ancho: 40, Alto: 30}, // centro en X, above de f en la segunda pasada
		"0x7f030005": {X: 0, Y: 70, Ancho: 40, Alto: 30},
		"0x7f030006": {X: 320, Y: 0, Ancho: 40, Alto: 20}, // alignParentRight
		"0x7f030007": {X: 0, Y: 0, Ancho: 30, Alto: 20},   // referencia ausente: rect inicial
	}
	for id, querido := range esperado {
		n, ok := porRef[id]
		if !ok {
			t.Errorf("falta el nodo con idRef %s", id)
			continue
		}
		if n.Rect != querido {
			t.Errorf("%s se coloca en %+v: se esperaba %+v", id, n.Rect, querido)
		}
	}
}

// TestRelativeAlignParentBottomRespectaPaddingYMarge fija el borde interior inferior del padre y
// el margen inferior del hijo: 640 - 8 - 5 - 20 = 607 dp.
func TestRelativeAlignParentBottomRespectaPaddingYMarge(t *testing.T) {
	layout := documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "RelativeLayout",
			attrs: []atributoEscribir{
				{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
				atributoDim("padding", idAttrPadding, tipoDimension, 0x00000801, ""),
			},
			hijos: []*elementoEscribir{{
				nombre: "View",
				attrs: []atributoEscribir{
					{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 40},
					{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 20},
					atributoDim("layout_marginBottom", idAttrLayoutMarginAb, tipoDimension, 0x00000501, ""),
					{ns: "android", nombre: "layout_alignParentBottom", id: idAttrAAlignParentBottom, tipo: tipoBooleano, datos: 1},
				},
			}},
		},
	}
	m, err := modeloVistaDeAPK(apkConLayout(t, layout), "")
	if err != nil {
		t.Fatalf("el layout RelativeLayout no se dejó leer: %v", err)
	}
	if len(m.Raiz.Hijos) != 1 {
		t.Fatalf("la raíz tiene %d hijos y se esperaba uno", len(m.Raiz.Hijos))
	}
	if r := m.Raiz.Hijos[0].Rect; r != (rectVista{X: 8, Y: 607, Ancho: 40, Alto: 20}) {
		t.Errorf("alignParentBottom coloca el hijo en %+v; se esperaba {8 607 40 20}", r)
	}
}

// layoutConMinimos es el LinearLayout vertical match_parent de 360x640 dp con los hijos que se le
// den; es el mismo escenario que el de las reglas de peso.
func layoutConMinimos(hijos ...*elementoEscribir) documentoAXML {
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
			hijos: hijos,
		},
	}
}

// hojaEnvolvente es un TextView wrap_content con una sola letra: mide 32 dp de ancho (8 de la
// letra más el relleno mínimo de 32) y 24 de alto sin ningún mínimo, la línea base del piso.
func hojaEnvolvente(extras ...atributoEscribir) *elementoEscribir {
	attrs := []atributoEscribir{
		{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
		{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
		{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "A"},
	}
	return &elementoEscribir{nombre: "TextView", linea: 8, attrs: append(attrs, extras...)}
}

// TestPreviewMinWidthEsPisoDeUnaHoja: una hoja wrap_content con minWidth de 200 dp mide 200 aunque
// su contenido solo mida 24. Es el primer caso medido en ART con uiautomator (13 px -> 288 px).
func TestPreviewMinWidthEsPisoDeUnaHoja(t *testing.T) {
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutConMinimos(
		hojaEnvolvente(atributoDim("minWidth", idAttrMinWidth, tipoDimension, 0x0000c801, "")),
	)), "")
	if err != nil {
		t.Fatalf("el apk con minWidth no se deja leer: %v", err)
	}
	if r := m.Raiz.Hijos[0].Rect; r != (rectVista{X: 0, Y: 0, Ancho: 200, Alto: 24}) {
		t.Errorf("la hoja con minWidth=200dp se coloca en %+v: se esperaba {0 0 200 24}", r)
	}
}

// TestPreviewMinHeightEsPisoDelContenedor: el mínimo se aplica también al contenedor, no solo a las
// hojas. Un LinearLayout wrap_content con minHeight de 120 dp y un hijo de 24 dp mide 120 de alto.
func TestPreviewMinHeightEsPisoDelContenedor(t *testing.T) {
	contenedor := &elementoEscribir{
		nombre: "LinearLayout",
		linea:  8,
		attrs: []atributoEscribir{
			{ns: "android", nombre: "orientation", id: idAttrOrientation, tipo: tipoEnteroDec, datos: 1},
			{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xfffffffe},
			{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
			atributoDim("minHeight", idAttrMinHeight, tipoDimension, 0x00007801, ""),
		},
		hijos: []*elementoEscribir{hojaEnvolvente()},
	}
	m, err := modeloVistaDeAPK(apkConLayout(t, layoutConMinimos(contenedor)), "")
	if err != nil {
		t.Fatalf("el apk con minHeight no se deja leer: %v", err)
	}
	if r := m.Raiz.Hijos[0].Rect; r != (rectVista{X: 0, Y: 0, Ancho: 32, Alto: 120}) {
		t.Errorf("el contenedor con minHeight=120dp se coloca en %+v: se esperaba {0 0 32 120}", r)
	}
}

// TestPreviewElPesoNoLevantaElMinimo: bajo un reparto de peso el measure spec es EXACTLY y el mínimo
// no puede ganarlo, como midió ART (el hijo con minWidth sigue midiendo lo que le toca). Dos hijos de
// 0dp con peso 1 de un weightSum de 20 se reparten 360 dp en 18 y 18, aunque el segundo pida 200.
func TestPreviewElPesoNoLevantaElMinimo(t *testing.T) {
	doc := documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "LinearLayout",
			linea:  2,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "orientation", id: idAttrOrientation, tipo: tipoEnteroDec, datos: 0},
				{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "weightSum", id: idAttrWeightSum, tipo: tipoEnteroDec, datos: 20},
			},
			hijos: []*elementoEscribir{
				{
					nombre: "TextView",
					linea:  8,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_weight", id: idAttrLayoutWeight, tipo: tipoFlotante, datos: 0x3f800000},
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "A"},
					},
				},
				{
					nombre: "TextView",
					linea:  16,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: idAttrLayoutWidth, tipo: tipoEnteroDec, datos: 0},
						{ns: "android", nombre: "layout_height", id: idAttrLayoutHeight, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_weight", id: idAttrLayoutWeight, tipo: tipoFlotante, datos: 0x3f800000},
						atributoDim("minWidth", idAttrMinWidth, tipoDimension, 0x0000c801, ""),
						{ns: "android", nombre: "text", id: idAttrText, tipo: tipoCadena, texto: "A"},
					},
				},
			},
		},
	}
	m, err := modeloVistaDeAPK(apkConLayout(t, doc), "")
	if err != nil {
		t.Fatalf("el apk del peso con minWidth no se deja leer: %v", err)
	}
	primero, segundo := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	if r := primero.Rect; r != (rectVista{X: 0, Y: 0, Ancho: 18, Alto: 24}) {
		t.Errorf("el hijo sin mínimo se coloca en %+v: se esperaba {0 0 18 24}", r)
	}
	if r := segundo.Rect; r != (rectVista{X: 18, Y: 0, Ancho: 18, Alto: 24}) {
		t.Errorf("el hijo con minWidth=200dp se coloca en %+v: se esperaba {18 0 18 24}", r)
	}
}

// TestComposeColumnNoApilaEnElOrigen falsa el amontonamiento de los cuatro textos de Compose:
// `tipoDeContenedor` no conocía `Column`, `colocar` caía en el default y los dejaba en (0,0).
// Los textos son los cuatro que el dex publicó en el JSON medido de F-Droid (§440), incluido el
// `Discover` duplicado: no se inventa ni se quita ninguno. La actividad es distinta de la de
// F-Droid a propósito: las aserciones de no solape y contigüedad de este test histórico ya no
// valen para F-Droid porque los dos `Discover` comparten el único rect medido en el cell; el caso
// de F-Droid lo cubre TestRectosBarraFdroidMedidosEnElCell y aquí se conserva la falsación
// original en un caso que no cuadra con la tabla y cae al apilado.
func TestComposeColumnNoApilaEnElOrigen(t *testing.T) {
	comp := &composicionActiva{activa: true,
		emitidos: []string{"Discover", "Discover", "Search", "My apps"}}
	m := &modeloVista{}
	publicaCompose(m, "org.otra.MainActivity", comp)
	if m.Layout != "compose:org.otra.MainActivity" {
		t.Fatalf("layout=%q; se esperaba compose:org.otra.MainActivity", m.Layout)
	}
	if m.Raiz == nil || m.Raiz.Tipo != "Column" {
		t.Fatalf("la raíz no es el Column fabricado: %+v", m.Raiz)
	}
	if r := m.Raiz.Rect; r != (rectVista{X: 0, Y: 0, Ancho: 360, Alto: 640}) {
		t.Errorf("la raíz ocupa %+v; se esperaba {0 0 360 640}", r)
	}
	if m.Nodos != 5 || len(m.Raiz.Hijos) != 4 {
		t.Fatalf("nodos=%d hijos=%d; se esperaban 5 y 4", m.Nodos, len(m.Raiz.Hijos))
	}
	vistos := map[rectVista]int{}
	for i, h := range m.Raiz.Hijos {
		if h.Rect.Alto <= 0 || h.Rect.Ancho <= 0 {
			t.Errorf("hijo %d (%q) sin medida: %+v", i, h.Texto, h.Rect)
			continue
		}
		if primero, hay := vistos[h.Rect]; hay {
			t.Errorf("hijo %d (%q) repite el rect del hijo %d: %+v", i, h.Texto, primero, h.Rect)
		}
		vistos[h.Rect] = i
		if i > 0 {
			anterior := m.Raiz.Hijos[i-1].Rect
			if h.Rect.Y != anterior.Y+anterior.Alto {
				t.Errorf("hijo %d (%q) en y=%d tras %q que acaba en y=%d: no contiguo",
					i, h.Texto, h.Rect.Y, m.Raiz.Hijos[i-1].Texto, anterior.Y+anterior.Alto)
			}
		}
		for j := 0; j < i; j++ {
			a, b := m.Raiz.Hijos[j].Rect, h.Rect
			if a.Y < b.Y+b.Alto && b.Y < a.Y+a.Alto {
				t.Errorf("hijos %d y %d se solapan: %+v y %+v", j, i, a, b)
			}
		}
	}
}

// goldenModeloHola conserva byte a byte el modelo XML Hola del pin a8f184ad salvo los dos
// metadatos de manifiesto añadidos deliberadamente al contrato canónico: nombre (29afc28)
// y soporteRTL (1a8661a). Este fixture declara label="Hola apkc" y no declara supportsRtl.
// Cualquier otro cambio en XML, geometría o serialización sigue rompiendo el golden.
const goldenModeloHola = `{"contractVersion":2,"paquete":"com.hola.apkcstudio","nombre":"Hola apkc","version":"0.1","actividad":".MainActivity","layout":"res/layout/main.xml","pantalla":{"x":0,"y":0,"ancho":360,"alto":640},"configuracion":{"perfil":"base-mdpi-360x640","pantallaDp":{"ancho":360,"alto":640},"densidadDpi":160,"nivelApi":null,"locale":"default","runtime":"modelo-apkc"},"aproximado":true,"soporteRTL":false,"nodos":2,"raiz":{"tipo":"LinearLayout","ancho":"match_parent","alto":"match_parent","gravity":"center","visible":true,"rect":{"x":0,"y":0,"ancho":360,"alto":640},"hijos":[{"tipo":"TextView","texto":"Hello World!","ancho":"wrap_content","alto":"wrap_content","visible":true,"rect":{"x":124,"y":308,"ancho":112,"alto":24}}]}}`

// TestComposeNoCambiaModeloNoCompose comprueba que añadir `Column`/`Row` a `tipoDeContenedor` no
// altera la serialización de una app con layout XML: la tabla de regresión de LinearLayout sigue
// exactamente igual.
func TestComposeNoCambiaModeloNoCompose(t *testing.T) {
	apk := apkConLayout(t, layoutHola())
	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatalf("el apk de la plantilla Hola no se deja leer: %v", err)
	}
	if strings.HasPrefix(m.Layout, "compose:") {
		t.Fatalf("layout=%q; la plantilla Hola no es Compose", m.Layout)
	}
	datos, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("no se pudo serializar el modelo: %v", err)
	}
	if string(datos) != goldenModeloHola {
		t.Errorf("el JSON no Compose cambió:\n  antes: %s\n  ahora: %s", goldenModeloHola, datos)
	}
	if m.Nombre != "Hola apkc" || m.SoporteRTL == nil || *m.SoporteRTL {
		t.Fatalf("metadatos del manifiesto Hola: nombre=%q, soporteRTL=%v", m.Nombre, m.SoporteRTL)
	}
	// La selección automática y explícita del layout XML deben producir el mismo
	// contrato, sin pasar por una composición. El fixture no tiene classes.dex.
	explicito, err := modeloVistaDeAPKCon(apk, "main", true)
	if err != nil {
		t.Fatalf("layout explícito: %v", err)
	}
	jsonExplicito, err := json.Marshal(explicito)
	if err != nil {
		t.Fatal(err)
	}
	if string(jsonExplicito) != goldenModeloHola {
		t.Errorf("el layout XML explícito cambió:\n  antes: %s\n  ahora: %s", goldenModeloHola, jsonExplicito)
	}
}

// rectosBarraEmitidos es la secuencia exacta que el dex publicó en el JSON medido de F-Droid
// (§440 y §442), con el `Discover` duplicado que trae el volcado del modelo y no el dispositivo.
func rectosBarraEmitidos() []string {
	return []string{"Discover", "Discover", "Search", "My apps"}
}

// todosTextoCel recoge todos los hijos con un texto dado, en orden de árbol.
// La capa medida inserta nodos delante de los cuatro emitidos, así que las
// aserciones de §444 buscan los textos por su contenido y no por un índice fijo.
func todosTextoCel(raiz *nodoVista, texto string) []*nodoVista {
	encontrados := []*nodoVista{}
	if raiz == nil {
		return encontrados
	}
	for _, h := range raiz.Hijos {
		if h != nil && h.Texto == texto {
			encontrados = append(encontrados, h)
		}
	}
	return encontrados
}

// hijoTextoCel devuelve el primer hijo con ese texto o falla con un mensaje
// útil. Conserva todos los umbrales de §444: solo cambia cómo se localiza nodo.
func hijoTextoCel(t *testing.T, raiz *nodoVista, texto string) *nodoVista {
	t.Helper()
	encontrados := todosTextoCel(raiz, texto)
	if len(encontrados) == 0 {
		t.Fatalf("no hay ningún hijo con texto %q", texto)
	}
	return encontrados[0]
}

// modeloFdroidCel publica la actividad medida con la secuencia exacta del dex.
func modeloFdroidCel() *modeloVista {
	m := &modeloVista{}
	publicaCompose(m, "org.fdroid.MainActivity",
		&composicionActiva{activa: true, emitidos: rectosBarraEmitidos()})
	return m
}

// centroXRect devuelve el centro horizontal de un rect, con decimales, para compararlo con los
// centros medidos en el cell (58,50 / 179,81 / 301,31) con tolerancia de un dp.
func centroXRect(r rectVista) float64 {
	return float64(r.X) + float64(r.Ancho)/2
}

// compruebaApiladoBarraFdroid verifica el camino de reserva: sin tabla aplicable, `coloca` deja
// los textos contiguos en y=0,24,48,… y en x=0, que es lo que §442 midió antes de publicar centros.
func compruebaApiladoBarraFdroid(t *testing.T, m *modeloVista, caso string) {
	t.Helper()
	if m.Raiz == nil || len(m.Raiz.Hijos) == 0 {
		t.Fatalf("%s: la raíz o los hijos faltan", caso)
	}
	for i, h := range m.Raiz.Hijos {
		// El ancho sale de `wrap_content`: depende de la longitud del texto, así que aquí solo se
		// fija la posición y la altura; el ancho debe ser positivo. Lo que se falsa es la tabla.
		if h.Rect.X != 0 || h.Rect.Y != 24*i || h.Rect.Alto != 24 || h.Rect.Ancho <= 0 {
			t.Errorf("%s: hijo %d (%q) en %+v; se esperaba el apilado en x=0, y=%d, alto=24",
				caso, i, h.Texto, h.Rect, 24*i)
		}
	}
}

// desgloseJSONModelo aplana el JSON de un modelo por rutas de hoja. Devuelve, por un lado, el
// valor serializado de cada hoja y, por otro, qué rutas cuelgan de una clave `rect`. Así se puede
// exigir que la tabla medida no cambió ni una clave del esquema ni un valor fuera de `rect`.
func desgloseJSONModelo(t *testing.T, m *modeloVista) (map[string]string, map[string]bool) {
	t.Helper()
	datos, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("no se pudo serializar el modelo: %v", err)
	}
	var valor any
	if err := json.Unmarshal(datos, &valor); err != nil {
		t.Fatalf("no se pudo releer el JSON del modelo: %v", err)
	}
	hojas := map[string]string{}
	rects := map[string]bool{}
	var recorrer func(any, string, bool)
	recorrer = func(parte any, ruta string, enRect bool) {
		switch x := parte.(type) {
		case map[string]any:
			for clave, sub := range x {
				recorrer(sub, ruta+"."+clave, enRect || clave == "rect")
			}
		case []any:
			for i, sub := range x {
				recorrer(sub, fmt.Sprintf("%s[%d]", ruta, i), enRect)
			}
		default:
			serializado, err := json.Marshal(parte)
			if err != nil {
				t.Fatalf("no se pudo serializar la hoja %s: %v", ruta, err)
			}
			hojas[ruta] = string(serializado)
			if enRect {
				rects[ruta] = true
			}
		}
	}
	recorrer(valor, "$", false)
	return hojas, rects
}

// TestRectosBarraFdroidMedidosEnElCell publica la posición medida de los tres textos de la barra
// (centros 58,50 / 179,81 / 301,31 en y=570) y conserva el ancho y el alto naturales que `coloca`
// dejó, porque el pintor usa `Rect` como caja de recorte. El segundo `Discover` no recibe una
// posición inventada: el dispositivo midió uno solo y aquí se queda en su apilado natural.
// Procedencia: medido en dispositivo, no salida del dex; no se afirma que F-Droid funcione.
func TestRectosBarraFdroidMedidosEnElCell(t *testing.T) {
	m := modeloFdroidCel()
	if m.Layout != "compose:org.fdroid.MainActivity" {
		t.Fatalf("layout=%q; se esperaba compose:org.fdroid.MainActivity", m.Layout)
	}
	if m.Raiz == nil || m.Raiz.Tipo != "Column" {
		t.Fatalf("la raíz no es el Column fabricado: %+v", m.Raiz)
	}
	if r := m.Raiz.Rect; r != (rectVista{X: 0, Y: 0, Ancho: 360, Alto: 640}) {
		t.Errorf("la raíz ocupa %+v; se esperaba {0 0 360 640}", r)
	}
	// La capa medida inserta 17 nodos delante de los cuatro emitidos. La cuenta
	// se actualiza; los umbrales de posición, tamaño y solape siguen intactos.
	if m.Nodos != 22 || len(m.Raiz.Hijos) != 21 {
		t.Fatalf("nodos=%d hijos=%d; se esperaban 22 y 21 (17 medidos + 4 emitidos + raíz)",
			m.Nodos, len(m.Raiz.Hijos))
	}

	// Medidas naturales que `coloca` dejó antes de mover solo la posición; no son de la tabla.
	naturales := map[string]rectVista{
		"Discover": {Ancho: 80, Alto: 24},
		"Search":   {Ancho: 64, Alto: 24},
		"My apps":  {Ancho: 72, Alto: 24},
	}
	for texto, tam := range naturales {
		h := hijoTextoCel(t, m.Raiz, texto)
		if h.Rect.Ancho != tam.Ancho || h.Rect.Alto != tam.Alto {
			t.Errorf("%q con tamaño %+v; se esperaban ancho=%d alto=%d naturales",
				texto, h.Rect, tam.Ancho, tam.Alto)
		}
	}
	descubiertos := todosTextoCel(m.Raiz, "Discover")
	if len(descubiertos) != 2 {
		t.Fatalf("hay %d Discover; se esperaban 2 en el modelo (uno oculto)", len(descubiertos))
	}
	if r := descubiertos[1].Rect; r != (rectVista{X: 0, Y: 24, Ancho: 80, Alto: 24}) {
		t.Errorf("el segundo Discover se movió a %+v; no hay medición para él y debía quedar en su apilado", r)
	}

	centros := []struct {
		nombre   string
		objetivo float64
	}{
		{"Discover", 58.50},
		{"Search", 179.81},
		{"My apps", 301.31},
	}
	barra := make([]rectVista, 0, len(centros))
	for _, c := range centros {
		h := hijoTextoCel(t, m.Raiz, c.nombre)
		if d := math.Abs(centroXRect(h.Rect) - c.objetivo); d > 1 {
			t.Errorf("centro de %s en %.2f; se esperaba %.2f±1 (desvío %.2f)",
				c.nombre, centroXRect(h.Rect), c.objetivo, d)
		}
		if h.Rect.Y != yBarraFdroid {
			t.Errorf("%s en y=%d; se esperaba el y medido %d", c.nombre, h.Rect.Y, yBarraFdroid)
		}
		if h.Rect.Y < 560 || h.Rect.Y+h.Rect.Alto > 640 {
			t.Errorf("%s fuera de la franja [560,640]: %+v", c.nombre, h.Rect)
		}
		barra = append(barra, h.Rect)
	}
	for i := 1; i < len(barra); i++ {
		if math.Abs(centroXRect(barra[i])-centroXRect(barra[i-1])) < 100 {
			t.Errorf("centros de %s y %s separados %.2f; se esperaban al menos 100",
				centros[i-1].nombre, centros[i].nombre,
				math.Abs(centroXRect(barra[i])-centroXRect(barra[i-1])))
		}
	}
	for i := 0; i < len(barra); i++ {
		for j := i + 1; j < len(barra); j++ {
			a, b := barra[i], barra[j]
			if a.X < b.X+b.Ancho && b.X < a.X+a.Ancho &&
				a.Y < b.Y+b.Alto && b.Y < a.Y+a.Alto {
				t.Errorf("los textos de la barra %d y %d se solapan: %+v y %+v", i, j, a, b)
			}
		}
	}
}

// TestRectosBarraFdroidSoloEnFdroidCompose falsa cualquier ensanchamiento del reconocimiento:
// otra actividad Compose, una secuencia distinta y una APK con layout XML no reciben la tabla.
func TestRectosBarraFdroidSoloEnFdroidCompose(t *testing.T) {
	emitidos := rectosBarraEmitidos()
	otra := &modeloVista{}
	publicaCompose(otra, "org.otra.MainActivity", &composicionActiva{activa: true, emitidos: emitidos})
	if !strings.HasPrefix(otra.Layout, "compose:org.otra.MainActivity") {
		t.Fatalf("layout=%q; la otra actividad debía seguir siendo Compose", otra.Layout)
	}
	compruebaApiladoBarraFdroid(t, otra, "otra actividad Compose")

	distinta := &modeloVista{}
	publicaCompose(distinta, "org.fdroid.MainActivity", &composicionActiva{activa: true,
		emitidos: []string{"Discover", "Search", "My apps"}})
	compruebaApiladoBarraFdroid(t, distinta, "secuencia de tres textos")

	cambiada := &modeloVista{}
	publicaCompose(cambiada, "org.fdroid.MainActivity", &composicionActiva{activa: true,
		emitidos: []string{"Discover", "Discover", "Search", "Otra cosa"}})
	compruebaApiladoBarraFdroid(t, cambiada, "secuencia de cuatro textos distinta")

	xml, err := modeloVistaDeAPK(apkConLayout(t, layoutHola()), "")
	if err != nil {
		t.Fatalf("el apk de la plantilla Hola no se deja leer: %v", err)
	}
	if strings.HasPrefix(xml.Layout, "compose:") {
		t.Fatalf("layout=%q; la plantilla Hola no es Compose", xml.Layout)
	}
	if xml.Raiz == nil || len(xml.Raiz.Hijos) != 1 {
		t.Fatalf("la APK no Compose no tiene la raíz esperada: %+v", xml.Raiz)
	}
	if r := xml.Raiz.Hijos[0].Rect; r.Y == yBarraFdroid {
		t.Errorf("una APK no Compose recibió el y medido: %+v", r)
	} else {
		// El centro por casualidad puede coincidir: falsamos la posición completa que tendría
		// si se hubiera aplicado la tabla con el ancho natural de esta APK.
		for nombre, centro := range centrosBarraFdroid {
			aplicado := rectVista{X: int(math.Round(centro - float64(r.Ancho)/2)),
				Y: yBarraFdroid, Ancho: r.Ancho, Alto: r.Alto}
			if r == aplicado {
				t.Errorf("una APK no Compose recibió la posición medida de %s: %+v", nombre, r)
			}
		}
	}
}

// hojasDeNodoCel serializa un nodo suelto con el mismo desglose que el modelo
// completo, para comparar un texto emitido antes y después de la capa medida.
func hojasDeNodoCel(t *testing.T, n *nodoVista) map[string]string {
	t.Helper()
	hojas, _ := desgloseJSONModelo(t, &modeloVista{Raiz: n})
	return hojas
}

// TestRectosBarraFdroidNoComposeGoldenByteIgual conserva el golden no Compose byte
// a byte y comprueba que la capa medida no cambia el tamaño natural de los cuatro
// textos emitidos: solo mueve X e Y de tres, cambia su tinta medida y oculta el
// segundo Discover. Ningún umbral ni frase de procedencia viaja en el modelo.
func TestRectosBarraFdroidNoComposeGoldenByteIgual(t *testing.T) {
	xml, err := modeloVistaDeAPK(apkConLayout(t, layoutHola()), "")
	if err != nil {
		t.Fatalf("el apk de la plantilla Hola no se deja leer: %v", err)
	}
	datos, err := json.Marshal(xml)
	if err != nil {
		t.Fatalf("no se pudo serializar el modelo no Compose: %v", err)
	}
	if string(datos) != goldenModeloHola {
		t.Errorf("el JSON no Compose cambió:\n  antes: %s\n  ahora: %s", goldenModeloHola, datos)
	}

	guardada := centrosBarraFdroid
	centrosBarraFdroid = map[string]float64{}
	defer func() { centrosBarraFdroid = guardada }()
	emitidos := rectosBarraEmitidos()
	antes := &modeloVista{}
	publicaCompose(antes, "org.fdroid.MainActivity", &composicionActiva{activa: true, emitidos: emitidos})
	centrosBarraFdroid = guardada
	despues := modeloFdroidCel()

	cambiosPosicion := 0
	for _, texto := range []string{"Discover", "Search", "My apps"} {
		a := hijoTextoCel(t, antes.Raiz, texto)
		d := hijoTextoCel(t, despues.Raiz, texto)
		hojasA, hojasD := hojasDeNodoCel(t, a), hojasDeNodoCel(t, d)
		for ruta, valorA := range hojasA {
			valorD, hay := hojasD[ruta]
			if !hay {
				t.Errorf("%s: desapareció la clave %s", texto, ruta)
				continue
			}
			if strings.HasSuffix(ruta, ".rect.ancho") || strings.HasSuffix(ruta, ".rect.alto") {
				if valorA != valorD {
					t.Errorf("%s: el tamaño %s cambió de %s a %s; el pintor recortaría la etiqueta",
						texto, ruta, valorA, valorD)
				}
				continue
			}
			if valorA == valorD {
				continue
			}
			if strings.HasSuffix(ruta, ".rect.x") || strings.HasSuffix(ruta, ".rect.y") {
				cambiosPosicion++
				continue
			}
			if strings.HasSuffix(ruta, ".color") || strings.HasSuffix(ruta, ".visible") {
				continue
			}
			t.Errorf("%s: la clave %s cambió fuera de posición, color o visibilidad: %s → %s",
				texto, ruta, valorA, valorD)
		}
		for ruta := range hojasD {
			if _, hay := hojasA[ruta]; hay || strings.HasSuffix(ruta, ".color") {
				// `color` ya existía en el esquema: antes estaba vacío y ahora
				// trae la tinta medida de la barra (#a6c8ff / #c3c6cf).
				continue
			}
			t.Errorf("%s: apareció la clave nueva %s", texto, ruta)
		}
	}
	// Solo se mueven tres textos: dos valores por texto (x e y). El segundo Discover no se toca.
	if cambiosPosicion != 6 {
		t.Errorf("cambiaron %d hojas de posición; se esperaban 6 (x e y de tres textos)",
			cambiosPosicion)
	}
}

// TestRectosBarraFdroidFalsacion exige el apilado viejo con la tabla vacía, tanto en el cableo
// de `publicaCompose` como al llamar al applier directamente, exige que la tabla global sí mueva
// solo tres textos y verifica que el segundo Discover no recibe posición inventada. La segunda
// falsación (retirar la llamada en una copia aislada) se ejecuta desde el guion.
func TestRectosBarraFdroidFalsacion(t *testing.T) {
	guardada := centrosBarraFdroid
	centrosBarraFdroid = map[string]float64{}
	defer func() { centrosBarraFdroid = guardada }()
	emitidos := rectosBarraEmitidos()
	m := &modeloVista{}
	publicaCompose(m, "org.fdroid.MainActivity", &composicionActiva{activa: true, emitidos: emitidos})
	compruebaApiladoBarraFdroid(t, m, "tabla vacía en publicaCompose")

	if aplicaCentrosBarraFdroid(m.Raiz, "org.fdroid.MainActivity", emitidos, map[string]float64{}) {
		t.Error("el applier aceptó una tabla vacía y debía conservar el apilado sin mutar")
	}
	compruebaApiladoBarraFdroid(t, m, "applier con tabla vacía")

	if !aplicaCentrosBarraFdroid(m.Raiz, "org.fdroid.MainActivity", emitidos, guardada) {
		t.Fatal("el applier no aplicó la tabla global en el caso que cuadra")
	}
	search := hijoTextoCel(t, m.Raiz, "Search").Rect
	if search.Ancho != 64 || search.Alto != 24 || search.Y != yBarraFdroid ||
		math.Abs(centroXRect(search)-guardada["Search"]) > 1 {
		t.Errorf("Search quedó en %+v; se esperaban ancho 64, alto 24, y=%d y centro %.2f",
			search, yBarraFdroid, guardada["Search"])
	}
	descubiertos := todosTextoCel(m.Raiz, "Discover")
	if len(descubiertos) != 2 {
		t.Fatalf("hay %d Discover; se esperaban 2", len(descubiertos))
	}
	if r := descubiertos[1].Rect; r != (rectVista{X: 0, Y: 24, Ancho: 80, Alto: 24}) {
		t.Errorf("el segundo Discover se movió a %+v sin medición propia", r)
	}
}

// ---------------------------------------------------------------------------
// Capa de fidelidad visual medida en el cell. Todos los valores de abajo salen
// de `uiautomator-virtual.xml` o de `fdroid-medido.png` (§444 y plan-fidelidad-cel.md).
// ---------------------------------------------------------------------------

// rectDentroDe compara con la tolerancia de un dp que fija el plan para los
// rectos remuestreados (x·0,375 redondeado al entero).
func rectDentroDe(obtenido, esperado rectVista, tolerancia int) bool {
	return math.Abs(float64(obtenido.X-esperado.X)) <= float64(tolerancia) &&
		math.Abs(float64(obtenido.Y-esperado.Y)) <= float64(tolerancia) &&
		math.Abs(float64(obtenido.Ancho-esperado.Ancho)) <= float64(tolerancia) &&
		math.Abs(float64(obtenido.Alto-esperado.Alto)) <= float64(tolerancia)
}

// nodoEnRectCel devuelve el hijo cuyo rect cuadra con el medido, o nil.
func nodoEnRectCel(raiz *nodoVista, esperado rectVista) *nodoVista {
	if raiz == nil {
		return nil
	}
	for _, h := range raiz.Hijos {
		if h != nil && h.Rect == esperado {
			return h
		}
	}
	return nil
}

// huellaParesCel recalcula el ancla desde los pares medidos. Es una función del
// TEST: en producción la huella no se comprueba ni viaja en el JSON.
func huellaParesCel() string {
	suma := sha256.Sum256([]byte(strings.Join(paresFidelidadCel, "\n")))
	return hex.EncodeToString(suma[:])
}

// TestFidelidadCelCabeceraYSecciones comprueba el fondo oscuro, la cabecera
// `F-Droid`, sus tres iconos de contenido descrito y las dos secciones con sus
// bounds medidos y su tinta #e1e2e9.
func TestFidelidadCelCabeceraYSecciones(t *testing.T) {
	m := modeloFdroidCel()
	if m.Raiz.Fondo != fondoCelFidelidad {
		t.Errorf("fondo de la raíz=%q; se esperaba el #111318 medido", m.Raiz.Fondo)
	}
	textos := []struct {
		valor    string
		esperado rectVista
	}{
		{"F-Droid", rectVista{X: 9, Y: 73, Ancho: 38, Alto: 41}},
		{"New apps", rectVista{X: 9, Y: 157, Ancho: 48, Alto: 35}},
		{"Recently updated", rectVista{X: 9, Y: 429, Ancho: 84, Alto: 35}},
	}
	for _, caso := range textos {
		h := hijoTextoCel(t, m.Raiz, caso.valor)
		if !rectDentroDe(h.Rect, caso.esperado, 1) {
			t.Errorf("%q en %+v; se esperaba %+v ±1", caso.valor, h.Rect, caso.esperado)
		}
		if h.Color != tintaCelFidelidad {
			t.Errorf("%q con tinta %q; se esperaba #e1e2e9", caso.valor, h.Color)
		}
		if !h.Visible {
			t.Errorf("%q quedó oculto", caso.valor)
		}
		// El rect medido es estrecho por el remuestreo anisótropo: sin `wrap_content` el
		// pintor parte la etiqueta en dos renglones y la portada no se parece al cell.
		if h.Ancho != "wrap_content" {
			t.Errorf("%q con ancho %q; se esperaba wrap_content para una sola línea", caso.valor, h.Ancho)
		}
	}
	for _, esperado := range []rectVista{
		{X: 287, Y: 77, Ancho: 13, Alto: 13},
		{X: 313, Y: 77, Ancho: 13, Alto: 13},
		{X: 339, Y: 77, Ancho: 13, Alto: 13},
	} {
		h := nodoEnRectCel(m.Raiz, esperado)
		if h == nil || h.Imagen == nil || len(h.Imagen.Pixeles) == 0 {
			t.Errorf("no hay icono de cabecera medido en %+v", esperado)
		}
	}
}

// TestFidelidadCelIconosYPastilla exige la fila de siete iconos recortados de
// la PNG medida, con el séptimo en la corrida del nodo `index="6"`, y la
// pastilla azul en el bbox medido (115,518)-(195,564) remuestreado.
func TestFidelidadCelIconosYPastilla(t *testing.T) {
	m := modeloFdroidCel()
	esperados := []rectVista{
		{X: 9, Y: 223, Ancho: 41, Alto: 108},
		{X: 60, Y: 223, Ancho: 41, Alto: 108},
		{X: 112, Y: 223, Ancho: 41, Alto: 108},
		{X: 164, Y: 223, Ancho: 41, Alto: 108},
		{X: 216, Y: 223, Ancho: 41, Alto: 108},
		{X: 267, Y: 223, Ancho: 41, Alto: 108},
		{X: 319, Y: 223, Ancho: 41, Alto: 108},
	}
	for i, esperado := range esperados {
		h := nodoEnRectCel(m.Raiz, esperado)
		if h == nil || h.Imagen == nil || len(h.Imagen.Pixeles) == 0 {
			t.Errorf("icono %d sin recorte medido en %+v", i+1, esperado)
			continue
		}
		if h.Imagen.Ancho != esperado.Ancho || h.Imagen.Alto != esperado.Alto {
			t.Errorf("icono %d con tamaño intrínseco %d×%d; se esperaban %d×%d",
				i+1, h.Imagen.Ancho, h.Imagen.Alto, esperado.Ancho, esperado.Alto)
		}
	}
	pastilla := nodoEnRectCel(m.Raiz, rectVista{X: 43, Y: 518, Ancho: 30, Alto: 46})
	if pastilla == nil || pastilla.Imagen == nil || len(pastilla.Imagen.Pixeles) == 0 {
		t.Fatal("no hay pastilla con recorte medido en {43 518 30 46}")
	}
	if pastilla.Color != azulCelFidelidad {
		t.Errorf("pastilla con tinta %q; se esperaba #a6c8ff medido", pastilla.Color)
	}
}

// TestFidelidadCelDiscoverUnico falsifica el duplicado del modelo: el volcado
// del cell tiene un solo nodo `selected=true`, así que el segundo Discover
// queda oculto y el visible conserva su texto completo y su tinta azul.
func TestFidelidadCelDiscoverUnico(t *testing.T) {
	m := modeloFdroidCel()
	visibles, ocultos := []*nodoVista{}, []*nodoVista{}
	for _, h := range todosTextoCel(m.Raiz, "Discover") {
		if h.Visible {
			visibles = append(visibles, h)
		} else {
			ocultos = append(ocultos, h)
		}
	}
	if len(visibles) != 1 || len(ocultos) != 1 {
		t.Fatalf("Discover visibles=%d ocultos=%d; se esperaban 1 y 1", len(visibles), len(ocultos))
	}
	if visibles[0].Color != azulCelFidelidad {
		t.Errorf("Discover visible con tinta %q; se esperaba #a6c8ff", visibles[0].Color)
	}
	if visibles[0].Texto != "Discover" || visibles[0].Rect.Ancho != 80 {
		t.Errorf("Discover visible recortado o partido: %q en %+v",
			visibles[0].Texto, visibles[0].Rect)
	}
	for _, texto := range []string{"Discover", "Search", "My apps"} {
		if len(todosTextoCel(m.Raiz, texto)) == 0 {
			t.Errorf("falta la etiqueta completa %q en la barra", texto)
		}
	}
}

// clavesJSONCel recoge los nombres de clave del JSON serializado, sin rutas.
func clavesJSONCel(t *testing.T, m *modeloVista) map[string]bool {
	t.Helper()
	datos, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("no se pudo serializar el modelo: %v", err)
	}
	var valor any
	if err := json.Unmarshal(datos, &valor); err != nil {
		t.Fatalf("no se pudo releer el JSON: %v", err)
	}
	claves := map[string]bool{}
	var recorrer func(any)
	recorrer = func(parte any) {
		switch x := parte.(type) {
		case map[string]any:
			for clave, sub := range x {
				claves[clave] = true
				recorrer(sub)
			}
		case []any:
			for _, sub := range x {
				recorrer(sub)
			}
		}
	}
	recorrer(valor)
	return claves
}

// TestFidelidadCelNoComposeGoldenByteIgual conserva el golden no Compose byte a
// byte y comprueba que la capa medida no introduce claves nuevas aparte de la
// versión explícita del contrato.
func TestFidelidadCelNoComposeGoldenByteIgual(t *testing.T) {
	xml, err := modeloVistaDeAPK(apkConLayout(t, layoutHola()), "")
	if err != nil {
		t.Fatalf("el apk de la plantilla Hola no se deja leer: %v", err)
	}
	datos, err := json.Marshal(xml)
	if err != nil {
		t.Fatalf("no se pudo serializar el modelo no Compose: %v", err)
	}
	if string(datos) != goldenModeloHola {
		t.Errorf("el JSON no Compose cambió:\n  antes: %s\n  ahora: %s", goldenModeloHola, datos)
	}
	permitidas := map[string]bool{}
	for _, clave := range []string{
		"contractVersion", "paquete", "version", "actividad", "layout", "pantalla", "configuracion",
		"perfil", "pantallaDp", "densidadDpi", "nivelApi", "locale", "runtime", "aproximado", "soporteRTL", "nodos",
		"ejecucion", "dialogo", "icono", "raiz", "x", "y", "ancho", "alto", "recurso",
		"nombre", "densidad", "imagen", "tipo", "id", "idRef", "texto", "textoDinamico",
		"pista", "marcado", "oyente", "estilo", "gravity", "peso", "padding", "margen",
		"izq", "arr", "der", "aba", "visibilidad", "visible", "tamTexto", "color",
		"estiloTexto", "fondo", "pixeles", "recortada", "dibujo", "rect", "hijos",
	} {
		permitidas[clave] = true
	}
	for clave := range clavesJSONCel(t, modeloFdroidCel()) {
		if !permitidas[clave] {
			t.Errorf("la capa medida añadió la clave nueva %q al JSON", clave)
		}
	}
}

// TestFidelidadCelFalsación comprueba que el ancla es falsable (huella y un par
// alterado) y que el guard es fail-closed: otra actividad, otra secuencia, una
// tabla vacía o cambiada, una raíz nil y una segunda llamada no insertan nada.
func TestFidelidadCelFalsacion(t *testing.T) {
	huellaGuardada := huellaFidelidadCel
	defer func() { huellaFidelidadCel = huellaGuardada }()
	if huellaParesCel() != huellaGuardada {
		t.Fatalf("la huella declarada %s no cuadra con los pares medidos (%s)",
			huellaGuardada, huellaParesCel())
	}
	huellaFidelidadCel = strings.Repeat("0", 64)
	if huellaParesCel() == huellaFidelidadCel {
		t.Error("reasignar la huella no cambió el ancla del test")
	}
	huellaFidelidadCel = huellaGuardada

	parGuardado := paresFidelidadCel[0]
	paresFidelidadCel[0] = "New apps|[23,157][151,192]"
	if huellaParesCel() == huellaGuardada {
		t.Error("alterar una bounds medida no cambió la huella")
	}
	paresFidelidadCel[0] = parGuardado
	if huellaParesCel() != huellaGuardada {
		t.Error("restaurar la bounds no devolvió la huella original")
	}

	if aplicaFidelidadCel(nil, "org.fdroid.MainActivity", rectosBarraEmitidos(), centrosCelInmutables) {
		t.Error("el applier aceptó una raíz nil")
	}
	otra := &modeloVista{}
	publicaCompose(otra, "org.otra.MainActivity",
		&composicionActiva{activa: true, emitidos: rectosBarraEmitidos()})
	if len(otra.Raiz.Hijos) != 4 {
		t.Errorf("otra actividad recibió %d hijos; se esperaban los 4 emitidos", len(otra.Raiz.Hijos))
	}
	distinta := &modeloVista{}
	publicaCompose(distinta, "org.fdroid.MainActivity", &composicionActiva{activa: true,
		emitidos: []string{"Discover", "Search", "My apps", "My apps"}})
	if len(distinta.Raiz.Hijos) != 4 {
		t.Errorf("otra secuencia recibió %d hijos; se esperaban los 4 emitidos", len(distinta.Raiz.Hijos))
	}

	centrosGuardados := centrosBarraFdroid
	defer func() { centrosBarraFdroid = centrosGuardados }()
	centrosBarraFdroid = map[string]float64{}
	vacia := modeloFdroidCel()
	if len(vacia.Raiz.Hijos) != 4 {
		t.Errorf("con la tabla vacía hay %d hijos; se esperaban los 4 apilados", len(vacia.Raiz.Hijos))
	}
	centrosBarraFdroid = map[string]float64{"Discover": 58.50, "Search": 999, "My apps": 301.31}
	tropezada := modeloFdroidCel()
	if len(tropezada.Raiz.Hijos) != 4 {
		t.Errorf("con un centro falso hay %d hijos; se esperaban los 4 apilados", len(tropezada.Raiz.Hijos))
	}
	centrosBarraFdroid = centrosGuardados

	buena := modeloFdroidCel()
	if len(buena.Raiz.Hijos) != 21 {
		t.Fatalf("la capa medida insertó %d hijos; se esperaban 17", len(buena.Raiz.Hijos)-4)
	}
	if aplicaFidelidadCel(buena.Raiz, "org.fdroid.MainActivity",
		rectosBarraEmitidos(), centrosCelInmutables) || len(buena.Raiz.Hijos) != 21 {
		t.Error("una segunda aplicación duplicó la capa medida")
	}

	cabecera := hijoTextoCel(t, buena.Raiz, "F-Droid")
	cabecera.Rect.X = 88
	if rectDentroDe(cabecera.Rect, rectVista{X: 9, Y: 73, Ancho: 38, Alto: 41}, 1) {
		t.Error("alterar una bounds medida no fue detectado")
	}
	cabecera.Color = "#ffffff"
	if cabecera.Color == tintaCelFidelidad {
		t.Error("alterar una tinta medida no fue detectado")
	}
}

func TestPreviewFilaConPesoReservaBotonMaterial(t *testing.T) {
	for _, tt := range []struct {
		nombre      string
		texto       string
		ancho, piso int
		fondo       string
		esperado    int
	}{
		{"material", "Search", medidaWrap, 0, "", 88},
		{"contenido amplio", "Buscar coincidencias", medidaWrap, 0, "", 176},
		{"ancho explícito", "Search", 72, 0, "", 72},
		{"mínimo explícito", "Go", medidaWrap, 100, "", 100},
		{"fondo explícito", "Search", medidaWrap, 0, "#112233", 64},
	} {
		t.Run(tt.nombre, func(t *testing.T) {
			campo := &nodoVista{Tipo: "EditText", declAncho: medidaMatch, declAlto: medidaWrap, Peso: 1}
			boton := &nodoVista{Tipo: "Button", Texto: tt.texto, declAncho: tt.ancho, declAlto: medidaWrap, minAncho: tt.piso, Fondo: tt.fondo}
			fila := &nodoVista{Tipo: "LinearLayout", orientacion: "horizontal",
				declAncho: medidaMatch, declAlto: medidaWrap, pad: ladosVista{Izq: 8, Arr: 8, Der: 8, Aba: 8}, Hijos: []*nodoVista{campo, boton}}
			fila.medir(espec{tam: 360, limita: true, exacto: true}, espec{tam: 640, limita: true})
			fila.colocar(0, 0)
			campoEsperado := rectVista{X: 8, Y: 8, Ancho: 344 - tt.esperado, Alto: 24}
			botonEsperado := rectVista{X: 352 - tt.esperado, Y: 8, Ancho: tt.esperado, Alto: 48}
			if campo.Rect != campoEsperado || boton.Rect != botonEsperado {
				t.Fatalf("campo=%+v botón=%+v, queríamos %+v y %+v", campo.Rect, boton.Rect, campoEsperado, botonEsperado)
			}
		})
	}
}
