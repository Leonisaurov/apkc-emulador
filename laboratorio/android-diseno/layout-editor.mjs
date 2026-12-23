// El modo editar de la vista previa: operaciones sobre el TEXTO del layout, no sobre su modelo.
//
// El panel dibuja el layout con `vista-xml.js`; aquí se cambia el XML del `res/layout/*.xml` para
// que el dibujo cambie. Todo es texto y todo es puro (sin DOM, sin OPFS y sin `apkc`): recibe el
// XML del buffer del editor y devuelve el XML nuevo, que el panel aplica con `EDITOR.cambiar()`
// (así el cambio entra en el undo tree y el documento queda sucio una sola vez).
//
// Lo que sabe hacer, y nada más:
//   - añadir un elemento de la paleta: como último hijo de la raíz o, si se suelta sobre un
//     contenedor, dentro de él, en una posición y con los márgenes del punto donde se soltó; un
//     tipo propio totalmente cualificado (`com.ejemplo.lienzo.Lienzo`) cuenta como contenedor por
//     declaración: el editor no resuelve la herencia de Java y el paquete es la única señal de que
//     es una clase del proyecto;
//   - mover un hijo de un marco (`FrameLayout` y cualquier contenedor que no sea lineal) con
//     `layout_marginLeft`/`layout_marginTop` —la gravedad se quita para que el margen mande—;
//   - reordenar un hijo de un `LinearLayout` (un layout lineal no tiene posición libre: mover es
//     cambiar el orden de los hijos);
//   - leer y escribir las propiedades de un nodo (incluida la raíz) atributo a atributo;
//   - cambiar el tipo del layout raíz entre `LinearLayout` y `FrameLayout`;
//   - borrar un elemento.
//
// La raíz no se borra: el `setContentView` de la actividad necesita una vista. Un XML a medias no
// se toca: cada operación vuelve a leer el buffer y, si no se puede analizar, devuelve el error en
// vez de escribir a ciegas.
//
// Frontera declarada: no hay `ConstraintLayout` (ni constraints ni `bias`), ni estilos, ni temas,
// ni reparentado (arrastrar un nodo dentro de otro contenedor), ni deshacer propio (lo pone el
// editor). Tampoco se cambia la raíz a `RelativeLayout`: sus reglas (`layout_toRightOf`,
// `layout_alignParent…`) no las escribe este editor y la gravedad que sí escribe no la aplica
// Android, así que el dibujo mentiría. Se rechaza por nombre en `cambiarTipoRaiz`.
import { analizarXml, atributoLocal, tipoDeContenedor } from "./vista-xml.mjs";

// Las propiedades que el panel sabe leer y escribir. El orden es el de la ficha: identidad, texto,
// colores, medidas, gravedad y el resto. `tipo` decide el control y la validación. Las banderas
// `solo*` deciden QUÉ se ofrece; no son decoración: una propiedad solo entra en la ficha si el XML
// que escribe tiene un consumidor en el pintor (`vista-xml.js` → `vista-previa.js`) o en el emulador
// (`preview.go`). `inactiva` conserva la lectura y la escritura para XML ya existente, pero retira
// el campo de la ficha cuando nadie consume lo que escribe (O7 del plan).
// Los atajos globales/de eje y las declaraciones relativas pueden ocultar
// un lado físico. Los relativos sólo se ofrecen con dirección explícita
// o heredada resoluble; no normalizamos los otros atributos del XML.
const LADOS = [
  ["Left", "izquierdo", "Horizontal"],
  ["Top", "superior", "Vertical"],
  ["Right", "derecho", "Horizontal"],
  ["Bottom", "inferior", "Vertical"],
];
const ESPACIADOS_POR_LADO = ["padding", "layout_margin"].flatMap((base) =>
  LADOS.map(([sufijo, lado, eje]) => ({
    nombre: "android:" + base + sufijo,
    etiqueta: (base === "padding" ? "Relleno " : "Margen ") + lado,
    tipo: "medida", ayuda: "8dp, 12dp o @dimen/nombre", soloHijo: base === "layout_margin",
    bloqueos: [base, base + eje, ...(eje === "Horizontal" ? [base + "Start", base + "End"] : [])]
      .map((atributo) => "android:" + atributo),
  })));
const ESPACIADOS_RELATIVOS = ["padding", "layout_margin"].flatMap((base) =>
  [["Start", "inicio"], ["End", "fin"]].map(([sufijo, lado]) => ({
    nombre: "android:" + base + sufijo,
    etiqueta: (base === "padding" ? "Relleno " : "Margen ") + lado,
    tipo: base === "padding" ? "rellenoRelativo" : "margenRelativo",
    ayuda: "0dp, 12dp o @dimen/nombre; inicio/fin según dirección declarada. Quita el atajo general/horizontal antes de editar este lado.",
    soloHijo: base === "layout_margin", direccionRelativa: true,
    bloqueos: [base, base + "Horizontal"].map(atributo => "android:" + atributo),
  })));
// Los dos atajos por eje ya tienen un consumidor en el modelo. Solo
// habilitamos nuevas escrituras si no compiten con el atajo general ni con
// declaraciones del mismo eje. La precedencia del modelo legado no se
// certifica como Android nativo cuando hay atributos superpuestos.
const ESPACIADOS_POR_EJE = ["padding", "layout_margin"].flatMap(base =>
  [["Horizontal","horizontal",["Left","Right","Start","End"]],
    ["Vertical","vertical",["Top","Bottom"]]].map(([eje,etiqueta,lados])=>({
    nombre:"android:"+base+eje,
    etiqueta:(base==="padding"?"Relleno ":"Margen ")+etiqueta,
    tipo:"medida", ayuda:"8dp, 12dp o @dimen/nombre",
    soloHijo:base==="layout_margin", ejeEspaciado:true,
    bloqueos:[base,...lados.map(lado=>base+lado)].map(a=>"android:"+a),
  })));
const BLOQUEOS_POR_LADO = new Map([...ESPACIADOS_POR_LADO, ...ESPACIADOS_RELATIVOS, ...ESPACIADOS_POR_EJE].map(({nombre, bloqueos}) => [nombre, bloqueos]));

