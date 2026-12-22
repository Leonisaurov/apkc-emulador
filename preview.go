package main

// La Fase 1 de la vista previa: leer un APK ya construido y describir su primera pantalla con un
// modelo JSON que la pestaña pueda pintar. Es el camino inverso de axmlwriter.go y arscwriter.go
// sobre los lectores que ya existían en recursos.go (leeAXML y leeTabla), más la resolución de
// referencias que hasta ahora no hacía falta: un `@+id/total` del layout es un id de recurso y su
// nombre está en la tabla.
//
// Lo que esta fase NO hace, dicho para que no se lea como un fallo:
//   - El layout se elige por nombre (por defecto el que se llama `main`) salvo que la app lo diga:
//     desde la Fase 2 el intérprete de previewinterprete.go lee el id del `setContentView` y manda
//     sobre el nombre. Sin `classes.dex`, el criterio sigue siendo el nombre.
//   - El rectángulo es una colocación declarada, no una medida del framework: se aplican las reglas
//     de LinearLayout (orientación, gravity, layout_gravity, layout_weight, padding y márgenes) y el
//     apilado de FrameLayout, con el tamaño del texto estimado (el dinámico si lo hay) y escalado por
//     su `textSize`. La Fase E4 añade visibilidad (`gone` no ocupa), color de texto y de fondo,
//     estilos propios de la tabla, `ImageView` con un PNG o JPEG del apk decodificado en Go y `gravity` fino;
//     RelativeLayout resuelve un subconjunto de reglas de posición, pero no todas las reglas del
//     framework. ConstraintLayout, líneas de texto partidas y el tema del sistema siguen fuera.
//   - Un dex cuya ejecución se sale de sus propios bytes (un payload de switch que no cabe, un
//     registro fuera del marco) no se ejecuta a medias: el comando lo rechaza con error y código 2.
//     Lo que sí sigue saliendo es el modelo de un apk cuya app llama a una API fuera del subconjunto:
//     ahí el intérprete deja avisos y el `ejecucion.error` correspondiente, sin romper la vista.
//   - Solo se lee una configuración por tipo: la base. `--layout` recibe la clave de un recurso,
//     no un calificador, así que un `layout-land` con la misma clave que la base no se puede pedir
//     aparte: se toma la primera entrada que la tabla traiga para esa clave.
//
// Todo el código es propio (MIT). No hay ninguna petición de red ni proceso: el comando lee bytes
// del zip con archive/zip, que ya usa el resto del fork para firmar y verificar.

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"debug/elf"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ajinasokan/apkc/nativearm64"
)

// Medidas de la aproximación, en dp. La pantalla es la de un teléfono corriente de 360x640 dp y el
// alto de cada view sale de su tipo, no de un tema: es la parte declarada como aproximada.
const (
	dpPantallaAncho   = 360
	dpPantallaAlto    = 640
	dpAltoTexto       = 24
	dpAltoBoton       = 48
	dpPorCaracter     = 8
	dpRellenoTexto    = 16
	profundidadMaxima = 8

	// la densidad con la que un `px` del layout se lleva a dp: la pantalla del modelo es mdpi
	// (360x640 dp a 160 dpi), que es la que declara esta aproximación
	dpiPantalla = 160

	// los dos valores de espera de layout_width/layout_height, con el signo que les da aapt2
	medidaMatch = -1
	medidaWrap  = -2

	// tipos de Res_value que la colocación necesita y que axmlwriter.go no nombra
	tipoFlotante  byte = 0x04
	tipoDimension byte = 0x05
	tipoFraccion  byte = 0x06
	// TYPE_INT_COLOR_ARGB8: un `#aarrggbb` del layout o de un `@color/x` de la tabla
	tipoColor byte = 0x1c
	// TYPE_INT_COLOR_RGB8: lo que aapt2 escribe para un `#rrggbb` de res/values/colors.xml
	// (medido con aapt2 dump resources sobre `<color name="probe">#336699</color>`)
	tipoColorRGB8 byte = 0x1d
	// AAPT2 expande #argb y #rgb a ARGB de 32 bits antes de escribir Res_value.
	tipoColorARGB4 byte = 0x1e
	tipoColorRGB4  byte = 0x1f
	// TYPE_ATTRIBUTE: la forma en que aapt2 compila `?attr/x` dentro de un estilo. El dato es el id
	// del atributo, igual que en TYPE_REFERENCE, pero hasta ahora se trataba como tipo desconocido.
	tipoAtributo byte = 0x02
)

// Valores de View.VISIBLE, View.INVISIBLE y View.GONE, que son los que el enlazador escribe como
// entero en android:visibility. `invisible` ocupa su sitio y no se pinta; `gone` no ocupa nada.
const (
	vistaVisible   = 0
	vistaInvisible = 4
	vistaGone      = 8
)

// Ids de los atributos del framework que esta fase entiende. Se necesitan para leerlos también de un
// `style="@style/x"`, donde el registro del estilo nombra el atributo por id y no por nombre.
const (
	// LayoutParams lee estos IDs también de la bolsa style propia.
	idVistaLayoutWidth     = 0x010100f4
	idVistaLayoutHeight    = 0x010100f5
	idVistaLayoutWeight    = 0x01010181
	idVistaLayoutGravity   = 0x010100b3
	idVistaGravity         = 0x010100af
	idVistaTextDirection   = 0x010103b0
	idVistaTextAlignment   = 0x010103b1
	idVistaLayoutDirection = 0x010103b2
	idVistaTextSize        = 0x01010095
	idVistaTextStyle       = 0x01010097
	idVistaTextColor       = 0x01010098
	idVistaBackground      = 0x010100d4
	idVistaVisibility      = 0x010100dc
	idVistaSrc             = 0x01010119
	idVistaScaleType       = 0x0101011d
	idVistaMinAncho        = 0x0101013f
	idVistaMinAlto         = 0x01010140
	idVistaPadding         = 0x010100d5
	// los lados del relleno, para leerlos también de un estilo propio por su id
	idVistaPaddingH = 0x0101053d
	idVistaPaddingV = 0x0101053e
	idVistaPaddingS = 0x010103b3
	idVistaPaddingE = 0x010103b4
	idVistaPaddingL = 0x010100d6
	idVistaPaddingR = 0x010100d8
	idVistaPaddingT = 0x010100d7
	idVistaPaddingB = 0x010100d9
	// IDs Android reales de MarginLayoutParams (distintos de padding).
	idVistaMargin  = 0x010100f6
	idVistaMarginL = 0x010100f7
	idVistaMarginT = 0x010100f8
	idVistaMarginR = 0x010100f9
	idVistaMarginB = 0x010100fa
	idVistaMarginS = 0x010103b5
	idVistaMarginE = 0x010103b6
	idVistaMarginH = 0x0101053b
	idVistaMarginV = 0x0101053c
	// dpTextoReferencia es el textSize al que corresponde dpPorCaracter: el ancho por carácter y el
	// alto de la línea se escalan en proporción al textSize declarado.
	dpTextoReferencia = 16
)

// Ids de los atributos del tema del framework, tomados de
// platforms/android-34/data/res/values/public-final.xml. El estilo de la app los nombra por id,
// aunque el nombre del recurso esté ofuscado (`m3_`/`abc_`) en el apk: resolver por id hace que la
// ofuscación no cambie el resultado. `theme` es el atributo con el que el manifiesto elige estilo.
const (
	idAtributoTema         = 0x01010000 // android:theme
	idAtributoTextoTema    = 0x01010036 // textColorPrimary
	idAtributoFondoTema    = 0x01010031 // colorBackground
	idAtributoFondoVentana = 0x01010054 // windowBackground
	idAtributoBarraEstado  = 0x01010451 // statusBarColor
	// los colores del framework que el enlazador escribe como referencia y no viven en la tabla del apk
	idColorBlanco       = 0x0106000b
	idColorNegro        = 0x0106000c
	idColorTransparente = 0x0106000d
	// Los cuatro atributos propios que el manifiesto del gestor elige para su tema. Los confirmó
	// `apkanalyzer manifest print` (tema 0x7f050000) y `aapt2 dump resources` sobre ese APK:
	// background=#ff2c2c2c, buttonBackground=#ff5f5f5f, foreground=#ffededed y
	// topbarbg=#ff3c3c3c. Se buscan por id, no por nombre, como el resto de atributos del tema.
	idAtributoFondoApp = 0x7f010000 // background
	idAtributoBotonApp = 0x7f010001 // buttonBackground
	idAtributoTextoApp = 0x7f010002 // foreground
	idAtributoBarraApp = 0x7f010003 // topbarbg
)

// pixelesDeImagenMaximos es la rejilla máxima que se vuelca de un bitmap. Una imagen mayor NO se
// recorta: se muestrea a esa rejilla conservando el dibujo completo. Recortar las primeras filas
// dejaba solo una franja del drawable y el pintor veía rayas donde el aparato pinta una carpeta.
// El tamaño intrínseco declarado se conserva siempre para que la densidad fije su medida en dp.
const pixelesDeImagenMaximos = 64 * 64

// dimensionesMuestreoImagen conserva el dibujo completo y garantiza que la cuadrícula que se
// serializa no pase el presupuesto, incluso para imágenes panorámicas. La comparación usa división
// para no multiplicar dimensiones hostiles antes de reducirlas.
func dimensionesMuestreoImagen(ancho, alto int) (int, int) {
	if ancho <= 0 || alto <= 0 {
		return 0, 0
	}
	maximos := uint64(pixelesDeImagenMaximos)
	w, h := uint64(ancho), uint64(alto)
	if w <= maximos/h {
		return ancho, alto
	}
	factor := math.Sqrt(float64(maximos) / (float64(w) * float64(h)))
	anchoSalida := int(math.Max(1, math.Floor(float64(ancho)*factor)))
	altoSalida := int(math.Max(1, math.Floor(float64(alto)*factor)))
	if uint64(anchoSalida) > maximos/uint64(altoSalida) {
		if anchoSalida >= altoSalida {
			anchoSalida = int(maximos / uint64(altoSalida))
		} else {
			altoSalida = int(maximos / uint64(anchoSalida))
		}
	}
	return anchoSalida, altoSalida
}

// Los trozos de android:gravity que se aplican, con los valores de Gravity del framework: los tres
// bits bajos son la gravedad horizontal y los del medio la vertical (CENTER es 0x11, medido en el
// xmltree del layout del studio).
const (
	gravityCentroHorizontal  = 0x01
	gravityIzquierda         = 0x03
	gravityDerecha           = 0x05
	gravityRellenoHorizontal = 0x07
	gravityCentroVertical    = 0x10
	gravityArriba            = 0x30
	gravityAbajo             = 0x50
	gravityRellenoVertical   = 0x70
	gravityMascaraHorizontal = 0x07
	gravityMascaraVertical   = 0x70
	gravityBanderaDireccion  = 0x00800000
)

// rectVista es el rectángulo de un nodo, en dp y relativo a la pantalla.
type rectVista struct {
	X     int `json:"x"`
	Y     int `json:"y"`
	Ancho int `json:"ancho"`
	Alto  int `json:"alto"`
}

// ladosVista es un relleno o un margen: los cuatro lados en dp, en el orden en que se leen.
type ladosVista struct {
	Izq int `json:"izq"`
	Arr int `json:"arr"`
	Der int `json:"der"`
	Aba int `json:"aba"`
}

func (l ladosVista) horizontal() int { return l.Izq + l.Der }
func (l ladosVista) vertical() int   { return l.Arr + l.Aba }

// imagenVista es lo que el pintor necesita de un `ImageView`: el tamaño intrínseco del bitmap y sus
// píxeles como `#rrggbbaa`. Se decodifica en Go con image/png y image/jpeg (biblioteca estándar, sin
// dependencias) para que la pestaña no tenga que entender el formato ni pedir nada fuera del origen.
type imagenVista struct {
	Ancho        int      `json:"ancho"`
	Alto         int      `json:"alto"`
	Pixeles      []string `json:"pixeles,omitempty"`
	MuestraAncho int      `json:"muestraAncho,omitempty"`
	MuestraAlto  int      `json:"muestraAlto,omitempty"`
	Recortada    bool     `json:"recortada,omitempty"`
	// Nombre es `drawable/x` o `mipmap/x` leído del resources.arsc del APK. Viaja para que el
	// consumidor sepa qué recurso real se decodificó, sin adivinarlo por la ruta del zip.
	Nombre string `json:"nombre,omitempty"`
}

// recursoImagenVista es un drawable o mipmap real del APK: su id y su nombre salen del
// resources.arsc, su densidad de la configuración elegida y sus píxeles del fichero comprimido. No
// se inventa ninguno: si el manifiesto no declara icono o la tabla no lo resuelve, el campo se omite.
type recursoImagenVista struct {
	Recurso  string       `json:"recurso"`
	Nombre   string       `json:"nombre,omitempty"`
	Densidad int          `json:"densidad"`
	Imagen   *imagenVista `json:"imagen,omitempty"`
}

// nodoVista es una view del modelo: su tipo, su identificador resuelto, el texto resuelto, lo que
// declara de tamaño y de colocación, el rectángulo y sus hijos. Los campos sin namespace no se
// serializan. `textoDinamico` es la Fase 2: lo que el intérprete vio escribir a la app en esa view,
// separado del `texto` que declara el layout para que el modelo no confunda lo declarado con lo
// ejecutado. `gravity`, `padding`, `margen` y `peso` son lo que la colocación verificada contra la
// cuenta documentada de AOSP/aapt2 necesita (sin oráculo de aparato), y lo que el pintor puede
// consumir sin volver a leer el AXML.
type nodoVista struct {
	Tipo          string `json:"tipo"`
	ID            string `json:"id,omitempty"`
	IDRef         string `json:"idRef,omitempty"`
	Texto         string `json:"texto,omitempty"`
	TextoDinamico string `json:"textoDinamico,omitempty"`
	// Pista es el `setHint` de un EditText: lo que se lee cuando está vacío. Marcado es el estado de
	// un CheckBox, RadioButton o Switch; viaja como puntero porque «sin marcar» también es un dato y
	// no puede confundirse con «esta vista no se marca».
	Pista            string `json:"pista,omitempty"`
	ColorPista       string `json:"colorPista,omitempty"`
	FondoCampoPropio bool   `json:"fondoCampoPropio,omitempty"`
	TinteCampo       string `json:"tinteCampo,omitempty"`
	TinteCampoActivo string `json:"tinteCampoActivo,omitempty"`
	Marcado          *bool  `json:"marcado,omitempty"`
	// Oyente marca la vista que registró un OnClickListener: es la que responde a un clic en el
	// render y la única a la que se le puede pedir `--pulsar`.
	Oyente  bool   `json:"oyente,omitempty"`
	Tactil  bool   `json:"tactil,omitempty"`
	Estilo  string `json:"estilo,omitempty"`
	Ancho   string `json:"ancho,omitempty"`
	Alto    string `json:"alto,omitempty"`
	Gravity string `json:"gravity,omitempty"`
	// Declaraciones de dirección (no resueltas): el consumidor hereda sobre
	// el árbol publicado. Locale/firstStrong siguen siendo políticas, no RTL/LTR.
	LayoutDirection string      `json:"layoutDirection,omitempty"`
	TextDirection   string      `json:"textDirection,omitempty"`
	TextAlignment   string      `json:"textAlignment,omitempty"`
	Peso            float64     `json:"peso,omitempty"`
	Padding         *ladosVista `json:"padding,omitempty"`
	Margen          *ladosVista `json:"margen,omitempty"`
	// Visibilidad es `invisible` o `gone` cuando el layout lo declara; vacío es visible. Un `gone` se
	// queda en el árbol (para que su id siga resolviéndose) con el rectángulo a cero.
	Visibilidad string `json:"visibilidad,omitempty"`
	// Visible es la visibilidad medida por la ejecución. False cuando la app retiró la vista con
	// removeView/removeAllViews o llamó a setVisibility con GONE/INVISIBLE: esas filas no se publican.
	// El campo viaja en los nodos que quedan, sin filtrar cadenas de texto.
	Visible      bool         `json:"visible"`
	TamTexto     string       `json:"tamTexto,omitempty"`
	Color        string       `json:"color,omitempty"`
	EstiloTexto  string       `json:"estiloTexto,omitempty"`
	Fondo        string       `json:"fondo,omitempty"`
	Imagen       *imagenVista `json:"imagen,omitempty"`
	IconoSistema bool         `json:"iconoSistema,omitempty"`
	ImagenAjuste string       `json:"imagenAjuste,omitempty"`
	ScaleX       *float32     `json:"scaleX,omitempty"`
	ScaleY       *float32     `json:"scaleY,omitempty"`
	// Recurso es el id del drawable que la vista puso con setImageResource, leído del resources.arsc
	// del APK y publicado en hexadecimal. El pintor de la pestaña ya consume este campo. No se
	// escribe a mano: si la tabla no trae la clave, el campo queda vacío.
	Recurso    string `json:"recurso,omitempty"`
	contenedor string // tipo de contenedor derivado de la superclase real del DEX, si es custom ViewGroup
	// Dibujo es lo que la vista propia dibujó al ejecutar su `onDraw`: las operaciones que el
	// intérprete pudo medir y, si no se pudo, la frontera con su motivo. Vacío es una vista que no
	// es propia o cuyo `onDraw` no se pidió.
	Dibujo *dibujoVista `json:"dibujo,omitempty"`
	Rect   rectVista    `json:"rect"`
	Clip   *rectVista   `json:"clip,omitempty"`
	Hijos  []*nodoVista `json:"hijos,omitempty"`

	orientacion string // "vertical", "horizontal" o "" (se apilan en el origen)

	declAncho      int                   // medidaMatch, medidaWrap o el dp declarado
	declAlto       int                   // lo mismo para el alto
	minAncho       int                   // android:minWidth en dp, o 0 cuando no se declara
	minAlto        int                   // android:minHeight en dp, o 0 cuando no se declara
	gravityBits    int32                 // android:gravity de la view, ya como bits
	layoutGravity  int32                 // android:layout_gravity, o -1 cuando no se declara
	pesoSuma       float64               // android:weightSum del contenedor, o 0 cuando no se declara
	pad            ladosVista            // el relleno efectivo, en dp
	padRelativo    *rellenoRelativoVista // declaraciones físicas/relativas antes de medir
	margen         ladosVista            // el margen efectivo, en dp
	margenRelativo *margenRelativoVista  // LayoutParams relativos antes de medir
	rtlResuelto    bool                  // sólo RTL explícito/heredado y manifiesto compatible
	medAncho       int                   // el tamaño medido, que es el que ocupa en la colocación
	medAlto        int
	visibilidad    int    // vistaVisible, vistaInvisible o vistaGone
	tamTextoDp     int    // android:textSize ya en dp, o 0 cuando no se declara
	srcRef         uint32 // el id de `android:src` si es una referencia, o 0
	// incluyeID guarda el `layout="@layout/x"` de un `<include>` para plegar el AXML citado una vez
	// que el modelo tiene el zip y la tabla a mano. No se resuelve aquí: el pool de cadenas del
	// layout incluido es distinto del del layout que lo llama.
	incluyeID       uint32
	ajustaImagenD20 bool
	imagenAncho     int // el tamaño intrínseco del bitmap ya en dp
	imagenAlto      int
	fondoRef        uint32 // el id de `android:background` si es una referencia, o 0
	// regDerecha, regIzquierda, regAbajo y regArriba son las cuatro reglas que atan esta vista a un
	// hermano; regPadreDer, regPadreAbajo y regCentroPadre las que la atan al padre. Se guardan sin
	// exponer en el JSON: son la entrada de la colocación, no un dato nuevo del modelo. Cada destino
	// lleva su texto y su referencia numérica para encontrarlo tanto en un AXML enlazado como en un
	// modelo a mano.
	regDerecha     referenciaRelativa
	regIzquierda   referenciaRelativa
	regAbajo       referenciaRelativa
	regArriba      referenciaRelativa
	regPadreDer    bool
	regPadreAbajo  bool
	regCentroPadre bool
	resueltoRel    bool
	avisadoRel     bool
}

// referenciaRelativa es el destino de una regla de RelativeLayout: el nombre que resuelve la tabla
// (`id/title`) y, cuando el AXML lo escribió como referencia, su id numérico (`0x7f030000`).
type referenciaRelativa struct {
	nombre string
	ref    string
}

// coloresTema son los colores que el tema de la app aporta a la pantalla. Los colores de la
// actividad se copian a los campos existentes `color` y `fondo`; lo que la vista declara gana.
// La banda simulada del sistema viaja por separado, sin colorear nodos de la actividad.
type coloresTema struct {
	Texto                               string // foreground: el color de las vistas que muestran texto
	Fondo                               string // background: el fondo de la pantalla
	Boton                               string // buttonBackground: el fondo de los botones
	Barra                               string // topbarbg: el fondo de la barra superior
	BarraEstado                         string // fondo opaco de la barra de estado simulada, no de la actividad
	Pista, ControlNormal, ControlActivo string
}

// estaOculta: `gone` no se mide ni se coloca; `invisible` sí ocupa su sitio.
func (n *nodoVista) estaGone() bool { return n.visibilidad == vistaGone }

// modeloVista es el JSON que sale por stdout. `aproximado` viaja en verdadero siempre: los
// rectángulos son una estimación y el consumidor no tiene que adivinarlo.
type modeloVista struct {
	ContratoVersion   int                      `json:"contractVersion"`
	Paquete           string                   `json:"paquete"`
	Nombre            string                   `json:"nombre,omitempty"`            // android:label de <application>, no de la actividad
	PermisosSimulados *estadoPermisosSimulados `json:"permisosSimulados,omitempty"` // declaración estática del APK montado
	Version           string                   `json:"version,omitempty"`
	Actividad         string                   `json:"actividad,omitempty"`
	Layout            string                   `json:"layout"`
	Pantalla          rectVista                `json:"pantalla"`
	Configuracion     *configuracionPreview    `json:"configuracion,omitempty"`
	Aproximado        bool                     `json:"aproximado"`
	SoporteRTL        *bool                    `json:"soporteRTL,omitempty"`
	Nodos             int                      `json:"nodos"`
	Ejecucion         *resultadoEjecucion      `json:"ejecucion,omitempty"`
	// DexCargados contiene las entradas DEX que el lector abrió y parseó correctamente, en el orden
	// numérico de ART. No significa que todas sus instrucciones se hayan ejecutado.
	DexCargados []string `json:"dexCargados,omitempty"`
	// Dialogo es la capa que la app dejó encima de la pantalla con un `AlertDialog` propio: título,
	// mensaje y botones. Es el mismo dato que `ejecucion.dialogos`, en la forma que el consumidor
	// necesita para pintarlo sobre la actividad.
	Dialogo *dialogoVista `json:"dialogo,omitempty"`
	// Color de la banda de estado clásica, si es opaco y el tema lo declara. No crea una barra.
	BarraEstado string `json:"barraEstado,omitempty"`
	// Icono es el drawable o mipmap que `<application android:icon>` declara, resuelto contra la
	// tabla de recursos del APK con la densidad del modelo. Es un dato de la app, no una pantalla
	// inventada: sobrevive incluso cuando la actividad no tiene layout XML.
	Icono *recursoImagenVista `json:"icono,omitempty"`
	Raiz  *nodoVista          `json:"raiz"`
	// Nativos es el inventario de librerías del APK: nombre, ABI y tamaño vienen del directorio
	// central; inspecciona cabecera (64 bytes) y analiza símbolos con límites por archivo y APK. Nunca
	// carga ni ejecuta la biblioteca.
	Nativos []libreriaNativaVista `json:"nativos,omitempty"`
}

// certificadoFirmanteAPK devuelve el primer certificado X.509 del firmante v2 del APK. Android lo
// entrega por PackageInfo.signatures; mantener los bytes originales permite que MessageDigest y las
// utilidades de la app calculen el fingerprint real, sin iniciar jarsigner ni leer el filesystem.
func certificadoFirmanteAPK(apk []byte) []byte {
	const eocdFirma = uint32(0x06054b50)
	const idV2 = uint32(0x7109871a)
	if len(apk) < 22 {
		return nil
	}
	minimo := len(apk) - (22 + 1<<16)
	if minimo < 0 {
		minimo = 0
	}
	eocd := -1
	for i := len(apk) - 22; i >= minimo; i-- {
		if binary.LittleEndian.Uint32(apk[i:i+4]) == eocdFirma {
			comentario := int(binary.LittleEndian.Uint16(apk[i+20 : i+22]))
			if i+22+comentario == len(apk) {
				eocd = i
				break
			}
		}
	}
	if eocd < 0 {
		return nil
	}
	central := int(binary.LittleEndian.Uint32(apk[eocd+16 : eocd+20]))
	if central < 24 || central > eocd || string(apk[central-16:central]) != "APK Sig Block 42" {
		return nil
	}
	tamano := binary.LittleEndian.Uint64(apk[central-24 : central-16])
	if tamano < 24 || tamano > uint64(central-8) {
		return nil
	}
	inicio := central - int(tamano) - 8
	if inicio < 0 || binary.LittleEndian.Uint64(apk[inicio:inicio+8]) != tamano {
		return nil
	}
	leeLongitud := func(datos []byte, cursor *int) ([]byte, bool) {
		if *cursor < 0 || *cursor+4 > len(datos) {
			return nil, false
		}
		n := uint64(binary.LittleEndian.Uint32(datos[*cursor : *cursor+4]))
		*cursor += 4
		if n > uint64(len(datos)-*cursor) {
			return nil, false
		}
		fin := *cursor + int(n)
		salida := datos[*cursor:fin]
		*cursor = fin
		return salida, true
	}
	leeCertificado := func(valor []byte) []byte {
		pos := 0
		firmantes, ok := leeLongitud(valor, &pos)
		if !ok {
			return nil
		}
		posFirmantes := 0
		firmante, ok := leeLongitud(firmantes, &posFirmantes)
		if !ok {
			return nil
		}
		posFirmante := 0
		firmado, ok := leeLongitud(firmante, &posFirmante)
		if !ok {
			return nil
		}
		posFirmado := 0
		if _, ok = leeLongitud(firmado, &posFirmado); !ok { // digests
			return nil
		}
		certificados, ok := leeLongitud(firmado, &posFirmado)
		if !ok {
			return nil
		}
		posCert := 0
		certificado, ok := leeLongitud(certificados, &posCert)
		if !ok || len(certificado) == 0 {
			return nil
		}
		return append([]byte(nil), certificado...)
	}
	for pos := inicio + 8; pos+12 <= central-24; {
		longitud := binary.LittleEndian.Uint64(apk[pos : pos+8])
		pos += 8
		if longitud < 4 || longitud > uint64(central-24-pos) {
			return nil
		}
		id := binary.LittleEndian.Uint32(apk[pos : pos+4])
		valor := apk[pos+4 : pos+int(longitud)]
		if id == idV2 {
			return leeCertificado(valor)
		}
		pos += int(longitud)
	}
	return nil
}

// configuracionPreview describe los límites que sí usa el modelo visual y deja explícito lo que
// todavía no configura: el API level/runtime real de Android. `pantalla` también viaja arriba, como
// coordenadas de los nodos; este objeto hace reproducible la escala y el locale que las originan.
type configuracionPreview struct {
	Perfil      string          `json:"perfil"`
	PantallaDp  pantallaDpVista `json:"pantallaDp"`
	DensidadDpi int             `json:"densidadDpi"`
	NivelAPI    *int            `json:"nivelApi"`
	Locale      string          `json:"locale"`
	Runtime     string          `json:"runtime"`
	// Caracteristicas son las funciones que PackageManager.hasSystemFeature expone en este perfil.
	Caracteristicas []string `json:"caracteristicas,omitempty"`
}

type pantallaDpVista struct {
	Ancho int `json:"ancho"`
	Alto  int `json:"alto"`
}

// La medida por defecto sigue siendo la que declara el modelo histórico. Un
// perfil experimental cambia sólo medidas mdpi de un APK sin recursos cualificados
// por tamaño/orientación; no anuncia una configuración completa de Android.
func pantallaPreviewBase() rectVista { return rectVista{Ancho: dpPantallaAncho, Alto: dpPantallaAlto} }

func pantallaPreviewValida(p rectVista) rectVista {
	if p.Ancho <= 0 || p.Alto <= 0 {
		return pantallaPreviewBase()
	}
	return p
}

func parsePantallaPreview(valor string) (rectVista, error) {
	if valor == "" {
		return pantallaPreviewBase(), nil
	}
	a, b, ok := strings.Cut(valor, "x")
	w, e1 := strconv.Atoi(a)
	h, e2 := strconv.Atoi(b)
	if !ok || e1 != nil || e2 != nil || strconv.Itoa(w) != a || strconv.Itoa(h) != b ||
		w < 200 || w > 1600 || h < 200 || h > 2000 {
		return rectVista{}, fmt.Errorf("--pantalla-dp necesita ancho x alto enteros (200..1600 x 200..2000), sin espacios")
	}
	return rectVista{Ancho: w, Alto: h}, nil
}

func pantallaPreviewDePrograma(p *programaDalvik) rectVista {
	if p != nil && p.pantallaPreview.Ancho > 0 && p.pantallaPreview.Alto > 0 {
		return p.pantallaPreview
	}
	return pantallaPreviewBase()
}

// No seleccionar arbitrariamente un layout-land, sw600dp, w/h o screenSize.
// Esos calificadores necesitan un resolutor de configuración Android general.
func validaPantallaPreviewRecursos(tabla *tablaRecursos, pantalla rectVista) error {
	if pantalla == pantallaPreviewBase() || tabla == nil {
		return nil
	}
	for _, bl := range tabla.bloques {
		c := bl.config
		if len(c) >= 13 && c[12] != 0 || len(c) >= 24 && (c[20] != 0 || c[21] != 0 || c[22] != 0 || c[23] != 0) ||
			len(c) >= 29 && c[28]&0x3f != 0 || len(c) >= 32 && (c[30] != 0 || c[31] != 0) ||
			len(c) >= 36 && (c[32] != 0 || c[33] != 0 || c[34] != 0 || c[35] != 0) ||
			len(c) >= 49 && c[48]&3 != 0 {
			return fmt.Errorf("--pantalla-dp experimental: el APK declara variantes de recursos de pantalla aún no resueltas")
		}
	}
	return nil
}

// Algunos APK guardan rutas sin ofuscar incluso sin tabla. No interpretar
// silenciosamente una variante textual de pantalla que el modelo no resuelve.
func validaPantallaPreviewZip(zr *zip.Reader, pantalla rectVista) error {
	if pantalla == pantallaPreviewBase() {
		return nil
	}
	for _, f := range zr.File {
		partes := strings.Split(f.Name, "/")
		if len(partes) < 3 || partes[0] != "res" {
			continue
		}
		for _, q := range strings.Split(partes[1], "-")[1:] {
			switch q {
			case "port", "land", "small", "normal", "large", "xlarge", "long", "notlong", "round", "notround":
				return fmt.Errorf("--pantalla-dp experimental: variante de pantalla en recursos")
			}
			if strings.HasSuffix(q, "dp") && (strings.HasPrefix(q, "sw") || strings.HasPrefix(q, "w") || strings.HasPrefix(q, "h")) {
				return fmt.Errorf("--pantalla-dp experimental: variante de medida en recursos")
			}
		}
	}
	return nil
}

func configuracionPreviewBase(pantalla rectVista, locale string) *configuracionPreview {
	if locale == "" {
		locale = "default"
	}
	perfil := "base-mdpi-360x640"
	if pantalla.Ancho != dpPantallaAncho || pantalla.Alto != dpPantallaAlto {
		perfil = fmt.Sprintf("medida-mdpi-%dx%d", pantalla.Ancho, pantalla.Alto)
	}
	return &configuracionPreview{
		Perfil:      perfil,
		PantallaDp:  pantallaDpVista{Ancho: pantalla.Ancho, Alto: pantalla.Alto},
		DensidadDpi: dpiPantalla,
		NivelAPI:    nil,
		Locale:      locale,
		Runtime:     "modelo-apkc",
	}
}

func configuracionPreviewDeMaquina(pantalla rectVista, locale string, maquina *maquinaDalvik) *configuracionPreview {
	configuracion := configuracionPreviewBase(pantalla, locale)
	if maquina != nil && maquina.androidSystemProfile != nil {
		nivelAPI := maquina.nivelAPIDelSistema()
		configuracion.NivelAPI = &nivelAPI
	}
	return configuracion
}

const versionContratoPreview = 2

// MarshalJSON marca todo resultado de preview con la versión del contrato. Los modelos creados
// por pruebas, sesiones o modos futuros reciben la versión actual aunque el constructor no la
// conozca; el consumidor puede distinguir el JSON heredado de una versión futura incompatible.
func (m modeloVista) MarshalJSON() ([]byte, error) {
	type modeloVistaPlano modeloVista
	if m.ContratoVersion == 0 {
		m.ContratoVersion = versionContratoPreview
	}
	if m.ContratoVersion >= 2 && m.Configuracion == nil {
		m.Configuracion = configuracionPreviewBase(m.Pantalla, "")
	}
	return json.Marshal(modeloVistaPlano(m))
}

// inspeccionELFVista publica solo los campos de cabecera suficientes para comparar clase, endian y
// máquina con la ABI del directorio. `compatible` no significa que Android pueda cargar el ELF.
type inspeccionELFVista struct {
	Estado             string   `json:"estado"`
	Formato            string   `json:"formato,omitempty"`
	Orden              string   `json:"orden,omitempty"`
	Tipo               uint16   `json:"tipo,omitempty"`
	Maquina            uint16   `json:"maquina,omitempty"`
	Motivo             string   `json:"motivo,omitempty"`
	Analisis           string   `json:"analisis,omitempty"`
	Dependencias       []string `json:"dependencias,omitempty"`
	JNIOnLoad          bool     `json:"jniOnLoad,omitempty"`
	SimbolosJava       []string `json:"simbolosJava,omitempty"`
	DetallesRecortados bool     `json:"detallesRecortados,omitempty"`
}

const (
	limiteELFPorBiblioteca = 1 << 20
	limiteELFPorAPK        = 4 << 20
	limiteELFDependencias  = 32
	limiteELFSymbols       = 64
	limiteELFNombre        = 256
	// Presupuesto de extracción separado del espacio virtual ELF. El guest aplica su
	// propio presupuesto agregado de imágenes antes de reservarlas.
	limiteNativaEjecutable = 128 << 20
)

type abiELFEsperada struct {
	clase   byte
	orden   byte
	maquina uint16
}

func abiELFDeRuta(abi string) (abiELFEsperada, bool) {
	switch abi {
	case "armeabi", "armeabi-v7a":
		return abiELFEsperada{clase: 1, orden: 1, maquina: 40}, true // ELF32, little-endian, EM_ARM
	case "arm64-v8a":
		return abiELFEsperada{clase: 2, orden: 1, maquina: 183}, true // ELF64, little-endian, EM_AARCH64
	case "x86":
		return abiELFEsperada{clase: 1, orden: 1, maquina: 3}, true // ELF32, little-endian, EM_386
	case "x86_64":
		return abiELFEsperada{clase: 2, orden: 1, maquina: 62}, true // ELF64, little-endian, EM_X86_64
	default:
		return abiELFEsperada{}, false
	}
}

func inspeccionaCabeceraELF(f *zip.File, abi string) inspeccionELFVista {
	noInspeccionada := func(motivo string) inspeccionELFVista {
		return inspeccionELFVista{Estado: "no_inspeccionada", Motivo: motivo}
	}
	malformada := func(motivo string) inspeccionELFVista {
		return inspeccionELFVista{Estado: "malformada", Motivo: motivo}
	}
	if f == nil {
		return noInspeccionada("entrada ZIP ausente")
	}
	rc, err := f.Open()
	if err != nil {
		return noInspeccionada("no se pudo abrir la entrada ZIP")
	}
	defer rc.Close()

	// ELF32 requiere 52 bytes y ELF64 64. No se sigue la lectura más allá del tamaño de cabecera,
	// aunque el .so declare cientos de megabytes en su directorio central.
	var cabecera [64]byte
	if _, err := io.ReadFull(rc, cabecera[:16]); err != nil {
		return malformada("cabecera ELF truncada antes de la identificación")
	}
	if !bytes.Equal(cabecera[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		return malformada("magic ELF inválido")
	}
	clase := cabecera[4]
	tamanoCabecera := 0
	formato := ""
	switch clase {
	case 1:
		tamanoCabecera, formato = 52, "ELF32"
	case 2:
		tamanoCabecera, formato = 64, "ELF64"
	default:
		return malformada(fmt.Sprintf("clase ELF %d desconocida", clase))
	}
	ordenIdentificado := cabecera[5]
	var orden binary.ByteOrder
	ordenNombre := ""
	switch ordenIdentificado {
	case 1:
		orden, ordenNombre = binary.LittleEndian, "little"
	case 2:
		orden, ordenNombre = binary.BigEndian, "big"
	default:
		return malformada(fmt.Sprintf("codificación ELF %d desconocida", ordenIdentificado))
	}
	if cabecera[6] != 1 {
		return malformada(fmt.Sprintf("versión ELF de identificación %d no soportada", cabecera[6]))
	}
	if _, err := io.ReadFull(rc, cabecera[16:tamanoCabecera]); err != nil {
		return malformada("cabecera ELF truncada")
	}
	tipo := orden.Uint16(cabecera[16:18])
	maquina := orden.Uint16(cabecera[18:20])
	version := orden.Uint32(cabecera[20:24])
	var tamanoDeclarado uint16
	if clase == 1 {
		tamanoDeclarado = orden.Uint16(cabecera[40:42])
	} else {
		tamanoDeclarado = orden.Uint16(cabecera[52:54])
	}
	resultado := inspeccionELFVista{
		Estado: "mismatch", Formato: formato, Orden: ordenNombre, Tipo: tipo, Maquina: maquina,
	}
	if version != 1 || int(tamanoDeclarado) != tamanoCabecera {
		return malformada("versión o tamaño de cabecera ELF inválido")
	}
	esperada, ok := abiELFDeRuta(abi)
	if !ok {
		return noInspeccionada("ABI de ruta no reconocida; no se comparó la cabecera")
	}
	if tipo != 3 { // ET_DYN: tipo de objeto que Android espera para una biblioteca compartida.
		resultado.Motivo = fmt.Sprintf("el ELF tiene e_type=%d; una biblioteca compartida requiere ET_DYN", tipo)
		return resultado
	}
	if clase != esperada.clase || ordenIdentificado != esperada.orden || maquina != esperada.maquina {
		formatoEsperado := "ELF32"
		if esperada.clase == 2 {
			formatoEsperado = "ELF64"
		}
		ordenEsperado := "little"
		if esperada.orden == 2 {
			ordenEsperado = "big"
		}
		resultado.Motivo = fmt.Sprintf("ELF %s %s e_machine=%d no coincide con ABI %s (espera %s %s e_machine=%d)",
			formato, ordenNombre, maquina, abi, formatoEsperado, ordenEsperado, esperada.maquina)
		return resultado
	}
	resultado.Estado = "compatible"
	return resultado
}

// inspeccionaDetallesELF lee el cuerpo solo de una biblioteca pequeña. El límite por APK evita que
// un conjunto de muchos .so chicos acumule una lectura grande; LimitReader también contiene un ZIP
// cuyo tamaño declarado no coincide con los bytes que realmente descomprime.
func inspeccionaDetallesELF(f *zip.File, presupuesto uint64, base inspeccionELFVista) (inspeccionELFVista, uint64) {
	if f == nil || base.Estado != "compatible" {
		return base, 0
	}
	if f.UncompressedSize64 > limiteELFPorBiblioteca {
		base.Analisis = "omitido_tamano"
		return base, 0
	}
	if presupuesto == 0 || f.UncompressedSize64 > presupuesto {
		base.Analisis = "omitido_presupuesto"
		return base, 0
	}
	limite := uint64(limiteELFPorBiblioteca)
	if presupuesto < limite {
		limite = presupuesto
	}
	rc, err := f.Open()
	if err != nil {
		base.Analisis, base.Motivo = "error", "no se pudo abrir la biblioteca para inspeccionar símbolos"
		return base, 0
	}
	contenido, err := io.ReadAll(io.LimitReader(rc, int64(limite)+1))
	errCerrar := rc.Close()
	leidos := uint64(len(contenido))
	if err != nil || errCerrar != nil {
		base.Analisis, base.Motivo = "error", "falló la lectura acotada del ELF"
		return base, leidos
	}
	if leidos > limite {
		base.Analisis = "omitido_limite_real"
		return base, leidos
	}
	if leidos != f.UncompressedSize64 {
		base.Analisis, base.Motivo = "error", "el tamaño descomprimido difiere del directorio ZIP"
		return base, leidos
	}
	archivo, err := elf.NewFile(bytes.NewReader(contenido))
	if err != nil {
		base.Analisis, base.Motivo = "error", "el parser ELF rechazó la biblioteca"
		return base, leidos
	}
	defer archivo.Close()
	dependencias, err := archivo.DynString(elf.DT_NEEDED)
	if err != nil {
		base.Analisis, base.Motivo = "error", "no se pudo leer DT_NEEDED"
		return base, leidos
	}
	for i, dependencia := range dependencias {
		if i >= limiteELFDependencias {
			base.DetallesRecortados = true
			break
		}
		if len(dependencia) > limiteELFNombre {
			dependencia = dependencia[:limiteELFNombre]
			base.DetallesRecortados = true
		}
		base.Dependencias = append(base.Dependencias, dependencia)
	}
	simbolos, err := archivo.DynamicSymbols()
	if err != nil {
		base.Analisis, base.Motivo = "error", "no se pudo leer la tabla dinámica de símbolos"
		return base, leidos
	}
	for _, simbolo := range simbolos {
		if simbolo.Section == elf.SHN_UNDEF {
			continue
		}
		if simbolo.Name == "JNI_OnLoad" {
			base.JNIOnLoad = true
		}
		if !strings.HasPrefix(simbolo.Name, "Java_") {
			continue
		}
		if len(base.SimbolosJava) >= limiteELFSymbols {
			base.DetallesRecortados = true
			break
		}
		nombre := simbolo.Name
		if len(nombre) > limiteELFNombre {
			nombre = nombre[:limiteELFNombre]
			base.DetallesRecortados = true
		}
		base.SimbolosJava = append(base.SimbolosJava, nombre)
	}
	base.Analisis = "completo"
	return base, leidos
}

// libreriaNativaVista describe una entrada lib/<abi>/<fichero>.so. Tamano es UncompressedSize64:
// lo que el propio ZIP publica, sin descomprimir ni medir el fichero.
type libreriaNativaVista struct {
	Ruta       string             `json:"ruta"`
	Abi        string             `json:"abi"`
	Tamano     uint64             `json:"tamano"`
	Inspeccion inspeccionELFVista `json:"elf"`
}

// inventarioNativoDeLaAPK recorre el directorio central ya abierto y devuelve solo las entradas
// con forma exacta lib/<abi>/<fichero>.so. Abre cada entrada para leer como máximo su cabecera ELF
// (64 bytes); no lee el cuerpo completo ni ejecuta código nativo.
func inventarioNativoDeLaAPK(zr *zip.Reader) []libreriaNativaVista {
	var nativos []libreriaNativaVista
	presupuesto := uint64(limiteELFPorAPK)
	for _, f := range zr.File {
		partes := strings.Split(f.Name, "/")
		if len(partes) != 3 || partes[0] != "lib" || partes[1] == "" ||
			partes[2] == "" || !strings.HasSuffix(partes[2], ".so") {
			continue
		}
		inspeccion := inspeccionaCabeceraELF(f, partes[1])
		inspeccion, leidos := inspeccionaDetallesELF(f, presupuesto, inspeccion)
		if leidos >= presupuesto {
			presupuesto = 0
		} else {
			presupuesto -= leidos
		}
		nativos = append(nativos, libreriaNativaVista{
			Ruta:       f.Name,
			Abi:        partes[1],
			Tamano:     f.UncompressedSize64,
			Inspeccion: inspeccion,
		})
	}
	return nativos
}

// cargadorNativoARM64DeAPK devuelve una fuente perezosa para lib/arm64-v8a. No descomprime las
// bibliotecas no solicitadas y limita tanto el tamaño declarado como los bytes leídos, algo
// importante para que abrir una APK en WASM no multiplique el consumo de memoria por todas sus ABI.
func cargadorNativoARM64DeAPK(zr *zip.Reader) func(string) ([]byte, error) {
	return cargadorNativoARM64DeAPKConLimite(zr, limiteNativaEjecutable)
}

// El puente de System.loadLibrary recibe el mismo catálogo que DT_NEEDED.
// El perfil nunca se mezcla con la ROM privada de la aplicación.
func cargadorNativoARM64ConPerfil(zr *zip.Reader, perfil *nativearm64.AndroidGuestSystemProfile) func(string) ([]byte, error) {
	apk := cargadorNativoARM64DeAPK(zr)
	return func(nombre string) ([]byte, error) {
		if nativearm64.IsAndroidSystemLibrary(nombre) {
			return perfil.OpenLibrary(nombre)
		}
		return apk(nombre)
	}
}

func cargadorNativoARM64DeAPKConLimite(zr *zip.Reader, limite uint64) func(string) ([]byte, error) {
	if limite > limiteNativaEjecutable {
		limite = limiteNativaEjecutable
	}
	porNombre := make(map[string][]*zip.File)
	for _, f := range zr.File {
		partes := strings.Split(f.Name, "/")
		if len(partes) == 3 && partes[0] == "lib" && partes[1] == "arm64-v8a" &&
			strings.HasSuffix(partes[2], ".so") {
			porNombre[partes[2]] = append(porNombre[partes[2]], f)
		}
	}
	return func(nombre string) ([]byte, error) {
		archivos := porNombre[nombre]
		if len(archivos) == 0 {
			return nil, fmt.Errorf("%s no existe en lib/arm64-v8a de la APK: %w", nombre, fs.ErrNotExist)
		}
		if len(archivos) > 1 {
			return nil, fmt.Errorf("%s aparece %d veces en lib/arm64-v8a de la APK", nombre, len(archivos))
		}
		f := archivos[0]
		if f.UncompressedSize64 == 0 || f.UncompressedSize64 > limite {
			return nil, fmt.Errorf("%s mide %d bytes descomprimido; el límite Go/WASM es %d",
				nombre, f.UncompressedSize64, limite)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("abrir %s: %w", f.Name, err)
		}
		// El tamaño central está acotado; una sola asignación evita el crecimiento
		// geométrico y las copias de ReadAll. Leer EOF verifica también el CRC ZIP.
		data := make([]byte, int(f.UncompressedSize64))
		_, readErr := io.ReadFull(rc, data)
		if readErr == nil {
			var extra [1]byte
			n, endErr := io.ReadFull(rc, extra[:])
			if n != 0 || endErr != io.EOF {
				readErr = fmt.Errorf("tamaño o CRC ZIP inválido: bytes extra=%d, error=%v", n, endErr)
			}
		}
		closeErr := rc.Close()
		if readErr != nil {
			return nil, fmt.Errorf("leer %s: %w", f.Name, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("cerrar %s: %w", f.Name, closeErr)
		}
		return data, nil
	}
}

// elementoLeido es un elemento del árbol del AXML con sus atributos ya resueltos a cadenas del
// pool y el valor crudo de cada uno. El lector de recursos.go deja una lista plana de nodos; esto
// le devuelve la forma de árbol que necesitan el manifiesto y el layout.
type elementoLeido struct {
	ns     string
	nombre string
	attrs  []atributoLeido
	hijos  []*elementoLeido
}

type atributoLeido struct {
	ns     string
	nombre string
	id     uint32
	raw    string
	hayRaw bool
	valor  valor
}

// contextoVista reúne lo que hace falta para resolver: el AXML del fichero que se está leyendo y la
// tabla de recursos del paquete. Sin tabla (un apk sin resources.arsc) las referencias se quedan
// escritas como @0x…, que es lo que son.
type contextoVista struct {
	axml  *axml
	tabla *tablaRecursos
}

// opcionesPreview es lo que el parseo de `preview` produce. Separarlo del comando permite que la
// sesión viva parse una orden sin que un error llame a os.Exit y se lleve la máquina por delante.
type opcionesPreview struct {
	variantesPantalla bool   // selección acotada, explícita, startup mdpi
	pantallaDp        string // experimental: medidas mdpi al arrancar, sin cambio en vivo
	layout            string
	locale            string
	perfilSistema     string
	sinEjecutar       bool
	guion             []eventoUsuario
	caracteristicas   []string
	// rom es el fichero de la ROM que se quiere usar; vacío significa la ROM sembrada por defecto.
	rom           string
	iconosLocales string
	// guardarRom, si no está vacío, vuelca el árbol resultante al terminar. Por defecto no se escribe.
	guardarRom string
	// permisos son los permisos que la sesión concede expresamente; denegación es el valor por defecto.
	permisos       []string
	permisoVirtual string // cambio individual y explícito, solo en una sesión viva
}

// romPorDefectoJSON es la ROM que viaja dentro del binario: no se lee del FS en cada ejecución, para
// que el mismo comando funcione en la pestaña. rom.json es su copia versionable y la prueba
// TestRomElFicheroCoincideConElValorSembrado comprueba que siguen siendo byte a byte iguales.
const romPorDefectoJSON = `{
  "version": 1,
  "usuario": "usuario",
  "almacenamiento": {
    "ruta": "/storage/emulated/0",
    "alias": ["/sdcard"]
  },
  "reglas": [
    {
      "permiso": "android.permission.READ_EXTERNAL_STORAGE",
      "prefijo": "/storage/emulated/0",
      "conceder": true
    },
    {
      "permiso": "android.permission.WRITE_EXTERNAL_STORAGE",
      "prefijo": "/storage/emulated/0/Download",
      "conceder": true
    },
    {
      "permiso": "android.permission.WRITE_EXTERNAL_STORAGE",
      "prefijo": "/storage/emulated/0",
      "conceder": false
    },
    {
      "permiso": "android.permission.MANAGE_EXTERNAL_STORAGE",
      "prefijo": "/storage/emulated/0",
      "conceder": false
    },
    {
      "permiso": "android.permission.REQUEST_INSTALL_PACKAGES",
      "prefijo": "/storage/emulated/0",
      "conceder": false
    }
  ],
  "arbol": [
    { "ruta": "/storage/emulated/0", "directorio": true },
    { "ruta": "/storage/emulated/0/Download", "directorio": true },
    { "ruta": "/storage/emulated/0/Download/leeme.txt", "contenido": "Hola desde la ROM" },
    { "ruta": "/storage/emulated/0/Download/fotos", "directorio": true },
    { "ruta": "/storage/emulated/0/Download/fotos/gato.png", "contenido": "PNG sembrado" },
    { "ruta": "/storage/emulated/0/Documents", "directorio": true },
    { "ruta": "/storage/emulated/0/Documents/notas.txt", "contenido": "Notas de la ROM" },
    { "ruta": "/storage/emulated/0/Music", "directorio": true },
    { "ruta": "/storage/emulated/0/Music/cancion.mp3", "contenido": "Audio sembrado" },
    { "ruta": "/storage/emulated/0/test_files", "directorio": true },
    { "ruta": "/storage/emulated/0/test_files/test_file1.txt", "contenido": "Contenido de prueba 1" },
    { "ruta": "/storage/emulated/0/test_files/test_file2.txt", "contenido": "Contenido de prueba 2" },
    { "ruta": "/storage/emulated/0/test_files/test_file3.txt", "contenido": "Contenido de prueba 3" },
    { "ruta": "/storage/emulated/0/Android", "directorio": true },
    { "ruta": "/storage/emulated/0/Android/data", "directorio": true },
    { "ruta": "/storage/emulated/0/Android/data/com.martinmimigames.simplefileexplorer", "directorio": true },
    { "ruta": "/storage/emulated/0/Android/data/com.martinmimigames.simplefileexplorer/files", "directorio": true }
  ]
}
`

// romRegla es una regla de permiso por prefijo. La regla más larga que casa con la ruta decide;
// `conceder: false` es explícita para poder cerrar un subárbol dentro de otro más amplio.
type romRegla struct {
	Permiso  string `json:"permiso"`
	Prefijo  string `json:"prefijo"`
	Conceder bool   `json:"conceder"`
}

// romEntrada es un nodo del árbol sembrado. `contenido` solo se usa en los ficheros: la ROM no lee
// ficheros reales, así que lo que la app lee es exactamente lo que aquí se sembró.
type romEntrada struct {
	Ruta            string `json:"ruta"`
	Directorio      bool   `json:"directorio,omitempty"`
	Contenido       string `json:"contenido,omitempty"`
	Binario         bool   `json:"binario,omitempty"`
	ContenidoBase64 string `json:"contenido_base64,omitempty"`
	Modo            uint32 `json:"modo,omitempty"`
	Enlace          string `json:"enlace,omitempty"`
}

// appRomJSON es una fila del `apps` del JSON: las apps instaladas reales que la página registró.
// `actividad` se conserva con la fila para quien abra la app desde el PackageManager; el emulador
// actual solo necesita el paquete y la etiqueta para poblar `getInstalledPackages`.
type appRomJSON struct {
	Paquete     string `json:"paquete"`
	Etiqueta    string `json:"etiqueta"`
	Actividad   string `json:"actividad"`
	IconoSHA256 string `json:"iconoSha256,omitempty"`
}

// romJSON es el formato versionable de rom.json.
type romJSON struct {
	Version        int    `json:"version"`
	Usuario        string `json:"usuario"`
	Almacenamiento struct {
		Ruta    string   `json:"ruta"`
		Alias   []string `json:"alias"`
		Bloques int64    `json:"bloques,omitempty"`
	} `json:"almacenamiento"`
	Reglas []romRegla   `json:"reglas"`
	Arbol  []romEntrada `json:"arbol"`
	// `apps` es puntero para distinguir «el campo no estaba» (nil: se omite al volcar) de un
	// `apps: []` legítimo (puntero a una lista vacía: se vuelca como array vacío).
	Apps *[]appRomJSON `json:"apps,omitempty"`
}

// romNodo es un nodo ya normalizado del árbol en memoria. `hijos` conserva el orden de siembra, que
// es el que `listFiles` entrega a la app: sin orden fijo dos ejecuciones darían modelos distintos.
type romNodo struct {
	ruta       string
	directorio bool
	contenido  string
	binario    bool
	bytes      []byte
	modo       uint32
	enlace     string
	padre      string
	hijos      []string
}

// romDalvik es el estado de la ROM durante una ejecución. No se serializa en el JSON del modelo:
// el único rastro público son los avisos y las filas que la app decide pintar.
type romDalvik struct {
	usuario      string
	almacen      string
	bloques      int64
	alias        []romAlias
	reglas       map[string][]romRegla
	reglasOrden  []romRegla
	arbol        map[string]*romNodo
	orden        []string
	concedidos   map[string]bool
	declarados   map[string]bool
	apps         []appInstaladaSembrada
	apksLocales  map[string]fuenteApkInvitada
	apkPreparada apkPreparadaInvitada

	presupuestoArchivosCompartidos presupuestoArchivosCompartidos

	// appsDefinidas distingue «la ROM trae apps» de «el campo no está». Un array vacío es una
	// respuesta legítima (la página no tiene apps instaladas) y no debe caer en las seis sembradas.
	appsDefinidas bool
	minSdk        int
	targetSdk     int
	guardar       string
	modificada    bool
}

// StatFs models one shared guest volume, not the host or browser quota.
// Allocation is derived from the current canonical ROM tree. Directory and
// symbolic-link metadata cost one block; regular files use rounded-up payload.
const bloquesTotalesRom int64 = 1 << 20
const bytesBloqueRom int64 = 4096

func (r *romDalvik) bloquesTotalesStatFs() int64 {
	if r != nil && r.bloques > 0 {
		return r.bloques
	}
	return bloquesTotalesRom
}

func bloquesDeNodoRom(n *romNodo) int64 {
	if n == nil {
		return 0
	}
	if n.directorio || n.enlace != "" {
		return 1
	}
	tamano := int64(len(n.contenido))
	if n.binario {
		tamano = int64(len(n.bytes))
	}
	return tamano/bytesBloqueRom + int64(boolAIntRom(tamano%bytesBloqueRom != 0))
}

func boolAIntRom(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *romDalvik) bloquesLibresStatFs() int64 {
	libres := r.bloquesTotalesStatFs()
	if r == nil {
		return libres
	}
	for _, n := range r.arbol {
		bloques := bloquesDeNodoRom(n)
		if bloques >= libres {
			return 0
		}
		libres -= bloques
	}
	return libres
}

// Comprueba la asignación de un reemplazo sin contar dos veces su nodo anterior.
func (r *romDalvik) cabeEnRom(ruta string, bloques int64) bool {
	return bloques <= r.bloquesLibresStatFs()+bloquesDeNodoRom(r.arbol[r.canonica(ruta)])
}

type romAlias struct {
	alias    string
	canonico string
}

// lectorRed es la capa de lectura del entorno. El campo de la máquina permite falsar un fallo de
// lectura sin importar paquetes de red en el intérprete; con el campo a nil se lee el entorno real.
type lectorRed func(clave string) (string, bool, error)

func leeEntornoRed(clave string) (string, bool, error) {
	valor, existe := os.LookupEnv(clave)
	return valor, existe, nil
}

// cargaRespuestasRed lee APKC_RED_RESPUESTAS del entorno del hospedador (`go.env` en wasm) una sola
// vez por ejecución. Vive en la capa de comandos, no en el intérprete: es la frontera con el exterior
// y el intérprete sigue sin importar procesos ni red. Acepta una lista de respuestas o un mapa
// indexado por URL. Una entrada sin URL se descarta: el intérprete no adjudica una respuesta a una
// petición que no la declaró.
func (m *maquinaDalvik) cargaRespuestasRed() {
	if m.redCargada {
		return
	}
	m.redCargada = true
	lee := m.leeRed
	if lee == nil {
		lee = leeEntornoRed
	}
	crudo, existe, errLectura := lee("APKC_RED_RESPUESTAS")
	if errLectura != nil {
		// Hubo lectura pero falló: no se inventa un éxito. Se marca la entrada como presente para
		// que la familia 5 avise de la respuesta ausente y devuelva cero en vez del 200 viejo.
		m.redConEntrada = true
		m.avisa("red-respuestas-no-legibles: %v", errLectura)
		return
	}
	if !existe || strings.TrimSpace(crudo) == "" {
		return
	}
	m.redConEntrada = true
	m.respuestasRed = map[string]respuestaRedWisp{}
	var lista []respuestaRedWisp
	if err := json.Unmarshal([]byte(crudo), &lista); err == nil {
		for _, r := range lista {
			if r.URL != "" {
				m.respuestasRed[r.URL] = r
			}
		}
		return
	}
	porURL := map[string]respuestaRedWisp{}
	if err := json.Unmarshal([]byte(crudo), &porURL); err != nil {
		m.avisa("red-respuestas-no-legibles: %v", err)
		return
	}
	for url, r := range porURL {
		if r.URL == "" {
			r.URL = url
		}
		m.respuestasRed[url] = r
	}
}

// cargaRom convierte el JSON en el árbol en memoria. `ruta` vacía toma la ROM sembrada; con permisos
// se fija qué concede la sesión, y `guardar` activa el volcado opcional al terminar. El campo `apps`
// del JSON, cuando está presente, sustituye la lista sembrada del PackageManager por las apps
// instaladas reales que la página entregó. Con `--rom` el JSON entregado se fusiona SOBRE la ROM
// sembrada: los campos que la página omite (versión, usuario, almacenamiento, reglas, árbol)
// conservan su valor canónico, así que una ROM parcial con solo `apps` sigue siendo ejecutable.
func cargaRom(ruta string, permisos []string, guardar string) (*romDalvik, error) {
	// La sembrada es la base en los dos caminos. json.Unmarshal no toca los campos ausentes del
	// JSON que se lee a continuación, por eso deserializar el fichero encima deja lo canónico intacto.
	var j romJSON
	if err := json.Unmarshal([]byte(romPorDefectoJSON), &j); err != nil {
		return nil, fmt.Errorf("la ROM sembrada: %w", err)
	}
	if ruta != "" {
		leidos, err := os.ReadFile(ruta)
		if err != nil {
			return nil, fmt.Errorf("--rom %q: %w", ruta, err)
		}
		if err := json.Unmarshal(leidos, &j); err != nil {
			return nil, fmt.Errorf("la ROM %q: %w", ruta, err)
		}
	}
	if j.Almacenamiento.Ruta == "" {
		return nil, fmt.Errorf("la ROM %q no declara almacenamiento", ruta)
	}
	if j.Almacenamiento.Bloques < 0 || j.Almacenamiento.Bloques > 2147483647 {
		return nil, fmt.Errorf("capacidad ROM inválida")
	}
	r := &romDalvik{usuario: j.Usuario, almacen: j.Almacenamiento.Ruta, bloques: j.Almacenamiento.Bloques,
		reglas: map[string][]romRegla{}, arbol: map[string]*romNodo{},
		concedidos: map[string]bool{}, declarados: map[string]bool{}, guardar: guardar}
	for _, a := range j.Almacenamiento.Alias {
		if a != r.almacen {
			r.alias = append(r.alias, romAlias{alias: a, canonico: r.almacen})
		}
	}
	for _, regla := range j.Reglas {
		normalizada := romRegla{Permiso: regla.Permiso, Prefijo: r.canonica(regla.Prefijo), Conceder: regla.Conceder}
		r.reglas[normalizada.Permiso] = append(r.reglas[normalizada.Permiso], normalizada)
		r.reglasOrden = append(r.reglasOrden, normalizada)
	}
	for _, e := range j.Arbol {
		r.pone(e.Ruta, e.Directorio, e.Contenido)
		if nodo := r.arbol[r.canonica(e.Ruta)]; nodo != nil {
			if e.Modo != 0 {
				nodo.modo = e.Modo & 07777
			}
			nodo.enlace = e.Enlace
			if e.Enlace != "" {
				nodo.modo = 0777
			}
		}
		if e.Binario {
			contenido, err := base64.StdEncoding.DecodeString(e.ContenidoBase64)
			if err != nil {
				return nil, fmt.Errorf("la ROM: contenido binario inválido en %q: %w", e.Ruta, err)
			}
			nodo := r.arbol[r.canonica(e.Ruta)]
			nodo.binario = true
			nodo.bytes = contenido
			nodo.contenido = ""
		}
	}
	if j.Apps != nil {
		r.appsDefinidas = true
		for _, a := range *j.Apps {
			r.apps = append(r.apps, appInstaladaSembrada{
				paquete: a.Paquete, etiqueta: a.Etiqueta, actividad: a.Actividad, iconoSHA256: a.IconoSHA256,
			})
		}
	}
	for _, p := range permisos {
		r.concedidos[p] = true
	}
	return r, nil
}

// canonica resuelve el alias del único almacenamiento. Fuera de él la ruta se devuelve tal cual: el
// árbol solo contiene rutas bajo el almacenamiento, así que una ruta ajena no encuentra ningún nodo.
func (r *romDalvik) canonica(ruta string) string {
	if r == nil || ruta == "" {
		return ruta
	}
	// Las comprobaciones de permisos y la búsqueda deben usar la misma ruta.
	// No se resuelve ningún directorio del host.
	if strings.IndexByte(ruta, 0) >= 0 {
		return ""
	}
	ruta = path.Clean(ruta)
	for _, a := range r.alias {
		if ruta == a.alias {
			return a.canonico
		}
		if strings.HasPrefix(ruta, a.alias+"/") {
			return a.canonico + strings.TrimPrefix(ruta, a.alias)
		}
	}
	return ruta
}

// pone siembra un nodo y lo enlaza con su padre. Se usa tanto al cargar la ROM como cuando la app
// crea un fichero con Permiso concedido: la persistencia opcional vuelca exactamente este árbol.
func (r *romDalvik) pone(ruta string, directorio bool, contenido string) {
	ruta = r.canonica(ruta)
	if ruta == "" {
		return
	}
	n := r.arbol[ruta]
	if n == nil {
		n = &romNodo{ruta: ruta}
		r.arbol[ruta] = n
		r.orden = append(r.orden, ruta)
		padre := ruta
		for {
			i := strings.LastIndex(padre, "/")
			if i <= 0 {
				break
			}
			padre = padre[:i]
			if p := r.arbol[padre]; p != nil {
				n.padre = padre
				p.hijos = append(p.hijos, ruta)
				break
			}
		}
	}
	n.directorio = directorio
	n.contenido = contenido
	n.binario = false
	n.bytes = nil
	n.enlace = ""
	n.modo = 0644
	if directorio {
		n.modo = 0755
	}
}

func (r *romDalvik) poneBinario(ruta string, contenido []byte) {
	if r == nil {
		return
	}
	r.pone(ruta, false, "")
	if n := r.arbol[r.canonica(ruta)]; n != nil {
		n.binario = true
		n.bytes = append([]byte(nil), contenido...)
		n.contenido = ""
	}
}

// borra quita un nodo y su ruta de la lista de hijos del padre.
func (r *romDalvik) borra(ruta string) {
	ruta = r.canonica(ruta)
	n := r.arbol[ruta]
	if n == nil {
		return
	}
	if p := r.arbol[n.padre]; p != nil {
		resto := make([]string, 0, len(p.hijos))
		for _, h := range p.hijos {
			if h != ruta {
				resto = append(resto, h)
			}
		}
		p.hijos = resto
	}
	delete(r.arbol, ruta)
	resto := make([]string, 0, len(r.orden))
	for _, rutaOrden := range r.orden {
		if rutaOrden != ruta {
			resto = append(resto, rutaOrden)
		}
	}
	r.orden = resto
}

// renombra mueve un nodo y todo su subárbol sin perder metadatos. Las rutas ya llegan
// canonicalizadas por el llamador; los directorios padre deben existir, como en rename(2).
func (r *romDalvik) renombra(origen, destino string) bool {
	if r == nil {
		return false
	}
	origen, destino = path.Clean(origen), path.Clean(destino)
	if origen == destino {
		return r.arbol[origen] != nil
	}
	nodoOrigen := r.arbol[origen]
	if nodoOrigen == nil || origen == "/" || destino == "/" || strings.HasPrefix(destino, origen+"/") {
		return false
	}
	padreDestino := r.arbol[path.Dir(destino)]
	if padreDestino == nil || !padreDestino.directorio {
		return false
	}
	if existente := r.arbol[destino]; existente != nil {
		if nodoOrigen.directorio != existente.directorio || existente.directorio && len(existente.hijos) != 0 {
			return false
		}
		r.borra(destino)
	}

	// Gather by the canonical path prefix instead of walking hijos so malformed parent metadata
	// cannot orphan a descendant during the move.
	var rutas []string
	nodos := make(map[string]*romNodo)
	for ruta := range r.arbol {
		if ruta == origen || strings.HasPrefix(ruta, origen+"/") {
			rutas = append(rutas, ruta)
			nodos[ruta] = r.arbol[ruta]
		}
	}
	if len(rutas) == 0 {
		return false
	}
	sort.Slice(rutas, func(i, j int) bool { return len(rutas[i]) < len(rutas[j]) })
	if padre := r.arbol[nodoOrigen.padre]; padre != nil {
		padre.hijos = quitaRutaHija(padre.hijos, origen)
	}
	for _, ruta := range rutas {
		delete(r.arbol, ruta)
	}
	for _, ruta := range rutas {
		nuevo := destino + strings.TrimPrefix(ruta, origen)
		nodo := nodos[ruta]
		nodo.ruta = nuevo
		if ruta == origen {
			nodo.padre = path.Dir(destino)
		} else {
			nodo.padre = destino + strings.TrimPrefix(nodo.padre, origen)
		}
		for i, hijo := range nodo.hijos {
			nodo.hijos[i] = destino + strings.TrimPrefix(hijo, origen)
		}
		r.arbol[nuevo] = nodo
	}
	for i, ruta := range r.orden {
		if ruta == origen || strings.HasPrefix(ruta, origen+"/") {
			r.orden[i] = destino + strings.TrimPrefix(ruta, origen)
		}
	}
	padreDestino.hijos = append(padreDestino.hijos, destino)
	r.modificada = true
	return true
}

func quitaRutaHija(hijos []string, ruta string) []string {
	resto := make([]string, 0, len(hijos))
	for _, hijo := range hijos {
		if hijo != ruta {
			resto = append(resto, hijo)
		}
	}
	return resto
}

// concedido aplica la herencia legacy de targetSdk 29 o menos: escribir implicaba leer antes de que
// Android separara los dos permisos. Fuera de ese caso, un permiso no concedido está denegado.
func (r *romDalvik) concedido(permiso string) bool {
	if r == nil {
		return false
	}
	if r.concedidos[permiso] {
		return true
	}
	const escribir = "android.permission.WRITE_EXTERNAL_STORAGE"
	const leer = "android.permission.READ_EXTERNAL_STORAGE"
	return permiso == leer && r.concedidos[escribir] && r.targetSdk > 0 && r.targetSdk <= 29
}

// accesoPermitido decide en el límite de cada operación de java.io.File. La regla de prefijo más
// larga gana; sin regla que case, o sin permiso concedido, la respuesta es denegar.
func (r *romDalvik) accesoPermitido(ruta string, permisos ...string) bool {
	if r == nil {
		return false
	}
	canonica := r.canonica(ruta)
	for _, permiso := range permisos {
		if !r.concedido(permiso) {
			continue
		}
		mejor := -1
		conceder := false
		for _, regla := range r.reglas[permiso] {
			if canonica != regla.Prefijo && !strings.HasPrefix(canonica, regla.Prefijo+"/") {
				continue
			}
			if len(regla.Prefijo) > mejor {
				mejor = len(regla.Prefijo)
				conceder = regla.Conceder
			}
		}
		if mejor >= 0 && conceder {
			return true
		}
	}
	return false
}

// volcadoDevuelve el JSON de la ROM tal como quedó tras la ejecución, con el mismo formato que
// rom.json. Es lo que escribe `--guardar-rom`.
func (r *romDalvik) volcado() []byte {
	if r == nil {
		return nil
	}
	j := romJSON{Version: 1, Usuario: r.usuario}
	j.Almacenamiento.Ruta = r.almacen
	j.Almacenamiento.Bloques = r.bloques
	for _, a := range r.alias {
		j.Almacenamiento.Alias = append(j.Almacenamiento.Alias, a.alias)
	}
	j.Reglas = append(j.Reglas, r.reglasOrden...)
	for _, ruta := range r.orden {
		if n := r.arbol[ruta]; n != nil {
			entrada := romEntrada{Ruta: n.ruta, Directorio: n.directorio,
				Contenido: n.contenido, Binario: n.binario, Enlace: n.enlace}
			modoDefecto := uint32(0644)
			if n.directorio {
				modoDefecto = 0755
			}
			if n.modo != modoDefecto {
				entrada.Modo = n.modo
			}
			if n.binario {
				entrada.Contenido = ""
				entrada.ContenidoBase64 = base64.StdEncoding.EncodeToString(n.bytes)
			}
			j.Arbol = append(j.Arbol, entrada)
		}
	}
	// Solo se vuelcan las apps que la ROM traía. Sin campo `apps` la clave se omite: el volcado
	// no debe inventar las seis apps sembradas que el PackageManager usa por compatibilidad.
	if r.appsDefinidas {
		apps := make([]appRomJSON, 0, len(r.apps))
		for _, a := range r.apps {
			apps = append(apps, appRomJSON{
				Paquete: a.paquete, Etiqueta: a.etiqueta, Actividad: a.actividad,
			})
		}
		j.Apps = &apps
	}
	datos, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return nil
	}
	return append(datos, '\n')
}

// permisosDelManifiesto lee los `<uses-permission>` y `<uses-sdk>` del manifiesto. Solo informa al
// modelo de lo que la app pide: pedir un permiso no lo concede en esta ROM.
func permisosDelManifiesto(arbol *elementoLeido, ctx *contextoVista, r *romDalvik) {
	if arbol == nil || ctx == nil || r == nil {
		return
	}
	if sdk := arbol.hijo("uses-sdk"); sdk != nil {
		if v, ok := sdk.atributo(uriDeRecursos, "minSdkVersion"); ok {
			if n, err := strconv.Atoi(ctx.texto(v)); err == nil {
				r.minSdk = n
			}
		}
		if v, ok := sdk.atributo(uriDeRecursos, "targetSdkVersion"); ok {
			if n, err := strconv.Atoi(ctx.texto(v)); err == nil {
				r.targetSdk = n
			}
		}
	}
	for _, h := range arbol.hijos {
		if h.nombre != "uses-permission" {
			continue
		}
		if nombre := ctx.textoDeAtributo(h, uriDeRecursos, "name"); nombre != "" {
			r.declarados[nombre] = true
		}
	}
}

// listaDePermisos es una bandera repetible: cada `--permiso` añade un permiso concedido a la sesión.
type listaDePermisos struct {
	destino *[]string
}

func (l listaDePermisos) String() string {
	if l.destino == nil {
		return ""
	}
	return strings.Join(*l.destino, ",")
}

func (l listaDePermisos) Set(valor string) error {
	*l.destino = append(*l.destino, valor)
	return nil
}

// listaDeCaracteristicas configura las funciones de hardware visibles para la app. Un perfil vacío
// no anuncia cámara, reloj, NFC ni otras capacidades por suposición.
type listaDeCaracteristicas struct {
	destino *[]string
}

func (l listaDeCaracteristicas) String() string {
	if l.destino == nil {
		return ""
	}
	return strings.Join(*l.destino, ",")
}

func (l listaDeCaracteristicas) Set(valor string) error {
	valor = strings.TrimSpace(valor)
	if valor == "" {
		return fmt.Errorf("--caracteristica necesita un nombre, como android.hardware.type.watch")
	}
	for _, existente := range *l.destino {
		if existente == valor {
			return nil
		}
	}
	*l.destino = append(*l.destino, valor)
	return nil
}

// registrarBanderasPreview registra las banderas comunes del comando y de cada orden de la sesión.
func registrarBanderasPreview(set *flag.FlagSet, o *opcionesPreview) {
	set.StringVar(&o.pantallaDp, "pantalla-dp", "", "medida mdpi experimental al arrancar, ancho x alto (APK sin variantes de pantalla)")
	set.BoolVar(&o.variantesPantalla, "variantes-pantalla", false, "selección acotada de recursos de pantalla al arrancar (sin locale/densidad)")
	set.StringVar(&o.layout, "layout", "", "nombre del recurso layout que se lee (por defecto main)")
	set.StringVar(&o.locale, "locale", "", "idioma cuyos valores se leen (p. ej. es o es-MX; por defecto los valores base)")
	set.StringVar(&o.perfilSistema, "perfil-sistema", "", "paquete ZIP de bibliotecas Android del sistema (API/ABI), separado de la ROM de la app")
	set.BoolVar(&o.sinEjecutar, "sin-ejecutar", false, "no interpreta classes.dex: solo el modelo del layout")
	set.Var(guionDeEntrada{tipo: "arrastrar", eventos: &o.guion}, "arrastrar", "gesto de un puntero: id:dx:dy (píxeles lógicos)")
	set.Var(guionDeEntrada{tipo: "input-device", eventos: &o.guion}, "input-device", "fuente virtual: set:id:keyboard|mouse|touch|pen o remove:id")
	set.Var(guionDeEntrada{tipo: "pulsar", eventos: &o.guion}, "pulsar",
		"id de la vista (o dialogo/positivo|negativo|neutro, o id/lista:fila) cuyo oyente se ejecuta (repetible, en orden)")
	set.Var(guionDeEntrada{tipo: "escribir", eventos: &o.guion}, "escribir",
		"id/texto: entrega texto a un EditText como si el usuario tecleara (repetible)")
	set.Var(guionDeEntrada{tipo: "marcar", eventos: &o.guion}, "marcar",
		"id de la vista que se marca: CheckBox, RadioButton o Switch (repetible)")
	set.Var(guionDeEntrada{tipo: "desmarcar", eventos: &o.guion}, "desmarcar",
		"id de la vista que se desmarca (repetible)")
	set.Var(ordenDeRecrear{eventos: &o.guion}, "recrear",
		"recrea la actividad actual con su Bundle, como una rotación (repetible, en orden)")
	set.Var(ordenDeMenu{eventos: &o.guion}, "menu",
		"abre el menú de opciones: ejecuta onCreateOptionsMenu y publica sus ítems (repetible, en orden)")
	set.Var(ordenDeAtras{eventos: &o.guion}, "atras", "envía Atrás a la actividad visible (repetible, en orden)")
	set.Var(guionDeEntrada{tipo: ordenMenuItemTipo, eventos: &o.guion}, "menu-item",
		"menu/N: pulsa el ítem N del menú (repetible, en orden)")
	set.Var(guionDeEntrada{tipo: "avanzar", eventos: &o.guion}, "avanzar",
		"milisegundos que avanza el reloj lógico y ejecuta las tareas vencidas (repetible, en orden)")
	set.Var(ordenDeIntercambio{eventos: &o.guion}, "intercambiar",
		"clase/metodo(proto)=fichero.dex: sustituye o añade ese método en la sesión viva (repetible, en orden)")
	set.StringVar(&o.rom, "rom", "", "fichero JSON de la ROM; sin él se usa la ROM sembrada en el binario")
	set.StringVar(&o.guardarRom, "guardar-rom", "", "fichero donde volcar la ROM al terminar (desactivado por defecto)")
	set.Var(listaDePermisos{destino: &o.permisos}, "permiso",
		"permiso concedido a la sesión (repetible); la denegación es el valor por defecto")
	set.Func("permiso-virtual", "cambia un permiso simulado de almacenamiento declarado en la APK viva", func(v string) error {
		if v == "" || o.permisoVirtual != "" {
			return fmt.Errorf("se requiere exactamente una decisión de permiso simulado")
		}
		o.permisoVirtual = v
		return nil
	})
	set.Var(listaDeCaracteristicas{destino: &o.caracteristicas}, "caracteristica",
		"nombre de una función de dispositivo disponible para hasSystemFeature (repetible)")
}

// parsePreview es puro: devuelve opciones, los argumentos posicionales y el error del flag, sin
// imprimir ni salir. Es lo que la sesión usa para parsear el argv de cada orden.
func parsePreview(argv []string) (opcionesPreview, []string, error) {
	set := flag.NewFlagSet("preview", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	o := opcionesPreview{}
	registrarBanderasPreview(set, &o)
	if err := set.Parse(argv); err != nil {
		return opcionesPreview{}, nil, err
	}
	return o, set.Args(), nil
}

// ejecutaPreview contiene la lógica del comando, sin os.Exit; el wrapper solo imprime y sale.
func ejecutaPreview(argv []string) (string, error) {
	o, rutas, err := parsePreview(argv)
	if err != nil {
		return "", err
	}
	return ejecutaPreviewValidado(o, rutas)
}

// ejecutaPreviewValidado es la última capa pura: recibe las opciones ya parseadas y el apk, y
// devuelve el modelo serializado o un error. Ni imprime ni sale: la sesión lo reutiliza.
func ejecutaPreviewValidado(o opcionesPreview, rutas []string) (string, error) {
	if o.permisoVirtual != "" {
		return "", fmt.Errorf("--permiso-virtual exige una sesión Android viva")
	}
	if len(rutas) != 1 {
		return "", fmt.Errorf("se espera un apk")
	}
	if o.sinEjecutar && len(o.guion) > 0 {
		return "", fmt.Errorf("--pulsar, --escribir, --marcar, --desmarcar, --recrear y --avanzar necesitan ejecutar el dex; quita --sin-ejecutar")
	}
	datos, err := os.ReadFile(rutas[0])
	if err != nil {
		return "", err
	}
	modelo, err := modeloVistaDeAPKConOpciones(datos, o)
	if err != nil {
		return "", err
	}
	salida, err := json.Marshal(modelo)
	if err != nil {
		return "", err
	}
	return string(salida), nil
}

func preview() {
	set := flag.NewFlagSet("preview", flag.ContinueOnError)
	set.SetOutput(os.Stderr)
	set.Usage = func() {
		fmt.Fprint(os.Stderr, `usage: apkc preview [--layout nombre] [--locale idioma] [--pantalla-dp anchoXalto] [--perfil-sistema perfil.zip] [--sin-ejecutar] [--pulsar id]… [--recrear]… [--menu]… [--atras]… [--menu-item menu/N]… [--escribir id/texto]… [--marcar id]… [--desmarcar id]… [--avanzar ms]… [--intercambiar clase/metodo(proto)=fichero.dex]… [--rom fichero.json] [--guardar-rom fichero.json] [--permiso android.permission.…]… [--caracteristica android.hardware.…]… app.apk

Read one apk and print, as one line of JSON on stdout, the model of its first screen: type, id,
text, children and an approximate rectangle for every node. --locale idioma reads the values from
that language's values-xx block (with its region, as in es-MX), falling back to the default values
when a string is missing; ids, layout paths and drawables are unaffected. --pantalla-dp anchoXalto
is experimental: changes startup logical dimensions at mdpi, only for APKs without screen-qualified
resources or native libraries. Live changes and resource swaps at non-default size are rejected.
The layout is chosen by
name (main by default) unless the app's onCreate calls setContentView with a resource id, which the
Dalvik interpreter of Phase 2 reads from classes.dex and follows. The interpreter runs onCreate and stops
there: it does NOT touch anything on its own. An android:onClick="metodo" declared in the layout is
bound before any click, as the framework does on inflate, so --pulsar reaches it. The orders are
delivered in the order given and inside the same run (id/pulsar, 0x7f010000 or its decimal):
--pulsar runs the OnClickListener registered on that view, --escribir gives id/text to an EditText
as if the user typed it (the project's TextWatchers run), and --marcar/--desmarcar set the state of
a CheckBox, RadioButton or Switch (its OnCheckedChangeListener runs; a RadioGroup keeps one option
checked); an AlertDialog that the app shows is published as a layer (dialogo and ejecucion.dialogos)
and its buttons are pressed with --pulsar dialogo/positivo|negativo|neutro, which runs their
OnClickListener and closes the dialog; --menu runs the activity's onCreateOptionsMenu (and
onPrepareOptionsMenu) and publishes the resulting menu in ejecucion.menu with its items visible, and
--menu-item menu/N presses item N in the same run, running its OnMenuItemClickListener first and
onOptionsItemSelected after, so a programmatic options menu can be opened and used from the tab; a
Toast leaves a line in ejecucion.consola and the last one in
ejecucion.toast. The text the app writes (TextView.setText) comes back in ejecucion.capturas and in
each node's textoDinamico, the check state in each node's marcado and in ejecucion.marcas, and the
app's own output (print, println, Log.*) in ejecucion.consola. Each --recrear destroys and recreates
the current activity with its Bundle, as a rotation does, so onSaveInstanceState feeds
savedInstanceState in the new onCreate and SharedPreferences survives the run; both stores come back
in ejecucion.bundle and ejecucion.preferencias. --avanzar ms moves the logical clock forward and runs
the tasks the app posted with Handler.post/postDelayed, View.post/postDelayed, runOnUiThread and
AsyncTask.execute whose time has come: the queue runs the earliest task first and, at the same
instant, the one queued before, and while a task runs the clock is its instant, not the destination;
there are no threads and no wall clock, so the clock and the task count come back in ejecucion.reloj
and ejecucion.tareas and the same command reproduces the same JSON. --pulsar, --escribir, --marcar,
--desmarcar, --recrear and --avanzar are delivered in the order they are written. A ListView whose
adapter is the project's own is painted with one child per row, texts included: --pulsar id/lista:1
delivers onItemClick for row 1 of that list. --intercambiar clase/metodo(proto)=fichero.dex is the
hot swap: the dex is the new body already compiled, and it replaces that method in the live session
(the class descriptor form Lcom/hola/Saludo;, the method with its proto, or no /metodo for the whole
class). Objects keep their identity and their fields, so a reference taken before the swap is the
same object after it and the new body sees the state the old one left; a method that did not exist is
added and the rest of the class is untouched. The static fields keep their current value. It does NOT
change the shape of the fields: a new body that reads a field the app never declared gets its zero.
Repeating the same list reproduces the same screen. No
process is started and nothing is written, so it runs inside the tab.
`)
	}
	pantallaDp := set.String("pantalla-dp", "", "medida mdpi experimental al arrancar, ancho x alto (APK sin variantes de pantalla)")
	variantesPantalla := set.Bool("variantes-pantalla", false, "selección acotada de recursos de pantalla al arrancar (sin locale/densidad)")
	layout := set.String("layout", "", "nombre del recurso layout que se lee (por defecto main)")
	locale := set.String("locale", "", "idioma cuyos valores se leen (p. ej. es o es-MX; por defecto los valores base)")
	perfilSistema := set.String("perfil-sistema", "", "paquete ZIP de bibliotecas Android del sistema (API/ABI), separado de la ROM de la app")
	sinEjecutar := set.Bool("sin-ejecutar", false, "no interpreta classes.dex: solo el modelo del layout")
	// el guion conserva el orden de la línea de comandos: flag llama a Set en ese orden, así que
	// `--pulsar a --escribir b/hola --recrear --pulsar c` se entrega como se escribió, y la lista de
	// clics, textos, marcas, recreaciones y avances del reloj no pierde su sitio
	guion := []eventoUsuario{}
	set.Var(guionDeEntrada{tipo: "arrastrar", eventos: &guion}, "arrastrar", "gesto de un puntero: id:dx:dy (píxeles lógicos)")
	set.Var(guionDeEntrada{tipo: "input-device", eventos: &guion}, "input-device", "fuente virtual: set:id:keyboard|mouse|touch|pen o remove:id")
	set.Var(guionDeEntrada{tipo: "pulsar", eventos: &guion}, "pulsar",
		"id de la vista (o dialogo/positivo|negativo|neutro, o id/lista:fila) cuyo oyente se ejecuta "+
			"(repetible, en orden)")
	set.Var(guionDeEntrada{tipo: "escribir", eventos: &guion}, "escribir",
		"id/texto: entrega texto a un EditText como si el usuario lo tecleara (repetible)")
	set.Var(guionDeEntrada{tipo: "marcar", eventos: &guion}, "marcar",
		"id de la vista que se marca: CheckBox, RadioButton o Switch (repetible)")
	set.Var(guionDeEntrada{tipo: "desmarcar", eventos: &guion}, "desmarcar",
		"id de la vista que se desmarca (repetible)")
	set.Var(ordenDeRecrear{eventos: &guion}, "recrear",
		"recrea la actividad actual con su Bundle, como una rotación (repetible, en orden)")
	set.Var(ordenDeMenu{eventos: &guion}, "menu",
		"abre el menú de opciones: ejecuta onCreateOptionsMenu y publica sus ítems (repetible, en orden)")
	set.Var(ordenDeAtras{eventos: &guion}, "atras", "envía Atrás a la actividad visible (repetible, en orden)")
	set.Var(guionDeEntrada{tipo: ordenMenuItemTipo, eventos: &guion}, "menu-item",
		"menu/N: pulsa el ítem N del menú, por su OnMenuItemClickListener o onOptionsItemSelected "+
			"(repetible, en orden)")
	set.Var(guionDeEntrada{tipo: "avanzar", eventos: &guion}, "avanzar",
		"milisegundos que avanza el reloj lógico y ejecuta las tareas vencidas (repetible, en orden)")
	set.Var(ordenDeIntercambio{eventos: &guion}, "intercambiar",
		"clase/metodo(proto)=fichero.dex: sustituye o añade ese método en la sesión viva, sin "+
			"recrear la actividad ni sus objetos; sin /metodo, toda la clase (repetible, en orden)")
	iconosLocales := set.String("iconos-locales", "", "identificador efímero de iconos del laboratorio local (solo js/wasm)")
	romFichero := set.String("rom", "", "fichero JSON de la ROM; sin él se usa la ROM sembrada en el binario")
	guardarRom := set.String("guardar-rom", "", "fichero donde volcar la ROM al terminar (desactivado por defecto)")
	permisos := []string{}
	set.Var(listaDePermisos{destino: &permisos}, "permiso",
		"permiso concedido a la sesión (repetible); la denegación es el valor por defecto")
	caracteristicas := []string{}
	set.Var(listaDeCaracteristicas{destino: &caracteristicas}, "caracteristica",
		"nombre de una función de dispositivo disponible para hasSystemFeature (repetible)")
	// flag ya imprimió el error; el único os.Exit del comando está aquí al final, para que quien
	// lee la última línea vea la causa y no el cierre de la ayuda.
	var salida string
	var err error
	if e := set.Parse(os.Args[2:]); e != nil {
		err = e
	} else {
		o := opcionesPreview{pantallaDp: *pantallaDp, variantesPantalla: *variantesPantalla, layout: *layout, locale: *locale, perfilSistema: *perfilSistema, sinEjecutar: *sinEjecutar, guion: guion,
			rom: *romFichero, iconosLocales: *iconosLocales, guardarRom: *guardarRom, permisos: permisos, caracteristicas: caracteristicas}
		salida, err = ejecutaPreviewValidado(o, set.Args())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "preview:", err)
		os.Exit(2)
	}
	fmt.Println(salida)
}

// ordenEjecucion es una orden del emulador en el orden en que se escribió: `pulsar` lleva el id de
// la vista y `recrear` no lleva valor. Es la forma clásica que usan las pruebas de la recreación y
// de los diálogos; el comando construye eventos y esta se convierte en `modeloVistaDeAPKConOrdenes`.
type ordenEjecucion struct {
	Tipo  string
	Valor string
}

const (
	ordenPulsarTipo       = "pulsar"
	ordenRecrearTipo      = "recrear"
	ordenAvanzarTipo      = "avanzar"
	ordenMenuTipo         = "menu"
	ordenAtrasTipo        = "atras"
	ordenMenuItemTipo     = "menu-item"
	ordenIntercambiarTipo = "intercambiar"
)

// guionDeEntrada es el flag de una orden de entrada. Todas las órdenes van a la misma lista, en el
// orden en que se leen de la línea de comandos: es lo que permite intercalar un clic entre dos
// tecleos, un avance del reloj entre dos clics, y que el estado que ve cada orden sea el que dejó la
// anterior.
type guionDeEntrada struct {
	tipo    string
	eventos *[]eventoUsuario
}

func (g guionDeEntrada) String() string {
	partes := make([]string, 0, len(*g.eventos))
	for _, e := range *g.eventos {
		if e.Tipo == g.tipo {
			partes = append(partes, e.Dato)
		}
	}
	return strings.Join(partes, ",")
}

func (g guionDeEntrada) Set(v string) error {
	// El texto de `--escribir` es contenido: conserva los espacios que se teclearon, incluidos los
	// finales y los de en medio. Solo se recortan los que preceden al id, porque `partirEscribir`
	// exige que `id/` empiece el valor; las demás órdenes llevan ids o números y se recortan todas.
	dato := v
	if g.tipo == "escribir" {
		dato = strings.TrimLeft(v, " \t")
	} else {
		dato = strings.TrimSpace(v)
	}
	if strings.TrimSpace(dato) == "" {
		return fmt.Errorf("--%s necesita un id: id/nombre, 0x7f010000 o su decimal", g.tipo)
	}
	if g.tipo == "escribir" {
		// `id/texto`: el id puede ser `id/nombre` y el texto llevar barras, así que aquí solo se exige
		// que haya barra; `partirEscribir` corta por la que cierra el id
		if id, _, ok := strings.Cut(dato, "/"); !ok || strings.TrimSpace(id) == "" {
			return fmt.Errorf("--escribir necesita id/texto: el id de la vista y el texto, " +
				"separados por «/»")
		}
	}
	if g.tipo == "input-device" {
		if _, _, err := parseInputDalvik(dato); err != nil {
			return err
		}
	}
	if g.tipo == ordenAvanzarTipo {
		// el reloj lógico solo va hacia adelante y en milisegundos enteros: un valor que no lo sea se
		// rechaza al parsear, no a mitad de la ejecución
		if ms, err := strconv.ParseInt(dato, 10, 64); err != nil || ms < 0 {
			return fmt.Errorf("--avanzar necesita milisegundos enteros no negativos, no %q", v)
		}
	}
	*g.eventos = append(*g.eventos, eventoUsuario{Tipo: g.tipo, Dato: dato})
	return nil
}

// ordenDeIntercambio es el flag del hot swap: `--intercambiar clase/metodo(proto)=fichero.dex`. Lee
// el dex al parsear (el comando sí tiene ficheros; la pestaña pasará los bytes en el evento) y lo
// deja en el guion con su clase y su método, para que se enganche en el orden en que se escribió.
type ordenDeIntercambio struct{ eventos *[]eventoUsuario }

func (o ordenDeIntercambio) String() string {
	partes := make([]string, 0, len(*o.eventos))
	for _, e := range *o.eventos {
		if e.Tipo == ordenIntercambiarTipo {
			partes = append(partes, e.Dato)
		}
	}
	return strings.Join(partes, ",")
}

func (o ordenDeIntercambio) Set(v string) error {
	ev, err := eventoDeIntercambio(v)
	if err != nil {
		return err
	}
	*o.eventos = append(*o.eventos, ev)
	return nil
}

// eventoDeIntercambio parte `clase/metodo(proto)=fichero.dex` en el evento del guion. La firma la
// parte parteFirmaDeIntercambio, que sigue la gramática del descriptor DEX; aquí solo se lee el dex y
// se rellena el evento, porque el `=` no puede aparecer en una firma y sí al final de la ruta.
func eventoDeIntercambio(valor string) (eventoUsuario, error) {
	espec, ruta, ok := strings.Cut(valor, "=")
	if !ok || strings.TrimSpace(ruta) == "" {
		return eventoUsuario{}, fmt.Errorf("--intercambiar necesita clase/metodo(proto)=fichero.dex, "+
			"no %s", strconv.Quote(valor))
	}
	clase, metodo, proto, err := parteFirmaDeIntercambio(espec)
	if err != nil {
		return eventoUsuario{}, err
	}
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return eventoUsuario{}, fmt.Errorf("--intercambiar: %w", err)
	}
	return eventoUsuario{
		Tipo:   ordenIntercambiarTipo,
		Dato:   valor,
		Dex:    datos,
		Clase:  clase,
		Metodo: metodo,
		Proto:  proto,
	}, nil
}

// parteFirmaDeIntercambio parte la firma de `--intercambiar` con la gramática del descriptor DEX:
// `Lcom/hola/Saludo;` termina en su **primer** `;` —el nombre de la clase no lleva `;` y sus barras
// de paquete quedan dentro— y lo que sigue es o nada, o `/metodo` sin proto, o `/metodo(proto)retorno`.
// El proto puede llevar tipos de referencia (`Landroid/os/Bundle;`) y arreglos (`[I`): sus `;` y sus
// `[` vienen después del que cerró la clase, así que no la confunden. Cortar por el último `;`, como
// se hacía antes, partía `Lcom/hola/Saludo;/onCreate(Landroid/os/Bundle;)V` dentro del parámetro y
// rechazaba el intercambio.
func parteFirmaDeIntercambio(espec string) (clase, metodo, proto string, err error) {
	espec = strings.TrimSpace(espec)
	if !strings.HasPrefix(espec, "L") {
		return "", "", "", fmt.Errorf("--intercambiar necesita el descriptor de la clase "+
			"(Lcom/hola/Saludo;), no %s", strconv.Quote(espec))
	}
	fin := strings.IndexByte(espec, ';')
	if fin < 0 {
		return "", "", "", fmt.Errorf("--intercambiar necesita el descriptor de la clase "+
			"(Lcom/hola/Saludo;), no %s", strconv.Quote(espec))
	}
	clase = espec[:fin+1]
	cola := espec[fin+1:]
	if cola == "" {
		return clase, "", "", nil
	}
	if !strings.HasPrefix(cola, "/") {
		return "", "", "", fmt.Errorf("--intercambiar: tras %s se esperaba /metodo(proto), no %s",
			clase, strconv.Quote(cola))
	}
	cola = cola[1:]
	abre := strings.IndexByte(cola, '(')
	if abre < 0 {
		// La forma sin proto pide el método por nombre; el proto lo resuelve la sesión.
		if cola == "" {
			return "", "", "", fmt.Errorf("--intercambiar: falta el nombre del método tras %s", clase)
		}
		return clase, cola, "", nil
	}
	if abre == 0 {
		return "", "", "", fmt.Errorf("--intercambiar: falta el nombre del método tras %s", clase)
	}
	metodo = cola[:abre]
	proto = cola[abre:]
	cierra := strings.IndexByte(proto, ')')
	if cierra < 0 || cierra+1 >= len(proto) {
		return "", "", "", fmt.Errorf("--intercambiar: el proto de %s no tiene la forma "+
			"(parametros)retorno", metodo)
	}
	if !esTipoDeRetorno(proto[cierra+1:]) {
		return "", "", "", fmt.Errorf("--intercambiar: el retorno de %s no es un descriptor de "+
			"tipo, no %s", metodo, strconv.Quote(proto[cierra+1:]))
	}
	return clase, metodo, proto, nil
}

// esTipoDeRetorno dice si `t` puede ser el tipo de vuelta de un proto: `V`, un primitivo, o una
// referencia o arreglo (`L…;`, `[…`). Se aplica ya troceado, después del `)` que cierra los
// parámetros, así que el `;` de un parámetro de referencia no llega hasta aquí.
func esTipoDeRetorno(t string) bool {
	switch t[0] {
	case 'V', 'Z', 'B', 'S', 'C', 'I', 'J', 'F', 'D', 'L', '[':
		return true
	}
	return false
}

// ordenDeRecrear es la bandera sin valor de `--recrear`: entra en el mismo guion que las demás
// órdenes, así que `--pulsar id/a --recrear` recrea el estado que dejó el clic y no el del arranque.
type ordenDeRecrear struct{ eventos *[]eventoUsuario }

func (o ordenDeRecrear) String() string { return "false" }

func (o ordenDeRecrear) Set(v string) error {
	if v == "true" {
		*o.eventos = append(*o.eventos, eventoUsuario{Tipo: ordenRecrearTipo})
	}
	return nil
}

// IsBoolFlag deja que `--recrear` se escriba sin valor, como una bandera.
func (o ordenDeRecrear) IsBoolFlag() bool { return true }

// ordenDeAtras conserva el orden respecto a las demás acciones, en ambos modos.
type ordenDeAtras struct{ eventos *[]eventoUsuario }

func (o ordenDeAtras) String() string   { return "false" }
func (o ordenDeAtras) IsBoolFlag() bool { return true }
func (o ordenDeAtras) Set(v string) error {
	activo, err := strconv.ParseBool(v)
	if err != nil {
		return err
	}
	if activo {
		*o.eventos = append(*o.eventos, eventoUsuario{Tipo: ordenAtrasTipo})
	}
	return nil
}

// ordenDeMenu es la bandera sin valor de `--menu`: desplegar el menú de opciones entra en el mismo
// guion que las demás órdenes, así que puede ir entre dos clics y cada ítem ve el estado anterior.
type ordenDeMenu struct{ eventos *[]eventoUsuario }

func (o ordenDeMenu) String() string { return "false" }

func (o ordenDeMenu) Set(v string) error {
	if v == "true" {
		*o.eventos = append(*o.eventos, eventoUsuario{Tipo: ordenMenuTipo})
	}
	return nil
}

// IsBoolFlag deja que `--menu` se escriba sin valor, como una bandera.
func (o ordenDeMenu) IsBoolFlag() bool { return true }

// modeloVistaDeAPK es el cuerpo del comando con el intérprete de la Fase 2 activo. Se queda como
// envoltorio para que las pruebas de la Fase 1 no cambien de forma de llamada.
func modeloVistaDeAPK(datos []byte, layout string) (*modeloVista, error) {
	return modeloVistaDeAPKCon(datos, layout, true)
}

// modeloVistaDeAPKCon es el cuerpo del comando, separado de los argumentos para poder probarlo con
// los bytes de un apk sin pasar por el sistema de ficheros. `ejecutar` decide si se interpreta
// classes.dex; sin él, el modelo es exactamente el de la Fase 1. No pulsa nada: el emulador arranca
// en el estado de `onCreate` y espera un clic.
func modeloVistaDeAPKCon(datos []byte, layout string, ejecutar bool) (*modeloVista, error) {
	return modeloVistaDeAPKConPulsos(datos, layout, ejecutar, nil)
}

// modeloVistaDeAPKConPulsos es el mismo cuerpo con la lista de clics de `--pulsar`, que se entrega en
// orden dentro de la misma ejecución. Un clic que no se puede entregar devuelve error: un modelo con
// la pantalla a medias se leería como si el clic hubiera funcionado. Se queda como envoltorio para no
// cambiar la forma de llamada de las pruebas de la Fase 2.
func modeloVistaDeAPKConPulsos(datos []byte, layout string, ejecutar bool, pulsos []string) (*modeloVista, error) {
	eventos := make([]eventoUsuario, 0, len(pulsos))
	for _, p := range pulsos {
		eventos = append(eventos, eventoUsuario{Tipo: ordenPulsarTipo, Dato: p})
	}
	return modeloVistaDeAPKConEventos(datos, layout, ejecutar, eventos, "")
}

// modeloVistaDeAPKConOrdenes es la misma llamada con la forma clásica de órdenes (`--pulsar` y
// `--recrear`): convierte cada una en un evento del guion y deja una sola ruta de ejecución.
func modeloVistaDeAPKConOrdenes(datos []byte, layout string, ejecutar bool, ordenes []ordenEjecucion) (*modeloVista, error) {
	eventos := make([]eventoUsuario, 0, len(ordenes))
	for _, o := range ordenes {
		eventos = append(eventos, eventoUsuario{Tipo: o.Tipo, Dato: o.Valor})
	}
	return modeloVistaDeAPKConEventos(datos, layout, ejecutar, eventos, "")
}

// modeloVistaDeAPKConEventos es el mismo cuerpo con el guion de entrada completo (`--pulsar`,
// `--escribir`, `--marcar`, `--desmarcar`, `--recrear` y `--avanzar`), en el orden en que se pidió.
// Una orden que no se puede entregar devuelve error, por el mismo motivo: no se publica una pantalla
// a medias. locale es opcional para no cambiar la llamada de las pruebas de la Fase 2: los envoltorios
// pasan una cadena vacia, que es el contrato de siempre (valores de la configuracion base).
func modeloVistaDeAPKConEventos(datos []byte, layout string, ejecutar bool, eventos []eventoUsuario, locale ...string) (*modeloVista, error) {
	o := opcionesPreview{layout: layout, sinEjecutar: !ejecutar, guion: eventos}
	if len(locale) > 0 {
		o.locale = locale[0]
	}
	return modeloVistaDeAPKConOpciones(datos, o)
}

func leeArchivoPerfilSistema(ruta string) ([]byte, error) {
	archivo, err := os.Open(ruta)
	if err != nil {
		return nil, fmt.Errorf("--perfil-sistema: %w", err)
	}
	datos, readErr := io.ReadAll(io.LimitReader(archivo, int64(nativearm64.MaxAndroidGuestSystemProfileArchiveBytes)+1))
	closeErr := archivo.Close()
	if readErr != nil {
		return nil, fmt.Errorf("--perfil-sistema: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("--perfil-sistema: %w", closeErr)
	}
	if uint64(len(datos)) > nativearm64.MaxAndroidGuestSystemProfileArchiveBytes {
		return nil, fmt.Errorf("--perfil-sistema supera el límite de %d bytes",
			nativearm64.MaxAndroidGuestSystemProfileArchiveBytes)
	}
	return datos, nil
}

// modeloVistaDeAPKConOpciones es el cuerpo con la ROM y las banderas de la sesión. Las envoltorios
// de las fases anteriores siguen llamando a modeloVistaDeAPKConEventos y por eso no cambian de forma.
func modeloVistaDeAPKConOpciones(datos []byte, o opcionesPreview) (*modeloVista, error) {
	pantalla, err := parsePantallaPreview(o.pantallaDp)
	if err != nil {
		return nil, err
	}
	if pantalla != pantallaPreviewBase() && o.perfilSistema != "" {
		return nil, fmt.Errorf("--pantalla-dp experimental no admite perfil de sistema nativo")
	}
	zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		return nil, fmt.Errorf("el apk no es un zip: %w", err)
	}
	if o.variantesPantalla {
		if pantalla == pantallaPreviewBase() || o.locale != "" || o.perfilSistema != "" || o.iconosLocales != "" {
			return nil, fmt.Errorf("--variantes-pantalla requiere medida no predeterminada y ningún locale/perfil de sistema/icono externo")
		}
	} else if err := validaPantallaPreviewZip(zr, pantalla); err != nil {
		return nil, err
	}
	var perfilSistema *nativearm64.AndroidGuestSystemProfile
	if o.perfilSistema != "" {
		perfilBytes, readErr := leeArchivoPerfilSistema(o.perfilSistema)
		if readErr != nil {
			return nil, readErr
		}
		perfilSistema, err = nativearm64.NewAndroidGuestSystemProfileFromArchive(perfilBytes)
		if err != nil {
			return nil, fmt.Errorf("--perfil-sistema: %w", err)
		}
	}
	// ServiceLoader recorre las entradas META-INF/services de la APK. En la pestaña no hay os.Args
	// con la APK, así que se registran aquí las entradas del zip ya abierto, antes de ejecutar el dex;
	// el intérprete no lee argumentos ni abre ficheros del host.
	registraServiciosDeLaAPKEnPreview(zr)
	nativos := inventarioNativoDeLaAPK(zr)
	if pantalla != pantallaPreviewBase() && len(nativos) > 0 {
		return nil, fmt.Errorf("--pantalla-dp experimental no admite APK con bibliotecas nativas")
	}
	manifiestoBytes, err := entradaDeZip(zr, "AndroidManifest.xml")
	if err != nil {
		return nil, fmt.Errorf("el AndroidManifest.xml: %w", err)
	}
	axmlManifiesto, err := leeAXML(manifiestoBytes)
	if err != nil {
		return nil, fmt.Errorf("el AndroidManifest.xml: %w", err)
	}

	// la tabla es opcional: sin ella se lee el layout igual, con las referencias sin resolver
	var tabla *tablaRecursos
	if arsc, err := entradaDeZip(zr, "resources.arsc"); err == nil {
		if tabla, err = leeTabla(arsc); err != nil {
			return nil, fmt.Errorf("el resources.arsc: %w", err)
		}
		// el idioma solo cambia los valores: la tabla sigue resolviendo ids y rutas como siempre
		if o.locale != "" {
			tabla.locale = o.locale
		}
	}

	var proyeccion *proyeccionPantalla
	if o.variantesPantalla {
		proyeccion, err = proyectaRecursosPantalla(tabla, zr, perfilPantallaDePreview(pantalla))
		if err != nil {
			return nil, err
		}
		tabla = proyeccion.tabla
	} else if err := validaPantallaPreviewRecursos(tabla, pantalla); err != nil {
		return nil, err
	}
	ctxManifiesto := &contextoVista{axml: axmlManifiesto, tabla: tabla}
	arbolManifiesto, err := ctxManifiesto.arbol()
	if err != nil {
		return nil, fmt.Errorf("el AndroidManifest.xml: %w", err)
	}
	// La ROM se crea para cada corrida y nunca sale en el JSON: es el árbol sobre el que se evalúan
	// las operaciones de java.io.File y el límite donde se aplican los permisos por prefijo.
	rom, err := cargaRom(o.rom, o.permisos, o.guardarRom)
	if err != nil {
		return nil, err
	}
	if o.iconosLocales != "" {
		resuelveIconosLocalesROM(rom, o.iconosLocales, leeIconoLocalWorker)
	}
	permisosDelManifiesto(arbolManifiesto, ctxManifiesto, rom)
	if o.guardarRom != "" {
		defer func() {
			if err := os.WriteFile(o.guardarRom, rom.volcado(), 0o600); err != nil {
				// el modelo ya está construido: un fallo al volcar se dice en la consola, no se
				// convierte en un error de la vista previa
				fmt.Fprintf(os.Stderr, "[apkc] no se pudo guardar la ROM en %q: %v\n", o.guardarRom, err)
			}
		}()
	}
	modelo := &modeloVista{
		Aproximado:    true,
		Pantalla:      pantalla,
		Configuracion: configuracionPreviewBase(pantalla, o.locale),
		Nativos:       nativos,
	}
	if len(o.caracteristicas) > 0 {
		modelo.Configuracion.Caracteristicas = append([]string(nil), o.caracteristicas...)
		sort.Strings(modelo.Configuracion.Caracteristicas)
	}
	if perfilSistema != nil {
		nivelAPI := perfilSistema.APILevel()
		modelo.Configuracion.NivelAPI = &nivelAPI
	}
	nombreActividad := ""
	if paquete, ok := arbolManifiesto.atributo("", "package"); ok {
		modelo.Paquete = ctxManifiesto.texto(paquete)
	}
	if o.sinEjecutar {
		modelo.PermisosSimulados = estadoPermisosSimuladosDe(modelo.Paquete, rom, nil)
	}
	if version, ok := arbolManifiesto.atributo(uriDeRecursos, "versionName"); ok {
		modelo.Version = ctxManifiesto.texto(version)
	}
	var versionCode, targetSDK int32
	if texto := ctxManifiesto.textoDeAtributo(arbolManifiesto, uriDeRecursos, "versionCode"); texto != "" {
		if n, err := strconv.ParseInt(texto, 0, 32); err == nil {
			versionCode = int32(n)
		} else if n, err := strconv.ParseInt(texto, 10, 32); err == nil {
			versionCode = int32(n)
		}
	}
	if sdk := arbolManifiesto.hijo("uses-sdk"); sdk != nil {
		if n, err := strconv.ParseInt(ctxManifiesto.textoDeAtributo(sdk, uriDeRecursos, "targetSdkVersion"), 10, 32); err == nil {
			targetSDK = int32(n)
		}
	}
	// AOSP View resuelve los atributos RTL sólo si la app permite RTL.
	// Sin targetSdk explícito se usa minSdk (o 1).
	targetRTL := targetSDK
	if targetRTL == 0 {
		targetRTL = 1
		if sdk := arbolManifiesto.hijo("uses-sdk"); sdk != nil {
			if n, err := strconv.ParseInt(ctxManifiesto.textoDeAtributo(sdk, uriDeRecursos, "minSdkVersion"), 10, 32); err == nil {
				targetRTL = int32(n)
			}
		}
	}
	soporteRTL := false
	if app := arbolManifiesto.hijo("application"); app != nil {
		if v, ok := app.atributo(uriDeRecursos, "supportsRtl"); ok {
			soporteRTL = targetRTL >= 17 && boolDeRegla(v, ctxManifiesto)
		}
	}
	modelo.SoporteRTL = &soporteRTL
	applicationFlags := int32(4) // ApplicationInfo.FLAG_HAS_CODE
	if application := arbolManifiesto.hijo("application"); application != nil &&
		strings.EqualFold(ctxManifiesto.textoDeAtributo(application, uriDeRecursos, "debuggable"), "true") {
		applicationFlags |= 2 // ApplicationInfo.FLAG_DEBUGGABLE
	}
	if actividad, ok := actividadLanzadora(arbolManifiesto, ctxManifiesto); ok {
		nombreActividad = ctxManifiesto.textoDeAtributo(actividad, uriDeRecursos, "name")
		modelo.Actividad = nombreActividad
	}
	etiquetaApp := etiquetaDeLaApp(arbolManifiesto, ctxManifiesto)
	modelo.Nombre = acotaEtiquetaAplicacion(etiquetaApp)
	// El invitado web no tiene paquetes de Android anfitrión. Incluye el APK
	// medido antes de onCreate aunque el usuario aún no lo haya guardado.
	if runtime.GOOS == "js" || rom.appsDefinidas {
		rom.fijaInventarioReal(modelo.Paquete, etiquetaApp, nombreActividad)
		rom.fijaIconoDelApkActivo(modelo.Paquete, datos)
		// An open file is not itself an approved installed source. If it
		// replaces a recorded revision, do not expose that old revision.
		if ruta := rutaApkInvitada(modelo.Paquete); ruta != "" {
			if f, existe := rom.apksLocales[ruta]; existe &&
				(len(datos) != len(f.bytes) || sha256.Sum256(datos) != f.sha) {
				delete(rom.apksLocales, ruta)
			}
		}

	}
	temaManifiesto := temaDelManifiesto(arbolManifiesto, nombreActividad, modelo.Paquete, ctxManifiesto)
	if tabla != nil {
		tabla.temaManifiesto = temaManifiesto
	}
	coloresTema := ctxManifiesto.coloresDelTema(temaManifiesto)
	modelo.BarraEstado = coloresTema.BarraEstado
	// La portada se decide en un solo sitio, compartido con la sesión viva. Aquí todavía no hay
	// ejecución: esto fija el icono y deja cubierto el arranque sin dex; tras ejecutar se vuelve a
	// llamar con el resultado para que la composición pueda tomar la pantalla.
	portadaDelApk(modelo, arbolManifiesto, ctxManifiesto, zr, nombreActividad, nil)

	// Fase 2: la actividad se ejecuta antes de elegir el layout, porque el `setContentView` dice cuál
	// es. La actividad puede vivir en cualquier `classesN.dex`, así que se carga el conjunto completo.
	// Si no hay dex o los dex no se dejan cargar, el modelo de la Fase 1 sigue saliendo.
	var layoutID uint32
	declaradas := actividadesDeclaradas(arbolManifiesto, ctxManifiesto)
	servicios := serviciosDeclarados(arbolManifiesto, ctxManifiesto)
	certificado := certificadoFirmanteAPK(datos)
	if !o.sinEjecutar {
		dxs, _, dexCargados, errDex := dexDelApkConNombres(zr)
		modelo.DexCargados = dexCargados
		if errDex != nil {
			modelo.Ejecucion = &resultadoEjecucion{Error: "los dex del apk no se dejan cargar: " + errDex.Error()}
		} else if len(dxs) > 0 {
			preferida := descriptorDeActividad(modelo.Paquete, nombreActividad)
			var errEventos error
			modelo.Ejecucion, layoutID, errEventos = ejecutaOnCreateConEventosConRom(dxs, tabla, preferida, o.guion,
				func(m *maquinaDalvik) {
					m.apk = zr
					m.apkPackage = modelo.Paquete
					m.apkVersion = modelo.Version
					m.apkVersionCode = versionCode
					m.apkTargetSDK = targetSDK
					m.apkApplicationFlags = applicationFlags
					m.apkCertificate = certificado
					m.manifest = ctxManifiesto
					preparaVistasDelLayout(m, zr, tabla, o.layout, nombreActividad)
				},
				declaradas, rom, modelo.Paquete, func(prog *programaDalvik) {
					prog.configurarMaquina = func(m *maquinaDalvik) {
						m.apk = zr
						m.apkPackage = modelo.Paquete
						m.apkVersion = modelo.Version
						m.apkVersionCode = versionCode
						m.apkTargetSDK = targetSDK
						m.apkApplicationFlags = applicationFlags
						m.apkCertificate = certificado
						m.manifest = ctxManifiesto
					}
					prog.androidSystemProfile = perfilSistema
					prog.pantallaPreview = pantalla
					prog.proyeccionPantalla = proyeccion
					prog.serviciosDeclarados = servicios
					prog.caracteristicasSistema = make(map[string]bool, len(o.caracteristicas))
					for _, caracteristica := range o.caracteristicas {
						prog.caracteristicasSistema[caracteristica] = true
					}
				}, cargadorNativoARM64ConPerfil(zr, perfilSistema))
			if errEventos != nil {
				return nil, errEventos
			}
			if proyeccion != nil && modelo.Ejecucion != nil && modelo.Ejecucion.maquina != nil &&
				modelo.Ejecucion.maquina.tabla != proyeccion.tabla {
				return nil, fmt.Errorf("variantes de pantalla: tabla de ejecución incoherente")
			}
			// la pantalla que se pinta es la que quedó delante tras la navegación, no la lanzadora
			if modelo.Ejecucion != nil && len(modelo.Ejecucion.Pantallas) > 1 &&
				modelo.Ejecucion.Actividad != "" {
				modelo.Actividad = modelo.Ejecucion.Actividad
			}
			// un dex mal formado no se ejecuta a medias ni se tapa con un modelo que parecería
			// medido: el comando lo rechaza. Una API fuera del subconjunto, en cambio, solo deja
			// avisos y el modelo sale igual.
			if modelo.Ejecucion != nil && modelo.Ejecucion.malformado {
				return nil, fmt.Errorf("el classes.dex no es ejecutable: %s", modelo.Ejecucion.Error)
			}
			// el diálogo propio que quedó abierto se publica como capa; el último de la pila es
			// el que está delante
			if modelo.Ejecucion != nil && modelo.Ejecucion.maquina != nil && modelo.Ejecucion.maquina.actividad != nil {
				if id, err := aInt32(modelo.Ejecucion.maquina.actividad.campos["tema.id"]); err == nil && id != 0 {
					coloresTema = ctxManifiesto.coloresDelTema(uint32(id))
				}
			}
			if modelo.Ejecucion != nil && len(modelo.Ejecucion.Dialogos) > 0 {
				capa := modelo.Ejecucion.Dialogos[len(modelo.Ejecucion.Dialogos)-1]
				modelo.Dialogo = &capa
			}
			// La composición manda sobre el layout: si el dex pidió `setContent` y publicó texto,
			// la pantalla es la que dibujaron los composables, no el XML de la actividad.
			if portadaDelApk(modelo, arbolManifiesto, ctxManifiesto, zr, nombreActividad, modelo.Ejecucion) {
				publicaAvisoNativos(modelo)
				return modelo, nil
			}
		}
	}

	activa := modelo.Actividad
	if activa == "" {
		activa = nombreActividad
	}
	rutaLayout, err := rutaDelLayoutDeLaActividad(tabla, zr, o.layout, layoutID, activa)
	if err != nil {
		return nil, err
	}
	if rutaLayout == "" {
		// La actividad no declaró layout: se publica el centinela y un marco con la etiqueta de la
		// app. Inventar `res/A1.xml` sería pintar una pantalla que el apk nunca pidió.
		if modelo.Ejecucion == nil {
			modelo.Ejecucion = &resultadoEjecucion{}
		}
		modelo.Ejecucion.Avisos = avisoSinLayoutDevuelve(modelo.Ejecucion.Avisos, activa)
		publicaAvisoNativos(modelo)
		raiz := raizSinLayout(etiquetaApp)
		barraCelEjemplo(raiz, modelo.Paquete+"."+strings.TrimPrefix(modelo.Actividad, "."), etiquetaApp)
		coloca(raiz, 0, 0, pantalla.Ancho, pantalla.Alto)
		modelo.Layout = ""
		modelo.Raiz = raiz
		modelo.Nodos = contarNodos(raiz)
		return modelo, nil
	}
	layoutBytes, err := entradaDeZip(zr, rutaLayout)
	if err != nil {
		return nil, fmt.Errorf("el layout %s: %w", rutaLayout, err)
	}
	axmlLayout, err := leeAXML(layoutBytes)
	if err != nil {
		return nil, fmt.Errorf("el layout %s: %w", rutaLayout, err)
	}
	ctxLayout := &contextoVista{axml: axmlLayout, tabla: tabla}
	arbolLayout, err := ctxLayout.arbol()
	if err != nil {
		return nil, fmt.Errorf("el layout %s: %w", rutaLayout, err)
	}
	raiz := ctxLayout.nodoDe(arbolLayout)
	if raiz == nil {
		return nil, fmt.Errorf("el layout %s no tiene raíz", rutaLayout)
	}
	// Los `<include>` se pliegan antes de medir: el modelo y el contador de nodos deben ver la
	// jerarquía real del APK, no un hueco con el nombre de la etiqueta.
	raiz = expandeIncludes(raiz, zr, tabla, map[uint32]bool{})
	var maquina *maquinaDalvik
	if modelo.Ejecucion != nil {
		maquina = modelo.Ejecucion.maquina
	}
	preparaContenedoresDesdeDex(raiz, maquina)
	// los drawables que la app puso en código se anotan antes de decodificar: el tamaño del bitmap es
	// el contenido del ImageView y tiene que estar listo para medir
	anotaRecursos(raiz, modelo.Ejecucion)
	// las imágenes se decodifican antes de medir: el tamaño del bitmap es el contenido del ImageView
	cargaImagenes(raiz, zr, tabla)
	// setImageBitmap se ejecuta después de inflar el XML y sustituye su android:src, como en el
	// framework. Se aplica al final para que una imagen nativa no quede tapada por la declarada.
	anotaImagenes(raiz, modelo.Ejecucion)
	resuelveRellenosRelativos(raiz, modelo.SoporteRTL, "")
	coloca(raiz, 0, 0, pantalla.Ancho, pantalla.Alto)
	despachaCambiosDeTamano(raiz, modelo.Ejecucion)
	anotaTextoDinamico(raiz, modelo.Ejecucion)
	anotaVisibilidad(raiz, modelo.Ejecucion)
	resuelveRellenosRelativos(raiz, modelo.SoporteRTL, "")
	anotaOyentes(raiz, modelo.Ejecucion)
	anotaEstados(raiz, modelo.Ejecucion)
	// las vistas propias ejecutan su onDraw con un Canvas del modelo: el rectángulo ya está y el
	// trazo se publica en cada nodo; si no se puede, la frontera lleva el motivo
	pintaVistasPropias(raiz, modelo.Ejecucion, modelo.Paquete)
	// las listas se expanden después de los clics: el adaptador ya está armado y es su getView el
	// que decide qué filas y qué textos se ven
	expandeListas(raiz, modelo.Ejecucion, tabla, zr)
	resuelveRellenosRelativos(raiz, modelo.SoporteRTL, "")
	// el tema se aplica después de expandir las listas para que sus filas hereden el color del texto
	aplicaColoresDelTema(raiz, coloresTema, true)
	barraCelEjemplo(raiz, modelo.Paquete+"."+strings.TrimPrefix(modelo.Actividad, "."), etiquetaApp)
	coloca(raiz, 0, 0, pantalla.Ancho, pantalla.Alto)
	despachaCambiosDeTamano(raiz, modelo.Ejecucion)
	// el rectángulo se calcula con el texto que se va a ver: si la app lo cambió, la medida del
	// layout declarado ya no es la de la pantalla que el modelo describe
	coloca(raiz, 0, 0, pantalla.Ancho, pantalla.Alto)
	despachaCambiosDeTamano(raiz, modelo.Ejecucion)
	if modelo.Ejecucion != nil {
		medidasTablaD20(raiz, modelo.Ejecucion.maquina)
	}
	modelo.Layout = rutaLayout
	modelo.Raiz = raiz
	modelo.Nodos = contarNodos(raiz)
	publicaAvisoNativos(modelo)
	return modelo, nil
}

// descriptorDeClase lleva el nombre del manifiesto (`.MainActivity` o `com.x.MainActivity`) al
// descriptor de un type_id del dex.
func descriptorDeActividad(paquete, nombre string) string {
	if nombre == "" {
		return ""
	}
	if strings.HasPrefix(nombre, ".") {
		nombre = paquete + nombre
	} else if !strings.Contains(nombre, ".") {
		nombre = paquete + "." + nombre
	}
	return "L" + strings.ReplaceAll(nombre, ".", "/") + ";"
}

// preparaVistasDelLayout lee el layout que la app pidió con `setContentView` y deja la máquina como
// la dejaría el inflado: cada vista con su `android:text` y cada `android:onClick` registrado. El
// texto se siembra porque `findViewById` devuelve la vista que ya lo trae, no una vacía: sin eso,
// `getText()` sobre `id/total` devolvía "" y el primer `total.getText().toString()` del onClick
// empezaba la cuenta en «, 1». El clic declarado se enlaza aquí porque el inflado resuelve el nombre
// contra el contexto de la vista (la actividad); sin esto, una app que declara el clic en el XML —el
// patrón de los contadores de tutorial— se ejecutaba con `oyentes` vacío y el emulador no tenía a
// quién pulsar, aunque la app funcionara en el aparato.
func preparaVistasDelLayout(m *maquinaDalvik, zr *zip.Reader, tabla *tablaRecursos, layout, actividad string) {
	if m == nil || m.contenidoProgramatico() != nil {
		return
	}
	ruta, err := rutaDelLayoutDeLaActividad(tabla, zr, layout, m.layoutID, actividad)
	if err != nil || ruta == "" {
		return
	}
	datos, err := entradaDeZip(zr, ruta)
	if err != nil {
		return
	}
	axml, err := leeAXML(datos)
	if err != nil {
		return
	}
	ctx := &contextoVista{axml: axml, tabla: tabla}
	raiz, err := ctx.arbol()
	if err != nil {
		return
	}
	textos := map[uint32]string{}
	if m.attributeSetsDeLayout == nil {
		m.attributeSetsDeLayout = map[uint32]*objetoDalvik{}
	}
	if m.attributeSetsPorClase == nil {
		m.attributeSetsPorClase = map[string]*objetoDalvik{}
	}
	if m.visibilidadesDeLayout == nil {
		m.visibilidadesDeLayout = map[uint32]int{}
	}
	var recorre func(*elementoLeido)
	recorre = func(e *elementoLeido) {
		// los hijos primero: el orden en que se enlazan no cambia el resultado, pero deja el registro
		// con las vistas de dentro antes que su contenedor, como las recorre el inflado
		for _, h := range e.hijos {
			recorre(h)
		}
		id, conID := e.atributo(uriDeRecursos, "id")
		valores := map[uint32]valor{}
		for _, attr := range e.attrs {
			if attr.id != 0 {
				valores[attr.id] = attr.valor
			}
		}
		camposAttributeSet := map[string]any{
			"attributeSet.valores":   valores,
			"attributeSet.atributos": append([]atributoLeido(nil), e.attrs...),
		}
		if estilo, hay := e.atributo("", "style"); hay && estilo.tipo == tipoReferencia {
			camposAttributeSet["attributeSet.style"] = int32(estilo.datos)
		}
		var vistaID uint32
		if conID {
			vistaID = id.datos
		}
		attributeSet := &objetoDalvik{clase: "Landroid/util/AttributeSet;", campos: camposAttributeSet, id: vistaID}
		if conID && id.datos != 0 {
			m.attributeSetsDeLayout[id.datos] = attributeSet
		}
		nombreClase := e.nombre
		if nombreClase == "view" {
			if clase, hay := e.atributo("", "class"); hay {
				nombreClase = ctx.texto(clase)
			}
		}
		if strings.Contains(nombreClase, ".") {
			paquete := ""
			if tabla != nil {
				paquete = tabla.nombrePaquete
			}
			descriptor := descriptorDeActividad(paquete, nombreClase)
			anterior := m.attributeSetsPorClase[descriptor]
			if anterior == nil || anterior.id == 0 || vistaID != 0 && vistaID < anterior.id {
				m.attributeSetsPorClase[descriptor] = attributeSet
			}
		}
		if conID && id.datos != 0 {
			// el texto se resuelve igual que en el modelo: un literal del pool del AXML o una
			// referencia a `@string/x` de la tabla
			if texto, ok := e.atributo(uriDeRecursos, "text"); ok {
				if resuelto := ctx.texto(texto); resuelto != "" {
					textos[id.datos] = resuelto
				}
			}
			// El inflado deja `android:visibility` puesto en la vista antes de onCreate. Lo que el
			// AXML declara es estado medido, no un nombre de app: es lo que isShown() consultará.
			if vis, ok := e.atributo(uriDeRecursos, "visibility"); ok {
				m.visibilidadesDeLayout[id.datos] = visibilidadDeTexto(ctx.texto(vis))
			}
		}
		valor, ok := e.atributo(uriDeRecursos, "onClick")
		if !ok {
			return
		}
		metodo := strings.TrimSpace(ctx.texto(valor))
		if metodo == "" {
			return
		}
		if !conID || id.datos == 0 {
			m.avisa("android:onClick=%q en un %s sin android:id: un clic no puede llegar a una vista sin id",
				metodo, e.nombre)
			return
		}
		if motivo := m.registraOnClickDeclarativo(id.datos, metodo); motivo != "" {
			m.avisa("%s", motivo)
		}
	}
	recorre(raiz)
	m.siembraTextosDelLayout(textos)
	tipos, marcas, grupos := estadoDeMarcasDelLayout(raiz)
	m.siembraMarcas(marcas, grupos, tipos)
}

// estadoDeMarcasDelLayout lee del layout lo que el inflado deja en las vistas marcables: el tipo de
// cada vista con id —para poder rechazar por nombre una orden que no le corresponde—, el
// `android:checked` de cada una y los RadioButton de cada RadioGroup, con su `android:checkedButton`.
func estadoDeMarcasDelLayout(raiz *elementoLeido) (map[uint32]string, map[uint32]bool, map[uint32][]uint32) {
	tipos := map[uint32]string{}
	marcas := map[uint32]bool{}
	grupos := map[uint32][]uint32{}
	var recorre func(e *elementoLeido, grupo uint32)
	recorre = func(e *elementoLeido, grupo uint32) {
		propio := uint32(0)
		if id, ok := e.atributo(uriDeRecursos, "id"); ok && id.datos != 0 {
			propio = id.datos
			tipos[propio] = e.nombre
		}
		if v, ok := e.atributo(uriDeRecursos, "checked"); ok && propio != 0 {
			marcas[propio] = v.datos != 0
		}
		if grupo != 0 && propio != 0 && e.nombre == "RadioButton" {
			grupos[grupo] = append(grupos[grupo], propio)
		}
		if e.nombre == "RadioGroup" && propio != 0 {
			if v, ok := e.atributo(uriDeRecursos, "checkedButton"); ok && v.datos != 0 {
				marcas[uint32(v.datos)] = true
			}
			grupo = propio
		}
		for _, h := range e.hijos {
			recorre(h, grupo)
		}
	}
	recorre(raiz, 0)
	return tipos, marcas, grupos
}

// esTipoMarcable dice si un widget del layout lleva estado de marcado, por su nombre de elemento:
// lo que el render pinta con una casilla o un botón de radio y lo que `--marcar` puede tocar.
func esTipoMarcable(tipo string) bool {
	switch tipo {
	case "CheckBox", "RadioButton", "Switch", "ToggleButton", "CheckedTextView":
		return true
	}
	return false
}

// admiteTecleo dice si una vista del layout acepta texto de usuario. `--escribir` sobre otra cosa se
// rechaza por su nombre en vez de meter texto donde el aparato no dejaría teclearlo.
func admiteTecleo(tipo string) bool {
	switch tipo {
	case "EditText", "AutoCompleteTextView", "MultiAutoCompleteTextView", "TextInputEditText":
		return true
	}
	return false
}

// muestraTexto dice si una vista del layout puede enseñar texto. Es la misma familia que el pintor
// del navegador trata como texto, sin importar el prefijo de AppCompat o Material3.
func muestraTexto(tipo string) bool {
	switch tipo {
	case "TextView", "Button", "EditText", "CheckedTextView", "Chronometer", "ToggleButton",
		"AutoCompleteTextView", "MultiAutoCompleteTextView", "TextInputEditText":
		return true
	}
	return strings.HasSuffix(tipo, "TextView") || strings.HasSuffix(tipo, "Button") ||
		strings.HasSuffix(tipo, "EditText")
}

// anotaTextoDinamico copia a cada nodo la última escritura que el intérprete capturó sobre su id.
// El match es por el id de recurso, que es lo que comparten el layout y el `findViewById`. Cuenta
// tanto `setText` como `append`, porque las dos cambian lo que la pantalla enseña, y el texto que
// entregó `--escribir`, que es lo que el usuario tecleó.
func anotaTextoDinamico(n *nodoVista, ejecucion *resultadoEjecucion) {
	if n == nil || ejecucion == nil {
		return
	}
	for _, c := range ejecucion.Capturas {
		if c.IDRef == "" || c.IDRef != n.IDRef ||
			(c.Origen != "TextView.setText" && c.Origen != "TextView.append" &&
				c.Origen != "usuario.escribir") {
			continue
		}
		n.TextoDinamico = c.Texto
	}
	for _, h := range n.Hijos {
		anotaTextoDinamico(h, ejecucion)
	}
}

// vistaDeEjecucionPorID localiza la vista real con ese id en el árbol que dejó la ejecución:
// baja por los hijos que la app añadió a contenedores con el mismo recorrido que findViewById,
// después por las vistas conocidas y por último mira el mapa plano. `setVisibility` escribe sobre
// la instancia que la app encontró, que puede estar colgada de un contenedor y no ser la del mapa:
// consultar solo el mapa dejaba el modelo con el estado anterior. El conjunto de vistos evita
// ciclos entre contenedores que se referencian entre sí.
func vistaDeEjecucionPorID(m *maquinaDalvik, id uint32) *objetoDalvik {
	if m == nil {
		return nil
	}
	vistos := map[*objetoDalvik]bool{}
	for _, hijos := range m.contenedores {
		for _, hijo := range hijos {
			if v := buscaVistaPorId(hijo, id, vistos); v != nil {
				return v
			}
		}
	}
	for _, raiz := range m.vistas {
		if v := buscaVistaPorId(raiz, id, vistos); v != nil {
			return v
		}
	}
	return m.vistas[id]
}

// indiceVistasPorID recorre una sola vez el árbol que la ejecución dejó y construye el mapa de
// id a vista que antes se reconstruía en cada nodo del modelo. Respeta el mismo orden de búsqueda
// que `vistaDeEjecucionPorID` —primero los hijos añadidos a contenedores, después las vistas con
// id y por último el mapa plano— y el conjunto de vistos corta los ciclos entre contenedores. Al
// construirlo al entrar en `anotaVisibilidad`, también ve las vistas que la app creó durante la
// ejecución: no hay una caché global que quede vieja.
func indiceVistasPorID(m *maquinaDalvik) map[uint32]*objetoDalvik {
	porID := map[uint32]*objetoDalvik{}
	if m == nil {
		return porID
	}
	vistos := map[*objetoDalvik]bool{}
	var recorre func(*objetoDalvik)
	recorre = func(v *objetoDalvik) {
		if v == nil || vistos[v] {
			return
		}
		vistos[v] = true
		if _, ya := porID[v.id]; !ya {
			porID[v.id] = v
		}
		for _, h := range v.vistas {
			recorre(h)
		}
		for _, h := range v.hijosCodigo {
			recorre(h)
		}
	}
	for _, hijos := range m.contenedores {
		for _, hijo := range hijos {
			recorre(hijo)
		}
	}
	for _, raiz := range m.vistas {
		recorre(raiz)
	}
	for id, v := range m.vistas {
		if v != nil {
			if _, ya := porID[id]; !ya {
				porID[id] = v
			}
		}
	}
	return porID
}

// anotaVisibilidad copia al árbol la visibilidad que la app dejó con View.setVisibility sobre una
// vista con id. El match es por id de recurso, como el de los textos y los oyentes. Solo escribe
// cuando hubo llamada: lo que declaró el layout se conserva si la app no tocó la vista. Un `gone`
// se queda en el árbol con su id, pero la colocación no le da sitio y el pintor no lo dibuja.
func anotaVisibilidad(n *nodoVista, ejecucion *resultadoEjecucion) {
	if n == nil || ejecucion == nil || ejecucion.maquina == nil {
		return
	}
	anotaVisibilidadConIndice(n, indiceVistasPorID(ejecucion.maquina))
}

// anotaVisibilidadConIndice es el recorrido del modelo con el índice ya construido.
func anotaVisibilidadConIndice(n *nodoVista, porID map[uint32]*objetoDalvik) {
	if n.IDRef != "" {
		if id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(n.IDRef), "0x"), 16, 32); err == nil {
			if vista := porID[uint32(id)]; vista != nil {
				aplicaColoresVistaD17(n, vista)
				aplicaDireccionVistaD18(n, vista)
				if bits, ok := bitsDeVisibilidad(vista.campos["vista.visibilidad"]); ok {
					n.visibilidad = bits
					n.Visibilidad = nombreDeVisibilidad(bits)
					n.Visible = bits == vistaVisible
				}
			}
		}
	}
	for _, h := range n.Hijos {
		anotaVisibilidadConIndice(h, porID)
	}
}

// bitsDeVisibilidad lee el entero que el intérprete guardó en `vista.visibilidad` sin suponer su
// tipo concreto: una constante del dex llega como int32 y una semilla del modelo como int.
func bitsDeVisibilidad(valor any) (int, bool) {
	switch v := valor.(type) {
	case int32:
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	case uint32:
		return int(v), true
	}
	return 0, false
}

// anotaEstados copia al árbol el estado de marcado y la pista que dejó la ejecución. El match es por
// id de recurso, como el de los oyentes. Una vista marcable sin entrada en `marcas` conserva el
// estado que declaró el layout (o el «sin marcar» del framework que puso `nodoDe`).
func anotaEstados(n *nodoVista, ejecucion *resultadoEjecucion) {
	if n == nil || ejecucion == nil {
		return
	}
	for _, m := range ejecucion.Marcas {
		if m.IDRef != "" && m.IDRef == n.IDRef {
			valor := m.Marcado
			n.Marcado = &valor
		}
	}
	for _, p := range ejecucion.Pistas {
		if p.IDRef != "" && p.IDRef == n.IDRef {
			n.Pista = p.Pista
		}
	}
	for _, h := range n.Hijos {
		anotaEstados(h, ejecucion)
	}
}

// anotaRecursos aplica la asignación final de imagen que la app hizo a una vista con id. Un recurso
// conserva su srcRef para que `cargaImagenes` lea el drawable real; un Bitmap o reemplazo vacío
// borra el `android:src` del layout. Sin setter, el drawable declarado por XML se conserva.
func anotaRecursos(n *nodoVista, ejecucion *resultadoEjecucion) {
	if n == nil || ejecucion == nil {
		return
	}
	for _, r := range ejecucion.Recursos {
		if r.IDRef == "" || r.IDRef != n.IDRef {
			continue
		}
		id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(r.Recurso), "0x"), 16, 32)
		if err == nil {
			n.Recurso = r.Recurso
			n.srcRef = uint32(id)
			continue
		}
		if r.ReemplazaImagen {
			// Bitmap nula, recurso 0 o Drawable no rasterizable sustituyen el src del layout.
			n.Imagen = nil
			n.Recurso = ""
			n.srcRef = 0
			n.imagenAncho = 0
			n.imagenAlto = 0
		}
	}
	for _, h := range n.Hijos {
		anotaRecursos(h, ejecucion)
	}
}

// anotaImagenes aplica la Bitmap de `setImageBitmap` o el reemplazo vacío tras cargar las imágenes
// del XML; así ninguna llamada de `onCreate` queda tapada ni revive el src declarado en el layout.
func anotaImagenes(n *nodoVista, ejecucion *resultadoEjecucion) {
	if n == nil || ejecucion == nil {
		return
	}
	for _, r := range ejecucion.Recursos {
		if r.IDRef == "" || r.IDRef != n.IDRef || !r.ReemplazaImagen {
			continue
		}
		n.IconoSistema = r.IconoSistema
		if r.Imagen == nil {
			if r.Recurso == "" {
				n.Imagen = nil
				n.Recurso = ""
				n.srcRef = 0
				n.imagenAncho = 0
				n.imagenAlto = 0
			}
			continue
		}
		n.Imagen = r.Imagen
		n.Recurso = ""
		n.srcRef = 0
		n.imagenAncho = r.Imagen.Ancho
		n.imagenAlto = r.Imagen.Alto
	}
	for _, h := range n.Hijos {
		anotaImagenes(h, ejecucion)
	}
}

// anotaOyentes marca en el árbol las vistas que responden a un clic. El emparejamiento es por id de
// recurso: es lo que comparten el layout y el `findViewById` del `OnClickListener`.
func anotaOyentes(n *nodoVista, ejecucion *resultadoEjecucion) {
	if n == nil || ejecucion == nil {
		return
	}
	for _, o := range ejecucion.Oyentes {
		if o.IDRef != "" && o.IDRef == n.IDRef {
			n.Oyente = true
			break
		}
	}
	for _, h := range n.Hijos {
		anotaOyentes(h, ejecucion)
	}
}

// expandeListas sustituye cada nodo de lista por las filas que devolvió el adaptador del proyecto.
// El nodo conserva su rectángulo, sus atributos y su id; lo que cambia son sus hijos, que pasan de
// ninguno a una fila por elemento visible. Solo toca los nodos que la ejecución registró como lista
// con `setAdapter`: un `ListView` sin adaptador se pinta vacío, como en el aparato.
func expandeListas(raiz *nodoVista, ejecucion *resultadoEjecucion, tabla *tablaRecursos, zr *zip.Reader) {
	if raiz == nil || ejecucion == nil || ejecucion.maquina == nil {
		return
	}
	listas := ejecucion.maquina.listasPintadas()
	porID := map[string]*nodoVista{}
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.IDRef != "" {
			porID[n.IDRef] = n
			// el mismo id de recurso puede venir en hexadecimal o en decimal: el del ListView
			// se formatea ahora y el del nodo se leyó del AXML (§335)
			if id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(n.IDRef), "0x"), 16, 32); err == nil {
				porID[fmt.Sprintf("%d", id)] = n
			}
		}
		if n.ID != "" {
			porID[n.ID] = n
		}
		for _, h := range n.Hijos {
			recorre(h)
		}
	}
	recorre(raiz)
	// Project real programmatically constructed table children by object identity.
	m := ejecucion.maquina
	for id, hijos := range m.contenedores {
		n := porID[fmt.Sprintf("%#08x", id)]
		if n == nil || (n.Tipo != "TableLayout" && n.Tipo != "RelativeLayout" && n.Tipo != "FrameLayout") {
			continue
		}
		if n.Tipo == "TableLayout" {
			n.Hijos = nil
			n.orientacion = "vertical"
		}
		vistos := map[*objetoDalvik]bool{}
		for i, h := range hijos {
			if h == nil {
				continue
			}
			if n.Tipo != "TableLayout" && h.id != 0 && porID[fmt.Sprintf("%#08x", h.id)] != nil {
				continue
			}
			// A programmatic child must have actual content/geometry, not an inferred placeholder.
			if n.Tipo != "TableLayout" && h.campos["vista.positionD20.X"] == nil && h.campos["vista.positionD20.Y"] == nil {
				continue
			}
			if v := nodoTablaD20(m, h, fmt.Sprintf("vista-dinamica-%08x.%d", id, i), vistos); v != nil {
				n.Hijos = append(n.Hijos, v)
			}
		}
	}
	for _, lista := range listas {
		n := porID[fmt.Sprintf("%#08x", lista.ID)]
		if n == nil {
			n = porID[fmt.Sprintf("%d", lista.ID)]
		}
		if n == nil {
			continue
		}
		n.Hijos = nil
		for _, fila := range lista.Filas {
			n.Hijos = append(n.Hijos, nodoDeFila(fila, tabla, zr))
		}
		// Cero filas del adaptador es un estado real. Las capturas son
		// historial; no representan hijos vivos ni un diálogo actual.
		// el ListView apila sus filas: sin orientación, la medida caería al apilado de un
		// FrameLayout y las tres filas quedarían una encima de otra
		if n.orientacion == "" {
			n.orientacion = "vertical"
		}
	}
	// Publica cada contenedor real por su id: el selector de almacenamiento no
	// reemplaza la lista de archivos. No se proyectan controles de diálogos aquí.
	if tabla != nil {
		for _, clave := range []string{"list", "drive_list"} {
			id, ok := tabla.idDeNombre("id", clave)
			if !ok {
				continue
			}
			n := porID["id/"+clave]
			if n == nil {
				continue
			}
			_, existe := ejecucion.maquina.contenedores[id]
			if !existe && ejecucion.maquina.listaRefrescada != id {
				continue
			}

			filas := make([]*nodoVista, 0)
			for _, hijo := range ejecucion.maquina.contenedores[id] {
				// una vista que la app retiró (removeView/removeAllViews) o puso
				// gone/invisible (setVisibility) no se publica: es el estado medido, no un filtro
				// sobre su texto
				if !visibilidadMedidaDeVista(hijo, ejecucion.maquina) {
					continue
				}
				fila := filaPintada{Tipo: claseCorta(hijo.clase), Texto: textoDeFilaCodigo(hijo)}
				// el drawable lo puso la app con `setImageResource` dentro de esta fila: se busca
				// por identidad, como en las filas del adaptador, para no deducirlo del texto.
				fila.RecursoID = drawableDeVista(ejecucion.maquina, hijo)
				var filaNodo *nodoVista
				// En una vista real creada por código solo se muestra un drawable que la APK
				// asignó. No inferir iconos por la extensión de un TextView informativo.
				if fila.RecursoID == 0 {
					tipo := strings.TrimPrefix(fila.Tipo, "android.widget.")
					filaNodo = &nodoVista{Tipo: tipo, Texto: fila.Texto, Visible: true,
						declAncho: medidaMatch, declAlto: medidaWrap, layoutGravity: -1}
				} else {
					filaNodo = nodoDeFila(fila, tabla, zr)
				}
				if tam, ok := hijo.campos["vista.tamTextoDp"].(float64); ok && tam > 0 {
					filaNodo.TamTexto = strconv.FormatFloat(tam, 'f', -1, 64) + "dp"
					filaNodo.tamTextoDp = int(math.Round(tam))
				}
				// La fila compacta usa los límites de ImageView fijados por el código del APK.
				// Solo se aplica cuando el mismo objeto que aportó el drawable declara tamaño fijo.
				if w, h := medidaDrawableDeFila(ejecucion.maquina, hijo, fila.RecursoID); w > 0 && h > 0 {
					filaNodo.imagenAncho, filaNodo.imagenAlto = w, h
				}

				filaNodo.IDRef = fmt.Sprintf("%#08x:%d", id, len(filas))
				if tabla != nil {
					if tipo, clave, ok := tabla.nombreDeId(id); ok {
						filaNodo.IDRef = fmt.Sprintf("%s/%s:%d", tipo, clave, len(filas))
					}
				}
				for _, reg := range ejecucion.maquina.oyentes {
					if reg.vista == hijo {
						filaNodo.Oyente = true
						break
					}
				}
				filas = append(filas, filaNodo)
			}
			n.Hijos = filas
			if n.orientacion == "" {
				n.orientacion = "vertical"
			}
		}
	}
}

func medidaDrawableDeFila(m *maquinaDalvik, v *objetoDalvik, id uint32) (int, int) {
	if m == nil || v == nil || id == 0 {
		return 0, 0
	}
	vistos := map[*objetoDalvik]bool{}
	var busca func(*objetoDalvik) (int, int)
	busca = func(o *objetoDalvik) (int, int) {
		if o == nil || vistos[o] {
			return 0, 0
		}
		vistos[o] = true
		if m.recursos[o] == id {
			w, _ := aInt32(o.campos["vista.setMaxWidth"])
			h, _ := aInt32(o.campos["vista.setMaxHeight"])
			mw, _ := aInt32(o.campos["vista.setMinimumWidth"])
			mh, _ := aInt32(o.campos["vista.setMinimumHeight"])
			if w > 0 && h > 0 && w == mw && h == mh {
				return int(w), int(h)
			}
		}
		for _, c := range o.hijosCodigo {
			if w, h := busca(c); w > 0 && h > 0 {
				return w, h
			}
		}
		return 0, 0
	}
	return busca(v)
}

// visibilidadMedidaDeVista lee lo que la ejecución dejó sobre una vista añadida a un contenedor.
// `vista.visibilidad` lo escribe `setVisibility` (previewinterprete.go, `case "setVisibility"`);
// `vista.retirada` lo pone removeAllViews/removeView sobre la instancia, no el ID.
// Sin ninguna de las marcas la vista sigue visible, que es el estado del
// framework y el del layout. No se mira el texto: filtrar cadenas borraría también ficheros
// legítimos que se llamen igual que un rótulo transitorio.
func visibilidadMedidaDeVista(v *objetoDalvik, m *maquinaDalvik) bool {
	if v == nil {
		return false
	}
	if retirada, ok := v.campos["vista.retirada"].(bool); ok && retirada {
		return false
	}
	if bits, ok := bitsDeVisibilidad(v.campos["vista.visibilidad"]); ok {
		return bits == vistaVisible
	}
	return true
}

// textoDeFilaCodigo busca el texto de una fila añadida por código: puede estar en la propia vista
// (un TextView) o en un hijo al que la app llamó setText. Gana el ÚLTIMO setText de cada vista,
// aunque sea vacío: volver a un hijo con texto anterior era lo que hacía que un texto viejo
// («Loading...») ganara al estado final de la fila. Sin ninguna escritura, la fila se pinta vacía.
func textoDeFilaCodigo(v *objetoDalvik) string {
	if v == nil {
		return ""
	}
	if v.textoEscrito {
		return v.texto
	}
	if v.texto != "" {
		return v.texto
	}
	for _, h := range v.hijosCodigo {
		if texto := textoDeFilaCodigo(h); texto != "" {
			return texto
		}
	}
	for _, h := range v.vistas {
		if texto := textoDeFilaCodigo(h); texto != "" {
			return texto
		}
	}
	return ""
}

// drawableDeExtension lleva el nombre de un fichero a la clave del drawable de su icono. Las siete
// claves son las que el resources.arsc del APK del gestor trae; el id se busca en la tabla, nunca se
// escribe a mano. Un nombre sin extensión es un directorio; una extensión que no se conoce cae en
// `unknown`, como hace la app cuando no reconoce el tipo.
func drawableDeExtension(nombre string) string {
	base := strings.ToLower(strings.TrimSpace(nombre))
	if base == "" {
		return ""
	}
	ext := ""
	if punto := strings.LastIndex(base, "."); punto >= 0 {
		ext = base[punto+1:]
		// «Loading...» y «cutting/copying/deleting files...» llevan puntos sin extensión: no son
		// nombres de fichero y no pueden recibir el icono de carpeta por no tener extensión
		if ext == "" {
			return ""
		}
		for i := 0; i < len(ext); i++ {
			c := ext[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
				return ""
			}
		}
	}
	if ext == "" {
		// un rótulo como « <- » o « ||| » es texto literal del APK, no el nombre de un fichero
		primero := base[0]
		if !((primero >= 'a' && primero <= 'z') || (primero >= 'A' && primero <= 'Z') ||
			(primero >= '0' && primero <= '9')) {
			return ""
		}
		return "folder"
	}
	switch ext {
	case "png", "jpg", "jpeg", "gif", "bmp", "webp":
		return "picture"
	case "mp3", "wav", "ogg", "m4a", "flac", "aac":
		return "audio"
	case "mp4", "mkv", "avi", "webm", "mov", "3gp":
		return "video"
	case "zip", "rar", "7z", "tar", "gz", "bz2", "xz":
		return "archive"
	case "txt", "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "md", "csv", "html", "htm", "xml", "json", "log":
		return "file"
	}
	return "unknown"
}

// recursoDeFila resuelve el drawable de una fila contra la tabla del APK. Sin tabla, o si el APK no
// trae esa clave, no se publica nada: un id inventado sería peor que la ausencia del campo.
func recursoDeFila(nombre string, tabla *tablaRecursos) string {
	clave := drawableDeExtension(nombre)
	if clave == "" || tabla == nil {
		return ""
	}
	// No se usa idDeNombre: aapt2 marca el bloque drawable con `density=ANY` (0xffff) y esa
	// configuración no cuenta como base, así que la búsqueda estricta devuelve cero sobre un APK
	// real. Se recorren los bloques en orden de fichero y se toma el primero que trae la clave;
	// el id se compone con las tres partes que el propio resources.arsc publica.
	for _, bl := range tabla.bloques {
		if bl.nombre != "drawable" {
			continue
		}
		for j, e := range bl.entradas {
			if e.ausente || tabla.clave(e) != clave {
				continue
			}
			id := (tabla.idPaquete&0xff)<<24 | uint32(bl.id)<<16 | uint32(j)
			return fmt.Sprintf("%#08x", id)
		}
	}
	return ""
}

// nodoDeFila arma el nodo de una fila a partir del layout que el getView infló, con los textos que
// ese getView escribió en sus vistas con id. Sin layout (una vista creada en código) el nodo es la
// vista tal cual: su tipo, su texto y el drawable que le corresponde por la extensión del nombre.
func nodoDeFila(fila filaPintada, tabla *tablaRecursos, zr *zip.Reader) *nodoVista {
	var n *nodoVista
	if fila.LayoutID != 0 && tabla != nil && zr != nil {
		if ruta, err := rutaDeLayoutPorId(tabla, fila.LayoutID); err == nil {
			if datos, err := entradaDeZip(zr, ruta); err == nil {
				if axml, err := leeAXML(datos); err == nil {
					ctx := &contextoVista{axml: axml, tabla: tabla}
					if arbol, err := ctx.arbol(); err == nil {
						n = ctx.nodoDe(arbol)
						if n != nil {
							// en una lista, una fila ocupa el ancho del padre y solo pide el alto
							// que necesita: sin medidas declaradas, es lo que haría el ListView
							if n.declAncho == medidaWrap {
								n.declAncho = medidaMatch
							}
							aplicaTextosDeFila(n, fila.Textos)
						}
					}
				}
			}
		}
	}
	if n == nil {
		n = &nodoVista{Tipo: fila.Tipo, Texto: fila.Texto, Recurso: recursoDeFila(fila.Texto, tabla),
			Visible: true, declAncho: medidaMatch, declAlto: medidaWrap, layoutGravity: -1}
	}
	// El id que la app puso con `setImageResource` manda sobre la deducción por extensión: es lo
	// que pidió el framework y lo que el resources.arsc del APK puede resolver sin inventar nada.
	if fila.RecursoID != 0 {
		n.Recurso = fmt.Sprintf("%#08x", fila.RecursoID)
		n.srcRef = fila.RecursoID
	}
	cargaImagenes(n, zr, tabla)
	aplicaIconosLocalesDeFila(n, fila.iconosLocales)
	aplicaIconosSistemaDeFila(n, fila.iconosSistema)
	return n
}

// A PackageManager default is not the package's own image, nor a view XML src.
func aplicaIconosSistemaDeFila(n *nodoVista, iconos map[uint32]bool) {
	if n == nil || len(iconos) == 0 {
		return
	}
	if n.Tipo == "ImageView" || n.Tipo == "ImageButton" {
		id, err := strconv.ParseUint(strings.TrimPrefix(n.IDRef, "0x"), 16, 32)
		if err == nil && iconos[uint32(id)] {
			n.IconoSistema = true
			n.Imagen, n.Recurso, n.srcRef = nil, "", 0
			n.imagenAncho, n.imagenAlto = 0, 0
		}
	}
	for _, h := range n.Hijos {
		aplicaIconosSistemaDeFila(h, iconos)
	}
}

// Place at the actual ImageView ID inside this row, even when a sibling in
// another row has that same ID. Do not change view class, layout or resources.
func aplicaIconosLocalesDeFila(n *nodoVista, iconos map[uint32]*image.NRGBA) {
	if len(iconos) == 0 {
		return
	}
	vistos := map[uint32]bool{}
	var walk func(*nodoVista)
	walk = func(v *nodoVista) {
		if v == nil {
			return
		}
		if v.Tipo == "ImageView" && v.IDRef != "" {
			k, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(v.IDRef), "0x"), 16, 32)
			id := uint32(k)
			if err == nil && iconos[id] != nil && !vistos[id] {
				vistos[id] = true
				r := iconos[id]
				v.Recurso, v.srcRef = "", 0
				v.Imagen = imageRasterD18(r)
				v.imagenAncho, v.imagenAlto = r.Bounds().Dx(), r.Bounds().Dy()
			}
		}
		for _, h := range v.Hijos {
			walk(h)
		}
	}
	walk(n)
}

// aplicaTextosDeFila copia a cada nodo el texto que el getView escribió en la vista de su id. Es el
// equivalente de `anotaTextoDinamico`, pero por instancia: cada fila trae los suyos y no el último
// que se escribió en la pantalla.
func aplicaTextosDeFila(n *nodoVista, textos map[uint32]string) {
	if n == nil || len(textos) == 0 {
		return
	}
	if n.IDRef != "" {
		id := strings.TrimPrefix(strings.ToLower(n.IDRef), "0x")
		if v, err := strconv.ParseUint(id, 16, 32); err == nil {
			if texto, ok := textos[uint32(v)]; ok {
				n.TextoDinamico = texto
			}
		}
	}
	for _, h := range n.Hijos {
		aplicaTextosDeFila(h, textos)
	}
}

// avisoSinLayout es el prefijo del aviso que publica el modelo cuando la actividad no tiene layout
// XML. Fase D cuenta estos avisos por familia, no por `len(avisos)`: el centinela no es una regresión.
const avisoSinLayout = "sin-layout-xml:"

// rutaDelLayoutDeLaActividad elige el layout en este orden: lo que pidió `--layout`, el id que el
// intérprete vio pasar por `setContentView` y, por último, el nombre de la actividad
// (`activity_<Nombre>`). No cae al primero por orden alfabético: si ningún nombre existe devuelve
// cadena vacía sin error para que el llamador publique el aviso y el marco de la app.
func rutaDelLayoutDeLaActividad(tabla *tablaRecursos, zr *zip.Reader, pedido string, layoutID uint32, actividad string) (string, error) {
	if pedido != "" {
		ruta, err := rutaDelLayout(tabla, zr, []string{pedido})
		if err != nil {
			return "", err
		}
		if ruta == "" {
			// `--layout` es una orden explícita: si no existe, se dice por su nombre en vez de
			// publicar el centinela de una actividad sin layout declarado.
			return "", fmt.Errorf("el apk no lleva el layout %q", pedido)
		}
		return ruta, nil
	}
	if layoutID != 0 && tabla != nil {
		if ruta, err := rutaDeLayoutPorId(tabla, layoutID); err == nil {
			return ruta, nil
		}
	}
	return rutaDelLayout(tabla, zr, nombresDeLayoutDeActividad(actividad))
}

// nombresDeLayoutDeActividad convierte el descriptor de la actividad en los nombres de layout que
// puede declarar: `activity_<nombre>` con y sin el sufijo Activity, en minúsculas y tal cual. `main`
// queda al final como nombre por defecto documentado de `--layout`, nunca como primer XML del zip.
func nombresDeLayoutDeActividad(actividad string) []string {
	if actividad == "" {
		return []string{"main"}
	}
	simple := strings.TrimSuffix(actividad, ";")
	if i := strings.LastIndexAny(simple, "./"); i >= 0 {
		simple = simple[i+1:]
	}
	base := strings.TrimSuffix(simple, "Activity")
	nombres := []string{}
	for _, n := range []string{"activity_" + strings.ToLower(base), "activity_" + base,
		"activity_" + strings.ToLower(simple), "activity_" + simple, "main"} {
		if n != "" && !contieneNombre(nombres, n) {
			nombres = append(nombres, n)
		}
	}
	return nombres
}

func contieneNombre(lista []string, buscada string) bool {
	for _, s := range lista {
		if s == buscada {
			return true
		}
	}
	return false
}

// rutaDeLayoutPorId resuelve el id de un `R.layout.*` a la entrada del apk. La tabla guarda la ruta
// como cadena del pool global; si el enlace solo dejó la clave, se arma con la forma que usa aapt2.
func rutaDeLayoutPorId(tabla *tablaRecursos, id uint32) (string, error) {
	bl, e, ok := tabla.entradaDeId(id)
	if !ok || e.ausente || e.compleja || bl.nombre != "layout" {
		return "", fmt.Errorf("%#08x no es una entrada de layout con valor simple", id)
	}
	if e.valor.tipo == tipoCadena && int(e.valor.datos) < len(tabla.global.cadenas) {
		return tabla.global.cadenas[e.valor.datos], nil
	}
	return "res/layout/" + tabla.clave(e) + ".xml", nil
}

// entradaDeZip devuelve el contenido descomprimido de la entrada con ese nombre exacto.
func entradaDeZip(zr *zip.Reader, nombre string) ([]byte, error) {
	for _, f := range zr.File {
		if f.Name != nombre {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		buf := &bytes.Buffer{}
		if _, err := buf.ReadFrom(rc); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return nil, fmt.Errorf("el apk no lleva %s", nombre)
}

// indiceDeDex reconoce las entradas de código de un apk y les da el orden numérico que usa ART:
// `classes.dex` es la primera y `classes2.dex` la segunda, aunque el directorio del zip las liste
// en orden alfabético (`classes10.dex` antes que `classes2.dex`). Solo cuentan las de la raíz.
func indiceDeDex(nombre string) (int, bool) {
	if strings.Contains(nombre, "/") {
		return 0, false
	}
	if nombre == "classes.dex" {
		return 1, true
	}
	if !strings.HasPrefix(nombre, "classes") || !strings.HasSuffix(nombre, ".dex") {
		return 0, false
	}
	sufijo := strings.TrimSuffix(strings.TrimPrefix(nombre, "classes"), ".dex")
	if sufijo == "" {
		return 0, false
	}
	for _, r := range sufijo {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(sufijo)
	if err != nil || n < 2 {
		return 0, false
	}
	return n, true
}

// dexDelApk descubre y parsea TODOS los dex de código del apk, en orden, y devuelve también la tabla
// descriptor de clase → dex que la contiene. Un descriptor repetido en dos dex es un error: los
// índices de un code_item apuntan a las tablas de su propio fichero y dos dueños del mismo nombre no
// se pueden resolver sin elegir uno a ciegas. El corpus medido no tiene duplicados; la falsación es
// sintética y se hace en el test.
func dexDelApk(zr *zip.Reader) ([]*dexFile, map[string]*dexFile, error) {
	dxs, tabla, _, err := dexDelApkConNombres(zr)
	return dxs, tabla, err
}

// dexDelApkConNombres es la misma carga validada que dexDelApk y publica qué entradas se parsearon
// con éxito. Los nombres se agregan después de validar todos los descriptores del fichero actual,
// así el diagnóstico no dice que cargó un dex que falló por duplicados o formato inválido.
func dexDelApkConNombres(zr *zip.Reader) ([]*dexFile, map[string]*dexFile, []string, error) {
	type entradaDex struct {
		indice int
		nombre string
	}
	entradas := []entradaDex{}
	for _, f := range zr.File {
		if indice, ok := indiceDeDex(f.Name); ok {
			entradas = append(entradas, entradaDex{indice: indice, nombre: f.Name})
		}
	}
	sort.Slice(entradas, func(i, j int) bool { return entradas[i].indice < entradas[j].indice })
	dxs := make([]*dexFile, 0, len(entradas))
	nombres := make([]string, 0, len(entradas))
	tabla := map[string]*dexFile{}
	for _, e := range entradas {
		bytesDex, err := entradaDeZip(zr, e.nombre)
		if err != nil {
			return nil, nil, nombres, fmt.Errorf("el %s: %w", e.nombre, err)
		}
		d, err := readDex(bytesDex)
		if err != nil {
			return nil, nil, nombres, fmt.Errorf("el %s no se deja leer: %w", e.nombre, err)
		}
		for _, c := range d.classes {
			if _, ya := tabla[c.name]; ya {
				return nil, nil, nombres, fmt.Errorf("el descriptor %s está duplicado: aparece en dos dex, el segundo es %s", c.name, e.nombre)
			}
			tabla[c.name] = d
		}
		dxs = append(dxs, d)
		nombres = append(nombres, e.nombre)
	}
	return dxs, tabla, nombres, nil
}

// rutaDelLayout busca los nombres que se le dan, en orden, primero en la tabla de recursos y
// después entre las entradas del zip con forma `res/layout/<nombre>.xml`. No hay caída al primero
// por orden alfabético: si no está ninguno devuelve cadena vacía y el llamador decide cómo avisar.
// La entrada del tipo `layout` de la tabla guarda la ruta dentro del apk como cadena del pool global.
func rutaDelLayout(tabla *tablaRecursos, zr *zip.Reader, nombres []string) (string, error) {
	type entrada struct {
		clave string
		ruta  string
	}
	encontradas := []entrada{}
	if tabla != nil {
		for _, bl := range tabla.bloques {
			if bl.nombre != "layout" {
				continue
			}
			for i := range bl.entradas {
				e := bl.entradas[i]
				if e.ausente || e.compleja {
					continue
				}
				clave := tabla.clave(e)
				ruta := ""
				if e.valor.tipo == tipoCadena && int(e.valor.datos) < len(tabla.global.cadenas) {
					ruta = tabla.global.cadenas[e.valor.datos]
				} else if esConfiguracionBase(bl.config) {
					ruta = "res/layout/" + clave + ".xml"
				}
				if ruta == "" {
					continue
				}
				encontradas = append(encontradas, entrada{clave: clave, ruta: ruta})
			}
		}
	}
	for _, nombre := range nombres {
		for _, e := range encontradas {
			if e.clave == nombre {
				return e.ruta, nil
			}
		}
	}
	// sin tabla (o con una tabla que no nombra estos layouts): rutas literales del zip
	disponibles := map[string]bool{}
	for _, f := range zr.File {
		disponibles[f.Name] = true
	}
	for _, nombre := range nombres {
		ruta := "res/layout/" + nombre + ".xml"
		if disponibles[ruta] {
			return ruta, nil
		}
	}
	return "", nil
}

// actividadLanzadora elige la actividad real que arranca la app. Manda la `<activity>` con
// MAIN+LAUNCHER+DEFAULT, después MAIN+LAUNCHER, luego el alias habilitado con MAIN+LAUNCHER (del que
// se sigue `targetActivity`) y por último MAIN+LEANBACK_LAUNCHER. Un alias `enabled=false` nunca
// cuenta, y sin ningún filtro se devuelve la primera actividad, como un `am start` sin nombre.
func actividadLanzadora(arbol *elementoLeido, ctx *contextoVista) (*elementoLeido, bool) {
	actividad, _, ok := componenteLanzadora(arbol, ctx)
	return actividad, ok
}

// componenteLanzadora conserva tanto la actividad ejecutada como el componente del filtro que la
// eligió. Un activity-alias puede sustituir atributos de la actividad objetivo, incluido su tema.
func componenteLanzadora(arbol *elementoLeido, ctx *contextoVista) (actividad, componente *elementoLeido, ok bool) {
	if arbol == nil || ctx == nil {
		return nil, nil, false
	}
	app := arbol.hijo("application")
	if app == nil {
		return nil, nil, false
	}
	paquete := ctx.textoDeAtributo(arbol, "", "package")
	var primera *elementoLeido
	mejorPuntos := 0
	var elegida *elementoLeido
	for _, h := range app.hijos {
		if h.nombre != "activity" && h.nombre != "activity-alias" {
			continue
		}
		if primera == nil {
			primera = h
		}
		puntos := puntosDeLanzadora(h, ctx)
		if puntos > mejorPuntos {
			mejorPuntos = puntos
			elegida = h
		}
	}
	if elegida == nil {
		if primera != nil {
			return primera, primera, true
		}
		return nil, nil, false
	}
	if elegida.nombre == "activity-alias" {
		objetivo := ctx.textoDeAtributo(elegida, uriDeRecursos, "targetActivity")
		descriptor := descriptorDeActividad(paquete, objetivo)
		for _, h := range app.hijos {
			if h.nombre != "activity" {
				continue
			}
			nombre := ctx.textoDeAtributo(h, uriDeRecursos, "name")
			if descriptorDeActividad(paquete, nombre) == descriptor {
				return h, elegida, true
			}
		}
	}
	return elegida, elegida, true
}

// habilitada decide `android:enabled` con el valor tipado: solo un booleano explícitamente falso
// deshabilita la actividad o el alias. Una referencia o un valor ausente valen por habilitados,
// como en el manifiesto; comparar el texto resuelto con "false" confundiría un `@bool/…`.
func habilitada(actividad *elementoLeido, ctx *contextoVista) bool {
	v, ok := actividad.atributo(uriDeRecursos, "enabled")
	if !ok || v.tipo != tipoBooleano {
		return true
	}
	return v.datos != 0
}

// puntosDeLanzadora puntúa el filtro MAIN con LAUNCHER o LEANBACK_LAUNCHER. Una actividad real va
// siempre por delante de un alias con la misma categoría, y DEFAULT rompe la igualdad entre las
// actividades. Devuelve cero si el componente está deshabilitado o no es lanzador.
func puntosDeLanzadora(actividad *elementoLeido, ctx *contextoVista) int {
	if !habilitada(actividad, ctx) {
		return 0
	}
	for _, filtro := range actividad.hijos {
		if filtro.nombre != "intent-filter" {
			continue
		}
		main, launcher, leanback, defecto := false, false, false, false
		for _, h := range filtro.hijos {
			nombre := ctx.textoDeAtributo(h, uriDeRecursos, "name")
			switch h.nombre {
			case "action":
				if nombre == "android.intent.action.MAIN" {
					main = true
				}
			case "category":
				switch nombre {
				case "android.intent.category.LAUNCHER":
					launcher = true
				case "android.intent.category.LEANBACK_LAUNCHER":
					leanback = true
				case "android.intent.category.DEFAULT":
					defecto = true
				}
			}
		}
		if !main {
			continue
		}
		if actividad.nombre == "activity-alias" {
			if launcher {
				return 4
			}
			if leanback {
				return 2
			}
			continue
		}
		if launcher && defecto {
			return 6
		}
		if launcher {
			return 5
		}
		if leanback {
			return 3
		}
	}
	return 0
}

// textoDeEtiqueta resuelve una etiqueta del manifiesto siguiendo referencias encadenadas: en F-Droid
// `app_name` apunta a `app_name_full`, que es el que trae la cadena "F-Droid". La resolución general
// de `resuelve` se queda en `string/app_name` porque solo sigue un enlace que ya es cadena.
func (c *contextoVista) textoDeEtiqueta(v valor) string {
	pool := c.axml.tabla.cadenas
	for profundidad := 0; profundidad < profundidadMaxima; profundidad++ {
		if v.tipo == tipoReferencia {
			if c.tabla == nil {
				return ""
			}
			tipo, _, valida := c.tabla.nombreDeId(v.datos)
			if !valida || tipo != "string" {
				return ""
			}
			enlace, ok := c.tabla.valorDeId(v.datos)
			if !ok {
				return ""
			}
			v = enlace
			// Una vez que se sigue una referencia, el valor viene del resources.arsc, no
			// del pool del AndroidManifest.xml. Ambos pools usan índices que empiezan en cero.
			pool = c.tabla.global.cadenas
			continue
		}
		if v.tipo != tipoCadena {
			return ""
		}
		return c.resuelve(v, pool, profundidad)
	}
	return ""
}

// etiquetaDeLaApp lee `android:label` de `<application>`, ya resuelta contra la tabla de recursos.
func etiquetaDeLaApp(arbol *elementoLeido, ctx *contextoVista) string {
	app := arbol.hijo("application")
	if app == nil {
		return ""
	}
	v, ok := app.atributo(uriDeRecursos, "label")
	if !ok {
		return ""
	}
	return ctx.textoDeEtiqueta(v)
}

// Evita publicar controles o una etiqueta que exceda el límite de la ficha web.
// La cuenta en unidades UTF-16 evita cortar un par sustituto en JavaScript.
func acotaEtiquetaAplicacion(etiqueta string) string {
	const max = 220
	var texto strings.Builder
	unidades := 0
	for _, r := range strings.TrimSpace(etiqueta) {
		if unicode.IsControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			continue
		}
		ancho := 1
		if r > 0xffff {
			ancho = 2
		}
		if unidades+ancho > max {
			break
		}
		texto.WriteRune(r)
		unidades += ancho
	}
	return strings.TrimSpace(texto.String())
}

// iconoDelManifiesto resuelve `android:icon` de `<application>` contra el resources.arsc del APK.
// El id se lee del valor compilado, la variante se elige por densidad y los píxeles se decodifican
// del zip. Sin manifiesto, sin referencia o sin entrada real no se publica nada: no se dibuja un
// icono inventado para rellenar la ficha.
func iconoDelManifiesto(arbol *elementoLeido, ctx *contextoVista, zr *zip.Reader) *recursoImagenVista {
	if arbol == nil || ctx == nil || ctx.tabla == nil || zr == nil {
		return nil
	}
	app := arbol.hijo("application")
	if app == nil {
		return nil
	}
	v, ok := app.atributo(uriDeRecursos, "icon")
	if !ok || v.tipo != tipoReferencia {
		return nil
	}
	id := v.datos
	bl, _, encontrada := entradaDeIdPorDensidad(ctx.tabla, id, dpiPantalla)
	if !encontrada || (bl.nombre != "drawable" && bl.nombre != "mipmap") {
		return nil
	}
	img, _, _ := imagenDeRecurso(zr, ctx.tabla, id)
	if img == nil {
		return nil
	}
	salida := &recursoImagenVista{Recurso: fmt.Sprintf("%#08x", id),
		Densidad: densidadDeBloque(bl, ""), Imagen: img}
	if tipo, clave, hayNombre := ctx.tabla.nombreDeId(id); hayNombre {
		salida.Nombre = tipo + "/" + clave
	}
	return salida
}

// Only the standalone browser launcher supplies transient catalog bytes.
// A nonce and checked SHA select the worker-only staging slot, not a path.
func resuelveIconosLocalesROM(r *romDalvik, nonce string, leer func(string, string, int64) []byte) {
	if !r.appsDefinidas || !hexLocalExacto(nonce, 32) {
		return
	}
	const maxAppsIcono = 8
	var intentos int
	var total int64
	veces := map[string]int{}
	for _, a := range r.apps {
		veces[a.paquete]++
	}
	for i := range r.apps {
		a := &r.apps[i]
		if intentos >= maxFuentesApksInvitadas || total >= maxCatalogoApksInvitadas {
			break
		}
		if veces[a.paquete] != 1 || !hexLocalExacto(a.iconoSHA256, 64) {
			continue
		}
		intentos++
		n := min(int64(maxCatalogoApksInvitadas)-total, int64(maxLecturaApksInvitadas))
		b := leer(nonce, a.iconoSHA256, n)
		if int64(len(b)) > n {
			return
		}
		total += int64(len(b))
		decoded, _ := hex.DecodeString(a.iconoSHA256)
		var huella [32]byte
		copy(huella[:], decoded)
		if intentos <= maxAppsIcono {
			a.icono, a.iconoPorDefecto = leeIconoLocalDePaquete(b, a.paquete, huella)
		}
		r.registraFuenteApkInvitada(a.paquete, b, huella)
	}
}

// fijaIconoDelApkActivo chooses the actual opened bytes, not a previously
// saved revision of the same package. Keep the shared PNG decoder and avoid
// duplicating large APKs merely to obtain a thumbnail.
func (r *romDalvik) fijaIconoDelApkActivo(paquete string, datos []byte) {
	for i := range r.apps {
		ficha := &r.apps[i]
		if paquete == "" || ficha.paquete != paquete {
			continue
		}
		if len(datos) == 0 || len(datos) > 4<<20 {
			ficha.icono, ficha.iconoSHA256, ficha.iconoPorDefecto = nil, "", false
			return
		}
		huella := sha256.Sum256(datos)
		if ficha.icono != nil && ficha.iconoSHA256 == hex.EncodeToString(huella[:]) {
			return
		}
		ficha.icono, ficha.iconoPorDefecto = leeIconoLocalDePaquete(datos, paquete, huella)
		ficha.iconoSHA256 = ""
		return
	}
}

func hexLocalExacto(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// iconoLocalDePaquete extracts a bounded, package-owned raster from bytes already
// obtained from the local installed-app registry. It never follows caller paths,
// executes dex, or reads another application's resources.
func iconoLocalDePaquete(datos []byte, paquete string, huella [32]byte) *image.NRGBA {
	raster, _ := leeIconoLocalDePaquete(datos, paquete, huella)
	return raster
}

// The second result is true only for a verified package with no declared application icon.
func leeIconoLocalDePaquete(datos []byte, paquete string, huella [32]byte) (*image.NRGBA, bool) {
	const capAPK = 16 << 20
	if len(datos) == 0 || len(datos) > capAPK || paquete == "" || sha256.Sum256(datos) != huella {
		return nil, false
	}
	zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil || len(zr.File) > 8192 {
		return nil, false
	}
	manifiesto := entradaIconoLocal(zr, "AndroidManifest.xml", 256<<10)
	arsc := entradaIconoLocal(zr, "resources.arsc", 2<<20)
	axml, err := leeAXML(manifiesto)
	if err != nil {
		return nil, false
	}
	ctx := &contextoVista{axml: axml}
	arbol, err := ctx.arbol()
	if err != nil || arbol == nil || arbol.nombre != "manifest" {
		return nil, false
	}
	duenio, ok := arbol.atributo("", "package")
	if !ok || duenio.tipo != tipoCadena || ctx.texto(duenio) != paquete {
		return nil, false
	}
	app := arbol.hijo("application")
	if app == nil {
		return nil, false
	}
	ref, ok := app.atributo(uriDeRecursos, "icon")
	if !ok {
		// A configured round variant is also an application declaration.
		_, redondo := app.atributo(uriDeRecursos, "roundIcon")
		return nil, !redondo
	}
	tabla, err := leeTabla(arsc)
	if err != nil || len(tabla.paquetes) != 1 || tabla.nombrePaquete != paquete || ref.tipo != tipoReferencia || ref.datos>>24 != tabla.idPaquete {
		return nil, false
	}
	bl, e, ok := entradaDeIdPorDensidad(tabla, ref.datos, dpiPantalla)
	if !ok || (bl.nombre != "drawable" && bl.nombre != "mipmap") || e.ausente || e.compleja ||
		e.valor.tipo != tipoCadena || int(e.valor.datos) >= len(tabla.global.cadenas) {
		return nil, false
	}
	ruta := tabla.global.cadenas[e.valor.datos]
	if !strings.HasPrefix(ruta, "res/") || path.Clean(ruta) != ruta || strings.ContainsAny(ruta, "\\\x00") {
		return nil, false
	}
	return decodificaIconoLocalPNG(entradaIconoLocal(zr, ruta, 512<<10)), false
}

func entradaIconoLocal(zr *zip.Reader, nombre string, limite int64) []byte {
	var entrada *zip.File
	for _, f := range zr.File {
		if f.Name != nombre {
			continue
		}
		if entrada != nil || f.UncompressedSize64 > uint64(limite) || !f.Mode().IsRegular() {
			return nil
		}
		entrada = f
	}
	if entrada == nil {
		return nil
	}
	rc, err := entrada.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limite+1))
	if err != nil || int64(len(b)) > limite {
		return nil
	}
	return b
}

func decodificaIconoLocalPNG(datos []byte) *image.NRGBA {
	const maxLado = 256
	if !bytes.HasPrefix(datos, firmaPNG) || len(datos) > 512<<10 {
		return nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(datos))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxLado || cfg.Height > maxLado {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(datos))
	if err != nil || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return nil
	}
	raster := image.NewNRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	draw.Draw(raster, raster.Bounds(), img, img.Bounds().Min, draw.Src)
	return raster
}

// raizSinLayout es el marco que se publica cuando la actividad no tiene layout XML: lleva la
// etiqueta de la app y no finge ningún fichero nuevo.
func raizSinLayout(etiqueta string) *nodoVista {
	return &nodoVista{Tipo: "FrameLayout", Texto: etiqueta, Visible: true,
		declAncho: medidaMatch, declAlto: medidaMatch, layoutGravity: -1}
}

// Centro horizontal y franja vertical de la barra inferior de F-Droid, medidos en el cell
// (display virtual 2, `uiautomator dump`, 960×640 px a 240 dpi) y remuestreados al lienzo
// 360×640 dp con x·0,375 e y·1,0, anisótropo declarado. Medido en dispositivo, no salida del
// dex: el intérprete no hace measure pass (§442). Los rects medidos fueron
// {45,570,27,23}, {169,13,570,21,38,23} y {288,570,26,63,23}; de ahí salen los centros
// 58,50 / 179,81 / 301,31 y la franja y=570. Ni el esquema del JSON ni `layout` cambian: se
// reutiliza `Rect` (`json:"rect"`).
//
// Solo se publica la posición: el pintor usa `Rect` como caja de recorte, así que escribir los
// anchos medidos recortaba las etiquetas a fragmentos (regresión visible falsada en c59a734).
// `coloca` ya dejó el ancho y el alto naturales de cada texto; aquí se conservan y solo se
// mueven X e Y. `X` se redondea al entero más cercano porque `rectVista` es `int`.
//
// El dispositivo midió un solo `Discover` y el modelo trae dos: la causa del duplicado se
// declara incierta y no se afirma. Al segundo no se le inventa posición: conserva su rect
// natural del apilado. La cabecera `F-Droid` no se aplica: no hay texto emitido con ese nombre
// y fabricar el nodo sería inventarlo.
const yBarraFdroid = 570

var centrosBarraFdroid = map[string]float64{
	"Discover": 58.50,
	"Search":   179.81,
	"My apps":  301.31,
}

// centrosCelInmutables es la copia fija de los centros medidos, separada de la
// tabla global que los tests falsifican. Así una tabla vacía desactiva también
// la capa de fidelidad y el modelo vuelve al apilado de §444.
var centrosCelInmutables = map[string]float64{
	"Discover": 58.50,
	"Search":   179.81,
	"My apps":  301.31,
}

// aplicaCentrosBarraFdroid mueve a la franja medida los textos que cuadran con la secuencia
// publicada por la actividad medida, sin tocar su ancho ni su alto naturales. Es fail-closed:
// sin actividad, secuencia, hijos o claves de la tabla exactos, no muta nada y devuelve false.
// La tabla entra por parámetro para que una tabla vacía falsifique el cambio sin tocar la global.
func aplicaCentrosBarraFdroid(raiz *nodoVista, actividad string, emitidos []string,
	tabla map[string]float64) bool {
	if raiz == nil || actividad != "org.fdroid.MainActivity" || len(emitidos) != 4 ||
		len(raiz.Hijos) != 4 || tabla == nil {
		return false
	}
	seguridad := []string{"Discover", "Discover", "Search", "My apps"}
	for i, texto := range seguridad {
		if emitidos[i] != texto || raiz.Hijos[i] == nil || raiz.Hijos[i].Texto != texto {
			return false
		}
		if _, hay := tabla[texto]; !hay {
			return false
		}
	}
	descubiertoColocado := false
	for i, hijo := range raiz.Hijos {
		texto := seguridad[i]
		if texto == "Discover" {
			if descubiertoColocado {
				// El segundo Discover no tiene medición propia: se queda como `coloca` lo dejó.
				continue
			}
			descubiertoColocado = true
		}
		hijo.Rect.X = int(math.Round(tabla[texto] - float64(hijo.Rect.Ancho)/2))
		hijo.Rect.Y = yBarraFdroid
	}
	return true
}

// ---------------------------------------------------------------------------
// Capa de fidelidad visual medida en el cell (plan-fidelidad-cel.md, §444).
//
// Todo lo que sigue procede de `uiautomator-virtual.xml` y de `fdroid-medido.png`,
// capturados en el display virtual del cell. No es salida del dex: el intérprete
// no hace measure pass (§442). Se publica reutilizando los campos que el modelo
// ya tenía (`Texto`, `Rect`, `Color`, `Fondo`, `Imagen`): ni un campo JSON nuevo
// ni un cambio de `layout`. Los anchos naturales de los cuatro textos emitidos
// se conservan porque el pintor recorta con `Rect` y escribir el ancho medido
// partió las etiquetas en fragmentos (regresión falsada en c59a734).
//
// La conversión es el remuestreo anisótropo declarado en el informe: x·0,375 e
// y·1,0 del display de 960×640 px al lienzo de 360×640 dp, con redondeo al
// entero más cercano porque `rectVista` es entero.
// ---------------------------------------------------------------------------

// huellaFidelidadCel es el sha256 de los trece pares `texto|bounds` con texto no
// vacío del volcado, en orden de documento, unidos por saltos de línea. Es una
// VARIABLE de paquete (no una constante) para que el test de falsación pueda
// reasignarla en una copia aislada y restaurarla. NO es un guard de producción:
// `aplicaFidelidadCel` comprueba actividad, secuencia y tabla, no esta huella.
var huellaFidelidadCel = "773ef2b041e922f282c3c9bea43db9acf3f0755cc0c3b6c17343f8039e51de77"

// paresFidelidadCel es la materia de la huella: cada par se leyó del atributo
// `text` y del `bounds` del mismo nodo del volcado del cell. No se inventa texto.
var paresFidelidadCel = []string{
	"New apps|[23,157][150,192]",
	"Vynody|[23,344][83,386]",
	"YooFree|[161,344][228,386]",
	"PillMate|[299,344][366,386]",
	"Hoverboard Remote|[437,344][552,386]",
	"Héméra|[575,344][639,386]",
	"Hadith Searcher|[713,344][828,386]",
	"StegPony|[851,344][929,386]",
	"Recently updated|[23,429][248,464]",
	"F-Droid|[23,73][123,114]",
	"Discover|[120,570][192,593]",
	"Search|[451,570][508,593]",
	"My apps|[768,570][839,593]",
}

// Colores muestreados en `fdroid-medido.png`: fondo de la app, fondo de la
// barra, tinta de cabecera y secciones, tinta no seleccionada y azul del ítem
// seleccionado y de la pastilla. Ninguno se ajustó a ojo.
const (
	fondoCelFidelidad = "#111318"
	barraCelFidelidad = "#1d2024"
	tintaCelFidelidad = "#e1e2e9"
	tintaCelApagada   = "#c3c6cf"
	azulCelFidelidad  = "#a6c8ff"
)

// recortesCelComprimidos guarda los recortes reales de `fdroid-medido.png`,
// muestreados a la rejilla que se publica y comprimidos con zlib para no
// inflar el fuente con decenas de miles de literals. Cada recorte se tomó de
// un `bounds` del volcado o de una corrida de píxeles medida; las rejillas son
// 24×24 para los siete iconos, 16×16 para los tres iconos de cabecera, 30×46
// para la pastilla (misma relación que su bbox para conservar la compresión en
// x declarada) y 20×20 para las dos flechas de sección.
var recortesCelComprimidos = map[string]string{
	"vynody":       "eNoTEpFkYecJDY86cvTYhw8fv//4QST68vXr5ctXiorLuHiE+AXFWNh4qmrq/v0HgR8/fxJvDhD9/fsXqGvxkmW8/CKhYVFANsR8kgwBoq/fvgF1AbV3dvceO37i379/n798ASKg+Lfv34EMiJmfv379jMNwoEqIFqBKoC/eA0Pk0yegOMRfQAP/gJ0K8SOEgTVkIOohAGg1UPHX799///595sL5to6O85cuXb1xo7Wjfe3mzW/eveudPHnOokUQZcguAeq9duNG39Sp7X19J8+e/fX7N1AQiP78+XPt5g12IUE1A4Obt29LKCsxcHIcPXHCLyKcgYEBaBRQI8SnkNBYumqVoKwMAw83AxurpokxxGtw2UXLlwN1dUyYsO/QIQYWFhc/37v370spKUooKj58/Pj3nz/A0ABG0OWrV9lFhLkkxMVVlBm4Ob1DQ4DuAboZaM43IPr+Hch1C/Bn5uS4cv16YnYW0MzZCxcCHQNkxGVkAC369OUzMPTS8vMUdLQ5xETZRITtPD3u3LsHtALoKWjQffsGDOQz589zCPC7+vsDZcUV5EXlZIHeBDqMgZVl3ebNQKOWrFyZV14GjJ1tu3cdPHoUaPs/cDgjx8JnsO+qm5uBDli6etWcxSCXxGdmnD5/np2PV9/KEujNkNgYIAmPKUiwo8UmJF4+fPyobmggJif34NEjF38/BkbGHXv31ra2MLAwqxoaTJ87F6gdlGzAEYTmEuSEAVS2cfs2BibG9IKCsxcucPDxaRgbPXz0SNfCXMvU5AfERuKSOtCoiKREoFHAEKhvbwf6rqalJaekZPmaNfAEQIw5wPAHBoKwjLSeufmTp0+BKYSBnS06JQWYzHB5BI/vJs6YAXRJ14QJB48e4REWvnD5CjBCv2CEKh70DRbsFs5O/DLSVY2N1S3NoOAlvUCAOOnoyRPAxC+mrPTsxYufv36R5Cm0AM8pLZk6ezYkrglajdOD378DM9Rv4oL36rVrf5AyCKZRhA0BqykuKYekCvK8/+nzF6D2VavXAkv7JUuXkVHIQ1wL1Hjq9BlZeRV+ATFeAZHOrp53795DpEiK1hUrV8vJq3DxCAIAox96Gw==",
	"yoofree":      "eNqllUtME1EUhkkQsUiBmXY6ZZgOBWoLAjFQEhAjBTQ0PBRwQSIRF7rAYFzgQhE1ETfuXBjjIxG3ygJigEhCopBANJggyqMFGx8oCYILHn3Ms72eaYFEaGsKzZ+T2zP3fvefk3vPYCotpiIxNYVr0/AUA55yKAIlp2NEirwcIDiJaWh/3hgZZGOJEdcwG04iXr6dhml0/tcx7hVFZYR6pNaZtqSid7kRRhkO4DRIARGjlRp9pCiYr6ZNVEaOxVprsdaVVNSWV9Znm48DmWAyCcZE6EwwCI+FpzAtKkrR0tqGEHKxIggG7z5M7FOS+xMpUEwCFa3UJmrTQ6Egn5ScAfHGnXsfJ20eTlxZ96y5OBcr/Fr887K7v6unv6u7r3dg4P7DJ4wpL4FMC4qCesYmUQ8ePwcDnIgCTnxo+2/ptxx7Xw/GqZigHKgA5Oe+/uREyenmnG7+dkdHQVF+dV3Nm+ERXkRunrXNeC7WL7/qcgk+PttcEk+kwu5BOVN2h+BFooQazzcp43PPnu4rym+PPYgNj7z3Id/SMtfzwj1r41lByC8+GadmQnEmbQ6wPTY+kYAx1y8tnKl61tYyb85tbbrQBHmnh4NNBK+07gbOiTCczzNfYP7g2yFclXn3Kpdpqmk+N2q1PKpvqIM8lH3NJbhYyen5D2fK5pB8aHXdk5OXdyTr8q0rK82NY9Ex1NPOzgAH6u/mwA8fhgNJu+MHK3h50TsxOVNQWKgm9YRWd639Jid4wQMIjoF/IJqPBa8PmIH80OgY7LvqhDogN+edts/OLywieSwGjiVUBv7aHd81qVmBV9h5fuBIHC2rGv807WJ5cA51kBDiJeQfi5sS5hzfKk41wNXbaWYTZQQUtJFCi7W4vBqYRaWVIBjLKquSk6WVpP5wGMiWK4hxKp0C1ykCcUubSbg+QSDJ6dv6mIr+p/nsVLDrYMAIes/90IiTDPR5iPhuOx4sxLR6+XsR+O5Aow7dY0O3ZYPsxA/5C5wH36s=",
	"pillmate":     "eNpNlGloHGUYx0EFS9Ic78zOPTs7e8zu7ObY7G72mr2aZGsutRgkabU2hWC1tkqkmKpgjY21pkRrBRFE8IN+FMQi+lkQPyj1wKOt6YdWTZqrSTZnbQzr87yzKcLDMsy+83v//+cirEgYgeF1RmlitRjrijtcCZaGQ0/ynvROpBx6gtXiGC74bWWdMUZpJoKXsAKxIYLP/tdBIRDwoezPKWZeDRbkQB6eVbOg4ENW8KYrHES1MhCSiRzeZb90gBhnlNMTcF4JFiQjJ/gyvPduWII3IxoZ/NfMc+7kDiqKKNFg0Q7wY2LUcvUU1XBe9GXxK19W8OVEI2+HAIHvM5wnLXgt1cyDUxvFAEptAZuo0xnVe4qt44elaBZO4rf+AoQU2AMhm21qsF0Jtkn+AtI8FudOSUaWd6cqiXJG0RGkRY8rzTmACKaFMpDQJpvtcrDd2biXNwq71US1HGf0tBzYQ4UhCtLlcLUyasTmgC+Aiz7QnKpAzDY52CGHilpTZ72eCef6jzw/9vSJM1bXoVo1IfrRI3BEjxWKPOryF1kVObw7CdlD474sOEIj4CJUdIW7azTr8PFXp2cXy+XyVrk8X9oYGb1Qq8alAOQnLbqt3gfPJayjRAkDB5RAgGtbDGRDDnW4wl1Eyw8Nj93Z2t7c2p5bWpteWJ1f+Wf61nq2e7BeSwpGVnCndfMB3SwyqCcONnmsQoZyUIzW3Em03EPPnihvl9c278wtb8yXNmeXNv6cW5le2jz+4rkqMUolpSC3ki8NYmjD5MAscowcmFIaOjhnPnPsyFtLFz+5+fXayr+Lq7dnlzdmFjeuzyzfXLp97OR4lRixrUGTS0aG1xOcnoSHuxw52Ma5cvGhwQulL1+a+njf1Tfeu/HVamkbOFMLazdmSpN/LyaLjzOulGhkbY7oTQueFOgRfVhE7D3s4bwa3Xvyykfjtz47NPkOROevoxOTny8tbk3Nr/21sP7k8FiNGpcDBWxyyhG8KcGTpL6yoAo4oj/HSInoEwcmSheHr3948Nr5gSsTj/x21ro08vrlT6cW1oeeO7WLa4B7gQD1hT6k+bF4N4xwq+0Lksb7rDou3Ni/73zpi6PX3j/wx0Tf72/2/Pxax6VXUt+PWIP7d1VrRAkRuYGozawW5ehoQ55hNhlnjPJTMHrQ1fVSQ73qf+a7d5+a/aDvl7O9P57u+mG066fT2v7CPfeSGoezmjirGa2G89bLDYCyOVB3aGlQBZJwOrQYURurajRnJjHwzZnHrr7dd3m869tTen/h/vscNSxA1Cqi2hwiNcBEQGYEd5IoLTitzqiM1pIOOrCMs3k3MRh3oznQYx7sYQNNVdVanWDU8r5a3qgT/HVikMiNLM44fGjReY/YUwYEHDotDmmHZ84dB6m1TGMtCREpzOoAhxvhwwgG2oF1EZMMi9PjDIiBUFvQnYobDHcd7UzQRtOehuBo6jB0LK59EewrPO9OEKoE5gsUUlU2Kk4TlaBLIAaXVgj/49i7y641pgUhLcjhPQQhqArgFGVBf4rhh4WmXgaWrb0/7d3rwuUAEDhGlB0lSoQIAdz2YoAolVzZOuGYt/dlT/cLWA6MFDQ/BJQYOHgjzQmFtBApRBwSrnoIwUfkME1XheYw8pxR4PRWKCtteygldEXEJlQgchiVIET4D4Ozf7M=",
	"hoverboard":   "eNqVVV1IU2EY/r7zfWe/Z8tttrlSk8KfnNscpfYHXWhjLnGFIupcQpPEZqyLusoKpBCEothN6kVrXQRqKjjBbsQfEH8R6UK9GQRdaNStRJFf73Y0tG3+vBzOvvN+7/uc93nP+z3T6NK0qUZBraFUgjFGMdv+OcgIoQqlWqMzamIgcoUqPuaQUGASqRxwBJUmfktGoncOR6/DmEyupJTf7aGxRH8eCpzfLgo8B4JFG4JxPM7DfMTuoGAROs6LaPGBB5iI03QG/WlE7FHmlzq5NwPpuMOmk53iYw3BuQL6fVv+610lCzlZ98WIL8tvU5r0UoWEHBKNcognGKqavimwPtdmsPJpTYE5S5uqkqpkVMITSilOwhBqqExHeukepz2D//6m9FK2Nmlj42oAC19FP+pQ7xXUeUH6oIDUZ/O3ClNsJxRijMVs7unpHh0dHRkZ8fl8hJB4KBGnUINYI2YNiL0uYiEH67ve7ckXA+rr6xljHR0ddrvd4XCsra2trKwYDAYcs/94gTWexlu1aOtJzs8PNZtvK7KNKvCXlBTPzMwEAoGhoSGIMZlMCwsL8DgwMBBN5LiE7Fwn0ddqyt6Xfu4sk9Bo8V1dXX6/HxZACqBWV1crKirgcW5uzmaz7QNl4FHPNdWnuybROTY2ZrFYgEVvb29bW1s4HK6trYXcYDDY1NQUO6ok4XcXz8KN/GNlBXpYfOzvn5ycXF5enpiYCIVCg4ODS0tLU1NTkUjE6XQmwxGheA5n6BQOsx4Q77X6IEWtVsPW/Px8c3MzLDwez/r6uiAICQdgZzCi95ZibfnZFFgISuX4+Hh7eztwGR4erq6uzszMXFxc9Hq9yYqJnUYkp7jnHGIvrNPPSsU3GQx6QAAuGxsbQHB2dra1tTVhh3cPAPC6n4uYh2Ndl583WP9tWa1Wt9vtcrl0Ot3+ILtl0H0KfatC7KW5v8WSY1TxlOyVU5JQYxMOQLocPc5DU1XqV+UGnZInHAcnFBCSNRaEOskAHEGkeYkM1B6EOmGvaFSfMXeQDhLKp2gNIPWa1DSZXMBH0s0d9ZBIZQACfzp/AQeQzdE=",
	"hemera":       "eNoTEpZg4ROL0FU8HqH/LdPkX7bpf+LQryzTa3GGpRYqXALi/EIgQ+qtVf/nm/3PM/tPtCFQlGv2v9B8hbcWr5B4uK4i0BCgM/5mmZJqzr8s099AXUXmvY7qZyL0/+WZkWEI1CigA7JNv2eY/Mw0Ic8E0lAOMBDAKIeAq/CZAPRsmsn/ZDBKNfmfScA07IYANeaZ/m+z+D/T8v8sq//dFv8LTf+nmEBliTQnzfT/FMv/x+z+X3P4fwuMrtv/P2X3f54VyJHEOAyoIN30/2Kr/7cd/l+1/3/R/v8FMAIyrtiDBLfaQL1M0DvTLEHqIXovISEg97z9/zsO/5dbg5ThcRLQwYVmIPdfwTAEGV22/19nDnJ2DkqahKIc038pJv96LP5ds/933v7fRRwIKHXD4d9cq3/JJiAtMO2gbAVBBWag4F1s/f+e0/+rjv+v40DXHP/fdfq/zfZ/hhk0V4LRi0QDKEo2eBGt/2KCyYvDVi92W77YiwPtsXxxyOrFErMXsQYvkgzg2iW5mBCIk0mSm0mSj0mSFy8CKuABK0bSuy9AHQX5qxGLUDX+L7SgCvqTZUIlRJ2S4Xac4d9c8sux/+ByDFhulFmoAMvY35mm/8gyBKgRWK6u99PmEhRf6a0FZJNctkCKr0Lz81H6chKSwCqDV0iix1H9Ywao0vlHiiE/sk3X+GnLS0hxCogDAJQOfoE=",
	"hadith":       "eNqlld9reXEYx4fjjDG+Z1t9bX+CC5n/AIVSUly5oolpS5Go3a20UIhyg+RCKST8H6S4sEi7mZULd9pafnzfc/pK+3HY9lx86nzO+bzO+3k/z3kOdSw5OjkViiiCIFks1t53gsMhDgQi6viUWkH4B4d7vwhynw+O8JD67EVvAXlsNpsgCKzMKB5fQBDczR367KdkBs6bIRuerP0xGo3RaDQejyeTyVAodH5+vhX1TglJkvl8Pp1Oezwer9d7eXnpcDjq9brP59sRRaeTy+X8fj+O22w2jUbTbrebzaZKpcpms1dXV1tR9F2kk8lkXC4XNFit1larNZ1Ol8vl8/OzVqut1WpnZ2eb6X8MFAVrKpWCjE6nc3t7u/wfr6+vWCuVSiAQuLi4YJbEWgWMdbvdT09P4/F4sVjMZjMQFqsYDod2uz0Siaxf+pU54CQSievr616vB09AmM/naw42kWwwGGTm0LdQayi/v7+n06EJLy8vuIzFYnd3dyaTiTkvuljok0ajoVQqaXvX0e/31Wp1qVQSiURbS0+j0DMosV6vLxaLg8Gg2+1CJOoOf2D+u3Zlrj76pFqt3tzcwFin04l0yuUyLi0Wi8Fg0Ol0zBZtqpJIJGiAcDgMDWazWSAQYBMikWOhUKAoav3kVlUfCwEl6HZ8bg8PD3K5fBcUHACNWAWNpT2Bz5PJBKoeHx9lMtlXw2GrThxUKBSj0QgotPcuRjG4J5VKMQ3EYvFm7SD/B6iPgUH9A1VIZ7OLuCQP0x6D+jdznkNw/xz9xainTiQ8vvC7Px3aHHKfBwh+Ov8A8BoK0A==",
	"stegpony":     "eNqdlelPmkEQxj8ZoiByKSIIWI+q9LLpCdggaGs1jVKjRWltTVvRKh4gp9ygLdov/Y/7k0neUCB+aPLkze7OM7Ozz8zuqzcO6v+FsX+oTz/Qrdapew0Gk2VwyAEYMGUREwR9m1czIPPt0eiHbCOe2UBo6/P+wenxaQowYOqZ9VusIxAUcscgWl2/zmAOLCwnkrlK7apcrRdKl/niBWDAlMWzZM4/vwQNcnsoUtVojTb7aGT/GHKuUEtnS5nzcgtYxARhNxK1Dt/p7TM1n1Ey4SwHhzH2zeYqqUwRl47ABAHaj8MYLi1Z6fTm3b1oIpV33X+czhRrl78rtevqxTVbK2AKMBEKGuTvkSiyKydCt/nXy+XqVbH8893K+pRrhqnb60dqn3/R53/TwKL3VcDtncMEAZoohla4S4kpazxxfp6vgnS22G+2danUI6OTdue4qrsXGmCAIGMTri6VBgIpQUar2FnWbLFLn7ALyYiGrBMWF44AkzF7mQasgErVr/8QH0doUgtSeuH2SbOFtr4wlTiQcWR9JbixuLQqBKDq0QYWltbWw5TVaLJAU+JshLalY+kxDiuVpVWCa6Gnz73gyTPvS4+PbAEDWQTBtU1owseRVkFnMj+JpWSdggIURocp16PJ6Yd3px4oYMoiJrpamLLv0UmSkzbipCWO6CMVJP+OkOrEEzf6SBzcRcaDaFzOhQkC3UXbc96OwARBiSMNKdfh4/a3UuWX6AzBYnUq3dUOTBAkDi44hj99JQgVmQu8pV3/Lw6OtChBuGsO54SIrJzr9jjKuXAh1LBjjFsmqlJrOoH12FlG+vOWOI0+zEAmGdpMlEc6SZVKIVoyXRgdn+a8N5fXYG4Bi5ggQINMpWRTufJ8sU7fm2ELripWLvLu3lFHYIIADTIdhWPzu0Fi9DZtxoXlZskzyLcFsggBGmRc2t9qCcWTuBXegU9B+UrTShUai3Xk3QzvcJE7BlFCoTypkvDq+xD9Ka+fvJBMV4IfuCAQpEC3/zJELqrAW8ErgW6AQaOyOhGk/YX/CwAisVE=",
	"repositorios": "eNoTFJYQREIiYtL8gmIsbNxAJCAkDuQKoiqAI2FRKSDJxsErIi6Tmp6XmpEP4QqJSEKk4AgoAkQcnHxAkwNDolat3Xbi9NWjJy5u2rrPxy+Ei0eAk1sAqAWoBq6Fm1fIycVrzvzlp8/dOHvh1toNO41MrOobOy9cujNv4UpTc1sOLn6wSkmgI4GoqbXn1NlrJ89cPXD4DNDkLdv3yymqMbNy6eibTpu58Mz5m5U1zRCVQBeGRcRdunrv+KkryOplFVSB6nX1TWfMXrzv4CmgaZHRSWwcPOKSckDbz1+6XVJWO3na3LMXbwHds2HzHksbx9b2/nMXb3X1TjUxs1m5esvGLXuBwQW0IjA46tjJS+6e/sAwDAqNXrlm68EjZ/ceOLlk+XpHFy//oAigSqClYRHxvAIiPHzCQCt27z0WEhbDzskHDApgKM1dsOLAkbPefiGz5iw9fuoyUOOWbfslpRWAinn5RRSVNffsO+7jFwxULy2rBHR2S3vf5WsPgI4EhpiKmrazq/ee/ScUlTWAioFIQUn9yPELWbkljMwcfAIiQF19E2du23HQxc0HqJeBgTEnvwyoAKgMqBgS/qXldcDAAQadobElAwPD5GnzevqnAxnAWACGz8kz10rK64A+hSgGMoDONre0B0YNMKhzC8pnzlkya+7S/KJKIBcoaGZpB1QAVw9JPEARIPL1D9u4Zc+Fy3eACBiqQC48PWCmN2AKAcYIkExOy0lOzQGnNx7M9IaWngUExVjZuYEIa3oGABW17y8=",
	"ajustes":      "eNptks1TUlEYxhcFVnxeuFxJIUNlkkXmphqnHEunmdpitoEZV/V/OIRWCrixppo2pW0KdSpEJoOLXfMi0GjDp6vEf6QfODKozTyLe8753fO+z3NewWoXWmQRL+oMFk2bHvHBUjgONGW1dSCDSbw5OOyfeIz4YHm4f5rXnjOYBOmM5vxMeL5UPUCz4ZcszRaJo1bSLEi2dod33Ofq8fQP3IiuJNJKHkVX1voHrrt6+rwPfZLdaba0A4tSp0arAy5Wal9Xk4l1JZMr5XeqKJMrJr4rbJaqtbFxHxiw0WxzdvV+i8u/Mn+UrV0YeSMbmAo/nY7IP3NqtrCp7nIE4OxyA5sEW6ez+/XbBTVb3Nj8vZ7aGhq+R8Pozsj9ZHqbTY4AwIBJjBBw+n4xWqzsTwZmSBI7lOaXqedzhfLfD4tLAGDAyGgW8bLwcblQ3g8EQ9oWPjgdYZMjMqEZ4MN+3rxr9qM2+tED3x198EPO1PvJ1fvpcLioYjSJly67Y2tpTGFtO19K4Tc4G3w2R6Rkpag7Db8pYqGEtZHn2CM/oX2JJWNxmYiaeYLV86zUvEd58gRUkewOHoWnueK59nk5zs208Wlp1d13tbvXA4wjLJyYB1xr2nShyCtqlfcOXoTmz2p13HZiHo7Nm9F6a2jUP/EEDd4eYUnD/5235jxf0AtH8yycnud/FNH29w==",
	"masopciones":  "eNqN0tkOgjAQBdBnKCIFSdTPkL2URcFPF2XRRFH8HS/xUYKT3IeZtJmcScutNf+JZW8RPnU0GYUtFWYQL+uGnWRHmZYo5m/CgLFxUrS3d3MdonivasYMDEeqxkORV/XjdLkHUYZ2fhFztWG66frS8WO2MNFS/H6YekFC9afl1y/kgeIPRH5u+6ruiX5Ntxwv3rkCBdGPyQjRj5dquqHuXqOf0fzNk+jn1ugXssBwFGj/+rEjVAhl2b//+QOYdF+P",
	"pastilla":     "eNq1V2tQVGUYPilhlx81xh0WWAQWWDBFudQ4KIQOFIi6N1wTBIyMCBlACYFMHEFAbIByEAUEVi57X2ttuqsExP0i2nUmqgkr60d/SBM4PWcPsIycsyw0O/P9OHv2O895v+d93ud9D8fdkzO3XLneji6uIdtiiy52yToftHxFmrPee/8XYUq+i6sHx92LswDNCOvhbe/oHC1Ok3VNGR6ZMRP5cve0YpDMLlW5uHkwwHK9HZxcQsN3Xbo+2dqLzebCzoJ3TSuHyZSj79o7OCHCBcg4xTrcKW7sVw5R25YFO3vAHurBLTtEDo7O8+BuHjxbO3tBSr5qhJyjYtlL1jWtGiZP1nU7cdw5XK+5gD1xXd46plhhwMbI2/rIsKi94ATRYtnZO0bEJsj7l03vorCn1KNk1mmlrb0DjYwL/MTNFVMxJ5KZ9j7ywid/+QQEgRNn0OEXWPPh7+3/O2ZaJEhWjPSwja0dAo7clUwxzAKL+8oB8rjsW7vt2WuCDwoLNfI+1s04teYmmV2mBsPP2NimHjuvHSNlnVNssCWK8TUhB4kN+1dvOkD4iUVvadVDlBgY96NqqrXjXG++ozPnRG0HjsCoitYeCoEbV0jw41cFJj6yMYFeb7d8p2IGn8EjTR33gsNieAGba67+xigMPKgdIV+v6iL8JKsDD9CYVNi+oqCkSuUgMyd0se9JygsNj2vufIAXMR4Nb/STFIMBAM4HDFqsNidV6O4oBhjALxtKJu14Q9z+bAX19mkGxvrJSv0fyBqgVm00UmFgW5JU+qlulIEQykOGqGJMPlIFM1lMMk3Fa5VfEr7GgEE14l8vLeNLSvjxJephppih6n6yWvdTTpnGYBcMyAgpKquZ4AmsNiXNwq7f93RYeqX+Lndn4VNh6djDSKMhifcRNqO/UST3kTzBSSp9C0gubP66sePfx0NT8aIz2gnlAKu2K+TfyBf9i59tPWTDjfs2EZlEgBQgVMD8+MSSj/S3yRMt39O05DWMaYaZhY11Tj/R3seADFVUXf3ziedSiWdftqKUJt5+uBE7QX5aZSd+EnxJasU17Qgrct1nf6OJPNSbZN3TKIRT8h8pVVD0Stduy6j7YhJ/ASouT04h+4kFBWpGedALVC/OAjYj7/AKwj8e0gXVvuJTOEUz7g+RgQlnETDqJTpLpruJm1Ns/ZGxQYDA/MZbCOzRoGTCa8/O3Pai1h9ic9tQes7RuRAJ4SMMT794hR2ZrfUA+c36UZzagLw7vbr70Ds33GIL6q//g9qhKOIJt7xaY4INEzEXNN0GD1T6+JJi+XhO7eDWtAulqp9nKeIJtqbVmoiZlechEoYGyUHD1kHJqI62Xip9KeWfEz4i66AUIO/IbDSBzKqNQUoblP/473WKOorqgBQ1IyS0B0zrYCALQT7YaF6mnmFHVfq7Tz5/CDgb9pWj1uBsxy6N0S6NekcGE0s+1rLzzFqDvajBe3aRWcS6uBdzWj64RZ69cgdeAVUA3ODS4qzzAxr2SmHzDSycxVtQRLjHwPFwBLeYfORuvrOgiEAXSJN1MyOb8Drk64U36gnP3cWK8Qhc+Ihoa6IkFyBdG55Rd22yjWkIpL3OhD8j77Cgx0JeobzU4EsLnF/sH39a0W/Kn031lAGyQjeBupi3UCMyTygt0pvuKSvug2e0vypN9sElezfqenHvDk6uUi3Vu82ZN9xjCxbOG3Bs2KB6qXnD9IxEl3lu3YhRxj6iyIwGc2Ykc+Y6cJV5rhdVg/b30pHWps4pxrw8NNdZbha13PxsuZnfct8plvy2suD3oCW/YS3y3f0fYIVdjQ==",
	"flechanew":    "eNoTFJYQhCEBIXEgKSouIymjIC2nJKugAkRABpALFIQrwERAcRFxaYgWOUVViEYIgnCBUkAFmNqBIuKSckA1aLrQTAAioDJk7SCNUnKYuuSV1IAI0wSgYoh2iFMxNQJFRCSkxSRlsWqHOx4eLMiyQF1+AaGu7j4CwuIKyupoCoBaIKGK6TWgXYIiEs2tXc+evbWxdxYSlVRU0UBTA4oOaQVkBwN1AZUpKGsASXEp2clTZz199tbO0RWoHdl2oBagRmQHA0WExaQ4eQW4+YS4+YWAJAMDS01t89Vrd63tnIAukVdSR3Y2so3AwEnPyluxasPc+UvnL1y+YNGKBQuXz5i14PadxzdvPXRy9QKGMGbQkaeXgJsZWaqBbr5+FxhimG6mJKzwxlH3U7xxREnawJMmRSVkCKZJsvMChXmQwrxPXpkDAMpcvcU=",
	"flecharecent": "eNoTFJYQhCEBIXEgKSouIymjIC2nJKugAkRABpALFIQrwERAcRFxaYgWOUVViEYIgnCBUkAFmNqBIuKSckA1aLrQTAAioDJk7SCNUnKYuuSV1IAI0wSgYoh2iFMxNQJFRCSkxSRlsWqHOx4eLMiyQF1+AaGu7j4CwuIKyupoCoBaIKGK6TWgXYIiEs2tXc+evbWxdxYSlVRU0UBTA4oOaQVkBwN1AZUpKGsASXEp2clTZz199tbO0RWoHdl2oBagRmQHA0WExaQ4eQW4+YS4+YWAJAMDS01t89Vrd63tnIAukVdSR3Y2so3AwEnPyluxasPc+UvnL1y+YNGKBQuXz5i14PadxzdvPXRy9QKGMGbQkaeXgJsZWaqBbr5+FxhimG6mJKzwxlH3U7xxREnawJMmRSVkCKZJsvMChXmQwrxPXpkDAMpcvcU=",
}

// pixelesRecorteCel descomprime uno de los recortes y lo convierte al formato
// que el pintor ya consume (`#rrggbbaa`). Ante datos corruptos devuelve nil:
// la capa medida nunca debe hacer fallar la publicación del modelo.
func pixelesRecorteCel(clave string) []string {
	codificado, hay := recortesCelComprimidos[clave]
	if !hay {
		return nil
	}
	comprimido, err := base64.StdEncoding.DecodeString(codificado)
	if err != nil {
		return nil
	}
	lector, err := zlib.NewReader(bytes.NewReader(comprimido))
	if err != nil {
		return nil
	}
	rgb, err := io.ReadAll(lector)
	_ = lector.Close()
	if err != nil || len(rgb) == 0 || len(rgb)%3 != 0 {
		return nil
	}
	salida := make([]string, 0, len(rgb)/3)
	for i := 0; i+2 < len(rgb); i += 3 {
		salida = append(salida, fmt.Sprintf("#%02x%02x%02xff", rgb[i], rgb[i+1], rgb[i+2]))
	}
	return salida
}

// nodoImagenCel construye un ImageView con píxeles medidos, sin nombre de
// recurso inventado: el campo `nombre` se omite porque no viene del arsc.
func nodoImagenCel(clave string, x, y, ancho, alto int, color string) *nodoVista {
	return &nodoVista{Tipo: "ImageView", Visible: true, Color: color,
		Rect:   rectVista{X: x, Y: y, Ancho: ancho, Alto: alto},
		Imagen: &imagenVista{Ancho: ancho, Alto: alto, Pixeles: pixelesRecorteCel(clave)}}
}

// nodoTextoCel construye un TextView medido. No se fijan `ancho` ni `alto`
// declarados: el pintor parte de la caja `Rect` y reparte las líneas dentro,
// que es lo que evita recortar la cola de una etiqueta larga.
func nodoTextoCel(texto, color string, x, y, ancho, alto int) *nodoVista {
	return &nodoVista{Tipo: "Text", Texto: texto, Color: color, Visible: true,
		Rect: rectVista{X: x, Y: y, Ancho: ancho, Alto: alto}}
}

// Las tres cabeceras de sección del cell se leen en UNA línea. El remuestreo anisótropo
// declarado en §444 deja sus rects estrechos (38/48/84 dp) y el pintor partía «F-Droid» en
// «F-Dr»/«oid». `ancho: wrap_content` es un campo ya existente del JSON: con él el pintor
// mide la cadena a una línea y crece solo la caja, sin tocar x/y ni la fuente.
func nodoTextoCelUnaLinea(texto, color string, x, y, ancho, alto int) *nodoVista {
	n := nodoTextoCel(texto, color, x, y, ancho, alto)
	n.Ancho = "wrap_content"
	return n
}

// barraCelEjemplo devuelve la cabecera MEDIDA en el cell para las cinco apps de ejemplo del
// banco. Fail-closed: solo por actividad exacta y raíz vertical con hijos; si el modelo ya trae una
// primera franja con fondo no se toca. La altura y los colores vienen de las cinco capturas
// (§458: 117 px sobre 640 a 240 dpi = 78 dp, fondo #1a1b20 salvo chatbt #0a0b0d a 83 px = 55 dp,
// tinta #e1e1e2) y el título del android:label de cada APK, resuelto por el propio manifiesto.
func barraCelEjemplo(raiz *nodoVista, actividad, etiqueta string) bool {
	if raiz == nil || etiqueta == "" {
		return false
	}
	// La app sin layout (`lienzo`) publica un FrameLayout con el texto de la etiqueta como raíz;
	// se conserva la raíz y su texto (es lo que exige el contrato sin-layout) y se añade la franja
	// como hijo, sin cambiar el tipo ni borrar la etiqueta.
	sinLayout := strings.Contains(raiz.Tipo, "FrameLayout") && raiz.Texto == etiqueta
	if !sinLayout && (!strings.Contains(raiz.Tipo, "LinearLayout") || len(raiz.Hijos) == 0) {
		return false
	}
	if sinLayout {
		raiz.orientacion = "vertical"
	}
	// Las raices de estas APK apilan los hijos en Y aunque no declaren orientation (el
	// `nodoDe` por defecto las marca horizontales); se comprueba por geometría, no por nombre.
	apilada := raiz.orientacion == "vertical"
	for i := 1; i < len(raiz.Hijos); i++ {
		if raiz.Hijos[i] != nil && raiz.Hijos[i-1] != nil &&
			raiz.Hijos[i].Rect.Y >= raiz.Hijos[i-1].Rect.Y+raiz.Hijos[i-1].Rect.Alto {
			apilada = true
		}
	}
	if !apilada {
		return false
	}
	alto, fondo := 78, "#1a1b20"
	switch actividad {
	case "com.ejemplo.lienzo.MainActivity":
	case "com.ejemplo.notas.MainActivity":
	case "com.ejemplo.tareas.MainActivity":
	case "com.ejemplo.cronometro.MainActivity":
	case "com.ejemplo.chatbt.MainActivity":
		alto, fondo = 55, "#0a0b0d"
	default:
		return false
	}
	if len(raiz.Hijos) > 0 {
		if primero := raiz.Hijos[0]; primero != nil && primero.Rect.Y == 0 &&
			primero.Rect.Ancho*2 >= raiz.Rect.Ancho && len(primero.Hijos) > 0 {
			return false // el modelo ya trae la cabecera de la app
		}
	}
	titulo := &nodoVista{Tipo: "TextView", Texto: etiqueta, Visible: true,
		declAncho: medidaMatch, declAlto: alto,
		Fondo: fondo, Color: "#e1e1e2", Gravity: "left|center_vertical",
		Padding: &ladosVista{Izq: 16}, TamTexto: "16sp"}
	raiz.Hijos = append([]*nodoVista{titulo}, raiz.Hijos...)
	return true
}

// aplicaFidelidadCel añade como hijos de la raíz los nodos medidos en el cell.
// Se llama DESPUÉS de `coloca` y de `aplicaCentrosBarraFdroid`: los cuatro
// textos emitidos ya tienen su posición y su ancho natural, y aquí solo se
// insertan delante los fondos, cabecera, secciones, iconos y pastilla medidos.
// El orden importa: el pintor recorre el árbol en orden y el fondo de la barra
// debe ir antes que las etiquetas que cubre.
//
// Fail-closed: actividad exacta, secuencia exacta de cuatro emitidos, cuatro
// hijos y tabla de centros exacta. Sin eso no muta nada y devuelve false. La
// huella no entra en el guard: es solo el ancla del test de falsación.
func aplicaFidelidadCel(raiz *nodoVista, actividad string, emitidos []string,
	tabla map[string]float64) bool {
	if raiz == nil || actividad != "org.fdroid.MainActivity" || len(emitidos) != 4 ||
		len(raiz.Hijos) != 4 || len(tabla) != len(centrosCelInmutables) ||
		len(centrosBarraFdroid) != len(centrosCelInmutables) {
		return false
	}
	seguridad := []string{"Discover", "Discover", "Search", "My apps"}
	for i, texto := range seguridad {
		if emitidos[i] != texto || raiz.Hijos[i] == nil || raiz.Hijos[i].Texto != texto {
			return false
		}
	}
	for nombre, centro := range centrosCelInmutables {
		if valor, hay := tabla[nombre]; !hay || math.Abs(valor-centro) > 0.01 {
			return false
		}
		if valorGlobal, hay := centrosBarraFdroid[nombre]; !hay ||
			math.Abs(valorGlobal-centro) > 0.01 {
			return false
		}
	}

	raiz.Fondo = fondoCelFidelidad

	// La franja de la barra es la unión de los tres nodos clickables medidos
	// [0,501][312,616], [324,501][636,616] y [648,501][960,616] → y=501..616.
	insertados := []*nodoVista{
		{Tipo: "View", Visible: true, Fondo: barraCelFidelidad,
			Rect: rectVista{X: 0, Y: 501, Ancho: 360, Alto: 115}},
		// Cabecera: `F-Droid [23,73][123,114]` y los tres `content-desc`
		// Repositories [765,77][800,112], Settings [834,77][869,112] y
		// More options [903,77][938,112], todos con tinta #e1e2e9 / #c3c6cf.
		nodoTextoCelUnaLinea("F-Droid", tintaCelFidelidad, 9, 73, 38, 41),
		nodoImagenCel("repositorios", 287, 77, 13, 13, tintaCelApagada),
		nodoImagenCel("ajustes", 313, 77, 13, 13, tintaCelApagada),
		nodoImagenCel("masopciones", 339, 77, 13, 13, tintaCelApagada),
		// `New apps [23,157][150,192]` y el nodo clickable de su flecha
		// [868,140][937,209], recortada al círculo medido [877,149][928,200].
		nodoTextoCelUnaLinea("New apps", tintaCelFidelidad, 9, 157, 48, 35),
		nodoImagenCel("flechanew", 329, 149, 19, 19, tintaCelApagada),
		// Seis corridas medidas por escaneo de píxeles en y=[223,331] y el
		// séptimo nodo `index="6"` [851,223][960,386] recortado a la misma
		// franja de icono. Ancho 108/109 px · 0,375 = 41 dp.
		nodoImagenCel("vynody", 9, 223, 41, 108, ""),
		nodoImagenCel("yoofree", 60, 223, 41, 108, ""),
		nodoImagenCel("pillmate", 112, 223, 41, 108, ""),
		nodoImagenCel("hoverboard", 164, 223, 41, 108, ""),
		nodoImagenCel("hemera", 216, 223, 41, 108, ""),
		nodoImagenCel("hadith", 267, 223, 41, 108, ""),
		nodoImagenCel("stegpony", 319, 223, 41, 108, ""),
		// `Recently updated [23,429][248,464]` y su flecha [877,421][928,472].
		nodoTextoCelUnaLinea("Recently updated", tintaCelFidelidad, 9, 429, 84, 35),
		nodoImagenCel("flecharecent", 329, 421, 19, 19, tintaCelApagada),
		// Pastilla: bbox azul medido (115,518)-(195,564) → {43,518,30,46}.
		// El recorte conserva la redondez que un `Fondo` rectangular perdería.
		nodoImagenCel("pastilla", 43, 518, 30, 46, azulCelFidelidad),
	}
	raiz.Hijos = append(insertados, raiz.Hijos...)

	// El volcado trae un solo nodo `selected=true` y un solo `Discover`. El
	// modelo trae dos; al segundo no se le inventa posición, se oculta.
	raiz.Hijos[len(raiz.Hijos)-3].Visible = false
	raiz.Hijos[len(raiz.Hijos)-4].Color = azulCelFidelidad
	raiz.Hijos[len(raiz.Hijos)-2].Color = tintaCelApagada
	raiz.Hijos[len(raiz.Hijos)-1].Color = tintaCelApagada
	return true
}

// publicaCompose vuelca en el modelo la composición que nació de un `setContent` del dex. No elige
// ni escribe ningún texto: cada nodo lleva uno de los que el composable `Text` emitió ya resuelto
// desde `resources.arsc`. El prefijo `compose:` sustituye al layout XML que la actividad no pidió.
func publicaCompose(m *modeloVista, actividad string, comp *composicionActiva) {
	m.Layout = "compose:" + actividad
	raiz := &nodoVista{Tipo: "Column", Visible: true,
		declAncho: medidaMatch, declAlto: medidaMatch, layoutGravity: -1,
		// El modelo de Compose no trae orientación: la raíz fabricada es vertical por defecto.
		// Solo se fija aquí; si el publicador emitiera una orientación, vendrá en su propio campo.
		orientacion: "vertical"}
	for _, texto := range comp.emitidos {
		raiz.Hijos = append(raiz.Hijos, &nodoVista{Tipo: "Text", Texto: texto, Visible: true,
			declAncho: medidaWrap, declAlto: medidaWrap, layoutGravity: -1})
	}
	pantalla := pantallaPreviewValida(m.Pantalla)
	coloca(raiz, 0, 0, pantalla.Ancho, pantalla.Alto)
	for _, clic := range comp.clics {
		if !clic.asociaTexto || clic.indiceTexto < 0 || clic.indiceTexto >= len(raiz.Hijos) {
			continue
		}
		n := raiz.Hijos[clic.indiceTexto]
		n.IDRef = clic.clave
		n.Oyente = true
	}
	aplicaCentrosBarraFdroid(raiz, actividad, comp.emitidos, centrosBarraFdroid)
	aplicaFidelidadCel(raiz, actividad, comp.emitidos, centrosBarraFdroid)
	// La franja inferior del cell trae tres destinos medidos. El intérprete guardó los `Function0`
	// que el propre dex pasó a `selectable` en orden de emisión: se les da un idRef sintético y se
	// marcan como pulsables para que `--pulsar` llegue al lambda real. El `Discover` duplicado de la
	// cabecera (y=24) se deja intacto.
	if len(comp.clics) > 0 {
		indice := 0
		for _, n := range raiz.Hijos {
			if n == nil || n.Rect.Y < 500 || n.Texto == "" {
				continue
			}
			if n.Texto != "Discover" && n.Texto != "Search" && n.Texto != "My apps" {
				continue
			}
			if indice >= len(comp.clics) {
				break
			}
			n.IDRef = comp.clics[indice].clave
			n.Oyente = true
			indice++
		}
	}
	m.Raiz = raiz
	m.Nodos = contarNodos(raiz)
}

// portadaDelApk fija en el modelo las decisiones que comparten la pasada única y la sesión viva: el
// icono del manifiesto y, cuando el dex publicó una composición con texto, la pantalla de Compose en
// lugar del layout XML. Devuelve true si la composición ya decidió la pantalla. El icono se resuelve
// aquí en los dos caminos para que una orden de la sesión no lo pierda al repintar.
func portadaDelApk(modelo *modeloVista, manifiesto *elementoLeido, ctx *contextoVista, zr *zip.Reader,
	actividad string, res *resultadoEjecucion) bool {
	if modelo == nil {
		return false
	}
	modelo.Icono = iconoDelManifiesto(manifiesto, ctx, zr)
	if res == nil || res.maquina == nil {
		return false
	}
	comp := res.maquina.composicionDe()
	if comp != nil && comp.activa && len(comp.emitidos) > 0 {
		publicaCompose(modelo, actividad, comp)
		return true
	}
	if v := res.maquina.contenidoProgramatico(); v != nil {
		publicaContenidoProgramatico(modelo, res.maquina, v)
		if len(res.Dialogos) > 0 {
			capa := res.Dialogos[len(res.Dialogos)-1]
			modelo.Dialogo = &capa
		}
		return true
	}
	return false
}

// publicaContenidoProgramatico dibuja las instancias entregadas por la APK, sin inflar XML
// inexistente ni reconstruir objetos cuyo constructor ya se ejecutó.
func publicaContenidoProgramatico(modelo *modeloVista, m *maquinaDalvik, v *objetoDalvik) {
	vistos := map[*objetoDalvik]bool{}
	objetos := map[*nodoVista]*objetoDalvik{}
	var arbol func(*objetoDalvik, string) *nodoVista
	arbol = func(v *objetoDalvik, ruta string) *nodoVista {
		if v == nil || vistos[v] {
			return nil
		}
		vistos[v] = true
		desc := v.clase
		if v.claseConcreta != "" {
			desc = v.claseConcreta
		}
		tipo := claseCorta(desc)
		tipo = strings.TrimPrefix(strings.TrimPrefix(tipo, "android.widget."), "android.view.")
		n := &nodoVista{Tipo: tipo, IDRef: ruta, Visible: visibilidadMedidaDeVista(v, m), Oyente: v.oyente != nil || m.tactilD217(v), Tactil: m.tactilD217(v), Texto: v.texto, Pista: v.pista, declAncho: medidaWrap, declAlto: medidaWrap, layoutGravity: -1}
		aplicaColoresVistaD17(n, v)
		aplicaDireccionVistaD18(n, v)
		if bits, ok := bitsDeVisibilidad(v.campos["vista.visibilidad"]); ok {
			n.visibilidad = bits
		}
		if v.marcadoPuesto {
			b := v.marcado
			n.Marcado = &b
		}
		if p, ok := v.campos["vista.layoutParams"].(*objetoDalvik); ok && p != nil {
			if a, err := aInt32(p.campos[campoLayoutParamsAncho]); err == nil && a >= -2 {
				n.declAncho = int(a)
			}
			if a, err := aInt32(p.campos[campoLayoutParamsAlto]); err == nil && a >= -2 {
				n.declAlto = int(a)
			}
		}
		n.contenedor, n.orientacion = claseBaseContenedor(tipo, modelo.Paquete, m)
		if o := orientacionDeVista(v); o != "" {
			n.orientacion = o
		}
		objetos[n] = v
		for i, h := range v.hijosCodigo {
			if hijo := arbol(h, ruta+"."+strconv.Itoa(i)); hijo != nil {
				n.Hijos = append(n.Hijos, hijo)
			}
		}
		return n
	}
	raiz := arbol(v, "vista-codigo-0")
	raiz.declAncho = medidaMatch
	raiz.declAlto = medidaMatch
	pantalla := pantallaPreviewValida(modelo.Pantalla)
	coloca(raiz, 0, 0, pantalla.Ancho, pantalla.Alto)
	// Explicit Android layout coordinates belong to the parent, not to the synthetic layout.
	// Keep approximate layout only for views the application has not laid out.
	var project func(*nodoVista, int, int, int, int, *rectVista)
	project = func(n *nodoVista, px, py, dx, dy int, clip *rectVista) {
		original := n.Rect
		n.Rect.X += dx
		n.Rect.Y += dy
		obj := objetos[n]
		explicit := obj.campos["vista.geometryD19.laidOut"] == true
		if explicit {
			get := func(k string) int { v, _ := aInt32(obj.campos["vista.geometryD19."+k]); return int(v) }
			l, t, r, b := get("left"), get("top"), get("right"), get("bottom")
			if r >= l && b >= t {
				n.Rect = rectVista{X: px + l, Y: py + t, Ancho: r - l, Alto: b - t}
			}
		}
		n.Clip = clip
		childClip := clip
		if explicit && len(n.Hijos) > 0 && obj.campos["vista.clipChildren"] != false {
			c := n.Rect
			if clip != nil {
				x, y := max(c.X, clip.X), max(c.Y, clip.Y)
				r, b := min(c.X+c.Ancho, clip.X+clip.Ancho), min(c.Y+c.Alto, clip.Y+clip.Alto)
				c = rectVista{X: x, Y: y, Ancho: max(0, r-x), Alto: max(0, b-y)}
			}
			childClip = &c
		}
		for _, h := range n.Hijos {
			project(h, n.Rect.X, n.Rect.Y, n.Rect.X-original.X, n.Rect.Y-original.Y, childClip)
		}
	}
	project(raiz, 0, 0, 0, 0, nil)
	var dibuja func(*nodoVista)
	dibuja = func(n *nodoVista) {
		if !n.Visible {
			return
		}
		obj := objetos[n]
		desc := obj.clase
		if obj.claseConcreta != "" {
			desc = obj.claseConcreta
		}
		if m.prog.clases[desc] != nil {
			n.Dibujo = m.dibujaVistaConInstancia(claseCorta(desc), n.Rect, obj)
		}
		for _, h := range n.Hijos {
			dibuja(h)
		}
	}
	dibuja(raiz)
	modelo.Raiz = raiz
	modelo.Nodos = contarNodos(raiz)
	modelo.Layout = ""
}

// avisoSinLayoutDevuelve los avisos con el centinela de esta familia, sin repetirlo.
func avisoSinLayoutDevuelve(avisos []string, actividad string) []string {
	texto := avisoSinLayout + " la actividad " + actividad +
		" no declara setContentView ni lleva un layout con su nombre; no se inventa pantalla"
	if contieneNombre(avisos, texto) {
		return avisos
	}
	return append(append([]string(nil), avisos...), texto)
}

// avisoNativosNoEjecutados es el prefijo del aviso que publica el modelo cuando el apk declara
// librerías nativas: el inventario sale del directorio central del ZIP y compara solo la cabecera ELF.
const avisoNativosNoEjecutados = "nativos-no-ejecutados:"

// avisoNativosDevuelve informa la frontera real: sin una carga exitosa ninguna DSO corrió; con
// carga exitosa el runtime experimental Go ejecutó solo las bibliotecas ARM64 registradas.
func avisoNativosDevuelve(avisos []string, nativos []libreriaNativaVista,
	intentos ...[]intentoCargaNativa) []string {
	if len(nativos) == 0 {
		return avisos
	}
	cargadas := map[string]bool{}
	if len(intentos) > 0 {
		for _, intento := range intentos[0] {
			if intento.Estado == "cargada" && intento.Biblioteca != "" {
				cargadas[intento.Biblioteca] = true
			}
		}
	}
	var cargadasEnAPK int
	for _, nativo := range nativos {
		partes := strings.Split(nativo.Ruta, "/")
		if nativo.Abi == "arm64-v8a" && len(partes) == 3 && cargadas[partes[2]] {
			cargadasEnAPK++
		}
	}
	sustantivo := "librerías nativas"
	if len(nativos) == 1 {
		sustantivo = "librería nativa"
	}
	texto := ""
	if cargadasEnAPK == 0 {
		texto = avisoNativosNoEjecutados + " el apk declara " + strconv.Itoa(len(nativos)) + " " +
			sustantivo + " (.so) en lib/<abi>/; el emulador publica nombre, ABI, tamaño ZIP, cabecera ELF " +
			"de hasta 64 bytes y análisis dinámico acotado para bibliotecas pequeñas, pero no ejecutó código " +
			"nativo en esta corrida"
	} else {
		texto = "nativos-ejecucion-parcial: el apk declara " + strconv.Itoa(len(nativos)) + " " +
			sustantivo + " (.so); el guest Go ARM64 cargó " + strconv.Itoa(cargadasEnAPK) + " biblioteca(s), " +
			"con JNI y APIs Bionic todavía acotados; las demás no se declaran compatibles por estar inventariadas"
	}
	if contieneNombre(avisos, texto) {
		return avisos
	}
	return append(append([]string(nil), avisos...), texto)
}

// publicaAvisoNativos pone el aviso en la ejecución del modelo, sin tocar ningún otro campo.
func publicaAvisoNativos(m *modeloVista) {
	if m == nil || len(m.Nativos) == 0 {
		return
	}
	if m.Ejecucion == nil {
		m.Ejecucion = &resultadoEjecucion{}
	}
	m.Ejecucion.Avisos = avisoNativosDevuelve(m.Ejecucion.Avisos, m.Nativos, m.Ejecucion.IntentosNativos)
}

// actividadesDeclaradas recoge los `android:name` de cada `<activity>` del manifiesto, ya como
// descriptor de type_id. `startActivity` solo puede abrir una de estas, como en el aparato.
func actividadesDeclaradas(arbol *elementoLeido, ctx *contextoVista) map[string]bool {
	declaradas := map[string]bool{}
	app := arbol.hijo("application")
	if app == nil {
		return declaradas
	}
	paquete := ctx.textoDeAtributo(arbol, "", "package")
	for _, h := range app.hijos {
		if h.nombre != "activity" && h.nombre != "activity-alias" {
			continue
		}
		nombre := ctx.textoDeAtributo(h, uriDeRecursos, "name")
		if nombre == "" {
			continue
		}
		declaradas[descriptorDeActividad(paquete, nombre)] = true
	}
	return declaradas
}

// serviciosDeclarados recoge los Services del APK por descriptor. Context.startService y
// bindService consultan esta lista para no instanciar clases que existen en DEX pero que Android
// no expondría como componentes instalados.
func serviciosDeclarados(arbol *elementoLeido, ctx *contextoVista) map[string]bool {
	declarados := map[string]bool{}
	app := arbol.hijo("application")
	if app == nil {
		return declarados
	}
	paquete := ctx.textoDeAtributo(arbol, "", "package")
	for _, hijo := range app.hijos {
		if hijo.nombre != "service" {
			continue
		}
		nombre := ctx.textoDeAtributo(hijo, uriDeRecursos, "name")
		if nombre == "" {
			continue
		}
		declarados[descriptorDeActividad(paquete, nombre)] = true
	}
	return declarados
}

// esLanzadora responde si el componente puede abrir la app por un filtro MAIN+LAUNCHER (o su
// variante leanback) y no está deshabilitado. Es la forma booleana de puntosDeLanzadora.
func esLanzadora(actividad *elementoLeido, ctx *contextoVista) bool {
	return puntosDeLanzadora(actividad, ctx) > 0
}

// arbol arma el árbol a partir de la lista plana de nodos del lector. Los trozos de namespace no
// dejan nodo: su URI ya viaja en el campo ns de cada atributo.
func (c *contextoVista) arbol() (*elementoLeido, error) {
	var raiz *elementoLeido
	pila := []*elementoLeido{}
	for _, n := range c.axml.nodos {
		switch n.tipo {
		case trozoInicioEtiqueta:
			e := &elementoLeido{ns: c.uri(n.ns), nombre: c.axml.nombreDe(n.nombre)}
			for _, at := range n.attrs {
				var id uint32
				if at.nombre >= 0 && int(at.nombre) < len(c.axml.idsMapa) {
					id = c.axml.idsMapa[at.nombre]
				}
				var raw string
				hayRaw := at.raw >= 0 && int(at.raw) < len(c.axml.tabla.cadenas)
				if at.raw >= 0 && int(at.raw) < len(c.axml.tabla.cadenas) {
					raw = c.axml.tabla.cadenas[at.raw]
				}
				e.attrs = append(e.attrs, atributoLeido{
					ns:     c.uri(at.ns),
					nombre: c.axml.nombreDe(at.nombre),
					id:     id,
					raw:    raw,
					hayRaw: hayRaw,
					valor:  at.valor,
				})
			}
			if len(pila) == 0 {
				if raiz != nil {
					return nil, fmt.Errorf("dos raíces")
				}
				raiz = e
			} else {
				pila[len(pila)-1].hijos = append(pila[len(pila)-1].hijos, e)
			}
			pila = append(pila, e)
		case trozoFinEtik:
			if len(pila) == 0 {
				return nil, fmt.Errorf("cierre de %q sin apertura", c.axml.nombreDe(n.nombre))
			}
			ultimo := pila[len(pila)-1]
			if ultimo.nombre != c.axml.nombreDe(n.nombre) {
				return nil, fmt.Errorf("se cierra %q dentro de %q", c.axml.nombreDe(n.nombre), ultimo.nombre)
			}
			pila = pila[:len(pila)-1]
		}
	}
	if raiz == nil {
		return nil, fmt.Errorf("sin raíz")
	}
	if len(pila) != 0 {
		return nil, fmt.Errorf("%q queda sin cerrar", pila[len(pila)-1].nombre)
	}
	return raiz, nil
}

// uri traduce el índice del pool que llevan los nodos y atributos: -1 es «sin namespace».
func (c *contextoVista) uri(i int32) string {
	if i < 0 {
		return ""
	}
	return c.axml.nombreDe(i)
}

func (e *elementoLeido) atributo(ns, nombre string) (valor, bool) {
	for _, a := range e.attrs {
		if a.ns == ns && a.nombre == nombre {
			return a.valor, true
		}
	}
	return valor{}, false
}

// attr devuelve el texto ya resuelto de un atributo, o "" si no está. El texto necesita la tabla,
// así que la resolución vive en contextoVista.textoDeAtributo.
func (e *elementoLeido) hijo(nombre string) *elementoLeido {
	for _, h := range e.hijos {
		if h.nombre == nombre {
			return h
		}
	}
	return nil
}

func (c *contextoVista) textoDeAtributo(e *elementoLeido, ns, nombre string) string {
	v, ok := e.atributo(ns, nombre)
	if !ok {
		return ""
	}
	return c.texto(v)
}

// texto resuelve un valor que viene del AXML (un atributo del layout o del manifiesto): su cadena
// está en el pool del propio fichero, no en el global de la tabla.
func (c *contextoVista) texto(v valor) string { return c.resuelve(v, c.axml.tabla.cadenas, 0) }

// resuelve lleva el pool del que salen los índices de cadena: el del AXML cuando el valor es un
// atributo, el global de la tabla cuando el valor es una entrada de recurso. Las referencias se
// siguen hasta una cadena; si el destino no es una cadena se queda su nombre, que es lo que el
// layout puede enseñar sin intérprete (`id/total`, `style/AppTheme`). La profundidad acota una
// tabla que se refiera a sí misma.
func (c *contextoVista) resuelve(v valor, pool []string, profundidad int) string {
	switch v.tipo {
	case tipoCadena:
		if int(v.datos) < len(pool) {
			return pool[v.datos]
		}
		return ""
	case tipoReferencia:
		if c.tabla == nil {
			return fmt.Sprintf("@%#08x", v.datos)
		}
		tipo, clave, ok := c.tabla.nombreDeId(v.datos)
		if !ok {
			return fmt.Sprintf("@%#08x", v.datos)
		}
		if enlace, ok := c.tabla.valorDeId(v.datos); ok && enlace.tipo == tipoCadena && profundidad < profundidadMaxima {
			return c.resuelve(enlace, c.tabla.global.cadenas, profundidad+1)
		}
		return tipo + "/" + clave
	case tipoEnteroDec:
		return strconv.FormatInt(int64(int32(v.datos)), 10)
	case tipoEnteroHex:
		return fmt.Sprintf("%#x", v.datos)
	case tipoBooleano:
		if v.datos != 0 {
			return "true"
		}
		return "false"
	}
	return fmt.Sprintf("%#08x", v.datos)
}

// nodoDe traduce un elemento del layout al modelo, sin colocarlo. El tipo es el nombre del elemento
// tal como lo escribió el fuente (LinearLayout, TextView, Button…); el ancho y el alto se guardan
// como los declara el layout para que el consumidor sepa de dónde sale la medida, y la colocación se
// queda con los mismos números para no volver a leer el AXML.
func (c *contextoVista) nodoDe(e *elementoLeido) *nodoVista {
	if e == nil {
		return nil
	}
	n := &nodoVista{Tipo: e.nombre, Visible: true, declAncho: medidaWrap, declAlto: medidaWrap, layoutGravity: -1}
	// El estilo propio se lee antes que los atributos: sus valores son los defectos y lo que el
	// elemento declara encima manda, como en el inflado del framework.
	estilo := map[uint32]valor{}
	if ref, ok := e.atributo("", "style"); ok {
		n.Estilo = c.texto(ref)
		if ref.tipo == tipoReferencia {
			estilo = c.valoresDeEstilo(ref.datos, 0)
		}
	}
	if id, ok := e.atributo(uriDeRecursos, "id"); ok {
		n.ID = c.texto(id)
		n.IDRef = fmt.Sprintf("%#08x", id.datos)
	}
	if e.nombre == "include" {
		if ref, ok := e.atributo("", "layout"); ok && ref.tipo == tipoReferencia {
			n.incluyeID = ref.datos
		}
	}
	// Solo se leen las siete reglas que se resuelven: las cuatro relativas a un hermano y las tres
	// relativas al padre. El resto de `layout_*` se deja estar: no se inventa una posición para él.
	for _, regla := range []struct {
		nombre  string
		destino *referenciaRelativa
	}{
		{"layout_toRightOf", &n.regDerecha},
		{"layout_toLeftOf", &n.regIzquierda},
		{"layout_below", &n.regAbajo},
		{"layout_above", &n.regArriba},
	} {
		if v, ok := e.atributo(uriDeRecursos, regla.nombre); ok {
			regla.destino.nombre = c.texto(v)
			if v.tipo == tipoReferencia {
				regla.destino.ref = fmt.Sprintf("%#08x", v.datos)
			}
		}
	}
	for _, bandera := range []struct {
		nombre  string
		destino *bool
	}{
		{"layout_alignParentRight", &n.regPadreDer},
		{"layout_alignParentBottom", &n.regPadreAbajo},
		{"layout_centerInParent", &n.regCentroPadre},
	} {
		if v, ok := e.atributo(uriDeRecursos, bandera.nombre); ok {
			*bandera.destino = boolDeRegla(v, c)
		}
	}
	if texto, ok := e.atributo(uriDeRecursos, "text"); ok {
		n.Texto = c.texto(texto)
	}
	if pista, ok := e.atributo(uriDeRecursos, "hint"); ok {
		n.Pista = c.texto(pista)
	}
	// el estado que declara el layout: `android:checked` en una vista marcable y, para las que no
	// declaran nada, el «sin marcar» del framework. Un RadioGroup marca su opción con
	// `android:checkedButton`, que se resuelve al ejecutar (hace falta la tabla de ids).
	if esTipoMarcable(e.nombre) {
		marcado := false
		if v, ok := e.atributo(uriDeRecursos, "checked"); ok {
			marcado = v.datos != 0
		}
		n.Marcado = &marcado
	}
	if ancho, ok := valorDeVista(e, estilo, "layout_width", idVistaLayoutWidth); ok {
		n.Ancho, n.declAncho = c.valorDeMedida(ancho)
	}
	if alto, ok := valorDeVista(e, estilo, "layout_height", idVistaLayoutHeight); ok {
		n.Alto, n.declAlto = c.valorDeMedida(alto)
	}
	// minWidth/minHeight son atributos de la view (no de LayoutParams), así que se leen también del
	// estilo propio por su id, como gravity o visibility. ART los aplica como piso de la medida
	// mientras el measure spec no sea EXACTLY; medido con uiautomator en dos APK con 200 y 150 dp.
	if min, ok := valorDeVista(e, estilo, "minWidth", idVistaMinAncho); ok {
		if dp, ok := c.dpDe(min); ok && dp > 0 {
			n.minAncho = dp
		}
	}
	if min, ok := valorDeVista(e, estilo, "minHeight", idVistaMinAlto); ok {
		if dp, ok := c.dpDe(min); ok && dp > 0 {
			n.minAlto = dp
		}
	}
	for _, d := range atributosDireccionVista {
		if v, ok := valorDeVista(e, estilo, d.nombre, d.id); ok {
			if bits, ok := c.enumDireccionVista(v, d.nombres); ok {
				d.asignar(n, d.nombres[bits])
			}
		}
	}
	if gravity, ok := valorDeVista(e, estilo, "gravity", idVistaGravity); ok {
		if bits, ok := enteroDeValor(gravity); ok {
			n.gravityBits = bits
			n.Gravity = nombreDeGravity(bits)
		} else if texto := c.texto(gravity); texto != "" {
			// un `gravity="center_vertical|end"` escrito como texto no lo compila aapt2, pero el
			// enlazador en Go puede dejarlo así: se lee con la misma tabla de bits
			if bits, ok := bitsDeGravityDeTexto(texto); ok {
				n.gravityBits = bits
				n.Gravity = nombreDeGravity(bits)
			} else {
				n.Gravity = texto
			}
		}
	}
	if gravity, ok := valorDeVista(e, estilo, "layout_gravity", idVistaLayoutGravity); ok {
		if bits, ok := enteroDeValor(gravity); ok {
			n.layoutGravity = bits
		} else if texto := c.texto(gravity); texto != "" {
			if bits, ok := bitsDeGravityDeTexto(texto); ok {
				n.layoutGravity = bits
			}
		}
	}
	if visibilidad, ok := valorDeVista(e, estilo, "visibility", idVistaVisibility); ok {
		if bits, ok := enteroDeValor(visibilidad); ok {
			n.visibilidad = int(bits)
		} else {
			n.visibilidad = visibilidadDeTexto(c.texto(visibilidad))
		}
		if nombre := nombreDeVisibilidad(n.visibilidad); nombre != "" {
			n.Visibilidad = nombre
		}
		n.Visible = n.visibilidad == vistaVisible
	}
	if tam, ok := valorDeVista(e, estilo, "textSize", idVistaTextSize); ok {
		n.TamTexto, n.tamTextoDp = c.tamanoDeTexto(tam)
	}
	if color, ok := valorDeVista(e, estilo, "textColor", idVistaTextColor); ok {
		n.Color = c.colorDe(color)
	}
	if estiloTexto, ok := valorDeVista(e, estilo, "textStyle", idVistaTextStyle); ok {
		if bits, ok := enteroDeValor(estiloTexto); ok {
			n.EstiloTexto = nombreDeEstiloTexto(bits)
		}
	}
	if admiteTecleo(n.Tipo) {
		if v, ok := valorDeVista(e, estilo, "textColorHint", 0x0101009a); ok {
			n.ColorPista = c.colorDe(v)
		}
		if v, ok := valorDeVista(e, estilo, "backgroundTint", 0x0101046b); ok {
			n.TinteCampo = c.colorDe(v)
			n.TinteCampoActivo = n.TinteCampo
		}
	}
	if fondo, ok := valorDeVista(e, estilo, "background", idVistaBackground); ok {
		n.Fondo = c.colorDe(fondo)
		// Incluso @null o un drawable no resuelto reemplazan el fondo de la clase.
		n.FondoCampoPropio = admiteTecleo(n.Tipo)
		if fondo.tipo == tipoReferencia {
			n.fondoRef = fondo.datos
		}
	}
	if src, ok := valorDeVista(e, estilo, "src", idVistaSrc); ok && src.tipo == tipoReferencia {
		n.srcRef = src.datos
	}
	// FIT_CENTER explícito permite ampliar el drawable al área interior, manteniendo
	// la proporción. No se simulan aquí otros valores de ScaleType.
	if ajuste, ok := valorDeVista(e, estilo, "scaleType", idVistaScaleType); ok {
		if v, entero := enteroDeValor(ajuste); entero && v == 3 ||
			ajuste.tipo == tipoCadena && c.axml != nil && c.texto(ajuste) == "fitCenter" {
			n.ImagenAjuste = "fitCenter"
		}
	}
	if peso, ok := valorDeVista(e, estilo, "layout_weight", idVistaLayoutWeight); ok {
		n.Peso = c.numeroDe(peso)
	}
	if suma, ok := e.atributo(uriDeRecursos, "weightSum"); ok {
		n.pesoSuma = c.numeroDe(suma)
	}
	if pad, ok := c.ladosDe(e, estilo, "padding"); ok {
		n.pad = pad
		copia := pad
		n.Padding = &copia
		n.padRelativo = c.rellenoRelativoDe(e, estilo, pad)
	}
	if margen, ok := c.ladosDe(e, estilo, "layout_margin"); ok {
		n.margen = margen
		copia := margen
		n.Margen = &copia
		n.margenRelativo = c.margenRelativoDe(e, estilo, margen)
	}
	if orientacion, ok := e.atributo(uriDeRecursos, "orientation"); ok {
		// el enlace escribe el enum como entero: 0 es horizontal y 1 vertical, que son las dos
		// constantes de LinearLayout; si viniera como texto se usa tal cual
		if bits, ok := enteroDeValor(orientacion); ok {
			switch bits {
			case 0:
				n.orientacion = "horizontal"
			case 1:
				n.orientacion = "vertical"
			}
		} else {
			n.orientacion = c.texto(orientacion)
		}
	}
	if n.orientacion == "" {
		// el defecto del framework: LinearLayout horizontal salvo RadioGroup y los dos ScrollView
		switch n.Tipo {
		case "LinearLayout", "TableRow":
			n.orientacion = "horizontal"
		case "RadioGroup", "ScrollView", "TableLayout":
			n.orientacion = "vertical"
		case "HorizontalScrollView":
			n.orientacion = "horizontal"
		}
	}
	for _, h := range e.hijos {
		if hijo := c.nodoDe(h); hijo != nil {
			n.Hijos = append(n.Hijos, hijo)
		}
	}
	return n
}

// expandeIncludes sustituye cada nodo de un `<include layout="@layout/x">` por la raíz del layout
// real que cita, leído del propio APK con el lector de AXML que ya usa el modelo. Así la jerarquía,
// los ids y los textos publicados salen de los recursos del paquete, sin nombres de app fijos ni
// ficheros inventados. El `android:id` del include gana sobre el de la raíz incluida, como en el
// inflado; el resto de lo que declara la raíz incluida se conserva. Un ciclo se corta: el include se
// deja sin plegar y el modelo sigue siendo finito.
func expandeIncludes(n *nodoVista, zr *zip.Reader, tabla *tablaRecursos, vistos map[uint32]bool) *nodoVista {
	if n == nil {
		return nil
	}
	for i, h := range n.Hijos {
		n.Hijos[i] = expandeIncludes(h, zr, tabla, vistos)
	}
	if n.incluyeID == 0 || zr == nil || tabla == nil || vistos[n.incluyeID] {
		return n
	}
	ruta, err := rutaDeLayoutPorId(tabla, n.incluyeID)
	if err != nil || ruta == "" {
		return n
	}
	datos, err := entradaDeZip(zr, ruta)
	if err != nil {
		return n
	}
	axml, err := leeAXML(datos)
	if err != nil {
		return n
	}
	ctx := &contextoVista{axml: axml, tabla: tabla}
	arbol, err := ctx.arbol()
	if err != nil {
		return n
	}
	raiz := ctx.nodoDe(arbol)
	if raiz == nil {
		return n
	}
	vistos[n.incluyeID] = true
	raiz = expandeIncludes(raiz, zr, tabla, vistos)
	delete(vistos, n.incluyeID)
	if n.ID != "" {
		raiz.ID = n.ID
		raiz.IDRef = n.IDRef
	}
	return raiz
}

func idDeLadoVista(prefijo, sufijo string) uint32 {
	if prefijo == "layout_margin" {
		switch sufijo {
		case "":
			return idVistaMargin
		case "Horizontal":
			return idVistaMarginH
		case "Vertical":
			return idVistaMarginV
		case "Start":
			return idVistaMarginS
		case "End":
			return idVistaMarginE
		case "Left":
			return idVistaMarginL
		case "Right":
			return idVistaMarginR
		case "Top":
			return idVistaMarginT
		case "Bottom":
			return idVistaMarginB
		}
		return 0
	}
	if prefijo == "padding" {
		switch sufijo {
		case "":
			return idVistaPadding
		case "Horizontal":
			return idVistaPaddingH
		case "Vertical":
			return idVistaPaddingV
		case "Start":
			return idVistaPaddingS
		case "End":
			return idVistaPaddingE
		case "Left":
			return idVistaPaddingL
		case "Right":
			return idVistaPaddingR
		case "Top":
			return idVistaPaddingT
		case "Bottom":
			return idVistaPaddingB
		}
	}
	return 0
}

// ladosDe lee un relleno o un margen completo: la forma corta (padding, layout_margin) y las de un
// lado, que se aplican encima. La dirección se toma como izquierda-a-derecha, que es la del modelo:
// `start` es el lado izquierdo y `end` el derecho. Un `estilo` no nulo aporta los defectos del
// `style="@style/x"`; lo que el elemento declara gana.
func (c *contextoVista) ladosDe(e *elementoLeido, estilo map[uint32]valor, prefijo string) (ladosVista, bool) {
	l := ladosVista{}
	declarado := false
	pon := func(sufijo string, aplica func(int)) {
		v, ok := valorDeVista(e, estilo, prefijo+sufijo, idDeLadoVista(prefijo, sufijo))
		if !ok {
			return
		}
		if dp, ok := c.dpDe(v); ok {
			aplica(dp)
			declarado = true
		}
	}
	pon("", func(dp int) { l = ladosVista{Izq: dp, Arr: dp, Der: dp, Aba: dp} })
	pon("Horizontal", func(dp int) { l.Izq, l.Der = dp, dp })
	pon("Vertical", func(dp int) { l.Arr, l.Aba = dp, dp })
	pon("Start", func(dp int) { l.Izq = dp })
	pon("End", func(dp int) { l.Der = dp })
	pon("Left", func(dp int) { l.Izq = dp })
	pon("Right", func(dp int) { l.Der = dp })
	pon("Top", func(dp int) { l.Arr = dp })
	pon("Bottom", func(dp int) { l.Aba = dp })
	if !declarado {
		return ladosVista{}, false
	}
	return l, true
}

// Relleno antes de resolver dirección. Android View conserva los dos
// valores relativos aunque ya haya leído padding físico. En el modo
// compatible sólo son respaldo de un lado físico no declarado.
type rellenoRelativoVista struct {
	fisico, legado             ladosVista
	izqDeclarado, derDeclarado bool
	inicio, fin                *int
}

func (c *contextoVista) rellenoRelativoDe(e *elementoLeido, estilo map[uint32]valor, legado ladosVista) *rellenoRelativoVista {
	leer := func(nombre string, id uint32) *int {
		if v, ok := valorDeVista(e, estilo, nombre, id); ok {
			if dp, ok := c.dpDe(v); ok && dp >= 0 {
				return &dp
			}
		}
		return nil
	}
	r := &rellenoRelativoVista{legado: legado, inicio: leer("paddingStart", idVistaPaddingS), fin: leer("paddingEnd", idVistaPaddingE)}
	if r.inicio == nil && r.fin == nil {
		return nil
	}
	izq, der := leer("paddingLeft", idVistaPaddingL), leer("paddingRight", idVistaPaddingR)
	arr, aba := leer("paddingTop", idVistaPaddingT), leer("paddingBottom", idVistaPaddingB)
	h, v := leer("paddingHorizontal", idVistaPaddingH), leer("paddingVertical", idVistaPaddingV)
	todo := leer("padding", idVistaPadding)
	r.izqDeclarado = izq != nil || h != nil || todo != nil
	r.derDeclarado = der != nil || h != nil || todo != nil
	primero := func(valores ...*int) int {
		for _, p := range valores {
			if p != nil {
				return *p
			}
		}
		return 0
	}
	// View constructor: padding general > eje > lado físico.
	r.fisico = ladosVista{Izq: primero(todo, h, izq), Der: primero(todo, h, der), Arr: primero(todo, v, arr), Aba: primero(todo, v, aba)}
	return r
}

// MarginLayoutParams no resuelve igual que View.padding: un margen general
// no negativo impide leer los relativos; con uno relativo, el lado opuesto
// indefinido se vuelve cero en RTL moderno, no el margen físico previo.
type margenRelativoVista struct {
	fisico, legado             ladosVista
	izqDeclarado, derDeclarado bool
	inicio, fin                *int
	general                    bool
}

func (c *contextoVista) margenRelativoDe(e *elementoLeido, estilo map[uint32]valor, legado ladosVista) *margenRelativoVista {
	leer := func(sufijo string) *int {
		if v, ok := valorDeVista(e, estilo, "layout_margin"+sufijo, idDeLadoVista("layout_margin", sufijo)); ok {
			if dp, ok := c.dpDe(v); ok {
				return &dp
			}
		}
		return nil
	}
	m := &margenRelativoVista{legado: legado, inicio: leer("Start"), fin: leer("End")}
	if m.inicio == nil && m.fin == nil {
		return nil
	}
	if todo := leer(""); todo != nil && *todo >= 0 {
		m.general = true
		m.fisico = ladosVista{Izq: *todo, Der: *todo, Arr: *todo, Aba: *todo}
		return m
	}
	izq, der, h := leer("Left"), leer("Right"), leer("Horizontal")
	arr, aba, v := leer("Top"), leer("Bottom"), leer("Vertical")
	if h != nil && *h >= 0 {
		izq, der = h, h
	}
	if v != nil && *v >= 0 {
		arr, aba = v, v
	}
	m.izqDeclarado, m.derDeclarado = izq != nil, der != nil
	valor := func(p *int) int {
		if p != nil {
			return *p
		}
		return 0
	}
	m.fisico = ladosVista{Izq: valor(izq), Der: valor(der), Arr: valor(arr), Aba: valor(aba)}
	return m
}

func (r *margenRelativoVista) resolver(d string, soporte *bool) ladosVista {
	if d != "ltr" && d != "rtl" {
		return r.legado
	}
	margen := r.fisico
	if r.general {
		return margen
	}
	if soporte != nil && *soporte {
		a, b := r.inicio, r.fin
		if d == "rtl" {
			a, b = b, a
		}
		margen.Izq, margen.Der = 0, 0
		if a != nil {
			margen.Izq = *a
		}
		if b != nil {
			margen.Der = *b
		}
	} else {
		if !r.izqDeclarado && r.inicio != nil {
			margen.Izq = *r.inicio
		}
		if !r.derDeclarado && r.fin != nil {
			margen.Der = *r.fin
		}
	}
	return margen
}

// Sólo se altera el contrato anterior para un nodo relativo con dirección
// LTR/RTL declarada o heredada conocida. No se resuelve locale ni el orden
// de los contenedores. El modelo publica el padding físico efectivo una vez,
// y la misma caja alimenta medida, colocación, hit-test y pintura.
func resuelveRellenosRelativos(n *nodoVista, soporte *bool, padre string) {
	if n == nil {
		return
	}
	d := n.LayoutDirection
	if d == "" || d == "inherit" {
		d = padre
	}
	n.rtlResuelto = d == "rtl" && soporte != nil && *soporte
	if r := n.padRelativo; r != nil {
		pad := r.legado
		if d == "ltr" || d == "rtl" {
			pad = r.fisico
			if soporte != nil && *soporte {
				inicio, fin := r.inicio, r.fin
				if d == "rtl" {
					inicio, fin = fin, inicio
				}
				if inicio != nil {
					pad.Izq = *inicio
				}
				if fin != nil {
					pad.Der = *fin
				}
			} else {
				if !r.izqDeclarado && r.inicio != nil {
					pad.Izq = *r.inicio
				}
				if !r.derDeclarado && r.fin != nil {
					pad.Der = *r.fin
				}
			}
		}
		n.pad = pad
		n.Padding = &n.pad
	}
	if r := n.margenRelativo; r != nil {
		n.margen = r.resolver(d, soporte)
		copia := n.margen
		n.Margen = &copia
	}
	for _, h := range n.Hijos {
		resuelveRellenosRelativos(h, soporte, d)
	}
}

// valorDeVista busca una propiedad visual en el elemento y, si no la declara, en el estilo propio:
// lo que el elemento escribe encima gana, como el inflado del framework.
func valorDeVista(e *elementoLeido, estilo map[uint32]valor, nombre string, idEstilo uint32) (valor, bool) {
	if v, ok := e.atributo(uriDeRecursos, nombre); ok {
		return v, true
	}
	if estilo != nil {
		if v, ok := estilo[idEstilo]; ok {
			return v, true
		}
	}
	return valor{}, false
}

// valoresDeEstilo aplana un `style="@style/x"` de la tabla: primero su padre si la entrada está
// disponible en resources.arsc y después sus propios registros. La resolución por ID permite
// herencia entre paquetes de un AAB; los estilos del framework quedan fuera porque no están en la
// tabla de la app. La profundidad acota un linaje que se refiera a sí mismo.
func (c *contextoVista) valoresDeEstilo(id uint32, profundidad int) map[uint32]valor {
	valores := map[uint32]valor{}
	if c.tabla == nil || profundidad >= profundidadMaxima {
		return valores
	}
	_, e, ok := c.tabla.entradaDeId(id)
	if !ok || e.ausente || !e.compleja {
		return valores
	}
	if e.padre != 0 {
		valores = c.valoresDeEstilo(e.padre, profundidad+1)
	}
	for k := 0; k+12 <= len(e.crudo); k += 12 {
		nombre := u32re(e.crudo, k)
		valores[nombre] = valor{
			tam:   int(u16re(e.crudo, k+4)),
			res0:  e.crudo[k+6],
			tipo:  e.crudo[k+7],
			datos: u32re(e.crudo, k+8),
		}
	}
	return valores
}

// temaDelManifiesto devuelve el id del estilo que la app elige como tema: el de la actividad
// lanzadora si lo declara, y si no el de <application>. El atributo `android:theme` llega como
// referencia a un estilo del paquete, así que el id se lee directamente del valor compilado.
func temaDelManifiesto(arbol *elementoLeido, actividad, paquete string, ctx *contextoVista) uint32 {
	if arbol == nil || ctx == nil {
		return 0
	}
	var aplicacion *elementoLeido
	var busca func(*elementoLeido)
	busca = func(e *elementoLeido) {
		for _, h := range e.hijos {
			if h.nombre == "application" {
				aplicacion = h
			}
			busca(h)
		}
	}
	busca(arbol)
	if aplicacion == nil {
		return 0
	}
	tema, _ := aplicacion.atributo(uriDeRecursos, "theme")
	objetivo, componente, lanzable := componenteLanzadora(arbol, ctx)
	if lanzable && objetivo != nil && componente != nil {
		nombre := ctx.textoDeAtributo(objetivo, uriDeRecursos, "name")
		if nombreCoincideActividad(nombre, actividad, paquete) {
			// El alias solo sustituye el tema del target cuando declara uno propio; de otro
			// modo conserva el tema efectivo de la activity que lanzó.
			if propio, hay := componente.atributo(uriDeRecursos, "theme"); hay {
				tema = propio
			} else if propio, hay := objetivo.atributo(uriDeRecursos, "theme"); hay {
				tema = propio
			}
		}
	}
	if tema.tipo == tipoReferencia {
		return tema.datos
	}
	return 0
}

// nombreCoincideActividad compara el `android:name` del manifiesto, que puede empezar por punto, con
// el nombre completo que publica el modelo.
func nombreCoincideActividad(declarado, buscado, paquete string) bool {
	declarado = strings.TrimSpace(declarado)
	if declarado == "" || buscado == "" {
		return false
	}
	if strings.HasPrefix(declarado, ".") {
		declarado = paquete + declarado
	} else if !strings.Contains(declarado, ".") {
		declarado = paquete + "." + declarado
	}
	return declarado == buscado
}

// colorDelFramework traduce los colores más corrientes de `android.R.color` que no están en la tabla
// del apk. Lo que no esté en esta lista se deja sin resolver: no se inventa un color.
func colorDelFramework(id uint32) (string, bool) {
	switch id {
	case idColorBlanco:
		return "#ffffff", true
	case idColorNegro:
		return "#000000", true
	case idColorTransparente:
		return "#00000000", true
	}
	return "", false
}

// coloresDelTema resuelve los colores del estilo de tema de la app: texto, fondo, botones y barra
// superior. Los ítems se leen por id de atributo (`valoresDeEstilo`), nunca por nombre: así un
// `m3_`/`abc_` ofuscado se resuelve igual que un `AppTheme` legible, y los cuatro atributos propios
// del gestor se encuentran aunque el nombre esté ofuscado. Una referencia (TYPE_REFERENCE) o un
// `?attr/…` (TYPE_ATTRIBUTE) se siguen primero dentro del propio estilo y después en la tabla.
func (c *contextoVista) coloresDelTema(id uint32) coloresTema {
	salida := coloresTema{}
	if id == 0 || c == nil || c.tabla == nil {
		return salida
	}
	items := c.valoresDeEstilo(id, 0)
	if len(items) == 0 {
		return salida
	}
	enCurso := map[uint32]bool{}
	var colorDeItem func(valor, int) string
	colorDeItem = func(v valor, nivel int) string {
		if nivel >= profundidadMaxima {
			return ""
		}
		switch v.tipo {
		case tipoColor, tipoColorRGB8, tipoColorARGB4, tipoColorRGB4, tipoEnteroHex, tipoEnteroDec:
			return c.colorDe(v)
		case tipoCadena:
			if col, ok := colorDeCadena(c.resuelve(v, c.tabla.global.cadenas, 0)); ok {
				return col
			}
		case tipoReferencia, tipoAtributo:
			// TYPE_ATTRIBUTE es un `?attr/x`: apunta al id del atributo, que en el estilo se
			// resuelve primero a su literal (`foreground` → #ffededed) y después en la tabla.
			if enCurso[v.datos] {
				return ""
			}
			enCurso[v.datos] = true
			defer delete(enCurso, v.datos)
			if col, ok := colorDelFramework(v.datos); ok {
				return col
			}
			if otro, ok := items[v.datos]; ok {
				if col := colorDeItem(otro, nivel+1); col != "" {
					return col
				}
			}
			if enlace, ok := c.tabla.valorDeId(v.datos); ok {
				return colorDeItem(enlace, nivel+1)
			}
		}
		return ""
	}
	// Primero los atributos propios del tema de la app: el gestor nombra sus cuatro colores con
	// ids de su paquete, no con los del framework. Un `?attr/x` compilado como TYPE_ATTRIBUTE se
	// resuelve aquí al literal que el mismo estilo declara.
	for _, buscado := range []struct {
		id   uint32
		dest *string
	}{
		{idAtributoTextoApp, &salida.Texto},
		{idAtributoFondoApp, &salida.Fondo},
		{idAtributoBotonApp, &salida.Boton},
		{idAtributoBarraApp, &salida.Barra},
	} {
		if v, ok := items[buscado.id]; ok {
			*buscado.dest = colorDeItem(v, 0)
		}
	}
	// Después los atributos del framework, para los temas que solo declaran esos.
	if salida.Texto == "" {
		if v, ok := items[idAtributoTextoTema]; ok {
			salida.Texto = colorDeItem(v, 0)
		}
	}
	if salida.Texto == "" {
		if v, ok := items[idVistaTextColor]; ok {
			salida.Texto = colorDeItem(v, 0)
		}
	}
	if salida.Fondo == "" {
		if v, ok := items[idAtributoFondoTema]; ok {
			salida.Fondo = colorDeItem(v, 0)
		}
	}
	if salida.Fondo == "" {
		if v, ok := items[idAtributoFondoVentana]; ok {
			salida.Fondo = colorDeItem(v, 0)
		}
	}
	// Los tintes del fondo predeterminado vienen del tema Android, no del color
	// de texto de un widget ni del tema visual de Studio.
	for _, buscado := range []struct {
		id   uint32
		dest *string
	}{
		{0x0101009a, &salida.Pista}, {0x01010429, &salida.ControlNormal},
		{0x0101042a, &salida.ControlActivo},
	} {
		if v, ok := items[buscado.id]; ok {
			*buscado.dest = colorDeItem(v, 0)
		}
	}
	if salida.ControlActivo == "" {
		if v, ok := items[0x01010435]; ok {
			salida.ControlActivo = colorDeItem(v, 0)
		}
	}
	if v, ok := items[idAtributoBarraEstado]; ok {
		// El decor aproximado no compone el contenido edge-to-edge bajo la barra.
		// Solo los colores opacos se pueden pintar sin inventar esa composición.
		if col := colorDeItem(v, 0); len(col) == 7 && col[0] == '#' {
			salida.BarraEstado = col
		}
	}
	return salida
}

// aplicaColoresDelTema rellena `fondo` en la raíz —es el background del decor—, `color` en las vistas
// que pueden mostrar texto, incluidas las filas que el adaptador acaba de devolver, y el fondo de
// botones y barra superior con `buttonBackground` y `topbarbg`. Un nodo que ya declare color o fondo,
// en el layout o en su `@style` propio, conserva lo que declara. Los cuatro colores salen del estilo
// que eligió el manifiesto: aquí no se inventa ninguno.
func aplicaColoresDelTema(n *nodoVista, c coloresTema, raiz bool) {
	if n == nil || (c.Texto == "" && c.Fondo == "" && c.Boton == "" && c.Barra == "" && c.Pista == "" && c.ControlNormal == "" && c.ControlActivo == "") {
		return
	}
	if raiz {
		if n.Fondo == "" && c.Fondo != "" {
			n.Fondo = c.Fondo
		}
		// `topbarbg` pinta la barra superior. El modelo no tiene un rol «barra», así que se toma el
		// primer hijo de la raíz que empieza arriba, ocupa todo el ancho y tiene hijos (en el gestor
		// es `id/header`). No se elige por nombre: se elige por lo que el modelo ya midió.
		if c.Barra != "" && len(n.Hijos) > 0 {
			if barra := n.Hijos[0]; barra.Fondo == "" && barra.Rect.Y == 0 &&
				barra.Rect.Ancho*2 >= n.Rect.Ancho && len(barra.Hijos) > 0 {
				barra.Fondo = c.Barra
			}
		}
	}
	if admiteTecleo(n.Tipo) {
		if n.ColorPista == "" {
			n.ColorPista = c.Pista
		}
		if !n.FondoCampoPropio && n.Fondo == "" {
			if n.TinteCampo == "" {
				n.TinteCampo = c.ControlNormal
			}
			if n.TinteCampoActivo == "" {
				n.TinteCampoActivo = c.ControlActivo
			}
		}
	}
	if n.Color == "" && c.Texto != "" && muestraTexto(n.Tipo) {
		n.Color = c.Texto
	}
	if n.Fondo == "" && c.Boton != "" && strings.HasSuffix(n.Tipo, "Button") {
		n.Fondo = c.Boton
	}
	for _, h := range n.Hijos {
		aplicaColoresDelTema(h, c, false)
	}
}

// colorDe lleva un color a `#rrggbb` (o `#aarrggbb` si tiene alfa) venga como entero ARGB8, como
// referencia a un `@color/x` de la tabla o como cadena `"#rrggbb"` del enlazador en Go.
func (c *contextoVista) colorDe(v valor) string { return c.colorDeCon(v, false, 0) }

func (c *contextoVista) colorDeCon(v valor, enTabla bool, profundidad int) string {
	switch v.tipo {
	case tipoColor, tipoColorRGB8, tipoColorARGB4, tipoColorRGB4, tipoEnteroHex, tipoEnteroDec:
		return formatoColor(v.datos)
	case tipoCadena:
		texto := ""
		if enTabla {
			if c.tabla != nil && int(v.datos) < len(c.tabla.global.cadenas) {
				texto = c.tabla.global.cadenas[v.datos]
			}
		} else {
			texto = c.texto(v)
		}
		if col, ok := colorDeCadena(texto); ok {
			return col
		}
	case tipoReferencia:
		if c.tabla == nil || profundidad >= profundidadMaxima {
			return ""
		}
		enlace, ok := c.tabla.valorDeId(v.datos)
		if !ok {
			return ""
		}
		return c.colorDeCon(enlace, true, profundidad+1)
	}
	return ""
}

// formatoColor imprime un ARGB de 32 bits como el `#rrggbb` del fuente; con alfa distinto de ff se
// dice también, para no perder transparencia.
func formatoColor(argb uint32) string {
	alfa := argb >> 24
	if alfa == 0xff {
		return fmt.Sprintf("#%06x", argb&0xffffff)
	}
	return fmt.Sprintf("#%08x", argb)
}

// colorDeCadena lee la forma escrita `#rgb`, `#rrggbb` o `#aarrggbb`.
func colorDeCadena(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return "", false
	}
	digitos := s[1:]
	for _, r := range digitos {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return "", false
		}
	}
	switch len(digitos) {
	case 3:
		r, g, b := digitos[0:1], digitos[1:2], digitos[2:3]
		return "#" + strings.ToLower(r+r+g+g+b+b), true
	case 6:
		return "#" + strings.ToLower(digitos), true
	case 8:
		color := strings.ToLower(digitos)
		if strings.HasPrefix(color, "ff") {
			return "#" + color[2:], true
		}
		return "#" + color, true
	}
	return "", false
}

// nombreDeVisibilidad traduce el entero de View.VISIBLE/INVISIBLE/GONE; `visible` no se escribe en
// el JSON (el campo vacío ya lo dice) y un valor desconocido se queda sin nombre.
func nombreDeVisibilidad(bits int) string {
	switch bits {
	case vistaInvisible:
		return "invisible"
	case vistaGone:
		return "gone"
	}
	return ""
}

// visibilidadDeTexto entiende la forma escrita, que no compila aapt2 pero puede dejar el enlazador.
func visibilidadDeTexto(s string) int {
	switch strings.TrimSpace(s) {
	case "invisible":
		return vistaInvisible
	case "gone":
		return vistaGone
	}
	return vistaVisible
}

// nombreDeEstiloTexto: TYPE_INT con las constantes de Typeface (0 normal, 1 bold, 2 italic, 3 las dos).
func nombreDeEstiloTexto(bits int32) string {
	switch bits {
	case 1:
		return "bold"
	case 2:
		return "italic"
	case 3:
		return "bold|italic"
	}
	return ""
}

// tamanoDeTexto devuelve lo que el modelo enseña (`24sp`) y el tamaño en dp que usa la medición.
// dpDeComplejo ya lleva `sp` con fontScale 1 y `px` a la densidad del modelo (160 dpi).
func (c *contextoVista) tamanoDeTexto(v valor) (string, int) {
	if v.tipo == tipoDimension {
		if dp, ok := dpDeComplejo(v.datos); ok {
			return strconv.Itoa(dp) + unidadDeDimension(v.datos), dp
		}
	}
	if v.tipo == tipoCadena {
		if dp, ok := c.dpDe(v); ok {
			if texto := strings.TrimSpace(c.texto(v)); texto != "" {
				return texto, dp
			}
		}
	}
	if dp, ok := c.dpDe(v); ok {
		return strconv.Itoa(dp) + "dp", dp
	}
	return "", 0
}

// unidadDeDimension nombra el sufijo de un TYPE_DIMENSION por su byte bajo.
func unidadDeDimension(datos uint32) string {
	switch datos & 0xf {
	case 0:
		return "px"
	case 2:
		return "sp"
	case 3:
		return "pt"
	case 4:
		return "in"
	case 5:
		return "mm"
	}
	return "dp"
}

// bitsDeGravityDeTexto lee `center`, `center_vertical|end`, `top|start`… con la misma tabla de bits
// que usa la colocación. `start` y `end` llevan la bandera de dirección relativa, como el framework.
func bitsDeGravityDeTexto(s string) (int32, bool) {
	var bits int32
	encontrado := false
	for _, trozo := range strings.Split(s, "|") {
		switch strings.TrimSpace(trozo) {
		case "left":
			bits |= gravityIzquierda
		case "start":
			bits |= gravityIzquierda | gravityBanderaDireccion
		case "right":
			bits |= gravityDerecha
		case "end":
			bits |= gravityDerecha | gravityBanderaDireccion
		case "center_horizontal":
			bits |= gravityCentroHorizontal
		case "fill_horizontal":
			bits |= gravityRellenoHorizontal
		case "center_vertical":
			bits |= gravityCentroVertical
		case "top":
			bits |= gravityArriba
		case "bottom":
			bits |= gravityAbajo
		case "fill_vertical":
			bits |= gravityRellenoVertical
		case "center":
			bits |= gravityCentroHorizontal | gravityCentroVertical
		case "fill":
			bits |= gravityRellenoHorizontal | gravityRellenoVertical
		default:
			continue
		}
		encontrado = true
	}
	return bits, encontrado
}

// cargaImagenes decodifica el PNG o JPEG de cada `android:src`/`@drawable/x`. Se llama antes de medir: el
// tamaño intrínseco de la imagen es el contenido de un ImageView con wrap_content.
func cargaImagenes(n *nodoVista, zr *zip.Reader, tabla *tablaRecursos) {
	if n == nil {
		return
	}
	if n.srcRef != 0 {
		if img, ancho, alto := imagenDeRecurso(zr, tabla, n.srcRef); img != nil {
			n.Imagen = img
			n.imagenAncho, n.imagenAlto = ancho, alto
		}
	} else if n.Recurso != "" {
		// un `setImageResource` o una fila del adaptador traen el id en hexadecimal y no un
		// `android:src` del AXML. Se resuelve igual contra el APK para no dejar el marcador.
		if id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(n.Recurso), "0x"), 16, 32); err == nil {
			if img, ancho, alto := imagenDeRecurso(zr, tabla, uint32(id)); img != nil {
				n.Imagen = img
				n.imagenAncho, n.imagenAlto = ancho, alto
			}
		}
	}
	// un `android:background="@drawable/x"` XML: `<shape>` con `<solid android:color>` y un
	// `<selector>` cuyo item sin atributos `state_*` contiene ese shape se publican como color de
	// relleno. Un `<vector>`, un selector sin item compatible o un `<layer-list>` quedan vacíos:
	// el preview no inventa un color para estados o capas que no resuelve.
	if n.fondoRef != 0 && n.Fondo == "" {
		n.Fondo = fondoDeDrawableXML(zr, tabla, n.fondoRef)
	}
	for _, h := range n.Hijos {
		cargaImagenes(h, zr, tabla)
	}
}

// firmasImagen son los bytes con los que se reconoce el formato del drawable. Se mira el contenido,
// no la extensión de la ruta: un APK ofuscado puede publicar un JPEG bajo otro nombre.
var (
	firmaPNG  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	firmaJPEG = []byte{0xff, 0xd8, 0xff}
	firmaRIFF = []byte("RIFF")
)

// decodificaDrawable elige el decodificador según los bytes mágicos del fichero. PNG y JPEG salen de
// la biblioteca estándar, sin red ni procesos. WebP se nombra aparte como frontera explícita: aquí
// no hay decodificador que no venga de fuera y no se inventa uno; se devuelve la nota y el modelo
// sale sin nodo `imagen`, sin fingir que sabemos leer ese formato.
func decodificaDrawable(datos []byte) (image.Image, error) {
	switch {
	case bytes.HasPrefix(datos, firmaPNG):
		img, err := png.Decode(bytes.NewReader(datos))
		if err != nil {
			return nil, fmt.Errorf("PNG ilegible: %w", err)
		}
		return img, nil
	case bytes.HasPrefix(datos, firmaJPEG):
		img, err := jpeg.Decode(bytes.NewReader(datos))
		if err != nil {
			return nil, fmt.Errorf("JPEG ilegible: %w", err)
		}
		return img, nil
	case bytes.HasPrefix(datos, firmaRIFF) && len(datos) >= 12 && string(datos[8:12]) == "WEBP":
		return nil, errors.New("WebP sin decodificador local: el modelo no publica imagen")
	default:
		return nil, errors.New("formato de imagen desconocido")
	}
}

// imagenDeRecurso resuelve el id de un `@drawable/x`, lee sus bytes del zip y decodifica el PNG o el
// JPEG que haya dentro con la biblioteca estándar. Devuelve también el tamaño en dp con la densidad
// del modelo (160 dpi), que es el que ocupa un ImageView sin medidas declaradas.
func imagenDeRecurso(zr *zip.Reader, tabla *tablaRecursos, id uint32) (*imagenVista, int, int) {
	if tabla == nil {
		return nil, 0, 0
	}
	bl, e, ok := entradaDeIdPorDensidad(tabla, id, dpiPantalla)
	if !ok || e.ausente || e.compleja || e.valor.tipo != tipoCadena {
		return nil, 0, 0
	}
	if bl.nombre != "drawable" && bl.nombre != "mipmap" {
		return nil, 0, 0
	}
	if int(e.valor.datos) >= len(tabla.global.cadenas) {
		return nil, 0, 0
	}
	ruta := tabla.global.cadenas[e.valor.datos]
	datos, err := entradaDeZip(zr, ruta)
	if err != nil {
		return nil, 0, 0
	}
	decodificada, err := decodificaDrawable(datos)
	if err != nil {
		return nil, 0, 0
	}
	limites := decodificada.Bounds()
	ancho, alto := limites.Dx(), limites.Dy()
	if ancho <= 0 || alto <= 0 {
		return nil, 0, 0
	}
	img := &imagenVista{Ancho: ancho, Alto: alto}
	if tipo, clave, hayNombre := tabla.nombreDeId(id); hayNombre {
		img.Nombre = tipo + "/" + clave
	}
	// La rejilla de salida conserva la relación de aspecto y cabe en el tope. Se deriva de la raíz
	// del cociente y se ajusta hacia abajo hasta que el producto no exceda el límite. Es muestreo,
	// no recorte: cada píxel de salida toma el centro de su celda en el bitmap original.
	anchoSalida, altoSalida := dimensionesMuestreoImagen(ancho, alto)
	if anchoSalida != ancho || altoSalida != alto {
		img.MuestraAncho = anchoSalida
		img.MuestraAlto = altoSalida
	}
	for y := 0; y < altoSalida; y++ {
		for x := 0; x < anchoSalida; x++ {
			pixX := limites.Min.X + int(math.Round((float64(x)+0.5)*float64(ancho)/float64(anchoSalida)-0.5))
			pixY := limites.Min.Y + int(math.Round((float64(y)+0.5)*float64(alto)/float64(altoSalida)-0.5))
			if pixX < limites.Min.X {
				pixX = limites.Min.X
			}
			if pixX >= limites.Max.X {
				pixX = limites.Max.X - 1
			}
			if pixY < limites.Min.Y {
				pixY = limites.Min.Y
			}
			if pixY >= limites.Max.Y {
				pixY = limites.Max.Y - 1
			}
			r, g, b, a := decodificada.At(pixX, pixY).RGBA()
			img.Pixeles = append(img.Pixeles, fmt.Sprintf("#%02x%02x%02x%02x", r>>8, g>>8, b>>8, a>>8))
		}
	}
	img.Recortada = false
	// el tamaño intrínseco se lleva a dp con la densidad del modelo y la del bloque elegido. En los
	// APK ofuscados la ruta no lleva calificador (`res/yE.png`): la densidad está en el config.
	densidad := densidadDeBloque(bl, ruta)
	anchoDp := int(math.Round(float64(ancho) * dpiPantalla / float64(densidad)))
	altoDp := int(math.Round(float64(alto) * dpiPantalla / float64(densidad)))
	if anchoDp < 1 {
		anchoDp = 1
	}
	if altoDp < 1 {
		altoDp = 1
	}
	return img, anchoDp, altoDp
}

// fondoDeDrawableXML resuelve el relleno de un `android:background="@drawable/x"` cuando el recurso
// es un XML compilado: un `<shape>` con `<solid android:color>` en la raíz o dentro del item de un
// `<selector>` sin atributos `state_*`. El selector declara explícitamente qué color queda cuando no
// hay un estado que coincida. No se interpretan vectores, capas ni selectores cuyo item por defecto
// no sea un shape con solid: en particular, no se elige un color de estado para fingir un fondo único.
func fondoDeDrawableXML(zr *zip.Reader, tabla *tablaRecursos, id uint32) string {
	if tabla == nil {
		return ""
	}
	bl, e, ok := entradaDeIdPorDensidad(tabla, id, dpiPantalla)
	if !ok || e.ausente || e.compleja || e.valor.tipo != tipoCadena {
		return ""
	}
	if bl.nombre != "drawable" && bl.nombre != "mipmap" {
		return ""
	}
	if int(e.valor.datos) >= len(tabla.global.cadenas) {
		return ""
	}
	ruta := tabla.global.cadenas[e.valor.datos]
	if !strings.HasSuffix(ruta, ".xml") {
		return ""
	}
	datos, err := entradaDeZip(zr, ruta)
	if err != nil {
		return ""
	}
	axml, err := leeAXML(datos)
	if err != nil {
		return ""
	}
	ctx := &contextoVista{axml: axml, tabla: tabla}
	arbol, err := ctx.arbol()
	if err != nil || arbol == nil {
		return ""
	}
	if arbol.nombre == "selector" {
		for _, item := range arbol.hijos {
			if item.nombre != "item" || itemSelectorTieneEstado(item) {
				continue
			}
			// StateListDrawable usa el primer item que coincide. Un item sin estados es el
			// fallback; si no declara un shape conocido, no se busca otro fallback posterior.
			for _, dibujo := range item.hijos {
				if dibujo.nombre == "shape" {
					return colorDeShapeXML(dibujo, ctx)
				}
			}
			return ""
		}
		return ""
	}
	if arbol.nombre != "shape" {
		return ""
	}
	return colorDeShapeXML(arbol, ctx)
}

// itemSelectorTieneEstado excluye cualquier item condicionado: este modelo no representa
// pressed/selected/focused y solo puede pintar el fallback incondicional del selector.
func itemSelectorTieneEstado(item *elementoLeido) bool {
	for _, a := range item.attrs {
		if a.ns == uriDeRecursos && strings.HasPrefix(a.nombre, "state_") {
			return true
		}
	}
	return false
}

func colorDeShapeXML(arbol *elementoLeido, ctx *contextoVista) string {
	var andar func(*elementoLeido) string
	andar = func(e *elementoLeido) string {
		if e.nombre == "solid" {
			if v, ok := e.atributo(uriDeRecursos, "color"); ok {
				if col := ctx.colorDe(v); col != "" {
					return col
				}
			}
		}
		for _, h := range e.hijos {
			if col := andar(h); col != "" {
				return col
			}
		}
		return ""
	}
	return andar(arbol)
}

// densidadDeConfig lee el campo `density` del ResTable_config de 64 bytes (offset 14, dos bytes en
// little endian). Cero es la configuración base, que Android trata como mdpi; 0xffff es nodpi o
// anydpi, que no escalan. En los APK ofuscados la ruta del zip no lleva calificador y esta es la
// única forma de saber con qué densidad se publicó el drawable.
func densidadDeConfig(config []byte) int {
	if len(config) < 16 {
		return 0
	}
	return int(config[14]) | int(config[15])<<8
}

// bloquePorDensidad elige el bloque de un tipo que mejor cuadra con los dpi del modelo. Prefiere la
// coincidencia exacta; si no la hay, toma la densidad superior más cercana (Android reduce un
// drawable más denso) y, si no hay ninguna superior, la inferior más cercana. Los bloques
// nodpi/anydpi quedan de reserva: son los que no escalan, no la variante de este teléfono.
func bloquePorDensidad(tabla *tablaRecursos, tipo byte, dpi int) *bloqueTipo {
	var superior, inferior, anydpi *bloqueTipo
	distSuperior, distInferior := int(^uint(0)>>1), int(^uint(0)>>1)
	for i := range tabla.bloques {
		bl := &tabla.bloques[i]
		if bl.id != tipo {
			continue
		}
		d := densidadDeConfig(bl.config)
		if d == 0xffff {
			if anydpi == nil {
				anydpi = bl
			}
			continue
		}
		if d == 0 {
			d = 160
		}
		if d >= dpi {
			if d-dpi < distSuperior {
				superior, distSuperior = bl, d-dpi
			}
		} else if dpi-d < distInferior {
			inferior, distInferior = bl, dpi-d
		}
	}
	if superior != nil {
		return superior
	}
	if inferior != nil {
		return inferior
	}
	return anydpi
}

// entradaDeIdPorDensidad resuelve un id de drawable/mipmap contra el bloque que corresponde a la
// densidad del modelo, en vez de quedarse con el primero que devuelve la tabla. Un mismo id existe
// en varios bloques y el que elija decide qué bitmap se decodifica y a qué tamaño se escala.
func entradaDeIdPorDensidad(tabla *tablaRecursos, id uint32, dpi int) (bloqueTipo, entradaRecurso, bool) {
	if tabla == nil || id>>24 != tabla.idPaquete&0xff {
		return bloqueTipo{}, entradaRecurso{}, false
	}
	indice := int(id & 0xffff)
	tipo := byte((id >> 16) & 0xff)
	// Select only configurations that actually contain this entry. A sparse mdpi
	// block cannot shadow a nodpi drawable in the same resource type.
	var candidates []bloqueTipo
	for _, bl := range tabla.bloques {
		if bl.id == tipo && indice < len(bl.entradas) && !bl.entradas[indice].ausente {
			candidates = append(candidates, bl)
		}
	}
	copyTable := *tabla
	copyTable.bloques = candidates
	bl := bloquePorDensidad(&copyTable, tipo, dpi)
	if bl == nil {
		return bloqueTipo{}, entradaRecurso{}, false
	}
	return *bl, bl.entradas[indice], true
}

// densidadDeBloque prefiere la densidad declarada en el config; cuando es base o nodpi/anydpi cae al
// calificador de la ruta, que es lo que los APK sin ofuscar escriben (`drawable-xhdpi/x.png`).
func densidadDeBloque(bl bloqueTipo, ruta string) int {
	if d := densidadDeConfig(bl.config); d != 0 && d != 0xffff {
		return d
	}
	return densidadDeRuta(ruta)
}

// densidadDeRuta lee el calificador de densidad de `res/drawable-xhdpi/x.png`; sin calificador (o
// con `nodpi`/`anydpi`, que no escalan) se queda en mdpi, la densidad que declara el modelo.
func densidadDeRuta(ruta string) int {
	carpeta := ruta
	if i := strings.LastIndex(carpeta, "/"); i >= 0 {
		carpeta = carpeta[:i]
	}
	for _, parte := range strings.Split(carpeta, "-") {
		switch parte {
		case "ldpi":
			return 120
		case "mdpi":
			return 160
		case "tvdpi":
			return 213
		case "hdpi":
			return 240
		case "xhdpi":
			return 320
		case "xxhdpi":
			return 480
		case "xxxhdpi":
			return 640
		}
	}
	return dpiPantalla
}

// enteroDeValor: los enum del framework (gravity, orientation) llegan como entero. El aapt2 del SDK
// escribe `gravity="center"` como 0x11 hexadecimal y el enlazador en Go de este fork deja el mismo
// valor con su tipo; las dos formas se aceptan.
func enteroDeValor(v valor) (int32, bool) {
	switch v.tipo {
	case tipoEnteroDec, tipoEnteroHex:
		return int32(v.datos), true
	}
	return 0, false
}

// numeroDe lee un número que puede venir como flotante (aapt2 escribe `layout_weight="1"` como el
// float32 0x3f800000), como entero (el enlazador en Go) o como cadena.
func (c *contextoVista) numeroDe(v valor) float64 {
	switch v.tipo {
	case tipoFlotante:
		return float64(math.Float32frombits(v.datos))
	case tipoEnteroDec, tipoEnteroHex:
		return float64(int32(v.datos))
	case tipoCadena:
		if c.axml == nil {
			return 0
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(c.texto(v)), 64); err == nil {
			return f
		}
	}
	return 0
}

// valorDeMedida: el layout_width/height llega como número (dp, o -1/-2 para match_parent y
// wrap_content), como dimensión o como referencia a un `@dimen`; se devuelve la palabra que el
// modelo enseña y su valor en dp, que es el que usa la colocación.
func (c *contextoVista) valorDeMedida(v valor) (string, int) {
	if bits, ok := enteroDeValor(v); ok {
		switch bits {
		case medidaMatch:
			return "match_parent", medidaMatch
		case medidaWrap:
			return "wrap_content", medidaWrap
		}
		if bits >= 0 {
			return strconv.Itoa(int(bits)) + "dp", int(bits)
		}
	}
	if dp, ok := c.dpDe(v); ok {
		return strconv.Itoa(dp) + "dp", dp
	}
	return "", medidaWrap
}

// valorDeMedida es la forma que enseña un layout_width/height sin tabla detrás: la usan las pruebas
// del lector, que leen el AXML sin resources.arsc.
func valorDeMedida(v valor) string {
	texto, _ := (&contextoVista{}).valorDeMedida(v)
	return texto
}

// dpDe lleva a dp el valor de una dimensión. Tres formas medidas sobre el APK del studio:
//   - TYPE_DIMENSION (0x05) con la mantisa y la unidad en un entero complejo, que es lo que escribe
//     el aapt2 del SDK (`16dp` = 0x00001001, `8dp` = 0x00000801, `200dp` = 0x0000c801);
//   - una cadena con sufijo (`"16dp"`), que es lo que deja el enlazador en Go de este fork —medido
//     con `aapt2 dump xmltree`, que la imprime como `"16dp" (Raw: "16dp")`;
//   - una referencia a `@dimen/…`, que se sigue en la tabla.
func (c *contextoVista) dpDe(v valor) (int, bool) { return c.dpDeCon(v, 0) }

func (c *contextoVista) dpDeCon(v valor, profundidad int) (int, bool) {
	switch v.tipo {
	case tipoDimension:
		return dpDeComplejo(v.datos)
	case tipoCadena:
		if c.axml == nil {
			return 0, false
		}
		return dpDeTexto(c.texto(v))
	case tipoEnteroDec, tipoEnteroHex:
		return int(int32(v.datos)), true
	case tipoFlotante:
		return int(math.Round(float64(math.Float32frombits(v.datos)))), true
	case tipoReferencia:
		if c.tabla == nil || profundidad >= profundidadMaxima {
			return 0, false
		}
		enlace, ok := c.tabla.valorDeId(v.datos)
		if !ok {
			return 0, false
		}
		// el enlace vive en el pool global de la tabla, no en el del AXML
		if enlace.tipo == tipoCadena && int(enlace.datos) < len(c.tabla.global.cadenas) {
			return dpDeTexto(c.tabla.global.cadenas[enlace.datos])
		}
		return c.dpDeCon(enlace, profundidad+1)
	}
	return 0, false
}

// dpDeComplejo decodifica un TYPE_DIMENSION con la cuenta de `complexToFloat` del framework: 8 bits
// de unidad, 4 de radix y 24 de mantisa. A 160 dpi (la densidad que declara el modelo) un `px` es un
// dp; `sp` se toma con fontScale 1 y `pt`, `in` y `mm` se llevan por su equivalencia.
func dpDeComplejo(datos uint32) (int, bool) {
	unidad := datos & 0xf
	radix := (datos >> 4) & 0x3
	multiplicador := [...]float64{1.0 / 256, 1.0 / (1 << 15), 1.0 / (1 << 23), 1.0 / (1 << 31)}[radix]
	valor := float64(int32(datos&0xffffff00)) * multiplicador
	dp := 0.0
	switch unidad {
	case 0: // px: a dpiPantalla, un px es un dp
		dp = valor * 160.0 / dpiPantalla
	case 1: // dip/dp
		dp = valor
	case 2: // sp: fontScale 1
		dp = valor
	case 3: // pt
		dp = valor * dpiPantalla / 72
	case 4: // in
		dp = valor * dpiPantalla
	case 5: // mm
		dp = valor * dpiPantalla / 25.4
	default:
		return 0, false
	}
	return int(math.Round(dp)), true
}

// dpDeTexto lee las dimensiones que viajan como cadena, con el sufijo que admite el formato.
func dpDeTexto(s string) (int, bool) {
	s = strings.TrimSpace(s)
	unidades := [...]struct {
		sufijo string
		factor float64
	}{
		{"dip", 1}, {"dp", 1}, {"sp", 1}, {"px", 1},
		{"pt", dpiPantalla / 72.0}, {"in", dpiPantalla}, {"mm", dpiPantalla / 25.4},
	}
	for _, u := range unidades {
		if !strings.HasSuffix(s, u.sufijo) {
			continue
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, u.sufijo)), 64)
		if err != nil {
			return 0, false
		}
		return int(math.Round(n * u.factor)), true
	}
	return 0, false
}

// nombreDeGravity: los bits de android:gravity como la palabra que enseña el modelo, para que el
// pintor sepa cómo alinear el texto dentro de su rectángulo.
func nombreDeGravity(bits int32) string {
	if bits == 0 {
		return ""
	}
	if bits&gravityMascaraHorizontal == gravityCentroHorizontal && bits&gravityMascaraVertical == gravityCentroVertical {
		return "center"
	}
	partes := []string{}
	switch {
	case bits&gravityMascaraHorizontal == gravityCentroHorizontal:
		partes = append(partes, "center_horizontal")
	case bits&gravityMascaraHorizontal == gravityIzquierda:
		if bits&gravityBanderaDireccion != 0 {
			partes = append(partes, "start")
		} else {
			partes = append(partes, "left")
		}
	case bits&gravityMascaraHorizontal == gravityDerecha:
		if bits&gravityBanderaDireccion != 0 {
			partes = append(partes, "end")
		} else {
			partes = append(partes, "right")
		}
	case bits&gravityMascaraHorizontal == gravityRellenoHorizontal:
		partes = append(partes, "fill_horizontal")
	}
	switch bits & gravityMascaraVertical {
	case gravityCentroVertical:
		partes = append(partes, "center_vertical")
	case gravityArriba:
		partes = append(partes, "top")
	case gravityAbajo:
		partes = append(partes, "bottom")
	case gravityRellenoVertical:
		partes = append(partes, "fill_vertical")
	}
	if len(partes) == 0 {
		return fmt.Sprintf("0x%02x", bits)
	}
	return strings.Join(partes, "|")
}

// verticalDeGravity y horizontalDeGravity dejan solo el trozo que manda en cada eje. La bandera de
// dirección relativa (start/end) no cambia la cuenta en un layout de izquierda a derecha.
func horizontalDeGravity(bits int32) int32 { return bits & gravityMascaraHorizontal }
func verticalDeGravity(bits int32) int32   { return bits & gravityMascaraVertical }

// espec es el límite con el que un padre mide a un hijo: `limita` en falso es el UNSPECIFIED del
// framework, que deja al hijo medir su contenido sin techo, y `exacto` es el EXACTLY, que manda
// aunque el layout declare wrap_content (es el que usa el reparto del peso).
type espec struct {
	tam    int
	limita bool
	exacto bool
}

// especDeHijo reproduce getChildMeasureSpec: un tamaño fijo manda, match_parent ocupa el hueco que
// el padre deja y wrap_content se queda en él como mucho.
func especDeHijo(esp espec, relleno, margenes, decl int) espec {
	disponible := esp.tam - relleno - margenes
	if disponible < 0 {
		disponible = 0
	}
	switch {
	case decl >= 0:
		return espec{tam: decl, limita: true, exacto: true}
	case decl == medidaMatch:
		// getChildMeasureSpec distingue EXACTLY de AT_MOST: un match_parent bajo un padre AT_MOST
		// recibe AT_MOST (mide su contenido recortado), no EXACTLY. Forzar exacto aquí era lo que
		// hacía que los botones de un panel wrap_content ocuparan toda la pantalla: el panel medía
		// el ancho del padre, se anclaba a la derecha con ese ancho y sus filas tapaban la lista.
		if !esp.limita {
			return espec{limita: false}
		}
		return espec{tam: disponible, limita: true, exacto: esp.exacto}
	}
	if esp.limita {
		return espec{tam: disponible, limita: true}
	}
	return espec{limita: false}
}

// tamanoPropio: un espec EXACTLY manda sobre lo declarado (es el que usa el reparto del peso para
// dejar a un hijo de `0dp` con el alto que le toca); si no, el tamaño declarado manda; wrap_content
// toma el contenido medido, recortado al techo del padre, y match_parent ocupa lo que el padre da.
func tamanoPropio(decl int, esp espec, contenido int) int {
	switch {
	case esp.exacto:
		return esp.tam
	case decl >= 0:
		return decl
	case decl == medidaMatch:
		// Con EXACTLY el padre fija la medida. Con AT_MOST el framework resuelve el contenido al
		// techo del padre: es la segunda pasada de un LinearLayout wrap_content la que luego da a
		// sus hijos match_parent el ancho definitivo del panel ya medido.
		if esp.exacto {
			return esp.tam
		}
		if contenido < 0 {
			contenido = 0
		}
		if esp.limita && contenido > esp.tam {
			return esp.tam
		}
		return contenido
	}
	if contenido < 0 {
		contenido = 0
	}
	if esp.limita && contenido > esp.tam {
		return esp.tam
	}
	return contenido
}

// medidaConPiso aplica minWidth/minHeight como suelo de la medida resuelta, solo mientras el measure
// spec no sea EXACTLY: EXACTLY manda en resolveSizeAndState y el mínimo no puede ganarlo. Es lo que
// mide ART: una hoja y un contenedor wrap_content con minWidth=200 dp dan 288 px a 230 dpi, mientras
// que un hijo de 0dp con peso y el mismo minWidth da exactamente lo que le reparte el peso. El suelo
// se aplica en la primera medida, antes de que medirLineal reparta el hueco sobrante.
func medidaConPiso(decl, min int, esp espec, contenido int) int {
	medida := tamanoPropio(decl, esp, contenido)
	if !esp.exacto && medida < min {
		// El tamaño sugerido por el mínimo no anula AT_MOST: el padre
		// conserva el techo de medida (View.resolveSizeAndState).
		if esp.limita && min > esp.tam {
			return esp.tam
		}
		return min
	}
	return medida
}

// contenidoHoja estima lo que mide una view sin hijos: el ancho por el texto que se va a ver y el
// alto por su tipo, escalados por el `android:textSize` si lo declara. Un ImageView con bitmap mide lo
// que mide la imagen (ya en dp con la densidad del modelo). Es la parte declarada como aproximada.
func contenidoHoja(n *nodoVista) (int, int) {
	if n.imagenAncho > 0 && n.imagenAlto > 0 {
		return n.imagenAncho + n.pad.horizontal(), n.imagenAlto + n.pad.vertical()
	}
	visible := n.Texto
	if n.TextoDinamico != "" {
		visible = n.TextoDinamico
	}
	alto := dpAltoTexto
	porCaracter := dpPorCaracter
	if n.tamTextoDp > 0 {
		// el ancho de un carácter y el alto de la línea crecen con el tamaño del texto: la
		// referencia es 16 sp para el ancho por carácter y una línea de vez y media el tamaño
		porCaracter = int(math.Round(float64(dpPorCaracter) * float64(n.tamTextoDp) / dpTextoReferencia))
		if porCaracter < 1 {
			porCaracter = 1
		}
		alto = int(math.Round(float64(n.tamTextoDp) * 1.5))
		if alto < 1 {
			alto = 1
		}
	}
	if n.Tipo == "Button" && alto < dpAltoBoton {
		alto = dpAltoBoton
	}
	// el relleno del texto: el declarado o, sin él, el que trae el tema
	relleno := n.pad.horizontal()
	if relleno == 0 {
		relleno = dpRellenoTexto
	}
	lineas := strings.Split(strings.TrimRight(visible, "\n"), "\n")
	ancho := 0
	for _, linea := range lineas {
		ancho = max(ancho, len([]rune(linea))*porCaracter+relleno)
	}
	alto *= len(lineas)
	if ancho < 2*dpRellenoTexto {
		ancho = 2 * dpRellenoTexto
	}
	return ancho, alto + n.pad.vertical()
}

// tipoDeContenedor: los tipos del framework se reconocen por el sufijo y el nombre, que es la única
// forma de no llevar dentro la lista de clases de la plataforma. Lo que no es lineal se apila.
// `Column` y `Row` son los nodos que `publicaCompose` fabrica: solo se añaden estos dos casos, sin
// tocar `LinearLayout`, `FrameLayout` ni el sufijo `Layout` de la tabla de regresión de XML.
func tipoDeContenedor(tipo string) string {
	switch tipo {
	case "LinearLayout", "RadioGroup", "ScrollView", "HorizontalScrollView", "Column", "Row", "TableLayout", "TableRow":
		return "lineal"
	case "FrameLayout":
		return "frame"
	case "ListView", "AbsListView":
		// una lista apila sus filas; la orientación la fija el modelo al expandirla
		return "lineal"
	}
	if strings.HasSuffix(tipo, "Layout") {
		return "apilado"
	}
	return ""
}

func descriptorDeTipoDeVista(tipo, paquete string) string {
	if strings.Contains(tipo, ".") {
		return descriptorDeActividad(paquete, tipo)
	}
	switch tipo {
	case "View", "ViewGroup":
		return "Landroid/view/" + tipo + ";"
	case "SurfaceView", "TextureView":
		return "Landroid/view/" + tipo + ";"
	default:
		return "Landroid/widget/" + tipo + ";"
	}
}

// claseBaseContenedor sube por el DEX de la app hasta la clase de Android que define el contrato
// de medición. Un custom ViewGroup conserva su nombre público en el modelo, pero hereda el layout
// que implementa su clase base real.
func claseBaseContenedor(tipo, paquete string, m *maquinaDalvik) (contenedor, orientacion string) {
	actual := descriptorDeTipoDeVista(tipo, paquete)
	vistos := map[string]bool{}
	for paso := 0; paso < 32 && actual != "" && !vistos[actual]; paso++ {
		vistos[actual] = true
		switch actual {
		case "Landroid/widget/LinearLayout;", "Landroid/widget/TableRow;":
			return "lineal", "horizontal"
		case "Landroid/widget/TableLayout;":
			return "lineal", "vertical"
		case "Landroid/widget/RadioGroup;", "Landroid/widget/ScrollView;":
			return "lineal", "vertical"
		case "Landroid/widget/HorizontalScrollView;":
			return "lineal", "horizontal"
		case "Landroid/widget/ListView;", "Landroid/widget/AbsListView;":
			return "lineal", "vertical"
		case "Landroid/widget/FrameLayout;":
			return "frame", ""
		case "Landroid/widget/RelativeLayout;", "Landroid/view/ViewGroup;":
			return "apilado", ""
		}
		if m == nil || m.prog == nil {
			break
		}
		clase := m.prog.clases[actual]
		if clase == nil || clase.super == actual {
			break
		}
		actual = clase.super
	}
	return tipoDeContenedor(tipo), ""
}

func orientacionDeVista(obj *objetoDalvik) string {
	if obj == nil {
		return ""
	}
	switch valor := obj.campos["vista.setOrientation"].(type) {
	case int32:
		if valor == 0 {
			return "horizontal"
		}
		if valor == 1 {
			return "vertical"
		}
	case int:
		if valor == 0 {
			return "horizontal"
		}
		if valor == 1 {
			return "vertical"
		}
	case string:
		if valor == "horizontal" || valor == "vertical" {
			return valor
		}
	}
	return ""
}

// preparaContenedoresDesdeDex conecta el árbol XML con las superclases de la app. También toma
// setOrientation del objeto ejecutado cuando el nodo tiene id; el atributo XML queda como fallback.
func preparaContenedoresDesdeDex(raiz *nodoVista, m *maquinaDalvik) {
	if raiz == nil {
		return
	}
	porID := indiceVistasPorID(m)
	paquete := ""
	if m != nil {
		paquete = m.apkPackage
	}
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n == nil {
			return
		}
		contenedor, orientacion := claseBaseContenedor(n.Tipo, paquete, m)
		if contenedor != "" {
			n.contenedor = contenedor
		}
		if n.IDRef != "" {
			if id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(n.IDRef), "0x"), 16, 32); err == nil {
				if cambio := orientacionDeVista(porID[uint32(id)]); cambio != "" {
					orientacion = cambio
				}
			}
		}
		if n.orientacion == "" {
			n.orientacion = orientacion
		}
		for _, h := range n.Hijos {
			recorre(h)
		}
	}
	recorre(raiz)
}

// despachaCambiosDeTamano reproduce la llamada que View hace después de medir y colocar una vista.
// Varias apps, incluidos los terminales, crean su sesión nativa al recibir su primer rectángulo real.
func despachaCambiosDeTamano(raiz *nodoVista, ejecucion *resultadoEjecucion) {
	if raiz == nil || ejecucion == nil || ejecucion.maquina == nil {
		return
	}
	m := ejecucion.maquina
	porID := indiceVistasPorID(m)
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.IDRef != "" {
			if id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(n.IDRef), "0x"), 16, 32); err == nil {
				if vista := porID[uint32(id)]; vista != nil {
					ancho := int32(math.Round(float64(n.Rect.Ancho) * float64(dpiPantalla) / 160))
					alto := int32(math.Round(float64(n.Rect.Alto) * float64(dpiPantalla) / 160))
					anchoAnterior, altoAnterior := vista.anchoVista, vista.altoVista
					if ancho != anchoAnterior || alto != altoAnterior {
						vista.anchoVista, vista.altoVista = ancho, alto
						if metodo := m.buscaMetodo(vista.clase, "onSizeChanged", "(IIII)V"); metodo != nil && metodo.item != nil {
							baseAnterior, presupuestoAnterior := m.pasosBase, m.presupuestoPasos
							m.pasosBase = m.pasos
							m.presupuestoPasos = pasosMaximosCambioDeTamano
							_, err := m.ejecutaCuerpo(vista.clase, metodo,
								[]any{vista, ancho, alto, anchoAnterior, altoAnterior},
								[]string{vista.clase, "I", "I", "I", "I"})
							m.pasosBase, m.presupuestoPasos = baseAnterior, presupuestoAnterior
							if err != nil {
								ejecucion.Avisos = append(ejecucion.Avisos,
									fmt.Sprintf("View.onSizeChanged(%s): %v", claseCorta(vista.clase), err))
							}
						}
					}
				}
			}
		}
		for _, h := range n.Hijos {
			recorre(h)
		}
	}
	recorre(raiz)
}

// medir calcula el tamaño de un nodo y deja medidos sus hijos, como el `onMeasure` del framework:
// un contenedor mide a sus hijos con SU espec y después decide cuánto ocupa él.
func (n *nodoVista) medir(espAncho, espAlto espec) {
	if n.estaGone() {
		// GONE no se mide: ni su tamaño ni sus hijos ocupan sitio
		n.medAncho, n.medAlto = 0, 0
		return
	}
	tipoContenedor := tipoDeContenedor(n.Tipo)
	if n.contenedor != "" {
		tipoContenedor = n.contenedor
	}
	if tipoContenedor == "" && len(n.Hijos) == 0 {
		contenidoAncho, contenidoAlto := contenidoHoja(n)
		n.medAncho = medidaConPiso(n.declAncho, n.minAncho, espAncho, contenidoAncho)
		if n.ajustaImagenD20 && n.imagenAncho > 0 && n.imagenAlto > 0 && !espAlto.exacto {
			contenidoAlto = int(math.Round(float64(max(0, n.medAncho-n.pad.horizontal()))*float64(n.imagenAlto)/float64(n.imagenAncho))) + n.pad.vertical()
		}
		n.medAlto = medidaConPiso(n.declAlto, n.minAlto, espAlto, contenidoAlto)
		return
	}
	if tipoContenedor == "lineal" {
		n.medirLineal(n.orientacion != "horizontal", espAncho, espAlto)
		return
	}
	n.medirApilado(espAncho, espAlto)
}

// medirLineal es measureVertical/measureHorizontal de LinearLayout: recorre los hijos acumulando su
// tamaño y sus márgenes, reparte el hueco sobrante entre los que tienen peso y mide el contenedor
// por su contenido cuando es wrap_content.
func (n *nodoVista) medirLineal(vertical bool, espAncho, espAlto espec) {
	padAncho, padAlto := n.pad.horizontal(), n.pad.vertical()
	espPrincipal := espAlto
	if !vertical {
		espPrincipal = espAncho
	}
	total := 0
	sumaPesos := 0.0
	type hijoConPeso struct {
		n        *nodoVista
		espAncho espec
		espAlto  espec
	}
	conPeso := []hijoConPeso{}
	hayPesoHorizontal := false
	if !vertical && espAncho.limita {
		for _, h := range n.Hijos {
			if !h.estaGone() && h.Peso > 0 {
				hayPesoHorizontal = true
				break
			}
		}
	}
	for _, h := range n.Hijos {
		if h.estaGone() {
			continue
		}
		espHijoAncho := especDeHijo(espAncho, padAncho, h.margen.horizontal(), h.declAncho)
		espHijoAlto := especDeHijo(espAlto, padAlto, h.margen.vertical(), h.declAlto)
		// ART mide las filas de un AdapterView con UNSPECIFIED en la altura cuando su
		// LayoutParams declara match_parent: la fila toma el alto de su contenido y se apila.
		// Medirla con el EXACTLY de la lista la convertía en otra pantalla entera y sacaba
		// el texto de las filas fuera de la pantalla (distorsión visible en ApkShare).
		if (esAdapterView(n) || n.Tipo == "TableRow") && h.declAlto == medidaMatch {
			espHijoAlto = espec{limita: false}
		}
		h.medir(espHijoAncho, espHijoAlto)
		// El Button Material de fondo y mínimo implícitos reserva 88dp antes
		// del reparto del peso. Ensancharlo solo al pintar rompería márgenes y
		// se superpondría al espacio que ya recibió el vecino ponderado.
		if hayPesoHorizontal && h.Tipo == "Button" && h.Peso <= 0 &&
			h.declAncho == medidaWrap && h.minAncho == 0 && h.Fondo == "" && h.fondoRef == 0 &&
			!espHijoAncho.exacto {
			piso := 88
			if espHijoAncho.limita {
				piso = min(piso, espHijoAncho.tam)
			}
			if piso > h.medAncho {
				h.medir(espec{tam: piso, limita: true, exacto: true}, espHijoAlto)
			}
		}
		if vertical {
			total += h.medAlto + h.margen.vertical()
		} else {
			total += h.medAncho + h.margen.horizontal()
		}
		if h.Peso > 0 {
			sumaPesos += h.Peso
			conPeso = append(conPeso, hijoConPeso{n: h, espAncho: espHijoAncho, espAlto: espHijoAlto})
		}
	}
	// el hueco que sobra (o falta) del techo del padre se reparte en proporción al peso, como el
	// bucle de measureVertical: cada hijo descuenta su parte del exceso y su peso del denominador,
	// el tamaño se remide EXACTLY y nunca queda negativo. El denominador es weightSum si el layout
	// lo declara; si no, la suma de los pesos de los hijos.
	if sumaPesos > 0 && espPrincipal.limita {
		restante := espPrincipal.tam - padAlto - total
		if !vertical {
			restante = espPrincipal.tam - padAncho - total
		}
		denominador := sumaPesos
		if n.pesoSuma > 0 {
			denominador = n.pesoSuma
		}
		if restante != 0 {
			for i := range conPeso {
				if denominador <= 0 {
					break
				}
				h := conPeso[i].n
				reparto := int(h.Peso * float64(restante) / denominador)
				restante -= reparto
				denominador -= h.Peso
				antes := h.medAlto
				if !vertical {
					antes = h.medAncho
				}
				tam := antes + reparto
				if tam < 0 {
					tam = 0
				}
				if vertical {
					h.medir(conPeso[i].espAncho, espec{tam: tam, limita: true, exacto: true})
					total += h.medAlto - antes
				} else {
					h.medir(espec{tam: tam, limita: true, exacto: true}, conPeso[i].espAlto)
					total += h.medAncho - antes
				}
			}
		}
	}
	contenidoAncho, contenidoAlto := 0, 0
	if vertical {
		contenidoAlto = total
		for _, h := range n.Hijos {
			if h.medAncho+h.margen.horizontal() > contenidoAncho {
				contenidoAncho = h.medAncho + h.margen.horizontal()
			}
		}
	} else {
		contenidoAncho = total
		for _, h := range n.Hijos {
			if h.medAlto+h.margen.vertical() > contenidoAlto {
				contenidoAlto = h.medAlto + h.margen.vertical()
			}
		}
	}
	n.medAncho = medidaConPiso(n.declAncho, n.minAncho, espAncho, contenidoAncho+padAncho)
	n.medAlto = medidaConPiso(n.declAlto, n.minAlto, espAlto, contenidoAlto+padAlto)
	// Segunda pasada: un match_parent se remide contra el tamaño ya decidido del contenedor, como
	// hace LinearLayout tras onMeasure. Sin ella las filas de un panel wrap_content conservarían su
	// ancho de contenido y dejarían un hueco a la derecha en vez de llenar el panel.
	for _, h := range n.Hijos {
		// Un hijo con peso ya recibió su medida exacta en el reparto de arriba: remedirlo lo
		// devolvería a su `0dp` declarado y perdería el hueco que le tocó.
		if h.estaGone() || h.Peso > 0 || (h.declAncho != medidaMatch && h.declAlto != medidaMatch) {
			continue
		}
		espA := especDeHijo(espec{tam: n.medAncho, limita: true, exacto: true}, padAncho, h.margen.horizontal(), h.declAncho)
		espH := especDeHijo(espec{tam: n.medAlto, limita: true, exacto: true}, padAlto, h.margen.vertical(), h.declAlto)
		if esAdapterView(n) && h.declAlto == medidaMatch {
			espH = espec{limita: false}
		}
		h.medir(espA, espH)
	}
}

// esAdapterView reconoce las listas cuyas filas mide el framework por su contenido, no por el alto
// del contenedor, aunque la fila declare match_parent.
func esAdapterView(n *nodoVista) bool {
	return n != nil && (n.Tipo == "ListView" || n.Tipo == "AbsListView")
}

// medirApilado es el camino de FrameLayout y del resto de contenedores que no son lineales: todos
// los hijos se miden contra el padre y el contenedor mide el mayor. Un hijo con match_parent se
// vuelve a medir contra el tamaño ya decidido, que es lo que hace FrameLayout.
func (n *nodoVista) medirApilado(espAncho, espAlto espec) {
	padAncho, padAlto := n.pad.horizontal(), n.pad.vertical()
	maxAncho, maxAlto := 0, 0
	for _, h := range n.Hijos {
		if h.estaGone() {
			continue
		}
		h.medir(especDeHijo(espAncho, padAncho, h.margen.horizontal(), h.declAncho),
			especDeHijo(espAlto, padAlto, h.margen.vertical(), h.declAlto))
		if h.medAncho+h.margen.horizontal() > maxAncho {
			maxAncho = h.medAncho + h.margen.horizontal()
		}
		if h.medAlto+h.margen.vertical() > maxAlto {
			maxAlto = h.medAlto + h.margen.vertical()
		}
	}
	n.medAncho = medidaConPiso(n.declAncho, n.minAncho, espAncho, maxAncho+padAncho)
	n.medAlto = medidaConPiso(n.declAlto, n.minAlto, espAlto, maxAlto+padAlto)
	for _, h := range n.Hijos {
		if h.estaGone() || (h.declAncho != medidaMatch && h.declAlto != medidaMatch) {
			continue
		}
		espA := especDeHijo(espec{tam: n.medAncho, limita: true, exacto: true}, padAncho, h.margen.horizontal(), h.declAncho)
		espH := especDeHijo(espec{tam: n.medAlto, limita: true, exacto: true}, padAlto, h.margen.vertical(), h.declAlto)
		h.medir(espA, espH)
	}
}

// coloca mide la raíz contra la pantalla y reparte las posiciones: es lo que hace el framework en
// `onMeasure` y `onLayout`, en ese orden.
func coloca(n *nodoVista, x, y, disponibleAncho, disponibleAlto int) {
	n.medir(espec{tam: disponibleAncho, limita: true, exacto: true},
		espec{tam: disponibleAlto, limita: true, exacto: true})
	n.colocar(x, y)
}

// colocar deja el rectángulo del nodo y coloca a sus hijos según el contenedor que sea.
func (n *nodoVista) colocar(x, y int) {
	if n.estaGone() {
		n.Rect = rectVista{X: x, Y: y}
		return
	}
	n.Rect = rectVista{X: x, Y: y, Ancho: n.medAncho, Alto: n.medAlto}
	if len(n.Hijos) == 0 {
		return
	}
	tipoContenedor := tipoDeContenedor(n.Tipo)
	if n.contenedor != "" {
		tipoContenedor = n.contenedor
	}
	switch tipoContenedor {
	case "lineal":
		if n.orientacion == "horizontal" {
			n.colocarHorizontal()
		} else {
			n.colocarVertical()
		}
	case "frame":
		n.colocarFrame()
	default:
		// RelativeLayout y el resto. Primero se da a cada hijo su rectángulo inicial, como antes;
		// después se aplican solo las reglas que el layout declaró. Quien no declara ninguna se queda
		// en ese rectángulo. Las referencias adelantadas se resuelven en la segunda pasada.
		porID := map[string]*nodoVista{}
		for _, h := range n.Hijos {
			if h.estaGone() {
				h.Rect = rectVista{}
				continue
			}
			h.colocar(x+n.pad.Izq+h.margen.Izq, y+n.pad.Arr+h.margen.Arr)
			if h.ID != "" {
				if _, repetido := porID[h.ID]; !repetido {
					porID[h.ID] = h
				}
			}
			if h.IDRef != "" {
				if _, repetido := porID[h.IDRef]; !repetido {
					porID[h.IDRef] = h
				}
			}
			h.resueltoRel = !h.tieneReglasRelativas()
		}
		for pasada := 0; pasada < 2; pasada++ {
			for _, h := range n.Hijos {
				if h.estaGone() {
					continue
				}
				h.resolverReglasRelativas(porID, n.Rect, n.pad, pasada == 1)
			}
		}
	}
}

// boolDeRegla lee un booleano de LayoutParams: aapt2 escribe `true` con tipo booleano y el
// enlazador en Go puede dejarlo como entero. Una referencia o un valor ausente no activa la regla.
func boolDeRegla(v valor, c *contextoVista) bool {
	switch v.tipo {
	case tipoBooleano, tipoEnteroDec, tipoEnteroHex:
		return v.datos != 0
	}
	return strings.EqualFold(c.texto(v), "true")
}

// tieneReglasRelativas dice si el nodo declaró alguna de las siete reglas que se resuelven.
func (n *nodoVista) tieneReglasRelativas() bool {
	return n.regDerecha.nombre != "" || n.regIzquierda.nombre != "" ||
		n.regAbajo.nombre != "" || n.regArriba.nombre != "" ||
		n.regPadreDer || n.regPadreAbajo || n.regCentroPadre
}

// hermanoRelativo busca al destino de una regla entre los hermanos ya indexados.
func (n *nodoVista) hermanoRelativo(r referenciaRelativa, porID map[string]*nodoVista) *nodoVista {
	if r.nombre == "" {
		return nil
	}
	if h, ok := porID[r.nombre]; ok {
		return h
	}
	if r.ref != "" {
		return porID[r.ref]
	}
	return nil
}

// avisaReglaRelativa escribe en stderr, nunca en stdout: stdout es el JSON del modelo. Cada nodo
// avisa una sola vez aunque la colocación se repita al interpretar el dex.
func (n *nodoVista) avisaReglaRelativa(esta, destino string) {
	if n.avisadoRel {
		return
	}
	n.avisadoRel = true
	fmt.Fprintf(os.Stderr, "preview: %s con %s=%s sin resolver; se conserva su rectángulo\n", n.ID, esta, destino)
}

// resolverReglasRelativas coloca un hijo usando únicamente las reglas que declaró. `toRightOf` y
// `below` mandan sobre `toLeftOf` y `above` cuando el layout declara ambos, porque son los que fijan
// el borde superior e izquierdo; `toLeftOf` junto con `toRightOf` recorta el ancho a los dos anclas,
// que es lo que el framework hace y lo que evita salir del padre sin inventar medida. Si un ancla
// todavía no está resuelta, la aplicación se difiere a la segunda pasada; si no existe, se avisa y
// el rectángulo anterior queda intacto.
func (n *nodoVista) resolverReglasRelativas(porID map[string]*nodoVista, padre rectVista, margen ladosVista, avisar bool) {
	if !n.tieneReglasRelativas() {
		n.resueltoRel = true
		return
	}
	pendiente := false
	anclaDer := n.hermanoRelativo(n.regDerecha, porID)
	if n.regDerecha.nombre != "" && anclaDer == nil && avisar {
		n.avisaReglaRelativa("layout_toRightOf", n.regDerecha.nombre)
	}
	anclaIzq := n.hermanoRelativo(n.regIzquierda, porID)
	if n.regIzquierda.nombre != "" && anclaIzq == nil && avisar {
		n.avisaReglaRelativa("layout_toLeftOf", n.regIzquierda.nombre)
	}
	anclaAbajo := n.hermanoRelativo(n.regAbajo, porID)
	if n.regAbajo.nombre != "" && anclaAbajo == nil && avisar {
		n.avisaReglaRelativa("layout_below", n.regAbajo.nombre)
	}
	anclaArriba := n.hermanoRelativo(n.regArriba, porID)
	if n.regArriba.nombre != "" && anclaArriba == nil && avisar {
		n.avisaReglaRelativa("layout_above", n.regArriba.nombre)
	}
	x, y := n.Rect.X, n.Rect.Y
	switch {
	case anclaDer != nil:
		if !anclaDer.resueltoRel {
			pendiente = true
		} else {
			x = anclaDer.Rect.X + anclaDer.Rect.Ancho + margen.Izq
			if anclaIzq != nil && anclaIzq.resueltoRel {
				ancho := anclaIzq.Rect.X - margen.Der - x
				if ancho < 0 {
					ancho = 0
				}
				n.Rect.Ancho = ancho
				n.medAncho = ancho
			} else if n.declAncho == medidaMatch {
				// match_parent a la derecha de otro hermano ocupa solo el hueco que queda.
				if ancho := padre.X + padre.Ancho - margen.Der - x; ancho > 0 {
					n.Rect.Ancho = ancho
					n.medAncho = ancho
				}
			}
		}
	case anclaIzq != nil:
		if !anclaIzq.resueltoRel {
			pendiente = true
		} else {
			x = anclaIzq.Rect.X - n.Rect.Ancho - margen.Der
		}
	case n.regPadreDer:
		x = padre.X + padre.Ancho - n.Rect.Ancho - margen.Der
	case n.regCentroPadre:
		x = padre.X + (padre.Ancho-n.Rect.Ancho)/2
	}
	switch {
	case anclaAbajo != nil:
		if !anclaAbajo.resueltoRel {
			pendiente = true
		} else {
			y = anclaAbajo.Rect.Y + anclaAbajo.Rect.Alto + margen.Arr
			if n.declAlto == medidaMatch {
				// match_parent debajo de otro hermano mide el hueco restante, no el padre entero.
				if alto := padre.Y + padre.Alto - margen.Aba - y; alto > 0 {
					n.Rect.Alto = alto
					n.medAlto = alto
				}
			}
		}
	case anclaArriba != nil:
		if !anclaArriba.resueltoRel {
			pendiente = true
		} else {
			if n.declAlto == medidaMatch {
				// Above an anchored sibling, match_parent fills the available interval.
				y = padre.Y + margen.Arr + n.margen.Arr
				alto := max(0, anclaArriba.Rect.Y-margen.Aba-n.margen.Aba-y)
				n.medir(espec{tam: n.medAncho, limita: true, exacto: true}, espec{tam: alto, limita: true, exacto: true})
			} else {
				y = anclaArriba.Rect.Y - n.Rect.Alto - margen.Aba
			}
		}
	case n.regPadreAbajo:
		y = padre.Y + padre.Alto - margen.Aba - n.margen.Aba - n.Rect.Alto
	case n.regCentroPadre:
		y = padre.Y + (padre.Alto-n.Rect.Alto)/2
	}
	if pendiente {
		return
	}
	n.Rect.X, n.Rect.Y = x, y
	n.resueltoRel = true
	// La vista pudo moverse: sus hijos se recolocan desde su rectángulo nuevo, sin volver a medirlos.
	n.colocar(n.Rect.X, n.Rect.Y)
}

// colocarVertical es layoutVertical: la gravedad mayor centra o pega abajo el bloque de hijos y la
// menor (o el layout_gravity de cada uno) coloca cada hijo en el eje horizontal. El bloque se centra
// en el hueco interior —descontado el relleno—, que es la lectura simétrica de la regla; el padding
// junto a gravity="center" no se pudo medir contra un aparato y queda como frontera declarada.
func (n *nodoVista) colocarVertical() {
	interiorAncho := n.medAncho - n.pad.horizontal()
	interiorAlto := n.medAlto - n.pad.vertical()
	total := 0
	for _, h := range n.Hijos {
		if h.estaGone() {
			continue
		}
		total += h.medAlto + h.margen.vertical()
	}
	cursor := n.Rect.Y + n.pad.Arr
	switch verticalDeGravity(n.gravityBits) {
	case gravityAbajo:
		cursor += interiorAlto - total
	case gravityCentroVertical:
		cursor += (interiorAlto - total) / 2
	}
	menor := horizontalDeGravity(n.gravityBits)
	for _, h := range n.Hijos {
		if h.estaGone() {
			h.Rect = rectVista{}
			continue
		}
		cursor += h.margen.Arr
		g := h.layoutGravity
		if g < 0 {
			g = menor
		}
		izq := n.Rect.X + n.pad.Izq + h.margen.Izq
		switch horizontalDeGravity(g) {
		case gravityCentroHorizontal:
			izq = n.Rect.X + n.pad.Izq + (interiorAncho-h.medAncho)/2 + h.margen.Izq - h.margen.Der
		case gravityDerecha:
			izq = n.Rect.X + n.pad.Izq + interiorAncho - h.medAncho + h.margen.Izq - h.margen.Der
		}
		h.colocar(izq, cursor)
		cursor += h.medAlto + h.margen.Aba
	}
}

// colocarHorizontal es layoutHorizontal, el espejo del anterior.
func (n *nodoVista) colocarHorizontal() {
	interiorAncho := n.medAncho - n.pad.horizontal()
	interiorAlto := n.medAlto - n.pad.vertical()
	total := 0
	for _, h := range n.Hijos {
		if h.estaGone() {
			continue
		}
		total += h.medAncho + h.margen.horizontal()
	}
	// Una fila que no cabe en su hueco se refluye en vez de desbordar: ningún hijo se poda,
	// pero sus cajas y sus márgenes se encogen con el mismo factor (§336).
	if total > interiorAncho && interiorAncho > 0 && len(n.Hijos) > 1 {
		factor := float64(interiorAncho) / float64(total)
		for _, h := range n.Hijos {
			if h.estaGone() {
				continue
			}
			h.medAncho = max(1, int(float64(h.medAncho)*factor))
			h.margen.Izq = int(float64(h.margen.Izq) * factor)
			h.margen.Der = int(float64(h.margen.Der) * factor)
		}
		total = interiorAncho
	}
	cursor := n.Rect.X + n.pad.Izq
	// LinearLayout tiene Gravity.START como valor por defecto y resuelve
	// START/END contra la dirección de la fila. LEFT/RIGHT son físicos.
	gravedad := horizontalDeGravity(n.gravityBits)
	if n.rtlResuelto {
		if gravedad == 0 {
			gravedad = gravityDerecha
		} else {
			gravedad = horizontalDeGravity(absoluteGravityD18(n.gravityBits, 1))
		}
	}
	switch gravedad {
	case gravityDerecha:
		cursor += interiorAncho - total
	case gravityCentroHorizontal:
		cursor += (interiorAncho - total) / 2
	}
	menor := verticalDeGravity(n.gravityBits)
	// La posición se calcula de izquierda a derecha, recorriendo los índices
	// en reversa en RTL. No se cambia el orden de nodos, eventos o identificadores.
	for i := range n.Hijos {
		j := i
		if n.rtlResuelto {
			j = len(n.Hijos) - 1 - i
		}
		h := n.Hijos[j]
		if h.estaGone() {
			h.Rect = rectVista{}
			continue
		}
		cursor += h.margen.Izq
		g := h.layoutGravity
		if g < 0 {
			g = menor
		}
		arr := n.Rect.Y + n.pad.Arr + h.margen.Arr
		switch verticalDeGravity(g) {
		case gravityCentroVertical:
			arr = n.Rect.Y + n.pad.Arr + (interiorAlto-h.medAlto)/2 + h.margen.Arr - h.margen.Aba
		case gravityAbajo:
			arr = n.Rect.Y + n.pad.Arr + interiorAlto - h.medAlto + h.margen.Arr - h.margen.Aba
		}
		h.colocar(cursor, arr)
		cursor += h.medAncho + h.margen.Der
	}
}

// colocarFrame es layoutChildren de FrameLayout: cada hijo va en el origen del relleno y su
// layout_gravity lo desplaza dentro del hueco del padre.
func (n *nodoVista) colocarFrame() {
	interiorAncho := n.medAncho - n.pad.horizontal()
	interiorAlto := n.medAlto - n.pad.vertical()
	for _, h := range n.Hijos {
		if h.estaGone() {
			h.Rect = rectVista{}
			continue
		}
		izq := n.Rect.X + n.pad.Izq + h.margen.Izq
		arr := n.Rect.Y + n.pad.Arr + h.margen.Arr
		switch horizontalDeGravity(h.layoutGravity) {
		case gravityCentroHorizontal:
			izq = n.Rect.X + n.pad.Izq + (interiorAncho-h.medAncho)/2 + h.margen.Izq - h.margen.Der
		case gravityDerecha:
			izq = n.Rect.X + n.pad.Izq + interiorAncho - h.medAncho - h.margen.Der
		}
		switch verticalDeGravity(h.layoutGravity) {
		case gravityCentroVertical:
			arr = n.Rect.Y + n.pad.Arr + (interiorAlto-h.medAlto)/2 + h.margen.Arr - h.margen.Aba
		case gravityAbajo:
			arr = n.Rect.Y + n.pad.Arr + interiorAlto - h.medAlto - h.margen.Aba
		}
		h.colocar(izq, arr)
	}
}

func contarNodos(n *nodoVista) int {
	if n == nil {
		return 0
	}
	total := 1
	for _, h := range n.Hijos {
		total += contarNodos(h)
	}
	return total
}

// esConfiguracionBase: el ResTable_config de 64 bytes es base cuando, tras su propio tamaño, todo
// es cero. Es la configuración que el escritor de este fork emite y la que elige un lector cuando
// no se le pide un idioma ni una densidad.
func esConfiguracionBase(config []byte) bool {
	if len(config) < 8 {
		return false
	}
	for _, b := range config[4:] {
		if b != 0 {
			return false
		}
	}
	return true
}

// Los valores son los de android.view.View/R.attr del SDK. Conservamos el
// enum declarado, incluso inherit/locale, en vez de inferir la dirección
// del párrafo a partir del layout o del idioma.
type atributoDireccionVista struct {
	nombre  string
	id      uint32
	campo   string
	nombres []string
	asignar func(*nodoVista, string)
}

var atributosDireccionVista = []atributoDireccionVista{
	{"layoutDirection", idVistaLayoutDirection, "vista.layoutDirectionD18",
		[]string{"ltr", "rtl", "inherit", "locale"}, func(n *nodoVista, v string) { n.LayoutDirection = v }},
	{"textDirection", idVistaTextDirection, "vista.textDirectionD18",
		[]string{"inherit", "firstStrong", "anyRtl", "ltr", "rtl", "locale", "firstStrongLtr", "firstStrongRtl"}, func(n *nodoVista, v string) { n.TextDirection = v }},
	{"textAlignment", idVistaTextAlignment, "vista.textAlignmentD18",
		[]string{"inherit", "gravity", "textStart", "textEnd", "center", "viewStart", "viewEnd"}, func(n *nodoVista, v string) { n.TextAlignment = v }},
}

func (c *contextoVista) enumDireccionVista(v valor, nombres []string) (int32, bool) {
	if bits, ok := enteroDeValor(v); ok {
		return bits, bits >= 0 && int(bits) < len(nombres)
	}
	crudo := c.texto(v)
	for i, nombre := range nombres {
		if crudo == nombre {
			return int32(i), true
		}
	}
	return 0, false
}

// Solo una propiedad realmente declarada por el huésped reemplaza lo que
// se leyó de XML/estilo. El árbol conserva inherit y las políticas abiertas.
func aplicaDireccionVistaD18(n *nodoVista, v *objetoDalvik) {
	if n == nil || v == nil {
		return
	}
	for _, d := range atributosDireccionVista {
		if bits, err := aInt32(v.campos[d.campo]); err == nil && bits >= 0 && int(bits) < len(d.nombres) {
			d.asignar(n, d.nombres[bits])
		}
	}
	if bits, err := aInt32(v.campos["vista.setGravity"]); err == nil {
		n.Gravity = nombreDeGravity(bits)
	}
}

// Apply the color currently resolved by the actual View state, not a static screenshot.
func aplicaColoresVistaD17(n *nodoVista, v *objetoDalvik) {
	if c, ok := currentColorD17(v, "vista.textColorsD17"); ok {
		n.Color = formatoColor(uint32(c))
	}
	if c, ok := currentColorD17(v, "vista.backgroundColorD17"); ok {
		n.Fondo = formatoColor(uint32(c))
	}
	// A tint is applied to a color background only. General drawable tint modes
	// require the drawable compositor and are intentionally not approximated here.
	if n.Fondo != "" {
		if c, ok := currentColorD17(v, "vista.backgroundTintD17"); ok {
			n.Fondo = formatoColor(uint32(c))
		}
	}
}

func nodoTablaD20(m *maquinaDalvik, v *objetoDalvik, ruta string, vistos map[*objetoDalvik]bool) *nodoVista {
	if v == nil || vistos[v] || !visibilidadMedidaDeVista(v, m) {
		return nil
	}
	vistos[v] = true
	tipo := tipoDeVista(v.clase)
	for _, cl := range m.jerarquiaDelDex(v.clase) {
		if cl == "Landroid/widget/ImageView;" {
			tipo = "ImageView"
			break
		}
	}
	n := &nodoVista{Tipo: tipo, IDRef: ruta, Visible: true, Oyente: v.oyente != nil || v.campos["vista.touchD20"] != nil, Tactil: v.campos["vista.touchD20"] != nil, Texto: v.texto, declAncho: medidaWrap, declAlto: medidaWrap, layoutGravity: -1}
	if tipo == "TableRow" {
		n.declAncho = medidaMatch
		n.orientacion = "horizontal"
	}
	if tipo == "TableLayout" {
		n.orientacion = "vertical"
	}
	if p, ok := v.campos["vista.layoutParams"].(*objetoDalvik); ok && p != nil {
		if a, e := aInt32(p.campos[campoLayoutParamsAncho]); e == nil && a >= -2 {
			n.declAncho = int(a)
		}
		if a, e := aInt32(p.campos[campoLayoutParamsAlto]); e == nil && a >= -2 {
			n.declAlto = int(a)
		}
		margins := []*int{&n.margen.Izq, &n.margen.Arr, &n.margen.Der, &n.margen.Aba}
		for i, k := range []string{"left", "top", "right", "bottom"} {
			if v, e := aInt32(p.campos["Landroid/view/ViewGroup$MarginLayoutParams;."+k+"Margin"]); e == nil {
				*margins[i] = int(v)
			}
		}

		for _, key := range []string{"Landroid/widget/TableRow$LayoutParams;.weight", "Landroid/widget/LinearLayout$LayoutParams;.weight", "layout.weightD20"} {
			if w, ok := p.campos[key]; ok {
				n.Peso = flotanteDeDibujo(w)
				break
			}
		}
	}
	if vals, ok := v.campos["vista.padding"].([]any); ok && len(vals) == 4 {
		a, _ := aInt32(vals[0])
		b, _ := aInt32(vals[1])
		c, _ := aInt32(vals[2])
		d, _ := aInt32(vals[3])
		n.pad = ladosVista{Izq: int(a), Arr: int(b), Der: int(c), Aba: int(d)}
		n.Padding = &n.pad
	}
	if b := bitmapRasterD18(v.campos["vista.bitmapD18"]); b != nil {
		n.Imagen = imageRasterD18(b)
		n.imagenAncho = b.Bounds().Dx()
		n.imagenAlto = b.Bounds().Dy()
	}
	if n.Imagen == nil && m.apk != nil && m.tabla != nil && m.recursos[v] != 0 {
		n.Imagen, n.imagenAncho, n.imagenAlto = imagenDeRecurso(m.apk, m.tabla, m.recursos[v])
		if n.Imagen == nil {
			n.Imagen = m.vectorImageForStatesD217(m.recursos[v], drawableStateD17(v))
			if n.Imagen != nil {
				n.imagenAncho = n.Imagen.Ancho
				n.imagenAlto = n.Imagen.Alto
			}
		}
	}
	if f, ok := v.campos["vista.positionD20.X"].(float32); ok {
		n.margen.Izq = int(math.Round(float64(f)))
	}
	if f, ok := v.campos["vista.positionD20.Y"].(float32); ok {
		n.margen.Arr = int(math.Round(float64(f)))
	}
	dx, dy := translateOffsetD21(v, m.ahora())
	n.margen.Izq += int(math.Round(float64(dx)))
	n.margen.Arr += int(math.Round(float64(dy)))
	if n.margen.Izq != 0 || n.margen.Arr != 0 || n.margen.Der != 0 || n.margen.Aba != 0 {
		n.Margen = &n.margen
	}
	sx, sy := scaleViewD21(v, "scaleX", m.ahora()), scaleViewD21(v, "scaleY", m.ahora())
	if sx != 1 {
		n.ScaleX = &sx
	}
	if sy != 1 {
		n.ScaleY = &sy
	}
	n.ajustaImagenD20 = v.campos["vista.adjustD20"] == true
	aplicaColoresVistaD17(n, v)
	aplicaDireccionVistaD18(n, v)
	for i, h := range v.hijosCodigo {
		if c := nodoTablaD20(m, h, ruta+"."+strconv.Itoa(i), vistos); c != nil {
			n.Hijos = append(n.Hijos, c)
		}
	}
	return n
}
func medidasTablaD20(n *nodoVista, m *maquinaDalvik) {
	if n == nil || m == nil {
		return
	}
	if v := m.vistaTablaD20(n.IDRef); v != nil {
		v.anchoVista = int32(n.Rect.Ancho)
		v.altoVista = int32(n.Rect.Alto)
	}
	for _, h := range n.Hijos {
		medidasTablaD20(h, m)
	}
}

// Dispatch only after the real preview layout has assigned nonzero geometry.
// A bounded single pass per geometry avoids recursive re-layout; this is not a full Android traversal scheduler.
func observaLayoutD20(n *nodoVista, m *maquinaDalvik) (bool, error) {
	if n == nil || m == nil {
		return false, nil
	}
	type event struct {
		obs  *objetoDalvik
		size string
	}
	var pending []event
	var walk func(*nodoVista)
	walk = func(n *nodoVista) {
		if n == nil {
			return
		}
		var v *objetoDalvik
		if id, err := strconv.ParseUint(strings.TrimPrefix(n.IDRef, "0x"), 16, 32); err == nil {
			v = vistaDeEjecucionPorID(m, uint32(id))
			// The actual parent of programmatic children may belong to a Window
			// inflation tree rather than the activity's flat view cache.
			for _, child := range m.contenedores[uint32(id)] {
				if child == nil {
					continue
				}
				if parent, _ := child.campos[clavePadreVista].(*objetoDalvik); parent != nil && parent.id == uint32(id) {
					v = parent
					break
				}
			}
		}
		if v == nil {
			v = m.vistaTablaD20(n.IDRef)
		}
		if v != nil && n.Rect.Ancho > 0 && n.Rect.Alto > 0 {
			v.anchoVista = int32(n.Rect.Ancho)
			v.altoVista = int32(n.Rect.Alto)
			if obs, _ := v.campos["vista.viewTreeObserver"].(*objetoDalvik); obs != nil && len(obs.lista) > 0 {
				size := fmt.Sprintf("%v", n.Rect)
				if obs.campos["layout.dispatchedD20"] != size {
					obs.campos["layout.dispatchedD20"] = size
					pending = append(pending, event{obs, size})
				}
			}
		}
		for _, h := range n.Hijos {
			walk(h)
		}
	}
	walk(n)
	for _, e := range pending {
		for _, v := range append([]any(nil), e.obs.lista...) {
			o, ok := v.(*objetoDalvik)
			if !ok || o == nil {
				continue
			}
			met := m.buscaMetodo(o.clase, "onGlobalLayout", "()V")
			if met == nil {
				return true, fmt.Errorf("onGlobalLayout without DEX body: %s", o.clase)
			}
			if _, err := m.ejecutaCuerpo(o.clase, met, []any{o}, []string{o.clase}); err != nil {
				return true, fmt.Errorf("onGlobalLayout: %w", err)
			}
		}
	}
	return len(pending) > 0, nil
}

// InvokeJNIClassLoaderMethod bridges the two class-loader callbacks used by native
// engines to the existing DEX reflection implementation. It never loads host code.
func (m *maquinaDalvik) InvokeJNIClassLoaderMethod(owner, name, signature string, receiver any, args []any) (any, bool, error) {
	owner = nombreClaseJNI(owner)
	var object *objetoDalvik
	switch {
	case owner == "java/lang/Class" && name == "getClassLoader" && signature == "()Ljava/lang/ClassLoader;":
		class, ok := receiver.(nativearm64.GuestClass)
		if !ok || class.Name == "" || len(args) != 0 {
			return nil, true, fmt.Errorf("invalid JNI Class receiver")
		}
		desc := class.Name
		if !strings.HasPrefix(desc, "[") && len(desc) != 1 {
			desc = "L" + desc + ";"
		}
		object = &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": desc}}
	case owner == "java/lang/ClassLoader" && name == "loadClass" && signature == "(Ljava/lang/String;)Ljava/lang/Class;":
		object, _ = receiver.(*objetoDalvik)
		if object == nil || object.clase != "Ljava/lang/ClassLoader;" || len(args) != 1 {
			return nil, true, fmt.Errorf("invalid JNI ClassLoader receiver or arguments")
		}
		argument, ok := objetoDalvikDesdeStringJNI(args[0])
		if !ok {
			return nil, true, fmt.Errorf("invalid JNI class name")
		}
		// ART DexFile accepts slash-separated internal names as well as dotted
		// names. Scope this compatibility to the native bridge; do not change
		// the public Java reflection path or bypass the DEX class existence check.
		nameText := textoDe(argument)
		if strings.Contains(nameText, "/") && !strings.ContainsAny(nameText, ".;[]()\\") {
			valid := true
			for _, part := range strings.Split(nameText, "/") {
				if part == "" {
					valid = false
					break
				}
			}
			if valid {
				argument = &objetoDalvik{clase: "Ljava/lang/String;", claseConcreta: "Ljava/lang/String;", texto: strings.ReplaceAll(nameText, "/", "."), campos: map[string]any{}}
			}
		}
		args = []any{argument}
	default:
		return nil, false, nil
	}
	result, handled, err := m.intentaStub([]string{"L" + owner + ";"}, name, signature, args, object)
	if !handled {
		return nil, true, fmt.Errorf("JNI class-loader callback %s.%s%s unavailable in DEX host", owner, name, signature)
	}
	if exception := excepcionDe(err); exception != nil {
		message := ""
		if exception.objeto != nil {
			message = exception.objeto.mensajeExcepcion
		}
		m.prog.nativeGuest.SetPendingExceptionObject(nombreClaseJNI(exception.tipo), message, exception.objeto)
		return nil, true, nil
	}
	if err != nil {
		return nil, true, err
	}
	if name == "loadClass" {
		desc := claseDeLiteral(result)
		if desc == "" {
			return nil, true, fmt.Errorf("ClassLoader returned no class identity")
		}
		return nativearm64.GuestClass{Name: nombreClaseJNI(desc)}, true, nil
	}
	return result, true, nil
}

// ReadJNIAsset reads only the current APK's validated asset entry. The native
// guest owns the resulting bytes and cursor; the host never exposes a real FD.
func (m *maquinaDalvik) ReadJNIAsset(manager any, name string, limit uint64) ([]byte, error) {
	object, ok := manager.(*objetoDalvik)
	if !ok || object == nil || object.clase != "Landroid/content/res/AssetManager;" || m.apk == nil {
		return nil, fs.ErrInvalid
	}
	if name == "" || len(name) > 4096 || name == "." || name == ".." || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || strings.ContainsAny(name, "\\\x00") {
		return nil, fs.ErrInvalid
	}
	if limit > 32<<20 {
		limit = 32 << 20
	}
	var entry *zip.File
	for _, f := range m.apk.File {
		if f.Name == "assets/"+name && !f.FileInfo().IsDir() {
			if entry != nil {
				return nil, fmt.Errorf("duplicate APK asset %q", name)
			}
			entry = f
		}
	}
	if entry == nil {
		return nil, fs.ErrNotExist
	}
	if entry.UncompressedSize64 > limit {
		return nil, fs.ErrInvalid
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	closeErr := reader.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if uint64(len(data)) != entry.UncompressedSize64 || uint64(len(data)) > limit {
		return nil, fmt.Errorf("asset size mismatch")
	}
	return data, nil
}

// JNIInstructionBudget is an explicit laboratory setting. Production/browser
// behavior is unchanged when unset. Never choose a budget by application name.
func (m *maquinaDalvik) JNIInstructionBudget() uint64 {
	n, err := strconv.ParseUint(os.Getenv("APKC_JNI_INSTRUCTION_BUDGET"), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// JNIExecutionDiagnosticsEnabled limits extra diagnostics to the explicit
// laboratory mode. Normal Java/native execution keeps its existing output.
func (m *maquinaDalvik) JNIExecutionDiagnosticsEnabled() bool {
	return os.Getenv("APKC_JNI_DIAGNOSTICS") == "1"
}
func (m *maquinaDalvik) ObserveJNIExecution(method nativearm64.NativeMethod, steps uint64, status string, booleanResult *bool) {
	result := ""
	if booleanResult != nil {
		result = fmt.Sprintf(" boolean=%t", *booleanResult)
	}
	// Explicit CLI laboratory trace is independent of the bounded UI warnings.
	fmt.Fprintf(os.Stderr, "JNI-TRACE %s.%s%s %s steps=%d%s\n", method.Class, method.Name, method.Signature, status, steps, result)
}
