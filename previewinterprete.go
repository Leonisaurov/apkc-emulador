package main

// Fase 2 de la vista previa: un intérprete Dalvik mínimo en Go, sobre el lector de dex que este fork
// ya tenía (dexreader.go, dexcode.go) y sin ningún proceso ni runtime ajeno. Ejecuta el `onCreate`
// de la actividad lanzadora y recoge el texto que la app escribe en pantalla.
//
// Lo que hace, dicho con precisión para que la frontera no se lea como un fallo:
//   - decodifica las instrucciones sobre las palabras del code_item que ya leía dexcode.go, con una
//     máquina de registros de 32 bits (un `long` o un `double` ocupa dos, como en Dalvik);
//   - resuelve llamadas a las clases del propio dex (constructores incluidos) y stubs de framework
//     para lo que la app toca: `Activity.onCreate`, `setContentView`, `findViewById`,
//     `View.setOnClickListener`, `TextView.setText`, `StringBuilder`, `Log` y `println`;
//   - la app arranca con su constructor y `onCreate`; el modelo invoca los callbacks de ciclo de vida
//     que corresponden a navegación y recreación (`onStart`, `onResume`, `onPause`, `onStop`,
//     `onDestroy`, `onRestart`). NO se pulsa ningún listener por su cuenta: las órdenes de entrada
//     llegan por `--pulsar id/pulsar`, `--escribir id/texto`, `--marcar id` y `--desmarcar id` —y
//     `--recrear`, que rehace la actividad con su Bundle—, en el
//     orden en que se piden y dentro de la misma ejecución, así que el estado que ve cada una es el
//     que dejaron el ciclo de vida y las órdenes anteriores. Teclear entrega el texto entero de una vez y
//     avisa a los `TextWatcher` del proyecto; marcar avisa al `OnCheckedChangeListener` y un
//     RadioGroup desmarca el resto de su grupo. Repetir el guion reproduce la misma pantalla: el
//     emulador no guarda estado entre comandos y no lo finge.
//   - la salida de la app (`System.out.println`, `print` y `Log.*`) se anota además en `consola`, en
//     orden de emisión y numerada con `secuencia`, que es el panel de consola de la pestaña. Las
//     escrituras de view siguen en `capturas`, que es el registro del emulador.
//
// Lo que NO hace: implementar Android Runtime completo ni APIs de framework fuera de los stubs.
// El camino experimental `nativearm64` carga una DSO ARM64 bajo demanda y enlaza JNI_OnLoad y
// métodos ACC_NATIVE con un subconjunto de tipos; no es todavía un linker Bionic ni una VM JNI
// general. El lector reúne `classes*.dex` en orden numérico y rechaza clases duplicadas; eso no
// implica compatibilidad con cualquier aplicación multidex.
// Las excepciones SÍ se ejecutan cuando las lanza el propio intérprete (un
// `throw` del dex, el `parseInt` que no parsea, una división entera por cero): se busca el handler
// del `try_item` que cubre la unidad, se respeta el orden de sus filas y el catch-all, y si no hay
// ninguno el error se propaga con su tipo y su mensaje. Lo que todavía no se mide: el `finally` y el
// multi-catch, que el compilador emite como catch-all y como varias filas del mismo handler. Una
// llamada que no se sabe resolver no se inventa: se devuelve el cero de su tipo y se anota un aviso
// en el JSON, que es lo único que impide que una aproximación se confunda con una ejecución completa.
//
// Es código propio (MIT). NekoDroid se leyó como referencia de comportamiento, no de código, y
// WineDroid (GPL) no se ha traducido ni copiado.

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"math/bits"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ajinasokan/apkc/nativearm64"
)

const (
	// La medición de la Fase F con la APK de Compose (intento39-modelo-500k.txt) terminó en
	// 237486 pasos con el modelo de animación convergente: 200000 cortaba antes de publicar el
	// texto. El tope sigue siendo una salvaguarda general de bucle sin salida, no un número de app.
	pasosMaximos = 256000
	// Una tarea de Thread que procesa un archivo y un callback que crea el buffer de un terminal
	// pueden abarcar cientos de miles de instrucciones DEX legítimas. El tope sigue siendo finito.
	pasosMaximosWorker = 2000000
	// El primer onSizeChanged de TerminalView inicializa su emulador de terminal en código Java.
	// La APK ARM64 real de Termux necesita más de 256.000 instrucciones en ese callback.
	pasosMaximosCambioDeTamano = 2000000
	avisosMaximos              = 24
	// La cadena de inicialización de un estado de Compose (una superficie compartida con
	// transiciones, su ámbito, un Layout y el constructor del estado) mide 49 cuerpos encadenados:
	// con 48 el intérprete cortaba en el último constructor antes de seguir hacia el contenido.
	// El tope de pasos sigue siendo la salvaguarda de un bucle sin salida; este solo acota pila.
	// Medido con la segunda escena registrada: la cadena de lambdas de la navegación (Surface →
	// NavDisplay → AnimatedContent → ResponsiveNavigationScene → NavEntry → movable content)
	// encadena más de 128 cuerpos sin repetirse; con 128 el intérprete cortaba antes del Text.
	profundidadMaximaDalvik = 512
	// pantallasMaximas no es un límite de uso: es la única salvaguarda ante una app que se abre a
	// sí misma en onCreate sin parar. Un dispositivo acabaría agotando memoria; aquí se avisa y se
	// deja delante la última que arrancó. Los clics del usuario no tienen tope.
	pantallasMaximas = 1024
	// filasMaximas acota las filas que se piden al adaptador de un ListView: una lista de cientos
	// de elementos no es lo que esta fase pinta, y el recorte se avisa en vez de callarse.
	filasMaximas = 50
	// recursosPublicadosMaximos acota los drawables que se publican en `ejecucion.recursos`: una
	// lista larga no puede convertir el JSON en un volcado de cada fila que pintó la app.
	recursosPublicadosMaximos = 64
	// tareasMaximas no es un tope de uso: es la salvaguarda de la cola del reloj lógico ante una
	// tarea que se reprograma a sí misma sin mover el instante, que encadenaría tareas sin fin. Es
	// alta a propósito —100000 tareas cubren un `--avanzar` de un día con un tic por segundo— y, si
	// se alcanza, se avisa y el reloj no llega al destino: se queda en el instante de la última
	// tarea ejecutada, porque publicar una hora que no corrió sería mentir.
	tareasMaximas = 100000
	// sdkDelModelo define el dispositivo invitado, no un umbral leído de una APK: el perfil virtual
	// actual usa Android 15/API 35 sobre arm64. Las ramas por API deben ver el SO modelado y sus
	// límites se cubren en los stubs correspondientes, en vez de mentir con un nivel mínimo de app.
	sdkDelModelo = 35
)

// mimePorExtension es el subconjunto de la tabla de Android que una app consulta al decidir el
// icono de un fichero regular. Una extensión fuera de la tabla no se inventa: el framework devuelve
// null y la app aplica su propio comodín.
var mimePorExtension = map[string]string{
	"txt": "text/plain", "html": "text/html", "htm": "text/html", "css": "text/css",
	"csv": "text/csv", "json": "application/json", "xml": "application/xml",
	"pdf": "application/pdf", "zip": "application/zip",
	"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif",
	"bmp": "image/bmp", "webp": "image/webp",
	"mp3": "audio/mpeg", "ogg": "audio/ogg", "wav": "audio/x-wav",
	"mp4": "video/mp4", "webm": "video/webm",
}

// ordenConcederTrasPeticionTipo es la orden explícita que simula el diálogo de permisos: la ROM ya
// trae el permiso concedido por `--permiso`, pero `checkSelfPermission` lo ve denegado hasta que la
// app lo pide; entonces el callback recibe la concesión. No concede nada por su cuenta: sin
// `--permiso` la respuesta sigue siendo la denegación de la ROM.
const ordenConcederTrasPeticionTipo = "conceder-tras-peticion"

// claveConcederTrasPeticion es la puerta del hospedador (la pestaña o el comando) para pedir la
// misma política cuando no hay un guion de órdenes: basta con que la variable esté definida.
const claveConcederTrasPeticion = "APKC_CONCEDER_TRAS_PETICION"

// eventoUsuario es una orden de entrada del guion —un clic, un texto tecleado, una marca o un
// avance del reloj lógico— con el nombre del flag que la pidió. Se entregan en el orden de la línea
// de comandos, dentro de la misma ejecución, así que cada una ve el estado que dejó la anterior.
type eventoUsuario struct {
	// Tipo es el flag que la pidió: "pulsar", "escribir", "marcar", "desmarcar", "recrear",
	// "avanzar", "menu", "menu-item", "intercambiar", "pty-escribir", "pty-redimensionar"
	// o "conceder-tras-peticion".
	Tipo string
	// Dato lleva el id de la vista, el texto pegado tras el primer «/» de «escribir», los
	// milisegundos de «avanzar» o la forma escrita del intercambio; en «recrear» va vacío.
	Dato string
	// Un evento «intercambiar» lleva además el dex del código nuevo ya compilado y el método que
	// instala en la sesión viva. Viajan en el evento, no en una ruta: dentro de la pestaña no hay
	// ficheros que leer, y así el guion es el mismo con bytes de un lado y de otro. `Metodo` vacío
	// significa la clase entera.
	Dex      []byte
	Clase    string
	Metodo   string
	Proto    string
	PTYFD    int
	PTYPID   int
	PTYBytes []byte
	PTYRows  uint16
	PTYCols  uint16
	PTYXPx   uint16
	PTYYPx   uint16
}

// tareaReloj es una tarea diferida: su instante en milisegundos del reloj lógico, el orden en que se
// encoló (dos tareas del mismo instante corren en el orden en que se pidieron) y el cuerpo que la
// ejecuta. No hay hilos: la tarea corre cuando el guion llega a su instante.
type tareaReloj struct {
	instante int64
	orden    int
	origen   string
	// runnable es el objeto que el `post`/`postDelayed` encoló, para que `removeCallbacks` pueda
	// retirar exactamente esa tarea; las tareas que no vienen de un Runnable (el AsyncTask) lo dejan
	// nulo y no se cancelan con él.
	runnable         *objetoDalvik
	handler, message *objetoDalvik
	ejecuta          func() error
}

// capturaTexto es una escritura que el intérprete pudo ver: qué stub la recibió, sobre qué view (si
// es una view con id de recurso) y con qué texto.
type capturaTexto struct {
	Origen string `json:"origen"`
	ID     string `json:"id,omitempty"`
	IDRef  string `json:"idRef,omitempty"`
	Texto  string `json:"texto"`
}

// marcaVista es el estado de una vista marcable (CheckBox, RadioButton, Switch) con el estado que
// tiene al final del guion.
type marcaVista struct {
	ID      string `json:"id,omitempty"`
	IDRef   string `json:"idRef,omitempty"`
	Marcado bool   `json:"marcado"`
}

// pistaVista es el `setHint` que la app puso en una vista: no es su texto y no se mezcla con él.
type pistaVista struct {
	ID    string `json:"id,omitempty"`
	IDRef string `json:"idRef,omitempty"`
	Pista string `json:"pista"`
}

// recursoVista es el drawable que la app puso con `ImageView.setImageResource(I)V` sobre una vista.
// El id y su nombre salen del resources.arsc del APK: no se elige por el nombre de la app ni por el
// texto de la fila, sino por lo que la app pidió al framework. IDRef se omite en las vistas creadas
// en código, que no tienen id con el que emparejarse.
type recursoVista struct {
	ID              string `json:"id,omitempty"`
	IDRef           string `json:"idRef,omitempty"`
	Recurso         string `json:"recurso"`
	Nombre          string `json:"nombre,omitempty"`
	ReemplazaImagen bool   `json:"reemplazaImagen,omitempty"`
	// Imagen son los píxeles de una Bitmap que la app entregó a ImageView.setImageBitmap.
	// El muestreo se limita al mismo presupuesto que los drawables del APK.
	Imagen *imagenVista `json:"imagen,omitempty"`
}

// lineaConsola es una línea de la consola de la app: una llamada a `print`/`println` o a `Log.*`.
// `secuencia` es el orden de emisión dentro de la ejecución (1, 2, 3…) y es lo único que se puede
// medir sin reloj: la hora de verdad no es determinista y no se finge.
type lineaConsola struct {
	Origen    string `json:"origen"`
	Texto     string `json:"texto"`
	Secuencia int    `json:"secuencia"`
}

// dialogoVista es la capa de un `AlertDialog` propio tal como se ve: título, mensaje y los botones
// que se pueden pulsar. No modela el fondo ni la posición; eso lo pinta el consumidor encima de la
// pantalla, que es lo único que hace falta para reconocer un diálogo.
type campoDialogoVista struct {
	ID    string `json:"id"`
	Texto string `json:"texto"`
	Pista string `json:"pista,omitempty"`
}

type dialogoVista struct {
	Campos  []campoDialogoVista `json:"campos,omitempty"`
	Titulo  string              `json:"titulo,omitempty"`
	Mensaje string              `json:"mensaje,omitempty"`
	Botones []botonDialogo      `json:"botones,omitempty"`
}

// botonDialogo es un botón de un diálogo: su papel (`positivo`, `negativo` o `neutro`, que es el
// que distingue el listener que le toca) y el texto que muestra. Se pulsa con `--pulsar dialogo/…`.
type botonDialogo struct {
	Tipo  string `json:"tipo"`
	Texto string `json:"texto"`
}

// menuVista es el menú de opciones que `onCreateOptionsMenu` construyó, tal como se ve al
// desplegarlo: si está abierto, sus ítems visibles y el último que se pulsó. Es un dato PROPIO del
// modelo (el framework no deja rastro del menú en el layout), y por eso viaja aquí y no en el árbol.
type menuVista struct {
	Abierto bool `json:"abierto,omitempty"`
	// Items son los ítems visibles, en el orden en que la app los añadió. Su `id` es `menu/N`, donde
	// N es la posición en el menú completo: la pestaña manda ese id a `--menu-item` y el índice no se
	// corre cuando un ítem oculto se salta.
	Items []itemMenuVista `json:"items,omitempty"`
	// Seleccionado es el `id` del último ítem que el guion pulsó, ya cerrado el menú.
	Seleccionado string `json:"seleccionado,omitempty"`
}

// itemMenuVista es un ítem de ese menú: lo que se ve y el id con el que la app lo reconoce en
// `onOptionsItemSelected`.
type itemMenuVista struct {
	ID      string `json:"id"`
	Titulo  string `json:"titulo"`
	ItemID  int32  `json:"itemId,omitempty"`
	Orden   int32  `json:"orden,omitempty"`
	Marcado bool   `json:"marcado,omitempty"`
}

// oyenteVista es una vista que registró un `OnClickListener`: su id de recurso y su nombre, que es
// lo que la pestaña necesita para pintar el botón de pulsar y para mandar `--pulsar id/pulsar`.
type oyenteVista struct {
	ID    string `json:"id,omitempty"`
	IDRef string `json:"idRef,omitempty"`
}

// filaPintada es una fila que devolvió el `getView` del adaptador del proyecto: el layout del que
// salió cuando lo infló (`layoutID`) o el tipo de la vista creada en código, y los textos que el
// propio `getView` escribió en las vistas con id de la fila. El modelo arma con esto los hijos del
// `ListView`, y por eso la medida sale del layout que la app devuelve y no de uno inventado.
type filaPintada struct {
	LayoutID uint32
	// RecursoID es el drawable que el getView puso con `setImageResource` en la vista devuelta o
	// en alguna de sus hijas. Cero cuando la app no pidió ninguna imagen.
	RecursoID uint32
	Tipo      string
	Texto     string
	Textos    map[uint32]string
}

// listaPintada es una lista del modelo con sus filas ya ejecutadas, en el orden del adaptador.
type listaPintada struct {
	ID    uint32
	Filas []filaPintada
}

// intencionRedWisp es lo que la app pidió sin que el intérprete abra nada: método, URL y clase del
// objeto que la pidió. Viaja en el JSON para que la página pueda pedir consentimiento; si la app no
// tocó ninguna API de red, la lista está vacía y el campo no aparece.
type intencionRedWisp struct {
	Metodo string `json:"metodo"`
	URL    string `json:"url"`
	Clase  string `json:"clase"`
}

// respuestaRedWisp es la respuesta que la Fase III entrega en una SEGUNDA ejecución, mediante
// `go.env` (`APKC_RED_RESPUESTAS`). El intérprete no la obtiene por sí mismo: solo la lee y la
// devuelve. `estado` es una etiqueta informativa; `codigo`, `cabeceras` y `cuerpo` son los bytes
// reales que vio el transporte de la página.
type respuestaRedWisp struct {
	URL       string            `json:"url"`
	Estado    string            `json:"estado"`
	Codigo    int               `json:"codigo"`
	Cabeceras map[string]string `json:"cabeceras"`
	Cuerpo    string            `json:"cuerpo"`
}

// terminalVista es una instantánea serializable de una sesión PTY Go activa o recién terminada.
type terminalVista struct {
	FD           int    `json:"fd"`
	PID          int    `json:"pid"`
	Rows         uint16 `json:"rows"`
	Columns      uint16 `json:"columns"`
	XPixels      uint16 `json:"xPixels"`
	YPixels      uint16 `json:"yPixels"`
	Running      bool   `json:"running"`
	Connected    bool   `json:"connected"`
	Output       string `json:"output,omitempty"`
	OutputBase64 string `json:"outputBase64,omitempty"`
}

// resultadoEjecucion viaja dentro del modelo de la vista. `error` no tumba el comando: un layout sin
// intérprete sigue siendo útil, y el consumidor tiene que poder distinguir «no hay clases.dex» de
// «el onCreate falló».
type resultadoEjecucion struct {
	Actividad     string         `json:"actividad,omitempty"`
	Metodo        string         `json:"metodo,omitempty"`
	Pasos         int            `json:"pasos"`
	Interacciones int            `json:"interacciones,omitempty"`
	Capturas      []capturaTexto `json:"capturas,omitempty"`
	Consola       []lineaConsola `json:"consola,omitempty"`
	Oyentes       []oyenteVista  `json:"oyentes,omitempty"`
	Pulsaciones   []string       `json:"pulsaciones,omitempty"`
	// Escrituras es el guion de `--escribir` entregado, en orden; Marcas y Pistas son el estado que
	// dejó en las vistas que lo declaran o lo tocaron, para que el modelo y el render lo enseñen.
	Escrituras []string       `json:"escrituras,omitempty"`
	Marcas     []marcaVista   `json:"marcas,omitempty"`
	Pistas     []pistaVista   `json:"pistas,omitempty"`
	Recursos   []recursoVista `json:"recursos,omitempty"`
	Avisos     []string       `json:"avisos,omitempty"`
	// Cortes identifica salvaguardas que detuvieron pasos, tareas o navegación. `Error` y `Avisos`
	// siguen conservando sus textos anteriores; este campo añade el motivo estructurado y el lugar.
	Cortes []corteEjecucion `json:"cortes,omitempty"`
	// Diagnosticos tipa algunos avisos mientras se migra el contrato sin cambiar `Avisos`.
	Diagnosticos []diagnosticoEjecucion `json:"diagnosticos,omitempty"`
	// IntentosNativos registra solicitudes System.load* y su resultado: cargada, ausente, rechazada o fallida.
	IntentosNativos []intentoCargaNativa `json:"intentosNativos,omitempty"`
	// Terminales expone las PTY invitadas de la sesión Go persistente, con salida limitada para la vista.
	Terminales []terminalVista `json:"terminales,omitempty"`
	// PeticionesRed son las intenciones de red que la app registró. Sin ninguna llamada de red el
	// campo se omite, para no añadir ruido a los JSON que el banco ya compara.
	PeticionesRed []intencionRedWisp `json:"peticiones_red,omitempty"`
	// SolicitudesPermisos es el disparador no lossy para la página: qué pidió la app y con qué
	// resultados se entregó. Se publica donde se emite el aviso, sin parsear su texto.
	SolicitudesPermisos []solicitudPermisoVista `json:"solicitudesPermisos,omitempty"`
	Error               string                  `json:"error,omitempty"`
	// Pantallas es el recorrido de actividades que la ejecución abrió, en orden, con la actual al
	// final: es la prueba de que `startActivity` y `finish()` movieron la app de pantalla.
	Pantallas []string `json:"pantallas,omitempty"`
	// Ciclo es la secuencia de métodos de ciclo de vida que se llamaron (`onCreate`, `onStart`,
	// `onResume`, `onPause`, `onStop`, `onDestroy`, `onRestart`), en orden.
	Ciclo []string `json:"ciclo,omitempty"`
	// Bundle es el último estado que la actividad guardó en `onSaveInstanceState`, ya volcado: es lo
	// que recibe la instancia recreada y lo que deja reproducible la rotación.
	Bundle map[string]any `json:"bundle,omitempty"`
	// Preferencias es el SharedPreferences de la ejecución, por nombre de fichero y clave. Dura toda
	// la ejecución (también a través de una recreación) y se publica para poder reproducirlo.
	Preferencias map[string]map[string]any `json:"preferencias,omitempty"`
	// Dialogos es la pila de diálogos propios que quedaron abiertos sobre la pantalla actual, del
	// más antiguo al que está delante: es la capa que el modelo pinta encima de la actividad.
	Dialogos []dialogoVista `json:"dialogos,omitempty"`
	// Menu es el menú de opciones de la actividad tal como quedó: los ítems que la app añadió y si
	// el guion lo dejó abierto. Sin `onCreateOptionsMenu` que ejecutar se queda nulo.
	Menu *menuVista `json:"menu,omitempty"`
	// Toast es el último aviso efímero que la app mostró (`Toast.show`): no deja vista, pero sí el
	// texto que se ve y la línea de consola que se anota al mostrarlo.
	Toast string `json:"toast,omitempty"`
	// Snackbar es el último texto que la app mostró con `Snackbar.make(...).show()`. Viaja solo en
	// el resultado de la ejecución: a diferencia del Toast, no entra en la instantánea serializada,
	// porque es un aviso efímero de esta pantalla y no estado de la sesión.
	Snackbar string `json:"snackbar,omitempty"`
	// Reloj es el tiempo lógico alcanzado, en milisegundos, y Tareas cuántas tareas diferidas
	// ejecutó la cola. Los dos son deterministas: salen del guion, no de un reloj de pared.
	Reloj  int64 `json:"reloj,omitempty"`
	Tareas int   `json:"tareas,omitempty"`
	// Solo la sesión viva publica que su máquina delantera tiene trabajo encolado.
	// El hospedador puede avanzar el reloj lógico sin inspeccionar textos de una app.
	RelojPendiente bool `json:"relojPendiente,omitempty"`
	// Intercambios es lo que los hot swaps del guion cambiaron en la tabla de despacho, en orden:
	// qué método se sustituyó o se añadió, para que la pestaña pueda enseñarlo.
	Intercambios []resultadoIntercambio `json:"intercambios,omitempty"`

	// malformado separa dos clases de fallo que no son lo mismo: «la app llama a algo que el MVP no
	// cubre» (se sigue con el modelo y rc 0) y «estos bytes no son un dex ejecutable», que el comando
	// rechaza. No viaja al JSON: el consumidor ve `error` y el código de salida.
	malformado bool
	// maquina es la que quedó delante al terminar: el modelo se la pide para ejecutar el adaptador
	// de cada `ListView` después de los clics, que es el único momento en que la lista está armada.
	maquina *maquinaDalvik
}

// corteEjecucion describe una salvaguarda alcanzada sin inferirla del texto de Error/Avisos.
type corteEjecucion struct {
	Tipo            string `json:"tipo"`
	Actividad       string `json:"actividad,omitempty"`
	Metodo          string `json:"metodo,omitempty"`
	Unidad          int    `json:"unidad,omitempty"`
	Opcode          uint8  `json:"opcode,omitempty"`
	Destino         string `json:"destino,omitempty"`
	Ejecutados      int    `json:"ejecutados,omitempty"`
	Limite          int    `json:"limite,omitempty"`
	Tarea           string `json:"tarea,omitempty"`
	RelojSolicitado int64  `json:"relojSolicitado,omitempty"`
	RelojAlcanzado  int64  `json:"relojAlcanzado,omitempty"`
	Detalle         string `json:"detalle"`
}

// diagnosticoEjecucion clasifica un aviso conocido y conserva dónde apareció.
type diagnosticoEjecucion struct {
	Categoria string `json:"categoria"`
	Codigo    string `json:"codigo"`
	Origen    string `json:"origen,omitempty"`
	Actividad string `json:"actividad,omitempty"`
	Metodo    string `json:"metodo,omitempty"`
	Mensaje   string `json:"mensaje"`
}

// intentoCargaNativa registra una solicitud System.load*. Biblioteca es el nombre de archivo que
// Android buscaría dentro de lib/<abi>/; Estado describe lo que hizo el guest Go ARM64 de esta corrida.
type intentoCargaNativa struct {
	Funcion    string `json:"funcion"`
	Solicitada string `json:"solicitada"`
	Biblioteca string `json:"biblioteca,omitempty"`
	Actividad  string `json:"actividad,omitempty"`
	Metodo     string `json:"metodo,omitempty"`
	Estado     string `json:"estado"`
}

// claveDiagnosticoEjecucion separa la identidad del contexto del texto legado, que puede deduplicar
// varios callers en una sola entrada de `avisos`.
type claveDiagnosticoEjecucion struct {
	Categoria string
	Codigo    string
	Origen    string
	Actividad string
	Metodo    string
}

// errorDexMalformado marca los fallos estructurales: un payload de switch que no cabe en el cuerpo o
// un registro fuera del marco no son una app fuera del subconjunto, son bytes que no se pueden
// ejecutar. Se distinguen para que `preview` los rechace en vez de imprimir un modelo a medias.
type errorDexMalformado struct{ motivo string }

func (e *errorDexMalformado) Error() string { return e.motivo }

// malformado arma uno de esos errores con el formato de siempre.
func malformado(formato string, args ...any) error {
	return &errorDexMalformado{motivo: fmt.Sprintf(formato, args...)}
}

// esMalformado dice si el error, o algo que envuelve, es de los que invalidan los bytes. Se recorre
// con Unwrap en vez de `errors.As` para no arrastrar la reflexión de ese helper al binario de wasm.
func esMalformado(err error) bool {
	for err != nil {
		if _, ok := err.(*errorDexMalformado); ok {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// falla anota el error de la ejecución y recuerda si es de los que invalidan los bytes.
func (r *resultadoEjecucion) falla(err error) {
	r.Error = err.Error()
	r.malformado = esMalformado(err)
}

// marcaAncha ocupa el segundo registro de un valor de 64 bits, para que un `move-wide` copie los dos
// y una lectura del registro alto no devuelva un valor que parece un entero normal.
type marcaAncha struct{}

// marcaRetiradas propaga la retirada de una vista a los hijos que el intérprete conserva como
// objetos persistentes. Los TextViews transitorios del gestor («Loading...» y
// «cutting/copying/deleting files...») viven en ese árbol: sin esta marca sobreviven al
// removeAllViews y el modelo los publica como filas. No se toca su texto: solo se registra lo que
// la app hizo con la vista.
func marcaRetiradas(v *objetoDalvik) {
	if v == nil {
		return
	}
	if v.campos == nil {
		v.campos = map[string]any{}
	}
	v.campos["vista.retirada"] = true
	for _, h := range v.hijosCodigo {
		marcaRetiradas(h)
	}
	for _, h := range v.vistas {
		marcaRetiradas(h)
	}
}

// objetoDalvik es una instancia: su clase, sus campos (con la clave dueño.nombre, para que un campo
// heredado no se confunda con otro), el id de recurso si vino de `findViewById`, el texto que ya se
// le puso, la etiqueta de `setTag` y el listener que se registró sobre una view.
type objetoDalvik struct {
	clase string
	// nativeString conserva la identidad UTF-16 que originó la DEX String cuando vuelve por JNI.
	nativeString *nativearm64.GuestString
	// nativeBitmap conserva el bitmap que creó una llamada JNI/AndroidBitmap, para que el objeto
	// siga siendo una referencia Dalvik y pueda volver a entrar al guest con el mismo jobject.
	nativeBitmap *nativearm64.GuestBitmap
	// claseConcreta conserva el tipo de tiempo de ejecución cuando un `check-cast` actualiza `clase`
	// al tipo visible en ese punto del dex. `check-cast` no cambia la identidad: la clase concreta
	// gobierna `instance-of` y el despacho virtual/interfaz; la clase visible sigue disponible para
	// validar el cast y buscar stubs declarados por el method_id.
	claseConcreta string
	campos        map[string]any
	id            uint32
	texto         string
	// textoEscrito dice que alguien llamó a `setText`/`append` sobre esta vista: con eso la siembra
	// del layout no pisa un texto vacío que la app escribió a propósito
	textoEscrito bool
	tag          any
	// tags conserva los tags de View.setTag(id, value), separados del tag sin clave.
	tags   map[int32]any
	cadena *strings.Builder
	oyente any
	// marcado es el estado de un CompoundButton y `marcadoPuesto` recuerda si alguien lo fijó (la
	// siembra del layout, un `setChecked` o un toque); sin ese segundo campo no se distingue un
	// «sin marcar» de un «nadie dijo nada» a la hora de sembrar.
	marcado       bool
	marcadoPuesto bool
	// vigilantesTexto son los TextWatcher de `addTextChangedListener`: se avisan al teclear
	vigilantesTexto []any
	// oyenteMarca es el OnCheckedChangeListener de un CompoundButton; el último registrado gana,
	// como en el framework
	oyenteMarca any
	// pista es el `setHint` de un EditText: no es su texto y no se mezcla con él
	pista string
	// menuItems es lo que `Menu.add` dejó en un menú del framework, en orden: el estado vive en la
	// instancia, así que dos pantallas no comparten menú. Los campos `item*` son el estado de un
	// MenuItem: su id de aplicación, su texto, si se ve y si está habilitado.
	menuItems      []*objetoDalvik
	itemID         int32
	itemGrupo      int32
	itemOrden      int32
	itemTitulo     string
	itemVisible    bool
	itemHabilitado bool
	itemMarcado    bool
	itemOyente     any
	// intentClase es el destino de un `Intent(Context, Class)` de una actividad propia: es lo que
	// `startActivity` lee para abrir la pantalla siguiente
	intentClase string
	// bundle es el contenido de un `Bundle` del framework: sus claves y valores, ya normalizados. El
	// editor de SharedPreferences usa `editor` para los cambios pendientes hasta apply/commit.
	bundle map[string]any
	// prefsFichero nombra el fichero de SharedPreferences que este objeto representa; el editor lo
	// hereda para saber dónde aplicar sus cambios.
	prefsFichero string
	editor       map[string]any
	// adaptador es lo que `ListView.setAdapter` dejó en la lista: el modelo lo ejecuta al pintar.
	adaptador any
	// elementos es lo que un `ArrayAdapter` del framework recibió en su constructor; sirve de
	// respaldo cuando la subclase del proyecto no reescribe getCount/getItem/getView.
	elementos []any
	// layoutID es el recurso que infló una vista: el `getView` de un adaptador devuelve una vista
	// con esto y el modelo mide la fila a partir del layout de verdad.
	layoutID uint32
	// vistas son las vistas de ESTA instancia inflada, por id: dos filas del mismo layout no
	// comparten el `findViewById`, como no lo comparten en el aparato.
	vistas map[uint32]*objetoDalvik
	// hijosCodigo son las vistas que la app añadió con addView a ESTA instancia, incluso las que no
	// tienen id. El modelo las publica como filas del contenedor que las recibió.
	hijosCodigo []*objetoDalvik
	// mensajeExcepcion es el texto que un `Throwable` recibió en su constructor: es lo que devuelve
	// `getMessage()` y lo que el aviso de una excepción sin capturar enseña.
	mensajeExcepcion string
	// lista es el contenido de un `java.util.ArrayList` del framework: el estado vive en la
	// instancia, así que dos listas no comparten sus elementos y `get` respeta su índice. Se
	// distingue de «sin lista» por no ser nulo: `clear` la deja vacía, no nula.
	lista []any
	// conjunto es el `java.util.Set` que devuelve `getBondedDevices`: aquí siempre vacío, porque la
	// vista previa no tiene radio ni equipos reales. `iterando` e `indice` son el cursor de su
	// `iterator()`, que recorre esa misma lista.
	conjunto []any
	iterando []any
	indice   int
	// propiedades es el mapa de un `java.util.Properties` del framework: el estado vive en la
	// instancia y no se lee del disco, porque la vista previa no abre ficheros de la app. Se distingue
	// de «sin propiedades» por no ser nulo: `clear` lo deja vacío, no nulo.
	propiedades map[string]string
	// bluetoothActivo es el estado del adaptador de `getDefaultAdapter`. Lo fija la sesión: sin
	// BLUETOOTH_CONNECT concedido el adaptador está apagado, para que la app no anuncie una radio
	// encendida que la vista previa no tiene.
	bluetoothActivo bool
	// lo que un `Paint` lleva para el dibujo de una vista propia: color, grosor y tamaño del texto.
	// Se guarda en el objeto del framework porque un onDraw puede tener varios Paint a la vez.
	paintColor  uint32
	paintPuesto bool
	paintGrosor float64
	paintTamano float64
	// anchoVista y altoVista son el rect que el layout ya midió para esta vista, en píxeles del
	// modelo. Un `onDraw` que pregunta por su tamaño los necesita: sin ellos `getWidth`/`getHeight`
	// caerían en cero y todas las figuras se concentrarían en el origen.
	anchoVista int32
	altoVista  int32
	// actualizador es el estado de un `AtomicReferenceFieldUpdater` del framework. El valor NO
	// vive aquí: vive en el campo del objeto Dalvik al que este actualizador está ligado, para que
	// un `iget` posterior del dex lea exactamente lo que `compareAndSet` escribió.
	actualizador *actualizadorAtomico
	// atomicoValor y atomicoPuesto son el estado de un `AtomicReference` del framework. El booleano
	// distingue «lector sin constructor» de «constructor con valor nulo», que no es lo mismo.
	atomicoValor  any
	atomicoPuesto bool
}

var _ nativearm64.JNIFieldAccess = (*objetoDalvik)(nil)
var _ nativearm64.JNIObjectField = (*objetoDalvik)(nil)
var _ nativearm64.JNIStaticFieldAccess = (*maquinaDalvik)(nil)
var _ nativearm64.JNIStaticFieldInitializer = (*maquinaDalvik)(nil)
var _ nativearm64.JNIObjectField = (*arregloDalvik)(nil)
var _ nativearm64.JNIObjectArrayField = (*arregloDalvik)(nil)

func (o *objetoDalvik) GetJNIField(owner, name, signature string) (any, bool, error) {
	if o == nil {
		return nil, false, fmt.Errorf("JNI field read from a nil Dalvik object")
	}
	value, ok := o.campos[owner+"."+name]
	return value, ok, nil
}

func (o *objetoDalvik) SetJNIField(owner, name, signature string, value any) error {
	if o == nil {
		return fmt.Errorf("JNI field write to a nil Dalvik object")
	}
	if o.campos == nil {
		o.campos = map[string]any{}
	}
	o.campos[owner+"."+name] = valorDalvikDesdeJNI(value)
	return nil
}

func (m *maquinaDalvik) GetJNIStaticField(owner, name, signature string) (any, bool, error) {
	if m == nil || m.prog == nil {
		return nil, false, fmt.Errorf("JNI static field read without a DEX program")
	}
	cl := m.prog.clases[owner]
	if cl == nil {
		return nil, false, nil
	}
	value, ok := cl.estaticos[owner+"."+name]
	return value, ok, nil
}

func (m *maquinaDalvik) InitializeJNIStaticField(owner, name, signature string) error {
	if m == nil || m.prog == nil {
		return fmt.Errorf("JNI static field initialization without a DEX program")
	}
	cl := m.prog.clases[owner]
	if cl == nil {
		return nil
	}
	key := owner + "." + name
	if value, exists := cl.estaticos[key]; exists && cl.clinitEstado == 0 {
		initial, known := cl.estaticosIniciales[key]
		if !known || !reflect.DeepEqual(value, initial) {
			// Un estado restaurado o de hot swap que ya movió este campo es una clase inicializada;
			// no se permite que el primer acceso JNI lo restablezca desde <clinit>.
			cl.clinitEstado = 2
		}
	}
	err := m.inicializaParaAccesoEstatico(cl)
	if err != nil {
		return err
	}
	return nil
}

func (m *maquinaDalvik) inicializaParaAccesoEstatico(cl *claseDalvik) error {
	if cl == nil {
		return nil
	}
	if cl.acceso&0x0200 != 0 {
		// Inicializar una interfaz no inicializa automáticamente sus superinterfaces.
		return m.inicializaClaseConError(cl)
	}
	// Para una clase, Java ejecuta primero la superclase y las superinterfaces con defaults.
	return m.inicializaProveedorConJerarquia(cl)
}

func (m *maquinaDalvik) SetJNIStaticField(owner, name, signature string, value any) error {
	if m == nil || m.prog == nil {
		return fmt.Errorf("JNI static field write without a DEX program")
	}
	cl := m.prog.clases[owner]
	if cl == nil {
		return fmt.Errorf("DEX class %s is not loaded", owner)
	}
	if cl.estaticos == nil {
		cl.estaticos = map[string]any{}
	}
	cl.estaticos[owner+"."+name] = valorDalvikDesdeJNI(value)
	return nil
}

func valorDalvikDesdeJNI(value any) any {
	switch object := value.(type) {
	case *nativearm64.GuestString:
		if object != nil {
			return &objetoDalvik{clase: "Ljava/lang/String;", claseConcreta: "Ljava/lang/String;",
				campos: map[string]any{}, texto: object.String(), nativeString: object}
		}
	case *nativearm64.GuestBitmap:
		if object != nil {
			return &objetoDalvik{clase: "Landroid/graphics/Bitmap;", claseConcreta: "Landroid/graphics/Bitmap;",
				campos: map[string]any{}, nativeBitmap: object}
		}
	}
	return value
}

func arregloDalvikDesdeObjectArrayJNI(descriptor string, values []any) *arregloDalvik {
	result := &arregloDalvik{tipo: descriptor, datos: make([]any, len(values))}
	strings := map[*nativearm64.GuestString]*objetoDalvik{}
	bitmaps := map[*nativearm64.GuestBitmap]*objetoDalvik{}
	for index, value := range values {
		switch object := value.(type) {
		case *nativearm64.GuestString:
			if object == nil {
				continue
			}
			wrapped := strings[object]
			if wrapped == nil {
				wrapped, _ = objetoDalvikDesdeStringJNI(object)
				strings[object] = wrapped
			}
			result.datos[index] = wrapped
		case *nativearm64.GuestBitmap:
			if object == nil {
				continue
			}
			wrapped := bitmaps[object]
			if wrapped == nil {
				wrapped, _ = valorDalvikDesdeJNI(object).(*objetoDalvik)
				bitmaps[object] = wrapped
			}
			result.datos[index] = wrapped
		default:
			result.datos[index] = value
		}
	}
	return result
}

func (o *objetoDalvik) JNIObjectField() (any, string, error) {
	if o == nil {
		return nil, "", fmt.Errorf("JNI object field contains a nil Dalvik object")
	}
	class := o.claseConcreta
	if class == "" {
		class = o.clase
	}
	if class == "" {
		return nil, "", fmt.Errorf("JNI object field has no runtime class")
	}
	if o.nativeBitmap != nil {
		return o.nativeBitmap, nombreClaseJNI(class), nil
	}
	if o.nativeString != nil {
		return o.nativeString, "java/lang/String", nil
	}
	return o, nombreClaseJNI(class), nil
}

func (a *arregloDalvik) JNIObjectField() (any, string, error) {
	if a == nil || !strings.HasPrefix(a.tipo, "[") {
		return nil, "", fmt.Errorf("JNI object field contains an invalid DEX array")
	}
	return a, a.tipo, nil
}

func (a *arregloDalvik) JNIArrayLength() (int, error) {
	if a == nil || !strings.HasPrefix(a.tipo, "[") {
		return 0, fmt.Errorf("JNI array has an invalid DEX descriptor")
	}
	return longitudArregloDalvik(a), nil
}

func (a *arregloDalvik) GetJNIObjectArrayElement(index int) (any, bool, error) {
	if a == nil || (!strings.HasPrefix(a.tipo, "[L") && !strings.HasPrefix(a.tipo, "[[")) {
		return nil, false, fmt.Errorf("array descriptor %q is not a reference array", a.tipo)
	}
	if index < 0 || index >= len(a.datos) {
		return nil, false, fmt.Errorf("index %d outside array length %d", index, len(a.datos))
	}
	return a.datos[index], true, nil
}

func (a *arregloDalvik) SetJNIObjectArrayElement(index int, value any) error {
	if a == nil || (!strings.HasPrefix(a.tipo, "[L") && !strings.HasPrefix(a.tipo, "[[")) {
		return fmt.Errorf("array descriptor %q is not a reference array", a.tipo)
	}
	if index < 0 || index >= len(a.datos) {
		return fmt.Errorf("index %d outside array length %d", index, len(a.datos))
	}
	a.datos[index] = valorDalvikDesdeJNI(value)
	return nil
}

// actualizadorAtomico guarda lo que `AtomicReferenceFieldUpdater.newUpdater` recibe: la clase
// dueña del campo, el tipo del valor y el nombre del campo. No lleva nombre de aplicación ni un
// valor propio: dos updaters distintos sobre el mismo objeto y campo comparten el estado, como en
// Java. `clase` o `tipo` vacíos significan que el dex pasó un literal que el intérprete no supo
// leer, y entonces el actualizador no debe inventar una clave de campo.
type actualizadorAtomico struct {
	clase string
	tipo  string
	campo string
}

// arregloDalvik es un arreglo: el descriptor de su tipo y sus huecos. Los de tipos primitivos
// guardan el valor ya extendido (un `byte` como int32 con signo).
type arregloDalvik struct {
	tipo  string
	datos []any
	// bytes conserva byte[] grandes devueltos por JNI sin expandir cada byte a un any/int32.
	// El resto de los arreglos y byte[] pequeños siguen usando datos.
	bytes []byte
}

func arregloBytesDalvik(datos []byte) *arregloDalvik {
	valores := make([]any, len(datos))
	for i, valor := range datos {
		valores[i] = int32(int8(valor))
	}
	return &arregloDalvik{tipo: "[B", datos: valores}
}

func bytesDeArregloDalvik(arreglo *arregloDalvik) ([]byte, error) {
	if arreglo == nil || arreglo.tipo != "[B" {
		return nil, fmt.Errorf("se esperaba un arreglo Dalvik [B")
	}
	if arreglo.bytes != nil {
		return append([]byte(nil), arreglo.bytes...), nil
	}
	datos := make([]byte, len(arreglo.datos))
	for i, valor := range arreglo.datos {
		n, err := aInt32(valor)
		if err != nil {
			return nil, fmt.Errorf("byte %d: %w", i, err)
		}
		datos[i] = byte(n)
	}
	return datos, nil
}

func vistaBytesDeArregloDalvik(arreglo *arregloDalvik) ([]byte, error) {
	if arreglo == nil || arreglo.tipo != "[B" {
		return nil, fmt.Errorf("se esperaba un arreglo Dalvik [B")
	}
	if arreglo.bytes != nil {
		return arreglo.bytes, nil
	}
	return bytesDeArregloDalvik(arreglo)
}

func longitudArregloDalvik(arreglo *arregloDalvik) int {
	if arreglo == nil {
		return 0
	}
	if arreglo.bytes != nil {
		return len(arreglo.bytes)
	}
	return len(arreglo.datos)
}

// metodoDalvik es un método del dex listo para ejecutarse. `item` es nil cuando el método no tiene
// cuerpo (abstracto o nativo), y entonces solo puede atenderse como stub. `dex` es el fichero de
// donde salieron sus `insns`: un code_item no es autónomo, sus índices apuntan a los pools de SU dex,
// así que tras un hot swap cada método se interpreta contra el suyo y no contra el de la sesión.
type metodoDalvik struct {
	declarante string
	nombre     string
	proto      string
	retorno    string
	acceso     uint32
	item       *codeItem
	dex        *dexFile
}

type claseDalvik struct {
	nombre     string
	super      string
	acceso     uint32
	interfaces []string
	metodos    map[string]*metodoDalvik
	// camposDeclarados conserva los campos de class_data para reflexión y comprobaciones de tipo;
	// los field_ids de un DEX incluyen referencias externas, por lo que no bastan para getDeclaredField.
	camposDeclarados map[string]dexField
	camposEstaticos  map[string]bool
	estaticos        map[string]any
	// clinitEstado: 0 sin ejecutar, 1 en curso, 2 ejecutado, 3 fallido antes de exponer el error y
	// 4 fallido después del primer error. Vive en la clase y no en la máquina porque los estáticos se
	// comparten entre pantallas, como en el proceso de Android; el estado 1 corta la recursión cuando
	// el propio `<clinit>` lee un estático suyo.
	clinitEstado uint8
	clinitError  error
	// estaticosIniciales guarda el valor que traía el dex al cargar la clase. Si una sesión ha
	// movido un estático antes de leerlo (un hot swap que conserva el estado, por ejemplo), la clase
	// ya está inicializada y el `<clinit>` no debe devolverlo a su valor de partida.
	estaticosIniciales map[string]any
}

// programaDalvik es el dex cargado como programa: clases con sus métodos y sus estáticos.
type programaDalvik struct {
	inputDevices      map[int32]*objetoDalvik
	inputManager      *objetoDalvik
	configurarMaquina func(*maquinaDalvik)
	apkRecursosVivos  *zip.Reader
	tablaRecursosViva *tablaRecursos
	dex               *dexFile
	dexes             []*dexFile
	clases            map[string]*claseDalvik
	// androidSystemProfile is shared by activities and survives machine recreation for this app run.
	androidSystemProfile *nativearm64.AndroidGuestSystemProfile
	// serviciosDeclarados es la lista del manifiesto instalado. Context no puede crear servicios
	// que el APK no declaró, aunque su clase esté presente en el DEX.
	serviciosDeclarados map[string]bool
	// servicios conserva instancias durante la vida del proceso, aunque la navegación cree otra
	// máquina Dalvik para la actividad que queda delante.
	servicios map[string]*servicioDalvik
	// caracteristicasSistema modela las funciones de dispositivo visibles mediante
	// PackageManager.hasSystemFeature; vacío significa que el perfil no anuncia ninguna.
	caracteristicasSistema map[string]bool
	// jobTransicionesCache evita volver a escanear fields/methods de todos los DEXes en cada invoke.
	jobTransicionesCache  map[string]bool
	jobTransicionesVistas map[string]bool
	// Los índices viven en el programa, no en la máquina: varias pantallas comparten el mismo
	// `programaDalvik` y un hot swap en una de ellas debe invalidar lo que recuerdan todas.
	metodosPorFirma map[string]*metodoDalvik
	clavesDex       map[string]bool
	// nativeLibrary lee una DSO ARM64 del APK cuando System.loadLibrary la solicita. El guest vive
	// en el programa para conservar JNI_OnLoad y sus registros durante toda la ejecución.
	nativeLibrary func(string) ([]byte, error)
	nativeGuest   *nativearm64.Guest
}

// cargaPrograma convierte los dex leídos por dexreader.go en un programa ejecutable. Los estáticos
// toman su constante del encoded_array_item que ya lee dexcode.go: las de R son lo que hace que
// `setContentView(R.layout.main)` sea un `const` con el id dentro. Cada método guarda el dex del que
// salió: sus índices apuntan a las tablas de ese fichero, no a las del primero. El dex primera es el
// de la sesión, para los caminos que no tienen un método delante.
func cargaPrograma(dxs ...*dexFile) (*programaDalvik, error) {
	if len(dxs) == 0 {
		return nil, fmt.Errorf("no hay classes.dex que cargar")
	}
	p := &programaDalvik{
		dex: dxs[0], dexes: append([]*dexFile(nil), dxs...), clases: map[string]*claseDalvik{},
		jobTransicionesCache: map[string]bool{}, jobTransicionesVistas: map[string]bool{},
	}
	for _, d := range dxs {
		datos, err := d.methodsDeCadaClase()
		if err != nil {
			return nil, err
		}
		for _, c := range d.classes {
			cl := &claseDalvik{
				nombre:             c.name,
				super:              c.super,
				acceso:             c.access,
				interfaces:         append([]string(nil), c.interfaces...),
				metodos:            map[string]*metodoDalvik{},
				camposDeclarados:   map[string]dexField{},
				camposEstaticos:    map[string]bool{},
				estaticos:          map[string]any{},
				estaticosIniciales: map[string]any{},
			}
			cd := datos[c.name]
			metodos := append(append([]encodedMethod{}, cd.directs...), cd.virtuals...)
			for _, m := range metodos {
				if int(m.methodIdx) >= len(d.methods) {
					return nil, fmt.Errorf("%s: el método %d no está en method_ids", c.name, m.methodIdx)
				}
				ref := d.methods[m.methodIdx]
				met := &metodoDalvik{
					declarante: ref.owner,
					nombre:     ref.name,
					proto:      descDeProto(ref.proto),
					retorno:    ref.proto.returnType,
					acceso:     m.accessFlags,
					dex:        d,
				}
				if m.codeOff != 0 {
					item, err := d.readCodeItem(m.codeOff)
					if err != nil {
						return nil, fmt.Errorf("%s.%s: %w", c.name, ref.name, err)
					}
					met.item = &item
				}
				cl.metodos[ref.name+met.proto] = met
			}
			for _, f := range cd.staticFields {
				if int(f.fieldIdx) >= len(d.fields) {
					continue
				}
				declarado := d.fields[f.fieldIdx]
				cl.camposDeclarados[declarado.name] = declarado
				cl.camposEstaticos[declarado.name] = true
				clave := claveCampo(declarado)
				valor := valorCodificadoDeDex(d, f.valueType, f.value, f.valueWidth)
				cl.estaticos[clave] = valor
				cl.estaticosIniciales[clave] = valor
			}
			for _, f := range cd.instanceFields {
				if int(f.fieldIdx) >= len(d.fields) {
					continue
				}
				declarado := d.fields[f.fieldIdx]
				cl.camposDeclarados[declarado.name] = declarado
				cl.camposEstaticos[declarado.name] = false
			}
			p.clases[c.name] = cl
		}
	}
	return p, nil
}

// descDeProto arma el descriptor de un proto: es la firma con la que se busca un método.
func descDeProto(p dexProto) string {
	return "(" + strings.Join(p.params, "") + ")" + p.returnType
}

// claveCampo nombra un campo por dueño y nombre. El tipo no entra: un mismo nombre en dos clases de
// la misma jerarquía sí tiene que distinguirse, y eso lo da el dueño.
func claveCampo(f dexField) string { return f.owner + "." + f.name }

// valorCodificado traduce el encoded_value de un estático a un valor de la máquina.
func valorCodificado(vf byte, v uint64, ancho byte) any {
	switch vf & 0x1f {
	case valueInt:
		return int32(valorConSigno(v, ancho))
	case valueLong:
		return valorConSigno(v, ancho)
	case valueFloat:
		return math.Float32frombits(uint32(v))
	case valueDouble:
		return math.Float64frombits(v)
	case valueShort:
		return int32(valorConSigno(v, ancho))
	case valueChar:
		return int32(uint16(v))
	case valueByte:
		return int32(valorConSigno(v, ancho))
	case valueBool:
		return v != 0
	}
	return nil
}

// Resuelve VALUE_STRING en el pool del DEX propietario, no en el principal de multidex.
func valorCodificadoDeDex(d *dexFile, vf byte, v uint64, ancho byte) any {
	if vf&0x1f == valueString {
		if d != nil && v < uint64(len(d.strings)) {
			return d.strings[v]
		}
		return nil
	}
	return valorCodificado(vf, v, ancho)
}

// encoded_value almacena enteros con el menor número de bytes posible. El tamaño forma parte
// del dato: 0x9c como VALUE_INT de un byte es -100, no 156. Mantener el ancho hasta aquí evita
// confundir el payload sin signo con el valor Java ya extendido.
func valorConSigno(v uint64, ancho byte) int64 {
	if ancho == 0 || ancho >= 8 {
		return int64(v)
	}
	bits := uint(ancho) * 8
	return int64(v<<(64-bits)) >> (64 - bits)
}

// valorCero es el cero del tipo de un campo o de un retorno: así una lectura de algo que nadie
// escribió no revienta y tampoco devuelve un valor que parezca medido.
func valorCero(tipo string) any {
	if tipo == "" {
		return nil
	}
	switch tipo[0] {
	case 'Z', 'B', 'S', 'C', 'I':
		return int32(0)
	case 'J':
		return int64(0)
	case 'F':
		return float32(0)
	case 'D':
		return float64(0)
	}
	return nil
}

// anchoDe son las palabras que ocupa un valor de ese tipo: dos para `long` y `double`.
func anchoDe(tipo string) int {
	if tipo != "" && (tipo[0] == 'J' || tipo[0] == 'D') {
		return 2
	}
	return 1
}

// clicCompose asocia un idRef sintético con el lambda que la app entregó a un modifier clicable.
type clicCompose struct {
	clave       string
	fn          *objetoDalvik
	asociaTexto bool
	indiceTexto int
}

type ranuraCompose struct {
	fn   any
	args []any
}

// composicionActiva es el estado de una composición que nació de un `setContent` ejecutado desde el
// dex. Los textos que el composable publica se guardan aquí para que el modelo los lea sin inventarlos.
type composicionActiva struct {
	activa     bool
	raices     map[*objetoDalvik]bool
	pila       []*objetoDalvik
	recordados map[string]any
	// grupos es la pila de claves de los `startReplaceGroup` que el dex abre para cada `remember`.
	// La clave es un entero de localización de fuente del propio dex: ni nombre de clase ni texto
	// inventado. La ruta de grupos abiertos identifica el slot sin depender del orden de llamadas.
	grupos []string
	// slotActual es la clave devuelta por el último `rememberedValue`, para que
	// `updateRememberedValue` escriba exactamente el slot que se leyó.
	slotActual string
	// slotsSinGrupo cuenta los `rememberedValue` que llegaron sin un `startReplaceGroup` abierto.
	slotsSinGrupo int
	// enInvocacion es el guard de reentrada del despacho de contenido: se clave por slot de Compose,
	// no por objeto, para que el mismo lambda pueda ejecutarse en dos slots distintos sin que un
	// bucle de delegación vuelva a entrar en el slot que ya está en curso.
	enInvocacion map[string]bool
	// sitioIdentidad distingue los `rememberedValue` que comparten clave de fuente: es la identidad
	// del code_item que lee el slot, estable dentro de la ejecución y sin nombres de la APK.
	sitioIdentidad string
	// pcActual es la palabra del code_item que se está ejecutando. Entrar en la identidad del slot
	// distingue dos `rememberedValue` de un mismo cuerpo que comparten grupo (medido: el continuation
	// de un `LaunchedEffect` sustituía al `MutableState` vecino y su `getValue` daba nulo).
	pcActual int
	// enLambda cuenta las reentradas anidadas de un mismo lambda para cortar ciclos sin impedir
	// el anidamiento legítimo de un composable.
	enLambda map[*objetoDalvik]int
	// lazyBuilders evita volver a ejecutar un callsite de LazyColumn en la segunda pasada que el
	// preview aún no modela como recomposición. Se reinicia con cada composición.
	lazyBuilders map[string]bool
	emitidos     []string
	// clics guarda los `Function0` que el propio dex pasa a `selectable`/`clickable` de Compose,
	// con un idRef sintético estable por orden de emisión. La barra del cell se publica con esos
	// ids y `pulsa` invoca el lambda real: sin esto la portada se ve pero no responde.
	clics []clicCompose
	// ranuras conserva los callbacks actuales de Scaffold para actualizar un estado local sin volver
	// a construir la Transition de Navigation, que el preview aún no conserva entre recomposiciones.
	ranuras []ranuraCompose
	// proveidos es la pila de marcos que los `CompositionLocalProvider` del dex entregan al
	// Composer. Cada `startProviders`/`startProvider` abre un marco y su `end` lo cierra; `consume`
	// busca de la cima al fondo para que el valor más reciente gane, sin mirar nombres de la APK.
	proveidos [][]*objetoDalvik
	// vistaRaiz es el ComposeView que el Android host pondría en el árbol. Sus propietarios son
	// la Activity que arrancó setContent y lo reutilizan los CompositionLocal Android.
	vistaRaiz *objetoDalvik
	// composer es la instancia que recibió el contenido raíz y se reutiliza en una pasada síncrona.
	composer *objetoDalvik
	// transiciones son los AnimatedContent que ejecutaron el destino inicial; se habilitan de nuevo
	// al comenzar una recomposición provocada por una acción del usuario.
	transiciones []*objetoDalvik
	// enDefecto corta la recursión: el valor por defecto de un local puede consumir otros locales.
	enDefecto bool
	// booleanoLocal guarda el ultimo valor booleano que un CompositionLocal entrego en esta
	// composicion. La seleccion de contenido de una escena responsive usa ese valor, no el cero
	// que el compilador dejo capturado en el lambda.
	booleanoLocal int32
}

func nuevaComposicion() *composicionActiva {
	return &composicionActiva{raices: map[*objetoDalvik]bool{}, recordados: map[string]any{}}
}

// composicionDe garantiza el estado de composición de la máquina sin crear una nueva en cada llamada.
func (m *maquinaDalvik) composicionDe() *composicionActiva {
	if m.composicion == nil {
		m.composicion = nuevaComposicion()
	}
	return m.composicion
}

// claveGrupoCompose convierte el argumento de `startReplaceGroup` en una clave estable. El
// compilador de Compose pasa un entero de localización de fuente; si el dex entrega otro tipo, se
// usa su representación, sin leer nombres de clase ni fabricar texto de la app.
func claveGrupoCompose(v any) string {
	if n, err := aInt32(v); err == nil {
		return strconv.FormatInt(int64(n), 10)
	}
	if n, err := aInt64(v); err == nil {
		return strconv.FormatInt(n, 10)
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// slotComposeDevuelto es la identidad del valor recordado que se está leyendo o escribiendo: la
// ruta de los grupos Replace abiertos, o una clave de orden cuando no hay ninguno abierto.
func slotComposeDevuelto(comp *composicionActiva) string {
	var clave string
	if len(comp.grupos) == 0 {
		clave = "orden:" + strconv.Itoa(comp.slotsSinGrupo)
	} else {
		clave = strings.Join(comp.grupos, "/")
	}
	if comp.sitioIdentidad == "" {
		return clave
	}
	return clave + "@" + comp.sitioIdentidad + ":" + strconv.Itoa(comp.pcActual)
}

// marcadorComposer distingue el Composer que esta máquina entregó al composable raíz de cualquier
// objeto que la app haya podido crear con la misma clase.
const marcadorComposer = "compose.composer"

// composerSintetico fabrica el Composer que recibe el composable raíz: un objeto no nulo enlazado a
// la composición viva. Sin él el primer `changedInstance` del cuerpo caía en el guardián de receptor
// nulo antes de que la app pudiera pedir un solo texto.
func (m *maquinaDalvik) composerSintetico() *objetoDalvik {
	return &objetoDalvik{clase: "Landroidx/compose/runtime/Composer;", campos: map[string]any{
		marcadorComposer: true,
	}}
}

// maquinaDalvik es el estado de una ejecución.
// marcoTrazaDalvik registra solo marcos realmente ejecutados por el intérprete.
type marcoTrazaDalvik struct {
	clase, metodo string
	dex           *dexFile
	item          *codeItem
	pc            int
}

// archivoFuenteDex lee source_file_idx de la definición exacta del DEX, sin derivarlo del nombre.
func archivoFuenteDex(d *dexFile, clase string) (string, bool) {
	if d == nil {
		return "", false
	}
	tabla := d.tableOff["class_defs"]
	n, off := tabla[0], tabla[1]
	if uint64(off)+uint64(n)*32 > uint64(len(d.raw)) {
		return "", false
	}
	for i, c := range d.classes {
		if c.name != clase {
			continue
		}
		if uint32(i) >= n {
			return "", false
		}
		base := uint64(off) + uint64(i)*32
		idx := dexLittleEndian.Uint32(d.raw[base+16 : base+20])
		if uint64(idx) >= uint64(len(d.strings)) {
			return "", false
		}
		return d.strings[idx], true
	}
	return "", false
}

// posicionTrazaDalvik interpreta las posiciones y cambios de archivo del debug_info_item DEX.
func posicionTrazaDalvik(d *dexFile, it *codeItem, pc int, archivo string, conArchivo bool) (int32, string, bool) {
	if d == nil || it == nil || it.debugInfoOff == 0 || pc < 0 {
		return -1, archivo, conArchivo
	}
	off := it.debugInfoOff
	start, off, err := d.uleb(off)
	if err != nil {
		return -1, archivo, conArchivo
	}
	n, off, err := d.uleb(off)
	if err != nil || uint64(n) > uint64(len(d.raw)) {
		return -1, archivo, conArchivo
	}
	for i := uint32(0); i < n; i++ {
		_, off, err = d.uleb(off)
		if err != nil {
			return -1, archivo, conArchivo
		}
	}
	addr, line, found := uint64(0), int64(start), int32(-1)
	fuente, hayFuente := archivo, conArchivo
	for uint64(off) < uint64(len(d.raw)) {
		op := d.raw[off]
		off++
		switch op {
		case 0:
			return found, fuente, hayFuente
		case 1:
			var delta uint32
			delta, off, err = d.uleb(off)
			addr += uint64(delta)
		case 2:
			var delta int32
			delta, off, err = d.sleb(off)
			line += int64(delta)
		case 3, 4, 5, 6:
			count := 1
			if op == 3 {
				count = 3
			}
			if op == 4 {
				count = 4
			}
			for i := 0; i < count; i++ {
				_, off, err = d.uleb(off)
				if err != nil {
					return -1, archivo, conArchivo
				}
			}
		case 9:
			var idx uint32
			idx, off, err = d.uleb(off)
			if idx == 0 {
				archivo, conArchivo = "", false
			} else if uint64(idx-1) < uint64(len(d.strings)) {
				archivo, conArchivo = d.strings[idx-1], true
			} else {
				return -1, fuente, hayFuente
			}
		case 7, 8:
		default:
			addr += uint64((op - 10) / 15)
			line += int64(int((op-10)%15) - 4)
			if addr > uint64(pc) {
				return found, fuente, hayFuente
			}
			if line >= 0 && line <= 2147483647 {
				found = int32(line)
				fuente, hayFuente = archivo, conArchivo
			}
		}
		if err != nil {
			return -1, fuente, hayFuente
		}
		if addr > uint64(pc) {
			return found, fuente, hayFuente
		}
	}
	return -1, fuente, hayFuente
}
func lineaTrazaDalvik(d *dexFile, it *codeItem, pc int) int32 {
	n, _, _ := posicionTrazaDalvik(d, it, pc, "", false)
	return n
}
func elementoTrazaDalvik(clase, metodo string, linea int32) *objetoDalvik {
	return &objetoDalvik{clase: "Ljava/lang/StackTraceElement;", campos: map[string]any{"StackTraceElement.clase": claseCorta(clase), "StackTraceElement.metodo": metodo, "StackTraceElement.linea": linea}}
}
func (m *maquinaDalvik) capturaTrazaDalvik(hilo bool) *arregloDalvik {
	datos := make([]any, 0, len(m.marcosTraza)+1)
	if hilo {
		datos = append(datos, elementoTrazaDalvik("Ljava/lang/Thread;", "getStackTrace", -1))
	}
	for i := len(m.marcosTraza) - 1; i >= 0; i-- {
		f := m.marcosTraza[i]
		if !hilo && f.metodo == "<init>" && m.esThrowableDe(f.clase) {
			continue
		}
		archivo, ok := archivoFuenteDex(f.dex, f.clase)
		linea, archivo, ok := posicionTrazaDalvik(f.dex, f.item, f.pc, archivo, ok)
		elemento := elementoTrazaDalvik(f.clase, f.metodo, linea)
		if ok {
			elemento.campos["StackTraceElement.archivo"] = archivo
		}
		datos = append(datos, elemento)
	}
	return &arregloDalvik{tipo: "[Ljava/lang/StackTraceElement;", datos: datos}
}
func (m *maquinaDalvik) guardaTrazaDalvik(obj *objetoDalvik) {
	if obj != nil && obj.campos["throwable.stackTrace"] == nil {
		obj.campos["throwable.stackTrace"] = m.capturaTrazaDalvik(false)
	}
}

type maquinaDalvik struct {
	marcosTraza      []marcoTrazaDalvik
	charsetUTF8      *objetoDalvik
	clasesPrimitivas map[string]*objetoDalvik
	emptySetJava     *objetoDalvik

	inputListeners   []*registroInputDalvik
	recrearPendiente bool
	prog             *programaDalvik
	tabla            *tablaRecursos
	// androidSystemProfile keeps platform ELFs separate from each app's private ROM.
	androidSystemProfile *nativearm64.AndroidGuestSystemProfile
	// apk y apkPackage permiten que Resources resuelva archivos del APK actual sin acceder al
	// filesystem del host. La vista previa retiene el lector ZIP de la entrada que ya abrió.
	apk                 *zip.Reader
	tablaInflado        *tablaRecursos // tabla de recursos viva para inflados tras hot swap
	zipReaders          map[*objetoDalvik]*zip.Reader
	apkPackage          string
	apkVersion          string
	apkVersionCode      int32
	apkTargetSDK        int32
	apkApplicationFlags int32
	apkCertificate      []byte
	manifest            *contextoVista
	recursosRawAbiertos []string
	elementosSAX        int
	intentosSAX         int
	callbacksSAX        int
	errorSAX            string
	pasos               int
	capturas            []capturaTexto
	consola             []lineaConsola
	avisos              []string
	// peticionesPermisos son las peticiones de permisos que la app hizo en esta ejecución, en orden.
	// Cada una se anota al pedirse y se marca como entregada cuando su callback termina.
	peticionesPermisos []peticionPermisosGuardada
	// concederTrasPeticion simula el diálogo del sistema: los permisos que la ROM concede se ven
	// denegados en el primer `checkSelfPermission` y se resuelven al pedirlos, para que la rama
	// «concedido» del callback sea alcanzable. Lo pide una orden del guion o el hospedador; por
	// defecto está apagado y la ROM se lee como antes.
	concederTrasPeticion bool
	// permisosResueltos reúne los permisos cuya petición ya pasó por `requestPermissions` en esta
	// sesión. Solo allí deja de aplicarse la denegación simulada.
	permisosResueltos map[string]bool
	vistos            map[string]bool
	// avisosClave acelera el reconocimiento de avisos repetidos antes de formatearlos; `vistos`
	// sigue siendo la verdad, esta clave solo evita trabajo cuando la respuesta ya se sabe.
	avisosClave map[claveAviso]bool
	// peticionesRed es el registro de intenciones de esta ejecución. Se publica al final y no abre
	// nada: es la frontera entre «la app pidió esto» y «la página decidió entregarlo».
	peticionesRed []intencionRedWisp
	// respuestasRed son las respuestas reales que la página entregó por `go.env`, indexadas por URL.
	respuestasRed map[string]respuestaRedWisp
	// redCargada evita releer el entorno en cada uno de los nueve métodos de la familia 5.
	redCargada bool
	// redConEntrada distingue «la página no dio ninguna respuesta» (seguimos con el valor de siempre)
	// de «dio respuestas pero no para esta URL» (no se inventa el 200: se devuelve 0 y se avisa).
	redConEntrada bool
	// leeRed es el punto de inyección de la capa de lectura del entorno, en preview.go. Con nil se
	// usa el entorno real; una prueba puede hacerlo fallar sin traer red al intérprete.
	leeRed lectorRed
	// avisosRecortados cuenta los avisos distintos que NO cupieron en `avisosMaximos`. El modelo
	// publica al final un marcador sintético con este número: sin él, un registro recortado
	// parecería completo y una aproximación podría confundirse con una ejecución cubierta.
	avisosRecortados int
	layoutID         uint32
	oyentes          []oyenteRegistrado
	// conexiones son los ServiceConnection activos de esta actividad. El servicio y su binder viven
	// en programaDalvik; esta lista solo conserva el dueño del callback para `unbindService`.
	conexiones []*objetoDalvik
	// callbacks de bindService se entregan tras onResume, que es cuando el framework publica la
	// conexión al hilo de UI. No se ejecutan dentro del onCreate que solicitó la ligadura.
	vinculosServicioPendientes []vinculoServicioDalvik
	// las listas que `setAdapter` dejó armadas y los `OnItemClickListener` que se registraron
	// sobre ellas: es lo que convierte `--pulsar id/lista:fila` en un clic por posición.
	listas      []*objetoDalvik
	oyentesItem []oyenteItemRegistrado
	interaccion int
	profundidad int
	// la instancia de la actividad que corre `onCreate`: es el receptor de un `android:onClick`
	// declarado en el layout, que el framework resuelve contra el contexto de la vista
	actividad *objetoDalvik
	// las vistas que `findViewById` ya devolvió, por id: un `android:onClick` recibe la misma
	// instancia que la app tocó, no una copia con el id puesto
	vistas map[uint32]*objetoDalvik
	// el `android:text` que el layout declara para cada id, por si la vista se crea después del
	// inflado (un `findViewById` dentro del `onClick`, por ejemplo): el framework no devuelve una
	// vista vacía, devuelve la que ya trae su texto
	textosDeLayout map[uint32]string
	// attributeSetsDeLayout conserva los atributos tipados del AXML para la vista inflada. Los
	// constructores de vistas propias y Context.obtainStyledAttributes consultan este objeto en
	// vez de recibir un AttributeSet nulo cuando el layout sí lo declara.
	attributeSetsDeLayout map[uint32]*objetoDalvik
	attributeSetsPorClase map[string]*objetoDalvik
	// lo que el layout dice de cada vista con id: su tipo (para rechazar por nombre una orden que no
	// le corresponde), su `android:checked` y los RadioButton de cada RadioGroup
	tiposVista map[uint32]string
	marcas     map[uint32]bool
	pistas     map[uint32]string
	// visibilidadesDeLayout es lo que el AXML declara con android:visibility. El inflado entrega la
	// vista con ese estado puesto, así que isShown() debe verla oculta antes de que la app la
	// cambie: sin esto un panel declarado gone parecía mostrado y el primer clic lo cerraba.
	visibilidadesDeLayout map[uint32]int
	// recursos guarda el último drawable que la app puso en cada vista con `setImageResource`, por
	// identidad de objeto. Dos filas del mismo layout son vistas distintas y pueden pedir drawables
	// distintos: la clave es el puntero, no el id de recurso, para no confundirlas ni perder una
	// ImageView creada en código, que no tiene id con el que emparejarla.
	recursos map[*objetoDalvik]uint32
	// bitmaps guarda el último Bitmap nativo que la app puso en cada ImageView. La identidad de la
	// vista permite que un setImageBitmap posterior sustituya el drawable anterior sin mezclar filas.
	bitmaps map[*objetoDalvik]*nativearm64.GuestBitmap
	// imagenActualizada conserva incluso el reemplazo vacío de setImageBitmap(null),
	// setImageResource(0) o setImageDrawable: el layout no debe resucitar un android:src anterior.
	imagenActualizada map[*objetoDalvik]bool
	// marcasConocidas son las vistas cuyo estado se sabe (lo declaró el layout o alguien las tocó):
	// las únicas que el resultado publica
	marcasConocidas map[uint32]bool
	// gruposRadio lleva, por id del RadioGroup, los ids de sus RadioButton: marcar uno desmarca el
	// resto del grupo, como el framework. grupoDe hace el camino inverso.
	gruposRadio map[uint32][]uint32
	grupoDe     map[uint32]uint32
	// el recorrido de actividades: cada `startActivity` deja aquí la clase destino y el bucle de
	// `ejecutaOnCreateNavegando` abre la siguiente pantalla; `finish()` pide volver a la anterior
	pendiente string
	terminada bool
	arrancada bool
	// las actividades que el manifiesto declara, por descriptor: fuera de esta lista no se lanza
	// nada, porque en el aparato tampoco se puede arrancar una actividad no declarada
	declaradas map[string]bool
	// ciclo de vida que esta máquina ejecutó, para el registro del resultado
	ciclo []string
	// registro es el ciclo compartido por todas las pantallas, en orden real: una actividad que se
	// pausa anota antes de que la siguiente arranque, y al volver sigue donde tocaba
	registro *[]string
	// el Intent con el que se abrió esta actividad, para `getIntent`; nil en la lanzadora
	intent *objetoDalvik
	// el Intent que un `startActivity` acaba de entregar: el bucle de navegación lo pasa a la
	// máquina de la actividad nueva
	intentoSaliente *objetoDalvik
	// almacen es el SharedPreferences de la ejecución: en memoria, sin ficheros, y compartido por
	// todas las actividades y por la instancia recreada
	almacen *almacenPreferencias
	// rom es el árbol fijo de un solo almacenamiento sobre el que se evalúan las operaciones de
	// java.io.File. Se comparte con las pantallas que se abren y con la actividad recreada.
	rom *romDalvik
	// contenedores guarda, por id de vista, los hijos que la app añadió por código: los que no
	// tienen id también cuentan, porque el modelo los pinta igual que los del adaptador.
	contenedores map[uint32][]*objetoDalvik
	// listaRefrescada es el id del contenedor al que la app acaba de llamar removeAllViews. En el
	// gestor es id/drive_list (0x7f030001), no id/list: el modelo publica sus filas en id/list, que
	// es el nodo de lista que se enseña, sin confundirlas con los botones de los diálogos.
	listaRefrescada uint32
	// bundleInicial es el `savedInstanceState` con el que arranca esta máquina: nil salvo que venga
	// de una recreación, que es cuando el framework lo entrega no nulo
	bundleInicial *objetoDalvik
	// dialogos es la pila de `AlertDialog` propios abiertos en esta pantalla, del más antiguo al
	// que está delante; pulsar un botón cierra el de arriba, como el framework
	dialogos []*objetoDalvik
	// menu es el menú de opciones que `onCreateOptionsMenu` construyó para esta pantalla; nil hasta
	// que el guion pide abrirlo. `menuAbierto` es si quedó desplegado y `menuSeleccionado`, el id del
	// último ítem que se pulsó (ya cerrado).
	menu             *objetoDalvik
	menuAbierto      bool
	menuSeleccionado string
	// toast es el último texto que la app mostró con `Toast.show`, el aviso efímero del modelo
	toast string
	// uuidGenerados asigna ids estables dentro de una ejecución. Navigation solo necesita una
	// identidad no nula para cada NavBackStackEntry; el preview no aporta entropía del sistema.
	uuidGenerados uint64
	// snackbar es el texto del último `Snackbar.make(...).show()` de esta ejecución. Se publica al
	// terminar y no viaja en la instantánea: es efímero, no estado persistido de la sesión.
	snackbar string
	// estadoGuardado es lo que la última `onSaveInstanceState` dejó en el Bundle, para publicarlo
	estadoGuardado map[string]any
	// reloj es el tiempo lógico de la app, compartido por todas las pantallas: no hay hilos ni reloj
	// de pared, y solo el guion (`--avanzar N`) lo mueve
	reloj *int64
	// hiloPrincipal es el único Thread de la vista previa. `Thread.currentThread()` y
	// `Looper.getThread()` tienen que devolver LA MISMA instancia: AndroidX comprueba la identidad
	// en `enforceMainThreadIfNeeded` y con dos objetos distintos lanza «must be called on the main
	// thread» (medido en newpipe y libre memory game).
	hiloPrincipal *objetoDalvik
	// mainLooper es el Looper estable de la única cola que representa esta vista previa. El SDK
	// devuelve la misma identidad en getMainLooper(), myLooper() y Handler.getLooper().
	mainLooper *objetoDalvik
	// choreographer conserva la instancia del callback de frame del perfil. Sus cuadros entran en
	// la misma cola de tiempo lógico que los Handler; no hay reloj ni pantalla del host.
	choreographer *objetoDalvik
	// wallpaperVisible es el estado de visibilidad que informa el perfil al WallpaperService. No hay
	// una pantalla ni un Surface real; por defecto el servicio empieza oculto.
	wallpaperVisible bool
	// memoriaPerfilBytes es la capacidad determinista que ven las consultas de ActivityManager.
	// Es un perfil lógico de preview, no una lectura de la memoria del navegador o del dispositivo.
	memoriaTotalBytes      int64
	memoriaDisponibleBytes int64
	memoriaUmbralBytes     int64
	// runtime sintetiza Runtime.getRuntime(); availableProcessors informa un procesador porque la
	// máquina no crea trabajadores concurrentes y ejecuta las tareas en un solo hilo lógico.
	runtime          *objetoDalvik
	virtualProcessID int32
	virtualProcesses []nativearm64.VirtualSubprocessExecution
	// timeUnits conserva las instancias singleton de las constantes enum usadas por el JDK.
	timeUnits map[string]*objetoDalvik
	// classLoader es el cargador sintético común a las clases DEX de esta APK.
	classLoader *objetoDalvik
	// cola son las tareas diferidas que esta pantalla posteó. Al cubrir una actividad sus tareas
	// dejan de correr, como el Handler de una pantalla que ya no está delante.
	cola []tareaReloj
	// uiDiferidos es una pila de los Runnable que `Activity.runOnUiThread` posteó dentro de cada
	// cuerpo en ejecución. En el aparato ese método no corre el Runnable en el acto cuando lo llama
	// un hilo de trabajo: lo deja en la cola del hilo de la interfaz, que lo despacha cuando el cuerpo
	// que lo posteó termina. Aquí no hay hilos, pero sí un orden: el cuerpo termina antes de que el
	// Runnable corra, de modo que los `iput` que hizo después de la llamada ya están visibles.
	uiDiferidos [][]*objetoDalvik
	// enArranque distingue el drenaje inicial —onCreate y lo que posteó sin retraso— del guion de
	// órdenes del usuario. Solo durante el arranque se postea `runOnUiThread`: es el tramo en que
	// el cuerpo que llamó puede seguir escribiendo campos después de la llamada. Tras el primer
	// clic o tecleo se conserva la ejecución en el acto de las órdenes ya medidas.
	enArranque   bool
	enWorkerJava bool
	// composicion es el estado del Compose que arrancó de un setContent del dex. Nil mientras la
	// actividad no haya pedido uno; en ese caso el modelo sigue saliendo por el camino del layout.
	composicion *composicionActiva
	// composeVacio es el marcador Empty de Compose, uno por ejecución. El dex compara por identidad
	// `rememberedValue` con `Companion.getEmpty`; dos objetos distintos le hacen creer que ya hay un
	// valor cacheado y le entregan el marcador al cálculo, que no tiene `invoke` y deja un State nulo.
	composeVacio *objetoDalvik
	// tareas es cuántas tareas ejecutó la cola y encoladas el orden de encolado siguiente
	tareas    int
	encoladas int
	// cortada recuerda que la cola se detuvo por la salvaguarda: el reloj no puede publicar un
	// destino que no se ejecutó
	cortada bool
	// cortes reúne las salvaguardas alcanzadas por esta pantalla durante la sesión.
	cortes []corteEjecucion
	// diagnosticos conserva metadatos solo para los avisos que tienen una categoría explícita.
	diagnosticos []diagnosticoEjecucion
	// diagnosticosClave evita reformatear una API sin stub que se repite en el mismo caller.
	diagnosticosClave map[claveDiagnosticoEjecucion]bool
	// intentosNativos conserva cada llamada System.load* una vez por contexto.
	intentosNativos       []intentoCargaNativa
	intentosNativosVistos map[intentoCargaNativa]bool
	// nativeArrays mantiene la identidad Java↔JNI de los float[] ya pasados a una DSO; las
	// llamadas sucesivas actualizan el mismo handle en vez de reservar copias por interacción.
	nativeArrays map[*arregloDalvik]uint64
	// nativeByteArrays mantiene la identidad de los byte[] empaquetados al entrar en una DSO.
	nativeByteArrays map[*arregloDalvik]uint64
	// nativeBooleanArrays mantiene la identidad de los boolean[] empaquetados al entrar en una DSO.
	nativeBooleanArrays map[*arregloDalvik]uint64
	// nativeIntArrays mantiene la identidad de los int[] empaquetados al entrar en una DSO.
	nativeIntArrays map[*arregloDalvik]uint64
	// nativeLongArrays mantiene la identidad de los long[] empaquetados al entrar en una DSO.
	nativeLongArrays map[*arregloDalvik]uint64
	// nativeCharArrays y nativeShortArrays conservan los handles de los arreglos UTF-16 de JNI.
	nativeCharArrays  map[*arregloDalvik]uint64
	nativeShortArrays map[*arregloDalvik]uint64
	// nativeDoubleArrays conserva la identidad de los double[] empaquetados al entrar en una DSO.
	nativeDoubleArrays map[*arregloDalvik]uint64
	// metodoActual es el cuerpo Dalvik activo, para dar contexto a avisos tipados.
	metodoActual string
	// origenAPIActual es el owner simbólico del method_id en invoca. La jerarquía del receptor
	// sirve para elegir un stub, pero no debe reemplazar el origen declarado de la llamada.
	origenAPIActual string
	// pasosBase es el valor de `pasos` al arrancar la tarea en curso: el límite de pasos se mide
	// desde ahí, así que cada tarea de la cola tiene su propio presupuesto
	pasosBase        int
	presupuestoPasos int
	// dibujo es el lienzo que recoge las operaciones del `onDraw` de una vista propia mientras
	// corre; fuera de una llamada de dibujo es nil y los stubs de Canvas no anotan nada.
	dibujo *dibujoVista
	// bufferDeReset es el último arreglo que el propio dex entregó a
	// TrieNodeBaseIterator.reset. Un TrieNode que no materializó su campo `buffer` no puede
	// inventar entradas: se siembra con ese arreglo real, sin tocar `valorCero`, `aget`,
	// `check-cast` ni `esDe`.
	bufferDeReset any
}

func (m *maquinaDalvik) agregaCorte(corte corteEjecucion) {
	for _, anterior := range m.cortes {
		if anterior.Tipo == corte.Tipo && anterior.Actividad == corte.Actividad &&
			anterior.Metodo == corte.Metodo && anterior.Destino == corte.Destino {
			return
		}
	}
	m.cortes = append(m.cortes, corte)
}

type oyenteRegistrado struct {
	oyente any
	vista  any
	// `metodo` solo lo llevan los oyentes declarativos (`android:onClick="sumar"`): el nombre del
	// método a llamar en `oyente`. Un `setOnClickListener` lo deja vacío y se usa `onClick`.
	metodo string
}

// almacenPreferencias es el SharedPreferences de la ejecución: un mapa por nombre de fichero. Vive
// en memoria y no toca el disco; la ejecución lo publica en el modelo para que otra la reproduzca.
type almacenPreferencias struct {
	ficheros map[string]map[string]any
	// sucio dice si hubo alguna escritura desde el último volcado, para no recopiar el almacén
	// cuando la ejecución solo lo consulta.
	sucio bool
	// volcadoCache es la última copia publicada. Se reutiliza mientras no haya escrituras nuevas;
	// los consumidores solo leen el mapa, así que devolver la misma copia no altera el modelo.
	volcadoCache map[string]map[string]any
}

func nuevoAlmacenPreferencias() *almacenPreferencias {
	return &almacenPreferencias{ficheros: map[string]map[string]any{}}
}

// de devuelve las claves de un fichero y lo crea si no existe, como hace `getSharedPreferences`.
func (a *almacenPreferencias) de(fichero string) map[string]any {
	if a == nil {
		return map[string]any{}
	}
	if a.ficheros == nil {
		a.ficheros = map[string]map[string]any{}
	}
	claves := a.ficheros[fichero]
	if claves == nil {
		claves = map[string]any{}
		a.ficheros[fichero] = claves
	}
	return claves
}

// escribe guarda una clave en un fichero del almacén y marca el cambio, para que `volcado`
// reutilice su copia mientras no haya escrituras nuevas. `apply`, además, marca la creación del
// fichero aunque el editor viniera vacío. El fichero no se crea al leerlo.
func (a *almacenPreferencias) escribe(fichero, clave string, valor any) {
	if a == nil {
		return
	}
	a.sucio = true
	a.de(fichero)[clave] = valor
}

// volcado devuelve el almacén para publicarlo; nil cuando no se escribió ninguna preferencia, para
// no inventar un campo vacío en el modelo.
func (a *almacenPreferencias) volcado() map[string]map[string]any {
	if a == nil || len(a.ficheros) == 0 {
		return nil
	}
	if !a.sucio && a.volcadoCache != nil {
		return a.volcadoCache
	}
	salida := make(map[string]map[string]any, len(a.ficheros))
	for nombre, claves := range a.ficheros {
		copia := make(map[string]any, len(claves))
		for k, v := range claves {
			copia[k] = v
		}
		salida[nombre] = copia
	}
	a.volcadoCache = salida
	a.sucio = false
	return salida
}

// peticionPermisosGuardada es el rastro de un `requestPermissions` que la app hizo. La petición
// queda pendiente desde que se registra y se entrega al callback de la actividad con los resultados
// que ya tiene la ROM: solo `--permiso` concede, la llamada nunca cambia el consentimiento.
type peticionPermisosGuardada struct {
	codigo     int32
	permisos   []string
	resultados []int32
	entregada  bool
	// helper la distingue de las peticiones reales: la sintetiza el estudio cuando la ROM deniega
	// un acceso que la app nunca pidió. Es una ayuda del emulador de desarrollo, no Android.
	helper bool
}

// codigoPeticionHelper es el código asignado a la petición sintética del estudio. El dex no lo
// consulta: el Gestor real no declara onRequestPermissionsResult, así que no se entrega ningún
// callback y la petición se publica sin resolver.
const codigoPeticionHelper int32 = -1

// appInstaladaSembrada es una fila del PackageManager de la ROM: el paquete y la etiqueta visible
// que la app lee por ApplicationInfo, más la actividad con la que se abriría. Las filas salen del
// campo `apps` del JSON cuando la ROM lo trae (las apps instaladas reales de la página); sin ese
// campo se usa la lista sembrada de compatibilidad, que es contenido literal del oráculo del cell.
type appInstaladaSembrada struct {
	paquete   string
	etiqueta  string
	actividad string
}

// appsSembradas son las seis apps de la ROM sin `apps`, conservadas para las pruebas antiguas y para
// el JSON sembrado dentro del binario. En uso real la página entrega sus apps instaladas en el JSON.
var appsSembradas = []appInstaladaSembrada{
	{paquete: "com.android.cts.priv.ctsshim", etiqueta: "com.android.cts.priv.ctsshim"},
	{paquete: "com.android.uwb.resources", etiqueta: "System UWB Resources"},
	{paquete: "com.android.cornercutout", etiqueta: "Corner cutout"},
	{paquete: "com.android.adprivacy", etiqueta: "Ad Privacy"},
	{paquete: "com.android.doublecutout", etiqueta: "Double cutout"},
	{paquete: "com.google.android.telephony.storage", etiqueta: "Phone and Messaging Storage"},
}

// appsDelPackageManager es la única fuente del `getInstalledPackages` del emulador. Con `apps` en el
// JSON se publican exactamente las apps instaladas que la página registró, en su orden; sin ese
// campo cae la lista sembrada de compatibilidad. Un `apps: []` legítimo no se rellena con las seis.
func appsDelPackageManager(m *maquinaDalvik) []appInstaladaSembrada {
	rom := m.romActiva()
	if rom != nil && rom.appsDefinidas {
		return rom.apps
	}
	return appsSembradas
}

// paqueteSembrado arma el `PackageInfo` y su `ApplicationInfo` con las claves de campo que el dex
// lee por `iget`: el paquete, la etiqueta y una ruta con forma de apk, sin tocar ningún fichero.
func paqueteSembrado(app appInstaladaSembrada) *objetoDalvik {
	ruta := "/data/app/" + app.paquete + "/base.apk"
	info := &objetoDalvik{clase: "Landroid/content/pm/ApplicationInfo;", campos: map[string]any{
		"app.etiqueta": app.etiqueta,
		"Landroid/content/pm/ApplicationInfo;.packageName":     cadenaObjeto(app.paquete),
		"Landroid/content/pm/ApplicationInfo;.sourceDir":       cadenaObjeto(ruta),
		"Landroid/content/pm/ApplicationInfo;.publicSourceDir": cadenaObjeto(ruta),
	}}
	return &objetoDalvik{clase: "Landroid/content/pm/PackageInfo;", campos: map[string]any{
		"Landroid/content/pm/PackageInfo;.packageName":     cadenaObjeto(app.paquete),
		"Landroid/content/pm/PackageInfo;.applicationInfo": info,
		"Landroid/content/pm/PackageInfo;.sourceDir":       cadenaObjeto(ruta),
		"app.actividad": cadenaObjeto(app.actividad),
	}}
}

func applicationInfoDelApk(m *maquinaDalvik) *objetoDalvik {
	if m == nil || m.apkPackage == "" {
		return nil
	}
	paquete := m.apkPackage
	ruta := "/data/app/" + paquete + "/base.apk"
	base := "/data/data/" + paquete
	return &objetoDalvik{clase: "Landroid/content/pm/ApplicationInfo;", campos: map[string]any{
		"Landroid/content/pm/ApplicationInfo;.packageName":      cadenaObjeto(paquete),
		"Landroid/content/pm/ApplicationInfo;.sourceDir":        cadenaObjeto(ruta),
		"Landroid/content/pm/ApplicationInfo;.publicSourceDir":  cadenaObjeto(ruta),
		"Landroid/content/pm/ApplicationInfo;.dataDir":          cadenaObjeto(base),
		"Landroid/content/pm/ApplicationInfo;.nativeLibraryDir": cadenaObjeto("/data/app/" + paquete + "/lib"),
		"Landroid/content/pm/ApplicationInfo;.flags":            m.apkApplicationFlags,
		"Landroid/content/pm/ApplicationInfo;.targetSdkVersion": m.apkTargetSDK,
		"Landroid/content/pm/ApplicationInfo;.seInfo":           cadenaObjeto(fmt.Sprintf("default:targetSdkVersion=%d:complete", m.apkTargetSDK)),
		"Landroid/content/pm/ApplicationInfo;.seinfo":           cadenaObjeto(fmt.Sprintf("default:targetSdkVersion=%d:complete", m.apkTargetSDK)),
		"Landroid/content/pm/ApplicationInfo;.seInfoUser":       cadenaObjeto(fmt.Sprintf("default:targetSdkVersion=%d:complete", m.apkTargetSDK)),
		"Landroid/content/pm/ApplicationInfo;.uid":              int32(10000),
		"Landroid/content/pm/ApplicationInfo;.enabled":          int32(1),
	}}
}

// uidInvitadoDeAplicacion lee el UID del mismo ApplicationInfo virtual que expone Android.
// Nunca consulta la identidad del proceso que hospeda el emulador.
func uidInvitadoDeAplicacion(m *maquinaDalvik) int32 {
	info := applicationInfoDelApk(m)
	if info == nil {
		return 0
	}
	switch uid := info.campos["Landroid/content/pm/ApplicationInfo;.uid"].(type) {
	case int32:
		return uid
	case int:
		return int32(uid)
	default:
		return 0
	}
}

// etiquetaDeAplicacion lee la etiqueta sembrada de un `ApplicationInfo` sin confundir un receptor
// nulo con una etiqueta vacía: en ese caso no hay texto que publicar.
func etiquetaDeAplicacion(info *objetoDalvik) string {
	if info == nil {
		return ""
	}
	etiqueta, _ := info.campos["app.etiqueta"].(string)
	return etiqueta
}

// oyenteItemRegistrado es un `AdapterView.OnItemClickListener` sobre una lista: el clic llega con
// la posición de la fila, que es lo que el `OnClickListener` de una vista no puede dar.
type oyenteItemRegistrado struct {
	oyente any
	vista  any
}

// romActiva devuelve la ROM de la máquina. Las máquinas armadas a mano en las pruebas no traen ROM:
// en ese caso se siembra la de defecto para que el límite de permisos esté siempre definido.
func (m *maquinaDalvik) romActiva() *romDalvik {
	if m == nil {
		return nil
	}
	if m.rom == nil {
		if r, err := cargaRom("", nil, ""); err == nil {
			m.rom = r
		}
	}
	return m.rom
}

// quiereConcesionTrasPeticion lee las dos puertas explícitas del consentimiento simulado: la orden
// del guion y la variable del hospedador. Sin ninguna de las dos no se finge un diálogo ni se cambia
// el estado de la ROM.
func quiereConcesionTrasPeticion(eventos []eventoUsuario) bool {
	if _, definida := os.LookupEnv(claveConcederTrasPeticion); definida {
		return true
	}
	for _, e := range eventos {
		if e.Tipo == ordenConcederTrasPeticionTipo {
			return true
		}
	}
	return false
}

// permisoEnEspera dice si el permiso está todavía en la fase «el usuario no lo ha concedido» de la
// simulación. Solo cuenta mientras no se haya pedido: una vez resuelta la petición, la ROM vuelve a
// ser la única fuente, como en el aparato tras cerrar el diálogo.
func (m *maquinaDalvik) permisoEnEspera(permiso string) bool {
	return m != nil && m.concederTrasPeticion && !m.permisosResueltos[permiso]
}

// resuelvePermisos marca los permisos pedidos como ya respondidos. Se llama al publicar la petición,
// antes de entregar el callback, para que un `checkSelfPermission` dentro del propio callback lea el
// estado definitivo de la ROM.
func (m *maquinaDalvik) resuelvePermisos(permisos []string) {
	if m.permisosResueltos == nil {
		m.permisosResueltos = map[string]bool{}
	}
	for _, p := range permisos {
		m.permisosResueltos[p] = true
	}
}

// bluetoothConectado es la única fuente del estado de la radio: la ROM de la sesión. El permiso
// heredado de versiones anteriores a Android 12 también habilita las APIs clásicas; sin ninguno de
// los dos, la vista previa no finge un adaptador encendido.
func (m *maquinaDalvik) bluetoothConectado() bool {
	rom := m.romActiva()
	return rom.concedido("android.permission.BLUETOOTH_CONNECT") ||
		rom.concedido("android.permission.BLUETOOTH")
}

// entregaPermisosRespuesta llama al `onRequestPermissionsResult` que la actividad declare en el dex
// con los permisos pedidos y los resultados ya resueltos. No hay diálogo ni hilo que espere: la
// respuesta se entrega en el mismo recorrido de `requestPermissions`, con el estado que la sesión
// traía. Si la actividad no implementa el callback, la petición queda registrada pero sin entregar.
func (m *maquinaDalvik) entregaPermisosRespuesta(actividad *objetoDalvik, codigo int32,
	pedidos []string, resultados []int32) {
	if len(m.peticionesPermisos) == 0 {
		return
	}
	pendiente := &m.peticionesPermisos[len(m.peticionesPermisos)-1]
	if m.prog == nil || actividad == nil {
		m.avisa("permisos-respuesta: no hay actividad con la que entregar onRequestPermissionsResult")
		return
	}
	clase := actividad.clase
	if actividad.claseConcreta != "" {
		clase = actividad.claseConcreta
	}
	met := m.buscaMetodo(clase, "onRequestPermissionsResult", "(I[Ljava/lang/String;[I)V")
	if met == nil {
		m.avisa("permisos-respuesta: %s no declara onRequestPermissionsResult", claseCorta(clase))
		return
	}
	nombres := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: make([]any, 0, len(pedidos))}
	for _, p := range pedidos {
		nombres.datos = append(nombres.datos, cadenaObjeto(p))
	}
	valores := &arregloDalvik{tipo: "[I", datos: make([]any, 0, len(resultados))}
	for _, r := range resultados {
		valores.datos = append(valores.datos, r)
	}
	// El callback corre como cualquier otro método del dex: su `super` lo atiende el stub inerte
	// de Activity y su cuerpo decide qué pinta la app con la concesión o denegación recibida.
	_, err := m.ejecutaCuerpo(clase, met,
		[]any{actividad, codigo, nombres, valores},
		[]string{clase, "I", "[Ljava/lang/String;", "[I"})
	if err != nil {
		m.avisa("permisos-respuesta: onRequestPermissionsResult de %s falló: %v",
			claseCorta(clase), err)
		return
	}
	pendiente.entregada = true
}

// rutaDeFichero lee la ruta sembrada en el constructor de java.io.File. Está vacía solo si nadie
// la fijó: getPath/getAbsolutePath la devuelven tal cual, sin normalizar el alias del almacenamiento.
func (m *maquinaDalvik) rutaDeFichero(obj *objetoDalvik) string {
	if obj == nil {
		return ""
	}
	ruta, _ := obj.campos["file.ruta"].(string)
	return ruta
}

func (m *maquinaDalvik) baseDatosPrivados() string {
	paquete := ""
	if m != nil {
		paquete = m.apkPackage
	}
	if paquete == "" {
		paquete = paqueteDeLaApp(m)
	}
	if paquete == "" {
		return ""
	}
	return "/data/data/" + paquete
}

func (m *maquinaDalvik) esRutaPrivadaPropia(ruta string) bool {
	base := path.Clean(m.baseDatosPrivados())
	ruta = path.Clean(ruta)
	return base != "." && base != "/" && (ruta == base || strings.HasPrefix(ruta, base+"/"))
}

// aseguraDirectoriosPadrePrivados materializa solo los directorios privados que pertenecen a esta
// app. Android ya entrega /data/data/<paquete> y sus carpetas estándar; las carpetas hijas que una
// app crea con File.mkdirs se añaden recursivamente al árbol del guest para que listFiles y los
// streams de archivo vean la misma estructura.
func (m *maquinaDalvik) aseguraDirectoriosPadrePrivados(ruta string) bool {
	if m == nil || !m.esRutaPrivadaPropia(ruta) {
		return false
	}
	rom := m.romActiva()
	if rom == nil {
		return false
	}
	base := path.Clean(m.baseDatosPrivados())
	for _, directorio := range []string{"/data", "/data/data", base,
		base + "/files", base + "/cache", base + "/code_cache", base + "/no_backup",
		base + "/shared_prefs"} {
		if nodo := rom.arbol[directorio]; nodo != nil {
			if !nodo.directorio {
				return false
			}
			continue
		}
		if !rom.cabeEnRom(directorio, 1) {
			return false
		}
		rom.pone(directorio, true, "")
	}
	limite := path.Dir(path.Clean(ruta))
	if limite != base && !strings.HasPrefix(limite, base+"/") {
		return false
	}
	relativo := strings.TrimPrefix(strings.TrimPrefix(limite, base), "/")
	actual := base
	if relativo == "" {
		return true
	}
	for _, segmento := range strings.Split(relativo, "/") {
		if segmento == "" || segmento == "." || segmento == ".." {
			return false
		}
		actual = path.Join(actual, segmento)
		if nodo := rom.arbol[actual]; nodo != nil {
			if !nodo.directorio {
				return false
			}
			continue
		}
		if !rom.cabeEnRom(actual, 1) {
			return false
		}
		rom.pone(actual, true, "")
	}
	return true
}

func (m *maquinaDalvik) eliminaArbolPrivado(ruta string) {
	if m == nil || !m.esRutaPrivadaPropia(ruta) {
		return
	}
	rom := m.romActiva()
	if rom == nil {
		return
	}
	canonica := path.Clean(ruta)
	nodo := rom.arbol[canonica]
	if nodo == nil {
		return
	}
	for _, hijo := range append([]string(nil), nodo.hijos...) {
		m.eliminaArbolPrivado(hijo)
	}
	rom.borra(canonica)
	rom.modificada = true
}

func (m *maquinaDalvik) existeDirectorioPrivado(ruta string) bool {
	base := m.baseDatosPrivados()
	switch ruta {
	case "/data", "/data/data", base, base + "/files", base + "/cache",
		base + "/code_cache", base + "/no_backup", base + "/shared_prefs":
		return base != ""
	default:
		return false
	}
}

func (m *maquinaDalvik) rutaCanonicaRom(ruta string) string {
	if m.esRutaPrivadaPropia(ruta) {
		return path.Clean(ruta)
	}
	return m.romActiva().canonica(ruta)
}

func (m *maquinaDalvik) nodoRom(ruta string, seguirEnlaces bool) (string, *romNodo, error) {
	rom := m.romActiva()
	canonica := m.rutaCanonicaRom(ruta)
	for enlaces := 0; enlaces <= 40; enlaces++ {
		nodo := rom.arbol[canonica]
		if nodo == nil || nodo.enlace == "" || !seguirEnlaces {
			return canonica, nodo, nil
		}
		if enlaces == 40 {
			return "", nil, nuevaExcepcion("Ljava/io/IOException;", "Too many symbolic links")
		}
		destino := nodo.enlace
		if !path.IsAbs(destino) {
			destino = path.Join(path.Dir(canonica), destino)
		}
		canonica = m.rutaCanonicaRom(path.Clean(destino))
	}
	return "", nil, nuevaExcepcion("Ljava/io/IOException;", "Too many symbolic links")
}

// normalizaRutaFile reproduce la normalización de separadores de java.io.File en Unix.
// No resuelve puntos ni enlaces en getPath; esa resolución corresponde a la ROM.
func normalizaRutaFile(ruta string) string {
	if ruta == "" {
		return ruta
	}
	partes := strings.FieldsFunc(ruta, func(r rune) bool { return r == '/' })
	resultado := strings.Join(partes, "/")
	if strings.HasPrefix(ruta, "/") {
		return "/" + resultado
	}
	return resultado
}

// rutaAbsolutaFile usa el directorio de trabajo invitado de System.getProperty.
func rutaAbsolutaFile(ruta string) string {
	if strings.HasPrefix(ruta, "/") {
		return ruta
	}
	return "/" + ruta
}

// rutaCanonicaFile resuelve alias y enlaces intermedios del guest, nunca del host.
// Obtener una ruta no concede permisos ni crea archivos.
func (m *maquinaDalvik) rutaCanonicaFile(ruta string) (string, error) {
	rom := m.romActiva()
	if rom == nil || strings.IndexByte(ruta, 0) >= 0 || len(ruta) > maxVirtualGuestPathBytes {
		return "", nuevaExcepcion("Ljava/io/IOException;", "Invalid guest path")
	}
	pendientes := strings.Split(rutaAbsolutaFile(ruta), "/")
	actual := "/"
	enlaces := 0
	for len(pendientes) > 0 {
		parte := pendientes[0]
		pendientes = pendientes[1:]
		switch parte {
		case "", ".":
			continue
		case "..":
			actual = path.Dir(actual)
			continue
		}
		actual = rom.canonica(path.Join(actual, parte))
		if len(actual) > maxVirtualGuestPathBytes {
			return "", nuevaExcepcion("Ljava/io/IOException;", "Guest path too long")
		}
		if !m.esRutaPrivadaPropia(actual) && !rom.accesoPermitido(actual, "android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE") {
			continue
		}
		n := rom.arbol[actual]
		if n == nil || n.enlace == "" {
			continue
		}
		enlaces++
		if enlaces > 40 || len(n.enlace) > maxVirtualSymlinkTargetBytes || strings.IndexByte(n.enlace, 0) >= 0 {
			return "", nuevaExcepcion("Ljava/io/IOException;", "Invalid or cyclic symbolic link")
		}
		destino := n.enlace
		actual = path.Dir(actual)
		if path.IsAbs(destino) {
			actual = "/"
		}
		pendientes = append(strings.Split(destino, "/"), pendientes...)
	}
	return actual, nil
}

// objetoDeRuta construye un File del framework con la ruta ya sembrada.
func objetoDeRuta(ruta string) *objetoDalvik {
	return &objetoDalvik{clase: "Ljava/io/File;", campos: map[string]any{"file.ruta": normalizaRutaFile(ruta)}}
}

// aceptaHijoFiltro invoca `accept` sobre el filtro que la app entregó a File.listFiles. Los filtros
// propios del dex son clases con un método accept (FileFilter o FilenameFilter): se ejecuta su cuerpo
// con un File sembrado con la ruta del hijo y solo pasan los que devuelven verdadero. Si el filtro no
// es un objeto del dex, no tiene cuerpo o falla al ejecutarse, se aceptan todos los hijos y se deja
// un aviso de aproximación: nunca un arreglo vacío silencioso que haga creer que el directorio está
// vacío. El guardián de receptor nulo y los permisos no se tocan: esto solo decide qué hijos pasan.
func (m *maquinaDalvik) aceptaHijoFiltro(filtro any, ruta string) bool {
	obj, ok := filtro.(*objetoDalvik)
	if !ok || obj == nil {
		m.avisa("java.io.File.listFiles: el filtro no es una clase del dex; se aceptan todos los hijos")
		return true
	}
	hijo := objetoDeRuta(ruta)
	nombre := ruta[strings.LastIndex(ruta, "/")+1:]
	formas := []struct {
		proto string
		args  []any
		tipos []string
	}{
		{"(Ljava/io/File;)Z", []any{hijo}, []string{"Ljava/io/File;"}},
		{"(Ljava/io/File;Ljava/lang/String;)Z",
			[]any{hijo, cadenaObjeto(nombre)}, []string{"Ljava/io/File;", "Ljava/lang/String;"}},
	}
	for _, forma := range formas {
		met := m.buscaMetodo(obj.clase, "accept", forma.proto)
		if met == nil {
			continue
		}
		res, err := m.ejecutaCuerpo(obj.clase, met,
			append([]any{obj}, forma.args...),
			append([]string{obj.clase}, forma.tipos...))
		if err != nil {
			m.avisa("java.io.File.listFiles: %s.accept no se pudo ejecutar; se aceptan todos los hijos",
				claseCorta(obj.clase))
			return true
		}
		v, err := aInt32(res)
		if err != nil {
			m.avisa("java.io.File.listFiles: %s.accept devolvió un valor inesperado; se aceptan todos los hijos",
				claseCorta(obj.clase))
			return true
		}
		return v != 0
	}
	m.avisa("java.io.File.listFiles: %s.accept no tiene cuerpo en el dex; se aceptan todos los hijos",
		claseCorta(obj.clase))
	return true
}

// elementosDeListaModelada devuelve los elementos de la lista que el propio emulador construyó con
// `ArrayList.add`. Si el valor no es esa lista, no se inventa una colección: el llamador deja que la
// llamada siga por el camino general y avise de lo que no supo resolver.
func elementosDeListaModelada(v any) ([]any, bool) {
	obj, ok := v.(*objetoDalvik)
	if !ok || obj == nil {
		return nil, false
	}
	if obj.lista != nil {
		return append([]any(nil), obj.lista...), true
	}
	// Kotlin's ArrayDeque es también la implementación de List que Navigation usa para el
	// back stack. Su iterador lógico recorre el tramo [head, head+size) del arreglo circular.
	// Se copian solo esos elementos vivos, no las celdas libres que el buffer conserva.
	if strings.HasSuffix(obj.clase, "Lkotlin/collections/ArrayDeque;") ||
		strings.HasSuffix(obj.claseConcreta, "Lkotlin/collections/ArrayDeque;") {
		const owner = "Lkotlin/collections/ArrayDeque;."
		data, _ := obj.campos[owner+"elementData"].(*arregloDalvik)
		head, _ := aInt32(obj.campos[owner+"head"])
		size, _ := aInt32(obj.campos[owner+"size"])
		if data == nil || len(data.datos) == 0 || size <= 0 {
			return []any{}, true
		}
		if size > int32(len(data.datos)) {
			size = int32(len(data.datos))
		}
		items := make([]any, 0, size)
		for i := int32(0); i < size; i++ {
			indice := (head + i) % int32(len(data.datos))
			if indice < 0 {
				indice += int32(len(data.datos))
			}
			items = append(items, data.datos[indice])
		}
		return items, true
	}
	return nil, false
}

// elementosDeColeccionFramework lee lo que el propio dex puso en una colección antes de entregársela
// al constructor de otra. Kotlin envuelve el vararg de `mutableListOf` en un `ArrayAsCollection`
// que guarda el arreglo en un campo, y `new ArrayList(Collection)` debe copiar ese contenido: si se
// descarta, el `last` siguiente ve la lista vacía y lanza `NoSuchElementException`. No se inventa
// ningún elemento: solo se copia el arreglo o la lista que el dex ya construyó.
func elementosDeColeccionFramework(v any) ([]any, bool) {
	if elems, ok := elementosDeListaModelada(v); ok {
		return elems, true
	}
	if arr, ok := v.(*arregloDalvik); ok && arr != nil {
		return append([]any(nil), arr.datos...), true
	}
	if obj, ok := v.(*objetoDalvik); ok && obj != nil {
		if obj.conjunto != nil {
			return append([]any(nil), obj.conjunto...), true
		}
		for _, campo := range obj.campos {
			if arr, ok := campo.(*arregloDalvik); ok && arr != nil {
				return append([]any(nil), arr.datos...), true
			}
		}
	}
	return nil, false
}

// atiendeListaDeEstado modela las operaciones de una `SnapshotStateList` de Compose sobre los
// elementos que el propio dex le entregó. El cuerpo de esa clase del framework guarda la lista en
// registros internos que la vista previa no sabe poblar: un `addAll` con la entrada ya construida
// dejaba la lista vacía y el `isEmpty` posterior lanzaba «entries cannot be empty» antes de que
// `Text` publicara nada. No se inventa contenido: solo se mueve lo que el dex pasó como argumento,
// y la clase se decide por la jerarquía del framework, nunca por un nombre de la APK.
func (m *maquinaDalvik) atiendeListaDeEstado(ref *dexMethod, receptor any, vals []any) (any, bool) {
	if ref == nil {
		return nil, false
	}
	obj, ok := receptor.(*objetoDalvik)
	if !ok || obj == nil {
		return nil, false
	}
	esDeEstado := strings.HasSuffix(obj.clase, "/SnapshotStateList;") ||
		(obj.claseConcreta != "" && strings.HasSuffix(obj.claseConcreta, "/SnapshotStateList;"))
	if !esDeEstado {
		return nil, false
	}
	switch ref.name {
	case "addAll":
		if len(vals) < 1 {
			return nil, false
		}
		elems, bien := elementosDeListaModelada(vals[0])
		if !bien {
			if arr, esArreglo := vals[0].(*arregloDalvik); esArreglo && arr != nil {
				elems, bien = append([]any(nil), arr.datos...), true
			}
		}
		if !bien {
			return nil, false
		}
		obj.lista = append(obj.lista, elems...)
		return boolAInt(len(elems) > 0), true
	case "add":
		if len(vals) == 1 {
			obj.lista = append(obj.lista, vals[0])
			return boolAInt(true), true
		}
	case "size":
		if len(vals) == 0 {
			return int32(len(obj.lista)), true
		}
	case "isEmpty":
		if len(vals) == 0 {
			return boolAInt(len(obj.lista) == 0), true
		}
	case "get":
		if len(vals) == 1 {
			if i, err := aInt32(vals[0]); err == nil && int(i) >= 0 && int(i) < len(obj.lista) {
				return obj.lista[int(i)], true
			}
		}
	case "iterator":
		if len(vals) == 0 {
			cursor := &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{}}
			cursor.iterando = append([]any(nil), obj.lista...)
			return cursor, true
		}
	}
	return nil, false
}

// objetoDeFlujoModelado guarda los elementos sobre los que opera un `Stream` de la biblioteca
// desugada. No es una vista ni un nodo del layout: solo transporta la colección real del dex.
func objetoDeFlujoModelado(elementos []any) *objetoDalvik {
	return &objetoDalvik{clase: "Lj$/util/stream/Stream;", campos: map[string]any{
		"flujo.elementos": append([]any(nil), elementos...),
	}}
}

func elementosDeFlujoModelado(obj *objetoDalvik) ([]any, bool) {
	if obj == nil {
		return nil, false
	}
	v, hay := obj.campos["flujo.elementos"]
	if !hay {
		return nil, false
	}
	elementos, ok := v.([]any)
	return elementos, ok
}

func objetoDeFlujoJavaModelado(elementos []any) *objetoDalvik {
	return &objetoDalvik{clase: "Ljava/util/stream/Stream;", campos: map[string]any{
		"flujo.elementos": append([]any(nil), elementos...),
	}}
}

// intentaFlujoJava ejecuta operaciones de Stream del JDK sobre colecciones que el propio DEX creó.
// Los predicados y consumidores siguen siendo métodos DEX de la aplicación.
func (m *maquinaDalvik) intentaFlujoJava(ref *dexMethod, receptor any, vals []any) (any, bool, error) {
	if ref == nil {
		return nil, false, nil
	}
	proto := descDeProto(ref.proto)
	const (
		protoStreamCollection = "()Ljava/util/stream/Stream;"
		protoPredicate        = "(Ljava/util/function/Predicate;)Z"
		protoFilter           = "(Ljava/util/function/Predicate;)Ljava/util/stream/Stream;"
		protoCollect          = "(Ljava/util/stream/Collector;)Ljava/lang/Object;"
		protoForEach          = "(Ljava/util/function/Consumer;)V"
	)
	if (ref.owner == "Ljava/util/Collection;" || ref.owner == "Ljava/util/List;") &&
		ref.name == "stream" && proto == protoStreamCollection && len(vals) == 0 {
		if elementos, ok := elementosDeListaModelada(receptor); ok {
			return objetoDeFlujoJavaModelado(elementos), true, nil
		}
		return nil, false, nil
	}
	if ref.owner == "Ljava/util/stream/Collectors;" && ref.name == "toList" &&
		proto == "()Ljava/util/stream/Collector;" && len(vals) == 0 {
		return &objetoDalvik{clase: "Ljava/util/stream/Collector;", campos: map[string]any{
			"stream.collector.toList": true,
		}}, true, nil
	}
	if ref.owner != "Ljava/util/stream/Stream;" {
		return nil, false, nil
	}
	elementos, modelado := elementosDeFlujoModelado(func() *objetoDalvik {
		obj, _ := receptor.(*objetoDalvik)
		return obj
	}())
	if !modelado {
		return nil, false, nil
	}
	ejecutaPredicado := func(pred any, elemento any) (bool, error) {
		funcion, ok := pred.(*objetoDalvik)
		if !ok || funcion == nil {
			return false, fmt.Errorf("Stream.%s recibió un Predicate nulo", ref.name)
		}
		metodo := m.metodoDeBibliotecaDesugada(funcion.clase, "test", "(Ljava/lang/Object;)Z")
		if metodo == nil {
			return false, fmt.Errorf("Stream.%s: %s no implementa Predicate.test con cuerpo DEX", ref.name, claseCorta(funcion.clase))
		}
		res, err := m.ejecutaCuerpo(funcion.clase, metodo,
			[]any{funcion, elemento}, []string{funcion.clase, "Ljava/lang/Object;"})
		if err != nil {
			return false, err
		}
		valor, err := aInt32(res)
		return valor != 0, err
	}
	switch ref.name {
	case "anyMatch":
		if proto != protoPredicate || len(vals) != 1 {
			return nil, false, nil
		}
		for _, elemento := range elementos {
			coincide, err := ejecutaPredicado(vals[0], elemento)
			if err != nil {
				return nil, true, err
			}
			if coincide {
				return int32(1), true, nil
			}
		}
		return int32(0), true, nil
	case "filter":
		if proto != protoFilter || len(vals) != 1 {
			return nil, false, nil
		}
		filtrados := make([]any, 0, len(elementos))
		for _, elemento := range elementos {
			coincide, err := ejecutaPredicado(vals[0], elemento)
			if err != nil {
				return nil, true, err
			}
			if coincide {
				filtrados = append(filtrados, elemento)
			}
		}
		return objetoDeFlujoJavaModelado(filtrados), true, nil
	case "collect":
		if proto != protoCollect || len(vals) != 1 {
			return nil, false, nil
		}
		collector, ok := vals[0].(*objetoDalvik)
		if !ok || collector == nil || collector.campos["stream.collector.toList"] != true {
			return nil, false, nil
		}
		lista := &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
			lista: append([]any(nil), elementos...)}
		return lista, true, nil
	case "forEach":
		if proto != protoForEach || len(vals) != 1 {
			return nil, false, nil
		}
		consumidor, ok := vals[0].(*objetoDalvik)
		if !ok || consumidor == nil {
			return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "Stream.forEach action")
		}
		metodo := m.metodoDeBibliotecaDesugada(consumidor.clase, "accept", "(Ljava/lang/Object;)V")
		if metodo == nil {
			return nil, true, fmt.Errorf("Stream.forEach: %s no implementa Consumer.accept con cuerpo DEX", claseCorta(consumidor.clase))
		}
		for _, elemento := range elementos {
			if _, err := m.ejecutaCuerpo(consumidor.clase, metodo,
				[]any{consumidor, elemento}, []string{consumidor.clase, "Ljava/lang/Object;"}); err != nil {
				return nil, true, err
			}
		}
		return nil, true, nil
	}
	return nil, false, nil
}

// metodoDeBibliotecaDesugada busca el cuerpo de un método por su firma. El method_id de estas
// clases en `classes.dex` de NewPipe trae el nombre corrupto (`, radius=`, `Bt2020`, `>;)I`), así
// que el nombre canónico se prueba primero y, si no está, se elige el único método de ESA clase con
// esa firma y cuerpo. No se cruza con otras clases ni se ejecuta nada sin cuerpo.
func (m *maquinaDalvik) metodoDeBibliotecaDesugada(clase, nombre, proto string) *metodoDalvik {
	if met := m.buscaMetodo(clase, nombre, proto); met != nil && met.item != nil {
		return met
	}
	cl, ok := m.prog.clases[clase]
	if !ok {
		return nil
	}
	claves := make([]string, 0, len(cl.metodos))
	for clave, met := range cl.metodos {
		if met != nil && met.item != nil && strings.HasSuffix(clave, proto) {
			claves = append(claves, clave)
		}
	}
	sort.Strings(claves)
	if len(claves) != 1 {
		return nil
	}
	return cl.metodos[claves[0]]
}

// intentaFlujoDesugado modela, solo en la vista previa, los cinco métodos de `j$/util` que forman
// la cadena `ServiceList.SERVICES.stream().filter(...).findFirst().orElseThrow(...)`. El receptor o
// el argumento tiene que ser un objeto que el emulador ya construyó: si no lo es, devuelve `false`
// y la llamada sigue por los stubs y el aviso de siempre. El predicado es un objeto del dex y su
// `test` se ejecuta con `ejecutaCuerpo`, igual que `aceptaHijoFiltro`: ningún servicio se elige por
// su nombre y no se fabrica un nodo ni una pantalla.
func (m *maquinaDalvik) intentaFlujoDesugado(ref *dexMethod, receptor any, vals []any) (any, bool, error) {
	proto := descDeProto(ref.proto)
	owner := ref.owner
	const protoLista = "(Ljava/util/List;)Ljava/util/List;"
	const protoStream = "(Ljava/util/Collection;)Lj$/util/stream/Stream;"
	const protoFiltro = "(Ljava/util/function/Predicate;)Lj$/util/stream/Stream;"
	const protoPrimero = "()Lj$/util/Optional;"
	const protoOpcional = "(Ljava/util/function/Supplier;)Ljava/lang/Object;"

	if owner == "Lj$/util/DesugarCollections;" && proto == protoLista && len(vals) == 1 {
		if _, ok := elementosDeListaModelada(vals[0]); ok {
			return vals[0], true, nil
		}
		return nil, false, nil
	}
	if owner == "Lj$/util/Collection$-EL;" && proto == protoStream && len(vals) == 1 {
		if elementos, ok := elementosDeListaModelada(vals[0]); ok {
			return objetoDeFlujoModelado(elementos), true, nil
		}
		return nil, false, nil
	}
	if owner == "Lj$/util/stream/Stream;" && proto == protoFiltro && len(vals) == 1 {
		obj, ok := receptor.(*objetoDalvik)
		elementos, hay := elementosDeFlujoModelado(obj)
		if !ok || !hay {
			return nil, false, nil
		}
		pred, esPred := vals[0].(*objetoDalvik)
		if !esPred || pred == nil {
			return nil, false, nil
		}
		met := m.metodoDeBibliotecaDesugada(pred.clase, "test", "(Ljava/lang/Object;)Z")
		if met == nil {
			m.avisa("Stream.filter: el predicado %s no tiene test con cuerpo en el dex; se conservan los elementos (aproximación)",
				claseCorta(pred.clase))
			return objetoDeFlujoModelado(elementos), true, nil
		}
		filtrados := make([]any, 0, len(elementos))
		for _, elemento := range elementos {
			res, err := m.ejecutaCuerpo(pred.clase, met,
				[]any{pred, elemento}, []string{pred.clase, "Ljava/lang/Object;"})
			if err != nil {
				m.avisa("Stream.filter: %s.test no se pudo ejecutar; se conservan los elementos (aproximación)",
					claseCorta(pred.clase))
				return objetoDeFlujoModelado(elementos), true, nil
			}
			v, err := aInt32(res)
			if err != nil || v == 0 {
				continue
			}
			filtrados = append(filtrados, elemento)
		}
		return objetoDeFlujoModelado(filtrados), true, nil
	}
	if owner == "Lj$/util/stream/Stream;" && proto == protoPrimero {
		obj, ok := receptor.(*objetoDalvik)
		elementos, hay := elementosDeFlujoModelado(obj)
		if !ok || !hay {
			return nil, false, nil
		}
		var primero any
		if len(elementos) > 0 {
			primero = elementos[0]
		}
		return &objetoDalvik{clase: "Lj$/util/Optional;", campos: map[string]any{
			"opcional.valor": primero,
		}}, true, nil
	}
	if owner == "Lj$/util/Optional;" && proto == protoOpcional {
		obj, ok := receptor.(*objetoDalvik)
		if !ok || obj == nil {
			return nil, false, nil
		}
		valor, hay := obj.campos["opcional.valor"]
		if !hay {
			return nil, false, nil
		}
		if valor != nil {
			return valor, true, nil
		}
		// Sin valor no se devuelve un objeto inventado: se deja que el `Supplier` del propio dex
		// construya la excepción, como hace orElseThrow.
		if sup, ok := vals[0].(*objetoDalvik); ok && sup != nil {
			if met := m.metodoDeBibliotecaDesugada(sup.clase, "get", "()Ljava/lang/Object;"); met != nil {
				if _, err := m.ejecutaCuerpo(sup.clase, met, []any{sup}, []string{sup.clase}); err != nil {
					return nil, true, err
				}
			}
		}
		return nil, true, nuevaExcepcion("Ljava/util/NoSuchElementException;", "No value present")
	}
	return nil, false, nil
}

// avisoDenegado deja constancia de que la ROM cerró el paso. El texto no incluye la ruta para que
// cien ficheros denegados no llenen el JSON de avisos repetidos.
func (m *maquinaDalvik) avisoDenegado(operacion, permiso, ruta string) {
	m.avisa("java.io.File.%s: la ROM deniega el acceso sin %s concedido sobre la ruta", operacion, permiso)
	m.registraPeticionHelper(permiso)
}

// registraPeticionHelper sintetiza, para el ESTUDIO, la petición que el permiso denegado sugiere.
// No es un comportamiento de Android: File.canRead() nunca abre un diálogo, y el Gestor real ni
// siquiera llama a requestPermissions. Se registra una sola vez por ejecución y se acumulan en esa
// única petición los permisos distintos que la ROM fue cerrando, para que el aviso no se convierta
// en decenas de filas y el diálogo se ofrezca en cada corrida. `entregada` queda en falso: nadie
// resolvió esta petición, la página decide si concede el permiso efímero del emulador de desarrollo.
func (m *maquinaDalvik) registraPeticionHelper(permiso string) {
	for i := range m.peticionesPermisos {
		p := &m.peticionesPermisos[i]
		if !p.helper {
			continue
		}
		for _, ya := range p.permisos {
			if ya == permiso {
				return
			}
		}
		p.permisos = append(p.permisos, permiso)
		p.resultados = append(p.resultados, -1)
		return
	}
	m.peticionesPermisos = append(m.peticionesPermisos, peticionPermisosGuardada{
		codigo: codigoPeticionHelper, permisos: []string{permiso}, resultados: []int32{-1},
		entregada: false, helper: true,
	})
}

// paqueteDeLaApp saca el paquete del primer descriptor propio del dex, para sembrar el directorio
// de ficheros externos sin inventar un nombre de app. NO es el nombre de la app: el diálogo de
// permisos debe usar el `paquete` del manifiesto (ver solicitudesPermisosPublicadasConPaquete).
func paqueteDeLaApp(m *maquinaDalvik) string {
	if m == nil || m.prog == nil || len(m.prog.clases) == 0 {
		return "app"
	}
	nombres := make([]string, 0, len(m.prog.clases))
	for nombre := range m.prog.clases {
		nombres = append(nombres, nombre)
	}
	sort.Strings(nombres)
	for _, nombre := range nombres {
		if !strings.HasPrefix(nombre, "L") || !strings.Contains(nombre, "/") {
			continue
		}
		partes := strings.Split(strings.TrimPrefix(nombre, "L"), "/")
		if len(partes) > 1 {
			return strings.Join(partes[:len(partes)-1], ".")
		}
	}
	return "app"
}

func nuevaMaquina(p *programaDalvik, tabla *tablaRecursos) *maquinaDalvik {
	reloj := int64(0)
	var perfilSistema *nativearm64.AndroidGuestSystemProfile
	if p != nil {
		perfilSistema = p.androidSystemProfile
	}
	m := &maquinaDalvik{prog: p, tabla: tabla, androidSystemProfile: perfilSistema, vistos: map[string]bool{},
		avisosClave:           map[claveAviso]bool{},
		diagnosticosClave:     map[claveDiagnosticoEjecucion]bool{},
		intentosNativosVistos: map[intentoCargaNativa]bool{},
		permisosResueltos:     map[string]bool{},
		vistas:                map[uint32]*objetoDalvik{}, almacen: nuevoAlmacenPreferencias(),
		tiposVista: map[uint32]string{}, marcas: map[uint32]bool{}, pistas: map[uint32]string{},
		recursos:          map[*objetoDalvik]uint32{},
		bitmaps:           map[*objetoDalvik]*nativearm64.GuestBitmap{},
		imagenActualizada: map[*objetoDalvik]bool{},
		marcasConocidas:   map[uint32]bool{}, gruposRadio: map[uint32][]uint32{},
		grupoDe: map[uint32]uint32{}, reloj: &reloj, enArranque: true,
		memoriaTotalBytes: 512 << 20, memoriaDisponibleBytes: 256 << 20, memoriaUmbralBytes: 64 << 20}
	if p != nil && p.configurarMaquina != nil {
		p.configurarMaquina(m)
	}
	if p != nil && p.apkRecursosVivos != nil {
		m.apk = p.apkRecursosVivos
		m.tablaInflado = p.tablaRecursosViva
	}
	return m
}

func (m *maquinaDalvik) nivelAPIDelSistema() int {
	if m != nil && m.androidSystemProfile != nil {
		return m.androidSystemProfile.APILevel()
	}
	return sdkDelModelo
}

func versionAndroidDelNivelAPI(nivelAPI int) string {
	switch nivelAPI {
	case 21:
		return "5.0"
	case 22:
		return "5.1"
	case 23:
		return "6.0"
	case 24:
		return "7.0"
	case 25:
		return "7.1"
	case 26:
		return "8.0"
	case 27:
		return "8.1"
	case 28:
		return "9"
	case 29:
		return "10"
	case 30:
		return "11"
	case 31:
		return "12"
	case 32:
		return "12.1"
	case 33:
		return "13"
	case 34:
		return "14"
	case 35:
		return "15"
	case 36:
		return "16"
	default:
		return "unknown"
	}
}

// ahora lee el reloj lógico en milisegundos. Sin reloj (una máquina armada a mano en una prueba) el
// tiempo es cero, que es el arranque de la app.
func (m *maquinaDalvik) ahora() int64 {
	if m.reloj == nil {
		return 0
	}
	return *m.reloj
}

// avanza mueve el reloj lógico hacia adelante. Solo lo llama el guion: ninguna tarea puede moverlo
// por su cuenta, y por eso dos ejecuciones del mismo guion dan el mismo JSON. Un avance que no cabe
// en el reloj devuelve error en vez de envolver: un tiempo negativo no es una pantalla que se pueda
// leer, y el comando entero se rechaza como cualquier otra orden que no se puede entregar.
func (m *maquinaDalvik) avanza(ms int64) error {
	if m.reloj == nil {
		return nil
	}
	if ms < 0 || ms > math.MaxInt64-*m.reloj {
		return fmt.Errorf("--avanzar %d desborda el reloj lógico: está en %d ms y el máximo es %d",
			ms, *m.reloj, int64(math.MaxInt64))
	}
	*m.reloj += ms
	return nil
}

// programa encola una tarea para un instante del reloj lógico. No la ejecuta: la cola se drena en
// `vence`, cuando el reloj llega a ese instante.
func (m *maquinaDalvik) programa(instante int64, origen string, r *objetoDalvik, ejecuta func() error) {
	m.encoladas++
	m.cola = append(m.cola, tareaReloj{instante: instante, orden: m.encoladas,
		origen: origen, runnable: r, ejecuta: ejecuta})
}

// quitaTareas retira de la cola las tareas que encoló ese Runnable, que es lo que hacen
// `Handler.removeCallbacks` y su variante con token: no se ejecutan cuando el reloj llega a su
// instante. Deja intactas las que no vienen de un Runnable —las del AsyncTask— porque no son
// callbacks de un Handler. Es una aproximación por Runnable sobre la cola de la pantalla: no hay un
// buzón por Handler, así que también retira un `View.post` del mismo objeto, que la app no mezcla.
func (m *maquinaDalvik) quitaTareas(r *objetoDalvik) {
	if r == nil || len(m.cola) == 0 {
		return
	}
	quedan := m.cola[:0]
	for _, t := range m.cola {
		if t.runnable == r {
			continue
		}
		quedan = append(quedan, t)
	}
	m.cola = quedan
}

// vence ejecuta, si hay alguna, la tarea que toca de las que vencen hasta `limite`: la de menor
// instante y, entre las del mismo instante, la que se encoló antes. Mientras corre, el reloj vale el
// instante de la tarea —no el destino del avance—, porque es la hora que la app lee si vuelve a
// postear. Devuelve falso cuando no queda ninguna tarea vencida.
func (m *maquinaDalvik) vence(limite int64) bool {
	i := -1
	for j := range m.cola {
		if m.cola[j].instante > limite {
			continue
		}
		if i < 0 || m.cola[j].instante < m.cola[i].instante ||
			(m.cola[j].instante == m.cola[i].instante && m.cola[j].orden < m.cola[i].orden) {
			i = j
		}
	}
	if i < 0 {
		return false
	}
	// la salvaguarda solo corta si hay una tarea que ejecutar: con la cola vacía hasta el límite, el
	// reloj puede llegar al destino sin mentir
	if m.tareas >= tareasMaximas {
		m.cortada = true
		detalle := fmt.Sprintf("la cola del reloj lógico se detuvo a las %d tareas ejecutadas", tareasMaximas)
		actividad := ""
		if m.actividad != nil {
			actividad = claseCorta(m.claseActividad())
		}
		tarea := m.cola[i]
		m.agregaCorte(corteEjecucion{
			Tipo: "limite_tareas", Actividad: actividad, Ejecutados: m.tareas, Limite: tareasMaximas,
			Tarea: tarea.origen, RelojSolicitado: limite, RelojAlcanzado: m.ahora(), Detalle: detalle,
		})
		m.avisa("la cola del reloj lógico se detuvo a las %d tareas ejecutadas", tareasMaximas)
		return false
	}
	t := m.cola[i]
	m.cola = append(m.cola[:i], m.cola[i+1:]...)
	if m.reloj != nil {
		*m.reloj = t.instante
	}
	m.tareas++
	// cada tarea tiene su propio presupuesto de pasos: el contador es acumulado para publicarlo, pero
	// el límite se mide desde el arranque de esta tarea, así que una cola larga no agota el
	// presupuesto de las siguientes ni deja tics sin ejecutar
	m.pasosBase = m.pasos
	presupuestoAnterior := m.presupuestoPasos
	m.presupuestoPasos = pasosMaximos
	if t.origen == "Thread.start" {
		m.presupuestoPasos = pasosMaximosWorker
	}
	if t.ejecuta != nil {
		anteriorWorker := m.enWorkerJava
		m.enWorkerJava = t.origen == "ExecutorService.execute" || t.origen == "Thread.start"
		errTarea := t.ejecuta()
		m.enWorkerJava = anteriorWorker
		if errTarea != nil {
			m.avisa("la tarea de %s falló: %v", t.origen, errTarea)
		}
	}
	m.presupuestoPasos = presupuestoAnterior
	return true
}

// difiere encola el `run()` de un Runnable, que es lo que hacen `Handler.post`/`postDelayed` y
// `View.post`/`postDelayed`: la tarea corre cuando el guion llega a su instante, no antes. Un
// retraso negativo se trata como cero, como hace Android: no puede adelantar el reloj ni dejar una
// tarea antes del arranque. Un retraso que no cabe en el reloj se avisa y deja la tarea en el último
// instante representable, en vez de envolver a un tiempo pasado que la ejecutaría de inmediato.
func (m *maquinaDalvik) difiere(origen string, runnable any, espera int64) bool {
	r, ok := runnable.(*objetoDalvik)
	if !ok {
		m.avisa("%s con un Runnable que no es un objeto del dex: no hay código que ejecutar", origen)
		return false
	}
	if espera < 0 {
		espera = 0
	}
	instante := m.ahora()
	if espera > math.MaxInt64-instante {
		m.avisa("%s con un retraso que no cabe en el reloj lógico: la tarea queda en %d ms",
			origen, int64(math.MaxInt64))
		instante = math.MaxInt64
	} else {
		instante += espera
	}
	m.programa(instante, origen, r, func() error { return m.ejecutaRunnable(r, origen) })
	// Handler.post/postDelayed y View.post/postDelayed informan true cuando aceptan la tarea.
	// AndroidX HandlerDispatcher usa ese resultado para detectar un Looper rechazado.
	return true
}

// ejecutaRunnable llama al `run()V` de un Runnable del dex. Si el objeto no lo declara, se avisa:
// no se inventa un cuerpo. Un `FutureTask` del framework es la excepción: su `run` está en la
// biblioteca, no en el dex, y lo que corre es el `Callable.call` o el `Runnable.run` que guardó su
// constructor; por eso se sigue la cadena de envolturas antes de buscar `run()V`.
func (m *maquinaDalvik) ejecutaRunnable(r *objetoDalvik, origen string) error {
	if cuerpo, ok := r.campos["futuretask.cuerpo"].(*objetoDalvik); ok {
		return m.ejecutaDiferido(cuerpo, origen)
	}
	met := m.buscaMetodo(r.clase, "run", "()V")
	if met == nil {
		m.avisa("%s con un %s que no declara run()V", origen, claseCorta(r.clase))
		return nil
	}
	_, err := m.ejecutaCuerpo(r.clase, met, []any{r}, []string{r.clase})
	return err
}

// ejecutaDiferido corre el cuerpo que un `FutureTask` guardó en su constructor. Sigue las
// envolturas mientras el objeto sea otro FutureTask —el gestor de archivos mete un FutureTask
// dentro de otro para poder cancelar el primero— y, al llegar a una clase del dex, prefiere
// `call()Ljava/lang/Object;` de un Callable sobre `run()V` de un Runnable. Esa preferencia deja
// intacto el camino de `ExecutorService.execute` de §361: un Runnable corriente sigue corriendo su
// `run()V`.
func (m *maquinaDalvik) ejecutaDiferido(cuerpo *objetoDalvik, origen string) error {
	if interior, ok := cuerpo.campos["futuretask.cuerpo"].(*objetoDalvik); ok {
		return m.ejecutaDiferido(interior, origen)
	}
	if met := m.buscaMetodo(cuerpo.clase, "call", "()Ljava/lang/Object;"); met != nil {
		_, err := m.ejecutaCuerpo(cuerpo.clase, met, []any{cuerpo}, []string{cuerpo.clase})
		return err
	}
	met := m.buscaMetodo(cuerpo.clase, "run", "()V")
	if met == nil {
		m.avisa("%s con un %s que no declara call() ni run()V", origen, claseCorta(cuerpo.clase))
		return nil
	}
	_, err := m.ejecutaCuerpo(cuerpo.clase, met, []any{cuerpo}, []string{cuerpo.clase})
	return err
}

// difiereTarea encola las tres fases de un AsyncTask en el mismo instante, en el orden que pide el
// plan: `onPreExecute`, `doInBackground` y `onPostExecute`. En el aparato la primera y la última
// corren en el hilo de la interfaz y la del medio en un hilo de trabajo; aquí no hay hilos y el
// orden es el único dato que se puede medir.
func (m *maquinaDalvik) difiereTarea(t *objetoDalvik, params any) {
	m.programa(m.ahora(), "AsyncTask.execute", nil, func() error { return m.ejecutaAsyncTask(t, params) })
}

// ejecutaAsyncTask corre las fases del AsyncTask sobre la misma instancia, pasando el resultado de
// `doInBackground` a `onPostExecute`, que es lo que hace la clase del framework.
func (m *maquinaDalvik) ejecutaAsyncTask(t *objetoDalvik, params any) error {
	if met := m.metodoPorNombre(t.clase, "onPreExecute"); met != nil {
		if _, err := m.ejecutaCuerpo(t.clase, met, []any{t}, []string{t.clase}); err != nil {
			return err
		}
	}
	var resultado any
	met := m.metodoPorNombre(t.clase, "doInBackground")
	if met == nil {
		m.avisa("%s no declara doInBackground: el AsyncTask no hace nada", claseCorta(t.clase))
	} else {
		args, ok := m.argumentosDeAsyncTask(t, met, params)
		if !ok {
			return nil
		}
		res, err := m.ejecutaCuerpo(t.clase, met, args, tiposDeArgumentos(args, met))
		if err != nil {
			return err
		}
		resultado = res
	}
	if met := m.metodoPorNombre(t.clase, "onPostExecute"); met != nil {
		args, ok := m.argumentosDeAsyncTask(t, met, resultado)
		if !ok {
			return nil
		}
		if _, err := m.ejecutaCuerpo(t.clase, met, args, tiposDeArgumentos(args, met)); err != nil {
			return err
		}
	}
	return nil
}

// metodoPorNombre busca un método de la clase del objeto que declare ese nombre, con la firma que
// sea: `AsyncTask` parametriza sus tres métodos y el tipo borrado de cada proyecto cambia.
func (m *maquinaDalvik) metodoPorNombre(clase, nombre string) *metodoDalvik {
	for i := 0; i < 32; i++ {
		cl, ok := m.prog.clases[clase]
		if !ok {
			return nil
		}
		claves := make([]string, 0, len(cl.metodos))
		for k := range cl.metodos {
			claves = append(claves, k)
		}
		sort.Strings(claves)
		for _, k := range claves {
			if met := cl.metodos[k]; met.nombre == nombre {
				return met
			}
		}
		if cl.super == "" || cl.super == clase {
			return nil
		}
		clase = cl.super
	}
	return nil
}

// camposDelProto parte la lista de parámetros de un descriptor: `(Ljava/lang/String;I)V` da
// `Ljava/lang/String;` e `I`. Es lo que dice cuántos argumentos tiene un método cuyo proto no se
// conoce de antemano, como el `doInBackground` de un AsyncTask.
func camposDelProto(proto string) []string {
	if len(proto) < 2 || proto[0] != '(' {
		return nil
	}
	campos := []string{}
	for i := 1; i < len(proto) && proto[i] != ')'; {
		ini := i
		for i < len(proto) && proto[i] == '[' {
			i++
		}
		if i < len(proto) && proto[i] == 'L' {
			for i < len(proto) && proto[i] != ';' {
				i++
			}
		}
		if i < len(proto) {
			i++
		}
		campos = append(campos, proto[ini:i])
	}
	return campos
}

// argumentosDeAsyncTask arma los argumentos de una fase del AsyncTask: el receptor más el valor que
// le toca (el arreglo de parámetros de `execute` o el resultado de `doInBackground`), si su firma
// declara uno. Una firma con más de un parámetro es un `AsyncTask` de varios parámetros, que no está
// en el subconjunto: se avisa y la fase no se ejecuta.
func (m *maquinaDalvik) argumentosDeAsyncTask(t *objetoDalvik, met *metodoDalvik, valor any) ([]any, bool) {
	switch len(camposDelProto(met.proto)) {
	case 0:
		return []any{t}, true
	case 1:
		return []any{t, valor}, true
	}
	m.avisa("el %s de %s declara %d parámetros y el subconjunto solo ejecuta AsyncTask de uno",
		met.nombre, claseCorta(t.clase), len(camposDelProto(met.proto)))
	return nil, false
}

// tiposDeArgumentos arma los tipos de los argumentos de una llamada a una fase del AsyncTask: el
// primero es la clase del objeto y los demás, los del proto del método.
func tiposDeArgumentos(args []any, met *metodoDalvik) []string {
	tipos := make([]string, 0, len(args))
	if len(args) > 0 {
		if obj, ok := args[0].(*objetoDalvik); ok {
			tipos = append(tipos, obj.clase)
		} else {
			tipos = append(tipos, "")
		}
	}
	campos := camposDelProto(met.proto)
	for i := 1; i < len(args); i++ {
		if i-1 < len(campos) {
			tipos = append(tipos, campos[i-1])
		} else {
			tipos = append(tipos, "")
		}
	}
	return tipos
}

// siembraTextosDelLayout deja en la máquina el `android:text` que el layout declara para cada id y
// lo copia a las vistas que ya se habían pedido con `findViewById`: el inflado entrega la vista con
// su texto puesto, no vacía. Solo rellena las que nadie escribió, porque una vista a la que el
// `onCreate` ya le puso texto —aunque sea vacío— no puede volver al del layout.
func (m *maquinaDalvik) siembraTextosDelLayout(textos map[uint32]string) {
	if len(textos) == 0 {
		return
	}
	m.textosDeLayout = textos
	for id, vista := range m.vistas {
		if !vista.textoEscrito {
			vista.texto = textos[id]
		}
	}
}

// siembraMarcas deja en la máquina el estado que el layout declara —el `android:checked` de cada
// vista y el `android:checkedButton` de un RadioGroup— y la forma de cada grupo. No pisa lo que la
// app ya fijó en `onCreate`, con el mismo criterio que la siembra de textos, y no avisa a ningún
// oyente: el inflado tampoco lo hace.
func (m *maquinaDalvik) siembraMarcas(marcas map[uint32]bool, grupos map[uint32][]uint32, tipos map[uint32]string) {
	for id, tipo := range tipos {
		m.tiposVista[id] = tipo
	}
	for grupo, hijos := range grupos {
		m.gruposRadio[grupo] = hijos
		for _, hijo := range hijos {
			m.grupoDe[hijo] = grupo
		}
	}
	for id, valor := range marcas {
		m.marcas[id] = valor
		m.marcasConocidas[id] = true
		if vista := m.vistas[id]; vista != nil && !vista.marcadoPuesto {
			vista.marcado = valor
			vista.marcadoPuesto = true
		}
	}
}

// escribe entrega texto a una vista como si el usuario lo tecleara: lo deja en el EditText, lo
// captura y avisa a los TextWatcher registrados, en el orden del framework (`beforeTextChanged`,
// `onTextChanged` y `afterTextChanged`). El texto llega entero de una vez: el comando no finge un
// IME, un cursor ni una pulsación por carácter.
func (m *maquinaDalvik) escribe(id uint32, texto string) {
	vista := m.vista(id)
	anterior := vista.texto
	m.captura("usuario.escribir", vista, texto)
	m.avisaTecleo(vista, anterior, texto)
}

// avisaTecleo llama a los tres métodos de cada TextWatcher registrado, si el proyecto los declara.
// El texto nuevo viaja como cadena del intérprete, que es lo que un `toString` o un `length` de dentro
// del vigilante leen, y los enteros llevan los recuentos de antes y de después. Un `setText` que el
// propio vigilante haga sobre la misma vista no vuelve a disparar el aviso: el comando no finge una
// cascada que en el aparato depende de las marcas del Editable.
func (m *maquinaDalvik) avisaTecleo(v *objetoDalvik, anterior, nuevo string) {
	if len(v.vigilantesTexto) == 0 {
		return
	}
	antes := int32(len(unidadesDeCadena(anterior)))
	despues := int32(len(unidadesDeCadena(nuevo)))
	for _, vigilante := range v.vigilantesTexto {
		obj, ok := vigilante.(*objetoDalvik)
		if !ok {
			m.avisa("un TextWatcher de %#08x no es un objeto del dex", v.id)
			continue
		}
		s := &objetoDalvik{clase: "Ljava/lang/CharSequence;", campos: map[string]any{}, texto: nuevo}
		// beforeTextChanged(CharSequence s, int start, int count, int after)
		m.llamaVigilante(obj, "beforeTextChanged", "(Ljava/lang/CharSequence;III)V",
			[]any{obj, s, int32(0), antes, despues},
			[]string{obj.clase, "Ljava/lang/CharSequence;", "I", "I", "I"})
		// onTextChanged(CharSequence s, int start, int before, int count)
		m.llamaVigilante(obj, "onTextChanged", "(Ljava/lang/CharSequence;III)V",
			[]any{obj, s, int32(0), antes, despues},
			[]string{obj.clase, "Ljava/lang/CharSequence;", "I", "I", "I"})
		// afterTextChanged(Editable s)
		m.llamaVigilante(obj, "afterTextChanged", "(Landroid/text/Editable;)V",
			[]any{obj, s}, []string{obj.clase, "Landroid/text/Editable;"})
	}
}

// llamaVigilante ejecuta el método si el objeto lo declara. Un vigilante puede implementar solo
// alguno de los tres (es una interfaz con métodos vacíos por defecto en Kotlin y una clase abstracta
// en Java, pero aquí llegan los tres como métodos normales): el que falte no se inventa.
func (m *maquinaDalvik) llamaVigilante(obj *objetoDalvik, nombre, proto string, args []any, tipos []string) {
	met := m.buscaMetodo(obj.clase, nombre, proto)
	if met == nil {
		return
	}
	if _, err := m.ejecutaCuerpo(obj.clase, met, args, tipos); err != nil {
		m.avisa("el %s de %s falló: %v", nombre, claseCorta(obj.clase), err)
	}
}

// marcaVista fija el estado de una vista marcable como `CompoundButton.setChecked`: si el valor
// cambia, avisa a su OnCheckedChangeListener. Marcar un RadioButton desmarca el resto de su grupo,
// que es lo que hace un RadioGroup. No cuenta como interacción por sí sola: `--marcar` la cuenta y un
// `setChecked` de la app no, igual que el framework.
func (m *maquinaDalvik) marcaVista(v *objetoDalvik, valor bool) {
	if v == nil {
		return
	}
	// el aviso sale solo si el valor cambia, como en `CompoundButton.setChecked`: desmarcar lo que ya
	// estaba desmarcado no dispara nada
	cambia := v.marcado != valor
	v.marcado = valor
	v.marcadoPuesto = true
	if v.id != 0 {
		m.marcas[v.id] = valor
		m.marcasConocidas[v.id] = true
	}
	if !cambia {
		return
	}
	if valor && v.id != 0 {
		if grupo, ok := m.grupoDe[v.id]; ok {
			for _, otroID := range m.gruposRadio[grupo] {
				if otroID == v.id {
					continue
				}
				if m.marcas[otroID] {
					// el grupo desmarca al que estaba: su oyente también recibe el cambio
					m.marcaVista(m.vista(otroID), false)
				}
			}
		}
	}
	m.avisaMarca(v, valor)
}

// avisaMarca entrega el cambio al OnCheckedChangeListener registrado, con la firma de
// CompoundButton.OnCheckedChangeListener. Si el proyecto declara otra cosa, se avisa en vez de
// inventar una llamada.
func (m *maquinaDalvik) avisaMarca(v *objetoDalvik, valor bool) {
	if v.oyenteMarca == nil {
		return
	}
	oyente, ok := v.oyenteMarca.(*objetoDalvik)
	if !ok {
		m.avisa("el OnCheckedChangeListener de %#08x no es un objeto del dex", v.id)
		return
	}
	met := m.buscaMetodo(oyente.clase, "onCheckedChanged", "(Landroid/widget/CompoundButton;Z)V")
	if met == nil {
		m.avisa("%s se registró como OnCheckedChangeListener y no tiene "+
			"onCheckedChanged(CompoundButton, boolean)", claseCorta(oyente.clase))
		return
	}
	if _, err := m.ejecutaCuerpo(oyente.clase, met, []any{oyente, v, boolAInt(valor)},
		[]string{oyente.clase, "Landroid/widget/CompoundButton;", "Z"}); err != nil {
		m.avisa("el onCheckedChanged de %s falló: %v", claseCorta(oyente.clase), err)
	}
}

// marcasDeVista publica el estado final de las vistas marcables conocidas, en orden de id para que
// el JSON sea determinista.
func (m *maquinaDalvik) marcasDeVista() []marcaVista {
	ids := make([]uint32, 0, len(m.marcasConocidas))
	for id := range m.marcasConocidas {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	salida := make([]marcaVista, 0, len(ids))
	for _, id := range ids {
		valor := m.marcas[id]
		if v := m.vistas[id]; v != nil && v.marcadoPuesto {
			valor = v.marcado
		}
		entrada := marcaVista{IDRef: fmt.Sprintf("%#08x", id), Marcado: valor}
		if tipo, clave, ok := m.nombreDeID(id); ok {
			entrada.ID = tipo + "/" + clave
		}
		salida = append(salida, entrada)
	}
	return salida
}

// pistasDeVista publica los `setHint` que la app puso, en orden de id.
func (m *maquinaDalvik) pistasDeVista() []pistaVista {
	ids := make([]uint32, 0, len(m.pistas))
	for id := range m.pistas {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	salida := make([]pistaVista, 0, len(ids))
	for _, id := range ids {
		entrada := pistaVista{IDRef: fmt.Sprintf("%#08x", id), Pista: m.pistas[id]}
		if tipo, clave, ok := m.nombreDeID(id); ok {
			entrada.ID = tipo + "/" + clave
		}
		salida = append(salida, entrada)
	}
	return salida
}

// recursosDeVista publica el drawable o Bitmap que la app dejó en cada ImageView. La clave del mapa
// es la instancia, no su id: dos filas del mismo layout pueden enseñar imágenes distintas. El orden
// es determinista (id, recurso y píxeles), se omiten entradas repetidas y se limita el JSON. El nombre
// `drawable/x` se lee de la tabla del APK; las Bitmap nativas llevan una rejilla RGBA acotada.
func (m *maquinaDalvik) recursosDeVista() []recursoVista {
	type par struct {
		vista    *objetoDalvik
		drawable uint32
		imagen   *imagenVista
		clave    string
	}
	pares := make([]par, 0, len(m.recursos)+len(m.bitmaps))
	for v, d := range m.recursos {
		pares = append(pares, par{vista: v, drawable: d, imagen: m.vectorImageD18(d),
			clave: fmt.Sprintf("recurso/%08x", d)})
	}
	for v, bitmap := range m.bitmaps {
		imagen := imagenDesdeBitmapNativo(bitmap)
		if imagen == nil {
			continue
		}
		clave := fmt.Sprintf("bitmap/%08x/%08x/%s", imagen.Ancho, imagen.Alto,
			strings.Join(imagen.Pixeles, ","))
		pares = append(pares, par{vista: v, imagen: imagen, clave: clave})
	}
	for v := range m.imagenActualizada {
		if bmp := bitmapRasterD18(v.campos["vista.bitmapD18"]); bmp != nil {
			pares = append(pares, par{vista: v, imagen: imageRasterD18(bmp), clave: "bitmap/managed"})
			continue
		}
		if _, ok := m.recursos[v]; ok {
			continue
		}
		if _, ok := m.bitmaps[v]; ok {
			continue
		}
		pares = append(pares, par{vista: v, clave: "reemplazo/vacio"})
	}
	sort.Slice(pares, func(i, j int) bool {
		if pares[i].vista.id != pares[j].vista.id {
			return pares[i].vista.id < pares[j].vista.id
		}
		return pares[i].clave < pares[j].clave
	})
	salida := make([]recursoVista, 0, len(pares))
	for _, p := range pares {
		entrada := recursoVista{Imagen: p.imagen, ReemplazaImagen: true}
		if p.drawable != 0 {
			entrada.Recurso = fmt.Sprintf("%#08x", p.drawable)
		}
		if p.vista.id != 0 {
			entrada.IDRef = fmt.Sprintf("%#08x", p.vista.id)
			if tipo, clave, ok := m.nombreDeID(p.vista.id); ok {
				entrada.ID = tipo + "/" + clave
			}
		}
		if p.drawable != 0 {
			if tipo, clave, ok := m.nombreDeID(p.drawable); ok {
				entrada.Nombre = tipo + "/" + clave
			}
		}
		if len(salida) > 0 && reflect.DeepEqual(salida[len(salida)-1], entrada) {
			continue
		}
		if len(salida) >= recursosPublicadosMaximos {
			break
		}
		salida = append(salida, entrada)
	}
	return salida
}

// imagenDesdeBitmapNativo exporta una cuadrícula muestreada, no la memoria completa del guest. Así
// una foto de gran tamaño conserva sus dimensiones intrínsecas, pero el JSON se queda en el mismo
// presupuesto de píxeles que un drawable del APK.
func imagenDesdeBitmapNativo(bitmap *nativearm64.GuestBitmap) *imagenVista {
	if bitmap == nil || bitmap.Width == 0 || bitmap.Height == 0 ||
		uint64(bitmap.Stride) < uint64(bitmap.Width)*4 {
		return nil
	}
	maxInt := uint64(^uint(0) >> 1)
	if uint64(bitmap.Width) > maxInt || uint64(bitmap.Height) > maxInt {
		return nil
	}
	ancho, alto := int(bitmap.Width), int(bitmap.Height)
	anchoSalida, altoSalida := dimensionesMuestreoImagen(ancho, alto)
	imagen := &imagenVista{Ancho: ancho, Alto: alto}
	imagen.Pixeles = make([]string, 0, anchoSalida*altoSalida)
	for y := 0; y < altoSalida; y++ {
		py := int(math.Round((float64(y)+0.5)*float64(alto)/float64(altoSalida) - 0.5))
		if py < 0 {
			py = 0
		} else if py >= alto {
			py = alto - 1
		}
		for x := 0; x < anchoSalida; x++ {
			px := int(math.Round((float64(x)+0.5)*float64(ancho)/float64(anchoSalida) - 0.5))
			if px < 0 {
				px = 0
			} else if px >= ancho {
				px = ancho - 1
			}
			r, g, b, a, ok := bitmap.RGBAAt(uint32(px), uint32(py))
			if !ok {
				return nil
			}
			imagen.Pixeles = append(imagen.Pixeles, fmt.Sprintf("#%02x%02x%02x%02x", r, g, b, a))
		}
	}
	return imagen
}

// nombreDeID traduce un id de recurso a su tipo y su clave con la tabla del apk; sin tabla no hay
// nombre que dar y el resultado se queda con el número.
func (m *maquinaDalvik) nombreDeID(id uint32) (string, string, bool) {
	if m.tabla == nil {
		return "", "", false
	}
	return m.tabla.nombreDeId(id)
}

// vista devuelve la vista que ese id ya tiene o la crea como la dejaría el inflado: la clase genérica
// de View, el `android:text` que el layout declare para ese id, y el estado marcado o la pista que ya
// se conozcan. El id 0 no se registra: no es una vista del layout y no se puede volver a encontrar.
func (m *maquinaDalvik) vista(id uint32) *objetoDalvik {
	if id == 0 {
		return &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{}}
	}
	if v := m.vistas[id]; v != nil {
		return v
	}
	v := &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{}, id: id,
		texto: m.textosDeLayout[id], marcado: m.marcas[id], marcadoPuesto: m.marcasConocidas[id],
		pista: m.pistas[id]}
	if attrs := m.attributeSetsDeLayout[id]; attrs != nil {
		v.campos["vista.attributeSet"] = attrs
		if a, ok := attrs.campos["attributeSet.valores"].(map[uint32]valor); ok {
			if c, ok := a[idVistaTextColor]; ok {
				if list, e := m.colorListD16(m.tabla, m.temaSintetico(m.actividad), c, 0); e == nil {
					v.campos["vista.textColorsD17"] = colorObjectD16(list)
				}
			}
			if e, ok := a[0x0101000e]; ok {
				v.campos["vista.enabledD17"] = e.datos != 0
			}
		}
	}
	m.siembraVisibilidad(v)
	if m.vistas == nil {
		m.vistas = map[uint32]*objetoDalvik{}
	}
	m.vistas[id] = v
	return v
}

// siembraVisibilidad pone en la vista el estado que el layout declaró antes de que la app
// ejecute una sola instrucción. La semilla va en el campo que el propio View consulta con
// isShown(), tanto para la vista que sale del mapa por id como para la que `findViewById`
// encontró colgada de un contenedor: sin ella un panel declarado gone parecía abierto y el
// primer clic lo cerraba en vez de abrirlo. No sobrescribe lo que la app ya escribió.
func (m *maquinaDalvik) siembraVisibilidad(v *objetoDalvik) {
	if v == nil || v.id == 0 {
		return
	}
	if bits, declarada := m.visibilidadesDeLayout[v.id]; declarada {
		if _, puesta := v.campos["vista.visibilidad"]; !puesta {
			v.campos["vista.visibilidad"] = int32(bits)
		}
	}
}

// buscaVistaPorId recorre el árbol de vistas que la ejecución tiene bajo `v`, como hace
// `View.findViewById`: el id no tiene por qué estar en el mapa inmediato del receptor. Una vista
// creada en código y añadida con `addView` se registra en el contenedor al que se añadió, no en la
// actividad que pregunta; sin este recorrido `findViewById` inventaba una vista nueva con ese id y
// `removeView`/`setVisibility` caían sobre ella, dejando en el modelo la vista real que la app sí
// retiró. El conjunto de vistos evita ciclos entre contenedores que se referencian entre sí.
func buscaVistaPorId(v *objetoDalvik, id uint32, vistos map[*objetoDalvik]bool) *objetoDalvik {
	if v == nil || vistos[v] {
		return nil
	}
	vistos[v] = true
	if v.id == id {
		return v
	}
	for _, h := range v.vistas {
		if encontrada := buscaVistaPorId(h, id, vistos); encontrada != nil {
			return encontrada
		}
	}
	for _, h := range v.hijosCodigo {
		if encontrada := buscaVistaPorId(h, id, vistos); encontrada != nil {
			return encontrada
		}
	}
	return nil
}

// vistaDeInstancia devuelve la vista con ese id DENTRO de una vista inflada: es lo que hace
// `fila.findViewById(R.id.nombre)` en el `getView`, donde cada fila tiene sus propias vistas y no
// las comparte con las demás ni con la pantalla. La búsqueda baja por los hijos antes de inventar
// una vista: los ids sintéticos que la app pone con `setId` a un TextView creado en código viven en
// el LinearLayout al que se añadió, no en el mapa de la actividad.
func (m *maquinaDalvik) contenidoProgramatico() *objetoDalvik {
	if m == nil || m.actividad == nil {
		return nil
	}
	v, _ := m.actividad.campos["actividad.contenido"].(*objetoDalvik)
	return v
}

// El identificador del modelo es una ruta de interfaz, nunca un id Android inventado.
func (m *maquinaDalvik) vistaCodigoPorRuta(ruta string) *objetoDalvik {
	partes := strings.Split(strings.TrimPrefix(ruta, "vista-codigo-"), ".")
	if len(partes) == 0 || partes[0] != "0" {
		return nil
	}
	v := m.contenidoProgramatico()
	for _, parte := range partes[1:] {
		i, err := strconv.Atoi(parte)
		if err != nil || v == nil || i < 0 || i >= len(v.hijosCodigo) {
			return nil
		}
		v = v.hijosCodigo[i]
	}
	return v
}

// construyeVistaDeclarada materializa una vista DEX declarada en el XML real del layout.
// Construcción diferida hasta findViewById: no implementa el orden completo de inflación ni factories.
// No deduce la clase de un check-cast ni inventa campos de instancia.
func (m *maquinaDalvik) construyeVistaDeclarada(layout, id uint32, contexto any) (*objetoDalvik, error) {
	if m.apk == nil || m.prog == nil || id == 0 {
		return nil, nil
	}
	tabla := m.tabla
	if m.tablaInflado != nil {
		tabla = m.tablaInflado
	}
	if tabla == nil {
		return nil, nil
	}
	// Los include conservan el pool de cadenas de su propio documento AXML.
	// Se acotan ciclos y expansión de recursos anidados.
	activos := map[uint32]bool{}
	presupuesto := 4096
	var abre func(uint32) (*elementoLeido, *contextoVista, error)
	abre = func(layout uint32) (*elementoLeido, *contextoVista, error) {
		if activos[layout] || len(activos) >= 32 {
			return nil, nil, fmt.Errorf("include XML circular o demasiado profundo: %#x", layout)
		}
		activos[layout] = true
		defer delete(activos, layout)
		ruta, err := rutaDeLayoutPorId(tabla, layout)
		if err != nil {
			return nil, nil, nil
		}
		datos, err := entradaDeZip(m.apk, ruta)
		if err != nil {
			return nil, nil, err
		}
		axml, err := leeAXML(datos)
		if err != nil {
			return nil, nil, err
		}
		ctx := &contextoVista{axml: axml, tabla: tabla}
		raiz, err := ctx.arbol()
		if err != nil {
			return nil, nil, err
		}
		var busca func(*elementoLeido) (*elementoLeido, *contextoVista, error)
		busca = func(e *elementoLeido) (*elementoLeido, *contextoVista, error) {
			presupuesto--
			if presupuesto < 0 {
				return nil, nil, fmt.Errorf("búsqueda XML excede presupuesto")
			}
			if e.nombre == "include" {
				if v, ok := e.atributo("", "layout"); ok && v.tipo == tipoReferencia {
					return abre(v.datos)
				}
			}
			if v, ok := e.atributo(uriDeRecursos, "id"); ok && v.datos == id {
				return e, ctx, nil
			}
			for _, h := range e.hijos {
				if r, c, err := busca(h); r != nil || err != nil {
					return r, c, err
				}
			}
			return nil, nil, nil
		}
		return busca(raiz)
	}
	e, ctx, err := abre(layout)
	if err != nil || e == nil {
		return nil, err
	}
	nombre := e.nombre
	if nombre == "view" {
		if v, ok := e.atributo("", "class"); ok {
			nombre = ctx.texto(v)
		}
	}
	if !strings.Contains(nombre, ".") {
		return nil, nil
	}
	clase := descriptorClaseManifest(nombre)
	cl := m.prog.clases[clase]
	if cl == nil || !m.esVistaDelProyecto(clase) {
		return nil, nil
	}
	const firma = "(Landroid/content/Context;Landroid/util/AttributeSet;)V"
	met := cl.metodos["<init>"+firma]
	if met == nil || met.item == nil {
		return nil, nil
	}
	if err := m.inicializaClaseConError(cl); err != nil {
		return nil, err
	}
	valores := map[uint32]valor{}
	for _, a := range e.attrs {
		if a.id != 0 {
			valores[a.id] = a.valor
		}
	}
	attrs := &objetoDalvik{clase: "Landroid/util/AttributeSet;", id: id, campos: map[string]any{"attributeSet.valores": valores, "attributeSet.atributos": append([]atributoLeido(nil), e.attrs...)}}
	if estilo, ok := e.atributo("", "style"); ok && estilo.tipo == tipoReferencia {
		attrs.campos["attributeSet.style"] = int32(estilo.datos)
	}
	if esNuloDalvikRef(contexto) {
		contexto = m.actividad
	}
	v := &objetoDalvik{clase: clase, id: id, campos: map[string]any{"vista.attributeSet": attrs}}
	if _, err := m.ejecutaCuerpo(clase, met, []any{v, contexto, attrs}, []string{clase, "Landroid/content/Context;", "Landroid/util/AttributeSet;"}); err != nil {
		return nil, err
	}
	return v, nil
}

// buscaVistaInflada preserves attached view identity and resolves declarations in the
// actual XML of each attached layout. Framework widgets not yet modeled retain legacy lookup.
func (m *maquinaDalvik) buscaVistaInflada(raiz *objetoDalvik, id uint32, vistos map[*objetoDalvik]bool) (*objetoDalvik, error) {
	if raiz == nil || vistos[raiz] || id == 0 || id == 0xffffffff {
		return nil, nil
	}
	vistos[raiz] = true
	if raiz.id == id {
		return raiz, nil
	}
	for _, h := range raiz.hijosCodigo {
		if v, err := m.buscaVistaInflada(h, id, vistos); v != nil || err != nil {
			return v, err
		}
	}
	if v := raiz.vistas[id]; v != nil {
		return v, nil
	}
	for _, h := range raiz.vistas {
		if v, err := m.buscaVistaInflada(h, id, vistos); v != nil || err != nil {
			return v, err
		}
	}
	if raiz.layoutID != 0 && raiz.campos["vista.infladaD17"] != true {
		v, err := m.construyeVistaDeclarada(raiz.layoutID, id, raiz.campos["layoutInflater.context"])
		if err != nil {
			return nil, err
		}
		if v != nil {
			if raiz.vistas == nil {
				raiz.vistas = map[uint32]*objetoDalvik{}
			}
			raiz.vistas[id] = v
			return v, nil
		}
	}
	return nil, nil
}

func (m *maquinaDalvik) vistaDeInstancia(padre *objetoDalvik, id uint32) *objetoDalvik {
	if padre != nil && padre == m.actividad && m.contenidoProgramatico() != nil {
		if id == 0 || id == 0xffffffff {
			return nil
		}
		v := buscaVistaPorId(m.contenidoProgramatico(), id, map[*objetoDalvik]bool{})
		if v != nil {
			return v
		}
		return nil
	}
	if id == 0 {
		return &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{}}
	}
	vistos := map[*objetoDalvik]bool{}
	if padre != nil && padre.vistas != nil {
		if v := buscaVistaPorId(padre, id, vistos); v != nil {
			m.siembraVisibilidad(v)
			return v
		}
	} else {
		// La actividad inflada no guarda sus hijos en `vistas`: el `findViewById` de una actividad
		// baja por el árbol de la ventana. Las vistas que la app creó en código están en los
		// contenedores que `addView` registró; buscarlas aquí evita fabricar una vista con el mismo
		// id y dejar sin retirar la auténtica (los rótulos transitorios del gestor).
		for _, hijos := range m.contenedores {
			for _, hijo := range hijos {
				if v := buscaVistaPorId(hijo, id, vistos); v != nil {
					m.siembraVisibilidad(v)
					return v
				}
			}
		}
		return m.vista(id)
	}
	v := &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{}, id: id}
	m.siembraVisibilidad(v)
	padre.vistas[id] = v
	return v
}

func (m *maquinaDalvik) avisa(formato string, args ...any) bool {
	// El formateador se llama en cada instrucción aproximada, pero el texto casi siempre ya se
	// registró. Para los escalares con los que se escriben los avisos se construye una clave barata
	// antes de formatear: si ya se vio, el aviso se corta sin pasar por `fmt.Sprintf`. La clave es
	// adicional al texto formateado, no un sustituto: dos formatos distintos que producen el mismo
	// texto siguen contando como un solo aviso, que es lo que hacía el código original.
	clave, barata := claveAvisoDe(formato, args)
	if barata && m.avisosClave[clave] {
		return false
	}
	texto := fmt.Sprintf(formato, args...)
	if m.vistos[texto] {
		if barata && m.avisosClave != nil {
			m.avisosClave[clave] = true
		}
		return false
	}
	if len(m.avisos) >= avisosMaximos {
		// marcar también aquí: un aviso distinto que no cupo sigue siendo un aviso YA VISTO. Sin
		// esto, cada repetición suya volvía a entrar por el recorte y contaba como uno nuevo.
		m.vistos[texto] = true
		if barata && m.avisosClave != nil {
			m.avisosClave[clave] = true
		}
		m.avisosRecortados++
		marcador := fmt.Sprintf("avisos-recortados: %d", m.avisosRecortados)
		// el marcador es del modelo, no un aviso nuevo de la app: se reescribe en su plaza y no
		// cuenta para el tope. Los avisos que sí cupieron no se tocan ni se desplazan.
		if m.avisosRecortados == 1 {
			m.avisos = append(m.avisos, marcador)
		} else {
			m.avisos[len(m.avisos)-1] = marcador
		}
		return false
	}
	m.vistos[texto] = true
	if barata && m.avisosClave != nil {
		m.avisosClave[clave] = true
	}
	m.avisos = append(m.avisos, texto)
	return true
}

// avisaConCategoria conserva el aviso de texto y añade contexto estructurado solo mientras ese
// texto esté en el registro. Dos callers pueden compartir un aviso legible y mantener su propio
// contexto; Studio los agrupa sin analizar frases.
func (m *maquinaDalvik) avisaConCategoria(categoria, codigo, origen, formato string, args ...any) {
	actividad := ""
	if m.actividad != nil {
		actividad = claseCorta(m.claseActividad())
	}
	clave := claveDiagnosticoEjecucion{
		Categoria: categoria, Codigo: codigo, Origen: origen, Actividad: actividad, Metodo: m.metodoActual,
	}
	if m.diagnosticosClave[clave] {
		return
	}
	if m.diagnosticosClave == nil {
		m.diagnosticosClave = map[claveDiagnosticoEjecucion]bool{}
	}
	mensaje := fmt.Sprintf(formato, args...)
	m.avisa("%s", mensaje)
	if len(m.diagnosticos) >= avisosMaximos || !contieneTexto(m.avisos, mensaje) {
		m.diagnosticosClave[clave] = true
		return
	}
	m.diagnosticos = append(m.diagnosticos, diagnosticoEjecucion{
		Categoria: categoria, Codigo: codigo, Origen: origen, Actividad: actividad,
		Metodo: m.metodoActual, Mensaje: mensaje,
	})
	m.diagnosticosClave[clave] = true
}

func origenMetodoEn(clase, nombre, proto string) string {
	origen := nombre + proto
	if clase != "" {
		origen = claseCorta(clase) + "." + origen
	}
	return origen
}

func (m *maquinaDalvik) origenMetodoApi(candidatos []string, nombre, proto string) string {
	clase := m.origenAPIActual
	if clase == "" && len(candidatos) > 0 {
		clase = candidatos[0]
	}
	return origenMetodoEn(clase, nombre, proto)
}

func (m *maquinaDalvik) avisaAproximacionApi(candidatos []string, nombre, proto, codigo, formato string,
	args ...any) {
	m.avisaConCategoria("api-aproximada", codigo, m.origenMetodoApi(candidatos, nombre, proto), formato, args...)
}

func bibliotecaDeCargaNativa(funcion, solicitada string) string {
	if solicitada == "" || solicitada == "null" {
		return ""
	}
	if funcion == "loadLibrary" {
		return "lib" + solicitada + ".so"
	}
	if funcion == "load" {
		if i := strings.LastIndexByte(solicitada, '/'); i >= 0 {
			solicitada = solicitada[i+1:]
		}
		if strings.HasSuffix(solicitada, ".so") {
			return solicitada
		}
	}
	return ""
}

func (m *maquinaDalvik) registraIntentoCargaNativa(funcion, solicitada string) {
	intento := intentoCargaNativa{
		Funcion: funcion, Solicitada: solicitada,
		Biblioteca: bibliotecaDeCargaNativa(funcion, solicitada),
		Metodo:     m.metodoActual, Estado: "no_cargada",
	}
	if m.actividad != nil {
		intento.Actividad = claseCorta(m.claseActividad())
	}
	for _, previo := range m.intentosNativos {
		if previo.Funcion == intento.Funcion && previo.Solicitada == intento.Solicitada &&
			previo.Actividad == intento.Actividad && previo.Metodo == intento.Metodo {
			return
		}
	}
	if m.intentosNativosVistos == nil {
		m.intentosNativosVistos = map[intentoCargaNativa]bool{}
	}
	if m.intentosNativosVistos[intento] || len(m.intentosNativos) >= avisosMaximos {
		return
	}
	m.intentosNativos = append(m.intentosNativos, intento)
	m.intentosNativosVistos[intento] = true
}

func (m *maquinaDalvik) actualizaIntentoNativo(funcion, solicitada, estado string) {
	for i := range m.intentosNativos {
		intento := &m.intentosNativos[i]
		if intento.Funcion == funcion && intento.Solicitada == solicitada {
			intento.Estado = estado
		}
	}
	// Estado es parte de la clave de deduplicación; reconstruirla evita duplicar el mismo intento
	// si otra actividad vuelve a pedir la biblioteca ya cargada.
	m.intentosNativosVistos = make(map[intentoCargaNativa]bool, len(m.intentosNativos))
	for _, intento := range m.intentosNativos {
		m.intentosNativosVistos[intento] = true
	}
}

func (m *maquinaDalvik) cargaBibliotecaNativa(funcion, solicitada string) error {
	m.registraIntentoCargaNativa(funcion, solicitada)
	nombre := bibliotecaDeCargaNativa(funcion, solicitada)
	falla := func(estado, codigo string, err error) error {
		m.actualizaIntentoNativo(funcion, solicitada, estado)
		m.avisaConCategoria("runtime-nativo", codigo, "System."+funcion,
			"System.%s(%q) no pudo cargar %s: %v", funcion, solicitada, nombre, err)
		return fmt.Errorf("System.%s(%q): %w", funcion, solicitada, err)
	}
	if nombre == "" {
		return falla("rechazada", "nombre-invalido", fmt.Errorf("nombre de biblioteca inválido"))
	}
	if m.prog == nil || m.prog.nativeLibrary == nil {
		// Las máquinas de pruebas unitarias y las sesiones anteriores que no vienen de una APK
		// conservan el comportamiento declarativo; el preview de APK siempre instala el cargador.
		return nil
	}
	data, err := m.prog.nativeLibrary(nombre)
	if err != nil {
		estado := "no_encontrada"
		if strings.Contains(err.Error(), "límite") {
			estado = "rechazada"
		}
		return falla(estado, "biblioteca-no-disponible", err)
	}
	if m.prog.nativeGuest == nil {
		api := 34
		if m.prog.androidSystemProfile != nil {
			api = m.prog.androidSystemProfile.APILevel()
		}
		m.prog.nativeGuest, err = nativearm64.NewGuest(api)
		if err != nil {
			return falla("fallida", "guest-no-inicializado", err)
		}
		if m.prog.androidSystemProfile != nil {
			if err := m.prog.nativeGuest.SetAndroidSystemProfile(m.prog.androidSystemProfile); err != nil {
				m.prog.nativeGuest = nil
				return falla("fallida", "perfil-sistema-jni-no-compatible", err)
			}
		}
		if m.apkTargetSDK > 0 {
			m.prog.nativeGuest.SetTargetSDKVersion(uint32(m.apkTargetSDK))
		}
	}
	m.prog.nativeGuest.SetStaticFieldAccess(m)
	_, version, err := m.prog.nativeGuest.LoadLibraryWithResolver(nombre, data, m.prog.nativeLibrary)
	if err != nil {
		return falla("fallida", "elf-o-jni-onload-fallido", err)
	}
	m.actualizaIntentoNativo(funcion, solicitada, "cargada")
	m.avisaConCategoria("runtime-nativo", "biblioteca-arm64-cargada", "System."+funcion,
		"System.%s(%q): %s cargada en el guest Go ARM64 (JNI version %#x)", funcion, solicitada, nombre, version)
	return nil
}

func descriptoresFirmaJNI(proto string) ([]string, string, error) {
	if len(proto) < 3 || proto[0] != '(' {
		return nil, "", fmt.Errorf("firma JNI inválida %q", proto)
	}
	pos := 1
	lee := func() (string, error) {
		inicio := pos
		for pos < len(proto) && proto[pos] == '[' {
			pos++
		}
		if pos >= len(proto) {
			return "", fmt.Errorf("descriptor truncado en %q", proto)
		}
		switch proto[pos] {
		case 'B', 'C', 'D', 'F', 'I', 'J', 'S', 'Z':
			pos++
		case 'L':
			fin := strings.IndexByte(proto[pos:], ';')
			if fin < 0 {
				return "", fmt.Errorf("descriptor de clase truncado en %q", proto)
			}
			pos += fin + 1
		case 'V':
			if pos != inicio || pos < len(proto) && proto[pos] == '[' {
				return "", fmt.Errorf("void no puede ser parámetro en %q", proto)
			}
			pos++
		default:
			return "", fmt.Errorf("descriptor %q no soportado en %q", proto[pos:pos+1], proto)
		}
		return proto[inicio:pos], nil
	}
	var params []string
	for pos < len(proto) && proto[pos] != ')' {
		param, err := lee()
		if err != nil {
			return nil, "", err
		}
		if param == "V" {
			return nil, "", fmt.Errorf("void no puede ser parámetro en %q", proto)
		}
		params = append(params, param)
	}
	if pos >= len(proto) || proto[pos] != ')' {
		return nil, "", fmt.Errorf("firma JNI sin cierre en %q", proto)
	}
	pos++
	ret, err := lee()
	if err != nil {
		return nil, "", err
	}
	if pos != len(proto) {
		return nil, "", fmt.Errorf("bytes extra en firma JNI %q", proto)
	}
	return params, ret, nil
}

func validaRetornoJNI(retorno string) error {
	switch retorno {
	case "V", "Z", "B", "C", "S", "I", "J", "F", "D":
		return nil
	default:
		if strings.HasPrefix(retorno, "L") || strings.HasPrefix(retorno, "[") {
			return nil
		}
		return fmt.Errorf("retorno JNI %s requiere un tipo/handle que el puente aún no implementa", retorno)
	}
}

func escapaNombreJNI(nombre string, separaPaquetes bool) string {
	var salida strings.Builder
	for _, unidad := range utf16.Encode([]rune(nombre)) {
		if unidad == '/' && separaPaquetes {
			salida.WriteByte('_')
			continue
		}
		switch unidad {
		case '_':
			salida.WriteString("_1")
		case ';':
			salida.WriteString("_2")
		case '[':
			salida.WriteString("_3")
		default:
			if unidad >= 'a' && unidad <= 'z' || unidad >= 'A' && unidad <= 'Z' || unidad >= '0' && unidad <= '9' {
				salida.WriteByte(byte(unidad))
			} else {
				salida.WriteString(fmt.Sprintf("_0%04x", unidad))
			}
		}
	}
	return salida.String()
}

func nombresSimboloJNI(clase, nombre, proto string, permitirCorto bool) ([]string, error) {
	params, _, err := descriptoresFirmaJNI(proto)
	if err != nil {
		return nil, err
	}
	base := "Java_" + escapaNombreJNI(clase, true) + "_" + escapaNombreJNI(nombre, false)
	argumentos := strings.Join(params, "")
	nombres := []string{base + "__" + escapaNombreJNI(argumentos, true)}
	if permitirCorto {
		nombres = append(nombres, base)
	}
	return nombres, nil
}

func claseDeclaranteNativa(program *programaDalvik, clase string, met *metodoDalvik) string {
	if program == nil || met == nil {
		return clase
	}
	descriptor := clase
	if !strings.HasPrefix(descriptor, "L") {
		descriptor = "L" + descriptor
	}
	if !strings.HasSuffix(descriptor, ";") {
		descriptor += ";"
	}
	for i := 0; i < 32; i++ {
		actual := program.clases[descriptor]
		if actual == nil {
			break
		}
		if actual.metodos[met.nombre+met.proto] == met {
			return strings.TrimSuffix(strings.TrimPrefix(descriptor, "L"), ";")
		}
		if actual.super == "" || actual.super == descriptor {
			break
		}
		descriptor = actual.super
	}
	return strings.TrimSuffix(strings.TrimPrefix(clase, "L"), ";")
}

func permiteSimboloCortoJNI(program *programaDalvik, clase, nombre string) bool {
	if program == nil {
		return true
	}
	descriptor := clase
	if !strings.HasPrefix(descriptor, "L") {
		descriptor = "L" + descriptor
	}
	if !strings.HasSuffix(descriptor, ";") {
		descriptor += ";"
	}
	actual := program.clases[descriptor]
	if actual == nil {
		return true
	}
	cuenta := 0
	for _, met := range actual.metodos {
		if met.nombre == nombre && met.acceso&0x0100 != 0 {
			cuenta++
		}
	}
	return cuenta <= 1
}

func esNuloFloatArrayJNI(value any) bool {
	if esNuloDalvikRef(value) {
		return true
	}
	array, ok := value.(*arregloDalvik)
	return ok && array == nil
}

// Dalvik comparte el patrón cero entre el entero 0 y una referencia nula; el descriptor del
// parámetro JNI es quien permite interpretar ese registro como null.
func esNuloDalvikRef(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case int32:
		return v == 0
	case int64:
		return v == 0
	case *objetoDalvik:
		return v == nil
	case *arregloDalvik:
		return v == nil
	case *nativearm64.GuestString:
		return v == nil
	case *nativearm64.GuestBitmap:
		return v == nil
	}
	return false
}

func referenciaObjetoJNI(value any) (any, string, bool) {
	if value == nil {
		return nil, "", true
	}
	switch object := value.(type) {
	case *objetoDalvik:
		if object == nil {
			return nil, "", true
		}
		descriptor := object.claseConcreta
		if descriptor == "" {
			descriptor = object.clase
		}
		if object.nativeBitmap != nil {
			return object.nativeBitmap, descriptor, descriptor != ""
		}
		if object.nativeString != nil {
			return object.nativeString, "Ljava/lang/String;", true
		}
		return object, descriptor, descriptor != ""
	case *arregloDalvik:
		if object == nil {
			return nil, "", true
		}
		return object, object.tipo, object.tipo != ""
	case *nativearm64.GuestString:
		if object == nil {
			return nil, "", true
		}
		return object, "Ljava/lang/String;", true
	case *nativearm64.GuestBitmap:
		if object == nil {
			return nil, "", true
		}
		return object, "Landroid/graphics/Bitmap;", true
	default:
		return nil, "", false
	}
}

func textoDeStringJNI(value any) (string, bool) {
	switch texto := value.(type) {
	case string:
		return texto, true
	case *objetoDalvik:
		if texto == nil {
			return "", false
		}
		if texto.nativeString != nil {
			return texto.nativeString.String(), true
		}
		if texto.clase == "Ljava/lang/String;" || texto.claseConcreta == "Ljava/lang/String;" {
			return texto.texto, true
		}
	case *nativearm64.GuestString:
		if texto != nil {
			return texto.String(), true
		}
	}
	return "", false
}

func objetoDalvikDesdeStringJNI(value any) (*objetoDalvik, bool) {
	texto, ok := value.(*nativearm64.GuestString)
	if !ok || texto == nil {
		return nil, false
	}
	return &objetoDalvik{clase: "Ljava/lang/String;", claseConcreta: "Ljava/lang/String;",
		campos: map[string]any{}, texto: texto.String(), nativeString: texto}, true
}

func nombreClaseJNI(descriptor string) string {
	if strings.HasPrefix(descriptor, "L") && strings.HasSuffix(descriptor, ";") {
		return strings.TrimSuffix(strings.TrimPrefix(descriptor, "L"), ";")
	}
	return descriptor
}

func (m *maquinaDalvik) ejecutaNativoARM64(clase string, met *metodoDalvik, args []any) (any, error) {
	if m.prog == nil || m.prog.nativeGuest == nil {
		return nil, fmt.Errorf("%s.%s%s tiene ACC_NATIVE, pero no hay una biblioteca ARM64 cargada",
			claseCorta(clase), met.nombre, met.proto)
	}
	params, retorno, err := descriptoresFirmaJNI(met.proto)
	if err != nil {
		return nil, err
	}
	if err := validaRetornoJNI(retorno); err != nil {
		return nil, fmt.Errorf("JNI %s: %w", met.nombre, err)
	}
	className := claseDeclaranteNativa(m.prog, clase, met)
	symbols, err := nombresSimboloJNI(className, met.nombre, met.proto,
		permiteSimboloCortoJNI(m.prog, className, met.nombre))
	if err != nil {
		return nil, err
	}
	guest := m.prog.nativeGuest
	guest.SetStaticFieldAccess(m)
	guest.SetReferenceAssignability(func(target, source string) (bool, bool) {
		return claseAsignableDesdeDex(m.prog, target, source)
	})
	guest.SetInstanceMethodInvoker(func(owner, name, signature string, receiver any, values []any) (any, error) {
		if nativeString, ok := receiver.(*nativearm64.GuestString); ok && nativeString != nil &&
			(owner == "java/lang/String" || owner == "Ljava/lang/String;") {
			stringObject, ok := objetoDalvikDesdeStringJNI(nativeString)
			if !ok {
				return nil, fmt.Errorf("JNI callback %s.%s%s could not adapt its String receiver", owner, name, signature)
			}
			arguments := append([]any(nil), values...)
			for i, value := range arguments {
				if argumentString, ok := value.(*nativearm64.GuestString); ok && argumentString != nil {
					arguments[i], _ = objetoDalvikDesdeStringJNI(argumentString)
				}
			}
			result, handled, callErr := m.intentaStub([]string{"Ljava/lang/String;"}, name, signature,
				arguments, stringObject)
			if exception := excepcionDe(callErr); exception != nil {
				message := ""
				if exception.objeto != nil {
					message = exception.objeto.mensajeExcepcion
				}
				guest.SetPendingExceptionObject(nombreClaseJNI(exception.tipo), message, exception.objeto)
				returnType := ""
				if close := strings.IndexByte(signature, ')'); close >= 0 {
					returnType = signature[close+1:]
				}
				switch returnType {
				case "V":
					return nil, nil
				case "J":
					return int64(0), nil
				case "F", "D":
					return float64(0), nil
				default:
					return int32(0), nil
				}
			}
			if callErr != nil {
				return nil, callErr
			}
			if !handled {
				return nil, fmt.Errorf("JNI callback method %s.%s%s is not implemented for external String", owner, name, signature)
			}
			if close := strings.IndexByte(signature, ')'); close >= 0 &&
				signature[close+1:] == "Ljava/lang/String;" && result != nil {
				if text, isString := textoDeStringJNI(result); isString {
					// CallObjectMethod recibe el texto Java del host y lo convierte a una referencia
					// GuestString; al volver a DEX esa referencia recupera el objeto String.
					return text, nil
				}
			}
			return result, nil
		}
		object, ok := receiver.(*objetoDalvik)
		if !ok || object == nil {
			return nil, fmt.Errorf("JNI callback %s.%s%s recibió receptor %T, no un objeto DEX", owner, name, signature, receiver)
		}
		ownerDescriptor := owner
		if !strings.HasPrefix(ownerDescriptor, "L") {
			ownerDescriptor = "L" + ownerDescriptor + ";"
		}
		assignable, known := claseAsignableDesdeDex(m.prog, ownerDescriptor, object.clase)
		if known && !assignable {
			return nil, fmt.Errorf("JNI callback receiver %s is not assignable to method owner %s", object.clase, ownerDescriptor)
		}
		method := m.buscaMetodo(object.clase, name, signature)
		if method == nil {
			return nil, fmt.Errorf("JNI callback method %s.%s%s is absent from loaded DEX", object.clase, name, signature)
		}
		parameters, returnType, err := descriptoresFirmaJNI(signature)
		if err != nil {
			return nil, err
		}
		if len(parameters) != len(values) {
			return nil, fmt.Errorf("JNI callback %s.%s%s received %d arguments, want %d", object.clase, name, signature, len(values), len(parameters))
		}
		arguments := make([]any, 1, len(values)+1)
		arguments[0] = object
		arguments = append(arguments, values...)
		types := make([]string, 1, len(parameters)+1)
		types[0] = object.clase
		types = append(types, parameters...)
		result, callErr := m.ejecutaCuerpo(object.clase, method, arguments, types)
		if exception := excepcionDe(callErr); exception != nil {
			message := ""
			if exception.objeto != nil {
				message = exception.objeto.mensajeExcepcion
			}
			guest.SetPendingExceptionObject(nombreClaseJNI(exception.tipo), message, exception.objeto)
			switch returnType {
			case "V":
				return nil, nil
			case "J":
				return int64(0), nil
			case "F", "D":
				return float64(0), nil
			default:
				return int32(0), nil
			}
		}
		return result, callErr
	})
	guest.SetConstructorInvoker(func(owner, signature string, values []any) (any, error) {
		ownerDescriptor := owner
		if !strings.HasPrefix(ownerDescriptor, "L") {
			ownerDescriptor = "L" + ownerDescriptor + ";"
		}
		clase := m.prog.clases[ownerDescriptor]
		if clase == nil {
			return nil, fmt.Errorf("JNI constructor owner %s is absent from loaded DEX", ownerDescriptor)
		}
		method := clase.metodos["<init>"+signature]
		if method == nil || method.acceso&0x0008 != 0 || method.item == nil {
			return nil, fmt.Errorf("JNI constructor %s.<init>%s is absent or not executable in loaded DEX", ownerDescriptor, signature)
		}
		parameters, returnType, err := descriptoresFirmaJNI(signature)
		if err != nil {
			return nil, err
		}
		if returnType != "V" {
			return nil, fmt.Errorf("JNI constructor %s.<init>%s does not return void", ownerDescriptor, signature)
		}
		if len(parameters) != len(values) {
			return nil, fmt.Errorf("JNI constructor %s.<init>%s received %d arguments, want %d", ownerDescriptor, signature, len(values), len(parameters))
		}
		if err := m.inicializaProveedorConJerarquia(clase); err != nil {
			if exception := excepcionDe(err); exception != nil {
				message := ""
				if exception.objeto != nil {
					message = exception.objeto.mensajeExcepcion
				}
				guest.SetPendingExceptionObject(nombreClaseJNI(exception.tipo), message, exception.objeto)
				return nil, nil
			}
			return nil, err
		}
		object := &objetoDalvik{clase: ownerDescriptor, claseConcreta: ownerDescriptor, campos: map[string]any{}}
		arguments := make([]any, 1, len(values)+1)
		arguments[0] = object
		arguments = append(arguments, values...)
		types := make([]string, 1, len(parameters)+1)
		types[0] = ownerDescriptor
		types = append(types, parameters...)
		if _, callErr := m.ejecutaCuerpo(ownerDescriptor, method, arguments, types); callErr != nil {
			if exception := excepcionDe(callErr); exception != nil {
				message := ""
				if exception.objeto != nil {
					message = exception.objeto.mensajeExcepcion
				}
				guest.SetPendingExceptionObject(nombreClaseJNI(exception.tipo), message, exception.objeto)
				return nil, nil
			}
			return nil, callErr
		}
		return object, nil
	})
	guest.SetStaticMethodInvoker(func(owner, name, signature string, values []any) (any, error) {
		ownerName := nombreClaseJNI(owner)
		ownerDescriptor := "L" + ownerName + ";"
		method := m.buscaMetodo(ownerDescriptor, name, signature)
		if method == nil {
			return nil, fmt.Errorf("JNI static callback method %s.%s%s is absent from loaded DEX", ownerName, name, signature)
		}
		if method.acceso&0x0008 == 0 {
			return nil, fmt.Errorf("JNI static callback %s.%s%s is not static", ownerName, name, signature)
		}
		parameters, returnType, err := descriptoresFirmaJNI(signature)
		if err != nil {
			return nil, err
		}
		if len(parameters) != len(values) {
			return nil, fmt.Errorf("JNI static callback %s.%s%s received %d arguments, want %d", ownerName, name, signature, len(values), len(parameters))
		}
		declaringClass := claseDeclaranteNativa(m.prog, ownerDescriptor, method)
		var result any
		var callErr error
		if class := m.prog.clases["L"+declaringClass+";"]; class != nil {
			callErr = m.inicializaParaAccesoEstatico(class)
		}
		if callErr == nil {
			result, callErr = m.ejecutaCuerpo(declaringClass, method, values, parameters)
		}
		if exception := excepcionDe(callErr); exception != nil {
			message := ""
			if exception.objeto != nil {
				message = exception.objeto.mensajeExcepcion
			}
			guest.SetPendingExceptionObject(nombreClaseJNI(exception.tipo), message, exception.objeto)
			switch returnType {
			case "V":
				return nil, nil
			case "J":
				return int64(0), nil
			case "F", "D":
				return float64(0), nil
			default:
				return int32(0), nil
			}
		}
		return result, callErr
	})
	method, ok, err := guest.ResolveJavaNativeMethod(className, met.nombre, met.proto, symbols)
	if err != nil {
		return nil, fmt.Errorf("resolver JNI %s.%s%s: %w", claseCorta(clase), met.nombre, met.proto, err)
	}
	if !ok {
		return nil, fmt.Errorf("%s.%s%s no está registrado por JNI_OnLoad ni exportado como %s",
			claseCorta(clase), met.nombre, met.proto, strings.Join(symbols, " o "))
	}
	static := met.acceso&0x0008 != 0
	expected := len(params)
	if !static {
		expected++
	}
	if len(args) != expected {
		return nil, fmt.Errorf("%s.%s%s recibió %d argumento(s) Dalvik; JNI espera %d",
			claseCorta(clase), met.nombre, met.proto, len(args), expected)
	}
	localFrame := guest.BeginLocalRefFrame()
	defer guest.EndLocalRefFrame(localFrame)
	defer guest.ClearPendingException()
	guestArgs := []uint64{guest.JNIEnvHandle()}
	argOffset := 0
	if static {
		guestArgs = append(guestArgs, guest.EnsureClassRef(className))
	} else {
		receiver, descriptor, ok := referenciaObjetoJNI(args[0])
		if !ok || receiver == nil {
			return nil, fmt.Errorf("JNI %s: el receptor de instancia debe ser un objeto Dalvik no nulo", met.nombre)
		}
		ref, refErr := guest.NewObjectRef(receiver, nombreClaseJNI(descriptor))
		if refErr != nil {
			return nil, fmt.Errorf("JNI %s receptor: %w", met.nombre, refErr)
		}
		guestArgs = append(guestArgs, ref)
		argOffset = 1
	}
	var floatArgs []nativearm64.ScalarFloatArgument
	arrayBackrefs := map[*arregloDalvik]uint64{}
	byteArrayBackrefs := map[*arregloDalvik]uint64{}
	booleanArrayBackrefs := map[*arregloDalvik]uint64{}
	intArrayBackrefs := map[*arregloDalvik]uint64{}
	longArrayBackrefs := map[*arregloDalvik]uint64{}
	charArrayBackrefs := map[*arregloDalvik]uint64{}
	shortArrayBackrefs := map[*arregloDalvik]uint64{}
	doubleArrayBackrefs := map[*arregloDalvik]uint64{}
	stringObjectBackrefs := map[*objetoDalvik]uint64{}
	guestStringBackrefs := map[*nativearm64.GuestString]uint64{}
	stringValueBackrefs := map[string]uint64{}
	defer func() {
		for array, ref := range arrayBackrefs {
			guest.DeleteFloatArray(ref)
			delete(m.nativeArrays, array)
		}
		for array, ref := range byteArrayBackrefs {
			guest.DeleteByteArray(ref)
			delete(m.nativeByteArrays, array)
		}
		for array, ref := range booleanArrayBackrefs {
			guest.DeleteBooleanArray(ref)
			delete(m.nativeBooleanArrays, array)
		}
		for array, ref := range intArrayBackrefs {
			guest.DeleteIntArray(ref)
			delete(m.nativeIntArrays, array)
		}
		for array, ref := range longArrayBackrefs {
			guest.DeleteLongArray(ref)
			delete(m.nativeLongArrays, array)
		}
		for array, ref := range charArrayBackrefs {
			guest.DeleteCharArray(ref)
			delete(m.nativeCharArrays, array)
		}
		for array, ref := range shortArrayBackrefs {
			guest.DeleteShortArray(ref)
			delete(m.nativeShortArrays, array)
		}
		for array, ref := range doubleArrayBackrefs {
			guest.DeleteDoubleArray(ref)
			delete(m.nativeDoubleArrays, array)
		}
	}()
	for i, descriptor := range params {
		value := args[i+argOffset]
		switch descriptor {
		case "Z", "B", "C", "S", "I":
			number, convErr := aInt32(value)
			if convErr != nil {
				return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, convErr)
			}
			guestArgs = append(guestArgs, uint64(uint32(number)))
		case "J":
			number, convErr := aInt64(value)
			if convErr != nil {
				return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, convErr)
			}
			guestArgs = append(guestArgs, uint64(number))
		case "F":
			number, convErr := aFloat32(value)
			if convErr != nil {
				return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, convErr)
			}
			floatArgs = append(floatArgs, nativearm64.Float32Argument(number))
		case "[F":
			if esNuloFloatArrayJNI(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba float[]", met.nombre, i)
			}
			ref := m.nativeArrays[array]
			values := make([]float32, len(array.datos))
			for j, item := range array.datos {
				values[j], err = aFloat32(item)
				if err != nil {
					return nil, fmt.Errorf("JNI %s float[][%d] (%T %#v): %w", met.nombre, j, item, item, err)
				}
			}
			if ref == 0 {
				ref = guest.NewFloatArray(values)
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s float[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeArrays == nil {
					m.nativeArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeArrays[array] = ref
			} else if err = guest.SetFloatArray(ref, values); err != nil {
				return nil, err
			}
			arrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "[Z":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba boolean[]", met.nombre, i)
			}
			values := make([]byte, len(array.datos))
			for j, item := range array.datos {
				number, convErr := aInt32(item)
				if convErr != nil {
					return nil, fmt.Errorf("JNI %s boolean[][%d] (%T %#v): %w", met.nombre, j, item, item, convErr)
				}
				if number != 0 {
					values[j] = 1
				}
			}
			ref := m.nativeBooleanArrays[array]
			if ref == 0 {
				ref, err = guest.NewBooleanArray(values)
				if err != nil {
					return nil, fmt.Errorf("JNI %s boolean[] parámetro %d: %w", met.nombre, i, err)
				}
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s boolean[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeBooleanArrays == nil {
					m.nativeBooleanArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeBooleanArrays[array] = ref
			} else if err = guest.SetBooleanArray(ref, values); err != nil {
				return nil, err
			}
			booleanArrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "[B":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba byte[]", met.nombre, i)
			}
			values, bytesErr := vistaBytesDeArregloDalvik(array)
			if bytesErr != nil {
				return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, bytesErr)
			}
			ref := m.nativeByteArrays[array]
			if ref == 0 {
				ref, err = guest.NewByteArray(values)
				if err != nil {
					return nil, fmt.Errorf("JNI %s byte[] parámetro %d: %w", met.nombre, i, err)
				}
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s byte[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeByteArrays == nil {
					m.nativeByteArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeByteArrays[array] = ref
			} else if err = guest.SetByteArray(ref, values); err != nil {
				return nil, err
			}
			byteArrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "[I":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba int[]", met.nombre, i)
			}
			values := make([]int32, len(array.datos))
			for j, item := range array.datos {
				values[j], err = aInt32(item)
				if err != nil {
					return nil, fmt.Errorf("JNI %s int[][%d] (%T %#v): %w", met.nombre, j, item, item, err)
				}
			}
			ref := m.nativeIntArrays[array]
			if ref == 0 {
				ref, err = guest.NewIntArray(values)
				if err != nil {
					return nil, fmt.Errorf("JNI %s int[] parámetro %d: %w", met.nombre, i, err)
				}
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s int[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeIntArrays == nil {
					m.nativeIntArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeIntArrays[array] = ref
			} else if err = guest.SetIntArray(ref, values); err != nil {
				return nil, err
			}
			intArrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "[J":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba long[]", met.nombre, i)
			}
			values := make([]int64, len(array.datos))
			for j, item := range array.datos {
				values[j], err = aInt64(item)
				if err != nil {
					return nil, fmt.Errorf("JNI %s long[][%d] (%T %#v): %w", met.nombre, j, item, item, err)
				}
			}
			ref := m.nativeLongArrays[array]
			if ref == 0 {
				ref, err = guest.NewLongArray(values)
				if err != nil {
					return nil, fmt.Errorf("JNI %s long[] parámetro %d: %w", met.nombre, i, err)
				}
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s long[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeLongArrays == nil {
					m.nativeLongArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeLongArrays[array] = ref
			} else if err = guest.SetLongArray(ref, values); err != nil {
				return nil, err
			}
			longArrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "[C":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba char[]", met.nombre, i)
			}
			values := make([]uint16, len(array.datos))
			for j, item := range array.datos {
				number, convErr := aInt32(item)
				if convErr != nil {
					return nil, fmt.Errorf("JNI %s char[][%d] (%T %#v): %w", met.nombre, j, item, item, convErr)
				}
				values[j] = uint16(number)
			}
			ref := m.nativeCharArrays[array]
			if ref == 0 {
				ref, err = guest.NewCharArray(values)
				if err != nil {
					return nil, fmt.Errorf("JNI %s char[] parámetro %d: %w", met.nombre, i, err)
				}
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s char[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeCharArrays == nil {
					m.nativeCharArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeCharArrays[array] = ref
			} else if err = guest.SetCharArray(ref, values); err != nil {
				return nil, err
			}
			charArrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "[S":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba short[]", met.nombre, i)
			}
			values := make([]int16, len(array.datos))
			for j, item := range array.datos {
				number, convErr := aInt32(item)
				if convErr != nil {
					return nil, fmt.Errorf("JNI %s short[][%d] (%T %#v): %w", met.nombre, j, item, item, convErr)
				}
				values[j] = int16(number)
			}
			ref := m.nativeShortArrays[array]
			if ref == 0 {
				ref, err = guest.NewShortArray(values)
				if err != nil {
					return nil, fmt.Errorf("JNI %s short[] parámetro %d: %w", met.nombre, i, err)
				}
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s short[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeShortArrays == nil {
					m.nativeShortArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeShortArrays[array] = ref
			} else if err = guest.SetShortArray(ref, values); err != nil {
				return nil, err
			}
			shortArrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "[D":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			array, isArray := value.(*arregloDalvik)
			if !isArray {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba double[]", met.nombre, i)
			}
			values := make([]float64, len(array.datos))
			for j, item := range array.datos {
				values[j], err = aFloat64(item)
				if err != nil {
					return nil, fmt.Errorf("JNI %s double[][%d] (%T %#v): %w", met.nombre, j, item, item, err)
				}
			}
			ref := m.nativeDoubleArrays[array]
			if ref == 0 {
				ref, err = guest.NewDoubleArray(values)
				if err != nil {
					return nil, fmt.Errorf("JNI %s double[] parámetro %d: %w", met.nombre, i, err)
				}
				if err = guest.BindObjectRef(ref, array, array.tipo); err != nil {
					return nil, fmt.Errorf("JNI %s double[] parámetro %d: %w", met.nombre, i, err)
				}
				if m.nativeDoubleArrays == nil {
					m.nativeDoubleArrays = map[*arregloDalvik]uint64{}
				}
				m.nativeDoubleArrays[array] = ref
			} else if err = guest.SetDoubleArray(ref, values); err != nil {
				return nil, err
			}
			doubleArrayBackrefs[array] = ref
			guestArgs = append(guestArgs, ref)
		case "Ljava/lang/String;":
			if esNuloDalvikRef(value) {
				guestArgs = append(guestArgs, 0)
				continue
			}
			texto, isString := textoDeStringJNI(value)
			if !isString {
				return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba java.lang.String, se recibió %T",
					met.nombre, i, value)
			}
			var ref uint64
			if objeto, ok := value.(*objetoDalvik); ok {
				if objeto.nativeString != nil {
					ref = guestStringBackrefs[objeto.nativeString]
					if ref == 0 {
						ref, err = guest.NewObjectRef(objeto.nativeString, "java/lang/String")
						if err != nil {
							return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, err)
						}
						guestStringBackrefs[objeto.nativeString] = ref
					}
				} else {
					ref = stringObjectBackrefs[objeto]
				}
				if ref == 0 {
					ref, err = guest.NewStringRef(texto)
					if err != nil {
						return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, err)
					}
					stringObjectBackrefs[objeto] = ref
				}
			} else if objeto, ok := value.(*nativearm64.GuestString); ok {
				ref = guestStringBackrefs[objeto]
				if ref == 0 {
					ref, err = guest.NewObjectRef(objeto, "java/lang/String")
					if err != nil {
						return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, err)
					}
					guestStringBackrefs[objeto] = ref
				}
			} else {
				ref = stringValueBackrefs[texto]
				if ref == 0 {
					ref, err = guest.NewStringRef(texto)
					if err != nil {
						return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, err)
					}
					stringValueBackrefs[texto] = ref
				}
			}
			guestArgs = append(guestArgs, ref)
		case "D":
			number, convErr := aFloat64(value)
			if convErr != nil {
				return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, convErr)
			}
			floatArgs = append(floatArgs, nativearm64.Float64Argument(number))
		default:
			if strings.HasPrefix(descriptor, "L") || strings.HasPrefix(descriptor, "[") {
				if esNuloDalvikRef(value) {
					guestArgs = append(guestArgs, 0)
					continue
				}
				identity, runtimeDescriptor, ok := referenciaObjetoJNI(value)
				if !ok {
					return nil, fmt.Errorf("JNI %s parámetro %d: se esperaba referencia %s, se recibió %T",
						met.nombre, i, descriptor, value)
				}
				if identity == nil {
					guestArgs = append(guestArgs, 0)
					continue
				}
				ref, refErr := guest.NewObjectRef(identity, nombreClaseJNI(runtimeDescriptor))
				if refErr != nil {
					return nil, fmt.Errorf("JNI %s parámetro %d: %w", met.nombre, i, refErr)
				}
				guestArgs = append(guestArgs, ref)
				continue
			}
			if value == nil {
				guestArgs = append(guestArgs, 0)
				continue
			}
			return nil, fmt.Errorf("JNI %s: parámetro %d de tipo %s requiere handles de objeto/string JNI",
				met.nombre, i, descriptor)
		}
	}
	if len(floatArgs) > 8 {
		return nil, fmt.Errorf("JNI %s excede los ocho registros de argumento escalar FP AAPCS64 soportados", met.nombre)
	}
	if className == "com/termux/terminal/JNI" && met.nombre == "createSubprocess" &&
		met.proto == "(Ljava/lang/String;Ljava/lang/String;[Ljava/lang/String;[Ljava/lang/String;[IIIII)I" {
		request, requestErr := termuxVirtualSubprocessRequest(args)
		if requestErr != nil {
			return nil, fmt.Errorf("JNI Termux createSubprocess arguments: %w", requestErr)
		}
		request.Filesystem = filesystemVirtualDalvik{maquina: m}
		request.GuestUID = uidInvitadoDeAplicacion(m)
		linkOptions := nativearm64.NewGuestProcessLinkOptionsWithSystemProfile(
			request.Filesystem, request.WorkingDirectory, request.Executable, m.androidSystemProfile)
		request.ProcessLinkOptions = &linkOptions
		if requestErr := guest.SetNextVirtualSubprocess(request); requestErr != nil {
			return nil, fmt.Errorf("JNI Termux createSubprocess request: %w", requestErr)
		}
		defer guest.CancelNextVirtualSubprocess()
	}
	integerResult, floatResultBits, err := guest.CallWithFP(method.Entry, guestArgs, floatArgs)
	if err != nil {
		return nil, fmt.Errorf("JNI %s.%s%s en %s: %w", claseCorta(clase), met.nombre,
			met.proto, method.Class, err)
	}
	for array, ref := range arrayBackrefs {
		actualizado := guest.FloatArray(ref)
		for i := range array.datos {
			array.datos[i] = actualizado[i]
		}
	}
	for array, ref := range byteArrayBackrefs {
		actualizado := guest.ByteArray(ref)
		if array.bytes != nil {
			copy(array.bytes, actualizado)
		} else {
			for i := range array.datos {
				array.datos[i] = int32(int8(actualizado[i]))
			}
		}
	}
	for array, ref := range booleanArrayBackrefs {
		actualizado := guest.BooleanArray(ref)
		for i, value := range actualizado {
			if value != 0 {
				array.datos[i] = int32(1)
			} else {
				array.datos[i] = int32(0)
			}
		}
	}
	for array, ref := range intArrayBackrefs {
		actualizado := guest.IntArray(ref)
		for i := range array.datos {
			array.datos[i] = actualizado[i]
		}
	}
	for array, ref := range longArrayBackrefs {
		actualizado := guest.LongArray(ref)
		for i := range array.datos {
			array.datos[i] = actualizado[i]
		}
	}
	for array, ref := range charArrayBackrefs {
		actualizado := guest.CharArray(ref)
		for i := range array.datos {
			array.datos[i] = int32(actualizado[i])
		}
	}
	for array, ref := range shortArrayBackrefs {
		actualizado := guest.ShortArray(ref)
		for i := range array.datos {
			array.datos[i] = int32(actualizado[i])
		}
	}
	for array, ref := range doubleArrayBackrefs {
		actualizado := guest.DoubleArray(ref)
		for i := range array.datos {
			array.datos[i] = actualizado[i]
		}
	}
	if exceptionClass, message, pending := guest.PendingException(); pending {
		object := guest.PendingExceptionObject()
		guest.ClearPendingException()
		descriptor := exceptionClass
		if !strings.HasPrefix(descriptor, "L") {
			descriptor = "L" + descriptor + ";"
		}
		if !strings.HasPrefix(descriptor, "L") || !strings.HasSuffix(descriptor, ";") {
			return nil, fmt.Errorf("JNI %s left an invalid pending exception class %q", met.nombre, exceptionClass)
		}
		if exceptionObject, ok := object.(*objetoDalvik); ok && exceptionObject != nil {
			return nil, &excepcionDalvik{tipo: descriptor, objeto: exceptionObject}
		}
		return nil, nuevaExcepcion(descriptor, "%s", message)
	}
	switch retorno {
	case "V":
		return nil, nil
	case "Z":
		if integerResult != 0 {
			return int32(1), nil
		}
		return int32(0), nil
	case "B":
		return int32(int8(integerResult)), nil
	case "C":
		return int32(uint16(integerResult)), nil
	case "S":
		return int32(int16(integerResult)), nil
	case "I":
		return int32(uint32(integerResult)), nil
	case "J":
		return int64(integerResult), nil
	case "F":
		return math.Float32frombits(uint32(floatResultBits)), nil
	case "D":
		return math.Float64frombits(floatResultBits), nil
	default:
		if strings.HasPrefix(retorno, "L") || strings.HasPrefix(retorno, "[") {
			if integerResult == 0 {
				return nil, nil
			}
			if descriptor, values, isObjectArray := guest.ObjectArray(integerResult); isObjectArray {
				if descriptor != retorno {
					return nil, fmt.Errorf("JNI %s devolvió %s, pero declara %s", met.nombre, descriptor, retorno)
				}
				return arregloDalvikDesdeObjectArrayJNI(descriptor, values), nil
			}
			object, ok := guest.ObjectRef(integerResult)
			if ok {
				if texto, isString := objetoDalvikDesdeStringJNI(object); isString {
					return texto, nil
				}
				if bitmap, isBitmap := object.(*nativearm64.GuestBitmap); isBitmap {
					const bitmapDescriptor = "Landroid/graphics/Bitmap;"
					return &objetoDalvik{clase: bitmapDescriptor, claseConcreta: bitmapDescriptor,
						campos: map[string]any{}, nativeBitmap: bitmap}, nil
				}
				return object, nil
			}
			if values, isByteArray := guest.PrimitiveByteArray(integerResult); isByteArray {
				if retorno != "[B" {
					return nil, fmt.Errorf("JNI %s devolvió [B, pero declara %s", met.nombre, retorno)
				}
				return &arregloDalvik{tipo: "[B", bytes: values}, nil
			}
			if descriptor, values, isPrimitiveArray := guest.PrimitiveArray(integerResult); isPrimitiveArray {
				if descriptor != retorno {
					return nil, fmt.Errorf("JNI %s devolvió %s, pero declara %s", met.nombre, descriptor, retorno)
				}
				return &arregloDalvik{tipo: descriptor, datos: values}, nil
			}
			return nil, fmt.Errorf("JNI %s devolvió jobject desconocido o temporal %#x", met.nombre, integerResult)
		}
		return nil, fmt.Errorf("JNI %s: %w", met.nombre, validaRetornoJNI(retorno))
	}
}

// claveAviso guarda el formato y hasta tres argumentos comparables sin convertirlos en texto. Es
// una clave de aceleración, no la verdad: dos formatos que producen el mismo texto siguen pasando
// por `m.vistos`, que es el registro que decide si el aviso se publica. Solo entran los tipos
// escalares ordinarios; un mapa, una estructura o un `Stringer` devuelve false y `avisa` formatea
// como antes. El tipo dinámico distingue, por ejemplo, un int32 de un int con el mismo valor.
type claveAviso struct {
	formato string
	n       uint8
	args    [3]any
}

func termuxVirtualSubprocessRequest(arguments []any) (nativearm64.VirtualSubprocessRequest, error) {
	if len(arguments) != 9 {
		return nativearm64.VirtualSubprocessRequest{}, fmt.Errorf("received %d arguments, want 9", len(arguments))
	}
	executable, ok := textoDeStringJNI(arguments[0])
	if !ok || executable == "" {
		return nativearm64.VirtualSubprocessRequest{}, fmt.Errorf("shell executable is null or not a String")
	}
	workingDirectory, ok := textoDeStringJNI(arguments[1])
	if !ok {
		return nativearm64.VirtualSubprocessRequest{}, fmt.Errorf("working directory is null or not a String")
	}
	argumentsList, err := termuxVirtualStringArray(arguments[2], "arguments")
	if err != nil {
		return nativearm64.VirtualSubprocessRequest{}, err
	}
	environment, err := termuxVirtualStringArray(arguments[3], "environment")
	if err != nil {
		return nativearm64.VirtualSubprocessRequest{}, err
	}
	return nativearm64.VirtualSubprocessRequest{
		Executable: executable, WorkingDirectory: workingDirectory,
		Arguments: argumentsList, Environment: environment,
	}, nil
}

func termuxVirtualStringArray(value any, name string) ([]string, error) {
	array, ok := value.(*arregloDalvik)
	if !ok || array == nil || array.tipo != "[Ljava/lang/String;" {
		return nil, fmt.Errorf("%s are not a String[]", name)
	}
	values := make([]string, len(array.datos))
	for index, item := range array.datos {
		if item == nil {
			return nil, fmt.Errorf("%s[%d] is null", name, index)
		}
		text, ok := textoDeStringJNI(item)
		if !ok {
			return nil, fmt.Errorf("%s[%d] is not a String", name, index)
		}
		values[index] = text
	}
	return values, nil
}

func claveAvisoDe(formato string, args []any) (claveAviso, bool) {
	if len(args) > 3 {
		return claveAviso{}, false
	}
	c := claveAviso{formato: formato, n: uint8(len(args))}
	for i, a := range args {
		switch a.(type) {
		case nil, string, bool, int, int8, int16, int32, int64,
			uint, uint8, uint16, uint32, uint64, float32, float64:
			c.args[i] = a
		default:
			return claveAviso{}, false
		}
	}
	return c, true
}

// captura anota una escritura de texto. El id se resuelve contra la tabla para que el modelo diga
// `id/total` y no un número; sin tabla se queda su número, que es lo que hay.
func (m *maquinaDalvik) captura(origen string, obj *objetoDalvik, texto string) {
	c := capturaTexto{Origen: origen, Texto: texto}
	if obj != nil {
		obj.texto = texto
		obj.textoEscrito = true
		if obj.id != 0 {
			c.IDRef = fmt.Sprintf("%#08x", obj.id)
			if m.tabla != nil {
				if tipo, clave, ok := m.tabla.nombreDeId(obj.id); ok {
					c.ID = tipo + "/" + clave
				}
			}
		}
	}
	if esOrigenDeConsola(origen) {
		m.anotaConsola(origen, texto)
	}
	// Sin tope: cada escritura se conserva, como en un dispositivo. El estado que ve el usuario
	// siempre es el último, y el registro permite reconstruir toda la ejecución.
	m.capturas = append(m.capturas, c)
}

// esOrigenDeConsola separa lo que escribe la app de lo que escribe en una view: `print`, `println` y
// `Log.*` son la salida estándar de la app y van también al panel de consola. El registro del
// emulador los conserva, porque ahí se ve todo en el orden en que ocurrió.
func esOrigenDeConsola(origen string) bool {
	switch origen {
	case "print", "println", "log":
		return true
	}
	return strings.HasPrefix(origen, "Log.")
}

// anotaConsola apila una línea con su secuencia de emisión. No se inventa la hora: el orden es lo
// que se puede medir dentro de una ejecución y lo que hace determinista el JSON.
func (m *maquinaDalvik) anotaConsola(origen, texto string) {
	m.consola = append(m.consola, lineaConsola{Origen: origen, Texto: texto, Secuencia: len(m.consola) + 1})
}

// textoDeId resuelve un id de recurso de tipo cadena contra la tabla: es lo que el framework hace
// con `@string/x`. El segundo valor dice si el id era de verdad una cadena de este paquete; con
// otro tipo (o sin tabla) no hay texto que devolver. Si la entrada es TYPE_REFERENCE se sigue por
// la misma tabla, como hace Resources.getString: solo se devuelve texto cuando está escrito en el
// resources.arsc, nunca un nombre inventado ni una cadena vacía.
func (m *maquinaDalvik) textoDeId(v any) (string, bool) {
	id, ok := v.(int32)
	if !ok || m.tabla == nil {
		return "", false
	}
	return m.textoDeReferencia(uint32(id), map[uint32]bool{}, 0)
}

// textoDeReferencia desreferencia una entrada TYPE_REFERENCE hasta un TYPE_STRING del pool global
// de la tabla. Los ids ya vistos cortan un ciclo y la profundidad acota una cadena demasiado larga;
// en los dos casos no hay cadena que devolver y el llamador conserva su error.
func (m *maquinaDalvik) textoDeReferencia(id uint32, vistos map[uint32]bool, profundidad int) (string, bool) {
	if m.tabla == nil || profundidad >= profundidadMaxima || vistos[id] {
		return "", false
	}
	vistos[id] = true
	enlace, ok := m.tabla.valorDeId(id)
	if !ok {
		return "", false
	}
	switch enlace.tipo {
	case tipoCadena:
		if int(enlace.datos) < len(m.tabla.global.cadenas) {
			return m.tabla.global.cadenas[enlace.datos], true
		}
	case tipoReferencia:
		return m.textoDeReferencia(enlace.datos, vistos, profundidad+1)
	}
	return "", false
}

// textoDe es cómo un stub imprime un valor: lo que haría `String.valueOf`.
func textoDe(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		return strconv.FormatBool(x)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case *objetoDalvik:
		// El tipo que imprime un objeto es el que tenía antes del `check-cast`: el tipo pedido
		// vive en `clase` y el real en `claseConcreta`. Sin esto, una clave de navegación
		// castada a la base se imprimía con el nombre de la base y las comparaciones por
		// texto (los mapas de proveedores) no encontraban su entrada. La cadena sigue
		// imprimiéndose vacía si está vacía, tanto si llegó como String como si fue castada.
		clase := x.clase
		if x.claseConcreta != "" {
			clase = x.claseConcreta
		}
		if clase == "Ljava/lang/String;" || clase == "Ljava/lang/CharSequence;" ||
			x.clase == "Ljava/lang/String;" || x.clase == "Ljava/lang/CharSequence;" {
			return x.texto
		}
		if x.texto != "" {
			return x.texto
		}
		return claseCorta(clase)
	case *arregloDalvik:
		return x.tipo
	}
	return fmt.Sprint(v)
}

// claveDeMapa es la clave con la que el mapa modelado guarda una entrada. Para un `Class` se usa
// su descriptor: dos clases distintas imprimían el mismo texto («java.lang.Class») y colisionaban
// al registrar entradas por clase, que el dex tomaba por duplicado. Para cualquier otro objeto del
// dex se usa su clase concreta y su valor: el campo `key` cuando lo tiene, porque el dex construye
// una instancia nueva para cada lectura de la misma entrada, y la identidad cuando no lo tiene,
// para no confundir dos instancias con campos distintos. Las cadenas y los objetos con texto propio
// siguen comparándose por texto, que es lo que el modelo ya publicaba. El texto de los avisos sale
// de `textoDe`, sin cambiar lo que ya se publica.
func claveDeMapa(v any) string {
	return claveDeMapaConProfundidad(v, 3, nil)
}

// claveDeMapaConProfundidad evita recursiones infinitas cuando un objeto se referencia a sí mismo
// en su campo `key`: a partir de ese punto, o al agotar la profundidad, vuelve a la identidad.
func claveDeMapaConProfundidad(v any, profundidad int, vistos map[*objetoDalvik]bool) string {
	o, ok := v.(*objetoDalvik)
	if !ok || o == nil {
		return textoDe(v)
	}
	// El `KClass` de Kotlin envuelve el `java.lang.Class` en su campo `jClass`.
	// Both Kotlin reflection implementations wrap a Java Class. KClass equality is
	// class identity, not identity of the wrapper allocated by getOrCreateKotlinClass.
	for _, owner := range []string{"Lkotlin/jvm/internal/ClassReference;", "Lkotlin/reflect/jvm/internal/KClassImpl;"} {
		if t := claseDeLiteral(o.campos[owner+".jClass"]); t != "" {
			return t
		}
	}
	if o.clase == "Ljava/lang/Class;" {
		if t, _ := o.campos["Ljava/lang/Class;.$tipo"].(string); t != "" {
			return t
		}
	}
	clase := o.claseConcreta
	if clase == "" {
		clase = o.clase
	}
	if clase == "Ljava/lang/String;" || clase == "Ljava/lang/CharSequence;" ||
		o.clase == "Ljava/lang/String;" || o.clase == "Ljava/lang/CharSequence;" || o.texto != "" {
		return textoDe(v)
	}
	if profundidad <= 0 || vistos[o] {
		return fmt.Sprintf("%s@%p", clase, o)
	}
	if vistos == nil {
		vistos = map[*objetoDalvik]bool{}
	}
	vistos[o] = true
	defer delete(vistos, o)
	nombres := make([]string, 0, 1)
	for nombre := range o.campos {
		if strings.HasSuffix(nombre, ".key") {
			nombres = append(nombres, nombre)
		}
	}
	if len(nombres) > 0 {
		sort.Strings(nombres)
		return fmt.Sprintf("%s#key=%s", clase,
			claveDeMapaConProfundidad(o.campos[nombres[0]], profundidad-1, vistos))
	}
	return fmt.Sprintf("%s@%p", clase, o)
}

// claseCorta convierte un descriptor en el nombre con el que se lee un aviso.
func claseCorta(descriptor string) string {
	s := strings.TrimSuffix(strings.TrimPrefix(descriptor, "L"), ";")
	return strings.ReplaceAll(s, "/", ".")
}

// claseActividad devuelve el tipo de ejecución de la actividad aunque un check-cast haya dejado
// en `clase` el tipo estático solicitado por el código Dalvik. El objeto sigue siendo la misma
// Activity: el ciclo, la navegación y el diagnóstico deben consultar su clase original.
func (m *maquinaDalvik) claseActividad() string {
	if m == nil || m.actividad == nil {
		return ""
	}
	if m.actividad.claseConcreta != "" {
		return m.actividad.claseConcreta
	}
	return m.actividad.clase
}

// cadenaDe devuelve el texto de un receptor de cadena: un literal del dex o un objeto String que
// devolvió un stub (`getText`, `getString`, `toString`). Es lo que comparten `length`, `charAt`,
// `equals` e `isEmpty`.
func cadenaDe(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case *objetoDalvik:
		if x.clase == "Ljava/lang/String;" || x.clase == "Ljava/lang/CharSequence;" {
			return x.texto, true
		}
	}
	return "", false
}

// unidadesDeCadena es la cadena en unidades de 16 bits, que es lo que cuentan `length()` y
// `charAt()`: ni bytes ni runes. «á» es una unidad y dos bytes, y un emoji son dos unidades.
func unidadesDeCadena(s string) []uint16 { return utf16.Encode([]rune(s)) }

func runasIgualesIgnorandoMayusculasJava(a, b rune) bool {
	if a == b {
		return true
	}
	mayusculaA, mayusculaB := unicode.ToUpper(a), unicode.ToUpper(b)
	if mayusculaA == mayusculaB {
		return true
	}
	return unicode.ToLower(mayusculaA) == unicode.ToLower(mayusculaB)
}

// cadenasIgualesIgnorandoMayusculasJava reproduce la comparación sin locale de String: primero
// usa el mapeo simple a mayúsculas por punto de código y, si difiere, compara el mapeo a minúsculas
// de esos resultados. No aplica expansiones como ß → SS; los índices de String siguen en UTF-16.
func cadenasIgualesIgnorandoMayusculasJava(izquierda, derecha string) bool {
	if len(unidadesDeCadena(izquierda)) != len(unidadesDeCadena(derecha)) {
		return false
	}
	a, b := []rune(izquierda), []rune(derecha)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !runasIgualesIgnorandoMayusculasJava(a[i], b[i]) {
			return false
		}
	}
	return true
}

// regionesIgualesJava compara una región ya acotada en unidades UTF-16. Cuando se ignora el caso,
// reconoce pares sustitutos completos como un único punto de código, igual que String.regionMatches.
func regionesIgualesJava(izquierda, derecha []uint16, offsetIzq, offsetDer, longitud int64, ignorarMayusculas bool) bool {
	for i := int64(0); i < longitud; {
		a, b := izquierda[int(offsetIzq+i)], derecha[int(offsetDer+i)]
		if ignorarMayusculas && a >= 0xd800 && a <= 0xdbff && b >= 0xd800 && b <= 0xdbff && i+1 < longitud {
			bajaA, bajaB := izquierda[int(offsetIzq+i+1)], derecha[int(offsetDer+i+1)]
			if bajaA >= 0xdc00 && bajaA <= 0xdfff && bajaB >= 0xdc00 && bajaB <= 0xdfff {
				runaA := utf16.DecodeRune(rune(a), rune(bajaA))
				runaB := utf16.DecodeRune(rune(b), rune(bajaB))
				if runasIgualesIgnorandoMayusculasJava(runaA, runaB) {
					i += 2
					continue
				}
				return false
			}
		}
		if a == b {
			i++
			continue
		}
		if !ignorarMayusculas {
			return false
		}
		if runasIgualesIgnorandoMayusculasJava(rune(a), rune(b)) {
			i++
			continue
		}
		return false
	}
	return true
}

// subcadenaDe recorta las unidades de 16 bits de un CharSequence entre dos índices, que es lo que
// `StringBuilder.append(CharSequence, start, end)` hace en el framework.
func subcadenaDe(v, inicio, fin any) string {
	s, ok := cadenaDe(v)
	if !ok {
		s = textoDe(v)
	}
	i, err := aInt32(inicio)
	if err != nil {
		return ""
	}
	j, err := aInt32(fin)
	if err != nil {
		return ""
	}
	unidades := unidadesDeCadena(s)
	if i < 0 || j < i || int(i) > len(unidades) {
		return ""
	}
	if int(j) > len(unidades) {
		j = int32(len(unidades))
	}
	return string(utf16.Decode(unidades[int(i):int(j)]))
}

// claseDeLiteral lee el descriptor de un `X.class`: el `const-class` del intérprete guarda el tipo
// en el campo `$tipo` del objeto de `java.lang.Class`, que es lo que el constructor de `Intent`
// necesita para saber a qué actividad apunta.
func claseDeLiteral(v any) string {
	o, ok := v.(*objetoDalvik)
	if !ok || o == nil || (o.clase != "Ljava/lang/Class;" && o.claseConcreta != "Ljava/lang/Class;") {
		return ""
	}
	tipo, _ := o.campos["Ljava/lang/Class;.$tipo"].(string)
	return tipo
}

// mascaraModifierJava uses the Java reflection flags (including shared method/field bits).
func mascaraModifierJava(nombre string) (int32, bool) {
	switch nombre {
	case "isPublic":
		return 0x0001, true
	case "isPrivate":
		return 0x0002, true
	case "isProtected":
		return 0x0004, true
	case "isStatic":
		return 0x0008, true
	case "isFinal":
		return 0x0010, true
	case "isSynchronized":
		return 0x0020, true
	case "isVolatile":
		return 0x0040, true
	case "isTransient":
		return 0x0080, true
	case "isNative":
		return 0x0100, true
	case "isInterface":
		return 0x0200, true
	case "isAbstract":
		return 0x0400, true
	case "isStrict":
		return 0x0800, true
	}
	return 0, false
}

func dexPropietarioDeClase(p *programaDalvik, desc string) *dexFile {
	// Include methodless classes in secondary DEX files.
	dexes := p.dexes
	if len(dexes) == 0 {
		dexes = dexesDelPrograma(p)
	}
	for _, candidate := range dexes {
		if candidate == nil {
			continue
		}
		for _, c := range candidate.classes {
			if c.name == desc {
				return candidate
			}
		}
	}
	return nil
}

// reflexionClaseDEX uses system annotations, not '$' naming conventions. A class without
// class_def remains unknown, rather than being described as a public static member.
func (m *maquinaDalvik) reflexionClaseDEX(desc, nombre, proto string) (any, bool, error) {
	want := "()Z"
	switch nombre {
	case "getModifiers":
		want = "()I"
	case "getDeclaringClass", "getEnclosingClass":
		want = "()Ljava/lang/Class;"
	}
	if proto != want || m.prog == nil {
		return nil, false, nil
	}
	cl := m.prog.clases[desc]
	if cl == nil {
		if (strings.HasPrefix(desc, "[") || esTipoPrimitivoClass(desc)) && nombre != "getModifiers" {
			if want == "()Z" {
				return int32(0), true, nil
			}
			return nil, true, nil
		}
		return nil, false, nil
	}
	d := dexPropietarioDeClase(m.prog, desc)
	flags := cl.acceso
	inner, anonymous := false, false
	if d != nil {
		a, found, err := d.classAnnotationWithVisibility(desc, anotacionInnerClass, visibilidadSistema)
		if err != nil {
			return nil, true, err
		}
		if found {
			f, fok := a.elements["accessFlags"]
			n, nok := a.elements["name"]
			if !fok || f.kind != valueInt || f.width > 4 || !nok || (n.kind != valueNull && n.kind != valueString) {
				return nil, true, fmt.Errorf("InnerClass inválida en %s", desc)
			}
			flags, inner, anonymous = uint32(f.raw), true, n.kind == valueNull
		}
	}
	if nombre == "getModifiers" {
		return int32(flags & 0x761f), true, nil
	}
	var enclosing string
	member, local := false, false
	if d != nil && inner {
		for _, anno := range []string{anotacionEnclosingClass, anotacionEnclosingMethod} {
			a, found, err := d.classAnnotationWithVisibility(desc, anno, visibilidadSistema)
			if err != nil {
				return nil, true, err
			}
			if !found {
				continue
			}
			v, ok := a.elements[elementoValue]
			kind := byte(valueType)
			if anno == anotacionEnclosingMethod {
				kind = valueMethod
			}
			if !ok || v.kind != kind || v.text == "" || enclosing != "" {
				return nil, true, fmt.Errorf("%s inválida en %s", anno, desc)
			}
			enclosing = v.text
			if !anonymous {
				if anno == anotacionEnclosingMethod {
					local = true
				} else {
					// D8 uses EnclosingClass for both members and classes in an initializer.
					// Only the outer class's MemberClasses list distinguishes them.
					if ownerDex := dexPropietarioDeClase(m.prog, enclosing); ownerDex != nil {
						members, found, err := ownerDex.classAnnotationWithVisibility(enclosing, anotacionMemberClasses, visibilidadSistema)
						if err != nil {
							return nil, true, err
						}
						if found {
							v, ok := members.elements[elementoValue]
							if !ok || v.kind != valueArray {
								return nil, true, fmt.Errorf("MemberClasses inválida en %s", enclosing)
							}
							for _, item := range v.items {
								if item.kind != valueType {
									return nil, true, fmt.Errorf("MemberClasses inválida en %s", enclosing)
								}
								if item.text == desc {
									member = true
								}
							}
						}
						local = !member
					} else if nombre != "isAnonymousClass" && nombre != "getEnclosingClass" {
						// An outer class outside the loaded DEX cannot establish membership.
						return nil, false, nil
					}
				}
			}
		}
	}
	switch nombre {
	case "isAnonymousClass":
		return boolAInt(anonymous), true, nil
	case "isMemberClass":
		return boolAInt(member), true, nil
	case "isLocalClass":
		return boolAInt(local), true, nil
	case "getDeclaringClass":
		if !member {
			return nil, true, nil
		}
	case "getEnclosingClass":
	}
	if enclosing == "" {
		return nil, true, nil
	}
	return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": enclosing}}, true, nil
}

type campoReflexivoDalvik struct {
	referencia dexField
	estatico   bool
}

// campoDeclaradoParaReflexion distingue los campos declarados en class_data de los field_ids que
// solo son referencias. Para el framework se añaden únicamente los campos que esta ROM sintética
// expone; una consulta no modelada sigue el despacho normal y no recibe un Field inventado.
func (m *maquinaDalvik) campoDeclaradoParaReflexion(owner, name string) (campoReflexivoDalvik, bool) {
	if m != nil && m.prog != nil {
		if clase := m.prog.clases[owner]; clase != nil {
			if campo, ok := clase.camposDeclarados[name]; ok {
				return campoReflexivoDalvik{referencia: campo, estatico: clase.camposEstaticos[name]}, true
			}
		}
	}
	if owner == "Landroid/content/pm/ApplicationInfo;" &&
		(name == "seInfo" || name == "seinfo" || name == "seInfoUser") {
		return campoReflexivoDalvik{referencia: dexField{owner: owner, name: name,
			typeOf: "Ljava/lang/String;"}}, true
	}
	if owner == "Ljava/lang/ProcessImpl;" && name == "pid" {
		return campoReflexivoDalvik{referencia: dexField{owner: owner, name: name, typeOf: "I"}}, true
	}
	if owner == "Ljava/io/FileDescriptor;" && (name == "descriptor" || name == "fd") {
		return campoReflexivoDalvik{referencia: dexField{owner: owner, name: name, typeOf: "I"}}, true
	}
	return campoReflexivoDalvik{}, false
}

func (m *maquinaDalvik) leeCampoReflexivo(field *objetoDalvik, receptor any) (campoReflexivoDalvik, any, error) {
	if field == nil {
		return campoReflexivoDalvik{}, nil, nuevaExcepcion("Ljava/lang/NullPointerException;", "Field")
	}
	owner, _ := field.campos["reflection.field.owner"].(string)
	name, _ := field.campos["reflection.field.name"].(string)
	campo, ok := m.campoDeclaradoParaReflexion(owner, name)
	if !ok {
		return campoReflexivoDalvik{}, nil, nuevaExcepcion("Ljava/lang/NoSuchFieldException;", "%s.%s", owner, name)
	}
	if campo.estatico {
		valor, err := m.leeEstatico(campo.referencia)
		return campo, valor, err
	}
	target, ok := receptor.(*objetoDalvik)
	if !ok || target == nil {
		return campoReflexivoDalvik{}, nil, nuevaExcepcion("Ljava/lang/NullPointerException;",
			"Cannot read field %s on null", name)
	}
	claseTarget := target.claseConcreta
	if claseTarget == "" {
		claseTarget = target.clase
	}
	if claseTarget != owner && !implementaInterfazDex(m.prog, claseTarget, owner) {
		return campoReflexivoDalvik{}, nil, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
			"object %s is not an instance of %s", claseCorta(claseTarget), claseCorta(owner))
	}
	valor := target.campos[claveCampo(campo.referencia)]
	if valor == nil {
		valor = valorCero(campo.referencia.typeOf)
	}
	return campo, valor, nil
}

func empaquetaValorReflexivo(tipo string, valor any) any {
	clase := ""
	switch tipo {
	case "Z":
		clase = "Ljava/lang/Boolean;"
	case "B":
		clase = "Ljava/lang/Byte;"
	case "C":
		clase = "Ljava/lang/Character;"
	case "S":
		clase = "Ljava/lang/Short;"
	case "I":
		clase = "Ljava/lang/Integer;"
	case "J":
		clase = "Ljava/lang/Long;"
	case "F":
		clase = "Ljava/lang/Float;"
	case "D":
		clase = "Ljava/lang/Double;"
	default:
		return valor
	}
	return &objetoDalvik{clase: clase, campos: map[string]any{clase + ".value": valor}}
}

func desempaquetaValorReflexivo(tipo string, valor any) (any, error) {
	if tipo == "" || tipo[0] != 'Z' && tipo[0] != 'B' && tipo[0] != 'C' && tipo[0] != 'S' &&
		tipo[0] != 'I' && tipo[0] != 'J' && tipo[0] != 'F' && tipo[0] != 'D' {
		if valor == int32(0) {
			return nil, nil
		}
		return valor, nil
	}
	obj, ok := valor.(*objetoDalvik)
	if !ok || obj == nil || obj.campos == nil {
		return nil, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "cannot unbox %T as %s", valor, tipo)
	}
	crudo, existe := obj.campos[obj.clase+".value"]
	if !existe {
		return nil, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "cannot unbox %s as %s", obj.clase, tipo)
	}
	switch tipo {
	case "Z":
		return boolAInt(boolDe(crudo)), nil
	case "B":
		n, err := aInt32(crudo)
		return int32(int8(n)), err
	case "C":
		n, err := aInt32(crudo)
		return int32(uint16(n)), err
	case "S":
		n, err := aInt32(crudo)
		return int32(int16(n)), err
	case "I":
		return aInt32(crudo)
	case "J":
		return aInt64(crudo)
	case "F":
		if n, ok := crudo.(float32); ok {
			return n, nil
		}
	case "D":
		if n, ok := crudo.(float64); ok {
			return n, nil
		}
	}
	return nil, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "cannot unbox %s as %s", obj.clase, tipo)
}

// One primitive Class per VM, shared by wrapper.TYPE and reflection.
func (m *maquinaDalvik) clasePrimitiva(desc string) *objetoDalvik {
	if m.clasesPrimitivas == nil {
		m.clasesPrimitivas = map[string]*objetoDalvik{}
	}
	if v := m.clasesPrimitivas[desc]; v != nil {
		return v
	}
	v := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": desc}}
	m.clasesPrimitivas[desc] = v
	return v
}

func esTipoPrimitivoClass(descriptor string) bool {
	switch descriptor {
	case "V", "Z", "B", "C", "S", "I", "J", "F", "D":
		return true
	default:
		return false
	}
}

// claseAsignableDesdeDex responde Class.isAssignableFrom cuando las class_def del programa
// contienen suficiente jerarquía para decidirlo. Devuelve conocido=false si una clase externa
// interrumpe la cadena antes de poder probar el resultado; el llamador conserva entonces el aviso
// de API no modelada en vez de convertir metadata ausente en un false inventado.
func claseAsignableDesdeDex(prog *programaDalvik, destino, origen string) (asignable, conocido bool) {
	if destino == "" || origen == "" {
		return false, false
	}
	if destino == origen {
		return true, true
	}
	destinoPrimitivo, origenPrimitivo := esTipoPrimitivoClass(destino), esTipoPrimitivoClass(origen)
	if destinoPrimitivo || origenPrimitivo {
		return false, true
	}
	if strings.HasPrefix(origen, "[") {
		if destino == "Ljava/lang/Object;" || destino == "Ljava/lang/Cloneable;" ||
			destino == "Ljava/io/Serializable;" {
			return true, true
		}
		if !strings.HasPrefix(destino, "[") {
			return false, true
		}
		return claseAsignableDesdeDex(prog, destino[1:], origen[1:])
	}
	if strings.HasPrefix(destino, "[") {
		return false, true
	}
	if destino == "Ljava/lang/Object;" {
		return true, true
	}
	if prog == nil {
		return false, false
	}
	pendientes := []string{origen}
	visitadas := map[string]bool{}
	completo := true
	for len(pendientes) > 0 {
		tipo := pendientes[len(pendientes)-1]
		pendientes = pendientes[:len(pendientes)-1]
		if tipo == destino {
			return true, true
		}
		if visitadas[tipo] {
			continue
		}
		visitadas[tipo] = true
		if tipo == "Ljava/lang/Object;" {
			continue
		}
		clase := prog.clases[tipo]
		if clase == nil {
			completo = false
			continue
		}
		if clase.super != "" {
			pendientes = append(pendientes, clase.super)
		} else if clase.acceso&accInterface == 0 && tipo != "Ljava/lang/Object;" {
			// Una class_def normal debe declarar a su padre. La ausencia no permite probar un no.
			completo = false
		}
		pendientes = append(pendientes, clase.interfaces...)
	}
	return false, completo
}

// esReflexion dice si alguno de los candidatos es de reflexión (java.lang.Class o su paquete
// java.lang.reflect): ahí el intérprete no puede saber qué se va a llamar, así que se rechaza por
// nombre.
func esReflexion(candidatos []string) bool {
	for _, c := range candidatos {
		if c == "Ljava/lang/Class;" || strings.HasPrefix(c, "Ljava/lang/reflect/") {
			return true
		}
	}
	return false
}

// descriptorDeNombreBinario convierte el nombre que recibe `Class.forName` en el descriptor con el
// que el dex escribe sus tipos: puntos a barras y `L…;`. Los nombres con `/`, `;`, `[` o paréntesis
// no son nombres binarios y se rechazan sin mirar la tabla. Los nombres de clase anidada conservan
// el `$` que ya traen, que es el mismo carácter que usa el descriptor.
func descriptorDeNombreBinario(nombre string) string {
	if nombre == "" || strings.ContainsAny(nombre, "/;[]()") {
		return ""
	}
	return "L" + strings.ReplaceAll(nombre, ".", "/") + ";"
}

// dexesDelPrograma junta la tabla de tipos de todos los dex que aportaron clases: `programaDalvik`
// guarda el primero como `dex` de la sesión y los demás quedan en los métodos. Una referencia que
// no tenga `class_def` solo vive en `type_ids`, y `forName` tiene que verla igual que el framework.
func dexesDelPrograma(p *programaDalvik) []*dexFile {
	vistos := map[*dexFile]bool{}
	var dexes []*dexFile
	if p == nil {
		return dexes
	}
	if p.dex != nil {
		vistos[p.dex] = true
		dexes = append(dexes, p.dex)
	}
	for _, cl := range p.clases {
		for _, met := range cl.metodos {
			if met != nil && met.dex != nil && !vistos[met.dex] {
				vistos[met.dex] = true
				dexes = append(dexes, met.dex)
			}
		}
	}
	return dexes
}

// tipoEnDexDice si el descriptor está escrito en el dex cargado, sea como clase definida o como
// tipo referenciado. Es la única fuente de `Class.forName`: nada de lo que no esté en el fichero
// se inventa ni se carga de fuera.
func (m *maquinaDalvik) tipoEnDex(descriptor string) bool {
	if m == nil || m.prog == nil || descriptor == "" {
		return false
	}
	if _, ok := m.prog.clases[descriptor]; ok {
		return true
	}
	for _, d := range dexesDelPrograma(m.prog) {
		for _, t := range d.types {
			if t == descriptor {
				return true
			}
		}
	}
	return false
}

// ejecutaOnCreate carga el programa y corre la actividad, sin pulsar nada. Es el camino de siempre:
// el emulador arranca en el estado que deja `onCreate` y espera un clic de verdad.
func ejecutaOnCreate(d *dexFile, tabla *tablaRecursos, actividad string) (*resultadoEjecucion, uint32) {
	res, layoutID, _ := ejecutaOnCreateConPulsos(d, tabla, actividad, nil)
	return res, layoutID
}

// ejecutaOnCreateConPulsos es el mismo arranque con una lista de clics: cada entrada se entrega al
// `onClick` de la vista con ese id, en orden y en la MISMA ejecución. Devolver un error fuera del
// resultado es solo para el guion (un id que no existe, una vista sin listener o una orden que no le
// corresponde): la app ejecutada a medias no se devuelve como si fuera una pantalla buena.
func ejecutaOnCreateConPulsos(d *dexFile, tabla *tablaRecursos, actividad string, pulsos []string) (*resultadoEjecucion, uint32, error) {
	eventos := make([]eventoUsuario, 0, len(pulsos))
	for _, p := range pulsos {
		eventos = append(eventos, eventoUsuario{Tipo: "pulsar", Dato: p})
	}
	return ejecutaOnCreateConEventos([]*dexFile{d}, tabla, actividad, eventos, nil, nil)
}

// ejecutaOnCreatePreparando es el mismo arranque con un gancho entre `onCreate` y los clics. Lo usa
// `apkc preview` para registrar los oyentes declarativos del layout (`android:onClick`): el
// framework los enlaza al inflar, es decir, después de que la app pida su `setContentView` y antes
// de que llegue ningún toque. Sin lista de actividades declaradas, cualquier clase del dex puede ser
// destino de `startActivity` (es el camino de las pruebas que no leen manifiesto).
func ejecutaOnCreatePreparando(d *dexFile, tabla *tablaRecursos, actividad string, pulsos []string,
	preparar func(m *maquinaDalvik)) (*resultadoEjecucion, uint32, error) {
	eventos := make([]eventoUsuario, 0, len(pulsos))
	for _, p := range pulsos {
		eventos = append(eventos, eventoUsuario{Tipo: "pulsar", Dato: p})
	}
	return ejecutaOnCreateConEventos([]*dexFile{d}, tabla, actividad, eventos, preparar, nil)
}

// ejecutaOnCreateNavegando es el nombre anterior del arranque con navegación: se queda como
// envoltorio fino para las llamadas que solo piden entregar el guion.
func ejecutaOnCreateNavegando(d *dexFile, tabla *tablaRecursos, actividad string, eventos []eventoUsuario,
	preparar func(m *maquinaDalvik), declaradas map[string]bool) (*resultadoEjecucion, uint32, error) {
	return ejecutaOnCreateConEventos([]*dexFile{d}, tabla, actividad, eventos, preparar, declaradas)
}

// ejecutaOnCreateConEventos es el arranque con el guion de entrada completo —clics, texto tecleado,
// marcas, desmarcas, recreaciones y avances del reloj lógico—, en el orden en que se pidieron, con
// ciclo de vida y navegación.
//
// `eventos` es el guion del emulador, en orden: cada `--pulsar` entrega un clic y cada `--avanzar N`
// mueve el reloj lógico y drena las tareas diferidas que vencen. El orden entre unos y otros es el
// de la línea de comandos, para que el mismo guion reproduzca el mismo JSON.
//
// `dxs` es el conjunto completo de dex del apk, en orden: la actividad lanzadora puede estar en
// cualquier `classesN.dex` y las llamadas entre clases de ficheros distintos se resuelven contra el
// dex de cada método. La pila de actividades vive aquí y no en el dex: cada pantalla conserva su
// propia máquina (sus objetos, sus capturas y sus oyentes) mientras está cubierta, y `finish()` la
// descubre otra vez sin repetir su `onCreate`, que es lo que hace que el estado vuelva como estaba.
// `declaradas` son las actividades que el manifiesto declara, por descriptor: una que no esté ahí no
// se lanza, como en el aparato.
func ejecutaOnCreateConEventos(dxs []*dexFile, tabla *tablaRecursos, actividad string, eventos []eventoUsuario,
	preparar func(m *maquinaDalvik), declaradas map[string]bool) (*resultadoEjecucion, uint32, error) {
	return ejecutaOnCreateConEventosConRom(dxs, tabla, actividad, eventos, preparar, declaradas, nil, "", nil)
}

// ejecutaOnCreateConEventosConRom es el mismo cuerpo con la ROM de la corrida. Las máquinas nuevas
// (navegación y recreación) reciben la misma instancia: los ficheros que la app creó en una pantalla
// siguen existiendo en la siguiente, como en el aparato. `paqueteReal` es el `paquete` del manifiesto
// que el modelo ya leyó: se pasa aquí para rotular las peticiones de permisos sin releer el manifiesto.
func ejecutaOnCreateConEventosConRom(dxs []*dexFile, tabla *tablaRecursos, actividad string, eventos []eventoUsuario,
	preparar func(m *maquinaDalvik), declaradas map[string]bool, rom *romDalvik, paqueteReal string,
	configurarPrograma func(*programaDalvik),
	nativeLibraries ...func(string) ([]byte, error)) (*resultadoEjecucion, uint32, error) {
	res := &resultadoEjecucion{Metodo: "onCreate"}
	prog, err := cargaPrograma(dxs...)
	if err != nil {
		res.falla(err)
		return res, 0, nil
	}
	if configurarPrograma != nil {
		configurarPrograma(prog)
	}
	if len(nativeLibraries) > 0 {
		prog.nativeLibrary = nativeLibraries[0]
	}
	m := nuevaMaquina(prog, tabla)
	// El paquete forma parte del contexto Android desde que empieza onCreate. `preparar` se llama
	// después de elegir/inflar el layout y no puede ser la primera fuente: Activity auxiliares sin
	// layout, como los hilos de inicialización de Termux, ya consultan java.io.File antes de llegar
	// a ese punto. Sin esto baseDatosPrivados caía al primer descriptor DEX (por ejemplo una
	// biblioteca shaded) y denegaba archivos del sandbox propio como si fueran almacenamiento común.
	m.apkPackage = paqueteReal
	m.cargaRespuestasRed()
	m.declaradas = declaradas
	m.rom = rom
	// la política de consentimiento se fija antes de abrir la actividad: `chatbt` comprueba el
	// permiso en `onCreate`, así que una orden entregada después del arranque llegaría tarde.
	m.concederTrasPeticion = quiereConcesionTrasPeticion(eventos)
	ciclo := []string{}
	m.registro = &ciclo
	clase, conMain := eligeClaseLanzadora(prog, actividad)
	if clase == "" {
		res.Error = "el dex no trae ninguna clase con main ni onCreate"
		return res, 0, nil
	}
	res.Actividad = claseCorta(clase)

	// todas guarda cada máquina que se abrió, incluida la que `finish()` dejó atrás: el resultado
	// suma sus pasos y sus avisos, pero las capturas y los oyentes son los de la pantalla actual.
	todas := []*maquinaDalvik{}
	pila := []*maquinaDalvik{m}

	if conMain {
		res.Metodo = "main"
		cl := prog.clases[clase]
		m.actividad = &objetoDalvik{clase: clase, campos: map[string]any{}}
		if ctor := cl.metodos["<init>()V"]; ctor != nil {
			if _, err := m.ejecutaCuerpo(clase, ctor, []any{m.actividad}, []string{clase}); err != nil {
				res.falla(err)
			}
		}
		if res.Error == "" {
			main := cl.metodos["main([Ljava/lang/String;)V"]
			vacio := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}
			if _, err := m.ejecutaCuerpo(clase, main, []any{vacio}, []string{"[Ljava/lang/String;"}); err != nil {
				res.falla(err)
			}
		}
	} else {
		if err := m.abreActividad(clase, preparar, false); err != nil {
			res.falla(err)
			res.Pasos = m.pasos
			res.Capturas = m.capturas
			res.Consola = m.consola
			res.Avisos = m.avisos
			res.Cortes = append(res.Cortes, m.cortes...)
			res.Diagnosticos = append(res.Diagnosticos, m.diagnosticos...)
			res.IntentosNativos = append(res.IntentosNativos, m.intentosNativos...)
			res.Marcas = m.marcasDeVista()
			res.Pistas = m.pistasDeVista()
			res.Recursos = m.recursosDeVista()
			res.Ciclo = m.ciclo
			res.SolicitudesPermisos = solicitudesPermisosPublicadasConPaquete(m, paqueteReal)
			res.maquina = m
			return res, m.layoutID, nil
		}
		res.Pantallas = append(res.Pantallas, res.Actividad)
	}
	todas = append(todas, m)

	// estabiliza lleva la app al estado que pide su código: abre la actividad que dejó pendiente un
	// `startActivity` y vuelve a la anterior si alguien llamó a `finish()`. Se repite hasta que no
	// quede nada pendiente, porque una pantalla nueva puede navegar a otra en su propio `onCreate`.
	estabiliza := func() {
		for {
			if m.pendiente != "" {
				destino := m.pendiente
				m.pendiente = ""
				if len(todas) >= pantallasMaximas {
					// el tope simétrico de los clics: una navegación circular se corta aquí en vez
					// de encadenar pantallas sin fin; se avisa y se queda delante la última viva
					detalle := fmt.Sprintf("startActivity a %s no se abrió: el tope de %d pantallas",
						claseCorta(destino), pantallasMaximas)
					actividad := ""
					if m.actividad != nil {
						actividad = claseCorta(m.claseActividad())
					}
					m.agregaCorte(corteEjecucion{
						Tipo: "limite_pantallas", Actividad: actividad, Destino: claseCorta(destino),
						Ejecutados: len(todas), Limite: pantallasMaximas, Detalle: detalle,
					})
					m.avisa("startActivity a %s no se abrió: el tope de %d pantallas", claseCorta(destino),
						pantallasMaximas)
					continue
				}
				if _, ok := prog.clases[destino]; !ok {
					m.avisa("startActivity a %s: la clase no está en el dex", claseCorta(destino))
					continue
				}
				if m.declaradas != nil && !m.declaradas[destino] {
					m.avisa("startActivity a %s: no está declarada en el manifiesto", claseCorta(destino))
					continue
				}
				m.pausa()
				nueva := nuevaMaquina(prog, tabla)
				nueva.declaradas = m.declaradas
				nueva.apkPackage = paqueteReal
				nueva.registro = m.registro
				nueva.almacen = m.almacen
				nueva.reloj = m.reloj
				nueva.rom = m.rom
				nueva.intent = m.intentoSaliente
				if err := nueva.abreActividad(destino, preparar, true); err != nil {
					m.avisa("la actividad %s no arrancó: %v", claseCorta(destino), err)
					m.reanuda()
					continue
				}
				todas = append(todas, nueva)
				pila = append(pila, nueva)
				m = nueva
				res.Pantallas = append(res.Pantallas, claseCorta(destino))
				continue
			}
			if m.terminada {
				m.terminada = false
				m.cierra()
				if len(pila) > 1 {
					pila = pila[:len(pila)-1]
					m = pila[len(pila)-1]
					m.reanuda()
					res.Pantallas = append(res.Pantallas, claseCorta(m.claseActividad()))
					continue
				}
				m.avisa("finish() en la única actividad: la app se queda sin pantalla")
			}
			return
		}
	}
	estabiliza()

	// recreaActual mata y vuelve a crear la actividad que está delante con su Bundle, como una
	// rotación: guarda el estado, ejecuta la secuencia de cierre y arranca una máquina nueva que
	// recibe ese Bundle no nulo. Las actividades cubiertas no se tocan: la pila conserva su sitio y
	// solo la recreada repite su `onCreate`.
	recreaActual := func() error {
		if m.actividad == nil || m.claseActividad() == "" {
			return fmt.Errorf("--recrear sin actividad que recrear")
		}
		claseRecreada := m.claseActividad()
		bundle := m.despideParaRecrear()
		nueva := nuevaMaquina(prog, tabla)
		nueva.declaradas = m.declaradas
		nueva.apkPackage = paqueteReal
		nueva.registro = m.registro
		nueva.almacen = m.almacen
		nueva.reloj = m.reloj
		nueva.rom = m.rom
		nueva.intent = m.intent
		nueva.bundleInicial = bundle
		nueva.estadoGuardado = m.estadoGuardado
		if err := nueva.abreActividad(claseRecreada, preparar, true); err != nil {
			m.avisa("la recreación de %s no arrancó: %v", claseCorta(claseRecreada), err)
			return fmt.Errorf("--recrear de %s: %w", claseCorta(claseRecreada), err)
		}
		todas = append(todas, nueva)
		if len(pila) == 0 {
			pila = append(pila, nueva)
		} else {
			pila[len(pila)-1] = nueva
		}
		m = nueva
		res.Pantallas = append(res.Pantallas, claseCorta(claseRecreada))
		return nil
	}

	// el guion pedido, en orden y solo si la app llegó viva a este punto. El estado que ve cada orden
	// incluye las anteriores, porque comparten la misma máquina: es lo que hace que
	// `--pulsar a --pulsar a` deje el contador en 2 y no en 1, y que teclear antes de pulsar cambie lo
	// que el onClick lee. Entre orden y orden se estabiliza la navegación —la siguiente va a la
	// pantalla que quedó delante— y se drenan las tareas diferidas que ya vencieron. Ni los clics ni
	// los tecleos ni las marcas ni los avances del reloj tienen tope: los pone el usuario y el
	// emulador los entrega todos.
	var errEventos error
	if res.Error == "" {
		// drena corre, por orden de instante, las tareas que vencen hasta `limite`: primero la de
		// menor instante y, a igual instante, la que se encoló antes. Se repite porque una tarea
		// puede navegar a otra pantalla: la nueva trae su propia cola y es esa la que sigue. Al
		// terminar, el reloj queda en el límite, que es la hora que pidió el guion; si la cola se
		// cortó por la salvaguarda, se queda en el instante de la última tarea ejecutada.
		drena := func(limite int64) {
			for m.vence(limite) {
				estabiliza()
			}
			if !m.cortada && m.ahora() < limite && m.reloj != nil {
				*m.reloj = limite
			}
		}
		// lo que la app posteó en el arranque sin retraso corre antes de cualquier orden
		drena(m.ahora())
		// el arranque terminó: desde aquí las órdenes del guion vuelven a correr `runOnUiThread` en
		// el acto, que es el comportamiento medido por los clics hasta ahora.
		for _, maq := range todas {
			maq.enArranque = false
		}
		// base del delta del hot swap: el dex del método que se va a sustituir, que en un apk con
		// varios dex puede no ser el primero. Se recalcula en cada orden porque el swap anterior
		// ya instaló su propio dex en el método.
		base := prog.dex
		for _, orden := range eventos {
			if orden.Tipo == ordenConcederTrasPeticionTipo {
				// ya se aplicó antes de `onCreate`; la orden no toca la pantalla ni el consentimiento
				// en este punto, para que el mismo guion sirva con una petición en el arranque.
				continue
			}
			if orden.Tipo == ordenIntercambiarTipo {
				// el hot swap del guion: el dex nuevo entra en la tabla de despacho de la sesión
				// viva, sin recrear la actividad ni sus objetos. Va donde se escribió, así que un
				// clic anterior ve el cuerpo viejo y uno posterior el nuevo.
				nuevo, err := readDex(orden.Dex)
				if err != nil {
					errEventos = fmt.Errorf("--intercambiar %s: %w", orden.Dato, err)
					break
				}
				claseSwap, nombreSwap, protoSwap, errFirma := parteFirmaDeIntercambio(orden.Dato)
				if errFirma == nil {
					if cl, ok := prog.clases[claseSwap]; ok {
						if met := cl.metodos[nombreSwap+protoSwap]; met != nil && met.dex != nil {
							base = met.dex
						}
					}
				}
				cambios, err := deltaDeDexes(base, nuevo)
				if err != nil {
					errEventos = fmt.Errorf("--intercambiar %s: %w", orden.Dato, err)
					break
				}
				hechos, err := m.aplicaDelta(cambios, nuevo)
				if err != nil {
					errEventos = fmt.Errorf("--intercambiar %s: %w", orden.Dato, err)
					break
				}
				// la base del siguiente delta es el dex recién instalado; en fallo no se tocó
				base = nuevo
				res.Intercambios = append(res.Intercambios, hechos...)
				estabiliza()
				drena(m.ahora())
				continue
			}
			if orden.Tipo == ordenAvanzarTipo {
				ms, err := strconv.ParseInt(orden.Dato, 10, 64)
				if err != nil || ms < 0 {
					errEventos = fmt.Errorf("--avanzar %q no son milisegundos enteros no negativos",
						orden.Dato)
					break
				}
				if err := m.avanza(ms); err != nil {
					errEventos = err
					break
				}
				drena(m.ahora())
				continue
			}
			if orden.Tipo == ordenRecrearTipo {
				if err := recreaActual(); err != nil {
					errEventos = err
					break
				}
				estabiliza()
				drena(m.ahora())
				continue
			}
			pedido := orden.Dato
			if orden.Tipo == ordenPulsarTipo && esOrdenDeDialogo(pedido) {
				if err := m.pulsaBotonDeDialogo(pedido); err != nil {
					errEventos = err
					break
				}
				res.Pulsaciones = append(res.Pulsaciones, pedido)
				estabiliza()
				drena(m.ahora())
				continue
			}
			// `id/lista:1` es un clic en una fila: la forma lleva la posición después de los dos
			// puntos, y es la única que le entrega al `onItemClick` el número que tocó. El mismo
			// cuerpo lo usa la sesión viva en aplicaEvento (previewsesion.go).
			if orden.Tipo == ordenPulsarTipo {
				atendida, err := m.pulsaFilaPedida(tabla, res, pedido)
				if err != nil {
					errEventos = err
					break
				}
				if atendida {
					estabiliza()
					drena(m.ahora())
					continue
				}
			}
			if err := m.entregaEvento(tabla, orden, res); err != nil {
				errEventos = err
				break
			}
			if m.recrearPendiente {
				m.recrearPendiente = false
				if err := recreaActual(); err != nil {
					errEventos = err
					break
				}
			}
			estabiliza()
			drena(m.ahora())
		}
	}

	// el resultado es el de la pantalla actual, con la suma de lo que hicieron las que se visitaron
	res.Actividad = claseCorta(m.claseActividad())
	res.Capturas = m.capturas
	res.Oyentes = m.oyentesDeVista()
	res.Marcas = m.marcasDeVista()
	res.Pistas = m.pistasDeVista()
	res.Recursos = m.recursosDeVista()
	diagnosticosVistos := map[diagnosticoEjecucion]bool{}
	intentosNativosVistos := map[intentoCargaNativa]bool{}
	for _, x := range todas {
		res.Pasos += x.pasos
		res.Interacciones += x.interaccion
		res.Tareas += x.tareas
		res.Consola = append(res.Consola, x.consola...)
		for _, a := range x.avisos {
			if !contieneTexto(res.Avisos, a) {
				res.Avisos = append(res.Avisos, a)
			}
		}
		res.Cortes = append(res.Cortes, x.cortes...)
		for _, diagnostico := range x.diagnosticos {
			if !diagnosticosVistos[diagnostico] {
				diagnosticosVistos[diagnostico] = true
				res.Diagnosticos = append(res.Diagnosticos, diagnostico)
			}
		}
		for _, intento := range x.intentosNativos {
			if !intentosNativosVistos[intento] {
				intentosNativosVistos[intento] = true
				res.IntentosNativos = append(res.IntentosNativos, intento)
			}
		}
		for _, p := range x.peticionesRed {
			vista := false
			for _, q := range res.PeticionesRed {
				if p == q {
					vista = true
					break
				}
			}
			if !vista {
				res.PeticionesRed = append(res.PeticionesRed, p)
			}
		}
		// la petición se registró al emitir el aviso; aquí se publica tal cual, con la entrega ya
		// resuelta por el callback síncrono, para que la página no tenga que leer el texto.
		res.SolicitudesPermisos = append(res.SolicitudesPermisos, solicitudesPermisosPublicadasConPaquete(x, paqueteReal)...)
	}
	res.Reloj = m.ahora()
	res.Ciclo = ciclo
	// el estado que sobrevive a la ejecución se publica tal cual: el Bundle de la última recreación
	// y el SharedPreferences de toda la ejecución, sin inventar lo que la app no escribió
	if m.estadoGuardado != nil {
		res.Bundle = m.estadoGuardado
	}
	res.Preferencias = m.almacen.volcado()
	// la máquina que quedó delante es la que sabe qué listas tienen adaptador: el modelo se la
	// pide para ejecutar cada `getView` cuando ya se entregaron los clics
	res.maquina = m
	// la capa de diálogos y el último aviso efímero son los de la pantalla que quedó delante
	res.Dialogos = m.dialogosDeVista()
	res.Menu = m.menuVista()
	res.Toast = m.toast
	res.Snackbar = m.snackbar
	// la consola se renumera al unir las pantallas: `secuencia` es el orden real de emisión
	for i := range res.Consola {
		res.Consola[i].Secuencia = i + 1
	}
	return res, m.layoutID, errEventos
}

// Las fuentes son virtuales y solo existen si el host las anuncia explícitamente.
const inputManagerDalvik = "Landroid/hardware/input/InputManager;"
const inputDeviceDalvik = "Landroid/view/InputDevice;"

type registroInputDalvik struct {
	listener *objetoDalvik
	handler  *objetoDalvik
	activo   bool
}

func fuenteInputDalvik(kind string) (int32, int32, bool) {
	switch kind {
	case "keyboard":
		return 0x101, 2, true
	case "mouse":
		return 0x2002, 0, true
	case "touch":
		return 0x1002, 0, true
	case "pen":
		return 0x4002, 0, true
	}
	return 0, 0, false
}
func parseInputDalvik(dato string) (int32, string, error) {
	p := strings.Split(dato, ":")
	if len(p) < 2 {
		return 0, "", fmt.Errorf("input-device: set:id:keyboard|mouse|touch|pen o remove:id")
	}
	id, err := strconv.ParseInt(p[1], 10, 32)
	if err != nil || id <= 0 {
		return 0, "", fmt.Errorf("input-device: id positivo requerido")
	}
	if p[0] == "remove" && len(p) == 2 {
		return int32(id), "", nil
	}
	if p[0] == "set" && len(p) == 3 {
		if _, _, ok := fuenteInputDalvik(p[2]); ok {
			return int32(id), p[2], nil
		}
	}
	return 0, "", fmt.Errorf("input-device: operación o fuente no soportada: %q", dato)
}
func (m *maquinaDalvik) gestorInputDalvik() *objetoDalvik {
	if m.prog.inputManager == nil {
		m.prog.inputManager = &objetoDalvik{clase: inputManagerDalvik, campos: map[string]any{}}
	}
	return m.prog.inputManager
}
func (m *maquinaDalvik) cambiaInputDalvik(dato string) error {
	id, kind, err := parseInputDalvik(dato)
	if err != nil {
		return err
	}
	if m.prog == nil {
		return fmt.Errorf("input-device: sin programa")
	}
	if m.prog.inputDevices == nil {
		m.prog.inputDevices = map[int32]*objetoDalvik{}
	}
	previo := m.prog.inputDevices[id]
	callback := "onInputDeviceRemoved"
	if kind == "" {
		if previo == nil {
			return nil
		}
		delete(m.prog.inputDevices, id)
	} else {
		if previo != nil && previo.campos["input.kind"] == kind {
			return nil
		}
		if previo == nil && len(m.prog.inputDevices) >= 32 {
			return fmt.Errorf("input-device: límite de 32 fuentes virtuales")
		}
		gen := int32(1)
		callback = "onInputDeviceAdded"
		if previo != nil {
			gen = previo.campos["input.generation"].(int32) + 1
			callback = "onInputDeviceChanged"
		}
		sources, keyboard, _ := fuenteInputDalvik(kind)
		m.prog.inputDevices[id] = &objetoDalvik{clase: inputDeviceDalvik, campos: map[string]any{"input.id": id, "input.kind": kind, "input.sources": sources, "input.keyboard": keyboard, "input.generation": gen, "input.descriptor": fmt.Sprintf("apkc:virtual:%d", id)}}
	}
	for _, reg := range m.inputListeners {
		r := reg
		if !r.activo {
			continue
		}
		m.programa(m.ahora(), "InputManager."+callback, nil, func() error {
			if !r.activo {
				return nil
			}
			clase := r.listener.clase
			if r.listener.claseConcreta != "" {
				clase = r.listener.claseConcreta
			}
			met := m.buscaMetodo(clase, callback, "(I)V")
			if met == nil {
				return fmt.Errorf("listener %s no declara %s(I)V", clase, callback)
			}
			_, err := m.ejecutaCuerpo(clase, met, []any{r.listener, id}, []string{clase, "I"})
			return err
		})
	}
	return nil
}
func (m *maquinaDalvik) intentaInputDalvik(manager, device bool, nombre, proto string, vals []any, obj *objetoDalvik) (any, bool, error) {
	if m.prog == nil || !stubsFrameworkActivos {
		return nil, false, nil
	}
	if (manager && obj == m.gestorInputDalvik()) || (device && obj == nil) {
		switch {
		case (manager && nombre == "getInputDeviceIds" || device && nombre == "getDeviceIds") && proto == "()[I" && len(vals) == 0:
			ids := make([]int, 0, len(m.prog.inputDevices))
			for id := range m.prog.inputDevices {
				ids = append(ids, int(id))
			}
			sort.Ints(ids)
			a := &arregloDalvik{tipo: "[I", datos: make([]any, 0, len(ids))}
			for _, id := range ids {
				a.datos = append(a.datos, int32(id))
			}
			return a, true, nil
		case (manager && nombre == "getInputDevice" || device && nombre == "getDevice") && proto == "(I)Landroid/view/InputDevice;" && len(vals) == 1:
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if d := m.prog.inputDevices[id]; d != nil {
				return d, true, nil
			}
			return nil, true, nil
		case manager && nombre == "registerInputDeviceListener" && proto == "(Landroid/hardware/input/InputManager$InputDeviceListener;Landroid/os/Handler;)V" && len(vals) == 2:
			l, _ := vals[0].(*objetoDalvik)
			if l == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "listener nulo")
			}
			h, _ := vals[1].(*objetoDalvik)
			for _, r := range m.inputListeners {
				if r.listener == l && r.activo {
					return nil, true, nil
				}
			}
			if len(m.inputListeners) >= 128 {
				return nil, true, fmt.Errorf("InputManager: límite de listeners")
			}
			m.inputListeners = append(m.inputListeners, &registroInputDalvik{l, h, true})
			return nil, true, nil
		case manager && nombre == "unregisterInputDeviceListener" && proto == "(Landroid/hardware/input/InputManager$InputDeviceListener;)V" && len(vals) == 1:
			l, _ := vals[0].(*objetoDalvik)
			if l == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "listener nulo")
			}
			quedan := m.inputListeners[:0]
			for _, r := range m.inputListeners {
				if r.listener == l {
					r.activo = false
				} else {
					quedan = append(quedan, r)
				}
			}
			m.inputListeners = quedan
			return nil, true, nil
		}
	}
	if device && obj != nil && obj.campos["input.id"] != nil {
		if len(vals) == 0 {
			switch nombre + proto {
			case "getId()I":
				return obj.campos["input.id"], true, nil
			case "getGeneration()I":
				return obj.campos["input.generation"], true, nil
			case "getSources()I":
				return obj.campos["input.sources"], true, nil
			case "getKeyboardType()I":
				return obj.campos["input.keyboard"], true, nil
			case "getName()Ljava/lang/String;":
				return cadenaObjeto("APKC virtual " + obj.campos["input.kind"].(string)), true, nil
			case "getDescriptor()Ljava/lang/String;":
				return cadenaObjeto(obj.campos["input.descriptor"].(string)), true, nil
			case "isVirtual()Z":
				return int32(1), true, nil
			case "isExternal()Z", "getVendorId()I", "getProductId()I":
				return int32(0), true, nil
			case "getMotionRanges()Ljava/util/List;":
				return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: []any{}}, true, nil
			}
		}
		if nombre == "supportsSource" && proto == "(I)Z" && len(vals) == 1 {
			src, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return boolAInt(obj.campos["input.sources"].(int32)&src == src), true, nil
		}
	}
	return nil, false, nil
}

// entregaEvento ejecuta una orden de entrada sobre la pantalla que está delante. Cada tipo comprueba
// que la vista exista y que la orden le corresponda: un id que no resuelve, un clic sin oyente, texto
// a una vista que no es un EditText o una marca sobre algo que no se marca devuelven error, porque un
// modelo a medias se leería como si la orden hubiera funcionado.
func (m *maquinaDalvik) entregaEvento(tabla *tablaRecursos, e eventoUsuario, res *resultadoEjecucion) error {
	switch e.Tipo {
	case "input-device":
		return m.cambiaInputDalvik(e.Dato)
	case "pulsar":
		if strings.HasPrefix(e.Dato, "vista-codigo-") {
			v := m.vistaCodigoPorRuta(e.Dato)
			if v == nil || v.oyente == nil || !visibilidadMedidaDeVista(v, m) {
				return fmt.Errorf("vista programática no pulsable: %q", e.Dato)
			}
			base := m.pasosBase
			m.pasosBase = m.pasos
			defer func() { m.pasosBase = base }()
			m.ejecutaOnClick(oyenteRegistrado{oyente: v.oyente, vista: v}, e.Dato)
			res.Pulsaciones = append(res.Pulsaciones, e.Dato)
			return nil
		}
		id, err := idDeEvento(tabla, e.Tipo, e.Dato)
		if err != nil {
			return err
		}
		if !m.pulsa(id) {
			return fmt.Errorf("no se puede pulsar %q: ninguna vista con ese id se registró "+
				"como OnClickListener%s", e.Dato, listaDeOyentes(m))
		}
		res.Pulsaciones = append(res.Pulsaciones, e.Dato)
	case "escribir":
		idParte, texto := partirEscribir(e.Dato)
		if strings.HasPrefix(idParte, "dialogo-campo-") {
			v := m.controlDialogo(strings.TrimPrefix(idParte, "dialogo-campo-"))
			if v == nil || !admiteTecleo(tipoDeVista(v.clase)) {
				return fmt.Errorf("campo de diálogo no editable: %q", idParte)
			}
			anterior := v.texto
			v.texto = texto
			v.textoEscrito = true
			m.interaccion++
			m.avisaTecleo(v, anterior, texto)
			res.Escrituras = append(res.Escrituras, e.Dato)
			return nil
		}
		id, err := idDeEvento(tabla, e.Tipo, idParte)
		if err != nil {
			return err
		}
		if tipo := m.tiposVista[id]; tipo != "" && !admiteTecleo(tipo) {
			return fmt.Errorf("no se puede escribir en %q: el layout dice %s y solo se teclea en un "+
				"EditText", idParte, tipo)
		}
		m.interaccion++
		m.escribe(id, texto)
		res.Escrituras = append(res.Escrituras, e.Dato)
	case "marcar", "desmarcar":
		id, err := idDeEvento(tabla, e.Tipo, e.Dato)
		if err != nil {
			return err
		}
		if tipo := m.tiposVista[id]; tipo != "" && !esTipoMarcable(tipo) {
			return fmt.Errorf("no se puede %s %q: el layout dice %s y solo se marcan CheckBox, "+
				"RadioButton o Switch", e.Tipo, e.Dato, tipo)
		}
		m.interaccion++
		m.marcaVista(m.vista(id), e.Tipo == "marcar")
	case ordenMenuTipo:
		// desplegar el menú de opciones: construye lo que la app añada con `menu.add` y deja los
		// ítems en el modelo; el clic de cada uno llega después con `--menu-item`
		if err := m.abreMenuDeOpciones(); err != nil {
			return err
		}
	case ordenMenuItemTipo:
		if err := m.pulsaItemDeMenu(e.Dato); err != nil {
			return err
		}
	}
	return nil
}

// contieneTexto dice si la lista ya tiene ese aviso, para no repetirlo al unir pantallas.
func contieneTexto(lista []string, texto string) bool {
	for _, s := range lista {
		if s == texto {
			return true
		}
	}
	return false
}

// abreActividad crea la instancia, ejecuta su constructor, su `onCreate` y —si no navegó ni se
// cerró en él— su `onStart` y su `onResume`. `exigirLayout` distingue la lanzadora (que puede
// quedarse sin `setContentView` y usar el layout que pidió el comando) de una actividad abierta por
// `startActivity`, que sin layout propio no tiene nada que enseñar.
func (m *maquinaDalvik) abreActividad(clase string, preparar func(*maquinaDalvik), exigirLayout bool) error {
	cl, ok := m.prog.clases[clase]
	if !ok {
		return fmt.Errorf("la actividad %s no está en el dex", claseCorta(clase))
	}
	obj := &objetoDalvik{clase: clase, campos: map[string]any{}}
	m.actividad = obj
	if ctor := cl.metodos["<init>()V"]; ctor != nil {
		if _, err := m.ejecutaCuerpo(clase, ctor, []any{obj}, []string{clase}); err != nil {
			return err
		}
	}
	onCreate := cl.metodos["onCreate(Landroid/os/Bundle;)V"]
	if onCreate == nil {
		return fmt.Errorf("%s no tiene onCreate(Landroid/os/Bundle;)V", claseCorta(clase))
	}
	// en una recreación el framework entrega un Bundle no nulo; en el arranque normal, null
	var savedInstanceState any
	if m.bundleInicial != nil {
		savedInstanceState = m.bundleInicial
	}
	m.anotaCiclo("onCreate")
	if _, err := m.ejecutaCuerpo(clase, onCreate, []any{obj, savedInstanceState},
		[]string{clase, "Landroid/os/Bundle;"}); err != nil {
		return err
	}
	// una actividad abierta por `startActivity` que no llama a `setContentView` no tiene nada que
	// enseñar: en el aparato se queda en blanco. Sin este rechazo el modelo caía al layout `main`
	// de la lanzadora y la pantalla mentía. `estabiliza` ya avisa con este error y reanuda la
	// actividad anterior. No es un defecto si la pantalla navega o se cierra en su `onCreate`
	// (un redirect de arranque): en ese caso nunca llega a pintarse y la pila sigue su curso.
	if exigirLayout && m.layoutID == 0 && m.contenidoProgramatico() == nil && m.pendiente == "" && !m.terminada {
		return fmt.Errorf("%s no llamó a setContentView: una actividad abierta no hereda el layout "+
			"de la lanzadora", claseCorta(clase))
	}
	// el layout ya se sabe (lo dijo `setContentView`): sus `android:onClick` se enlazan aquí, como
	// haría el inflado, antes de que la app lea nada en `onStart` o `onResume`
	if preparar != nil && m.contenidoProgramatico() == nil && (!exigirLayout || m.layoutID != 0) {
		preparar(m)
	}
	if m.pendiente == "" && !m.terminada {
		if err := m.cicloDe("onStart", "()V"); err != nil {
			return err
		}
		// el framework llama a `onRestoreInstanceState` entre `onStart` y `onResume`, con el mismo
		// Bundle que recibió `onCreate`
		if m.bundleInicial != nil {
			if err := m.cicloDeCon("onRestoreInstanceState", "(Landroid/os/Bundle;)V",
				[]any{m.bundleInicial}, []string{"Landroid/os/Bundle;"}); err != nil {
				return err
			}
		}
		if err := m.cicloDe("onResume", "()V"); err != nil {
			return err
		}
		m.arrancada = true
		if err := m.entregaVinculosServicio(); err != nil {
			return err
		}
	}
	return nil
}

// cicloDe llama a un método del ciclo de vida si la actividad lo declara. No lo inventa: si no está
// en el dex, no se anota ni se ejecuta.
func (m *maquinaDalvik) cicloDe(nombre, proto string) error {
	return m.cicloDeCon(nombre, proto, nil, nil)
}

// cicloDeCon es el mismo ciclo con argumentos extra, para `onRestoreInstanceState(Bundle)`.
func (m *maquinaDalvik) cicloDeCon(nombre, proto string, extra []any, tipos []string) error {
	if m.actividad == nil {
		return nil
	}
	met := m.buscaMetodo(m.claseActividad(), nombre, proto)
	if met == nil {
		return nil
	}
	m.anotaCiclo(nombre)
	args := append([]any{m.actividad}, extra...)
	argTipos := append([]string{m.claseActividad()}, tipos...)
	if _, err := m.ejecutaCuerpo(m.claseActividad(), met, args, argTipos); err != nil {
		return err
	}
	return nil
}

func (m *maquinaDalvik) anotaCiclo(nombre string) {
	clase := ""
	if m.actividad != nil {
		clase = claseCorta(m.claseActividad()) + "."
	}
	m.ciclo = append(m.ciclo, clase+nombre)
	if m.registro != nil {
		*m.registro = append(*m.registro, clase+nombre)
	}
}

// pausa deja la actividad cubierta por otra: `onPause` y `onStop`, si los declara.
func (m *maquinaDalvik) pausa() {
	if !m.arrancada {
		return
	}
	if err := m.cicloDe("onPause", "()V"); err != nil {
		m.avisa("onPause de %s falló: %v", claseCorta(m.claseActividad()), err)
	}
	if err := m.cicloDe("onStop", "()V"); err != nil {
		m.avisa("onStop de %s falló: %v", claseCorta(m.claseActividad()), err)
	}
	m.arrancada = false
}

// reanuda vuelve a poner delante una actividad que estaba cubierta: `onRestart`, `onStart` y
// `onResume`, si los declara.
func (m *maquinaDalvik) reanuda() {
	if m.actividad == nil || m.arrancada {
		return
	}
	if err := m.cicloDe("onRestart", "()V"); err != nil {
		m.avisa("onRestart de %s falló: %v", claseCorta(m.claseActividad()), err)
	}
	if err := m.cicloDe("onStart", "()V"); err != nil {
		m.avisa("onStart de %s falló: %v", claseCorta(m.claseActividad()), err)
	}
	if err := m.cicloDe("onResume", "()V"); err != nil {
		m.avisa("onResume de %s falló: %v", claseCorta(m.claseActividad()), err)
	}
	m.arrancada = true
}

// cierra una actividad que se va: `onPause`/`onStop` si estaba delante y `onDestroy` siempre.
func (m *maquinaDalvik) cierra() {
	if m.actividad == nil {
		return
	}
	if m.arrancada {
		if err := m.cicloDe("onPause", "()V"); err != nil {
			m.avisa("onPause de %s falló: %v", claseCorta(m.claseActividad()), err)
		}
		if err := m.cicloDe("onStop", "()V"); err != nil {
			m.avisa("onStop de %s falló: %v", claseCorta(m.claseActividad()), err)
		}
		m.arrancada = false
	}
	if err := m.cicloDe("onDestroy", "()V"); err != nil {
		m.avisa("onDestroy de %s falló: %v", claseCorta(m.claseActividad()), err)
	}
}

// despideParaRecrear ejecuta la secuencia con la que el framework mata la actividad para volver a
// crearla: `onPause`, luego `onSaveInstanceState` y solo después `onStop` y `onDestroy`. Devuelve el
// Bundle que la app llenó; nunca nil, porque al recrear el framework entrega uno no nulo.
func (m *maquinaDalvik) despideParaRecrear() *objetoDalvik {
	if m.actividad == nil {
		return m.guardaEstado()
	}
	if m.arrancada {
		if err := m.cicloDe("onPause", "()V"); err != nil {
			m.avisa("onPause de %s falló: %v", claseCorta(m.claseActividad()), err)
		}
	}
	bundle := m.guardaEstado()
	if m.arrancada {
		if err := m.cicloDe("onStop", "()V"); err != nil {
			m.avisa("onStop de %s falló: %v", claseCorta(m.claseActividad()), err)
		}
		m.arrancada = false
	}
	if err := m.cicloDe("onDestroy", "()V"); err != nil {
		m.avisa("onDestroy de %s falló: %v", claseCorta(m.claseActividad()), err)
	}
	return bundle
}

// guardaEstado llama a `onSaveInstanceState` con un Bundle vacío, guarda lo que la app dejó en él y
// lo devuelve. El Bundle se publica después en `ejecucion.bundle`, para que la recreación se pueda
// reproducir sin volver a ejecutar la app.
func (m *maquinaDalvik) guardaEstado() *objetoDalvik {
	bundle := &objetoDalvik{clase: "Landroid/os/Bundle;", campos: map[string]any{},
		bundle: map[string]any{}}
	if m.actividad != nil {
		if met := m.buscaMetodo(m.claseActividad(), "onSaveInstanceState", "(Landroid/os/Bundle;)V"); met != nil {
			m.anotaCiclo("onSaveInstanceState")
			if _, err := m.ejecutaCuerpo(m.claseActividad(), met, []any{m.actividad, bundle},
				[]string{m.claseActividad(), "Landroid/os/Bundle;"}); err != nil {
				m.avisa("onSaveInstanceState de %s falló: %v", claseCorta(m.claseActividad()), err)
			}
		}
	}
	m.estadoGuardado = make(map[string]any, len(bundle.bundle))
	for k, v := range bundle.bundle {
		m.estadoGuardado[k] = v
	}
	return bundle
}

// oyentesDeVista resume los listeners registrados con un id de recurso, sin repetir: es la lista con
// la que la pestaña sabe qué se puede pulsar y con qué nombre pedirlo.
func (m *maquinaDalvik) oyentesDeVista() []oyenteVista {
	oídos := make(map[uint32]bool, len(m.oyentes))
	salida := []oyenteVista{}
	for _, reg := range m.oyentes {
		vista, ok := reg.vista.(*objetoDalvik)
		if !ok || vista.id == 0 || oídos[vista.id] {
			continue
		}
		oídos[vista.id] = true
		o := oyenteVista{IDRef: fmt.Sprintf("%#08x", vista.id)}
		if m.tabla != nil {
			if tipo, clave, ok := m.tabla.nombreDeId(vista.id); ok {
				o.ID = tipo + "/" + clave
			}
		}
		salida = append(salida, o)
	}
	if m.composicion != nil {
		for _, c := range m.composicion.clics {
			salida = append(salida, oyenteVista{IDRef: c.clave})
		}
	}
	return salida
}

// listaDeOyentes arma el final del mensaje de error con lo que sí se puede pulsar; sin nada, lo dice.
func listaDeOyentes(m *maquinaDalvik) string {
	o := m.oyentesDeVista()
	if len(o) == 0 {
		return " (el onCreate no registró ningún listener con id)"
	}
	nombres := make([]string, 0, len(o))
	for _, oy := range o {
		if oy.ID != "" {
			nombres = append(nombres, oy.ID)
		} else {
			nombres = append(nombres, oy.IDRef)
		}
	}
	return " (los listeners registrados son " + strings.Join(nombres, ", ") + ")"
}

// idDeEvento lleva lo que se escribe en una orden de entrada (`--pulsar`, `--escribir`, `--marcar`,
// `--desmarcar`) al id de recurso de la vista. Se aceptan las tres formas que el modelo publica:
// `id/pulsar` (nombreDeId al revés), `0x7f010000` (el `idRef` de los nodos) y el decimal del mismo
// número. `orden` es el nombre del flag, para que el error diga cuál falló.
func idDeEvento(tabla *tablaRecursos, orden, pedido string) (uint32, error) {
	s := strings.TrimSpace(pedido)
	if s == "" {
		return 0, fmt.Errorf("--%s necesita un id: id/pulsar, 0x7f010000 o su decimal", orden)
	}
	if tipo, clave, ok := strings.Cut(s, "/"); ok {
		if tabla == nil {
			return 0, fmt.Errorf("no se puede %s %q: sin resources.arsc no hay tabla que traduzca "+
				"el nombre; pasa el id numérico", orden, pedido)
		}
		id, ok := tabla.idDeNombre(tipo, clave)
		if !ok {
			return 0, fmt.Errorf("no se puede %s %q: la tabla no tiene %s/%s", orden, pedido, tipo, clave)
		}
		return id, nil
	}
	if n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s), "0x"), 16, 32); err == nil &&
		(strings.HasPrefix(strings.ToLower(s), "0x") || strings.ContainsAny(s, "abcdefABCDEF")) {
		return uint32(n), nil
	}
	if n, err := strconv.ParseUint(s, 10, 32); err == nil {
		return uint32(n), nil
	}
	return 0, fmt.Errorf("no se puede %s %q: se espera id/pulsar, 0x7f010000 o un decimal", orden, pedido)
}

// partirEscribir separa `id/texto` en el id de la vista y el texto que se le entrega. El id puede ser
// `id/nombre`, que ya lleva una barra, o un número; y el texto puede llevar barras, así que se corta
// por la barra que cierra el id y no por la última. Un `id/nombre` sin texto entrega el texto vacío,
// que es vaciar el campo.
func partirEscribir(dato string) (string, string) {
	if resto := strings.TrimPrefix(dato, "id/"); resto != dato {
		if clave, texto, ok := strings.Cut(resto, "/"); ok {
			return "id/" + clave, texto
		}
		return dato, ""
	}
	if id, texto, ok := strings.Cut(dato, "/"); ok {
		return id, texto
	}
	return dato, ""
}

// ejecutaOnClick entrega el clic al `onClick` de un oyente registrado. `etiqueta` solo nombra la
// vista en los avisos, para que el mismo cuerpo sirva al clic por id y al clic en un hijo sin id.
// Devuelve siempre verdadero porque el listener sí estaba registrado: un cuerpo que falte o falle se
// anota, pero no se confunde con «no hay a quién pulsar».
func (m *maquinaDalvik) ejecutaOnClick(reg oyenteRegistrado, etiqueta string) bool {
	obj, ok := reg.oyente.(*objetoDalvik)
	if !ok {
		m.avisa("el listener de %s no es un objeto del dex", etiqueta)
		return true
	}
	nombre := "onClick"
	if reg.metodo != "" {
		nombre = reg.metodo
	}
	met := m.buscaMetodo(obj.clase, nombre, "(Landroid/view/View;)V")
	if met == nil {
		m.avisa("%s se registró como listener y no tiene %s", claseCorta(obj.clase), nombre)
		return true
	}
	m.interaccion++
	if _, err := m.ejecutaCuerpo(obj.clase, met, []any{obj, reg.vista},
		[]string{obj.clase, "Landroid/view/View;"}); err != nil {
		m.avisa("el onClick de %s falló: %v", claseCorta(obj.clase), err)
	}
	return true
}

// pulsa entrega el clic al `onClick` de la última vista con ese id que se registró, como un
// `setOnClickListener` que sustituye al anterior. Devuelve falso cuando ninguna vista con ese id
// tiene oyente, que es lo que distingue «no hay a quién pulsar» de «se pulsó y no hizo nada».
func (m *maquinaDalvik) pulsa(id uint32) bool {
	// Cada gesto es una unidad de trabajo: una composición grande no debe consumir el presupuesto
	// del clic que llega después. `pasos` sigue siendo acumulado para el diagnóstico de la sesión;
	// solo el corte se mide desde el comienzo de este evento.
	basePasos := m.pasosBase
	m.pasosBase = m.pasos
	defer func() { m.pasosBase = basePasos }()
	// Los destinos de la barra de Compose no registran `setOnClickListener`: su acción es el
	// `Function0` que el dex pasó a `selectable`. Se invoca el cuerpo real del lambda, igual que
	// en `rememberSaveable`, sin fabricar pantalla ni texto.
	if m.composicion != nil {
		pedido := fmt.Sprintf("%#08x", id)
		for _, c := range m.composicion.clics {
			if c.clave != pedido || c.fn == nil {
				continue
			}
			claseFn := c.fn.clase
			if c.fn.claseConcreta != "" {
				claseFn = c.fn.claseConcreta
			}
			met := m.buscaMetodo(claseFn, "invoke", "()Ljava/lang/Object;")
			if met == nil || met.item == nil {
				return false
			}
			if _, err := m.ejecutaCuerpo(claseFn, met, []any{c.fn}, []string{claseFn}); err != nil {
				m.avisa("compose:Click %s: %v (aproximación)", c.clave, err)
			} else {
				cambioDestino := m.actualizaDestinoNavCompose()
				if cambioDestino {
					if err := m.renderDestinoNavCompose(m.entradaVisibleNavCompose()); err != nil {
						m.avisa("compose:navegación a destino: %v (aproximación)", err)
					}
				} else if err := m.recomponeCompose(c.asociaTexto); err != nil {
					m.avisa("compose:recomposición tras clic: %v (aproximación)", err)
				}
			}
			return true
		}
	}
	for i := len(m.oyentes) - 1; i >= 0; i-- {
		reg := m.oyentes[i]
		vista, ok := reg.vista.(*objetoDalvik)
		if !ok || vista.id != id {
			continue
		}
		return m.ejecutaOnClick(reg, fmt.Sprintf("%#08x", id))
	}
	return false
}

// entradaVisibleNavCompose obtiene la última entrada visible que publicó en su StateFlow un
// NavController capturado por un callback Compose. La entrada y sus argumentos vienen del DEX y
// del back stack real de Navigation; el preview no inventa rutas ni destinos.
func (m *maquinaDalvik) entradaVisibleNavCompose() *objetoDalvik {
	comp := m.composicion
	if comp == nil {
		return nil
	}
	leeListaFlujo := func(valor any) []any {
		flujo, ok := valor.(*objetoDalvik)
		if !ok || flujo == nil {
			return nil
		}
		for clave, delegado := range flujo.campos {
			if strings.HasSuffix(clave, "ReadonlyStateFlow;.$$delegate_0") {
				if obj, ok := delegado.(*objetoDalvik); ok && obj != nil {
					flujo = obj
				}
				break
			}
		}
		for clave, estado := range flujo.campos {
			if strings.HasSuffix(clave, "StateFlowImpl;._state") {
				if elementos, ok := elementosDeListaModelada(estado); ok {
					return elementos
				}
				return nil
			}
		}
		return nil
	}
	for _, clic := range comp.clics {
		if clic.fn == nil {
			continue
		}
		for _, capturado := range clic.fn.campos {
			controlador, ok := capturado.(*objetoDalvik)
			if !ok || controlador == nil ||
				!(strings.HasSuffix(controlador.clase, "NavController;") ||
					strings.HasSuffix(controlador.clase, "NavHostController;") ||
					strings.HasSuffix(controlador.claseConcreta, "NavController;") ||
					strings.HasSuffix(controlador.claseConcreta, "NavHostController;")) {
				continue
			}
			entradas := leeListaFlujo(controlador.campos["Landroidx/navigation/NavController;.visibleEntries"])
			if len(entradas) == 0 {
				entradas = leeListaFlujo(controlador.campos["Landroidx/navigation/NavController;._currentBackStack"])
			}
			for i := len(entradas) - 1; i >= 0; i-- {
				entrada, ok := entradas[i].(*objetoDalvik)
				if ok && entrada != nil && entrada.campos["Landroidx/navigation/NavBackStackEntry;.destination"] != nil {
					return entrada
				}
			}
		}
	}
	return nil
}

// actualizaDestinoNavCompose sincroniza el target de AnimatedContent con la entrada visible. El
// preview no tiene el colector ni el scheduler del Recomposer, así que descarta la animación y
// presenta el contenido del destino visible en una pasada síncrona.
func (m *maquinaDalvik) actualizaDestinoNavCompose() bool {
	comp := m.composicion
	destino := m.entradaVisibleNavCompose()
	if comp == nil || destino == nil || len(comp.transiciones) == 0 {
		return false
	}
	cambio := false
	for _, transicion := range comp.transiciones {
		if transicion == nil {
			continue
		}
		for clave, valor := range transicion.campos {
			if !strings.HasSuffix(clave, "Transition;.targetState$delegate") {
				continue
			}
			estado, ok := valor.(*objetoDalvik)
			if !ok || estado == nil {
				continue
			}
			anterior, ok := estado.campos["estado.valor"].(*objetoDalvik)
			if !ok || anterior == nil ||
				anterior.campos["Landroidx/navigation/NavBackStackEntry;.destination"] == nil || anterior == destino {
				continue
			}
			estado.campos["estado.valor"] = destino
			cambio = true
		}
	}
	return cambio
}

// renderDestinoNavCompose ejecuta la lambda que el destino registró en ComposeNavigator. Es la
// composición síncrona de la pantalla visible: no corre transiciones ni measure/layout, pero deja
// que el contenido y los callbacks de la app salgan del DEX como en la primera pantalla.
func (m *maquinaDalvik) renderDestinoNavCompose(entrada *objetoDalvik) error {
	comp := m.composicion
	if comp == nil || entrada == nil || comp.composer == nil {
		return nil
	}
	destino, _ := entrada.campos["Landroidx/navigation/NavBackStackEntry;.destination"].(*objetoDalvik)
	if destino == nil {
		return nil
	}
	var contenido *objetoDalvik
	for campo, valor := range destino.campos {
		if strings.HasSuffix(campo, "ComposeNavigator$Destination;.content") {
			contenido, _ = valor.(*objetoDalvik)
			break
		}
	}
	if contenido == nil {
		return fmt.Errorf("el destino visible no publicó su lambda Compose")
	}
	emitidosAntes := append([]string(nil), comp.emitidos...)
	clicsAntes := append([]clicCompose(nil), comp.clics...)
	ranurasAntes := append([]ranuraCompose(nil), comp.ranuras...)
	gruposAntes := append([]string(nil), comp.grupos...)
	lazyAntes := comp.lazyBuilders
	slotAntes, slotsAntes := comp.slotActual, comp.slotsSinGrupo
	restaura := func() {
		comp.emitidos, comp.clics, comp.ranuras = emitidosAntes, clicsAntes, ranurasAntes
		comp.grupos, comp.lazyBuilders = gruposAntes, lazyAntes
		comp.slotActual, comp.slotsSinGrupo = slotAntes, slotsAntes
	}
	comp.emitidos, comp.clics, comp.ranuras = nil, nil, nil
	comp.grupos, comp.lazyBuilders = nil, nil
	comp.slotActual, comp.slotsSinGrupo = "", 0
	var raiz *objetoDalvik
	for candidato := range comp.raices {
		if candidato != nil {
			raiz = candidato
			break
		}
	}
	if raiz != nil {
		comp.pila = append(comp.pila, raiz)
		defer func() { comp.pila = comp.pila[:len(comp.pila)-1] }()
	}
	var alcance any
	for _, recordado := range comp.recordados {
		obj, ok := recordado.(*objetoDalvik)
		if ok && obj != nil && strings.Contains(obj.clase, "AnimatedContentScope") {
			alcance = obj
			break
		}
	}
	if alcance == nil {
		alcance = &objetoDalvik{clase: "Landroidx/compose/animation/AnimatedContentScope;", campos: map[string]any{}}
	}
	if err := m.ejecutaLambdaCompose(contenido, []any{alcance, entrada, comp.composer, int32(0)}); err != nil {
		restaura()
		return fmt.Errorf("el contenido de %s falló: %w", claseCorta(destino.claseConcreta), err)
	}
	return nil
}

// recomponeCompose vuelve a ejecutar la raíz del dex después de una acción Compose. Conserva los
// estados recordados que el clic modificó y renueva textos, lambdas y callbacks de salida. No ejecuta
// un Recomposer ni un scheduler real: es una pasada síncrona del modelo de vista previa.
func (m *maquinaDalvik) recomponeCompose(soloContenido bool) error {
	comp := m.composicion
	if comp == nil || !comp.activa || comp.composer == nil || len(comp.raices) == 0 {
		return nil
	}
	emitidosAntes := append([]string(nil), comp.emitidos...)
	clicsAntes := append([]clicCompose(nil), comp.clics...)
	ranurasAntes := append([]ranuraCompose(nil), comp.ranuras...)
	transicionesAntes := append([]*objetoDalvik(nil), comp.transiciones...)
	gruposAntes := append([]string(nil), comp.grupos...)
	proveidosAntes := make([][]*objetoDalvik, len(comp.proveidos))
	for i := range comp.proveidos {
		proveidosAntes[i] = append([]*objetoDalvik(nil), comp.proveidos[i]...)
	}
	recordadosAntes := make(map[string]any, len(comp.recordados))
	for clave, valor := range comp.recordados {
		recordadosAntes[clave] = valor
	}
	booleanoAntes := comp.booleanoLocal
	slotAntes := comp.slotActual
	slotsSinGrupoAntes := comp.slotsSinGrupo
	lazyBuildersAntes := comp.lazyBuilders
	restaura := func() {
		comp.emitidos = emitidosAntes
		comp.clics = clicsAntes
		comp.ranuras = ranurasAntes
		comp.transiciones = transicionesAntes
		comp.grupos = gruposAntes
		comp.proveidos = proveidosAntes
		comp.recordados = recordadosAntes
		comp.booleanoLocal = booleanoAntes
		comp.slotActual = slotAntes
		comp.slotsSinGrupo = slotsSinGrupoAntes
		comp.lazyBuilders = lazyBuildersAntes
		for _, transicion := range transicionesAntes {
			if transicion != nil {
				transicion.campos["compose.animatedContentInicialEjecutado"] = true
			}
		}
	}
	if soloContenido && len(comp.ranuras) > 0 {
		comp.emitidos = nil
		comp.clics = nil
		comp.lazyBuilders = nil
		comp.grupos = nil
		var raiz *objetoDalvik
		for candidato := range comp.raices {
			if candidato != nil {
				raiz = candidato
				break
			}
		}
		if raiz != nil {
			comp.pila = append(comp.pila, raiz)
			defer func() { comp.pila = comp.pila[:len(comp.pila)-1] }()
		}
		for _, ranura := range comp.ranuras {
			if err := m.ejecutaLambdaCompose(ranura.fn, ranura.args); err != nil {
				restaura()
				return fmt.Errorf("actualización del contenido Scaffold: %w", err)
			}
		}
		return nil
	}
	raices := make([]*objetoDalvik, 0, len(comp.raices))
	for raiz := range comp.raices {
		if raiz != nil {
			raices = append(raices, raiz)
		}
	}
	sort.Slice(raices, func(i, j int) bool {
		return fmt.Sprintf("%p", raices[i]) < fmt.Sprintf("%p", raices[j])
	})
	comp.emitidos = nil
	comp.clics = nil
	comp.lazyBuilders = nil
	comp.grupos = nil
	comp.ranuras = nil
	for _, transicion := range comp.transiciones {
		if transicion != nil {
			delete(transicion.campos, "compose.animatedContentInicialEjecutado")
		}
	}
	for _, raiz := range raices {
		clase := raiz.clase
		met := m.buscaMetodo(clase, "invoke", "(Landroidx/compose/runtime/Composer;I)Ljava/lang/Object;")
		if met == nil && raiz.claseConcreta != "" {
			clase = raiz.claseConcreta
			met = m.buscaMetodo(clase, "invoke", "(Landroidx/compose/runtime/Composer;I)Ljava/lang/Object;")
		}
		if met == nil || met.item == nil {
			restaura()
			return fmt.Errorf("la raíz %s no declara invoke(Composer, int)", claseCorta(clase))
		}
		comp.pila = append(comp.pila, raiz)
		_, err := m.ejecutaCuerpo(clase, met,
			[]any{raiz, comp.composer, int32(0)}, []string{clase, "Landroidx/compose/runtime/Composer;", "I"})
		comp.pila = comp.pila[:len(comp.pila)-1]
		if err != nil {
			restaura()
			return fmt.Errorf("recomposición de %s: %w", claseCorta(clase), err)
		}
	}
	return nil
}

// cortaFila separa la forma `id/lista:1` (o `0x7f010000:1`) en el id de la lista y la posición.
// El id puede llevar `/` —`id/lista`—, así que se corta por el último `:`.
func cortaFila(pedido string) (string, int, bool) {
	i := strings.LastIndex(pedido, ":")
	if i <= 0 || i == len(pedido)-1 {
		return "", 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(pedido[i+1:]))
	if err != nil || n < 0 {
		return "", 0, false
	}
	return strings.TrimSpace(pedido[:i]), n, true
}

// pulsaFilaPedida despacha un clic en una fila `id/lista:N`. Lo comparten la pasada única y la
// sesión viva para que la forma `id/X:N` no se pierda en ninguna de las dos. Devuelve falso sin
// error cuando el pedido no es una fila, para que el llamador lo entregue como un evento normal.
func (m *maquinaDalvik) pulsaFilaPedida(tabla *tablaRecursos, res *resultadoEjecucion, pedido string) (bool, error) {
	vista, fila, esFila := cortaFila(pedido)
	if !esFila {
		return false, nil
	}
	id, err := idDeEvento(tabla, ordenPulsarTipo, vista)
	if err != nil {
		return false, err
	}
	// Un ListView con adaptador se atiende como antes. Si el id no tiene
	// OnItemClickListener, el gestor de archivos puede haber construido las filas a mano
	// con addView y registrado el OnClickListener en cada botón sin id: en ese caso la
	// posición se resuelve contra el orden de los hijos del contenedor.
	if !m.pulsaFila(id, fila) && !m.pulsaHijoContenedor(id, fila) {
		return false, fmt.Errorf("no se puede pulsar la fila %d de %q: ninguna lista con ese "+
			"id registró un OnItemClickListener ni tiene un hijo con OnClickListener en "+
			"esa posición%s", fila, vista, listaDeOyentesDeItem(m))
	}
	res.Pulsaciones = append(res.Pulsaciones, pedido)
	return true, nil
}

// listaDeOyentesDeItem arma el final del error con las listas que sí tienen OnItemClickListener.
func listaDeOyentesDeItem(m *maquinaDalvik) string {
	nombres := []string{}
	for _, reg := range m.oyentesItem {
		vista, ok := reg.vista.(*objetoDalvik)
		if !ok || vista.id == 0 {
			continue
		}
		nombre := fmt.Sprintf("%#08x", vista.id)
		if m.tabla != nil {
			if tipo, clave, ok := m.tabla.nombreDeId(vista.id); ok {
				nombre = tipo + "/" + clave
			}
		}
		nombres = append(nombres, nombre+":fila")
	}
	if len(nombres) == 0 {
		return " (ninguna lista registró un OnItemClickListener)"
	}
	return " (las listas pulsables son " + strings.Join(nombres, ", ") + ")"
}

// pulsaFila entrega el `onItemClick` de la fila pedida, como el toque en un `ListView`: el receptor
// es el listener, el primer argumento la lista y los demás el hijo que el adaptador devolvió para
// esa posición, el índice y su id. Devuelve falso cuando no hay lista con ese id y listener, que es
// lo que distingue «no hay esa fila» de «se pulsó y no hizo nada».
func (m *maquinaDalvik) pulsaFila(id uint32, posicion int) bool {
	for i := len(m.oyentesItem) - 1; i >= 0; i-- {
		reg := m.oyentesItem[i]
		lista, ok := reg.vista.(*objetoDalvik)
		if !ok || lista.id != id {
			continue
		}
		obj, ok := reg.oyente.(*objetoDalvik)
		if !ok {
			m.avisa("el OnItemClickListener de %#08x no es un objeto del dex", id)
			return true
		}
		if lista.adaptador == nil {
			m.avisa("la lista %#08x tiene OnItemClickListener pero ningún adaptador con filas", id)
			return true
		}
		hijo, err := m.elementoDelAdaptador(lista.adaptador, posicion, lista)
		if err != nil {
			m.avisa("la fila %d de %#08x no se pudo pintar: %v", posicion, id, err)
			return true
		}
		const protoItem = "(Landroid/widget/AdapterView;Landroid/view/View;IJ)V"
		met := m.buscaMetodo(obj.clase, "onItemClick", protoItem)
		if met == nil {
			m.avisa("%s se registró como OnItemClickListener y no tiene onItemClick%s",
				claseCorta(obj.clase), protoItem)
			return true
		}
		m.interaccion++
		args := []any{obj, lista, hijo, int32(posicion), int64(posicion)}
		tipos := []string{obj.clase, "Landroid/widget/AdapterView;", "Landroid/view/View;", "I", "J"}
		if _, err := m.ejecutaCuerpo(obj.clase, met, args, tipos); err != nil {
			m.avisa("el onItemClick de %s falló: %v", claseCorta(obj.clase), err)
		}
		return true
	}
	return false
}

// pulsaHijoContenedor entrega el clic al `OnClickListener` del hijo que la app añadió por código a
// un contenedor sin `OnItemClickListener`. El gestor de archivos crea un botón por fichero, le pone el
// listener y lo añade a `id/drive_list` sin id: la posición de `id/contenedor:N` se resuelve contra
// el orden de `addView`, que es el mismo en que el modelo publica las filas. Devuelve falso si no hay
// ese hijo o si el hijo no registró listener, para no inventar una pulsación donde no hay destinatario.
// El índice se cuenta sobre los hijos VISIBLES, con el mismo `visibilidadMedidaDeVista` que usa
// `expandeListas` para publicar el modelo: contar los retirados desplazaba dos filas el clic y abría
// `Music` o `Android` en vez de `test_files`.
func (m *maquinaDalvik) pulsaHijoContenedor(id uint32, posicion int) bool {
	if posicion < 0 {
		return false
	}
	visibles := make([]*objetoDalvik, 0, len(m.contenedores[id]))
	for _, hijo := range m.contenedores[id] {
		if visibilidadMedidaDeVista(hijo, m) {
			visibles = append(visibles, hijo)
		}
	}
	if posicion >= len(visibles) {
		return false
	}
	hijo := visibles[posicion]
	for i := len(m.oyentes) - 1; i >= 0; i-- {
		reg := m.oyentes[i]
		if reg.vista != hijo {
			continue
		}
		return m.ejecutaOnClick(reg, fmt.Sprintf("la fila %d de %#08x", posicion, id))
	}
	return false
}

// esOrdenDeDialogo dice si un `--pulsar` pide un botón de diálogo (`dialogo/positivo`,
// `dialogo/negativo` o `dialogo/neutro`) en vez de una vista con id.
func esOrdenDeDialogo(pedido string) bool {
	return strings.HasPrefix(strings.TrimSpace(pedido), "dialogo/")
}

// campos de un diálogo dentro de su `objetoDalvik`: el título, el mensaje y, por cada botón, su
// texto y su oyente. Se guardan en el objeto para que `create()` pueda copiarlos tal cual.
const (
	campoDialogoTitulo  = "dialogo.titulo"
	campoDialogoMensaje = "dialogo.mensaje"
	// los nombres con dueño de los campos que `claveCampo` usa para ViewGroup$LayoutParams: el
	// objeto sintético que devuelve `getLayoutParams` los lleva para que la app pueda leerlos
	// y escribirlos como si vinieran del inflado.
	campoLayoutParamsAncho = "android/view/ViewGroup$LayoutParams.width"
	campoLayoutParamsAlto  = "android/view/ViewGroup$LayoutParams.height"
)

func campoBotonDialogo(tipo, parte string) string {
	return "dialogo.boton." + tipo + "." + parte
}

// tipoDeBotonDialogo es el papel del botón, que es lo que decide qué listener se ejecuta y con qué
// `which`. Es también el nombre que se escribe en `--pulsar dialogo/<tipo>`.
var tipoDeBotonDialogo = map[string]string{
	"setPositiveButton": "positivo",
	"setNegativeButton": "negativo",
	"setNeutralButton":  "neutro",
}

// whichDeBotonDialogo son las constantes de `DialogInterface` con las que el framework llama al
// `onClick(DialogInterface, int)`: BUTTON_POSITIVE = -1, BUTTON_NEGATIVE = -2 y BUTTON_NEUTRAL = -3.
var whichDeBotonDialogo = map[string]int32{"positivo": -1, "negativo": -2, "neutro": -3}

// textoDeArgumento resuelve el texto de un argumento que puede ser una cadena o el id de un recurso
// de cadena (`R.string.x`), que es lo que el framework acepta en `setTitle`, `setMessage`,
// `setPositiveButton` y `Toast.makeText`.
func (m *maquinaDalvik) textoDeArgumento(v any) string {
	if s, ok := m.textoDeId(v); ok {
		return s
	}
	return textoDe(v)
}

// creaDialogo copia los campos de un `AlertDialog.Builder` a una instancia de `AlertDialog`, que es
// lo que hace `create()` en el framework: los cambios posteriores del builder no se reflejan en el
// diálogo ya creado.
func creaDialogo(b *objetoDalvik) *objetoDalvik {
	d := &objetoDalvik{clase: "Landroid/app/AlertDialog;", campos: make(map[string]any, len(b.campos))}
	for k, v := range b.campos {
		d.campos[k] = v
	}
	return d
}

// dialogoAbierto dice si ese diálogo ya está en la pila, para no apilarlo dos veces cuando la app
// llama a `show()` sobre un diálogo que ya se mostraba.
func (m *maquinaDalvik) dialogoAbierto(d *objetoDalvik) bool {
	for _, x := range m.dialogos {
		if x == d {
			return true
		}
	}
	return false
}

// ejecutaDelAdaptador llama a un método del adaptador del proyecto. El despacho es el de siempre:
// si la subclase lo reescribe se ejecuta su cuerpo, y si no, el stub del framework responde.
func (m *maquinaDalvik) ejecutaDelAdaptador(adaptador *objetoDalvik, nombre, proto string,
	args []any, tipos []string) (any, error) {
	met := m.buscaMetodo(adaptador.clase, nombre, proto)
	if met == nil {
		return nil, fmt.Errorf("%s no tiene %s%s", claseCorta(adaptador.clase), nombre, proto)
	}
	return m.ejecutaCuerpo(adaptador.clase, met, append([]any{adaptador}, args...),
		append([]string{adaptador.clase}, tipos...))
}

// cuentaDelAdaptador pregunta cuántas filas hay. Un getCount negativo es un adaptador roto y se
// avisa en vez de recortarlo a cero como si fuera una lista vacía.
func (m *maquinaDalvik) cuentaDelAdaptador(adaptador any) (int, error) {
	obj, ok := adaptador.(*objetoDalvik)
	if !ok || obj == nil {
		return 0, fmt.Errorf("el adaptador no es un objeto del dex")
	}
	// sin getCount propio, el ArrayAdapter del framework cuenta los elementos que recibió,
	// también cuando son cero: el respaldo es del adaptador, no de un método del dex (§335).
	if m.buscaMetodo(obj.clase, "getCount", "()I") == nil &&
		m.esDe(obj, "Landroid/widget/ArrayAdapter;") {
		return len(obj.elementos), nil
	}
	v, err := m.ejecutaDelAdaptador(obj, "getCount", "()I", nil, nil)
	if err != nil {
		return 0, err
	}
	n, err := aInt32(v)
	if err != nil {
		return 0, fmt.Errorf("getCount: %w", err)
	}
	if n < 0 {
		return 0, fmt.Errorf("getCount devolvió %d", n)
	}
	return int(n), nil
}

// elementoDelAdaptador ejecuta el getView del proyecto para esa posición y devuelve la vista que
// armó. La vista usada (`convertida`) va nula porque esta fase no recicla filas: pedirla una vez
// por posición es lo que se promete, no el reciclado de un ListView real.
func (m *maquinaDalvik) elementoDelAdaptador(adaptador any, posicion int, lista *objetoDalvik) (any, error) {
	obj, ok := adaptador.(*objetoDalvik)
	if !ok || obj == nil {
		return nil, fmt.Errorf("el adaptador no es un objeto del dex")
	}
	const protoVista = "(ILandroid/view/View;Landroid/view/ViewGroup;)Landroid/view/View;"
	if met := m.buscaMetodo(obj.clase, "getView", protoVista); met != nil {
		var padre any
		if lista != nil {
			padre = lista
		}
		return m.ejecutaCuerpo(obj.clase, met,
			[]any{obj, int32(posicion), nil, padre},
			[]string{obj.clase, "I", "Landroid/view/View;", "Landroid/view/ViewGroup;"})
	}
	// sin getView propio, el ArrayAdapter del framework pinta el elemento con una fila de texto
	if obj.elementos != nil {
		if posicion < 0 || posicion >= len(obj.elementos) {
			return nil, fmt.Errorf("la fila %d está fuera de las %d del adaptador", posicion,
				len(obj.elementos))
		}
		return &objetoDalvik{clase: "Landroid/widget/TextView;", campos: map[string]any{},
			texto: textoDe(obj.elementos[posicion])}, nil
	}
	return nil, fmt.Errorf("%s no tiene getView para la fila %d", claseCorta(obj.clase), posicion)
}

// drawableDeVista busca por identidad de objeto el drawable que la app puso con `setImageResource`
// en esta vista o en las que lleva colgadas. El proveedor de una fila puede poner la imagen en una
// ImageView interior, creada en código y sin id, no en la vista que devolvió getView ni en un hijo
// con id del layout: por eso se recorren también los `hijosCodigo`. Los ids se visitan en orden para
// que dos filas con el mismo layout dejen siempre el mismo drawable.
func drawableDeVista(m *maquinaDalvik, v *objetoDalvik) uint32 {
	if m == nil || v == nil {
		return 0
	}
	encontrado := m.recursos[v]
	if len(v.vistas) > 0 {
		ids := make([]uint32, 0, len(v.vistas))
		for id := range v.vistas {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			if sub := v.vistas[id]; sub != nil {
				if subID := drawableDeVista(m, sub); subID != 0 {
					encontrado = subID
				}
			}
		}
	}
	for _, h := range v.hijosCodigo {
		if subID := drawableDeVista(m, h); subID != 0 {
			encontrado = subID
		}
	}
	return encontrado
}

// filaPintadaDe traduce la vista que devolvió getView a lo que el modelo necesita: el layout del
// que salió (si la infló), los textos que escribió en sus vistas con id, o el tipo y el texto de
// una vista creada en código. La medida la hace el modelo con ese layout, no con una tabla fija.
// La máquina aporta el drawable que la app puso en la vista o en alguna de sus hijas: se busca por
// identidad de objeto, no por id de recurso, para que dos filas del mismo layout no compartan imagen.
func filaPintadaDe(v any, m *maquinaDalvik) filaPintada {
	obj, ok := v.(*objetoDalvik)
	if !ok || obj == nil {
		return filaPintada{Tipo: "View"}
	}
	f := filaPintada{LayoutID: obj.layoutID, RecursoID: drawableDeVista(m, obj)}
	// Include the real root (a row may itself be a TextView) and its descendants.
	f.Textos = map[uint32]string{}
	seen := map[*objetoDalvik]bool{}
	var walk func(*objetoDalvik)
	walk = func(v *objetoDalvik) {
		if v == nil || seen[v] {
			return
		}
		seen[v] = true
		if v.id != 0 && v.id != 0xffffffff && (v.textoEscrito || v.texto != "") {
			f.Textos[v.id] = v.texto
		}
		for _, h := range v.hijosCodigo {
			walk(h)
		}
		ids := make([]uint32, 0, len(v.vistas))
		for id := range v.vistas {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			walk(v.vistas[id])
		}
	}
	walk(obj)
	if f.LayoutID == 0 {
		f.Tipo = tipoDeVista(obj.clase)
		f.Texto = obj.texto
	}
	return f
}

// tipoDeVista deja el nombre corto de un descriptor para el nodo (`TextView`, no
// `android.widget.TextView`), que es la forma en que el modelo nombra los tipos del layout.
func tipoDeVista(descriptor string) string {
	s := claseCorta(descriptor)
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}

// listasPintadas ejecuta el adaptador de cada lista armada y devuelve sus filas. Corre después de
// los clics, que es cuando la app ya hizo su `notifyDataSetChanged` y el estado es el que se pinta.
func (m *maquinaDalvik) listasPintadas() []listaPintada {
	if len(m.listas) == 0 {
		return nil
	}
	salida := make([]listaPintada, 0, len(m.listas))
	vistos := map[uint32]bool{}
	for _, lista := range m.listas {
		if lista == nil || lista.id == 0 || vistos[lista.id] {
			continue
		}
		vistos[lista.id] = true
		if lista.adaptador == nil {
			m.avisa("la lista %#08x no tiene adaptador: se pinta sin filas", lista.id)
			continue
		}
		n, err := m.cuentaDelAdaptador(lista.adaptador)
		if err != nil {
			m.avisa("el getCount de la lista %#08x falló: %v", lista.id, err)
			continue
		}
		if n > filasMaximas {
			m.avisa("la lista %#08x tiene %d filas: se pintan las %d primeras", lista.id, n, filasMaximas)
			n = filasMaximas
		}
		l := listaPintada{ID: lista.id}
		for i := 0; i < n; i++ {
			v, err := m.elementoDelAdaptador(lista.adaptador, i, lista)
			if err != nil {
				m.avisa("el getView(%d) de la lista %#08x falló: %v", i, lista.id, err)
				break
			}
			l.Filas = append(l.Filas, filaPintadaDe(v, m))
		}
		salida = append(salida, l)
	}
	sort.Slice(salida, func(i, j int) bool { return salida[i].ID < salida[j].ID })
	return salida
}

// apilaDialogo pone un diálogo delante de la pantalla. Si ya estaba abierto, no lo duplica.
func (m *maquinaDalvik) apilaDialogo(d *objetoDalvik) {
	if m.dialogoAbierto(d) {
		return
	}
	m.dialogos = append(m.dialogos, d)
}

// cierraDialogo quita el diálogo de la pila; si no estaba, no hace nada. Es lo que hacen `dismiss()`,
// `cancel()` y pulsar cualquiera de sus botones.
func (m *maquinaDalvik) cierraDialogo(d *objetoDalvik) {
	for i, x := range m.dialogos {
		if x == d {
			m.dialogos = append(m.dialogos[:i], m.dialogos[i+1:]...)
			return
		}
	}
}

// dialogoDeObjeto arma la capa publicable de un diálogo: título, mensaje y los botones que tiene, en
// el orden del framework. Un botón sin texto no se publica; uno sin oyente sí, porque se ve y se
// puede pulsar aunque solo cierre.
// Un Dialog con layout XML tiene su propio mapa de vistas, no el de Activity.
// Se publican solo los controles de entrada y botones que realmente declaró el layout.
func (m *maquinaDalvik) inflaDialogo(d *objetoDalvik, id uint32) {
	if m.apk == nil || m.tabla == nil {
		return
	}
	tabla := m.tabla
	if m.tablaInflado != nil {
		tabla = m.tablaInflado
	}
	ruta, err := rutaDeLayoutPorId(tabla, id)
	if err != nil {
		return
	}
	datos, err := entradaDeZip(m.apk, ruta)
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
	d.vistas = map[uint32]*objetoDalvik{}
	orden := []uint32{}
	var recorre func(*elementoLeido)
	recorre = func(e *elementoLeido) {
		if a, ok := e.atributo(uriDeRecursos, "id"); ok && a.datos != 0 {
			tipo := e.nombre
			clase := "Landroid/widget/" + tipo + ";"
			if strings.Contains(tipo, ".") {
				clase = "L" + strings.ReplaceAll(tipo, ".", "/") + ";"
			}
			v := &objetoDalvik{clase: clase, id: a.datos, campos: map[string]any{}, texto: ctx.textoDeAtributo(e, uriDeRecursos, "text"), pista: ctx.textoDeAtributo(e, uriDeRecursos, "hint")}
			d.vistas[a.datos] = v
			orden = append(orden, a.datos)
		}
		for _, h := range e.hijos {
			recorre(h)
		}
	}
	recorre(raiz)
	d.campos["dialogo.ids"] = orden
}
func (m *maquinaDalvik) controlDialogo(clave string) *objetoDalvik {
	if len(m.dialogos) == 0 {
		return nil
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(clave, "vista-"), 16, 32)
	if err != nil {
		return nil
	}
	return m.dialogos[len(m.dialogos)-1].vistas[uint32(n)]
}
func dialogoDeObjeto(d *objetoDalvik) dialogoVista {
	v := dialogoVista{}
	if s, ok := d.campos[campoDialogoTitulo].(string); ok {
		v.Titulo = s
	}
	if s, ok := d.campos[campoDialogoMensaje].(string); ok {
		v.Mensaje = s
	}
	for _, tipo := range []string{"positivo", "negativo", "neutro"} {
		texto, ok := d.campos[campoBotonDialogo(tipo, "texto")].(string)
		if !ok {
			continue
		}
		v.Botones = append(v.Botones, botonDialogo{Tipo: tipo, Texto: texto})
	}
	if ids, ok := d.campos["dialogo.ids"].([]uint32); ok {
		for _, id := range ids {
			if c := d.vistas[id]; c != nil {
				clave := fmt.Sprintf("vista-%08x", id)
				if admiteTecleo(tipoDeVista(c.clase)) {
					v.Campos = append(v.Campos, campoDialogoVista{ID: "dialogo-campo-" + clave, Texto: c.texto, Pista: c.pista})
				} else if c.oyente != nil && c.texto != "" {
					v.Botones = append(v.Botones, botonDialogo{Tipo: clave, Texto: c.texto})
				}
			}
		}
	}
	return v
}

// dialogosDeVista publica la pila de diálogos de la pantalla actual, en orden.
func (m *maquinaDalvik) dialogosDeVista() []dialogoVista {
	if len(m.dialogos) == 0 {
		return nil
	}
	salida := make([]dialogoVista, 0, len(m.dialogos))
	for _, d := range m.dialogos {
		salida = append(salida, dialogoDeObjeto(d))
	}
	return salida
}

// pulsaBotonDeDialogo entrega el clic al botón del diálogo que está delante. Como el framework,
// cerrar el diálogo es parte del clic: se quita de la pila antes de correr el oyente, para que un
// `dismiss()` dentro del listener no lo intente dos veces. El oyente recibe el diálogo y el `which`
// de su papel.
func (m *maquinaDalvik) pulsaBotonDeDialogo(pedido string) error {
	tipo := strings.TrimPrefix(strings.TrimSpace(pedido), "dialogo/")
	if strings.HasPrefix(tipo, "vista-") {
		v := m.controlDialogo(tipo)
		if v == nil || v.oyente == nil {
			return fmt.Errorf("control de diálogo no pulsable: %q", pedido)
		}
		base := m.pasosBase
		m.pasosBase = m.pasos
		defer func() { m.pasosBase = base }()
		m.ejecutaOnClick(oyenteRegistrado{oyente: v.oyente, vista: v}, pedido)
		return nil
	}
	if _, ok := whichDeBotonDialogo[tipo]; !ok {
		return fmt.Errorf("no se puede pulsar %q: un diálogo solo tiene dialogo/positivo, "+
			"dialogo/negativo o dialogo/neutro", pedido)
	}
	if len(m.dialogos) == 0 {
		return fmt.Errorf("no se puede pulsar %q: no hay ningún diálogo abierto", pedido)
	}
	d := m.dialogos[len(m.dialogos)-1]
	if _, ok := d.campos[campoBotonDialogo(tipo, "texto")]; !ok {
		return fmt.Errorf("no se puede pulsar %q: el diálogo no tiene botón %s", pedido, tipo)
	}
	m.cierraDialogo(d)
	m.interaccion++
	oyente, _ := d.campos[campoBotonDialogo(tipo, "oyente")].(*objetoDalvik)
	if oyente == nil {
		// el botón se ve y cierra el diálogo, pero nadie pidió que hiciera nada más
		return nil
	}
	met := m.buscaMetodo(oyente.clase, "onClick", "(Landroid/content/DialogInterface;I)V")
	if met == nil {
		return fmt.Errorf("%s se registró como onClick del diálogo y no tiene "+
			"onClick(DialogInterface, int)", claseCorta(oyente.clase))
	}
	if _, err := m.ejecutaCuerpo(oyente.clase, met, []any{oyente, d, whichDeBotonDialogo[tipo]},
		[]string{oyente.clase, "Landroid/content/DialogInterface;", "I"}); err != nil {
		m.avisa("el onClick de %s falló: %v", claseCorta(oyente.clase), err)
	}
	return nil
}

// Las dos firmas que el framework llama para el menú de opciones: una para construirlo y otra para
// entregar el ítem pulsado. `onCreateOptionsMenu` y `onOptionsItemSelected` viven en la actividad;
// `onMenuItemClick` es el oyente que un ítem puede llevar puesto.
const (
	protoOpcionesMenu = "(Landroid/view/Menu;)Z"
	protoItemDeMenu   = "(Landroid/view/MenuItem;)Z"
)

// itemDeMenu arma el objeto de un `Menu.add`, con el estado por instancia: su título, su id si lo
// trae y los valores por defecto del framework (visible y habilitado). Las dos formas que usa una app
// son `add(CharSequence)` y `add(int grupo, int id, int orden, CharSequence | int)`.
func (m *maquinaDalvik) itemDeMenu(vals []any) (*objetoDalvik, error) {
	it := &objetoDalvik{clase: "Landroid/view/MenuItem;", campos: map[string]any{},
		itemVisible: true, itemHabilitado: true}
	switch len(vals) {
	case 1:
		it.itemTitulo = m.textoDeArgumento(vals[0])
	case 4:
		grupo, err := aInt32(vals[0])
		if err != nil {
			return nil, err
		}
		id, err := aInt32(vals[1])
		if err != nil {
			return nil, err
		}
		orden, err := aInt32(vals[2])
		if err != nil {
			return nil, err
		}
		it.itemGrupo = grupo
		it.itemID = id
		it.itemOrden = orden
		it.itemTitulo = m.textoDeArgumento(vals[3])
	default:
		return nil, fmt.Errorf("Menu.add con %d argumentos: el framework solo tiene "+
			"add(CharSequence) y add(int, int, int, CharSequence|int)", len(vals))
	}
	return it, nil
}

// abreMenuDeOpciones construye el menú de opciones como el framework al desplegar el
// desbordamiento: llama a `onCreateOptionsMenu` con un menú nuevo y, si existe, a
// `onPrepareOptionsMenu`. El menú queda en la máquina y `--menu-item` entrega sus ítems.
func (m *maquinaDalvik) abreMenuDeOpciones() error {
	if m.actividad == nil || m.claseActividad() == "" {
		return fmt.Errorf("--menu sin actividad sobre la que abrir el menú")
	}
	clase := m.claseActividad()
	crea := m.buscaMetodo(clase, "onCreateOptionsMenu", protoOpcionesMenu)
	if crea == nil {
		return fmt.Errorf("%s no tiene onCreateOptionsMenu(Menu): no hay menú de opciones que abrir",
			claseCorta(clase))
	}
	menu := &objetoDalvik{clase: "Landroid/view/Menu;", campos: map[string]any{}}
	m.menu = menu
	m.menuAbierto = false
	m.menuSeleccionado = ""
	res, err := m.ejecutaCuerpo(clase, crea, []any{m.actividad, menu},
		[]string{clase, "Landroid/view/Menu;"})
	if err != nil {
		return fmt.Errorf("onCreateOptionsMenu de %s falló: %w", claseCorta(clase), err)
	}
	m.menuAbierto = boolDe(res)
	// el framework llama a `onPrepareOptionsMenu` cada vez que el menú se va a mostrar, después de
	// crearlo; si la app lo usa para retocar ítems, la vista previa ve el mismo menú que el aparato
	if prepara := m.buscaMetodo(clase, "onPrepareOptionsMenu", protoOpcionesMenu); prepara != nil {
		if _, err := m.ejecutaCuerpo(clase, prepara, []any{m.actividad, menu},
			[]string{clase, "Landroid/view/Menu;"}); err != nil {
			m.avisa("onPrepareOptionsMenu de %s falló: %v", claseCorta(clase), err)
		}
	}
	if !m.menuAbierto && len(menu.menuItems) == 0 {
		m.avisa("onCreateOptionsMenu de %s devolvió false: el menú no se muestra",
			claseCorta(clase))
	}
	return nil
}

// indiceDeItemDeMenu lee la forma `menu/N` (o el entero N) que publica el modelo y que la pestaña
// manda en `--menu-item`.
func indiceDeItemDeMenu(pedido string) (int, error) {
	s := strings.TrimSpace(pedido)
	s = strings.TrimPrefix(s, "menu/")
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("--menu-item %q: se espera menu/N con N entero no negativo", pedido)
	}
	return n, nil
}

// pulsaItemDeMenu entrega el clic de un ítem del menú, en el orden del framework: primero el
// `OnMenuItemClickListener` del propio ítem y, si no lo consume, `onOptionsItemSelected` de la
// actividad. Elegir un ítem cierra el menú, como en el aparato.
func (m *maquinaDalvik) pulsaItemDeMenu(pedido string) error {
	indice, err := indiceDeItemDeMenu(pedido)
	if err != nil {
		return err
	}
	if m.menu == nil {
		if err := m.abreMenuDeOpciones(); err != nil {
			return err
		}
	}
	if indice >= len(m.menu.menuItems) {
		return fmt.Errorf("no se puede pulsar %q: el menú tiene %d ítems",
			pedido, len(m.menu.menuItems))
	}
	item := m.menu.menuItems[indice]
	if !item.itemVisible {
		return fmt.Errorf("no se puede pulsar %q: el ítem %d no es visible", pedido, indice)
	}
	if !item.itemHabilitado {
		return fmt.Errorf("no se puede pulsar %q: el ítem %d está deshabilitado", pedido, indice)
	}
	m.interaccion++
	consumido := false
	// 1) el oyente del ítem, que es lo que registra `setOnMenuItemClickListener`
	if oyente, ok := item.itemOyente.(*objetoDalvik); ok {
		met := m.buscaMetodo(oyente.clase, "onMenuItemClick", protoItemDeMenu)
		if met == nil {
			return fmt.Errorf("%s se registró como OnMenuItemClickListener y no tiene "+
				"onMenuItemClick(MenuItem)", claseCorta(oyente.clase))
		}
		res, err := m.ejecutaCuerpo(oyente.clase, met, []any{oyente, item},
			[]string{oyente.clase, "Landroid/view/MenuItem;"})
		if err != nil {
			return fmt.Errorf("onMenuItemClick de %s falló: %w", claseCorta(oyente.clase), err)
		}
		consumido = boolDe(res)
	}
	// 2) `onOptionsItemSelected`, si el ítem no lo consumió
	if !consumido {
		if met := m.buscaMetodo(m.claseActividad(), "onOptionsItemSelected", protoItemDeMenu); met != nil {
			res, err := m.ejecutaCuerpo(m.claseActividad(), met, []any{m.actividad, item},
				[]string{m.claseActividad(), "Landroid/view/MenuItem;"})
			if err != nil {
				return fmt.Errorf("onOptionsItemSelected de %s falló: %w",
					claseCorta(m.claseActividad()), err)
			}
			consumido = boolDe(res)
		}
	}
	if !consumido {
		m.avisa("el ítem %d del menú (%q) no lo atendió ni su OnMenuItemClickListener ni "+
			"onOptionsItemSelected", indice, item.itemTitulo)
	}
	m.menuSeleccionado = fmt.Sprintf("menu/%d", indice)
	m.menuAbierto = false
	return nil
}

// menuVista publica el menú que quedó: solo los ítems visibles, con su posición real como id.
func (m *maquinaDalvik) menuVista() *menuVista {
	if m.menu == nil {
		return nil
	}
	vista := &menuVista{Abierto: m.menuAbierto, Seleccionado: m.menuSeleccionado}
	for i, item := range m.menu.menuItems {
		if item == nil || !item.itemVisible {
			continue
		}
		vista.Items = append(vista.Items, itemMenuVista{
			ID: fmt.Sprintf("menu/%d", i), Titulo: item.itemTitulo, ItemID: item.itemID,
			Orden: item.itemOrden, Marcado: item.itemMarcado,
		})
	}
	return vista
}

// registraOnClickDeclarativo enlaza el `android:onClick="sumar"` del layout, como hace el inflado
// del framework: el receptor es la actividad (el contexto de la vista) y el método se busca por
// nombre con la firma `(View)V`. Devuelve el motivo cuando no se puede enlazar, y "" cuando sí.
func (m *maquinaDalvik) registraOnClickDeclarativo(id uint32, nombre string) string {
	if m.actividad == nil {
		return fmt.Sprintf("android:onClick=%q no tiene actividad donde buscar el método", nombre)
	}
	if m.buscaMetodo(m.claseActividad(), nombre, "(Landroid/view/View;)V") == nil {
		return fmt.Sprintf("android:onClick=%q y %s no tiene %s(View)", nombre,
			claseCorta(m.claseActividad()), nombre)
	}
	// precedencia de Android: el inflado enlaza el `android:onClick` y el `setOnClickListener` que
	// corre después en `onCreate` lo sustituye. Este enlace se hace con la actividad ya creada, así
	// que un oyente programático sobre la misma vista es el que manda y el del XML no se enlaza
	// (`metodo` vacío distingue el programático del declarativo).
	for _, reg := range m.oyentes {
		if reg.metodo != "" {
			continue
		}
		if vista, ok := reg.vista.(*objetoDalvik); ok && vista.id == id {
			return ""
		}
	}
	vista := m.vista(id)
	m.oyentes = append(m.oyentes, oyenteRegistrado{oyente: m.actividad, vista: vista, metodo: nombre})
	return ""
}

// eligeClaseLanzadora busca a quién ejecutar: primero la actividad del manifiesto si tiene un punto
// de entrada, después cualquier clase sin `$` con `main` y luego con `onCreate`. Ignorar las
// anónimas es lo que evita elegir `MainActivity$1`, que también es una clase con código.
func eligeClaseLanzadora(p *programaDalvik, preferida string) (string, bool) {
	tipoDe := func(nombre string) byte {
		cl, ok := p.clases[nombre]
		if !ok {
			return 0
		}
		if cl.metodos["main([Ljava/lang/String;)V"] != nil {
			return 'm'
		}
		if cl.metodos["onCreate(Landroid/os/Bundle;)V"] != nil {
			return 'o'
		}
		return 0
	}
	if t := tipoDe(preferida); t != 0 {
		return preferida, t == 'm'
	}
	nombres := make([]string, 0, len(p.clases))
	for n := range p.clases {
		if strings.Contains(n, "$") {
			continue
		}
		nombres = append(nombres, n)
	}
	sort.Strings(nombres)
	for _, n := range nombres {
		if p.clases[n].metodos["main([Ljava/lang/String;)V"] != nil {
			return n, true
		}
	}
	for _, n := range nombres {
		if p.clases[n].metodos["onCreate(Landroid/os/Bundle;)V"] != nil {
			return n, false
		}
	}
	return "", false
}

// jerarquiaDelDex sube por una clase y sus padres mientras estén en el dex, y termina en el primero
// que no está: el padre del framework. Esa cadena es la que dice qué API de Android hay que emular
// para un objeto de una clase del proyecto.
func (m *maquinaDalvik) jerarquiaDelDex(clase string) []string {
	cadena := []string{}
	for i := 0; i < 32; i++ {
		cadena = append(cadena, clase)
		cl, ok := m.prog.clases[clase]
		if !ok || cl.super == "" || cl.super == clase {
			return cadena
		}
		clase = cl.super
	}
	return cadena
}

// esVistaDelProyecto dice si una clase del dex hereda de una vista del framework antes de salir
// del dex. `TermuxActivityRootView` hereda de `LinearLayout` y el dex no trae a su padre, así que
// `jerarquiaDelDex` se queda en la clase de la app: sin esto, un `getViewTreeObserver` llamado
// sobre esa raíz no se reconoce como método de View.
func (m *maquinaDalvik) esVistaDelProyecto(clase string) bool {
	for i := 0; i < 32; i++ {
		cl, ok := m.prog.clases[clase]
		if !ok || cl.super == "" || cl.super == clase {
			return false
		}
		if strings.HasPrefix(cl.super, "Landroid/view/") || strings.HasPrefix(cl.super, "Landroid/widget/") {
			return true
		}
		clase = cl.super
	}
	return false
}

// clasesDerivadasDelReceptor devuelve, sin inventar tipos, las clases que el propio dex dice que
// tiene el objeto: la clase con la que se creó y las que declaran los campos que le escribió. Un
// `check-cast` a una interfaz deja la clase del objeto en la interfaz, pero los nombres de los campos
// (`Lkotlinx/coroutines/JobSupport;._state$volatile`) conservan la jerarquía real; sin esto un
// `invoke-interface` sobre esa interfaz no encuentra el cuerpo del dex.
func clasesDerivadasDelReceptor(obj *objetoDalvik, owner string) []string {
	vistas := map[string]bool{}
	clases := []string{}
	agrega := func(c string) {
		if c == "" || strings.HasPrefix(c, "[") || vistas[c] {
			return
		}
		vistas[c] = true
		clases = append(clases, c)
	}
	if obj != nil {
		// `check-cast` sobrescribe `clase` con la interfaz pero conserva la clase real en
		// `claseConcreta`: es la primera candidata para despachar el cuerpo del dex.
		agrega(obj.claseConcreta)
		agrega(obj.clase)
		cs := make([]string, 0, len(obj.campos))
		for c := range obj.campos {
			if i := strings.Index(c, "."); i > 0 && strings.HasPrefix(c, "L") && strings.HasSuffix(c[:i], ";") {
				cs = append(cs, c[:i])
			}
		}
		sort.Strings(cs)
		for _, c := range cs {
			agrega(c)
		}
	}
	agrega(owner)
	return clases
}

// inicializaConcreto ejecuta una vez el `<init>()V` del dex sobre un objeto cuyo `check-cast` dejó
// una interfaz como clase visible. Los objetos que los stubs entregan no han corrido su constructor,
// así que les falta el estado que el propio dex escribe en él (por ejemplo la clave del
// `AbstractCoroutineContextElement` que `CoroutineDispatcher.<init>` siembra). Sin esto el cuerpo
// heredado lee un campo nunca escrito y devuelve el cero. Se marca antes de ejecutar para que una
// llamada recursiva durante el constructor no vuelva a entrar.
func (m *maquinaDalvik) inicializaConcreto(obj *objetoDalvik) {
	if obj == nil || obj.claseConcreta == "" || m.prog == nil {
		return
	}
	const marca = "emulador.concretoInicializado"
	if _, ya := obj.campos[marca]; ya {
		return
	}
	// Solo se siembra un objeto que no tiene estado escrito por el dex (los campos del dex llevan
	// `Lclase;.campo`). Si el propio dex ya lo construyó y le escribió campos, repetir su `<init>`
	// volvería a registrar, por ejemplo, un SavedStateProvider con la misma clave.
	for c := range obj.campos {
		if strings.HasPrefix(c, "L") && strings.Contains(c, ";.") {
			return
		}
	}
	if obj.campos == nil {
		obj.campos = map[string]any{}
	}
	obj.campos[marca] = int32(1)
	for _, c := range m.jerarquiaDelDex(obj.claseConcreta) {
		if met := m.buscaMetodo(c, "<init>", "()V"); met != nil && met.item != nil {
			if _, err := m.ejecutaCuerpo(c, met, []any{obj}, []string{c}); err == nil {
				return
			}
		}
	}
}

// invalidaIndicesMetodos descarta los índices derivados de la tabla de despacho. El hot swap
// sustituye e instala métodos en una sesión viva, así que una respuesta memoizada antes del cambio
// ya no vale: sin esto un clic posterior seguiría llamando al cuerpo viejo.
func (m *maquinaDalvik) invalidaIndicesMetodos() {
	if m == nil || m.prog == nil {
		return
	}
	m.prog.metodosPorFirma = nil
	m.prog.clavesDex = nil
}

// buscaMetodo sube por la jerarquía de clases del dex hasta encontrar nombre+firma. El resultado,
// incluso cuando es un fallo, se memoiza por tripleta: el mismo despacho se repite en cada
// instrucción y recorrer la jerarquía cada vez es el coste que aquí se evita.
func (m *maquinaDalvik) buscaMetodo(clase, nombre, proto string) *metodoDalvik {
	if m == nil || m.prog == nil {
		return nil
	}
	clave := clase + "\x00" + nombre + "\x00" + proto
	if met, ok := m.prog.metodosPorFirma[clave]; ok {
		return met
	}
	met := m.buscaMetodoSinCache(clase, nombre, proto)
	if m.prog.metodosPorFirma == nil {
		m.prog.metodosPorFirma = map[string]*metodoDalvik{}
	}
	m.prog.metodosPorFirma[clave] = met
	return met
}

// buscaMetodoSinCache es el recorrido original, separado para que la memoización no cambie la
// precedencia entre la clase y sus superclases.
func (m *maquinaDalvik) buscaMetodoSinCache(clase, nombre, proto string) *metodoDalvik {
	for i := 0; i < 32; i++ {
		cl, ok := m.prog.clases[clase]
		if !ok {
			return nil
		}
		if met := cl.metodos[nombre+proto]; met != nil {
			return met
		}
		if cl.super == "" || cl.super == clase {
			return nil
		}
		clase = cl.super
	}
	return nil
}

// excepcionDalvik es una excepción de la app en vuelo: el descriptor de la clase lanzada y el objeto,
// que es lo que `move-exception` deja en el registro del handler. Implementa error para subir por las
// mismas vías que un fallo del intérprete, pero solo ella se busca en la tabla del método: el resto de
// errores son fallos duros (código que no cabe, un opcode sin decodificar) y no se finge que un catch
// los atrape.
type excepcionDalvik struct {
	tipo   string
	objeto *objetoDalvik
}

func (e *excepcionDalvik) Error() string {
	if e.objeto != nil && e.objeto.mensajeExcepcion != "" {
		return claseCorta(e.tipo) + ": " + e.objeto.mensajeExcepcion
	}
	return claseCorta(e.tipo)
}

func (e *excepcionDalvik) JNIExceptionDetails() (class, message string) {
	if e == nil {
		return "", ""
	}
	class = strings.TrimSuffix(strings.TrimPrefix(e.tipo, "L"), ";")
	if e.objeto != nil {
		message = e.objeto.mensajeExcepcion
	}
	return class, message
}

func (e *excepcionDalvik) JNIExceptionObject() any {
	if e == nil {
		return nil
	}
	return e.objeto
}

// nuevaExcepcion arma la excepción de un tipo con su mensaje, que es lo que `getMessage()` devuelve si
// un catch la captura y lo que enseña el aviso cuando nadie la captura.
func nuevaExcepcion(tipo, formato string, args ...any) *excepcionDalvik {
	obj := &objetoDalvik{clase: tipo, campos: map[string]any{},
		mensajeExcepcion: fmt.Sprintf(formato, args...)}
	return &excepcionDalvik{tipo: tipo, objeto: obj}
}

// excepcionDe busca una excepción de la app en la cadena de errores. Se recorre con Unwrap, como
// `esMalformado`, para no arrastrar `errors.As` al binario de wasm.
func excepcionDe(err error) *excepcionDalvik {
	for err != nil {
		if ex, ok := err.(*excepcionDalvik); ok {
			return ex
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return nil
		}
		err = u.Unwrap()
	}
	return nil
}

// padresDeExcepcion es la jerarquía del framework que hace falta para despachar un catch: el dex solo
// trae las clases del proyecto, y un `catch (Exception e)` nombra un padre del framework mientras el
// objeto lanzado es un hijo suyo. Las claves y los valores son descriptores del dex.
var padresDeExcepcion = map[string]string{
	"Ljava/lang/NumberFormatException;":                 "Ljava/lang/IllegalArgumentException;",
	"Ljava/lang/IllegalArgumentException;":              "Ljava/lang/RuntimeException;",
	"Ljava/lang/IllegalStateException;":                 "Ljava/lang/RuntimeException;",
	"Ljava/lang/NullPointerException;":                  "Ljava/lang/RuntimeException;",
	"Ljava/lang/ArithmeticException;":                   "Ljava/lang/RuntimeException;",
	"Ljava/lang/ClassCastException;":                    "Ljava/lang/RuntimeException;",
	"Ljava/lang/IndexOutOfBoundsException;":             "Ljava/lang/RuntimeException;",
	"Ljava/lang/ArrayIndexOutOfBoundsException;":        "Ljava/lang/IndexOutOfBoundsException;",
	"Ljava/lang/ArrayStoreException;":                   "Ljava/lang/RuntimeException;",
	"Ljava/lang/StringIndexOutOfBoundsException;":       "Ljava/lang/IndexOutOfBoundsException;",
	"Ljava/lang/NegativeArraySizeException;":            "Ljava/lang/RuntimeException;",
	"Ljava/lang/UnsupportedOperationException;":         "Ljava/lang/RuntimeException;",
	"Ljava/lang/SecurityException;":                     "Ljava/lang/RuntimeException;",
	"Ljava/lang/RuntimeException;":                      "Ljava/lang/Exception;",
	"Ljava/io/IOException;":                             "Ljava/lang/Exception;",
	"Ljava/io/FileNotFoundException;":                   "Ljava/io/IOException;",
	"Ljava/lang/InterruptedException;":                  "Ljava/lang/Exception;",
	"Ljava/lang/ReflectiveOperationException;":          "Ljava/lang/Exception;",
	"Ljava/lang/ClassNotFoundException;":                "Ljava/lang/ReflectiveOperationException;",
	"Ljava/lang/InstantiationException;":                "Ljava/lang/ReflectiveOperationException;",
	"Ljava/lang/IllegalAccessException;":                "Ljava/lang/ReflectiveOperationException;",
	"Ljava/lang/NoSuchMethodException;":                 "Ljava/lang/ReflectiveOperationException;",
	"Ljava/lang/reflect/InvocationTargetException;":     "Ljava/lang/ReflectiveOperationException;",
	"Landroid/content/res/Resources$NotFoundException;": "Ljava/lang/RuntimeException;",
	"Ljava/lang/NoSuchFieldException;":                  "Ljava/lang/ReflectiveOperationException;",
	"Ljava/lang/CloneNotSupportedException;":            "Ljava/lang/Exception;",
	"Ljava/util/concurrent/CancellationException;":      "Ljava/lang/IllegalStateException;",
	"Ljava/lang/ExceptionInInitializerError;":           "Ljava/lang/LinkageError;",
	"Ljava/lang/NoClassDefFoundError;":                  "Ljava/lang/LinkageError;",
	"Ljava/lang/LinkageError;":                          "Ljava/lang/Error;",
	"Ljava/lang/IncompatibleClassChangeError;":          "Ljava/lang/LinkageError;",
	"Ljava/util/ServiceConfigurationError;":             "Ljava/lang/Error;",
	"Ljava/text/ParseException;":                        "Ljava/lang/Exception;",
	"Ljava/lang/Exception;":                             "Ljava/lang/Throwable;",
	"Ljava/lang/Error;":                                 "Ljava/lang/Throwable;",
	"Ljava/lang/AssertionError;":                        "Ljava/lang/Error;",
	"Ljava/lang/VirtualMachineError;":                   "Ljava/lang/Error;",
	"Ljava/lang/OutOfMemoryError;":                      "Ljava/lang/VirtualMachineError;",
	"Ljava/lang/StackOverflowError;":                    "Ljava/lang/VirtualMachineError;",
}

// esThrowableDe dice si un descriptor es una excepción o un error: lo que un `catch` puede nombrar y
// lo que un `throw` puede lanzar. Deciden la jerarquía del dex y la de `padresDeExcepcion`, no el
// nombre: una excepción propia llamada `MiExcepcion` o `FalloApp` no lleva el sufijo y aun así hereda
// de `Exception`. El sufijo queda como último recurso para una clase del framework que no esté en la
// tabla de padres.
func (m *maquinaDalvik) esThrowableDe(descriptor string) bool {
	return m.tipoAcepta("Ljava/lang/Throwable;", descriptor) || esThrowable(descriptor)
}

// esThrowable es el respaldo sin máquina: el sufijo `Exception;`/`Error;` de las clases del framework.
// No sirve para las del proyecto —`MiExcepcion`, `FalloApp`—, así que dentro del intérprete se usa
// `esThrowableDe`, que sí sube por el dex.
func esThrowable(descriptor string) bool {
	return strings.HasSuffix(descriptor, "Exception;") || strings.HasSuffix(descriptor, "Error;") ||
		descriptor == "Ljava/lang/Throwable;"
}

// tipoAcepta dice si un catch de `atrapa` recibe una excepción de tipo `lanzado`: sube por la
// jerarquía del dex y, cuando la clase no está en el dex, por `padresDeExcepcion`.
func (m *maquinaDalvik) tipoAcepta(atrapa, lanzado string) bool {
	for i := 0; i < 32; i++ {
		if lanzado == atrapa {
			return true
		}
		if cl, ok := m.prog.clases[lanzado]; ok && cl.super != "" && cl.super != lanzado {
			lanzado = cl.super
			continue
		}
		padre, ok := padresDeExcepcion[lanzado]
		if !ok {
			return false
		}
		lanzado = padre
	}
	return false
}

// leeUlebEn y leeSlebEn recorren un uleb128/sleb128 dentro de la lista de handlers, que ya está
// extraída del fichero: `d.uleb` trabaja sobre el dex entero y aquí solo quedan esos bytes.
func leeUlebEn(b []byte, at int) (uint32, int, bool) {
	var v uint32
	var shift uint
	for {
		if at >= len(b) || shift > 28 {
			return 0, at, false
		}
		c := b[at]
		at++
		v |= uint32(c&0x7f) << shift
		if c&0x80 == 0 {
			return v, at, true
		}
		shift += 7
	}
}

func leeSlebEn(b []byte, at int) (int32, int, bool) {
	var v int32
	var shift uint
	for {
		if at >= len(b) || shift > 28 {
			return 0, at, false
		}
		c := b[at]
		at++
		v |= int32(c&0x7f) << shift
		shift += 7
		if c&0x80 == 0 {
			if shift < 32 && c&0x40 != 0 {
				v |= -1 << shift
			}
			return v, at, true
		}
	}
}

// buscaHandler devuelve la unidad del primer handler que cubre `pc` y acepta el tipo de la excepción,
// o -1 cuando ninguno lo hace. Los try_item se recorren en el orden del fichero, que es el que decide
// qué catch gana cuando dos rangos se solapan, y dentro de un handler manda el orden de sus filas con
// el catch-all al final, como en ART.
func (m *maquinaDalvik) buscaHandler(d *dexFile, it *codeItem, ex *excepcionDalvik, pc int) (int, error) {
	for _, tr := range it.tries {
		if pc < int(tr.start) || pc >= int(tr.start)+int(tr.count) {
			continue
		}
		unidad, ok, err := m.handlerQueAcepta(d, it, tr, ex)
		if err != nil {
			return -1, err
		}
		if ok {
			return unidad, nil
		}
	}
	return -1, nil
}

// handlerQueAcepta recorre el encoded_catch_handler de un try_item: su tamaño en sleb (negativo cuando
// lleva catch-all), los pares (tipo, dirección) en orden y la dirección del catch-all. Devuelve la
// primera dirección cuyo tipo recibe la excepción.
func (m *maquinaDalvik) handlerQueAcepta(d *dexFile, it *codeItem, tr tryItem, ex *excepcionDalvik) (int, bool, error) {
	b := it.handlers
	at := int(tr.handlerOff)
	if at < 0 || at >= len(b) {
		return 0, false, malformado("un try_item apunta al handler %d y la lista mide %d bytes",
			tr.handlerOff, len(b))
	}
	n, pos, ok := leeSlebEn(b, at)
	if !ok {
		return 0, false, malformado("el handler del try_item en %d no cabe en la lista", tr.start)
	}
	pares := n
	if pares < 0 {
		pares = -pares
	}
	for i := int32(0); i < pares; i++ {
		tipoIdx, p, ok := leeUlebEn(b, pos)
		if !ok {
			return 0, false, malformado("el tipo del handler del try_item en %d no cabe", tr.start)
		}
		direccion, p2, ok := leeUlebEn(b, p)
		if !ok {
			return 0, false, malformado("la dirección del handler del try_item en %d no cabe", tr.start)
		}
		pos = p2
		if int(tipoIdx) >= len(d.types) {
			return 0, false, malformado(
				"el handler del try_item en %d nombra el tipo %d, fuera de type_ids", tr.start, tipoIdx)
		}
		if m.tipoAcepta(d.types[tipoIdx], ex.tipo) {
			return int(direccion), true, nil
		}
	}
	if n <= 0 {
		direccion, _, ok := leeUlebEn(b, pos)
		if !ok {
			return 0, false, malformado("el catch-all del try_item en %d no cabe", tr.start)
		}
		return int(direccion), true, nil
	}
	return 0, false, nil
}

// colocaArgumentos escribe cada argumento en su registro de entrada a partir de `pos`, con una
// marca ancha detrás de `long` y `double`. Un fallo aquí es de la llamada, no del dex: se devuelve
// como error normal (sin `malformado`) y con su propio recover, para que un índice inesperado nunca
// se confunda con bytes rotos del code_item. La guarda de `ejecutaCuerpo` ya comprobó que caben.
func colocaArgumentos(regs []any, pos int, args []any, tipos []string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("los argumentos no caben en el marco de %d registros: %v", len(regs), r)
		}
	}()
	for i, a := range args {
		tipo := ""
		if i < len(tipos) {
			tipo = tipos[i]
		}
		regs[pos] = a
		if anchoDe(tipo) == 2 && pos+1 < len(regs) {
			regs[pos+1] = marcaAncha{}
		}
		pos += anchoDe(tipo)
	}
	return nil
}

// normalizaNuloDalvik convierte los punteros nulos tipados de Go en el null de Dalvik. Una API
// como ZipInputStream.getNextEntry devuelve *objetoDalvik(nil) al final del ZIP; si queda dentro de
// una interfaz, Go la considera no nula y `if-eqz` no toma la rama de fin del bucle.
func normalizaNuloDalvik(valor any) any {
	switch v := valor.(type) {
	case *objetoDalvik:
		if v == nil {
			return nil
		}
	case *arregloDalvik:
		if v == nil {
			return nil
		}
	}
	return valor
}

// ejecutaCuerpo interpreta el code_item de un método con los argumentos dados. `tipos` dice el tipo
// de cada argumento, que es lo que decide cuántas palabras ocupa en los registros.
func (m *maquinaDalvik) ejecutaCuerpo(clase string, met *metodoDalvik, args []any, tipos []string) (res any, err error) {
	if met == nil {
		return nil, fmt.Errorf("%s: método sin cuerpo que ejecutar", claseCorta(clase))
	}
	metodoAnterior := m.metodoActual
	m.metodoActual = claseCorta(clase) + "." + met.nombre + met.proto
	defer func() { m.metodoActual = metodoAnterior }()
	if met.item == nil {
		if met.acceso&0x0100 != 0 { // ACC_NATIVE
			return m.ejecutaNativoARM64(clase, met, args)
		}
		return m.stubSinCuerpo(clase, met, args)
	}
	// Cada cuerpo abre su propia bandeja de Runnables posteados con `runOnUiThread`. Al cerrar el
	// cuerpo se despachan en el orden en que se postearon, antes de volver al llamador. Es la cola
	// del hilo de la interfaz sin hilos: lo que la app escribió en el cuerpo después de la llamada ya
	// está puesto cuando el Runnable lee esos campos.
	m.uiDiferidos = append(m.uiDiferidos, nil)
	defer func() {
		pencolados := m.uiDiferidos[len(m.uiDiferidos)-1]
		m.uiDiferidos = m.uiDiferidos[:len(m.uiDiferidos)-1]
		for _, r := range pencolados {
			if err := m.ejecutaRunnable(r, "runOnUiThread"); err != nil {
				m.avisa("el Runnable posteado con runOnUiThread falló: %v", err)
			}
		}
	}()
	// El code_item se interpreta contra el dex del que salió: tras un hot swap la sesión viva tiene
	// métodos de dos ficheros y sus índices no se mezclan.
	d := met.dex
	if d == nil {
		d = m.prog.dex
	}
	it := met.item
	marco := len(m.marcosTraza)
	declarante := met.declarante
	if declarante == "" {
		declarante = clase
	}
	m.marcosTraza = append(m.marcosTraza, marcoTrazaDalvik{clase: declarante, metodo: met.nombre, dex: d, item: it})
	defer func() { m.marcosTraza = m.marcosTraza[:marco] }()
	ins := it.insns
	if m.profundidad >= profundidadMaximaDalvik {
		return nil, fmt.Errorf("llamadas anidadas por encima de %d en %s.%s",
			profundidadMaximaDalvik, claseCorta(clase), met.nombre)
	}
	m.profundidad++
	defer func() { m.profundidad-- }()
	comp := m.composicionDe()
	sitioAnterior := comp.sitioIdentidad
	pcAnterior := comp.pcActual
	comp.sitioIdentidad = fmt.Sprintf("%p", met.item)
	defer func() {
		comp.sitioIdentidad = sitioAnterior
		comp.pcActual = pcAnterior
	}()
	// El decodificador comprueba cada acceso a las palabras del code_item y rechaza por nombre lo que
	// no cabe (payloads de switch incluidos). Este recover es la última red: si algo se escapa, se
	// dice en qué unidad y con qué opcode, y se marca como dex malformado para que el comando lo
	// rechace; no se disfraza de error de negocio ni se atribuye sin pruebas a los registros. Los
	// argumentos no llegan aquí: se validan contra `insSize` y su fallo es error de llamada.
	pcEnCurso, opEnCurso := 0, byte(0)
	defer func() {
		if r := recover(); r != nil {
			res = nil
			err = malformado("%s.%s: el intérprete se detuvo en la unidad %d (opcode %#02x) por un fallo interno: %v",
				claseCorta(clase), met.nombre, pcEnCurso, opEnCurso, r)
		}
	}()

	regs := make([]any, it.registersSize)
	pos := int(it.registersSize) - int(it.insSize)
	// Los argumentos no son bytes del dex: si no caben en el marco de entrada, la llamada está mal
	// armada por quien invoca. Se comprueba antes del bucle para decirlo con el método y el conteo,
	// sin caer en el recover de arriba, que marcaría el dex como malformado y taparía la causa real.
	palabras := 0
	for i := range args {
		tipo := ""
		if i < len(tipos) {
			tipo = tipos[i]
		}
		palabras += anchoDe(tipo)
	}
	if pos < 0 || int(it.insSize) > len(regs) || palabras > int(it.insSize) {
		return nil, fmt.Errorf(
			"el método %s.%s declara %d registros de entrada (insSize) y la llamada pasa %d argumentos que ocupan %d palabras sobre un marco de %d registros: la llamada no cabe",
			claseCorta(clase), met.nombre, it.insSize, len(args), palabras, it.registersSize)
	}
	if err := colocaArgumentos(regs, pos, args, tipos); err != nil {
		return nil, fmt.Errorf("el método %s.%s: %v", claseCorta(clase), met.nombre, err)
	}

	pc := 0
	var resultado any
	var hayResultado bool
	poner := func(i int, v any) { regs[i] = normalizaNuloDalvik(v) }
	ponerAncho := func(i int, v any) {
		regs[i] = normalizaNuloDalvik(v)
		if i+1 < len(regs) {
			regs[i+1] = marcaAncha{}
		}
	}

	// pendiente es la excepción que acaba de entrar a un handler: `move-exception` la copia a su
	// registro y la consume. Vive aquí, fuera del bucle, para sobrevivir al salto.
	var pendiente *excepcionDalvik
	// corre ejecuta el cuerpo desde `pc`. Devuelve cuando el método retorna o cuando algo falla; si el
	// fallo es una excepción de la app, el despacho de abajo busca su handler y reanuda en él. Los
	// fallos duros (bytes que no caben, un opcode sin decodificar) no se atrapan.
	corre := func() (any, error) {
		for {
			if pc < 0 || pc >= len(ins) {
				return nil, fmt.Errorf("%s.%s se salió del código en la unidad %d",
					claseCorta(clase), met.nombre, pc)
			}
			pasosMetodo := m.pasos - m.pasosBase
			limitePasos := m.presupuestoPasos
			if limitePasos <= 0 {
				limitePasos = pasosMaximos
			}
			if pasosMetodo >= limitePasos {
				detalle := fmt.Sprintf("el intérprete se detuvo a los %d pasos (posible bucle sin salida)",
					limitePasos)
				unidad, opcode := pc, uint8(0)
				if pc >= 0 && pc < len(ins) {
					opcode = byte(ins[pc])
				}
				actividad := ""
				if m.actividad != nil {
					actividad = claseCorta(m.claseActividad())
				}
				m.agregaCorte(corteEjecucion{
					Tipo: "limite_pasos", Actividad: actividad,
					Metodo: claseCorta(clase) + "." + met.nombre + met.proto,
					Unidad: unidad, Opcode: opcode,
					Ejecutados: pasosMetodo, Limite: limitePasos, Detalle: detalle,
				})
				return nil, fmt.Errorf("%s", detalle)
			}
			m.pasos++
			u := ins[pc]
			op := byte(u)
			aa := int(u >> 8)
			pcEnCurso, opEnCurso = pc, op
			m.marcosTraza[marco].pc = pc
			comp.pcActual = pc
			segunda := func() (uint16, error) {
				if pc+1 >= len(ins) {
					return 0, fmt.Errorf("%s.%s: el opcode %#02x pide una palabra y el código termina",
						claseCorta(clase), met.nombre, op)
				}
				return ins[pc+1], nil
			}
			tercera := func() (uint16, error) {
				if pc+2 >= len(ins) {
					return 0, fmt.Errorf("%s.%s: el opcode %#02x pide tres palabras y el código termina",
						claseCorta(clase), met.nombre, op)
				}
				return ins[pc+2], nil
			}

			switch op {
			case 0x00: // nop
				pc++

			// Los monitores de `synchronized` son instrucciones 11x de una sola palabra: `1dAA`
			// (`monitor-enter`) y `1eAA` (`monitor-exit`), con la referencia del candado en vAA,
			// medidos en apkc/dexinstr.go:125-126 (`opMonitorEntra` y `opMonitorSale`). Frontera
			// documentada: el intérprete es de un solo hilo, sin `wait`/`notify`, sin contención y
			// sin verificación de que `monitor-enter` y `monitor-exit` formen pareja. Aun en
			// un solo hilo un monitor nulo lanza NullPointerException, antes de tomar el candado.
			case 0x1d, 0x1e: // monitor-enter / monitor-exit (11x)
				if esNuloDalvikRef(regs[aa]) {
					return nil, nuevaExcepcion("Ljava/lang/NullPointerException;", "monitor nulo")
				}
				pc++

			// --- movimientos -------------------------------------------------------------------
			case 0x01, 0x04, 0x07: // move / move-wide / move-object (12x)
				dst, src := int(u>>8)&0xf, int(u>>12)
				if op == 0x01 || op == 0x07 {
					poner(dst, regs[src])
				} else {
					ponerAncho(dst, regs[src])
				}
				pc++
			case 0x02, 0x05, 0x08: // move/from16, move-wide/from16, move-object/from16 (22x)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if op == 0x02 || op == 0x08 {
					poner(aa, regs[int(w)])
				} else {
					ponerAncho(aa, regs[int(w)])
				}
				pc += 2
			case 0x03, 0x06, 0x09: // move/16, move-wide/16, move-object/16 (32x)
				if pc+2 >= len(ins) {
					return nil, fmt.Errorf("código cortado en un move/16")
				}
				src := int(ins[pc+2])
				if op == 0x03 || op == 0x09 {
					poner(aa, regs[src])
				} else {
					ponerAncho(aa, regs[src])
				}
				pc += 3
			case 0x0a: // move-result
				if !hayResultado {
					m.avisa("move-result sin llamada previa en %s.%s", claseCorta(clase), met.nombre)
				}
				poner(aa, resultado)
				pc++
			case 0x0b: // move-result-wide
				ponerAncho(aa, resultado)
				pc++
			case 0x0c: // move-result-object
				poner(aa, resultado)
				pc++
			case 0x0d: // move-exception: la excepción que entró al handler
				if pendiente == nil {
					return nil, fmt.Errorf("%s.%s hace move-exception sin excepción en vuelo",
						claseCorta(clase), met.nombre)
				}
				poner(aa, pendiente.objeto)
				pendiente = nil
				pc++

			// --- retornos ----------------------------------------------------------------------
			case 0x0e:
				return nil, nil
			case 0x0f, 0x10, 0x11: // return, return-wide, return-object
				return regs[aa], nil

			// --- constantes --------------------------------------------------------------------
			case 0x12: // const/4: el registro es el nibble bajo de AA y el literal el alto, con signo
				v := aa >> 4
				if v >= 8 {
					v -= 16
				}
				poner(aa&0xf, int32(v))
				pc++
			case 0x13: // const/16
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				poner(aa, int32(int16(w)))
				pc += 2
			case 0x14: // const (31i)
				if pc+2 >= len(ins) {
					return nil, fmt.Errorf("código cortado en un const")
				}
				poner(aa, int32(uint32(ins[pc+1])|uint32(ins[pc+2])<<16))
				pc += 3
			case 0x15: // const/high16
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				poner(aa, int32(uint32(w)<<16))
				pc += 2
			case 0x16: // const-wide/16
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				ponerAncho(aa, int64(int16(w)))
				pc += 2
			case 0x17: // const-wide/32
				if pc+2 >= len(ins) {
					return nil, fmt.Errorf("código cortado en un const-wide/32")
				}
				ponerAncho(aa, int64(int32(uint32(ins[pc+1])|uint32(ins[pc+2])<<16)))
				pc += 3
			case 0x18: // const-wide (51l)
				if pc+4 >= len(ins) {
					return nil, fmt.Errorf("código cortado en un const-wide")
				}
				v := uint64(ins[pc+1]) | uint64(ins[pc+2])<<16 | uint64(ins[pc+3])<<32 | uint64(ins[pc+4])<<48
				ponerAncho(aa, int64(v))
				pc += 5
			case 0x19: // const-wide/high16
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				ponerAncho(aa, int64(int16(w))<<48)
				pc += 2
			case 0x1a: // const-string
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if int(w) >= len(d.strings) {
					return nil, fmt.Errorf("const-string con la cadena %d fuera del pool", w)
				}
				poner(aa, d.strings[w])
				pc += 2
			case 0x1b: // const-string/jumbo
				if pc+2 >= len(ins) {
					return nil, fmt.Errorf("código cortado en un const-string/jumbo")
				}
				idx := uint32(ins[pc+1]) | uint32(ins[pc+2])<<16
				if int(idx) >= len(d.strings) {
					return nil, fmt.Errorf("const-string/jumbo con la cadena %d fuera del pool", idx)
				}
				poner(aa, d.strings[idx])
				pc += 3
			case 0x1c: // const-class
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if int(w) >= len(d.types) {
					return nil, fmt.Errorf("const-class con el tipo %d fuera de type_ids", w)
				}
				poner(aa, m.clasePrimitiva(d.types[w]))
				pc += 2

			// --- objetos -----------------------------------------------------------------------
			case 0x1f: // check-cast
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if obj, ok := regs[aa].(*objetoDalvik); ok && int(w) < len(d.types) {
					if obj.clase != "" && obj.clase != d.types[w] && obj.claseConcreta == "" {
						obj.claseConcreta = obj.clase
					}
					obj.clase = d.types[w]
				}
				pc += 2
			case 0x20: // instance-of (22c)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				es := false
				if obj, ok := regs[int(u>>12)].(*objetoDalvik); ok && int(w) < len(d.types) {
					es = m.esDe(obj, d.types[w])
				}
				poner(aa&0xf, boolAInt(es))
				pc += 2
			case 0x21: // array-length
				if esNuloDalvikRef(regs[int(u>>12)]) {
					return nil, nuevaExcepcion("Ljava/lang/NullPointerException;", "array-length sobre null")
				}
				if arr, ok := regs[int(u>>12)].(*arregloDalvik); ok {
					poner(int(u>>8)&0xf, int32(longitudArregloDalvik(arr)))
					pc++
				} else if obj, ok := regs[int(u>>12)].(*objetoDalvik); ok && obj.lista != nil {
					// los arreglos que devuelve una API inerte son objetos con `lista` vacía: su
					// longitud es cero, no un error de tipo
					poner(int(u>>8)&0xf, int32(len(obj.lista)))
					pc++
				} else {
					return nil, fmt.Errorf("array-length sobre un registro que no es arreglo")
				}
			case 0x22: // new-instance
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if int(w) >= len(d.types) {
					return nil, fmt.Errorf("new-instance con el tipo %d fuera de type_ids", w)
				}
				poner(aa, &objetoDalvik{clase: d.types[w], campos: map[string]any{}})
				pc += 2
			case 0x23: // new-array (22c)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				n, err := aInt32(regs[int(u>>12)])
				if err != nil {
					return nil, fmt.Errorf("new-array en la instrucción %#04x: %w", pc, err)
				}
				if n < 0 {
					return nil, nuevaExcepcion("Ljava/lang/NegativeArraySizeException;", "%d", n)
				}
				// Límite deliberado del hospedador, no una excepción Java inventada.
				if n > 1<<20 {
					return nil, fmt.Errorf("new-array con longitud %d", n)
				}
				tipo := ""
				if int(w) < len(d.types) {
					tipo = d.types[w]
				}
				datos := make([]any, n)
				if strings.HasPrefix(tipo, "[") {
					if cero := valorCero(tipo[1:]); cero != nil {
						for i := range datos {
							datos[i] = cero
						}
					}
				}
				poner(int(u>>8)&0xf, &arregloDalvik{tipo: tipo, datos: datos})
				pc += 2
			case 0x24: // filled-new-array (35c)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				t, err := tercera()
				if err != nil {
					return nil, err
				}
				tipo := ""
				if int(w) < len(d.types) {
					tipo = d.types[w]
				}
				regsArg := registros35c(u, t)
				datos := make([]any, 0, len(regsArg))
				for _, r := range regsArg {
					datos = append(datos, regs[r])
				}
				resultado = &arregloDalvik{tipo: tipo, datos: datos}
				hayResultado = true
				pc += 3
			case 0x25: // filled-new-array/range (3rc)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				t, err := tercera()
				if err != nil {
					return nil, err
				}
				tipo := ""
				if int(w) < len(d.types) {
					tipo = d.types[w]
				}
				primero, cuenta := int(t), int(u>>8)
				datos := make([]any, 0, cuenta)
				for i := 0; i < cuenta; i++ {
					datos = append(datos, regs[primero+i])
				}
				resultado = &arregloDalvik{tipo: tipo, datos: datos}
				hayResultado = true
				pc += 3
			case 0x26: // fill-array-data (21c)
				if err := m.rellenaDesdeArrayData(ins, pc, regs[aa]); err != nil {
					return nil, err
				}
				pc += 2
			case 0x27: // throw
				if esNuloDalvikRef(regs[aa]) {
					return nil, nuevaExcepcion("Ljava/lang/NullPointerException;",
						"throw sobre un objeto nulo en %s.%s", claseCorta(clase), met.nombre)
				}
				obj, ok := regs[aa].(*objetoDalvik)
				if !ok {
					return nil, fmt.Errorf("%s.%s lanza algo que no es un objeto (tipo %T)",
						claseCorta(clase), met.nombre, regs[aa])
				}
				if !m.esThrowableDe(obj.clase) {
					return nil, fmt.Errorf("%s.%s lanza un %s, que no es un Throwable",
						claseCorta(clase), met.nombre, claseCorta(obj.clase))
				}
				return nil, &excepcionDalvik{tipo: obj.clase, objeto: obj}

			// --- saltos ------------------------------------------------------------------------
			case 0x28: // goto (10t)
				pc += int(int8(aa))
			case 0x29: // goto/16 (20t)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				pc += int(int16(w))
			case 0x2a: // goto/32 (30t)
				if pc+2 >= len(ins) {
					return nil, fmt.Errorf("código cortado en un goto/32")
				}
				pc += int(int32(uint32(ins[pc+1]) | uint32(ins[pc+2])<<16))
			case 0x2b, 0x2c: // packed-switch / sparse-switch
				salto, err := m.saltoDeSwitch(ins, pc, op == 0x2b, regs[aa])
				if err != nil {
					return nil, err
				}
				pc += salto
			case 0x2d, 0x2e, 0x2f, 0x30, 0x31: // cmp*
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				a, b := regs[int(w)&0xff], regs[int(w)>>8]
				cmp, err := m.compara(op, a, b)
				if err != nil {
					return nil, err
				}
				poner(aa, int32(cmp))
				pc += 2
			case 0x32, 0x33, 0x34, 0x35, 0x36, 0x37: // if-* (22t)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				cumple, err := m.comparaIf(op, regs[int(u>>8)&0xf], regs[int(u>>12)])
				if err != nil {
					return nil, err
				}
				if cumple {
					pc += int(int16(w))
				} else {
					pc += 2
				}
			case 0x38, 0x39, 0x3a, 0x3b, 0x3c, 0x3d: // if-*z (21t)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				cumple, err := m.comparaIf(op-6, regs[aa], int32(0))
				if err != nil {
					return nil, err
				}
				if cumple {
					pc += int(int16(w))
				} else {
					pc += 2
				}

			// --- arreglos ----------------------------------------------------------------------
			case 0x44, 0x45, 0x46, 0x47, 0x48, 0x49, 0x4a: // aget*
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if esNuloDalvikRef(regs[int(w)&0xff]) {
					return nil, nuevaExcepcion("Ljava/lang/NullPointerException;", "aget sobre null")
				}
				var datos []any
				var bytes []byte
				switch a := regs[int(w)&0xff].(type) {
				case *arregloDalvik:
					datos = a.datos
					bytes = a.bytes
				case *objetoDalvik:
					// el arreglo inerte de una API de reproductor lleva su contenido en `lista`
					datos = a.lista
				}
				if datos == nil && bytes == nil {
					return nil, fmt.Errorf("aget sobre un registro que no es arreglo")
				}
				idx, err := aInt32(regs[int(w)>>8])
				if err != nil {
					return nil, fmt.Errorf("aget en la instrucción %#04x: %w", pc, err)
				}
				longitud := len(datos)
				if bytes != nil {
					longitud = len(bytes)
				}
				if int(idx) < 0 || int(idx) >= longitud {
					return nil, nuevaExcepcion("Ljava/lang/ArrayIndexOutOfBoundsException;", "índice %d, longitud %d", idx, longitud)
				}
				var v any
				if bytes != nil {
					v = int32(int8(bytes[idx]))
				} else {
					v = datos[idx]
				}
				if op == 0x45 {
					ponerAncho(aa, v)
				} else {
					poner(aa, v)
				}
				pc += 2
			case 0x4b, 0x4c, 0x4d, 0x4e, 0x4f, 0x50, 0x51: // aput*
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if esNuloDalvikRef(regs[int(w)&0xff]) {
					return nil, nuevaExcepcion("Ljava/lang/NullPointerException;", "aput sobre null")
				}
				arr, ok := regs[int(w)&0xff].(*arregloDalvik)
				if !ok {
					return nil, fmt.Errorf("aput sobre un registro que no es arreglo")
				}
				idx, err := aInt32(regs[int(w)>>8])
				if err != nil {
					return nil, fmt.Errorf("aput en la instrucción %#04x: %w", pc, err)
				}
				longitud := longitudArregloDalvik(arr)
				if int(idx) < 0 || int(idx) >= longitud {
					return nil, nuevaExcepcion("Ljava/lang/ArrayIndexOutOfBoundsException;", "índice %d, longitud %d", idx, longitud)
				}
				if arr.bytes != nil {
					value, convErr := aInt32(regs[aa])
					if convErr != nil {
						return nil, fmt.Errorf("aput-byte: %w", convErr)
					}
					arr.bytes[idx] = byte(value)
				} else {
					arr.datos[idx] = regs[aa]
				}
				pc += 2

			// --- campos ------------------------------------------------------------------------
			case 0x52, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58: // iget*
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if int(w) < len(d.fields) && esNuloDalvikRef(regs[int(u>>12)]) {
					return nil, nuevaExcepcion("Ljava/lang/NullPointerException;", "iget de %s sobre null", d.fields[w].name)
				}
				v, err := m.leeCampo(d, uint32(w), regs[int(u>>12)], false)
				if err != nil {
					return nil, err
				}
				if op == 0x53 {
					ponerAncho(int(u>>8)&0xf, v)
				} else {
					poner(int(u>>8)&0xf, v)
				}
				pc += 2
			case 0x59, 0x5a, 0x5b, 0x5c, 0x5d, 0x5e, 0x5f: // iput*
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if int(w) < len(d.fields) && esNuloDalvikRef(regs[int(u>>12)]) {
					return nil, nuevaExcepcion("Ljava/lang/NullPointerException;", "iput de %s sobre null", d.fields[w].name)
				}
				if err := m.escribeCampo(d, uint32(w), regs[int(u>>12)], regs[int(u>>8)&0xf], false); err != nil {
					return nil, err
				}
				pc += 2
			case 0x60, 0x61, 0x62, 0x63, 0x64, 0x65, 0x66: // sget*
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				v, err := m.leeCampo(d, uint32(w), nil, true)
				if err != nil {
					return nil, err
				}
				if op == 0x61 {
					ponerAncho(aa, v)
				} else {
					poner(aa, v)
				}
				pc += 2
			case 0x67, 0x68, 0x69, 0x6a, 0x6b, 0x6c, 0x6d: // sput*
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				if err := m.escribeCampo(d, uint32(w), nil, regs[aa], true); err != nil {
					return nil, err
				}
				pc += 2

			// --- llamadas ----------------------------------------------------------------------
			case 0x6e, 0x6f, 0x70, 0x71, 0x72: // invoke-* (35c)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				t, err := tercera()
				if err != nil {
					return nil, err
				}
				v, err := m.invoca(op, d, uint32(w), registros35c(u, t), regs, clase)
				if err != nil {
					if int(w) < len(d.methods) {
						ref := d.methods[w]
						return nil, fmt.Errorf("invoke en %#04x %s.%s%s: %w", pc,
							claseCorta(ref.owner), ref.name, descDeProto(ref.proto), err)
					}
					return nil, err
				}
				resultado, hayResultado = v, true
				pc += 3
			case 0x74, 0x75, 0x76, 0x77, 0x78: // invoke-*/range (3rc)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				t, err := tercera()
				if err != nil {
					return nil, err
				}
				primero, cuenta := int(t), int(u>>8)
				regsArg := make([]int, cuenta)
				for i := 0; i < cuenta; i++ {
					regsArg[i] = primero + i
				}
				v, err := m.invoca(op-6, d, uint32(w), regsArg, regs, clase)
				if err != nil {
					if int(w) < len(d.methods) {
						ref := d.methods[w]
						return nil, fmt.Errorf("invoke/range en %#04x %s.%s%s: %w", pc,
							claseCorta(ref.owner), ref.name, descDeProto(ref.proto), err)
					}
					return nil, err
				}
				resultado, hayResultado = v, true
				pc += 3

			// --- unarios y conversiones --------------------------------------------------------
			case 0x7b, 0x7c, 0x7d, 0x7e, 0x7f, 0x80, 0x81, 0x82, 0x83, 0x84, 0x85, 0x86,
				0x87, 0x88, 0x89, 0x8a, 0x8b, 0x8c, 0x8d, 0x8e, 0x8f:
				dst, src := int(u>>8)&0xf, int(u>>12)
				v, ancho, err := unaria(op, regs[src])
				if err != nil {
					return nil, err
				}
				if ancho == 2 {
					ponerAncho(dst, v)
				} else {
					poner(dst, v)
				}
				pc++

			// --- binarias ----------------------------------------------------------------------
			case 0x90, 0x91, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97, 0x98, 0x99, 0x9a,
				0x9b, 0x9c, 0x9d, 0x9e, 0x9f, 0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5,
				0xa6, 0xa7, 0xa8, 0xa9, 0xaa, 0xab, 0xac, 0xad, 0xae, 0xaf:
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				v, ancho, err := binaria(op, regs[int(w)&0xff], regs[int(w)>>8])
				if err != nil {
					return nil, err
				}
				if ancho == 2 {
					ponerAncho(aa, v)
				} else {
					poner(aa, v)
				}
				pc += 2
			case 0xb0, 0xb1, 0xb2, 0xb3, 0xb4, 0xb5, 0xb6, 0xb7, 0xb8, 0xb9, 0xba,
				0xbb, 0xbc, 0xbd, 0xbe, 0xbf, 0xc0, 0xc1, 0xc2, 0xc3, 0xc4, 0xc5,
				0xc6, 0xc7, 0xc8, 0xc9, 0xca, 0xcb, 0xcc, 0xcd, 0xce, 0xcf: // */2addr (12x)
				dst, src := int(u>>8)&0xf, int(u>>12)
				v, ancho, err := binaria(op-0x20, regs[dst], regs[src])
				if err != nil {
					return nil, err
				}
				if ancho == 2 {
					ponerAncho(dst, v)
				} else {
					poner(dst, v)
				}
				pc++
			case 0xd0, 0xd1, 0xd2, 0xd3, 0xd4, 0xd5, 0xd6, 0xd7: // lit16 (22s)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				lit := int32(int16(w))
				// El 22s de d8 lleva los dos registros como nibbles en el byte alto de la primera
				// palabra (`BB<<4 | AA`) y el literal entero en la segunda: medido en el dexdump de
				// `ImageVector$Builder$GroupParams.<init>`, `d5de 8000` es `and-int/lit16 v14, v13,
				// #128` (0xde = 13<<4 | 14) y el byte alto 222 no cabe en los 15 registros del
				// método, que era el `index out of range [222] with length 15` del intérprete.
				// El único 22s que escribe el emisor del fork es `add-int/lit16` (0xd0) desde
				// `iinc_w`, con un registro entero en ese byte (`0ad0` para v10, medido en
				// `dexinstr.go` y su test): solo ahí se conserva la forma de un byte. En los demás
				// opcodes de la familia el byte completo no es un registro: `d51d 0001` es
				// `and-int/lit16 v13, v1, #256` y leer v29 tomaba una referencia en vez de la
				// máscara de bits; con la regla anterior el byte 29 cabía en los 53 registros del
				// método y la máscara nunca llegaba al `enteraLit`.
				destino, fuente := aa&0xf, aa>>4
				if op == 0xd0 && aa < len(regs) {
					destino, fuente = aa, aa
				}
				v, err := enteraLit(op-0xd0, regs[fuente], lit)
				if err != nil {
					return nil, err
				}
				poner(destino, v)
				pc += 2
			case 0xd8, 0xd9, 0xda, 0xdb, 0xdc, 0xdd, 0xde, 0xdf, 0xe0, 0xe1, 0xe2: // lit8 (22b)
				w, err := segunda()
				if err != nil {
					return nil, err
				}
				lit := int32(int8(w >> 8))
				// El formato 22b toma el registro fuente de los ocho bits bajos de la segunda
				// palabra, no de un nibble: con &0xf un registro mayor que 15 se leía como v1.
				// NewPipe 0.29.3 se detenía aquí en `MutableScatterMap.findInsertIndex`: la unidad
				// 0x56 es `shr-int/lit8 v17, v17, #3` y el byte bajo del operando vale 0x11; al
				// leer solo el nibble se tomaba v1, que guarda el observador del modelo, y
				// `aInt32` decía «el registro guarda *main.objetoDalvik y se esperaba un entero».
				// El cuerpo de `set`/`findInsertIndex` sí está en el dex: no se modela la scatter
				// map ni se inventa una clave, se lee el registro que el dex indica.
				v, err := enteraLit(op-0xd8, regs[int(w)&0xff], lit)
				if err != nil {
					return nil, err
				}
				poner(aa, v)
				pc += 2
			default:
				return nil, fmt.Errorf("%s.%s usa el opcode %#02x, que el intérprete MVP no decodifica",
					claseCorta(clase), met.nombre, op)
			}
		}
	}

	for {
		v, err := corre()
		if err == nil {
			return v, nil
		}
		ex := excepcionDe(err)
		if ex == nil {
			return nil, err
		}
		m.guardaTrazaDalvik(ex.objeto)
		unidad, errBusca := m.buscaHandler(d, it, ex, pc)
		if errBusca != nil {
			return nil, errBusca
		}
		if unidad < 0 {
			// sin handler en este método: se propaga con su tipo y su mensaje, sin fingir éxito
			return nil, fmt.Errorf("%s.%s: %w", claseCorta(clase), met.nombre, ex)
		}
		pendiente = ex
		pc = unidad
	}
}

// registros35c reconstruye la lista de registros del formato 35c: el contador en la mitad alta de la
// primera palabra, los cuatro primeros repartidos en nibbles de la tercera y el quinto en la
// segunda. Nuestro emisor usa 3rc para más de cinco palabras, así que aquí nunca hay más de cinco.
func registros35c(u, tercera uint16) []int {
	n := int(u>>12) & 0xf
	g := int(u>>8) & 0xf
	out := make([]int, 0, 5)
	for k := 0; k < n && k < 4; k++ {
		out = append(out, int(tercera>>(4*k))&0xf)
	}
	if n == 5 {
		out = append(out, g)
	}
	return out
}

// saltoDeSwitch lee el payload de un switch y devuelve el desplazamiento que toca desde la
// instrucción del switch, o 3 si el valor no cae en ningún brazo (el tamaño de la propia
// instrucción: la ejecución sigue detrás).
//
// Un payload malformado se RECHAZA con error y no se ejecuta a medias. Las dos formas no miden lo
// mismo: la packed lleva cabecera de dos palabras (ident, tamaño), la primera clave y n destinos de
// dos palabras (2 + 2 + 2n), y la sparse lleva la cabecera, n claves y n destinos (2 + 4n). Antes se
// validaba solo base+2+n, que deja fuera la primera clave y los destinos: un packed-switch con dos
// brazos declarados y un único par de destinos leía ins[dst+1] fuera del cuerpo.
func (m *maquinaDalvik) saltoDeSwitch(ins []uint16, pc int, compacto bool, valor any) (int, error) {
	if pc+1 >= len(ins) {
		return 0, malformado("código cortado en un switch: la instrucción en la unidad %d no tiene su desplazamiento", pc)
	}
	base := pc + int(int16(ins[pc+1]))
	if base < 0 || base+1 >= len(ins) {
		return 0, malformado("el payload del switch de la unidad %d cae fuera del código de %d palabras", pc, len(ins))
	}
	ident := ins[base]
	nombre := "packed-switch"
	if compacto && ident != 0x0100 {
		return 0, malformado("un packed-switch apunta al payload %#04x y no a 0x0100", ident)
	}
	if !compacto {
		nombre = "sparse-switch"
		if ident != 0x0200 {
			return 0, malformado("un sparse-switch apunta al payload %#04x y no a 0x0200", ident)
		}
	}
	clave, err := aInt32(valor)
	if err != nil {
		return 0, fmt.Errorf("switch: %w", err)
	}
	n := int(ins[base+1])
	necesarias := base + 4 + 2*n
	if !compacto {
		necesarias = base + 2 + 4*n
	}
	if necesarias > len(ins) {
		return 0, malformado("payload de %s truncado: declara %d brazos y necesita %d palabras, el cuerpo tiene %d",
			nombre, n, necesarias, len(ins))
	}
	if compacto {
		primera := int32(uint32(ins[base+2]) | uint32(ins[base+3])<<16)
		indice := int(clave - primera)
		if indice < 0 || indice >= n {
			return 3, nil
		}
		dst := base + 4 + 2*indice
		if dst+1 >= len(ins) {
			return 0, malformado("el destino del brazo %d de un packed-switch cae fuera del cuerpo", indice)
		}
		// los destinos del payload son relativos a la INSTRUCCIÓN del switch, no al payload
		return int(int32(uint32(ins[dst]) | uint32(ins[dst+1])<<16)), nil
	}
	for k := 0; k < n; k++ {
		kpos := base + 2 + 2*k
		claveK := int32(uint32(ins[kpos]) | uint32(ins[kpos+1])<<16)
		if claveK != clave {
			continue
		}
		dpos := base + 2 + 2*n + 2*k
		if dpos+1 >= len(ins) {
			return 0, malformado("el destino del brazo %d de un sparse-switch cae fuera del cuerpo", k)
		}
		return int(int32(uint32(ins[dpos]) | uint32(ins[dpos+1])<<16)), nil
	}
	return 3, nil
}

// rellenaDesdeArrayData ejecuta `fill-array-data`: lee el payload al que apunta la palabra que
// sigue a la instrucción (desplazamiento relativo a la propia instrucción, como en los switches) y
// escribe sus literales en el arreglo del registro. El payload lleva ident 0x0300, ancho de elemento
// (1/2/4/8 bytes), tamaño en 32 bits y los elementos empaquetados en palabras de 16 bits en orden
// little-endian; el ident 0x0100 es de packed-switch y 0x0200 de sparse-switch. Los anchos se
// interpretan según el tipo del arreglo: byte y short con signo, char sin él, float y double como
// bits IEEE y boolean como 0/1. Un payload truncado, con ancho desconocido o más largo que el
// arreglo se rechaza antes de escribir nada, para no dejar el arreglo a medias.
func (m *maquinaDalvik) rellenaDesdeArrayData(ins []uint16, pc int, valor any) error {
	if pc+1 >= len(ins) {
		return malformado("código cortado en un fill-array-data: la instrucción en la unidad %d no tiene su desplazamiento", pc)
	}
	base := pc + int(int16(ins[pc+1]))
	if base < 0 || base+4 > len(ins) {
		return malformado("el payload del fill-array-data de la unidad %d cae fuera del código de %d palabras", pc, len(ins))
	}
	if ins[base] != 0x0300 {
		return malformado("un fill-array-data apunta al payload %#04x y no a 0x0300", ins[base])
	}
	ancho := int(ins[base+1])
	if ancho != 1 && ancho != 2 && ancho != 4 && ancho != 8 {
		return malformado("un fill-array-data declara un ancho de %d bytes, que no es 1, 2, 4 ni 8", ancho)
	}
	n := uint32(ins[base+2]) | uint32(ins[base+3])<<16
	if n > 1<<20 {
		return malformado("un fill-array-data declara %d elementos, por encima del límite de %d", n, 1<<20)
	}
	palabras := (int(n)*ancho + 1) / 2
	if base+4+palabras > len(ins) {
		return malformado("payload de fill-array-data truncado: declara %d elementos de %d bytes y necesita %d palabras, el cuerpo tiene %d",
			n, ancho, palabras, len(ins))
	}
	arr, ok := valor.(*arregloDalvik)
	if !ok || arr == nil {
		return fmt.Errorf("fill-array-data sobre un registro que no es arreglo")
	}
	if int(n) > longitudArregloDalvik(arr) {
		return fmt.Errorf("fill-array-data con %d elementos sobre un arreglo de %d", n, longitudArregloDalvik(arr))
	}
	// Los elementos se empaquetan en palabras: dos bytes por palabra cuando el ancho es 1. Se
	// desempaqueta primero a bytes para que las cuatro anchuras compartan la misma lectura.
	crudos := make([]byte, 2*palabras)
	for i := 0; i < palabras; i++ {
		crudos[2*i] = byte(ins[base+4+i])
		crudos[2*i+1] = byte(ins[base+4+i] >> 8)
	}
	for i := 0; i < int(n); i++ {
		var bits uint64
		for k := 0; k < ancho; k++ {
			bits |= uint64(crudos[i*ancho+k]) << (8 * k)
		}
		if arr.bytes != nil {
			arr.bytes[i] = byte(bits)
		} else {
			arr.datos[i] = valorDeArrayData(arr.tipo, ancho, bits)
		}
	}
	return nil
}

// valorDeArrayData convierte los bits leídos del payload al valor que el intérprete guarda en el
// arreglo, con el mismo tipo que usan `aget` y `aput` para esa clase de arreglo.
func valorDeArrayData(tipo string, ancho int, bits uint64) any {
	switch ancho {
	case 1:
		b := byte(bits)
		if tipo == "[Z" {
			if b != 0 {
				return int32(1)
			}
			return int32(0)
		}
		return int32(int8(b))
	case 2:
		if tipo == "[C" {
			return int32(uint16(bits))
		}
		return int32(int16(uint16(bits)))
	case 4:
		if tipo == "[F" {
			return math.Float32frombits(uint32(bits))
		}
		return int32(uint32(bits))
	case 8:
		if tipo == "[D" {
			return math.Float64frombits(bits)
		}
		return int64(bits)
	}
	return nil
}

// esCadenaDe sube por la jerarquía del dex desde una clase concreta.
func (m *maquinaDalvik) esCadenaDe(clase, tipo string) bool {
	if clase == tipo {
		return true
	}
	return implementaInterfazDex(m.prog, clase, tipo)
}

// esDe responde a `instance-of` siguiendo superclases e interfaces transitivas del dex. La clase
// concreta que un `check-cast` dejó atrás vale también: sin ella el host de AppCompatDelegateImpl,
// castado a LifecycleOwner, no era reconocido como Activity y ensureWindow lanzaba «not been given
// a Window».
func (m *maquinaDalvik) esDe(obj *objetoDalvik, tipo string) bool {
	if obj.claseConcreta != "" && m.esCadenaDe(obj.claseConcreta, tipo) {
		return true
	}
	return m.esCadenaDe(obj.clase, tipo)
}

// --- campos ---------------------------------------------------------------------------------

// resuelveCampoDEX searches declarations rather than the field_ids reference pool.
// A symbolic reference may name a subclass. The declaring owner is the slot owner;
// interface declarations precede the superclass (JVMS 5.4.3.2). Never skip a matching
// declaration merely because its storage category differs from the instruction.
// Framework classes absent from the DEX remain on the existing framework path.
func (m *maquinaDalvik) resuelveCampoDEX(f dexField, estatico bool) (dexField, error) {
	if m == nil || m.prog == nil {
		return f, nil
	}
	vistos := map[string]bool{}
	var busca func(string) (dexField, bool, bool)
	busca = func(owner string) (dexField, bool, bool) {
		if owner == "" || vistos[owner] {
			return dexField{}, false, false
		}
		vistos[owner] = true
		// Public/protected framework fields with known declaring owners.
		if (owner == "Landroid/database/Observable;" || owner == "Landroid/database/DataSetObservable;") && f.name == "mObservers" && f.typeOf == "Ljava/util/ArrayList;" {
			d := f
			d.owner = "Landroid/database/Observable;"
			return d, false, true
		}
		if (owner == windowParamsD17 || owner == "Landroid/view/ViewGroup$LayoutParams;" || owner == "Landroid/view/ViewGroup$MarginLayoutParams;" || owner == "Landroid/widget/LinearLayout$LayoutParams;" || owner == "Landroid/widget/FrameLayout$LayoutParams;" || owner == "Landroid/widget/RelativeLayout$LayoutParams;") && (f.name == "width" || f.name == "height") && f.typeOf == "I" {
			d := f
			d.owner = "Landroid/view/ViewGroup$LayoutParams;"
			return d, false, true
		}
		cl := m.prog.clases[owner]
		if cl == nil {
			return dexField{}, false, false
		}
		if declarado, ok := cl.camposDeclarados[f.name]; ok && declarado.typeOf == f.typeOf {
			return declarado, cl.camposEstaticos[f.name], true
		}
		for _, i := range cl.interfaces {
			if d, e, ok := busca(i); ok {
				return d, e, true
			}
		}
		return busca(cl.super)
	}
	if d, e, ok := busca(f.owner); ok {
		if e != estatico {
			return f, nuevaExcepcion("Ljava/lang/IncompatibleClassChangeError;", "%s.%s: static/instance mismatch", d.owner, d.name)
		}
		return d, nil
	}
	return f, nil
}

func (m *maquinaDalvik) leeCampo(d *dexFile, idx uint32, receptor any, estatico bool) (any, error) {
	if d == nil {
		d = m.prog.dex
	}
	if int(idx) >= len(d.fields) {
		return nil, fmt.Errorf("campo %d fuera de field_ids", idx)
	}
	f, err := m.resuelveCampoDEX(d.fields[idx], estatico)
	if err != nil {
		return nil, err
	}
	if estatico {
		return m.leeEstatico(f)
	}
	if receptor == nil {
		return nil, fmt.Errorf("se leyó el campo %s.%s de un objeto nulo", claseCorta(f.owner), f.name)
	}
	obj, ok := receptor.(*objetoDalvik)
	if !ok {
		return valorCero(f.typeOf), nil
	}
	if v, ok := obj.campos[claveCampo(f)]; ok {
		return v, nil
	}
	// ContentFrameLayout.h es su Rect de padding. La vista previa puede recibir este contenedor
	// desde la inflación de AppCompat sin ejecutar el constructor Java de la vista; en Android el
	// constructor lo crea siempre antes de que se aplique el padding.
	if f.owner == "Landroidx/appcompat/widget/ContentFrameLayout;" && f.name == "h" &&
		f.typeOf == "Landroid/graphics/Rect;" {
		rect := &objetoDalvik{clase: f.typeOf, campos: map[string]any{}}
		obj.campos[claveCampo(f)] = rect
		m.avisa("aproximación: ContentFrameLayout recibió su Rect de padding vacío de la construcción del framework")
		return rect, nil
	}
	// Un arranque en frío no trae estado guardado, pero AndroidX llama a `performRestore(null)`
	// antes de dejar consumir el registry: eso pone `isRestored` a verdadero con un Bundle vacío.
	// La vista previa no ejecuta `performRestore`, así que sin sembrar este campo el primer
	// `consumeRestoredStateForKey` lanzaba el IllegalStateException de «only after CREATED».
	// Se siembra en la instancia: si el dex escribiera otra cosa después, ganaría su escritura.
	if f.owner == "Landroidx/savedstate/internal/SavedStateRegistryImpl;" && f.name == "isRestored" {
		if obj.campos == nil {
			obj.campos = map[string]any{}
		}
		obj.campos[claveCampo(f)] = int32(1)
		return int32(1), nil
	}
	// Si el dex no materializó el `buffer` de un TrieNode (el nodo venía de una conversión de
	// tipo y solo traía sus otras dos palabras), no se inventa un arreglo: se siembra con el
	// que el propio dex entregó a reset en este recorrido.
	if f.name == "buffer" && strings.Contains(f.owner, "TrieNode") && m.bufferDeReset != nil {
		if obj.campos == nil {
			obj.campos = map[string]any{}
		}
		obj.campos[claveCampo(f)] = m.bufferDeReset
		return m.bufferDeReset, nil
	}
	return valorCero(f.typeOf), nil
}

// inicializaClase ejecuta el `<clinit>` de una clase la primera vez que se toca uno de sus
// estáticos. En Dalvik el virtual machine lo hace al inicializar la clase; aquí no hay carga de
// clase y, sin esto, los campos que el `<clinit>` llena se leen a cero: `ScatterMapKt.EmptyGroup`
// y `ContainerHelpersKt.EMPTY_OBJECTS` quedan nulos y `aget` sobre ellos tumba la app. El estado
// se marca antes de ejecutar para que una lectura dentro del propio `<clinit>` no vuelva a entrar.
func (m *maquinaDalvik) inicializaClase(cl *claseDalvik) {
	if err := m.inicializaClaseConError(cl); err != nil {
		// Un `<clinit>` puede llamar a framework que el intérprete no emula. Se avisa y se sigue con
		// lo que el cuerpo haya dejado escrito: inventar el valor del campo sería peor que leerlo
		// a cero, y repetir la ejecución en cada lectura no acercaría al estado real.
		m.avisa("el <clinit> de %s falló: %v; se sigue con los estáticos que dejó",
			claseCorta(cl.nombre), err)
	}
}

// inicializaClaseConError comparte la ejecución y el estado del <clinit> con inicializaClase, pero
// devuelve su fallo al llamador. ServiceLoader necesita abortar la creación de un proveedor cuyo
// inicializador falló; el resto del preview conserva su política de aviso y continuación.
func (m *maquinaDalvik) inicializaClaseConError(cl *claseDalvik) error {
	if cl == nil {
		return nil
	}
	if cl.clinitEstado == 3 {
		return m.exponePrimerErrorDeInicializacion(cl)
	}
	if cl.clinitEstado == 4 {
		return errorDeClaseNoInicializable(cl)
	}
	if cl.clinitEstado != 0 {
		return nil
	}
	met := cl.metodos["<clinit>()V"]
	if met == nil || met.item == nil {
		cl.clinitEstado = 2
		return nil
	}
	cl.clinitEstado = 1
	_, err := m.ejecutaCuerpo(cl.nombre, met, nil, nil)
	if err != nil {
		cl.clinitError = err
		cl.clinitEstado = 3
		return m.exponePrimerErrorDeInicializacion(cl)
	}
	cl.clinitEstado = 2
	return nil
}

func (m *maquinaDalvik) exponePrimerErrorDeInicializacion(cl *claseDalvik) error {
	if cl == nil {
		return nil
	}
	err := m.errorDeInicializador(cl.clinitError)
	cl.clinitError = err
	cl.clinitEstado = 4
	return err
}

func errorDeClaseNoInicializable(cl *claseDalvik) error {
	nombre := "<desconocida>"
	if cl != nil {
		nombre = claseCorta(cl.nombre)
	}
	ex := nuevaExcepcion("Ljava/lang/NoClassDefFoundError;", "Could not initialize class %s", nombre)
	if causa := excepcionDe(cl.clinitError); causa != nil && causa.objeto != nil {
		ex.objeto.campos["Ljava/lang/Throwable;.cause"] = causa.objeto
	}
	return ex
}

// inicializaProveedorConJerarquia aplica el orden de inicialización de Java para un proveedor:
// primero su superclase, luego las superinterfaces que declaran métodos default y al final la clase.
// Se limita a la ruta de ServiceLoader; el resto del preview conserva su política histórica de
// aviso y continuación para inicializadores del framework que no puede ejecutar.
func (m *maquinaDalvik) inicializaProveedorConJerarquia(proveedor *claseDalvik) error {
	if m == nil || m.prog == nil || proveedor == nil {
		return nil
	}
	clasesVistas := map[string]bool{}
	interfacesVistas := map[string]bool{}
	var iniciaClase func(*claseDalvik) error
	var iniciaInterfaz func(string) error
	marcaFallida := func(cl *claseDalvik, err error) error {
		if cl.clinitEstado == 0 {
			cl.clinitEstado = 3
			cl.clinitError = err
		}
		return m.inicializaClaseConError(cl)
	}
	iniciaInterfaz = func(nombre string) error {
		if interfacesVistas[nombre] {
			return nil
		}
		interfacesVistas[nombre] = true
		cl := m.prog.clases[nombre]
		if cl == nil || cl.acceso&0x0200 == 0 {
			return nil
		}
		for _, padre := range cl.interfaces {
			if err := iniciaInterfaz(padre); err != nil {
				return err
			}
		}
		for _, met := range cl.metodos {
			if met != nil && met.item != nil && met.nombre != "<clinit>" && met.nombre != "<init>" &&
				met.acceso&0x0001 != 0 && met.acceso&(0x0002|0x0008|0x0400) == 0 {
				return m.inicializaClaseConError(cl)
			}
		}
		return nil
	}
	iniciaClase = func(cl *claseDalvik) error {
		if cl == nil || clasesVistas[cl.nombre] {
			return nil
		}
		clasesVistas[cl.nombre] = true
		if cl.clinitEstado != 0 {
			return m.inicializaClaseConError(cl)
		}
		if padre := m.prog.clases[cl.super]; padre != nil {
			if err := iniciaClase(padre); err != nil {
				return marcaFallida(cl, err)
			}
		}
		for _, interfaz := range cl.interfaces {
			if err := iniciaInterfaz(interfaz); err != nil {
				return marcaFallida(cl, err)
			}
		}
		if err := m.inicializaClaseConError(cl); err != nil {
			return err
		}
		return nil
	}
	return iniciaClase(proveedor)
}

// errorDeInicializador aplica la conversión de la JVM: un fallo de <clinit> que no sea ya un Error
// se expone como ExceptionInInitializerError y conserva la excepción original como causa.
func (m *maquinaDalvik) errorDeInicializador(err error) error {
	ex := excepcionDe(err)
	if ex == nil || m.tipoAcepta("Ljava/lang/Error;", ex.tipo) {
		return err
	}
	envoltorio := nuevaExcepcion("Ljava/lang/ExceptionInInitializerError;", "%s", ex.Error())
	if ex.objeto != nil {
		envoltorio.objeto.campos["Ljava/lang/Throwable;.cause"] = ex.objeto
	}
	return envoltorio
}

func (m *maquinaDalvik) leeEstatico(f dexField) (any, error) {
	if f.name == "TYPE" && f.typeOf == "Ljava/lang/Class;" {
		if desc, ok := map[string]string{"Ljava/lang/Boolean;": "Z", "Ljava/lang/Byte;": "B", "Ljava/lang/Character;": "C", "Ljava/lang/Short;": "S", "Ljava/lang/Integer;": "I", "Ljava/lang/Long;": "J", "Ljava/lang/Float;": "F", "Ljava/lang/Double;": "D", "Ljava/lang/Void;": "V"}[f.owner]; ok {
			return m.clasePrimitiva(desc), nil
		}
	}

	if f.owner == "Ljava/nio/charset/StandardCharsets;" && f.name == "UTF_8" && f.typeOf == "Ljava/nio/charset/Charset;" {
		if m.charsetUTF8 == nil {
			m.charsetUTF8 = &objetoDalvik{clase: f.typeOf, campos: map[string]any{"charset.name": "UTF-8"}}
		}
		return m.charsetUTF8, nil
	}

	// Environment expone estos nombres de directorio del framework Android, no rutas del host.
	if f.owner == "Landroid/os/Environment;" && f.typeOf == "Ljava/lang/String;" {
		if valor, ok := map[string]string{"DIRECTORY_MUSIC": "Music", "DIRECTORY_PODCASTS": "Podcasts", "DIRECTORY_RINGTONES": "Ringtones", "DIRECTORY_ALARMS": "Alarms", "DIRECTORY_NOTIFICATIONS": "Notifications", "DIRECTORY_PICTURES": "Pictures", "DIRECTORY_MOVIES": "Movies", "DIRECTORY_DOWNLOADS": "Download", "DIRECTORY_DCIM": "DCIM", "DIRECTORY_DOCUMENTS": "Documents", "DIRECTORY_AUDIOBOOKS": "Audiobooks", "DIRECTORY_SCREENSHOTS": "Screenshots", "DIRECTORY_RECORDINGS": "Recordings", "MEDIA_MOUNTED": "mounted", "MEDIA_MOUNTED_READ_ONLY": "mounted_ro", "MEDIA_REMOVED": "removed", "MEDIA_UNKNOWN": "unknown", "MEDIA_UNMOUNTED": "unmounted", "MEDIA_CHECKING": "checking", "MEDIA_NOFS": "nofs", "MEDIA_SHARED": "shared", "MEDIA_BAD_REMOVAL": "bad_removal", "MEDIA_UNMOUNTABLE": "unmountable", "MEDIA_EJECTING": "ejecting"}[f.name]; ok {
			return cadenaObjeto(valor), nil
		}
	}

	// android.system.OsConstants es parte del framework y no aparece en el DEX de la app. Las
	// apps que implementan stat(2) en Java suelen copiar estos valores a sus constantes propias
	// desde <clinit>; devolver cero para el framework convertía directorios y archivos en tipos
	// indistinguibles. Son los valores Linux/arm64 del Android invitado que modela este preview.
	if f.owner == "Landroid/system/OsConstants;" {
		if valor, ok := constanteOsAndroid(f.name); ok {
			return int32(valor), nil
		}
	}
	if f.owner == "Ljava/util/concurrent/TimeUnit;" {
		if unidad := m.timeUnitSintetico(f.name); unidad != nil {
			return unidad, nil
		}
	}
	// `System.out` y `System.err` son el destino de println; se representan como el flujo que son
	if f.owner == "Ljava/lang/System;" && (f.name == "out" || f.name == "err") {
		return &objetoDalvik{clase: "Ljava/io/PrintStream;", campos: map[string]any{}}, nil
	}
	// `Boolean.FALSE`/`TRUE` son constantes boxeadas del framework, no un cero de referencia. Sin
	// esto el acumulador de `CoroutineContext.fold` llegaba nulo al `booleanValue()` de la lambda y
	// cortaba la ejecución en el guardián de receptor nulo. Se entrega el mismo objeto que el stub
	// `Boolean.valueOf` construye, con el bit que dice el nombre del campo.
	if f.owner == "Ljava/lang/Boolean;" && (f.name == "FALSE" || f.name == "TRUE") {
		return &objetoDalvik{clase: "Ljava/lang/Boolean;", campos: map[string]any{
			"Ljava/lang/Boolean;.value": boolAInt(f.name == "TRUE"),
		}}, nil
	}
	// Build pertenece al framework del Android invitado, no al DEX de la app. Sus valores forman
	// un perfil coherente con el ABI que ejecuta el guest ARM64 y no se leen del host.
	if f.owner == "Landroid/os/Build$VERSION;" {
		switch f.name {
		case "SDK_INT":
			return int32(m.nivelAPIDelSistema()), nil
		case "CODENAME":
			return cadenaObjeto("REL"), nil
		case "RELEASE":
			return cadenaObjeto(versionAndroidDelNivelAPI(m.nivelAPIDelSistema())), nil
		case "INCREMENTAL":
			return cadenaObjeto("apkc-virtual"), nil
		}
	}
	if f.owner == "Landroid/os/Build;" {
		switch f.name {
		case "SUPPORTED_ABIS", "SUPPORTED_64_BIT_ABIS":
			return &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{cadenaObjeto("arm64-v8a")}}, nil
		case "SUPPORTED_32_BIT_ABIS":
			return &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}, nil
		case "ID":
			return cadenaObjeto("APKC-VIRTUAL"), nil
		case "DISPLAY":
			return cadenaObjeto("APKC Android 15"), nil
		case "MANUFACTURER", "BRAND":
			return cadenaObjeto("APKC"), nil
		case "MODEL":
			return cadenaObjeto("APKC Virtual Device"), nil
		case "PRODUCT", "DEVICE":
			return cadenaObjeto("apkc_arm64"), nil
		case "BOARD":
			return cadenaObjeto("apkc"), nil
		case "HARDWARE":
			return cadenaObjeto("apkc"), nil
		case "CPU_ABI":
			return cadenaObjeto("arm64-v8a"), nil
		case "CPU_ABI2":
			return cadenaObjeto(""), nil
		case "TYPE":
			return cadenaObjeto("userdebug"), nil
		case "TAGS":
			return cadenaObjeto("test-keys"), nil
		}
	}
	if cl, ok := m.prog.clases[f.owner]; ok {
		clave := claveCampo(f)
		if v, hay := cl.estaticos[clave]; hay && cl.clinitEstado == 0 {
			inicial, conocido := cl.estaticosIniciales[clave]
			if !conocido || !reflect.DeepEqual(v, inicial) {
				// la sesión ya movió este estático: la clase está inicializada y el `<clinit>` no
				// puede devolverlo al valor con el que salió del dex.
				cl.clinitEstado = 2
			}
		}
		if err := m.inicializaParaAccesoEstatico(cl); err != nil {
			if exception := excepcionDe(err); exception != nil {
				if exception.tipo == "Ljava/lang/NoClassDefFoundError;" && exception.objeto != nil &&
					exception.objeto.campos["Ljava/lang/Throwable;.cause"] == nil {
					// Clases cuya primera inicialización terminó en un fallo interno no Java no tienen
					// Throwable que el modelo pueda re-lanzar. Mantén el fallback histórico del preview
					// en ese caso; una causa Java real siempre conserva el NCDFE y su cadena.
					m.avisa("el <clinit> de %s falló antes de producir una excepción Java; se conserva la vista previa",
						claseCorta(cl.nombre))
				} else {
					return nil, err
				}
			} else {
				// Un inicializador puede alcanzar una API/framework que esta vista previa aún no modela.
				// Se conserva su política tolerante para errores del intérprete sin objeto Java; los
				// Throwable reales sí recorren la tabla catch y la cadena EIIE/NCDFE.
				m.avisa("el <clinit> de %s falló: %v; se sigue con los estáticos que dejó",
					claseCorta(cl.nombre), err)
			}
		}
		// un valor guardado a nil no es un valor: es lo que deja un `<clinit>` que no corrió o que
		// asignó el cero del tipo. No debe ganarle al modelo de abajo.
		if v, ok := cl.estaticos[clave]; ok && v != nil {
			return v, nil
		}
	}
	// Termux comprueba dos listas estáticas de nombres de propiedades con `Set.contains`. Su
	// `<clinit>` no corre en la vista previa, así que el campo llegaba como null y el intérprete
	// abortaba. Se entrega un conjunto vacío NO nulo y se avisa de la aproximación: no se inventa
	// ninguna clave, solo se evita el receptor nulo. Si la clase ya guardó el campo, gana lo que
	// ella escribió (la comprobación de arriba).
	if f.owner == "Lcom/termux/shared/settings/properties/TermuxPropertyConstants;" &&
		(f.name == "TERMUX_DEFAULT_FALSE_BOOLEAN_BEHAVIOUR_PROPERTIES_LIST" ||
			f.name == "TERMUX_DEFAULT_TRUE_BOOLEAN_BEHAVIOUR_PROPERTIES_LIST") {
		m.avisa("aproximación-estática: %s.%s es un conjunto vacío no nulo, sin claves inventadas",
			claseCorta(f.owner), f.name)
		conjunto := &objetoDalvik{clase: "Ljava/util/Set;", campos: map[string]any{}, conjunto: []any{}}
		if cl, ok := m.prog.clases[f.owner]; ok {
			cl.estaticos[claveCampo(f)] = conjunto
		}
		return conjunto, nil
	}
	// Termux recorre `MAP_SESSION_SHORTCUTS` con `ImmutableBiMap.entrySet()`. Sin `<clinit>` el
	// campo llega null y el intérprete aborta. Se entrega un mapa no nulo cuyas claves son solo los
	// literales del dex que el escritor del `<clinit>` puso en el builder (medido en classes6.dex);
	// una clave que no aparezca en el programa no se modela.
	if f.owner == "Lcom/termux/shared/settings/properties/TermuxPropertyConstants;" &&
		f.name == "MAP_SESSION_SHORTCUTS" {
		literales := []struct {
			clave string
			valor int32
		}{
			{"shortcut.create-session", 1},
			{"shortcut.next-session", 2},
			{"shortcut.previous-session", 3},
			{"shortcut.rename-session", 4},
		}
		datos := map[string]any{}
		for _, par := range literales {
			if m.claveEnDex(par.clave) {
				datos[par.clave] = par.valor
			}
		}
		m.avisa("aproximación-estática: %s.%s es un mapa no nulo con %d claves del dex, sin contenido inventado",
			claseCorta(f.owner), f.name, len(datos))
		mapa := &objetoDalvik{clase: "Lcom/google/common/collect/ImmutableBiMap;",
			campos: map[string]any{"mapa.datos": datos}}
		if cl, ok := m.prog.clases[f.owner]; ok {
			cl.estaticos[claveCampo(f)] = mapa
		}
		return mapa, nil
	}
	return valorCero(f.typeOf), nil
}

// constanteOsAndroid modela las constantes POSIX expuestas por android.system.OsConstants en el
// ABI Android arm64. Mantener la tabla en un solo sitio evita que <clinit> de una biblioteca
// copie ceros silenciosamente a sus constantes de modo, permisos, errno o apertura de archivos.
func constanteOsAndroid(nombre string) (int32, bool) {
	valor, ok := constantesOsAndroidArm64[nombre]
	return valor, ok
}

var constantesOsAndroidArm64 = map[string]int32{
	"EACCES": 13, "EAGAIN": 11, "EEXIST": 17, "EINVAL": 22,
	"EISDIR": 21, "ELOOP": 40, "EMFILE": 24, "ENODATA": 61,
	"ENOENT": 2, "ENOSPC": 28, "ENOSYS": 38, "ENOTDIR": 20,
	"ENOTEMPTY": 39, "ERANGE": 34, "EROFS": 30, "EXDEV": 18,
	"F_OK": 0, "R_OK": 4, "W_OK": 2, "X_OK": 1,
	"O_RDONLY": 0, "O_WRONLY": 1, "O_RDWR": 2, "O_APPEND": 0x400,
	"O_CREAT": 0x40, "O_DSYNC": 0x1000, "O_EXCL": 0x80,
	"O_NOFOLLOW": 0x20000, "O_SYNC": 0x101000, "O_TRUNC": 0x200,
	"S_IFBLK": 0x6000, "S_IFCHR": 0x2000, "S_IFDIR": 0x4000,
	"S_IFIFO": 0x1000, "S_IFLNK": 0xa000, "S_IFMT": 0xf000,
	"S_IFREG": 0x8000, "S_IRGRP": 0x20, "S_IROTH": 0x4,
	"S_IRUSR": 0x100, "S_IWGRP": 0x10, "S_IWOTH": 0x2,
	"S_IWUSR": 0x80, "S_IXGRP": 0x8, "S_IXOTH": 0x1,
	"S_IXUSR": 0x40, "SIGKILL": 9, "_SC_PAGESIZE": 30,
}

// bloqueApuntaAlReceptor reconoce el bloque de un envoltorio que delega en el lambda que lo recibe.
// Compara solo identidades: el dex puede capturar el receptor en un campo `f$N` del bloque, no solo
// en uno que acabe en `$content` (medido: `f$2` cerraba un ciclo de `invoke` hasta la guardia de
// profundidad). Rechazar esa escritura conserva el primer bloque, que es el cuerpo real. No mira
// clases concretas ni cadenas de la aplicación.
func bloqueApuntaAlReceptor(receptor *objetoDalvik, bloque any) bool {
	nuevo, ok := bloque.(*objetoDalvik)
	if !ok || nuevo == nil {
		return false
	}
	if nuevo == receptor {
		return true
	}
	for _, v := range nuevo.campos {
		if v == any(receptor) {
			return true
		}
	}
	return false
}

func (m *maquinaDalvik) escribeCampo(d *dexFile, idx uint32, receptor any, v any, estatico bool) error {
	if d == nil {
		d = m.prog.dex
	}
	if int(idx) >= len(d.fields) {
		return fmt.Errorf("campo %d fuera de field_ids", idx)
	}
	f, err := m.resuelveCampoDEX(d.fields[idx], estatico)
	if err != nil {
		return err
	}
	if estatico {
		cl, ok := m.prog.clases[f.owner]
		if !ok {
			m.avisa("se escribió el estático %s.%s sin cargar su clase", claseCorta(f.owner), f.name)
			return nil
		}
		if err := m.inicializaParaAccesoEstatico(cl); err != nil {
			return err
		}
		if cl.estaticos == nil {
			cl.estaticos = map[string]any{}
		}
		cl.estaticos[claveCampo(f)] = v
		return nil
	}
	if receptor == nil {
		return fmt.Errorf("se escribió el campo %s.%s en un objeto nulo", claseCorta(f.owner), f.name)
	}
	obj, ok := receptor.(*objetoDalvik)
	if !ok {
		return fmt.Errorf("se escribió el campo %s sobre un registro que no es objeto", f.name)
	}
	// reset entrega el arreglo al iterador: se guarda para sembrar un `buffer` que el dex
	// no haya materializado en otro nodo del mismo recorrido.
	if f.name == "buffer" && strings.Contains(f.owner, "/TrieNodeBaseIterator;") {
		if arr, ok := v.(*arregloDalvik); ok && arr != nil {
			m.bufferDeReset = arr
		}
	}
	// Un `update` del lambda recordado puede entregar un envoltorio cuyo contenido vuelve a ser
	// el propio lambda (medido con dos objetos que apuntaban al mismo receptor), o puede venir de
	// otro sitio que compartía el slot y sustituir el bloque real por uno que vuelve a invocarlo
	// (medido como ciclo a 512 de profundidad). El primer bloque que el dex guarda es el cuerpo;
	// rechazar el que apunta al receptor mantiene el despacho acotado sin mirar nombres de la APK
	// ni texto inventado.
	if f.name == "_block" && bloqueApuntaAlReceptor(obj, v) {
		return nil
	}
	obj.campos[claveCampo(f)] = v
	return nil
}

// --- actualizadores atómicos ----------------------------------------------------------------

// claveAtomica devuelve la clave con la que el intérprete guarda el campo alcanzado por un
// actualizador. Un `iget-object` del dex lee con `f.owner + "." + f.name`, así que esa es la clave
// canónica: `newUpdater` puede recibir una clase distinta de la dueña real del campo
// (`act.clase != f.owner`) y escribir con la clave del updater dejaría al iget leyendo el cero.
// Si el dex ya escribió el campo, gana la clave que usó `escribeCampo`; si no, se resuelve el field
// por nombre y tipo entre los dex del programa, prefiriendo el dueño que esté en la jerarquía del
// objeto. Así lo que escribe `compareAndSet` es exactamente lo que lee después un `iget-object`.
func (m *maquinaDalvik) claveAtomica(objetivo *objetoDalvik, act *actualizadorAtomico) string {
	clave := act.clase + "." + act.campo
	jerarquia := m.jerarquiaDelDex(objetivo.clase)
	porDex := ""
	for _, d := range dexesDelPrograma(m.prog) {
		for _, f := range d.fields {
			if f.name != act.campo || (act.tipo != "" && f.typeOf != act.tipo) {
				continue
			}
			enJerarquia := false
			for _, c := range jerarquia {
				if c == f.owner {
					enJerarquia = true
					break
				}
			}
			if enJerarquia {
				return claveCampo(f)
			}
			if porDex == "" {
				porDex = claveCampo(f)
			}
		}
	}
	if porDex != "" {
		if _, hay := objetivo.campos[porDex]; hay {
			return porDex
		}
	}
	if _, hay := objetivo.campos[clave]; hay {
		return clave
	}
	for _, c := range jerarquia {
		k := c + "." + act.campo
		if _, hay := objetivo.campos[k]; hay {
			return k
		}
	}
	if porDex != "" {
		return porDex
	}
	return clave
}

// valorAtomico lee el campo del objeto al que apunta el actualizador. Un campo nunca escrito es
// nulo, no el cero del tipo declarado en `newUpdater`: `valorCero` dejaría un int32 en un campo de
// referencia y un `aget` posterior del dex abortaría con «no es arreglo». Tampoco se pasa por
// `leeCampo`, que daría el error genérico de objeto nulo si el receptor aún no está enlazado.
func (m *maquinaDalvik) valorAtomico(objetivo *objetoDalvik, act *actualizadorAtomico) any {
	if objetivo == nil || act == nil || act.campo == "" || act.clase == "" {
		return nil
	}
	if v, hay := objetivo.campos[m.claveAtomica(objetivo, act)]; hay {
		return v
	}
	// Los campos primitivos nacen en cero aunque ningún opcode los haya escrito. Una referencia
	// atómica sin valor inicial, en cambio, sí es null.
	if act.tipo == "I" || act.tipo == "J" {
		return valorCero(act.tipo)
	}
	return nil
}

// guardaAtomico escribe el campo del objeto al que apunta el actualizador, en la misma clave que
// `leeCampo` usaría para un `iget-object` del dex.
func (m *maquinaDalvik) guardaAtomico(objetivo *objetoDalvik, act *actualizadorAtomico, valor any) {
	if objetivo == nil || act == nil || act.campo == "" || act.clase == "" {
		return
	}
	if objetivo.campos == nil {
		objetivo.campos = map[string]any{}
	}
	objetivo.campos[m.claveAtomica(objetivo, act)] = valor
}

// igualesAtomico es la comparación de un `compareAndSet`: referencias por identidad y cadenas por
// contenido, como el `==` de Dalvik; los valores primitivos se comparan por su valor.
func igualesAtomico(a, b any) bool {
	if esReferencia(a) || esReferencia(b) {
		return igualesDalvik(a, b)
	}
	return reflect.DeepEqual(a, b)
}

// retornoDeProto lee el descriptor de retorno de una firma Dalvik ya compuesta `(args)retorno`.
func retornoDeProto(proto string) string {
	if i := strings.LastIndexByte(proto, ')'); i >= 0 {
		return proto[i+1:]
	}
	return ""
}

// intentaMatematica modela las funciones puras de `java.lang.Math` y `StrictMath` para cualquier
// APK. La aritmética estándar no depende de Compose ni del perfil del dispositivo.
func (m *maquinaDalvik) intentaMatematica(candidatos []string, nombre, proto string, vals []any) (any, bool, error) {
	esMath := false
	for _, c := range candidatos {
		if strings.HasSuffix(c, "Ljava/lang/Math;") || strings.HasSuffix(c, "Ljava/lang/StrictMath;") {
			esMath = true
			break
		}
	}
	if !esMath {
		return nil, false, nil
	}
	ps := camposDelProto(proto)
	ret := retornoDeProto(proto)
	// Math.round no depende de Compose ni de ningún estado del dispositivo. En Java los NaN se
	// convierten a cero y la conversión satura en los extremos del tipo; la conversión Go directa
	// de un float fuera de rango no ofrece ese contrato.
	if nombre == "round" && len(vals) == 1 {
		switch proto {
		case "(F)I":
			valor, err := aFloat32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return javaMathRoundFloat32(valor), true, nil
		case "(D)J":
			valor, err := aFloat64(vals[0])
			if err != nil {
				return nil, true, err
			}
			return javaMathRoundFloat64(valor), true, nil
		}
	}
	// El descriptor distingue una constante int/long de los bits IEEE de float/double.
	if len(vals) != len(ps) {
		return nil, false, nil
	}
	numeros := make([]float64, len(vals))
	for i, tipo := range ps {
		switch tipo {
		case "F":
			v, err := aFloat32(vals[i])
			if err != nil {
				return nil, true, err
			}
			numeros[i] = float64(v)
		case "D":
			v, err := aFloat64(vals[i])
			if err != nil {
				return nil, true, err
			}
			numeros[i] = v
		case "I":
			v, err := aInt32(vals[i])
			if err != nil {
				return nil, true, err
			}
			numeros[i] = float64(v)
		case "J":
			v, err := aInt64(vals[i])
			if err != nil {
				return nil, true, err
			}
			numeros[i] = float64(v)
		default:
			return nil, false, nil
		}
	}
	num := func(i int) float64 { return numeros[i] }
	unarias := map[string]func(float64) float64{
		"sqrt": math.Sqrt, "cbrt": math.Cbrt, "exp": math.Exp, "expm1": math.Expm1,
		"log": math.Log, "log10": math.Log10, "log1p": math.Log1p,
		"sin": math.Sin, "cos": math.Cos, "tan": math.Tan,
		"asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
		"floor": math.Floor, "ceil": math.Ceil, "rint": math.RoundToEven,
		"toRadians": func(x float64) float64 { return x * math.Pi / 180 },
		"toDegrees": func(x float64) float64 { return x * 180 / math.Pi },
	}
	if fn, hay := unarias[nombre]; hay && ret == "D" && len(ps) >= 1 && ps[0] == "D" {
		return fn(num(0)), true, nil
	}
	switch nombre {
	case "pow":
		if ret == "D" && len(ps) >= 2 && ps[0] == "D" && ps[1] == "D" {
			return math.Pow(num(0), num(1)), true, nil
		}
	case "atan2", "hypot", "copySign":
		if ret == "D" && len(ps) >= 2 {
			switch nombre {
			case "atan2":
				return math.Atan2(num(0), num(1)), true, nil
			case "hypot":
				return math.Hypot(num(0), num(1)), true, nil
			default:
				return math.Copysign(num(0), num(1)), true, nil
			}
		}
	case "scalb":
		if ret == "D" && len(ps) >= 2 {
			return math.Ldexp(num(0), int(num(1))), true, nil
		}
	case "abs":
		if len(vals) != 1 {
			return nil, false, nil
		}
		switch ret {
		case "D":
			return math.Abs(num(0)), true, nil
		case "F":
			return float32(math.Abs(num(0))), true, nil
		case "I":
			if v, ok := vals[0].(int32); ok && v < 0 {
				return -v, true, nil
			}
			return vals[0], true, nil
		case "J":
			if v, ok := vals[0].(int64); ok && v < 0 {
				return -v, true, nil
			}
			return vals[0], true, nil
		}
	case "min", "max":
		if len(ps) >= 2 {
			switch ret {
			case "D":
				if nombre == "min" {
					return javaMinMax(num(0), num(1), false), true, nil
				}
				return javaMinMax(num(0), num(1), true), true, nil
			case "F":
				a, b := num(0), num(1)
				if nombre == "min" {
					return float32(javaMinMax(a, b, false)), true, nil
				}
				return float32(javaMinMax(a, b, true)), true, nil
			case "I":
				a, _ := vals[0].(int32)
				b, _ := vals[1].(int32)
				if (nombre == "min" && a < b) || (nombre == "max" && a > b) {
					return a, true, nil
				}
				return b, true, nil
			case "J":
				a, _ := vals[0].(int64)
				b, _ := vals[1].(int64)
				if (nombre == "min" && a < b) || (nombre == "max" && a > b) {
					return a, true, nil
				}
				return b, true, nil
			}
		}
	case "round":
		if len(ps) >= 1 {
			r := math.Floor(num(0) + 0.5)
			if ps[0] == "F" {
				return int32(r), true, nil
			}
			return int64(r), true, nil
		}
	case "floorDiv":
		if ret == "I" && len(ps) >= 2 && ps[0] == "I" {
			a, _ := vals[0].(int32)
			b, _ := vals[1].(int32)
			if b == 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
			}
			q := a / b
			if b != 0 && a%b != 0 && (a < 0) != (b < 0) {
				q--
			}
			return q, true, nil
		}
	case "floorMod":
		if ret == "I" && len(ps) >= 2 && ps[0] == "I" {
			a, _ := vals[0].(int32)
			b, _ := vals[1].(int32)
			if b == 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
			}
			r := a % b
			if b != 0 && r != 0 && (a < 0) != (b < 0) {
				r += b
			}
			return r, true, nil
		}
	}
	return nil, false, nil
}

// Java prioriza NaN incluso si el otro operando es infinito; Go Min/Max no.
func javaMinMax(a, b float64, max bool) float64 {
	if math.IsNaN(a) {
		return a
	}
	if math.IsNaN(b) {
		return b
	}
	if max {
		return math.Max(a, b)
	}
	return math.Min(a, b)
}

// JLS: truncamiento hacia cero, NaN a cero, saturación en ambos extremos.
func javaFloatToInt(v float64) int32 {
	if math.IsNaN(v) {
		return 0
	}
	if v >= 0x1p31 {
		return math.MaxInt32
	}
	if v <= -0x1p31 {
		return math.MinInt32
	}
	return int32(v)
}
func javaFloatToLong(v float64) int64 {
	if math.IsNaN(v) {
		return 0
	}
	if v >= 0x1p63 {
		return math.MaxInt64
	}
	if v <= -0x1p63 {
		return math.MinInt64
	}
	return int64(v)
}

// Comparar la fracción evita el redondeo adicional de x+0.5 cerca de medio y de enteros grandes.
func javaRound(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	if math.Abs(v) >= 0x1p52 {
		return v
	}
	// La resta exacta para positivos y negativos cerca de medio evita perder el bit de redondeo.
	i, f := math.Modf(v)
	if f >= 0.5 {
		return i + 1
	}
	if f < -0.5 {
		return i - 1
	}
	return i
}
func javaMathRoundFloat32(v float32) int32 { return javaFloatToInt(javaRound(float64(v))) }
func javaMathRoundFloat64(v float64) int64 { return javaFloatToLong(javaRound(v)) }

// intentaAtomico modela la familia `java.util.concurrent.atomic` sin nombrar ninguna aplicación.
// `AtomicReferenceFieldUpdater` no guarda el valor: enlaza un campo de un objeto Dalvik; y
// `AtomicReference` lo guarda en la propia instancia. Se llama desde `intentaStub` antes de los
// stubs genéricos, para que un `newUpdater` no caiga en el aviso de «no está en el dex ni en los
// stubs» y deje un receptor nulo a la llamada siguiente.
func (m *maquinaDalvik) intentaAtomico(candidatos []string, nombre, proto string, vals []any, receptor any) (any, bool, error) {
	esUpdater := false
	esAtomicRef := false
	esUpdaterLong := false
	esUpdaterInt := false
	for _, c := range candidatos {
		switch {
		case strings.HasSuffix(c, "Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;"):
			esUpdater = true
		case strings.HasSuffix(c, "Ljava/util/concurrent/atomic/AtomicLongFieldUpdater;"):
			esUpdater, esUpdaterLong = true, true
		case strings.HasSuffix(c, "Ljava/util/concurrent/atomic/AtomicIntegerFieldUpdater;"):
			esUpdater, esUpdaterInt = true, true
		case strings.HasSuffix(c, "Ljava/util/concurrent/atomic/AtomicReference;"):
			esAtomicRef = true
		}
	}
	if !esUpdater && !esAtomicRef {
		return nil, false, nil
	}
	obj, _ := receptor.(*objetoDalvik)
	retorno := valorCero(retornoDeProto(proto))
	if esUpdater {
		switch nombre {
		case "newUpdater":
			// ReferenceFieldUpdater recibe (claseDueña, claseDelCampo, campo); los actualizadores
			// de int/long reciben (claseDueña, campo). La clase del valor no es la dueña: confundirlas
			// hace que el CAS ignore el field_id correcto en las clases de Job de coroutines.
			campo, tipo := "", ""
			claseAct := "Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;"
			if esUpdaterLong && len(vals) >= 2 {
				campo = textoDe(vals[1])
				claseAct = "Ljava/util/concurrent/atomic/AtomicLongFieldUpdater;"
				tipo = "J"
			} else if esUpdaterInt && len(vals) >= 2 {
				campo = textoDe(vals[1])
				claseAct = "Ljava/util/concurrent/atomic/AtomicIntegerFieldUpdater;"
				tipo = "I"
			} else if len(vals) >= 3 {
				campo = textoDe(vals[2])
				tipo = claseDeLiteral(vals[1])
			}
			if campo == "" {
				m.avisa("newUpdater: el dex no entregó clase y campo legibles; el actualizador no tiene clave")
			}
			act := &actualizadorAtomico{
				clase: claseDeLiteral(vals[0]),
				tipo:  tipo,
				campo: campo,
			}
			return &objetoDalvik{
				clase:        claseAct,
				campos:       map[string]any{},
				actualizador: act,
			}, true, nil
		case "get", "set", "lazySet", "compareAndSet", "weakCompareAndSet", "weakCompareAndSetPlain",
			"compareAndExchange", "getAndSet", "getAndIncrement", "getAndDecrement", "incrementAndGet",
			"decrementAndGet", "getAndAdd", "addAndGet":
			if obj == nil || obj.actualizador == nil {
				m.avisa("%s: el receptor no es un actualizador modelado; se devuelve el cero de %s",
					nombre, retornoDeProto(proto))
				return retorno, true, nil
			}
			act := obj.actualizador
			switch nombre {
			case "get":
				if len(vals) == 1 {
					objetivo, _ := vals[0].(*objetoDalvik)
					return m.valorAtomico(objetivo, act), true, nil
				}
			case "set", "lazySet":
				if len(vals) == 2 {
					objetivo, _ := vals[0].(*objetoDalvik)
					m.guardaAtomico(objetivo, act, vals[1])
					return nil, true, nil
				}
			case "compareAndSet", "weakCompareAndSet", "weakCompareAndSetPlain":
				if len(vals) == 3 {
					objetivo, _ := vals[0].(*objetoDalvik)
					if !igualesAtomico(m.valorAtomico(objetivo, act), vals[1]) {
						return false, true, nil
					}
					m.guardaAtomico(objetivo, act, vals[2])
					return true, true, nil
				}
			case "compareAndExchange":
				if len(vals) == 3 {
					objetivo, _ := vals[0].(*objetoDalvik)
					anterior := m.valorAtomico(objetivo, act)
					if igualesAtomico(anterior, vals[1]) {
						m.guardaAtomico(objetivo, act, vals[2])
					}
					return anterior, true, nil
				}
			case "getAndSet":
				if len(vals) == 2 {
					objetivo, _ := vals[0].(*objetoDalvik)
					anterior := m.valorAtomico(objetivo, act)
					m.guardaAtomico(objetivo, act, vals[1])
					return anterior, true, nil
				}
			case "getAndIncrement", "getAndDecrement", "incrementAndGet", "decrementAndGet",
				"getAndAdd", "addAndGet":
				// Contadores atómicos int/long de coroutines. Conserva el ancho del campo y el
				// contrato de retorno de las formas `getAnd*` y `*AndGet`.
				if len(vals) >= 1 {
					objetivo, _ := vals[0].(*objetoDalvik)
					anterior := m.valorAtomico(objetivo, act)
					delta := int64(1)
					if strings.Contains(nombre, "Decrement") {
						delta = -1
					}
					if len(vals) >= 2 {
						if d, err := aInt64(vals[1]); err == nil {
							delta = d
						}
					}
					if act.tipo == "I" {
						previo, _ := aInt32(anterior)
						nuevo := previo + int32(delta)
						m.guardaAtomico(objetivo, act, nuevo)
						if strings.HasPrefix(nombre, "getAnd") {
							return previo, true, nil
						}
						return nuevo, true, nil
					}
					previo, _ := aInt64(anterior)
					nuevo := previo + delta
					m.guardaAtomico(objetivo, act, nuevo)
					if strings.HasPrefix(nombre, "getAnd") {
						return previo, true, nil
					}
					return nuevo, true, nil
				}
			}
		}
	}
	if esAtomicRef {
		switch nombre {
		case "<init>":
			if obj != nil && len(vals) == 1 {
				obj.atomicoValor = vals[0]
				obj.atomicoPuesto = true
				return nil, true, nil
			}
		case "get":
			if obj != nil && len(vals) == 0 {
				return obj.atomicoValor, true, nil
			}
		case "set", "lazySet":
			if obj != nil && len(vals) == 1 {
				obj.atomicoValor = vals[0]
				obj.atomicoPuesto = true
				return nil, true, nil
			}
		case "compareAndSet", "weakCompareAndSet":
			if obj != nil && len(vals) == 2 {
				if !igualesAtomico(obj.atomicoValor, vals[0]) {
					return false, true, nil
				}
				obj.atomicoValor = vals[1]
				obj.atomicoPuesto = true
				return true, true, nil
			}
		case "getAndSet", "getAndExchange":
			if obj != nil && len(vals) == 1 {
				anterior := obj.atomicoValor
				obj.atomicoValor = vals[0]
				obj.atomicoPuesto = true
				return anterior, true, nil
			}
		}
	}
	return nil, false, nil
}

// --- llamadas -------------------------------------------------------------------------------

// substringRoto dice si el method_id de `String.substring(I)` del dex trae un nombre que no es
// `substring`. En el dex de NewPipe se lee `.initPrototypeId(int id) did not initialize id=`; el
// intérprete no halla el stub, devuelve el cero de `Ljava/lang/String;` y el `getClass` siguiente
// corta. En los otros cuatro APK el nombre está bien y el cuerpo de Lifecycling corre sin tocarlo.
func (m *maquinaDalvik) substringRoto(d *dexFile) bool {
	if d == nil {
		return false
	}
	for _, met := range d.methods {
		if met.owner == "Ljava/lang/String;" && met.proto.returnType == "Ljava/lang/String;" &&
			len(met.proto.params) == 1 && met.proto.params[0] == "I" {
			return met.name != "substring"
		}
	}
	return false
}

// invocaContenidoCompose despacha un `invoke` de interfaz FunctionN que no tiene cuerpo en la clase
// visible del receptor. En Compose un envoltorio delega en el contenido que el propio dex guardó en
// su campo `$content`: se ejecuta ese contenido con la aridad del `invoke` concreto que lleva cuerpo
// en el dex, y no con la firma de la interfaz. El guard de reentrada se clava por slot de Compose
// (no por objeto), de modo que un bucle de delegación se corte sin impedir que el mismo contenido
// corra en otro slot. No se lee ningún nombre de la APK ni se inventa texto: solo se usan el campo
// que el dex escribió, la clase concreta del contenido y los argumentos que la llamada ya traía.
func (m *maquinaDalvik) invocaContenidoCompose(obj *objetoDalvik, ref dexMethod, vals []any) (any, bool, error) {
	if obj == nil || ref.name != "invoke" || len(vals) == 0 {
		return nil, false, nil
	}
	var contenido *objetoDalvik
	for k, v := range obj.campos {
		if !strings.HasSuffix(k, "$content") && !strings.HasSuffix(k, ".content") {
			continue
		}
		if sub, ok := v.(*objetoDalvik); ok && sub != nil {
			contenido = sub
			break
		}
	}
	if contenido == nil {
		return nil, false, nil
	}
	comp := m.composicionDe()
	slot := comp.slotActual
	if slot == "" {
		slot = slotComposeDevuelto(comp)
	}
	if comp.enInvocacion == nil {
		comp.enInvocacion = map[string]bool{}
	}
	if comp.enInvocacion[slot] {
		return nil, true, nil
	}
	comp.enInvocacion[slot] = true
	defer delete(comp.enInvocacion, slot)
	for _, c := range clasesDerivadasDelReceptor(contenido, ref.owner) {
		cl, ok := m.prog.clases[c]
		if !ok {
			continue
		}
		claves := make([]string, 0, len(cl.metodos))
		for k, met := range cl.metodos {
			if strings.HasPrefix(k, "invoke") && met != nil && met.item != nil &&
				len(camposDelProto(met.proto)) == len(vals) {
				claves = append(claves, k)
			}
		}
		sort.Strings(claves)
		if len(claves) == 0 {
			continue
		}
		met := cl.metodos[claves[0]]
		protoRef := descDeProto(ref.proto)
		for _, k := range claves {
			if cl.metodos[k].proto == protoRef {
				met = cl.metodos[k]
				break
			}
		}
		params := camposDelProto(met.proto)
		args := make([]any, 0, len(vals)+1)
		tipos := make([]string, 0, len(vals)+1)
		args = append(args, contenido)
		tipos = append(tipos, c)
		for i, v := range vals {
			args = append(args, v)
			tipo := "Ljava/lang/Object;"
			if i < len(params) && params[i] != "" {
				tipo = params[i]
			}
			tipos = append(tipos, tipo)
		}
		res, err := m.ejecutaCuerpo(c, met, args, tipos)
		return res, true, err
	}
	return nil, false, nil
}

// parcheInvocacion es una corrección acotada al despacho de `invoca`. Solo hay dos entradas, las
// que antes vivían sueltas en el cuerpo: reescribir un method_id ofuscado antes de consultar los
// stubs y cortar una reentrancia de lambda por identidad de receptor. `reescribe == ""` desactiva
// la reescritura y `tope == 0` desactiva el corte. Ninguna entrada nombra una APK ni inventa un nodo.
type parcheInvocacion struct {
	nombreCrudo string // method_id tal como lo trae el dex; vacío = cualquiera
	propietario string // dueño exacto del método; vacío = cualquiera
	retorno     string // tipo de retorno exacto; vacío = cualquiera
	parametros  int    // número exacto de parámetros; -1 = cualquiera
	reescribe   string // nombre con el que se buscan los stubs
	tope        int    // reentrancias permitidas por objeto; 0 = sin corte
}

var parchesInvocacion = []parcheInvocacion{
	// `toString` viaja como `AZ` en el dex ofuscado de NewPipe (§457): dexdump lo reescribe al
	// desarmar, pero el intérprete ve el nombre crudo y el stub de StringBuilder no lo reconoce.
	{nombreCrudo: "AZ", retorno: "Ljava/lang/String;", parametros: 0, reescribe: "toString"},
	// Un `ComposableLambdaImpl` puede volverse a invocar a sí mismo sin pasar por el despacho de
	// contenido; se permiten reentradas legítimas y se corta la vuelta posterior (tope 32), sin
	// mirar la aridad: `invoke` llega con cualquier número de argumentos.
	{propietario: "Landroidx/compose/runtime/internal/ComposableLambdaImpl;",
		nombreCrudo: "invoke", parametros: -1, tope: 32},
}

// invoca resuelve una instrucción invoke: primero las clases del propio dex, y si el método no está
// ahí, los stubs de framework. `op` es el opcode del invoke (0x6e..0x72) y `palabras` los registros
// que llevan los argumentos, contados en palabras.
func (m *maquinaDalvik) invoca(op byte, d *dexFile, idx uint32, palabras []int, regs []any, claseActual string) (resultado any, err error) {
	if d == nil {
		d = m.prog.dex
	}
	if int(idx) >= len(d.methods) {
		return nil, fmt.Errorf("invoke con el método %d fuera de method_ids", idx)
	}
	ref := d.methods[idx]
	origenAnterior := m.origenAPIActual
	m.origenAPIActual = ref.owner
	defer func() { m.origenAPIActual = origenAnterior }()
	proto := descDeProto(ref.proto)
	// `nombre` se reescribe con la tabla `parchesInvocacion` una vez resuelto el receptor,
	// justo antes de la búsqueda de stubs; hasta ahí el despacho sigue usando `ref.name`.
	nombre := ref.name
	esEstatico := op == 0x71
	var receptor any
	var vals []any

	base := 0
	if !esEstatico {
		if len(palabras) == 0 {
			return nil, fmt.Errorf("invoke-virtual de %s.%s sin registros", claseCorta(ref.owner), ref.name)
		}
		receptor = normalizaNuloDalvik(regs[palabras[0]])
		// El corte de reentrancia de `ComposableLambdaImpl.invoke` se aplica más abajo, con el resto
		// de los parches de la tabla, una vez validados los registros; no mira la aridad: aplica a
		// `invoke` con cualquier número de argumentos, igual que antes de consolidar la tabla.
		// `ReportFragment$Companion.injectIfNeededIn` encadena `findFragmentByTag` sobre el
		// `Activity.getFragmentManager()` que el framework no modela y entrega nulo. El dex
		// mide el proto `(Ljava/lang/String;)Landroid/app/Fragment;` en
		// `~/.cache/apkc-web/plan-f/classes.dis:1882476` (4f5d20, method@00aa) y `if-nez v0, 002d`
		// (línea 1882478) vuelve cuando ya hay fragmento; el cero caía en `beginTransaction`
		// sobre el gestor nulo. Se devuelve un Fragment inerte, sin contenido ni pantalla, para
		// que la rama de vuelta corte y la ejecución siga: una aproximación, no un fragmento real.
		if receptor == nil && ref.owner == "Landroid/app/FragmentManager;" &&
			ref.name == "findFragmentByTag" && proto == "(Ljava/lang/String;)Landroid/app/Fragment;" {
			m.avisa("android.app.FragmentManager.findFragmentByTag: el gestor no existe en la vista previa; se devuelve un Fragment inerte (aproximación)")
			return objetoInerte(ref.proto.returnType, markerInerteNativo), nil
		}
		if receptor == nil {
			// Las utilidades de colecciones de Kotlin (`mapOf`, `setOf`, `toSet`…) llaman a
			// `getClass` sobre una entrada que el modelo no sembró para elegir el tipo del
			// contenedor. Solo desde esas clases se devuelve un Class sin descriptor: el guardián
			// general de `java.lang.Object.getClass` sobre un objeto nulo sigue cortando, como
			// exigen las pruebas del framework. La clase que ejecuta llega en `claseActual`, así
			// que el alcance no depende de la APK ni del texto que publica.
			if ref.name == "getClass" && proto == "()Ljava/lang/Class;" &&
				strings.HasPrefix(claseActual, "Lkotlin/collections/") {
				m.avisa("getClass: colección de Kotlin sobre una entrada no modelada; se devuelve un Class sin descriptor (aproximación)")
				return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
					"Ljava/lang/Class;.$tipo": "",
				}}, nil
			}
			// Sin extensiones de ventana instaladas, el proveedor entrega nulo y el dex toma la
			// rama de recuperación, que devuelve el nivel cero. Se modela esa recuperación.
			if ref.name == "getVendorApiLevel" && proto == "()I" {
				m.avisa("getVendorApiLevel: no hay extensiones de ventana; se devuelve el nivel cero")
				return int32(0), nil
			}
			// `setParentSaveableStateRegistry` solo guarda el registro en un campo del titular.
			// Cuando la vista previa no creó ese titular, el cuerpo no tiene dónde escribir: se
			// consume la llamada sin inventar registro ni estado, con aviso de la aproximación.
			// La firma y la jerarquía bastan; no se nombra ninguna aplicación ni pantalla.
			if ref.name == "setParentSaveableStateRegistry" &&
				strings.HasSuffix(ref.owner, "SaveableStateHolderImpl;") &&
				strings.HasSuffix(proto, ")V") {
				m.avisa("SaveableStateHolderImpl.setParentSaveableStateRegistry: el titular no existe en la vista previa; se ignora el registro (aproximación)")
				return nil, nil
			}
			// Un contexto de coroutines que el framework no modeló llega nulo al `plus` con el que
			// Compose arma el ámbito de un efecto. Sin contexto propio, el resultado es el que se
			// suma: no se inventa elemento ninguno.
			// Una colección de framework no modelada (por ejemplo la lista de rasgos de plegado)
			// llega nula al `iterator` que la recorre. Se devuelve un iterador vacío, sin inventar
			// elementos: es el resultado de una colección sin contenido.
			if ref.name == "iterator" && proto == "()Ljava/util/Iterator;" &&
				ref.owner != "Ljava/util/ServiceLoader;" {
				m.avisa("iterator: la colección es nula; se devuelve un iterador vacío (aproximación)")
				return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{}}, nil
			}
			// Un dueño de ViewModel de la navegación no es la actividad y no trae el registro que el
			// dex construyó en el controlador de esta última. Su constructor pregunta por el proveedor
			// de handles: si no hay ninguno, el dex intenta habilitarlos sobre un Lifecycle que ese
			// dueño tampoco tiene. Se devuelve un proveedor inerte y sin contenido para que la rama
			// «ya hay proveedor» del propio dex siga, sin fabricar registro, estado ni pantalla.
			if ref.name == "getSavedStateProvider" && len(ref.proto.params) == 1 &&
				strings.HasSuffix(ref.owner, "SavedStateRegistry;") {
				m.avisa("SavedStateRegistry.getSavedStateProvider: el dueño no trae registro; se devuelve un proveedor inerte (aproximación)")
				return objetoInerte("Landroidx/savedstate/SavedStateRegistry$SavedStateProvider;",
					"savedstate.proveedor"), nil
			}
			// En un ViewModel inerte el delegado `lazy` no se inicializó. Su getter devuelve el
			// flujo de estado que Compose espera: un objeto no nulo que publica un valor corriente
			// también no nulo, para que `collectAsStateWithLifecycle` siembre el State y el dex no
			// pare en un `State.getValue` sobre el cero.
			if ref.name == "getValue" && proto == "()Ljava/lang/Object;" &&
				strings.HasSuffix(ref.owner, "Lkotlin/Lazy;") {
				m.avisa("Lazy.getValue: el delegado no está inicializado; se devuelve un StateFlow inerte con valor corriente (aproximación)")
				return &objetoDalvik{clase: "Lkotlinx/coroutines/flow/StateFlow;", campos: map[string]any{
					"compose.lazyStateFlow": "Lkotlinx/coroutines/flow/StateFlow;",
					"estado.valor":          objetoInerte("Ljava/lang/Object;", "compose.estadoCorriente"),
				}}, nil
			}
			if ref.name == "plus" && proto == "(Lkotlin/coroutines/CoroutineContext;)Lkotlin/coroutines/CoroutineContext;" &&
				len(palabras) > 1 {
				m.avisa("CoroutineContext.plus: el receptor es nulo; se devuelve el contexto que se suma (aproximación)")
				return regs[palabras[1]], nil
			}
			// Los getters de las clases de valor de Compose (Color, FontStyle…) empaquetan el
			// resultado en un primitivo. Sin instancia de estilo, el cero del tipo es el valor
			// sin especificar que el propio Compose usa: no se inventa ningún estilo.
			if strings.HasPrefix(ref.name, "get") &&
				(strings.HasSuffix(ref.owner, "SpanStyle;") || strings.HasSuffix(ref.owner, "TextStyle;")) {
				if i := strings.LastIndex(proto, ")"); i >= 0 && i+1 < len(proto) {
					ret := proto[i+1:]
					if cero := valorCero(ret); cero != nil {
						m.avisa("estilo-de-texto: el receptor es nulo; se devuelve el cero del tipo (aproximación)")
						return cero, nil
					}
					if ret == "Ljava/lang/String;" {
						m.avisa("estilo-de-texto: el receptor es nulo; se devuelve la cadena vacía (aproximación)")
						return cadenaObjeto(""), nil
					}
					if strings.HasPrefix(ret, "L") {
						m.avisa("estilo-de-texto: el receptor es nulo; se devuelve el valor normal del tipo (aproximación)")
						return objetoInerte(ret, "compose.estiloTexto"), nil
					}
				}
			}
			// Okio consulta el hashCode de una cadena que una aproximación anterior dejó nula
			// (NewPipe: okio.Options$Companion.$r8$lambda…). El cero del tipo mantiene la rama
			// existente y evita cortar la ejecución; la aproximación se declara en avisos.
			if ref.name == "hashCode" && ref.owner == "Ljava/lang/String;" &&
				proto == "()I" {
				m.avisa("String.hashCode: el receptor es nulo; se devuelve 0 (aproximación)")
				return int32(0), nil
			}
			return nil, fmt.Errorf("se llamó a %s.%s sobre un objeto nulo", claseCorta(ref.owner), ref.name)
		}
		base = 1
	}

	// Los dos parches de `parchesInvocacion` se aplican aquí, con el receptor ya resuelto y antes
	// de la búsqueda de stubs: la reescritura solo cambia `nombre` y el corte devuelve nil,nil al
	// superar el tope, soltando su cuenta con `defer` en cualquier salida de esta invocación.
	for _, parche := range parchesInvocacion {
		if parche.nombreCrudo != "" && ref.name != parche.nombreCrudo {
			continue
		}
		if parche.propietario != "" && ref.owner != parche.propietario {
			continue
		}
		if parche.retorno != "" && ref.proto.returnType != parche.retorno {
			continue
		}
		if parche.parametros >= 0 && len(ref.proto.params) != parche.parametros {
			continue
		}
		if parche.reescribe != "" {
			nombre = parche.reescribe
		}
		if parche.tope > 0 {
			if obj, ok := receptor.(*objetoDalvik); ok && obj != nil {
				comp := m.composicionDe()
				if comp.enLambda == nil {
					comp.enLambda = map[*objetoDalvik]int{}
				}
				if comp.enLambda[obj] >= parche.tope {
					return nil, nil
				}
				comp.enLambda[obj]++
				defer func() { comp.enLambda[obj]-- }()
			}
		}
	}

	vals = make([]any, 0, len(ref.proto.params))
	tipos := make([]string, 0, len(ref.proto.params))
	pos := base
	for _, p := range ref.proto.params {
		if pos >= len(palabras) {
			return nil, fmt.Errorf("invoke de %s.%s: faltan registros para sus argumentos",
				claseCorta(ref.owner), ref.name)
		}
		vals = append(vals, regs[palabras[pos]])
		tipos = append(tipos, p)
		pos += anchoDe(p)
	}
	if !esEstatico && ref.name != "" && len(vals) == 0 {
		if annotation, ok := receptor.(*objetoDalvik); ok && annotation != nil &&
			annotation.campos["reflection.annotation"] == true {
			if ref.owner == annotation.clase || ref.owner == annotation.claseConcreta {
				if value, found := annotation.campos["reflection.annotation.element:"+ref.name]; found {
					return value, nil
				}
				if value, found, err := m.classRuntimeAnnotationElementDefault(annotation.clase, ref.name); err != nil || found {
					return value, err
				}
			}
		}
	}
	if v, ok, err := m.atiendeRegex(&ref, receptor, vals); ok || err != nil {
		return v, err
	}
	if v, ok, err := m.atiendeURI(&ref, receptor, vals); ok || err != nil {
		return v, err
	}
	if v, ok, err := m.atiendeUUID(&ref, receptor, vals); ok || err != nil {
		return v, err
	}
	// Las API ViewTree*Owner buscan el valor recorriendo la cadena de padres de la vista. El cuerpo
	// de AndroidX implementa esa búsqueda con Sequence/Iterator, que no representa la ascendencia
	// del árbol de vistas. El modelo conserva el propietario por vista y resuelve la misma búsqueda
	// aquí, antes de ejecutar ese cuerpo.
	if esEstatico {
		if v, ok, err := m.atiendePropietarioVista(ref, vals); ok || err != nil {
			return v, err
		}
	}
	// En un arranque en frío el registry se consume antes de que el dex ejecute `performRestore`
	// (la vista previa no pasa por `onRestoreInstanceState`). `leeCampo` siembra `isRestored`
	// para que ese consumo no lance; aquí se deja que el `performRestore` del dex corra una vez,
	// sin que su guardián «was already restored» corte la creación de la actividad.
	if strings.HasPrefix(ref.name, "performRestore") &&
		(strings.HasSuffix(ref.owner, "SavedStateRegistryImpl;") ||
			strings.HasSuffix(ref.owner, "SavedStateRegistryController;")) {
		const marca = "Landroidx/savedstate/internal/SavedStateRegistryImpl;.isRestored"
		restablece := func(o any) {
			obj, ok := o.(*objetoDalvik)
			if !ok || obj == nil {
				return
			}
			if strings.HasSuffix(obj.clase, "SavedStateRegistryImpl;") {
				if obj.campos == nil {
					obj.campos = map[string]any{}
				}
				obj.campos[marca] = int32(0)
				return
			}
			// El controlador delega en su registry, y el cuerpo puede venir inlined del dex:
			// se alcanza por campo, sin suponer el nombre que el ofuscador le dio al campo.
			for _, v := range obj.campos {
				if sub, ok := v.(*objetoDalvik); ok && sub != nil &&
					strings.HasSuffix(sub.clase, "SavedStateRegistryImpl;") {
					if sub.campos == nil {
						sub.campos = map[string]any{}
					}
					sub.campos[marca] = int32(0)
				}
			}
		}
		restablece(receptor)
	}

	// La cadena desugada de Stream se modela aparte, antes de buscar cuerpo en el dex: el
	// method_id de `stream` y `unmodifiableList` en classes.dex trae el nombre corrupto, y el
	// predicado tiene que ejecutarse sobre los servicios reales, no devolver un nombre fijo.
	if v, ok, err := m.intentaFlujoDesugado(&ref, receptor, vals); ok || err != nil {
		return v, err
	}
	if v, ok, err := m.intentaFlujoJava(&ref, receptor, vals); ok || err != nil {
		return v, err
	}

	// Enganche semántico de Compose: va tras la validación de registros y antes de buscar cuerpo en
	// el dex y en los stubs. El arranque se arraiga por la identidad del Function2 que el propio dex
	// entregó a setContent, nunca por el prefijo de una clase sintética.
	if v, ok, err := m.atiendeCompose(&ref, receptor, vals); ok || err != nil {
		return v, err
	}
	if v, ok, err := m.atiendeCopiaMapaKotlin(&ref, vals); ok || err != nil {
		return v, err
	}
	// La convergencia de las transiciones se modela antes del cuerpo del dex: el cálculo del muelle
	// y la conversión de color agotan el presupuesto de pasos sin cambiar el estado que el propio
	// Compose necesita para dejar de recomponer.
	if v, ok := m.modelaAnimacion(&ref, receptor, vals); ok {
		return v, nil
	}

	// Las listas de estado de Compose se modelan antes del cuerpo del dex: su `addAll` guarda los
	// elementos en registros internos que la vista previa no sabe leer, y el `isEmpty` siguiente
	// ve la lista vacía. El enganche solo mueve lo que el dex entregó como argumento.
	if v, ok := m.atiendeListaDeEstado(&ref, receptor, vals); ok {
		return v, nil
	}

	// La familia de `Sequence`/`Iterator` de Kotlin se modela antes del dex: el cuerpo de
	// `generateSequence` construye un iterador que la vista previa no sabe poblar y el
	// `Iterator.hasNext` siguiente recibía un receptor nulo. Los marcadores viven en el objeto.
	if v, ok, err := m.atiendeSecuencia(ref.name, proto, receptor, vals); ok || err != nil {
		return v, err
	}

	// AndroidX guarda los listeners de contexto al registrarlos y los entrega en
	// `dispatchOnContextAvailable`; el cuerpo del dex no los entrega porque el `Set` no se puebla.
	if v, ok, err := m.atiendeContextoDisponible(ref.name, proto, receptor, vals); ok || err != nil {
		return v, err
	}

	// El `ViewModelStoreOwner` que Hilt entrega a `ViewModelProvider` es la actividad, pero el
	// manager sintético lo dejó a cero y el constructor llamaba a `getClass()` sobre el dueño
	// nulo. Se siembra la identidad de la actividad en el argumento, y un Factory inerte si el
	// dex tampoco entregó fábrica: es el mismo dueño que el propio dex puso al crear el manager.
	if ref.owner == "Landroidx/lifecycle/ViewModelProvider;" && ref.name == "<init>" &&
		proto == "(Landroidx/lifecycle/ViewModelStoreOwner;Landroidx/lifecycle/ViewModelProvider$Factory;)V" &&
		len(vals) == 2 {
		if vals[0] == nil && m.actividad != nil {
			vals[0] = m.actividad
		}
		if vals[1] == nil {
			vals[1] = objetoInerte("Landroidx/lifecycle/ViewModelProvider$Factory;", "viewmodel.fabrica")
		}
	}

	// `ViewModelProvider.<init>` pide el store al dueño con un `invoke-interface` que el dex
	// resuelve por el method_id, antes de que se consulten los stubs. El cuerpo del dueño sintético
	// no crea store y el cero llegaba al `getClass()` del constructor con CreationExtras. Se
	// entrega un store inerte y estable por dueño, sin ViewModels dentro.
	if !esEstatico && ref.name == "getViewModelStore" && len(vals) == 0 &&
		ref.owner == "Landroidx/lifecycle/ViewModelStoreOwner;" {
		if obj, ok := receptor.(*objetoDalvik); ok && obj != nil {
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			if store, ok := obj.campos["viewmodel.store"].(*objetoDalvik); ok && store != nil {
				return store, nil
			}
			store := viewModelStoreSintetico()
			obj.campos["viewmodel.store"] = store
			return store, nil
		}
	}

	// El ViewModel que Hilt pide para sostener el SavedStateHandle se crea en un factory ligado
	// al componente, que la vista previa no tiene. `ViewModelProviderImpl.getViewModel` recibía
	// un ViewModel nulo y paraba en su `getClass()`. Se entrega un ViewModel inerte del tipo que
	// pide el KClass, con un SavedStateHandleHolder inerte: `isInvalid` devuelve false y la rama
	// que fija extras no corre. Solo se atiende el ViewModel de Hilt; los demás siguen por el dex.
	if !esEstatico && strings.HasPrefix(ref.name, "getViewModel$lifecycle_viewmodel") && len(vals) > 0 &&
		strings.HasSuffix(proto, ")Landroidx/lifecycle/ViewModel;") {
		tipo := ""
		if k, ok := vals[0].(*objetoDalvik); ok && k != nil {
			tipo, _ = k.campos["Ljava/lang/Class;.$tipo"].(string)
		}
		if true {
			// El holder no se inventa: el propio dex tiene un `<init>` que recibe `CreationExtras`
			// y escribe `isComponentActivity` cuando ese argumento no es nulo. Entregarlo inerte
			// dejaba ese campo a cero y `setExtras` lanzaba con condición falsa. Se ejecuta el
			// constructor del dex con extras no nulo; si el dex no lo trae, se mantiene el inerte.
			holderClase := "Ldagger/hilt/android/internal/managers/SavedStateHandleHolder;"
			holder := &objetoDalvik{clase: holderClase, campos: map[string]any{}}
			protoCtor := "(Landroidx/lifecycle/viewmodel/CreationExtras;)V"
			ejecutado := false
			if m.prog != nil {
				if cl, ok := m.prog.clases[holderClase]; ok {
					for _, met := range cl.metodos {
						if met == nil || met.nombre != "<init>" || met.item == nil || met.proto != protoCtor {
							continue
						}
						extras := objetoInerte("Landroidx/lifecycle/viewmodel/CreationExtras;", "hilt.creationExtras")
						_, err := m.ejecutaCuerpo(holderClase, met, []any{holder, extras},
							[]string{holderClase, "Landroidx/lifecycle/viewmodel/CreationExtras;"})
						ejecutado = err == nil
						break
					}
				}
			}
			if !ejecutado {
				holder = objetoInerte(holderClase, "hilt.savedStateHandleHolder")
			}
			if !strings.Contains(tipo, "ViewModel") {
				tipo = "Landroidx/lifecycle/ViewModel;"
			}
			vm := &objetoDalvik{clase: tipo, campos: map[string]any{
				"Ldagger/hilt/android/internal/managers/ActivityRetainedComponentManager$ActivityRetainedComponentViewModel;.savedStateHandleHolder": holder,
			}}
			m.avisa("Hilt.getViewModel: ViewModel inerte con SavedStateHandleHolder sin estado (aproximación)")
			return vm, nil
		}
	}

	// Hilt no tiene grafo de dependencias en la vista previa: `generatedComponent` exige que el
	// Application implemente `GeneratedComponentManager` y lanza un IllegalStateException sin
	// mensaje cuando el objeto sintético no lo hace. Se entrega un componente inerte del tipo que
	// pide el method_id antes de ejecutar el cuerpo del dex (classes2.dis, 1ef5d8).
	if !esEstatico && ref.name == "generatedComponent" && len(vals) == 0 && len(palabras) > 0 {
		if obj, ok := receptor.(*objetoDalvik); ok && obj != nil &&
			strings.Contains(obj.clase, "ComponentManager") {
			m.avisa("Hilt.generatedComponent: la vista previa no tiene grafo de dependencias; se "+
				"devuelve un componente inerte de %s (aproximación)", claseCorta(ref.proto.returnType))
			return objetoInerte(ref.proto.returnType, "hilt.componente"), nil
		}
	}

	// Modelo general de `ArraysKt.toList`: el cuerpo del dex convierte el arreglo en una lista
	// que luego se pasa como Collection. Si el cuerpo deja un nulo, el `size()` del receptor
	// siguiente revienta; se entrega la lista con los elementos que ya traía el arreglo.
	if esEstatico && ref.name == "toList" && len(vals) == 1 &&
		strings.Contains(ref.owner, "Lkotlin/collections/ArraysKt") {
		if arr, ok := vals[0].(*arregloDalvik); ok && arr != nil {
			return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
				lista: append([]any(nil), arr.datos...)}, nil
		}
	}

	// Modelo general de `BaseContinuationImpl.create`: el cuerpo de la clase base solo lanza
	// UnsupportedOperationException; cada continuación generada por el compilador de Kotlin anula
	// `create` con un cuerpo en el dex. Un `check-cast` a la base deja `clase` en la base y conserva
	// la subclase real en `claseConcreta`, así que el despacho por `clase` ejecutaba el cuerpo que
	// lanza. Si la subclase tiene la anulación con cuerpo, se ejecuta esa; no se nombra ninguna app.
	if !esEstatico && ref.name == "create" && len(vals) == 2 && len(palabras) > 0 &&
		strings.HasSuffix(ref.owner, "Lkotlin/coroutines/jvm/internal/BaseContinuationImpl;") {
		if obj, ok := receptor.(*objetoDalvik); ok && obj != nil && obj.claseConcreta != "" {
			if met := m.buscaMetodo(obj.claseConcreta, ref.name, proto); met != nil && met.item != nil {
				args := append([]any{obj}, vals...)
				argTipos := append([]string{obj.claseConcreta}, tipos...)
				v, err := m.ejecutaCuerpo(obj.claseConcreta, met, args, argTipos)
				if err != nil {
					return nil, fmt.Errorf("en %s.%s: %w", claseCorta(obj.claseConcreta), met.nombre, err)
				}
				return v, nil
			}
		}
	}

	// Modelo general de la transición de estado de un Job de coroutines. R8 puede renombrar
	// JobSupport, Empty y CompletedExceptionally; las formas minificadas se reconocen por sus
	// campos DEX y sus descriptores, y se modela la misma transición atómica.
	esTryMakeCompleting := !esEstatico && len(vals) == 2 &&
		((ref.name == "tryMakeCompleting" && strings.HasSuffix(ref.owner, "Lkotlinx/coroutines/JobSupport;")) ||
			esTransicionDeCompletadoJob(m.prog, ref))
	if esTryMakeCompleting {
		if job, ok := receptor.(*objetoDalvik); ok && job != nil {
			if propuesta, ok := vals[1].(*objetoDalvik); ok && esPropuestaExcepcionalJob(m.prog, propuesta) {
				estado := vals[0]
				if eo, esObj := estado.(*objetoDalvik); esObj && esEstadoVacioActivoJob(m.prog, eo) {
					if clave := campoEstadoJob(m.prog, ref.owner); clave != "" {
						job.campos[clave] = propuesta
					}
					return propuesta, nil
				}
				// Segunda completación: el estado ya está cerrado, se devuelve sin lanzar.
				return estado, nil
			}
		}
	}

	// Los mapas modelados por el intérprete con respaldo `mapa.datos` —el mismo tipo que comparten
	// los objetos de recursos y el `MapBuilder` del dex— se leen en el stub antes de ejecutar el
	// cuerpo. El cuerpo de `MapBuilder.put` escribía sus arreglos internos, que el `Map.get`
	// siguiente no encontraba porque comparaba claves por identidad: se siembra el respaldo desde
	// esos arreglos con `claveDeMapa` por valor. El `put` sigue corriendo en el dex para que sus
	// arreglos alimenten también los iteradores. No se toca `Object.equals`.
	if !esEstatico && ref.owner == "Ljava/util/Map;" &&
		((ref.name == "get" && proto == "(Ljava/lang/Object;)Ljava/lang/Object;") ||
			(ref.name == "containsKey" && proto == "(Ljava/lang/Object;)Z")) {
		if mapa, ok := receptor.(*objetoDalvik); ok && esMapaModelable(mapa) {
			if mapa.campos == nil {
				mapa.campos = map[string]any{}
			}
			if _, hay := mapa.campos["mapa.datos"]; !hay {
				mapa.campos["mapa.datos"] = map[string]any{}
			}
			siembraMapaDelBuilder(mapa)
			candidatos := []string{ref.owner, "Ljava/util/Map;", mapa.clase, mapa.claseConcreta}
			if v, ok, err := m.intentaStub(candidatos, nombre, proto, vals, receptor); ok || err != nil {
				return v, err
			}
		}
	}

	// Guava MoreFiles usa java.nio.file.Files.walkFileTree para vaciar un directorio. Android no
	// aporta el proveedor NIO de escritorio a este guest; la misma operación sobre el sandbox de la
	// app se ejecuta directamente sobre el árbol Go, con recursión y límites de propiedad intactos.
	if esEstatico && ref.owner == "Lcom/google/common/io/MoreFiles;" &&
		ref.name == "deleteRecursively" && len(vals) == 2 {
		if ruta, ok := vals[0].(*objetoDalvik); ok && ruta != nil &&
			(ruta.clase == "Ljava/nio/file/Path;" || ruta.campos["path.ruta"] != nil) {
			if privada, ok := ruta.campos["path.ruta"].(string); ok && m.esRutaPrivadaPropia(privada) {
				m.eliminaArbolPrivado(privada)
				return nil, nil
			}
		}
	}

	// 1) las clases del propio dex. La resolución no es la misma para las cinco formas: un
	// `invoke-direct` y un `invoke-super` van a la clase que DECLARA el método (el constructor de
	// Activity, no el de MainActivity, aunque el receptor sea la actividad); solo virtual e
	// interface despachan por la clase del receptor.
	en := func(clase string, met *metodoDalvik, args []any, argTipos []string) (any, error) {
		v, err := m.ejecutaCuerpo(clase, met, args, argTipos)
		if err != nil {
			return nil, fmt.Errorf("en %s.%s: %w", claseCorta(clase), met.nombre, err)
		}
		return v, nil
	}
	// `Lifecycling.getObserverConstructorType` trae cuerpo en el dex de NewPipe, pero ese cuerpo
	// deriva el nombre del adaptador con un `String.substring(I)` cuyo method_id tiene el nombre
	// corrupto (el aviso `.initPrototypeId...` de la línea base). El cero de `Ljava/lang/String;`
	// llega nulo al `getClass` siguiente y corta la ejecución en el paso 508. Solo en ese dex se
	// atiende la llamada en el stub con el tipo sintético; en los demás el cuerpo corre como hasta
	// ahora, para no adelantar el error de F-Droid ni el de Libre Memory Game.
	fuerzaStub := ref.owner == "Landroidx/lifecycle/Lifecycling;" &&
		ref.name == "getObserverConstructorType" && proto == "(Ljava/lang/Class;)I" &&
		m.substringRoto(d)
	if !fuerzaStub {
		if esEstatico {
			// Dalvik inicializa la clase declaradora antes de entrar a cualquier método estático.
			// En particular, la llamada real a Glide desde el AAB Watch debe ejecutar el
			// WebpBitmapFactory.<clinit> del propio DEX, que solicita libglide-webp.
			if clase := m.prog.clases[ref.owner]; clase != nil {
				if err := m.inicializaParaAccesoEstatico(clase); err != nil {
					return nil, fmt.Errorf("inicialización de %s antes de %s: %w", claseCorta(clase.nombre), ref.name, err)
				}
			}
			if met := m.buscaMetodo(ref.owner, ref.name, proto); met != nil {
				return en(ref.owner, met, vals, tipos)
			}
		} else if op == 0x6f || op == 0x70 {
			if met := m.buscaMetodo(ref.owner, ref.name, proto); met != nil {
				args := append([]any{receptor}, vals...)
				argTipos := append([]string{ref.owner}, tipos...)
				return en(ref.owner, met, args, argTipos)
			}
		} else if obj, ok := receptor.(*objetoDalvik); ok {
			clase := obj.clase
			if obj.claseConcreta != "" {
				clase = obj.claseConcreta
			}
			met := m.buscaMetodo(clase, ref.name, proto)
			if met == nil && obj.clase != "" && obj.clase != clase {
				// El tipo concreto puede no estar en esta tabla (un stub sintético, por ejemplo),
				// pero la clase visible del cast aún puede declarar una implementación.
				clase = obj.clase
				met = m.buscaMetodo(clase, ref.name, proto)
			}
			if met == nil && ref.owner != clase {
				// Un `check-cast` puede dejar en el receptor una clase del proyecto cuya cadena
				// de padres en este dex no alcanza la clase que declara el method_id: el cuerpo
				// existe en el dex, pero buscar solo por la clase del receptor no lo encuentra
				// y la llamada caía al aviso de «no está en el dex ni en los stubs».
				clase = ref.owner
				met = m.buscaMetodo(clase, ref.name, proto)
			}
			// Modelo general: una interfaz declara el método sin código (`met.item == nil`), y el
			// cero de `stubSinCuerpo` llegaba como receptor al `get` siguiente. Antes de devolver
			// el cero se busca la implementación con cuerpo en las clases que el propio dex dice
			// que tiene el objeto: las que declaran los campos que le escribió.
			if met == nil || met.item == nil {
				for _, c := range clasesDerivadasDelReceptor(obj, ref.owner) {
					if met != nil && c == clase {
						continue
					}
					if candidato := m.buscaMetodo(c, ref.name, proto); candidato != nil && candidato.item != nil {
						m.inicializaConcreto(obj)
						met, clase = candidato, c
						break
					}
				}
			}
			// El envoltorio de Compose declara el `invoke` de la interfaz sin firma que cuadre con su
			// cuerpo: el contenido real está en su campo `$content`. Se despacha ese contenido con la
			// aridad de su `invoke` concreto, solo si la búsqueda anterior no halló cuerpo.
			if met == nil || met.item == nil {
				if v, ok, err := m.invocaContenidoCompose(obj, ref, vals); ok {
					return v, err
				}
			}
			if met != nil {
				args := append([]any{obj}, vals...)
				argTipos := append([]string{clase}, tipos...)
				return en(clase, met, args, argTipos)
			}
		}
	}

	// 2) los stubs de framework. La clase que declara el método es la del ref, pero un
	// `findViewById` invocado sobre MainActivity se declara en Activity: se prueban las dos, y la
	// cadena de padres del dex, porque el emisor declara un método heredado en la clase del
	// receptor (`new Tarea().execute()` llega como `Tarea.execute`, no como `AsyncTask.execute`).
	candidatos := []string{ref.owner}
	if obj, ok := receptor.(*objetoDalvik); ok {
		if obj.claseConcreta != "" {
			candidatos = append(m.jerarquiaDelDex(obj.claseConcreta), candidatos...)
		}
		candidatos = append(m.jerarquiaDelDex(obj.clase), candidatos...)
	}
	if v, ok, err := m.intentaStub(candidatos, nombre, proto, vals, receptor); ok || err != nil {
		return v, err
	}

	// 3) sin resolver: cero del tipo de retorno y aviso, que es lo que evita confundir una
	// aproximación con una ejecución
	m.avisaConCategoria("api-no-soportada", "stub-no-encontrado",
		claseCorta(ref.owner)+"."+nombre+proto,
		"%s.%s%s no está en el dex ni en los stubs: se devuelve el cero de %s",
		claseCorta(ref.owner), nombre, proto, ref.proto.returnType)
	return valorCero(ref.proto.returnType), nil
}

// stubSinCuerpo atiende los métodos que el dex declara sin código: los `printInt`, `print` y
// `println` que una app usa como salida capturan su argumento; el resto se avisa.
func (m *maquinaDalvik) stubSinCuerpo(clase string, met *metodoDalvik, args []any) (any, error) {
	switch strings.ToLower(met.nombre) {
	case "printint", "print", "println", "log":
		if len(args) > 0 {
			m.captura(met.nombre, nil, textoDe(args[len(args)-1]))
		}
		return valorCero(met.retorno), nil
	case "getsavedstateregistry", "getlifecycle":
		// Estos getters se declaran sin cuerpo en las interfaces de AndroidX, así que
		// `ejecutaCuerpo` llega aquí antes de que `invoca` pruebe los stubs. Se delega en el mismo
		// case de `intentaStub` para no duplicar la búsqueda del objeto que el dex construyó. El
		// receiver y su jerarquía se entregan como candidatos: en F-Droid el invoke llega con
		// `LifecycleOwner` como dueño del method_id, no con la clase de la actividad.
		retornoEsperado := "()Landroidx/savedstate/SavedStateRegistry;"
		if met.nombre == "getLifecycle" {
			retornoEsperado = "()Landroidx/lifecycle/Lifecycle;"
		}
		if stubsFrameworkActivos && len(args) > 0 && met.proto == retornoEsperado {
			candidatos := append([]string{clase}, m.jerarquiaDelDex(clase)...)
			if v, ok, err := m.intentaStub(candidatos, met.nombre, met.proto, args[1:], args[0]); ok || err != nil {
				return v, err
			}
		}
	case "createentryset":
		// `ImmutableBiMap.entrySet()` llama a este método sin cuerpo y su cero llegaba al
		// `ImmutableSet.iterator()` siguiente como receptor nulo. Se devuelve el mismo conjunto de
		// entradas que el `entrySet` modelado, sin claves inventadas.
		if len(args) > 0 {
			receptor, _ := args[0].(*objetoDalvik)
			if datos := datosDelMapa(receptor); datos != nil {
				return entradasDelMapa(datos), nil
			}
		}
	case "getrequestedapiversion":
		// El proveedor de SLF4J declara el getter sin cuerpo y el cargador de servicios entrega un
		// nombre, no una instancia. La versión pedida está medida en el dex de esta APK: el campo
		// estático REQUESTED_API_VERSION vale "2.0.7" (dexdump). Sin ella `versionSanityCheck`
		// cortaba el <init> de la actividad en un `String.startsWith` sobre null antes de onCreate.
		return cadenaObjeto("2.0.7"), nil
	case "getloggerfactory", "getlogger":
		// Detrás del proveedor de SLF4J no hay registro en la vista previa. Se entregan referencias
		// inertes no nulas para que `KLogger.info` no pare en un receptor nulo, sin inventar salida.
		if strings.Contains(clase, "slf4j") {
			if strings.EqualFold(met.nombre, "getLoggerFactory") {
				return objetoInerte("Lorg/slf4j/ILoggerFactory;", markerInerteNativo), nil
			}
			return objetoInerte("Lorg/slf4j/Logger;", markerInerteNativo), nil
		}
	}
	m.avisa("%s.%s no tiene cuerpo y no es un stub conocido", claseCorta(clase), met.nombre)
	return valorCero(met.retorno), nil
}

// rechaza deja el aviso de una API que el intérprete NO emula y devuelve su cero. Se usa para las
// que no tienen una aproximación honesta (formato, Editable/Spannable, reflexión): el aviso dice el
// nombre y el motivo, y el cero hace que la app se pare donde el valor nulo la pare, en vez de
// seguir con un dato inventado.
func (m *maquinaDalvik) rechaza(candidatos []string, nombre, proto, motivo, retorno string) (any, bool, error) {
	origen := m.origenMetodoApi(candidatos, nombre, proto)
	if retorno != "" {
		m.avisaConCategoria("api-rechazada", "fuera-del-subconjunto", origen,
			"%s%s: %s; se devuelve el cero de %s", nombre, proto, motivo, retorno)
	} else {
		m.avisaConCategoria("api-rechazada", "fuera-del-subconjunto", origen,
			"%s%s: %s", nombre, proto, motivo)
	}
	return valorCero(retorno), true, nil
}

// Servicios reales del APK. El intérprete NO fabrica proveedores: ServiceLoader solo puede recorrer
// nombres escritos en una entrada META-INF/services/<interfaz> del zip. Al pedir `next`, instancia
// el proveedor si su clase y su constructor sin argumentos tienen cuerpo en el dex; si faltan, deja
// el nombre como aproximación explícita. El mapa se llena desde las entradas reales del zip de la
// corrida (registraServiciosDelApk, llamado por preview.go en cuanto abre la APK).
var (
	serviciosDelApk         = map[string][]string{}
	serviciosDelApkCargados = false
)

// nombreBinarioDeDescriptor convierte `Lorg/slf4j/spi/SLF4JServiceProvider;` en el nombre con el que
// se nombra el fichero de servicios, `org.slf4j.spi.SLF4JServiceProvider`. Los descriptores de arreglo
// y los primitivos no tienen fichero y se rechazan.
func nombreBinarioDeDescriptor(descriptor string) string {
	if len(descriptor) < 3 || descriptor[0] != 'L' || descriptor[len(descriptor)-1] != ';' {
		return ""
	}
	return strings.ReplaceAll(descriptor[1:len(descriptor)-1], "/", ".")
}

func implementaInterfazDex(prog *programaDalvik, clase, interfaz string) bool {
	if prog == nil || interfaz == "" {
		return false
	}
	vistos := map[string]bool{}
	var visita func(string) bool
	visita = func(tipo string) bool {
		if tipo == interfaz {
			return true
		}
		if tipo == "" || vistos[tipo] {
			return false
		}
		vistos[tipo] = true
		cl := prog.clases[tipo]
		if cl == nil {
			return false
		}
		for _, declarada := range cl.interfaces {
			if visita(declarada) {
				return true
			}
		}
		return visita(cl.super)
	}
	return visita(clase)
}

// instanciaProveedorServicio ejecuta el constructor real del proveedor encontrado en el dex. La
// resolución es deliberadamente acotada: ServiceLoader no puede cargar clases del host ni ejecutar
// un constructor que no tenga cuerpo en el dex. Para esas dos fronteras conserva el nombre real del
// fichero META-INF/services y publica un diagnóstico; un error dentro de un constructor ejecutable
// sí se propaga en vez de hacerse pasar por una instancia correcta.
func (m *maquinaDalvik) instanciaProveedorServicio(interfaz, nombre string) (any, error) {
	descriptor := "L" + strings.ReplaceAll(nombre, ".", "/") + ";"
	var clase *claseDalvik
	if m.prog != nil {
		clase = m.prog.clases[descriptor]
	}
	if clase == nil {
		m.avisaConCategoria("api-aproximada", "service-loader-solo-nombre", origenMetodoEn(descriptor, "<init>", "()V"),
			"ServiceLoader: %s declara %s en META-INF/services, pero la clase no está en el dex; se conserva el nombre (aproximación)",
			interfaz, nombre)
		return cadenaObjeto(nombre), nil
	}
	if !implementaInterfazDex(m.prog, descriptor, "L"+strings.ReplaceAll(interfaz, ".", "/")+";") {
		m.avisaConCategoria("api-aproximada", "service-loader-solo-nombre", origenMetodoEn(descriptor, "<init>", "()V"),
			"ServiceLoader: %s declara %s, pero el dex no confirma que implemente la interfaz; se conserva el nombre (aproximación)",
			interfaz, nombre)
		return cadenaObjeto(nombre), nil
	}
	if clase.acceso&0x0001 == 0 || clase.acceso&(0x0200|0x0400) != 0 {
		m.avisaConCategoria("api-aproximada", "service-loader-solo-nombre", origenMetodoEn(descriptor, "<init>", "()V"),
			"ServiceLoader: %s declara %s, pero la clase no es pública e instanciable; se conserva el nombre (aproximación)",
			interfaz, nombre)
		return cadenaObjeto(nombre), nil
	}
	constructor := clase.metodos["<init>()V"]
	if constructor == nil || constructor.item == nil || constructor.acceso&0x0001 == 0 {
		m.avisaConCategoria("api-aproximada", "service-loader-solo-nombre", origenMetodoEn(descriptor, "<init>", "()V"),
			"ServiceLoader: %s declara %s, pero no hay constructor público ()V ejecutable en el dex; se conserva el nombre (aproximación)",
			interfaz, nombre)
		return cadenaObjeto(nombre), nil
	}
	if err := m.inicializaProveedorConJerarquia(clase); err != nil {
		if excepcionDe(err) != nil {
			return nil, errorDeConfiguracionProveedor(nombre, m.errorDeInicializador(err))
		}
		return nil, fmt.Errorf("ServiceLoader: el inicializador de %s falló: %w", nombre, err)
	}
	instancia := &objetoDalvik{clase: descriptor, campos: map[string]any{}}
	if _, err := m.ejecutaCuerpo(descriptor, constructor, []any{instancia}, []string{descriptor}); err != nil {
		if excepcionDe(err) != nil {
			return nil, errorDeConfiguracionProveedor(nombre, err)
		}
		return nil, fmt.Errorf("ServiceLoader: el constructor de %s falló: %w", nombre, err)
	}
	return instancia, nil
}

func errorDeConfiguracionProveedor(nombre string, causa error) *excepcionDalvik {
	ex := nuevaExcepcion("Ljava/util/ServiceConfigurationError;",
		"Provider %s could not be instantiated", nombre)
	if original := excepcionDe(causa); original != nil && original.objeto != nil {
		ex.objeto.campos["Ljava/lang/Throwable;.cause"] = original.objeto
	}
	return ex
}

// lineasDeServicio aplica el formato de un fichero META-INF/services: una clase por línea, con
// comentarios empezando por `#` y espacios recortados. Una línea vacía o comentada no es un
// proveedor; no se inventa ningún nombre ausente del fichero.
func lineasDeServicio(contenido string) []string {
	salida := []string{}
	vistos := map[string]bool{}
	for _, linea := range strings.Split(contenido, "\n") {
		if i := strings.IndexByte(linea, '#'); i >= 0 {
			linea = linea[:i]
		}
		linea = strings.TrimSpace(strings.TrimSuffix(linea, "\r"))
		if linea != "" && !vistos[linea] {
			salida = append(salida, linea)
			vistos[linea] = true
		}
	}
	return salida
}

// registraServiciosDelApk lee las entradas META-INF/services/<interfaz> de un zip ya abierto y guarda
// sus nombres. Solo se registran entradas directas del directorio: un nombre con `/` no es una
// interfaz y se ignora. Los ficheros que no existen no se crean: su lista queda vacía.
func registraServiciosDelApk(zr *zip.Reader) {
	if zr == nil {
		return
	}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "META-INF/services/") {
			continue
		}
		interfaz := strings.TrimPrefix(f.Name, "META-INF/services/")
		if interfaz == "" || strings.Contains(interfaz, "/") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		datos, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			continue
		}
		serviciosDelApk[interfaz] = lineasDeServicio(string(datos))
	}
	serviciosDelApkCargados = true
}

// registraServiciosDeLaAPKEnPreview es el envoltorio que usa la vista previa con el zip ya abierto.
// Es la única vía para llenar el registro: el intérprete no lee argumentos ni abre ficheros. Respeta
// el indicador de carga para no sustituir un registro ya lleno por el de un zip posterior.
func registraServiciosDeLaAPKEnPreview(zr *zip.Reader) {
	if serviciosDelApkCargados {
		return
	}
	registraServiciosDelApk(zr)
}

// esAlmacenDeEstado dice si un objeto representa un Bundle o un SharedPreferences, que son los dos
// sitios donde la app guarda estado con clave.
func esAlmacenDeEstado(obj *objetoDalvik) bool {
	return obj != nil && (obj.bundle != nil || obj.prefsFichero != "")
}

// valorDeEstado lee una clave del Bundle o del SharedPreferences del objeto.
func (m *maquinaDalvik) valorDeEstado(obj *objetoDalvik, clave string) (any, bool) {
	if obj == nil {
		return nil, false
	}
	if obj.bundle != nil {
		v, ok := obj.bundle[clave]
		return v, ok
	}
	if obj.prefsFichero != "" {
		if m.almacen == nil {
			return nil, false
		}
		v, ok := m.almacen.ficheros[obj.prefsFichero][clave]
		return v, ok
	}
	return nil, false
}

// clavesDelMapa ordena las claves del mapa: el orden del mapa de Go es aleatorio y el modelo publicado
// tiene que ser determinista. Es la fuente común de `keySet` y del `iterator()` de un Set. Traída
// del frente de recursos para no escribir un segundo ordenador de claves.
func clavesDelMapa(mapa map[string]any) []any {
	claves := make([]string, 0, len(mapa))
	for c := range mapa {
		claves = append(claves, c)
	}
	sort.Strings(claves)
	salida := make([]any, 0, len(claves))
	for _, c := range claves {
		salida = append(salida, cadenaObjeto(c))
	}
	return salida
}

func igualesEnCopyOnWriteSet(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch izquierda := a.(type) {
	case *objetoDalvik:
		derecha, ok := b.(*objetoDalvik)
		if !ok || izquierda == nil || derecha == nil {
			return false
		}
		if izquierda == derecha {
			return true
		}
		if strings.HasSuffix(izquierda.clase, "Ljava/lang/String;") ||
			strings.HasSuffix(izquierda.clase, "Ljava/lang/CharSequence;") {
			return (strings.HasSuffix(derecha.clase, "Ljava/lang/String;") ||
				strings.HasSuffix(derecha.clase, "Ljava/lang/CharSequence;")) && izquierda.texto == derecha.texto
		}
		if strings.HasSuffix(izquierda.clase, "Ljava/lang/Integer;") {
			return strings.HasSuffix(derecha.clase, "Ljava/lang/Integer;") &&
				enteroDeEstado(izquierda.campos["Ljava/lang/Integer;.value"]) ==
					enteroDeEstado(derecha.campos["Ljava/lang/Integer;.value"])
		}
		if strings.HasSuffix(izquierda.clase, "Ljava/lang/Boolean;") {
			return strings.HasSuffix(derecha.clase, "Ljava/lang/Boolean;") &&
				boolDe(izquierda.campos["Ljava/lang/Boolean;.value"]) ==
					boolDe(derecha.campos["Ljava/lang/Boolean;.value"])
		}
		return false
	case *arregloDalvik:
		derecha, ok := b.(*arregloDalvik)
		return ok && izquierda == derecha
	case string:
		derecha, ok := b.(string)
		return ok && izquierda == derecha
	case int32:
		derecha, ok := b.(int32)
		return ok && izquierda == derecha
	case int64:
		derecha, ok := b.(int64)
		return ok && izquierda == derecha
	case bool:
		derecha, ok := b.(bool)
		return ok && izquierda == derecha
	case float32:
		derecha, ok := b.(float32)
		return ok && izquierda == derecha
	case float64:
		derecha, ok := b.(float64)
		return ok && izquierda == derecha
	}
	return textoDe(a) == textoDe(b)
}

// recursosSinteticos construye el Resources que devuelve `Context.getResources`: un objeto no nulo
// enlazado a la tabla del APK. No es el Resources del aparato: solo se atienden las lecturas que se
// pueden resolver contra esa tabla, y cada entrega deja su aviso de familia.
func (m *maquinaDalvik) recursosSinteticos() *objetoDalvik {
	return &objetoDalvik{clase: "Landroid/content/res/Resources;", campos: map[string]any{
		"recursos.sintetico": true,
		"recursos.tabla":     m.tabla,
	}}
}

// esRecursosSinteticos reconoce el Resources creado arriba, no cualquier objeto con esa clase: el
// que devuelve `Resources.getSystem()` no está enlazado a la tabla del APK.
func esRecursosSinteticos(obj *objetoDalvik) bool {
	return obj != nil && obj.campos["recursos.sintetico"] == true
}

// tablaDeRecursosSinteticos devuelve la tabla a la que está enlazado el objeto; nil si no la tiene.
func tablaDeRecursosSinteticos(obj *objetoDalvik) *tablaRecursos {
	if !esRecursosSinteticos(obj) {
		return nil
	}
	t, _ := obj.campos["recursos.tabla"].(*tablaRecursos)
	return t
}

// valorDeRecursosSinteticos resuelve un id contra la tabla enlazada al objeto. Un id que no está en
// la tabla no se inventa: se distingue del valor cero para que el lector publique el aviso.
func valorDeRecursosSinteticos(obj *objetoDalvik, id any) (valor, bool) {
	tabla := tablaDeRecursosSinteticos(obj)
	if tabla == nil {
		return valor{}, false
	}
	n, err := aInt32(id)
	if err != nil {
		return valor{}, false
	}
	return tabla.valorDeId(uint32(n))
}

// temaSintetico construye el Resources$Theme que devuelve `Activity.getTheme`: no nulo, enlazado a
// la actividad y a la tabla del APK. El id se toma primero de setTheme y, si la app lo declaró en
// el manifiesto, del estilo que seleccionó el cargador de recursos. No se construye ningún tema ni
// atributo nuevo.
func (m *maquinaDalvik) temaSintetico(act *objetoDalvik) *objetoDalvik {
	var id int32
	if act != nil {
		id, _ = aInt32(act.campos["tema.id"])
	}
	if id == 0 && m.tabla != nil {
		id = int32(m.tabla.temaManifiesto)
	}
	return &objetoDalvik{clase: "Landroid/content/res/Resources$Theme;", campos: map[string]any{
		"tema.sintetico": true,
		"tema.tabla":     m.tabla,
		"tema.actividad": act,
		"tema.id":        id,
	}}
}

func esTemaSintetico(obj *objetoDalvik) bool {
	return obj != nil && obj.campos["tema.sintetico"] == true
}

func tablaDeTemaSintetico(obj *objetoDalvik) *tablaRecursos {
	if !esTemaSintetico(obj) {
		return nil
	}
	t, _ := obj.campos["tema.tabla"].(*tablaRecursos)
	return t
}

// valorDeAtributoTema busca el atributo primero en el tema conocido y, si no hay id de tema, en los
// estilos de la tabla del APK, con la cascada de padres acotada que ya usa el modelo. El segundo
// valor devuelto es el estilo del que salió, para que el aviso diga de dónde se tomó.
func valorDeAtributoTema(obj *objetoDalvik, id uint32) (valor, uint32, bool) {
	tabla := tablaDeTemaSintetico(obj)
	if tabla == nil {
		return valor{}, 0, false
	}
	ctx := &contextoVista{tabla: tabla}
	if temaID, _ := aInt32(obj.campos["tema.id"]); temaID > 0 {
		if v, ok := ctx.valoresDeEstilo(uint32(temaID), 0)[id]; ok {
			return v, uint32(temaID), true
		}
	}
	// Sin el id del manifiesto se recorren los estilos reales de la tabla, en orden de entrada. Se
	// acota el número de estilos visitados para que una tabla grande no haga interminable la búsqueda.
	visitados := 0
	for _, bl := range tabla.bloques {
		if bl.nombre != "style" {
			continue
		}
		for i := range bl.entradas {
			e := bl.entradas[i]
			if e.ausente || !e.compleja {
				continue
			}
			estiloID := (tabla.idPaquete&0xff)<<24 | uint32(bl.id)<<16 | uint32(i)
			if v, ok := ctx.valoresDeEstilo(estiloID, 0)[id]; ok {
				return v, estiloID, true
			}
			visitados++
			if visitados >= 256 {
				return valor{}, 0, false
			}
		}
	}
	return valor{}, 0, false
}

// valorDeTypedArray resuelve un atributo en las fuentes de estilo que la llamada a
// obtainStyledAttributes seleccionó, en orden de precedencia, y luego en el tema base.
func valorDeTypedArray(array *objetoDalvik, id uint32) (valor, uint32, bool) {
	if array == nil {
		return valor{}, 0, false
	}
	tema, _ := array.campos["typedArray.tema"].(*objetoDalvik)
	attributeSet, _ := array.campos["typedArray.attributeSet"].(*objetoDalvik)
	if attributeSet != nil {
		if directos, _ := attributeSet.campos["attributeSet.valores"].(map[uint32]valor); directos != nil {
			if v, ok := directos[id]; ok {
				return v, 0, true
			}
		}
	}
	tabla := tablaDeTemaSintetico(tema)
	if tabla != nil {
		ctx := &contextoVista{tabla: tabla}
		estilos, _ := array.campos["typedArray.estilos"].([]uint32)
		for _, estilo := range estilos {
			if v, ok := ctx.valoresDeEstilo(estilo, 0)[id]; ok {
				return v, estilo, true
			}
		}
	}
	return valorDeAtributoTema(tema, id)
}

func atributoDeAttributeSet(set *objetoDalvik, namespace, nombre string) (atributoLeido, bool) {
	atributo, _, ok := atributoDeAttributeSetConIndice(set, namespace, nombre)
	return atributo, ok
}

func atributoDeAttributeSetConIndice(set *objetoDalvik, namespace, nombre string) (atributoLeido, int32, bool) {
	if set == nil {
		return atributoLeido{}, 0, false
	}
	atributos, _ := set.campos["attributeSet.atributos"].([]atributoLeido)
	for indice, atributo := range atributos {
		if atributo.ns == namespace && atributo.nombre == nombre {
			return atributo, int32(indice), true
		}
	}
	return atributoLeido{}, 0, false
}

func atributoDeAttributeSetPorIndice(set *objetoDalvik, indice int32) (atributoLeido, bool) {
	if set == nil || indice < 0 {
		return atributoLeido{}, false
	}
	atributos, _ := set.campos["attributeSet.atributos"].([]atributoLeido)
	if int64(indice) >= int64(len(atributos)) {
		return atributoLeido{}, false
	}
	return atributos[indice], true
}

func enteroDeAtributoXML(atributo atributoLeido) (int32, bool) {
	if atributo.valor.tipo >= tipoEnteroDec && atributo.valor.tipo <= 0x1f {
		return int32(atributo.valor.datos), true
	}
	return 0, false
}

func booleanoDeAtributoXML(atributo atributoLeido) (bool, bool) {
	if atributo.valor.tipo >= tipoEnteroDec && atributo.valor.tipo <= 0x1f {
		return atributo.valor.datos != 0, true
	}
	return false, false
}

func flotante32AStringJava(v float32) string {
	if math.IsNaN(float64(v)) {
		return "NaN"
	}
	if math.IsInf(float64(v), 1) {
		return "Infinity"
	}
	if math.IsInf(float64(v), -1) {
		return "-Infinity"
	}
	abs := math.Abs(float64(v))
	formato := byte('f')
	if v != 0 && (abs < 1e-3 || abs >= 1e7) {
		formato = 'e'
	}
	texto := strconv.FormatFloat(float64(v), formato, -1, 32)
	if formato == 'e' {
		partes := strings.SplitN(texto, "e", 2)
		if len(partes) != 2 {
			return texto
		}
		if !strings.Contains(partes[0], ".") {
			partes[0] += ".0"
		}
		exponente, err := strconv.Atoi(partes[1])
		if err != nil {
			return texto
		}
		return partes[0] + "E" + strconv.Itoa(exponente)
	}
	if !strings.Contains(texto, ".") {
		texto += ".0"
	}
	return texto
}

func flotanteComplejoAXML(datos uint32) float32 {
	radix := (datos >> 4) & 0x3
	multiplicador := [...]float32{1.0 / 256, 1.0 / (1 << 15), 1.0 / (1 << 23), 1.0 / (1 << 31)}[radix]
	return float32(int32(datos&0xffffff00)) * multiplicador
}

func textoDeAtributoXML(atributo atributoLeido) (string, bool) {
	if atributo.hayRaw {
		return atributo.raw, true
	}
	switch atributo.valor.tipo {
	case tipoReferencia:
		return "@" + strconv.FormatInt(int64(int32(atributo.valor.datos)), 10), true
	case tipoAtributo:
		return "?" + strconv.FormatInt(int64(int32(atributo.valor.datos)), 10), true
	case tipoFlotante:
		return flotante32AStringJava(math.Float32frombits(atributo.valor.datos)), true
	case tipoDimension:
		unidad := [...]string{"px", "dip", "sp", "pt", "in", "mm"}
		indice := atributo.valor.datos & 0xf
		if indice >= uint32(len(unidad)) {
			return "", false
		}
		return flotante32AStringJava(flotanteComplejoAXML(atributo.valor.datos)) + unidad[indice], true
	case tipoFraccion:
		unidad := atributo.valor.datos & 0xf
		if unidad > 1 {
			return "", false
		}
		sufijo := "%"
		if unidad == 1 {
			sufijo = "%p"
		}
		return flotante32AStringJava(flotanteComplejoAXML(atributo.valor.datos)*100) + sufijo, true
	case tipoEnteroDec:
		return strconv.FormatInt(int64(int32(atributo.valor.datos)), 10), true
	case tipoEnteroHex:
		return "0x" + strconv.FormatUint(uint64(atributo.valor.datos), 16), true
	case tipoBooleano:
		if atributo.valor.datos != 0 {
			return "true", true
		}
		return "false", true
	case 0x1c, 0x1d, 0x1e, 0x1f:
		return "#" + strconv.FormatUint(uint64(atributo.valor.datos), 16), true
	}
	return "", false
}

// escribeTypedValueDeTema llena los campos que el dex lee después de `resolveAttribute`: data,
// resourceId y type. Solo escribe valores que vienen de la tabla; un id ausente no deja campo alguno.
func escribeTypedValueDeTema(dest *objetoDalvik, recurso, datos, tipo uint32) {
	if dest == nil {
		return
	}
	if dest.campos == nil {
		dest.campos = map[string]any{}
	}
	dest.campos["Landroid/util/TypedValue;.resourceId"] = int32(recurso)
	dest.campos["Landroid/util/TypedValue;.data"] = int32(datos)
	dest.campos["Landroid/util/TypedValue;.type"] = int32(tipo)
}

// resuelveValorDeTema sigue las referencias dentro de la tabla del APK, sin salir de ella. `?attr/x`
// apunta a un atributo del framework que no está en resources.arsc: se rechaza sin inventar color.
func resuelveValorDeTema(tabla *tablaRecursos, v valor, sigueReferencias bool, nivel int) (recurso, datos, tipo uint32, ok bool) {
	if tabla == nil || nivel >= profundidadMaxima {
		return 0, 0, 0, false
	}
	switch v.tipo {
	case tipoReferencia:
		if !sigueReferencias {
			return v.datos, v.datos, uint32(v.tipo), true
		}
		if _, _, presente := tabla.nombreDeId(v.datos); !presente {
			return 0, 0, 0, false
		}
		recurso = v.datos
		if enlace, hay := tabla.valorDeId(v.datos); hay {
			if _, d, t, bien := resuelveValorDeTema(tabla, enlace, true, nivel+1); bien {
				return recurso, d, t, true
			}
		}
		return recurso, v.datos, uint32(v.tipo), true
	case tipoAtributo:
		// un `?attr/…` del framework no está en la tabla de la app: no se fabrica su valor.
		return 0, 0, 0, false
	default:
		return 0, v.datos, uint32(v.tipo), true
	}
}

// resolveAttribute modela la lectura de un atributo del tema contra la tabla del APK. Devuelve false
// cuando el id o su destino no están en resources.arsc, con aviso y sin escribir el TypedValue.
func (m *maquinaDalvik) resolveAttributeDeTema(tema *objetoDalvik, id any, dest *objetoDalvik, sigue bool) (any, bool, error) {
	tabla := tablaDeTemaSintetico(tema)
	n, err := aInt32(id)
	if err != nil || tabla == nil {
		m.avisa("tema-sintetico: resolveAttribute(%v) sin tabla del APK; devuelve false", id)
		return int32(0), true, nil
	}
	idAttr := uint32(n)
	v, estilo, hay := valorDeAtributoTema(tema, idAttr)
	if !hay {
		m.avisa("tema-sintetico: attr %#08x no está en los estilos de resources.arsc; devuelve false", idAttr)
		return int32(0), true, nil
	}
	if sigue {
		for i := 0; i < 32 && v.tipo == tipoAtributo; i++ {
			a, ok := colorAttrD16(tema, v.datos)
			if !ok {
				m.avisa("tema-sintetico: attr %#08x apunta a un id ausente de resources.arsc; devuelve false", idAttr)
				return int32(0), true, nil
			}
			v = a
		}
		if v.tipo == tipoAtributo {
			m.avisa("tema-sintetico: attr %#08x contiene una cadena cíclica o demasiado profunda; devuelve false", idAttr)
			return int32(0), true, nil
		}
	}
	recurso, datos, tipo, bien := resuelveValorDeTema(tabla, v, sigue, 0)
	if !bien {
		m.avisa("tema-sintetico: attr %#08x apunta a un id ausente de resources.arsc; devuelve false", idAttr)
		return int32(0), true, nil
	}
	escribeTypedValueDeTema(dest, recurso, datos, tipo)
	m.avisa("tema-sintetico: attr %#08x resuelto desde style %#08x de resources.arsc (aproximación)",
		idAttr, estilo)
	return int32(1), true, nil
}

// claveEnDex dice si un literal aparece en algún pool de cadenas del programa cargado. Se usa para
// no inventar claves de los mapas inmutables de Termux: solo se modelan las que el dex trae.
func (m *maquinaDalvik) claveEnDex(clave string) bool {
	if m == nil || m.prog == nil {
		return false
	}
	// El `<clinit>` de Termux pregunta por cuatro literales y el mapa de cadenas del dex es grande.
	// Se indexa una vez, perezosamente; un hot swap llama a `invalidaIndicesMetodos`, que descarta
	// el índice junto al de métodos porque los dex de los métodos pueden cambiar.
	if m.prog.clavesDex == nil {
		claves := map[string]bool{}
		if m.prog.dex != nil {
			for _, s := range m.prog.dex.strings {
				claves[s] = true
			}
		}
		for _, cl := range m.prog.clases {
			for _, met := range cl.metodos {
				if met.dex == nil {
					continue
				}
				for _, s := range met.dex.strings {
					claves[s] = true
				}
			}
		}
		m.prog.clavesDex = claves
	}
	return m.prog.clavesDex[clave]
}

// esMapaPreferencias reconoce el `Map` que devuelve `SharedPreferences.getAll()`: lleva una copia
// del almacén en memoria para que la app lo recorra sin tocar ficheros.
func esMapaPreferencias(obj *objetoDalvik) bool {
	return obj != nil && obj.campos["preferencias.mapa"] != nil
}

// clavesDeMapaPreferencias reutiliza el ordenador común: el mapa que publica getAll se recorre con
// la misma fuente determinista que keySet, sin escribir un segundo ordenador de claves.
func clavesDeMapaPreferencias(mapa map[string]any) []any {
	return clavesDelMapa(mapa)
}

// datosDelMapa entrega el mapa de un objeto Map del modelo: el de `getAll` o un `HashMap` creado por
// la propia app. Un HashMap sin estado nace con el mapa vacío; no se inventan claves, solo se leen
// las que la app guardó con `put` o heredó de `HashMap(Map)`. Las entradas `mapa.*` que el intérprete
// sembró en los campos también cuentan: son las que el frente de colecciones publicaba antes de que
// existiera este respaldo, y perderlas sería una regresión.
func datosDelMapa(obj *objetoDalvik) map[string]any {
	if obj == nil {
		return nil
	}
	if datos, ok := obj.campos["preferencias.mapa"].(map[string]any); ok {
		return datos
	}
	if datos, ok := obj.campos["mapa.datos"].(map[string]any); ok {
		return datos
	}
	// `SavedStateRegistryImpl.<init>` guarda un LinkedHashMap en `keyToProviders` (confirmado con
	// dexdump sobre los dex de F-Droid y NewPipe). Sin reconocerlo, `entrySet` caía al cero de
	// Ljava/util/Set; y el `Set.iterator` siguiente reventaba. Se modela vacío, sin inventar claves.
	if strings.HasSuffix(obj.clase, "Ljava/util/HashMap;") ||
		strings.HasSuffix(obj.clase, "Ljava/util/LinkedHashMap;") ||
		strings.HasSuffix(obj.clase, "Ljava/util/TreeMap;") ||
		strings.HasSuffix(obj.clase, "Ljava/util/WeakHashMap;") ||
		strings.HasSuffix(obj.clase, "Ljava/util/IdentityHashMap;") ||
		strings.HasSuffix(obj.clase, "Ljava/util/concurrent/ConcurrentHashMap;") ||
		strings.HasSuffix(obj.clase, "Ljava/util/Map;") {
		if obj.campos == nil {
			obj.campos = map[string]any{}
		}
		datos := map[string]any{}
		for c, v := range obj.campos {
			if strings.HasPrefix(c, "mapa.") && c != "mapa.datos" {
				datos[strings.TrimPrefix(c, "mapa.")] = v
			}
		}
		obj.campos["mapa.datos"] = datos
		return datos
	}
	return nil
}

// siembraMapaDelBuilder convierte en respaldo del modelo las entradas que el propio cuerpo del dex
// ya escribió en los arreglos de un `MapBuilder`. No inventa contenido: solo copia las posiciones
// ocupadas, con la misma `claveDeMapa` por valor que usa el `get`, y deja que el cuerpo siga
// escribiendo en sus arreglos para que los iteradores del dex vean las entradas.
func siembraMapaDelBuilder(obj *objetoDalvik) map[string]any {
	if obj == nil {
		return nil
	}
	datos, _ := obj.campos["mapa.datos"].(map[string]any)
	if datos == nil {
		datos = map[string]any{}
	}
	var claves, valores, presencia *arregloDalvik
	for nombre, campo := range obj.campos {
		switch {
		case strings.HasSuffix(nombre, ".keysArray"):
			claves, _ = campo.(*arregloDalvik)
		case strings.HasSuffix(nombre, ".valuesArray"):
			valores, _ = campo.(*arregloDalvik)
		case strings.HasSuffix(nombre, ".presenceArray"):
			presencia, _ = campo.(*arregloDalvik)
		}
	}
	if claves != nil && valores != nil {
		n := len(claves.datos)
		if len(valores.datos) < n {
			n = len(valores.datos)
		}
		for i := 0; i < n; i++ {
			if claves.datos[i] == nil {
				continue
			}
			if presencia != nil && i < len(presencia.datos) {
				if p, ok := presencia.datos[i].(int32); ok && p < 0 {
					continue
				}
			}
			datos[claveDeMapa(claves.datos[i])] = valores.datos[i]
		}
	}
	obj.campos["mapa.datos"] = datos
	return datos
}

// esMapaModelable reconoce los objetos Map que el intérprete modela con un respaldo propio: los que
// ya lo tienen y el `MapBuilder` del dex, cuyo cuerpo guarda la entrada en arreglos internos que el
// `get` posterior no lee con la igualdad del modelo. `SnapshotStateMap` y el resto conservan su
// cuerpo: su iterador recorre esos campos internos y desviar el `put` lo dejaría vacío. Se decide por
// la forma del descriptor, sin nombres de aplicación.
func esMapaModelable(obj *objetoDalvik) bool {
	if obj == nil {
		return false
	}
	if _, hay := obj.campos["mapa.datos"]; hay {
		return true
	}
	for _, c := range []string{obj.clase, obj.claseConcreta} {
		if strings.HasSuffix(c, "MapBuilder;") {
			return true
		}
	}
	return false
}

// initSavedStateConDex ejecuta sobre `objeto` el `<init>` con cuerpo que el dex declare en `clase`.
// El stub `create` del Companion entregaba un controlador con un campo propio y sin el
// `savedStateRegistry` que el constructor del dex escribe; correr ESE cuerpo evita fabricar el
// registry. Los parámetros que no son el owner se satisfacen con objetos inertes del tipo declarado
// (callbacks que la vista previa no llega a invocar) o con el cero del primitivo. Devuelve false
// cuando el dex no trae cuerpo, para que el stub pueda conservar su forma anterior.
func (m *maquinaDalvik) initSavedStateConDex(clase string, objeto *objetoDalvik, owner any, profundidad int) bool {
	if m.prog == nil || objeto == nil || profundidad > 2 {
		return false
	}
	cl, ok := m.prog.clases[clase]
	if !ok {
		return false
	}
	var ctor *metodoDalvik
	for _, met := range cl.metodos {
		if met == nil || met.nombre != "<init>" || met.item == nil {
			continue
		}
		if ctor == nil || len(camposDelProto(met.proto)) < len(camposDelProto(ctor.proto)) {
			ctor = met
		}
	}
	if ctor == nil {
		return false
	}
	args := []any{objeto}
	tipos := []string{clase}
	for _, p := range camposDelProto(ctor.proto) {
		switch {
		case p == "Ljava/lang/Object;" || strings.HasSuffix(p, "SavedStateRegistryOwner;"):
			args = append(args, owner)
		case p != "" && strings.ContainsRune("ZBSCIJFD", rune(p[0])):
			args = append(args, valorCero(p))
		default:
			inerte := &objetoDalvik{clase: p, campos: map[string]any{}}
			m.initSavedStateConDex(p, inerte, owner, profundidad+1)
			args = append(args, inerte)
		}
		tipos = append(tipos, p)
	}
	if _, err := m.ejecutaCuerpo(clase, ctor, args, tipos); err != nil {
		m.avisa("SavedStateRegistryController.create: el <init> del dex no se pudo ejecutar: %v", err)
		return false
	}
	return true
}

// campoQueTermina busca en los campos del objeto el primero cuyo nombre acaba en el sufijo dado.
func campoQueTermina(obj *objetoDalvik, sufijo string) any {
	if obj == nil {
		return nil
	}
	for clave, valor := range obj.campos {
		if strings.HasSuffix(clave, sufijo) {
			return valor
		}
	}
	return nil
}

// registryDelOwnerSavedState devuelve el SavedStateRegistry que el dex guardó en el controlador del
// owner. No crea ninguno: si el campo no está, devuelve nil para que el getter siga cortando.
func registryDelOwnerSavedState(obj *objetoDalvik) any {
	if obj == nil {
		return nil
	}
	if registry := campoQueTermina(obj, ".savedStateRegistry"); registry != nil {
		return registry
	}
	var controlador *objetoDalvik
	for clave, valor := range obj.campos {
		if strings.HasSuffix(clave, ".mSavedStateRegistryController") ||
			strings.HasSuffix(clave, ".savedStateRegistryController") ||
			clave == "savedstate.controlador" {
			controlador, _ = valor.(*objetoDalvik)
			break
		}
	}
	if controlador == nil {
		return nil
	}
	return campoQueTermina(controlador, ".savedStateRegistry")
}

// clavesModeladasDelObjeto reúne las claves que el intérprete ya guardó en un objeto: las entradas
// `mapa.*` que lee `Map.get`, el Bundle y el editor de SharedPreferences. No inventa ninguna clave.
func clavesModeladasDelObjeto(o *objetoDalvik) map[string]any {
	datos := map[string]any{}
	for k, v := range o.campos {
		if strings.HasPrefix(k, "mapa.") {
			datos[strings.TrimPrefix(k, "mapa.")] = v
		}
	}
	for k, v := range o.bundle {
		datos[k] = v
	}
	for k, v := range o.editor {
		datos[k] = v
	}
	return datos
}

// entradasDelMapa convierte el mapa del modelo en un conjunto de `Map$Entry` con claves ordenadas.
// Lo comparten `entrySet` y el `createEntrySet` sin cuerpo que el dex de Guava llama por dentro.
func entradasDelMapa(datos map[string]any) *objetoDalvik {
	entradas := make([]any, 0, len(datos))
	for _, c := range clavesDelMapa(datos) {
		clave, _ := cadenaDe(c)
		entradas = append(entradas, &objetoDalvik{clase: "Ljava/util/Map$Entry;",
			campos: map[string]any{
				"entrada.clave": clave,
				"entrada.valor": datos[clave],
			}})
	}
	return &objetoDalvik{clase: "Ljava/util/Set;", campos: map[string]any{}, conjunto: entradas}
}

// guardaValor pone un valor con clave en el Bundle o en el editor del SharedPreferences, ya
// normalizado (texto, entero, booleano o long), para que el volcado a JSON sea el mismo en cada
// ejecución. Devuelve falso si la firma no es la de un `put*` que emulamos.
func guardaValor(destino map[string]any, nombre string, vals []any) bool {
	if len(vals) != 2 {
		return false
	}
	clave := textoDe(vals[0])
	switch nombre {
	case "putString":
		destino[clave] = textoDe(vals[1])
	case "putInt":
		n, err := aInt32(vals[1])
		if err != nil {
			return false
		}
		destino[clave] = n
	case "putBoolean":
		destino[clave] = boolDe(vals[1])
	case "putLong":
		n, err := aInt64(vals[1])
		if err != nil {
			return false
		}
		destino[clave] = n
	default:
		return false
	}
	return true
}

// boolDe lleva a booleano el valor de un registro, que en Dalvik es un entero.
func boolDe(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int32:
		return x != 0
	case int64:
		return x != 0
	}
	return false
}

// enteroDeEstado lleva a int64 un valor guardado, sin inventar: lo que no es un número vale cero,
// que es lo que devuelve una lectura de una clave ausente.
func enteroDeEstado(v any) int64 {
	switch x := v.(type) {
	case int32:
		return int64(x)
	case int64:
		return x
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		if err == nil {
			return n
		}
	}
	return 0
}

// clavesPropiedades entrega las claves de un Properties en orden determinista, como cadenas del
// intérprete. Un mapa de Go no tiene orden: sin este sort, dos ejecuciones del mismo guion podían
// recorrer el conjunto de claves en orden distinto y publicar modelos diferentes.
func clavesPropiedades(p map[string]string) []any {
	claves := make([]string, 0, len(p))
	for c := range p {
		claves = append(claves, c)
	}
	sort.Strings(claves)
	salida := make([]any, 0, len(claves))
	for _, c := range claves {
		salida = append(salida, cadenaObjeto(c))
	}
	return salida
}

// cadenaObjeto arma el String que devuelve una lectura de texto, como el que devuelve `getText`.
func cadenaObjeto(s string) *objetoDalvik {
	return &objetoDalvik{clase: "Ljava/lang/String;", campos: map[string]any{}, texto: s}
}

// hiloPrincipalSintetico devuelve el único Thread de la vista previa, creado la primera vez que se
// pide. Se guarda en la máquina para que `currentThread()` y `Looper.getThread()` den la misma
// referencia, igual que en el framework: AndroidX decide si está en el hilo principal comparando
// los dos objetos por identidad, no por su nombre.
func (m *maquinaDalvik) hiloPrincipalSintetico() *objetoDalvik {
	if m.hiloPrincipal == nil {
		m.hiloPrincipal = &objetoDalvik{clase: "Ljava/lang/Thread;",
			campos: map[string]any{"thread.nombre": "main"}}
	}
	return m.hiloPrincipal
}

func (m *maquinaDalvik) looperPrincipalSintetico() *objetoDalvik {
	if m.mainLooper == nil {
		m.mainLooper = &objetoDalvik{clase: "Landroid/os/Looper;", campos: map[string]any{}}
	}
	return m.mainLooper
}

func (m *maquinaDalvik) runtimeSintetico() *objetoDalvik {
	if m.runtime == nil {
		m.runtime = &objetoDalvik{clase: "Ljava/lang/Runtime;", campos: map[string]any{}}
	}
	return m.runtime
}

func (m *maquinaDalvik) ejecutaProcesoVirtual(request nativearm64.VirtualSubprocessRequest) *objetoDalvik {
	if request.Filesystem == nil {
		request.Filesystem = filesystemVirtualDalvik{maquina: m}
	}
	if request.ProcessLinkOptions == nil {
		options := nativearm64.NewGuestProcessLinkOptionsWithSystemProfile(
			request.Filesystem, request.WorkingDirectory, request.Executable, m.androidSystemProfile)
		request.ProcessLinkOptions = &options
	}
	resultado := nativearm64.RunVirtualProcess(request)
	registro := nativearm64.VirtualSubprocessExecution{
		Executable: request.Executable, WorkingDirectory: request.WorkingDirectory,
		Arguments: append([]string(nil), request.Arguments...), GuestUID: request.GuestUID,
		ExitCode: resultado.ExitCode, Steps: resultado.Steps,
		GuestELFAttempts: append([]nativearm64.VirtualGuestELFAttempt(nil), resultado.GuestELFAttempts...),
		GuestSystemLogs:  append([]nativearm64.GuestSystemLogEntry(nil), resultado.GuestSystemLogs...),
		Dispatched:       append([]nativearm64.VirtualShellCommandTrace(nil), resultado.Dispatched...),
	}
	registro.Stdout = copiaSalidaProceso(resultado.Stdout)
	registro.Stderr = copiaSalidaProceso(resultado.Stderr)
	if len(m.virtualProcesses) == 16 {
		copy(m.virtualProcesses, m.virtualProcesses[1:])
		m.virtualProcesses = m.virtualProcesses[:15]
	}
	m.virtualProcesses = append(m.virtualProcesses, registro)
	if m.virtualProcessID < 10000 {
		m.virtualProcessID = 10000
	} else {
		m.virtualProcessID++
	}
	return &objetoDalvik{clase: "Ljava/lang/ProcessImpl;", campos: map[string]any{
		"Ljava/lang/ProcessImpl;.pid": m.virtualProcessID,
		"process.stdout":              append([]byte(nil), resultado.Stdout...),
		"process.stderr":              append([]byte(nil), resultado.Stderr...),
		"process.exitCode":            int32(resultado.ExitCode),
	}}
}

func copiaSalidaProceso(salida []byte) []byte {
	if len(salida) > 4096 {
		salida = salida[:4096]
	}
	return append([]byte(nil), salida...)
}

func streamDeProcesoVirtual(proceso *objetoDalvik, clave string) *objetoDalvik {
	bytes, _ := proceso.campos[clave].([]byte)
	return &objetoDalvik{clase: "Ljava/io/ByteArrayInputStream;", campos: map[string]any{
		"stream.bytes": append([]byte(nil), bytes...), "stream.offset": int32(0),
	}}
}

func bytesDeStreamVirtual(stream *objetoDalvik) []byte {
	if stream == nil {
		return nil
	}
	if arreglo, ok := stream.campos["zipstream.current"].(*arregloDalvik); ok {
		bytes, _ := vistaBytesDeArregloDalvik(arreglo)
		return bytes
	}
	if arreglo, ok := stream.campos["stream.array"].(*arregloDalvik); ok {
		bytes, _ := vistaBytesDeArregloDalvik(arreglo)
		return bytes
	}
	bytes, _ := stream.campos["stream.bytes"].([]byte)
	return bytes
}

const tamanoMaximoEntradaZipGuest = 256 << 20

func (m *maquinaDalvik) lectorZipVirtual(stream *objetoDalvik) (*zip.Reader, error) {
	if stream == nil {
		return nil, fmt.Errorf("ZipInputStream nulo")
	}
	if lector := m.zipReaders[stream]; lector != nil {
		return lector, nil
	}
	arreglo, _ := stream.campos["zipstream.archive"].(*arregloDalvik)
	if arreglo == nil {
		return nil, fmt.Errorf("ZipInputStream no conserva sus bytes de entrada")
	}
	contenido, err := vistaBytesDeArregloDalvik(arreglo)
	if err != nil {
		return nil, err
	}
	lector, err := zip.NewReader(bytes.NewReader(contenido), int64(len(contenido)))
	if err != nil {
		return nil, err
	}
	if m.zipReaders == nil {
		m.zipReaders = map[*objetoDalvik]*zip.Reader{}
	}
	m.zipReaders[stream] = lector
	return lector, nil
}

func (m *maquinaDalvik) siguienteEntradaZipVirtual(stream *objetoDalvik) (*objetoDalvik, error) {
	if stream.campos["stream.closed"] == true {
		return nil, nuevaExcepcion("Ljava/io/IOException;", "Stream closed")
	}
	lector, err := m.lectorZipVirtual(stream)
	if err != nil {
		return nil, nuevaExcepcion("Ljava/util/zip/ZipException;", "%v", err)
	}
	indice, _ := aInt32(stream.campos["zipstream.index"])
	indice++
	stream.campos["zipstream.index"] = indice
	stream.campos["zipstream.offset"] = int32(0)
	if int(indice) >= len(lector.File) {
		delete(stream.campos, "zipstream.current")
		delete(stream.campos, "zipstream.name")
		return nil, nil
	}
	entrada := lector.File[indice]
	if entrada.UncompressedSize64 > tamanoMaximoEntradaZipGuest {
		return nil, nuevaExcepcion("Ljava/util/zip/ZipException;",
			"entry %q exceeds the guest extraction limit", entrada.Name)
	}
	rc, err := entrada.Open()
	if err != nil {
		return nil, nuevaExcepcion("Ljava/util/zip/ZipException;", "%v", err)
	}
	contenido, err := io.ReadAll(io.LimitReader(rc, tamanoMaximoEntradaZipGuest+1))
	errCierre := rc.Close()
	if err != nil {
		return nil, nuevaExcepcion("Ljava/util/zip/ZipException;", "%v", err)
	}
	if errCierre != nil {
		return nil, nuevaExcepcion("Ljava/util/zip/ZipException;", "%v", errCierre)
	}
	if len(contenido) > tamanoMaximoEntradaZipGuest {
		return nil, nuevaExcepcion("Ljava/util/zip/ZipException;",
			"entry %q exceeds the guest extraction limit", entrada.Name)
	}
	stream.campos["zipstream.current"] = &arregloDalvik{tipo: "[B", bytes: contenido}
	stream.campos["zipstream.name"] = entrada.Name
	stream.campos["zipstream.directory"] = entrada.FileInfo().IsDir()
	stream.campos["stream.offset"] = int32(0)
	return &objetoDalvik{clase: "Ljava/util/zip/ZipEntry;", campos: map[string]any{
		"zipentry.name": entrada.Name, "zipentry.directory": entrada.FileInfo().IsDir(),
		"zipentry.size": int64(len(contenido)),
	}}, nil
}

func leeBytesDeStreamVirtual(stream *objetoDalvik, buffer *arregloDalvik, inicio, cuenta int32) (int32, error) {
	if stream == nil || buffer == nil || buffer.tipo != "[B" {
		return 0, nuevaExcepcion("Ljava/lang/NullPointerException;", "buffer")
	}
	if inicio < 0 || cuenta < 0 || int64(inicio)+int64(cuenta) > int64(longitudArregloDalvik(buffer)) {
		return 0, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "offset=%d length=%d", inicio, cuenta)
	}
	if stream.campos["stream.closed"] == true {
		return 0, nuevaExcepcion("Ljava/io/IOException;", "Stream closed")
	}
	bytes := bytesDeStreamVirtual(stream)
	offset, _ := aInt32(stream.campos["stream.offset"])
	if cuenta == 0 {
		return 0, nil
	}
	if offset < 0 || int(offset) >= len(bytes) {
		return -1, nil
	}
	n := min(int(cuenta), len(bytes)-int(offset))
	for i := 0; i < n; i++ {
		if buffer.bytes != nil {
			buffer.bytes[int(inicio)+i] = bytes[int(offset)+i]
		} else {
			buffer.datos[int(inicio)+i] = int32(int8(bytes[int(offset)+i]))
		}
	}
	stream.campos["stream.offset"] = offset + int32(n)
	return int32(n), nil
}

func (m *maquinaDalvik) timeUnitSintetico(nombre string) *objetoDalvik {
	factores := map[string]int64{
		"NANOSECONDS":  1,
		"MICROSECONDS": 1_000,
		"MILLISECONDS": 1_000_000,
		"SECONDS":      1_000_000_000,
		"MINUTES":      60_000_000_000,
		"HOURS":        3_600_000_000_000,
		"DAYS":         86_400_000_000_000,
	}
	factor, ok := factores[nombre]
	if !ok {
		return nil
	}
	if m.timeUnits == nil {
		m.timeUnits = map[string]*objetoDalvik{}
	}
	if unidad := m.timeUnits[nombre]; unidad != nil {
		return unidad
	}
	unidad := &objetoDalvik{clase: "Ljava/util/concurrent/TimeUnit;", campos: map[string]any{
		"timeUnit.nombre": nombre,
		"timeUnit.nanos":  factor,
	}}
	m.timeUnits[nombre] = unidad
	return unidad
}

func (m *maquinaDalvik) classLoaderSintetico() *objetoDalvik {
	if m.classLoader == nil {
		m.classLoader = &objetoDalvik{clase: "Ljava/lang/ClassLoader;", campos: map[string]any{
			"classLoader.apk": true,
		}}
	}
	return m.classLoader
}

func multiplicaInt64Saturado(valor, factor int64) int64 {
	if valor == 0 || factor == 0 {
		return 0
	}
	maximo := int64(^uint64(0) >> 1)
	minimo := -maximo - 1
	if valor > 0 && factor > 0 && valor > maximo/factor ||
		valor < 0 && factor < 0 && valor < maximo/factor {
		return maximo
	}
	if valor > 0 && factor < 0 && factor < minimo/valor ||
		valor < 0 && factor > 0 && valor < minimo/factor {
		return minimo
	}
	return valor * factor
}

func handlerNoCapturadoDelHilo(hilo *objetoDalvik) *objetoDalvik {
	if hilo == nil {
		return nil
	}
	if handler, ok := hilo.campos["thread.uncaughtExceptionHandler"].(*objetoDalvik); ok {
		return handler
	}
	if hilo.campos == nil {
		hilo.campos = map[string]any{}
	}
	// ThreadGroup implementa Thread.UncaughtExceptionHandler y es el handler del hilo cuando no se
	// instala uno propio ni uno global. El modelo conserva una instancia con la misma identidad.
	handler := &objetoDalvik{clase: "Ljava/lang/ThreadGroup;", campos: map[string]any{
		"emulador.threadGroupDefault": true,
	}}
	hilo.campos["thread.uncaughtExceptionHandler"] = handler
	return handler
}

func errorDeExcepcionNoCapturada(hilo, lanzada any) error {
	threadName := "thread"
	if t, ok := hilo.(*objetoDalvik); ok {
		if nombre, existe := t.campos["thread.nombre"].(string); existe && nombre != "" {
			threadName = nombre
		}
	}
	obj, ok := lanzada.(*objetoDalvik)
	if !ok || obj == nil {
		return fmt.Errorf("uncaught exception on %s: Throwable nulo", threadName)
	}
	var describe func(*objetoDalvik, map[*objetoDalvik]bool) string
	describe = func(actual *objetoDalvik, vistos map[*objetoDalvik]bool) string {
		if actual == nil {
			return "Throwable nulo"
		}
		if vistos[actual] {
			return claseCorta(actual.clase) + " (ciclo en la causa)"
		}
		vistos[actual] = true
		mensaje := actual.mensajeExcepcion
		if mensaje == "" {
			mensaje, _ = actual.campos["Ljava/lang/Throwable;.detailMessage"].(string)
		}
		descripcion := claseCorta(actual.clase)
		if mensaje != "" {
			descripcion += ": " + mensaje
		}
		if causa, ok := actual.campos["Ljava/lang/Throwable;.cause"].(*objetoDalvik); ok && causa != nil {
			descripcion += " (caused by " + describe(causa, vistos) + ")"
		}
		return descripcion
	}
	descripcion := describe(obj, map[*objetoDalvik]bool{})
	return fmt.Errorf("uncaught exception on %s: %s", threadName, descripcion)
}

// markerInerteNativo y markerInerteWeb son campos que los stubs ponen en los objetos sintéticos
// para que las llamadas posteriores se atiendan como inertes sin enumerar cada método de la API.
// No llevan contenido: solo identifican la familia del objeto y permiten no repetir el aviso.
const (
	markerInerteNativo         = "emulador.inerteNativo"
	markerInerteWeb            = "emulador.inerteWeb"
	markerServicioCargador     = "emulador.serviceLoader"
	markerServicioIterador     = "emulador.serviceLoader.iterator"
	markerInerteAudio          = "emulador.inerteAudio"
	markerInerteAccesibilidad  = "emulador.inerteAccesibilidad"
	markerInerteNotificaciones = "emulador.inerteNotificaciones"
)

// stubsFrameworkActivos es un interruptor de prueba: a false simula el emulador anterior a estos
// stubs, para que la falsificación pueda reproducir el error del ejecutor nulo. En producción vale
// siempre true; ninguna orden del preview lo cambia.
var stubsFrameworkActivos = true

// objetoInerte arma una referencia no nula del tipo dado, marcada como inerte. El emulador no carga
// bibliotecas, no abre páginas ni inventa contenido: es solo un objeto sobre el que la app puede
// seguir llamando sin caer en el guardián de receptor nulo.
func objetoInerte(clase, marca string) *objetoDalvik {
	return &objetoDalvik{clase: clase, campos: map[string]any{marca: clase}}
}

// viewModelStoreSintetico entrega el store inerte con el mapa que el propio dex lee en `getOrPut`.
// El decorador de ViewModel de la navegación3 pide el store al dueño y encadena `Map.get`/`Map.put`
// sobre su campo `map`; sin él el receptor llegaba nulo y la composición cortaba antes del Text.
// El mapa nace vacío: no se siembra ningún ViewModel ni contenido, solo la estructura que el dex
// espera encontrar en ese campo.
func viewModelStoreSintetico() *objetoDalvik {
	return &objetoDalvik{clase: "Landroidx/lifecycle/ViewModelStore;", campos: map[string]any{
		"Landroidx/lifecycle/ViewModelStore;.map": &objetoDalvik{clase: "Ljava/util/Map;",
			campos: map[string]any{}},
	}}
}

// composeVacioObjeto devuelve el marcador Empty de Compose, uno por ejecución. El cuerpo de un
// composable compara por identidad el resultado de `rememberedValue` con `Companion.getEmpty` para
// decidir si crea el valor recordado; con dos objetos distintos cree que ya hay uno cacheado y le
// entrega el marcador al cálculo, que no tiene `invoke` y deja el State nulo. Un único objeto hace
// que la comparación dé igual y el dex construya su propia lambda, sin nombrar clase alguna.
func (m *maquinaDalvik) composeVacioObjeto() *objetoDalvik {
	if m.composeVacio == nil {
		m.composeVacio = objetoInerte("Ljava/lang/Object;", "compose.vacio")
	}
	return m.composeVacio
}

// avisaInerte registra un aviso de familia con el nombre con el que la app llamó a la API.
func (m *maquinaDalvik) avisaInerte(familia, metodo string) {
	m.avisa("%s: %s", familia, metodo)
}

// nombreInerte compone el nombre legible de una llamada inerte: la clase del objeto si viene de una
// instancia, y si no el primer candidato (la clase que declara el método).
func nombreInerte(candidatos []string, obj *objetoDalvik, nombre string) string {
	if obj != nil {
		return claseCorta(obj.clase) + "." + nombre
	}
	for _, c := range candidatos {
		if c != "" {
			return claseCorta(c) + "." + nombre
		}
	}
	return nombre
}

// conexionLigada marca el ServiceConnection que `bindService` registró. No lleva contenido: solo
// distingue la conexión viva de un objeto del mismo tipo que nadie ligó.
const conexionLigada = "emulador.conexionLigada"

// registraConexion guarda el ServiceConnection entregado a bindService. No hay servicio detrás: la
// referencia mantiene la identidad para que un desligado o un callback reconozcan el mismo objeto.
func (m *maquinaDalvik) registraConexion(conexion *objetoDalvik) {
	if conexion == nil {
		return
	}
	for _, registrada := range m.conexiones {
		if registrada == conexion {
			return
		}
	}
	m.conexiones = append(m.conexiones, conexion)
	conexion.campos[conexionLigada] = true
}

// desregistraConexion quita la marca y la referencia de un ServiceConnection ligado.
func (m *maquinaDalvik) desregistraConexion(conexion *objetoDalvik) {
	if conexion == nil {
		return
	}
	delete(conexion.campos, conexionLigada)
	for i, registrada := range m.conexiones {
		if registrada == conexion {
			m.conexiones = append(m.conexiones[:i], m.conexiones[i+1:]...)
			return
		}
	}
}

// esConexionServicio reconoce un ServiceConnection por la marca que puso bindService o por su tipo
// del framework, para aceptar los callbacks vacíos heredados del framework.
func esConexionServicio(obj *objetoDalvik) bool {
	if obj == nil {
		return false
	}
	if _, ligada := obj.campos[conexionLigada]; ligada {
		return true
	}
	return strings.HasSuffix(obj.clase, "Landroid/content/ServiceConnection;")
}

// avisaCompose reserva una plaza en el registro para el texto que el composable publicó. El tope
// general de avisos no debe poder borrar la única medición que distingue una composición real de una
// pantalla dibujada a mano: si el registro está lleno, el aviso de Compose toma la última plaza.
func (m *maquinaDalvik) avisaCompose(formato string, args ...any) {
	texto := fmt.Sprintf(formato, args...)
	if m.vistos[texto] {
		return
	}
	if m.vistos == nil {
		m.vistos = map[string]bool{}
	}
	if len(m.avisos) >= avisosMaximos && len(m.avisos) > 0 {
		m.vistos[texto] = true
		indice := len(m.avisos) - 1
		reemplazado := m.avisos[indice]
		m.avisos[indice] = texto
		if reemplazado != texto && len(m.diagnosticos) > 0 {
			conservados := m.diagnosticos[:0]
			for _, diagnostico := range m.diagnosticos {
				if diagnostico.Mensaje != reemplazado {
					conservados = append(conservados, diagnostico)
				}
			}
			m.diagnosticos = conservados
		}
		return
	}
	m.avisa("%s", texto)
}

// composeSetContent es el único arranque de una composición. El Function2 se toma del argumento que
// el dex declaró como tal en la firma y se registra por identidad: no se busca por el nombre de la
// clase que lo envuelve. Se ejecuta su cuerpo del dex con el Composer que entrega esta máquina.
func (m *maquinaDalvik) composeSetContent(ref *dexMethod, vals []any) (any, bool, error) {
	var raiz *objetoDalvik
	for i, p := range ref.proto.params {
		if p != "Lkotlin/jvm/functions/Function2;" || i >= len(vals) {
			continue
		}
		if obj, ok := vals[i].(*objetoDalvik); ok && obj != nil {
			raiz = obj
			break
		}
	}
	if raiz == nil {
		return nil, false, nil
	}
	clase := raiz.clase
	if raiz.claseConcreta != "" {
		clase = raiz.claseConcreta
	}
	met := m.buscaMetodo(clase, "invoke", "(Landroidx/compose/runtime/Composer;I)Ljava/lang/Object;")
	if met == nil {
		return nil, false, nil
	}
	comp := m.composicionDe()
	comp.activa = true
	comp.raices[raiz] = true
	comp.composer = m.composerSintetico()
	comp.ranuras = nil
	comp.pila = append(comp.pila, raiz)
	defer func() { comp.pila = comp.pila[:len(comp.pila)-1] }()
	if _, err := m.ejecutaCuerpo(clase, met, []any{raiz, comp.composer, int32(0)},
		[]string{clase, "Landroidx/compose/runtime/Composer;", "I"}); err != nil {
		return nil, true, fmt.Errorf("en compose setContent: %w", err)
	}
	return nil, true, nil
}

// Los campos con los que el dex de `ProvidedValue` guarda el local y el valor que entrega. Las claves
// son las que `claveCampo` forma para cualquier campo: dueño y nombre, sin nombres de aplicación.
const campoProveidoLocal = "Landroidx/compose/runtime/ProvidedValue;.compositionLocal"
const campoProveidoValor = "Landroidx/compose/runtime/ProvidedValue;.providedValue"

// valoresProveidos extrae de un arreglo del dex los `ProvidedValue` que traen el par local/valor.
// Los huecos que no traen el local se descartan: no se inventa ningún proveedor.
func valoresProveidos(v any) []*objetoDalvik {
	ar, ok := v.(*arregloDalvik)
	if !ok || ar == nil {
		return nil
	}
	salida := make([]*objetoDalvik, 0, len(ar.datos))
	for _, dato := range ar.datos {
		pv, ok := dato.(*objetoDalvik)
		if !ok || pv == nil || pv.campos[campoProveidoLocal] == nil {
			continue
		}
		salida = append(salida, pv)
	}
	return salida
}

// consumeProveido devuelve lo que el proveedor más reciente entregó para ese local. La comparación
// es por identidad del objeto que el dex leyó del campo, sin mirar su clase ni su nombre.
// valorPorDefecto ejecuta el `Function0` que Compose guardó en el `defaultValueHolder` del local.
// La ruta se recorre por campos del propio dex, sin mirar clases de la APK ni nombres de locales.
// Un local cuyo valor por defecto lanza (por ejemplo el que exige un proveedor de densidad) no
// entrega nada: se mantiene el camino anterior en vez de propagar esa excepción.
func (m *maquinaDalvik) valorPorDefecto(local any) (any, bool) {
	obj, ok := local.(*objetoDalvik)
	if !ok || obj == nil {
		return nil, false
	}
	comp := m.composicionDe()
	if comp.enDefecto {
		return nil, false
	}
	h, ok := obj.campos["Landroidx/compose/runtime/CompositionLocal;.defaultValueHolder"].(*objetoDalvik)
	if !ok || h == nil {
		return nil, false
	}
	d, ok := h.campos["Landroidx/compose/runtime/LazyValueHolder;.current$delegate"].(*objetoDalvik)
	if !ok || d == nil {
		return nil, false
	}
	fn, ok := d.campos["Lkotlin/SynchronizedLazyImpl;.initializer"].(*objetoDalvik)
	if !ok || fn == nil {
		return nil, false
	}
	clase := fn.clase
	if fn.claseConcreta != "" {
		clase = fn.claseConcreta
	}
	met := m.buscaMetodo(clase, "invoke", "()Ljava/lang/Object;")
	if met == nil || met.item == nil {
		return nil, false
	}
	comp.enDefecto = true
	defer func() { comp.enDefecto = false }()
	v, err := m.ejecutaCuerpo(clase, met, []any{fn}, []string{clase})
	if err != nil || v == nil {
		return nil, false
	}
	return v, true
}

func (m *maquinaDalvik) consumeProveido(local any) (any, bool) {
	obj, ok := local.(*objetoDalvik)
	if !ok || obj == nil {
		return nil, false
	}
	comp := m.composicionDe()
	for i := len(comp.proveidos) - 1; i >= 0; i-- {
		marco := comp.proveidos[i]
		for j := len(marco) - 1; j >= 0; j-- {
			pv := marco[j]
			if pv == nil || pv.campos[campoProveidoLocal] != obj {
				continue
			}
			return pv.campos[campoProveidoValor], true
		}
	}
	return nil, false
}

const localVistaAndroidCompose = "Landroidx/compose/ui/platform/AndroidCompositionLocals_androidKt;.LocalView"

// esLocalVistaAndroid reconoce por identidad el CompositionLocal que el código de AndroidX
// declara como LocalView. El nombre de clase/archivo procede del framework de Compose incluido en
// el DEX; no depende de nombres de la aplicación.
func (m *maquinaDalvik) esLocalVistaAndroid(local any) bool {
	obj, ok := local.(*objetoDalvik)
	if !ok || obj == nil || m.prog == nil {
		return false
	}
	cl, ok := m.prog.clases["Landroidx/compose/ui/platform/AndroidCompositionLocals_androidKt;"]
	if !ok {
		return false
	}
	vista, _ := cl.estaticos[localVistaAndroidCompose].(*objetoDalvik)
	return vista != nil && vista == obj
}

// vistaComposeSintetica representa el ComposeView raíz del host Android y expone los propietarios
// que AndroidX consulta con ViewTree*Owner.get(LocalView.current). Estos objetos son estado real de
// la ejecución: la Activity que se ejecuta es quien implementa los tres contratos de propietario.
func (m *maquinaDalvik) vistaComposeSintetica() *objetoDalvik {
	comp := m.composicionDe()
	if comp.vistaRaiz != nil {
		return comp.vistaRaiz
	}
	vista := &objetoDalvik{clase: "Landroidx/compose/ui/platform/ComposeView;", campos: map[string]any{}}
	if m.actividad != nil {
		vista.campos["viewtree.owner:Landroidx/lifecycle/ViewTreeLifecycleOwner;"] = m.actividad
		vista.campos["viewtree.owner:Landroidx/lifecycle/ViewTreeViewModelStoreOwner;"] = m.actividad
		vista.campos["viewtree.owner:Landroidx/savedstate/ViewTreeSavedStateRegistryOwner;"] = m.actividad
		vista.campos["viewtree.owner:Landroidx/activity/ViewTreeOnBackPressedDispatcherOwner;"] = m.actividad
	}
	comp.vistaRaiz = vista
	return vista
}

// ejecutaContenidoMovible invoca el contenido que el propio dex guardó en un `MovableContent`
// registrado con `Composer.insertMovableContent`. El Composer real ejecuta ese contenido al aplicar
// el movable content; la vista previa no tiene applier y el contenido quedaba registrado sin nunca
// correrse. Se busca el campo `.content` por sufijo y el `invoke` por su proto, sin nombres de la
// aplicación ni texto inventado. La marca evita volver a ejecutar el mismo objeto en otra inserción.
// El segundo argumento de `insertMovableContent` es el contenido que el dex entregó: cuando el
// `invoke` del cuerpo pide tres Object, ese valor ocupa el índice 0 por el proto, no por el nombre
// de la clase que lo recibe; el Composer ocupa el índice 1 y el cero del entero el índice 2.
func (m *maquinaDalvik) ejecutaContenidoMovible(registrado any, composer *objetoDalvik, entregado any) error {
	mc, ok := registrado.(*objetoDalvik)
	if !ok || mc == nil || mc.campos["compose.movibleEjecutado"] == true {
		return nil
	}
	var contenido any
	for clave, valor := range mc.campos {
		if strings.HasSuffix(clave, "MovableContent;.content") || strings.HasSuffix(clave, ".$content") {
			contenido = valor
			break
		}
	}
	fn, ok := contenido.(*objetoDalvik)
	if !ok || fn == nil {
		return nil
	}
	mc.campos["compose.movibleEjecutado"] = true
	// `ComposableLambdaImpl` guarda el cuerpo real en `_block`; si no está, el cuerpo es el propio
	// objeto registrado. En los dos casos se invoca con el Composer y el cero que el dex entrega.
	destino := fn
	if bloque, ok := fn.campos["Landroidx/compose/runtime/internal/ComposableLambdaImpl;._block"].(*objetoDalvik); ok && bloque != nil {
		destino = bloque
	}
	clase := destino.clase
	if destino.claseConcreta != "" {
		clase = destino.claseConcreta
	}
	// El `invoke` del contenido no tiene una firma fija: R8 deja variantes con `Void`, con el
	// Composer y con tipos Object. Se elige el que declare un Composer y se le entregan los
	// argumentos que el propio proto pide: el Composer, el cero de `I` y el nulo de los martes.
	// Si no hay variante con Composer, se toma la de tres Object: el contenido entregado por el
	// dex manda en el índice 0, sin depender de qué clase sintética lo reciba.
	var elegido *metodoDalvik
	var tresObjetos *metodoDalvik
	for i := 0; i < 32 && elegido == nil; i++ {
		cl, ok := m.prog.clases[clase]
		if !ok {
			break
		}
		claves := make([]string, 0, len(cl.metodos))
		for k := range cl.metodos {
			claves = append(claves, k)
		}
		sort.Strings(claves)
		for _, k := range claves {
			met := cl.metodos[k]
			if met.nombre != "invoke" || met.item == nil {
				continue
			}
			if strings.Contains(met.proto, "Composer") {
				elegido = met
			} else if tresObjetos == nil {
				ps := camposDelProto(met.proto)
				if len(ps) == 3 && ps[0] == "Ljava/lang/Object;" &&
					ps[1] == "Ljava/lang/Object;" && ps[2] == "Ljava/lang/Object;" {
					tresObjetos = met
				}
			}
			if elegido != nil {
				break
			}
		}
		if elegido != nil || tresObjetos != nil || cl.super == "" || cl.super == clase {
			break
		}
		clase = cl.super
	}
	if elegido == nil && tresObjetos != nil {
		// Los tres índice se llenan con lo que el dex puso en la captura y en la llamada: el
		// contenido entregado a `insertMovableContent`, el Composer de esta máquina y el cero del
		// entero que el propio dex envuelve como `Integer`. No se inventa contenido ni pantalla.
		cero := &objetoDalvik{clase: "Ljava/lang/Integer;", campos: map[string]any{
			"Ljava/lang/Integer;.value": int32(0),
		}}
		_, err := m.ejecutaCuerpo(clase, tresObjetos,
			[]any{destino, entregado, composer, cero},
			[]string{clase, "Ljava/lang/Object;", "Ljava/lang/Object;", "Ljava/lang/Object;"})
		return err
	}
	if elegido == nil {
		return nil
	}
	tipos := camposDelProto(elegido.proto)
	args := []any{destino}
	for _, t := range tipos {
		switch {
		case strings.Contains(t, "Composer"):
			args = append(args, composer)
		case t == "I":
			args = append(args, int32(0))
		default:
			args = append(args, nil)
		}
	}
	argTipos := append([]string{clase}, tipos...)
	_, err := m.ejecutaCuerpo(clase, elegido, args, argTipos)
	return err
}

// modelaAnimacion atiende el subconjunto de `Animatable`/`AnimationState` que las transiciones de
// Compose usan para decidir si hay que seguir recomponiendo. El preview no tiene hilos ni reloj de
// pared: la animación converge en el instante en que el dex pide `animateTo`. El valor final se
// escribe en el objeto que el propio dex creó y se anota un paso en la cola del reloj lógico con la
// misma primitiva que usan los `postDelayed`: así el avance de la animación queda registrado en el
// guion sin inventar textos, nombres de APK ni tiempo real.
func (m *maquinaDalvik) modelaAnimacion(ref *dexMethod, receptor any, vals []any) (any, bool) {
	owner := ref.owner
	esAnimatable := strings.HasSuffix(owner, "Landroidx/compose/animation/core/AnimationState;") ||
		strings.HasSuffix(owner, "Landroidx/compose/animation/core/Animatable;")
	// El tipo de AnimationState es interno de Compose; se reconoce por el objeto que el propio
	// `Animatable` guarda, no por un nombre de la aplicación.
	obj, _ := receptor.(*objetoDalvik)
	if obj == nil && len(vals) > 0 {
		// `animateTo$default` es estático: el Animatable viaja como primer argumento.
		obj, _ = vals[0].(*objetoDalvik)
	}
	if obj == nil || !esAnimatable {
		return nil, false
	}
	if _, hay := obj.campos["animacion.valor"]; !hay && !strings.HasSuffix(owner, "Animatable;") {
		return nil, false
	}

	estadoDe := func(o *objetoDalvik) *objetoDalvik {
		if e, ok := o.campos["animacion.estado"].(*objetoDalvik); ok && e != nil {
			return e
		}
		e := &objetoDalvik{clase: "Landroidx/compose/runtime/MutableState;", campos: map[string]any{
			"estado.valor": o.campos["animacion.valor"],
		}}
		o.campos["animacion.estado"] = e
		return e
	}
	converge := func(o *objetoDalvik, objetivo any) {
		o.campos["animacion.objetivo"] = objetivo
		o.campos["animacion.valor"] = objetivo
		o.campos["animacion.activa"] = int32(0)
		estadoDe(o).campos["estado.valor"] = objetivo
		if o.campos["animacion.paso"] == nil {
			o.campos["animacion.paso"] = int32(1)
			// Un solo tic por Animatable: la animación ya convergió, la tarea solo deja constancia
			// del paso lógico y reafirma el estado estable si el guion avanza el reloj.
			m.programa(m.ahora()+16, "animacion", nil, func() error {
				o.campos["animacion.activa"] = int32(0)
				estadoDe(o).campos["estado.valor"] = o.campos["animacion.objetivo"]
				return nil
			})
		}
	}

	switch ref.name {
	case "<init>":
		if len(vals) > 0 {
			obj.campos["animacion.valor"] = vals[0]
			obj.campos["animacion.objetivo"] = vals[0]
			obj.campos["animacion.activa"] = int32(0)
			estadoDe(obj)
		}
		return nil, true
	case "animateTo", "animateTo$default", "animateDecay", "animateDecay$default":
		objetivo := any(nil)
		if strings.HasSuffix(ref.name, "$default") {
			if len(vals) > 1 {
				objetivo = vals[1]
			}
		} else if len(vals) > 0 {
			objetivo = vals[0]
		}
		converge(obj, objetivo)
		return objetoInerte("Lkotlin/Unit;", "kotlin.unit"), true
	case "isRunning", "getIsRunning":
		if activo, ok := obj.campos["animacion.activa"].(int32); ok {
			return activo, true
		}
		return int32(0), true
	case "getValue":
		return obj.campos["animacion.valor"], true
	case "getTargetValue":
		return obj.campos["animacion.objetivo"], true
	case "asState":
		return estadoDe(obj), true
	}
	return nil, false
}

// composeComposer atiende los métodos que el cuerpo del composable llama sobre el Composer entregado.
// Los valores devueltos son los que hacen que el cuerpo siga por la rama que ejecuta el contenido:
// `shouldExecute` y `changedInstance` deben dar verdadero para que no se salte al final del grupo.
func (m *maquinaDalvik) composeComposer(obj *objetoDalvik, nombre, proto string, vals []any) (any, bool, error) {
	switch nombre {
	case "getApplyCoroutineContext":
		// El Composer del host aporta un contexto base no nulo. El preview no instala dispatcher ni
		// ejecuta tareas; LaunchedEffect publica esa frontera por separado, pero APIs como
		// rememberCoroutineScope sí necesitan el EmptyCoroutineContext válido para construir su scope.
		return &objetoDalvik{clase: "Lkotlin/coroutines/EmptyCoroutineContext;", campos: map[string]any{}}, true, nil
	case "shouldExecute", "changed", "changedInstance", "getInserting":
		return true, true, nil
	case "getDefaultsInvalid":
		return false, true, nil
	case "startRestartGroup", "startDefaults":
		return obj, true, nil
	case "startReplaceGroup":
		// Cada `remember` del compilador abre un grupo con una clave entera del dex. Apilar la clave
		// da una identidad estable al slot, sin nombres de clase ni texto inventado.
		comp := m.composicionDe()
		clave := ""
		if len(vals) > 0 {
			clave = claveGrupoCompose(vals[0])
		}
		comp.grupos = append(comp.grupos, clave)
		// slotActual no se recalcula aquí: pertenece al `rememberedValue` que lo leyó. Recalcularlo
		// con el sitio en curso hacía que `updateRememberedValue` escribiera bajo otra clave y el
		// valor quedara invisible para la lectura que lo originó (medido con DESAJUSTE).
		return nil, true, nil
	case "endReplaceGroup", "endRestartGroup", "endDefaults":
		comp := m.composicionDe()
		if len(comp.grupos) > 0 {
			comp.grupos = comp.grupos[:len(comp.grupos)-1]
		}
		return nil, true, nil
	case "startProviders", "startProvider":
		// El cuerpo del dex de `CompositionLocalProvider` abre el marco antes de invocar el
		// contenido y lo cierra al volver. Los `ProvidedValue` ya llevan el local y el valor que
		// el propio dex les puso en `provides`.
		var marco []*objetoDalvik
		if len(vals) > 0 {
			if nombre == "startProviders" {
				marco = valoresProveidos(vals[0])
			} else if pv, ok := vals[0].(*objetoDalvik); ok && pv != nil &&
				pv.campos[campoProveidoLocal] != nil {
				marco = []*objetoDalvik{pv}
			}
		}
		comp := m.composicionDe()
		comp.proveidos = append(comp.proveidos, marco)
		return nil, true, nil
	case "endProviders", "endProvider":
		comp := m.composicionDe()
		if len(comp.proveidos) > 0 {
			comp.proveidos = comp.proveidos[:len(comp.proveidos)-1]
		}
		return nil, true, nil
	case "insertMovableContent":
		if len(vals) > 0 {
			var entregado any
			if len(vals) > 1 {
				entregado = vals[1]
			}
			if err := m.ejecutaContenidoMovible(vals[0], obj, entregado); err != nil {
				return nil, true, err
			}
		}
		return nil, true, nil
	case "consume":
		if len(vals) > 0 {
			guardaBooleanoLocal := func(v any) {
				if b, ok := v.(*objetoDalvik); ok && b != nil {
					if bit, hay := b.campos["Ljava/lang/Boolean;.value"]; hay {
						if n, ok := bit.(int32); ok {
							m.composicionDe().booleanoLocal = n
						}
					}
				}
			}
			if v, hay := m.consumeProveido(vals[0]); hay {
				guardaBooleanoLocal(v)
				return v, true, nil
			}
			if m.esLocalVistaAndroid(vals[0]) {
				return m.vistaComposeSintetica(), true, nil
			}
			if v, hay := m.valorPorDefecto(vals[0]); hay {
				guardaBooleanoLocal(v)
				return v, true, nil
			}
		}
		return m.recursosSinteticos(), true, nil
	case "getApplier":
		return objetoInerte("Landroidx/compose/runtime/Applier;", markerInerteWeb), true, nil
	case "rememberedValue":
		// Compose compara por identidad el resultado con `Companion.getEmpty()`. La primera vuelta
		// entrega el marcador Empty y el dex calcula y guarda su valor; las siguientes devuelven el
		// valor guardado en ese mismo slot, para que la animación vea un estado estable y converja.
		comp := m.composicionDe()
		clave := slotComposeDevuelto(comp)
		if len(comp.grupos) == 0 {
			comp.slotsSinGrupo++
		}
		comp.slotActual = clave
		if v, hay := comp.recordados[clave]; hay && v != nil {
			return v, true, nil
		}
		return m.composeVacioObjeto(), true, nil
	case "updateRememberedValue":
		comp := m.composicionDe()
		clave := comp.slotActual
		if clave == "" {
			clave = slotComposeDevuelto(comp)
		}
		if len(vals) > 0 {
			// Un valor nulo no es un valor recordado: el marcador Empty es lo que el dex compara
			// para decidir que debe calcular el suyo. Cachear el nulo entregaba un receptor nulo
			// al `update` del siguiente composable que compartía el slot.
			if vals[0] == nil {
				delete(comp.recordados, clave)
			} else {
				comp.recordados[clave] = vals[0]
			}
		}
		return nil, true, nil
	case "getRecomposeScope", "getCurrent",
		"skipToGroupEnd", "useNode", "startReusableNode", "createNode", "endNode",
		"startMove", "endMove", "startGroup", "endGroup", "recordUsed":
		return nil, true, nil
	default:
		if strings.HasSuffix(proto, ")Z") {
			return false, true, nil
		}
		return nil, true, nil
	}
}

// valorDerivadoCompose calcula un DerivedState llamando al Function0 que el propio dex guardó.
// Compose real registra lecturas y cachea según snapshots; el preview no tiene ese motor, pero la
// primera lectura debe devolver el valor calculado por la lambda, en vez de ejecutar el getter de
// snapshot sin sus registros y recibir nil. La lambda y sus dependencias salen del objeto de estado,
// sin conocer Navigation ni la aplicación que lo use.
func (m *maquinaDalvik) valorDerivadoCompose(receptor any) (any, bool, error) {
	obj, ok := receptor.(*objetoDalvik)
	if !ok || obj == nil || m.prog == nil {
		return nil, false, nil
	}
	var calculo *objetoDalvik
	for campo, valor := range obj.campos {
		if strings.HasSuffix(campo, "DerivedSnapshotState;.calculation") {
			calculo, _ = valor.(*objetoDalvik)
			break
		}
	}
	if calculo == nil {
		return nil, false, nil
	}
	const calculando = "compose.derivedStateCalculating"
	if obj.campos[calculando] == true {
		return nil, false, nil
	}
	clase := calculo.clase
	if calculo.claseConcreta != "" {
		clase = calculo.claseConcreta
	}
	cl, existe := m.prog.clases[clase]
	if !existe {
		return nil, false, nil
	}
	var metodo *metodoDalvik
	if candidato := cl.metodos["invoke()Ljava/lang/Object;"]; candidato != nil && candidato.item != nil {
		metodo = candidato
	} else {
		claves := make([]string, 0, len(cl.metodos))
		for clave, candidato := range cl.metodos {
			if candidato != nil && candidato.nombre == "invoke" && candidato.item != nil &&
				len(camposDelProto(candidato.proto)) == 0 {
				claves = append(claves, clave)
			}
		}
		sort.Strings(claves)
		if len(claves) > 0 {
			metodo = cl.metodos[claves[0]]
		}
	}
	if metodo == nil {
		return nil, false, nil
	}
	obj.campos[calculando] = true
	defer delete(obj.campos, calculando)
	valor, err := m.ejecutaCuerpo(clase, metodo, []any{calculo}, []string{clase})
	if err != nil {
		return nil, true, err
	}
	m.avisaCompose("compose:DerivedState: lambda del dex recalculada; no se modelan snapshots ni invalidación")
	return valor, true, nil
}

// ejecutaLambdaCompose ejecuta el cuerpo tipado de una lambda composable que el DEX pasó a una API
// diferida. Si el objeto es el wrapper estándar de Compose, se toma su bloque real; los argumentos
// y sus tipos salen de la firma compilada, sin asumir una clase de app concreta.
func (m *maquinaDalvik) ejecutaLambdaCompose(fn any, argumentos []any) error {
	obj, ok := fn.(*objetoDalvik)
	if !ok || obj == nil || m.prog == nil {
		return fmt.Errorf("la lambda diferida no es un objeto Dalvik")
	}
	bloque := obj
	for campo, valor := range obj.campos {
		if strings.HasSuffix(campo, "ComposableLambdaImpl;._block") {
			if real, ok := valor.(*objetoDalvik); ok && real != nil {
				bloque = real
			}
			break
		}
	}
	clase := bloque.clase
	if bloque.claseConcreta != "" {
		clase = bloque.claseConcreta
	}
	cl, existe := m.prog.clases[clase]
	if !existe {
		return fmt.Errorf("la clase concreta de la lambda %s no está en el dex", claseCorta(clase))
	}
	var elegido *metodoDalvik
	mejorPuntuacion := -1
	claves := make([]string, 0, len(cl.metodos))
	for clave := range cl.metodos {
		claves = append(claves, clave)
	}
	sort.Strings(claves)
	for _, clave := range claves {
		metodo := cl.metodos[clave]
		if metodo == nil || metodo.item == nil || !strings.HasPrefix(metodo.nombre, "invoke") {
			continue
		}
		parametros := camposDelProto(metodo.proto)
		if len(parametros) != len(argumentos) {
			continue
		}
		puntuacion := 0
		coincide := true
		for i, tipo := range parametros {
			switch argumento := argumentos[i].(type) {
			case *objetoDalvik:
				if argumento == nil {
					continue
				}
				claseArg := argumento.claseConcreta
				if claseArg == "" {
					claseArg = argumento.clase
				}
				if tipo == claseArg || tipo == argumento.clase {
					puntuacion += 4
				} else if tipo == "Ljava/lang/Object;" {
					puntuacion++
				} else if tipo == "Landroidx/compose/runtime/Composer;" &&
					argumento.campos[marcadorComposer] == true {
					puntuacion += 4
				} else {
					coincide = false
				}
			case int32:
				if tipo == "I" {
					puntuacion += 4
				} else if tipo == "Ljava/lang/Object;" {
					puntuacion++
				} else {
					coincide = false
				}
			case int64:
				if tipo == "J" {
					puntuacion += 4
				} else {
					coincide = false
				}
			default:
				coincide = false
			}
		}
		if coincide && puntuacion > mejorPuntuacion {
			elegido, mejorPuntuacion = metodo, puntuacion
		}
	}
	if elegido == nil {
		return fmt.Errorf("%s no declara invoke con %d argumentos compatibles", claseCorta(clase), len(argumentos))
	}
	args := append([]any{bloque}, argumentos...)
	tipos := append([]string{clase}, camposDelProto(elegido.proto)...)
	_, err := m.ejecutaCuerpo(clase, elegido, args, tipos)
	return err
}

// argumentosRanuraScaffold determina la forma de la ranura desde el invoke tipado de la lambda.
// Este dato puede diferir del FunctionN declarado en un overload de Material3; el contenido de
// Scaffold recibe PaddingValues y los slots visuales reciben solo Composer.
func (m *maquinaDalvik) argumentosRanuraScaffold(fn any, padding, composer any) ([]any, error) {
	obj, ok := fn.(*objetoDalvik)
	if !ok || obj == nil || m.prog == nil {
		return nil, fmt.Errorf("la ranura no es una lambda Dalvik")
	}
	bloque := obj
	for campo, valor := range obj.campos {
		if strings.HasSuffix(campo, "ComposableLambdaImpl;._block") {
			if real, ok := valor.(*objetoDalvik); ok && real != nil {
				bloque = real
			}
			break
		}
	}
	clase := bloque.clase
	if bloque.claseConcreta != "" {
		clase = bloque.claseConcreta
	}
	cl, existe := m.prog.clases[clase]
	if !existe {
		return nil, fmt.Errorf("la clase concreta de la ranura %s no está en el dex", claseCorta(clase))
	}
	for _, met := range cl.metodos {
		if met == nil || met.item == nil || !strings.HasPrefix(met.nombre, "invoke") {
			continue
		}
		p := camposDelProto(met.proto)
		if len(p) == 3 && p[0] == "Landroidx/compose/foundation/layout/PaddingValues;" &&
			p[1] == "Landroidx/compose/runtime/Composer;" && p[2] == "I" {
			return []any{padding, composer, int32(0)}, nil
		}
		if len(p) == 2 && p[0] == "Landroidx/compose/runtime/Composer;" && p[1] == "I" {
			return []any{composer, int32(0)}, nil
		}
	}
	return nil, fmt.Errorf("%s no declara una ranura Compose tipada como (Composer, flags) o (PaddingValues, Composer, flags)", claseCorta(clase))
}

// transicionComposeTarget lee el estado destino que el propio Transition dejó en su State. El
// estado inicial es el único que se ejecuta aquí; el preview no tiene el reloj ni el applier para
// mantener ambos extremos de una transición.
func transicionComposeTarget(valor any) any {
	transicion, ok := valor.(*objetoDalvik)
	if !ok || transicion == nil {
		return nil
	}
	for campo, estadoValor := range transicion.campos {
		if !strings.HasSuffix(campo, "Transition;.targetState$delegate") {
			continue
		}
		estado, ok := estadoValor.(*objetoDalvik)
		if !ok || estado == nil {
			return nil
		}
		return estado.campos["estado.valor"]
	}
	return nil
}

// composeText publica el texto que el dex entregó al composable `Text`. No elige ni escribe la cadena:
// la recibe ya resuelta de `stringResource`, que a su vez la leyó de la tabla del APK.
func (m *maquinaDalvik) composeText(vals []any) (any, bool, error) {
	comp := m.composicionDe()
	if !comp.activa || len(comp.pila) == 0 || len(vals) == 0 {
		return nil, false, nil
	}
	texto := textoDe(vals[0])
	if texto == "" {
		return nil, false, nil
	}
	comp.emitidos = append(comp.emitidos, texto)
	m.avisaCompose("compose:Text:%s", texto)
	return nil, true, nil
}

// atiendeCompose es el enganche semántico que se llama desde `invoca`. Devuelve `ok=false` cuando la
// llamada no pertenece a una composición viva y debe seguir el camino normal del dex o de los stubs.
func (m *maquinaDalvik) atiendeCompose(ref *dexMethod, receptor any, vals []any) (any, bool, error) {
	if ref == nil {
		return nil, false, nil
	}
	proto := descDeProto(ref.proto)
	// La firma `(Landroidx/lifecycle/Lifecycle$State;)Z` identifica `Lifecycle.State.isAtLeast` sin
	// depender del nombre: en esta APK el method_id llega con el nombre corrupto, así que buscar por
	// `isAtLeast` nunca despacha. El cero es lo que espera `SavedStateRegistryController.performRestore`
	// para no cortar el `onCreate` de la actividad. `getCurrentState` NO se toca: devolver RESUMED
	// aquí hacía estallar «Restarter must be created only during owner's initialization stage».
	if proto == "(Landroidx/lifecycle/Lifecycle$State;)Z" {
		return false, true, nil
	}
	// Los casos de Compose solo existen dentro de una composición ya arrancada: fuera de ella una
	// app que use Kotlin o Lifecycle no debe cambiar de camino (medido en NewPipe, que se adelantaba
	// 151 pasos al despachar `TypeIntrinsics` como si fuese Compose).
	if m.composicion == nil || !m.composicion.activa {
		if ref.owner == "Landroidx/activity/compose/ComponentActivityKt;" &&
			strings.HasPrefix(ref.name, "setContent") {
			return m.composeSetContent(ref, vals)
		}
		return nil, false, nil
	}
	// Seleccion del contenido de una escena responsive: el compilador capturo el booleano a cero,
	// pero el CompositionLocal de la composicion entrego verdadero. Solo se sustituye el primer
	// argumento cuando el proto empieza por Z y el penultimo argumento es el Composer de esta
	// maquina; no se lee ningun nombre de la APK y no se inventa contenido.
	if len(vals) >= 5 && strings.HasPrefix(proto, "(Z") && strings.HasSuffix(proto, ")Lkotlin/Unit;") &&
		m.composicion.booleanoLocal == 1 {
		if bit, ok := vals[0].(int32); ok && bit == 0 {
			if comp, ok := vals[len(vals)-2].(*objetoDalvik); ok && comp != nil && comp.campos[marcadorComposer] == true {
				vals[0] = int32(1)
			}
		}
	}
	switch {
	case ref.owner == "Landroidx/compose/runtime/EffectsKt;" && ref.name == "LaunchedEffect":
		// El preview no tiene un scheduler ni un runtime de coroutines. Ejecutar la lambda como una
		// llamada ordinaria violaría su contrato de suspensión; se omite el efecto y se informa para
		// que la pantalla no se presente como si sus tareas asíncronas hubieran corrido.
		m.avisaCompose("compose:LaunchedEffect: coroutine no ejecutada en el preview")
		return nil, true, nil
	case ref.owner == "Landroidx/compose/animation/AnimatedContentKt;" &&
		ref.name == "AnimatedContent" && len(vals) >= 7:
		// AnimatedContent entrega el contenido de cada estado a un LayoutNode que el preview no
		// mide. Para la primera instantánea se invoca el callback real del estado destino de su
		// Transition, con el Composer actual. No se simulan transiciones, colocación ni medidas.
		if vals[0] == nil || vals[5] == nil || vals[6] == nil {
			return nil, false, nil
		}
		if transicion, ok := vals[0].(*objetoDalvik); ok && transicion != nil &&
			transicion.campos["compose.animatedContentInicialEjecutado"] == true {
			return nil, true, nil
		}
		estadoDestino := transicionComposeTarget(vals[0])
		if estadoDestino == nil {
			return nil, false, nil
		}
		var alcance any
		for _, recordado := range m.composicionDe().recordados {
			obj, ok := recordado.(*objetoDalvik)
			if ok && obj != nil && strings.Contains(obj.clase, "AnimatedContentScope") {
				alcance = obj
				break
			}
		}
		if alcance == nil {
			alcance = &objetoDalvik{clase: "Landroidx/compose/animation/AnimatedContentScope;", campos: map[string]any{}}
		}
		transicion, _ := vals[0].(*objetoDalvik)
		if transicion != nil {
			transicion.campos["compose.animatedContentInicialEjecutado"] = true
			registrada := false
			for _, anterior := range m.composicionDe().transiciones {
				if anterior == transicion {
					registrada = true
					break
				}
			}
			if !registrada {
				m.composicionDe().transiciones = append(m.composicionDe().transiciones, transicion)
			}
		}
		if err := m.ejecutaLambdaCompose(vals[5], []any{alcance, estadoDestino, vals[6], int32(0)}); err != nil {
			return nil, true, fmt.Errorf("AnimatedContent no pudo ejecutar el contenido inicial del dex: %w", err)
		}
		m.avisaCompose("compose:AnimatedContent: se ejecutó el estado destino inicial; no se modelan transición ni medición")
		return nil, true, nil
	case ref.owner == "Landroidx/compose/foundation/lazy/LazyDslKt;" &&
		strings.HasPrefix(ref.name, "LazyColumn"):
		if err := m.ejecutaBuilderLazyColumn(ref, vals); err != nil {
			return nil, true, fmt.Errorf("LazyColumn no pudo ejecutar el builder del dex: %w", err)
		}
		m.avisaCompose("compose:LazyColumn: builder y primeros elementos ejecutados; no se modelan medida ni recorte del viewport")
		return nil, true, nil
	case strings.HasPrefix(ref.owner, "Landroidx/compose/foundation/lazy/LazyListScope") &&
		(ref.name == "item$default" || ref.name == "item" || ref.name == "items"):
		atendida, err := m.ejecutaRegistroLazy(ref, receptor, vals)
		if atendida || err != nil {
			return nil, true, err
		}
	case ref.owner == "Landroidx/compose/material3/ListItemKt;" && strings.HasPrefix(ref.name, "ListItem"):
		if err := m.ejecutaRanurasComposable(ref, vals); err != nil {
			return nil, true, fmt.Errorf("ListItem no pudo ejecutar sus ranuras: %w", err)
		}
		return nil, true, nil
	case ref.owner == "Landroidx/compose/material3/ButtonKt;" && strings.HasPrefix(ref.name, "Button"):
		m.registraClicDeButton(ref, vals)
		if err := m.ejecutaRanurasComposable(ref, vals); err != nil {
			return nil, true, fmt.Errorf("Button no pudo ejecutar su contenido: %w", err)
		}
		return nil, true, nil
	case strings.HasPrefix(ref.owner, "Landroidx/compose/material3/") &&
		strings.HasPrefix(ref.name, "Scaffold"):
		// Material3 usa SubcomposeLayout para medir Scaffold. El preview aún no ejecuta políticas
		// de medida; si espera al applier, ninguna ranura (ni el contenido principal) llega a correr.
		// Ejecutamos las lambdas composables que declara la firma, con el Composer y una instancia
		// neutra de PaddingValues para la ranura Function3. No se simulan medidas ni colocación.
		if err := m.ejecutaRanurasScaffold(ref, vals); err != nil {
			return nil, true, fmt.Errorf("Scaffold no pudo ejecutar sus ranuras composables: %w", err)
		}
		m.avisaCompose("compose:Scaffold: ranuras ejecutadas; medidas y colocación no modeladas")
		return nil, true, nil
	case ref.owner == "Landroidx/compose/runtime/ComposablesKt;" && ref.name == "getCurrentCompositeKeyHashCode" && ref.proto.returnType == "J" && len(ref.proto.params) == 2 && ref.proto.params[0] == "Landroidx/compose/runtime/Composer;" && ref.proto.params[1] == "I" && len(vals) == 2:
		// The tracked group path identifies model slots, not the full Android Composer internals.
		// Use a deterministic hash of the actual model path, not an arbitrary null long.
		if c, ok := vals[0].(*objetoDalvik); ok && c != nil && c.campos[marcadorComposer] == true {
			var h uint64
			for _, g := range m.composicionDe().grupos {
				n, e := strconv.ParseInt(g, 10, 64)
				if e != nil {
					continue
				}
				h = (h<<3 | h>>61) ^ uint64(n)
			}
			m.avisaCompose("compose: CompositeKeyHashCode de la ruta de grupos del modelo (aproximacion)")
			return int64(h), true, nil
		}
	case ref.owner == "Landroidx/compose/runtime/ComposablesKt;" &&
		ref.name == "getCurrentCompositeKeyHash" && len(vals) == 2:
		// El modelo asigna identidad de slot por método y grupos Compose; no tiene el hash interno
		// del Recomposer. Se devuelve una clave raíz estable para APIs que exigen un entero durante
		// la composición y se declara la aproximación en el registro.
		m.avisaCompose("compose:clave de composición: se usa la clave raíz estable 0 (aproximación)")
		return int32(0), true, nil
	case ref.owner == "Landroidx/compose/runtime/ComposerKt;" && ref.name == "isTraceInProgress":
		return false, true, nil
	case ref.owner == "Landroidx/compose/runtime/Composer$Companion;" && ref.name == "getEmpty":
		return m.composeVacioObjeto(), true, nil
	case (ref.owner == "Landroidx/compose/runtime/State;" ||
		ref.owner == "Landroidx/compose/runtime/MutableState;") &&
		ref.name == "getValue" && len(vals) == 0:
		// El cuerpo del dex de `MutableState.getValue` lee el campo real de su implementación,
		// que el estado modelado por `mutableStateOf` no tiene: el valor se guarda en
		// `estado.valor`. Sin este enganche el cuerpo devuelve nulo y la navegación cae. El method_id
		// del dex puede declarar el método en `State` o en `MutableState` según quién lo invoca.
		if obj, ok := receptor.(*objetoDalvik); ok && obj != nil {
			if v, hay := obj.campos["estado.valor"]; hay {
				return v, true, nil
			}
		}

		if valor, atendido, err := m.valorDerivadoCompose(receptor); atendido || err != nil {
			return valor, atendido, err
		}
	case (ref.owner == "Landroidx/compose/runtime/State;" ||
		ref.owner == "Landroidx/compose/runtime/MutableState;") &&
		ref.name == "setValue" && len(vals) == 1:
		// El cuerpo del dex de `MutableState.setValue` escribe los registros de un snapshot que la
		// vista previa no modela: el `getValue` posterior seguía leyendo el valor inicial y el
		// composable que la app guardó en el estado (por ejemplo el contenido de un `Content`) no
		// llegaba a quien lo observaba. Se escribe el mismo campo `estado.valor` que siembra
		// `mutableStateOf`, solo en estados modelados por esta máquina, sin inventar contenido.
		if obj, ok := receptor.(*objetoDalvik); ok && obj != nil {
			if _, hay := obj.campos["estado.valor"]; hay {
				obj.campos["estado.valor"] = vals[0]
				return nil, true, nil
			}
		}
	case ref.name == "getValue" && proto == "()Ljava/lang/Object;" &&
		strings.HasSuffix(ref.owner, "Lkotlinx/coroutines/flow/StateFlow;"):
		// El StateFlow inerte no trae cuerpo en el dex para `getValue`. Publica el valor corriente
		// sembrado: el mismo objeto que `collectAsStateWithLifecycle` entrega al State modelado.
		if obj, ok := receptor.(*objetoDalvik); ok && obj != nil && obj.campos["compose.lazyStateFlow"] != nil {
			if v, hay := obj.campos["estado.valor"]; hay && v != nil {
				m.avisa("StateFlow.getValue: el flujo inerte publica el valor corriente sembrado (aproximación)")
				return v, true, nil
			}
		}
	case ref.owner == "Landroidx/compose/runtime/SnapshotStateKt;" &&
		(ref.name == "mutableStateOf" || ref.name == "mutableStateOf$default"):
		// Un `mutableStateOf` sin modelo devolvía el cero y el objeto que lo recibía como
		// `MutableState` llegaba nulo al `State.getValue` siguiente. Se guarda el valor inicial
		// que el propio dex entregó, sin inventar contenido ni depender de la app.
		valor := any(nil)
		if len(vals) > 0 {
			valor = vals[0]
		}
		return &objetoDalvik{clase: "Landroidx/compose/runtime/MutableState;", campos: map[string]any{
			"estado.valor": valor,
		}}, true, nil
	case strings.HasSuffix(ref.owner, "RememberSerializableKt;") ||
		strings.HasSuffix(ref.owner, "RememberSaveableKt;"):
		// `rememberSaveable` y `rememberSerializable` calculan el valor con su `Function0` cuando
		// no hay estado guardado del que restaurar. La vista previa no tiene saved state: invoca
		// ese cálculo para entregar el objeto que el propio dex construyó, sin inventar uno.
		for i, p := range ref.proto.params {
			if p != "Lkotlin/jvm/functions/Function0;" || i >= len(vals) {
				continue
			}
			if fn, ok := vals[i].(*objetoDalvik); ok && fn != nil {
				// El `check-cast` a `Function0` deja la interfaz en `clase`; el cuerpo del
				// cálculo vive en la clase concreta, igual que en el despacho de ViewModel.
				claseFn := fn.clase
				if fn.claseConcreta != "" {
					claseFn = fn.claseConcreta
				}
				met := m.buscaMetodo(claseFn, "invoke", "()Ljava/lang/Object;")
				if met != nil && met.item != nil {
					res, err := m.ejecutaCuerpo(claseFn, met, []any{fn}, []string{claseFn})
					return res, true, err
				}
			}
		}
	case ref.owner == "Lkotlin/jvm/internal/TypeIntrinsics;" &&
		strings.HasPrefix(ref.name, "beforeCheckcastToFunctionOfArity"):
		if len(vals) > 0 {
			return vals[0], true, nil
		}
		return nil, true, nil
	case (strings.HasSuffix(ref.owner, "SelectableKt;") ||
		strings.HasSuffix(ref.owner, "ClickableKt;")) &&
		(strings.HasPrefix(ref.name, "selectable-") ||
			strings.HasPrefix(ref.name, "clickable-") ||
			strings.HasPrefix(ref.name, "combinedClickable-")):
		// NavigationBarItem usa selectable, no clickable. El `Function0` que recibe es la acción
		// real del destino; se guarda con un idRef sintético y se deja que el cuerpo del dex
		// construya el Modifier, porque sustituirlo cambiaría la geometría ya medida.
		for i, p := range ref.proto.params {
			if p != "Lkotlin/jvm/functions/Function0;" || i >= len(vals) {
				continue
			}
			if fn, ok := vals[i].(*objetoDalvik); ok && fn != nil {
				comp := m.composicionDe()
				clave := fmt.Sprintf("%#08x", 0xfd000001+uint32(len(comp.clics)))
				comp.clics = append(comp.clics, clicCompose{clave: clave, fn: fn})
				m.avisaCompose("compose:Click:%s", clave)
			}
		}
		return nil, false, nil
	case ref.owner == "Landroidx/compose/material3/TextKt;" && strings.HasPrefix(ref.name, "Text-"):
		return m.composeText(vals)
	}
	if obj, ok := receptor.(*objetoDalvik); ok && obj.campos[marcadorComposer] == true {
		return m.composeComposer(obj, ref.name, proto, vals)
	}
	return nil, false, nil
}

const clavePadreVista = "vista.parent"

// atiendePropietarioVista implementa la búsqueda de propietario que AndroidX hace desde una View
// hasta sus padres. El propietario es estado del árbol, no texto ni una heurística por aplicación.
// ejecutaRanurasScaffold despacha las ranuras composables de Material3 desde la firma del método,
// sin depender de la versión concreta de Scaffold ni de posiciones fijas de argumentos. Las
// ranuras Function2 reciben Composer/flags; el contenido Function3 recibe PaddingValues, Composer
// y flags. El objeto de padding solo permite ejecutar el DEX de contenido, no aporta geometría.
func (m *maquinaDalvik) ejecutaRanurasScaffold(ref *dexMethod, vals []any) error {
	if ref == nil || len(ref.proto.params) != len(vals) {
		return fmt.Errorf("la firma de Scaffold no coincide con sus argumentos")
	}
	composerIndex := -1
	for i, tipo := range ref.proto.params {
		if tipo == "Landroidx/compose/runtime/Composer;" {
			composerIndex = i
			break
		}
	}
	if composerIndex < 0 {
		return fmt.Errorf("la firma no declara Composer")
	}
	composer, ok := vals[composerIndex].(*objetoDalvik)
	if !ok || composer == nil || composer.campos[marcadorComposer] != true {
		return fmt.Errorf("Scaffold recibió un Composer ajeno a la composición activa")
	}
	padding := &objetoDalvik{clase: "Landroidx/compose/foundation/layout/PaddingValues;", campos: map[string]any{}}
	for i, tipo := range ref.proto.params {
		switch tipo {
		case "Lkotlin/jvm/functions/Function2;":
		case "Lkotlin/jvm/functions/Function3;":
		default:
			continue
		}
		if vals[i] == nil || vals[i] == int32(0) {
			continue
		}
		args, err := m.argumentosRanuraScaffold(vals[i], padding, composer)
		if err != nil {
			return fmt.Errorf("ranura %d (%s): %w", i, tipo, err)
		}
		comp := m.composicionDe()
		comp.ranuras = append(comp.ranuras, ranuraCompose{
			fn: vals[i], args: append([]any(nil), args...),
		})
		if err := m.ejecutaLambdaCompose(vals[i], args); err != nil {
			return fmt.Errorf("ranura %d (%s): %w", i, tipo, err)
		}
	}
	return nil
}

// ejecutaRanurasComposable publica las lambdas hijas de componentes material3 cuya implementación
// normal queda diferida a SubcomposeLayout. La firma tipada de cada lambda determina su scope; los
// scopes sintéticos son solo portadores, no una simulación de layout.
func (m *maquinaDalvik) ejecutaRanurasComposable(ref *dexMethod, vals []any) error {
	if ref == nil || len(ref.proto.params) != len(vals) {
		return fmt.Errorf("la firma no coincide con los argumentos")
	}
	var composer *objetoDalvik
	for i, tipo := range ref.proto.params {
		if tipo == "Landroidx/compose/runtime/Composer;" {
			composer, _ = vals[i].(*objetoDalvik)
			break
		}
	}
	if composer == nil || composer.campos[marcadorComposer] != true {
		return fmt.Errorf("la ranura recibió un Composer ajeno a la composición activa")
	}
	for i, tipo := range ref.proto.params {
		if tipo != "Lkotlin/jvm/functions/Function2;" && tipo != "Lkotlin/jvm/functions/Function3;" {
			continue
		}
		if vals[i] == nil || vals[i] == int32(0) {
			continue
		}
		args, err := m.argumentosRanuraCompose(vals[i], composer)
		if err != nil {
			return fmt.Errorf("ranura %d (%s): %w", i, tipo, err)
		}
		if err := m.ejecutaLambdaCompose(vals[i], args); err != nil {
			return fmt.Errorf("ranura %d (%s): %w", i, tipo, err)
		}
	}
	return nil
}

func (m *maquinaDalvik) registraClicDeButton(ref *dexMethod, vals []any) {
	if ref == nil || len(ref.proto.params) != len(vals) {
		return
	}
	indiceEnabled := -1
	for i, tipo := range ref.proto.params {
		if tipo == "Z" {
			indiceEnabled = i
			break
		}
	}
	if indiceEnabled >= 0 {
		enabled, _ := vals[indiceEnabled].(int32)
		if enabled == 0 {
			predeterminado := false
			for i := len(ref.proto.params) - 1; i >= 0; i-- {
				if ref.proto.params[i] != "I" {
					continue
				}
				if mascara, ok := vals[i].(int32); ok && mascara&(1<<indiceEnabled) != 0 {
					predeterminado = true
				}
				break
			}
			if !predeterminado {
				return
			}
		}
	}
	for i, tipo := range ref.proto.params {
		if tipo != "Lkotlin/jvm/functions/Function0;" || i >= len(vals) {
			continue
		}
		fn, ok := vals[i].(*objetoDalvik)
		if !ok || fn == nil {
			continue
		}
		comp := m.composicionDe()
		clave := fmt.Sprintf("%#08x", 0xfd000001+uint32(len(comp.clics)))
		comp.clics = append(comp.clics, clicCompose{
			clave: clave, fn: fn, asociaTexto: true, indiceTexto: len(comp.emitidos),
		})
		return
	}
}

func (m *maquinaDalvik) argumentosRanuraCompose(fn any, composer *objetoDalvik) ([]any, error) {
	obj, ok := fn.(*objetoDalvik)
	if !ok || obj == nil {
		return nil, fmt.Errorf("la ranura no es una lambda Dalvik")
	}
	bloque := obj
	for campo, valor := range obj.campos {
		if strings.HasSuffix(campo, "ComposableLambdaImpl;._block") {
			if real, ok := valor.(*objetoDalvik); ok && real != nil {
				bloque = real
			}
			break
		}
	}
	clase := bloque.clase
	if bloque.claseConcreta != "" {
		clase = bloque.claseConcreta
	}
	cl := m.prog.clases[clase]
	if cl == nil {
		return nil, fmt.Errorf("la clase concreta %s no está en el dex", claseCorta(clase))
	}
	for _, met := range cl.metodos {
		if met == nil || met.item == nil || !strings.HasPrefix(met.nombre, "invoke") {
			continue
		}
		p := camposDelProto(met.proto)
		if len(p) < 2 || p[len(p)-2] != "Landroidx/compose/runtime/Composer;" || p[len(p)-1] != "I" {
			continue
		}
		args := make([]any, len(p))
		for i := range p {
			switch {
			case i == len(p)-2:
				args[i] = composer
			case i == len(p)-1:
				args[i] = int32(0)
			case p[i] == "I":
				args[i] = int32(0)
			default:
				args[i] = &objetoDalvik{clase: p[i], campos: map[string]any{}}
			}
		}
		return args, nil
	}
	return nil, fmt.Errorf("%s no declara un invoke composable con Composer", claseCorta(clase))
}

// ejecutaBuilderLazyColumn corre el builder LazyListScope que la app escribió en el dex. El scope
// almacena su Composer para que item/items despachen sus lambdas de contenido sin un applier.
func (m *maquinaDalvik) ejecutaBuilderLazyColumn(ref *dexMethod, vals []any) error {
	if ref == nil || len(ref.proto.params) != len(vals) {
		return fmt.Errorf("la firma de LazyColumn no coincide con sus argumentos")
	}
	var composer *objetoDalvik
	indiceContenido := -1
	for i, tipo := range ref.proto.params {
		if tipo == "Landroidx/compose/runtime/Composer;" {
			composer, _ = vals[i].(*objetoDalvik)
		}
		if tipo == "Lkotlin/jvm/functions/Function1;" {
			indiceContenido = i
		}
	}
	if composer == nil || composer.campos[marcadorComposer] != true {
		return fmt.Errorf("LazyColumn recibió un Composer ajeno a la composición activa")
	}
	if indiceContenido < 0 || vals[indiceContenido] == nil {
		return fmt.Errorf("la firma no contiene el builder Function1 de LazyListScope")
	}
	if identidad, ok := vals[indiceContenido].(*objetoDalvik); !ok || identidad == nil {
		return fmt.Errorf("el builder LazyListScope no es un objeto Dalvik")
	}
	comp := m.composicionDe()
	if comp.lazyBuilders == nil {
		comp.lazyBuilders = map[string]bool{}
	}
	claveCallsite := fmt.Sprintf("%s:%s:%d", comp.sitioIdentidad, m.metodoActual, comp.pcActual)
	if comp.lazyBuilders[claveCallsite] {
		return nil
	}
	comp.lazyBuilders[claveCallsite] = true
	scope := &objetoDalvik{clase: "Landroidx/compose/foundation/lazy/LazyListScope;", campos: map[string]any{
		"compose.lazyComposer": composer,
	}}
	if err := m.ejecutaLambdaCompose(vals[indiceContenido], []any{scope}); err != nil {
		return fmt.Errorf("builder LazyListScope: %w", err)
	}
	return nil
}

// ejecutaRegistroLazy ejecuta los callbacks composables registrados por item/items. Las listas se
// limitan a ocho filas de muestra: el preview aún no mide elementos ni conoce cuántos caben en el
// viewport, y el tope acota trabajo para listas de tamaño arbitrario.
func (m *maquinaDalvik) ejecutaRegistroLazy(ref *dexMethod, receptor any, vals []any) (bool, error) {
	if ref == nil || len(ref.proto.params) != len(vals) {
		return false, nil
	}
	scope, ok := receptor.(*objetoDalvik)
	if !ok || scope == nil || scope.clase != "Landroidx/compose/foundation/lazy/LazyListScope;" {
		return false, nil
	}
	composer, _ := scope.campos["compose.lazyComposer"].(*objetoDalvik)
	if composer == nil {
		return false, fmt.Errorf("LazyListScope no conserva el Composer del builder")
	}
	callbackTipo := "Lkotlin/jvm/functions/Function3;"
	cantidad := 1
	indiceCantidad := -1
	if ref.name == "items" {
		callbackTipo = "Lkotlin/jvm/functions/Function4;"
		for i, tipo := range ref.proto.params {
			if tipo == "I" && indiceCantidad < 0 {
				indiceCantidad = i
			}
		}
		if indiceCantidad >= 0 {
			if n, ok := vals[indiceCantidad].(int32); ok && n >= 0 {
				cantidad = int(n)
			}
		}
		if cantidad > 8 {
			cantidad = 8
		}
	}
	var callback any
	for i, tipo := range ref.proto.params {
		if tipo == callbackTipo && i < len(vals) {
			callback = vals[i]
		}
	}
	if callback == nil || callback == int32(0) {
		return true, nil
	}
	itemScope := &objetoDalvik{clase: "Landroidx/compose/foundation/lazy/LazyItemScope;", campos: map[string]any{}}
	for i := 0; i < cantidad; i++ {
		var args []any
		if callbackTipo == "Lkotlin/jvm/functions/Function3;" {
			args = []any{itemScope, composer, int32(0)}
		} else {
			args = []any{itemScope, int32(i), composer, int32(0)}
		}
		if err := m.ejecutaLambdaCompose(callback, args); err != nil {
			return true, fmt.Errorf("callback %s[%d]: %w", ref.name, i, err)
		}
		if callbackTipo == "Lkotlin/jvm/functions/Function3;" {
			break
		}
	}
	return true, nil
}

func (m *maquinaDalvik) atiendePropietarioVista(ref dexMethod, vals []any) (any, bool, error) {
	tipo, ok := map[string]string{
		"Landroidx/lifecycle/ViewTreeLifecycleOwner;":              "Landroidx/lifecycle/LifecycleOwner;",
		"Landroidx/lifecycle/ViewTreeViewModelStoreOwner;":         "Landroidx/lifecycle/ViewModelStoreOwner;",
		"Landroidx/savedstate/ViewTreeSavedStateRegistryOwner;":    "Landroidx/savedstate/SavedStateRegistryOwner;",
		"Landroidx/activity/ViewTreeOnBackPressedDispatcherOwner;": "Landroidx/activity/OnBackPressedDispatcherOwner;",
	}[ref.owner]
	if !ok {
		return nil, false, nil
	}
	clave := "viewtree.owner:" + ref.owner
	switch ref.name {
	case "get":
		if len(vals) != 1 || len(ref.proto.params) != 1 || ref.proto.params[0] != "Landroid/view/View;" ||
			ref.proto.returnType != tipo {
			return nil, false, nil
		}
		vista, ok := vals[0].(*objetoDalvik)
		if !ok || vista == nil {
			return nil, false, nil
		}
		vistos := map[*objetoDalvik]bool{}
		for vista != nil && !vistos[vista] {
			vistos[vista] = true
			if propietario, existe := vista.campos[clave]; existe {
				return propietario, true, nil
			}
			vista, _ = vista.campos[clavePadreVista].(*objetoDalvik)
		}
		return nil, true, nil
	case "set":
		if len(vals) != 2 || len(ref.proto.params) != 2 || ref.proto.params[0] != "Landroid/view/View;" ||
			ref.proto.params[1] != tipo || ref.proto.returnType != "V" {
			return nil, false, nil
		}
		vista, ok := vals[0].(*objetoDalvik)
		if !ok || vista == nil {
			return nil, false, nil
		}
		if vista.campos == nil {
			vista.campos = map[string]any{}
		}
		if vals[1] == nil {
			delete(vista.campos, clave)
		} else {
			vista.campos[clave] = vals[1]
		}
		return nil, true, nil
	}
	return nil, false, nil
}

// atiendeSecuencia modela la secuencia infinita que `generateSequence` de Kotlin construye sobre
// un Function0 del propio dex. Se llama desde `invoca` antes de buscar cuerpo en el dex: el cuerpo
// de `SequencesKt.generateSequence` arma un iterador que la vista previa no sabe poblar y el
// `Iterator.hasNext` siguiente recibía un receptor nulo. No se inventa ningún valor: cada `next`
// ejecuta el `invoke()Ljava/lang/Object;` del Function0 que el dex entregó. El tope de 64 evita que
// una búsqueda que nunca halla su clave se quede dentro de la vista previa. Los marcadores viven
// en el objeto, así que no se nombra ninguna clase de la APK medida.
func (m *maquinaDalvik) atiendeSecuencia(nombre, proto string, receptor any, vals []any) (any, bool, error) {
	// `Random.nextInt` de Kotlin remata en `ThreadLocalRandom.current()`, que la vista previa no
	// modela y dejaba un receptor nulo en el `getClass` siguiente. La semilla de la máquina es
	// determinista y el resultado se acota alto exclusivo del propio argumento del dex, sin
	// inventar estado del hilo ni leer reloj.
	if nombre == "nextInt" && (proto == "()I" || proto == "(I)I") {
		if obj, ok := receptor.(*objetoDalvik); ok && obj != nil && strings.Contains(obj.clase, "Random") {
			if len(vals) == 0 {
				m.avisa("Random.nextInt: se devuelve el valor determinista 12345 (aproximación)")
				return int32(12345), true, nil
			}
			if len(vals) == 1 {
				if tope, err := aInt32(vals[0]); err == nil && tope > 0 {
					m.avisa("Random.nextInt: se devuelve un valor determinista acotado (aproximación)")
					return int32(12345) % tope, true, nil
				}
			}
		}
	}
	if nombre == "generateSequence" && strings.HasSuffix(proto, ")Lkotlin/sequences/Sequence;") {
		// la sobrecarga de un solo argumento trae el Function0; la de dos, la semilla y la
		// función que la transforma. Se toma el objeto que el dex entregó como proveedor.
		for _, v := range vals {
			if proveedor, ok := v.(*objetoDalvik); ok && proveedor != nil {
				return &objetoDalvik{clase: "Lkotlin/sequences/Sequence;", campos: map[string]any{
					"secuencia.proveedor": proveedor,
				}}, true, nil
			}
		}
	}
	obj, _ := receptor.(*objetoDalvik)
	if obj == nil {
		return nil, false, nil
	}
	if obj.campos["secuencia.proveedor"] != nil {
		switch {
		case nombre == "iterator" && len(vals) == 0:
			return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{
				"iterador.proveedor":  obj.campos["secuencia.proveedor"],
				"iterador.entregados": int32(0),
			}, iterando: []any{}}, true, nil
		case nombre == "constrainOnce" && len(vals) == 0:
			return obj, true, nil
		}
	}
	if obj.campos["iterador.proveedor"] != nil && len(vals) == 0 {
		const topeSecuencia = int32(64)
		switch nombre {
		case "hasNext":
			entregados, _ := obj.campos["iterador.entregados"].(int32)
			return boolAInt(entregados < topeSecuencia), true, nil
		case "next":
			proveedor, _ := obj.campos["iterador.proveedor"].(*objetoDalvik)
			entregados, _ := obj.campos["iterador.entregados"].(int32)
			obj.campos["iterador.entregados"] = entregados + 1
			if proveedor == nil {
				return nil, true, nil
			}
			met := m.buscaMetodo(proveedor.clase, "invoke", "()Ljava/lang/Object;")
			if met == nil {
				return nil, true, nil
			}
			v, err := m.ejecutaCuerpo(proveedor.clase, met, []any{proveedor},
				[]string{proveedor.clase})
			return v, true, err
		}
	}
	return nil, false, nil
}

// Claves del modelo del contexto de AndroidX. Viven en el mapa de campos del objeto con nombres que
// no son de `field_ids`, así que no pueden confundirse con un `iget` del dex.
const (
	claveOyentesContexto   = "oyentesContextoPreview"
	claveContextoEntregado = "contextoEntregadoPreview"
)

// atiendeContextoDisponible guarda los `OnContextAvailableListener` al registrarlos y los dispara
// en `dispatchOnContextAvailable`, que es donde el dex de AndroidX los entrega. El cuerpo del dex
// guarda el oyente en un `Set` que la vista previa no puebla y mira un campo `context` que aquí no
// se siembra: sin este modelo `FragmentActivity.init` registra el listener que engancha el
// FragmentManager con su ViewModelStore, pero nadie lo ejecuta y `dispatchCreate` cae en un
// `setIsStateSaved` sobre `mNonConfig` nulo. Se dispara una sola vez por actividad, con el contexto
// que el propio dex entrega en la llamada, y en el orden de registro.
func (m *maquinaDalvik) atiendeContextoDisponible(nombre, proto string, receptor any, vals []any) (any, bool, error) {
	switch nombre {
	case "addOnContextAvailableListener":
		if proto != "(Landroidx/activity/contextaware/OnContextAvailableListener;)V" || len(vals) != 1 {
			return nil, false, nil
		}
		obj, ok := receptor.(*objetoDalvik)
		if !ok || obj == nil {
			return nil, false, nil
		}
		listener, ok := vals[0].(*objetoDalvik)
		if !ok || listener == nil {
			return nil, false, nil
		}
		if obj.campos == nil {
			obj.campos = map[string]any{}
		}
		oyentes, _ := obj.campos[claveOyentesContexto].([]*objetoDalvik)
		obj.campos[claveOyentesContexto] = append(oyentes, listener)
		return nil, true, nil
	case "dispatchOnContextAvailable":
		if proto != "(Landroid/content/Context;)V" || len(vals) != 1 {
			return nil, false, nil
		}
		obj := m.actividad
		if obj == nil || obj.campos == nil || obj.campos[claveContextoEntregado] != nil {
			return nil, false, nil
		}
		obj.campos[claveContextoEntregado] = int32(1)
		oyentes, _ := obj.campos[claveOyentesContexto].([]*objetoDalvik)
		for _, listener := range oyentes {
			met := m.buscaMetodo(listener.clase, "onContextAvailable", "(Landroid/content/Context;)V")
			if met == nil {
				continue
			}
			if _, err := m.ejecutaCuerpo(listener.clase, met, []any{listener, vals[0]},
				[]string{listener.clase, "Landroid/content/Context;"}); err != nil {
				return nil, true, err
			}
		}
		return nil, true, nil
	}
	return nil, false, nil
}

// intentaStub resuelve las llamadas de framework que la app toca. `candidatos` son las clases por
// las que se busca (la del objeto, la que declara el método); los sufijos bastan porque lo que
// distingue un `setText` es el nombre y su firma, no la jerarquía entera del framework.
// D16: ColorStateList represents ordered state specifications, not a fallback color.
type colorStateD16 struct {
	states []int32
	color  int32
}
type colorListD16 []colorStateD16

func (c colorListD16) defaultColor() int32 {
	if len(c) == 0 {
		return 0xffff0000 - 0x100000000
	}
	for i := len(c) - 1; i >= 0; i-- {
		if len(c[i].states) == 0 {
			return c[i].color
		}
	}
	return c[0].color
}
func (c colorListD16) colorFor(states []int32, fallback int32) int32 {
	for _, item := range c {
		match := true
		for _, spec := range item.states {
			if spec == 0 {
				break
			}
			target := spec
			if target < 0 {
				target = -target
			}
			found := false
			for _, s := range states {
				if s == 0 {
					break
				}
				if s == target {
					found = true
					break
				}
			}
			if found != (spec > 0) {
				match = false
				break
			}
		}
		if match {
			return item.color
		}
	}
	return fallback
}
func colorObjectD16(c colorListD16) *objetoDalvik {
	return &objetoDalvik{clase: "Landroid/content/res/ColorStateList;", campos: map[string]any{"color.list": c}}
}
func intArrayD16(v any) ([]int32, bool) {
	if v == nil || v == int32(0) {
		return nil, true
	}
	a, ok := v.(*arregloDalvik)
	if !ok || a == nil || a.tipo != "[I" {
		return nil, false
	}
	out := make([]int32, len(a.datos))
	for i, x := range a.datos {
		n, e := aInt32(x)
		if e != nil {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

// Unlike the older approximate theme reader, a color lookup cannot scan unrelated styles.
func colorAttrD16(tema *objetoDalvik, id uint32) (valor, bool) {
	t := tablaDeTemaSintetico(tema)
	if t == nil {
		return valor{}, false
	}
	n, _ := aInt32(tema.campos["tema.id"])
	if n == 0 {
		return valor{}, false
	}
	v, ok := (&contextoVista{tabla: t}).valoresDeEstilo(uint32(n), 0)[id]
	return v, ok
}

// Stable public literal android.R.color entries from SDK 34 resources.arsc.
// Dynamic/system palettes and framework selectors require a framework resource provider.
func colorFrameworkD16(id uint32) (uint32, bool) {
	switch id {
	case 0x01060000:
		return 0xffaaaaaa, true // darker_gray
	case 0x0106000b:
		return 0xffffffff, true // white
	case 0x0106000c:
		return 0xff000000, true // black
	case 0x0106000d:
		return 0x00000000, true // transparent
	case 0x0106000e:
		return 0xff000000, true // background_dark
	case 0x0106000f:
		return 0xffffffff, true // background_light
	case 0x01060012:
		return 0xff33b5e5, true // holo_blue_light
	case 0x01060013:
		return 0xff0099cc, true // holo_blue_dark
	case 0x01060014:
		return 0xff99cc00, true // holo_green_light
	case 0x01060015:
		return 0xff669900, true // holo_green_dark
	case 0x01060016:
		return 0xffff4444, true // holo_red_light
	case 0x01060017:
		return 0xffcc0000, true // holo_red_dark
	case 0x01060018:
		return 0xffffbb33, true // holo_orange_light
	case 0x01060019:
		return 0xffff8800, true // holo_orange_dark
	case 0x0106001a:
		return 0xffaa66cc, true // holo_purple
	case 0x0106001b:
		return 0xff00ddff, true // holo_blue_bright
	}
	return 0, false
}
func (m *maquinaDalvik) colorListD16(t *tablaRecursos, tema *objetoDalvik, v valor, depth int) (colorListD16, error) {
	fail := func(format string, args ...any) (colorListD16, error) {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", format, args...)
	}
	if depth >= 32 {
		return fail("color resource reference cycle or excessive depth")
	}
	switch v.tipo {
	case 0x1c, 0x1d, 0x1e, 0x1f:
		return colorListD16{{color: int32(v.datos)}}, nil
	case tipoAtributo:
		a, ok := colorAttrD16(tema, v.datos)
		if !ok {
			return fail("unresolved color theme attribute %#x", v.datos)
		}
		return m.colorListD16(t, tema, a, depth+1)
	case tipoReferencia:
		if argb, ok := colorFrameworkD16(v.datos); ok {
			return colorListD16{{color: int32(argb)}}, nil
		}
		if t != nil {
			if a, ok := t.valorDeId(v.datos); ok {
				return m.colorListD16(t, tema, a, depth+1)
			}
		}
		return fail("color resource %#x not found", v.datos)
	case tipoCadena:
		if t == nil || int(v.datos) >= len(t.global.cadenas) || m.apk == nil {
			return fail("color XML unavailable")
		}
		name := t.global.cadenas[v.datos]
		if !strings.HasSuffix(name, ".xml") {
			return fail("not a color XML: %s", name)
		}
		data, e := entradaDeZip(m.apk, name)
		if e != nil {
			return fail("%s: %v", name, e)
		}
		ax, e := leeAXML(data)
		if e != nil {
			return fail("%s: %v", name, e)
		}
		root, e := (&contextoVista{axml: ax, tabla: t}).arbol()
		if e != nil || root.nombre != "selector" {
			return fail("invalid color selector %s", name)
		}
		var out colorListD16
		for _, item := range root.hijos {
			if item.nombre != "item" {
				continue
			}
			col, ok := item.atributo(uriDeRecursos, "color")
			if !ok {
				return fail("selector item has no color: %s", name)
			}
			colors, e := m.colorListD16(t, tema, col, depth+1)
			if e != nil {
				return nil, e
			}
			c := uint32(colors.defaultColor())
			alpha := float64(1)
			if a, ok := item.atributo(uriDeRecursos, "alpha"); ok {
				for j := 0; j < 32 && (a.tipo == tipoReferencia || a.tipo == tipoAtributo); j++ {
					var found bool
					if a.tipo == tipoReferencia {
						a, found = t.valorDeId(a.datos)
					} else {
						a, found = colorAttrD16(tema, a.datos)
					}
					if !found {
						return fail("unresolved selector alpha")
					}
				}
				if a.tipo != tipoFlotante {
					return fail("unsupported selector alpha type %#x", a.tipo)
				}
				alpha = float64(math.Float32frombits(a.datos))
				if math.IsNaN(alpha) {
					return fail("invalid selector alpha")
				}
			}
			c = (c & 0xffffff) | (uint32(math.Round(math.Max(0, math.Min(255, float64(c>>24)*alpha)))) << 24)
			row := colorStateD16{color: int32(c)}
			for _, a := range item.attrs {
				if a.nombre == "color" || a.nombre == "alpha" {
					continue
				}
				if a.nombre == "lStar" {
					return fail("selector lStar not implemented")
				}
				if a.id == 0 || a.valor.tipo != tipoBooleano {
					return fail("unsupported selector state %s", a.nombre)
				}
				state := int32(a.id)
				if a.valor.datos == 0 {
					state = -state
				}
				row.states = append(row.states, state)
			}
			out = append(out, row)
		}
		if len(out) == 0 {
			return fail("empty color selector %s", name)
		}
		return out, nil
	}
	return fail("value type %#x is not a color", v.tipo)
}

const handlerD16 = "Landroid/os/Handler;"
const looperD16 = "Landroid/os/Looper;"
const callbackD16 = "Landroid/os/Handler$Callback;"

func (m *maquinaDalvik) initHandlerD16(obj *objetoDalvik, proto string, vals []any, async bool) error {
	if obj.campos == nil {
		obj.campos = map[string]any{}
	}
	looper := m.looperPrincipalSintetico()
	var cb *objetoDalvik
	if strings.HasPrefix(proto, "("+looperD16) {
		var ok bool
		looper, ok = vals[0].(*objetoDalvik)
		if !ok || looper == nil {
			return nuevaExcepcion("Ljava/lang/NullPointerException;", "looper")
		}
	}
	if strings.Contains(proto, callbackD16) {
		i := 0
		if strings.HasPrefix(proto, "("+looperD16) {
			i = 1
		}
		cb, _ = vals[i].(*objetoDalvik)
	}
	if strings.HasSuffix(proto, "Z)V") && len(vals) > 0 {
		async = boolDe(vals[len(vals)-1])
	}
	obj.campos["handler.looper"] = looper
	obj.campos["handler.callback"] = cb
	obj.campos["handler.async"] = async
	return nil
}
func (m *maquinaDalvik) asyncHandlerD16(proto string, vals []any) (any, bool, error) {
	if proto != "("+looperD16+")"+handlerD16 && proto != "("+looperD16+callbackD16+")"+handlerD16 {
		return nil, false, nil
	}
	h := &objetoDalvik{clase: handlerD16}
	if err := m.initHandlerD16(h, proto, vals, true); err != nil {
		return nil, true, err
	}
	return h, true, nil
}
func (m *maquinaDalvik) dispatchMessageD16(h, msg *objetoDalvik) error {
	if r, ok := msg.campos["message.callback"].(*objetoDalvik); ok && r != nil {
		return m.ejecutaRunnable(r, "Handler.dispatchMessage")
	}
	if cb, ok := h.campos["handler.callback"].(*objetoDalvik); ok && cb != nil {
		p := "(Landroid/os/Message;)Z"
		met := m.buscaMetodo(cb.clase, "handleMessage", p)
		if met == nil {
			return fmt.Errorf("Handler.Callback.handleMessage not implemented")
		}
		v, e := m.ejecutaCuerpo(cb.clase, met, []any{cb, msg}, []string{cb.clase, "Landroid/os/Message;"})
		if e != nil {
			return e
		}
		if boolDe(v) {
			return nil
		}
	}
	p := "(Landroid/os/Message;)V"
	if met := m.buscaMetodo(h.clase, "handleMessage", p); met != nil {
		_, e := m.ejecutaCuerpo(h.clase, met, []any{h, msg}, []string{h.clase, "Landroid/os/Message;"})
		return e
	}
	return nil
}
func (m *maquinaDalvik) enqueueMessageD16(h, msg *objetoDalvik, delay int64) (any, bool, error) {
	if msg == nil {
		return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "message")
	}
	if msg.campos == nil {
		msg.campos = map[string]any{}
	}
	if msg.campos["message.inUse"] == true {
		return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "message already in use")
	}
	msg.campos["message.inUse"] = true
	if h.campos["handler.async"] == true {
		msg.campos["message.async"] = true
	}
	msg.campos["message.target"] = h
	if delay < 0 {
		delay = 0
	}
	now := m.ahora()
	if delay > math.MaxInt64-now {
		m.avisa("Handler.dispatchMessage con un retraso que no cabe en el reloj lógico: la tarea queda en %d ms", int64(math.MaxInt64))
		delay = math.MaxInt64 - now
	}
	r, _ := msg.campos["message.callback"].(*objetoDalvik)
	m.programa(now+delay, "Handler.dispatchMessage", r, func() error { return m.dispatchMessageD16(h, msg) })
	t := &m.cola[len(m.cola)-1]
	t.handler = h
	t.message = msg
	return int32(1), true, nil
}

func (m *maquinaDalvik) intentaStub(candidatos []string, nombre, proto string, vals []any, receptor any) (any, bool, error) {
	if !stubsFrameworkActivos {
		switch nombre {
		case "getMainLooper", "getPackageManager", "getApplicationContext",
			"getInstalledPackages", "queryBroadcastReceivers",
			"newSingleThreadExecutor", "newFixedThreadPool",
			"currentThread", "getThread", "getStackTrace", "uptimeMillis",
			"getLifecycle", "getSavedStateRegistry", "getObserverConstructorType", "setView", "setCancelable",
			"checkSelfPermission", "invalidate", "loadLibrary", "load", "Builder",
			"getApplicationLabel", "loadLabel", "loadIcon", "getPackageArchiveInfo", "setImageDrawable", "setImageBitmap",
			"toLowerCase", "toUpperCase", "contains",
			"newSimpleInstance", "build", "getSettings", "loadUrl", "loadData",
			"loadDataWithBaseURL", "evaluateJavascript", "requestPermissions",
			"shouldShowRequestPermissionRationale",
			"exists", "isDirectory", "isFile", "canRead", "canWrite", "length",
			"listFiles", "list", "getAbsolutePath", "getName", "getParent", "getParentFile",
			"mkdir", "mkdirs", "createNewFile", "delete", "renameTo",
			"removeAllViews", "isShown":
			return nil, false, nil
		}
	}
	es := func(sufijos ...string) bool {
		for _, c := range candidatos {
			for _, s := range sufijos {
				if strings.HasSuffix(c, s) {
					return true
				}
			}
		}
		return false
	}
	if valor, atendido, err := m.intentaRuntimeUnsafe(candidatos, nombre, proto, vals, receptor); atendido || err != nil {
		return valor, atendido, err
	}
	// Los actualizadores atómicos van antes que el resto de stubs: `newUpdater` entrega el objeto
	// sobre el que luego se llama a `get`, y un cero aquí bastaba para cortar la ejecución de
	// `StateFlowImpl.updateState` en un receptor nulo.
	if v, ok, err := m.intentaAtomico(candidatos, nombre, proto, vals, receptor); ok || err != nil {
		return v, ok, err
	}
	if v, ok, err := m.intentaMatematica(candidatos, nombre, proto, vals); ok || err != nil {
		return v, ok, err
	}
	if es("Ljava/lang/reflect/Modifier;") && receptor == nil && len(vals) == 1 && proto == "(I)Z" {
		if mask, ok := mascaraModifierJava(nombre); ok {
			v, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return boolAInt(v&mask != 0), true, nil
		}
	}
	if es("Landroid/view/Gravity;") && nombre == "getAbsoluteGravity" && proto == "(II)I" && len(vals) == 2 {
		g, e := aInt32(vals[0])
		if e != nil {
			return nil, true, e
		}
		d, e := aInt32(vals[1])
		if e != nil {
			return nil, true, e
		}
		return absoluteGravityD18(g, d), true, nil
	}
	// La familia de `Sequence`/`Iterator` se atiende en `atiendeSecuencia`, antes de que el dex
	// ejecute `generateSequence` y entregue un iterador nulo (enganche en `invoca`).
	// las clases a las que se les reconoce texto y etiqueta de view: la View genérica que crea
	// `findViewById` (que un `check-cast` especializa) y los widgets que heredan de TextView
	esVista := func() bool {
		if v, ok := receptor.(*objetoDalvik); ok && v != nil && m.prog != nil && (m.esVistaDelProyecto(v.clase) || m.esVistaDelProyecto(v.claseConcreta)) {
			return true
		}
		return es("Landroid/view/View;", "Landroid/widget/TextView;", "Landroid/widget/Button;",
			"Landroid/widget/EditText;", "Landroid/widget/CheckBox;", "Landroid/widget/Switch;",
			"Landroid/widget/RadioButton;", "Landroid/widget/CompoundButton;",
			"Landroid/widget/ToggleButton;", "Landroid/widget/CheckedTextView;",
			"Landroid/widget/ImageView;", "Landroid/widget/LinearLayout;",
			"Landroid/widget/FrameLayout;", "Landroid/widget/RelativeLayout;")
	}
	// esMarcable es el subconjunto de vistas con estado de marcado: el CompoundButton y sus hijos
	// (CheckBox, RadioButton, Switch, ToggleButton) y el CheckedTextView de las listas
	esMarcable := func() bool {
		return es("Landroid/widget/CheckBox;", "Landroid/widget/RadioButton;",
			"Landroid/widget/Switch;", "Landroid/widget/ToggleButton;",
			"Landroid/widget/CompoundButton;", "Landroid/widget/CheckedTextView;")
	}
	obj, _ := receptor.(*objetoDalvik)
	if obj != nil && esVista() {
		switch nombre {
		case "setLayoutDirection":
			if proto == "(I)V" && len(vals) == 1 {
				d, e := aInt32(vals[0])
				if e != nil {
					return nil, true, e
				}
				if d >= 0 && d <= 3 {
					obj.campos["vista.layoutDirectionD18"] = d
				}
				return nil, true, nil
			}
		case "getLayoutDirection":
			if proto == "()I" && len(vals) == 0 {
				return layoutDirectionD18(obj), true, nil
			}
		}
	}
	if obj != nil {
		if x, ok := obj.campos["xml.parserD17"].(*xmlParserD17); ok {
			if v, ok, e := x.call(obj, nombre, proto, vals); ok || e != nil {
				return v, ok, e
			}
		}
		if obj.campos["typedArray.sintetico"] == true {
			if v, ok, e := m.typedArrayD17(obj, nombre, proto, vals); ok || e != nil {
				return v, ok, e
			}
		}
	}
	if obj != nil {
		if a, ok := obj.campos["animator.floatD17"].(*floatAnimatorD17); ok {
			if v, ok, e := m.floatAnimatorCallD17(obj, a, nombre, proto, vals); ok || e != nil {
				return v, ok, e
			}
		}
	}
	if obj != nil && obj.campos["drawable.resourceD17"] != nil {
		if v, ok, e := drawableMethodD17(obj, nombre, proto, vals); ok || e != nil {
			return v, ok, e
		}
	}

	if v, ok, err := m.intentaStubXML(candidatos, nombre, proto, vals, receptor); ok || err != nil {
		return v, ok, err
	}
	if v, ok, err := m.bitmapD18(es("Landroid/graphics/BitmapFactory;"), es("Landroid/graphics/Bitmap;"), obj, nombre, proto, vals); ok || err != nil {
		return v, ok, err
	}
	if obj != nil && obj.nativeBitmap != nil {
		bitmap := obj.nativeBitmap
		switch nombre {
		case "getWidth":
			if proto == "()I" && len(vals) == 0 {
				return int32(bitmap.Width), true, nil
			}
		case "getHeight":
			if proto == "()I" && len(vals) == 0 {
				return int32(bitmap.Height), true, nil
			}
		case "getRowBytes":
			if proto == "()I" && len(vals) == 0 {
				return int32(bitmap.Stride), true, nil
			}
		case "getByteCount", "getAllocationByteCount":
			if proto == "()I" && len(vals) == 0 {
				return int32(bitmap.Stride * bitmap.Height), true, nil
			}
		case "hasAlpha", "isMutable":
			if proto == "()Z" && len(vals) == 0 {
				return int32(1), true, nil
			}
		case "getPixel":
			if proto == "(II)I" && len(vals) == 2 {
				x, err := aInt32(vals[0])
				if err != nil {
					return nil, true, err
				}
				y, err := aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
				r, g, b, a, ok := bitmap.RGBAAt(uint32(x), uint32(y))
				if x < 0 || y < 0 || !ok {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
						"Bitmap.getPixel coordinates (%d,%d) are outside %dx%d", x, y,
						bitmap.Width, bitmap.Height)
				}
				color := uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
				return int32(color), true, nil
			}
		case "setPixel":
			if proto == "(III)V" && len(vals) == 3 {
				x, err := aInt32(vals[0])
				if err != nil {
					return nil, true, err
				}
				y, err := aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
				color, err := aInt32(vals[2])
				if err != nil {
					return nil, true, err
				}
				c := uint32(color)
				if x < 0 || y < 0 || !bitmap.SetRGBAAt(uint32(x), uint32(y),
					byte(c>>16), byte(c>>8), byte(c), byte(c>>24)) {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
						"Bitmap.setPixel coordinates (%d,%d) are outside %dx%d", x, y,
						bitmap.Width, bitmap.Height)
				}
				return nil, true, nil
			}
		case "eraseColor":
			if proto == "(I)V" && len(vals) == 1 {
				color, err := aInt32(vals[0])
				if err != nil {
					return nil, true, err
				}
				c := uint32(color)
				for y := uint32(0); y < bitmap.Height; y++ {
					for x := uint32(0); x < bitmap.Width; x++ {
						bitmap.SetRGBAAt(x, y, byte(c>>16), byte(c>>8), byte(c), byte(c>>24))
					}
				}
				return nil, true, nil
			}
		}
	}
	// Rect is the value object AndroidX uses for decor and content padding. The preview stores its
	// four coordinates in the same field names the DEX reads later, so set/measure calls share state.
	if obj != nil && (es("Landroid/graphics/Rect;") ||
		strings.HasSuffix(obj.clase, "Landroid/graphics/Rect;")) {
		if obj.campos == nil {
			obj.campos = map[string]any{}
		}
		lee := func(nombre string) int32 {
			n, _ := aInt32(obj.campos["Landroid/graphics/Rect;."+nombre])
			return n
		}
		escribe := func(nombre string, n int32) {
			obj.campos["Landroid/graphics/Rect;."+nombre] = n
		}
		switch nombre {
		case "set":
			switch {
			case proto == "(IIII)V" && len(vals) == 4:
				for i, campo := range []string{"left", "top", "right", "bottom"} {
					n, err := aInt32(vals[i])
					if err != nil {
						return nil, true, err
					}
					escribe(campo, n)
				}
				return nil, true, nil
			case proto == "(Landroid/graphics/Rect;)V" && len(vals) == 1:
				otro, _ := vals[0].(*objetoDalvik)
				if otro == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "Rect.set called with null")
				}
				for _, campo := range []string{"left", "top", "right", "bottom"} {
					n, _ := aInt32(otro.campos["Landroid/graphics/Rect;."+campo])
					escribe(campo, n)
				}
				return nil, true, nil
			}
		case "setEmpty":
			if len(vals) == 0 {
				for _, campo := range []string{"left", "top", "right", "bottom"} {
					escribe(campo, 0)
				}
				return nil, true, nil
			}
		case "getWidth":
			if len(vals) == 0 {
				return lee("right") - lee("left"), true, nil
			}
		case "getHeight":
			if len(vals) == 0 {
				return lee("bottom") - lee("top"), true, nil
			}
		case "isEmpty":
			if len(vals) == 0 {
				return boolAInt(lee("left") >= lee("right") || lee("top") >= lee("bottom")), true, nil
			}
		case "contains":
			if proto == "(II)Z" && len(vals) == 2 {
				x, _ := aInt32(vals[0])
				y, _ := aInt32(vals[1])
				return boolAInt(x >= lee("left") && x < lee("right") &&
					y >= lee("top") && y < lee("bottom")), true, nil
			}
		}
	}
	// esPortadorDeParametros añade el ViewPager de AndroidX: `findViewById` entrega una View
	// genérica y el `check-cast` posterior la especializa, así que esa clase no está en esVista.
	esPortadorDeParametros := func() bool {
		return obj != nil && (esVista() || strings.HasSuffix(obj.clase, "ViewPager;"))
	}
	// esLista reconoce la instancia de `java.util.ArrayList` que creó `new ArrayList()`: el estado
	// vive en el objeto, así que cada lista lleva sus elementos y `get` respeta su índice. Se mira
	// la clase del receptor y no la del invoke porque un `List.add` llega declarado en la interfaz.
	// Un `check-cast` a `List` o `Iterable` sobrescribe `clase` y guarda el tipo real en
	// `claseConcreta`: sin mirarla, la lista castada perdía `iterator`, `size` y `get` y el
	// bucle siguiente reventaba con un iterador nulo. Vale la clase concreta, igual que en `esDe`.
	esLista := func() bool {
		if obj == nil {
			return false
		}
		return strings.HasSuffix(obj.clase, "Ljava/util/ArrayList;") ||
			strings.HasSuffix(obj.clase, "Ljava/util/concurrent/CopyOnWriteArrayList;") ||
			(obj.claseConcreta != "" && (strings.HasSuffix(obj.claseConcreta, "Ljava/util/ArrayList;") ||
				strings.HasSuffix(obj.claseConcreta, "Ljava/util/concurrent/CopyOnWriteArrayList;")))
	}
	// esConjunto reconoce el conjunto que devolvió `getBondedDevices`: no nulo aunque esté vacío.
	esConjunto := func() bool { return obj != nil && obj.conjunto != nil }
	if obj != nil && obj.campos["collections.emptySet"] == true {
		switch nombre {
		case "add":
			if proto == "(Ljava/lang/Object;)Z" {
				return nil, true, nuevaExcepcion("Ljava/lang/UnsupportedOperationException;", "")
			}
		case "addAll":
			if proto == "(Ljava/util/Collection;)Z" && len(vals) == 1 {
				if esNuloDalvikRef(vals[0]) {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "collection")
				}
				if elems, ok := elementosDeColeccionFramework(vals[0]); ok {
					if len(elems) == 0 {
						return int32(0), true, nil
					}
					return nil, true, nuevaExcepcion("Ljava/lang/UnsupportedOperationException;", "")
				}
			}
		case "remove":
			if proto == "(Ljava/lang/Object;)Z" && len(vals) == 1 {
				return int32(0), true, nil
			}
		case "removeAll", "retainAll":
			if proto == "(Ljava/util/Collection;)Z" && len(vals) == 1 {
				if esNuloDalvikRef(vals[0]) {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "collection")
				}
				return int32(0), true, nil
			}
		case "clear":
			if proto == "()V" {
				return nil, true, nil
			}
		case "containsAll":
			if proto == "(Ljava/util/Collection;)Z" && len(vals) == 1 {
				if esNuloDalvikRef(vals[0]) {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "collection")
				}
				if elems, ok := elementosDeColeccionFramework(vals[0]); ok {
					return boolAInt(len(elems) == 0), true, nil
				}
			}
		case "hashCode":
			if proto == "()I" {
				return int32(0), true, nil
			}
		}
	}
	if obj != nil && obj.campos["charset.name"] == "UTF-8" && len(vals) == 0 && (nombre == "name" || nombre == "toString") && proto == "()Ljava/lang/String;" {
		return cadenaObjeto("UTF-8"), true, nil
	}

	// esPropiedades reconoce un `java.util.Properties` del framework por su clase, no por el estado:
	// así el conjunto de claves sigue siendo no nulo aunque el dex no haya llamado a `<init>`.
	esPropiedades := func() bool {
		return obj != nil && strings.HasSuffix(obj.clase, "Ljava/util/Properties;")
	}
	// propiedadesDe garantiza el mapa de la instancia antes de leerlo o escribirlo.
	propiedadesDe := func() map[string]string {
		if obj.propiedades == nil {
			obj.propiedades = map[string]string{}
		}
		return obj.propiedades
	}
	// esIterador reconoce el cursor que devolvió `iterator()`, que recorre esa misma lista.
	esIterador := func() bool {
		return obj != nil && (strings.HasSuffix(obj.clase, "Ljava/util/Iterator;") ||
			strings.HasSuffix(obj.clase, "Ljava/util/ListIterator;"))
	}
	// esThrowableObj reconoce una excepción ya construida: su mensaje y su texto son lo que un catch
	// puede leer del objeto que recibió. Se decide por la jerarquía real —una excepción del proyecto
	// como `MiExcepcion` no lleva el sufijo en el descriptor— y no por el nombre de la clase.
	esThrowableObj := func() bool { return obj != nil && m.esThrowableDe(obj.clase) }
	// esMapa reconoce un `java.util.Map` del framework, sea la interfaz declarada en el invoke o la
	// implementación que creó la app. El mapa no trae entradas de fábrica: su respaldo es el mapa de
	// campos del objeto y `get` devuelve lo que haya en él, sin inventar un valor.
	esMapa := func() bool {
		if obj == nil {
			return false
		}
		for _, c := range append([]string{obj.clase}, candidatos...) {
			switch {
			case strings.HasSuffix(c, "Ljava/util/Map;"),
				strings.HasSuffix(c, "Ljava/util/HashMap;"),
				strings.HasSuffix(c, "Ljava/util/LinkedHashMap;"),
				strings.HasSuffix(c, "Ljava/util/WeakHashMap;"),
				strings.HasSuffix(c, "Ljava/util/IdentityHashMap;"),
				strings.HasSuffix(c, "Ljava/util/concurrent/ConcurrentHashMap;"),
				strings.HasSuffix(c, "Ljava/util/TreeMap;"),
				strings.HasSuffix(c, "Ljava/util/AbstractMap;"):
				return true
			}
		}
		return false
	}
	// esObjetoReferencia reconoce java.lang.ref.Reference y sus subclases (SoftReference,
	// WeakReference, PhantomReference, FinalReference) por la clase del receptor o por
	// cualquiera de sus candidatos, sin fijar el nombre de ninguna aplicación. El intérprete
	// no tiene recolector de basura: guardar el referente en el objeto basta para que siga
	// vivo en el estado de ejecución y `get()` lo devuelva. El nombre distingue esta clausura local
	// de la función de paquete `esReferencia`, que decide si un valor se compara por identidad.
	esObjetoReferencia := func() bool {
		if obj == nil {
			return false
		}
		for _, c := range append([]string{obj.clase}, candidatos...) {
			if strings.HasPrefix(c, "Ljava/lang/ref/") && strings.HasSuffix(c, "Reference;") {
				return true
			}
		}
		return false
	}
	// esEntero y esElementoDeTraza reconocen los objetos que crean estos stubs y que la app encadena
	// justo después (`Integer.intValue`, los getters de `StackTraceElement`). esBooleano reconoce el
	// objeto que crea `Boolean.valueOf`; el receptor nulo sigue cortando en `invoca`, aquí no se
	// relaja nada.
	// Un `check-cast` a `Ljava/lang/Number;` reescribe la clase del objeto: `intValue` debe seguir
	// leyendo el valor que `Integer.valueOf` guardó, tanto por la clase concreta que quedó atrás
	// como por la clave del campo, que lleva el dueño original y no cambia con el cast.
	esEntero := func() bool {
		if obj == nil {
			return false
		}
		if strings.HasSuffix(obj.clase, "Ljava/lang/Integer;") ||
			strings.HasSuffix(obj.claseConcreta, "Ljava/lang/Integer;") {
			return true
		}
		return strings.HasSuffix(obj.clase, "Ljava/lang/Number;") && obj.campos != nil &&
			obj.campos["Ljava/lang/Integer;.value"] != nil
	}
	esBooleano := func() bool { return obj != nil && strings.HasSuffix(obj.clase, "Ljava/lang/Boolean;") }
	esElementoDeTraza := func() bool {
		return obj != nil && strings.HasSuffix(obj.clase, "Ljava/lang/StackTraceElement;")
	}
	// esContexto reconoce la actividad que corre y el Application que devuelve
	// `getApplicationContext`: son los dos objetos sobre los que el framework atiende
	// `getPackageManager`, `getSystemService` y compañía. La actividad se reconoce por identidad;
	// el Application se marca al crearlo para que las llamadas posteriores sobre él también casen.
	esContexto := func() bool {
		if obj == nil {
			return false
		}
		if obj == m.actividad {
			return true
		}
		_, marcado := obj.campos["esContexto"]
		return marcado || strings.HasSuffix(obj.clase, "Landroid/app/Application;") ||
			strings.HasSuffix(obj.clase, "Landroid/content/Context;") ||
			m.prog != nil && (m.esDe(obj, "Landroid/app/Service;") || m.esDe(obj, "Landroid/content/Context;")) || es("Landroid/content/ContextWrapper;", "Landroid/view/ContextThemeWrapper;")
	}
	if stubsFrameworkActivos {
		if es(handlerD16) && nombre == "createAsync" && receptor == nil {
			return m.asyncHandlerD16(proto, vals)
		}
		if es("Ljava/lang/Class;") && (nombre == "getMethod" || nombre == "getDeclaredMethod") && len(vals) == 2 && claseDeLiteral(obj) == handlerD16 && textoDe(vals[0]) == "createAsync" {
			if a, ok := vals[1].(*arregloDalvik); ok && a != nil {
				types := []string{}
				for _, arg := range a.datos {
					types = append(types, claseDeLiteral(arg))
				}
				p := "(" + strings.Join(types, "") + ")" + handlerD16
				if p == "("+looperD16+")"+handlerD16 || p == "("+looperD16+callbackD16+")"+handlerD16 {
					return &objetoDalvik{clase: "Ljava/lang/reflect/Method;", campos: map[string]any{"reflection.method.owner": handlerD16, "reflection.method.name": "createAsync", "reflection.method.proto": p, "reflection.method.params": types, "reflection.method.static": true, "reflection.method.modifiers": int32(9)}}, true, nil
				}
			}
			return nil, true, nuevaExcepcion("Ljava/lang/NoSuchMethodException;", "android.os.Handler.createAsync with requested parameter types")
		}
		if es("Ljava/lang/reflect/Method;") && obj != nil && obj.campos["reflection.method.owner"] == handlerD16 && obj.campos["reflection.method.name"] == "createAsync" {
			switch nombre {
			case "invoke":
				if len(vals) == 2 {
					a, ok := vals[1].(*arregloDalvik)
					types, _ := obj.campos["reflection.method.params"].([]string)
					if !ok || a == nil || len(a.datos) != len(types) {
						return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "wrong number of arguments")
					}
					for i, v := range a.datos {
						if v == nil || v == int32(0) {
							continue
						}
						o, ok := v.(*objetoDalvik)
						if !ok || o == nil || !m.esDe(o, types[i]) {
							return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "argument %d type mismatch", i)
						}
					}
					v, ok, e := m.asyncHandlerD16(obj.campos["reflection.method.proto"].(string), a.datos)
					if ex := excepcionDe(e); ex != nil {
						wrap := nuevaExcepcion("Ljava/lang/reflect/InvocationTargetException;", "")
						wrap.objeto.campos["Ljava/lang/Throwable;.cause"] = ex.objeto
						return nil, true, wrap
					}
					return v, ok, e
				}
			case "getModifiers":
				return int32(9), true, nil
			case "getParameterTypes":
				types, _ := obj.campos["reflection.method.params"].([]string)
				a := &arregloDalvik{tipo: "[Ljava/lang/Class;"}
				for _, t := range types {
					a.datos = append(a.datos, m.clasePrimitiva(t))
				}
				return a, true, nil
			case "getReturnType":
				return m.clasePrimitiva(handlerD16), true, nil
			case "getDeclaringClass":
				return m.clasePrimitiva(handlerD16), true, nil
			}
		}
		if es("Landroid/os/Message;") {
			switch nombre {
			case "obtain":
				if receptor == nil && proto == "()Landroid/os/Message;" {
					return &objetoDalvik{clase: "Landroid/os/Message;", campos: map[string]any{}}, true, nil
				}
			case "<init>":
				if obj != nil && proto == "()V" {
					return nil, true, nil
				}
			case "isAsynchronous":
				if obj != nil && len(vals) == 0 {
					return boolAInt(obj.campos["message.async"] == true), true, nil
				}
			case "setAsynchronous":
				if obj != nil && len(vals) == 1 {
					obj.campos["message.async"] = boolDe(vals[0])
					return nil, true, nil
				}
			case "getTarget":
				if obj != nil && len(vals) == 0 {
					return obj.campos["message.target"], true, nil
				}
			case "sendToTarget":
				if obj != nil && len(vals) == 0 {
					h, _ := obj.campos["message.target"].(*objetoDalvik)
					if h == nil {
						return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "target")
					}
					_, _, e := m.enqueueMessageD16(h, obj, 0)
					return nil, true, e
				}
			}
		}
		if es(handlerD16) && obj != nil {
			switch nombre {
			case "sendMessage", "sendMessageDelayed":
				if len(vals) == 1 || len(vals) == 2 {
					msg, _ := vals[0].(*objetoDalvik)
					var delay int64
					if len(vals) == 2 {
						var e error
						delay, e = aInt64(vals[1])
						if e != nil {
							return nil, true, e
						}
					}
					return m.enqueueMessageD16(obj, msg, delay)
				}
			case "dispatchMessage":
				if len(vals) == 1 {
					msg, _ := vals[0].(*objetoDalvik)
					if msg == nil {
						return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "message")
					}
					return nil, true, m.dispatchMessageD16(obj, msg)
				}
			case "handleMessage":
				if len(vals) == 1 {
					return nil, true, nil
				}
			case "removeMessages":
				if len(vals) == 1 {
					what, e := aInt32(vals[0])
					if e != nil {
						return nil, true, e
					}
					keep := m.cola[:0]
					for _, t := range m.cola {
						if t.handler == obj && t.message != nil && t.runnable == nil {
							w, _ := aInt32(t.message.campos["Landroid/os/Message;.what"])
							if w == what {
								continue
							}
						}
						keep = append(keep, t)
					}
					m.cola = keep
					return nil, true, nil
				}
			}
		}
		if es("Landroid/content/res/ColorStateList;") {
			switch nombre {
			case "valueOf":
				if receptor == nil && proto == "(I)Landroid/content/res/ColorStateList;" && len(vals) == 1 {
					n, e := aInt32(vals[0])
					return colorObjectD16(colorListD16{{color: n}}), true, e
				}
			case "<init>":
				if obj != nil && proto == "([[I[I)V" && len(vals) == 2 {
					a, ok := vals[0].(*arregloDalvik)
					colors, ok2 := intArrayD16(vals[1])
					if !ok || a == nil || !ok2 || len(a.datos) != len(colors) {
						return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "invalid color state arrays")
					}
					list := colorListD16{}
					for i, x := range a.datos {
						states, ok := intArrayD16(x)
						if !ok {
							return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "invalid state array")
						}
						list = append(list, colorStateD16{states, colors[i]})
					}
					obj.campos["color.list"] = list
					return nil, true, nil
				}
			}
			if obj != nil {
				if c, ok := obj.campos["color.list"].(colorListD16); ok {
					switch nombre {
					case "getDefaultColor":
						return c.defaultColor(), true, nil
					case "isStateful":
						return boolAInt(len(c) > 0 && len(c[0].states) > 0), true, nil
					case "isOpaque":
						for _, x := range c {
							if uint32(x.color)>>24 != 255 {
								return int32(0), true, nil
							}
						}
						return int32(1), true, nil
					case "getColorForState":
						if len(vals) == 2 {
							states, ok := intArrayD16(vals[0])
							if !ok {
								return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "invalid state array")
							}
							fallback, e := aInt32(vals[1])
							return c.colorFor(states, fallback), true, e
						}
					}
				}
			}
		}
		if (nombre == "getColorStateList" || nombre == "getColor" && (esRecursosSinteticos(obj) || esContexto() || es("Landroid/content/Context;", "Landroid/content/ContextThemeWrapper;"))) && len(vals) >= 1 && len(vals) <= 2 && obj != nil {
			var t *tablaRecursos
			var theme *objetoDalvik
			var v valor
			id, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			found := false
			if esRecursosSinteticos(obj) {
				t = tablaDeRecursosSinteticos(obj)
				if len(vals) == 2 {
					theme, _ = vals[1].(*objetoDalvik)
				}
				v = valor{tipo: tipoReferencia, datos: uint32(id)}
				found = true
			} else if esContexto() || es("Landroid/content/Context;", "Landroid/content/ContextThemeWrapper;") {
				t = m.tabla
				theme = m.temaSintetico(obj)
				v = valor{tipo: tipoReferencia, datos: uint32(id)}
				found = true
			} else if obj.campos["typedArray.sintetico"] == true {
				theme, _ = obj.campos["typedArray.tema"].(*objetoDalvik)
				t = tablaDeTemaSintetico(theme)
				a, _ := obj.campos["typedArray.attrs"].(*arregloDalvik)
				if a == nil || id < 0 || int(id) >= len(a.datos) {
					return nil, true, nil
				}
				n, _ := aInt32(a.datos[id])
				v, _, found = valorDeTypedArray(obj, uint32(n))
				if !found {
					return nil, true, nil
				}
			}
			if found {
				c, e := m.colorListD16(t, theme, v, 0)
				if e != nil {
					m.avisa("recursos-sinteticos: %s(%d): %v", nombre, id, e)
					return nil, true, e
				}
				if nombre == "getColor" {
					return c.defaultColor(), true, nil
				}
				return colorObjectD16(c), true, nil
			}
		}
	}

	if m.prog != nil && stubsFrameworkActivos {
		if esContexto() && nombre == "getSystemService" && len(vals) == 1 && ((proto == "(Ljava/lang/String;)Ljava/lang/Object;" && textoDe(vals[0]) == "input") || (proto == "(Ljava/lang/Class;)Ljava/lang/Object;" && claseDeLiteral(vals[0]) == inputManagerDalvik)) {
			return m.gestorInputDalvik(), true, nil
		}
		if esContexto() && nombre == "getSystemServiceName" && proto == "(Ljava/lang/Class;)Ljava/lang/String;" && len(vals) == 1 && claseDeLiteral(vals[0]) == inputManagerDalvik {
			return cadenaObjeto("input"), true, nil
		}
		if es(inputManagerDalvik, inputDeviceDalvik) {
			if v, ok, err := m.intentaInputDalvik(es(inputManagerDalvik), es(inputDeviceDalvik), nombre, proto, vals, obj); ok || err != nil {
				return v, ok, err
			}
		}
	}
	// Familia 5: las dos APIs de red que la app puede tocar se atienden sin abrir conexión. No hay
	// transporte, socket ni llamada al navegador detrás: cada método deja el aviso de siempre
	// `red-sin-peticion: <metodo>` y, además, registra la intención (método, URL y clase) para que
	// la página sepa qué pedir. Sin entorno entregado el valor sigue siendo el de siempre; con
	// entorno presente pero sin respuesta para esa URL se avisa y no se inventa el 200.
	esConexionHTTP := func() bool {
		for _, c := range candidatos {
			if strings.HasSuffix(c, "URLConnection;") {
				return true
			}
		}
		return false
	}
	// esExoPlayer reconoce las dos generaciones de la API: la de `com.google.android.exoplayer2`
	// y la de `androidx.media3.exoplayer`, que es la que usa NewPipe hoy. Se comparan sufijos porque
	// los nombres de paquete de una app reescrita pueden llevar un prefijo delante.
	esExoPlayer := func() bool {
		return es("exoplayer2/ExoPlayer;", "exoplayer2/ExoPlayer$Builder;",
			"exoplayer2/ExoPlayerFactory;", "exoplayer2/SimpleExoPlayer;",
			"exoplayer2/MediaItem;", "media3/exoplayer/ExoPlayer;",
			"media3/exoplayer/ExoPlayer$Builder;", "media3/common/MediaItem;")
	}
	esMedia3 := func() bool {
		for _, c := range candidatos {
			if strings.Contains(c, "media3/exoplayer/") || strings.Contains(c, "media3/common/") {
				return true
			}
		}
		return false
	}
	esOkHttp := func() bool {
		for _, c := range candidatos {
			if strings.Contains(c, "Lokhttp3/") {
				return true
			}
		}
		return false
	}
	objetoVacio := func(clase string) *objetoDalvik {
		return &objetoDalvik{clase: clase, campos: map[string]any{}}
	}
	// sinRed registra la intención y devuelve la respuesta real solo si la página la entregó. No
	// crea conexión ni rellena cuerpo: lo único que hace con la URL es leer lo que `new URL(String)`
	// guardó en el objeto. El aviso original se mantiene en todos los casos: es la frontera honesta.
	sinRed := func(obj *objetoDalvik) *respuestaRedWisp {
		m.cargaRespuestasRed()
		url, clase := "", ""
		if obj != nil {
			clase = obj.clase
			if capturada, ok := obj.campos["red.url"].(string); ok {
				url = capturada
			}
		}
		m.peticionesRed = append(m.peticionesRed, intencionRedWisp{Metodo: nombre, URL: url, Clase: clase})
		m.avisa("red-sin-peticion: %s", nombre)
		if !m.redConEntrada {
			return nil
		}
		r, ok := m.respuestasRed[url]
		if !ok {
			m.avisa("red-sin-respuesta: %s %s", nombre, url)
			return nil
		}
		return &r
	}
	// esWebView reconoce la vista, sus clientes y sus ajustes: todos son objetos del framework sin
	// motor de navegador detrás en la vista previa.
	esWebView := func() bool {
		return es("Landroid/webkit/WebView;", "Landroid/webkit/WebChromeClient;",
			"Landroid/webkit/WebViewClient;", "Landroid/webkit/WebSettings;")
	}
	// En el dex de NewPipe el method_id de `String.split(String,int)` trae el nombre corrupto
	// `, configFlags` (el mismo género de daño que `substringRoto`): el switch no lo reconocería y
	// el cero del arreglo llegaba al `array-length` de `forLanguageTags`. La clase y el proto
	// identifican al método sin inventar un stub de LocaleListCompat ni tocar `invoca`.
	if nombre != "split" && proto == "(Ljava/lang/String;I)[Ljava/lang/String;" &&
		es("Ljava/lang/String;") {
		nombre = "split"
	}
	// esReceptorBuilderAudio reconoce el builder de AudioAttributes por su descriptor exacto sobre
	// el receptor. Termux lo crea con `new-instance` y el framework no trae cuerpo ni para su
	// constructor ni para sus setters: sin esto, `setContentType` devuelve el cero, el
	// `move-result-object` siguiente deja el registro nulo y `setUsage` corta en `invoca`.
	esReceptorBuilderAudio := func() bool {
		return obj != nil && strings.HasSuffix(obj.clase, "Landroid/media/AudioAttributes$Builder;")
	}
	// esReceptorBuilderSoundPool reconoce el builder de SoundPool por su descriptor exacto sobre
	// el receptor. Termux lo crea con `new-instance` y, como el de AudioAttributes, el framework no
	// trae cuerpo para su constructor ni para sus setters: sin esto, `setMaxStreams` devuelve el
	// cero, el `move-result-object` siguiente deja el registro nulo y `setAudioAttributes` corta en
	// `invoca` (frontera de los 7130 pasos de getBellSoundPool).
	esReceptorBuilderSoundPool := func() bool {
		return obj != nil && strings.HasSuffix(obj.clase, "Landroid/media/SoundPool$Builder;")
	}

	switch nombre {
	case "getLayout", "getXml", "getAnimation":
		if esRecursosSinteticos(obj) && len(vals) == 1 && proto == "(I)Landroid/content/res/XmlResourceParser;" {
			id, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			x, e := m.openXMLD17(uint32(id))
			return x, true, e
		}
	case "asAttributeSet":
		if es("Landroid/util/Xml;") && proto == "(Lorg/xmlpull/v1/XmlPullParser;)Landroid/util/AttributeSet;" && len(vals) == 1 {
			if v, ok := vals[0].(*objetoDalvik); ok && v != nil && v.campos["xml.parserD17"] != nil {
				return v, true, nil
			}
			return nil, false, nil
		}
	case "registerObserver", "unregisterObserver", "unregisterAll", "notifyChanged", "notifyInvalidated":
		if obj != nil && (es("Landroid/database/Observable;", "Landroid/database/DataSetObservable;") || m.prog != nil && m.esDe(obj, "Landroid/database/Observable;")) {
			if list, ok := obj.campos["Landroid/database/Observable;.mObservers"].(*objetoDalvik); ok && list != nil {
				switch nombre {
				case "registerObserver", "unregisterObserver":
					if len(vals) == 1 {
						if esNuloDalvikRef(vals[0]) {
							return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "observer is null")
						}
						idx := -1
						for i, v := range list.lista {
							if v == vals[0] {
								idx = i
								break
							}
						}
						if nombre == "registerObserver" {
							if idx >= 0 {
								return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "observer already registered")
							}
							list.lista = append(list.lista, vals[0])
						} else {
							if idx < 0 {
								return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "observer not registered")
							}
							list.lista = append(list.lista[:idx], list.lista[idx+1:]...)
						}
						return nil, true, nil
					}
				case "unregisterAll":
					if len(vals) == 0 {
						list.lista = nil
						return nil, true, nil
					}
				case "notifyChanged", "notifyInvalidated":
					if len(vals) == 0 && es("Landroid/database/DataSetObservable;") {
						method := "onChanged"
						if nombre == "notifyInvalidated" {
							method = "onInvalidated"
						}
						items := append([]any(nil), list.lista...)
						for i := len(items) - 1; i >= 0; i-- {
							if cb, ok := items[i].(*objetoDalvik); ok && cb != nil {
								owner := ownerOfD17(cb)
								if met := m.buscaMetodo(owner, method, "()V"); met != nil && met.item != nil {
									if _, e := m.ejecutaCuerpo(owner, met, []any{cb}, []string{owner}); e != nil {
										return nil, true, e
									}
								}
							}
						}
						return nil, true, nil
					}
				}
			}
		}
	case "getAttributeBooleanValue":
		if es("Landroid/util/AttributeSet;") && proto == "(IZ)Z" && len(vals) == 2 {
			indice, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if atributo, ok := atributoDeAttributeSetPorIndice(obj, indice); ok {
				if valor, legible := booleanoDeAtributoXML(atributo); legible {
					return boolAInt(valor), true, nil
				}
			}
			return boolAInt(boolDe(vals[1])), true, nil
		}
		if es("Landroid/util/AttributeSet;") && proto == "(Ljava/lang/String;Ljava/lang/String;Z)Z" && len(vals) == 3 {
			namespace := ""
			if vals[0] != nil {
				namespace = textoDe(vals[0])
			}
			if atributo, ok := atributoDeAttributeSet(obj, namespace, textoDe(vals[1])); ok {
				if valor, legible := booleanoDeAtributoXML(atributo); legible {
					return boolAInt(valor), true, nil
				}
			}
			return boolAInt(boolDe(vals[2])), true, nil
		}
	case "getAttributeIntValue":
		if es("Landroid/util/AttributeSet;") && proto == "(II)I" && len(vals) == 2 {
			indice, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if atributo, ok := atributoDeAttributeSetPorIndice(obj, indice); ok {
				if valor, legible := enteroDeAtributoXML(atributo); legible {
					return valor, true, nil
				}
			}
			porDefecto, err := aInt32(vals[1])
			return porDefecto, true, err
		}
		if es("Landroid/util/AttributeSet;") && proto == "(Ljava/lang/String;Ljava/lang/String;I)I" && len(vals) == 3 {
			namespace := ""
			if vals[0] != nil {
				namespace = textoDe(vals[0])
			}
			if atributo, ok := atributoDeAttributeSet(obj, namespace, textoDe(vals[1])); ok {
				if valor, legible := enteroDeAtributoXML(atributo); legible {
					return valor, true, nil
				}
			}
			porDefecto, err := aInt32(vals[2])
			return porDefecto, true, err
		}
	case "getAttributeResourceValue":
		if es("Landroid/util/AttributeSet;") && proto == "(II)I" && len(vals) == 2 {
			indice, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if atributo, ok := atributoDeAttributeSetPorIndice(obj, indice); ok && atributo.valor.tipo == tipoReferencia {
				return int32(atributo.valor.datos), true, nil
			}
			porDefecto, err := aInt32(vals[1])
			return porDefecto, true, err
		}
		if es("Landroid/util/AttributeSet;") && proto == "(Ljava/lang/String;Ljava/lang/String;I)I" && len(vals) == 3 {
			namespace := ""
			if vals[0] != nil {
				namespace = textoDe(vals[0])
			}
			if atributo, ok := atributoDeAttributeSet(obj, namespace, textoDe(vals[1])); ok && atributo.valor.tipo == tipoReferencia {
				return int32(atributo.valor.datos), true, nil
			}
			porDefecto, err := aInt32(vals[2])
			return porDefecto, true, err
		}
	case "getAttributeValue":
		if es("Landroid/util/AttributeSet;") && proto == "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;" && len(vals) == 2 {
			namespace := ""
			if vals[0] != nil {
				namespace = textoDe(vals[0])
			}
			if atributo, indice, ok := atributoDeAttributeSetConIndice(obj, namespace, textoDe(vals[1])); ok {
				if !atributo.hayRaw && atributo.valor.tipo == 0 {
					return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "%d", indice)
				}
				if texto, legible := textoDeAtributoXML(atributo); legible {
					return cadenaObjeto(texto), true, nil
				}
			}
			return nil, true, nil
		}
		if es("Landroid/util/AttributeSet;") && proto == "(I)Ljava/lang/String;" && len(vals) == 1 {
			indice, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			atributo, ok := atributoDeAttributeSetPorIndice(obj, indice)
			if !ok {
				return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "%d", indice)
			}
			if !atributo.hayRaw && atributo.valor.tipo == 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "%d", indice)
			}
			if texto, legible := textoDeAtributoXML(atributo); legible {
				return cadenaObjeto(texto), true, nil
			}
			return nil, true, nil
		}
	case "getStyleAttribute":
		if es("Landroid/util/AttributeSet;") && proto == "()I" && len(vals) == 0 {
			if id, err := aInt32(obj.campos["attributeSet.style"]); err == nil {
				return id, true, nil
			}
			return int32(0), true, nil
		}
	case "floatToRawIntBits", "floatToIntBits":
		if len(vals) == 1 && es("Ljava/lang/Float;") && proto == "(F)I" {
			v, err := aFloat32(vals[0])
			if err != nil {
				return nil, true, err
			}
			bits := math.Float32bits(v)
			if nombre == "floatToIntBits" && math.IsNaN(float64(v)) {
				bits = 0x7fc00000
			}
			return int32(bits), true, nil
		}
	case "doubleToRawLongBits", "doubleToLongBits":
		if len(vals) == 1 && es("Ljava/lang/Double;") && proto == "(D)J" {
			v, err := aFloat64(vals[0])
			if err != nil {
				return nil, true, err
			}
			bits := math.Float64bits(v)
			if nombre == "doubleToLongBits" && math.IsNaN(v) {
				bits = 0x7ff8000000000000
			}
			return int64(bits), true, nil
		}
	case "intBitsToFloat":
		if len(vals) == 1 && es("Ljava/lang/Float;") && proto == "(I)F" {
			bits, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return math.Float32frombits(uint32(bits)), true, nil
		}
	case "longBitsToDouble":
		if len(vals) == 1 && es("Ljava/lang/Double;") && proto == "(J)D" {
			bits, err := aInt64(vals[0])
			if err != nil {
				return nil, true, err
			}
			return math.Float64frombits(uint64(bits)), true, nil
		}
	case "compare":
		if len(vals) == 2 && es("Ljava/lang/Double;") && proto == "(DD)I" {
			a, err := aFloat64(vals[0])
			if err != nil {
				return nil, true, err
			}
			b, err := aFloat64(vals[1])
			if err != nil {
				return nil, true, err
			}
			if a < b {
				return int32(-1), true, nil
			}
			if a > b {
				return int32(1), true, nil
			}
			bitsA, bitsB := math.Float64bits(a), math.Float64bits(b)
			if math.IsNaN(a) {
				bitsA = 0x7ff8000000000000
			}
			if math.IsNaN(b) {
				bitsB = 0x7ff8000000000000
			}
			if int64(bitsA) < int64(bitsB) {
				return int32(-1), true, nil
			}
			if bitsA != bitsB {
				return int32(1), true, nil
			}
			return int32(0), true, nil
		}
		if len(vals) == 2 && es("Ljava/lang/Float;") && proto == "(FF)I" {
			a, err := aFloat32(vals[0])
			if err != nil {
				return nil, true, err
			}
			b, err := aFloat32(vals[1])
			if err != nil {
				return nil, true, err
			}
			if a < b {
				return int32(-1), true, nil
			}
			if a > b {
				return int32(1), true, nil
			}
			bitsA, bitsB := math.Float32bits(a), math.Float32bits(b)
			if math.IsNaN(float64(a)) {
				bitsA = 0x7fc00000
			}
			if math.IsNaN(float64(b)) {
				bitsB = 0x7fc00000
			}
			if int32(bitsA) < int32(bitsB) {
				return int32(-1), true, nil
			}
			if bitsA != bitsB {
				return int32(1), true, nil
			}
			return int32(0), true, nil
		}
	case "isNaN", "isInfinite":
		if len(vals) == 1 && es("Ljava/lang/Double;") && proto == "(D)Z" {
			v, err := aFloat64(vals[0])
			if err != nil {
				return nil, true, err
			}
			if nombre == "isNaN" {
				return boolAInt(math.IsNaN(v)), true, nil
			}
			return boolAInt(math.IsInf(v, 0)), true, nil
		}
		if len(vals) == 1 && es("Ljava/lang/Float;") && proto == "(F)Z" {
			v, err := aFloat32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if nombre == "isNaN" {
				return boolAInt(math.IsNaN(float64(v))), true, nil
			}
			return boolAInt(math.IsInf(float64(v), 0)), true, nil
		}
	case "arraycopy":
		// `System.arraycopy(src, srcPos, dst, dstPos, n)` copia los elementos reales del arreglo y
		// comprueba los rangos antes de escribir, como hace el JDK.
		if proto == "(Ljava/lang/Object;ILjava/lang/Object;II)V" && len(vals) == 5 && es("Ljava/lang/System;") {
			origen, okOrigen := vals[0].(*arregloDalvik)
			destino, okDestino := vals[2].(*arregloDalvik)
			if !okOrigen || !okDestino {
				return nil, true, fmt.Errorf("System.arraycopy sobre un registro que no es arreglo")
			}
			desde, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			hasta, err := aInt32(vals[3])
			if err != nil {
				return nil, true, err
			}
			n, err := aInt32(vals[4])
			if err != nil {
				return nil, true, err
			}
			if desde < 0 || hasta < 0 || n < 0 || int(desde)+int(n) > longitudArregloDalvik(origen) ||
				int(hasta)+int(n) > longitudArregloDalvik(destino) {
				return nil, true, nuevaExcepcion("Ljava/lang/ArrayIndexOutOfBoundsException;",
					"arraycopy: rangos fuera de los arreglos de %d y %d elementos",
					longitudArregloDalvik(origen), longitudArregloDalvik(destino))
			}
			if origen.bytes != nil || destino.bytes != nil {
				if origen.bytes == nil {
					for i := int32(0); i < n; i++ {
						value, convErr := aInt32(origen.datos[int(desde+i)])
						if convErr != nil {
							return nil, true, convErr
						}
						if destino.bytes != nil {
							destino.bytes[int(hasta+i)] = byte(value)
						} else {
							destino.datos[int(hasta+i)] = int32(int8(byte(value)))
						}
					}
				} else if destino.bytes != nil {
					copy(destino.bytes[int(hasta):int(hasta+n)], origen.bytes[int(desde):int(desde+n)])
				} else {
					for i, value := range origen.bytes[int(desde):int(desde+n)] {
						destino.datos[int(hasta)+i] = int32(int8(value))
					}
				}
			} else {
				copy(destino.datos[int(hasta):int(hasta+n)], origen.datos[int(desde):int(desde+n)])
			}
			return nil, true, nil
		}
	case "clone":
		// `Object.clone()` sobre un arreglo devuelve un arreglo NUEVO del mismo tipo y longitud,
		// con los elementos copiados (copia superficial). `Enum.values()` lo usa para entregar una
		// copia de `$VALUES` sin exponer el arreglo interno: sin esto la llamada caía en el cero y
		// el `<clinit>` que llena `$EnumSwitchMapping$0` se rompía después en un `aget` sobre null.
		// Se modela por la forma del receptor, sin nombrar ninguna clase ni método concreto.
		if proto == "()Ljava/lang/Object;" {
			if arr, ok := receptor.(*arregloDalvik); ok && arr != nil {
				if arr.bytes != nil {
					return &arregloDalvik{tipo: arr.tipo, bytes: append([]byte(nil), arr.bytes...)}, true, nil
				}
				datos := make([]any, len(arr.datos))
				copy(datos, arr.datos)
				return &arregloDalvik{tipo: arr.tipo, datos: datos}, true, nil
			}
		}
	case "compareTo", "compareToIgnoreCase":
		// String.compareTo compara unidades UTF-16 y devuelve la diferencia de la primera distinta
		// (o de longitudes); una referencia null lanza NullPointerException como en Java.
		if es("Ljava/lang/String;") && proto == "(Ljava/lang/String;)I" && len(vals) == 1 {
			texto, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("compareTo sobre un receptor que no es una cadena")
			}
			if vals[0] == nil || vals[0] == int32(0) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
			}
			otro, ok := cadenaDe(vals[0])
			if !ok {
				return nil, true, fmt.Errorf("compareTo recibió un argumento que no es una cadena")
			}
			if nombre == "compareToIgnoreCase" {
				// Java compara la conversión simple lower(upper(cp)), sin expandir caracteres.
				fold := func(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }
				texto, otro = strings.Map(fold, texto), strings.Map(fold, otro)
			}
			izquierda, derecha := unidadesDeCadena(texto), unidadesDeCadena(otro)
			limite := min(len(izquierda), len(derecha))
			for i := 0; i < limite; i++ {
				if izquierda[i] != derecha[i] {
					return int32(izquierda[i]) - int32(derecha[i]), true, nil
				}
			}
			return int32(len(izquierda) - len(derecha)), true, nil
		}
		// `Enum.compareTo` es puro: compara los ordinales que `Enum.<init>` guardó en cada objeto.
		// Sin él el cuerpo del dex devuelve 0 para estados distintos y el guardián de
		// `SavedStateRegistryController.performRestore` lanza aunque el dueño esté en INITIALIZED.
		if proto == "(Ljava/lang/Enum;)I" && len(vals) == 1 {
			a, okA := receptor.(*objetoDalvik)
			b, okB := vals[0].(*objetoDalvik)
			if okA && okB && a != nil && b != nil {
				if oa, hayA := a.campos["enum.ordinal"].(int32); hayA {
					if ob, hayB := b.campos["enum.ordinal"].(int32); hayB {
						return oa - ob, true, nil
					}
				}
			}
		}
	case "ordinal":
		// `Enum.ordinal()` es el índice del objeto en el arreglo `$VALUES` que el `<clinit>` del
		// enum ya llenó en orden de declaración. Se busca por identidad del objeto, sin nombrar
		// ninguna clase: sirve para cualquier enum del dex y para cualquier posición.
		if proto == "()I" && len(vals) == 0 && obj != nil && es("Ljava/lang/Enum;") {
			if cl, ok := m.prog.clases[obj.clase]; ok {
				if v, hay := cl.estaticos[obj.clase+".$VALUES"]; hay {
					if arr, ok := v.(*arregloDalvik); ok {
						for i, elem := range arr.datos {
							if elem == obj {
								return int32(i), true, nil
							}
						}
					}
				}
			}
			// Respaldo: `Enum.<init>(String, I)` guardó en el objeto el ordinal del compilador,
			// que es el mismo índice, por si `$VALUES` aún no se hubiera escrito.
			if n, ok := obj.campos["enum.ordinal"].(int32); ok {
				return n, true, nil
			}
		}
	case "highestOneBit":
		// `Integer.highestOneBit(i)` es una función pura: devuelve el bit más alto que está a uno,
		// o cero si i no tiene ninguno. kotlin.collections.builders.MapBuilder la usa para
		// dimensionar `hashArray`; sin el stub el arreglo salía de longitud cero y el primer
		// `aget` de `addKey$kotlin_stdlib` tumbaba la ejecución en la pestaña.
		if proto == "(I)I" && len(vals) == 1 && es("Ljava/lang/Integer;") {
			v, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			x := uint32(v)
			x |= x >> 1
			x |= x >> 2
			x |= x >> 4
			x |= x >> 8
			x |= x >> 16
			return int32(x &^ (x >> 1)), true, nil
		}
	case "sort":
		if es("Ljava/util/Arrays;") && proto == "([Ljava/lang/Object;Ljava/util/Comparator;)V" && len(vals) == 2 {
			arr, ok := vals[0].(*arregloDalvik)
			if !ok || arr == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "array")
			}
			cmp, ok := vals[1].(*objetoDalvik)
			if !ok || cmp == nil {
				return nil, true, fmt.Errorf("Arrays.sort: comparador natural no modelado")
			}
			clase := cmp.clase
			if cmp.claseConcreta != "" {
				clase = cmp.claseConcreta
			}
			met := m.buscaMetodo(clase, "compare", "(Ljava/lang/Object;Ljava/lang/Object;)I")
			if met == nil {
				return nil, true, fmt.Errorf("Arrays.sort: comparador sin cuerpo %s", clase)
			}
			datos := append([]any(nil), arr.datos...)
			var fallo error
			sort.SliceStable(datos, func(i, j int) bool {
				if fallo != nil {
					return false
				}
				v, err := m.ejecutaCuerpo(clase, met, []any{cmp, datos[i], datos[j]}, []string{clase, "Ljava/lang/Object;", "Ljava/lang/Object;"})
				if err != nil {
					fallo = err
					return false
				}
				n, err := aInt32(v)
				if err != nil {
					fallo = err
					return false
				}
				return n < 0
			})
			if fallo != nil {
				return nil, true, fallo
			}
			copy(arr.datos, datos)
			return nil, true, nil
		}
	case "asList":
		// `Arrays.asList(Object[])` entrega una lista de tamaño fijo sobre esos elementos. Se copian
		// al objeto para que el arreglo original y la lista no compartan estado; la marca distingue
		// esta lista inmutable de un ArrayList al que la app sí puede añadir.
		if len(vals) == 1 && es("Ljava/util/Arrays;") {
			arr, ok := vals[0].(*arregloDalvik)
			if !ok || arr == nil {
				return nil, true, fmt.Errorf("Arrays.asList sobre un registro que no es arreglo")
			}
			return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{
				"lista.inmutable": true,
			}, lista: append([]any(nil), arr.datos...)}, true, nil
		}
	case "copyOf":
		// `Arrays.copyOf` entrega un arreglo nuevo y no nulo del tipo declarado. El cero del
		// framework llegaba nulo al `array-length` del constructor que lo recibía. Se copian los
		// elementos que el dex haya puesto en el origen; si el origen no es un arreglo modelado,
		// el resultado es del tamaño pedido y sin contenido inventado.
		if len(vals) == 2 && es("Ljava/util/Arrays;") {
			n, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			if n < 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/NegativeArraySizeException;", "")
			}
			tipo := retornoDeProto(proto)
			datos := make([]any, int(n))
			if arr, ok := vals[0].(*arregloDalvik); ok && arr != nil {
				copy(datos, arr.datos)
				tipo = arr.tipo
			}
			return &arregloDalvik{tipo: tipo, datos: datos}, true, nil
		}
	case "copyOfRange":
		// `Arrays.copyOfRange` copia el rango [desde, hasta) del arreglo. Si `hasta` pasa de su
		// longitud, el framework rellena con null; los rangos inválidos lanzan la excepción que
		// lanza el JDK, no un arreglo inventado.
		if len(vals) == 3 && es("Ljava/util/Arrays;") {
			arr, ok := vals[0].(*arregloDalvik)
			if !ok || arr == nil {
				return nil, true, fmt.Errorf("Arrays.copyOfRange sobre un registro que no es arreglo")
			}
			desde, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			hasta, err := aInt32(vals[2])
			if err != nil {
				return nil, true, err
			}
			// los tres rangos inválidos no son el mismo error en el JDK 17: un origen negativo y un
			// origen más allá del arreglo son ArrayIndexOutOfBoundsException, pero unos límites
			// invertidos son IllegalArgumentException con el mensaje `desde > hasta`.
			if desde < 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/ArrayIndexOutOfBoundsException;",
					"arraycopy: source index %d out of bounds for object array[%d]", desde, len(arr.datos))
			}
			if desde > hasta {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
					"%d > %d", desde, hasta)
			}
			if desde > int32(len(arr.datos)) {
				return nil, true, nuevaExcepcion("Ljava/lang/ArrayIndexOutOfBoundsException;",
					"arraycopy: length %d is negative", len(arr.datos)-int(desde))
			}
			datos := make([]any, 0, int(hasta-desde))
			for i := int(desde); i < int(hasta); i++ {
				if i < len(arr.datos) {
					datos = append(datos, arr.datos[i])
				} else {
					datos = append(datos, nil)
				}
			}
			return &arregloDalvik{tipo: arr.tipo, datos: datos}, true, nil
		}
	case "fill":
		// `Arrays.fill(long[], desde, hasta, valor)` escribe el valor dado en ese rango. Sin él,
		// `MutableScatterMap.initializeMetadata` deja los huecos del arreglo vacíos y el `<clinit>`
		// que ya corre se cae antes de llegar al código de la app.
		if proto == "([JIIJ)V" && len(vals) == 4 && es("Ljava/util/Arrays;") {
			arr, ok := vals[0].(*arregloDalvik)
			if !ok || arr == nil {
				return nil, true, fmt.Errorf("Arrays.fill sobre un registro que no es arreglo")
			}
			desde, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			hasta, err := aInt32(vals[2])
			if err != nil {
				return nil, true, err
			}
			v, err := aInt64(vals[3])
			if err != nil {
				return nil, true, err
			}
			if desde < 0 || hasta > int32(len(arr.datos)) || desde > hasta {
				return nil, true, fmt.Errorf("Arrays.fill con el rango [%d, %d) sobre un arreglo de %d",
					desde, hasta, len(arr.datos))
			}
			for i := int(desde); i < int(hasta); i++ {
				arr.datos[i] = v
			}
			return nil, true, nil
		}
	case "max":
		// `Math.max(int, int)` también es puro: solo dos comparaciones de los argumentos reales.
		if proto == "(II)I" && len(vals) == 2 && es("Ljava/lang/Math;") {
			a, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			b, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			if a > b {
				return a, true, nil
			}
			return b, true, nil
		}
	case "getMainLooper":
		// `Looper.getMainLooper()` conserva identidad entre llamadas; coroutines compara esta
		// instancia con la de Handler.getLooper() para decidir si puede ejecutar en el hilo principal.
		if len(vals) == 0 && es("Landroid/os/Looper;") {
			return m.looperPrincipalSintetico(), true, nil
		}
	case "myUserHandle":
		if len(vals) == 0 && es("Landroid/os/Process;") && proto == "()Landroid/os/UserHandle;" {
			return &objetoDalvik{clase: "Landroid/os/UserHandle;", campos: map[string]any{
				"user.handle.id": int32(0),
			}}, true, nil
		}
	case "getSerialNumberForUser":
		if len(vals) == 1 && obj != nil && es("Landroid/os/UserManager;") &&
			proto == "(Landroid/os/UserHandle;)J" {
			user, ok := vals[0].(*objetoDalvik)
			if !ok || user == nil || user.clase != "Landroid/os/UserHandle;" {
				return int64(-1), true, nil
			}
			if id, _ := aInt32(user.campos["user.handle.id"]); id == 0 {
				return int64(0), true, nil
			}
			return int64(-1), true, nil
		}
	case "getIdentifier":
		if len(vals) == 0 && obj != nil && es("Landroid/os/UserHandle;") && proto == "()I" {
			if id, ok := obj.campos["user.handle.id"].(int32); ok {
				return id, true, nil
			}
			return int32(-1), true, nil
		}
	case "getInstance":
		if len(vals) == 1 && es("Ljava/security/MessageDigest;") &&
			proto == "(Ljava/lang/String;)Ljava/security/MessageDigest;" {
			algoritmo := strings.ToUpper(strings.ReplaceAll(textoDe(vals[0]), "_", "-"))
			switch algoritmo {
			case "SHA-1", "SHA-256", "SHA-384", "SHA-512":
				return &objetoDalvik{clase: "Ljava/security/MessageDigest;", campos: map[string]any{
					"digest.algoritmo": algoritmo,
				}}, true, nil
			default:
				return nil, true, nuevaExcepcion("Ljava/security/NoSuchAlgorithmException;",
					"%s", algoritmo)
			}
		}
		if len(vals) == 0 && es("Landroid/view/Choreographer;") {
			if m.choreographer == nil {
				m.choreographer = &objetoDalvik{clase: "Landroid/view/Choreographer;", campos: map[string]any{}}
			}
			return m.choreographer, true, nil
		}
	case "digest":
		if len(vals) == 1 && obj != nil && es("Ljava/security/MessageDigest;") &&
			proto == "([B)[B" {
			entrada, _ := vals[0].(*arregloDalvik)
			bytes, err := bytesDeArregloDalvik(entrada)
			if err != nil {
				return nil, true, err
			}
			algoritmo, _ := obj.campos["digest.algoritmo"].(string)
			var salida []byte
			switch algoritmo {
			case "SHA-1":
				digest := sha1.Sum(bytes)
				salida = digest[:]
			case "SHA-256":
				digest := sha256.Sum256(bytes)
				salida = digest[:]
			case "SHA-384":
				digest := sha512.Sum384(bytes)
				salida = digest[:]
			case "SHA-512":
				digest := sha512.Sum512(bytes)
				salida = digest[:]
			default:
				return nil, true, nuevaExcepcion("Ljava/security/IllegalStateException;",
					"MessageDigest has no supported algorithm")
			}
			return arregloBytesDalvik(salida), true, nil
		}
	case "toByteArray":
		if len(vals) == 0 && obj != nil && es("Landroid/content/pm/Signature;") && proto == "()[B" {
			bytes, _ := obj.campos["firma.bytes"].([]byte)
			return arregloBytesDalvik(bytes), true, nil
		}
	case "postFrameCallback":
		if len(vals) == 1 && obj != nil && es("Landroid/view/Choreographer;") &&
			proto == "(Landroid/view/Choreographer$FrameCallback;)V" {
			callback, ok := vals[0].(*objetoDalvik)
			if !ok || callback == nil {
				return nil, true, fmt.Errorf("Choreographer.postFrameCallback recibió un callback nulo")
			}
			// El reloj lógico avanza a 60 Hz. La tarea no corre hasta que el perfil avanza el
			// tiempo; un callback que pida otro frame se queda para el siguiente paso y no forma
			// un bucle síncrono dentro de `postFrameCallback`.
			m.programa(m.ahora()+16, "Choreographer.doFrame", callback, func() error {
				met := m.buscaMetodo(callback.clase, "doFrame", "(J)V")
				if met == nil {
					return fmt.Errorf("%s no implementa Choreographer.FrameCallback.doFrame(J)V", claseCorta(callback.clase))
				}
				nanos := multiplicaInt64Saturado(m.ahora(), 1_000_000)
				_, err := m.ejecutaCuerpo(callback.clase, met, []any{callback, nanos},
					[]string{callback.clase, "J"})
				return err
			})
			return nil, true, nil
		}
	case "removeFrameCallback":
		if len(vals) == 1 && obj != nil && es("Landroid/view/Choreographer;") &&
			proto == "(Landroid/view/Choreographer$FrameCallback;)V" {
			callback, _ := vals[0].(*objetoDalvik)
			m.quitaTareas(callback)
			return nil, true, nil
		}
	case "myLooper":
		if len(vals) == 0 && es("Landroid/os/Looper;") {
			return m.looperPrincipalSintetico(), true, nil
		}
	case "getLooper":
		if len(vals) == 0 && obj != nil && es("Landroid/os/Handler;") {
			if looper, ok := obj.campos["handler.looper"].(*objetoDalvik); ok && looper != nil {
				return looper, true, nil
			}
			return m.looperPrincipalSintetico(), true, nil
		}
	case "getRuntime":
		if len(vals) == 0 && es("Ljava/lang/Runtime;") {
			return m.runtimeSintetico(), true, nil
		}
	case "exec":
		if len(vals) == 3 && obj != nil && es("Ljava/lang/Runtime;") &&
			proto == "([Ljava/lang/String;[Ljava/lang/String;Ljava/io/File;)Ljava/lang/Process;" {
			argumentos, err := termuxVirtualStringArray(vals[0], "Runtime.exec command")
			if err != nil {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "Runtime.exec command: %v", err)
			}
			if len(argumentos) == 0 || argumentos[0] == "" {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "Runtime.exec received no executable")
			}
			var entorno []string
			if vals[1] != nil && vals[1] != int32(0) {
				entorno, err = termuxVirtualStringArray(vals[1], "Runtime.exec environment")
				if err != nil {
					return nil, true, nuevaExcepcion("Ljava/io/IOException;", "%v", err)
				}
			}
			directorio := ""
			if archivo, ok := vals[2].(*objetoDalvik); ok && archivo != nil {
				directorio, _ = archivo.campos["file.ruta"].(string)
			}
			proceso := m.ejecutaProcesoVirtual(nativearm64.VirtualSubprocessRequest{
				Executable: argumentos[0], Arguments: argumentos,
				Environment: entorno, WorkingDirectory: directorio,
				GuestUID: uidInvitadoDeAplicacion(m),
			})
			m.avisaAproximacionApi(candidatos, nombre, proto, "runtime-exec-virtual-go",
				"Runtime.exec ejecutó %q en el shell virtual Go; no se inició un proceso del host", argumentos[0])
			return proceso, true, nil
		}
	case "command":
		if obj != nil && es("Ljava/lang/ProcessBuilder;") {
			if len(vals) == 1 && proto == "([Ljava/lang/String;)Ljava/lang/ProcessBuilder;" {
				argumentos, err := termuxVirtualStringArray(vals[0], "ProcessBuilder.command")
				if err != nil {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "%v", err)
				}
				copia := make([]any, len(argumentos))
				for i, argumento := range argumentos {
					copia[i] = cadenaObjeto(argumento)
				}
				obj.campos["processBuilder.command"] = &arregloDalvik{tipo: "[Ljava/lang/String;", datos: copia}
				return obj, true, nil
			}
			if len(vals) == 1 && proto == "()Ljava/util/List;" {
				return &objetoDalvik{clase: "Ljava/util/List;", campos: map[string]any{
					"processBuilder.command": obj.campos["processBuilder.command"],
				}}, true, nil
			}
		}
	case "directory":
		if len(vals) == 1 && obj != nil && es("Ljava/lang/ProcessBuilder;") &&
			proto == "(Ljava/io/File;)Ljava/lang/ProcessBuilder;" {
			obj.campos["processBuilder.directory"] = vals[0]
			return obj, true, nil
		}
	case "redirectErrorStream":
		if len(vals) == 1 && obj != nil && es("Ljava/lang/ProcessBuilder;") && proto == "(Z)Ljava/lang/ProcessBuilder;" {
			obj.campos["processBuilder.redirectErrorStream"] = boolDe(vals[0])
			return obj, true, nil
		}
	case "availableProcessors":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Runtime;") {
			return int32(1), true, nil
		}
	case "toNanos":
		if len(vals) == 1 && obj != nil && es("Ljava/util/concurrent/TimeUnit;") {
			valor, err := aInt64(vals[0])
			if err != nil {
				return nil, true, err
			}
			factor, _ := aInt64(obj.campos["timeUnit.nanos"])
			return multiplicaInt64Saturado(valor, factor), true, nil
		}
	case "getSingleton":
		// `MimeTypeMap.getSingleton()` entrega la instancia del framework. Sin ella el
		// `getMimeTypeFromExtension` siguiente cae en un receptor nulo y la fila del fichero
		// regular se pierde antes de addView: el gestor de archivos enseñaba las carpetas, pero no
		// leeme.txt (medido en el APK real de la ROM).
		if len(vals) == 0 && es("Landroid/webkit/MimeTypeMap;") {
			return &objetoDalvik{clase: "Landroid/webkit/MimeTypeMap;", campos: map[string]any{}}, true, nil
		}
	case "getMimeTypeFromExtension":
		// La extensión se resuelve contra la tabla de Android; una desconocida devuelve null, como
		// el framework, y es la app la que elige su tipo comodín. El texto de la fila no se toca:
		// sigue viniendo de `File.getName()`.
		if len(vals) == 1 && obj != nil && es("Landroid/webkit/MimeTypeMap;") {
			if mime, ok := mimePorExtension[strings.ToLower(textoDe(vals[0]))]; ok {
				return cadenaObjeto(mime), true, nil
			}
			return nil, true, nil
		}
	case "getUncaughtExceptionHandler":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Thread;") {
			return handlerNoCapturadoDelHilo(obj), true, nil
		}
	case "uncaughtException":
		if len(vals) == 2 && obj != nil && es("Ljava/lang/Thread$UncaughtExceptionHandler;") &&
			boolDe(obj.campos["emulador.threadGroupDefault"]) {
			return nil, true, errorDeExcepcionNoCapturada(vals[0], vals[1])
		}
	case "currentThread":
		// `Thread.currentThread()` es estático y devuelve el hilo que ejecuta la app. La vista
		// previa no tiene hilos reales, pero AndroidX encadena `getStackTrace()` sobre él para
		// construir el mensaje de un parámetro nulo: un hilo sintético con nombre propio basta
		// para que esa cadena no reciba el cero (medido en libre memory game).
		if len(vals) == 0 && es("Ljava/lang/Thread;") {
			return m.hiloPrincipalSintetico(), true, nil
		}
	case "getThread":
		// `Looper.getThread()` devuelve el hilo dueño del looper. El de la vista previa es el mismo
		// hilo sintético que `currentThread()`, para que la app pueda compararlos por identidad.
		if len(vals) == 0 && obj != nil && es("Landroid/os/Looper;") {
			return m.hiloPrincipalSintetico(), true, nil
		}
	case "uptimeMillis":
		// `SystemClock.uptimeMillis()` alimenta los relojes lógicos de la app. Se responde con el
		// reloj del modelo, que es determinista, en vez del cero: el cero hacía que ciertos cálculos
		// de temporización tomaran la rama de «ya venció» antes de tiempo (medido en libre memory
		// game y newpipe).
		if len(vals) == 0 && es("Landroid/os/SystemClock;") {
			var t int64
			if m.reloj != nil {
				t = *m.reloj
			}
			return t, true, nil
		}
	case "getPackageName":
		// el nombre del paquete sale de resources.arsc, que es la misma tabla con la que se
		// resolvieron los id del layout. Sin tabla no hay nombre que inventar: se devuelve una
		// cadena vacía, pero no el cero, porque el framework nunca devuelve null aquí.
		if len(vals) == 0 && (esContexto() || es("Landroid/content/Context;")) {
			paquete := ""
			if m.tabla != nil {
				paquete = m.tabla.nombrePaquete
			}
			return cadenaObjeto(paquete), true, nil
		}
	case "recreate":
		if len(vals) == 0 && obj != nil && obj == m.actividad {
			m.recrearPendiente = true
			return nil, true, nil
		}
	case "setTheme":
		// el tema lo elige el manifiesto o la configuración; en el modelo no hay estilos que
		// aplicar, pero el id se guarda en la actividad para que el Theme sintético sepa qué
		// estilo consultar primero. Si el tema viene del manifiesto, este método no se llama.
		if len(vals) == 1 && (esContexto() || es("Landroid/content/Context;")) {
			if obj != nil {
				if obj.campos == nil {
					obj.campos = map[string]any{}
				}
				obj.campos["tema.id"] = vals[0]
			}
			return nil, true, nil
		}
	case "getTheme":
		// AndroidX pide el tema de la actividad antes de leer los atributos del splash: sin él el
		// receptor de resolveAttribute llegaba nulo y la ejecución cortaba en 8980 pasos. El tema
		// es sintético y está enlazado a la tabla del APK; no hay motor de estilos detrás.
		if len(vals) == 0 && (esContexto() || es("Landroid/app/Activity;") ||
			es("Landroid/content/ContextThemeWrapper;")) {
			m.avisa("tema-sintetico: Activity.getTheme entrega un tema enlazado a la tabla del APK (aproximación)")
			return m.temaSintetico(obj), true, nil
		}
	case "resolveAttribute":
		// se atiende solo sobre el Theme sintético: los atributos se leen de los estilos que ya
		// trae resources.arsc, con la cascada acotada. Un id ausente devuelve false sin valor.
		if proto == "(ILandroid/util/TypedValue;Z)Z" && len(vals) >= 3 && esTemaSintetico(obj) {
			dest, _ := vals[1].(*objetoDalvik)
			return m.resolveAttributeDeTema(obj, vals[0], dest, boolDe(vals[2]))
		}
	case "hasValue":
		// AppCompat comprueba que su tema esté configurado mediante TypedArray.hasValue. El array
		// conserva los attr IDs del dex y el tema sintético consulta resources.arsc, de modo que la
		// respuesta depende de los estilos del APK y no de una constante inventada.
		if len(vals) == 1 && obj != nil && obj.campos["typedArray.sintetico"] == true {
			indice, err := aInt32(vals[0])
			attrs, _ := obj.campos["typedArray.attrs"].(*arregloDalvik)
			if err != nil || indice < 0 || attrs == nil || int(indice) >= len(attrs.datos) {
				return int32(0), true, nil
			}
			id, err := aInt32(attrs.datos[indice])
			if err != nil {
				return int32(0), true, nil
			}
			_, _, encontrado := valorDeTypedArray(obj, uint32(id))
			return boolAInt(encontrado), true, nil
		}
	case "recycle":
		if len(vals) == 0 && obj != nil && obj.campos["typedArray.sintetico"] == true {
			return nil, true, nil
		}
	case "getSystem":
		// los Resources del sistema: el intérprete no tiene gestor de recursos, pero la app
		// necesita un objeto sobre el que pedir las métricas de la pantalla del modelo.
		if len(vals) == 0 && es("Landroid/content/res/Resources;") {
			return &objetoDalvik{clase: "Landroid/content/res/Resources;",
				campos: map[string]any{}}, true, nil
		}
	case "getAssets":
		if len(vals) == 0 && proto == "()Landroid/content/res/AssetManager;" && (esContexto() || es("Landroid/content/Context;", "Landroid/content/res/Resources;")) {
			return &objetoDalvik{clase: "Landroid/content/res/AssetManager;", campos: map[string]any{}}, true, nil
		}
	case "open":
		if obj != nil && es("Landroid/content/res/AssetManager;") && (proto == "(Ljava/lang/String;)Ljava/io/InputStream;" || proto == "(Ljava/lang/String;I)Ljava/io/InputStream;") && len(vals) >= 1 {
			nombreAsset := textoDe(vals[0])
			if nombreAsset == "" || path.Clean(nombreAsset) != nombreAsset || strings.HasPrefix(nombreAsset, "/") || nombreAsset == ".." || strings.HasPrefix(nombreAsset, "../") || strings.Contains(nombreAsset, "\\") || m.apk == nil {
				return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;", "%s", nombreAsset)
			}
			const limite = 64 << 20
			for _, entrada := range m.apk.File {
				if entrada.Name != "assets/"+nombreAsset || entrada.FileInfo().IsDir() {
					continue
				}
				if entrada.UncompressedSize64 > limite {
					return nil, true, nuevaExcepcion("Ljava/io/IOException;", "asset exceeds guest extraction limit")
				}
				r, err := entrada.Open()
				if err != nil {
					return nil, true, nuevaExcepcion("Ljava/io/IOException;", "%v", err)
				}
				datos, err := io.ReadAll(io.LimitReader(r, limite+1))
				cierre := r.Close()
				if err != nil || cierre != nil || len(datos) > limite {
					return nil, true, nuevaExcepcion("Ljava/io/IOException;", "asset read failed")
				}
				return &objetoDalvik{clase: "Ljava/io/ByteArrayInputStream;", campos: map[string]any{"stream.bytes": datos, "stream.offset": int32(0)}}, true, nil
			}
			return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;", "%s", nombreAsset)
		}
	case "getBaseContext":
		if obj != nil && esContexto() && len(vals) == 0 {
			return obj.campos["context.baseD17"], true, nil
		}
	case "attachBaseContext":
		if obj != nil && esContexto() && proto == "(Landroid/content/Context;)V" && len(vals) == 1 {
			if obj.campos["context.baseD17"] != nil {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "Base context already set")
			}
			obj.campos["context.baseD17"] = vals[0]
			return nil, true, nil
		}
	case "getResources":
		// Termux pide los Resources del Context antes de leer el tamaño de letra. El objeto es
		// sintético y no nulo, y está enlazado a la tabla del APK; el aviso deja claro que no hay
		// sistema de recursos detrás. Sin esto el receptor de getDisplayMetrics llegaba nulo.
		// View.getResources usa la misma tabla invitada; no depende de Compose.
		if len(vals) == 0 && proto == "()Landroid/content/res/Resources;" && (esContexto() || es("Landroid/content/Context;") || (obj != nil && (esVista() || es("Landroid/view/View;")))) {
			m.avisa("recursos-sinteticos: Context.getResources entrega los recursos de la tabla del APK")
			return m.recursosSinteticos(), true, nil
		}
	case "sysconf":
		if len(vals) == 1 && es("Landroid/system/Os;") && proto == "(I)J" {
			opcion, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if opcion == 30 { // _SC_PAGESIZE del perfil Android arm64
				return int64(4096), true, nil
			}
			return int64(0), true, nil
		}
	case "chmod":
		if es("Landroid/system/Os;") && len(vals) == 2 &&
			proto == "(Ljava/lang/String;I)V" {
			ruta := strings.TrimSpace(textoDe(vals[0]))
			rom := m.romActiva()
			if !m.esRutaPrivadaPropia(ruta) &&
				!rom.accesoPermitido(ruta, "android.permission.WRITE_EXTERNAL_STORAGE") {
				return nil, true, nuevaExcepcion("Landroid/system/ErrnoException;",
					"Os.chmod(%s): EACCES (Permission denied)", ruta)
			}
			_, nodo, err := m.nodoRom(ruta, true)
			if err != nil {
				return nil, true, err
			}
			if nodo == nil {
				return nil, true, nuevaExcepcion("Landroid/system/ErrnoException;",
					"Os.chmod(%s): ENOENT (No such file or directory)", ruta)
			}
			modo, err := aInt32(vals[1])
			if err != nil {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "%v", err)
			}
			nodo.modo = uint32(modo) & 07777
			rom.modificada = true
			return nil, true, nil
		}
	case "symlink":
		if es("Landroid/system/Os;") && len(vals) == 2 && proto == "(Ljava/lang/String;Ljava/lang/String;)V" {
			destino := textoDe(vals[0])
			ruta := strings.TrimSpace(textoDe(vals[1]))
			rom := m.romActiva()
			if !m.esRutaPrivadaPropia(ruta) &&
				!rom.accesoPermitido(ruta, "android.permission.WRITE_EXTERNAL_STORAGE") {
				return nil, true, nuevaExcepcion("Landroid/system/ErrnoException;",
					"Os.symlink(%s): EACCES (Permission denied)", ruta)
			}
			canonica := m.rutaCanonicaRom(ruta)
			if _, existe := rom.arbol[canonica]; existe || m.existeDirectorioPrivado(canonica) {
				return nil, true, nuevaExcepcion("Landroid/system/ErrnoException;",
					"Os.symlink(%s): EEXIST (File exists)", ruta)
			}
			if m.esRutaPrivadaPropia(ruta) && !m.aseguraDirectoriosPadrePrivados(canonica) {
				return nil, true, nuevaExcepcion("Landroid/system/ErrnoException;",
					"Os.symlink(%s): ENOENT (No such file or directory)", ruta)
			}
			rom.pone(canonica, false, "")
			if nodo := rom.arbol[canonica]; nodo != nil {
				nodo.enlace = destino
				nodo.modo = 0777
			}
			rom.modificada = true
			return nil, true, nil
		}
	case "stat", "lstat":
		// Os.stat/Os.lstat no son ceros de objeto: Android devuelve atributos o lanza
		// ErrnoException. FileAttributes de Termux lee inmediatamente st_mode y los tres tiempos;
		// retornar nil hacía caer la Activity con una excepción distinta de la que su código maneja
		// al comprobar el prefix. La ROM actual no modela enlaces simbólicos, así que ambos consultan
		// el mismo conjunto de nodos existentes y nunca inventan un destino de enlace.
		if proto == "(Ljava/lang/String;)Landroid/system/StructStat;" && len(vals) == 1 &&
			es("Landroid/system/Os;") {
			operacion := "stat"
			if nombre == "lstat" {
				operacion = "lstat"
			}
			ruta := strings.TrimSpace(textoDe(vals[0]))
			rom := m.romActiva()
			_, nodo, err := m.nodoRom(ruta, nombre == "stat")
			if err != nil {
				return nil, true, err
			}
			base := m.baseDatosPrivados()
			privado := base != "" && (ruta == "/data" || ruta == "/data/data" || ruta == base ||
				ruta == base+"/files" || ruta == base+"/cache" || ruta == base+"/code_cache" ||
				ruta == base+"/no_backup" || ruta == base+"/shared_prefs" ||
				strings.HasPrefix(ruta, base+"/") && nodo != nil)
			if nodo == nil && !privado {
				if strings.HasPrefix(ruta, "/storage/") &&
					!rom.accesoPermitido(ruta, "android.permission.READ_EXTERNAL_STORAGE") {
					return nil, true, nuevaExcepcion("Landroid/system/ErrnoException;",
						"Os.%s(%s): EACCES (Permission denied)", operacion, ruta)
				}
				return nil, true, nuevaExcepcion("Landroid/system/ErrnoException;",
					"Os.%s(%s): ENOENT (No such file or directory)", operacion, ruta)
			}
			directorio := nodo == nil || nodo.directorio
			size := int64(0)
			if nodo != nil && !nodo.directorio {
				if nodo.enlace != "" && nombre == "lstat" {
					size = int64(len(nodo.enlace))
				} else if nodo.binario {
					size = int64(len(nodo.bytes))
				} else {
					size = int64(len(nodo.contenido))
				}
			}
			modo := int32(0x8000 | 0644)
			if nodo != nil && nodo.enlace != "" && nombre == "lstat" {
				modo = int32(0xa000 | nodo.modo)
			} else if directorio {
				modo = 0x4000 | 0755
			} else if nodo != nil {
				modo = int32(0x8000 | nodo.modo)
			}
			instante := func() *objetoDalvik {
				return &objetoDalvik{clase: "Landroid/system/StructTimespec;", campos: map[string]any{
					"Landroid/system/StructTimespec;.tv_sec":  int64(0),
					"Landroid/system/StructTimespec;.tv_nsec": int64(0),
				}}
			}
			return &objetoDalvik{clase: "Landroid/system/StructStat;", campos: map[string]any{
				"Landroid/system/StructStat;.st_mode":    modo,
				"Landroid/system/StructStat;.st_ino":     int64(1),
				"Landroid/system/StructStat;.st_dev":     int64(1),
				"Landroid/system/StructStat;.st_rdev":    int64(0),
				"Landroid/system/StructStat;.st_nlink":   int64(1),
				"Landroid/system/StructStat;.st_uid":     int32(10000),
				"Landroid/system/StructStat;.st_gid":     int32(10000),
				"Landroid/system/StructStat;.st_size":    size,
				"Landroid/system/StructStat;.st_blksize": int64(4096),
				"Landroid/system/StructStat;.st_blocks":  int64((size + 511) / 512),
				"Landroid/system/StructStat;.st_atim":    instante(),
				"Landroid/system/StructStat;.st_mtim":    instante(),
				"Landroid/system/StructStat;.st_ctim":    instante(),
			}}, true, nil
		}
	case "getActivityInfo":
		// `NavUtils.getParentActivityName` (classes.dis, 4b9fe2) lee `parentActivityName` sobre
		// el ActivityInfo que devuelve el PackageManager. El paquete no se consulta en la vista
		// previa: se devuelve un ActivityInfo inerte, sin actividad padre ni metadatos, para que
		// el dex tome la rama de «sin padre» en vez de caer en un campo de un objeto nulo.
		if len(vals) == 2 && obj != nil &&
			strings.HasSuffix(obj.clase, "Landroid/content/pm/PackageManager;") {
			return objetoInerte("Landroid/content/pm/ActivityInfo;", "pm.activityInfo"), true, nil
		}
	case "obtainStyledAttributes":
		// Context.obtainStyledAttributes entrega los attrs solicitados y los vincula al tema del
		// contexto. TypedArray.hasValue consulta después el estilo real del APK; la vista previa no
		// fabrica colores o valores de sistema.
		if obj != nil && (esContexto() || es("Landroid/content/res/Resources$Theme;")) &&
			(strings.HasSuffix(proto, ")Landroid/content/res/TypedArray;")) {
			var attrs *arregloDalvik
			indiceAttrs := -1
			for indice, valor := range vals {
				if candidato, ok := valor.(*arregloDalvik); ok && candidato.tipo == "[I" {
					attrs = candidato
					indiceAttrs = indice
					break
				}
			}
			tema := m.temaSintetico(obj)
			if es("Landroid/content/res/Resources$Theme;") {
				tema = obj
			}
			var attributeSet *objetoDalvik
			if indiceAttrs == 1 && len(vals) > 0 {
				attributeSet, _ = vals[0].(*objetoDalvik)
				if attributeSet != nil && !strings.HasSuffix(attributeSet.clase, "Landroid/util/AttributeSet;") {
					attributeSet = nil
				}
			}
			var estilos []uint32
			agregaEstilo := func(id int32) {
				if id > 0 {
					estilos = append(estilos, uint32(id))
				}
			}
			// obtainStyledAttributes(styleRes, attrs): el estilo explícito tiene precedencia
			// sobre defStyleAttr/defStyleRes y sobre el tema base.
			if indiceAttrs == 1 && len(vals) > 0 && strings.HasPrefix(proto, "(I[I)") {
				if id, err := aInt32(vals[0]); err == nil {
					agregaEstilo(id)
				}
			}
			// El style declarado en el propio nodo XML precede a los defaults de la vista.
			if attributeSet != nil {
				if id, err := aInt32(attributeSet.campos["attributeSet.style"]); err == nil {
					agregaEstilo(id)
				}
			}
			// obtainStyledAttributes(set, attrs, defStyleAttr, defStyleRes): se resuelve el
			// atributo de estilo contra el tema primero; el recurso por defecto queda después.
			if indiceAttrs == 1 && len(vals) >= 4 &&
				strings.HasPrefix(proto, "(Landroid/util/AttributeSet;[III)") {
				if attr, err := aInt32(vals[2]); err == nil && attr > 0 {
					if estilo, _, ok := valorDeAtributoTema(tema, uint32(attr)); ok && estilo.tipo == tipoReferencia {
						agregaEstilo(int32(estilo.datos))
					}
				}
				if id, err := aInt32(vals[3]); err == nil {
					agregaEstilo(id)
				}
			}
			return &objetoDalvik{clase: "Landroid/content/res/TypedArray;", campos: map[string]any{
				"typedArray.sintetico":    true,
				"typedArray.attrs":        attrs,
				"typedArray.tema":         tema,
				"typedArray.estilos":      estilos,
				"typedArray.attributeSet": attributeSet,
			}}, true, nil
		}
	case "setTextColor", "getTextColors", "getCurrentTextColor", "setBackgroundTintList", "getBackgroundTintList", "setBackgroundColor", "setSelected", "isSelected", "setPressed", "isPressed", "getDrawableState", "refreshDrawableState":
		if obj != nil && (esVista() || es("Landroid/view/ViewGroup;") || m.prog != nil && m.esVistaDelProyecto(obj.clase)) {
			if v, ok, e := m.viewStateD17(obj, nombre, proto, vals); ok || e != nil {
				return v, ok, e
			}
		}
	case "getDrawable":
		if obj != nil && (esContexto() || esRecursosSinteticos(obj)) && (proto == "(I)Landroid/graphics/drawable/Drawable;" || proto == "(ILandroid/content/res/Resources$Theme;)Landroid/graphics/drawable/Drawable;") && (len(vals) == 1 || len(vals) == 2) {
			id, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			v, e := m.drawableResourceD17(uint32(id))
			return v, true, e
		}
		if obj != nil && obj.campos["typedArray.sintetico"] == true && proto == "(I)Landroid/graphics/drawable/Drawable;" && len(vals) == 1 {
			index, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			attrs, _ := obj.campos["typedArray.attrs"].(*arregloDalvik)
			tema, _ := obj.campos["typedArray.tema"].(*objetoDalvik)
			if attrs == nil || index < 0 || int(index) >= len(attrs.datos) {
				return nil, true, nil
			}
			id, _ := aInt32(attrs.datos[index])
			v, _, ok := valorDeTypedArray(obj, uint32(id))
			if !ok {
				return nil, true, nil
			}
			for i := 0; i < 32 && v.tipo == tipoAtributo; i++ {
				a, ok := colorAttrD16(tema, v.datos)
				if !ok {
					return nil, true, nil
				}
				v = a
			}
			if v.tipo == tipoReferencia {
				d, e := m.drawableResourceD17(v.datos)
				return d, true, e
			}
			if v.tipo >= 0x1c && v.tipo <= 0x1f {
				return colorDrawableD17(int32(v.datos)), true, nil
			}
			return nil, true, nil
		}
	case "getInteger":
		if esRecursosSinteticos(obj) && proto == "(I)I" && len(vals) == 1 {
			id, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			v, _, e := resolveResourceD17(tablaDeRecursosSinteticos(obj), uint32(id), true)
			if e != nil {
				return nil, true, e
			}
			if v.tipo != tipoEnteroHex && v.tipo != tipoEnteroDec {
				return nil, true, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "not an integer resource %#x", id)
			}
			return int32(v.datos), true, nil
		}
	case "ofFloat":
		if es("Landroid/animation/ObjectAnimator;") && proto == "(Ljava/lang/Object;Ljava/lang/String;[F)Landroid/animation/ObjectAnimator;" && len(vals) == 3 {
			target, _ := vals[0].(*objetoDalvik)
			arr, _ := vals[2].(*arregloDalvik)
			if arr == nil || len(arr.datos) == 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "empty float values")
			}
			a := &floatAnimatorD17{target: target, property: textoDe(vals[1]), duration: 300}
			for _, x := range arr.datos {
				n, e := aFloat32(x)
				if e != nil {
					return nil, true, e
				}
				a.values = append(a.values, n)
			}
			return &objetoDalvik{clase: "Landroid/animation/ObjectAnimator;", campos: map[string]any{"animator.floatD17": a}}, true, nil
		}
	case "addState":
		if obj != nil && es("Landroid/animation/StateListAnimator;") && proto == "([ILandroid/animation/Animator;)V" && len(vals) == 2 {
			arr, _ := vals[0].(*arregloDalvik)
			anim, _ := vals[1].(*objetoDalvik)
			if arr == nil || anim == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "state animator")
			}
			a, ok := anim.campos["animator.floatD17"].(*floatAnimatorD17)
			if !ok {
				return nil, false, nil
			}
			var states []int32
			for _, v := range arr.datos {
				n, e := aInt32(v)
				if e != nil {
					return nil, true, e
				}
				states = append(states, n)
			}
			items, _ := obj.campos["animator.statesD17"].([]stateAnimatorD17)
			obj.campos["animator.statesD17"] = append(items, stateAnimatorD17{states: states, a: a})
			return nil, true, nil
		}
	case "setStateListAnimator", "getStateListAnimator", "jumpDrawablesToCurrentState", "setElevation", "getElevation":
		if obj != nil && esVista() {
			switch nombre {
			case "setStateListAnimator":
				if len(vals) == 1 && proto == "(Landroid/animation/StateListAnimator;)V" {
					obj.campos["vista.animatorD17"] = vals[0]
					delete(obj.campos, "vista.animatorSelectedD17")
					m.updateStateAnimatorD17(obj)
					return nil, true, nil
				}
			case "getStateListAnimator":
				if len(vals) == 0 {
					return obj.campos["vista.animatorD17"], true, nil
				}
			case "jumpDrawablesToCurrentState":
				if len(vals) == 0 {
					if a, ok := obj.campos["vista.activeAnimatorD17"].(*floatAnimatorD17); ok {
						a.finish(m, true)
					}
					return nil, true, nil
				}
			case "setElevation":
				if len(vals) == 1 && proto == "(F)V" {
					v, e := aFloat32(vals[0])
					if e != nil {
						return nil, true, e
					}
					obj.campos["vista.elevationD17"] = v
					return nil, true, nil
				}
			case "getElevation":
				if len(vals) == 0 && proto == "()F" {
					return elevationD17(obj, m.ahora()), true, nil
				}
			}
		}
	case "getResourceId", "getDimensionPixelSize", "getDimensionPixelOffset":
		if obj != nil && obj.campos["typedArray.sintetico"] == true && len(vals) == 2 && proto == "(II)I" {
			index, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			fallback, e := aInt32(vals[1])
			if e != nil {
				return nil, true, e
			}
			attrs, _ := obj.campos["typedArray.attrs"].(*arregloDalvik)
			tema, _ := obj.campos["typedArray.tema"].(*objetoDalvik)
			if attrs == nil || index < 0 || int(index) >= len(attrs.datos) {
				return fallback, true, nil
			}
			id, _ := aInt32(attrs.datos[index])
			v, _, ok := valorDeTypedArray(obj, uint32(id))
			if !ok {
				return fallback, true, nil
			}
			for i := 0; i < 32 && v.tipo == tipoAtributo; i++ {
				a, ok := colorAttrD16(tema, v.datos)
				if !ok {
					return fallback, true, nil
				}
				v = a
			}
			if nombre == "getResourceId" {
				if v.tipo == tipoReferencia {
					return int32(v.datos), true, nil
				}
				return fallback, true, nil
			}
			t := tablaDeTemaSintetico(tema)
			if t != nil {
				_, d, typ, r := resuelveValorDeTema(t, v, true, 0)
				if r {
					v = valor{tipo: byte(typ), datos: d}
				}
			}
			if v.tipo == tipoDimension {
				if dp, ok := dpDeComplejo(v.datos); ok {
					px := float64(dp) * dpiPantalla / 160
					if nombre == "getDimensionPixelSize" {
						n := int32(px + 0.5)
						if px < 0 {
							n = int32(px - 0.5)
						}
						if n == 0 && px != 0 {
							if px < 0 {
								n = -1
							} else {
								n = 1
							}
						}
						return n, true, nil
					}
					return int32(px), true, nil
				}
			}
			return fallback, true, nil
		}
	case "getWindow":
		// AppCompat observa la ventana de la actividad en `ensureWindow`; sin objeto llegaba a
		// `attachToWindow` con cero y lanzaba «We have not been given a Window». Se entrega una
		// Window inerte y estable: `attachToWindow` le pone un callback y `EdgeToEdge.enable`
		// vuelve a pedirla desde la actividad (`classes.dis`, 18d4a2) antes de pedir el decorador.
		if len(vals) == 0 && (esContexto() || es("Landroid/app/Activity;") ||
			(obj != nil && strings.Contains(obj.clase, "Activity"))) {
			if obj == nil {
				return &objetoDalvik{clase: "Landroid/view/Window;", campos: map[string]any{}}, true, nil
			}
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			if v, ok := obj.campos["ventana.window"].(*objetoDalvik); ok && v != nil {
				return v, true, nil
			}
			v := &objetoDalvik{clase: "Landroid/view/Window;", campos: map[string]any{}}
			obj.campos["ventana.window"] = v
			if root := obj.campos["actividad.raizD18"]; root != nil {
				v.campos["ventana.contenido"] = root
			}
			return v, true, nil
		}
	case "getAttributes", "setAttributes", "addFlags", "clearFlags", "setLayout", "setSoftInputMode", "setDimAmount", "setType", "setFormat":
		if obj != nil && es("Landroid/view/Window;") {
			if v, ok, err := m.windowD17(obj, nombre, proto, vals); ok || err != nil {
				return v, ok, err
			}
		}
	case "getInsetsController":
		if len(vals) == 0 && proto == "()Landroid/view/WindowInsetsController;" && obj != nil && es("Landroid/view/Window;") {
			if c, ok := obj.campos["ventana.insetsController"].(*objetoDalvik); ok && c != nil {
				return c, true, nil
			}
			c := &objetoDalvik{clase: "Landroid/view/WindowInsetsController;", campos: map[string]any{"insets.appearance": int32(0)}}
			obj.campos["ventana.insetsController"] = c
			m.avisa("insets-modelo: se conserva la apariencia solicitada; no se emulan barras ni Surface del sistema")
			return c, true, nil
		}
	case "setSystemBarsAppearance":
		if len(vals) == 2 && proto == "(II)V" && obj != nil && es("Landroid/view/WindowInsetsController;") {
			valor, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			mascara, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			anterior, _ := obj.campos["insets.appearance"].(int32)
			obj.campos["insets.appearance"] = (anterior &^ mascara) | (valor & mascara)
			return nil, true, nil
		}
	case "getSystemBarsAppearance":
		if len(vals) == 0 && proto == "()I" && obj != nil && es("Landroid/view/WindowInsetsController;") {
			a, _ := obj.campos["insets.appearance"].(int32)
			return a, true, nil
		}
	case "setCallback":
		if len(vals) == 1 && obj != nil && es("Landroid/view/Window;") && proto == "(Landroid/view/Window$Callback;)V" {
			obj.campos["ventana.callback"] = vals[0]
			return nil, true, nil
		}
	case "getCallback":
		// `AppCompatDelegateImpl.attachToWindow` (classes.dis, 1980e8) envuelve el callback que
		// ya tuviera la Window en un `AppCompatWindowCallback`, cuyo constructor lanza
		// «Window callback may not be null» si llega nulo. La vista previa no tiene ciclo de
		// eventos: se entrega un callback inerte, ligado a esa Window y reutilizado.
		if len(vals) == 0 && obj != nil && strings.HasSuffix(obj.clase, "Landroid/view/Window;") {
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			if cb, ok := obj.campos["ventana.callback"].(*objetoDalvik); ok && cb != nil {
				return cb, true, nil
			}
			cb := objetoInerte("Landroid/view/Window$Callback;", "ventana.callback")
			obj.campos["ventana.callback"] = cb
			return cb, true, nil
		}
	case "getDecorView":
		// `EdgeToEdge.enable` (classes.dis, 18d4aa) pide el decorador de la Window y encadena
		// ViewCompat sobre él; `ComponentActivity.setContent` pide dentro el id `content`. Se
		// entrega un ViewGroup inerte con ese id para que el ComposeView se pueda añadir.
		if len(vals) == 0 && obj != nil && strings.HasSuffix(obj.clase, "Landroid/view/Window;") {
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			if v, ok := obj.campos["ventana.decorView"].(*objetoDalvik); ok && v != nil {
				return v, true, nil
			}
			v := &objetoDalvik{clase: "Landroid/view/ViewGroup;", campos: map[string]any{},
				id: 0x01020002}
			obj.campos["ventana.decorView"] = v
			return v, true, nil
		}
	case "getLocales":
		// AppCompat pasa las locales del Configuration a `LocaleList.toLanguageTags`. El
		// Configuration sintético no trae locale del dispositivo, pero sí un LocaleList no nulo
		// para que la cadena subsiguiente no caiga en un receptor nulo.
		if len(vals) == 0 && obj != nil && obj.clase == "Landroid/content/res/Configuration;" {
			return &objetoDalvik{clase: "Landroid/os/LocaleList;", campos: map[string]any{}}, true, nil
		}
	case "toLanguageTags":
		if len(vals) == 0 && obj != nil && obj.clase == "Landroid/os/LocaleList;" {
			return cadenaObjeto(""), true, nil
		}
	case "getConfiguration":
		// Una app que decide su tema por API pide la configuración tras elegir «seguir al sistema»
		// (`uiMode & 48`). Sin este objeto el `iget uiMode` siguiente llegaba a un receptor nulo y
		// cortaba la ejecución. Se entrega una configuración no nula con el modo noche del aparato
		// que muestra el oráculo, y se avisa: no se elige ninguna cadena ni color nuevo aquí.
		if len(vals) == 0 && (es("Landroid/content/res/Resources;") || esRecursosSinteticos(obj)) {
			m.avisa("configuracion-sintetica: Resources.getConfiguration entrega uiMode de noche del aparato")
			return &objetoDalvik{clase: "Landroid/content/res/Configuration;", campos: map[string]any{
				"Landroid/content/res/Configuration;.uiMode": int32(32), // UI_MODE_NIGHT_YES
			}}, true, nil
		}
	case "getDisplayMetrics":
		// las métricas son la pantalla que el modelo publica (360 por 640 dp en la vista previa). Se
		// ponen como campos del objeto para que un `iget widthPixels` lea el mismo valor. Se atiende
		// tanto el Resources del sistema como el sintético del Context.
		if len(vals) == 0 && obj != nil &&
			(es("Landroid/content/res/Resources;") || esRecursosSinteticos(obj)) {
			return &objetoDalvik{clase: "Landroid/util/DisplayMetrics;", campos: displayMetricsD17()}, true, nil
		}
	case "applyDimension":
		// TypedValue convierte unidades con las métricas que entrega Resources. El perfil del preview
		// es mdpi (1 px por dp/sp y 160 dpi); se respeta también un DisplayMetrics DEX que la app
		// haya creado y modificado.
		if len(vals) == 3 && es("Landroid/util/TypedValue;") &&
			proto == "(IFLandroid/util/DisplayMetrics;)F" {
			unidad, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			valor, err := aFloat32(vals[1])
			if err != nil {
				return nil, true, err
			}
			metricas, ok := vals[2].(*objetoDalvik)
			if !ok || metricas == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "metrics")
			}
			leeMetrica := func(nombre string) float32 {
				if medida, ok := metricas.campos["Landroid/util/DisplayMetrics;."+nombre]; ok {
					if numero, err := aFloat32(medida); err == nil {
						return numero
					}
				}
				return 0
			}
			switch unidad {
			case 0: // COMPLEX_UNIT_PX
				return valor, true, nil
			case 1: // COMPLEX_UNIT_DIP
				return valor * leeMetrica("density"), true, nil
			case 2: // COMPLEX_UNIT_SP
				return valor * leeMetrica("scaledDensity"), true, nil
			case 3: // COMPLEX_UNIT_PT
				return valor * leeMetrica("xdpi") * (1.0 / 72.0), true, nil
			case 4: // COMPLEX_UNIT_IN
				return valor * leeMetrica("xdpi"), true, nil
			case 5: // COMPLEX_UNIT_MM
				return valor * leeMetrica("xdpi") * (1.0 / 25.4), true, nil
			default:
				return float32(0), true, nil
			}
		}
	case "getPackageManager":
		// el PackageManager de la app: un objeto con identidad que se pasa a los adaptadores y desde
		// el que se piden los paquetes instalados (una lista vacía, sin sistema, más abajo).
		if len(vals) == 0 && esContexto() {
			return &objetoDalvik{clase: "Landroid/content/pm/PackageManager;",
				campos: map[string]any{}}, true, nil
		}
	case "getApplicationInfo":
		if len(vals) == 0 && esContexto() && proto == "()Landroid/content/pm/ApplicationInfo;" {
			if info := applicationInfoDelApk(m); info != nil {
				return info, true, nil
			}
		}
		if len(vals) == 2 && obj != nil && es("Landroid/content/pm/PackageManager;") &&
			proto == "(Ljava/lang/String;I)Landroid/content/pm/ApplicationInfo;" &&
			textoDe(vals[0]) == m.apkPackage {
			if info := applicationInfoDelApk(m); info != nil {
				return info, true, nil
			}
		}
	case "getPackageInfo":
		if len(vals) == 2 && obj != nil && es("Landroid/content/pm/PackageManager;") &&
			proto == "(Ljava/lang/String;I)Landroid/content/pm/PackageInfo;" {
			paquete := textoDe(vals[0])
			if paquete == m.apkPackage && paquete != "" {
				ruta := "/data/app/" + paquete + "/base.apk"
				firmas := &arregloDalvik{tipo: "[Landroid/content/pm/Signature;", datos: []any{}}
				if len(m.apkCertificate) > 0 {
					firmas.datos = append(firmas.datos, &objetoDalvik{
						clase:  "Landroid/content/pm/Signature;",
						campos: map[string]any{"firma.bytes": append([]byte(nil), m.apkCertificate...)},
					})
				}
				return &objetoDalvik{clase: "Landroid/content/pm/PackageInfo;", campos: map[string]any{
					"Landroid/content/pm/PackageInfo;.packageName":     cadenaObjeto(paquete),
					"Landroid/content/pm/PackageInfo;.applicationInfo": applicationInfoDelApk(m),
					"Landroid/content/pm/PackageInfo;.versionName":     cadenaObjeto(m.apkVersion),
					"Landroid/content/pm/PackageInfo;.versionCode":     m.apkVersionCode,
					"Landroid/content/pm/PackageInfo;.longVersionCode": int64(m.apkVersionCode),
					"Landroid/content/pm/PackageInfo;.signatures":      firmas,
					"Landroid/content/pm/PackageInfo;.sourceDir":       cadenaObjeto(ruta),
				}}, true, nil
			}
			for _, instalada := range appsDelPackageManager(m) {
				if instalada.paquete == paquete {
					return paqueteSembrado(instalada), true, nil
				}
			}
			return nil, true, nuevaExcepcion("Landroid/content/pm/PackageManager$NameNotFoundException;",
				"Package %s was not found", paquete)
		}
	case "hasSystemFeature":
		if obj != nil && len(vals) == 1 && es("Landroid/content/pm/PackageManager;") &&
			proto == "(Ljava/lang/String;)Z" {
			caracteristica := textoDe(vals[0])
			disponible := m.prog != nil && m.prog.caracteristicasSistema[caracteristica]
			if !disponible {
				m.avisaAproximacionApi(candidatos, nombre, proto, "caracteristicas-dispositivo-del-perfil",
					"PackageManager.hasSystemFeature(%q): no está seleccionada en el perfil; devuelve false",
					caracteristica)
			}
			return boolAInt(disponible), true, nil
		}
	case "registerActivityLifecycleCallbacks":
		// Android entrega estos callbacks alrededor del ciclo de vida real de cada Activity. La
		// vista previa ejecuta una sola actividad por orden y aún no modela ese observador; aceptar
		// el registro evita confundir una API ausente con un fallo de arranque.
		if obj != nil && len(vals) == 1 && es("Landroid/app/Activity;") &&
			proto == "(Landroid/app/Application$ActivityLifecycleCallbacks;)V" {
			m.avisaAproximacionApi(candidatos, nombre, proto, "callbacks-ciclo-vida-sinteticos",
				"Activity.registerActivityLifecycleCallbacks: se acepta el registro sin despachar eventos")
			return nil, true, nil
		}
	case "getMainExecutor":
		// Context.getMainExecutor entrega tareas a la cola del hilo de interfaz. El preview tiene un
		// solo hilo lógico, así que el Executor conserva esa cola y difiere el Runnable hasta avanzar
		// el reloj; nunca crea un hilo del host ni ejecuta callbacks de forma reentrante.
		if len(vals) == 0 && esContexto() &&
			proto == "()Ljava/util/concurrent/Executor;" {
			return &objetoDalvik{clase: "Ljava/util/concurrent/Executor;",
				campos: map[string]any{"executor.principal": true}}, true, nil
		}
	case "getViewModelStore":
		// `ViewModelProvider.<init>` (classes.dis, 4f8148) pide el store al dueño y el cero ía
		// directo al `getClass()` del constructor con CreationExtras. La vista previa no crea
		// ViewModels: se entrega un store inerte y estable por dueño, sin entradas.
		if len(vals) == 0 && obj != nil &&
			(esContexto() || strings.Contains(obj.clase, "Activity") ||
				strings.Contains(obj.clase, "ViewModelStoreOwner")) {
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			if store, ok := obj.campos["viewmodel.store"].(*objetoDalvik); ok && store != nil {
				return store, true, nil
			}
			store := viewModelStoreSintetico()
			obj.campos["viewmodel.store"] = store
			return store, true, nil
		}
	case "getApplication", "getApplicationContext":
		// el Application es distinto de la Activity, como en el framework; se marca como contexto
		// para que las llamadas posteriores sobre él se reconozcan igual que sobre la actividad.
		// `ComponentActivity.getViewModelStore` comprueba `getApplication()` antes de crear el
		// store: sin esta referencia entraba en la rama de «activity not attached» y entregaba
		// null, que llegaba como store nulo al `FragmentManagerViewModel.getInstance`.
		if len(vals) == 0 && esContexto() {
			return &objetoDalvik{clase: "Landroid/app/Application;",
				campos: map[string]any{"esContexto": true}}, true, nil
		}
	case "createDeviceProtectedStorageContext":
		// Android devuelve otro Context con acceso al almacenamiento privado protegido por
		// dispositivo. Este preview no mantiene dos sandboxes de archivos; conservar el Context
		// permite que las llamadas posteriores produzcan la excepción real de archivo ausente en
		// lugar de un receptor nulo. No se afirma que exista almacenamiento protegido real.
		if len(vals) == 0 && esContexto() && proto == "()Landroid/content/Context;" {
			m.avisaAproximacionApi(candidatos, nombre, proto, "contexto-storage-protegido",
				"createDeviceProtectedStorageContext: se conserva el Context; no hay sandbox privado de Android")
			return obj, true, nil
		}
	case "openFileInput":
		// Context.openFileInput lanza FileNotFoundException cuando el archivo privado no existe.
		// Devolver un error Go o el cero null evita que el try/catch DEX de AndroidX pueda tomar su
		// ruta de ausencia normal (medido en WallpaperInteractiveWatchFaceInstanceParams).
		if len(vals) == 1 && obj != nil && esContexto() &&
			proto == "(Ljava/lang/String;)Ljava/io/FileInputStream;" {
			return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;",
				"open failed: %s (No such file or directory)", textoDe(vals[0]))
		}
	case "getFragmentManager":
		// Lifecycle inyecta ReportFragment desde Activity.onCreate. La vista previa ya despacha su
		// ciclo de vida desde el modelo de pantallas, así que conserva un FragmentManager sintético
		// que informa ese ReportFragment como instalado y evita correr una transacción de framework.
		if len(vals) == 0 && obj != nil && es("Landroid/app/Activity;") &&
			proto == "()Landroid/app/FragmentManager;" {
			m.avisaAproximacionApi(candidatos, nombre, proto, "fragment-manager-lifecycle-sintetico",
				"Activity.getFragmentManager: se modela el ReportFragment de Lifecycle sin transacciones reales (aproximación)")
			return &objetoDalvik{clase: "Landroid/app/FragmentManager;", campos: map[string]any{
				"fragment.manager.lifecycle.sintetico": true,
			}}, true, nil
		}
	case "findFragmentByTag":
		if len(vals) == 1 && obj != nil && obj.campos["fragment.manager.lifecycle.sintetico"] == true &&
			proto == "(Ljava/lang/String;)Landroid/app/Fragment;" {
			tag, _ := cadenaDe(vals[0])
			if tag == "androidx.lifecycle.LifecycleDispatcher.report_fragment_tag" {
				fragment := objetoInerte("Landroid/app/Fragment;", markerInerteNativo)
				fragment.campos["fragment.tag"] = tag
				return fragment, true, nil
			}
			return nil, true, nil
		}
	case "getWindowManager":
		if obj != nil && len(vals) == 0 && esContexto() {
			return windowManagerD17(obj), true, nil
		}
	case "getDefaultDisplay":
		if obj != nil && es("Landroid/view/WindowManager;") && len(vals) == 0 {
			if d, ok := obj.campos["wm.display"].(*objetoDalvik); ok {
				return d, true, nil
			}
			d := &objetoDalvik{clase: "Landroid/view/Display;", campos: map[string]any{}}
			obj.campos["wm.display"] = d
			return d, true, nil
		}
	case "getMetrics", "getRealMetrics":
		if obj != nil && es("Landroid/view/Display;") && len(vals) == 1 {
			if d, ok := vals[0].(*objetoDalvik); ok && d != nil {
				for k, v := range displayMetricsD17() {
					d.campos[k] = v
				}
				return nil, true, nil
			}
			return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "metrics")
		}
	case "getSystemService":
		if len(vals) == 1 && obj != nil && esContexto() && textoDe(vals[0]) == "window" {
			return windowManagerD17(obj), true, nil
		}
		if len(vals) == 1 && obj != nil && esContexto() && textoDe(vals[0]) == "layout_inflater" {
			return inflaterD17(obj), true, nil
		}
		// StorageManager refleja el volumen virtual, no descubre dispositivos del host.
		if len(vals) == 1 && esContexto() && stubsFrameworkActivos &&
			((proto == "(Ljava/lang/String;)Ljava/lang/Object;" && textoDe(vals[0]) == "storage") ||
				(proto == "(Ljava/lang/Class;)Ljava/lang/Object;" && claseDeLiteral(vals[0]) == "Landroid/os/storage/StorageManager;")) {
			return &objetoDalvik{clase: "Landroid/os/storage/StorageManager;", campos: map[string]any{}}, true, nil
		}
		// dexdump de classes14.dex, call site 013cf0-013d08 del constructor de TerminalView:
		// `const-string "accessibility"` → `getSystemService(Ljava/lang/String;)Ljava/lang/Object;`
		// → `check-cast` a AccessibilityManager → `isEnabled:()Z` → `iput-boolean
		// mAccessibilityEnabled`. En Android el servicio existe aunque no haya servicios de
		// accesibilidad; el cero que devolvía antes dejaba nulo el receptor y cortaba la
		// construcción de la vista. Se modela SOLO ese nombre con la firma exacta del dex;
		// cualquier otro servicio sigue cayendo al cero de su tipo.
		if len(vals) == 1 && esContexto() && stubsFrameworkActivos &&
			proto == "(Ljava/lang/String;)Ljava/lang/Object;" {
			if nombreServicio, ok := cadenaDe(vals[0]); ok && nombreServicio == "accessibility" {
				m.avisa("getSystemService(accessibility): gestor inerte, sin servicios de " +
					"accesibilidad reales (aproximación)")
				return objetoInerte("Landroid/view/accessibility/AccessibilityManager;",
					markerInerteAccesibilidad), true, nil
			}
			if nombreServicio, ok := cadenaDe(vals[0]); ok && nombreServicio == "keyguard" {
				m.avisaAproximacionApi(candidatos, nombre, proto, "estado-keyguard-sintetico",
					"getSystemService(keyguard): se entrega un KeyguardManager del perfil desbloqueado; no hay pantalla de bloqueo real")
				return &objetoDalvik{clase: "Landroid/app/KeyguardManager;", campos: map[string]any{
					"keyguard.manager": true,
				}}, true, nil
			}
			if nombreServicio, ok := cadenaDe(vals[0]); ok && nombreServicio == "power" {
				m.avisaAproximacionApi(candidatos, nombre, proto, "power-manager-sintetico",
					"getSystemService(power): se entrega un PowerManager sin hardware de energía real")
				return &objetoDalvik{clase: "Landroid/os/PowerManager;", campos: map[string]any{
					"power.manager": true,
				}}, true, nil
			}
			if nombreServicio, ok := cadenaDe(vals[0]); ok && nombreServicio == "activity" {
				m.avisaAproximacionApi(candidatos, nombre, proto, "activity-manager-memoria-perfil",
					"getSystemService(activity): ActivityManager devuelve la memoria configurada en el perfil de preview")
				return &objetoDalvik{clase: "Landroid/app/ActivityManager;", campos: map[string]any{
					"activity.manager": true,
				}}, true, nil
			}
			if nombreServicio, ok := cadenaDe(vals[0]); ok && nombreServicio == "user" {
				m.avisaAproximacionApi(candidatos, nombre, proto, "android-user-principal-sintetico",
					"getSystemService(user): el perfil Android invitado expone un UserManager de un solo usuario principal")
				return &objetoDalvik{clase: "Landroid/os/UserManager;", campos: map[string]any{
					"user.manager": true,
				}}, true, nil
			}
			if nombreServicio, ok := cadenaDe(vals[0]); ok && nombreServicio == "notification" {
				m.avisaAproximacionApi(candidatos, nombre, proto, "notification-manager-memoria",
					"getSystemService(notification): notificaciones conservadas en memoria, sin UI del sistema")
				return objetoInerte("Landroid/app/NotificationManager;", markerInerteNotificaciones), true, nil
			}
		}
	case "getStorageVolumes", "getPrimaryStorageVolume":
		if obj != nil && es("Landroid/os/storage/StorageManager;") && len(vals) == 0 {
			rom := m.romActiva()
			vol := &objetoDalvik{clase: "Landroid/os/storage/StorageVolume;", campos: map[string]any{"storage.root": rom.almacen}}
			if nombre == "getPrimaryStorageVolume" && proto == "()Landroid/os/storage/StorageVolume;" {
				return vol, true, nil
			}
			if nombre == "getStorageVolumes" && proto == "()Ljava/util/List;" {
				return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: []any{vol}}, true, nil
			}
		}
	case "getDirectory", "getState", "isPrimary", "isEmulated", "isRemovable":
		if obj != nil && es("Landroid/os/storage/StorageVolume;") && len(vals) == 0 {
			root, ok := obj.campos["storage.root"].(string)
			if !ok {
				break
			}
			rom := m.romActiva()
			n := rom.arbol[rom.canonica(root)]
			mounted := n != nil && n.directorio && root == rom.almacen
			switch nombre {
			case "getDirectory":
				if proto == "()Ljava/io/File;" {
					if mounted {
						return objetoDeRuta(root), true, nil
					}
					return nil, true, nil
				}
			case "getState":
				if proto == "()Ljava/lang/String;" {
					if mounted {
						return cadenaObjeto("mounted"), true, nil
					}
					return cadenaObjeto("removed"), true, nil
				}
			case "isPrimary", "isEmulated":
				if proto == "()Z" {
					return int32(1), true, nil
				}
			case "isRemovable":
				if proto == "()Z" {
					return int32(0), true, nil
				}
			}
		}
	case "notify":
		// Los servicios pueden publicar una notificación durante su inicialización. Mantenerla
		// asociada al gestor completa la llamada síncrona de la app sin fingir que existe una
		// bandeja del sistema en la vista previa.
		if len(vals) == 2 && obj != nil && obj.clase == "Landroid/app/NotificationManager;" &&
			obj.campos[markerInerteNotificaciones] != nil && proto == "(ILandroid/app/Notification;)V" {
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			entradas, _ := obj.campos["notification.manager.entries"].(map[int32]any)
			if entradas == nil {
				entradas = map[int32]any{}
				obj.campos["notification.manager.entries"] = entradas
			}
			entradas[id] = vals[1]
			return nil, true, nil
		}
	case "cancelAll":
		if len(vals) == 0 && obj != nil && obj.clase == "Landroid/app/NotificationManager;" &&
			obj.campos[markerInerteNotificaciones] != nil && proto == "()V" {
			obj.campos["notification.manager.entries"] = map[int32]any{}
			return nil, true, nil
		}
	case "getMemoryInfo":
		if len(vals) == 1 && obj != nil && es("Landroid/app/ActivityManager;") &&
			proto == "(Landroid/app/ActivityManager$MemoryInfo;)V" {
			info, ok := vals[0].(*objetoDalvik)
			if !ok || info == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "outInfo")
			}
			if info.campos == nil {
				info.campos = map[string]any{}
			}
			const ownerMemoryInfo = "Landroid/app/ActivityManager$MemoryInfo;."
			info.campos[ownerMemoryInfo+"availMem"] = m.memoriaDisponibleBytes
			info.campos[ownerMemoryInfo+"totalMem"] = m.memoriaTotalBytes
			info.campos[ownerMemoryInfo+"threshold"] = m.memoriaUmbralBytes
			info.campos[ownerMemoryInfo+"lowMemory"] = boolAInt(m.memoriaDisponibleBytes <= m.memoriaUmbralBytes)
			return nil, true, nil
		}
	case "addCallback":
		if obj != nil && es("Landroid/view/SurfaceHolder;") && len(vals) == 1 &&
			proto == "(Landroid/view/SurfaceHolder$Callback;)V" {
			callback, _ := vals[0].(*objetoDalvik)
			if callback != nil {
				actuales, _ := obj.campos["surface.callbacks"].([]*objetoDalvik)
				for _, actual := range actuales {
					if actual == callback {
						return nil, true, nil
					}
				}
				obj.campos["surface.callbacks"] = append(actuales, callback)
			}
			return nil, true, nil
		}
	case "removeCallback":
		if obj != nil && es("Landroid/view/SurfaceHolder;") && len(vals) == 1 &&
			proto == "(Landroid/view/SurfaceHolder$Callback;)V" {
			callback, _ := vals[0].(*objetoDalvik)
			actuales, _ := obj.campos["surface.callbacks"].([]*objetoDalvik)
			for i, actual := range actuales {
				if actual == callback {
					actuales = append(actuales[:i], actuales[i+1:]...)
					break
				}
			}
			obj.campos["surface.callbacks"] = actuales
			return nil, true, nil
		}
	case "createPackageContext":
		// Termux pide un contexto del paquete para leer sus propiedades. La vista previa no tiene
		// otros paquetes instalados: se devuelve un Context inerte, marcado como contexto para que
		// `getSharedPreferences` y compañía sigan reconociéndolo, sin crear ficheros ni paquetes.
		if len(vals) == 2 && esContexto() {
			return &objetoDalvik{clase: "Landroid/content/Context;",
				campos: map[string]any{"esContexto": true}}, true, nil
		}
	case "startService":
		if obj != nil && proto == "(Landroid/content/Intent;)Landroid/content/ComponentName;" &&
			len(vals) == 1 && (esContexto() || es("Landroid/content/Context;", "Landroid/app/Activity;")) {
			componente, valido, err := m.iniciaServicio(vals[0])
			if err != nil {
				return nil, true, err
			}
			if !valido {
				m.avisa("startService-sin-componente: solo se inician Services explícitos declarados en el manifiesto")
			}
			return componente, true, nil
		}
	case "bindService":
		// Android crea o reutiliza la instancia del Service y conserva el IBinder que devuelve
		// onBind. El callback se difiere hasta que onResume acaba, como una entrega del hilo UI.
		if obj != nil && proto == "(Landroid/content/Intent;Landroid/content/ServiceConnection;I)Z" &&
			len(vals) == 3 && (esContexto() || es("Landroid/content/Context;", "Landroid/app/Activity;")) {
			conexion, _ := vals[1].(*objetoDalvik)
			ligada, err := m.ligaServicio(vals[0], conexion)
			if err != nil {
				return nil, true, err
			}
			if !ligada {
				m.avisa("bindService-sin-componente: solo se ligan Services explícitos declarados en el manifiesto")
			}
			return boolAInt(ligada), true, nil
		}
	case "unbindService":
		// El desligado es inerte: olvida la referencia registrada, sin detener nada ni avisar a la
		// app. Si la conexión no estaba ligada, no hay nada que quitar y la llamada también termina
		// sin efecto.
		if obj != nil && proto == "(Landroid/content/ServiceConnection;)V" && len(vals) == 1 &&
			(esContexto() || es("Landroid/content/Context;", "Landroid/app/Activity;")) {
			conexion, _ := vals[0].(*objetoDalvik)
			m.desligaServicio(conexion)
			return nil, true, nil
		}
	case "onServiceConnected", "onServiceDisconnected":
		// Si la aplicación implementa la interfaz en el dex, su método propio gana en `invoca` y este
		// stub no se alcanza. Para un objeto del framework sin implementación, el callback por defecto
		// es vacío.
		if esConexionServicio(obj) &&
			((nombre == "onServiceConnected" &&
				proto == "(Landroid/content/ComponentName;Landroid/os/IBinder;)V" && len(vals) == 2) ||
				(nombre == "onServiceDisconnected" &&
					proto == "(Landroid/content/ComponentName;)V" && len(vals) == 1)) {
			return nil, true, nil
		}
	case "checkPermission":
		// PackageManager no concede por omisión ni consulta otros paquetes del host.
		if obj != nil && es("Landroid/content/pm/PackageManager;") && proto == "(Ljava/lang/String;Ljava/lang/String;)I" && len(vals) == 2 {
			permiso := textoDe(vals[0])
			rom := m.romActiva()
			if m.apkPackage != "" && textoDe(vals[1]) == m.apkPackage && rom.declarados[permiso] && rom.concedido(permiso) && !m.permisoEnEspera(permiso) {
				return int32(0), true, nil
			}
			return int32(-1), true, nil
		}
	case "checkSelfPermission":
		// La ROM tiene un solo usuario y deniega por defecto: PERMISSION_DENIED es -1 en Android y
		// PERMISSION_GRANTED es cero. Solo `--permiso` concede, y ni así se salta el límite de
		// prefijos de `accesoPermitido`. Se atiende la llamada sobre la actividad (Context) y la
		// estática de ContextCompat. Con el consentimiento simulado, un permiso aún no pedido se ve
		// denegado aunque la ROM lo traiga: es el estado previo al diálogo que la app comprueba.
		if len(vals) == 1 && (esContexto() || es("Landroidx/core/content/ContextCompat;")) {
			permiso := textoDe(vals[0])
			if !m.permisoEnEspera(permiso) && m.romActiva().concedido(permiso) {
				return int32(0), true, nil
			}
			return int32(-1), true, nil
		}
	case "shouldShowRequestPermissionRationale":
		// Android devuelve verdadero cuando el usuario denegó sin marcar «no volver a preguntar»;
		// esta ROM no guarda ese marcador, así que todo permiso denegado pide mostrar la
		// explicación, y uno concedido no la pide. Mientras el consentimiento simulado está en
		// espera, el permiso se considera denegado también aquí, para no contradecir a
		// `checkSelfPermission`. Se atienden la forma de Activity/Context y las dos estáticas de
		// AndroidX, que llevan el contexto como primer argumento.
		if (len(vals) == 1 && (esContexto() || es("Landroid/app/Activity;", "Landroid/content/Context;"))) ||
			(len(vals) == 2 && es("Landroidx/core/app/ActivityCompat;", "Landroidx/core/content/ContextCompat;")) {
			permiso := textoDe(vals[len(vals)-1])
			if !m.permisoEnEspera(permiso) && m.romActiva().concedido(permiso) {
				return int32(0), true, nil
			}
			return int32(1), true, nil
		}
	case "requestPermissions":
		// La petición se publica en los avisos y queda registrada como pendiente. No hay diálogo del
		// sistema, pero sí hay respuesta: se llama al `onRequestPermissionsResult` de la actividad
		// con lo que la ROM ya concedió. La llamada nunca concede nada por sí misma.
		if len(vals) >= 2 && obj != nil && esContexto() {
			pedidos := []string{}
			if arr, ok := vals[0].(*arregloDalvik); ok {
				for _, p := range arr.datos {
					pedidos = append(pedidos, textoDe(p))
				}
			}
			var codigo int32
			if arr, ok := vals[1].(*arregloDalvik); ok && len(arr.datos) > 0 {
				if c, ok := arr.datos[0].(int32); ok {
					codigo = c
				}
			}
			// La respuesta cierra la fase de espera: el callback y cualquier comprobación posterior
			// ya ven el estado de la ROM, como ocurre cuando el diálogo del sistema se cierra.
			m.resuelvePermisos(pedidos)
			resultados := make([]int32, 0, len(pedidos))
			for _, p := range pedidos {
				if m.romActiva().concedido(p) {
					resultados = append(resultados, 0)
				} else {
					resultados = append(resultados, -1)
				}
			}
			m.avisa("permisos-peticion: requestPermissions pide %s; sin diálogo del sistema, la respuesta "+
				"se entrega a onRequestPermissionsResult según --permiso (0 concedido, -1 denegado)",
				strings.Join(pedidos, ", "))
			if m.concederTrasPeticion {
				m.avisa("permisos-consentimiento: la petición se resolvió como si el usuario aceptara" +
					"lo que la ROM ya concedía; antes de pedirlos, checkSelfPermission los vio denegados")
			}
			// El mismo punto que emite el aviso registra el dato estructurado. El aviso sigue saliendo
			// por compatibilidad; `solicitudesPermisosPublicadas` copia este rastro al modelo al cerrar
			// la ejecución, ya con `entregada` resuelta por la llamada síncrona de abajo.
			copia := append([]string(nil), pedidos...)
			copiaResultados := append([]int32(nil), resultados...)
			m.peticionesPermisos = append(m.peticionesPermisos, peticionPermisosGuardada{
				codigo: codigo, permisos: copia, resultados: copiaResultados,
			})
			m.entregaPermisosRespuesta(obj, codigo, pedidos, resultados)
			return nil, true, nil
		}
	case "getInstalledPackages":
		// La ROM trae las apps instaladas reales que la página registró en su campo `apps`; sin ese
		// campo se mantiene la lista sembrada de compatibilidad. Son datos de la sesión, como
		// `test_files`: no se consulta ningún PackageManager real ni se abre OPFS. Cada `PackageInfo`
		// lleva su `ApplicationInfo` para que la app lea el paquete, la etiqueta y el icono por las
		// mismas APIs que en el aparato.
		if len(vals) <= 1 && obj != nil && es("Landroid/content/pm/PackageManager;") {
			apps := appsDelPackageManager(m)
			lista := &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
				lista: make([]any, 0, len(apps))}
			for _, instalada := range apps {
				lista.lista = append(lista.lista, paqueteSembrado(instalada))
			}
			return lista, true, nil
		}
	case "getApplicationLabel", "loadLabel":
		// la etiqueta sembrada sale del `ApplicationInfo` que entregó `getInstalledPackages`; la
		// forma de AndroidX y la del propio ApplicationInfo comparten la misma fuente.
		indice := 0
		if nombre == "getApplicationLabel" && len(vals) == 1 &&
			es("Landroid/content/pm/PackageManager;") {
			indice = 0
		} else if nombre == "loadLabel" && len(vals) == 1 && obj != nil &&
			es("Landroid/content/pm/ApplicationInfo;") {
			indice = -1
		} else {
			break
		}
		info := obj
		if indice == 0 {
			info, _ = vals[0].(*objetoDalvik)
		}
		return cadenaObjeto(etiquetaDeAplicacion(info)), true, nil
	case "loadIcon":
		// el icono es un Drawable opaco: ApkShare solo lo pasa a `setImageDrawable`, y el modelo
		// no pinta la imagen desde el dex. No se inventa ningún recurso gráfico.
		if len(vals) == 1 && obj != nil && es("Landroid/content/pm/ApplicationInfo;") {
			return &objetoDalvik{clase: "Landroid/graphics/drawable/Drawable;",
				campos: map[string]any{}}, true, nil
		}
	case "getPackageArchiveInfo":
		// la ruta no es un fichero real, pero el constructor de `Apk` espera un `PackageInfo` no
		// nulo con su `ApplicationInfo`: se le entrega el de la app de la ROM que coincide con la
		// ruta, o uno vacío si no hay coincidencia. No se lee ningún fichero.
		if len(vals) >= 1 && obj != nil && es("Landroid/content/pm/PackageManager;") {
			ruta := textoDe(vals[0])
			for _, instalada := range appsDelPackageManager(m) {
				if ruta == "/data/app/"+instalada.paquete+"/base.apk" {
					return paqueteSembrado(instalada), true, nil
				}
			}
			return paqueteSembrado(appInstaladaSembrada{paquete: "", etiqueta: ""}), true, nil
		}
	case "setBackground", "setBackgroundDrawable":
		if len(vals) == 1 && obj != nil && (esVista() || es("Landroid/view/ViewGroup;")) && proto == "(Landroid/graphics/drawable/Drawable;)V" {
			obj.campos["vista.backgroundD17"] = vals[0]
			if d, _ := vals[0].(*objetoDalvik); d != nil {
				if c, ok := d.campos["drawable.colorD17"].(int32); ok {
					obj.campos["vista.backgroundColorD17"] = colorObjectD16(colorListD16{{color: c}})
				}
			}
			return nil, true, nil
		}
	case "setImageDrawable":
		// Un Drawable opaco aún no se puede rasterizar, pero la llamada sí sustituye el contenido
		// anterior del ImageView. Se acepta sin fingir que la imagen quedó pintada.
		if len(vals) == 1 && obj != nil &&
			(es("Landroid/widget/ImageView;", "Landroid/view/View;") || esVista()) {
			if m.imagenActualizada == nil {
				m.imagenActualizada = map[*objetoDalvik]bool{}
			}
			m.imagenActualizada[obj] = true
			delete(obj.campos, "vista.bitmapD18")
			delete(m.recursos, obj)
			delete(m.bitmaps, obj)
			if d, _ := vals[0].(*objetoDalvik); d != nil {
				if id, ok := d.campos["drawable.resourceD17"].(uint32); ok && id != 0 {
					if m.recursos == nil {
						m.recursos = map[*objetoDalvik]uint32{}
					}
					m.recursos[obj] = id
				}
			}
			return nil, true, nil
		}
	case "queryBroadcastReceivers":
		// Termux encadena `pm.queryBroadcastReceivers(intent, flags).iterator()` en
		// `sendTermuxOpenedBroadcast` sin comprobar nulo. No hay registro de receptores ni se
		// despacha ningún broadcast: se devuelve una lista vacía y no nula, como en
		// `getInstalledPackages`, para que el `iterator()` y su `hasNext()` terminen sin un receptor
		// nulo. El aviso deja claro que es una aproximación, no una consulta real al PackageManager.
		if len(vals) == 2 && obj != nil && es("Landroid/content/pm/PackageManager;") {
			m.avisa("queryBroadcastReceivers-inerte: no hay receptores registrados; se devuelve " +
				"una lista vacía sin consultar el PackageManager real")
			return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
				lista: []any{}}, true, nil
		}
	case "newSingleThreadExecutor", "newCachedThreadPool", "newFixedThreadPool":
		// los ejecutores del framework: un objeto con identidad sobre el que `execute` encola el
		// Runnable. No hay hilos reales, pero la cola lógica da el mismo orden y es determinista;
		// el tamaño del pool no cambia ese orden, así que los tres se modelan igual. `newFixed`
		// recibe el número de hilos (y, a veces, una fábrica), mientras que los otros dos no
		// reciben ningún argumento: por eso el mínimo depende del nombre.
		minArgs := 0
		if nombre == "newFixedThreadPool" {
			minArgs = 1
		}
		if len(vals) >= minArgs && es("Ljava/util/concurrent/Executors;") {
			return &objetoDalvik{clase: "Ljava/util/concurrent/ExecutorService;",
				campos: map[string]any{}}, true, nil
		}
	case "postponeEnterTransition", "startPostponedEnterTransition":
		if len(vals) == 0 && obj != nil && obj == m.actividad &&
			proto == "()V" {
			m.avisaAproximacionApi(candidatos, nombre, proto, "transicion-actividad-sintetica",
				"Activity.%s: las transiciones de entrada no se animan en la vista previa", nombre)
			return nil, true, nil
		}
	case "startActivity":
		if len(vals) == 1 && obj != nil && obj == m.actividad {
			if o, ok := vals[0].(*objetoDalvik); ok && o.clase == "Landroid/content/Intent;" && o.intentClase != "" {
				m.pendiente = o.intentClase
				m.intentoSaliente = o
				return nil, true, nil
			}
			return m.rechaza(candidatos, nombre, proto,
				"solo se emula un Intent de clase propia, `new Intent(this, Otra.class)`", "")
		}
	case "startActivityForResult":
		if obj != nil && obj == m.actividad {
			return m.rechaza(candidatos, nombre, proto,
				"startActivityForResult no está en el subconjunto: usa startActivity", "")
		}
	case "finish":
		if len(vals) == 0 && obj != nil && obj == m.actividad {
			m.terminada = true
			return nil, true, nil
		}
	case "putExtra", "getStringExtra", "getIntExtra", "getLongExtra", "getBooleanExtra",
		"hasExtra", "removeExtra", "getExtras", "putExtras":
		if es("Landroid/content/Intent;") {
			if v, atendido, err := intentExtrasDalvik(obj, nombre, proto, vals); atendido {
				return v, true, err
			}
		}
	case "getIntent":
		if len(vals) == 0 && obj != nil && obj == m.actividad {
			if m.intent != nil {
				return m.intent, true, nil
			}
			m.intent = &objetoDalvik{clase: "Landroid/content/Intent;", campos: map[string]any{"intent.accion": "android.intent.action.MAIN"}}
			return m.intent, true, nil
		}
	case "getAction":
		// el Intent con el que se abrió la actividad lanzadora no tiene acción explícita: en el
		// aparato es `android.intent.action.MAIN`. Devolver el cero aquí era lo que hacía caer el
		// `getClass()` siguiente en el guardián de receptor nulo. Si la app construyó un Intent
		// con `new Intent(String)`, su acción se guardó en el constructor y es la que se lee.
		if len(vals) == 0 && obj != nil && es("Landroid/content/Intent;") {
			if accion, ok := obj.campos["intent.accion"].(string); ok {
				return cadenaObjeto(accion), true, nil
			}
			// Intent(Context, Class) selecciona un componente pero no define acción. Android devuelve
			// null aquí; MAIN solo pertenece al Intent que el sistema entregó a la Activity lanzadora.
			if obj.intentClase != "" {
				return nil, true, nil
			}
			return cadenaObjeto("android.intent.action.MAIN"), true, nil
		}
	case "setClass":
		if len(vals) == 2 && es("Landroid/content/Intent;") && obj != nil {
			obj.intentClase = claseDeLiteral(vals[1])
			return obj, true, nil
		}
	case "<init>":
		if obj != nil && es("Landroid/view/ViewGroup$LayoutParams;", "Landroid/view/ViewGroup$MarginLayoutParams;", "Landroid/widget/LinearLayout$LayoutParams;", "Landroid/widget/FrameLayout$LayoutParams;", "Landroid/widget/RelativeLayout$LayoutParams;") && proto == "(Landroid/content/Context;Landroid/util/AttributeSet;)V" && len(vals) == 2 {
			attrs, _ := vals[1].(*objetoDalvik)
			fillLayoutParamsD17(obj, attrs)
			return nil, true, nil
		}
		if obj != nil && es("Landroid/database/Observable;", "Landroid/database/DataSetObservable;") && proto == "()V" {
			obj.campos["Landroid/database/Observable;.mObservers"] = &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: []any{}}
			return nil, true, nil
		}
		if obj != nil && es("Landroid/content/ContextWrapper;", "Landroid/view/ContextThemeWrapper;") && len(vals) > 0 && strings.HasPrefix(proto, "(Landroid/content/Context;") {
			obj.campos["context.baseD17"] = vals[0]
			obj.campos["esContexto"] = true
			return nil, true, nil
		}
		if obj != nil && es("Landroid/view/WindowManager$LayoutParams;") && proto == "()V" {
			initWindowParamsD17(obj)
			return nil, true, nil
		}

		if obj != nil && es("Ljava/util/AbstractMap$SimpleEntry;", "Ljava/util/AbstractMap$SimpleImmutableEntry;") &&
			proto == "(Ljava/lang/Object;Ljava/lang/Object;)V" && len(vals) == 2 {
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			obj.campos["entrada.clave"] = vals[0]
			obj.campos["entrada.valor"] = vals[1]
			obj.campos["entrada.java"] = true
			return nil, true, nil
		}
		if obj != nil && es("Landroid/os/StatFs;") && proto == "(Ljava/lang/String;)V" && len(vals) == 1 {
			ruta, n, err := m.nodoRom(textoDe(vals[0]), true)
			if err != nil || n == nil || (!m.esRutaPrivadaPropia(ruta) && !m.romActiva().accesoPermitido(ruta, "android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE")) {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "Invalid guest path")
			}
			obj.campos["statfs.ruta"] = ruta
			obj.campos["statfs.total"] = m.romActiva().bloquesTotalesStatFs()
			obj.campos["statfs.libres"] = m.romActiva().bloquesLibresStatFs()
			return nil, true, nil
		}
		// el constructor de una clase del framework (Activity, Object, la vista que sea): no hay
		// cuerpo que ejecutar y no hay nada que capturar. La excepción es `StringBuilder(String)`,
		// que javac usa con el primer trozo ya dentro (`new StringBuilder("Pulsos: ")`): sin esto,
		// el `+` de javac salía sin su parte literal y el texto se quedaba en el número (medido:
		// «1»). Solo esa forma: `StringBuilder(int)` es la CAPACIDAD, no contenido. `Bundle()` sí
		// inicializa su mapa vacío: el framework real escribe ahí los argumentos que Navigation extrae
		// de una ruta después de construirlo con `new-instance`.
		if obj != nil && es("Ljava/util/zip/ZipInputStream;") &&
			proto == "(Ljava/io/InputStream;)V" && len(vals) == 1 {
			entrada, ok := vals[0].(*objetoDalvik)
			if !ok || entrada == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "in")
			}
			archivo, _ := entrada.campos["stream.array"].(*arregloDalvik)
			if archivo == nil {
				archivo = &arregloDalvik{tipo: "[B", bytes: append([]byte(nil), bytesDeStreamVirtual(entrada)...)}
			}
			obj.campos["zipstream.archive"] = archivo
			obj.campos["zipstream.index"] = int32(-1)
			obj.campos["zipstream.offset"] = int32(0)
			if _, err := m.lectorZipVirtual(obj); err != nil {
				return nil, true, nuevaExcepcion("Ljava/util/zip/ZipException;", "%v", err)
			}
			return nil, true, nil
		}
		if obj != nil && es("Ljava/io/FileInputStream;") && len(vals) == 1 &&
			(proto == "(Ljava/lang/String;)V" || proto == "(Ljava/io/File;)V") {
			ruta := ""
			if archivo, ok := vals[0].(*objetoDalvik); ok && archivo != nil {
				ruta = m.rutaDeFichero(archivo)
			} else {
				ruta = textoDe(vals[0])
			}
			rom := m.romActiva()
			privado := m.esRutaPrivadaPropia(ruta)
			if !privado && !rom.accesoPermitido(ruta, "android.permission.READ_EXTERNAL_STORAGE") {
				return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;", "%s (Permission denied)", ruta)
			}
			canonica := rom.canonica(ruta)
			if privado {
				canonica = path.Clean(ruta)
			}
			nodo := rom.arbol[canonica]
			if nodo == nil || nodo.directorio {
				return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;", "%s (No such file)", ruta)
			}
			contenido := []byte(nodo.contenido)
			if nodo.binario {
				contenido = nodo.bytes
			}
			obj.campos["stream.array"] = &arregloDalvik{tipo: "[B", bytes: append([]byte(nil), contenido...)}
			obj.campos["stream.offset"] = int32(0)
			obj.campos["stream.closed"] = false
			return nil, true, nil
		}
		if obj != nil && es("Ljava/io/FileOutputStream;") && len(vals) >= 1 &&
			(proto == "(Ljava/io/File;)V" || proto == "(Ljava/io/File;Z)V" ||
				proto == "(Ljava/lang/String;)V" || proto == "(Ljava/lang/String;Z)V") {
			ruta := ""
			if archivo, ok := vals[0].(*objetoDalvik); ok && archivo != nil && strings.HasPrefix(proto, "(Ljava/io/File;") {
				ruta = m.rutaDeFichero(archivo)
			} else {
				ruta = textoDe(vals[0])
			}
			rom := m.romActiva()
			privado := m.esRutaPrivadaPropia(ruta)
			if !privado && !rom.accesoPermitido(ruta, "android.permission.WRITE_EXTERNAL_STORAGE") {
				return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;", "%s (Permission denied)", ruta)
			}
			canonica := rom.canonica(ruta)
			if privado {
				canonica = path.Clean(ruta)
				if !m.aseguraDirectoriosPadrePrivados(canonica) {
					return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;", "%s (No such directory)", ruta)
				}
			}
			appendModo := len(vals) == 2 && boolDe(vals[1])
			if appendModo {
				nodo := rom.arbol[canonica]
				if nodo != nil && nodo.directorio {
					return nil, true, nuevaExcepcion("Ljava/io/FileNotFoundException;", "%s (Is a directory)", ruta)
				}
				if nodo == nil {
					rom.pone(canonica, false, "")
					nodo = rom.arbol[canonica]
				}
				bytesPrevios := []byte(nodo.contenido)
				if nodo.binario {
					bytesPrevios = nodo.bytes
				}
				obj.campos["fileOutput.bytes"] = &arregloDalvik{tipo: "[B", bytes: append([]byte(nil), bytesPrevios...)}
			} else {
				rom.pone(canonica, false, "")
				if n := rom.arbol[canonica]; n != nil {
					n.binario = true
					n.bytes = []byte{}
				}
			}
			obj.campos["fileOutput.path"] = canonica
			obj.campos["fileOutput.append"] = appendModo
			if !appendModo {
				obj.campos["fileOutput.bytes"] = &arregloDalvik{tipo: "[B", bytes: []byte{}}
			}
			obj.campos["fileOutput.closed"] = false
			return nil, true, nil
		}
		if obj != nil && es("Ljava/io/InputStreamReader;") && len(vals) >= 1 {
			stream, ok := vals[0].(*objetoDalvik)
			if !ok || stream == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "in")
			}
			if proto == "(Ljava/io/InputStream;Ljava/nio/charset/Charset;)V" && len(vals) == 2 {
				cs, ok := vals[1].(*objetoDalvik)
				if !ok || cs == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "charset")
				}
				if cs.campos["charset.name"] != "UTF-8" {
					m.avisa("InputStreamReader: charset no modelado; lectura UTF-8 aproximada")
				}
			}
			obj.campos["reader.input"] = stream
			return nil, true, nil
		}
		if obj != nil && es("Ljava/io/BufferedReader;") && len(vals) >= 1 {
			lector, ok := vals[0].(*objetoDalvik)
			if !ok || lector == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "in")
			}
			obj.campos["buffered.reader"] = lector
			return nil, true, nil
		}
		if obj != nil && es("Ljava/io/ByteArrayInputStream;") &&
			proto == "([B)V" && len(vals) == 1 {
			arreglo, ok := vals[0].(*arregloDalvik)
			if !ok || arreglo == nil || arreglo.tipo != "[B" {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "buf")
			}
			obj.campos["stream.array"] = arreglo
			obj.campos["stream.offset"] = int32(0)
			return nil, true, nil
		}
		if obj != nil && es("Ljava/lang/ProcessBuilder;") &&
			((proto == "([Ljava/lang/String;)V" && len(vals) == 1) || (proto == "()V" && len(vals) == 0)) {
			obj.campos["processBuilder.command"] = &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}
			if proto == "([Ljava/lang/String;)V" {
				argumentos, err := termuxVirtualStringArray(vals[0], "ProcessBuilder constructor command")
				if err != nil {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "%v", err)
				}
				copia := make([]any, len(argumentos))
				for i, argumento := range argumentos {
					copia[i] = cadenaObjeto(argumento)
				}
				obj.campos["processBuilder.command"] = &arregloDalvik{tipo: "[Ljava/lang/String;", datos: copia}
			}
			return nil, true, nil
		}
		if obj != nil && es("Landroid/os/Handler;") {
			return nil, true, m.initHandlerD16(obj, proto, vals, false)
		}
		if obj != nil && es("Ljava/lang/String;") &&
			(proto == "([C)V" && len(vals) == 1 || proto == "([CII)V" && len(vals) == 3) {
			caracteres, ok := vals[0].(*arregloDalvik)
			inicio, cuenta := int32(0), int32(0)
			var errInicio, errCuenta error
			if ok && caracteres != nil {
				cuenta = int32(len(caracteres.datos))
			}
			if proto == "([CII)V" {
				inicio, errInicio = aInt32(vals[1])
				cuenta, errCuenta = aInt32(vals[2])
			}
			if !ok || caracteres == nil || caracteres.tipo != "[C" || errInicio != nil || errCuenta != nil ||
				inicio < 0 || cuenta < 0 || int(inicio+cuenta) > len(caracteres.datos) {
				return nil, true, nuevaExcepcion("Ljava/lang/StringIndexOutOfBoundsException;",
					"String(char[], %d, %d)", inicio, cuenta)
			}
			unidades := make([]uint16, cuenta)
			for i := range unidades {
				valor, err := aInt32(caracteres.datos[int(inicio)+i])
				if err != nil {
					return nil, true, err
				}
				unidades[i] = uint16(valor)
			}
			obj.texto = string(utf16.Decode(unidades))
			return nil, true, nil
		}
		if obj != nil && es("Landroid/os/Bundle;") && proto == "()V" && len(vals) == 0 {
			obj.bundle = map[string]any{}
			return nil, true, nil
		}
		if obj != nil && es("Landroid/os/Bundle;") &&
			proto == "(Landroid/os/Bundle;)V" && len(vals) == 1 {
			obj.bundle = map[string]any{}
			if source, ok := vals[0].(*objetoDalvik); ok && source != nil {
				for key, value := range source.bundle {
					obj.bundle[key] = value
				}
			}
			return nil, true, nil
		}
		//
		// `Enum.<init>(String, I)` guarda el ordinal que el compilador puso en la constante. Es el
		// mismo índice que la constante ocupa en `$VALUES` y sirve de respaldo a `ordinal()` cuando
		// el arreglo estático aún no se ha escrito. No se nombra ninguna clase: vale para todo enum.
		if obj != nil && es("Ljava/lang/Enum;") &&
			proto == "(Ljava/lang/String;I)V" && len(vals) == 2 {
			if n, err := aInt32(vals[1]); err == nil {
				obj.campos["enum.ordinal"] = n
			}
		}
		// `java.lang.ref.Reference` (y sus subclases) guardan aquí el referente que recibe el
		// constructor. Sin modelo, `get()` devolvía el cero y el `if (owner == null)` de
		// LifecycleRegistry lanzaba el IllegalStateException de «garbage collected». No se
		// nombra ninguna clase de la app: vale para toda referencia del framework.
		if obj != nil && esObjetoReferencia() && len(vals) >= 1 {
			obj.campos["referente"] = vals[0]
		}
		// `Intent(Context, Class)` guarda el destino: es lo único que `startActivity` necesita para
		// abrir una actividad propia, y el literal `X.class` llega como objeto de `java.lang.Class`.
		if obj != nil && es("Landroid/content/Intent;") &&
			proto == "(Landroid/content/Context;Ljava/lang/Class;)V" && len(vals) == 2 {
			obj.intentClase = claseDeLiteral(vals[1])
		}
		// `new Intent(String action)` guarda la acción para que `getAction()` la devuelva en vez
		// de la acción genérica de la actividad lanzadora.
		if obj != nil && es("Landroid/content/Intent;") && proto == "(Ljava/lang/String;)V" &&
			len(vals) == 1 {
			obj.campos["intent.accion"] = textoDe(vals[0])
		}
		// `new URL(String)` guarda la dirección que la app pidió, sin resolverla ni abrirla. Es el
		// único sitio donde se captura la URL: sin ella la intención no podría decir qué recurso se
		// pidió. El objeto de conexión la recibe en `openConnection` (más abajo).
		if obj != nil && es("Ljava/net/URL;") && proto == "(Ljava/lang/String;)V" && len(vals) == 1 {
			obj.campos["red.url"] = textoDe(vals[0])
		}
		// `new File(String path)` guarda la ruta sembrada en el objeto. Lo que se evalúa es el árbol
		// ROM, no el FS del aparato ni el del navegador: la semántica de `java.io.File` se evalúa
		// sobre un árbol ROM en memoria, fijo, con un único almacenamiento.
		if obj != nil && es("Ljava/io/File;") && proto == "(Ljava/lang/String;)V" && len(vals) == 1 {
			ruta := textoDe(vals[0])
			// El gestor deriva el almacenamiento de `System.getenv("EXTERNAL_STORAGE")` seguido de
			// `getClass()`. Ese `getClass` no se resuelve y devuelve el cero de `Ljava/lang/Class;`
			// (nil), que `textoDe` imprime como «null»: el File se quedaba con esa ruta en vez de la
			// del modelo. Sembrar la ruta de la ROM activa cuando el argumento no es una cadena útil
			// corrige el origen del path sin fijar nombres de app ni leer el FS del aparato.
			classResidual := false
			if c, ok := vals[0].(*objetoDalvik); ok && c.clase == "Ljava/lang/Class;" {
				classResidual = true
			}
			if ruta == "" || vals[0] == nil || classResidual {
				if rom := m.romActiva(); rom != nil {
					ruta = rom.almacen
				}
			}
			obj.campos["file.ruta"] = normalizaRutaFile(ruta)
		}
		// `new File(String padre, String hijo)` compone la ruta con un solo separador.
		if obj != nil && es("Ljava/io/File;") && (proto == "(Ljava/lang/String;Ljava/lang/String;)V" || proto == "(Ljava/io/File;Ljava/lang/String;)V") && len(vals) == 2 {
			if esNuloDalvikRef(vals[1]) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "File child")
			}
			padre := textoDe(vals[0])
			if f, ok := vals[0].(*objetoDalvik); proto == "(Ljava/io/File;Ljava/lang/String;)V" && ok && f != nil {
				padre = m.rutaDeFichero(f)
			}
			if esNuloDalvikRef(vals[0]) {
				padre = ""
			}
			hijo := textoDe(vals[1])
			if padre != "" {
				hijo = strings.TrimSuffix(padre, "/") + "/" + strings.TrimPrefix(hijo, "/")
			}
			obj.campos["file.ruta"] = normalizaRutaFile(hijo)
		}
		// el constructor de un ArrayAdapter recibe sus elementos: se guardan para el respaldo de
		// getCount/getItem/getView de una subclase del proyecto que no los reescriba. Un arreglo
		// vacío es el estado inicial de una lista (§335): `append` sobre nil devolvería nil y
		// entonces getCount no tendría respaldo; `make` deja una lista vacía NO nula.
		if obj != nil && es("Landroid/widget/ArrayAdapter;") {
			for _, v := range vals {
				if arr, ok := v.(*arregloDalvik); ok {
					elementos := make([]any, len(arr.datos))
					copy(elementos, arr.datos)
					obj.elementos = elementos
					break
				}
			}
		}
		if obj != nil && proto == "(Ljava/lang/String;)V" && es("Ljava/lang/StringBuilder;") {
			obj.cadena = &strings.Builder{}
			obj.cadena.WriteString(textoDe(vals[0]))
		}
		if esThrowableObj() && obj.campos["throwable.stackTrace"] == nil && len(m.marcosTraza) > 0 {
			m.guardaTrazaDalvik(obj)
		}
		// un Throwable guarda el mensaje que recibe en su constructor: es lo que `getMessage()`
		// devuelve en el catch y lo que enseña el aviso cuando nadie la captura
		if esThrowableObj() && len(vals) >= 1 &&
			(proto == "(Ljava/lang/String;)V" || proto == "(Ljava/lang/String;Ljava/lang/Throwable;)V") {
			obj.mensajeExcepcion = textoDe(vals[0])
			obj.campos["Ljava/lang/Throwable;.detailMessage"] = obj.mensajeExcepcion
			if proto == "(Ljava/lang/String;Ljava/lang/Throwable;)V" && len(vals) == 2 {
				obj.campos["Ljava/lang/Throwable;.cause"] = vals[1]
			}
		}
		// Throwable(Throwable) y ExceptionInInitializerError(Throwable) conservan la excepción
		// original como causa. Algunas bibliotecas DEX vuelven a lanzar el fallo de su <clinit> con
		// ese constructor; si se omite el campo, el error público pierde justo el dato que permite
		// distinguir una API ausente de un defecto del intérprete.
		if esThrowableObj() && proto == "(Ljava/lang/Throwable;)V" && len(vals) == 1 {
			obj.campos["Ljava/lang/Throwable;.cause"] = vals[0]
			if es("Ljava/lang/ExceptionInInitializerError;") {
				obj.campos["Ljava/lang/ExceptionInInitializerError;.exception"] = vals[0]
			}
			if causa, ok := vals[0].(*objetoDalvik); ok && causa != nil {
				mensaje := claseCorta(causa.clase)
				if causa.mensajeExcepcion != "" {
					mensaje += ": " + causa.mensajeExcepcion
				}
				obj.mensajeExcepcion = mensaje
				obj.campos["Ljava/lang/Throwable;.detailMessage"] = mensaje
			}
		}
		// el ArrayList del framework nace con su lista vacía: así `add` puede empezar y `clear`
		// puede dejarla vacía sin que se confunda con «este objeto no es una lista». El constructor
		// que copia una colección conserva lo que el dex ya puso en el argumento (por ejemplo el
		// vararg que Kotlin envuelve en `ArrayAsCollection`), sin inventar contenido ninguno.
		if obj != nil && es("Ljava/util/ArrayList;") && obj.lista == nil {
			obj.lista = []any{}
			if proto == "(Ljava/util/Collection;)V" && len(vals) == 1 {
				if elems, ok := elementosDeColeccionFramework(vals[0]); ok {
					obj.lista = append(obj.lista, elems...)
				}
			}
		}
		// el Properties del framework nace con su mapa vacío: `stringPropertyNames` entrega un
		// conjunto vacío pero NO nulo, que es lo que evita el `Set.iterator` sobre el cero que
		// detenía a Termux en `SharedProperties.loadPropertiesFromDisk`.
		if obj != nil && es("Ljava/util/Properties;") && obj.propiedades == nil {
			obj.propiedades = map[string]string{}
		}
		// `FutureTask` no trae `run()V` en el dex: ese método vive en java.util.concurrent. Lo que
		// sí trae el dex es el cuerpo que recibe en el constructor —un `Callable` en `(Callable)V`
		// o un `Runnable` en `(Runnable;Object)V`— y es lo que el ejecutor tiene que correr. Se
		// guarda en el objeto para que `ejecutaRunnable` lo encuentre al drenar la cola, sin
		// inventar un `run()V` que no está en ningún dex.
		if obj != nil && es("Ljava/util/concurrent/FutureTask;") && len(vals) >= 1 {
			if cuerpo, ok := vals[0].(*objetoDalvik); ok {
				obj.campos["futuretask.cuerpo"] = cuerpo
			}
		}
		// `HashMap(Map)` copia las claves del argumento, sin inventar ninguna. Termux crea un
		// HashMap vacío a partir de otro antes de pedirle `keySet`.
		if obj != nil && es("Ljava/util/HashMap;") {
			datosDestino := datosDelMapa(obj)
			if proto == "(Ljava/util/Map;)V" && len(vals) == 1 {
				if origen, ok := vals[0].(*objetoDalvik); ok {
					for c, v := range datosDelMapa(origen) {
						datosDestino[c] = v
					}
				}
			}
		}
		// un Paint nace negro y sin trazo, como el del framework: es el color que un onDraw
		// publica si no llama a setColor
		if obj != nil && es("Landroid/graphics/Paint;") && !obj.paintPuesto {
			obj.paintColor = 0xff000000
		}
		// WebView y sus clientes nacen como objetos inertes: no hay motor de navegador, no se abre
		// ninguna página y no se pide red. La marca viaja en el objeto que `new-instance` ya creó.
		if obj != nil && esWebView() && stubsFrameworkActivos {
			obj.campos[markerInerteWeb] = obj.clase
			m.avisaInerte("webview-inerte", nombreInerte(candidatos, obj, "<init>"))
		}
		// el builder y el reproductor de ExoPlayer/Media3 se marcan igual: son referencias para que
		// la app siga su flujo, sin descargas ni reproducción real.
		if obj != nil && esExoPlayer() && stubsFrameworkActivos {
			obj.campos[markerInerteNativo] = obj.clase
			m.avisaInerte("nativo-inerte", nombreInerte(candidatos, obj, "<init>"))
		}
		// `AudioAttributes$Builder.<init>` no tiene cuerpo en el dex de Termux. Se devuelve la
		// referencia modelada del propio builder, marcada como inerte: no se inicializa ningún
		// atributo de audio ni se crea sonido, solo se mantiene un objeto no nulo sobre el que la
		// app puede encadenar sus setters.
		if esReceptorBuilderAudio() && proto == "()V" && stubsFrameworkActivos {
			obj.campos[markerInerteAudio] = obj.clase
			m.avisa("AudioAttributes.Builder.<init>: constructor inerte, sin audio real (aproximación)")
			return obj, true, nil
		}
		// `SoundPool$Builder.<init>` tampoco tiene cuerpo en el dex de Termux. Se devuelve la
		// referencia modelada del propio builder, marcada como inerte: no se inicializa ningún
		// parámetro de sonido ni se crea sonido, solo se mantiene un objeto no nulo sobre el que la
		// app puede encadenar sus setters.
		if esReceptorBuilderSoundPool() && proto == "()V" && stubsFrameworkActivos {
			obj.campos[markerInerteAudio] = obj.clase
			m.avisa("SoundPool.Builder.<init>: constructor inerte, sin audio real (aproximación)")
			return obj, true, nil
		}
		return nil, true, nil
	case "setUsage", "setContentType", "setFlags", "setLegacyStreamType",
		"setAudioAttributes", "setMaxStreams":

		if obj != nil && es("Landroid/view/Window;") {
			if v, ok, e := m.windowD17(obj, nombre, proto, vals); ok || e != nil {
				return v, ok, e
			}
		}
		// Los setters del builder de AudioAttributes son inertes: devuelven el MISMO builder para
		// que la cadena encadenada del dex siga viva, sin aplicar ningún atributo ni invertir en
		// reproducir sonido. El receptor tiene que ser el builder; si es el cero, `invoca` ya cortó
		// antes de llegar aquí y su guardián queda intacto.
		if esReceptorBuilderAudio() && stubsFrameworkActivos &&
			strings.HasSuffix(proto, ")Landroid/media/AudioAttributes$Builder;") {
			m.avisa("AudioAttributes.Builder.%s: setter inerte, sin audio real (aproximación)", nombre)
			return obj, true, nil
		}
		// Los setters del builder de SoundPool son inertes por la misma razón: devuelven el MISMO
		// builder para que la cadena del dex siga viva, sin aplicar atributos, sin contar streams y
		// sin reproducir sonido. El receptor tiene que ser el builder; si es el cero, `invoca` ya
		// cortó antes de llegar aquí y su guardián queda intacto.
		if esReceptorBuilderSoundPool() && stubsFrameworkActivos &&
			strings.HasSuffix(proto, ")Landroid/media/SoundPool$Builder;") {
			m.avisa("SoundPool.Builder.%s: setter inerte, sin audio real (aproximación)", nombre)
			return obj, true, nil
		}
	case "onCreate", "onStart", "onResume", "onPause", "onStop", "onDestroy", "onRestart",
		"onSaveInstanceState", "onRestoreInstanceState", "onPostCreate", "onPostResume",
		"onRequestPermissionsResult":
		if es("Landroid/app/Activity;", "Landroid/app/ListActivity;", "Landroid/app/ActivityGroup;") {
			return nil, true, nil
		}
	case "getDefaultSharedPreferences", "getDefaultSharedPreferencesName":
		if es("Landroid/preference/PreferenceManager;", "Landroidx/preference/PreferenceManager;") && len(vals) == 1 {
			ctx, _ := vals[0].(*objetoDalvik)
			if ctx == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "context")
			}
			pkg := ""
			if pkg == "" && m.tabla != nil {
				pkg = m.tabla.nombrePaquete
			}
			name := pkg + "_preferences"
			if nombre == "getDefaultSharedPreferencesName" {
				return cadenaObjeto(name), true, nil
			}
			return &objetoDalvik{clase: "Landroid/content/SharedPreferences;", campos: map[string]any{}, prefsFichero: name}, true, nil
		}
	case "getSharedPreferences":
		// el SharedPreferences de la app: un almacén en memoria por nombre de fichero, compartido por
		// todas las pantallas y por la instancia recreada. El fichero no se crea hasta que se escribe,
		// para que el volcado no publique un almacén que la app solo leyó. Termux lo pide desde el
		// Context, no solo desde la actividad, así que se atiende cualquier contexto reconocido.
		if len(vals) == 2 && (esContexto() || es("Landroid/content/Context;")) {
			nombre := textoDe(vals[0])
			m.avisa("preferencias-memoria: getSharedPreferences(%q) usa un almacén en memoria, sin fichero", nombre)
			return &objetoDalvik{clase: "Landroid/content/SharedPreferences;",
				campos: map[string]any{}, prefsFichero: nombre}, true, nil
		}
	case "edit":
		if len(vals) == 0 && obj != nil && obj.prefsFichero != "" {
			return &objetoDalvik{clase: "Landroid/content/SharedPreferences$Editor;",
				campos: map[string]any{}, prefsFichero: obj.prefsFichero,
				editor: map[string]any{}}, true, nil
		}
	case "putString", "putInt", "putBoolean", "putLong":
		// los mismos cuatro `put*` sirven para el Bundle y para el Editor de SharedPreferences; se
		// distinguen por el destino que lleva el objeto
		if obj != nil {
			if obj.editor != nil && guardaValor(obj.editor, nombre, vals) {
				return obj, true, nil
			}
			if obj.bundle != nil && guardaValor(obj.bundle, nombre, vals) {
				return nil, true, nil
			}
		}
	case "putAll":
		// `Bundle.putAll` copia los argumentos extraídos por Navigation al Bundle definitivo del
		// destino antes de verificar sus tipos. Copiar el mapa (y no compartirlo) conserva el
		// comportamiento del framework cuando luego una pantalla cambia un valor.
		if obj != nil && es("Landroid/os/Bundle;") && proto == "(Landroid/os/Bundle;)V" && len(vals) == 1 {
			if obj.bundle == nil {
				obj.bundle = map[string]any{}
			}
			if source, ok := vals[0].(*objetoDalvik); ok && source != nil {
				for key, value := range source.bundle {
					obj.bundle[key] = value
				}
			}
			return nil, true, nil
		}
		// Map.putAll copia solo las entradas que ya contiene el argumento. El respaldo usa la
		// misma clave normalizada de put/get, y la copia conserva el aislamiento del framework.
		if obj != nil && esMapa() && proto == "(Ljava/util/Map;)V" && len(vals) == 1 {
			if destino := datosDelMapa(obj); destino != nil {
				if vals[0] == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "Map.putAll called with null")
				}
				origen, ok := vals[0].(*objetoDalvik)
				if !ok || origen == nil {
					return nil, false, nil
				}
				datosOrigen := datosDelMapa(origen)
				if datosOrigen == nil {
					return nil, false, nil
				}
				for clave, valor := range datosOrigen {
					destino[clave] = valor
				}
				return nil, true, nil
			}
		}
	case "apply", "commit":
		// `apply` y `commit` vuelcan el editor en el almacén: commit devuelve true, apply no devuelve
		// nada, como en el framework. El almacén no toca el disco.
		if obj != nil && obj.editor != nil {
			// el fichero se crea aunque el editor viniera vacío, como antes; marcar la escritura
			// aquí es lo que invalida la copia que `volcado` sirve sin recalcular.
			destino := m.almacen.de(obj.prefsFichero)
			if m.almacen != nil {
				m.almacen.sucio = true
			}
			for k, v := range obj.editor {
				destino[k] = v
			}
			obj.editor = map[string]any{}
			if nombre == "commit" {
				return int32(1), true, nil
			}
			return nil, true, nil
		}
	case "getAll":
		// el mapa que publica SharedPreferences: una copia del almacén en memoria, para que la app
		// pueda recorrerlo sin que un `get` posterior sobre el mapa lea ficheros. La copia evita que
		// un editor pendiente cambie lo que la app está recorriendo.
		if len(vals) == 0 && obj != nil && obj.prefsFichero != "" {
			m.avisa("preferencias-memoria: getAll(%q) lee el mapa en memoria", obj.prefsFichero)
			datos := map[string]any{}
			if m.almacen != nil {
				for c, v := range m.almacen.de(obj.prefsFichero) {
					datos[c] = v
				}
			}
			return &objetoDalvik{clase: "Ljava/util/Map;", campos: map[string]any{
				"preferencias.mapa": datos}}, true, nil
		}
	case "getInt", "getLong", "getBoolean":
		retorno := "I"
		if nombre == "getLong" {
			retorno = "J"
		} else if nombre == "getBoolean" {
			retorno = "Z"
		}
		if len(vals) == 1 && obj != nil && es("Ljava/lang/reflect/Field;") &&
			proto == "(Ljava/lang/Object;)"+retorno {
			if campo, ok := m.campoDeclaradoParaReflexion(
				textoDe(obj.campos["reflection.field.owner"]), textoDe(obj.campos["reflection.field.name"])); ok {
				_, valor, err := m.leeCampoReflexivo(obj, vals[0])
				if err != nil {
					return nil, true, err
				}
				switch nombre {
				case "getInt":
					if campo.referencia.typeOf == "I" {
						n, err := aInt32(valor)
						return n, true, err
					}
				case "getLong":
					if campo.referencia.typeOf == "J" {
						n, err := aInt64(valor)
						return n, true, err
					}
				case "getBoolean":
					if campo.referencia.typeOf == "Z" {
						return boolAInt(boolDe(valor)), true, nil
					}
				}
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
					"Field %s is not compatible with %s", campo.referencia.name, nombre)
			}
		}
		if nombre == "getLong" && len(vals) == 2 && es("Ljava/lang/Long;") &&
			strings.HasPrefix(textoDe(vals[0]), "kotlinx.coroutines.") {
			valor, err := aInt64(vals[1])
			if err != nil {
				return nil, true, err
			}
			m.avisaAproximacionApi(candidatos, nombre, proto, "propiedades-del-scheduler-sinteticas",
				"Long.getLong: la propiedad del scheduler no se hereda del host y usa su valor alternativo")
			return &objetoDalvik{clase: "Ljava/lang/Long;", campos: map[string]any{
				"Ljava/lang/Long;.value": valor,
			}}, true, nil
		}
		if nombre == "getBoolean" && len(vals) == 1 && proto == "(I)Z" && esRecursosSinteticos(obj) {
			v, ok := valorDeRecursosSinteticos(obj, vals[0])
			if ok {
				_, d, t, r := resuelveValorDeTema(tablaDeRecursosSinteticos(obj), v, true, 0)
				if r && byte(t) == tipoBooleano {
					return boolAInt(d != 0), true, nil
				}
			}
			return nil, true, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "boolean resource %v", vals[0])
		}
		if nombre == "getBoolean" && len(vals) == 2 && obj != nil && obj.campos["typedArray.sintetico"] == true {
			porDefecto := boolAInt(boolDe(vals[1]))
			indice, err := aInt32(vals[0])
			attrs, _ := obj.campos["typedArray.attrs"].(*arregloDalvik)
			tema, _ := obj.campos["typedArray.tema"].(*objetoDalvik)
			if err != nil || indice < 0 || attrs == nil || int(indice) >= len(attrs.datos) {
				return porDefecto, true, nil
			}
			id, err := aInt32(attrs.datos[indice])
			if err != nil {
				return porDefecto, true, nil
			}
			v, _, encontrado := valorDeTypedArray(obj, uint32(id))
			tabla := tablaDeTemaSintetico(tema)
			if !encontrado || tabla == nil {
				return porDefecto, true, nil
			}
			_, datos, tipo, resuelto := resuelveValorDeTema(tabla, v, true, 0)
			if !resuelto {
				return porDefecto, true, nil
			}
			switch byte(tipo) {
			case tipoBooleano, tipoEnteroDec, tipoEnteroHex:
				return boolAInt(datos != 0), true, nil
			default:
				return porDefecto, true, nil
			}
		}
		if len(vals) >= 1 && len(vals) <= 2 && obj != nil && es("Landroid/os/Bundle;") {
			valor, existe := obj.bundle[textoDe(vals[0])]
			if !existe && len(vals) == 2 {
				valor = vals[1]
			}
			switch nombre {
			case "getInt":
				if entero, ok := valor.(int32); ok {
					return entero, true, nil
				}
				if envuelto, ok := valor.(*objetoDalvik); ok && envuelto != nil {
					if entero, ok := envuelto.campos["Ljava/lang/Integer;.value"].(int32); ok {
						return entero, true, nil
					}
				}
				return int32(0), true, nil
			case "getLong":
				if entero, ok := valor.(int64); ok {
					return entero, true, nil
				}
				if entero, ok := valor.(int32); ok {
					return int64(entero), true, nil
				}
				return int64(0), true, nil
			case "getBoolean":
				return boolAInt(boolDe(valor)), true, nil
			}
		}
		if len(vals) >= 1 && len(vals) <= 2 && esAlmacenDeEstado(obj) {
			v, ok := m.valorDeEstado(obj, textoDe(vals[0]))
			if !ok {
				if len(vals) == 2 {
					switch nombre {
					case "getInt":
						n, _ := aInt32(vals[1])
						return n, true, nil
					case "getLong":
						n, _ := aInt64(vals[1])
						return n, true, nil
					}
					return boolAInt(boolDe(vals[1])), true, nil
				}
				if nombre == "getLong" {
					return int64(0), true, nil
				}
				return int32(0), true, nil
			}
			switch nombre {
			case "getInt":
				return int32(enteroDeEstado(v)), true, nil
			case "getLong":
				return enteroDeEstado(v), true, nil
			}
			return boolAInt(boolDe(v)), true, nil
		}
	case "setContentView":
		if len(vals) == 1 {
			if obj != nil && es("Landroid/view/Window;") && proto == "(Landroid/view/View;)V" {
				v, _ := vals[0].(*objetoDalvik)
				if v == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "Window.setContentView(null)")
				}
				obj.campos["ventana.contenido"] = v
				if v.layoutID != 0 {
					m.layoutID = v.layoutID
				}
				return nil, true, nil
			}
			// un Dialog infla su propia vista: guardarla en el diálogo NO cambia el layout de la
			// pantalla, que sigue siendo el que pidió la actividad con `setContentView(R.layout…)`.
			if obj != nil && es("Landroid/app/Dialog;") {
				obj.campos["dialogo.vista"] = vals[0]
				if proto == "(I)V" {
					if id, err := aInt32(vals[0]); err == nil {
						m.inflaDialogo(obj, uint32(id))
					}
				}
				return nil, true, nil
			}
			if proto == "(Landroid/view/View;)V" && obj != nil && obj == m.actividad {
				o, ok := vals[0].(*objetoDalvik)
				if !ok || o == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "setContentView(null)")
				}
				delete(obj.campos, "actividad.contenido")
				obj.campos["actividad.raizD18"] = o
				if w, _ := obj.campos["ventana.window"].(*objetoDalvik); w != nil {
					w.campos["ventana.contenido"] = o
				}
				if o.campos["vista.infladaD17"] == true {
					m.registerInflatedD18(o)
				}
				m.layoutID = o.layoutID
				if o.layoutID == 0 {
					obj.campos["actividad.contenido"] = o
				}
				return nil, true, nil
			}
			if id, err := aInt32(vals[0]); err == nil {
				if obj == m.actividad && obj != nil {
					delete(obj.campos, "actividad.contenido")
					delete(obj.campos, "actividad.raizD18")
					if w, _ := obj.campos["ventana.window"].(*objetoDalvik); w != nil {
						delete(w.campos, "ventana.contenido")
					}
				}
				m.layoutID = uint32(id)
				if obj == m.actividad && m.apk != nil && m.tabla != nil {
					preparaVistasDelLayout(m, m.apk, m.tabla, "", claseCorta(obj.clase))
				}
				return nil, true, nil
			}
			if o, ok := vals[0].(*objetoDalvik); ok && o != nil && o.id != 0 {
				m.layoutID = o.id
				return nil, true, nil
			}
		}
	case "findViewById":
		if len(vals) == 1 {
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if obj != nil && es("Landroid/view/Window;") {
				if raiz, _ := obj.campos["ventana.contenido"].(*objetoDalvik); raiz != nil {
					if v, err := m.buscaVistaInflada(raiz, uint32(id), map[*objetoDalvik]bool{}); err != nil || v != nil {
						return v, true, err
					}
					if raiz.campos["vista.infladaD17"] == true {
						return nil, true, nil
					}
					// Todavía no se materializan todos los widgets del framework.
				}
			}
			if obj != nil && obj == m.actividad {
				if root, _ := obj.campos["actividad.raizD18"].(*objetoDalvik); root != nil && root.campos["vista.infladaD17"] == true {
					v, e := m.buscaVistaInflada(root, uint32(id), map[*objetoDalvik]bool{})
					return v, true, e
				}
			}
			// dentro de una vista inflada, el findViewById es el de esa instancia: dos filas del
			// mismo layout no comparten sus vistas, como no las comparten en el aparato
			if obj != nil && es("Landroid/app/Dialog;") && obj.vistas != nil {
				return obj.vistas[uint32(id)], true, nil
			}
			if obj != nil && obj.campos["vista.infladaD17"] == true {
				if id == -1 {
					return nil, true, nil
				}
				return buscaVistaPorId(obj, uint32(id), map[*objetoDalvik]bool{}), true, nil
			}
			if obj != nil && obj.layoutID != 0 && obj.vistas != nil {
				if v := buscaVistaPorId(obj, uint32(id), map[*objetoDalvik]bool{}); v != nil {
					return v, true, nil
				}
				if v, err := m.construyeVistaDeclarada(obj.layoutID, uint32(id), obj.campos["layoutInflater.context"]); err != nil {
					return nil, true, err
				} else if v != nil {
					obj.vistas[uint32(id)] = v
					return v, true, nil
				}
			}
			return m.vistaDeInstancia(obj, uint32(id)), true, nil
		}
	case "setLayoutParams":
		// los parámetros que la app pone a una vista creada en código se guardan en esa vista; el
		// modelo los ignora porque mide desde el XML, pero la app puede volver a leerlos.
		if len(vals) == 1 && esPortadorDeParametros() {
			obj.campos["vista.layoutParams"] = vals[0]
			return nil, true, nil
		}
	case "getLayoutParams":
		// Termux lee y escribe `LayoutParams.height` del ViewPager del toolbar. El modelo no infla
		// parámetros desde el layout, así que el cero del retorno llegaba como receptor nulo al
		// `iget`/`iput` y detenía la ejecución. Si la app ya puso los suyos se devuelven; si no, se
		// entrega un objeto sintético sin medidas inventadas y se avisa de la aproximación.
		if len(vals) == 0 && esPortadorDeParametros() &&
			strings.HasSuffix(proto, ")Landroid/view/ViewGroup$LayoutParams;") {
			if puestos, ok := obj.campos["vista.layoutParams"].(*objetoDalvik); ok && puestos != nil {
				return puestos, true, nil
			}
			m.avisa("getLayoutParams%s: la vista no trae medidas del layout; se devuelve un "+
				"LayoutParams sintético con ancho y alto cero (aproximación)", proto)
			params := &objetoDalvik{clase: "Landroid/view/ViewGroup$LayoutParams;",
				campos: map[string]any{
					campoLayoutParamsAncho: int32(0),
					campoLayoutParamsAlto:  int32(0),
				}}
			obj.campos["vista.layoutParams"] = params
			return params, true, nil
		}
	case "getViewTreeObserver":
		// `View.getViewTreeObserver()` es un método del framework sin cuerpo en el dex: su cero
		// llegaba como receptor nulo al `addOnGlobalLayoutListener` de Termux y cortaba la
		// ejecución. Se devuelve un observador inerte, ligado a ESA vista y reutilizado en las
		// llamadas posteriores, sin medidas ni ciclo de layout inventados.
		if len(vals) == 0 && obj != nil && strings.HasSuffix(proto, ")Landroid/view/ViewTreeObserver;") &&
			(esVista() || esPortadorDeParametros() || (m.prog != nil && m.esVistaDelProyecto(obj.clase))) {
			obs, _ := obj.campos["vista.viewTreeObserver"].(*objetoDalvik)
			if obs == nil {
				obs = objetoInerte("Landroid/view/ViewTreeObserver;", "vista.observador")
				obj.campos["vista.viewTreeObserver"] = obs
			}
			m.avisa("getViewTreeObserver%s: observador inerte ligado a la vista; no hay ciclo de "+
				"layout ni medidas reales (aproximación)", proto)
			return obs, true, nil
		}
	case "addOnGlobalLayoutListener", "removeOnGlobalLayoutListener":
		// El observer de Termux recibe al propio `TermuxActivityRootView` como listener. El modelo
		// no mide la pantalla ni dispara `onGlobalLayout`: registra la llamada, avisa de la
		// aproximación y deja el oyente inerte en vez de ejecutar un callback falso.
		if len(vals) == 1 && obj != nil && strings.HasSuffix(obj.clase, "Landroid/view/ViewTreeObserver;") &&
			strings.HasSuffix(proto, "(Landroid/view/ViewTreeObserver$OnGlobalLayoutListener;)V") {
			m.avisa("ViewTreeObserver.%s: listener inerte, sin callbacks de layout (aproximación)", nombre)
			return nil, true, nil
		}
	case "setId":
		// el id lo pone la app sobre la vista que acaba de crear. No se registra en el mapa global
		// del layout: esa vista no viene del XML y el modelo no la pinta.
		if len(vals) == 1 && obj != nil && (es("Landroid/view/View;") || esVista()) {
			if id, err := aInt32(vals[0]); err == nil {
				obj.id = uint32(id)
			}
			return nil, true, nil
		}
	case "addView":
		// Al añadir una vista a un contenedor, el hijo pasa a ser parte de esa instancia: un
		// `findViewById` posterior sobre el contenedor lo encuentra por su id. Antes solo se
		// registraban los hijos con id, así que las filas que la app construye en código —sin id—
		// desaparecían. Ahora se guardan todos, y el contenedor se registra por su propio id para
		// que `expandeListas` pueda publicarlos en el modelo.
		if len(vals) >= 1 && obj != nil &&
			(es("Landroid/view/ViewGroup;", "Landroid/widget/ScrollView;") || esVista()) {
			if hijo, ok := vals[0].(*objetoDalvik); ok {
				if hijo.campos == nil {
					hijo.campos = map[string]any{}
				}
				// Una vista reinsertada recupera su visibilidad por identidad; un ID NO_ID (-1)
				// puede pertenecer a muchas vistas distintas.
				var restaura func(*objetoDalvik)
				vistos := map[*objetoDalvik]bool{}
				restaura = func(v *objetoDalvik) {
					if v == nil || vistos[v] {
						return
					}
					vistos[v] = true
					delete(v.campos, "vista.retirada")
					for _, h := range v.hijosCodigo {
						restaura(h)
					}
					for _, h := range v.vistas {
						restaura(h)
					}
				}
				idx := len(obj.hijosCodigo)
				indexed := proto == "(Landroid/view/View;I)V" || proto == "(Landroid/view/View;ILandroid/view/ViewGroup$LayoutParams;)V"
				if indexed {
					i, e := aInt32(vals[1])
					if e != nil {
						return nil, true, e
					}
					if i >= 0 {
						idx = int(i)
					}
					if idx > len(obj.hijosCodigo) {
						return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "addView index %d", idx)
					}
				}
				if padre, _ := hijo.campos[clavePadreVista].(*objetoDalvik); padre != nil && (indexed || obj.campos["vista.infladaD17"] == true) {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "child already has a parent")
				}
				restaura(hijo)
				hijo.campos[clavePadreVista] = obj
				obj.hijosCodigo = slices.Insert(obj.hijosCodigo, idx, hijo)
				if hijo.id != 0 {
					if obj.vistas == nil {
						obj.vistas = map[uint32]*objetoDalvik{}
					}
					obj.vistas[hijo.id] = hijo
				}
				if obj.id != 0 {
					if m.contenedores == nil {
						m.contenedores = map[uint32][]*objetoDalvik{}
					}
					m.contenedores[obj.id] = append([]*objetoDalvik(nil), obj.hijosCodigo...)
				}
			}
			return nil, true, nil
		}
	case "removeAllViews":
		// Vaciar el contenedor descarta también las filas que se hubieran añadido por código: sin
		// esto, una refresh de la lista dejaría las filas viejas en el modelo. Las vistas que el
		// intérprete conserva como hijos persistentes se marcan como retiradas para que el modelo
		// no las publique: es el efecto medido del removeAllViews, no un filtro de cadenas.
		if len(vals) == 0 && obj != nil &&
			(es("Landroid/view/ViewGroup;", "Landroid/widget/ScrollView;") || esVista()) {
			separaHijo := func(hijo *objetoDalvik) {
				marcaRetiradas(hijo)
				if hijo != nil && hijo.campos[clavePadreVista] == obj {
					delete(hijo.campos, clavePadreVista)
				}
			}
			for _, hijo := range obj.hijosCodigo {
				separaHijo(hijo)
			}
			for _, hijo := range obj.vistas {
				separaHijo(hijo)
			}
			obj.hijosCodigo = nil
			if obj.vistas != nil {
				obj.vistas = map[uint32]*objetoDalvik{}
			}
			if obj.id != 0 {
				delete(m.contenedores, obj.id)
				m.listaRefrescada = obj.id
			}
			return nil, true, nil
		}
	case "indexOfChild":
		if len(vals) == 1 && obj != nil && (esVista() || es("Landroid/view/ViewGroup;")) {
			v, _ := vals[0].(*objetoDalvik)
			return int32(slices.Index(obj.hijosCodigo, v)), true, nil
		}
	case "removeViewAt":
		if len(vals) == 1 && obj != nil && (esVista() || es("Landroid/view/ViewGroup;")) {
			i, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			if i < 0 || int(i) >= len(obj.hijosCodigo) {
				return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "removeViewAt %d", i)
			}
			return m.intentaStub(candidatos, "removeView", "(Landroid/view/View;)V", []any{obj.hijosCodigo[i]}, obj)
		}
	case "removeView":
		// Quitar una vista suelta la retira del contenedor: el modelo debe dejar de publicarla
		// aunque el intérprete la conserve como hijo persistente.
		if len(vals) == 1 && obj != nil && (esVista() || es("Landroid/view/ViewGroup;")) {
			if hijo, ok := vals[0].(*objetoDalvik); ok && hijo != nil {
				marcaRetiradas(hijo)
				obj.hijosCodigo = slices.DeleteFunc(obj.hijosCodigo, func(v *objetoDalvik) bool { return v == hijo })
				if obj.vistas[hijo.id] == hijo {
					delete(obj.vistas, hijo.id)
				}
				if obj.id != 0 {
					m.contenedores[obj.id] = slices.DeleteFunc(m.contenedores[obj.id], func(v *objetoDalvik) bool { return v == hijo })
				}
				if hijo.campos[clavePadreVista] == obj {
					delete(hijo.campos, clavePadreVista)
				}
			}
			return nil, true, nil
		}
	case "isShown":
		// Una vista recién añadida a un contenedor que está en pantalla se ve. Pero una vista que el
		// AXML declaró gone/invisible —o a la que la app llamó setVisibility— no se ve: responder
		// siempre que sí hacía que un botón que alterna un panel creyera que ya estaba abierto y lo
		// cerrara en el primer toque. El estado sale del campo que el propio View guarda.
		if len(vals) == 0 && obj != nil && (es("Landroid/view/View;") || esVista()) {
			if bits, ok := bitsDeVisibilidad(obj.campos["vista.visibilidad"]); ok && bits != vistaVisible {
				return int32(0), true, nil
			}
			return int32(1), true, nil
		}
	case "addRule":
		// `RelativeLayout$LayoutParams.addRule` solo acumula reglas en los parámetros; el modelo
		// coloca las vistas desde el XML, así que no hay posición que recalcular.
		if len(vals) == 2 && obj != nil && es("Landroid/widget/RelativeLayout$LayoutParams;") {
			reglas, _ := obj.campos["layoutParams.reglas"].([]string)
			reglas = append(reglas, fmt.Sprintf("%v=%v", vals[0], vals[1]))
			obj.campos["layoutParams.reglas"] = reglas
			return nil, true, nil
		}
	case "setMargins":
		// los márgenes se guardan en los parámetros por si la app vuelve a leerlos; el modelo
		// sigue midiendo desde el layout.
		if len(vals) == 4 && obj != nil && es("Landroid/view/ViewGroup$MarginLayoutParams;") {
			obj.campos["layoutParams.margenes"] = append([]any(nil), vals...)
			return nil, true, nil
		}
	case "setVisibility":
		if len(vals) == 1 && obj != nil && (es("Landroid/view/View;") || esVista()) {
			obj.campos["vista.visibilidad"] = vals[0]
			return nil, true, nil
		}
	case "setPadding":
		if len(vals) == 4 && obj != nil && (es("Landroid/view/View;") || esVista()) {
			obj.campos["vista.padding"] = append([]any(nil), vals...)
			return nil, true, nil
		}
	case "setOrientation", "setGravity", "setForegroundGravity":

		if obj != nil && es("Landroid/view/Window;") {
			if v, ok, e := m.windowD17(obj, nombre, proto, vals); ok || e != nil {
				return v, ok, e
			}
		}
		// propiedades de los contenedores que no alteran el modelo: se guardan en la vista.
		if len(vals) == 1 && obj != nil && (esVista() || es("Landroid/view/View;")) {
			obj.campos["vista."+nombre] = vals[0]
			return nil, true, nil
		}
	case "getAdapter":
		// Servicio genérico de AdapterView: la lista devuelve el adaptador que la app le puso
		// con setAdapter. No se fabrica contenido; el objeto es el que el dex construyó y ya
		// está guardado en la vista, así que el getItem siguiente ataca al adaptador real.
		if len(vals) == 0 && obj != nil && obj.adaptador != nil &&
			(es("Landroid/widget/ListView;") || es("Landroid/widget/AdapterView;")) {
			return obj.adaptador, true, nil
		}
	case "setAdapter":
		// la lista guarda el adaptador y se registra para que el modelo le pida sus filas después
		// de los clics, que es cuando su contenido está estabilizado
		if len(vals) == 1 && obj != nil {
			obj.adaptador = vals[0]
			repetida := false
			for _, l := range m.listas {
				if l == obj {
					repetida = true
					break
				}
			}
			if !repetida {
				m.listas = append(m.listas, obj)
			}
			return nil, true, nil
		}
	case "setOnItemClickListener":
		if len(vals) == 1 && obj != nil {
			m.oyentesItem = append(m.oyentesItem, oyenteItemRegistrado{oyente: vals[0], vista: obj})
			return nil, true, nil
		}
	case "notifyDataSetChanged":
		// el modelo vuelve a pedir getCount/getView al pintar, así que el aviso de cambio solo
		// tiene que existir: no hay caché que invalidar
		if len(vals) == 0 && obj != nil &&
			(m.esDe(obj, "Landroid/widget/BaseAdapter;") || m.esDe(obj, "Landroid/widget/ArrayAdapter;")) {
			return nil, true, nil
		}
	case "getCount":
		// solo el respaldo del ArrayAdapter del framework: una subclase del proyecto que lo
		// reescriba ya lo ejecutó el despacho normal
		if len(vals) == 0 && obj != nil && obj.elementos != nil {
			return int32(len(obj.elementos)), true, nil
		}
	case "getItem":
		if len(vals) == 1 && obj != nil && es("Landroid/view/Menu;", "Landroid/view/SubMenu;") {
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if i < 0 || int(i) >= len(obj.menuItems) {
				return nil, true, fmt.Errorf("Menu.getItem(%d) fuera de los %d ítems",
					i, len(obj.menuItems))
			}
			return obj.menuItems[int(i)], true, nil
		}
		if len(vals) == 1 && obj != nil && obj.elementos != nil {
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if i < 0 || int(i) >= len(obj.elementos) {
				return nil, true, fmt.Errorf("getItem(%d) fuera de las %d filas del adaptador",
					i, len(obj.elementos))
			}
			return obj.elementos[i], true, nil
		}
	case "getItemId":
		if len(vals) == 0 && obj != nil && es("Landroid/view/MenuItem;") {
			return obj.itemID, true, nil
		}
		if len(vals) == 1 && obj != nil && obj.elementos != nil {
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return int64(i), true, nil
		}
	case "getChildCount":
		// sin adaptador, los hijos del contenedor son las vistas que la app añadió con `addView`
		if len(vals) == 0 && obj != nil && obj.adaptador == nil &&
			(es("Landroid/view/ViewGroup;") || esVista()) {
			if obj.hijosCodigo != nil {
				return int32(len(obj.hijosCodigo)), true, nil
			}
			return int32(len(obj.vistas)), true, nil
		}
		// la aproximación documentada: los hijos de la lista son las filas del adaptador
		if len(vals) == 0 && obj != nil && obj.adaptador != nil {
			n, err := m.cuentaDelAdaptador(obj.adaptador)
			if err != nil {
				m.avisa("getChildCount de la lista %#08x: %v", obj.id, err)
				return int32(0), true, nil
			}
			return int32(n), true, nil
		}
	case "getChildAt":
		if len(vals) == 1 && obj != nil && obj.adaptador == nil && (esVista() || es("Landroid/view/ViewGroup;")) {
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if i < 0 || int(i) >= len(obj.hijosCodigo) {
				return nil, true, nil
			}
			return obj.hijosCodigo[i], true, nil
		}
		if len(vals) == 1 && obj != nil && obj.adaptador != nil {
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			v, err := m.elementoDelAdaptador(obj.adaptador, int(i), obj)
			if err != nil {
				m.avisa("getChildAt(%d) de la lista %#08x: %v", i, obj.id, err)
				return nil, true, nil
			}
			return v, true, nil
		}
	case "getLayoutInflater":
		if len(vals) == 0 && obj != nil && esContexto() {
			return inflaterD17(obj), true, nil
		}
	case "cloneInContext":
		if obj != nil && es("Landroid/view/LayoutInflater;") && len(vals) == 1 {
			v := &objetoDalvik{clase: obj.clase, campos: map[string]any{}}
			for k, x := range obj.campos {
				v.campos[k] = x
			}
			v.campos["layoutInflater.context"] = vals[0]
			return v, true, nil
		}
	case "getFactory", "getFactory2":
		if len(vals) == 0 && obj != nil && es("Landroid/view/LayoutInflater;") {
			if factory2 := obj.campos["layoutInflater.mFactory2"]; factory2 != nil {
				return factory2, true, nil
			}
			if nombre == "getFactory2" {
				return nil, true, nil
			}
			return obj.campos["layoutInflater.factory"], true, nil
		}
	case "setFactory":
		if obj != nil && es("Landroid/view/LayoutInflater;") && proto == "(Landroid/view/LayoutInflater$Factory;)V" && len(vals) == 1 {
			if obj.campos["layoutInflater.factory"] != nil || obj.campos["layoutInflater.mFactory2"] != nil {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "Factory already set")
			}
			obj.campos["layoutInflater.factory"] = vals[0]
			return nil, true, nil
		}
	case "setFactory2":
		if len(vals) == 1 && obj != nil && es("Landroid/view/LayoutInflater;") &&
			proto == "(Landroid/view/LayoutInflater$Factory2;)V" {
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			obj.campos["layoutInflater.mFactory2"] = vals[0]
			return nil, true, nil
		}
	case "inflate":
		// `inflate(layout, padre, attach)`: la fila nace con el layout que pide y un mapa de vistas
		// propio, que es lo que hace que su findViewById no devuelva las de otra fila
		if len(vals) >= 1 && es("Landroid/view/LayoutInflater;") {
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			contexto := any(m.actividad)
			if obj != nil && obj.campos["layoutInflater.context"] != nil {
				contexto = obj.campos["layoutInflater.context"]
			}
			var v *objetoDalvik
			var padre *objetoDalvik
			if len(vals) >= 2 {
				padre, _ = vals[1].(*objetoDalvik)
			}
			adjunta := padre != nil && (len(vals) == 2 || len(vals) == 3 && boolDe(vals[2]))
			if m.apk != nil && m.prog != nil && (m.tabla != nil || m.tablaInflado != nil) {
				v, err = m.inflateD17(uint32(id), contexto, padre, adjunta, obj)
				if err != nil {
					return nil, true, err
				}
				if v != nil {
					return v, true, nil
				}
			}
			v = &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{"layoutInflater.context": contexto},
				layoutID: uint32(id), vistas: map[uint32]*objetoDalvik{}}
			if len(vals) >= 2 {
				padre, _ := vals[1].(*objetoDalvik)
				adjunta := len(vals) == 2 || (len(vals) == 3 && boolDe(vals[2]))
				if padre != nil && adjunta {
					if padre.campos == nil {
						padre.campos = map[string]any{}
					}
					v.campos[clavePadreVista] = padre
					padre.hijosCodigo = append(padre.hijosCodigo, v)
					if padre.id == 0x01020002 {
						m.layoutID = uint32(id)
					}
					return padre, true, nil
				}
			}
			return v, true, nil
		}
		// `MenuInflater.inflate`: los menús XML de `res/menu` no están en el subconjunto del
		// intérprete; se dice al llamarlos en vez de devolver un menú vacío que parecería que no hay
		// ítems en la app
		if len(vals) == 2 && obj != nil && es("Landroid/view/MenuInflater;") {
			return m.rechaza(candidatos, nombre, proto,
				"los menús XML (`res/menu`) no se inflan en la vista previa: añade los ítems con "+
					"`menu.add` en onCreateOptionsMenu", "Landroid/view/Menu;")
		}
	case "from":
		if len(vals) == 1 && es("Landroid/view/LayoutInflater;") {
			if ctx, ok := vals[0].(*objetoDalvik); ok && ctx != nil {
				return inflaterD17(ctx), true, nil
			}
			return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "context")
		}
	case "getContext":
		// el contexto de una view es la actividad que la infló: es lo que el adaptador necesita
		// para construir sus filas
		if len(vals) == 0 && obj != nil && m.actividad != nil {
			if ctx := obj.campos["layoutInflater.context"]; !esNuloDalvikRef(ctx) {
				return ctx, true, nil
			}
			return m.actividad, true, nil
		}
	case "invalidate":
		// `View.invalidate()` solo pide al framework un dibujado futuro. El modelo ejecuta el
		// `onDraw` una vez al construir la pantalla, con una instancia nueva de la vista, y no tiene
		// ciclo de fotogramas: no hay redibujado que programar ni estado de la instancia que viaje.
		// Se silencia el aviso y no se deja huella (ni captura ni contador), porque publicar un
		// efecto que el modelo no puede dibujar sería inventar lo que la app no ha medido.
		if len(vals) == 0 && esVista() {
			return nil, true, nil
		}
	case "onFinishInflate":
		if len(vals) == 0 && obj != nil && esVista() {
			return nil, true, nil
		}
	case "onDraw":
		// `super.onDraw(canvas)` de una vista propia. El paso 1 ya ejecutó el `onDraw` del dex
		// cuando existe: lo único que llega aquí es el `View.onDraw` del framework, que en Android
		// dibuja nada. Es un no-op honesto, no un silencio: el cuerpo propio sigue corriendo en
		// `dibujaVista` y publicando sus operaciones.
		if len(vals) == 1 && es("Landroid/view/View;") {
			return nil, true, nil
		}
	case "getWidth", "getHeight":
		// El tamaño de la vista es el que el layout ya midió y se sembró al construir la instancia
		// del `onDraw`. Sin él se devuelve cero, que es el valor que el modelo daba antes: se sigue
		// publicando el cero (con su aviso) para no inventar una medida donde no hay rect.
		if len(vals) == 0 && obj != nil && esVista() && obj.anchoVista > 0 {
			if nombre == "getWidth" {
				return obj.anchoVista, true, nil
			}
			return obj.altoVista, true, nil
		}
	case "setOnClickListener":
		if len(vals) == 1 {
			if o := obj; o != nil {
				o.oyente = vals[0]
				m.oyentes = append(m.oyentes, oyenteRegistrado{oyente: vals[0], vista: o})
			}
			return nil, true, nil
		}
	case "setOnMenuItemClickListener":
		// el oyente del ítem; el último gana, como en el framework, y se devuelve el ítem para no
		// romper la cadena de `menu.add(...).setOnMenuItemClickListener(...)`
		if len(vals) == 1 && obj != nil && es("Landroid/view/MenuItem;") {
			obj.itemOyente = vals[0]
			return obj, true, nil
		}
	case "getTitle", "getTitleCondensed":
		if len(vals) == 0 && obj != nil && es("Landroid/view/MenuItem;") {
			return cadenaObjeto(obj.itemTitulo), true, nil
		}
	case "getOrder":
		if len(vals) == 0 && obj != nil && es("Landroid/view/MenuItem;") {
			return obj.itemOrden, true, nil
		}
	case "setVisible":
		if len(vals) == 1 && obj != nil && es("Landroid/view/MenuItem;") {
			obj.itemVisible = boolDe(vals[0])
			return obj, true, nil
		}
	case "isVisible":
		if len(vals) == 0 && obj != nil && es("Landroid/view/MenuItem;") {
			return boolAInt(obj.itemVisible), true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/service/wallpaper/WallpaperService$Engine;") {
			m.avisaAproximacionApi(candidatos, nombre, proto, "visibilidad-wallpaper-sintetica",
				"WallpaperService.Engine.isVisible: se usa la visibilidad del perfil; no hay una ventana ni Surface del host")
			return boolAInt(m.wallpaperVisible), true, nil
		}
	case "setEnabled":
		if len(vals) == 1 && obj != nil && proto == "(Z)V" && (esVista() || es("Landroid/view/ViewGroup;")) {
			obj.campos["vista.enabledD17"] = boolDe(vals[0])
			m.updateStateAnimatorD17(obj)
			return nil, true, nil
		}
		if len(vals) == 1 && obj != nil && es("Landroid/view/MenuItem;") {
			obj.itemHabilitado = boolDe(vals[0])
			return obj, true, nil
		}
	case "setCheckable":
		if len(vals) == 1 && obj != nil && es("Landroid/view/MenuItem;") {
			// el marco del check se modela con `itemMarcado`; `setCheckable(false)` lo apaga
			if !boolDe(vals[0]) {
				obj.itemMarcado = false
			}
			return obj, true, nil
		}
	case "setIcon", "setShowAsAction", "setShowAsActionFlags", "setAlphabeticShortcut",
		"setNumericShortcut", "setShortcut", "setIntent":
		// el icono, la acción en la barra y los atajos no cambian lo que se ve en el desplegable de la
		// vista previa; se aceptan y se devuelve el ítem para conservar la cadena
		if obj != nil && es("Landroid/view/MenuItem;") {
			return obj, true, nil
		}
	case "findItem":
		if len(vals) == 1 && obj != nil && es("Landroid/view/Menu;", "Landroid/view/SubMenu;") {
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			for _, item := range obj.menuItems {
				if item.itemID == id {
					return item, true, nil
				}
			}
			return nil, true, nil
		}
	case "removeItem", "removeGroup":
		if len(vals) == 1 && obj != nil && es("Landroid/view/Menu;", "Landroid/view/SubMenu;") {
			if nombre == "removeItem" {
				id, err := aInt32(vals[0])
				if err != nil {
					return nil, true, err
				}
				for i, item := range obj.menuItems {
					if item.itemID == id {
						obj.menuItems = append(obj.menuItems[:i], obj.menuItems[i+1:]...)
						break
					}
				}
			} else {
				grupo, err := aInt32(vals[0])
				if err != nil {
					return nil, true, err
				}
				quedan := obj.menuItems[:0]
				for _, item := range obj.menuItems {
					if item.itemGrupo != grupo {
						quedan = append(quedan, item)
					}
				}
				obj.menuItems = quedan
			}
			return nil, true, nil
		}
	case "hasVisibleItems":
		if len(vals) == 0 && obj != nil && es("Landroid/view/Menu;", "Landroid/view/SubMenu;") {
			for _, item := range obj.menuItems {
				if item.itemVisible {
					return boolAInt(true), true, nil
				}
			}
			return boolAInt(false), true, nil
		}
	case "getMenuInflater":
		// el inflador existe para que una app que lo pida no reciba nulo; `inflate` de un menú XML no
		// está en el subconjunto y lo dice al llamarlo
		if len(vals) == 0 && obj != nil && obj == m.actividad {
			return &objetoDalvik{clase: "Landroid/view/MenuInflater;", campos: map[string]any{}}, true, nil
		}
	case "invalidateOptionsMenu", "openOptionsMenu", "closeOptionsMenu", "setQwertyMode":
		// el guion reconstruye el menú en cada `--menu` y `--menu-item` cierra solo: lo que la app
		// pide con estas llamadas no tiene nada más que hacer aquí
		if obj != nil && obj == m.actividad {
			return nil, true, nil
		}
	case "post", "postDelayed":
		// el reloj lógico: `Handler.post`/`postDelayed` y `View.post`/`postDelayed` encolan el
		// `run()` del Runnable con su instante y no lo ejecutan. `post` es un `postDelayed` de cero.
		if len(vals) >= 1 && (es("Landroid/os/Handler;") || esVista()) {
			espera := int64(0)
			if nombre == "postDelayed" {
				if len(vals) != 2 {
					return nil, true, fmt.Errorf("%s%s: se esperaban dos argumentos, el Runnable y el retraso",
						nombre, proto)
				}
				if n, err := aInt64(vals[1]); err == nil {
					espera = n
				} else {
					return nil, true, err
				}
			}
			if es(handlerD16) && obj != nil {
				r, ok := vals[0].(*objetoDalvik)
				if !ok || r == nil {
					return int32(0), true, nil
				}
				msg := &objetoDalvik{clase: "Landroid/os/Message;", campos: map[string]any{"message.callback": r}}
				return m.enqueueMessageD16(obj, msg, espera)
			}
			return boolAInt(m.difiere(nombre, vals[0], espera)), true, nil
		}
	case "removeCallbacks":
		// Retira solo las tareas de este Handler y este Runnable, no las de otros handlers.
		if len(vals) >= 1 && es("Landroid/os/Handler;") {
			r, ok := vals[0].(*objetoDalvik)
			if !ok {
				return nil, true, fmt.Errorf("%s%s con un Runnable que no es un objeto del dex",
					nombre, proto)
			}
			keep := m.cola[:0]
			for _, t := range m.cola {
				if t.handler == obj && t.runnable == r {
					continue
				}
				keep = append(keep, t)
			}
			m.cola = keep
			return nil, true, nil
		}
	case "removeCallbacksAndMessages":
		// El token nulo cancela solo los mensajes de este Handler; tokens no nulos aún no se modelan.
		if len(vals) == 1 && es("Landroid/os/Handler;") {
			if _, esObjeto := vals[0].(*objetoDalvik); !esObjeto {
				keep := m.cola[:0]
				for _, t := range m.cola {
					if t.handler != obj {
						keep = append(keep, t)
					}
				}
				m.cola = keep
			}
			return nil, true, nil
		}
	case "elapsedRealtime":
		// el reloj monotónico de `SystemClock` es el reloj lógico de la vista previa: no hay reloj de
		// pared, así que dos ejecuciones del mismo guion leen los mismos milisegundos
		if len(vals) == 0 && es("Landroid/os/SystemClock;") {
			return m.ahora(), true, nil
		}
	case "getDefaultAdapter":
		// El adaptador existe como objeto para que la app pueda recorrer su camino, pero solo está
		// encendido cuando la sesión concedió BLUETOOTH_CONNECT. Sin permiso no se anuncia una radio
		// lista que la vista previa no tiene; los vínculos siguen siendo cero porque no hay aparato.
		if len(vals) == 0 && es("Landroid/bluetooth/BluetoothAdapter;") {
			conectado := m.bluetoothConectado()
			if !conectado {
				m.avisa("bluetooth-permiso: getDefaultAdapter entrega un adaptador apagado sin " +
					"BLUETOOTH_CONNECT concedido; no hay radio real")
			}
			return &objetoDalvik{clase: "Landroid/bluetooth/BluetoothAdapter;",
				campos: map[string]any{}, bluetoothActivo: conectado}, true, nil
		}
	case "isEnabled":
		if len(vals) == 0 && obj != nil && proto == "()Z" && (esVista() || es("Landroid/view/ViewGroup;")) {
			return boolAInt(enabledD17(obj)), true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/view/MenuItem;") {
			return boolAInt(obj.itemHabilitado), true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/bluetooth/BluetoothAdapter;") {
			return boolAInt(obj.bluetoothActivo), true, nil
		}
		// El gestor inerte no tiene servicios que consultar: `isEnabled:()Z` devuelve el cero
		// de `Z` como int32, que es lo que el `move-result` de TerminalView guarda en
		// `mAccessibilityEnabled`. Solo responde el objeto que marcó `getSystemService`;
		// un receptor nulo sigue cortando en `invoca` antes de llegar aquí.
		if len(vals) == 0 && proto == "()Z" && obj != nil && stubsFrameworkActivos &&
			strings.HasSuffix(obj.clase, "Landroid/view/accessibility/AccessibilityManager;") &&
			obj.campos[markerInerteAccesibilidad] != nil {
			m.avisa("AccessibilityManager.isEnabled: sin servicios de accesibilidad reales " +
				"(aproximación)")
			return int32(0), true, nil
		}
	case "isDeviceLocked", "isKeyguardLocked":
		if len(vals) == 0 && proto == "()Z" && obj != nil &&
			es("Landroid/app/KeyguardManager;") && obj.campos["keyguard.manager"] == true {
			m.avisaAproximacionApi(candidatos, nombre, proto, "estado-keyguard-sintetico",
				"KeyguardManager.isDeviceLocked: el perfil de preview inicia desbloqueado; no hay estado de bloqueo real")
			return int32(0), true, nil
		}
	case "newWakeLock":
		if len(vals) == 2 && obj != nil && es("Landroid/os/PowerManager;") &&
			proto == "(ILjava/lang/String;)Landroid/os/PowerManager$WakeLock;" {
			return &objetoDalvik{clase: "Landroid/os/PowerManager$WakeLock;", campos: map[string]any{
				"wakelock.held": false,
			}}, true, nil
		}
	case "setReferenceCounted":
		if len(vals) == 1 && obj != nil && es("Landroid/os/PowerManager$WakeLock;") && proto == "(Z)V" {
			obj.campos["wakelock.referenceCounted"] = boolDe(vals[0])
			return nil, true, nil
		}
	case "acquire", "release":
		if obj != nil && es("Landroid/os/PowerManager$WakeLock;") &&
			(proto == "()V" || nombre == "acquire" && proto == "(J)V") {
			obj.campos["wakelock.held"] = nombre == "acquire"
			return nil, true, nil
		}
	case "isHeld":
		if len(vals) == 0 && proto == "()Z" && obj != nil &&
			es("Landroid/os/PowerManager$WakeLock;") {
			return boolAInt(obj.campos["wakelock.held"] == true), true, nil
		}
	case "getBondedDevices":
		if len(vals) == 0 && obj != nil && es("Landroid/bluetooth/BluetoothAdapter;") {
			return &objetoDalvik{clase: "Ljava/util/Set;", campos: map[string]any{},
				conjunto: []any{}}, true, nil
		}
	case "start":
		// La cola única del reloj también representa trabajadores de Java de forma serializable:
		// Thread.start no ejecuta run en el mismo marco de llamada, pero el guion puede drenar el
		// trabajo al terminar el arranque o al avanzar el reloj. Solo se acepta una subclase del
		// Thread del framework que aporte run()V real en sus DEX; un hilo sin cuerpo no se marca como
		// iniciado ni se le inventa una tarea.
		if len(vals) == 0 && proto == "()V" && obj != nil && m.prog != nil &&
			m.esDe(obj, "Ljava/lang/Thread;") {
			if obj.campos["thread.started"] == true {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalThreadStateException;",
					"thread already started")
			}
			if m.buscaMetodo(obj.clase, "run", "()V") != nil {
				obj.campos["thread.started"] = true
				if !m.difiere("Thread.start", obj, 0) {
					return nil, true, fmt.Errorf("Thread.start no pudo encolar run()V de %s", claseCorta(obj.clase))
				}
				m.avisaAproximacionApi(candidatos, nombre, proto, "thread-start-cola-determinista",
					"Thread.start encoló run()V de %s desde %s en el reloj virtual; se ejecuta en serie, sin crear un hilo del navegador (tope %d pasos por worker)",
					claseCorta(obj.clase), m.metodoActual, pasosMaximosWorker)
				return nil, true, nil
			}
		}
		if len(vals) == 0 && obj != nil && es("Ljava/lang/ProcessBuilder;") &&
			proto == "()Ljava/lang/Process;" {
			argumentos, err := termuxVirtualStringArray(obj.campos["processBuilder.command"], "ProcessBuilder.start command")
			if err != nil || len(argumentos) == 0 || argumentos[0] == "" {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "ProcessBuilder has no executable")
			}
			directorio := ""
			if archivo, ok := obj.campos["processBuilder.directory"].(*objetoDalvik); ok && archivo != nil {
				directorio, _ = archivo.campos["file.ruta"].(string)
			}
			proceso := m.ejecutaProcesoVirtual(nativearm64.VirtualSubprocessRequest{
				Executable: argumentos[0], Arguments: argumentos, WorkingDirectory: directorio,
				GuestUID: uidInvitadoDeAplicacion(m),
			})
			if boolDe(obj.campos["processBuilder.redirectErrorStream"]) {
				stdout, _ := proceso.campos["process.stdout"].([]byte)
				stderr, _ := proceso.campos["process.stderr"].([]byte)
				proceso.campos["process.stdout"] = append(append([]byte(nil), stdout...), stderr...)
				proceso.campos["process.stderr"] = []byte(nil)
			}
			m.avisaAproximacionApi(candidatos, nombre, proto, "process-builder-virtual-go",
				"ProcessBuilder.start ejecutó %q en el shell virtual Go; no se inició un proceso del host", argumentos[0])
			return proceso, true, nil
		}
		// `ReportActivity$1.start()` lanza el hilo que Termux usa para tejer el informe de error.
		// La vista previa no tiene hilos: se acepta en silencio y no se ejecuta nada, que es lo
		// mismo que el cero que devolvía antes salvo por el aviso de stub ausente. Se acota al
		// nombre de la clase para no apropiarse de un `Thread.start()` de la app.
		if len(vals) == 0 && obj != nil && strings.HasSuffix(obj.clase, "ReportActivity$1;") {
			return nil, true, nil
		}
	case "startDiscovery":
		// El descubrimiento solo se acepta con BLUETOOTH_SCAN concedido; sin él se deniega como en
		// Android 12+. Aun concedido no entrega resultados: no hay receptor ni radio. Es la
		// frontera documentada de `chatbt`.
		if len(vals) == 0 && obj != nil && es("Landroid/bluetooth/BluetoothAdapter;") {
			if !m.romActiva().concedido("android.permission.BLUETOOTH_SCAN") {
				m.avisa("bluetooth-permiso: startDiscovery devuelve falso sin BLUETOOTH_SCAN concedido")
				return boolAInt(false), true, nil
			}
			return boolAInt(true), true, nil
		}
	case "createRfcommSocketToServiceRecord", "listenUsingRfcommWithServiceRecord", "getRemoteDevice":
		if obj != nil && es("Landroid/bluetooth/BluetoothAdapter;") {
			// el cero que se devuelve es el del tipo de retorno de cada método: un socket, un
			// servidor de sockets o un dispositivo, no siempre el mismo
			retorno := "Landroid/bluetooth/BluetoothSocket;"
			if nombre == "listenUsingRfcommWithServiceRecord" {
				retorno = "Landroid/bluetooth/BluetoothServerSocket;"
			} else if nombre == "getRemoteDevice" {
				retorno = "Landroid/bluetooth/BluetoothDevice;"
			}
			return m.rechaza(candidatos, nombre, proto,
				"los sockets y los dispositivos Bluetooth reales no están en el subconjunto: no hay "+
					"radio ni red", retorno)
		}
	case "stringPropertyNames", "keySet":
		// El conjunto de claves es SIEMPRE no nulo, aunque el mapa esté vacío: el cero devuelto
		// antes llegaba a `Set.iterator()` y el intérprete abortaba con «sobre un objeto nulo».
		// Properties usa su propio mapa de texto; `getAll` y los HashMap de la app comparten
		// `clavesDelMapa`, así que las claves salen ordenadas y solo las que realmente hay.
		if len(vals) == 0 && esPropiedades() {
			return &objetoDalvik{clase: "Ljava/util/Set;", campos: map[string]any{},
				conjunto: clavesPropiedades(propiedadesDe())}, true, nil
		}
		if len(vals) == 0 {
			if datos := datosDelMapa(obj); datos != nil {
				return &objetoDalvik{clase: "Ljava/util/Set;", campos: map[string]any{},
					conjunto: clavesDelMapa(datos)}, true, nil
			}
		}
	case "containsKey":
		// Bundle comparte su almacenamiento con put*; Navigation usa containsKey para descartar
		// argumentos de ruta obligatorios que no llegaron a extraerse.
		if len(vals) == 1 && obj != nil && es("Landroid/os/Bundle;") && obj.bundle != nil {
			_, encontrada := obj.bundle[textoDe(vals[0])]
			return boolAInt(encontrada), true, nil
		}
		// `Map.containsKey(Object)` mira las mismas claves que `keySet` publica: el mapa del objeto.
		// No se inventa contenido; una clave que no se guardó responde falso.
		if len(vals) == 1 {
			if datos := datosDelMapa(obj); datos != nil {
				_, encontrada := datos[claveDeMapa(vals[0])]
				return boolAInt(encontrada), true, nil
			}
		}
	case "toLowerCase", "toUpperCase":
		// `AppAdapter.searchQuery` baja a minúsculas el `toString()` de cada app antes de filtrar.
		// `cadenaDe` acepta tanto el String del dex como el literal Go que entrega `StringBuilder`;
		// usar el objeto aquí dejaba un receptor nulo y la lista nunca se pintaba.
		localeValido := len(vals) == 0 || (len(vals) == 1 &&
			proto == "(Ljava/util/Locale;)Ljava/lang/String;")
		if localeValido {
			if texto, esCadena := cadenaDe(receptor); esCadena {
				if nombre == "toLowerCase" {
					texto = strings.ToLower(texto)
				} else {
					texto = strings.ToUpper(texto)
				}
				return cadenaObjeto(texto), true, nil
			}
		}
	case "contains":
		// `String.contains(CharSequence)` es la otra mitad del filtro de ApkShare; el `contains`
		// de un conjunto se resuelve aparte, sobre sus claves modeladas. Java compara el contenido
		// como unidades UTF-16 y exige NPE para null; convertir el argumento con textoDe(null)
		// escondía ese error y `strings.Contains` comparaba bytes UTF-8.
		if len(vals) == 1 {
			if texto, esCadena := cadenaDe(receptor); esCadena {
				if vals[0] == nil || vals[0] == int32(0) {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
				}
				parte, esCadena := cadenaDe(vals[0])
				if !esCadena {
					if secuencia, ok := vals[0].(*objetoDalvik); ok &&
						secuencia.clase == "Ljava/lang/StringBuilder;" && secuencia.cadena != nil {
						parte, esCadena = secuencia.cadena.String(), true
					}
				}
				if !esCadena {
					return nil, true, fmt.Errorf("String.contains recibió un CharSequence no modelado")
				}
				unidades, buscadas := unidadesDeCadena(texto), unidadesDeCadena(parte)
				coincide := len(buscadas) == 0
				for inicio := 0; !coincide && inicio+len(buscadas) <= len(unidades); inicio++ {
					coincide = true
					for i, unidad := range buscadas {
						if unidades[inicio+i] != unidad {
							coincide = false
							break
						}
					}
				}
				return boolAInt(coincide), true, nil
			}
		}
		// `Set.contains(Object)` recorre el conjunto ordenado que entregó `keySet` (o el de un
		// Properties). La comparación es sobre el texto de las claves modeladas, sin inventarlas.
		if len(vals) == 1 && esConjunto() {
			buscada := textoDe(vals[0])
			for _, clave := range obj.conjunto {
				if textoDe(clave) == buscada {
					return boolAInt(true), true, nil
				}
			}
			return boolAInt(false), true, nil
		}
		// `List.contains(Object)` compara con los elementos que guardó el dex. Navigation usa
		// esta ruta al comprobar que cada argumento requerido aparece en el patrón de la ruta;
		// devolver el cero del stub hacía que `details/{itemId}` pareciera inválida aunque el
		// matcher ya hubiera extraído `itemId`.
		if len(vals) == 1 && esLista() {
			buscada := claveDeMapa(vals[0])
			for _, elemento := range obj.lista {
				if claveDeMapa(elemento) == buscada {
					return boolAInt(true), true, nil
				}
			}
			return boolAInt(false), true, nil
		}
	case "entrySet":
		// `ImmutableBiMap.entrySet()` entrega las entradas del mapa del objeto, en el mismo orden
		// determinista que `keySet`. Cada entrada es un `Map$Entry` con su clave y su valor, sin
		// inventar ninguno. Termux recorre este conjunto en `setSessionShortcuts`.
		if len(vals) == 0 {
			// `Properties.entrySet()` no usa el respaldo de `datosDelMapa`: su estado está en
			// `propiedades`. Termux lo recorre en `TerminalColorScheme.updateWith` justo antes de
			// `Set.iterator()`, así que el cero de antes llegaba como receptor nulo y abortaba. Se
			// convierte el mapa de texto al mismo formato y se reutiliza `entradasDelMapa`, que
			// ordena con `clavesDelMapa` y no inventa ninguna clave.
			if esPropiedades() {
				datos := map[string]any{}
				for clave, valor := range propiedadesDe() {
					datos[clave] = valor
				}
				return entradasDelMapa(datos), true, nil
			}
			if datos := datosDelMapa(obj); datos != nil {
				return entradasDelMapa(datos), true, nil
			}
		}
	case "getKey":
		if len(vals) == 0 && obj != nil && es("Ljava/util/Map$Entry;", "Ljava/util/AbstractMap$SimpleEntry;", "Ljava/util/AbstractMap$SimpleImmutableEntry;") {
			if obj.campos["entrada.java"] == true {
				return obj.campos["entrada.clave"], true, nil
			}
			clave, _ := obj.campos["entrada.clave"].(string)
			return cadenaObjeto(clave), true, nil
		}
	case "getValue":
		if esRecursosSinteticos(obj) && proto == "(ILandroid/util/TypedValue;Z)V" && len(vals) == 3 {
			id, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			dest, _ := vals[1].(*objetoDalvik)
			if dest == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "TypedValue")
			}
			t := tablaDeRecursosSinteticos(obj)
			v, actual, err := resolveResourceD17(t, uint32(id), boolDe(vals[2]))
			if err != nil {
				return nil, true, err
			}
			escribeTypedValueDeTema(dest, actual, v.datos, uint32(v.tipo))
			dest.campos["Landroid/util/TypedValue;.assetCookie"] = int32(1)
			dest.campos["Landroid/util/TypedValue;.string"] = nil
			if v.tipo == tipoCadena && t != nil && int(v.datos) < len(t.global.cadenas) {
				dest.campos["Landroid/util/TypedValue;.string"] = cadenaObjeto(t.global.cadenas[v.datos])
			}
			return nil, true, nil
		}

		if len(vals) == 0 && obj != nil && es("Ljava/util/Map$Entry;", "Ljava/util/AbstractMap$SimpleEntry;", "Ljava/util/AbstractMap$SimpleImmutableEntry;") {
			return obj.campos["entrada.valor"], true, nil
		}
		// Estado de Compose modelo: el valor escrito por `mutableStateOf` o por `setValue`.
		if len(vals) == 0 && obj != nil {
			if v, hay := obj.campos["estado.valor"]; hay {
				return v, true, nil
			}
		}
	case "setValue":
		if len(vals) == 1 && obj != nil && obj.campos["entrada.java"] == true && proto == "(Ljava/lang/Object;)Ljava/lang/Object;" {
			if obj.clase == "Ljava/util/AbstractMap$SimpleImmutableEntry;" || obj.claseConcreta == "Ljava/util/AbstractMap$SimpleImmutableEntry;" || es("Ljava/util/AbstractMap$SimpleImmutableEntry;") {
				return nil, true, nuevaExcepcion("Ljava/lang/UnsupportedOperationException;", "immutable entry")
			}
			anterior := obj.campos["entrada.valor"]
			obj.campos["entrada.valor"] = vals[0]
			return anterior, true, nil
		}
		// `MutableState.setValue` sobrescribe el mismo campo que leyó `getValue`, para que un
		// `remember` que devuelve el estado siga entregando el valor que la app acaba de fijar.
		if len(vals) == 1 && obj != nil {
			if _, hay := obj.campos["estado.valor"]; hay {
				obj.campos["estado.valor"] = vals[0]
				return nil, true, nil
			}
		}
	case "setProperty":
		if len(vals) == 2 && esPropiedades() {
			propiedadesDe()[textoDe(vals[0])] = textoDe(vals[1])
			return obj, true, nil
		}
	case "getProperty":
		// Android apps often branch on the runtime profile before making an API call. Keep these
		// values inside the guest model and never inherit properties from the browser host.
		if len(vals) >= 1 && es("Ljava/lang/System;") &&
			(proto == "(Ljava/lang/String;)Ljava/lang/String;" ||
				proto == "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;") {
			if valor, ok := map[string]string{
				"os.name":        "Linux",
				"os.version":     "5.10-apkc-virtual",
				"file.separator": "/",
				"path.separator": ":",
				"line.separator": "\n",
				"user.dir":       "/",
				"java.vm.name":   "Dalvik",
			}[textoDe(vals[0])]; ok {
				return cadenaObjeto(valor), true, nil
			}
		}
		// Kotlin coroutines consulta sus system properties para elegir los límites del scheduler.
		// Este Runtime ejecuta en un solo hilo y no hereda propiedades del host: las opciones sin
		// configurar se resuelven como null, o con el valor alternativo de la sobrecarga Java.
		if es("Ljava/lang/System;") && len(vals) >= 1 &&
			strings.HasPrefix(textoDe(vals[0]), "kotlinx.coroutines.") &&
			(proto == "(Ljava/lang/String;)Ljava/lang/String;" ||
				proto == "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;") {
			m.avisaAproximacionApi(candidatos, nombre, proto, "propiedades-del-scheduler-sinteticas",
				"System.getProperty: no se heredan propiedades del host; el scheduler usa sus valores por defecto")
			if len(vals) == 2 {
				return vals[1], true, nil
			}
			return nil, true, nil
		}
		// Java también permite consultar cualquier propiedad propia con el mismo contrato: no se
		// filtran las propiedades del navegador/host y, si el proyecto no fijó una, se devuelve el
		// default de la sobrecarga o null. El aviso identifica que no hay un perfil de propiedades.
		if es("Ljava/lang/System;") && len(vals) >= 1 &&
			(proto == "(Ljava/lang/String;)Ljava/lang/String;" ||
				proto == "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;") {
			m.avisaAproximacionApi(candidatos, nombre, proto, "propiedad-sistema-sintetica",
				"System.getProperty: no se heredan propiedades del host; se usa el valor por defecto")
			if len(vals) == 2 {
				return vals[1], true, nil
			}
			return nil, true, nil
		}
		if len(vals) >= 1 && esPropiedades() {
			if v, ok := propiedadesDe()[textoDe(vals[0])]; ok {
				return cadenaObjeto(v), true, nil
			}
			if len(vals) == 2 {
				return vals[1], true, nil
			}
			return nil, true, nil
		}
	case "synchronizedMap":
		// Con una sola cola no hay carreras que sincronizar: devolver el mismo Map conserva sus
		// datos y su identidad, que es lo observable para las llamadas siguientes del framework.
		if len(vals) == 1 && es("Ljava/util/Collections;") {
			if _, ok := vals[0].(*objetoDalvik); ok {
				return vals[0], true, nil
			}
		}
	case "emptySet":
		if receptor == nil && len(vals) == 0 && es("Ljava/util/Collections;") && proto == "()Ljava/util/Set;" {
			if m.emptySetJava == nil {
				m.emptySetJava = &objetoDalvik{clase: "Ljava/util/Set;", campos: map[string]any{"collections.emptySet": true}, conjunto: []any{}}
			}
			return m.emptySetJava, true, nil
		}
	case "singleton":
		if len(vals) == 1 && es("Ljava/util/Collections;") {
			return &objetoDalvik{clase: "Ljava/util/Collections$SingletonSet;", campos: map[string]any{},
				conjunto: []any{vals[0]}}, true, nil
		}
	case "removeAll":
		if len(vals) == 1 && obj != nil && es("Ljava/util/Collection;") {
			quitados, modelada := elementosDeColeccionFramework(vals[0])
			if !modelada {
				return nil, false, nil
			}
			elimina := func(elementos []any) ([]any, bool) {
				salida := make([]any, 0, len(elementos))
				cambio := false
				for _, actual := range elementos {
					coincide := false
					for _, buscado := range quitados {
						if igualesEnCopyOnWriteSet(actual, buscado) {
							coincide = true
							break
						}
					}
					if coincide {
						cambio = true
					} else {
						salida = append(salida, actual)
					}
				}
				return salida, cambio
			}
			if esLista() {
				nuevaLista, cambio := elimina(obj.lista)
				obj.lista = nuevaLista
				return boolAInt(cambio), true, nil
			}
			if obj.conjunto != nil || es("Ljava/util/Set;", "Ljava/util/HashSet;", "Ljava/util/LinkedHashSet;",
				"Ljava/util/TreeSet;", "Ljava/util/AbstractSet;", "Ljava/util/concurrent/CopyOnWriteArraySet;") {
				nuevoConjunto, cambio := elimina(obj.conjunto)
				obj.conjunto = nuevoConjunto
				return boolAInt(cambio), true, nil
			}
		}
	case "put":
		// `Hashtable.put` de Properties: la clave y el valor son Object, pero el mapa de la
		// máquina guarda texto determinista para que las claves se puedan ordenar y publicar.
		if len(vals) == 2 && esPropiedades() {
			propiedadesDe()[textoDe(vals[0])] = textoDe(vals[1])
			return nil, true, nil
		}
		// `Map.put` de la app: guarda la clave en el respaldo del objeto, sea HashMap,
		// LinkedHashMap o la interfaz `Map` declarada en el invoke, que es el mismo mapa que
		// después lee `get` y ordena `keySet`. No se toca ningún fichero ni se inventa contenido.
		if obj != nil && esMapa() && len(vals) == 2 {
			if datos := datosDelMapa(obj); datos != nil {
				datos[claveDeMapa(vals[0])] = vals[1]
				return nil, true, nil
			}
		}
	case "values":
		// `FragmentStore.dispatchStateChange` (classes.dis, 4ebb34) recorre `mActive.values()`
		// con un `Collection.iterator()`. El cero del framework llegaba nulo al `iterator`.
		// Se devuelve una lista con los valores que el propio dex haya guardado en el mapa;
		// si no guardó ninguno, la lista está vacía y el bucle no inventa fragmentos.
		if len(vals) == 0 && obj != nil && esMapa() {
			valores := []any{}
			for _, v := range datosDelMapa(obj) {
				valores = append(valores, v)
			}
			return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
				lista: valores}, true, nil
		}
	case "listIterator":
		// `List.listIterator(I)` recorre la lista que el propio modelo guardó, desde la posición
		// pedida. Sin el stub el cero llegaba al `hasPrevious` siguiente como receptor nulo; los
		// elementos no se inventan: son los que ya tiene la lista modelada.
		if obj != nil && (obj.lista != nil || esLista() ||
			es("Lkotlin/collections/ArrayDeque;")) && len(vals) <= 1 {
			elementos, modelada := elementosDeListaModelada(obj)
			if !modelada {
				elementos = []any{}
			}
			inicio := 0
			if len(vals) == 1 {
				if i, err := aInt32(vals[0]); err == nil {
					inicio = int(i)
				}
			}
			if inicio < 0 {
				inicio = 0
			}
			if inicio > len(elementos) {
				inicio = len(elementos)
			}
			return &objetoDalvik{clase: "Ljava/util/ListIterator;", campos: map[string]any{},
				iterando: elementos, indice: inicio}, true, nil
		}
	case "reload":
		if len(vals) == 0 && obj != nil && obj.campos[markerServicioCargador] != nil {
			obj.campos["servicios.instancias"] = map[string]any{}
			return nil, true, nil
		}
	case "iterator":
		if len(vals) == 0 {
			// El iterador de ServiceLoader recorre SOLO los nombres que el cargador leyó de una
			// entrada real del APK. `next()` instanciará de forma perezosa los que tengan constructor
			// ejecutable en el dex; sin entrada de servicios el cursor queda tipado y vacío. El
			// receptor nulo ya lo corta `invoca` antes de llegar aquí, así que no se fabrica uno.
			if obj != nil && obj.campos[markerServicioCargador] != nil {
				proveedores, _ := obj.campos["servicios.proveedores"].([]string)
				interfaz, _ := obj.campos[markerServicioCargador].(string)
				cursor := &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{
					markerServicioIterador: interfaz,
					"servicios.cargador":   obj,
				}}
				for _, proveedor := range proveedores {
					cursor.iterando = append(cursor.iterando, cadenaObjeto(proveedor))
				}
				return cursor, true, nil
			}
			if esConjunto() {
				iterando := obj.conjunto
				if es("Ljava/util/concurrent/CopyOnWriteArraySet;") {
					iterando = append([]any(nil), obj.conjunto...)
				}
				return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{},
					iterando: iterando}, true, nil
			}
			// `Set.iterator()` sobre un mapa modelado recorre sus claves con `clavesDelMapa`, la
			// misma fuente ordenada que publica `keySet`: no se escribe un segundo iterador y no se
			// inventa ninguna clave que la app no haya guardado.
			if obj != nil && es("Ljava/util/Set;") {
				// un conjunto sin claves guardadas es un conjunto vacío: su iterador existe y no
				// recorre nada. Devolver el cero aquí era el aviso genérico de Termux; devolver
				// una casilla inventada sería peor, así que solo se entregan las claves modeladas.
				return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{},
					iterando: clavesDelMapa(clavesModeladasDelObjeto(obj))}, true, nil
			}
			// Modelo general del conjunto vacío: un `LinkedHashSet` que el dex acaba de crear
			// no tiene aún elementos en `objeto.conjunto`, pero su iterador existe y no recorre
			// nada, igual que en Java. Sin esto el `hasNext` siguiente recibía un receptor nulo.
			// Se reconoce por la clase, con las mismas familias que `Set.add`, sin nombres de app.
			if obj != nil && es("Ljava/util/HashSet;", "Ljava/util/LinkedHashSet;",
				"Ljava/util/TreeSet;", "Ljava/util/AbstractSet;", "Ljava/util/SortedSet;",
				"Ljava/util/concurrent/CopyOnWriteArraySet;") {
				return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{},
					iterando: append([]any(nil), obj.conjunto...)}, true, nil
			}
			// un `for (String clave : properties.stringPropertyNames())` recorre el Set devuelto;
			// un `properties.keySet()` o un `properties.iterator()` directo recorre el propio
			// Properties. En los dos casos el cursor entrega las mismas claves ordenadas.
			if esPropiedades() {
				return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{},
					iterando: clavesPropiedades(propiedadesDe())}, true, nil
			}
			// Kotlin's ArrayDeque stores elements in a circular Object[] plus head and size. Its
			// own iterator body is present in the APK, but this generic Iterable call reaches the
			// framework boundary; iterate the live window in logical order instead of returning nil.
			if obj != nil && es("Lkotlin/collections/ArrayDeque;") {
				iterando, _ := elementosDeListaModelada(obj)
				return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{},
					iterando: iterando}, true, nil
			}
			// el `for (X x : lista)` que emite javac llama a `List.iterator()` aunque el receptor
			// sea un ArrayList: sin esto el iterador llegaba nulo y el bucle reventaba en hasNext.
			if esLista() {
				return &objetoDalvik{clase: "Ljava/util/Iterator;", campos: map[string]any{},
					iterando: append([]any(nil), obj.lista...)}, true, nil
			}
		}
	case "hasNext":
		if len(vals) == 0 && esIterador() {
			return boolAInt(obj.indice < len(obj.iterando)), true, nil
		}
	case "next":
		if len(vals) == 0 && esIterador() {
			if obj.indice >= len(obj.iterando) {
				return nil, true, nuevaExcepcion("Ljava/util/NoSuchElementException;",
					"next() sin elementos: el conjunto está vacío")
			}
			v := obj.iterando[obj.indice]
			obj.indice++
			if interfaz, esServiceLoader := obj.campos[markerServicioIterador].(string); esServiceLoader {
				nombre := textoDe(v)
				var cargador *objetoDalvik
				if carga, ok := obj.campos["servicios.cargador"].(*objetoDalvik); ok {
					cargador = carga
					if cache, ok := cargador.campos["servicios.instancias"].(map[string]any); ok {
						if instancia, existe := cache[nombre]; existe {
							return instancia, true, nil
						}
					}
				}
				instancia, err := m.instanciaProveedorServicio(interfaz, nombre)
				if err == nil && cargador != nil {
					if cache, ok := cargador.campos["servicios.instancias"].(map[string]any); ok {
						cache[nombre] = instancia
					}
				}
				return instancia, true, err
			}
			return v, true, nil
		}
	case "hasPrevious":
		// El cursor de `listIterator` se mueve por el mismo `indice` que `hasNext` y `next`, así
		// que mirar hacia atrás no inventa elementos: solo dice si queda alguno antes del cursor.
		if len(vals) == 0 && esIterador() {
			return boolAInt(obj.indice > 0), true, nil
		}
	case "previous":
		if len(vals) == 0 && esIterador() {
			if obj.indice <= 0 {
				return nil, true, nuevaExcepcion("Ljava/util/NoSuchElementException;",
					"previous() sin elementos: el cursor está al principio")
			}
			obj.indice--
			return obj.iterando[obj.indice], true, nil
		}
	case "nextIndex":
		if len(vals) == 0 && esIterador() {
			return int32(obj.indice), true, nil
		}
	case "previousIndex":
		if len(vals) == 0 && esIterador() {
			return int32(obj.indice - 1), true, nil
		}
	case "add":
		// `Menu.add`: el ítem nace con su título (o su id de cadena) y se publica en el menú de la
		// pantalla; devuelve el propio ítem para la cadena `menu.add(...).setOnMenuItemClickListener(...)`
		if obj != nil && es("Landroid/view/Menu;", "Landroid/view/SubMenu;") {
			item, err := m.itemDeMenu(vals)
			if err != nil {
				return nil, true, err
			}
			obj.menuItems = append(obj.menuItems, item)
			return item, true, nil
		}
		// `Set.add(Object)` devuelve true solo si el elemento era nuevo: kotlinx.serialization decide
		// con ese booleano si un nombre está repetido, y devolver el cero de `Z` (false) hacía que el
		// primer `element` de un descriptor dijera que `type` ya estaba registrado. El conjunto
		// modelado es `objeto.conjunto`, el mismo que publican `keySet`, `contains` e `iterator`.
		// El receptor nulo ya lo corta `invoca` antes de llegar aquí, así que no se inventa uno.
		if len(vals) == 1 && obj != nil && proto == "(Ljava/lang/Object;)Z" &&
			es("Ljava/util/Set;", "Ljava/util/HashSet;", "Ljava/util/LinkedHashSet;",
				"Ljava/util/TreeSet;", "Ljava/util/AbstractSet;",
				"Ljava/util/concurrent/CopyOnWriteArraySet;") {
			valor := textoDe(vals[0])
			for _, guardado := range obj.conjunto {
				iguales := textoDe(guardado) == valor
				if es("Ljava/util/concurrent/CopyOnWriteArraySet;") {
					iguales = igualesEnCopyOnWriteSet(guardado, vals[0])
				}
				if iguales {
					return boolAInt(false), true, nil
				}
			}
			obj.conjunto = append(obj.conjunto, vals[0])
			return boolAInt(true), true, nil
		}
		// `add(E)` y `add(int, E)` del ArrayList: el segundo respeta el índice e inserta delante de
		// lo que ya estaba, como el framework. La lista de `Arrays.asList` es de tamaño fijo y en
		// el framework rechaza el cambio con UnsupportedOperationException.
		if esLista() && boolDe(obj.campos["lista.inmutable"]) {
			return nil, true, nuevaExcepcion("Ljava/lang/UnsupportedOperationException;", "")
		}
		if esLista() {
			if len(vals) == 1 {
				obj.lista = append(obj.lista, vals[0])
				return boolAInt(true), true, nil
			}
			if len(vals) == 2 {
				i, err := aInt32(vals[0])
				if err != nil {
					return nil, true, err
				}
				if int(i) < 0 || int(i) > len(obj.lista) {
					return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;",
						"Index: %d, Size: %d", i, len(obj.lista))
				}
				obj.lista = append(obj.lista, nil)
				copy(obj.lista[int(i)+1:], obj.lista[int(i):])
				obj.lista[int(i)] = vals[1]
				return nil, true, nil
			}
		}
	case "getScaledTouchSlop", "getScaledPagingTouchSlop", "getScaledEdgeSlop", "getScaledMinimumFlingVelocity", "getScaledMaximumFlingVelocity", "getScaledDoubleTapSlop", "getScaledWindowTouchSlop":
		if obj != nil && es("Landroid/view/ViewConfiguration;") && len(vals) == 0 {
			return map[string]int32{"getScaledTouchSlop": 8, "getScaledPagingTouchSlop": 16, "getScaledEdgeSlop": 12, "getScaledMinimumFlingVelocity": 50, "getScaledMaximumFlingVelocity": 8000, "getScaledDoubleTapSlop": 100, "getScaledWindowTouchSlop": 16}[nombre], true, nil
		}
	case "get":
		if es("Landroid/view/ViewConfiguration;") && proto == "(Landroid/content/Context;)Landroid/view/ViewConfiguration;" && len(vals) == 1 {
			ctx, ok := vals[0].(*objetoDalvik)
			if !ok || ctx == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "context")
			}
			return &objetoDalvik{clase: "Landroid/view/ViewConfiguration;", campos: map[string]any{}}, true, nil
		}
		// Java NIO Paths.get(first, more...) es usado por el parser Watch para formar rutas de
		// recursos (`res/watchface.xml`). Se conserva la ruta lógica Android; no se consulta el FS
		// del host ni el del navegador.
		if es("Ljava/nio/file/Paths;") && proto == "(Ljava/lang/String;[Ljava/lang/String;)Ljava/nio/file/Path;" &&
			len(vals) == 2 {
			primero, ok := cadenaDe(vals[0])
			if !ok {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "first")
			}
			partes := []string{primero}
			if mas, ok := vals[1].(*arregloDalvik); ok && mas != nil {
				for _, valor := range mas.datos {
					parte, ok := cadenaDe(valor)
					if !ok {
						return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "more")
					}
					partes = append(partes, parte)
				}
			}
			return &objetoDalvik{clase: "Ljava/nio/file/Path;", campos: map[string]any{
				"nio.path": path.Join(partes...),
			}}, true, nil
		}
		if len(vals) == 1 && obj != nil && es("Ljava/lang/reflect/Field;") &&
			proto == "(Ljava/lang/Object;)Ljava/lang/Object;" && (vals[0] == nil || vals[0] == int32(0)) &&
			obj.campos["reflection.field.owner"] == "Landroid/os/Build$VERSION;" &&
			obj.campos["reflection.field.name"] == "SDK_INT" {
			return &objetoDalvik{clase: "Ljava/lang/Integer;", campos: map[string]any{
				"Ljava/lang/Integer;.value": int32(m.nivelAPIDelSistema()),
			}}, true, nil
		}
		if len(vals) == 1 && obj != nil && es("Ljava/lang/reflect/Field;") &&
			proto == "(Ljava/lang/Object;)Ljava/lang/Object;" {
			owner, _ := obj.campos["reflection.field.owner"].(string)
			name, _ := obj.campos["reflection.field.name"].(string)
			if _, ok := m.campoDeclaradoParaReflexion(owner, name); ok {
				campo, valor, err := m.leeCampoReflexivo(obj, vals[0])
				if err != nil {
					return nil, true, err
				}
				if campo.referencia.typeOf == "Ljava/lang/String;" &&
					owner == "Landroid/content/pm/ApplicationInfo;" && (name == "seInfo" || name == "seinfo") {
					m.avisaAproximacionApi(candidatos, nombre, proto, "seinfo-sintetico",
						"ApplicationInfo.seInfo se modela para el runtime virtual; no se representa SELinux del host")
				}
				return empaquetaValorReflexivo(campo.referencia.typeOf, valor), true, nil
			}
		}
		// Bundle.get devuelve un Object boxeado: `NavArgument.verify` comprueba que el valor de
		// `NavType.IntType` sea un Integer antes de leerlo. Los put* guardan valores normalizados en
		// Go, así que esta frontera vuelve a empaquetarlos como los wrappers Java del framework.
		if obj != nil && es("Landroid/os/Bundle;") && len(vals) == 1 {
			if valor, existe := obj.bundle[textoDe(vals[0])]; existe {
				switch v := valor.(type) {
				case int32:
					return &objetoDalvik{clase: "Ljava/lang/Integer;", campos: map[string]any{
						"Ljava/lang/Integer;.value": v,
					}}, true, nil
				case int64:
					return &objetoDalvik{clase: "Ljava/lang/Long;", campos: map[string]any{
						"Ljava/lang/Long;.value": v,
					}}, true, nil
				case bool:
					return &objetoDalvik{clase: "Ljava/lang/Boolean;", campos: map[string]any{
						"Ljava/lang/Boolean;.value": boolAInt(v),
					}}, true, nil
				case string:
					return cadenaObjeto(v), true, nil
				default:
					return valor, true, nil
				}
			}
			return nil, true, nil
		}
		// `Reference.get()` devuelve el referente sembrado por el constructor. El modelo no
		// recolecta: el objeto Dalvik sigue vivo mientras la ejecución lo necesita, que es lo
		// que espera el código de framework que comprueba `owner == null` antes de cambiar el
		// estado del ciclo de vida. Se decide por la jerarquía, sin nombres de aplicación.
		if esObjetoReferencia() && len(vals) == 0 {
			if v, hay := obj.campos["referente"]; hay {
				return v, true, nil
			}
			return nil, true, nil
		}
		// el `Map` de `getAll` y los `HashMap` de la app leen el valor guardado en el mapa del
		// objeto, sin ficheros y sin inventar claves.
		if len(vals) == 1 {
			if datos := datosDelMapa(obj); datos != nil {
				if v, ok := datos[claveDeMapa(vals[0])]; ok {
					return v, true, nil
				}
				if !esMapaPreferencias(obj) {
					m.avisa("Map.get(%s): el mapa no tiene esa entrada; se devuelve null (aproximación)",
						textoDe(vals[0]))
				}
				return nil, true, nil
			}
		}
		// `Properties.get(Object)` devuelve el valor guardado, o el cero si la clave no está.
		if esPropiedades() && len(vals) == 1 {
			if v, ok := propiedadesDe()[textoDe(vals[0])]; ok {
				return cadenaObjeto(v), true, nil
			}
			return nil, true, nil
		}
		if esLista() && len(vals) == 1 {
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if int(i) < 0 || int(i) >= len(obj.lista) {
				return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;",
					"Index %d out of bounds for length %d", i, len(obj.lista))
			}
			return obj.lista[int(i)], true, nil
		}
		// `Map.get` sobre un mapa del framework: la clave se guarda con un prefijo en el mapa de
		// campos del objeto. Sin entrada sembrada el valor es `null`, que es lo que devuelve el
		// framework y no el cero inventado que antes disparaba el aviso de stub ausente.
		if esMapa() && len(vals) == 1 {
			clave := "mapa." + textoDe(vals[0])
			if v, ok := obj.campos[clave]; ok {
				return v, true, nil
			}
			m.avisa("Map.get(%s): el mapa no tiene esa entrada; se devuelve null (aproximación)",
				textoDe(vals[0]))
			return nil, true, nil
		}
		// Un `Map.get` cuyo receptor es un registro cero no tiene mapa modelado del que leer. Se
		// mantiene el mismo resultado nulo de siempre, pero se dice qué pasa en vez de caer en el
		// aviso genérico «no está en los stubs» (medido en NewPipe: el receptor llegaba como int32).
		// El guardián de receptor nulo de `invoca` no se toca: este valor ya lo pasaba antes.
		if len(vals) == 1 && es("Ljava/util/Map;", "Ljava/util/HashMap;",
			"Ljava/util/LinkedHashMap;", "Ljava/util/TreeMap;", "Ljava/util/AbstractMap;") {
			m.avisa("Map.get(%s): el receptor no es un mapa modelado; se devuelve null (aproximación)",
				textoDe(vals[0]))
			return nil, true, nil
		}
	case "size":
		if len(vals) == 0 {
			if datos := datosDelMapa(obj); datos != nil {
				return int32(len(datos)), true, nil
			}
			if esPropiedades() {
				return int32(len(propiedadesDe())), true, nil
			}
			if obj != nil && es("Landroid/view/Menu;", "Landroid/view/SubMenu;") {
				return int32(len(obj.menuItems)), true, nil
			}
			if esLista() {
				return int32(len(obj.lista)), true, nil
			}
			if esConjunto() {
				return int32(len(obj.conjunto)), true, nil
			}
		}
	case "singletonList":
		// `Collections.singletonList` —y por tanto `listOf(x)` de Kotlin— construye una lista de un
		// elemento. Como el cuerpo vive en el framework y no en el dex, devolver el cero dejaba el
		// receptor del `iterator()` siguiente en null y el bucle no recorría la ruta inicial: la
		// lista de entradas llegaba vacía a `NavDisplay`. Se entrega la lista con el objeto que el
		// propio dex pasó, sin inventar contenido ni mirar un nombre de aplicación.
		if len(vals) == 1 {
			return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{
				"lista.inmutable": boolAInt(true),
			}, lista: []any{vals[0]}}, true, nil
		}
	case "toList", "toMutableList":
		// Las utilidades de Kotlin convierten un arreglo en lista antes de pasarlo a una API que
		// pide Collection. El cero llegaba nulo al `size()` del receptor siguiente; se devuelve
		// una ArrayList con los elementos que el propio dex guardó, sin inventar contenido.
		if len(vals) == 1 {
			if arr, ok := vals[0].(*arregloDalvik); ok && arr != nil {
				return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
					lista: append([]any(nil), arr.datos...)}, true, nil
			}
			if elems, ok := elementosDeListaModelada(vals[0]); ok {
				return &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
					lista: elems}, true, nil
			}
		}
	case "toArray":
		// `toArray(T[])` conserva el tipo de componente del arreglo que pide la API, mientras que
		// `toArray()` produce Object[]. Runtime.exec exige String[] y Termux construye ambos arreglos
		// tipados mediante esta sobrecarga. Devolver Object[] ocultaba el dato real y abortaba antes
		// de que la APK lanzara su script de segunda etapa.
		if obj != nil {
			if len(vals) == 1 {
				arreglo, ok := vals[0].(*arregloDalvik)
				if !ok || arreglo == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "array")
				}
				elementos, _ := elementosDeListaModelada(obj)
				if len(arreglo.datos) >= len(elementos) {
					copy(arreglo.datos, elementos)
					if len(arreglo.datos) > len(elementos) {
						arreglo.datos[len(elementos)] = nil
					}
					return arreglo, true, nil
				}
				return &arregloDalvik{tipo: arreglo.tipo, datos: append([]any(nil), elementos...)}, true, nil
			}
			if elems, ok := elementosDeListaModelada(obj); ok {
				return &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: elems}, true, nil
			}
			if esConjunto() {
				return &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: append([]any(nil), obj.conjunto...)}, true, nil
			}
			return &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: []any{}}, true, nil
		}
	case "clear":
		if len(vals) == 0 && esPropiedades() {
			obj.propiedades = map[string]string{}
			return nil, true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/view/Menu;", "Landroid/view/SubMenu;") {
			obj.menuItems = nil
			return nil, true, nil
		}
		if len(vals) == 0 && esLista() && boolDe(obj.campos["lista.inmutable"]) {
			return nil, true, nuevaExcepcion("Ljava/lang/UnsupportedOperationException;", "")
		}
		if len(vals) == 0 && esLista() {
			obj.lista = []any{}
			return nil, true, nil
		}
	case "runOnUiThread":
		// Durante el arranque `Activity.runOnUiThread` no corre el Runnable donde se llama: lo
		// postea al hilo de la interfaz, que lo despacha cuando el cuerpo que lo posteó termina.
		// Aquí no hay hilos, pero el cuerpo sí se cierra antes de despachar, así que los `iput` que
		// la app hizo después de la llamada ya están visibles cuando el Runnable lee esos campos.
		// Pasado el arranque se mantiene la ejecución en el acto de las órdenes ya medidas. No se
		// mira el nombre de la app ni el del campo: vale para cualquier Runnable del dex.
		if len(vals) == 1 && obj != nil && obj == m.actividad {
			r, ok := vals[0].(*objetoDalvik)
			if !ok {
				return nil, true, fmt.Errorf("runOnUiThread con un Runnable que no es un objeto del dex")
			}
			if len(m.uiDiferidos) == 0 {
				return nil, true, fmt.Errorf("runOnUiThread fuera de un cuerpo del dex: no hay cola donde postear")
			}
			if m.enWorkerJava {
				m.difiere("runOnUiThread", r, 0)
			} else if m.enArranque {
				m.uiDiferidos[len(m.uiDiferidos)-1] = append(m.uiDiferidos[len(m.uiDiferidos)-1], r)
			} else if err := m.ejecutaRunnable(r, nombre); err != nil {
				return nil, true, err
			}
			return nil, true, nil
		}
	case "execute":
		if esOkHttp() {
			// Call.execute() devuelve una Response sin contenido: ni socket ni lectura de red.
			sinRed(obj)
			return objetoVacio("Lokhttp3/Response;"), true, nil
		}
		if len(vals) == 1 && obj != nil && es("Landroid/os/AsyncTask;") {
			m.difiereTarea(obj, vals[0])
			return obj, true, nil
		}
		// `ExecutorService.execute(Runnable)` no tiene hilos aquí, así que el Runnable entra en la
		// cola lógica como un `post` y corre cuando el guion avanza el reloj. Es lo mismo que hace el
		// AsyncTask y conserva el orden y el determinismo del emulador.
		if len(vals) == 1 && obj != nil && es("Ljava/util/concurrent/ExecutorService;",
			"Ljava/util/concurrent/Executor;") {
			m.difiere("ExecutorService.execute", vals[0], 0)
			return nil, true, nil
		}
	case "executeOnExecutor":
		if obj != nil && es("Landroid/os/AsyncTask;") {
			return m.rechaza(candidatos, nombre, proto,
				"los ejecutores no están en el subconjunto: usa execute()", "Landroid/os/AsyncTask;")
		}
	case "setOnCheckedChangeListener":
		// el framework guarda un solo oyente: el último registrado sustituye al anterior
		if len(vals) == 1 && obj != nil && esMarcable() {
			obj.oyenteMarca = vals[0]
			return nil, true, nil
		}
	case "addTextChangedListener":
		// los vigilantes se acumulan, como en TextView; el que se registra dos veces se avisa dos
		// veces, que es lo que hace el framework con una lista de listeners
		if len(vals) == 1 && obj != nil && esVista() {
			obj.vigilantesTexto = append(obj.vigilantesTexto, vals[0])
			return nil, true, nil
		}
	case "isChecked":
		if len(vals) == 0 && obj != nil && es("Landroid/view/MenuItem;") {
			return boolAInt(obj.itemMarcado), true, nil
		}
		if len(vals) == 0 && obj != nil && esMarcable() {
			return boolAInt(obj.marcado), true, nil
		}
	case "setChecked":
		// `setChecked` cambia el estado y avisa al oyente si el valor cambió; `toggle` es su
		// inverso. En los dos el receptor tiene que ser una vista marcable.
		if len(vals) == 1 && obj != nil && es("Landroid/view/MenuItem;") {
			obj.itemMarcado = boolDe(vals[0])
			return obj, true, nil
		}
		if len(vals) == 1 && obj != nil && esMarcable() {
			n, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			m.marcaVista(obj, n != 0)
			return nil, true, nil
		}
	case "toggle":
		if len(vals) == 0 && obj != nil && esMarcable() {
			m.marcaVista(obj, !obj.marcado)
			return nil, true, nil
		}
	case "setMinimumWidth", "setMinimumHeight", "setMaxWidth", "setMaxHeight":
		if len(vals) == 1 && obj != nil && (esVista() || es("Landroid/widget/ImageView;")) && proto == "(I)V" {
			n, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			obj.campos["vista."+nombre] = n
			return nil, true, nil
		}
	case "setImageResource":
		// El drawable que la app puso en un ImageView: se guarda por identidad de vista y se publica
		// con su nombre del resources.arsc. No se deduce del texto de la fila ni del paquete de la
		// app, y dos filas con el mismo id no comparten imagen.
		if len(vals) == 1 && obj != nil && (es("Landroid/widget/ImageView;") ||
			strings.HasSuffix(obj.clase, "ImageView;")) {
			n, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if m.recursos == nil {
				m.recursos = map[*objetoDalvik]uint32{}
			}
			if m.imagenActualizada == nil {
				m.imagenActualizada = map[*objetoDalvik]bool{}
			}
			m.imagenActualizada[obj] = true
			delete(obj.campos, "vista.bitmapD18")
			delete(m.bitmaps, obj)
			if n == 0 {
				delete(m.recursos, obj)
			} else {
				m.recursos[obj] = uint32(n)
			}
			return nil, true, nil
		}
	case "setImageBitmap":
		// Glide y otras bibliotecas entregan el resultado decodificado por esta API. Se conserva la
		// referencia al mismo Bitmap que creó JNI; el modelo muestrea los píxeles al serializarlo.
		if len(vals) == 1 && obj != nil && es("Landroid/widget/ImageView;") {
			if m.imagenActualizada == nil {
				m.imagenActualizada = map[*objetoDalvik]bool{}
			}
			m.imagenActualizada[obj] = true
			delete(obj.campos, "vista.bitmapD18")
			delete(m.recursos, obj)
			bitmap, _ := vals[0].(*objetoDalvik)
			if bitmapRasterD18(bitmap) != nil {
				obj.campos["vista.bitmapD18"] = bitmap
			}
			if bitmap == nil || bitmap.nativeBitmap == nil {
				delete(m.bitmaps, obj)
			} else {
				if m.bitmaps == nil {
					m.bitmaps = map[*objetoDalvik]*nativearm64.GuestBitmap{}
				}
				m.bitmaps[obj] = bitmap.nativeBitmap
			}
			return nil, true, nil
		}
	case "setHint":
		if len(vals) == 1 && obj != nil && esVista() {
			pista := textoDe(vals[0])
			if resuelto, ok := m.textoDeId(vals[0]); ok {
				pista = resuelto
			}
			obj.pista = pista
			if obj.id != 0 {
				m.pistas[obj.id] = pista
			}
			return nil, true, nil
		}
	case "getHint":
		if len(vals) == 0 && obj != nil && esVista() {
			return &objetoDalvik{clase: "Ljava/lang/CharSequence;", campos: map[string]any{},
				texto: obj.pista}, true, nil
		}
	case "setText":
		if len(vals) == 1 && es("Landroid/widget/TextView;", "Landroid/widget/Button;",
			"Landroid/widget/EditText;", "Landroid/widget/CheckBox;", "Landroid/widget/Switch;",
			"Landroid/widget/RadioButton;", "Landroid/widget/CompoundButton;") {
			texto := textoDe(vals[0])
			// `setText(R.string.x)` llega como su número: se resuelve contra la tabla, que es lo
			// que el layout hace con `@string/x`. Un literal cualquiera no cae aquí porque la
			// tabla solo resuelve ids de SU paquete.
			if resuelto, ok := m.textoDeId(vals[0]); ok {
				texto = resuelto
			}
			m.captura("TextView.setText", obj, texto)
			return nil, true, nil
		}
	case "getText":
		// `TextView.getText()` devuelve el CharSequence que la vista tiene AHORA, que es lo que
		// `setText` escribió en `obj.texto` o lo que el layout declaró. Se devuelve un objeto nuevo
		// de clase String y no la vista: si se devolviera la vista, el `append` de la concatenación
		// le escribiría en su `cadena` y mezclaría el texto de la vista con el del StringBuilder.
		// Con un objeto aparte, cada llamada lleva su propio estado y `toString` lo lee tal cual. La
		// identidad no se reproduce —dos `getText()` no son el mismo objeto, como sí lo son en el
		// framework—; el texto sí, que es lo que se puede medir en una pantalla.
		if len(vals) == 0 && obj != nil && esVista() {
			return &objetoDalvik{clase: "Ljava/lang/String;", campos: map[string]any{},
				texto: obj.texto}, true, nil
		}
	case "append":
		// dos `append` distintos: el de StringBuilder, que es el que emite el `+` de javac, y el
		// de TextView, que añade al texto de la vista. Se distinguen por la clase del receptor.
		if len(vals) == 1 && obj != nil {
			if esVista() {
				m.captura("TextView.append", obj, obj.texto+textoDe(vals[0]))
				return nil, true, nil
			}
			if obj.cadena == nil {
				obj.cadena = &strings.Builder{}
			}
			// un `append(boolean)` llega como 0/1 y el framework lo imprime «true»/«false»: la firma
			// del invoke es lo único que distingue un booleano de un entero
			if strings.HasPrefix(proto, "(Z)") {
				obj.cadena.WriteString(strconv.FormatBool(textoDe(vals[0]) != "0"))
			} else {
				obj.cadena.WriteString(textoDe(vals[0]))
			}
			return obj, true, nil
		}
		// `append(CharSequence, start, end)` añade ese trozo al StringBuilder; la firma de tres
		// argumentos llega desde el código ofuscado de las apps reales.
		if len(vals) == 3 && obj != nil && es("Ljava/lang/StringBuilder;") {
			if obj.cadena == nil {
				obj.cadena = &strings.Builder{}
			}
			obj.cadena.WriteString(subcadenaDe(vals[0], vals[1], vals[2]))
			return obj, true, nil
		}
	case "indexOf":
		// Java busca puntos de código, devuelve índice UTF-16; el inicio negativo se acota a cero.
		if es("Ljava/lang/String;") && ((proto == "(I)I" && len(vals) == 1) || (proto == "(II)I" && len(vals) == 2)) {
			texto, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("indexOf sobre valor no String")
			}
			codigo, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if codigo < 0 || codigo > 0x10ffff {
				return int32(-1), true, nil
			}
			inicio := int32(0)
			if len(vals) == 2 {
				inicio, err = aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
			}
			if inicio < 0 {
				inicio = 0
			}
			unidades := unidadesDeCadena(texto)
			if codigo < 0x10000 {
				for i := int(inicio); i < len(unidades); i++ {
					if unidades[i] == uint16(codigo) {
						return int32(i), true, nil
					}
				}
			} else {
				resto := uint32(codigo) - 0x10000
				alta := uint16(0xd800 + (resto >> 10))
				baja := uint16(0xdc00 + (resto & 0x3ff))
				for i := int(inicio); i+1 < len(unidades); i++ {
					if unidades[i] == alta && unidades[i+1] == baja {
						return int32(i), true, nil
					}
				}
			}
			return int32(-1), true, nil
		}

		// Las sobrecargas de String.indexOf(String) buscan en unidades de 16 bits, como el índice
		// que la propia cadena cuenta; la variante con fromIndex parte de su posición acotada.
		firmaIndexOf := proto == "(Ljava/lang/String;)I" && len(vals) == 1 ||
			proto == "(Ljava/lang/String;I)I" && len(vals) == 2
		if firmaIndexOf && es("Ljava/lang/String;", "Ljava/lang/CharSequence;") {
			s, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("indexOf sobre un receptor que no es una cadena")
			}
			if vals[0] == nil || vals[0] == int32(0) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
			}
			desde := int32(0)
			if len(vals) == 2 {
				var err error
				desde, err = aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
			}
			unidades := unidadesDeCadena(s)
			aguja := unidadesDeCadena(textoDe(vals[0]))
			inicio := int(desde)
			if inicio < 0 {
				inicio = 0
			}
			if inicio > len(unidades) {
				inicio = len(unidades)
			}
			for i := inicio; i+len(aguja) <= len(unidades); i++ {
				iguales := true
				for j, u := range aguja {
					if unidades[i+j] != u {
						iguales = false
						break
					}
				}
				if iguales {
					return int32(i), true, nil
				}
			}
			return int32(-1), true, nil
		}
	case "lastIndexOf":
		// String.lastIndexOf(String[, int]) busca hacia atrás por unidades UTF-16; el límite
		// fromIndex es la posición inicial máxima, no un offset de bytes. La búsqueda del punto
		// y la extensión de ApkShare usan estas sobrecargas además de lastIndexOf(int).
		firmaLastIndexOfString := proto == "(Ljava/lang/String;)I" && len(vals) == 1 ||
			proto == "(Ljava/lang/String;I)I" && len(vals) == 2
		if firmaLastIndexOfString && es("Ljava/lang/String;", "Ljava/lang/CharSequence;") {
			s, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("lastIndexOf sobre un receptor que no es una cadena")
			}
			if vals[0] == nil || vals[0] == int32(0) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
			}
			aguja, ok := cadenaDe(vals[0])
			if !ok {
				return nil, true, fmt.Errorf("lastIndexOf recibió una aguja que no es una cadena")
			}
			unidades, buscadas := unidadesDeCadena(s), unidadesDeCadena(aguja)
			from := len(unidades)
			if len(vals) == 2 {
				indice, err := aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
				from = int(indice)
			}
			inicio := len(unidades) - len(buscadas)
			if from < inicio {
				inicio = from
			}
			for i := inicio; i >= 0; i-- {
				iguales := true
				for j, unidad := range buscadas {
					if unidades[i+j] != unidad {
						iguales = false
						break
					}
				}
				if iguales {
					return int32(i), true, nil
				}
			}
			return int32(-1), true, nil
		}
		// `String.lastIndexOf(I)` cuenta unidades de 16 bits y devuelve la última igual al código,
		// o -1 si no aparece. El gestor recorta la extensión del fichero con él: devolver el cero
		// le hacía ver «eeme.txt» donde está «txt». El receptor es la cadena real del intérprete,
		// leída con `cadenaDe`, no un índice supuesto.
		if len(vals) == 1 && es("Ljava/lang/String;", "Ljava/lang/CharSequence;") {
			s, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("lastIndexOf sobre un receptor que no es una cadena")
			}
			codigo, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			unidades := unidadesDeCadena(s)
			if codigo < 0 || codigo > 0x10ffff {
				return int32(-1), true, nil
			}
			if codigo < 0x10000 {
				for i := len(unidades) - 1; i >= 0; i-- {
					if unidades[i] == uint16(codigo) {
						return int32(i), true, nil
					}
				}
				return int32(-1), true, nil
			}
			// un punto de código suplementario se busca como el JDK: el par de sustitutos y la
			// posición de la unidad alta, aunque el código dado no esté en la cadena.
			resto := uint32(codigo) - 0x10000
			alta := uint16(0xd800 + (resto >> 10))
			baja := uint16(0xdc00 + (resto & 0x3ff))
			for i := len(unidades) - 2; i >= 0; i-- {
				if unidades[i] == alta && unidades[i+1] == baja {
					return int32(i), true, nil
				}
			}
			return int32(-1), true, nil
		}
	case "getStringArray":
		if len(vals) == 1 && proto == "(I)[Ljava/lang/String;" && esRecursosSinteticos(obj) {
			tabla := tablaDeRecursosSinteticos(obj)
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if tabla != nil {
				bl, e, ok := tabla.entradaDeIdLocalizada(uint32(id))
				if !ok || e.ausente {
					bl, e, ok = tabla.entradaDeId(uint32(id))
				}
				if ok && !e.ausente && e.compleja && bl.nombre == "array" && len(e.crudo)%12 == 0 {
					datos := make([]any, 0, len(e.crudo)/12)
					for i := 0; i < len(e.crudo); i += 12 {
						tipo := e.crudo[i+7]
						dato := u32re(e.crudo, i+8)
						var texto string
						var encontrado bool
						switch tipo {
						case tipoCadena:
							if int(dato) < len(tabla.global.cadenas) {
								texto = tabla.global.cadenas[dato]
								encontrado = true
							}
						case tipoReferencia:
							texto, encontrado = m.textoDeReferencia(dato, map[uint32]bool{}, 0)
						}
						if !encontrado {
							return nil, true, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "array %x: valor %d no es una cadena resuelta", uint32(id), i/12)
						}
						datos = append(datos, cadenaObjeto(texto))
					}
					return &arregloDalvik{tipo: "[Ljava/lang/String;", datos: datos}, true, nil
				}
			}
			return nil, true, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "array %x no encontrado", uint32(id))
		}
	case "getString":
		// `Resources.getString(id)` lee la tabla enlazada al objeto sintético; un id que no esté en
		// ella devuelve el cero con aviso, en vez de inventar un texto.
		if len(vals) == 1 && esRecursosSinteticos(obj) {
			if v, ok := valorDeRecursosSinteticos(obj, vals[0]); ok && v.tipo == tipoCadena &&
				int(v.datos) < len(tablaDeRecursosSinteticos(obj).global.cadenas) {
				return cadenaObjeto(tablaDeRecursosSinteticos(obj).global.cadenas[v.datos]), true, nil
			}
			m.avisa("recursos-sinteticos: getString(%s) no está en la tabla del APK; se devuelve el cero",
				textoDe(vals[0]))
			return nil, true, nil
		}
		if len(vals) >= 1 && len(vals) <= 2 && obj != nil && es("Landroid/os/Bundle;") {
			valor, existe := obj.bundle[textoDe(vals[0])]
			if !existe && len(vals) == 2 {
				valor = vals[1]
			}
			if valor == nil {
				return nil, true, nil
			}
			return cadenaObjeto(textoDe(valor)), true, nil
		}
		// getString(clave, porDefecto) del Bundle o del SharedPreferences devuelve el texto guardado,
		// y getString(clave) devuelve null si no está, como el framework
		if len(vals) == 2 && esAlmacenDeEstado(obj) {
			if v, ok := m.valorDeEstado(obj, textoDe(vals[0])); ok {
				return cadenaObjeto(textoDe(v)), true, nil
			}
			if vals[1] == nil {
				return nil, true, nil
			}
			return cadenaObjeto(textoDe(vals[1])), true, nil
		}
		if len(vals) == 1 && esAlmacenDeEstado(obj) {
			if v, ok := m.valorDeEstado(obj, textoDe(vals[0])); ok {
				return cadenaObjeto(textoDe(v)), true, nil
			}
			return nil, true, nil
		}
		// `getString(R.string.x)` lo resuelve la actividad contra la tabla. El dueño del invoke es
		// la clase de la actividad (el emisor no escribe `android/content/Context;`), así que se
		// reconoce por el receptor y no por el nombre de la clase.
		if len(vals) == 1 && obj != nil && obj == m.actividad {
			texto, ok := m.textoDeId(vals[0])
			if !ok {
				return nil, true, fmt.Errorf("getString(%s): la tabla no resuelve ese id como una cadena",
					textoDe(vals[0]))
			}
			return &objetoDalvik{clase: "Ljava/lang/String;", campos: map[string]any{},
				texto: texto}, true, nil
		}
		if len(vals) > 1 && obj != nil && obj == m.actividad {
			// con argumentos es formato (`getString(id, args)`), y el formato de cadenas no está
			// en el subconjunto: se dice por su nombre en vez de devolver el texto sin sustituir
			return m.rechaza(candidatos, nombre, proto, "el formato de cadenas de getString no está en el subconjunto",
				"Ljava/lang/String;")
		}
	case "getId":
		if len(vals) == 0 && obj != nil {
			return int32(obj.id), true, nil
		}
	case "setTag":
		if len(vals) == 1 && obj != nil && esVista() {
			obj.tag = vals[0]
			return nil, true, nil
		}
		if len(vals) == 2 && obj != nil && esVista() && proto == "(ILjava/lang/Object;)V" {
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if obj.tags == nil {
				obj.tags = map[int32]any{}
			}
			obj.tags[id] = vals[1]
			return nil, true, nil
		}
	case "getTag":
		// la etiqueta puede no estar puesta y entonces el framework devuelve null: aquí también,
		// porque encadenar `getTag().toString()` sin mirarla revienta igual en el aparato
		if len(vals) == 0 && obj != nil && esVista() {
			return obj.tag, true, nil
		}
		if len(vals) == 1 && obj != nil && esVista() && proto == "(I)Ljava/lang/Object;" {
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return obj.tags[id], true, nil
		}
	case "getEditableText":
		// EditText.getEditableText() devuelve un Editable; aquí se emula como el texto plano de la
		// vista, que es lo único que una app usa de él (`toString`, `length`, `charAt`). Los tramos y
		// los spans siguen fuera del subconjunto: no hay nada que medir en ellos y no se finge.
		if len(vals) == 0 && obj != nil && esVista() {
			return &objetoDalvik{clase: "Ljava/lang/String;", campos: map[string]any{},
				texto: obj.texto}, true, nil
		}
	case "fromHtml":
		if es("Landroid/text/Html;") {
			return m.rechaza(candidatos, nombre, proto,
				"el formato con Html no está en el subconjunto: solo se emula texto plano",
				"Landroid/text/Spanned;")
		}
	case "forName":
		// `Class.forName` se resuelve contra la tabla de tipos del dex ya cargado: si el nombre
		// binario está escrito en él, se devuelve el mismo Class sintético que guarda `getClass`
		// (nunca nulo). Si no está, se lanza ClassNotFoundException para que el catch del propio
		// dex continúe, en vez de dejar un nulo que reventaba después al hacer el cast a
		// `Class<out GeneratedAdapter>`. Es fail-closed: no se carga código de fuera ni se
		// fabrica un adaptador que el APK no trae.
		if len(vals) == 1 && es("Ljava/lang/Class;") {
			nombreClase := textoDe(vals[0])
			descriptor := descriptorDeNombreBinario(nombreClase)
			if descriptor != "" && m.claseCargableD17(descriptor) {
				return m.clasePrimitiva(descriptor), true, nil
			}
			m.avisa("forName(%s): el nombre no está en la tabla de tipos del dex; se lanza ClassNotFoundException",
				nombreClase)
			return nil, true, nuevaExcepcion("Ljava/lang/ClassNotFoundException;", "%s", nombreClase)
		}
	case "loadClass":
		// `Class.getClassLoader().loadClass(name)` is used by the real
		// `LocalLifecycleOwnerKt.<clinit>` in the Compose Navigation fixture to bridge two
		// versions of `LocalLifecycleOwner`. Resolve only names already present in the APK DEX;
		// unknown names retain ClassLoader's checked failure instead of becoming a null Class.
		if obj != nil && es("Ljava/lang/ClassLoader;") &&
			((len(vals) == 1 && proto == "(Ljava/lang/String;)Ljava/lang/Class;") ||
				(len(vals) == 2 && proto == "(Ljava/lang/String;Z)Ljava/lang/Class;")) {
			nombreClase := textoDe(vals[0])
			descriptor := descriptorDeNombreBinario(nombreClase)
			if descriptor != "" && m.claseCargableD17(descriptor) {
				return m.clasePrimitiva(descriptor), true, nil
			}
			m.avisa("ClassLoader.loadClass(%s): el nombre no está en la tabla de tipos del dex; se lanza ClassNotFoundException",
				nombreClase)
			return nil, true, nuevaExcepcion("Ljava/lang/ClassNotFoundException;", "%s", nombreClase)
		}
	case "doPrivileged":
		if es("Ljava/security/AccessController;") && proto == "(Ljava/security/PrivilegedAction;)Ljava/lang/Object;" && len(vals) == 1 {
			accion, _ := vals[0].(*objetoDalvik)
			if accion == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "PrivilegedAction nula")
			}
			clase := accion.clase
			if accion.claseConcreta != "" {
				clase = accion.claseConcreta
			}
			met := m.buscaMetodo(clase, "run", "()Ljava/lang/Object;")
			if met == nil || met.item == nil {
				return m.rechaza(candidatos, nombre, proto, "PrivilegedAction sin cuerpo DEX ejecutable", "Ljava/lang/Object;")
			}
			// Solo ejecuta el callback invitado; no eleva permisos ni modifica la política del host.
			valor, err := m.ejecutaCuerpo(clase, met, []any{accion}, []string{clase})
			return valor, true, err
		}
	case "numberOfTrailingZeros", "numberOfLeadingZeros":
		if len(vals) == 1 && es("Ljava/lang/Long;") && proto == "(J)I" {
			v, err := aInt64(vals[0])
			if err != nil {
				return nil, true, err
			}
			if nombre == "numberOfTrailingZeros" {
				return int32(bits.TrailingZeros64(uint64(v))), true, nil
			}
			return int32(bits.LeadingZeros64(uint64(v))), true, nil
		}
		if len(vals) == 1 && es("Ljava/lang/Integer;") && proto == "(I)I" {
			v, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if nombre == "numberOfTrailingZeros" {
				return int32(bits.TrailingZeros32(uint32(v))), true, nil
			}
			return int32(bits.LeadingZeros32(uint32(v))), true, nil
		}
	case "getClassLoader":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") && claseDeLiteral(obj) != "" {
			return m.classLoaderSintetico(), true, nil
		}
	case "newInstance":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") && proto == "()Ljava/lang/Object;" {
			descriptor := claseDeLiteral(obj)
			clase := (*claseDalvik)(nil)
			if m.prog != nil {
				clase = m.prog.clases[descriptor]
			}
			if clase != nil {
				if clase.acceso&0x0001 == 0 || clase.acceso&(0x0200|0x0400) != 0 {
					return nil, true, nuevaExcepcion("Ljava/lang/InstantiationException;",
						"class %s is not instantiable", claseCorta(descriptor))
				}
				constructor := clase.metodos["<init>()V"]
				if constructor == nil || constructor.item == nil || constructor.acceso&0x0001 == 0 {
					return nil, true, nuevaExcepcion("Ljava/lang/InstantiationException;",
						"class %s has no public zero-argument constructor", claseCorta(descriptor))
				}
				if err := m.inicializaProveedorConJerarquia(clase); err != nil {
					return nil, true, m.errorDeInicializador(err)
				}
				instancia := &objetoDalvik{clase: descriptor, campos: map[string]any{}}
				if _, err := m.ejecutaCuerpo(descriptor, constructor, []any{instancia}, []string{descriptor}); err != nil {
					return nil, true, err
				}
				return instancia, true, nil
			}
		}
		return m.rechaza(candidatos, nombre, proto,
			"solo se instancia por reflexión una clase pública del dex con constructor público ()V",
			"Ljava/lang/Object;")
	case "getDeclaredMethods":
		// `Class.getDeclaredMethods` se atiende para el observador de Lifecycle (ClassesInfoCache),
		// que pregunta por los métodos de una clase y espera un arreglo; con el cero del tipo
		// reventaba después en `array-length` tanto en Godot como en NewPipe y F-Droid. Se devuelve
		// un arreglo vacío tipado —aproximación explícita, sin fabricar ningún `Method`— y el
		// observador termina sin crear un adaptador. La frontera conserva las dos mitades que se
		// habían escrito por separado: el prototipo `()[Ljava/lang/reflect/Method;` de la reflexión
		// genérica, y la restricción de no tocar clases de la app con `class_def` en el dex. Solo
		// pasan las clases sintéticas sin `class_def` y las del framework (`android`/`androidx`),
		// cuyo observador ya modela `getObserverConstructorType` sin ejecutar el cuerpo del dex.
		// Las clases de la app con `class_def` caen al camino de la reflexión rechazada, para no
		// ocultar sus callbacks reales. Un receptor nulo corta antes, en `invoca`.
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "()[Ljava/lang/reflect/Method;" {
			descriptor := claseDeLiteral(obj)
			if descriptor != "" && m.prog != nil {
				sinDef := m.prog.clases[descriptor] == nil
				delFramework := strings.HasPrefix(descriptor, "Landroid/") ||
					strings.HasPrefix(descriptor, "Landroidx/")
				if sinDef || delFramework {
					m.avisaAproximacionApi(candidatos, nombre, proto, "reflexion-sin-runtime",
						"getDeclaredMethods(%s): la vista previa no tiene reflexión; se devuelve un arreglo vacío no nulo de Method (aproximación)",
						descriptor)
					return &arregloDalvik{tipo: "[Ljava/lang/reflect/Method;", datos: []any{}}, true, nil
				}
			}
		}
	case "getField":
		// Kotlin's Android PlatformImplementations reads Build.VERSION.SDK_INT reflectively
		// before choosing its Java 7 exception support. Use the same SDK value as direct static
		// field reads and represent only that public framework field.
		if len(vals) == 1 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "(Ljava/lang/String;)Ljava/lang/reflect/Field;" &&
			claseDeLiteral(obj) == "Landroid/os/Build$VERSION;" && textoDe(vals[0]) == "SDK_INT" {
			return &objetoDalvik{clase: "Ljava/lang/reflect/Field;", campos: map[string]any{
				"reflection.field.owner": "Landroid/os/Build$VERSION;",
				"reflection.field.name":  "SDK_INT",
			}}, true, nil
		}
	case "getDeclaredField":
		if len(vals) == 1 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "(Ljava/lang/String;)Ljava/lang/reflect/Field;" {
			owner, name := claseDeLiteral(obj), textoDe(vals[0])
			if campo, ok := m.campoDeclaradoParaReflexion(owner, name); ok {
				return &objetoDalvik{clase: "Ljava/lang/reflect/Field;", campos: map[string]any{
					"reflection.field.owner":  owner,
					"reflection.field.name":   name,
					"reflection.field.type":   campo.referencia.typeOf,
					"reflection.field.static": campo.estatico,
				}}, true, nil
			}
			if m.prog != nil && m.prog.clases[owner] != nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NoSuchFieldException;", "%s.%s", owner, name)
			}
		}
		// AppCompat busca el campo privado mFactory2 de LayoutInflater en Android anterior a 21 y
		// lo escribe para conservar su Factory2. Este único campo se representa en el mismo objeto
		// LayoutInflater del modelo; no se inventa reflexión para clases o campos ajenos.
		if len(vals) == 1 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "(Ljava/lang/String;)Ljava/lang/reflect/Field;" &&
			claseDeLiteral(obj) == "Landroid/view/LayoutInflater;" && textoDe(vals[0]) == "mFactory2" {
			return &objetoDalvik{clase: "Ljava/lang/reflect/Field;", campos: map[string]any{
				"reflection.field.owner": "Landroid/view/LayoutInflater;",
				"reflection.field.name":  "mFactory2",
			}}, true, nil
		}
	case "setAccessible":
		if len(vals) == 1 && obj != nil && es("Ljava/lang/reflect/Field;") &&
			proto == "(Z)V" && obj.campos["reflection.field.owner"] != nil &&
			obj.campos["reflection.field.name"] != nil {
			return nil, true, nil
		}
	case "setInt":
		if len(vals) == 2 && obj != nil && es("Ljava/lang/reflect/Field;") &&
			proto == "(Ljava/lang/Object;I)V" {
			owner, _ := obj.campos["reflection.field.owner"].(string)
			name, _ := obj.campos["reflection.field.name"].(string)
			if campo, ok := m.campoDeclaradoParaReflexion(owner, name); ok && campo.referencia.typeOf == "I" {
				receptor, receptorEsObjeto := vals[0].(*objetoDalvik)
				if !receptorEsObjeto || receptor == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;",
						"Cannot write field %s on null", name)
				}
				claseReceptora := receptor.claseConcreta
				if claseReceptora == "" {
					claseReceptora = receptor.clase
				}
				if claseReceptora != owner && !implementaInterfazDex(m.prog, claseReceptora, owner) {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
						"object %s is not an instance of %s", claseCorta(claseReceptora), claseCorta(owner))
				}
				valor, err := aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
				if receptor.campos == nil {
					receptor.campos = map[string]any{}
				}
				receptor.campos[claveCampo(campo.referencia)] = valor
				return nil, true, nil
			}
		}
	case "set":
		if len(vals) == 2 && obj != nil && es("Ljava/lang/reflect/Field;") &&
			proto == "(Ljava/lang/Object;Ljava/lang/Object;)V" &&
			obj.campos["reflection.field.owner"] == "Landroid/view/LayoutInflater;" &&
			obj.campos["reflection.field.name"] == "mFactory2" {
			inflater, ok := vals[0].(*objetoDalvik)
			if !ok || inflater == nil || !strings.HasSuffix(inflater.clase, "Landroid/view/LayoutInflater;") {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
					"Field mFactory2 requires a LayoutInflater receiver")
			}
			if inflater.campos == nil {
				inflater.campos = map[string]any{}
			}
			inflater.campos["layoutInflater.mFactory2"] = vals[1]
			return nil, true, nil
		}
		if len(vals) == 2 && obj != nil && es("Ljava/lang/reflect/Field;") &&
			proto == "(Ljava/lang/Object;Ljava/lang/Object;)V" {
			owner, _ := obj.campos["reflection.field.owner"].(string)
			name, _ := obj.campos["reflection.field.name"].(string)
			if campo, ok := m.campoDeclaradoParaReflexion(owner, name); ok {
				var valor any
				if strings.HasPrefix(campo.referencia.typeOf, "L") || strings.HasPrefix(campo.referencia.typeOf, "[") {
					valor = vals[1]
					if valor == int32(0) {
						valor = nil
					}
				} else {
					var err error
					valor, err = desempaquetaValorReflexivo(campo.referencia.typeOf, vals[1])
					if err != nil {
						return nil, true, err
					}
				}
				if campo.estatico {
					clase := m.prog.clases[owner]
					if clase == nil {
						return nil, true, nuevaExcepcion("Ljava/lang/NoClassDefFoundError;", "%s", owner)
					}
					if err := m.inicializaParaAccesoEstatico(clase); err != nil {
						return nil, true, err
					}
					clase.estaticos[claveCampo(campo.referencia)] = valor
				} else {
					receptor, esObjeto := vals[0].(*objetoDalvik)
					if !esObjeto || receptor == nil {
						return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;",
							"Cannot write field %s on null", name)
					}
					claseReceptora := receptor.claseConcreta
					if claseReceptora == "" {
						claseReceptora = receptor.clase
					}
					if claseReceptora != owner && !implementaInterfazDex(m.prog, claseReceptora, owner) {
						return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
							"object %s is not an instance of %s", claseCorta(claseReceptora), claseCorta(owner))
					}
					if receptor.campos == nil {
						receptor.campos = map[string]any{}
					}
					receptor.campos[claveCampo(campo.referencia)] = valor
				}
				return nil, true, nil
			}
		}
	case "getAnnotation", "getDeclaredAnnotation", "isAnnotationPresent":
		// La reflexión de Class sobre una anotación de clase runtime se resuelve desde el
		// annotations_directory_item del dex cargado. No se ejecuta código reflectivo ni se fabrican
		// anotaciones que el APK no incluyó.
		if len(vals) == 1 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "(Ljava/lang/Class;)Ljava/lang/annotation/Annotation;" &&
			(nombre == "getAnnotation" || nombre == "getDeclaredAnnotation") {
			classDescriptor := claseDeLiteral(obj)
			annotationDescriptor := claseDeLiteral(vals[0])
			if classDescriptor != "" && annotationDescriptor != "" {
				annotation, found, err := m.classRuntimeAnnotation(classDescriptor, annotationDescriptor)
				if err != nil {
					return nil, true, fmt.Errorf("Class.%s(%s): %w", nombre, annotationDescriptor, err)
				}
				if !found {
					return nil, true, nil
				}
				return m.objetoDeAnotacion(annotation), true, nil
			}
		}
		if len(vals) == 1 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "(Ljava/lang/Class;)Z" && nombre == "isAnnotationPresent" {
			classDescriptor := claseDeLiteral(obj)
			annotationDescriptor := claseDeLiteral(vals[0])
			if classDescriptor != "" && annotationDescriptor != "" {
				_, found, err := m.classRuntimeAnnotation(classDescriptor, annotationDescriptor)
				if err != nil {
					return nil, true, fmt.Errorf("Class.isAnnotationPresent(%s): %w", annotationDescriptor, err)
				}
				return boolAInt(found), true, nil
			}
		}
	case "getMethod", "getDeclaredMethod":
		// AndroidX Lifecycle Compose busca esta API con reflexión para compatibilidad entre
		// versiones del artefacto. Se resuelve el método público real dentro del DEX y se entrega
		// un handle que luego puede leer anotaciones runtime e invocar su cuerpo. Esto no enumera
		// miembros externos ni abre reflexión arbitraria sobre clases del framework.
		if len(vals) == 2 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "(Ljava/lang/String;[Ljava/lang/Class;)Ljava/lang/reflect/Method;" {
			descriptor := claseDeLiteral(obj)
			nombreMetodo := textoDe(vals[0])
			parametros, ok := vals[1].(*arregloDalvik)
			if esNuloDalvikRef(vals[1]) {
				parametros = &arregloDalvik{tipo: "[Ljava/lang/Class;"}
				ok = true
			}
			if descriptor != "" && ok && parametros != nil {
				tipos := make([]string, len(parametros.datos))
				validos := true
				for i, parametro := range parametros.datos {
					tipo, ok := parametro.(*objetoDalvik)
					if !ok || tipo == nil || tipo.clase != "Ljava/lang/Class;" {
						validos = false
						break
					}
					tipos[i] = claseDeLiteral(tipo)
				}
				prefijo := "(" + strings.Join(tipos, "") + ")"
				if validos {
					for _, candidato := range m.jerarquiaDelDex(descriptor) {
						if nombre == "getDeclaredMethod" && candidato != descriptor {
							break
						}
						clase := m.prog.clases[candidato]
						if clase == nil {
							continue
						}
						for _, metodo := range clase.metodos {
							if metodo == nil || metodo.nombre != nombreMetodo ||
								!strings.HasPrefix(metodo.proto, prefijo) ||
								(metodo.acceso&0x0001 == 0 && nombre == "getMethod") {
								continue
							}
							return &objetoDalvik{clase: "Ljava/lang/reflect/Method;", campos: map[string]any{
								"reflection.method.owner":  candidato,
								"reflection.method.name":   metodo.nombre,
								"reflection.method.proto":  metodo.proto,
								"reflection.method.params": tipos,
								"reflection.method.static": metodo.acceso&0x0008 != 0,
							}}, true, nil
						}
					}
				}
				return nil, true, nuevaExcepcion("Ljava/lang/NoSuchMethodException;", "%s.%s%s",
					claseCorta(descriptor), nombreMetodo, prefijo)
			}
		}
		if esReflexion(candidatos) {
			return m.rechaza(candidatos, nombre, proto,
				"la reflexión no está en el subconjunto", "")
		}
	case "setView", "setCancelable":
		// los dos devuelven el propio builder en el framework: sin esto, la cadena
		// `builder.setView(...).setCancelable(...).create().show()` recibía el cero y la app se
		// paraba. La vista del `setView` se guarda y `setCancelable` solo se acepta: ni una ni otra
		// cambian el título, el mensaje o los botones que publica el modelo.
		if len(vals) == 1 && obj != nil && es("Landroid/app/AlertDialog$Builder;") {
			if nombre == "setView" {
				obj.campos["dialogo.vista"] = vals[0]
			}
			return obj, true, nil
		}
		// `Dialog.setCancelable(boolean)` es void y se llama sobre el diálogo ya creado, no sobre
		// el builder: se acepta sin devolver el receptor.
		if nombre == "setCancelable" && len(vals) == 1 && obj != nil && es("Landroid/app/Dialog;") {
			return nil, true, nil
		}
	case "setOnCancelListener":
		// el oyente de cancelación se guarda en el diálogo: el modelo no tiene cancelación
		// externa, pero la app necesita que la llamada exista y devuelva void.
		if len(vals) == 1 && obj != nil && es("Landroid/app/Dialog;") {
			obj.campos["dialogo.oyenteCancelacion"] = vals[0]
			return nil, true, nil
		}
	case "setTitle", "setMessage":
		// el título y el mensaje de un `AlertDialog.Builder`: se guardan para publicarlos como capa.
		// El `setTitle` de la actividad sigue siendo otro: lo distingue la clase del receptor.
		if nombre == "setTitle" && len(vals) == 1 && obj != nil && es("Landroid/view/MenuItem;") {
			// `MenuItem.setTitle(CharSequence | int res)`: el texto del ítem, que es lo que se ve en
			// el desplegable y lo que publica el modelo
			obj.itemTitulo = m.textoDeArgumento(vals[0])
			return obj, true, nil
		}
		if len(vals) == 1 && obj != nil && es("Landroid/app/AlertDialog$Builder;") {
			clave := campoDialogoTitulo
			if nombre == "setMessage" {
				clave = campoDialogoMensaje
			}
			obj.campos[clave] = m.textoDeArgumento(vals[0])
			return obj, true, nil
		}
		// el título del Dialog ya creado se guarda en el mismo campo que el del builder; devuelve
		// void, a diferencia de la cadena fluida del builder.
		if nombre == "setTitle" && len(vals) == 1 && obj != nil && es("Landroid/app/Dialog;") {
			obj.campos[campoDialogoTitulo] = m.textoDeArgumento(vals[0])
			return nil, true, nil
		}
		if nombre == "setTitle" && len(vals) == 1 && es("Landroid/app/Activity;") {
			m.captura("Activity.setTitle", obj, textoDe(vals[0]))
			return nil, true, nil
		}
	case "setPositiveButton", "setNegativeButton", "setNeutralButton":
		// el texto y el `DialogInterface.OnClickListener` de cada botón; el builder se devuelve a sí
		// mismo para que la cadena de `setTitle().setMessage().show()` siga viva
		if len(vals) == 2 && obj != nil && es("Landroid/app/AlertDialog$Builder;") {
			tipo := tipoDeBotonDialogo[nombre]
			obj.campos[campoBotonDialogo(tipo, "texto")] = m.textoDeArgumento(vals[0])
			obj.campos[campoBotonDialogo(tipo, "oyente")] = vals[1]
			return obj, true, nil
		}
	case "create":
		// android.util.Pair.create conserva ambos valores en los campos públicos `first` y `second`.
		// Termux usa estos pares para retener las rutas de sus ligas simbólicas de bootstrap; si la
		// fábrica devolvía null, el instalador abortaba antes de promover usr-staging a usr.
		if len(vals) == 2 && proto == "(Ljava/lang/Object;Ljava/lang/Object;)Landroid/util/Pair;" &&
			es("Landroid/util/Pair;") {
			return &objetoDalvik{clase: "Landroid/util/Pair;", campos: map[string]any{
				"Landroid/util/Pair;.first":  vals[0],
				"Landroid/util/Pair;.second": vals[1],
			}}, true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/app/AlertDialog$Builder;") {
			return creaDialogo(obj), true, nil
		}
		// `SavedStateRegistryController$Companion.create(owner)` es la fábrica de Kotlin que
		// ComponentActivity usa en su constructor. Sin este stub devolvía el cero y la actividad
		// seguía con un controlador nulo hasta reventar al registrar su observador (medido en
		// libre memory game). El owner se guarda para que el controlador pueda devolverlo. Kotlin
		// emite el `create` del Companion como estático, así que NO se exige receptor: se decide
		// por la clase declarada en el invoke, que `candidatos` siempre trae.
		if len(vals) == 1 &&
			es("Landroidx/savedstate/SavedStateRegistryController$Companion;") {
			const claseControlador = "Landroidx/savedstate/SavedStateRegistryController;"
			controlador := &objetoDalvik{clase: claseControlador, campos: map[string]any{}}
			if m.initSavedStateConDex(claseControlador, controlador, vals[0], 0) {
				m.avisaAproximacionApi(candidatos, nombre, proto, "savedstate-controlador-inicializado",
					"SavedStateRegistryController.create: se ejecutó el <init> del dex sobre el controlador (aproximación)")
			} else {
				m.avisaAproximacionApi(candidatos, nombre, proto, "savedstate-controlador-sintetico",
					"SavedStateRegistryController.create: el dex no trae <init> del controlador; se devuelve el controlador del stub (aproximación)")
			}
			// el campo histórico se conserva para las pruebas y para quien aún lo lee; el dex
			// escribe además sus campos `owner` y `savedStateRegistry`.
			controlador.campos["savedstate.owner"] = vals[0]
			return controlador, true, nil
		}
	case "show":
		// `ProgressDialog.show(Context, title, message, indeterminate, cancelable)` entrega un
		// Dialog real que el llamador cierra en el finally. Mantenerlo como null rompe, por ejemplo,
		// el instalador de Termux después de extraer su bootstrap y ocultaba el error real de la tarea.
		if obj == nil && len(vals) == 5 &&
			es("Landroid/app/ProgressDialog;") &&
			proto == "(Landroid/content/Context;Ljava/lang/CharSequence;Ljava/lang/CharSequence;ZZ)Landroid/app/ProgressDialog;" {
			dialogo := &objetoDalvik{clase: "Landroid/app/ProgressDialog;", campos: map[string]any{
				campoDialogoTitulo:   m.textoDeArgumento(vals[1]),
				campoDialogoMensaje:  m.textoDeArgumento(vals[2]),
				"dialogo.mostrado":   true,
				"dialogo.cancelable": boolDe(vals[4]),
			}}
			m.apilaDialogo(dialogo)
			return dialogo, true, nil
		}
		// `show()` sobre el builder crea el diálogo y lo pone delante; sobre un Toast deja su línea
		// de consola y el aviso efímero; sobre un Snackbar publica su texto del mismo modo; sobre
		// un diálogo ya creado solo lo apila.
		if obj != nil && strings.HasSuffix(obj.clase, "Lcom/google/android/material/snackbar/Snackbar;") {
			texto := ""
			if s, ok := obj.campos["snackbar.texto"].(string); ok {
				texto = s
			}
			m.anotaConsola("Snackbar", texto)
			m.snackbar = texto
			return nil, true, nil
		}
		if obj != nil && es("Landroid/widget/Toast;") {
			texto := ""
			if s, ok := obj.campos["toast.texto"].(string); ok {
				texto = s
			}
			m.anotaConsola("Toast", texto)
			m.toast = texto
			return nil, true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/app/AlertDialog$Builder;") {
			d := creaDialogo(obj)
			m.apilaDialogo(d)
			return d, true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/app/AlertDialog;", "Landroid/app/Dialog;") {
			m.apilaDialogo(obj)
			return nil, true, nil
		}
	case "dismiss", "cancel", "hide":
		if nombre == "cancel" && len(vals) == 1 && obj != nil &&
			obj.clase == "Landroid/app/NotificationManager;" &&
			obj.campos[markerInerteNotificaciones] != nil && proto == "(I)V" {
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if entradas, ok := obj.campos["notification.manager.entries"].(map[int32]any); ok {
				delete(entradas, id)
			}
			return nil, true, nil
		}
		// `hide` deja el diálogo vivo en el framework, pero en el modelo no hay diferencia visible
		// entre ocultarlo y cerrarlo: los dos lo quitan de la capa que se pinta.
		if len(vals) == 0 && obj != nil && es("Landroid/app/AlertDialog;", "Landroid/app/Dialog;", "Landroid/app/ProgressDialog;") {
			m.cierraDialogo(obj)
			return nil, true, nil
		}
	case "isShowing":
		if len(vals) == 0 && obj != nil && es("Landroid/app/AlertDialog;", "Landroid/app/Dialog;", "Landroid/app/ProgressDialog;") {
			return boolAInt(m.dialogoAbierto(obj)), true, nil
		}
	case "make":
		// `Snackbar.make(View, CharSequence | int, int)`: igual que `Toast.makeText`, guarda el
		// texto —también el que viene de un id de `resources.arsc`— para que `show()` lo publique.
		// La duración no cambia lo que se mide y la vista no hace falta para el texto.
		if len(vals) == 3 && es("Lcom/google/android/material/snackbar/Snackbar;") {
			s := &objetoDalvik{clase: "Lcom/google/android/material/snackbar/Snackbar;", campos: map[string]any{}}
			s.campos["snackbar.texto"] = m.textoDeArgumento(vals[1])
			return s, true, nil
		}
	case "makeText":
		// `Toast.makeText(Context, CharSequence | int, int)`: se guarda el texto en el Toast y su
		// `show()` lo publica; la duración no cambia lo que se mide
		if len(vals) == 3 && es("Landroid/widget/Toast;") {
			t := &objetoDalvik{clase: "Landroid/widget/Toast;", campos: map[string]any{}}
			t.campos["toast.texto"] = m.textoDeArgumento(vals[1])
			return t, true, nil
		}
	case "getTargetException":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/reflect/InvocationTargetException;") {
			return obj.campos["Ljava/lang/Throwable;.cause"], true, nil
		}
	case "getCause":
		if len(vals) == 0 && esThrowableObj() {
			return obj.campos["Ljava/lang/Throwable;.cause"], true, nil
		}
	case "getMessage", "getLocalizedMessage":
		if len(vals) == 0 && esThrowableObj() {
			return obj.mensajeExcepcion, true, nil
		}
	case "printStackTrace":
		if len(vals) == 0 && esThrowableObj() {
			return nil, true, nil
		}
	case "getStackTrace":
		if len(vals) == 0 && obj != nil {
			if es("Ljava/lang/Thread;") {
				if obj != m.hiloPrincipalSintetico() {
					return &arregloDalvik{tipo: "[Ljava/lang/StackTraceElement;", datos: []any{}}, true, nil
				}
				return m.capturaTrazaDalvik(true), true, nil
			}
			if esThrowableObj() {
				if tr, ok := obj.campos["throwable.stackTrace"].(*arregloDalvik); ok && tr != nil {
					return &arregloDalvik{tipo: tr.tipo, datos: append([]any{}, tr.datos...)}, true, nil
				}
				return &arregloDalvik{tipo: "[Ljava/lang/StackTraceElement;", datos: []any{}}, true, nil
			}
		}
	case "fillInStackTrace":
		if len(vals) == 0 && esThrowableObj() {
			obj.campos["throwable.stackTrace"] = m.capturaTrazaDalvik(false)
			return obj, true, nil
		}
	case "setStackTrace":
		if len(vals) == 1 && esThrowableObj() {
			arr, ok := vals[0].(*arregloDalvik)
			if !ok || arr == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "stackTrace")
			}
			for _, v := range arr.datos {
				if esNuloDalvikRef(v) {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "stackTrace element")
				}
			}
			obj.campos["throwable.stackTrace"] = &arregloDalvik{tipo: arr.tipo, datos: append([]any{}, arr.datos...)}
			return nil, true, nil
		}
	case "addSuppressed":
		// Throwable.addSuppressed preserva el vínculo que usa la implementación Kotlin
		// descubierta por reflexión. Se aplican las dos validaciones del framework: el valor no
		// puede ser null ni la propia excepción.
		if len(vals) == 1 && esThrowableObj() {
			suprimida, ok := vals[0].(*objetoDalvik)
			if !ok || suprimida == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "exception")
			}
			if suprimida == obj {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "Self-suppression not permitted")
			}
			supressions, _ := obj.campos["throwable.suppressed"].([]any)
			obj.campos["throwable.suppressed"] = append(supressions, suprimida)
			return nil, true, nil
		}
	case "getSuppressed":
		if len(vals) == 0 && esThrowableObj() {
			supressions, _ := obj.campos["throwable.suppressed"].([]any)
			return &arregloDalvik{tipo: "[Ljava/lang/Throwable;", datos: append([]any(nil), supressions...)}, true, nil
		}
	case "getClassName", "getMethodName", "getLineNumber", "getFileName", "isNativeMethod":
		// los getters de StackTraceElement leen el objeto que sembró `getStackTrace`. Sin un campo
		// sembrado se entrega el cero del tipo: no se inventa un nombre de clase ajeno a la traza.
		if len(vals) == 0 && esElementoDeTraza() {
			switch nombre {
			case "getClassName":
				if s, ok := obj.campos["StackTraceElement.clase"].(string); ok {
					return cadenaObjeto(s), true, nil
				}
				return cadenaObjeto(""), true, nil
			case "getMethodName":
				if s, ok := obj.campos["StackTraceElement.metodo"].(string); ok {
					return cadenaObjeto(s), true, nil
				}
				return cadenaObjeto(""), true, nil
			case "getFileName":
				if nombre, ok := obj.campos["StackTraceElement.archivo"].(string); ok {
					return cadenaObjeto(nombre), true, nil
				}
				return nil, true, nil
			case "isNativeMethod":
				return boolAInt(obj.campos["StackTraceElement.linea"] == int32(-2)), true, nil
			case "getLineNumber":
				if n, ok := obj.campos["StackTraceElement.linea"].(int32); ok {
					return n, true, nil
				}
				return int32(-1), true, nil
			}
		}
	case "getImmediate":
		// `Dispatchers.Main.immediate` es una propiedad del framework de coroutines sin cuerpo
		// en el dex. Sin stub devolvía el cero y ese nulo llegaba como `context` al `plus` de
		// `LifecycleKt.getCoroutineScope`, que reventaba al hacer `getClass()`. La vista previa
		// no despacha hilos: se devuelve el propio dispatcher, sin fabricar un planificador.
		if len(vals) == 0 && es("Lkotlinx/coroutines/MainCoroutineDispatcher;") {
			if obj != nil {
				return obj, true, nil
			}
			return objetoInerte("Lkotlinx/coroutines/MainCoroutineDispatcher;", "coroutines.dispatcher"), true, nil
		}
	case "getClass":
		// `Object.getClass()` devuelve un java.lang.Class no nulo con el descriptor del receptor.
		// El cero de este tipo era el segundo aviso del cuarto APK y, si el receptor venía de un
		// `getAction()` sin stub, era también el receptor nulo que paraba la ejecución en el
		// guardián de `invoca` (ese nulo lo quita `getAction`, no este stub).
		// El intérprete guarda las cadenas como `string` y los arreglos como `*arregloDalvik`,
		// no como `*objetoDalvik`: sin este caso el `getClass` de un observador de Lifecycle o de
		// un arreglo caía al aviso genérico y entregaba cero, que luego reventaba en el `Map.get`
		// siguiente. El descriptor sale del valor que el propio intérprete guardó, sin inventar
		// una clase ajena al dex.
		if len(vals) == 0 {
			desc := ""
			if obj != nil {
				desc = obj.clase
				// Un `check-cast` deja en `clase` el tipo pedido y guarda en `claseConcreta` el
				// tipo real del objeto. `getClass()` informa del tipo en tiempo de ejecución,
				// que es con el que las apps registran sus proveedores por `const-class`:
				// devolver el tipo pedido hacía que `Map.get(Class)` no encontrara la entrada
				// y cayera al proveedor de reserva. Solo se sustituye si hay clase concreta.
				if obj.claseConcreta != "" {
					desc = obj.claseConcreta
				}
			} else {
				switch v := receptor.(type) {
				case string:
					desc = "Ljava/lang/String;"
				case *arregloDalvik:
					if v != nil {
						desc = v.tipo
					}
				case int32:
					desc = "Ljava/lang/Integer;"
				case int64:
					desc = "Ljava/lang/Long;"
				case float32:
					desc = "Ljava/lang/Float;"
				case float64:
					desc = "Ljava/lang/Double;"
				case bool:
					desc = "Ljava/lang/Boolean;"
				}
			}
			if desc != "" {
				return m.clasePrimitiva(desc), true, nil
			}
		}
	case "getModifiers", "isAnonymousClass", "isMemberClass", "isLocalClass", "getDeclaringClass", "getEnclosingClass":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") {
			if v, ok, err := m.reflexionClaseDEX(claseDeLiteral(obj), nombre, proto); ok || err != nil {
				return v, ok, err
			}
		}
	case "isPrimitive", "isArray", "getComponentType":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") {
			desc := claseDeLiteral(obj)
			if desc != "" {
				switch nombre {
				case "isPrimitive":
					if proto == "()Z" {
						return boolAInt(esTipoPrimitivoClass(desc)), true, nil
					}
				case "isArray":
					if proto == "()Z" {
						return boolAInt(strings.HasPrefix(desc, "[")), true, nil
					}
				case "getComponentType":
					if proto == "()Ljava/lang/Class;" {
						if !strings.HasPrefix(desc, "[") {
							return nil, true, nil
						}
						comp := desc[1:]
						if esTipoPrimitivoClass(comp) {
							return m.clasePrimitiva(comp), true, nil
						}
						return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": comp}}, true, nil
					}
				}
			}
		}
	case "getSuperclass":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "()Ljava/lang/Class;" {
			descriptor := claseDeLiteral(obj)
			if descriptor == "Ljava/lang/Object;" || esTipoPrimitivoClass(descriptor) {
				return nil, true, nil
			}
			if strings.HasPrefix(descriptor, "[") {
				return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
					"Ljava/lang/Class;.$tipo": "Ljava/lang/Object;",
				}}, true, nil
			}
			if m.prog != nil {
				if clase := m.prog.clases[descriptor]; clase != nil {
					if clase.acceso&accInterface != 0 || clase.super == "" {
						return nil, true, nil
					}
					return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
						"Ljava/lang/Class;.$tipo": clase.super,
					}}, true, nil
				}
			}
		}
	case "isAssignableFrom":
		if len(vals) == 1 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "(Ljava/lang/Class;)Z" {
			if vals[0] == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;",
					"Class.isAssignableFrom called with null")
			}
			destino, origen := claseDeLiteral(obj), claseDeLiteral(vals[0])
			if resultado, conocido := claseAsignableDesdeDex(m.prog, destino, origen); conocido {
				return boolAInt(resultado), true, nil
			}
		}
	case "getInterfaces":
		// Cuando hay class_def, la jerarquía sale del propio DEX. Para arrays se aplican sus dos
		// interfaces de la JVM. Los tipos sin definición conservan el aviso y el arreglo vacío
		// aproximado: su metadata no está en la APK.
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "()[Ljava/lang/Class;" {
			descriptor := claseDeLiteral(obj)
			var interfaces []string
			if strings.HasPrefix(descriptor, "[") {
				interfaces = []string{"Ljava/lang/Cloneable;", "Ljava/io/Serializable;"}
			} else if esTipoPrimitivoClass(descriptor) || descriptor == "Ljava/lang/Object;" {
				interfaces = []string{}
			} else if m.prog != nil {
				if clase := m.prog.clases[descriptor]; clase != nil {
					interfaces = append([]string{}, clase.interfaces...)
				}
			}
			if interfaces != nil {
				clases := make([]any, 0, len(interfaces))
				for _, interfaz := range interfaces {
					clases = append(clases, &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
						"Ljava/lang/Class;.$tipo": interfaz,
					}})
				}
				return &arregloDalvik{tipo: "[Ljava/lang/Class;", datos: clases}, true, nil
			}
			m.avisaAproximacionApi(candidatos, nombre, proto, "reflexion-sin-runtime",
				"%s.getInterfaces: la vista previa no tiene reflexión; se devuelve un arreglo vacío no nulo (aproximación)",
				claseCorta(obj.clase))
			return &arregloDalvik{tipo: "[Ljava/lang/Class;", datos: []any{}}, true, nil
		}
	case "getSavedStateRegistry":
		// `SavedStateRegistryOwner.getSavedStateRegistry()` se declara en el dex sin cuerpo: la
		// actividad ya guarda el controlador que el propio dex construyó, con el
		// `savedStateRegistry` escrito por su `<init>`. Se devuelve ESA referencia, sin fabricar un
		// registry ni un proveedor. El aviso dice que es una aproximación porque la vista previa no
		// ejecuta el getter del framework. Sin el campo el stub no casa y el cero llega al
		// `getSavedStateProvider` siguiente, que corta con receptor nulo.
		if stubsFrameworkActivos && len(vals) == 0 && obj != nil &&
			proto == "()Landroidx/savedstate/SavedStateRegistry;" {
			// Godot llama al getter con `FragmentActivity` como dueño del ref, y esa clase no
			// está en la cadena que el dex trae: sin este caso caía al cero y el
			// `registerSavedStateProvider` siguiente cortaba con receptor nulo. El controlador
			// sigue siendo el de la actividad, así que se comparte el mismo registry.
			if es("Landroidx/fragment/app/FragmentActivity;") {
				if registry := registryDelOwnerSavedState(obj); registry != nil {
					m.avisaAproximacionApi(candidatos, nombre, proto, "savedstate-registry-del-dex",
						"FragmentActivity.getSavedStateRegistry: se devuelve el SavedStateRegistry que el dex construyó en el controlador de la actividad (aproximación)")
					return registry, true, nil
				}
			}
			if es("Landroidx/savedstate/SavedStateRegistryOwner;", "Landroidx/activity/ComponentActivity;") {
				if registry := registryDelOwnerSavedState(obj); registry != nil {
					m.avisaAproximacionApi(candidatos, nombre, proto, "savedstate-registry-del-dex",
						"SavedStateRegistryOwner.getSavedStateRegistry: se devuelve el SavedStateRegistry que el dex construyó en el controlador (aproximación)")
					return registry, true, nil
				}
			}
		}
	case "getLifecycle":
		// `LifecycleOwner.getLifecycle()` caía al cero del tipo: el invoke se declara en la interfaz
		// (o en `SavedStateRegistryOwner` tras el `check-cast` que sobrescribe la clase concreta) y
		// el receptor es la actividad. Ésa ya tiene en su campo el `LifecycleRegistry` que el propio
		// dex construyó, así que se devuelve ESA referencia, sin fabricar un objeto ni un
		// observador: el `addObserver` posterior recibe el registry real. Aviso explícito de
		// aproximación porque la vista previa no ejecuta el getter del framework. Sin el campo el
		// stub no casa y la cadena corta en el guardián de receptor nulo de `invoca`.
		// El dex no escribe una sola clave: `dexdump` muestra el campo de androidx.core (4804) y el
		// de androidx.activity (5556) con su `iget` (6141), ambos `mLifecycleRegistry` con la M
		// mayúscula. La clave histórica `lifecycleRegistry` se prueba primero para no romper las
		// APK que ya la escribían; se devuelve solo la referencia que esté presente, nunca un
		// registry inventado.
		// La identificación no depende del nombre de la clase del receptor: un `check-cast` a
		// `LifecycleOwner` puede dejar ese sufijo en el method_id aunque el objeto sea la actividad
		// o un contenedor de ella. La firma sin argumentos que devuelve `Lifecycle` basta y vale
		// para cualquier app, no solo para F-Droid.
		if len(vals) == 0 && obj != nil && proto == "()Landroidx/lifecycle/Lifecycle;" {
			claves := []string{
				"Landroidx/core/app/ComponentActivity;.lifecycleRegistry",
				"Landroidx/core/app/ComponentActivity;.mLifecycleRegistry",
				"Landroidx/activity/ComponentActivity;.mLifecycleRegistry",
			}
			for _, clave := range claves {
				if registry := obj.campos[clave]; registry != nil {
					m.avisaAproximacionApi(candidatos, nombre, proto, "lifecycle-del-dex",
						"LifecycleOwner.getLifecycle: se devuelve el LifecycleRegistry que el dex construyó en la actividad (aproximación)")
					return registry, true, nil
				}
			}
			// Respaldo general: el campo puede tener otro dueño en otra versión de AndroidX. Se
			// devuelve solo un objeto que YA sea un LifecycleRegistry del dex; nunca se fabrica.
			for _, v := range obj.campos {
				if reg, ok := v.(*objetoDalvik); ok && reg != nil &&
					strings.HasSuffix(reg.clase, "/LifecycleRegistry;") {
					m.avisaAproximacionApi(candidatos, nombre, proto, "lifecycle-del-receptor",
						"LifecycleOwner.getLifecycle: se devuelve el LifecycleRegistry guardado en el receptor (aproximación)")
					return reg, true, nil
				}
			}
		}
	case "getObserverConstructorType":
		// `Lifecycling.getObserverConstructorType` decide cómo se notifica un observador de
		// lifecycle: 1 es el constructor por reflexión, 2 el adaptador generado. El cuerpo del dex
		// de NewPipe no se puede recorrer porque su `String.substring(I)` cae en un method_id con
		// el nombre corrupto y entrega un String nulo al `getClass` siguiente (medido con dexdump
		// y con el guardián instrumentado en la copia materializada). Aquí se deriva el tipo
		// sintético del observador a partir del nombre canónico de su Class, sin inventar un
		// adaptador que no está en el dex: si el propio
		// observador ya es un `..._LifecycleAdapter` devuelve 2, y en cualquier otro caso devuelve
		// 1, que es lo que el cuerpo calcularía para la lambda sintética de ComponentActivity.
		if len(vals) == 1 && es("Landroidx/lifecycle/Lifecycling;") {
			tipo := claseDeLiteral(vals[0])
			nombre := strings.TrimSuffix(strings.TrimPrefix(tipo, "L"), ";")
			nombre = strings.ReplaceAll(nombre, "/", ".")
			generado := strings.HasSuffix(nombre, "_LifecycleAdapter")
			resultado := int32(1)
			codigo := "lifecycle-observer-reflexion"
			if generado {
				resultado = int32(2)
				codigo = "lifecycle-observer-adaptador"
			}
			m.avisaAproximacionApi(candidatos, "getObserverConstructorType", proto, codigo,
				"Lifecycling.getObserverConstructorType: observador %s modelado como %s sin ejecutar el cuerpo del dex (aproximación)",
				nombre, map[bool]string{true: "GeneratedAdapter", false: "LifecycleObserver por reflexión"}[generado])
			return resultado, true, nil
		}
	case "getPackage":
		// el Package de una clase: lleva el nombre del paquete del descriptor, para que el
		// `getName()` que la reflexión ligera de las apps hace a continuación no reciba el cero.
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") {
			tipo := claseDeLiteral(obj)
			nombre := strings.TrimSuffix(strings.TrimPrefix(tipo, "L"), ";")
			nombre = strings.ReplaceAll(nombre, "/", ".")
			if i := strings.LastIndex(nombre, "."); i >= 0 {
				nombre = nombre[:i]
			} else {
				nombre = ""
			}
			return &objetoDalvik{clase: "Ljava/lang/Package;", campos: map[string]any{
				"Ljava/lang/Package;.name": nombre,
			}}, true, nil
		}
	case "getCanonicalName", "getName", "getSimpleName":
		// los nombres de un Class salen del descriptor que `getClass` guardó. Sin esto, las apps
		// que comprueban el tipo de un objeto antes de registrarlo seguían con un nombre nulo y
		// caían un paso más adelante (medido en NewPipe: `HashMap.get` sobre un objeto nulo).
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") {
			tipo := claseDeLiteral(obj)
			// un Class sintético puede llegar sin el campo `$tipo` (por ejemplo, cuando la app
			// lo recibe de otra biblioteca): se cae a su propio descriptor para que el nombre
			// nunca sea una cadena vacía, que era lo que hacía caer el siguiente `HashMap.get`.
			if tipo == "" {
				tipo, _ = obj.campos["Ljava/lang/Class;.$tipo"].(string)
			}
			if tipo == "" {
				tipo = obj.clase
			}
			primitivos := map[string]string{"Z": "boolean", "B": "byte", "C": "char", "S": "short", "I": "int", "J": "long", "F": "float", "D": "double", "V": "void"}
			if n, ok := primitivos[tipo]; ok {
				return cadenaObjeto(n), true, nil
			}
			if strings.HasPrefix(tipo, "[") {
				if nombre == "getName" {
					return cadenaObjeto(strings.ReplaceAll(tipo, "/", ".")), true, nil
				}
				base := strings.TrimLeft(tipo, "[")
				dimensiones := len(tipo) - len(base)
				n, ok := primitivos[base]
				if !ok {
					n = strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(base, "L"), ";"), "/", ".")
					if nombre == "getSimpleName" {
						n = n[strings.LastIndex(n, ".")+1:]
					}
				}
				return cadenaObjeto(n + strings.Repeat("[]", dimensiones)), true, nil
			}
			n := strings.TrimSuffix(strings.TrimPrefix(tipo, "L"), ";")
			n = strings.ReplaceAll(n, "/", ".")
			return cadenaObjeto(n), true, nil
		}
		if nombre == "getName" && len(vals) == 0 && obj != nil && es("Ljava/lang/Package;") {
			paquete, _ := obj.campos["Ljava/lang/Package;.name"].(string)
			return cadenaObjeto(paquete), true, nil
		}
		if nombre == "getName" && len(vals) == 0 && obj != nil && es("Ljava/util/zip/ZipEntry;") {
			return cadenaObjeto(textoDe(obj.campos["zipentry.name"])), true, nil
		}
		if nombre == "getName" && len(vals) == 0 && obj != nil && es("Ljava/io/File;") {
			ruta := strings.TrimSuffix(m.rutaDeFichero(obj), "/")
			return cadenaObjeto(ruta[strings.LastIndex(ruta, "/")+1:]), true, nil
		}
		if nombre == "getName" && len(vals) == 0 && obj != nil && es("Ljava/lang/reflect/Method;") {
			if name, ok := obj.campos["reflection.method.name"].(string); ok {
				return cadenaObjeto(name), true, nil
			}
		}
	case "getMethods":
		// La inicialización de kotlin.ExceptionsKt detecta Throwable.addSuppressed mediante
		// Class.getMethods(). Modelamos ese único método público con su parámetro real; enumerar
		// todos los métodos heredados de la VM como si el intérprete ofreciera reflexión completa
		// haría parecer soportadas búsquedas arbitrarias que no puede ejecutar.
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Class;") &&
			proto == "()[Ljava/lang/reflect/Method;" && claseDeLiteral(obj) == "Ljava/lang/Throwable;" {
			metodo := &objetoDalvik{clase: "Ljava/lang/reflect/Method;", campos: map[string]any{
				"reflection.method.name":   "addSuppressed",
				"reflection.method.owner":  "Ljava/lang/Throwable;",
				"reflection.method.params": []string{"Ljava/lang/Throwable;"},
			}}
			m.avisaAproximacionApi(candidatos, nombre, proto, "reflexion-throwable-suppressed",
				"Class.getMethods(Throwable): se expone addSuppressed(Throwable), usado por la inicialización de Kotlin; no se enumera la reflexión general")
			return &arregloDalvik{tipo: "[Ljava/lang/reflect/Method;", datos: []any{metodo}}, true, nil
		}
	case "getAnnotations":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/reflect/Method;") &&
			obj.campos["reflection.method.owner"] == "Landroidx/compose/ui/platform/AndroidCompositionLocals_androidKt;" &&
			obj.campos["reflection.method.name"] == "getLocalLifecycleOwner" &&
			obj.campos["reflection.method.proto"] == "()Landroidx/compose/runtime/ProvidableCompositionLocal;" {
			// Ese método del DEX real solo tiene una anotación Signature de visibilidad SYSTEM, que
			// Method.getAnnotations no publica; no tiene anotaciones de retención RUNTIME.
			return &arregloDalvik{tipo: "[Ljava/lang/annotation/Annotation;", datos: []any{}}, true, nil
		}
	case "getParameterTypes":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/reflect/Method;") &&
			proto == "()[Ljava/lang/Class;" && obj.campos["reflection.method.name"] == "addSuppressed" {
			return &arregloDalvik{tipo: "[Ljava/lang/Class;", datos: []any{
				&objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
					"Ljava/lang/Class;.$tipo": "Ljava/lang/Throwable;",
				}},
			}}, true, nil
		}
	case "invoke":
		if len(vals) == 2 && obj != nil && es("Ljava/lang/reflect/Method;") &&
			proto == "(Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/Object;" &&
			obj.campos["reflection.method.owner"] == "Landroidx/compose/ui/platform/AndroidCompositionLocals_androidKt;" &&
			obj.campos["reflection.method.name"] == "getLocalLifecycleOwner" &&
			obj.campos["reflection.method.proto"] == "()Landroidx/compose/runtime/ProvidableCompositionLocal;" {
			argumentos, ok := vals[1].(*arregloDalvik)
			if vals[0] != nil || !ok || argumentos == nil || len(argumentos.datos) != 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "wrong number or receiver for static invocation")
			}
			clase := "Landroidx/compose/ui/platform/AndroidCompositionLocals_androidKt;"
			definicion := m.prog.clases[clase]
			if definicion == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/ClassNotFoundException;", "%s", claseCorta(clase))
			}
			if err := m.inicializaParaAccesoEstatico(definicion); err != nil {
				return nil, true, err
			}
			metodo := m.buscaMetodo(clase, "getLocalLifecycleOwner",
				"()Landroidx/compose/runtime/ProvidableCompositionLocal;")
			if metodo == nil || metodo.item == nil || metodo.acceso&0x0008 == 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/NoSuchMethodException;", "%s.getLocalLifecycleOwner",
					claseCorta(clase))
			}
			resultado, err := m.ejecutaCuerpo(clase, metodo, nil, nil)
			return resultado, true, err
		}
		if len(vals) == 2 && obj != nil && es("Ljava/lang/reflect/Method;") &&
			proto == "(Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/Object;" &&
			obj.campos["reflection.method.owner"] == "Ljava/lang/Throwable;" &&
			obj.campos["reflection.method.name"] == "addSuppressed" {
			receptor, ok := vals[0].(*objetoDalvik)
			if !ok || receptor == nil || !m.esThrowableDe(receptor.clase) {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "object is not an instance of declaring class")
			}
			args, ok := vals[1].(*arregloDalvik)
			if !ok || args == nil || len(args.datos) != 1 {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "wrong number of arguments")
			}
			_, handled, err := m.intentaStub([]string{"Ljava/lang/Throwable;"}, "addSuppressed",
				"(Ljava/lang/Throwable;)V", []any{args.datos[0]}, receptor)
			return nil, handled, err
		}
		if esReflexion(candidatos) {
			return m.rechaza(candidatos, nombre, proto,
				"solo se invoca por reflexión Throwable.addSuppressed(Throwable)", "")
		}
	case "toString":
		if len(vals) == 1 && es("Ljava/lang/Integer;") && proto == "(I)Ljava/lang/String;" {
			n, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return cadenaObjeto(strconv.FormatInt(int64(n), 10)), true, nil
		}
		if len(vals) == 1 && es("Ljava/lang/Long;") && proto == "(J)Ljava/lang/String;" {
			n, err := aInt64(vals[0])
			if err != nil {
				return nil, true, err
			}
			return cadenaObjeto(strconv.FormatInt(n, 10)), true, nil
		}
		if len(vals) == 0 && obj != nil && es("Ljava/nio/file/Path;") {
			if nombre, ok := obj.campos["nio.path"].(string); ok {
				return cadenaObjeto(nombre), true, nil
			}
		}
		// `Arrays.toString(Object[])` es estático: entrega `[a, b]` con el texto de cada hueco y
		// `null` para los vacíos, como el framework. Termux lo usa al describir las propiedades.
		if len(vals) == 1 && es("Ljava/util/Arrays;") {
			if arr, ok := vals[0].(*arregloDalvik); ok {
				partes := make([]string, len(arr.datos))
				for i, v := range arr.datos {
					partes[i] = textoDe(v)
				}
				return cadenaObjeto("[" + strings.Join(partes, ", ") + "]"), true, nil
			}
			return cadenaObjeto("null"), true, nil
		}
		// el `toString` de una excepción es su clase con el mensaje: es lo que un catch imprime
		if len(vals) == 0 && esThrowableObj() {
			if obj.mensajeExcepcion == "" {
				return claseCorta(obj.clase), true, nil
			}
			return claseCorta(obj.clase) + ": " + obj.mensajeExcepcion, true, nil
		}
		if len(vals) == 0 && es("Ljava/lang/StringBuilder;") && obj != nil && obj.cadena != nil {
			return obj.cadena.String(), true, nil
		}
		// un String devuelto por `getText`/`getString` se convierte en su texto aunque esté vacío:
		// el `textoDe` de más abajo devolvería el nombre de la clase, que es lo que hacía que un
		// «toString» de una cadena vacía se leyera como «java.lang.String»
		if len(vals) == 0 {
			if s, ok := cadenaDe(receptor); ok {
				return s, true, nil
			}
		}
		if len(vals) == 0 && obj != nil {
			return textoDe(obj), true, nil
		}
	case "replace":
		if len(vals) == 2 && es("Ljava/lang/String;") && proto == "(CC)Ljava/lang/String;" {
			original, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "replace receiver")
			}
			antes, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			despues, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			if uint16(antes) == uint16(despues) {
				return receptor, true, nil
			}
			unidades := unidadesDeCadena(original)
			cambio := false
			for i, u := range unidades {
				if u == uint16(antes) {
					unidades[i] = uint16(despues)
					cambio = true
				}
			}
			if !cambio {
				return receptor, true, nil
			}
			// La representación de String sigue siendo UTF-8; los surrogates aislados no están preservados.
			return cadenaObjeto(string(utf16.Decode(unidades))), true, nil
		}
		// String.replace(CharSequence, CharSequence) es sustitución literal (no regex). AndroidX
		// Lifecycle la usa para derivar el nombre de un LifecycleAdapter; devolver el cero antes
		// convertía cualquier nombre en `null_LifecycleAdapter` y ocultaba los métodos reales.
		if len(vals) == 2 && proto == "(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Ljava/lang/String;" {
			if vals[0] == nil || vals[0] == int32(0) || vals[1] == nil || vals[1] == int32(0) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
			}
			if original, ok := cadenaDe(receptor); ok {
				return cadenaObjeto(strings.ReplaceAll(original, textoDe(vals[0]), textoDe(vals[1]))), true, nil
			}
		}
	case "replaceAll":
		// String.replaceAll usa una expresión regular. El manejador SAX del runtime Watch elimina
		// los separadores Unicode y de línea antes de acumular el texto entre etiquetas.
		if len(vals) == 2 && es("Ljava/lang/String;") &&
			proto == "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;" {
			original, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "replaceAll receiver")
			}
			patron := textoDe(vals[0])
			re, err := compilaRegexJava(patron, 0)
			if err != nil {
				return nil, true, nuevaExcepcion("Ljava/util/regex/PatternSyntaxException;", "%v", err)
			}
			return cadenaObjeto(re.ReplaceAllString(original, textoDe(vals[1]))), true, nil
		}
	case "trim":
		if len(vals) == 0 && es("Ljava/lang/String;") && proto == "()Ljava/lang/String;" {
			original, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "trim receiver")
			}
			return cadenaObjeto(strings.Trim(original, "\x00\x01\x02\x03\x04\x05\x06\a\b\t\n\v\f\r\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f ")), true, nil
		}
	case "length":
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") {
			ruta := m.rutaDeFichero(obj)
			rom := m.romActiva()
			privado := m.esRutaPrivadaPropia(ruta)
			if !privado && !rom.accesoPermitido(ruta, "android.permission.READ_EXTERNAL_STORAGE") {
				m.avisoDenegado("length", "android.permission.READ_EXTERNAL_STORAGE", ruta)
				return int64(0), true, nil
			}
			canonica := rom.canonica(ruta)
			if privado {
				canonica = path.Clean(ruta)
			}
			if n := rom.arbol[canonica]; n != nil && !n.directorio {
				tamano := len(n.contenido)
				if n.binario {
					tamano = len(n.bytes)
				}
				return int64(tamano), true, nil
			}
			return int64(0), true, nil
		}
		if len(vals) == 0 && es("Ljava/lang/StringBuilder;") && obj != nil && obj.cadena != nil {
			return int32(len(unidadesDeCadena(obj.cadena.String()))), true, nil
		}
		// `length()` de String y de CharSequence cuenta unidades de 16 bits, no bytes: «á» es una
		// unidad y dos bytes
		if len(vals) == 0 {
			if s, ok := cadenaDe(receptor); ok {
				return int32(len(unidadesDeCadena(s))), true, nil
			}
		}
	case "isEmpty":
		if len(vals) == 0 {
			if esPropiedades() {
				return boolAInt(len(propiedadesDe()) == 0), true, nil
			}
			if s, ok := cadenaDe(receptor); ok {
				return boolAInt(s == ""), true, nil
			}
			if esLista() {
				return boolAInt(len(obj.lista) == 0), true, nil
			}
			if esConjunto() {
				return boolAInt(len(obj.conjunto) == 0), true, nil
			}
		}
	case "hashCode":
		// `String.hashCode()` mezcla sus unidades de 16 bits con la base 31 y desborda en un int
		// de 32 bits, igual que el JDK. La app del gestor conmuta por él el tipo MIME de cada
		// fichero (`FileProvider.b` → `split("/")` → `hashCode` → `sparse-switch`): sin este
		// método el conmutador caía siempre en el comodín y `leeme.txt` recibía el drawable
		// `unknown` en vez del `file` que el propio resources.arsc del APK publica. Es una
		// primitiva del framework, no un valor fijado por nombre de app.
		if len(vals) == 0 && es("Ljava/lang/String;", "Ljava/lang/CharSequence;") {
			if s, ok := cadenaDe(receptor); ok {
				var h uint32
				for _, u := range unidadesDeCadena(s) {
					h = h*31 + uint32(u)
				}
				return int32(h), true, nil
			}
		}
	case "equals":
		// el `equals` de String compara contenido; con cualquier otra cosa (o con null) es falso,
		// que es lo que dice su contrato
		if len(vals) == 1 {
			if s, ok := cadenaDe(receptor); ok {
				otro, esCadena := cadenaDe(vals[0])
				return boolAInt(esCadena && s == otro), true, nil
			}
			if a, ok := receptor.(*objetoDalvik); ok && a.clase == "Ljava/io/File;" {
				if b, ok := vals[0].(*objetoDalvik); ok && b.clase == "Ljava/io/File;" {
					rom := m.romActiva()
					return boolAInt(rom.canonica(m.rutaDeFichero(a)) == rom.canonica(m.rutaDeFichero(b))), true, nil
				}
			}
			// Modelo general de `Object.equals` cuando el dex no trae cuerpo: el contrato de
			// Object compara identidad. Un mapa del propio dex guarda una clave y la busca
			// después con la misma instancia; devolver siempre falso hacía que esa búsqueda
			// no encontrara el contenido que el propio dex había registrado. Se comparan las
			// referencias que entregó el dex, sin nombrar clase ni aplicación.
			if a, ok := receptor.(*objetoDalvik); ok && a != nil {
				b, _ := vals[0].(*objetoDalvik)
				return boolAInt(igualesDalvik(a, b)), true, nil
			}
		}
	case "equalsIgnoreCase":
		// String.equalsIgnoreCase compara sin locale y conserva los mapeos simples de Java; null da
		// false (a diferencia de métodos como startsWith/endsWith), y pares suplementarios como
		// Deseret se comparan como puntos de código, sin expansión de ß a dos caracteres.
		if es("Ljava/lang/String;") && proto == "(Ljava/lang/String;)Z" && len(vals) == 1 {
			texto, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("equalsIgnoreCase sobre un receptor que no es una cadena")
			}
			if vals[0] == nil || vals[0] == int32(0) {
				return boolAInt(false), true, nil
			}
			otro, ok := cadenaDe(vals[0])
			if !ok {
				return nil, true, fmt.Errorf("equalsIgnoreCase recibió un argumento que no es String")
			}
			return boolAInt(cadenasIgualesIgnorandoMayusculasJava(texto, otro)), true, nil
		}
	case "regionMatches":
		if es("Ljava/lang/String;") {
			ignorarMayusculas := false
			indiceOffsetIzq, indiceCadena, indiceOffsetDer, indiceLongitud := 0, 1, 2, 3
			switch proto {
			case "(ILjava/lang/String;II)Z":
				if len(vals) != 4 {
					break
				}
			case "(ZILjava/lang/String;II)Z":
				if len(vals) != 5 {
					break
				}
				ignorarMayusculas = boolDe(vals[0])
				indiceOffsetIzq, indiceCadena, indiceOffsetDer, indiceLongitud = 1, 2, 3, 4
			default:
				break
			}
			if proto == "(ILjava/lang/String;II)Z" && len(vals) == 4 ||
				proto == "(ZILjava/lang/String;II)Z" && len(vals) == 5 {
				texto, ok := cadenaDe(receptor)
				if !ok {
					return nil, true, fmt.Errorf("regionMatches sobre un receptor que no es una cadena")
				}
				offsetIzq := enteroDeEstado(vals[indiceOffsetIzq])
				offsetDer := enteroDeEstado(vals[indiceOffsetDer])
				longitud := enteroDeEstado(vals[indiceLongitud])
				unidadesIzq := unidadesDeCadena(texto)
				if offsetIzq < 0 || offsetDer < 0 || offsetIzq > int64(len(unidadesIzq))-longitud {
					return boolAInt(false), true, nil
				}
				valorOtro := vals[indiceCadena]
				if valorOtro == nil || valorOtro == int32(0) {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
				}
				otro, ok := cadenaDe(valorOtro)
				if !ok {
					return nil, true, fmt.Errorf("regionMatches recibió un argumento que no es String")
				}
				unidadesDer := unidadesDeCadena(otro)
				if offsetDer > int64(len(unidadesDer))-longitud {
					return boolAInt(false), true, nil
				}
				return boolAInt(regionesIgualesJava(unidadesIzq, unidadesDer,
					offsetIzq, offsetDer, longitud, ignorarMayusculas)), true, nil
			}
		}
	case "concat":
		// String.concat devuelve un String nuevo con el contenido unido; su argumento null lanza
		// NullPointerException como en java.lang.String, no la cadena literal "null".
		if es("Ljava/lang/String;") && proto == "(Ljava/lang/String;)Ljava/lang/String;" && len(vals) == 1 {
			texto, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("concat sobre un receptor que no es una cadena")
			}
			if vals[0] == nil || vals[0] == int32(0) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
			}
			sufijo, ok := cadenaDe(vals[0])
			if !ok {
				return nil, true, fmt.Errorf("concat recibió un argumento que no es una cadena")
			}
			return cadenaObjeto(texto + sufijo), true, nil
		}
	case "startsWith":
		// String.startsWith(String) compara unidades UTF-16 desde la posición cero. Comparar
		// bytes UTF-8 aquí da resultados distintos cuando el prefijo contiene caracteres no ASCII.
		if es("Ljava/lang/String;") && proto == "(Ljava/lang/String;)Z" && len(vals) == 1 {
			texto, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("startsWith sobre un receptor que no es una cadena")
			}
			if vals[0] == nil || vals[0] == int32(0) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
			}
			prefijo, ok := cadenaDe(vals[0])
			if !ok {
				return nil, true, fmt.Errorf("startsWith recibió un prefijo que no es una cadena")
			}
			unidades, prefijoUnidades := unidadesDeCadena(texto), unidadesDeCadena(prefijo)
			coincide := len(prefijoUnidades) <= len(unidades)
			for i, unidad := range prefijoUnidades {
				if !coincide || unidades[i] != unidad {
					coincide = false
					break
				}
			}
			return boolAInt(coincide), true, nil
		}
	case "endsWith":
		// String.endsWith(String) compara unidades UTF-16 alineadas al final; hacerlo por bytes
		// puede partir un emoji o desplazar el inicio del sufijo. Un sufijo null lanza NPE.
		if es("Ljava/lang/String;") && proto == "(Ljava/lang/String;)Z" && len(vals) == 1 {
			texto, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("endsWith sobre un receptor que no es una cadena")
			}
			if vals[0] == nil || vals[0] == int32(0) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "")
			}
			sufijo, ok := cadenaDe(vals[0])
			if !ok {
				return nil, true, fmt.Errorf("endsWith recibió un sufijo que no es una cadena")
			}
			unidades, buscadas := unidadesDeCadena(texto), unidadesDeCadena(sufijo)
			coincide := len(buscadas) <= len(unidades)
			inicio := len(unidades) - len(buscadas)
			for i, unidad := range buscadas {
				if !coincide || unidades[inicio+i] != unidad {
					coincide = false
					break
				}
			}
			return boolAInt(coincide), true, nil
		}
	case "setColor":
		// `Paint.setColor(int)`: el color con el que se pintará el trazo siguiente. Sin esto, el
		// dibujo de una vista propia saldría con el negro por defecto y no con lo que pide la app.
		if len(vals) == 1 && obj != nil && es("Landroid/graphics/Paint;") {
			if c, ok := enteroDeDibujo(vals[0]); ok {
				obj.paintColor = c
				obj.paintPuesto = true
			}
			return nil, true, nil
		}
	case "rgb", "argb":
		// `Color.rgb` y `Color.argb` comparten el entero ARGB que `Paint.setColor` guarda y que el
		// modelo publica como `#rrggbb` (o `#aarrggbb` cuando el alfa no es opaco). Sin esto los
		// colores de la app caían en cero y el pintor los convertía en `rgba(0,0,0,0)`.
		cuantos := 3
		if nombre == "argb" {
			cuantos = 4
		}
		if es("Landroid/graphics/Color;") && len(vals) == cuantos {
			partes := make([]uint32, cuantos)
			valido := true
			for i, v := range vals {
				n, ok := enteroDeDibujo(v)
				if !ok || n > 0xff {
					valido = false
					break
				}
				partes[i] = n & 0xff
			}
			if valido {
				argb := uint32(0xff000000)
				if cuantos == 4 {
					argb = partes[0] << 24
					partes = partes[1:]
				}
				return int32(argb | partes[0]<<16 | partes[1]<<8 | partes[2]), true, nil
			}
		}
	case "getColor":
		if len(vals) == 1 && esRecursosSinteticos(obj) {
			v, ok := valorDeRecursosSinteticos(obj, vals[0])
			// un `@color/x` puede ser una referencia a otra entrada de la tabla: se sigue un solo
			// enlace, que es lo que hace falta para no devolver el id como si fuera un color.
			if ok && v.tipo == tipoReferencia {
				v, ok = valorDeRecursosSinteticos(obj, v.datos)
			}
			if ok && (v.tipo == tipoColor || v.tipo == tipoColorRGB8 ||
				v.tipo == tipoEnteroHex || v.tipo == tipoEnteroDec) {
				return int32(v.datos), true, nil
			}
			m.avisa("recursos-sinteticos: getColor(%s) no es un color de la tabla del APK; se devuelve el cero",
				textoDe(vals[0]))
			return int32(0), true, nil
		}
		if len(vals) == 0 && obj != nil && es("Landroid/graphics/Paint;") {
			return int32(colorDePaint(obj)), true, nil
		}
	case "getDimension":
		if len(vals) == 1 && esRecursosSinteticos(obj) {
			if v, ok := valorDeRecursosSinteticos(obj, vals[0]); ok && v.tipo == tipoDimension {
				if dp, ok := dpDeComplejo(v.datos); ok {
					return float32(dp * dpiPantalla / 160), true, nil
				}
			}
			m.avisa("recursos-sinteticos: getDimension(%s) no es una dimensión de la tabla del APK; se devuelve el cero",
				textoDe(vals[0]))
			return float32(0), true, nil
		}
	case "setStrokeWidth":
		if len(vals) == 1 && obj != nil && es("Landroid/graphics/Paint;") {
			obj.paintGrosor = flotanteDeDibujo(vals[0])
			return nil, true, nil
		}
	case "getStrokeWidth":
		if len(vals) == 0 && obj != nil && es("Landroid/graphics/Paint;") {
			return float32(obj.paintGrosor), true, nil
		}
	case "setTextSize":
		// `Paint.setTextSize(float)`: el tamaño que `drawText` ha de publicar con el texto. Antes
		// caía al stub genérico, el aviso lo delataba y el modelo dibujaba sin tamaño ninguno.
		if len(vals) == 1 && obj != nil && es("Landroid/graphics/Paint;") {
			obj.paintTamano = flotanteDeDibujo(vals[0])
			return nil, true, nil
		}
		// TextView.setTextSize(float) usa sp; el perfil base es mdpi, fontScale=1.
		// La variante con unidad acepta px/dp/sp en ese mismo perfil.
		if obj != nil && es("Landroid/widget/TextView;") && (len(vals) == 1 && proto == "(F)V" || len(vals) == 2 && proto == "(IF)V") {
			unidad := int32(2)
			if len(vals) == 2 {
				unidad, _ = aInt32(vals[0])
			}
			tam := flotanteDeDibujo(vals[len(vals)-1])
			if unidad >= 0 && unidad <= 2 && tam >= 0 && tam <= 4096 {
				obj.campos["vista.tamTexto"] = vals[len(vals)-1]
				obj.campos["vista.tamTextoDp"] = tam
			}
			return nil, true, nil
		}
	case "getTextSize":
		if len(vals) == 0 && obj != nil && es("Landroid/graphics/Paint;") {
			return float32(obj.paintTamano), true, nil
		}
	case "getFontSpacing", "ascent", "descent":
		// Paint exposes these metrics to text layout and terminal renderers. The preview uses a
		// stable Android-like ascent/descent ratio; it is sufficient for layout math and avoids a
		// zero line height, while glyph rasterization remains the renderer's responsibility.
		if len(vals) == 0 && obj != nil && es("Landroid/graphics/Paint;") && proto == "()F" {
			tamano := obj.paintTamano
			switch nombre {
			case "ascent":
				return float32(-0.8 * tamano), true, nil
			case "descent":
				return float32(0.2 * tamano), true, nil
			default:
				return float32(1.2 * tamano), true, nil
			}
		}
	case "measureText":
		if obj != nil && es("Landroid/graphics/Paint;") &&
			(proto == "(Ljava/lang/String;)F" && len(vals) == 1 ||
				(proto == "(Ljava/lang/CharSequence;II)F" || proto == "(Ljava/lang/String;II)F") && len(vals) == 3) {
			txt := textoDe(vals[0])
			if len(vals) == 3 {
				inicio, err := aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
				fin, err := aInt32(vals[2])
				if err != nil {
					return nil, true, err
				}
				unidades := unidadesDeCadena(txt)
				if inicio < 0 || fin < inicio || fin > int32(len(unidades)) {
					return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;",
						"measureText range [%d,%d) for length %d", inicio, fin, len(unidades))
				}
				txt = string(utf16.Decode(unidades[inicio:fin]))
			}
			unidades := len(unidadesDeCadena(txt))
			return float32(float64(unidades) * obj.paintTamano * 0.6), true, nil
		}
	case "setStyle", "setAntiAlias", "setStrokeCap", "setStrokeJoin", "setDither", "setFilterBitmap":
		// propiedades de Paint que no cambian el trazo que el modelo publica: se aceptan sin
		// inventar un efecto que no se dibuja
		if obj != nil && es("Landroid/graphics/Paint;") {
			return nil, true, nil
		}
	case "drawColor":
		if len(vals) == 1 && obj != nil && es("Landroid/graphics/Canvas;") {
			if c, ok := enteroDeDibujo(vals[0]); ok {
				m.anotaDibujo(operacionDibujo{Operacion: "color", Color: formatoColor(c)})
			}
			return nil, true, nil
		}
	case "drawRGB":
		// `Canvas.drawRGB(int r, int g, int b)` compone un color opaco. Antes compartía el `case` de
		// `drawColor`, que exige un argumento: una llamada real de tres caía al stub genérico y el
		// color no se publicaba. Cada canal se recorta a ocho bits, como hace el framework.
		if len(vals) == 3 && obj != nil && es("Landroid/graphics/Canvas;") {
			r, rok := enteroDeDibujo(vals[0])
			g, gok := enteroDeDibujo(vals[1])
			b, bok := enteroDeDibujo(vals[2])
			if rok && gok && bok {
				c := 0xff000000 | (r&0xff)<<16 | (g&0xff)<<8 | (b & 0xff)
				m.anotaDibujo(operacionDibujo{Operacion: "color", Color: formatoColor(c)})
			}
			return nil, true, nil
		}
	case "drawARGB":
		// `Canvas.drawARGB(int a, int r, int g, int b)`: la misma composición con alfa explícito.
		if len(vals) == 4 && obj != nil && es("Landroid/graphics/Canvas;") {
			a, aok := enteroDeDibujo(vals[0])
			r, rok := enteroDeDibujo(vals[1])
			g, gok := enteroDeDibujo(vals[2])
			b, bok := enteroDeDibujo(vals[3])
			if aok && rok && gok && bok {
				c := (a&0xff)<<24 | (r&0xff)<<16 | (g&0xff)<<8 | (b & 0xff)
				m.anotaDibujo(operacionDibujo{Operacion: "color", Color: formatoColor(c)})
			}
			return nil, true, nil
		}
	case "drawLine":
		if len(vals) == 5 && obj != nil && es("Landroid/graphics/Canvas;") {
			m.anotaDibujo(operacionDibujo{
				Operacion: "linea",
				X1:        flotanteDeDibujo(vals[0]),
				Y1:        flotanteDeDibujo(vals[1]),
				X2:        flotanteDeDibujo(vals[2]),
				Y2:        flotanteDeDibujo(vals[3]),
				Color:     colorDeArgumento(vals[4]),
				Grosor:    grosorDeArgumento(vals[4]),
			})
			return nil, true, nil
		}
	case "drawRect":
		if len(vals) == 5 && obj != nil && es("Landroid/graphics/Canvas;") {
			m.anotaDibujo(operacionDibujo{
				Operacion: "rectangulo",
				X1:        flotanteDeDibujo(vals[0]),
				Y1:        flotanteDeDibujo(vals[1]),
				X2:        flotanteDeDibujo(vals[2]),
				Y2:        flotanteDeDibujo(vals[3]),
				Color:     colorDeArgumento(vals[4]),
				Grosor:    grosorDeArgumento(vals[4]),
			})
			return nil, true, nil
		}
	case "drawCircle":
		if len(vals) == 4 && obj != nil && es("Landroid/graphics/Canvas;") {
			m.anotaDibujo(operacionDibujo{
				Operacion: "circulo",
				X1:        flotanteDeDibujo(vals[0]),
				Y1:        flotanteDeDibujo(vals[1]),
				Radio:     flotanteDeDibujo(vals[2]),
				Color:     colorDeArgumento(vals[3]),
				Grosor:    grosorDeArgumento(vals[3]),
			})
			return nil, true, nil
		}
	case "drawText":
		// `drawText(String, x, y, Paint)` y su forma con CharSequence: el texto se publica como
		// operación, con el tamaño que su Paint lleva, sin medirlo con una fuente que el modelo
		// no tiene.
		if len(vals) == 4 && obj != nil && es("Landroid/graphics/Canvas;") {
			m.anotaDibujo(operacionDibujo{
				Operacion: "texto",
				Texto:     textoDe(vals[0]),
				X1:        flotanteDeDibujo(vals[1]),
				Y1:        flotanteDeDibujo(vals[2]),
				Color:     colorDeArgumento(vals[3]),
				Grosor:    grosorDeArgumento(vals[3]),
				Tamano:    tamanoDeArgumento(vals[3]),
			})
			return nil, true, nil
		}
	case "d", "i", "w", "e", "v", "wtf":
		if es("Landroid/util/Log;") {
			texto := ""
			if len(vals) >= 2 {
				texto = textoDe(vals[1])
			}
			m.captura("Log."+nombre, nil, texto)
			return int32(0), true, nil
		}
	case "println", "print":
		if es("Ljava/io/PrintStream;", "Ljava/io/OutputStream;") {
			if len(vals) >= 1 {
				m.captura("println", nil, textoDe(vals[0]))
			}
			return nil, true, nil
		}
	case "getenv":
		// la vista previa no tiene entorno del proceso: una variable no definida se lee como
		// cadena vacía, que es la respuesta sin inventar un valor de una máquina ajena.
		if len(vals) == 1 && es("Ljava/lang/System;") && proto == "(Ljava/lang/String;)Ljava/lang/String;" {
			if textoDe(vals[0]) == "EXTERNAL_STORAGE" {
				if rom := m.romActiva(); rom != nil {
					return cadenaObjeto(rom.almacen), true, nil
				}
			}
			return cadenaObjeto(""), true, nil
		}
	case "loadLibrary", "load":
		// `ServiceLoader.load(Class, ClassLoader)` no está en el dex ni en los stubs: devolvía el
		// cero de `Ljava/util/ServiceLoader;` y el `iterator()` siguiente cortaba en el guardián de
		// receptor nulo (F-Droid, 7272 pasos). Se devuelve un cargador sintético NO NULO ligado al
		// nombre binario de la interfaz. Su iterador solo recorre nombres leídos del fichero
		// META-INF/services/<interfaz> del APK; `next()` ejecuta el constructor sin argumentos si
		// encuentra un proveedor con cuerpo en el dex. Si falta, conserva el nombre con diagnóstico.
		if len(vals) >= 1 && nombre == "load" && es("Ljava/util/ServiceLoader;") && stubsFrameworkActivos &&
			proto == "(Ljava/lang/Class;Ljava/lang/ClassLoader;)Ljava/util/ServiceLoader;" {
			descriptor := claseDeLiteral(vals[0])
			interfaz := nombreBinarioDeDescriptor(descriptor)
			proveedores := append([]string(nil), serviciosDelApk[interfaz]...)
			loader := &objetoDalvik{clase: "Ljava/util/ServiceLoader;", campos: map[string]any{
				markerServicioCargador:  interfaz,
				"servicios.interfaz":    interfaz,
				"servicios.proveedores": proveedores,
				"servicios.instancias":  map[string]any{},
			}}
			m.avisa("ServiceLoader.load(%s): %d proveedor(es) leídos de META-INF/services del APK",
				interfaz, len(proveedores))
			return loader, true, nil
		}
		// La sesión real de APK instala un lector perezoso de lib/arm64-v8a y entra al guest Go. Las
		// pruebas aisladas sin APK conservan el registro inerte para no fingir una biblioteca.
		if len(vals) == 1 && es("Ljava/lang/System;") && stubsFrameworkActivos {
			if proto == "(Ljava/lang/String;)V" {
				solicitada := ""
				if _, cadenaDirecta := vals[0].(string); cadenaDirecta {
					solicitada = textoDe(vals[0])
				} else if cadena, ok := vals[0].(*objetoDalvik); ok && cadena != nil &&
					cadena.clase == "Ljava/lang/String;" {
					solicitada = textoDe(vals[0])
				}
				if solicitada != "" {
					if m.prog != nil && m.prog.nativeLibrary != nil {
						if err := m.cargaBibliotecaNativa(nombre, solicitada); err != nil {
							return nil, true, err
						}
					} else {
						m.registraIntentoCargaNativa(nombre, solicitada)
						m.avisaInerte("nativo-inerte", nombreInerte(candidatos, nil, nombre))
					}
					return nil, true, nil
				}
			}
			m.avisa("System.%s recibió un argumento de biblioteca que el preview no reconoce", nombre)
			return nil, true, nil
		}
	case "Builder", "newSimpleInstance", "fromUri", "build":
		// `AudioAttributes$Builder.build()` no tiene cuerpo en el dex de Termux. Devuelve un
		// AudioAttributes modelado no nulo, sin sonido detrás, para que el `setAudioAttributes`
		// posterior reciba una referencia y la cadena siga avanzando.
		if nombre == "build" && esReceptorBuilderAudio() && stubsFrameworkActivos &&
			proto == "()Landroid/media/AudioAttributes;" {
			m.avisa("AudioAttributes.Builder.build: objeto inerte, sin audio real (aproximación)")
			return objetoInerte("Landroid/media/AudioAttributes;", markerInerteAudio), true, nil
		}
		// `SoundPool$Builder.build()` no tiene cuerpo en el dex de Termux. Devuelve un SoundPool
		// modelado no nulo, sin sonido detrás, para que el `load` posterior reciba una referencia y
		// la cadena siga avanzando.
		if nombre == "build" && esReceptorBuilderSoundPool() && stubsFrameworkActivos &&
			proto == "()Landroid/media/SoundPool;" {
			m.avisa("SoundPool.Builder.build: objeto inerte, sin audio real (aproximación)")
			return objetoInerte("Landroid/media/SoundPool;", markerInerteAudio), true, nil
		}
		// ExoPlayer y Media3: las fábricas y el `build()` del builder devuelven objetos sintéticos.
		// No se reproduce nada, no se descarga nada y no se abre ningún socket; la app recibe una
		// referencia no nula para que su onCreate pueda continuar y el aviso lo delate.
		if stubsFrameworkActivos && (esExoPlayer() ||
			(obj != nil && obj.campos[markerInerteNativo] != nil)) {
			m.avisaInerte("nativo-inerte", nombreInerte(candidatos, obj, nombre))
			clase := "Lcom/google/android/exoplayer2/ExoPlayer;"
			if esMedia3() {
				clase = "Landroidx/media3/exoplayer/ExoPlayer;"
			}
			switch nombre {
			case "Builder":
				clase = "Lcom/google/android/exoplayer2/ExoPlayer$Builder;"
				if esMedia3() {
					clase = "Landroidx/media3/exoplayer/ExoPlayer$Builder;"
				}
			case "fromUri":
				clase = "Lcom/google/android/exoplayer2/MediaItem;"
				if esMedia3() {
					clase = "Landroidx/media3/common/MediaItem;"
				}
			}
			return objetoInerte(clase, markerInerteNativo), true, nil
		}
	case "getSettings":
		// los ajustes de un WebView existen como objeto, pero no hay motor que aplique JavaScript,
		// caché ni almacenamiento: cada llamada sobre ellos se atiende como inerte más abajo.
		if len(vals) == 0 && stubsFrameworkActivos &&
			(esWebView() || (obj != nil && obj.campos[markerInerteWeb] != nil)) {
			m.avisaInerte("webview-inerte", nombreInerte(candidatos, obj, nombre))
			return objetoInerte("Landroid/webkit/WebSettings;", markerInerteWeb), true, nil
		}
	case "loadUrl", "loadData", "loadDataWithBaseURL", "evaluateJavascript":
		// las cuatro formas de cargar contenido son las que pedirían red en un motor real. Aquí no
		// se abre ninguna conexión ni se inventa una página: se acepta la orden y se avisa.
		if stubsFrameworkActivos && (esWebView() ||
			(obj != nil && obj.campos[markerInerteWeb] != nil)) {
			m.avisaInerte("webview-inerte", nombreInerte(candidatos, obj, nombre))
			return nil, true, nil
		}
	case "restat":
		if obj != nil && es("Landroid/os/StatFs;") && proto == "(Ljava/lang/String;)V" && len(vals) == 1 {
			ruta, n, err := m.nodoRom(textoDe(vals[0]), true)
			if err != nil || n == nil || (!m.esRutaPrivadaPropia(ruta) && !m.romActiva().accesoPermitido(ruta, "android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE")) {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "Invalid guest path")
			}
			obj.campos["statfs.ruta"] = ruta
			obj.campos["statfs.total"] = m.romActiva().bloquesTotalesStatFs()
			obj.campos["statfs.libres"] = m.romActiva().bloquesLibresStatFs()
			return nil, true, nil
		}
	case "getBlockSize", "getBlockSizeLong", "getBlockCount", "getBlockCountLong", "getAvailableBlocks", "getAvailableBlocksLong", "getFreeBlocks", "getFreeBlocksLong", "getTotalBytes", "getAvailableBytes", "getFreeBytes":
		if len(vals) == 0 && obj != nil && es("Landroid/os/StatFs;") {
			if _, ok := obj.campos["statfs.ruta"].(string); !ok {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "StatFs no inicializado")
			}
			// Same nominal capacity as the guest profile; free blocks are derived
			// from current Dalvik ROM allocation, never the host disk.
			total, _ := obj.campos["statfs.total"].(int64)
			libres, _ := obj.campos["statfs.libres"].(int64)
			var n int64
			switch nombre {
			case "getBlockSize", "getBlockSizeLong":
				n = bytesBloqueRom
			case "getBlockCount", "getBlockCountLong":
				n = total
			case "getAvailableBlocks", "getAvailableBlocksLong", "getFreeBlocks", "getFreeBlocksLong":
				n = libres
			case "getTotalBytes":
				n = bytesBloqueRom * total
			default:
				n = bytesBloqueRom * libres
			}
			if proto == "()I" {
				return int32(n), true, nil
			}
			if proto == "()J" {
				return n, true, nil
			}
		}
	case "getExternalStorageDirectory", "getExternalStorageState", "isExternalStorageEmulated", "isExternalStorageRemovable", "getExternalStoragePublicDirectory":
		if es("Landroid/os/Environment;") {
			rom := m.romActiva()
			if rom == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "Guest storage unavailable")
			}
			root := rom.almacen
			n := rom.arbol[rom.canonica(root)]
			montado := n != nil && n.directorio
			if nombre == "getExternalStorageDirectory" && proto == "()Ljava/io/File;" && len(vals) == 0 {
				return objetoDeRuta(root), true, nil
			}
			if nombre == "getExternalStoragePublicDirectory" && proto == "(Ljava/lang/String;)Ljava/io/File;" && len(vals) == 1 {
				if esNuloDalvikRef(vals[0]) {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "directory type")
				}
				return objetoDeRuta(root + "/" + textoDe(vals[0])), true, nil
			}
			if nombre == "getExternalStorageState" {
				if proto == "(Ljava/io/File;)Ljava/lang/String;" && len(vals) == 1 {
					f, ok := vals[0].(*objetoDalvik)
					if !ok || f == nil {
						return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "storage path")
					}
					ruta, err := m.rutaCanonicaFile(m.rutaDeFichero(f))
					if err != nil {
						return nil, true, err
					}
					if ruta != root && !strings.HasPrefix(ruta, root+"/") {
						return cadenaObjeto("unknown"), true, nil
					}
				} else if proto != "()Ljava/lang/String;" || len(vals) != 0 {
					break
				}
				if montado {
					return cadenaObjeto("mounted"), true, nil
				}
				return cadenaObjeto("removed"), true, nil
			}
			// El perfil ROM modela un único volumen emulado, no una SD extraíble.
			if proto == "()Z" && len(vals) == 0 {
				if nombre == "isExternalStorageEmulated" {
					return int32(1), true, nil
				}
				if nombre == "isExternalStorageRemovable" {
					return int32(0), true, nil
				}
			}
		}
	case "getCanonicalPath", "getCanonicalFile", "getAbsoluteFile", "isAbsolute":
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") {
			ruta := m.rutaDeFichero(obj)
			if nombre == "isAbsolute" && proto == "()Z" {
				return boolAInt(path.IsAbs(ruta)), true, nil
			}
			if nombre == "getAbsoluteFile" && proto == "()Ljava/io/File;" {
				return objetoDeRuta(rutaAbsolutaFile(ruta)), true, nil
			}
			if nombre == "getCanonicalPath" && proto == "()Ljava/lang/String;" || nombre == "getCanonicalFile" && proto == "()Ljava/io/File;" {
				canonica, err := m.rutaCanonicaFile(ruta)
				if err != nil {
					return nil, true, err
				}
				if nombre == "getCanonicalFile" {
					return objetoDeRuta(canonica), true, nil
				}
				return cadenaObjeto(canonica), true, nil
			}
		}
	case "getParentFile":
		// Igual que getParent, pero entrega OTRO File: MainActivity.a lo guarda como padre y
		// MainActivity.m decide con él si la navegación hacia atrás tiene donde volver. La ruta
		// relativa no tiene padre modelado (no hay directorio de trabajo), así que se devuelve nulo.
		if len(vals) == 0 && proto == "()Ljava/io/File;" && obj != nil && es("Ljava/io/File;") {
			ruta := strings.TrimSuffix(m.rutaDeFichero(obj), "/")
			if !strings.HasPrefix(ruta, "/") {
				return nil, true, nil
			}
			i := strings.LastIndex(ruta, "/")
			if i <= 0 {
				return objetoDeRuta("/"), true, nil
			}
			return objetoDeRuta(ruta[:i]), true, nil
		}
	case "getPath":
		// la ruta que se guardó al construir el File. Sin ruta conocida se devuelve la cadena
		// vacía, nunca el cero: la app encadena `equals` sobre este resultado.
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") {
			ruta, _ := obj.campos["file.ruta"].(string)
			return cadenaObjeto(ruta), true, nil
		}
	case "toPath":
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") &&
			proto == "()Ljava/nio/file/Path;" {
			return &objetoDalvik{clase: "Ljava/nio/file/Path;", campos: map[string]any{
				"path.ruta": path.Clean(m.rutaDeFichero(obj)),
			}}, true, nil
		}
	case "getAbsolutePath", "getParent":
		if obj != nil && len(vals) == 0 && proto == "()Landroid/view/ViewParent;" && (esVista() || es("Landroid/view/ViewGroup;") || m.prog != nil && m.esVistaDelProyecto(obj.clase)) {
			return obj.campos[clavePadreVista], true, nil
		}
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") {
			ruta := strings.TrimSuffix(m.rutaDeFichero(obj), "/")
			if nombre == "getAbsolutePath" {
				return cadenaObjeto(rutaAbsolutaFile(m.rutaDeFichero(obj))), true, nil
			}
			i := strings.LastIndex(ruta, "/")
			if i <= 0 {
				return nil, true, nil
			}
			return cadenaObjeto(ruta[:i]), true, nil
		}
	case "isHidden":
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") && proto == "()Z" {
			ruta := m.rutaDeFichero(obj)
			return boolAInt(ruta != "" && strings.HasPrefix(path.Base(ruta), ".")), true, nil
		}
	case "exists", "isDirectory", "isFile", "canRead", "canWrite", "canExecute":
		if len(vals) == 0 && obj != nil && es("Ljava/util/zip/ZipEntry;") &&
			(nombre == "isDirectory" || nombre == "isFile") {
			directorio := boolDe(obj.campos["zipentry.directory"])
			if nombre == "isDirectory" {
				return boolAInt(directorio), true, nil
			}
			return boolAInt(!directorio), true, nil
		}
		// Cada lectura pasa por el límite de permisos. Sin permiso concedido la respuesta es la
		// denegación (falso o cero) y un aviso; con permiso, el árbol ROM es la única fuente.
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") {
			ruta := m.rutaDeFichero(obj)
			rom := m.romActiva()
			if m.esRutaPrivadaPropia(ruta) {
				_, nodo, err := m.nodoRom(ruta, true)
				if err != nil {
					return int32(0), true, nil
				}
				directorio := m.existeDirectorioPrivado(ruta) || nodo != nil && nodo.directorio
				existe := directorio || nodo != nil
				switch nombre {
				case "exists", "canRead":
					return boolAInt(existe), true, nil
				case "isDirectory":
					return boolAInt(directorio), true, nil
				case "isFile":
					return boolAInt(nodo != nil && !nodo.directorio), true, nil
				case "canWrite":
					return boolAInt(existe), true, nil
				case "canExecute":
					if directorio {
						return boolAInt(true), true, nil
					}
					return boolAInt(nodo != nil && nodo.modo&0111 != 0), true, nil
				}
			}
			permiso := "android.permission.READ_EXTERNAL_STORAGE"
			if nombre == "canWrite" {
				permiso = "android.permission.WRITE_EXTERNAL_STORAGE"
			}
			if !rom.accesoPermitido(ruta, permiso) {
				m.avisoDenegado(nombre, permiso, ruta)
				return int32(0), true, nil
			}
			_, n, err := m.nodoRom(ruta, true)
			if err != nil {
				return int32(0), true, nil
			}
			switch nombre {
			case "exists":
				return boolAInt(n != nil), true, nil
			case "isDirectory":
				return boolAInt(n != nil && n.directorio), true, nil
			case "isFile":
				return boolAInt(n != nil && !n.directorio), true, nil
			case "canRead":
				return boolAInt(n != nil), true, nil
			case "canExecute":
				// El árbol ROM no conserva el modo ejecutable de sus nodos: se falla de forma
				// cerrada en vez de inferirlo solo por la extensión o por la existencia del fichero.
				return int32(0), true, nil
			case "canWrite":
				return boolAInt(n != nil && !n.directorio), true, nil
			default:
				return boolAInt(n != nil), true, nil
			}
		}
	case "listFiles", "list":
		// Sin filtro se devuelve el árbol sembrado tal cual. Con un FileFilter o FilenameFilter se
		// ejecuta su accept sobre cada hijo: solo pasan los aceptados. El permiso y la denegación no
		// cambian; el filtro decide qué hijos se enseñan, no si se puede leer el directorio.
		if (len(vals) == 0 || len(vals) == 1) && obj != nil && es("Ljava/io/File;") {
			ruta := m.rutaDeFichero(obj)
			rom := m.romActiva()
			permiso := "android.permission.READ_EXTERNAL_STORAGE"
			if !rom.accesoPermitido(ruta, permiso) {
				m.avisoDenegado(nombre, permiso, ruta)
			}
			tipo := "[Ljava/lang/String;"
			if nombre == "listFiles" {
				tipo = "[Ljava/io/File;"
			}
			datos := []any{}
			if rom.accesoPermitido(ruta, permiso) {
				if n := rom.arbol[rom.canonica(ruta)]; n != nil && n.directorio {
					for _, hijo := range n.hijos {
						if len(vals) == 1 && !m.aceptaHijoFiltro(vals[0], hijo) {
							continue
						}
						if nombre == "listFiles" {
							datos = append(datos, objetoDeRuta(hijo))
						} else {
							datos = append(datos, cadenaObjeto(hijo[strings.LastIndex(hijo, "/")+1:]))
						}
					}
				}
			}
			return &arregloDalvik{tipo: tipo, datos: datos}, true, nil
		}
	case "mkdir", "mkdirs", "createNewFile", "delete":
		if len(vals) == 0 && obj != nil && es("Ljava/io/File;") {
			ruta := m.rutaDeFichero(obj)
			rom := m.romActiva()
			permiso := "android.permission.WRITE_EXTERNAL_STORAGE"
			privado := m.esRutaPrivadaPropia(ruta)
			if !privado && !rom.accesoPermitido(ruta, permiso) {
				m.avisoDenegado(nombre, permiso, ruta)
				return int32(0), true, nil
			}
			canonica := rom.canonica(ruta)
			if privado {
				canonica = path.Clean(ruta)
			}
			switch nombre {
			case "delete":
				nodo := rom.arbol[canonica]
				if nodo == nil {
					return int32(0), true, nil
				}
				if nodo.directorio && len(nodo.hijos) != 0 {
					return int32(0), true, nil
				}
				rom.borra(canonica)
			case "mkdir":
				if rom.arbol[canonica] != nil || privado && m.existeDirectorioPrivado(canonica) {
					return int32(0), true, nil
				}
				if privado && !m.aseguraDirectoriosPadrePrivados(canonica) {
					return int32(0), true, nil
				}
				if !rom.cabeEnRom(canonica, 1) {
					return int32(0), true, nil
				}
				rom.pone(canonica, true, "")
			case "mkdirs":
				if rom.arbol[canonica] != nil || privado && m.existeDirectorioPrivado(canonica) {
					return int32(0), true, nil
				}
				if privado && !m.aseguraDirectoriosPadrePrivados(canonica) {
					return int32(0), true, nil
				}
				if !rom.cabeEnRom(canonica, 1) {
					return int32(0), true, nil
				}
				rom.pone(canonica, true, "")
			case "createNewFile":
				if rom.arbol[canonica] != nil || privado && m.existeDirectorioPrivado(canonica) {
					return int32(0), true, nil
				}
				if privado && !m.aseguraDirectoriosPadrePrivados(canonica) {
					return 0, true, nuevaExcepcion("Ljava/io/IOException;", "No such file or directory")
				}
				rom.pone(canonica, false, "")
			default:
				if n := rom.arbol[canonica]; n == nil || n.directorio {
					return int32(0), true, nil
				}
			}
			rom.modificada = true
			return int32(1), true, nil
		}
	case "renameTo":
		if len(vals) == 1 && obj != nil && es("Ljava/io/File;") {
			destino, ok := vals[0].(*objetoDalvik)
			if !ok {
				return int32(0), true, nil
			}
			rom := m.romActiva()
			rutaOrigen, rutaDestino := m.rutaDeFichero(obj), m.rutaDeFichero(destino)
			privadoOrigen, privadoDestino := m.esRutaPrivadaPropia(rutaOrigen), m.esRutaPrivadaPropia(rutaDestino)
			// Una app puede mover su propio árbol de datos sin permiso de almacenamiento externo.
			// No se permite cruzar la frontera entre su sandbox y el árbol compartido.
			if privadoOrigen != privadoDestino {
				return int32(0), true, nil
			}
			origen := m.rutaCanonicaRom(rutaOrigen)
			meta := m.rutaCanonicaRom(rutaDestino)
			permiso := "android.permission.WRITE_EXTERNAL_STORAGE"
			if !privadoOrigen && (!rom.accesoPermitido(origen, permiso) || !rom.accesoPermitido(meta, permiso)) {
				m.avisoDenegado(nombre, permiso, m.rutaDeFichero(obj))
				return int32(0), true, nil
			}
			movido := rom.renombra(origen, meta)
			return boolAInt(movido), true, nil
		}
	case "getFilesDir", "getCacheDir", "getDataDir", "getNoBackupFilesDir", "getCodeCacheDir":
		if len(vals) == 0 && esContexto() {
			base := m.baseDatosPrivados()
			if base == "" {
				return nil, true, nil
			}
			ruta := base
			switch nombre {
			case "getFilesDir":
				ruta += "/files"
			case "getCacheDir":
				ruta += "/cache"
			case "getNoBackupFilesDir":
				ruta += "/no_backup"
			case "getCodeCacheDir":
				ruta += "/code_cache"
			}
			return objetoDeRuta(ruta), true, nil
		}
	case "getExternalFilesDirs", "getExternalFilesDir":
		// Un solo almacenamiento: el directorio de ficheros de la app está sembrado en el árbol y
		// se entrega como File, nunca como una ruta del FS del dispositivo.
		if esContexto() {
			rom := m.romActiva()
			base := rom.almacen + "/Android/data/" + paqueteDeLaApp(m) + "/files"
			rom.pone(base, true, "")
			if nombre == "getExternalFilesDirs" {
				return &arregloDalvik{tipo: "[Ljava/io/File;", datos: []any{objetoDeRuta(base)}}, true, nil
			}
			return objetoDeRuta(base), true, nil
		}
	case "valueOf":
		if len(vals) == 1 && es("Ljava/lang/String;") {
			return textoDe(vals[0]), true, nil
		}
		// `Integer.valueOf(I)` crea un Integer con el valor: el objeto existe para que el
		// `intValue()` o el `equals()` siguiente no reciban un receptor nulo.
		if len(vals) == 1 && es("Ljava/lang/Integer;") {
			n, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return &objetoDalvik{clase: "Ljava/lang/Integer;", campos: map[string]any{
				"Ljava/lang/Integer;.value": n,
			}}, true, nil
		}
		if len(vals) == 1 && es("Ljava/lang/Long;") {
			n, err := aInt64(vals[0])
			if err != nil {
				return nil, true, err
			}
			return &objetoDalvik{clase: "Ljava/lang/Long;", campos: map[string]any{
				"Ljava/lang/Long;.value": n,
			}}, true, nil
		}
		// `Boolean.valueOf(Z)` entrega el Boolean cacheado por la JVM: un objeto NO nulo con el bit
		// en su campo. Sin este stub el cero de `Ljava/lang/Boolean;` llegaba como receptor nulo al
		// `booleanValue()` siguiente y el guardián de `invoca` cortaba la ejecución en
		// `CollectionsKt___CollectionsKt.toBooleanArray`. El valor se guarda como int32 de Dalvik,
		// igual que hace `Integer.valueOf`, y el bit sale del propio argumento del dex.
		if len(vals) == 1 && es("Ljava/lang/Boolean;") {
			return &objetoDalvik{clase: "Ljava/lang/Boolean;", campos: map[string]any{
				"Ljava/lang/Boolean;.value": boolAInt(boolDe(vals[0])),
			}}, true, nil
		}
		// `Float.valueOf(F)` boxea el float que las animaciones pasan como Object. Sin el objeto
		// el `check-cast` a Number dejaba nulo y el `floatValue` siguiente cortaba la ejecucion.
		if len(vals) == 1 && es("Ljava/lang/Float;") {
			n, err := aFloat32(vals[0])
			if err != nil {
				return nil, true, err
			}
			return &objetoDalvik{clase: "Ljava/lang/Float;", campos: map[string]any{
				"Ljava/lang/Float;.value": n,
			}}, true, nil
		}
	case "parseBoolean":
		if len(vals) == 1 && es("Ljava/lang/Boolean;") && proto == "(Ljava/lang/String;)Z" {
			return boolAInt(strings.EqualFold(textoDe(vals[0]), "true")), true, nil
		}
	case "getLogger":
		if len(vals) == 1 && es("Ljava/util/logging/Logger;") &&
			proto == "(Ljava/lang/String;)Ljava/util/logging/Logger;" {
			m.avisaAproximacionApi(candidatos, nombre, proto, "java-util-logging-sintetico",
				"Logger.getLogger: se crea un logger local sin handlers del host")
			return &objetoDalvik{clase: "Ljava/util/logging/Logger;", campos: map[string]any{
				"logger.nombre": textoDe(vals[0]),
			}}, true, nil
		}
	case "parseInt":
		if len(vals) >= 1 && es("Ljava/lang/Integer;", "Ljava/lang/Long;") {
			n, err := strconv.ParseInt(strings.TrimSpace(textoDe(vals[0])), 10, 32)
			if err != nil {
				// el framework lanza NumberFormatException, que un `try` del proyecto puede
				// capturar: se lanza con su tipo, no como un fallo del intérprete
				return nil, true, nuevaExcepcion("Ljava/lang/NumberFormatException;",
					`For input string: %q`, textoDe(vals[0]))
			}
			if proto == "(Ljava/lang/String;)J" {
				return n, true, nil
			}
			return int32(n), true, nil
		}
	case "split":
		// `String.split` parte por una expresión regular. Con un argumento descarta los huecos
		// vacíos del final, como el JDK con límite cero: sin este stub el MIME del fichero
		// (`text/plain`) llegaba como null al `aget-object` siguiente y la fila del fichero
		// regular no se añadía. Con dos argumentos se aplica el límite de Java: -1 conserva los
		// huecos finales y un positivo topa el número de partes; `forLanguageTags` de NewPipe
		// troza la cadena de idiomas con `split(",", -1)` y necesita un arreglo de verdad.
		if (len(vals) == 1 || len(vals) == 2) &&
			es("Ljava/lang/String;", "Ljava/lang/CharSequence;") &&
			(len(vals) == 1 || proto == "(Ljava/lang/String;I)[Ljava/lang/String;") {
			s, ok := cadenaDe(receptor)
			if builder, esBuilder := receptor.(*objetoDalvik); esBuilder && builder != nil &&
				(strings.HasSuffix(builder.clase, "Ljava/lang/StringBuilder;") ||
					strings.HasSuffix(builder.claseConcreta, "Ljava/lang/StringBuilder;")) && builder.cadena != nil {
				s, ok = builder.cadena.String(), true
			}
			if !ok {
				return nil, true, fmt.Errorf("split sobre un receptor que no es una cadena")
			}
			patron := textoDe(vals[0])
			limite := 0
			if len(vals) == 2 {
				n, err := aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
				limite = int(n)
			}
			re, err := regexp.Compile(patron)
			if err != nil {
				return nil, true, fmt.Errorf("split con el patrón %q: %w", patron, err)
			}
			huecos := re.FindAllStringIndex(s, -1)
			if limite > 0 && len(huecos) > limite-1 {
				huecos = huecos[:limite-1]
			}
			partes := []string{}
			inicio := 0
			for _, hueco := range huecos {
				partes = append(partes, s[inicio:hueco[0]])
				inicio = hueco[1]
			}
			partes = append(partes, s[inicio:])
			if limite == 0 {
				for len(partes) > 1 && partes[len(partes)-1] == "" {
					partes = partes[:len(partes)-1]
				}
			}
			datos := make([]any, 0, len(partes))
			for _, parte := range partes {
				datos = append(datos, cadenaObjeto(parte))
			}
			return &arregloDalvik{tipo: "[Ljava/lang/String;", datos: datos}, true, nil
		}
	case "substring":
		// `String.substring` cuenta unidades de 16 bits, igual que `length` y `charAt`, y devuelve
		// un String del intérprete. Fuera de rango lanza StringIndexOutOfBoundsException, que un
		// `catch` del proyecto puede capturar en vez de caer en un aviso sin valor.
		if es("Ljava/lang/String;", "Ljava/lang/CharSequence;") && (len(vals) == 1 || len(vals) == 2) {
			s, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("substring sobre un receptor que no es una cadena")
			}
			unidades := unidadesDeCadena(s)
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			inicio, fin := int(i), len(unidades)
			if len(vals) == 2 {
				j, err := aInt32(vals[1])
				if err != nil {
					return nil, true, err
				}
				fin = int(j)
			}
			if inicio < 0 || inicio > fin || fin > len(unidades) {
				return nil, true, nuevaExcepcion("Ljava/lang/StringIndexOutOfBoundsException;",
					"begin %d, end %d, length %d", inicio, fin, len(unidades))
			}
			return cadenaObjeto(string(utf16.Decode(unidades[inicio:fin]))), true, nil
		}
	case "intValue":
		// el valor que `Integer.valueOf` guardó en el objeto. Sin valor sembrado se devuelve el
		// cero del entero, nunca un objeto nulo sobre el que la app seguiría encadenando.
		if len(vals) == 0 && esEntero() {
			if n, ok := obj.campos["Ljava/lang/Integer;.value"].(int32); ok {
				return n, true, nil
			}
			return int32(0), true, nil
		}
	case "longValue":
		if len(vals) == 0 && obj != nil && (strings.HasSuffix(obj.clase, "Ljava/lang/Long;") ||
			strings.HasSuffix(obj.claseConcreta, "Ljava/lang/Long;")) {
			if n, err := aInt64(obj.campos["Ljava/lang/Long;.value"]); err == nil {
				return n, true, nil
			}
			return int64(0), true, nil
		}
	case "booleanValue":
		// el bit que `Boolean.valueOf` guardó en el objeto. La ausencia del campo es el `false`
		// de un Boolean recién creado sin valor sembrado; el receptor nulo NO llega aquí: el
		// guardián de `invoca` lo rechaza antes, igual que antes de este stub.
		if len(vals) == 0 && esBooleano() {
			return boolAInt(boolDe(obj.campos["Ljava/lang/Boolean;.value"])), true, nil
		}
	case "floatValue":
		// el float que `Float.valueOf` guardó en el objeto; `Number.floatValue` lo lee tras un
		// `check-cast` a Number. Sin valor sembrado se devuelve el cero, no un receptor nulo.
		if len(vals) == 0 && obj != nil && (strings.HasSuffix(obj.clase, "Ljava/lang/Float;") ||
			strings.HasSuffix(obj.clase, "Ljava/lang/Number;") ||
			strings.HasSuffix(obj.claseConcreta, "Ljava/lang/Float;")) {
			if n, ok := obj.campos["Ljava/lang/Float;.value"].(float32); ok {
				return n, true, nil
			}
			return float32(0), true, nil
		}
	case "charAt":
		if len(vals) == 1 && es("Ljava/lang/String;", "Ljava/lang/CharSequence;") {
			i, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			s, ok := cadenaDe(receptor)
			if builder, esBuilder := receptor.(*objetoDalvik); esBuilder && builder != nil &&
				(strings.HasSuffix(builder.clase, "Ljava/lang/StringBuilder;") ||
					strings.HasSuffix(builder.claseConcreta, "Ljava/lang/StringBuilder;")) && builder.cadena != nil {
				s, ok = builder.cadena.String(), true
			}
			if !ok {
				return nil, true, fmt.Errorf("charAt sobre un receptor que no es una cadena")
			}
			unidades := unidadesDeCadena(s)
			if int(i) < 0 || int(i) >= len(unidades) {
				return nil, true, fmt.Errorf("charAt con el índice %d fuera de la cadena", i)
			}
			return int32(unidades[i]), true, nil
		}
	case "toCharArray":
		if len(vals) == 0 && es("Ljava/lang/String;") && proto == "()[C" {
			texto, ok := cadenaDe(receptor)
			if !ok {
				return nil, true, fmt.Errorf("String.toCharArray sobre un receptor que no es cadena")
			}
			unidades := unidadesDeCadena(texto)
			datos := make([]any, len(unidades))
			for i, unidad := range unidades {
				datos[i] = int32(unidad)
			}
			return &arregloDalvik{tipo: "[C", datos: datos}, true, nil
		}
	case "openConnection":
		if obj != nil && es("Ljava/net/URL;") {
			// Un objeto inerte de conexión con la URL sembrada: no hay socket ni resolvedor, solo
			// el paso de la intención desde el constructor hasta la familia 5.
			conn := objetoVacio("Ljava/net/URLConnection;")
			if url, ok := obj.campos["red.url"].(string); ok {
				conn.campos["red.url"] = url
			}
			return conn, true, nil
		}
	case "connect":
		if esConexionHTTP() && obj != nil {
			sinRed(obj)
			return nil, true, nil
		}
	case "disconnect":
		if esConexionHTTP() && obj != nil {
			sinRed(obj)
			return nil, true, nil
		}
	case "getResponseCode":
		if esConexionHTTP() && obj != nil {
			if r := sinRed(obj); r != nil {
				return int32(r.Codigo), true, nil
			}
			// Con entorno entregado pero sin respuesta para esta URL, cero: el 200 de antes era
			// inventado y una app podía creer que la petición había salido bien.
			if m.redConEntrada {
				return int32(0), true, nil
			}
			return int32(200), true, nil
		}
	case "getHeaderField":
		if esConexionHTTP() && obj != nil {
			if r := sinRed(obj); r != nil && len(vals) > 0 {
				return cadenaObjeto(r.Cabeceras[textoDe(vals[0])]), true, nil
			}
			return cadenaObjeto(""), true, nil
		}
	case "getInputStream":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Process;") {
			return streamDeProcesoVirtual(obj, "process.stdout"), true, nil
		}
		if esConexionHTTP() && obj != nil {
			// El objeto existe para que la app no pare en un receptor nulo. Sus bytes son los de la
			// respuesta que entregó la página, o ninguno; nunca un cuerpo fabricado aquí.
			cuerpo, lista := "", []any{}
			if r := sinRed(obj); r != nil {
				cuerpo = r.Cuerpo
				for i := 0; i < len(cuerpo); i++ {
					lista = append(lista, byte(cuerpo[i]))
				}
			}
			return &objetoDalvik{clase: "Ljava/io/ByteArrayInputStream;",
				campos: map[string]any{"red.cuerpo": cuerpo}, lista: lista}, true, nil
		}
	case "getNextEntry":
		if len(vals) == 0 && obj != nil && es("Ljava/util/zip/ZipInputStream;") &&
			proto == "()Ljava/util/zip/ZipEntry;" {
			entrada, err := m.siguienteEntradaZipVirtual(obj)
			return entrada, true, err
		}
	case "getErrorStream":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Process;") {
			return streamDeProcesoVirtual(obj, "process.stderr"), true, nil
		}
	case "getOutputStream":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Process;") {
			return &objetoDalvik{clase: "Ljava/io/ByteArrayOutputStream;", campos: map[string]any{
				"process.owner": obj,
			}}, true, nil
		}
	case "read":
		if obj != nil && es("Ljava/io/InputStream;", "Ljava/io/ByteArrayInputStream;",
			"Ljava/io/FileInputStream;", "Ljava/util/zip/ZipInputStream;") {
			if len(vals) == 0 && proto == "()I" {
				if obj.campos["stream.closed"] == true {
					return nil, true, nuevaExcepcion("Ljava/io/IOException;", "Stream closed")
				}
				bytes := bytesDeStreamVirtual(obj)
				offset, _ := aInt32(obj.campos["stream.offset"])
				if offset < 0 || int(offset) >= len(bytes) {
					return int32(-1), true, nil
				}
				obj.campos["stream.offset"] = offset + 1
				return int32(bytes[offset]), true, nil
			}
			if len(vals) == 1 && proto == "([B)I" {
				buffer, ok := vals[0].(*arregloDalvik)
				if !ok || buffer == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "buffer")
				}
				n, err := leeBytesDeStreamVirtual(obj, buffer, 0, int32(longitudArregloDalvik(buffer)))
				return n, true, err
			}
			if len(vals) == 3 && proto == "([BII)I" {
				buffer, ok := vals[0].(*arregloDalvik)
				inicio, errInicio := aInt32(vals[1])
				cuenta, errCuenta := aInt32(vals[2])
				if !ok || errInicio != nil || errCuenta != nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "buffer")
				}
				n, err := leeBytesDeStreamVirtual(obj, buffer, inicio, cuenta)
				return n, true, err
			}
		}
	case "available":
		if len(vals) == 0 && obj != nil && es("Ljava/io/InputStream;", "Ljava/io/ByteArrayInputStream;",
			"Ljava/io/FileInputStream;", "Ljava/util/zip/ZipInputStream;") {
			bytes := bytesDeStreamVirtual(obj)
			offset, _ := aInt32(obj.campos["stream.offset"])
			return int32(max(0, len(bytes)-int(offset))), true, nil
		}
	case "close":
		if len(vals) == 0 && obj != nil && es("Ljava/io/InputStream;", "Ljava/io/ByteArrayInputStream;",
			"Ljava/io/FileInputStream;", "Ljava/util/zip/ZipInputStream;") {
			obj.campos["stream.closed"] = true
			if obj.clase == "Ljava/util/zip/ZipInputStream;" && m.zipReaders != nil {
				delete(m.zipReaders, obj)
			}
			return nil, true, nil
		}
		if len(vals) == 0 && obj != nil && es("Ljava/io/FileOutputStream;") &&
			proto == "()V" {
			if obj.campos["fileOutput.closed"] == true {
				return nil, true, nil
			}
			ruta, _ := obj.campos["fileOutput.path"].(string)
			contenido, _ := obj.campos["fileOutput.bytes"].(*arregloDalvik)
			bytesSalida, err := vistaBytesDeArregloDalvik(contenido)
			if err != nil {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "%v", err)
			}
			if !m.romActiva().cabeEnRom(ruta, (int64(len(bytesSalida))+bytesBloqueRom-1)/bytesBloqueRom) {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "No space left on device")
			}
			m.romActiva().poneBinario(ruta, bytesSalida)
			m.romActiva().modificada = true
			obj.campos["fileOutput.closed"] = true
			return nil, true, nil
		}
		if len(vals) == 0 && obj != nil && es("Ljava/io/BufferedReader;", "Ljava/io/Reader;",
			"Ljava/io/InputStreamReader;") {
			obj.campos["stream.closed"] = true
			return nil, true, nil
		}
	case "readLine":
		if len(vals) == 0 && obj != nil && es("Ljava/io/BufferedReader;") &&
			proto == "()Ljava/lang/String;" {
			lector, _ := obj.campos["buffered.reader"].(*objetoDalvik)
			if lector == nil {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "reader has no decoder")
			}
			stream, _ := lector.campos["reader.input"].(*objetoDalvik)
			if stream == nil {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "reader has no input stream")
			}
			if stream.campos["stream.closed"] == true {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "Stream closed")
			}
			contenido := bytesDeStreamVirtual(stream)
			offset, _ := aInt32(stream.campos["stream.offset"])
			if offset < 0 || int(offset) >= len(contenido) {
				return nil, true, nil
			}
			fin := int(offset)
			for fin < len(contenido) && contenido[fin] != '\n' && contenido[fin] != '\r' {
				fin++
			}
			siguiente := fin
			if siguiente < len(contenido) {
				siguiente++
				if contenido[fin] == '\r' && siguiente < len(contenido) && contenido[siguiente] == '\n' {
					siguiente++
				}
			}
			linea := strings.ToValidUTF8(string(contenido[offset:fin]), "\uFFFD")
			stream.campos["stream.offset"] = int32(siguiente)
			return cadenaObjeto(linea), true, nil
		}
	case "write":
		if obj != nil && es("Ljava/io/FileOutputStream;") {
			if obj.campos["fileOutput.closed"] == true {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "Stream closed")
			}
			buffer, _ := obj.campos["fileOutput.bytes"].(*arregloDalvik)
			if buffer == nil {
				buffer = &arregloDalvik{tipo: "[B", bytes: []byte{}}
			}
			salida, err := vistaBytesDeArregloDalvik(buffer)
			if err != nil {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "%v", err)
			}
			var nuevos []byte
			switch {
			case len(vals) == 1 && proto == "(I)V":
				valor, err := aInt32(vals[0])
				if err != nil {
					return nil, true, nuevaExcepcion("Ljava/io/IOException;", "%v", err)
				}
				nuevos = []byte{byte(valor)}
			case len(vals) == 1 && proto == "([B)V":
				arreglo, ok := vals[0].(*arregloDalvik)
				if !ok || arreglo == nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "buffer")
				}
				nuevos, err = vistaBytesDeArregloDalvik(arreglo)
			case len(vals) == 3 && proto == "([BII)V":
				arreglo, ok := vals[0].(*arregloDalvik)
				inicio, errInicio := aInt32(vals[1])
				cuenta, errCuenta := aInt32(vals[2])
				if !ok || arreglo == nil || errInicio != nil || errCuenta != nil {
					return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "buffer")
				}
				todos, errBytes := vistaBytesDeArregloDalvik(arreglo)
				if errBytes != nil {
					return nil, true, nuevaExcepcion("Ljava/io/IOException;", "%v", errBytes)
				}
				if inicio < 0 || cuenta < 0 || int64(inicio)+int64(cuenta) > int64(len(todos)) {
					return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;",
						"offset=%d length=%d", inicio, cuenta)
				}
				nuevos = todos[inicio : inicio+cuenta]
			default:
				return nil, false, nil
			}
			if err != nil {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "%v", err)
			}
			ruta, _ := obj.campos["fileOutput.path"].(string)
			rom := m.romActiva()
			tamano := int64(len(salida)) + int64(len(nuevos))
			bloques := (tamano + bytesBloqueRom - 1) / bytesBloqueRom
			if !rom.cabeEnRom(ruta, bloques) {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "No space left on device")
			}
			buffer.bytes = append(salida, nuevos...)
			rom.poneBinario(ruta, buffer.bytes)
			rom.modificada = true
			obj.campos["fileOutput.bytes"] = buffer
			return nil, true, nil
		}
	case "flush":
		if len(vals) == 0 && obj != nil && es("Ljava/io/OutputStream;", "Ljava/io/FileOutputStream;") {
			return nil, true, nil
		}
	case "writeObject":
		if len(vals) == 1 && obj != nil && es("Ljava/io/ObjectOutputStream;") &&
			proto == "(Ljava/lang/Object;)V" {
			m.avisaAproximacionApi(candidatos, nombre, proto, "serializacion-java-no-disponible",
				"ObjectOutputStream.writeObject: Java Object Serialization no está implementada; se devuelve IOException, sin fabricar bytes")
			return nil, true, nuevaExcepcion("Ljava/io/IOException;",
				"Java Object Serialization is outside the Go preview subset")
		}
	case "waitFor", "exitValue":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Process;") {
			status, _ := aInt32(obj.campos["process.exitCode"])
			return status, true, nil
		}
	case "isAlive":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Process;") {
			return int32(0), true, nil
		}
	case "destroy", "destroyForcibly":
		if len(vals) == 0 && obj != nil && es("Ljava/lang/Process;") {
			obj.campos["process.destroyed"] = true
			if nombre == "destroyForcibly" {
				return obj, true, nil
			}
			return nil, true, nil
		}
	case "newCall":
		if esOkHttp() {
			sinRed(obj)
			return objetoVacio("Lokhttp3/Call;"), true, nil
		}
	case "body":
		if esOkHttp() && obj != nil {
			sinRed(obj)
			return objetoVacio("Lokhttp3/ResponseBody;"), true, nil
		}
	case "string":
		if esOkHttp() && obj != nil {
			if r := sinRed(obj); r != nil {
				return cadenaObjeto(r.Cuerpo), true, nil
			}
			return cadenaObjeto(""), true, nil
		}
	}
	// Las API inertes se atienden por la marca del objeto, no por una lista de métodos: cualquier
	// llamada posterior devuelve el cero del tipo cuando es primitivo, una cadena vacía cuando el
	// retorno es texto y una referencia sintética del tipo declarado cuando es un objeto. Así una
	// cadena de ExoPlayer o de WebView sigue viva sin ejecutar código nativo ni pedir red, y cada
	// familia deja su aviso en vez de caer en el genérico «no está en el dex ni en los stubs».
	if obj != nil && stubsFrameworkActivos {
		familia, marca := "", ""
		switch {
		case obj.campos[markerInerteWeb] != nil:
			familia, marca = "webview-inerte", markerInerteWeb
		case obj.campos[markerInerteNativo] != nil:
			familia, marca = "nativo-inerte", markerInerteNativo
		}
		if familia != "" {
			m.avisaInerte(familia, nombreInerte(candidatos, obj, nombre))
			retorno := ""
			if i := strings.LastIndex(proto, ")"); i >= 0 {
				retorno = proto[i+1:]
			}
			if retorno == "V" {
				return nil, true, nil
			}
			if v := valorCero(retorno); v != nil {
				return v, true, nil
			}
			if retorno == "Ljava/lang/String;" || retorno == "Ljava/lang/CharSequence;" {
				return cadenaObjeto(""), true, nil
			}
			if retorno == "" {
				return nil, true, nil
			}
			// un retorno de arreglo (`[I`, `[Ljava/lang/String;`…) no es un objeto corriente: lleva
			// `lista` vacía para que `array-length` y `aget` lean cero elementos sin inventar
			// contenido ni confundirlo con un receptor nulo.
			if strings.HasPrefix(retorno, "[") {
				return &objetoDalvik{clase: retorno, campos: map[string]any{
					marca: retorno,
				}, lista: []any{}}, true, nil
			}
			return objetoInerte(retorno, marca), true, nil
		}
	}
	return nil, false, nil
}

// --- operaciones ----------------------------------------------------------------------------

func aInt32(v any) (int32, error) {
	switch x := v.(type) {
	case int32:
		return x, nil
	case int64:
		return int32(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case nil:
		return 0, fmt.Errorf("el registro está vacío y se esperaba un entero")
	}
	return 0, fmt.Errorf("el registro guarda %T y se esperaba un entero", v)
}

func aInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case int32:
		return int64(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case nil:
		return 0, fmt.Errorf("el registro está vacío y se esperaba un long")
	}
	return 0, fmt.Errorf("el registro guarda %T y se esperaba un long", v)
}

func aFloat32(v any) (float32, error) {
	switch x := v.(type) {
	case float32:
		return x, nil
	case int32:
		// un registro no está tipado: el patrón de bits de un `const` puede ser un float
		return math.Float32frombits(uint32(x)), nil
	case nil:
		return 0, fmt.Errorf("el registro está vacío y se esperaba un float")
	}
	return 0, fmt.Errorf("el registro guarda %T y se esperaba un float", v)
}

func aFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case int64:
		return math.Float64frombits(uint64(x)), nil
	case nil:
		return 0, fmt.Errorf("el registro está vacío y se esperaba un double")
	}
	return 0, fmt.Errorf("el registro guarda %T y se esperaba un double", v)
}

func boolAInt(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// esReferencia: lo que se compara por identidad en Dalvik.
func esReferencia(v any) bool {
	switch v.(type) {
	case nil, *objetoDalvik, *arregloDalvik, string:
		return true
	}
	return false
}

// igualesDalvik es el `==` de Dalvik: identidad para objetos y arreglos, contenido para cadenas.
func igualesDalvik(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch x := a.(type) {
	case *objetoDalvik:
		y, ok := b.(*objetoDalvik)
		if ok && x != nil && y != nil {
			// The guest has one class loader. A Class literal and a reflection result naming
			// the same defined type denote the same Class, not two independent instances.
			if tipo := claseDeLiteral(x); tipo != "" && tipo == claseDeLiteral(y) {
				return true
			}
		}
		return ok && x == y
	case *arregloDalvik:
		y, ok := b.(*arregloDalvik)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	}
	return false
}

func (m *maquinaDalvik) comparaIf(op byte, a, b any) (bool, error) {
	if op == 0x32 || op == 0x33 { // if-eq / if-ne
		eq := false
		// en Dalvik el registro nulo y el cero entero son el mismo patrón de bits: `if-eqz` sobre una
		// referencia compara con null e `if (x != null)` llega aquí con el cero como otro operando
		if (a == nil && b == int32(0)) || (b == nil && a == int32(0)) {
			eq = true
		} else if esReferencia(a) || esReferencia(b) {
			eq = igualesDalvik(a, b)
		} else {
			av, err := aInt64(a)
			if err != nil {
				return false, err
			}
			bv, err := aInt64(b)
			if err != nil {
				return false, err
			}
			eq = av == bv
		}
		if op == 0x32 {
			return eq, nil
		}
		return !eq, nil
	}
	av, err := aInt64(a)
	if err != nil {
		return false, err
	}
	bv, err := aInt64(b)
	if err != nil {
		return false, err
	}
	switch op {
	case 0x34: // if-lt
		return av < bv, nil
	case 0x35: // if-ge
		return av >= bv, nil
	case 0x36: // if-gt
		return av > bv, nil
	case 0x37: // if-le
		return av <= bv, nil
	}
	return false, fmt.Errorf("comparación %#02x desconocida", op)
}

func (m *maquinaDalvik) compara(op byte, a, b any) (int, error) {
	switch op {
	case 0x2d, 0x2e: // cmpl-float / cmpg-float
		av, err := aFloat32(a)
		if err != nil {
			return 0, err
		}
		bv, err := aFloat32(b)
		if err != nil {
			return 0, err
		}
		if math.IsNaN(float64(av)) || math.IsNaN(float64(bv)) {
			if op == 0x2d {
				return -1, nil
			}
			return 1, nil
		}
		return cmpFloat(float64(av), float64(bv)), nil
	case 0x2f, 0x30: // cmpl-double / cmpg-double
		av, err := aFloat64(a)
		if err != nil {
			return 0, err
		}
		bv, err := aFloat64(b)
		if err != nil {
			return 0, err
		}
		if math.IsNaN(av) || math.IsNaN(bv) {
			if op == 0x2f {
				return -1, nil
			}
			return 1, nil
		}
		return cmpFloat(av, bv), nil
	case 0x31: // cmp-long
		av, err := aInt64(a)
		if err != nil {
			return 0, err
		}
		bv, err := aInt64(b)
		if err != nil {
			return 0, err
		}
		switch {
		case av < bv:
			return -1, nil
		case av > bv:
			return 1, nil
		}
		return 0, nil
	}
	return 0, fmt.Errorf("comparación %#02x desconocida", op)
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// unaria ejecuta las conversiones y los negados/notados de 12x.
func unaria(op byte, v any) (any, int, error) {
	switch op {
	case 0x7b: // neg-int
		x, err := aInt32(v)
		return -x, 1, err
	case 0x7c: // not-int
		x, err := aInt32(v)
		return ^x, 1, err
	case 0x7d: // neg-long
		x, err := aInt64(v)
		return -x, 2, err
	case 0x7e: // not-long
		x, err := aInt64(v)
		return ^x, 2, err
	case 0x7f: // neg-float
		x, err := aFloat32(v)
		return -x, 1, err
	case 0x80: // neg-double
		x, err := aFloat64(v)
		return -x, 2, err
	case 0x81: // int-to-long
		x, err := aInt32(v)
		return int64(x), 2, err
	case 0x82: // int-to-float
		x, err := aInt32(v)
		return float32(x), 1, err
	case 0x83: // int-to-double
		x, err := aInt32(v)
		return float64(x), 2, err
	case 0x84: // long-to-int
		x, err := aInt64(v)
		return int32(x), 1, err
	case 0x85: // long-to-float
		x, err := aInt64(v)
		return float32(x), 1, err
	case 0x86: // long-to-double
		x, err := aInt64(v)
		return float64(x), 2, err
	case 0x87: // float-to-int
		x, err := aFloat32(v)
		return javaFloatToInt(float64(x)), 1, err
	case 0x88: // float-to-long
		x, err := aFloat32(v)
		return javaFloatToLong(float64(x)), 2, err
	case 0x89: // float-to-double
		x, err := aFloat32(v)
		return float64(x), 2, err
	case 0x8a: // double-to-int
		x, err := aFloat64(v)
		return javaFloatToInt(float64(x)), 1, err
	case 0x8b: // double-to-long
		x, err := aFloat64(v)
		return javaFloatToLong(float64(x)), 2, err
	case 0x8c: // double-to-float
		x, err := aFloat64(v)
		return float32(x), 1, err
	case 0x8d: // int-to-byte
		x, err := aInt32(v)
		return int32(int8(x)), 1, err
	case 0x8e: // int-to-char
		x, err := aInt32(v)
		return int32(uint16(x)), 1, err
	case 0x8f: // int-to-short
		x, err := aInt32(v)
		return int32(int16(x)), 1, err
	}
	return nil, 1, fmt.Errorf("unario %#02x desconocido", op)
}

// binaria ejecuta las operaciones de 23x. El desplazamiento del int va enmascarado a cinco bits y el
// del long a seis, como manda Dalvik, no como deja el hardware.
func binaria(op byte, a, b any) (any, int, error) {
	switch {
	case op >= 0x90 && op <= 0x9a: // int
		x, err := aInt32(a)
		if err != nil {
			return nil, 1, err
		}
		y, err := aInt32(b)
		if err != nil {
			return nil, 1, err
		}
		v, err := entera(op-0x90, x, y)
		return v, 1, err
	case op >= 0x9b && op <= 0xa5: // long
		x, err := aInt64(a)
		if err != nil {
			return nil, 2, err
		}
		y, err := aInt64(b)
		if err != nil {
			return nil, 2, err
		}
		v, err := larga(op-0x9b, x, y)
		return v, 2, err
	case op >= 0xa6 && op <= 0xaa: // float
		x, err := aFloat32(a)
		if err != nil {
			return nil, 1, err
		}
		y, err := aFloat32(b)
		if err != nil {
			return nil, 1, err
		}
		v, err := flotante(op-0xa6, x, y)
		return v, 1, err
	case op >= 0xab && op <= 0xaf: // double
		x, err := aFloat64(a)
		if err != nil {
			return nil, 2, err
		}
		y, err := aFloat64(b)
		if err != nil {
			return nil, 2, err
		}
		v, err := doble(op-0xab, x, y)
		return v, 2, err
	}
	return nil, 1, fmt.Errorf("binaria %#02x desconocida", op)
}

// Las operaciones se nombran por su índice dentro de la familia: 0 suma, 1 resta, 2 producto, 3
// división, 4 resto, 5 and, 6 or, 7 xor, 8 desplazamiento a la izquierda, 9 a la derecha con signo
// y 10 a la derecha sin signo.
func entera(k byte, a, b int32) (int32, error) {
	switch k {
	case 0:
		return a + b, nil
	case 1:
		return a - b, nil
	case 2:
		return a * b, nil
	case 3:
		if b == 0 {
			return 0, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
		}
		return a / b, nil
	case 4:
		if b == 0 {
			return 0, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
		}
		return a % b, nil
	case 5:
		return a & b, nil
	case 6:
		return a | b, nil
	case 7:
		return a ^ b, nil
	case 8:
		return a << (uint32(b) & 31), nil
	case 9:
		return a >> (uint32(b) & 31), nil
	case 10:
		return int32(uint32(a) >> (uint32(b) & 31)), nil
	}
	return 0, fmt.Errorf("operación entera %d desconocida", k)
}

func larga(k byte, a, b int64) (int64, error) {
	switch k {
	case 0:
		return a + b, nil
	case 1:
		return a - b, nil
	case 2:
		return a * b, nil
	case 3:
		if b == 0 {
			return 0, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
		}
		return a / b, nil
	case 4:
		if b == 0 {
			return 0, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
		}
		return a % b, nil
	case 5:
		return a & b, nil
	case 6:
		return a | b, nil
	case 7:
		return a ^ b, nil
	case 8:
		return a << (uint64(b) & 63), nil
	case 9:
		return a >> (uint64(b) & 63), nil
	case 10:
		return int64(uint64(a) >> (uint64(b) & 63)), nil
	}
	return 0, fmt.Errorf("operación de long %d desconocida", k)
}

func flotante(k byte, a, b float32) (float32, error) {
	switch k {
	case 0:
		return a + b, nil
	case 1:
		return a - b, nil
	case 2:
		return a * b, nil
	case 3:
		return a / b, nil
	case 4:
		return float32(math.Mod(float64(a), float64(b))), nil
	}
	return 0, nil
}

func doble(k byte, a, b float64) (float64, error) {
	switch k {
	case 0:
		return a + b, nil
	case 1:
		return a - b, nil
	case 2:
		return a * b, nil
	case 3:
		return a / b, nil
	case 4:
		return math.Mod(a, b), nil
	}
	return 0, nil
}

// enteraLit es el `lit16`/`lit8`: los mismos índices que `entera`, con la resta invertida
// (`rsub-int` es el literal menos el registro) y los desplazamientos al final.
func enteraLit(k byte, valor any, lit int32) (int32, error) {
	a, err := aInt32(valor)
	if err != nil {
		return 0, err
	}
	switch k {
	case 0:
		return a + lit, nil
	case 1:
		return lit - a, nil
	case 2:
		return a * lit, nil
	case 3:
		if lit == 0 {
			return 0, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
		}
		return a / lit, nil
	case 4:
		if lit == 0 {
			return 0, nuevaExcepcion("Ljava/lang/ArithmeticException;", "/ by zero")
		}
		return a % lit, nil
	case 5:
		return a & lit, nil
	case 6:
		return a | lit, nil
	case 7:
		return a ^ lit, nil
	case 8:
		return a << (uint32(lit) & 31), nil
	case 9:
		return a >> (uint32(lit) & 31), nil
	case 10:
		return int32(uint32(a) >> (uint32(lit) & 31)), nil
	}
	return 0, fmt.Errorf("operación con literal %d desconocida", k)
}

// intentExtrasDalvik modela los extras primitivos de un Intent propio. El Bundle vive
// en campos para conservarlo con la identidad del Intent y el snapshot de la sesión.
// No implementa Parcelable, Serializable, IPC ni serialización entre procesos.
func intentExtrasDalvik(obj *objetoDalvik, nombre, proto string, vals []any) (any, bool, error) {
	if obj == nil || obj.clase != "Landroid/content/Intent;" {
		return nil, false, nil
	}
	const campo = "intent.extras"
	const sigClave = "(Ljava/lang/String;"
	const sigIntent = ")Landroid/content/Intent;"
	b, _ := obj.campos[campo].(*objetoDalvik)
	asegura := func() *objetoDalvik {
		if b == nil {
			b = &objetoDalvik{clase: "Landroid/os/Bundle;", campos: map[string]any{}, bundle: map[string]any{}}
			if obj.campos == nil {
				obj.campos = map[string]any{}
			}
			obj.campos[campo] = b
		}
		return b
	}
	if nombre == "getExtras" && proto == "()Landroid/os/Bundle;" && len(vals) == 0 {
		if b == nil {
			return nil, true, nil
		}
		copia := &objetoDalvik{clase: "Landroid/os/Bundle;", campos: map[string]any{}, bundle: map[string]any{}}
		for k, v := range b.bundle {
			copia.bundle[k] = v
		}
		return copia, true, nil
	}
	if nombre == "putExtras" && proto == "(Landroid/os/Bundle;)Landroid/content/Intent;" && len(vals) == 1 {
		if esNuloDalvikRef(vals[0]) {
			return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "extras")
		}
		otro, ok := vals[0].(*objetoDalvik)
		if !ok || otro.clase != "Landroid/os/Bundle;" {
			return nil, false, nil
		}
		for k, v := range otro.bundle {
			asegura().bundle[k] = v
		}
		return obj, true, nil
	}
	if len(vals) == 0 {
		return nil, false, nil
	}
	if esNuloDalvikRef(vals[0]) {
		return nil, false, nil
	} // claves null no modeladas
	clave, ok := cadenaDe(vals[0])
	if !ok {
		return nil, false, nil
	}
	var v any
	var existe bool
	if b != nil {
		v, existe = b.bundle[clave]
	}
	switch nombre {
	case "putExtra":
		if len(vals) != 2 {
			return nil, false, nil
		}
		var valor any
		switch proto {
		case sigClave + "Ljava/lang/String;" + sigIntent:
			if !esNuloDalvikRef(vals[1]) {
				s, ok := cadenaDe(vals[1])
				if !ok {
					return nil, false, nil
				}
				valor = s
			}
		case sigClave + "I" + sigIntent:
			n, err := aInt32(vals[1])
			if err != nil {
				return nil, true, err
			}
			valor = n
		case sigClave + "J" + sigIntent:
			n, err := aInt64(vals[1])
			if err != nil {
				return nil, true, err
			}
			valor = n
		case sigClave + "Z" + sigIntent:
			valor = boolDe(vals[1])
		default:
			return nil, false, nil
		}
		asegura().bundle[clave] = valor
		return obj, true, nil
	case "hasExtra":
		if proto == sigClave+")Z" && len(vals) == 1 {
			return boolAInt(existe), true, nil
		}
	case "removeExtra":
		if proto == sigClave+")V" && len(vals) == 1 {
			if b != nil {
				delete(b.bundle, clave)
				if len(b.bundle) == 0 {
					delete(obj.campos, campo)
				}
			}
			return nil, true, nil
		}
	case "getStringExtra":
		if proto == sigClave+")Ljava/lang/String;" && len(vals) == 1 {
			if s, ok := v.(string); ok {
				return cadenaObjeto(s), true, nil
			}
			return nil, true, nil
		}
	case "getIntExtra":
		if proto == sigClave+"I)I" && len(vals) == 2 {
			if n, ok := v.(int32); ok {
				return n, true, nil
			}
			n, err := aInt32(vals[1])
			return n, true, err
		}
	case "getLongExtra":
		if proto == sigClave+"J)J" && len(vals) == 2 {
			if n, ok := v.(int64); ok {
				return n, true, nil
			}
			n, err := aInt64(vals[1])
			return n, true, err
		}
	case "getBooleanExtra":
		if proto == sigClave+"Z)Z" && len(vals) == 2 {
			if n, ok := v.(bool); ok {
				return boolAInt(n), true, nil
			}
			return boolAInt(boolDe(vals[1])), true, nil
		}
	}
	return nil, false, nil
}

// D17: Window owns its mutable attributes. setAttributes copies into the same
// LayoutParams object, as Window does; direct field writes are visible to the next call.
const windowParamsD17 = "Landroid/view/WindowManager$LayoutParams;"

func initWindowParamsD17(p *objetoDalvik) {
	if p.campos == nil {
		p.campos = map[string]any{}
	}
	for k, v := range map[string]any{"width": int32(-1), "height": int32(-1), "type": int32(2), "format": int32(-1), "flags": int32(0), "gravity": int32(0), "layoutInDisplayCutoutMode": int32(0), "softInputMode": int32(0), "alpha": float32(1), "dimAmount": float32(1), "screenBrightness": float32(-1), "buttonBrightness": float32(-1)} {
		p.campos[windowParamsD17+"."+k] = v
	}
	for _, k := range []string{"width", "height"} {
		p.campos["Landroid/view/ViewGroup$LayoutParams;."+k] = int32(-1)
		p.campos["android/view/ViewGroup$LayoutParams."+k] = int32(-1)
	}
}
func windowAttributesD17(w *objetoDalvik) *objetoDalvik {
	if w.campos == nil {
		w.campos = map[string]any{}
	}
	p, _ := w.campos["ventana.attributes"].(*objetoDalvik)
	if p == nil {
		p = &objetoDalvik{clase: windowParamsD17}
		initWindowParamsD17(p)
		w.campos["ventana.attributes"] = p
	}
	return p
}
func (m *maquinaDalvik) windowD17(w *objetoDalvik, name, proto string, vals []any) (any, bool, error) {
	p := windowAttributesD17(w)
	set := func(k string, v any) {
		p.campos[windowParamsD17+"."+k] = v
		if k == "width" || k == "height" {
			p.campos["Landroid/view/ViewGroup$LayoutParams;."+k] = v
			p.campos["android/view/ViewGroup$LayoutParams."+k] = v
		}
	}
	switch name {
	case "getAttributes":
		if proto == "()"+windowParamsD17 && len(vals) == 0 {
			return p, true, nil
		}
	case "setAttributes":
		if proto == "("+windowParamsD17+")V" && len(vals) == 1 {
			a, _ := vals[0].(*objetoDalvik)
			if a == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "Window.setAttributes")
			}
			if a != p {
				for k, v := range a.campos {
					p.campos[k] = v
				}
			}
			return nil, true, m.notifyWindowAttrsD17(w, p)
		}
	case "setFlags", "addFlags", "clearFlags":
		if (name == "setFlags" && proto == "(II)V" && len(vals) == 2) || (name != "setFlags" && proto == "(I)V" && len(vals) == 1) {
			v, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			mask := v
			if name == "setFlags" {
				mask, e = aInt32(vals[1])
				if e != nil {
					return nil, true, e
				}
			}
			if name == "clearFlags" {
				v = 0
			}
			old, _ := aInt32(p.campos[windowParamsD17+".flags"])
			set("flags", (old&^mask)|(v&mask))
			return nil, true, m.notifyWindowAttrsD17(w, p)
		}
	case "setLayout":
		if proto == "(II)V" && len(vals) == 2 {
			set("width", vals[0])
			set("height", vals[1])
			return nil, true, m.notifyWindowAttrsD17(w, p)
		}
	case "setDimAmount":
		if proto == "(F)V" && len(vals) == 1 {
			set("dimAmount", vals[0])
			return nil, true, m.notifyWindowAttrsD17(w, p)
		}
	case "setSoftInputMode", "setGravity", "setType", "setFormat":
		if proto == "(I)V" && len(vals) == 1 {
			k := map[string]string{"setSoftInputMode": "softInputMode", "setGravity": "gravity", "setType": "type", "setFormat": "format"}[name]
			set(k, vals[0])
			return nil, true, m.notifyWindowAttrsD17(w, p)
		}
	}
	return nil, false, nil
}
func (m *maquinaDalvik) notifyWindowAttrsD17(w, p *objetoDalvik) error {
	cb, _ := w.campos["ventana.callback"].(*objetoDalvik)
	if cb == nil {
		return nil
	}
	sig := "(" + windowParamsD17 + ")V"
	if met := m.buscaMetodo(cb.clase, "onWindowAttributesChanged", sig); met != nil && met.item != nil {
		_, e := m.ejecutaCuerpo(cb.clase, met, []any{cb, p}, []string{cb.clase, windowParamsD17})
		return e
	}
	return nil
}

// D17: each inflated XML element is represented by a distinct object. The root
// and custom children execute their declared constructors instead of being cast
// from a placeholder View. The old path remains for synthetic test models without APKs.
func inflaterD17(ctx *objetoDalvik) *objetoDalvik {
	if ctx.campos == nil {
		ctx.campos = map[string]any{}
	}
	if x, ok := ctx.campos["context.inflaterD17"].(*objetoDalvik); ok && x != nil {
		return x
	}
	x := &objetoDalvik{clase: "Landroid/view/LayoutInflater;", campos: map[string]any{"layoutInflater.context": ctx}}
	ctx.campos["context.inflaterD17"] = x
	return x
}

func (m *maquinaDalvik) inflateD17(layout uint32, ctx any, parent *objetoDalvik, attach bool, inflater *objetoDalvik) (*objetoDalvik, error) {
	t := m.tabla
	if m.tablaInflado != nil {
		t = m.tablaInflado
	}
	if t == nil {
		return nil, nil
	}
	active := map[uint32]bool{}
	budget := 4096
	var open func(uint32, *objetoDalvik, bool) (*objetoDalvik, error)
	var build func(*elementoLeido, *contextoVista, *objetoDalvik, bool) (*objetoDalvik, error)
	add := func(p, v *objetoDalvik) {
		v.campos[clavePadreVista] = p
		p.hijosCodigo = append(p.hijosCodigo, v)
		if p.vistas == nil {
			p.vistas = map[uint32]*objetoDalvik{}
		}
		if v.id != 0 && v.id != 0xffffffff {
			p.vistas[v.id] = v
		}
	}
	open = func(id uint32, p *objetoDalvik, att bool) (*objetoDalvik, error) {
		if active[id] || len(active) >= 32 {
			return nil, nuevaExcepcion("Landroid/view/InflateException;", "recursive layout %#x", id)
		}
		active[id] = true
		defer delete(active, id)
		route, e := rutaDeLayoutPorId(t, id)
		if e != nil || route == "" {
			return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "layout %#x", id)
		}
		data, e := entradaDeZip(m.apk, route)
		if e != nil {
			return nil, e
		}
		ax, e := leeAXML(data)
		if e != nil {
			return nil, e
		}
		c := &contextoVista{axml: ax, tabla: t}
		root, e := c.arbol()
		if e != nil {
			return nil, e
		}
		if root.nombre == "merge" {
			if p == nil || !att {
				return nil, nuevaExcepcion("Landroid/view/InflateException;", "merge requires a root and attachToRoot")
			}
			for _, h := range root.hijos {
				if _, e := build(h, c, p, true); e != nil {
					return nil, e
				}
			}
			return p, nil
		}
		v, e := build(root, c, p, att)
		if e != nil {
			return nil, e
		}
		v.layoutID = id
		return v, nil
	}
	build = func(e *elementoLeido, c *contextoVista, p *objetoDalvik, att bool) (*objetoDalvik, error) {
		budget--
		if budget < 0 {
			return nil, nuevaExcepcion("Landroid/view/InflateException;", "layout budget exceeded")
		}
		if e.nombre == "include" {
			a, ok := e.atributo("", "layout")
			if !ok || a.tipo != tipoReferencia {
				return nil, nuevaExcepcion("Landroid/view/InflateException;", "include without layout")
			}
			v, err := open(a.datos, p, true)
			if err != nil {
				return nil, err
			}
			if v == p {
				return v, nil
			} // merge inserted its children directly
			if id, ok := e.atributo(uriDeRecursos, "id"); ok {
				if p != nil && p.vistas[v.id] == v {
					delete(p.vistas, v.id)
				}
				v.id = id.datos
				if p != nil && p.vistas != nil {
					p.vistas[v.id] = v
				}
			}
			if vis, ok := e.atributo(uriDeRecursos, "visibility"); ok {
				v.campos["vista.visibilidad"] = int32(vis.datos)
			}
			return v, nil
		}
		name := e.nombre
		if name == "view" {
			if a, ok := e.atributo("", "class"); ok {
				name = c.texto(a)
			}
		}
		desc := descriptorClaseManifest(name)
		if !strings.Contains(name, ".") {
			prefix := "android.widget."
			switch name {
			case "View", "ViewGroup", "ViewStub", "SurfaceView", "TextureView":
				prefix = "android.view."
			case "WebView":
				prefix = "android.webkit."
			}
			desc = descriptorClaseManifest(prefix + name)
		}
		id := uint32(0xffffffff)
		if a, ok := e.atributo(uriDeRecursos, "id"); ok {
			id = a.datos
		}
		attributes := map[uint32]valor{}
		for _, a := range e.attrs {
			if a.id != 0 {
				attributes[a.id] = a.valor
			}
		}
		attrs := &objetoDalvik{clase: "Landroid/util/AttributeSet;", id: id, campos: map[string]any{"attributeSet.valores": attributes, "attributeSet.atributos": append([]atributoLeido(nil), e.attrs...), "attributeSet.contextD17": c}}
		if a, ok := e.atributo("", "style"); ok && a.tipo == tipoReferencia {
			attrs.campos["attributeSet.style"] = int32(a.datos)
		}
		var v *objetoDalvik
		factoryBuilt := false
		if inflater != nil {
			for _, f := range []struct {
				key, sig string
				args     []any
				types    []string
			}{
				{"layoutInflater.mFactory2", "(Landroid/view/View;Ljava/lang/String;Landroid/content/Context;Landroid/util/AttributeSet;)Landroid/view/View;", []any{p, cadenaObjeto(name), ctx, attrs}, []string{"Landroid/view/View;", "Ljava/lang/String;", "Landroid/content/Context;", "Landroid/util/AttributeSet;"}},
				{"layoutInflater.factory", "(Ljava/lang/String;Landroid/content/Context;Landroid/util/AttributeSet;)Landroid/view/View;", []any{cadenaObjeto(name), ctx, attrs}, []string{"Ljava/lang/String;", "Landroid/content/Context;", "Landroid/util/AttributeSet;"}},
			} {
				if cb, ok := inflater.campos[f.key].(*objetoDalvik); ok && cb != nil {
					owner := cb.clase
					if cb.claseConcreta != "" {
						owner = cb.claseConcreta
					}
					if met := m.buscaMetodo(owner, "onCreateView", f.sig); met != nil && met.item != nil {
						args := append([]any{cb}, f.args...)
						types := append([]string{owner}, f.types...)
						r, err := m.ejecutaCuerpo(owner, met, args, types)
						if err != nil {
							return nil, err
						}
						v, _ = r.(*objetoDalvik)
						if v != nil {
							factoryBuilt = true
							desc = ownerOfD17(v)
							break
						}
					}
				}
			}
		}
		if v == nil {
			v = &objetoDalvik{clase: desc, campos: map[string]any{}, vistas: map[uint32]*objetoDalvik{}}
		}
		if v.campos == nil {
			v.campos = map[string]any{}
		}
		v.id = id
		v.campos["vista.attributeSet"] = attrs
		v.campos["layoutInflater.context"] = ctx
		v.campos["vista.infladaD17"] = true
		if a, ok := e.atributo(uriDeRecursos, "layoutDirection"); ok {
			v.campos["vista.layoutDirectionD18"] = int32(a.datos)
		}
		if a, ok := e.atributo(uriDeRecursos, "text"); ok {
			v.texto = c.texto(a)
		}
		if a, ok := e.atributo(uriDeRecursos, "hint"); ok {
			v.pista = c.texto(a)
		}
		if a, ok := e.atributo(uriDeRecursos, "visibility"); ok {
			v.campos["vista.visibilidad"] = int32(a.datos)
		}
		if a, ok := e.atributo(uriDeRecursos, "enabled"); ok {
			v.campos["vista.enabledD17"] = a.datos != 0
		}
		if a, ok := e.atributo(uriDeRecursos, "checked"); ok {
			v.marcado = a.datos != 0
			v.marcadoPuesto = true
		}
		var st map[uint32]valor
		if a, ok := e.atributo("", "style"); ok && a.tipo == tipoReferencia {
			st = c.valoresDeEstilo(a.datos, 0)
		}
		context, _ := ctx.(*objetoDalvik)
		theme := m.temaSintetico(context)
		if a, ok := valorDeVista(e, st, "textColor", idVistaTextColor); ok {
			if list, err := m.colorListD16(t, theme, a, 0); err == nil {
				v.campos["vista.textColorsD17"] = colorObjectD16(list)
			}
		}

		if cl := m.prog.clases[desc]; !factoryBuilt && cl != nil && m.esVistaDelProyecto(desc) {
			if err := m.inicializaClaseConError(cl); err != nil {
				return nil, err
			}
			sig := "(Landroid/content/Context;Landroid/util/AttributeSet;)V"
			met := cl.metodos["<init>"+sig]
			if met == nil || met.item == nil {
				return nil, nuevaExcepcion("Landroid/view/InflateException;", "no XML constructor on %s", desc)
			}
			if _, err := m.ejecutaCuerpo(desc, met, []any{v, ctx, attrs}, []string{desc, "Landroid/content/Context;", "Landroid/util/AttributeSet;"}); err != nil {
				return nil, err
			}
		}
		if p != nil {
			params, err := m.layoutParamsD17(p, attrs)
			if err != nil {
				return nil, err
			}
			v.campos["vista.layoutParams"] = params
		}
		for _, h := range e.hijos {
			if _, err := build(h, c, v, true); err != nil {
				return nil, err
			}
		}
		if met := m.buscaMetodo(desc, "onFinishInflate", "()V"); met != nil && met.item != nil {
			if _, err := m.ejecutaCuerpo(desc, met, []any{v}, []string{desc}); err != nil {
				return nil, err
			}
		}
		if att && p != nil {
			add(p, v)
		}
		return v, nil
	}
	v, err := open(layout, parent, attach)
	if err != nil {
		return nil, err
	}
	if attach && parent != nil {
		if parent.id == 0x01020002 {
			m.layoutID = layout
		}
		return parent, nil
	}
	return v, nil
}

func enabledD17(v *objetoDalvik) bool {
	if x, ok := v.campos["vista.enabledD17"].(bool); ok {
		return x
	}
	return true
}
func drawableStateD17(v *objetoDalvik) []int32 {
	var a []int32
	// android.R.attr values (SDK34); positive states only, selector handles negation.
	if enabledD17(v) {
		a = append(a, 0x0101009e)
	}
	if boolDe(v.campos["vista.pressedD17"]) {
		a = append(a, 0x010100a7)
	}
	if boolDe(v.campos["vista.selectedD17"]) {
		a = append(a, 0x010100a1)
	}
	if v.marcado {
		a = append(a, 0x010100a0)
	}
	return a
}
func currentColorD17(v *objetoDalvik, k string) (int32, bool) {
	o, _ := v.campos[k].(*objetoDalvik)
	if o == nil {
		return 0, false
	}
	c, ok := o.campos["color.list"].(colorListD16)
	if !ok {
		return 0, false
	}
	return c.colorFor(drawableStateD17(v), c.defaultColor()), true
}
func (m *maquinaDalvik) viewStateD17(v *objetoDalvik, name, proto string, vals []any) (any, bool, error) {
	if v.campos == nil {
		v.campos = map[string]any{}
	}
	switch name {
	case "setTextColor", "setBackgroundTintList", "setBackgroundColor":
		if len(vals) != 1 {
			break
		}
		key := "vista.textColorsD17"
		if name == "setBackgroundTintList" {
			key = "vista.backgroundTintD17"
		}
		if name == "setBackgroundColor" {
			key = "vista.backgroundColorD17"
		}
		if proto == "(I)V" && (name == "setTextColor" || name == "setBackgroundColor") {
			n, e := aInt32(vals[0])
			if e != nil {
				return nil, true, e
			}
			v.campos[key] = colorObjectD16(colorListD16{{color: n}})
			return nil, true, nil
		}
		if proto == "(Landroid/content/res/ColorStateList;)V" {
			if name == "setTextColor" && esNuloDalvikRef(vals[0]) {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "text colors")
			}
			v.campos[key] = vals[0]
			return nil, true, nil
		}
	case "getTextColors", "getBackgroundTintList":
		if len(vals) == 0 && proto == "()Landroid/content/res/ColorStateList;" {
			k := "vista.textColorsD17"
			if name == "getBackgroundTintList" {
				k = "vista.backgroundTintD17"
			}
			return v.campos[k], true, nil
		}
	case "getCurrentTextColor":
		if len(vals) == 0 && proto == "()I" {
			if c, ok := currentColorD17(v, "vista.textColorsD17"); ok {
				return c, true, nil
			}
			return nil, false, nil
		}
	case "setSelected", "setPressed":
		if len(vals) == 1 && proto == "(Z)V" {
			k := "vista.selectedD17"
			if name == "setPressed" {
				k = "vista.pressedD17"
			}
			v.campos[k] = boolDe(vals[0])
			m.updateStateAnimatorD17(v)
			return nil, true, nil
		}
	case "isSelected", "isPressed":
		if len(vals) == 0 && proto == "()Z" {
			k := "vista.selectedD17"
			if name == "isPressed" {
				k = "vista.pressedD17"
			}
			return boolAInt(boolDe(v.campos[k])), true, nil
		}
	case "getDrawableState":
		if len(vals) == 0 && proto == "()[I" {
			a := &arregloDalvik{tipo: "[I"}
			for _, x := range drawableStateD17(v) {
				a.datos = append(a.datos, x)
			}
			return a, true, nil
		}
	case "refreshDrawableState":
		if len(vals) == 0 && proto == "()V" {
			return nil, true, nil
		}
	}
	return nil, false, nil
}

func resolveResourceD17(t *tablaRecursos, id uint32, follow bool) (valor, uint32, error) {
	seen := map[uint32]bool{}
	for len(seen) < 32 && !seen[id] {
		seen[id] = true
		if argb, ok := colorFrameworkD16(id); ok {
			return valor{tipo: tipoColor, datos: argb}, id, nil
		}
		if t != nil {
			if v, ok := t.valorDeId(id); ok {
				if follow && v.tipo == tipoReferencia {
					id = v.datos
					continue
				}
				return v, id, nil
			}
		}
		break
	}
	return valor{}, 0, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "resource %#x", id)
}
func colorDrawableD17(color int32) *objetoDalvik {
	return &objetoDalvik{clase: "Landroid/graphics/drawable/ColorDrawable;", campos: map[string]any{"drawable.resourceD17": uint32(0), "drawable.colorD17": color, "drawable.alphaD17": int32(255)}}
}
func (m *maquinaDalvik) drawableResourceD17(id uint32) (*objetoDalvik, error) {
	v, actual, e := resolveResourceD17(m.tabla, id, true)
	if e != nil {
		return nil, e
	}
	if v.tipo >= 0x1c && v.tipo <= 0x1f {
		d := colorDrawableD17(int32(v.datos))
		d.campos["drawable.resourceD17"] = actual
		return d, nil
	}
	if v.tipo != tipoCadena || m.tabla == nil || int(v.datos) >= len(m.tabla.global.cadenas) || m.apk == nil {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "not a drawable %#x", id)
	}
	route := m.tabla.global.cadenas[v.datos]
	data, e := entradaDeZip(m.apk, route)
	if e != nil {
		return nil, e
	}
	var class string
	w, h := int32(-1), int32(-1)
	if strings.HasSuffix(route, ".xml") {
		ax, e := leeAXML(data)
		if e != nil {
			return nil, e
		}
		c := &contextoVista{axml: ax, tabla: m.tabla}
		root, e := c.arbol()
		if e != nil {
			return nil, e
		}
		class = map[string]string{"vector": "VectorDrawable", "animated-vector": "AnimatedVectorDrawable", "shape": "GradientDrawable", "selector": "StateListDrawable", "layer-list": "LayerDrawable", "ripple": "RippleDrawable", "inset": "InsetDrawable", "bitmap": "BitmapDrawable", "level-list": "LevelListDrawable", "rotate": "RotateDrawable", "scale": "ScaleDrawable", "clip": "ClipDrawable", "animation-list": "AnimationDrawable"}[root.nombre]
		if class == "" {
			return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "unsupported drawable XML %s", root.nombre)
		}
		if a, ok := root.atributo(uriDeRecursos, "width"); ok {
			if n, ok := c.dpDe(a); ok {
				w = int32(n)
			}
		}
		if a, ok := root.atributo(uriDeRecursos, "height"); ok {
			if n, ok := c.dpDe(a); ok {
				h = int32(n)
			}
		}
		if class == "GradientDrawable" {
			for _, ch := range root.hijos {
				if ch.nombre == "size" {
					if a, ok := ch.atributo(uriDeRecursos, "width"); ok {
						if n, ok := c.dpDe(a); ok {
							w = int32(n)
						}
					}
					if a, ok := ch.atributo(uriDeRecursos, "height"); ok {
						if n, ok := c.dpDe(a); ok {
							h = int32(n)
						}
					}
				}
			}
		}
		m.avisa("drawable-D17: %s parsed from APK; XML drawing is partial", route)
	} else {
		img, e := decodificaDrawable(data)
		if e != nil {
			return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "invalid bitmap %s", route)
		}
		class = "BitmapDrawable"
		w = int32(img.Bounds().Dx())
		h = int32(img.Bounds().Dy())
	}
	return &objetoDalvik{clase: "Landroid/graphics/drawable/" + class + ";", campos: map[string]any{"drawable.resourceD17": actual, "drawable.widthD17": w, "drawable.heightD17": h, "drawable.alphaD17": int32(255), "drawable.pathD17": route}}, nil
}
func drawableMethodD17(o *objetoDalvik, name, proto string, vals []any) (any, bool, error) {
	switch name {
	case "getIntrinsicWidth", "getIntrinsicHeight":
		if len(vals) == 0 && proto == "()I" {
			k := "drawable.widthD17"
			if name == "getIntrinsicHeight" {
				k = "drawable.heightD17"
			}
			if v, ok := o.campos[k]; ok {
				return v, true, nil
			}
			return int32(-1), true, nil
		}
	case "getChangingConfigurations":
		if len(vals) == 0 && proto == "()I" {
			v, _ := aInt32(o.campos["drawable.configD17"])
			return v, true, nil
		}
	case "setChangingConfigurations":
		if len(vals) == 1 && proto == "(I)V" {
			o.campos["drawable.configD17"] = vals[0]
			return nil, true, nil
		}
	case "mutate":
		if len(vals) == 0 && proto == "()Landroid/graphics/drawable/Drawable;" {
			return o, true, nil
		}
	case "setTintList":
		if len(vals) == 1 && proto == "(Landroid/content/res/ColorStateList;)V" {
			o.campos["drawable.tintD17"] = vals[0]
			return nil, true, nil
		}
	case "getColorFilter":
		if len(vals) == 0 && proto == "()Landroid/graphics/ColorFilter;" {
			return o.campos["drawable.filterD17"], true, nil
		}
	case "setColorFilter":
		if len(vals) == 1 && proto == "(Landroid/graphics/ColorFilter;)V" {
			o.campos["drawable.filterD17"] = vals[0]
			return nil, true, nil
		}
	case "clearColorFilter":
		if len(vals) == 0 && proto == "()V" {
			delete(o.campos, "drawable.filterD17")
			return nil, true, nil
		}
	case "setAlpha":
		if len(vals) == 1 && proto == "(I)V" {
			o.campos["drawable.alphaD17"] = vals[0]
			return nil, true, nil
		}
	case "getAlpha":
		if len(vals) == 0 && proto == "()I" {
			return o.campos["drawable.alphaD17"], true, nil
		}
	case "isStateful":
		if len(vals) == 0 && proto == "()Z" {
			if o.clase == "Landroid/graphics/drawable/StateListDrawable;" {
				return int32(1), true, nil
			}
			if tint, _ := o.campos["drawable.tintD17"].(*objetoDalvik); tint != nil {
				if c, ok := tint.campos["color.list"].(colorListD16); ok {
					return boolAInt(len(c) > 0 && len(c[0].states) > 0), true, nil
				}
			}
			return int32(0), true, nil
		}
	}
	return nil, false, nil
}

// A referenced application/AndroidX type is not a loaded class. Platform API
// metadata is still limited to descriptors referenced by the program; the full
// AOSP catalog isn't linked into this VM yet.
func (m *maquinaDalvik) claseCargableD17(desc string) bool {
	if m == nil || m.prog == nil {
		return false
	}
	if m.prog.clases[desc] != nil {
		return true
	}
	if strings.HasPrefix(desc, "[") {
		return m.claseCargableD17(desc[1:]) || len(desc) == 2
	}
	for _, p := range []string{"Landroid/", "Ljava/", "Ljavax/", "Ldalvik/", "Lorg/xml/", "Lorg/w3c/", "Lorg/json/", "Lorg/apache/http/"} {
		if strings.HasPrefix(desc, p) && !strings.HasPrefix(desc, "Landroid/support/") {
			return m.tipoEnDex(desc)
		}
	}
	return false
}

func ownerOfD17(v *objetoDalvik) string {
	if v.claseConcreta != "" {
		return v.claseConcreta
	}
	return v.clase
}

func windowManagerD17(ctx *objetoDalvik) *objetoDalvik {
	if ctx.campos == nil {
		ctx.campos = map[string]any{}
	}
	if w, ok := ctx.campos["context.wmD17"].(*objetoDalvik); ok && w != nil {
		return w
	}
	w := &objetoDalvik{clase: "Landroid/view/WindowManager;", campos: map[string]any{}}
	ctx.campos["context.wmD17"] = w
	return w
}
func displayMetricsD17() map[string]any {
	return map[string]any{"Landroid/util/DisplayMetrics;.widthPixels": int32(360), "Landroid/util/DisplayMetrics;.heightPixels": int32(640), "Landroid/util/DisplayMetrics;.density": float32(1), "Landroid/util/DisplayMetrics;.scaledDensity": float32(1), "Landroid/util/DisplayMetrics;.densityDpi": int32(160), "Landroid/util/DisplayMetrics;.xdpi": float32(160), "Landroid/util/DisplayMetrics;.ydpi": float32(160)}
}

// D17 elevation-only float property animator on the VM clock. No host time or
// synthetic success for unsupported properties; shadows are not yet rendered.
type floatAnimatorD17 struct {
	target              *objetoDalvik
	property            string
	values, frames      []float32
	duration, startedAt int64
	running             bool
	generation          int64
}
type stateAnimatorD17 struct {
	states []int32
	a      *floatAnimatorD17
}

func elevationD17(v *objetoDalvik, now int64) float32 {
	if a, ok := v.campos["vista.activeAnimatorD17"].(*floatAnimatorD17); ok && a.running {
		return a.sample(now)
	}
	f, _ := aFloat32(v.campos["vista.elevationD17"])
	return f
}
func (a *floatAnimatorD17) sample(now int64) float32 {
	if len(a.frames) == 0 {
		return 0
	}
	if len(a.frames) == 1 || a.duration == 0 {
		return a.frames[len(a.frames)-1]
	}
	t := float64(now-a.startedAt) / float64(a.duration)
	if t <= 0 {
		return a.frames[0]
	}
	if t >= 1 {
		return a.frames[len(a.frames)-1]
	}
	t = (1 - math.Cos(t*math.Pi)) * 0.5
	f := t * float64(len(a.frames)-1)
	i := int(f)
	return a.frames[i] + float32(f-float64(i))*(a.frames[i+1]-a.frames[i])
}
func (a *floatAnimatorD17) finish(m *maquinaDalvik, end bool) {
	if !a.running {
		return
	}
	v := a.sample(m.ahora())
	if end && len(a.frames) > 0 {
		v = a.frames[len(a.frames)-1]
	}
	a.running = false
	a.generation++
	if a.target != nil && a.target.campos["vista.activeAnimatorD17"] == a {
		delete(a.target.campos, "vista.activeAnimatorD17")
		a.target.campos["vista.elevationD17"] = v
	}
}
func (a *floatAnimatorD17) start(m *maquinaDalvik) error {
	if a.target == nil {
		return nil
	}
	if a.property != "elevation" {
		return nuevaExcepcion("Ljava/lang/UnsupportedOperationException;", "ObjectAnimator property %s not modeled", a.property)
	}
	if a.target.campos == nil {
		a.target.campos = map[string]any{}
	}
	from := elevationD17(a.target, m.ahora())
	if old, ok := a.target.campos["vista.activeAnimatorD17"].(*floatAnimatorD17); ok {
		old.finish(m, false)
	}
	a.frames = append([]float32(nil), a.values...)
	if len(a.frames) == 1 {
		a.frames = append([]float32{from}, a.frames...)
	}
	a.startedAt = m.ahora()
	a.running = true
	a.generation++
	a.target.campos["vista.activeAnimatorD17"] = a
	if a.duration == 0 {
		a.finish(m, true)
		return nil
	}
	gen := a.generation
	if a.duration > math.MaxInt64-m.ahora() {
		return nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "animation duration overflow")
	}
	m.programa(m.ahora()+a.duration, "ObjectAnimator.elevation", nil, func() error {
		if a.generation == gen {
			a.finish(m, true)
		}
		return nil
	})
	return nil
}
func (m *maquinaDalvik) floatAnimatorCallD17(o *objetoDalvik, a *floatAnimatorD17, n, p string, v []any) (any, bool, error) {
	switch n {
	case "setDuration":
		if len(v) == 1 && strings.HasPrefix(p, "(J)") {
			d, e := aInt64(v[0])
			if e != nil {
				return nil, true, e
			}
			if d < 0 {
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "negative duration")
			}
			a.duration = d
			return o, true, nil
		}
	case "getDuration":
		if len(v) == 0 {
			return a.duration, true, nil
		}
	case "start":
		if len(v) == 0 {
			return nil, true, a.start(m)
		}
	case "cancel", "end":
		if len(v) == 0 {
			a.finish(m, n == "end")
			return nil, true, nil
		}
	case "isStarted", "isRunning":
		if len(v) == 0 {
			return boolAInt(a.running), true, nil
		}
	}
	return nil, false, nil
}
func stateMatchesD17(spec, states []int32) bool {
	for _, x := range spec {
		if x == 0 {
			break
		}
		target := x
		if target < 0 {
			target = -target
		}
		found := slices.Contains(states, target)
		if found != (x > 0) {
			return false
		}
	}
	return true
}
func (m *maquinaDalvik) updateStateAnimatorD17(v *objetoDalvik) {
	o, _ := v.campos["vista.animatorD17"].(*objetoDalvik)
	if o == nil {
		return
	}
	items, _ := o.campos["animator.statesD17"].([]stateAnimatorD17)
	var next *floatAnimatorD17
	for _, it := range items {
		if stateMatchesD17(it.states, drawableStateD17(v)) {
			next = it.a
			break
		}
	}
	old, _ := v.campos["vista.animatorSelectedD17"].(*floatAnimatorD17)
	if old == next {
		return
	}
	if old != nil {
		old.finish(m, false)
	}
	v.campos["vista.animatorSelectedD17"] = next
	if next != nil {
		next.target = v
		if e := next.start(m); e != nil {
			m.avisa("StateListAnimator: %v", e)
		}
		m.avisa("StateListAnimator: logical elevation modeled; visual shadows not implemented")
	}
}

// Resource XML pull parser: retains the document pool and updates the very same
// AttributeSet as the cursor advances. This lets support-library menu parsers
// run their original bytecode instead of substituting fabricated MenuItems.
type xmlEventD17 struct {
	kind, depth int32
	node        *elementoLeido
}
type xmlParserD17 struct {
	events  []xmlEventD17
	pos     int
	context *contextoVista
	closed  bool
}

func (m *maquinaDalvik) openXMLD17(id uint32) (*objetoDalvik, error) {
	v, _, err := resolveResourceD17(m.tabla, id, true)
	if err != nil {
		return nil, err
	}
	if v.tipo != tipoCadena || m.tabla == nil || int(v.datos) >= len(m.tabla.global.cadenas) || m.apk == nil {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "not XML resource %#x", id)
	}
	route := m.tabla.global.cadenas[v.datos]
	data, err := entradaDeZip(m.apk, route)
	if err != nil {
		return nil, err
	}
	ax, err := leeAXML(data)
	if err != nil {
		return nil, err
	}
	c := &contextoVista{axml: ax, tabla: m.tabla}
	root, err := c.arbol()
	if err != nil {
		return nil, err
	}
	x := &xmlParserD17{context: c, events: []xmlEventD17{{kind: 0}}}
	var walk func(*elementoLeido, int32)
	walk = func(e *elementoLeido, d int32) {
		x.events = append(x.events, xmlEventD17{kind: 2, depth: d, node: e})
		for _, h := range e.hijos {
			walk(h, d+1)
		}
		x.events = append(x.events, xmlEventD17{kind: 3, depth: d, node: e})
	}
	walk(root, 1)
	x.events = append(x.events, xmlEventD17{kind: 1})
	o := &objetoDalvik{clase: "Landroid/content/res/XmlResourceParser;", campos: map[string]any{"xml.parserD17": x}}
	x.sync(o)
	return o, nil
}
func (x *xmlParserD17) sync(o *objetoDalvik) {
	e := x.events[x.pos]
	delete(o.campos, "attributeSet.style")
	delete(o.campos, "attributeSet.atributos")
	delete(o.campos, "attributeSet.valores")
	delete(o.campos, "attributeSet.contextD17")
	if e.kind != 2 {
		return
	}
	a := map[uint32]valor{}
	for _, at := range e.node.attrs {
		if at.id != 0 {
			a[at.id] = at.valor
		}
	}
	o.campos["attributeSet.valores"] = a
	o.campos["attributeSet.atributos"] = e.node.attrs
	o.campos["attributeSet.contextD17"] = x.context
	if v, ok := e.node.atributo("", "style"); ok && v.tipo == tipoReferencia {
		o.campos["attributeSet.style"] = int32(v.datos)
	}
}
func (x *xmlParserD17) call(o *objetoDalvik, n, p string, v []any) (any, bool, error) {
	if n == "close" && len(v) == 0 {
		x.closed = true
		x.pos = len(x.events) - 1
		x.sync(o)
		return nil, true, nil
	}
	if x.closed && (n == "next" || n == "nextToken") {
		return int32(1), true, nil
	}
	e := x.events[x.pos]
	if len(v) == 0 {
		switch n {
		case "getEventType":
			return e.kind, true, nil
		case "next", "nextToken":
			if x.pos < len(x.events)-1 {
				x.pos++
			}
			x.sync(o)
			return x.events[x.pos].kind, true, nil
		case "getDepth":
			return e.depth, true, nil
		case "getName":
			if e.node == nil {
				return nil, true, nil
			}
			return cadenaObjeto(e.node.nombre), true, nil
		case "getNamespace":
			if e.node == nil {
				return nil, true, nil
			}
			return cadenaObjeto(e.node.ns), true, nil
		case "getAttributeCount":
			if e.kind != 2 {
				return int32(-1), true, nil
			}
			return int32(len(e.node.attrs)), true, nil
		case "getText":
			return nil, true, nil
		case "getStyleAttribute":
			id, _ := aInt32(o.campos["attributeSet.style"])
			return id, true, nil
		}
	}
	if e.kind == 2 && len(v) > 0 {
		var at atributoLeido
		var ok bool
		if p == "(I)Ljava/lang/String;" || p == "(I)I" || (len(v) == 2 && (n == "getAttributeResourceValue" || n == "getAttributeIntValue" || n == "getAttributeBooleanValue")) {
			i, err := aInt32(v[0])
			if err == nil {
				at, ok = atributoDeAttributeSetPorIndice(o, i)
			}
		} else if len(v) >= 2 {
			ns := ""
			if !esNuloDalvikRef(v[0]) {
				ns = textoDe(v[0])
			}
			at, ok = atributoDeAttributeSet(o, ns, textoDe(v[1]))
		}
		if ok {
			switch n {
			case "getAttributeName":
				return cadenaObjeto(at.nombre), true, nil
			case "getAttributeNamespace":
				return cadenaObjeto(at.ns), true, nil
			case "getAttributeNameResource":
				return int32(at.id), true, nil
			case "getAttributeValue":
				if t, ok := textoDeAtributoXML(at); ok {
					return cadenaObjeto(t), true, nil
				}
				return cadenaObjeto(x.context.texto(at.valor)), true, nil
			case "getAttributeResourceValue":
				if at.valor.tipo == tipoReferencia {
					return int32(at.valor.datos), true, nil
				}
			case "getAttributeIntValue":
				if i, ok := enteroDeAtributoXML(at); ok {
					return i, true, nil
				}
			case "getAttributeBooleanValue":
				if b, ok := booleanoDeAtributoXML(at); ok {
					return boolAInt(b), true, nil
				}
			}
		}
		switch n {
		case "getAttributeValue":
			return nil, true, nil
		case "getAttributeResourceValue", "getAttributeIntValue", "getAttributeBooleanValue":
			return v[len(v)-1], true, nil
		}
	}
	return nil, false, nil
}
func (m *maquinaDalvik) typedArrayD17(o *objetoDalvik, n, p string, args []any) (any, bool, error) {
	if n != "getText" && n != "getString" && n != "getInt" && n != "getInteger" && n != "getValue" && n != "getIndexCount" && n != "getIndex" && n != "length" {
		return nil, false, nil
	}
	arr, _ := o.campos["typedArray.attrs"].(*arregloDalvik)
	if arr == nil {
		return nil, false, nil
	}
	if n == "length" && len(args) == 0 {
		return int32(len(arr.datos)), true, nil
	}
	if n == "getIndexCount" || n == "getIndex" {
		var ids []int32
		for i, raw := range arr.datos {
			id, _ := aInt32(raw)
			if _, _, ok := valorDeTypedArray(o, uint32(id)); ok {
				ids = append(ids, int32(i))
			}
		}
		if n == "getIndexCount" && len(args) == 0 {
			return int32(len(ids)), true, nil
		}
		if n == "getIndex" && len(args) == 1 {
			i, e := aInt32(args[0])
			if e != nil || i < 0 || int(i) >= len(ids) {
				return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "TypedArray index")
			}
			return ids[i], true, nil
		}
		return nil, false, nil
	}
	if len(args) == 0 {
		return nil, false, nil
	}
	i, e := aInt32(args[0])
	if e != nil {
		return nil, true, e
	}
	if i < 0 || int(i) >= len(arr.datos) {
		return nil, true, nuevaExcepcion("Ljava/lang/IndexOutOfBoundsException;", "TypedArray index %d", i)
	}
	id, _ := aInt32(arr.datos[i])
	v, style, ok := valorDeTypedArray(o, uint32(id))
	theme, _ := o.campos["typedArray.tema"].(*objetoDalvik)
	t := tablaDeTemaSintetico(theme)
	for j := 0; j < 32 && ok && v.tipo == tipoAtributo; j++ {
		v, ok = colorAttrD16(theme, v.datos)
	}
	if !ok {
		switch n {
		case "getInt", "getInteger":
			if len(args) == 2 {
				return args[1], true, nil
			}
		case "getValue":
			return int32(0), true, nil
		case "getString", "getText":
			return nil, true, nil
		}
		return nil, false, nil
	}
	var textValue any
	var rid uint32
	if v.tipo == tipoReferencia {
		rid = v.datos
		r, actual, err := resolveResourceD17(t, rid, true)
		if err != nil {
			if n == "getValue" {
				return int32(0), true, nil
			}
			return nil, true, err
		}
		v = r
		rid = actual
		if v.tipo == tipoCadena && t != nil && int(v.datos) < len(t.global.cadenas) {
			textValue = cadenaObjeto(t.global.cadenas[v.datos])
		}
	} else if v.tipo == tipoCadena {
		if style == 0 {
			if at, _ := o.campos["typedArray.attributeSet"].(*objetoDalvik); at != nil {
				if c, ok := at.campos["attributeSet.contextD17"].(*contextoVista); ok {
					textValue = cadenaObjeto(c.texto(v))
				} else {
					attrs, _ := at.campos["attributeSet.atributos"].([]atributoLeido)
					for _, a := range attrs {
						if a.id == uint32(id) && a.hayRaw {
							textValue = cadenaObjeto(a.raw)
							break
						}
					}
				}
			}
		}
		if textValue == nil && style != 0 && t != nil && int(v.datos) < len(t.global.cadenas) {
			textValue = cadenaObjeto(t.global.cadenas[v.datos])
		}
	}
	switch n {
	case "getText", "getString":
		if len(args) == 1 {
			if textValue != nil {
				return textValue, true, nil
			}
			if v.tipo >= 0x10 && v.tipo <= 0x1f {
				return cadenaObjeto(strconv.FormatInt(int64(int32(v.datos)), 10)), true, nil
			}
			return nil, true, nil
		}
	case "getInt", "getInteger":
		if len(args) == 2 {
			if v.tipo >= 0x10 && v.tipo <= 0x1f {
				return int32(v.datos), true, nil
			}
			return args[1], true, nil
		}
	case "getValue":
		if len(args) == 2 {
			dst, _ := args[1].(*objetoDalvik)
			if dst == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "TypedValue")
			}
			escribeTypedValueDeTema(dst, rid, v.datos, uint32(v.tipo))
			dst.campos["Landroid/util/TypedValue;.string"] = textValue
			return int32(1), true, nil
		}
	}
	return nil, false, nil
}

// Parent layout parameters use its real generateLayoutParams override when
// present. XML dimensions and margins initialize the framework base slots.
func (m *maquinaDalvik) layoutParamsD17(parent, attrs *objetoDalvik) (*objetoDalvik, error) {
	owner := ownerOfD17(parent)
	sig := "(Landroid/util/AttributeSet;)Landroid/view/ViewGroup$LayoutParams;"
	if met := m.buscaMetodo(owner, "generateLayoutParams", sig); met != nil && met.item != nil {
		r, e := m.ejecutaCuerpo(owner, met, []any{parent, attrs}, []string{owner, "Landroid/util/AttributeSet;"})
		if e != nil {
			return nil, e
		}
		if p, ok := r.(*objetoDalvik); ok && p != nil {
			return p, nil
		}
		return nil, nuevaExcepcion("Landroid/view/InflateException;", "generateLayoutParams returned null")
	}
	cls := "Landroid/view/ViewGroup$LayoutParams;"
	for _, c := range []string{"Landroid/widget/LinearLayout;", "Landroid/widget/FrameLayout;", "Landroid/widget/RelativeLayout;"} {
		if m.esDe(parent, c) {
			cls = strings.TrimSuffix(c, ";") + "$LayoutParams;"
			break
		}
	}
	p := &objetoDalvik{clase: cls, campos: map[string]any{}}
	fillLayoutParamsD17(p, attrs)
	return p, nil
}
func fillLayoutParamsD17(p, attrs *objetoDalvik) {
	if p.campos == nil {
		p.campos = map[string]any{}
	}
	read := func(name string, def int32) int32 {
		if a, ok := atributoDeAttributeSet(attrs, uriDeRecursos, name); ok {
			if a.valor.tipo == tipoDimension {
				if n, ok := dpDeComplejo(a.valor.datos); ok {
					return int32(n)
				}
			}
			if a.valor.tipo == tipoEnteroDec || a.valor.tipo == tipoEnteroHex {
				return int32(a.valor.datos)
			}
			if attrs != nil {
				if c, ok := attrs.campos["attributeSet.contextD17"].(*contextoVista); ok {
					if _, n := c.valorDeMedida(a.valor); n != 0 {
						return int32(n)
					}
				}
			}
		}
		return def
	}
	for _, k := range []string{"width", "height"} {
		n := read("layout_"+k, -2)
		p.campos["Landroid/view/ViewGroup$LayoutParams;."+k] = n
		p.campos["android/view/ViewGroup$LayoutParams."+k] = n
	}
	margin := read("layout_margin", 0)
	for _, k := range []string{"left", "top", "right", "bottom"} {
		p.campos["Landroid/view/ViewGroup$MarginLayoutParams;."+k+"Margin"] = read("layout_margin"+strings.ToUpper(k[:1])+k[1:], margin)
	}
	for _, c := range []string{"Landroid/widget/LinearLayout$LayoutParams;", "Landroid/widget/FrameLayout$LayoutParams;"} {
		if p.clase == c {
			p.campos[c+".gravity"] = read("layout_gravity", -1)
		}
	}
}

// Android Gravity.getAbsoluteGravity: resolve relative horizontal bits, preserving vertical and clip flags.
func absoluteGravityD18(g, d int32) int32 {
	const relative int32 = 0x00800000
	const start int32 = relative | 3
	const end int32 = relative | 5
	if g&relative != 0 {
		if g&start == start {
			g &^= start
			if d == 1 {
				g |= 5
			} else {
				g |= 3
			}
		} else if g&end == end {
			g &^= end
			if d == 1 {
				g |= 3
			} else {
				g |= 5
			}
		}
		g &^= relative
	}
	return g
}

// Views inherit layout direction unless explicitly set. The current virtual display defaults to LTR.
func layoutDirectionD18(v *objetoDalvik) int32 {
	seen := map[*objetoDalvik]bool{}
	for v != nil && !seen[v] {
		seen[v] = true
		if d, ok := v.campos["vista.layoutDirectionD18"].(int32); ok {
			if d == 0 || d == 1 {
				return d
			}
			if d == 3 {
				return 0
			}
		}
		v, _ = v.campos[clavePadreVista].(*objetoDalvik)
	}
	return 0
}

// D18 managed raster: no JNI memory or ABI changes.
func bitmapRasterD18(v any) *image.NRGBA {
	o, _ := v.(*objetoDalvik)
	if o == nil {
		return nil
	}
	b, _ := o.campos["bitmap.rasterD18"].(*image.NRGBA)
	return b
}
func newBitmapD18(b *image.NRGBA, mutable bool) *objetoDalvik {
	return &objetoDalvik{clase: "Landroid/graphics/Bitmap;", campos: map[string]any{"bitmap.rasterD18": b, "bitmap.mutableD18": mutable}}
}
func imageRasterD18(b *image.NRGBA) *imagenVista {
	w, h := b.Bounds().Dx(), b.Bounds().Dy()
	sw, sh := dimensionesMuestreoImagen(w, h)
	out := &imagenVista{Ancho: w, Alto: h}
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			c := b.NRGBAAt((2*x+1)*w/(2*sw), (2*y+1)*h/(2*sh))
			out.Pixeles = append(out.Pixeles, fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A))
		}
	}
	return out
}
func (m *maquinaDalvik) registerInflatedD18(root *objetoDalvik) {
	if m.vistas == nil {
		m.vistas = map[uint32]*objetoDalvik{}
	}
	seen := map[*objetoDalvik]bool{}
	var walk func(*objetoDalvik)
	walk = func(v *objetoDalvik) {
		if v == nil || seen[v] {
			return
		}
		seen[v] = true
		if v.id != 0 && v.id != 0xffffffff {
			m.vistas[v.id] = v
		}
		for _, h := range v.hijosCodigo {
			walk(h)
		}
	}
	walk(root)
}
func (m *maquinaDalvik) bitmapD18(factory, bitmap bool, o *objetoDalvik, name, proto string, a []any) (any, bool, error) {
	bad := func(msg string) (any, bool, error) {
		return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "%s", msg)
	}
	if factory && name == "decodeResource" && proto == "(Landroid/content/res/Resources;I)Landroid/graphics/Bitmap;" && len(a) == 2 {
		id, e := aInt32(a[1])
		if e != nil {
			return nil, true, e
		}
		if m.apk == nil || m.tabla == nil {
			return nil, true, nil
		}
		rid := uint32(id)
		var bl bloqueTipo
		var en entradaRecurso
		var ok bool
		for i := 0; i < 32; i++ {
			bl, en, ok = entradaDeIdPorDensidad(m.tabla, rid, dpiPantalla)
			if !ok || en.ausente || en.compleja {
				return nil, true, nil
			}
			if en.valor.tipo != tipoReferencia {
				break
			}
			rid = en.valor.datos
		}
		if en.valor.tipo != tipoCadena || int(en.valor.datos) >= len(m.tabla.global.cadenas) {
			return nil, true, nil
		}
		route := m.tabla.global.cadenas[en.valor.datos]
		data, e := entradaDeZip(m.apk, route)
		if e != nil {
			return nil, true, nil
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
			return nil, true, nil
		}
		src, e := decodificaDrawable(data)
		if e != nil {
			return nil, true, nil
		}
		w, h := cfg.Width, cfg.Height
		d := densidadDeBloque(bl, route)
		if densidadDeConfig(bl.config) == 0xffff {
			d = dpiPantalla
		}
		if d > 0 && d != dpiPantalla {
			w = max(1, (w*dpiPantalla+d/2)/d)
			h = max(1, (h*dpiPantalla+d/2)/d)
		}
		if int64(w)*int64(h) > 16_000_000 {
			return nil, true, nil
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(x, y, src.At(src.Bounds().Min.X+x*cfg.Width/w, src.Bounds().Min.Y+y*cfg.Height/h))
			}
		}
		return newBitmapD18(dst, false), true, nil
	}
	if bitmap && name == "createBitmap" && o == nil && (proto == "(Landroid/graphics/Bitmap;)Landroid/graphics/Bitmap;" || proto == "(Landroid/graphics/Bitmap;IIII)Landroid/graphics/Bitmap;") {
		if len(a) == 1 || len(a) == 5 {
			if src := bitmapRasterD18(a[0]); src != nil {
				r := src.Bounds()
				if len(a) == 5 {
					v := make([]int32, 4)
					for i := range v {
						n, e := aInt32(a[i+1])
						if e != nil {
							return nil, true, e
						}
						v[i] = n
					}
					if v[0] < 0 || v[1] < 0 || v[2] <= 0 || v[3] <= 0 || int64(v[0])+int64(v[2]) > int64(r.Dx()) || int64(v[1])+int64(v[3]) > int64(r.Dy()) {
						return bad("invalid bitmap crop")
					}
					r = image.Rect(int(v[0]), int(v[1]), int(v[0]+v[2]), int(v[1]+v[3]))
				}
				if r == src.Bounds() {
					if b, _ := a[0].(*objetoDalvik); b.campos["bitmap.mutableD18"] != true {
						return b, true, nil
					}
				}
				dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
				draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
				return newBitmapD18(dst, false), true, nil
			}
		}
	}
	if b := bitmapRasterD18(o); b != nil && bitmap {
		w, h := b.Bounds().Dx(), b.Bounds().Dy()
		switch name {
		case "getWidth":
			return int32(w), true, nil
		case "getHeight":
			return int32(h), true, nil
		case "getRowBytes":
			return int32(b.Stride), true, nil
		case "getByteCount", "getAllocationByteCount":
			return int32(len(b.Pix)), true, nil
		case "hasAlpha":
			return int32(1), true, nil
		case "isMutable":
			return boolAInt(o.campos["bitmap.mutableD18"] == true), true, nil
		case "getPixel":
			if len(a) == 2 {
				x, e := aInt32(a[0])
				if e != nil {
					return nil, true, e
				}
				y, e := aInt32(a[1])
				if e != nil {
					return nil, true, e
				}
				if !image.Pt(int(x), int(y)).In(b.Bounds()) {
					return bad("pixel outside bitmap")
				}
				c := b.NRGBAAt(int(x), int(y))
				return int32(uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)), true, nil
			}
		}
	}
	return nil, false, nil
}

// D18: filled vector paths, with explicit rejection of unsupported constructs.
// Raster coordinates are mapped from viewport units; subpixel sampling is deterministic.
var vectorTokenD18 = regexp.MustCompile(`[A-Za-z]|[-+]?(?:[0-9]*\.[0-9]+|[0-9]+\.?[0-9]*)(?:[eE][-+]?[0-9]+)?`)

type vectorPointD18 struct{ x, y float64 }

func vectorContoursD18(data string) ([][]vectorPointD18, bool) {
	tokens := vectorTokenD18.FindAllString(data, -1)
	if len(tokens) > 4096 {
		return nil, false
	}
	var paths [][]vectorPointD18
	var cur, start vectorPointD18
	var poly []vectorPointD18
	var cmd byte
	var control vectorPointD18
	var prev byte
	finish := func() {
		if len(poly) > 2 {
			paths = append(paths, poly)
		}
		poly = nil
	}
	for i := 0; i < len(tokens); {
		t := tokens[i]
		if len(t) == 1 && ((t[0] >= 'A' && t[0] <= 'Z') || (t[0] >= 'a' && t[0] <= 'z')) {
			cmd = t[0]
			i++
			if cmd == 'Z' || cmd == 'z' {
				finish()
				cur = start
				prev = cmd
				cmd = 0
				continue
			}
		}
		relative := cmd >= 'a' && cmd <= 'z'
		upper := cmd
		if relative {
			upper -= 32
		}
		n := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2}[upper]
		if n == 0 || i+n > len(tokens) {
			return nil, false
		}
		v := make([]float64, n)
		for j := range v {
			f, e := strconv.ParseFloat(tokens[i+j], 64)
			if e != nil || math.IsInf(f, 0) || math.IsNaN(f) {
				return nil, false
			}
			v[j] = f
		}
		i += n
		pt := func(x, y float64) vectorPointD18 {
			if relative {
				return vectorPointD18{x + cur.x, y + cur.y}
			}
			return vectorPointD18{x, y}
		}
		switch upper {
		case 'M':
			finish()
			cur = pt(v[0], v[1])
			start = cur
			poly = append(poly, cur)
			if relative {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L', 'H', 'V':
			if len(poly) == 0 {
				poly = append(poly, cur)
			}
			switch upper {
			case 'L':
				cur = pt(v[0], v[1])
			case 'H':
				if relative {
					cur.x += v[0]
				} else {
					cur.x = v[0]
				}
			case 'V':
				if relative {
					cur.y += v[0]
				} else {
					cur.y = v[0]
				}
			}
			poly = append(poly, cur)
		case 'C', 'S', 'Q', 'T':
			if len(poly) == 0 {
				poly = append(poly, cur)
			}
			a, b, end := cur, cur, cur
			if upper == 'C' {
				a, b, end = pt(v[0], v[1]), pt(v[2], v[3]), pt(v[4], v[5])
			} else if upper == 'S' {
				if prev == 'C' || prev == 'S' {
					a = vectorPointD18{2*cur.x - control.x, 2*cur.y - control.y}
				}
				b, end = pt(v[0], v[1]), pt(v[2], v[3])
			} else if upper == 'Q' {
				a, end = pt(v[0], v[1]), pt(v[2], v[3])
			} else {
				if prev == 'Q' || prev == 'T' {
					a = vectorPointD18{2*cur.x - control.x, 2*cur.y - control.y}
				}
				end = pt(v[0], v[1])
			}
			for k := 1; k <= 16; k++ {
				t := float64(k) / 16
				u := 1 - t
				var p vectorPointD18
				if upper == 'C' || upper == 'S' {
					p = vectorPointD18{u*u*u*cur.x + 3*u*u*t*a.x + 3*u*t*t*b.x + t*t*t*end.x, u*u*u*cur.y + 3*u*u*t*a.y + 3*u*t*t*b.y + t*t*t*end.y}
				} else {
					p = vectorPointD18{u*u*cur.x + 2*u*t*a.x + t*t*end.x, u*u*cur.y + 2*u*t*a.y + t*t*end.y}
				}
				poly = append(poly, p)
			}
			if upper == 'C' || upper == 'S' {
				control = b
			} else {
				control = a
			}
			cur = end
		}
		prev = upper
	}
	finish()
	return paths, len(paths) > 0
}
func vectorInsideD18(paths [][]vectorPointD18, x, y float64, even bool) bool {
	w := 0
	for _, p := range paths {
		for i, a := range p {
			b := p[(i+1)%len(p)]
			cross := (b.x-a.x)*(y-a.y) - (x-a.x)*(b.y-a.y)
			if a.y <= y && b.y > y && cross > 0 {
				w++
			}
			if a.y > y && b.y <= y && cross < 0 {
				w--
			}
		}
	}
	if even {
		return w%2 != 0
	}
	return w != 0
}
func (m *maquinaDalvik) vectorImageD18(id uint32) *imagenVista {
	v, _, e := resolveResourceD17(m.tabla, id, true)
	if e != nil || v.tipo != tipoCadena || m.apk == nil || m.tabla == nil || int(v.datos) >= len(m.tabla.global.cadenas) {
		return nil
	}
	route := m.tabla.global.cadenas[v.datos]
	if !strings.HasSuffix(route, ".xml") {
		return nil
	}
	data, e := entradaDeZip(m.apk, route)
	if e != nil {
		return nil
	}
	ax, e := leeAXML(data)
	if e != nil {
		return nil
	}
	c := &contextoVista{axml: ax, tabla: m.tabla}
	root, e := c.arbol()
	if e != nil || root.nombre != "vector" {
		return nil
	}
	dim := func(n string) int {
		a, ok := root.atributo(uriDeRecursos, n)
		if !ok {
			return 0
		}
		v, ok := c.dpDe(a)
		if !ok {
			return 0
		}
		return int(v)
	}
	fl := func(el *elementoLeido, n string, def float64) float64 {
		a, ok := el.atributo(uriDeRecursos, n)
		if !ok {
			return def
		}
		if a.tipo == 0x04 {
			return float64(math.Float32frombits(a.datos))
		}
		f, e := strconv.ParseFloat(c.texto(a), 64)
		if e != nil {
			return def
		}
		return f
	}
	w, h := dim("width"), dim("height")
	vw, vh := fl(root, "viewportWidth", 0), fl(root, "viewportHeight", 0)
	if w <= 0 || h <= 0 || vw <= 0 || vh <= 0 || w > 256 || h > 256 || len(root.hijos) > 32 {
		return nil
	}
	if _, ok := root.atributo(uriDeRecursos, "tint"); ok {
		return nil
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for _, ch := range root.hijos {
		if ch.nombre != "path" {
			return nil
		}
		for _, n := range []string{"strokeColor", "trimPathStart", "trimPathEnd", "trimPathOffset"} {
			if _, ok := ch.atributo(uriDeRecursos, n); ok {
				return nil
			}
		}
		a, ok := ch.atributo(uriDeRecursos, "pathData")
		if !ok {
			return nil
		}
		paths, ok := vectorContoursD18(c.texto(a))
		if !ok {
			return nil
		}
		edges := 0
		for _, p := range paths {
			edges += len(p)
		}
		if int64(edges)*int64(w)*int64(h) > 8_000_000 {
			return nil
		}
		f, ok := ch.atributo(uriDeRecursos, "fillColor")
		if !ok {
			continue
		}
		list, e := m.colorListD16(m.tabla, m.temaSintetico(m.actividad), f, 0)
		if e != nil || len(list) == 0 {
			return nil
		}
		argb := uint32(list[0].color)
		alpha := fl(root, "alpha", 1) * fl(ch, "fillAlpha", 1)
		even := false
		if ft, ok := ch.atributo(uriDeRecursos, "fillType"); ok {
			even = ft.datos == 1 || c.texto(ft) == "evenOdd"
		}
		layer := image.NewNRGBA(dst.Bounds())
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				hits := 0
				for _, dy := range []float64{.25, .75} {
					for _, dx := range []float64{.25, .75} {
						if vectorInsideD18(paths, (float64(x)+dx)*vw/float64(w), (float64(y)+dy)*vh/float64(h), even) {
							hits++
						}
					}
				}
				if hits > 0 {
					a := uint8(math.Round(math.Max(0, math.Min(1, alpha)) * float64(argb>>24) * float64(hits) / 4))
					layer.SetNRGBA(x, y, color.NRGBA{uint8(argb >> 16), uint8(argb >> 8), uint8(argb), a})
				}
			}
		}
		draw.Draw(dst, dst.Bounds(), layer, image.Point{}, draw.Over)
	}
	return imageRasterD18(dst)
}