const PROPIEDADES = [
  { nombre: "android:id", etiqueta: "id", tipo: "id", ayuda: "nombre del recurso: nuevo → @+id/nuevo" },
  { nombre: "android:text", etiqueta: "Texto", tipo: "texto", ayuda: "texto literal o @string/nombre", soloTexto: true },
  { nombre: "android:textColor", etiqueta: "Color del texto", tipo: "color", ayuda: "#RRGGBB o @color/nombre", soloTexto: true },
  { nombre: "android:textSize", etiqueta: "Tamaño del texto", tipo: "tamanoTexto", ayuda: "18sp, 18dp o @dimen/nombre", soloTipografia: true },
  { nombre: "android:textStyle", etiqueta: "Estilo del texto", tipo: "estiloTexto", ayuda: "normal, bold, italic o bold|italic", soloTipografia: true },
  { nombre: "android:visibility", etiqueta: "Visibilidad", tipo: "visibilidad", ayuda: "visible, invisible o gone" },
  { nombre: "android:hint", etiqueta: "Pista", tipo: "texto", ayuda: "texto literal o @string/nombre del campo vacío", soloPista: true },
  { nombre: "android:textColorHint", etiqueta: "Color de la pista", tipo: "color", ayuda: "#RRGGBB o @color/nombre", soloPista: true },
  { nombre: "android:src", etiqueta: "Imagen", tipo: "imagen", ayuda: "@drawable/nombre o @android:drawable/ic_delete", soloImagen: true },
  // Ni `vista-xml.js`/`vista-previa.js` ni el emulador leen `contentDescription`: se escribe al XML
  // para no romper ficheros que ya lo tengan, pero ofrecerlo como campo sería una promesa falsa.
  { nombre: "android:contentDescription", etiqueta: "Descripción", tipo: "texto", ayuda: "texto para lectores de pantalla (alt)", soloImagen: true, inactiva: true },
  { nombre: "android:background", etiqueta: "Fondo", tipo: "color", ayuda: "#RRGGBB, #AARRGGBB o @color/nombre" },
  { nombre: "android:layout_width", etiqueta: "Ancho", tipo: "dimension", ayuda: "match_parent, wrap_content o 120dp" },
  { nombre: "android:layout_height", etiqueta: "Alto", tipo: "dimension", ayuda: "match_parent, wrap_content o 48dp" },
  { nombre: "android:gravity", etiqueta: "Gravedad", tipo: "gravedad", ayuda: "center, top|left, center_horizontal…" },
  { nombre: "android:layout_gravity", etiqueta: "Gravedad en el padre", tipo: "gravedad", ayuda: "center, bottom|right…", soloHijo: true },
  { nombre: "android:padding", etiqueta: "Padding", tipo: "medida", ayuda: "8dp, 12dp o @dimen/nombre" },
  { nombre: "android:layout_margin", etiqueta: "Margen", tipo: "medida", ayuda: "8dp, 12dp o @dimen/nombre", soloHijo: true },
  ...ESPACIADOS_POR_EJE.map(({bloqueos, ...def}) => def),
  ...ESPACIADOS_POR_LADO.map(({bloqueos, ...def}) => def),
  { nombre: "android:layoutDirection", etiqueta: "Dirección del layout", tipo: "direccion", ayuda: "ltr, rtl o inherit; el manifiesto determina la compatibilidad" },
  ...ESPACIADOS_RELATIVOS.map(({bloqueos, ...def}) => def),
  { nombre: "android:textDirection", etiqueta: "Dirección del párrafo", tipo: "direccion", ayuda: "ltr, rtl o inherit; sólo TextView y contenedores que la heredan", soloTextoDireccional: true },
  { nombre: "android:textAlignment", etiqueta: "Alineación del texto", tipo: "alineacionTexto", ayuda: "gravity, center, viewStart, viewEnd, textStart, textEnd o inherit", soloTextoDireccional: true },
  { nombre: "android:layout_weight", etiqueta: "Peso", tipo: "numero", ayuda: "0, 1, 2…", soloHijo: true },
  { nombre: "android:orientation", etiqueta: "Orientación", tipo: "orientacion", ayuda: "vertical u horizontal", soloLineal: true },
  // `enabled` solo lo consulta el emulador en el MANIFIESTO (preview.go:2316): en una vista del
  // layout no lo lee nadie. Igual que la descripción, queda como atributo legible/escribible pero
  // no se ofrece en la ficha (O7: nunca un campo inerte).
  { nombre: "android:enabled", etiqueta: "Activa", tipo: "booleano", ayuda: "true o false", inactiva: true },
];

// El orden de la paleta: primero las vistas de texto y de acción, después los campos, los
// indicadores y al final los contenedores. Es el orden en que se pintan los botones.
const ORDEN_PALETA = [
  "TextView", "EditText", "Button", "ImageButton", "ImageView",
  "CheckBox", "RadioButton", "Switch",
  "ProgressBar", "SeekBar", "View", "Space",
  "LinearLayout", "FrameLayout", "RelativeLayout", "ScrollView", "TableLayout", "GridLayout",
];

// La paleta agrupada por categorías, en el orden en que se pintan. Un grupo por necesidad (dónde
// metes la vista, qué escribes, qué pulsas…): con 18 tipos, una lista corrida no se recorre.
// Cada tipo de `TIPOS` aparece exactamente una vez; `prueba.js` lo comprueba.
const GRUPOS_PALETA = [
  {
    titulo: "Contenedores",
    tipos: ["LinearLayout", "FrameLayout", "RelativeLayout", "ScrollView", "TableLayout", "GridLayout"],
  },
  { titulo: "Texto", tipos: ["TextView"] },
  { titulo: "Botones", tipos: ["Button", "ImageButton"] },
  { titulo: "Entradas", tipos: ["EditText", "CheckBox", "RadioButton", "Switch"] },
  { titulo: "Imágenes", tipos: ["ImageView"] },
  { titulo: "Indicadores", tipos: ["ProgressBar", "SeekBar"] },
  { titulo: "Espaciadores", tipos: ["View", "Space"] },
];

// Iconos del framework con nombre PÚBLICO en API 34, comprobados con
// `aapt2 dump resources android.jar | grep " resource .* drawable/… PUBLIC"`. No hay variantes
// `*_white`/`*_black`/`*_gray` de `ic_*` como recurso público en 34 (sí `_holo_dark`/`_holo_light`,
// pero no son públicas): la ficha lo dice y no se ofrecen nombres que no existan.
const ICONOS_SISTEMA = [
  "ic_delete", "ic_info", "ic_menu_add", "ic_menu_camera", "ic_menu_delete", "ic_menu_edit",
  "ic_menu_gallery", "ic_menu_help", "ic_menu_search", "ic_menu_share",
];

// Cada tipo entra con atributos válidos para el render en vivo. `id` es la base del
// `android:id="@+id/…"` que se genera. `aviso` documenta lo que NO reproduce el editor de XML:
// lo devuelve `infoTipo()` y lo vigila `prueba.js`; ningún módulo de la interfaz lo muestra,
// así que no se da por funcionando lo que solo dibuja el emulador.
const TIPOS = {
  TextView: { etiqueta: "TextView", id: "texto", texto: "Texto" },
  EditText: {
    etiqueta: "EditText", id: "entrada", texto: "Texto",
    aviso: "la pista y su color llegan al modelo; lo tecleado al ejecutar no cambia el XML",
  },
  Button: { etiqueta: "Button", id: "boton", texto: "Boton" },
  ImageButton: {
    etiqueta: "ImageButton", id: "boton_imagen", descripcion: "Imagen",
    aviso: "se dibuja como bloque, sin imagen de los iconos del sistema; la descripción accesible no se dibuja",
  },
  ImageView: {
    etiqueta: "ImageView", id: "imagen", descripcion: "Imagen",
    aviso: "la descripción accesible no se dibuja ni entra en el modelo",
  },
  CheckBox: {
    etiqueta: "CheckBox", id: "casilla", texto: "Opcion",
    aviso: "en el editor de XML no se dibuja la casilla; en el emulador sí se dibuja con el " +
      "estado `marcado` del modelo, que no se edita aquí",
  },
  RadioButton: {
    etiqueta: "RadioButton", id: "opcion", texto: "Opcion",
    aviso: "en el editor de XML no se dibuja el círculo; en el emulador sí se dibuja con el " +
      "estado `marcado` del modelo, que no se edita aquí",
  },
  Switch: {
    etiqueta: "Switch", id: "interruptor", texto: "Ajuste",
    aviso: "en el editor de XML no se dibuja el interruptor; en el emulador sí se dibuja con el " +
      "estado `marcado` del modelo, que no se edita aquí",
  },
  ProgressBar: {
    etiqueta: "ProgressBar", id: "progreso",
    aviso: "se dibuja como bloque, sin progreso",
  },
  SeekBar: {
    etiqueta: "SeekBar", id: "deslizador",
    aviso: "se dibuja como bloque, sin el deslizador",
  },
  View: { etiqueta: "View", id: "vista", aviso: "espaciador: se dibuja como bloque" },
  Space: { etiqueta: "Space", id: "espacio", aviso: "se dibuja como bloque" },
  LinearLayout: { etiqueta: "LinearLayout", id: "lineal", contenedor: true },
  FrameLayout: { etiqueta: "FrameLayout", id: "marco", contenedor: true },
  RelativeLayout: {
    etiqueta: "RelativeLayout", id: "relativo", contenedor: true,
    aviso: "se dibuja como marco; sus reglas no se editan",
  },
  ScrollView: {
    etiqueta: "ScrollView", id: "scroll", contenedor: true,
    aviso: "se dibuja como marco; no desplaza",
  },
  TableLayout: {
    etiqueta: "TableLayout", id: "tabla", contenedor: true,
    aviso: "se dibuja como lineal; sin columnas",
  },
  GridLayout: {
    etiqueta: "GridLayout", id: "rejilla", contenedor: true,
    aviso: "se dibuja como marco; sin cuadrícula",
  },
};

// Los tipos que llevan texto visible (para ofrecer `android:text` y `textColor` en la ficha).
const CON_TEXTO = /^(TextView|EditText|AutoCompleteTextView|CheckedTextView|TextInputEditText|Button|ImageButton|MaterialButton|AppCompatButton|CheckBox|RadioButton|Switch)$/;
// Los campos de entrada con pista. `preview.go:2694` publica `android:hint` como `pista` y el pintor
// ya lee `nodo.pista`; `textColorHint` se publica por separado como colorPista (vista-xml.mjs).
const CON_TIPOGRAFIA = /^(TextView|MaterialTextView|AppCompatTextView|EditText|AutoCompleteTextView|MultiAutoCompleteTextView|CheckedTextView|TextInputEditText|Button|MaterialButton|AppCompatButton|CheckBox|RadioButton|Switch)$/;
const CON_PISTA = /^(EditText|TextInputEditText|AutoCompleteTextView)$/;
// Las vistas que admiten una imagen: `android:src`. La descripción accesible NO se ofrece: nadie
// la consume en el pintor ni en el emulador (O7).
const CON_IMAGEN = /^(ImageView|ImageButton|MaterialImageView|AppCompatImageView)$/;

// Los tipos entre los que se puede cambiar la raíz. `RelativeLayout` se nombra aparte porque es el
// que se rechaza con un motivo, no porque falte una rama.
const RAIZ_PERMITIDA = ["LinearLayout", "FrameLayout"];
const RAIZ_RECHAZADA = "RelativeLayout";
const MOTIVO_RELATIVE = "RelativeLayout usa reglas (layout_toRightOf, layout_alignParent…) que este " +
  "editor no escribe y la gravedad que sí escribe no la aplica Android: el dibujo no coincidiría " +
  "con el aparato. La raíz solo cambia entre LinearLayout y FrameLayout.";

export function tiposDisponibles() {
  return ORDEN_PALETA.slice();
}

// La paleta por grupos, para pintarla en columnas con encabezado. Devuelve copias: el panel no
// puede cambiar el orden de la herramienta por accidente.
export function gruposPaleta() {
  return GRUPOS_PALETA.map((grupo) => ({ titulo: grupo.titulo, tipos: grupo.tipos.slice() }));
}

// Los iconos del sistema que la ficha puede escribir, con el nombre público de API 34. Son datos
// puros: `prueba.js` comprueba la lista y la ficha no inventa ninguno.
export function iconosSistema() {
  return ICONOS_SISTEMA.slice();
}

export function infoTipo(tipo) {
  const t = TIPOS[tipo];
  if (!t) return null;
  return {
    tipo,
    etiqueta: t.etiqueta,
    id: t.id,
    contenedor: !!t.contenedor,
    texto: t.texto || "",
    descripcion: t.descripcion || "",
    aviso: t.aviso || "",
  };
}

// El tamaño por defecto con el que entra cada tipo en el editor (dp). Es el mismo que pinta el
// indicador de destino: contenedores 160×96; vistas, el intrínseco que mide `vista-xml.js` con su
// texto por defecto (8 px por carácter, 16 dp de relleno, mínimo 32 dp y 24/48 de alto: las mismas
// constantes que `apkc preview`). No hay minWidth de 88 dp: el modelo real da 64 dp para «Pulsar».
export function tamanoDeTipo(tipo) {
  const t = TIPOS[tipo];
  if (!t) return null;
  if (t.contenedor) return { ancho: 160, alto: 96 };
  const texto = t.texto || "";
  if (/^(Button|ImageButton)$/.test(tipo)) {
    return /^Image/.test(tipo) ? { ancho: 48, alto: 48 }
      : { ancho: Math.max(32, Math.ceil(texto.length * 8) + 16), alto: 48 };
  }
  if (/^(TextView|EditText|CheckBox|RadioButton|Switch)$/.test(tipo)) {
    return { ancho: Math.max(32, Math.ceil(texto.length * 8) + 16), alto: 24 };
  }
  if (/^Image/.test(tipo)) return { ancho: 48, alto: 48 };
  if (/^(View|Space)$/.test(tipo)) return { ancho: 48, alto: 24 };
  return { ancho: 32, alto: 24 };
}

export function tiposRaizDisponibles() {
  return [
    { tipo: "LinearLayout", disponible: true, motivo: "" },
    { tipo: "FrameLayout", disponible: true, motivo: "" },
    { tipo: "RelativeLayout", disponible: false, motivo: MOTIVO_RELATIVE },
  ];
}

// La matriz tipo × propiedad (O7). Solo se ofrece lo que tiene consumidor: `texto`/`textColor` en
// las vistas de texto, `hint`/`textColorHint` en los campos de entrada, `src` en las vistas de
// imagen, `layout_*` en los hijos (la raíz no tiene padre) y `orientation` en un lineal. Quedan
// fuera `contentDescription` y `enabled`: se leen y se escriben al XML, pero ni el pintor ni el
// emulador las consumen, así que ofrecerlas sería un campo inerte.
export function propiedadesDisponibles(opciones) {
  const tipo = String((opciones && opciones.tipo) || "").replace(/^.*\./, "");
  const raiz = !!(opciones && opciones.raiz);
  return PROPIEDADES.filter((p) => {
    if (p.inactiva) return false;
    if (p.soloTexto && !CON_TEXTO.test(tipo)) return false;
    if (p.soloTipografia && !CON_TIPOGRAFIA.test(tipo)) return false;
    if (p.soloPista && !CON_PISTA.test(tipo)) return false;
    if (p.soloImagen && !CON_IMAGEN.test(tipo)) return false;
    if (p.soloHijo && raiz) return false;
    if (p.soloLineal && !/LinearLayout$/.test(tipo)) return false;
    if (p.soloTextoDireccional && !/^(TextView|MaterialTextView|AppCompatTextView|LinearLayout|FrameLayout|RelativeLayout)$/.test(tipo)) return false;
    return true;
  }).map((p) => ({ ...p }));
}

function definicionPropiedad(nombre) {
  return PROPIEDADES.find((p) => p.nombre === nombre) || null;
}

function hijosElemento(nodo) {
  return (nodo && Array.isArray(nodo.hijos) ? nodo.hijos : []).filter((h) => h.nombre !== "#texto");
}

function nodoEnRuta(raiz, ruta) {
  let nodo = raiz;
  for (const i of Array.isArray(ruta) ? ruta : []) {
    const hijos = hijosElemento(nodo);
    if (!hijos[i]) return null;
    nodo = hijos[i];
  }
  return nodo;
}

// Los ids ya usados en el fichero (`@+id/x` y `@id/x`), para que el nuevo no choque con ninguno.
function idLibre(xml, base) {
  const usados = new Set(
    [...String(xml).matchAll(/@\+?id\/([A-Za-z_][A-Za-z0-9_]*)/g)].map((m) => m[1]),
  );
  if (!usados.has(base)) return base;
  let n = 2;
  while (usados.has(base + n)) n++;
  return base + n;
}

function conSangria(texto, sangria) {
  return String(texto).split("\n").map((linea) => (linea ? sangria + linea : linea)).join("\n");
}

// El XML del elemento nuevo, con las medidas que el render en vivo dibuja: `wrap_content` y un
// texto para las vistas de texto. Los espaciadores llevan una medida fija para que se vean. Los
// contenedores entran VACÍOS y con una caja fija de 160×96 dp: el hijo «Texto» que metían antes se
// veía primero y parecía que se había insertado un TextView. La caja se cambia en la ficha.
function elementoDe(tipo, id, extras) {
  const t = TIPOS[tipo];
  const medida = t.contenedor
    ? ["    android:layout_width=\"160dp\"", "    android:layout_height=\"96dp\""]
    : (tipo === "View" || tipo === "Space"
      ? ["    android:layout_width=\"48dp\"", "    android:layout_height=\"24dp\""]
      : ["    android:layout_width=\"wrap_content\"", "    android:layout_height=\"wrap_content\""]);
  const comun = ["    android:id=\"@+id/" + id + "\"", ...medida, ...(extras || [])];
  if (!t.contenedor) {
    const lineas = ["<" + tipo, ...comun];
    if (t.texto) lineas.push("    android:text=\"" + t.texto + "\"");
    if (t.descripcion) lineas.push("    android:contentDescription=\"" + t.descripcion + "\"");
    lineas[lineas.length - 1] += "/>";
    return lineas.join("\n");
  }
  const lineas = ["<" + tipo, ...comun];
  if (tipo === "LinearLayout") lineas.push("    android:orientation=\"vertical\"");
  lineas[lineas.length - 1] += ">";
  lineas.push("</" + tipo + ">");
  return lineas.join("\n");
}

function sangriaDe(fuente, pos) {
  const ini = fuente.lastIndexOf("\n", pos - 1) + 1;
  const tramo = fuente.slice(ini, pos);
  return /^[ \t]*$/.test(tramo) ? tramo : "";
}

// El trozo de fuente que ocupa un nodo, con su línea entera: la sangría de delante y el salto de
// línea de detrás, si solo hay espacios. Quitarlo deja el XML sin un hueco raro.
function bloqueDe(fuente, nodo) {
  let desde = nodo.desde;
  const ini = fuente.lastIndexOf("\n", desde - 1) + 1;
  if (/^[ \t]*$/.test(fuente.slice(ini, desde))) desde = ini;
  let hasta = nodo.fin === undefined ? nodo.hasta : nodo.fin;
  const fin = fuente.indexOf("\n", hasta);
  if (fin !== -1 && /^[ \t]*$/.test(fuente.slice(hasta, fin))) hasta = fin + 1;
  return { desde, hasta, texto: fuente.slice(desde, hasta) };
}

// El inicio de la línea de cierre de un elemento, si la etiqueta de cierre está sola en su línea.
function inicioCierre(fuente, nodo) {
  const cierre = fuente.lastIndexOf("</", nodo.fin === undefined ? nodo.hasta : nodo.fin);
  if (cierre < 0) return { pos: -1, sangria: "", suLinea: false };
  const ini = fuente.lastIndexOf("\n", cierre - 1) + 1;
  const tramo = fuente.slice(ini, cierre);
  const suLinea = /^[ \t]*$/.test(tramo);
  return { pos: suLinea ? ini : cierre, sangria: suLinea ? tramo : "", suLinea };
}

function conAtributo(tag, nombre, valor) {
  const escapado = nombre.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const patron = new RegExp("\\s+" + escapado + "\\s*=\\s*(\"[^\"]*\"|'[^']*')", "g");
  const limpio = tag.replace(patron, "");
  if (valor === null) return limpio;
  const cierre = /\/>\s*$/.test(limpio) ? limpio.lastIndexOf("/>") : limpio.lastIndexOf(">");
  if (cierre < 0) return limpio;
  return limpio.slice(0, cierre).replace(/\s+$/, "") + " " + nombre + "=\"" + valor + "\"" +
    limpio.slice(cierre);
}

// Las entidades que un valor de atributo puede necesitar. El texto que llega de un campo se escribe
// tal cual solo después de esto: `A & B` no puede romper el XML.
function escaparAtributo(valor) {
  return String(valor)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function analizar(fuente) {
  try {
    return { ok: true, raiz: analizarXml(fuente) };
  } catch (e) {
    return { ok: false, error: String(e && e.message ? e.message : e) };
  }
}

// Añade un elemento. Sin `padre` entra como último hijo de la raíz; con `padre` (ruta de índices,
// `[]` es la raíz) entra en ese contenedor, en la posición `indice` entre sus hijos. `margen`
// escribe `layout_marginLeft`/`layout_marginTop`: es como un marco coloca un hijo donde se soltó.
// Devuelve la ruta del nodo nuevo (`[n]`, o `[...padre, n]`) para que el panel lo deje seleccionado.
export function insertarElemento(xml, opciones) {
  const fuente = String(xml == null ? "" : xml);
  const tipo = opciones && opciones.tipo;
  if (!TIPOS[tipo]) return { ok: false, error: "tipo desconocido: " + tipo };
  const leido = analizar(fuente);
  if (!leido.ok) return leido;
  const raiz = leido.raiz;
  const rutaPadre = Array.isArray(opciones && opciones.padre) ? opciones.padre.slice() : [];
  const padre = rutaPadre.length ? nodoEnRuta(raiz, rutaPadre) : raiz;
  if (!padre) return { ok: false, error: "el contenedor de destino no está en el layout" };
  const tipoPadre = String(padre.nombre || "").replace(/^.*\./, "");
  if (!tipoDeContenedor(padre.nombre)) {
    return { ok: false, error: tipoPadre + " no es un contenedor: no admite hijos" };
  }
  const id = idLibre(fuente, TIPOS[tipo].id);
  const extras = [];
  const margen = opciones && opciones.margen;
  if (margen) {
    const izquierda = Math.max(0, Math.round(Number(margen.izquierda) || 0));
    const arriba = Math.max(0, Math.round(Number(margen.arriba) || 0));
    if (izquierda > 0) extras.push("    android:layout_marginLeft=\"" + izquierda + "dp\"");
    if (arriba > 0) extras.push("    android:layout_marginTop=\"" + arriba + "dp\"");
  }
  const elemento = elementoDe(tipo, id, extras);
  const hijos = hijosElemento(padre);
  const pedido = Number(opciones && opciones.indice);
  const indice = Math.max(0, Math.min(hijos.length, Number.isFinite(pedido) ? Math.round(pedido) : hijos.length));

  // Un contenedor autocerrado (`<FrameLayout .../>`) no tiene dónde meter un hijo: se abre y se
  // cierra alrededor del nuevo.
  if (/\/>\s*$/.test(fuente.slice(padre.desde, padre.hasta))) {
    const cierre = padre.hasta - 2;
    const sangria = sangriaDe(fuente, padre.desde) + "    ";
    const bloque = "\n" + conSangria(elemento, sangria) + "\n" + sangriaDe(fuente, padre.desde);
    const nuevo = fuente.slice(0, cierre) + ">" + bloque + "</" + tipoPadre + ">" +
      fuente.slice(padre.hasta);
    return { ok: true, xml: nuevo, ruta: rutaPadre.concat([0]), id, cambio: true };
  }

  const cierre = inicioCierre(fuente, padre);
  if (cierre.pos < 0) return { ok: false, error: "el contenedor no cierra con una etiqueta" };
  // Al final del contenedor se conserva el hueco de la raíz: después del último hijo y antes de su
  // cierre. En medio, se copia la sangría del hermano que queda detrás.
  let pos = cierre.pos;
  let sangriaHijo = "";
  if (indice >= hijos.length) {
    const primero = hijos[0];
    sangriaHijo = primero ? sangriaDe(fuente, primero.desde) : cierre.sangria + "    ";
  } else {
    const destino = hijos[indice];
    const bloqueDestino = bloqueDe(fuente, destino);
    pos = bloqueDestino.desde;
    sangriaHijo = sangriaDe(fuente, destino.desde);
  }
  const bloque = conSangria(elemento, sangriaHijo);
  const insertar = indice >= hijos.length && !cierre.suLinea
    ? "\n" + bloque + "\n" + cierre.sangria
    : bloque + "\n";
  const nuevo = fuente.slice(0, pos) + insertar + fuente.slice(pos);
  return { ok: true, xml: nuevo, ruta: rutaPadre.concat([indice]), id, cambio: true };
}

// Mueve un nodo dentro de un contenedor de marco: fija su margen izquierdo y superior respecto al
// contenido del padre y quita `layout_gravity`, porque con gravedad el margen no se aplica y el
// arrastre no se vería.
export function moverEnMarco(xml, ruta, posicion) {
  const fuente = String(xml == null ? "" : xml);
  const leido = analizar(fuente);
  if (!leido.ok) return leido;
  const nodo = nodoEnRuta(leido.raiz, ruta);
  if (!nodo) return { ok: false, error: "el nodo no está en el layout" };
  const izquierda = Math.max(0, Math.round(Number(posicion && posicion.izquierda) || 0));
  const arriba = Math.max(0, Math.round(Number(posicion && posicion.arriba) || 0));
  let tag = fuente.slice(nodo.desde, nodo.hasta);
  tag = conAtributo(tag, "android:layout_gravity", null);
  // Android hace prevalecer el margen general sobre el de cada lado: si se deja `layout_margin`,
  // `start`, `end` u `horizontal`, el nodo no se mueve en el aparato aunque el canvas lo pinte en
  // su sitio nuevo. Se quitan antes de escribir los lados que sí gobierna el arrastre.
  tag = conAtributo(tag, "android:layout_margin", null);
  tag = conAtributo(tag, "android:layout_marginStart", null);
  tag = conAtributo(tag, "android:layout_marginEnd", null);
  tag = conAtributo(tag, "android:layout_marginHorizontal", null);
  tag = conAtributo(tag, "android:layout_marginLeft", izquierda + "dp");
  tag = conAtributo(tag, "android:layout_marginTop", arriba + "dp");
  const nuevo = fuente.slice(0, nodo.desde) + tag + fuente.slice(nodo.hasta);
  return { ok: true, xml: nuevo, ruta, cambio: nuevo !== fuente };
}

// Reordena un hijo dentro de su `LinearLayout`: `indice` es la posición entre los hermanos, sin
// contar el que se mueve. Mover es cambiar el orden del XML, que es lo que hace el layout lineal.
export function reordenarHijo(xml, ruta, indice) {
  const fuente = String(xml == null ? "" : xml);
  if (!Array.isArray(ruta) || !ruta.length) return { ok: false, error: "la raíz no se mueve" };
  if (ruta.some(i=>!Number.isSafeInteger(i)||i<0)||!Number.isSafeInteger(indice)||indice<0)
    return {ok:false,error:"ruta o posición de hermano inválida"};
  // A permutation must be reversible. Reject ambiguous source instead of
  // selecting offsets from the approximation used to preview incomplete XML.
  let raiz;
  try { raiz=analizarXml(fuente,{estricto:true}); }
  catch(e){return {ok:false,error:String(e?.message??e)};}
  const rutaPadre=ruta.slice(0,-1);
  let padre=raiz, espacio=raiz.atributos.xmlns??"";
  for(const i of rutaPadre){
    if(espacio||!tipoDeContenedor(padre.nombre))
      return {ok:false,error:"la ruta atraviesa un elemento que no es contenedor admitido"};
    padre=hijosElemento(padre)[i];
    if(!padre)return {ok:false,error:"el padre del nodo no está en el layout"};
    espacio=padre.atributos.xmlns??espacio;
  }
  if(espacio||tipoDeContenedor(padre.nombre)!=="lineal")
    return {ok:false,error:"el padre no es un contenedor lineal admitido"};
  if(padre.hijos.some(h=>h.nombre==="#texto"))
    return {ok:false,error:"el contenedor tiene contenido mixto"};
  const hijos=hijosElemento(padre), actual=ruta.at(-1);
  if(actual>=hijos.length||indice>=hijos.length)
    return {ok:false,error:"el nodo o la posición no está en el layout"};
  if(indice===actual)return {ok:true,xml:fuente,ruta:ruta.slice(),cambio:false};

  // Permute only the exact element spans. Every separator (comments,
  // whitespace, CRLF or nothing) stays at its original slot; nested
  // subtree text, namespace declarations and quote styles move untouched.
  const primero=Math.min(actual,indice), ultimo=Math.max(actual,indice);
  const orden=hijos.slice(primero,ultimo+1);
  const [movido]=orden.splice(actual-primero,1);
  orden.splice(indice-primero,0,movido);
  const partes=[fuente.slice(0,hijos[primero].desde)];
  for(let i=primero;i<=ultimo;i++){
    const otro=orden[i-primero];
    partes.push(fuente.slice(otro.desde,otro.fin));
    if(i<ultimo)partes.push(fuente.slice(hijos[i].fin,hijos[i+1].desde));
  }
  partes.push(fuente.slice(hijos[ultimo].fin));
  const nuevo=partes.join("");
  return {ok:true,xml:nuevo,ruta:[...rutaPadre,indice],cambio:nuevo!==fuente};
}

// Quita el nodo con su línea entera. La raíz no se borra: `setContentView` necesita una vista.
export function borrarElemento(xml, ruta) {
  const fuente = String(xml == null ? "" : xml);
  const leido = analizar(fuente);
  if (!leido.ok) return leido;
  if (!Array.isArray(ruta) || !ruta.length) return { ok: false, error: "la raíz no se borra" };
  const nodo = nodoEnRuta(leido.raiz, ruta);
  if (!nodo) return { ok: false, error: "el nodo no está en el layout" };
  const bloque = bloqueDe(fuente, nodo);
  return {
    ok: true,
    xml: fuente.slice(0, bloque.desde) + fuente.slice(bloque.hasta),
    ruta: ruta.slice(0, -1),
    cambio: true,
  };
}

const NS_ANDROID = "http://schemas.android.com/apk/res/android";

// Conserva el prefijo realmente declarado por cada ancestro y respeta los prefijos redefinidos
// por el hijo. El lector de XML no resuelve namespaces: una propiedad "tools:layout_width" no
// equivale a la de Android aunque el nombre local coincida.
function nombreAndroidEnRuta(raiz, ruta, nombre) {
  let nodo = raiz;
  const prefijos = new Map();
  const recoger = () => {
    for (const [clave, uri] of Object.entries(nodo.atributos || {})) {
      if (clave.startsWith("xmlns:")) prefijos.set(clave.slice(6), uri);
    }
  };
  recoger();
  for (const i of Array.isArray(ruta) ? ruta : []) {
    nodo = hijosElemento(nodo)[i];
    if (!nodo) return null;
    recoger();
  }
  const sufijo = nombre.slice("android".length);
  const validos = [...prefijos].filter(([,uri]) => uri === NS_ANDROID).map(([k]) => k);
  const actual = validos.find(k => Object.prototype.hasOwnProperty.call(nodo.atributos, k + sufijo));
  if (actual) return actual + sufijo;
  if (validos.includes("android")) return nombre;
  if (validos.length) return validos[0] + sufijo;
  // Los fragmentos sin declaración conservan la convención anterior, pero un "android" declarado
  // para una URI ajena no puede recibir ni modificar una propiedad Android.
  return prefijos.has("android") ? null : nombre;
}

function cambiarAtributoDeFicha(tag, nombre, valor) {
  const elemento = /^<[A-Za-z_][\w.:-]*/.exec(tag);
  if (!elemento) return null;
  // Tokeniza cada atributo completo: texto que parece un atributo dentro de comillas es dato.
  const token = /(\s+)([A-Za-z_][\w.:-]*)(\s*=\s*)(?:"([^"]*)"|'([^']*)')/y;
  let cursor = elemento[0].length, m, anterior;
  while (true) {
    token.lastIndex = cursor;
    m = token.exec(tag);
    if (!m) break;
    if (m[2] === nombre) {
      if (anterior) return null;
      anterior = { ini: m.index, fin: token.lastIndex, cabeza: m[1] + m[2] + m[3],
        comilla: m[4] === undefined ? "'" : '"' };
    }
    cursor = token.lastIndex;
  }
  if (!/^\s*\/?>$/.test(tag.slice(cursor))) return null;
  if (!anterior) {
    if (valor === null) return tag;
    return tag.slice(0, cursor) + " " + nombre + '="' + escaparAtributo(valor) + '"' + tag.slice(cursor);
  }
  const escrito = valor === null ? "" : anterior.cabeza + anterior.comilla +
    (anterior.comilla === "'" ? escaparAtributo(valor).replace(/'/g, "&apos;") : escaparAtributo(valor)) +
    anterior.comilla;
  return tag.slice(0, anterior.ini) + escrito + tag.slice(anterior.fin);
}

// --- propiedades ---------------------------------------------------------------------------

// El id se escribe siempre como `@+id/nombre`: si el campo llega con `@id/x`, `@+id/x` o solo `x`,
// las tres formas acaban igual. Un nombre que no sea un identificador de Java se rechaza.
function normalizarId(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  const m = /^@\+?id\/(.+)$/.exec(v);
  const nombre = (m ? m[1] : v).trim();
  if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(nombre)) return null;
  return "@+id/" + nombre;
}

function normalizarColor(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  if (/^#[0-9a-fA-F]{3}$/.test(v) || /^#[0-9a-fA-F]{4}$/.test(v) ||
      /^#[0-9a-fA-F]{6}$/.test(v) || /^#[0-9a-fA-F]{8}$/.test(v)) {
    return v;
  }
  if (/^@(\+)?color\/[A-Za-z_][A-Za-z0-9_]*$/.test(v)) return v;
  return null;
}

function normalizarDimension(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  if (/^(match_parent|fill_parent|wrap_content)$/.test(v)) return v;
  if (/^@(?:android:)?dimen\/[A-Za-z_][A-Za-z0-9_]*$/.test(v) ||
      /^\?(?:(?:android:)?attr\/)?[A-Za-z_][A-Za-z0-9_]*$/.test(v)) return v;
  if (/^\d+(?:\.\d+)?\s*(dp|dip|sp|px)$/.test(v)) return v.replace(/\s+/g, "");
  return null;
}

function normalizarMedida(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v || /^@dimen\/[A-Za-z_][A-Za-z0-9_]*$/.test(v)) return v;
  if (/^\d+(?:\.\d+)?\s*(dp|dip|sp|px)$/.test(v)) return v.replace(/\s+/g, "");
  return null;
}

const GRAVEDADES = new Set([
  "top", "bottom", "left", "right", "start", "end", "center", "center_vertical",
  "center_horizontal", "fill", "fill_vertical", "fill_horizontal", "clip_vertical",
  "clip_horizontal",
]);

function normalizarGravedad(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  const partes = v.split("|").map((p) => p.trim());
  if (!partes.length || partes.some((p) => !GRAVEDADES.has(p))) return null;
  return partes.join("|");
}

function normalizarNumero(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  const n = Number(v);
  if (!Number.isFinite(n) || n < 0) return null;
  return String(n);
}

// Un `android:src`: el recurso del proyecto (`@drawable/x`, `@mipmap/x`) o uno del framework
// (`@android:drawable/ic_delete`). Un nombre suelto se rechaza para no adivinar dónde vive.
function normalizarImagen(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  if (/^@(\+)?(drawable|mipmap)\/[A-Za-z_][A-Za-z0-9_]*$/.test(v)) return v;
  if (/^@android:drawable\/[A-Za-z_][A-Za-z0-9_]*$/.test(v)) return v;
  return null;
}

function normalizarOrientacion(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  if (v === "vertical" || v === "horizontal") return v;
  return null;
}

function normalizarBooleano(valor) {
  const v = String(valor == null ? "" : valor).trim();
  if (!v) return "";
  if (v === "true" || v === "false") return v;
  return null;
}

function normalizarPropiedad(def, valor) {
  switch (def.tipo) {
    case "id": return normalizarId(valor);
    case "texto": return String(valor == null ? "" : valor);
    case "color": return normalizarColor(valor);
    case "imagen": return normalizarImagen(valor);
    case "dimension": return normalizarDimension(valor);
    case "medida": return normalizarMedida(valor);
    case "tamanoTexto": {
      const v = String(valor ?? "").trim();
      if (!v || /^@dimen\/[A-Za-z_][A-Za-z0-9_]*$/.test(v)) return v;
      return normalizarMedida(v);
    }
    case "estiloTexto": {
      const v = String(valor ?? "").trim();
      const partes = v.split("|").map(p=>p.trim());
      if (["", "normal", "bold", "italic"].includes(v)) return v;
      return partes.length===2 && new Set(partes).size===2 &&
        partes.every(p=>p==="bold"||p==="italic") ? partes.join("|") : null;
    }
    case "visibilidad": {
      const v = String(valor ?? "").trim();
      return ["", "visible", "invisible", "gone"].includes(v) ? v : null;
    }
    case "rellenoRelativo":
    case "margenRelativo": {
      const v = String(valor ?? "").trim();
      if (!v || /^@dimen\/[A-Za-z_][A-Za-z0-9_]*$/.test(v)) return v;
      if (def.tipo === "margenRelativo" && /^-\d+(?:\.\d+)?\s*(dp|dip|sp|px)$/.test(v)) return v.replace(/\s+/g, "");
      return normalizarMedida(v);
    }
    case "direccion": {
      const v = String(valor ?? "").trim();
      return ["", "ltr", "rtl", "inherit"].includes(v) ? v : null;
    }
    case "alineacionTexto": {
      const v = String(valor ?? "").trim();
      return ["", "gravity", "center", "viewStart", "viewEnd", "textStart", "textEnd", "inherit"].includes(v) ? v : null;
    }
    case "gravedad": return normalizarGravedad(valor);
    case "numero": return normalizarNumero(valor);
    case "orientacion": return normalizarOrientacion(valor);
    case "booleano": return normalizarBooleano(valor);
    default: return null;
  }
}

function direccionDeclaradaEnRuta(raiz, ruta) {
  let direccion = "";
  const camino = Array.isArray(ruta) ? ruta : [];
  // Lee cada alcance de namespaces; una dirección explicitamente desconocida
  // interrumpe la herencia. No extrapolar locale ni tools:layoutDirection.
  for (let i = 0; i <= camino.length; ++i) {
    const parcial = camino.slice(0, i), n = nodoEnRuta(raiz, parcial);
    const clave = nombreAndroidEnRuta(raiz, parcial, "android:layoutDirection");
    const valor = clave ? String(n?.atributos?.[clave] ?? "").trim() : "";
    if (valor && valor !== "inherit") direccion = valor;
  }
  return direccion === "ltr" || direccion === "rtl";
}

function bloqueoLado(raiz, ruta, nodo, def) {
  const bloqueos = BLOQUEOS_POR_LADO.get(def.nombre);
  if (!bloqueos) return null;
  if (def.soloHijo && (!Array.isArray(ruta) || !ruta.length)) return "la raíz no tiene margen";
  const atributos = nodo.atributos || {};
  // El editor estático no resuelve estilos de layout. No promete que el lado
  // gane cuando un estilo podría aportar uno de los atajos bloqueantes.
  if (atributos.style) return "el elemento tiene un estilo no resuelto";
  if (def.direccionRelativa && !direccionDeclaradaEnRuta(raiz, ruta)) return "declara una dirección de layout ltr o rtl para editar inicio/fin";
  for (const nombre of bloqueos) {
    const clave = nombreAndroidEnRuta(raiz, ruta, nombre);
    if (clave && Object.prototype.hasOwnProperty.call(atributos, clave)) return nombre + " puede prevalecer sobre este lado";
  }
  return null;
}

// Lee las propiedades de un nodo (la raíz es la ruta `[]`). Los valores salen tal como los decodifica
// el parser: `&amp;` llega como `&` y el panel lo pinta con `value`, nunca con `innerHTML`.
export function leerPropiedades(xml, ruta) {
  const fuente = String(xml == null ? "" : xml);
  const leido = analizar(fuente);
  if (!leido.ok) return leido;
  const nodo = nodoEnRuta(leido.raiz, ruta);
  if (!nodo) return { ok: false, error: "el nodo no está en el layout" };
  const raiz = !Array.isArray(ruta) || ruta.length === 0;
  const valores = {};
  for (const def of PROPIEDADES) {
    const clave = nombreAndroidEnRuta(leido.raiz, ruta, def.nombre);
    const attr = clave && nodo.atributos && Object.prototype.hasOwnProperty.call(nodo.atributos, clave)
      ? nodo.atributos[clave] : "";
    valores[def.nombre] = attr === undefined || attr === null ? "" : String(attr);
  }
  return {
    ok: true,
    tipo: String(nodo.nombre || "").replace(/^.*\./, ""),
    id: valores["android:id"],
    raiz,
    valores,
    propiedades: propiedadesDisponibles({ tipo: nodo.nombre, raiz }).flatMap(def=>{
      const bloqueo=bloqueoLado(leido.raiz,ruta,nodo,def);
      if(!bloqueo)return [def];
      const clave=nombreAndroidEnRuta(leido.raiz,ruta,def.nombre);
      // Un XML importado puede tener un eje en conflicto. Mostrar sólo
      // ese atributo existente para que se pueda retirar, no prometer que
      // editarlo cambiaría la geometría.
      return def.ejeEspaciado&&clave&&Object.hasOwn(nodo.atributos||{},clave)
        ? [{...def,soloQuitar:true,ayuda:"Vacío quita este atajo. "+bloqueo}]
        : [];
    }),
  };
}

// Escribe una propiedad en el nodo. Devuelve el XML nuevo con el cambio mínimo (solo el atributo) y
// el valor normalizado. Un valor vacío solo quita atributos opcionales.
export function escribirPropiedad(xml, ruta, nombre, valor) {
  const fuente = String(xml == null ? "" : xml);
  const def = definicionPropiedad(String(nombre || ""));
  if (!def) return { ok: false, error: "propiedad desconocida: " + nombre };
  const leido = analizar(fuente);
  if (!leido.ok) return leido;
  const nodo = nodoEnRuta(leido.raiz, ruta);
  if (!nodo) return { ok: false, error: "el nodo no está en el layout" };
  if (def.soloTextoDireccional && !propiedadesDisponibles({tipo:nodo.nombre, raiz:!Array.isArray(ruta)||!ruta.length}).some(p=>p.nombre===def.nombre))
    return {ok:false, propiedad:def.nombre, error:"La dirección/alineación textual no está disponible en esta vista."};
  if(def.soloTipografia && !CON_TIPOGRAFIA.test(String(nodo.nombre).replace(/^.*\./,"")))
    return {ok:false, propiedad:def.nombre, error:"La tipografía no está disponible en esta vista."};
  const bloqueo = bloqueoLado(leido.raiz, ruta, nodo, def);
  const clave = nombreAndroidEnRuta(leido.raiz, ruta, def.nombre);
  if (!clave) return { ok: false, error: "el prefijo android pertenece a otro espacio de nombres" };
  const actual = nodo.atributos && Object.prototype.hasOwnProperty.call(nodo.atributos, clave)
    ? nodo.atributos[clave] : undefined;
  const entrada=String(valor??"");
  const ejeExistente=def.ejeEspaciado&&actual!==undefined&&
    (!def.soloHijo||Array.isArray(ruta)&&ruta.length>0);
  const retirarEje=ejeExistente&&!entrada.trim();
  const ejeSinCambio=ejeExistente&&entrada===actual&&entrada!=="";
  if (bloqueo&&!retirarEje&&!ejeSinCambio) return { ok: false, propiedad: def.nombre, error: "No se puede editar: " + bloqueo };
  if (!retirarEje&&actual !== undefined && String(valor == null ? "" : valor) === actual &&
      (actual !== "" || def.tipo !== "dimension")) {
    return { ok: true, xml: fuente, cambio: false, valor: actual };
  }
  const normalizado = normalizarPropiedad(def, valor);
  if (normalizado === "" && def.tipo === "dimension") {
    return { ok: false, propiedad: def.nombre, error: "La dimensión no puede quedar vacía: " + def.ayuda };
  }
  if (!retirarEje&&normalizado === actual) return { ok: true, xml: fuente, cambio: false, valor: normalizado };
  if (normalizado === null) {
    return {
      ok: false,
      propiedad: def.nombre,
      error: def.nombre + ": «" + String(valor == null ? "" : valor) + "» no es un valor válido (" +
        def.ayuda + ")",
    };
  }
  const tag = fuente.slice(nodo.desde, nodo.hasta);
  const nuevoTag = cambiarAtributoDeFicha(tag, clave, normalizado === "" ? null : normalizado);
  if (nuevoTag === null) return { ok: false, error: "la etiqueta contiene atributos ambiguos o mal formados" };
  const nuevo = fuente.slice(0, nodo.desde) + nuevoTag + fuente.slice(nodo.hasta);
  return { ok: true, xml: nuevo, cambio: nuevo !== fuente, valor: normalizado };
}

// --- tipo del layout raíz --------------------------------------------------------------------

// Cambia la etiqueta de la raíz conservando sus atributos y sus hijos. Solo entre los tipos que este
// editor coloca igual; el resto se rechaza por su nombre.
export function cambiarTipoRaiz(xml, tipo) {
  const fuente = String(xml == null ? "" : xml);
  const nuevoTipo = String(tipo || "").replace(/^.*\./, "");
  if (nuevoTipo === RAIZ_RECHAZADA) {
    return { ok: false, rechazado: RAIZ_RECHAZADA, error: MOTIVO_RELATIVE };
  }
  if (!RAIZ_PERMITIDA.includes(nuevoTipo)) {
    return { ok: false, error: "tipo de raíz desconocido: " + tipo };
  }
  const leido = analizar(fuente);
  if (!leido.ok) return leido;
  const raiz = leido.raiz;
  const actual = String(raiz.nombre || "").replace(/^.*\./, "");
  if (actual === nuevoTipo) {
    return { ok: true, xml: fuente, cambio: false, tipo: nuevoTipo };
  }
  if (!RAIZ_PERMITIDA.includes(actual)) {
    return {
      ok: false,
      rechazado: actual,
      error: "no se cambia una raíz " + actual + ": solo entre LinearLayout y FrameLayout",
    };
  }
  let tag = fuente.slice(raiz.desde, raiz.hasta).replace(/^<([A-Za-z_][\w.]*)/, "<" + nuevoTipo);
  const autocierre = /\/>\s*$/.test(tag);
  if (autocierre) {
    if (nuevoTipo === "LinearLayout" && !atributoLocal(raiz.atributos, "orientation")) {
      tag = conAtributo(tag, "android:orientation", "vertical");
    }
    const nuevo = fuente.slice(0, raiz.desde) + tag + fuente.slice(raiz.hasta);
    const revisado = analizar(nuevo);
    if (!revisado.ok) return revisado;
    return { ok: true, xml: nuevo, cambio: true, tipo: nuevoTipo };
  }
  // la orientación solo tiene sentido en un lineal: al pasar a marco se quita y al revés se pone
  if (nuevoTipo === "LinearLayout") {
    tag = conAtributo(tag, "android:orientation",
      atributoLocal(raiz.atributos, "orientation") || "vertical");
  } else {
    tag = conAtributo(tag, "android:orientation", null);
  }
  const cierre = fuente.lastIndexOf("</", raiz.fin - 1);
  if (cierre < 0) return { ok: false, error: "la raíz no cierra con una etiqueta" };
  const nuevo = fuente.slice(0, raiz.desde) + tag + fuente.slice(raiz.hasta, cierre) +
    "</" + nuevoTipo + ">" + fuente.slice(raiz.fin);
  const revisado = analizar(nuevo);
  if (!revisado.ok) return revisado;
  if (String(revisado.raiz.nombre).replace(/^.*\./, "") !== nuevoTipo) {
    return { ok: false, error: "el cambio de raíz no dejó un " + nuevoTipo };
  }
  return { ok: true, xml: nuevo, cambio: true, tipo: nuevoTipo };
}
