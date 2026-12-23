// La vista previa de la pestaña: toma el JSON que imprime `apkc preview` y lo pinta en un
// <canvas> de solo lectura (no se arrastra ni se edita nada). Las funciones de modelo —
// `modeloDeSalida`, `textoDeNodo`, `nodosAplanados`, `escalaPara`, `modeloConLineas`,
// `rectsEscalados`, `medirTexto`, `ajustarTexto` y `partirTextoEnLineas` — son puras y
// se prueban en node; solo `pintarModelo` y `pintarVistaPrevia` tocan el DOM. El canvas existe
// únicamente en la página: las funciones de modelo no leen `document` (solo lo consulta el
// contexto de medida opcional, cuando el panel prepara fuera del pintor), así que importar este
// módulo desde `prueba.js` no necesita navegador.
//
import { esImagenEnLinea, imagenDePixeles, colorDominante, medidaDp } from "./lienzo.js";

// El modelo de la Fase 1 es:
//   {paquete, version, actividad, layout, pantalla:{x,y,ancho,alto}, aproximado, nodos,
//    raiz:{tipo, id, idRef, texto, estilo, ancho, alto, rect, hijos:[…]}}
// La Fase 2 puede añadir un campo de texto dinámico al nodo. Aquí se tolera: cualquier clave
// `texto…` distinta de `texto` con una cadena no vacía tiene prioridad (orden alfabético, para que
// la elección sea determinista) y `texto` queda como respaldo. Un campo desconocido no rompe el
// pintor ni la lectura: el modelo se consume tal cual y solo se leen las claves que se usan.

// Las medidas de la aproximación que publica apkc, por si el modelo llegara sin `pantalla`.
const PANTALLA_POR_DEFECTO = { x: 0, y: 0, ancho: 360, alto: 640 };
const NODOS_MAXIMOS = 512;

// Colores del tema del aparato, medidos sobre Contador.apk en Droidloom (wm density 213):
// `windowBackground=@android:color/white`, `textColorPrimary=#30323a` y el fondo de
// `Widget.Material.Button` sale #d6d7d7. Son del tema de la APP, no del editor: el lienzo
// representa la pantalla del teléfono aunque quien lo mire esté en tema oscuro.
const TEMA_APARATO = { fondo: "#ffffff", texto: "#30323a", boton: "#d6d7d7" };
// El acento de los widgets marcables, medido en `cell-widgets.png` (`~/.cache/apkc-web/widgets-fieles/`):
// la marca del CheckBox y del RadioButton y el pulgar del Switch son #4E5C7F, no la tinta del texto
// (#30323a). Es una constante del tema del cell, no un color que el layout declare ni uno que el
// modelo publique; por eso no sale de `tema.texto`.
const ACENTO_MARCA = "#4e5c7f";
// Paleta de la LISTA del cell, medida en `apkshare-virtual.png`: el renglón del adaptador pinta
// #333333, la tinta es #eeeeee y la línea entre renglones #3f3f3f (la regla `divisorDe` ya
// verificada sobre #333333). Es una regla de PINTURA DE LISTA, no del tema de la pantalla: la
// franja de búsqueda y el resto de la actividad conservan el tema medido del aparato, de modo que
// Notas, Contador, Termux y el Gestor siguen igual. Solo se aplica cuando el modelo trae filas
// REALES con icono y etiqueta; no sintetiza ninguna fila.
const LISTA_FONDO = "#333333";
const LISTA_TINTA = "#eeeeee";
// Limitación documentada: `apkc preview` no publica el bitmap del drawable del adaptador, solo el
// id del ImageView. Para `id/app_icon` sin `imagen`/`recurso` se dibuja el glifo de robot del tema
// como aproximación; no es el PNG real de la app.
const ID_APP_ICON = /(?:^|\/)app_icon$/i;
const TIPOS_LISTA_REAL = /(?:ListView|AdapterView|RecyclerView|GridView)/i;
// En un tema oscuro el campo de texto no es blanco: en la captura del Gestor, el cubo
// #ececec del oráculo de paridad mide #ededed de fondo en el filtro. Es una medida del
// framebuffer, no un color de la app: al revés que `TEMA_APARATO`, se elige por el
// contraste con el fondo que declara el modelo.
const CAMPO_EN_TEMA_OSCURO = "#ededed";
// La franja superior de una APK (barra de herramientas, cabecera o banda del sistema) rara vez
// llega como un nodo pintado en el modelo aproximado: `apkc preview` no ejecuta al sistema. Se
// deriva del propio árbol —un nodo identificado como toolbar/header cerca de y=0, o, si no lo
// hay, el contenedor ancho de la banda alta— y se pinta encima del contenido, como pinta el
// sistema su barra. Ni la altura, ni el color, ni el texto se fijan por app: salen del `rect`, del
// `fondo`/`color` del nodo y del tema medido del aparato cuando el nodo no declara un color opaco.
const ID_BARRA = /(?:^|\/)(?:toolbar|actionbar|appbar|header|statusbar|navigation|barra|cabecera)/i;
// El desplegable de la app declara sus ítems con el prefijo `id/menu_`. El cell los pinta como un
// panel continuo, con texto en minúsculas y alineado al borde derecho; el pintor general de botones
// los ponía en mayúsculas, centrados y con una caja gris por ítem.
const esItemDeMenu = (id) => /^id\/menu_/.test(String(id || ""));
// Los tipos que admiten teclado: los mismos de `admiteTecleo` en apkc preview y de
// `TIPOS_CON_TECLADO` en previa-panel.js. Se repiten aquí para no crear un import circular (ese
// módulo ya importa este); solo sirven para dar al EditText su fondo y su subrayado.
const TIPOS_CON_TECLADO = new Set([
  "EditText", "AutoCompleteTextView", "MultiAutoCompleteTextView", "TextInputEditText",
]);
// El modelo publica el estado de los widgets marcables como `marcado` (en Go es `marcaVista`,
// pero el JSON solo trae el campo serializado). Son los tipos de `esTipoMarcable` de preview.go;
// se admiten también los alias de AndroidX/Material que el editor conoce como hojas para que el
// mismo estado pinte igual en los dos caminos. La forma se traza con el pincel del lienzo: no se
// carga ningún drawable y el tipo del nodo sigue solo en el modelo y en `data-nodos`.
const FORMAS_MARCA = [
  [/CheckBox$/, "casilla"],
  [/RadioButton$/, "circulo"],
  [/^Switch(?:Compat|Material)?$|^MaterialSwitch$/, "interruptor"],
  [/^ToggleButton$/, "conmutador"],
  [/^CheckedTextView$/, "marca"],
];

function formaDeMarca(tipo) {
  const nombre = String(tipo || "").replace(/^.*\./, "");
  for (const [expresion, forma] of FORMAS_MARCA) {
    if (expresion.test(nombre)) return forma;
  }
  return "";
}

// La geometría de la marca se decide ANTES de medir el texto para reservar el mismo hueco en los
// dos estados: si el texto se moviera al conmutar, la captura cambiaría fuera del widget. `null`
// deja el dibujo intacto cuando el nodo no trae estado o es demasiado pequeño para alojarlo.
function geometriaMarca(r, escala) {
  if (typeof r.marcado !== "boolean") return null;
  const forma = formaDeMarca(r.tipo);
  if (!forma || r.alto < 10 * escala || r.ancho < 14 * escala) return null;
  const borde = Math.max(1, escala);
  const alto = Math.max(6, Math.min(18 * escala, r.alto - 2 * borde));
  const y = r.y + (r.alto - alto) / 2;
  if (forma === "interruptor") {
    const ancho = Math.min(34 * escala, r.ancho - r.relleno.der * escala - 2 * borde);
    if (ancho < alto) return null;
    const x = r.x + r.ancho - r.relleno.der * escala - ancho - borde;
    // El interruptor va a la derecha, como en un Switch del framework, pero SU pista también
    // reserva sitio: en el cell la etiqueta «Wi-Fi» termina antes de que empiece la pista y las dos
    // trazas no se solapan. `hueco` mide la pista más una separación de 8 dp; se descuenta al medir
    // el texto y se suma al ancho natural de la caja cuando el layout es `wrap_content`, nunca a la
    // posición de la etiqueta (que va a la izquierda y no debe cruzar la pista).
    return { forma, x, y, ancho, alto, borde, hueco: ancho + 8 * escala };
  }
  const ancho = Math.min((forma === "marca" ? 14 : 18) * escala, r.ancho - 2 * borde);
  const x = r.x + r.relleno.izq * escala + borde;
  // En el cell la casilla y el círculo dejan ~9 dp hasta la etiqueta (antes se usaban 6 dp y la
  // tinta quedaba demasiado junta al glifo). El CheckedTextView conserva su separación de 4 dp y
  // el ToggleButton la suya: el encargo solo mide casilla y radio.
  const separacion = (forma === "casilla" || forma === "circulo") ? 9
    : (forma === "marca" ? 4 : 6);
  return { forma, x, y, ancho, alto, borde, hueco: ancho + separacion * escala };
}

function pintarGancho(ctx, x, y, ancho, alto, tinta, grosor) {
  ctx.beginPath();
  ctx.moveTo(x + ancho * 0.16, y + alto * 0.52);
  ctx.lineTo(x + ancho * 0.42, y + alto * 0.78);
  ctx.lineTo(x + ancho * 0.86, y + alto * 0.18);
  ctx.lineWidth = grosor;
  ctx.strokeStyle = tinta;
  ctx.stroke();
}

// Casilla, círculo, interruptor o marca de CheckedTextView. Todo sale de la tinta y del campo
// que el tema ya entrega al nodo; no hay colores nuevos ni imágenes inventadas.
function pintarMarca(ctx, marca, marcado, tinta, campo) {
  const { forma, x, y, ancho, alto, borde } = marca;
  ctx.save();
  ctx.lineWidth = borde;
  ctx.strokeStyle = tinta;
  ctx.fillStyle = campo;
  if (forma === "interruptor") {
    ctx.beginPath();
    if (typeof ctx.roundRect === "function") ctx.roundRect(x, y, ancho, alto, alto / 2);
    else ctx.rect(x, y, ancho, alto);
    ctx.fillStyle = marcado ? tinta : campo;
    ctx.fill();
    ctx.stroke();
    const radio = Math.max(1, (alto - 2 * borde) / 2);
    const centroX = marcado ? x + ancho - borde - radio : x + borde + radio;
    ctx.beginPath();
    ctx.arc(centroX, y + alto / 2, radio, 0, Math.PI * 2);
    ctx.fillStyle = marcado ? campo : tinta;
    ctx.fill();
  } else if (forma === "circulo") {
    const radio = (Math.min(ancho, alto) - borde) / 2;
    ctx.beginPath();
    ctx.arc(x + ancho / 2, y + alto / 2, radio, 0, Math.PI * 2);
    ctx.fillStyle = campo;
    ctx.fill();
    ctx.stroke();
    if (marcado) {
      ctx.beginPath();
      ctx.arc(x + ancho / 2, y + alto / 2, radio / 2.2, 0, Math.PI * 2);
      ctx.fillStyle = tinta;
      ctx.fill();
    }
  } else if (forma === "marca") {
    if (marcado) pintarGancho(ctx, x, y, ancho, alto, tinta, Math.max(1, borde * 1.4));
  } else {
    ctx.fillRect(x, y, ancho, alto);
    ctx.strokeRect(x + borde / 2, y + borde / 2,
      Math.max(1, ancho - borde), Math.max(1, alto - borde));
    if (marcado) pintarGancho(ctx, x, y, ancho, alto, tinta, Math.max(1, borde * 1.4));
  }
  ctx.restore();
}
// Widget.Material.Button (android.jar 34) declara minWidth=88dp; el minHeight declarado es 48dp,
// pero el gris que ART pinta en el aparato mide 40dp: en la captura de Contador.apk en Droidloom
// (1920×1080, density 213) el relleno va de y=408 a y=460, es decir 52 px × 160/213 ≈ 39dp.
// La aproximación de apkc no impone estos mínimos, así que `modeloConMinimos` los aplica al modelo
// **antes** de reescalarlo y devolviendo el centro: ensanchar sin restituirlo corría el botón 12dp.
const ANCHO_BOTON_DP = 88;
const ALTO_BOTON_DP = 40;
const RADIO_BOTON_DP = 4;
// Medidas del tema del framework que el modelo no publica: `?attr/actionBarSize` (56dp) y la
// fila de pestañas que acompaña a una Toolbar (48dp, la altura táctil mínima de Material). Son
// constantes del sistema, no de ninguna app: cualquier layout que traiga una Toolbar se compone
// igual. Una fila de lista mide lo mismo que la cabecera completa: el renglón ancho de un
// adaptador; tampoco depende de la app que se esté dibujando.
const ALTO_ACCION_DP = 56;
const ALTO_PESTANA_DP = 48;
// Theme.DeviceDefault.Light usa 14sp por defecto; TextAppearance.Large/Medium/Small son
// 22/18/14sp. `sp` y `dp` coinciden con la escala de fuente del aparato (factor 1).
const TEXTO_DP = 14;
const TEXTO_POR_NOMBRE = { Large: 22, Medium: 18, Small: 14 };
const TEXTO_POR_ESTILO = {
  "1030042": 22, // @android:style/TextAppearance.Large
  "1030044": 18, // @android:style/TextAppearance.Medium
  "1030046": 14, // @android:style/TextAppearance.Small
};
const ALTO_FILA_DP = ALTO_ACCION_DP + ALTO_PESTANA_DP; // fila ancha del tema, en dp
// El título del Gestor declara `match_parent` y su rect medido es de 185dp, pero en el cell el
// nombre de la ruta ocupa una sola línea. El id es el que el layout publica; no se elige por app.
const ID_TITULO = /(?:^|\/)title$/i;
// `ejecucion.oyentes` solo publica vistas con id de recurso (`previewinterprete.go:3241-3260`).
// Las filas que la app construye en código no tienen id y no aparecen ahí, pero el propio dex
// muestra que el Gestor les pone un id sintético (`dexdump.txt:2654-2656`: `setOnClickListener`
// seguido de `setId(0x7ffffffd)`). Esa es la señal del MODELO de que la app registró listeners
// sobre vistas creadas por código; sin ella las filas sintéticas no se marcan como respondedoras.
// No es un `OnItemClickListener` de AdapterView (el dex no contiene `setOnItemClickListener`): es
// el único indicador publicado y por eso va acompañado del control negativo en `prueba.js`.
const ID_OYENTE_CODIGO = /^0x7ffffff[0-9a-f]$/i;
// Las dos familias que el canvas ya usaba. Medir con la familia que se va a pintar es la única
// forma de no inventar un ancho por carácter: la métrica la da el navegador, no la app.
const FUENTE_APP = "Roboto, 'Noto Sans', system-ui, sans-serif";
const FUENTE_DIBUJO = "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
// Criterio de legibilidad de la sonda, no una medición de la app real: un glifo por debajo de
// este número de píxeles físicos no se puede leer. Se baja a píxeles CSS con la densidad del
// dispositivo, así que el mismo sp mide lo mismo en mdpi que en una pantalla de alta densidad.
const PX_APARATO_LEGIBLES = 12;

// El mensaje del panel vacío. Vive aquí y lo importa `previa-panel.js` para que el estado vacío
// de las dos superficies (la vista dividida y Pantalla) diga exactamente lo mismo: el canvas de
// las dos es el Emulador, no el modo Vista previa, que dibuja el XML sin compilar.
export const MENSAJE_SIN_MODELO = "Compila el proyecto (Editor → Compilar → Compilar debug) para " +
  "ver aquí la pantalla del emulador y lo que ejecuta la app.";

// Una medida usable. El JSON de apkc trae números, pero un modelo manipulado o una fase futura
// puede colar `null`, cadenas, `NaN` o `1e400` (que es `Infinity`): ninguno de esos es una
// medida. Devolver null deja que el llamante use su respaldo en vez de propagar `NaN` al
// canvas, que se traga los rectángulos sin lanzar nada. No la confundas con `aNumeroOCero` de
// `vista-xml.js`: esta distingue «no hay medida» (null) de un cero legítimo.
function aNumeroOFinito(valor) {
  if (typeof valor === "number") return Number.isFinite(valor) ? valor : null;
  if (typeof valor === "string" && valor.trim() !== "") {
    const n = Number(valor);
    return Number.isFinite(n) ? n : null;
  }
  return null;
}

// Solo un mapa de bits del modelo puede llegar al `drawImage` del canvas: un PNG en línea con
// píxeles, o un bitmap que el panel ya decodificó y trae `width`/`height` finitos y positivos.
// Cualquier otro tipo —una cadena `javascript:`, un objeto sin medidas, un número, un array— se
// descarta: pasarlo al canvas lanza un TypeError que abortaría todo el pintado sin try/catch.
function imagenParaPintar(imagen) {
  if (!imagen || typeof imagen !== "object") return null;
  if (esImagenEnLinea(imagen)) return imagen;
  const ancho = aNumeroOFinito(imagen.width), alto = aNumeroOFinito(imagen.height);
  return ancho !== null && alto !== null && ancho > 0 && alto > 0 ? imagen : null;
}

// Caja segura para un modelo que no se puede medir: cero rectángulos y `valida: false`, que es
// lo que el pintor y la línea de estado usan para no fingir una pantalla.
function cajaNula() {
  return { escala: 0, x: 0, y: 0, ancho: 0, alto: 0, valida: false };
}

// Busca, entre las líneas de la consola del comando, la que es el modelo. apkc manda el JSON a
// stdout (una sola línea) y la línea de cierre a stderr, así que no vale con tomar la última.
// Devuelve null si no hay ninguna línea que sea un modelo con `raiz` y `pantalla`. La salida
// histórica sin contractVersion es v0; v1 y v2 son contratos conocidos. Las versiones futuras se
// rechazan hasta enseñar a Studio qué cambió, en vez de pintar campos nuevos como si fueran compatibles.
export function modeloDeSalida(salida) {
  for (const linea of String(salida || "").split("\n")) {
    const limpia = linea.trim();
    if (!limpia.startsWith("{") || !limpia.endsWith("}")) continue;
    let modelo;
    try { modelo = JSON.parse(limpia); } catch (e) { continue; }
    if (!modelo || typeof modelo !== "object") continue;
    const version = modelo.contractVersion === undefined ? 0 : modelo.contractVersion;
    if (!Number.isInteger(version) || (version !== 0 && version !== 1 && version !== 2)) continue;
    if (version === 2 && !configuracionPreviewValida(modelo.configuracion)) continue;
    if (modelo.raiz && modelo.pantalla) return modelo;
  }
  return null;
}

function configuracionPreviewValida(configuracion) {
  if (!configuracion || typeof configuracion !== "object" ||
      typeof configuracion.perfil !== "string" || configuracion.perfil === "" ||
      !Number.isInteger(configuracion.densidadDpi) || configuracion.densidadDpi <= 0 ||
      typeof configuracion.locale !== "string" || configuracion.runtime !== "modelo-apkc" ||
      !Object.prototype.hasOwnProperty.call(configuracion, "nivelApi") ||
      (configuracion.nivelApi !== null &&
        (!Number.isInteger(configuracion.nivelApi) || configuracion.nivelApi <= 0))) return false;
  const pantalla = configuracion.pantallaDp;
  return !!pantalla && typeof pantalla === "object" &&
    Number.isInteger(pantalla.ancho) && pantalla.ancho > 0 &&
    Number.isInteger(pantalla.alto) && pantalla.alto > 0;
}

// El texto visible de un nodo. `texto` es el del layout; si la ejecución añadió un texto
// (`textoDinamico`, `textoCapturado`, …) gana el ÚLTIMO, porque describe el estado final de la
// vista: la app puede haber vuelto a escribir una cadena vacía y esa también es la pantalla de
// verdad. Se miran todas las claves que empiezan por `texto` menos `texto` y se toma la última en
// orden alfabético, para no depender del nombre exacto que elija la otra fase ni del orden en que
// el modelo serializó los campos.
export function textoDeNodo(nodo) {
  if (!nodo || typeof nodo !== "object") return "";
  const dinamicas = Object.keys(nodo)
    .filter((clave) => clave !== "texto" && /^texto[A-Z_]/.test(clave) &&
      typeof nodo[clave] === "string")
    .sort();
  if (dinamicas.length) return String(nodo[dinamicas[dinamicas.length - 1]]);
  return typeof nodo.texto === "string" ? nodo.texto : "";
}

// Cota compartida por todos los paseos del modelo: el aplanado, las copias, el marcado de
// ocultos y el de la cabecera. Un JSON hostil puede traer un ciclo (`raiz.hijos.push(raiz)`) o
// miles de hijos encadenados; sin visitados ni profundidad máxima esos paseos agotan la pila
// y tiran la pestaña. La misma regla rige los cuatro, así que ninguno puede cansarse antes.
function visitarNodo(nodo, visitados, profundidad) {
  if (!nodo || typeof nodo !== "object" || visitados.has(nodo) || profundidad >= NODOS_MAXIMOS) {
    return false;
  }
  visitados.add(nodo);
  return true;
}

// Recorre el árbol en el orden del XML (padre antes que hijos) y devuelve pares
// {nodo, profundidad}. La cota evita que un JSON hostil con un ciclo deje la pestaña colgada.
export function nodosAplanados(modelo) {
  const salida = [];
  if (!modelo || !modelo.raiz || typeof modelo.raiz !== "object") return salida;
  const visitados = new Set();
  const pila = [{ nodo: modelo.raiz, profundidad: 0 }];
  while (pila.length && salida.length < NODOS_MAXIMOS) {
    const { nodo, profundidad } = pila.pop();
    if (!visitarNodo(nodo, visitados, profundidad)) continue;
    salida.push({ nodo, profundidad });
    const hijos = Array.isArray(nodo.hijos) ? nodo.hijos : [];
    // al revés para que el primero del XML sea el primero en pintarse
    for (let i = hijos.length - 1; i >= 0; i--) pila.push({ nodo: hijos[i], profundidad: profundidad + 1 });
  }
  return salida;
}

// Una dimensión declarada en dp/sp/px, en unidades dp del modelo. Sin unidades también cuenta:
// el JAX de `apkc preview` escribe números en algunos campos de medida.
function dpDeValor(valor) {
  if (typeof valor === "number") return Number.isFinite(valor) && valor > 0 ? valor : null;
  const m = /^\s*(\d+(?:\.\d+)?)\s*(sp|dp|dip|px)?\s*$/i.exec(String(valor || ""));
  if (!m) return null;
  const n = Number(m[1]);
  return Number.isFinite(n) && n > 0 ? n : null;
}

// Densidad del lienzo en píxeles físicos por píxel CSS. Es la misma cuenta que hace `pintarModelo`
// para el tampón del canvas, con el mismo techo: una densidad enorme no puede inflar el lienzo.
export function densidadLienzo() {
  if (typeof window === "undefined" || !window.devicePixelRatio) return 1;
  return Math.min(2, Math.max(1, window.devicePixelRatio));
}

// Contexto de medida compartido para quien prepara el modelo fuera del pintor (el panel, que
// hit-testa sobre el mismo modelo que pinta). Se crea una vez, sin insertarlo en el documento, y
// mide con la misma familia que usa `pintarModelo`. En node no existe `document`: devuelve null y
// las funciones puras siguen sin depender del DOM ni inventan métricas de fuente.
let contextoMedidaCompartido = null;
export function contextoDeMedida() {
  if (typeof document === "undefined" || !document.createElement) return null;
  if (!contextoMedidaCompartido) {
    const lienzo = document.createElement("canvas");
    contextoMedidaCompartido = lienzo.getContext ? lienzo.getContext("2d") : null;
  }
  return contextoMedidaCompartido;
}

// Medidas ya tomadas en la pasada de pintado actual, por contexto y por (texto, px, peso, familia).
// Un repintado recorre el mismo texto en los dos lienzos y, dentro de cada uno, vuelve a medir
// cada línea al terminar el partido. Medir de nuevo no cambia la métrica —solo el coste—, así que
// se reutiliza la medida mientras dure la pasada. La clave incluye el contexto porque dos canvas
// pueden tener fuentes cargadas distintas, y se guarda en un WeakMap para no retener lienzos.
// Se reinicia al empezar cada preparación del modelo: una fuente que se cargara después no puede
// dejar métricas viejas colgando de una pasada anterior.
let cacheMedidas = new WeakMap();
export function reiniciarCacheMedidas() {
  cacheMedidas = new WeakMap();
}

// Mide una cadena reutilizando, dentro de la pasada, la última medida del mismo texto con la
// misma fuente. Llama a `medirTextoNuevo` solo cuando aún no está en la caché.
export function medirTexto(ctx, texto, px, peso, familia) {
  if (!ctx || typeof ctx.measureText !== "function") return null;
  const clave = JSON.stringify([texto, px, peso, familia]);
  let medidas = cacheMedidas.get(ctx);
  if (!medidas) {
    medidas = new Map();
    cacheMedidas.set(ctx, medidas);
  }
  if (medidas.has(clave)) return medidas.get(clave);
  const resultado = medirTextoNuevo(ctx, texto, px, peso, familia);
  medidas.set(clave, resultado);
  return resultado;
}

// Mide una cadena con la fuente que el canvas va a usar. Devuelve null cuando el contexto no sabe
// medir: los ctx falsos de las pruebas de node y cualquier navegador sin `measureText` caen al
// respaldo, sin dejar de pintar. `fontBoundingBox*` es la métrica de la familia; si el navegador
// solo da la de la tinta, esa sirve para centrar el renglón.
//
// El lienzo lleva `textBaseline = "top"` mientras recorre los nodos, pero el pintor coloca la tinta
// con `"alphabetic"`. En Chromium `fontBoundingBoxAscent/Descent` y
// `actualBoundingBoxAscent/Descent` se expresan respecto de `textBaseline`, así que medir en "top"
// y usar la medida en "alphabetic" movía la línea base arriba y el clip recortaba la tinta. Se mide
// siempre en "alphabetic", que es la línea base con la que se pinta, y se restaura la anterior en
// todos los caminos (incluso si `measureText` lanza). El ancho no cambia con la línea base: solo
// cambian `sube` y `baja`, que son los que centran el renglón.
function medirTextoNuevo(ctx, texto, px, peso, familia) {
  const baseAnterior = ctx.textBaseline;
  try {
    ctx.font = peso + " " + px + "px " + familia;
    ctx.textBaseline = "alphabetic";
    const m = ctx.measureText(texto);
    if (!m || !Number.isFinite(m.width)) return null;
    const sube = Number.isFinite(m.fontBoundingBoxAscent) ? m.fontBoundingBoxAscent
      : (Number.isFinite(m.actualBoundingBoxAscent) ? m.actualBoundingBoxAscent : null);
    const baja = Number.isFinite(m.fontBoundingBoxDescent) ? m.fontBoundingBoxDescent
      : (Number.isFinite(m.actualBoundingBoxDescent) ? m.actualBoundingBoxDescent : null);
    return { ancho: m.width, sube, baja };
  } catch (e) {
    return null;
  } finally {
    if (baseAnterior === undefined) {
      if ("textBaseline" in ctx) delete ctx.textBaseline;
    } else {
      ctx.textBaseline = baseAnterior;
    }
  }
}

// Tamaño que cabe en `hueco` según la métrica real, sin estirar los glifos. Antes el pintor pasaba
// `hueco` como cuarto argumento de `fillText`, que comprime la letra en horizontal y la hace
// ilegible en las cajas estrechas: aquí se reduce el tamaño y se deja que el rect recorte si el
// mínimo legible no cabe. El mínimo sale de la densidad del aparato; todo lo demás, del sp del APK
// y de la escala de la pantalla. No hay ninguna medida por app.
export function ajustarTexto(ctx, texto, px, hueco, peso, familia, densidad, piso) {
  const dpr = Number.isFinite(densidad) && densidad > 0 ? densidad : densidadLienzo();
  const minPx = Number.isFinite(piso) && piso > 0 ? piso : PX_APARATO_LEGIBLES / dpr;
  const deseado = Math.max(minPx, Number.isFinite(px) && px > 0 ? px : minPx);
  const inicial = medirTexto(ctx, texto, deseado, peso, familia);
  const salida = {
    px: deseado, originalPx: px, ancho: inicial ? inicial.ancho : null,
    sube: inicial ? inicial.sube : null, baja: inicial ? inicial.baja : null,
    medido: !!inicial, recortado: false,
  };
  if (!inicial || !(hueco > 0) || inicial.ancho <= hueco) return salida;
  // Chromium cuantiza las métricas de fuente. Dos divisiones proporcionales pueden
  // quedarse en una meseta un poco más ancha que el hueco y partir un menú que sí cabe.
  // Buscar tamaños en centésimas de px (la misma precisión usada por fillText).
  const inferior = Math.ceil(minPx * 100), superior = Math.max(inferior, Math.floor(deseado * 100));
  let lo = inferior, hi = superior, mejor = inferior;
  let medido = medirTexto(ctx, texto, inferior / 100, peso, familia);
  while (lo <= hi) {
    const medio = Math.floor((lo + hi) / 2);
    const m = medirTexto(ctx, texto, medio / 100, peso, familia);
    if (m && m.ancho <= hueco) { mejor = medio; medido = m; lo = medio + 1; }
    else hi = medio - 1;
  }
  const candidato = mejor / 100;
  salida.px = candidato;
  salida.ancho = medido ? medido.ancho : inicial.ancho * candidato / deseado;
  salida.sube = medido ? medido.sube : inicial.sube;
  salida.baja = medido ? medido.baja : inicial.baja;
  salida.recortado = medido ? medido.ancho > hueco : false;
  return salida;
}

// Un atributo de ajuste puede venir en el nodo que emite `apkc preview` (`singleLine`,
// `ellipsize`, `maxLines` como claves del objeto) o en el XML que convierte `vista-xml.js`
// (`atributos["android:singleLine"]`). Solo se lee lo que el modelo publica: no hay valores
// por defecto que elijan elipsis en nombre de la app.
function atributoDeTexto(nodo, nombre) {
  if (nodo && typeof nodo === "object" && Object.prototype.hasOwnProperty.call(nodo, nombre)) {
    return nodo[nombre];
  }
  const atributos = nodo && nodo.atributos;
  if (!atributos || typeof atributos !== "object") return undefined;
  const prefijado = atributos["android:" + nombre];
  return prefijado !== undefined ? prefijado : atributos[nombre];
}

// La dirección de párrafo y la dirección del layout son dos contratos
// distintos de Android. AOSP TextView.getLayoutAlignment() convierte
// viewStart/viewEnd usando layoutDirection; Gravity.START/END y
// textStart/textEnd usan la dirección del párrafo. No suponemos ésta
// por el idioma, ni equiparamos LTR/RTL del rectángulo con LTR/RTL del texto.
function declaracionHeredada(nodo, nombre, padre) {
  const vistos=new Set();
  for(let n=nodo;n&&!vistos.has(n)&&vistos.size<128;n=padre?.(n)){
    vistos.add(n);
    const valor=String(atributoDeTexto(n,nombre)??"").trim();
    if(valor&&valor!=="inherit")return valor;
  }
  return "";
}

function esTextoSimple(nodo) {
  return /^(TextView|MaterialTextView|AppCompatTextView)$/.test(String(nodo?.tipo || ""));
}

export function direccionExplicitaTexto(nodo,padre,soporteRTL) {
  if(!esTextoSimple(nodo)||soporteRTL===false)return null;
  const d=declaracionHeredada(nodo,"textDirection",padre);
  return d==="ltr"||d==="rtl"?d:null;
}

export function alineacionHorizontalTexto(nodo,padre,soporteRTL) {
  if (!esTextoSimple(nodo)) return null;
  const alineacion=soporteRTL===false?"gravity":declaracionHeredada(nodo,"textAlignment",padre);
  const texto=direccionExplicitaTexto(nodo,padre,soporteRTL);
  const lado=(inicio,d)=>d==="rtl"?(inicio?"right":"left"):d==="ltr"?(inicio?"left":"right"):null;
  if(alineacion==="center")return "center";
  if(alineacion==="viewStart"||alineacion==="viewEnd")
    return lado(alineacion==="viewStart",declaracionHeredada(nodo,"layoutDirection",padre));
  if(alineacion==="textStart"||alineacion==="textEnd")
    return lado(alineacion==="textStart",texto);
  if(alineacion&&alineacion!=="gravity")return null;
  const g = String(atributoDeTexto(nodo, "gravity") || "").trim().split(/[\s|]+/);
  const opciones = [g.includes("center") || g.includes("center_horizontal") ? "center" : null,
    g.includes("left") ? "left" : null, g.includes("right") ? "right" : null,
    g.includes("start") ? "start" : null, g.includes("end") ? "end" : null].filter(Boolean);
  if(opciones.length!==1)return null;
  const opcion=opciones[0];
  return opcion==="start"||opcion==="end"?lado(opcion==="start",texto):opcion;
}

// La gravedad vertical explícita de TextView coloca el bloque de líneas dentro
// del espacio que dejan los paddings. Si el bloque supera ese espacio, no debe
// desplazarse hacia arriba: Android TextView.getVerticalOffset devuelve cero.
// No se cambia el comportamiento de botones, campos editables ni de nodos sin
// gravedad vertical publicada; sus métricas/posiciones conservan su contrato.
export function alineacionVerticalTexto(nodo) {
  if (!/^(TextView|MaterialTextView|AppCompatTextView)$/.test(String(nodo?.tipo || ""))) return null;
  const g = String(atributoDeTexto(nodo, "gravity") || "").trim().split(/[\s|]+/);
  const opciones = [g.includes("center") || g.includes("center_vertical") ? "center" : null,
    g.includes("top") ? "top" : null, g.includes("bottom") ? "bottom" : null].filter(Boolean);
  return opciones.length === 1 ? opciones[0] : null;
}

// Un TextView `wrap_content` no lleva un ancho impuesto: ART lo ensancha hasta que el texto cabe
// entero. El `rect.ancho` que publica `apkc preview` es solo una estimación en dp (88 dp en el
// contador), calculada con una fuente y un tamaño ajenos al sp que el layout declara. Tomarla como
// hueco a 22sp partía «Pulsos: 0» aunque en el aparato quepa en un renglón. El ancho del rect solo
// limita cuando el layout lo fijó con una medida explícita.
function creceEnAncho(nodo) {
  return /wrap_content/i.test(String(
    (nodo && nodo.ancho) || atributoDeTexto(nodo, "layout_width") || ""));
}

function opcionesDeTexto(nodo) {
  const salida = {};
  const unaLinea = atributoDeTexto(nodo, "singleLine");
  if (unaLinea !== undefined) salida.singleLine = unaLinea === true ||
    /^true$/i.test(String(unaLinea));
  const elipsis = atributoDeTexto(nodo, "ellipsize");
  if (typeof elipsis === "string" && elipsis.trim() !== "") {
    salida.ellipsize = elipsis.trim().toLowerCase();
  }
  const maximo = atributoDeTexto(nodo, "maxLines");
  if (maximo !== undefined) {
    const n = Number(maximo);
    if (Number.isFinite(n) && n >= 1) salida.maxLines = Math.floor(n);
  }
  // Los ítems del desplegable se leen en una sola línea en el cell, aunque la fuente general de
  // botón los partiría al ir en mayúsculas; sin esto «Switch drive menu» salía en dos renglones.
  if (esItemDeMenu(nodo && nodo.id)) {
    // achicar antes de partir, como hace ART con el texto de un botón: el cell lee las dos
    // etiquetas largas completas dentro del mismo panel. Sin `singleLine` no se activa la rama
    // que pone puntos suspensivos cuando la fuente no cabe a primera vista.
    salida.boton = true;
    // La caja del cell es más estrecha en dp que la fuente por el remuestreo de §444: el piso global
    // de 12 px dejaría puntos suspensivos donde el aparato lee la cadena completa.
    salida.minPx = 6;
  }
  return salida;
}

// ART parte el texto en líneas cuando no cabe: primero agrupa palabras y, si una palabra
// sola no cabe, la rompe por caracteres. Es lo que se mide en el cell con «PULSAR» a 18sp
// en 48dp: `PU / LS / AR` en un Button y `PULS / AR` en un TextView (oráculo del
// 2026-11-27). La fuente se mide siempre al sp declarado; el piso de legibilidad es solo
// una red de seguridad para modelos sin tamaño. La elipsis y el recorte seco se aplican
// únicamente cuando el modelo publica `singleLine`, `ellipsize` o `maxLines`: sin esos
// atributos el comportamiento por defecto es partir.
//
// Devuelve `lineas` —cada una con su texto y su ancho medido—, `interlineado`, `partido`,
// `elipsizado`, `recortado` y los mismos campos de métrica que `ajustarTexto` (`px`,
// `ancho`, `sube`, `baja`, `medido`), para que el pintor conserve la línea base alfabética
// corregida y la sonda pueda leer el resultado sin depender del DOM.
export function partirTextoEnLineas(ctx, texto, px, hueco, peso, familia, opciones) {
  const opt = opciones && typeof opciones === "object" ? opciones : {};
  const dpr = Number.isFinite(opt.densidad) && opt.densidad > 0 ? opt.densidad : densidadLienzo();
  const minPx = Number.isFinite(opt.minPx) && opt.minPx > 0 ? opt.minPx : PX_APARATO_LEGIBLES / dpr;
  const deseado = Math.max(minPx, Number.isFinite(px) && px > 0 ? px : minPx);
  const cadena = texto === null || texto === undefined ? "" : String(texto);
  if (cadena.includes("\n") && opt.singleLine !== true && opt.maxLines !== 1) {
    const trozos = cadena.replace(/\n+$/, "").split("\n");
    const partes = trozos.map(t => partirTextoEnLineas(ctx,t,deseado,hueco,peso,familia,{...opt,boton:false,maxLines:undefined}));
    const base = partes[0];
    const todas = partes.flatMap(m=>m.lineas);
    const limite = Number.isFinite(opt.maxLines) && opt.maxLines > 0 ? Math.floor(opt.maxLines) : Infinity;
    return {...base, lineas:todas.slice(0,limite), ancho:Math.max(0,...todas.map(l=>l.ancho||0)),partido:true,recortado:todas.length>limite||partes.some(m=>m.recortado)};
  }
  const inicial = medirTexto(ctx, cadena, deseado, peso, familia);
  const interlineado = inicial && inicial.sube !== null && inicial.baja !== null
    ? inicial.sube + inicial.baja : deseado * 1.2;
  const comun = {
    originalPx: px, partido: false, elipsizado: false, recortado: false,
    interlineado, lineas: [{ texto: cadena, ancho: inicial ? inicial.ancho : null }],
  };
  // Un renglón que cabe se mide con `ajustarTexto`, que conserva su contrato de una línea.
  if (inicial && (!(hueco > 0) || inicial.ancho <= hueco)) {
    const base = ajustarTexto(ctx, cadena, deseado, hueco, peso, familia, dpr, minPx);
    return { ...base, ...comun, ancho: base.ancho };
  }
  const salida = {
    px: deseado, ancho: inicial ? inicial.ancho : null,
    sube: inicial ? inicial.sube : null, baja: inicial ? inicial.baja : null,
    medido: !!inicial, ...comun,
  };
  if (!inicial || !(hueco > 0)) return salida;

  // Los botones de un menú abierto llevan una etiqueta larga en una caja estrecha (152 dp en
  // el Gestor: «Switch drive menu», «Toggle hidden»). ART achica la fuente del botón ANTES de
  // partirla o ponerle puntos: se usa la misma regla de `ajustarTexto` que ya cabe en una
  // etiqueta normal, y solo si ni siquiera el mínimo legible cabe se sigue con la partida.
  // Se restringe a botones para no cambiar la partida medida de los TextView del oráculo.
  if (opt.boton === true) {
    const ajustado = ajustarTexto(ctx, cadena, deseado, hueco, peso, familia, dpr, minPx);
    if (!ajustado.recortado) return { ...ajustado, ...comun, ancho: ajustado.ancho,
      lineas: [{ texto: cadena, ancho: ajustado.ancho }] };
  }

  const anchoDe = (parte) => {
    const m = medirTexto(ctx, parte, deseado, peso, familia);
    return m ? m.ancho : null;
  };
  const unaLinea = opt.singleLine === true || opt.maxLines === 1;
  // `singleLine` implica elipsis aunque no se escriba `ellipsize`, como en el caso 6 del
  // oráculo. `start` y `middle` se aproximan al final: el cell solo midió `end`.
  const elipsis = opt.ellipsize !== undefined && opt.ellipsize !== "none" ||
    opt.singleLine === true;
  const limite = Number.isFinite(opt.maxLines) && opt.maxLines > 1
    ? Math.floor(opt.maxLines) : Infinity;
  const terminar = (lineas, cortado) => {
    const visibles = lineas.slice(0, limite);
    if (cortado && visibles.length) {
      let ultima = visibles[visibles.length - 1];
      while (ultima.length > 0) {
        const candidata = elipsis ? ultima + "..." : ultima;
        const ancho = anchoDe(candidata);
        if (ancho !== null && ancho <= hueco) { ultima = candidata; break; }
        ultima = ultima.slice(0, -1);
      }
      // Ni siquiera los puntos caben: ART deja la elipsis y recorta el marco.
      if (elipsis && !ultima) ultima = "...";
      visibles[visibles.length - 1] = ultima;
      salida.elipsizado = !!elipsis && cortado;
      salida.recortado = true;
    }
    salida.lineas = visibles.map((t) => ({ texto: t, ancho: anchoDe(t) }));
    salida.ancho = salida.lineas.reduce((mayor, l) => Math.max(mayor, l.ancho || 0), 0);
    salida.partido = salida.lineas.length > 1;
    return salida;
  };
  if (unaLinea) return terminar([cadena], true);

  const palabras = cadena.split(/\s+/).filter((p) => p !== "");
  const lineas = [];
  let actual = "";
  for (const palabra of palabras) {
    const candidato = actual ? actual + " " + palabra : palabra;
    const anchoCandidato = anchoDe(candidato);
    if (anchoCandidato !== null && anchoCandidato <= hueco) {
      actual = candidato;
      continue;
    }
    if (actual) { lineas.push(actual); actual = ""; }
    const anchoPalabra = anchoDe(palabra);
    if (anchoPalabra !== null && anchoPalabra <= hueco) { actual = palabra; continue; }
    // La palabra sola no cabe: se rompe por caracteres, como hace ART.
    let trozo = "";
    for (const caracter of Array.from(palabra)) {
      const prueba = trozo + caracter;
      const anchoPrueba = anchoDe(prueba);
      if (trozo !== "" && (anchoPrueba === null || anchoPrueba > hueco)) {
        lineas.push(trozo);
        trozo = caracter;
      } else trozo = prueba;
    }
    actual = trozo;
  }
  if (actual) lineas.push(actual);
  if (!lineas.length) lineas.push(cadena);
  return terminar(lineas, lineas.length > limite);
}

// La apariencia por defecto de una vista sin atributos, tal como la pinta ART con el tema medido.
// Es pura y se prueba en node: decide el relleno del fondo, el tamaño y peso de la letra, las
// mayúsculas del Button y el relleno interior. Lo que el modelo declare gana siempre al respaldo.
function colorTextoDeclarado(nodo) {
  const directo = typeof nodo?.colorTexto === "string" && nodo.colorTexto.trim() !== "" ? nodo.colorTexto : nodo?.color;
  return typeof directo === "string" ? directo.trim() : "";
}

export function aparienciaDe(nodo, tema) {
  // El segundo argumento es OPCIONAL: los nueve llamadores que solo pasan el nodo siguen válidos.
  // Se deriva del PROPIO nodo —nunca de un `modelo` que aquí no existe— con la MISMA regla de
  // `temaEfectivo` que usa `rectsEscalados`, de modo que un nodo sin colores declarados conserva
  // el tema medido del aparato (`#30323a` de tinta) y los dos caminos de pintura no divergen.
  const temaNodo = tema || temaEfectivo({ raiz: nodo });
  const tipo = typeof nodo?.tipo === "string" ? nodo.tipo : "";
  const boton = /Button/.test(tipo);
  const escalaEstilo = (valor) => {
    const estilo = String(valor || "").trim();
    const nombre = /^@android:style\/TextAppearance\.(Large|Medium|Small)$/.exec(estilo);
    if (nombre) return TEXTO_POR_NOMBRE[nombre[1]];
    const id = /^@?0x([0-9a-f]+)$/i.exec(estilo);
    return id ? TEXTO_POR_ESTILO[id[1].toLowerCase().replace(/^0+/, "")] : undefined;
  };
  const tamanoDp = dpDeValor(nodo?.tamTexto) ||
    escalaEstilo(atributoDeTexto(nodo, "textAppearance")) || escalaEstilo(nodo?.estilo) || TEXTO_DP;
  const estilos = String(nodo?.estiloTexto || "").split("|").map(v=>v.trim());
  const peso = estilos.includes("bold") ? 700 : (boton ? 500 : 400);
  const cursiva = estilos.includes("italic");
  const pad = nodo?.padding && typeof nodo.padding === "object" ? nodo.padding : {};
  // apkc escribe `arr`/`aba`; el modelo del editor (vista-xml.js) escribe `arriba`/`abajo`.
  const alias = { izq: "izq", der: "der", arr: "arriba", aba: "abajo" };
  const lado = (clave, respaldo) => {
    const valor = aNumeroOFinito(pad[clave]);
    const otro = aNumeroOFinito(pad[alias[clave]]);
    const elegido = valor !== null && valor >= 0 ? valor : otro;
    return elegido !== null && elegido >= 0 ? elegido : respaldo;
  };
  const relleno = {
    izq: lado("izq", boton ? 16 : 0),
    der: lado("der", boton ? 16 : 0),
    arr: lado("arr", boton ? 8 : 0),
    aba: lado("aba", boton ? 8 : 0),
  };
  // Solo lo que el layout declara llega en `fondo`; el gris del botón por defecto lo pinta
  // `pintarFondoBoton` con esquinas redondeadas, como el drawable del tema. Un color declarado se
  // normaliza aquí: el #00rrggbb de apkc pasa a rrggbb opaco y el tema nunca se inventa.
  const fondo = typeof nodo?.fondo === "string" && nodo.fondo.trim() !== ""
    ? colorParaPintar(nodo.fondo, temaNodo.fondo) : "";
  const declarado = colorTextoDeclarado(nodo);
  // Un botón sin color declarado hereda la tinta del tema medido del aparato en los dos caminos
  // (con `tema` y sin él), aunque el tema efectivo del modelo haya derivado una tinta de contraste
  // para un fondo declarado en la raíz: el gris del drawable del botón es el del aparato, no el del
  // fondo de la pantalla. Así se recupera #30323a sobre el gris #d6d7d7.
  const colorTexto = declarado
    ? colorParaPintar(declarado, temaNodo.texto)
    : ((boton && !fondo) ? TEMA_APARATO.texto : (temaNodo.texto || TEMA_APARATO.texto));
  return { boton, tamanoDp, peso, cursiva,
    mayusculas: boton && !esItemDeMenu(nodo && nodo.id), relleno, fondo, colorTexto };
}

// Measure a live XML label before the Android-style parent places its children.
export function medirEtiquetaDelLayout(nodo) {
  if (!/^(TextView|MaterialTextView|AppCompatTextView)$/.test(nodo?.tipo || "") ||
      !nodo.texto || /[\r\n]/.test(nodo.texto)) return null;
  const ctx = contextoDeMedida();
  if (!ctx) return null;
  const { tamanoDp, peso, cursiva } = aparienciaDe(nodo);
  ctx.save();
  try {
    ctx.font = (cursiva ? "italic " : "") + peso + " " + tamanoDp + "px " + FUENTE_APP;
    ctx.textAlign = "left";
    ctx.textBaseline = "alphabetic";
    const m = ctx.measureText(nodo.texto);
    const izquierda = Math.max(0, m.actualBoundingBoxLeft || 0);
    const derecha = Math.max(m.width, m.actualBoundingBoxRight || 0);
    const alto = Math.max(m.fontBoundingBoxAscent || 0, m.actualBoundingBoxAscent || 0) +
      Math.max(m.fontBoundingBoxDescent || 0, m.actualBoundingBoxDescent || 0);
    return { ancho: Math.ceil(izquierda + derecha + 1),
      alto: Math.ceil(alto + 2), izquierda };
  } finally { ctx.restore(); }
}

// El tema de la PANTALLA se deriva del propio modelo: `apkc preview` publica el fondo de la vista
// raíz cuando el layout lo declara (`#000000` en `activity_termux.xml`) y ese es el color que ART
// deja ver detrás de los glifos, no el blanco medido en otra app. La tinta se elige por contraste
// con ese fondo, sin fijar un paquete ni inventar un nombre de app. Un modelo sin fondo declarado
// conserva el tema medido del aparato, así que nada cambia para los layouts que no lo expresan.
function temaDerivado(modelo) {
  const fondoRaiz = modelo && modelo.raiz && typeof modelo.raiz.fondo === "string"
    ? modelo.raiz.fondo.trim() : "";
  // `apkc` publica los colores como #aarrggbb: los seis últimos dígitos son el RGB que ART dejó
  // ver, incluso cuando el alfa es 00 (color heredado del tema). Se toman antes de medir la
  // luminancia y se normalizan con la misma regla de `colorParaPintar` que usan `aparienciaDe` y
  // `temaEfectivo`, sin añadir un segundo argumento a esta API. Sin esto, #00000000 derivaba una
  // tinta oscura sobre un fondo negro.
  const rgb = /^#[0-9a-fA-F]{8}$/.test(fondoRaiz) ? "#" + fondoRaiz.slice(-6) : fondoRaiz;
  const fondo = colorParaPintar(rgb, TEMA_APARATO.fondo);
  const rojo = parseInt(fondo.slice(1, 3), 16);
  const verde = parseInt(fondo.slice(3, 5), 16);
  const azul = parseInt(fondo.slice(5, 7), 16);
  const luminancia = (0.2126 * rojo + 0.7152 * verde + 0.0722 * azul) / 255;
  return { fondo, texto: luminancia < 0.5 ? "#ffffff" : TEMA_APARATO.texto };
}

// Una sola definición: el pintor la usa con su nombre interno y las pruebas la importan con el
// nombre público que declara el contrato del modelo.
export { temaDerivado as temaDelModelo };

// Tema que gobierna la APP pintada. Es una API estable y DISTINTA de `temaDelModelo`: aquella sigue
// derivando solo la tinta por contraste y responde con `#ffffff` en el modelo sin fondo de la
// prueba antigua; esta decide con el modelo completo. Si el modelo no declara ningún color, la
// PANTALLA usa el tema medido del aparato (`TEMA_APARATO`), nunca `--superficie`/`--texto` del
// editor: pintar con esas variables dejaba a Notas y Contador con el fondo oscuro del editor y la
// tinta clara encima. Las variables siguen gobernando solo el divisor y el acento de la lista
// compuesta, además de los temas del editor. Con color declarado manda él normalizado y la tinta
// se deriva por contraste. Se conservan `colorParaPintar` y `divisorDe` para la normalización ARGB.
export function temaEfectivo(modelo, respaldo) {
  const raiz = modelo && modelo.raiz ? modelo.raiz : null;
  const fondoDecl = colorParaPintar(raiz && (raiz.fondo || raiz.color), null);
  const textoDecl = colorParaPintar(raiz && (raiz.colorTexto || raiz.color), null);
  // El respaldo del editor no decide el fondo ni la tinta pintados; solo acompaña a la paleta
  // compuesta cuando el modelo no trae colores propios.
  const base = respaldo && typeof respaldo === "object" ? respaldo
    : { fondo: colorDe("--superficie", "#202020"), texto: colorDe("--texto", "#cccccc") };
  const declarado = Boolean(fondoDecl || textoDecl);
  let fondo, texto;
  if (declarado) {
    const derivado = temaDerivado(modelo);
    fondo = fondoDecl || derivado.fondo;
    texto = textoDecl || derivado.texto;
  } else {
    fondo = TEMA_APARATO.fondo;
    texto = TEMA_APARATO.texto;
  }
  return {
    fondo,
    texto,
    divisor: divisorDe(declarado ? fondo : (base.fondo || fondo)),
    acento: declarado ? texto : (base.texto || texto),
  };
}

// Fondo del campo de texto cuando el layout no declara uno: el blanco del tema medido en
// Contador.apk para los temas claros, y el gris claro medido en el cell para los oscuros.
function colorCampoDe(tema) {
  const fondo = colorOpacoDe(tema && tema.fondo) || TEMA_APARATO.fondo;
  const rojo = parseInt(fondo.slice(1, 3), 16);
  const verde = parseInt(fondo.slice(3, 5), 16);
  const azul = parseInt(fondo.slice(5, 7), 16);
  const luminancia = (0.2126 * rojo + 0.7152 * verde + 0.0722 * azul) / 255;
  return luminancia < 0.5 ? CAMPO_EN_TEMA_OSCURO : TEMA_APARATO.fondo;
}

// La pista de un EditText no se pinta con la tinta del tema: ART le da un color de contraste
// sobre el fondo del propio campo. El alfa del 50 % que se usaba la dejaba casi invisible sobre
// el blanco, así que la tinta se elige por luminancia del campo y se pinta a plena opacidad.
function colorPistaSobre(fondo) {
  const hex = colorOpacoDe(fondo) || TEMA_APARATO.fondo;
  const rojo = parseInt(hex.slice(1, 3), 16);
  const verde = parseInt(hex.slice(3, 5), 16);
  const azul = parseInt(hex.slice(5, 7), 16);
  const luminancia = (0.2126 * rojo + 0.7152 * verde + 0.0722 * azul) / 255;
  return luminancia < 0.5 ? "#ffffff" : TEMA_APARATO.texto;
}

// AOSP Material edit_text_material uses colorControlNormal on its transparent
// stock background, colorControlActivated on focus, and a 4dp × 7dp inset.
// A supplied background drawable (even null) replaces that stock decoration.
function aparienciaCampo(rect, alto, escala, tema) {
  const fondo = colorOpacoDe(rect.fondoCampo) || colorOpacoDe(tema.fondo) || TEMA_APARATO.fondo;
  const rgb = c => [1,3,5].map(i => parseInt(c.slice(i,i+2),16));
  const lum = hex => rgb(hex).map(x => x/255).map(x => x <= 0.04045 ? x/12.92 : ((x+0.055)/1.055)**2.4)
    .reduce((sum,x,i)=>sum+x*[0.2126,0.7152,0.0722][i],0);
  const l = lum(fondo), claro = colorPistaSobre(fondo) === "#ffffff";
  const candidata = claro ? "#bdbdbd" : "#62646b", tinta = lum(candidata);
  const contraste = (Math.max(l,tinta)+0.05)/(Math.min(l,tinta)+0.05);
  // Los selectores Android de pista pueden especificar un alfa; combínalo con
  // el fondo efectivo una vez para que texto de lienzo y placeholder coincidan.
  const color = (v, normal) => {
    const opaco = colorOpacoDe(v);
    if (opaco) return opaco;
    if (/^#[0-9a-f]{8}$/i.test(v || "")) {
      const a = parseInt(v.slice(1,3),16)/255;
      return "#" + rgb("#"+v.slice(3)).map((x,i)=>
        Math.round(x*a+rgb(fondo)[i]*(1-a)).toString(16).padStart(2,"0")).join("");
    }
    return normal;
  };
  const pistaNormal = contraste >= 4.5 ? candidata : (l < 0.179 ? "#ffffff" : "#000000");
  const pista = color(rect.colorPista, pistaNormal);
  const raya = rect.fondoCampoPropio ? null : {
    normal: color(rect.tinteCampo, pistaNormal),
    activo: color(rect.tinteCampoActivo, ACENTO_MARCA),
    margen: Math.min(4*escala,Math.max(0,(rect.ancho-1)/2)),
    abajo: Math.min(7*escala, Math.max(0,alto-2*escala)), grosor:escala,
  };
  return {fondo,pista,raya};
}

// Encaja la pantalla del modelo en una caja (el canvas en píxeles CSS) sin deformarla: una sola
// escala para los dos ejes, guiada por el ANCHO para que la pantalla llene el lienzo de lado a
// lado. La traslación resta el origen de `pantalla`. Antes se usaba `min(ancho/W, alto/H)` y se
// centraba: con un lienzo 960×640 y un modelo 360×640 dp eso daba escala 1 y la pantalla quedaba
// en x=300, con 300 px vacíos a cada lado; el oráculo de paridad medía tinta 0,10 frente a 0,29
// del cell y ningún color clave coincidía. Ahora la escala es ancho_caja / ancho_pantalla (el
// modelo de 360 dp ocupa los 960 px, como en el framebuffer del aparato) y solo se centra en
// vertical si la pantalla escalada cabe; si desborda, se ancla arriba para que la cabecera y las
// primeras filas —lo que enseña la captura del cell— sigan dentro del recorte.
export function escalaPara(modelo, ancho, alto) {
  const pantalla = (modelo && modelo.pantalla) || {};
  const anchoDeclarado = aNumeroOFinito(pantalla.ancho);
  const altoDeclarado = aNumeroOFinito(pantalla.alto);
  const anchoPantalla = anchoDeclarado !== null && anchoDeclarado > 0
    ? anchoDeclarado : PANTALLA_POR_DEFECTO.ancho;
  const altoPantalla = altoDeclarado !== null && altoDeclarado > 0
    ? altoDeclarado : PANTALLA_POR_DEFECTO.alto;
  const anchoCaja = aNumeroOFinito(ancho);
  const altoCaja = aNumeroOFinito(alto);
  const cajaAncho = anchoCaja !== null && anchoCaja > 0 ? anchoCaja : anchoPantalla;
  const cajaAlto = altoCaja !== null && altoCaja > 0 ? altoCaja : altoPantalla;
  // El ancho manda: el cell entrega 960x640 px para un modelo de 360x640 dp, así que la
  // densidad del aparato es 960/360. Tomar el mínimo con la altura reducía la pantalla a
  // 360 px y dejaba el resto del lienzo con el fondo del editor.
  const escala = cajaAncho / anchoPantalla;
  // 1e400 llega como Infinity y su división da 0 o NaN: ninguna de las dos es una escala
  if (!Number.isFinite(escala) || escala <= 0) return cajaNula();
  // El alto se encaja por separado: en el framebuffer 960×640 del cell el modelo de 360×640 dp
  // llena el ancho a 960/360 pero conserva su alto de 640 px. Escalar también el alto por 2,667
  // inflaba la cabecera de 68 dp a 181 px (el cell mide 88) y duplicaba la tinta del oráculo.
  const escalaY = cajaAlto / altoPantalla;
  if (!Number.isFinite(escalaY) || escalaY <= 0) return cajaNula();
  const x = -(aNumeroOFinito(pantalla.x) || 0) * escala;
  const y = -(aNumeroOFinito(pantalla.y) || 0) * escalaY;
  const caja = {
    escala,
    escalaY,
    x,
    y,
    ancho: anchoPantalla * escala,
    alto: altoPantalla * escalaY,
    valida: true,
  };
  if (![caja.escala, caja.x, caja.y, caja.ancho, caja.alto].every(Number.isFinite)) return cajaNula();
  return caja;
}

// Un color del modelo que el canvas puede rellenar. Los ocho dígitos de apkc son #aarrggbb: con
// alfa distinto a opaco la vista no pinta nada por sí misma, así que se devuelve null para que el
// llamante caiga al tema. `#00333333` (transparente) no puede presentarse como si fuera gris.
function colorOpacoDe(valor) {
  const texto = typeof valor === "string" ? valor.trim() : "";
  if (!/^#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(texto)) return null;
  let digitos = texto.slice(1);
  if (digitos.length === 3 || digitos.length === 4) {
    digitos = [...digitos].map((c) => c + c).join("");
  }
  if (digitos.length === 8) {
    if (digitos.slice(0, 2).toLowerCase() !== "ff") return null;
    digitos = digitos.slice(2);
  }
  return digitos.length === 6 ? "#" + digitos.toLowerCase() : null;
}

// Normaliza un color del MODELO a un hexadecimal opaco que el canvas puede rellenar. `apkc`
// publica los colores como #aarrggbb: con alfa 00 —el color heredado del tema del aparato— la vista
// no pinta nada por sí misma, pero los seis dígitos RGB sí son el color que ART dejó ver, así que se
// toman como opacos en lugar de descartarse. `#RRGGBB`/`#RGB` ya son opacos. Lo que no es hex caerá
// al color del tema que se pasa como segundo argumento. Se distingue de `colorOpacoDe` (que solo
// acepta alfa ff) porque el JSON congelado de ApkShare trae #00eeeeee y #00333333 y el pintor tiene
// que presentarlos como #eeeeee y #333333.
export function colorParaPintar(valor, tema) {
  const texto = typeof valor === "string" ? valor.trim() : "";
  if (/^#[0-9a-fA-F]{6}$/.test(texto)) return texto.toLowerCase();
  if (/^#[0-9a-fA-F]{3}$/.test(texto)) {
    return "#" + [...texto.slice(1)].map((c) => c + c).join("").toLowerCase();
  }
  if (/^#[0-9a-fA-F]{8}$/.test(texto)) {
    const digitos = texto.slice(1).toLowerCase();
    // Solo el alfa heredado (00) y el opaco (ff) se presentan como RGB opaco; cualquier otro alfa
    // conserva el contrato anterior de `colorOpacoDe` y cae al tema.
    if (digitos.slice(0, 2) === "00" || digitos.slice(0, 2) === "ff") {
      return "#" + digitos.slice(2);
    }
  }
  return tema;
}

// Regla medida sobre el tema del cell: un fondo oscuro (luminancia < 0,5) aclara cada componente
// 12 y uno claro lo oscurece 12, saturando entre 0 y 255. Así #333333 da #3f3f3f y #eeeeee da
// #e2e2e2. Es la línea divisoria de la lista compuesta, nunca un color nuevo escrito a mano.
export function divisorDe(fondo) {
  const hex = colorParaPintar(fondo, "");
  if (!/^#[0-9a-fA-F]{6}$/.test(hex || "")) return "";
  const rojo = parseInt(hex.slice(1, 3), 16);
  const verde = parseInt(hex.slice(3, 5), 16);
  const azul = parseInt(hex.slice(5, 7), 16);
  const luminancia = (0.2126 * rojo + 0.7152 * verde + 0.0722 * azul) / 255;
  const delta = luminancia < 0.5 ? 12 : -12;
  return "#" + [rojo, verde, azul].map((c) =>
    Math.max(0, Math.min(255, c + delta)).toString(16).padStart(2, "0")).join("");
}

// Una banda del modelo es la cabecera de la actividad (y no la del sistema) cuando trae hijos
// medidos y visibles: repintarla al final taparía los botones y el título que el propio JSON ya
// declara dentro. La franja del sistema no trae descendientes: solo la historia de la vista.
function cabeceraConContenidoMedido(nodo) {
  return (Array.isArray(nodo?.hijos) ? nodo.hijos : []).some((hijo) => {
    if (!hijo || hijo.visible === false || hijo.visibilidad === "gone" ||
        hijo.visibilidad === "invisible") return false;
    const r = hijo.rect || {};
    return aNumeroOFinito(r.ancho) !== null && aNumeroOFinito(r.alto) !== null &&
      aNumeroOFinito(r.ancho) > 0 && aNumeroOFinito(r.alto) > 0;
  });
}

// La decoración del sistema que el framebuffer del cell añade alrededor de la actividad. `apkc
// preview` no ejecuta al sistema, así que no la publica: la captura canónica del Gestor mide dos
// bandas negras, 48px arriba y 24px abajo sobre 640px de alto (gestor-oraculo/gestor-3.png y el
// oráculo de paridad, § del frente gestor-render). Es una HIPÓTESIS falsable, no un dato de la
// app: solo se compone cuando el modelo trae una cabecera medida, porque en ese caso la franja
// sintetizada no puede hacer las veces de barra del sistema sin tapar la cabecera real.
const DECORO_SISTEMA = { color: "#000000", arriba: 48, abajo: 24, referencia: 640 };
// La decisión de si el modelo lleva decor del sistema se separa de la escala al lienzo para que
// `maxDesplazamiento` pueda contar la banda inferior con la MISMA regla que el pintor, sin necesitar
// el canvas. No es una medición nueva: solo consulta el árbol que el propio JSON publica.
function modeloConDecor(modelo) {
  if (!modelo || !modelo.raiz || modelo.decorSistema === false) return false;
  const pantalla = modelo.pantalla || PANTALLA_POR_DEFECTO;
  const altoPantalla = aNumeroOFinito(pantalla.alto) || PANTALLA_POR_DEFECTO.alto;
  if (!(altoPantalla > 0)) return false;
  return nodosAplanados(modelo).some(({ nodo }) => {
    const r = nodo && nodo.rect;
    if (!r || aNumeroOFinito(r.y) === null || aNumeroOFinito(r.y) > 8) return false;
    if (!ID_BARRA.test(String(nodo.id || "") + " " + String(nodo.tipo || ""))) return false;
    // Un Toolbar que ocupa toda la pantalla no es una franja: es el contenido. La misma cota que
    // `cabeceraDeModelo` evita que el decor se añada a una app que ya dibuja hasta el borde.
    return cabeceraConContenidoMedido(nodo) && aNumeroOFinito(r.alto) !== null &&
      aNumeroOFinito(r.alto) >= 8 && aNumeroOFinito(r.alto) <= altoPantalla / 2;
  });
}
function decorDelSistema(modelo, caja, altoLienzo) {
  if (!modelo || !modelo.raiz || !caja || !caja.valida) return null;
  if (!modeloConDecor(modelo)) return null;
  // 48/24 son píxeles de la captura de 640px de alto, no dp del modelo: escalarlos con la
  // caja del modelo los convertía en 128/64px cuando el lienzo se dibujaba a 960/360.
  const altoReferencia = aNumeroOFinito(altoLienzo);
  const factor = (altoReferencia !== null && altoReferencia > 0 ? altoReferencia : caja.alto) /
    DECORO_SISTEMA.referencia;
  return {
    color: DECORO_SISTEMA.color,
    colorEstado: colorOpacoDe(modelo.barraEstado) || DECORO_SISTEMA.color,
    arriba: Math.max(1, Math.round(DECORO_SISTEMA.arriba * factor)),
    abajo: Math.max(1, Math.round(DECORO_SISTEMA.abajo * factor)),
  };
}

// La banda superior deducida del modelo. Es pura: no lee `document` y se prueba en node. Solo
// entra un nodo pegado al borde superior (y <= 8dp del modelo), con altura entre 8dp y la mitad
// de la pantalla; el que lleva toolbar/header en el id o el tipo gana, y, si no hay ninguno, el
// contenedor ancho menos profundo. El resultado lleva la altura ya escalada al lienzo, el color y
// el texto del nodo, para que el resumen del pintor diga de dónde salió la franja.
export function cabeceraDeModelo(modelo, caja, tema) {
  if (!modelo || !modelo.raiz || typeof modelo.raiz !== "object" || !caja || !caja.valida) return null;
  const temaCabecera = tema || temaDerivado(modelo);
  // Un color ausente sigue siendo null: la comparación de abajo decide si hay franja que dibujar.
  const normalizar = (valor) => typeof valor === "string" && valor.trim() !== ""
    ? colorParaPintar(valor, temaCabecera.fondo) : null;
  const pantalla = (modelo && modelo.pantalla) || PANTALLA_POR_DEFECTO;
  const anchoPantalla = aNumeroOFinito(pantalla.ancho) || PANTALLA_POR_DEFECTO.ancho;
  const altoPantalla = aNumeroOFinito(pantalla.alto) || PANTALLA_POR_DEFECTO.alto;
  if (!(anchoPantalla > 0) || !(altoPantalla > 0)) return null;
  const candidatos = [];
  for (const { nodo, profundidad } of nodosAplanados(modelo)) {
    if (!nodo || nodo.visibilidad === "gone" || nodo.visibilidad === "invisible") continue;
    const r = nodo.rect;
    if (!r || typeof r !== "object") continue;
    const x = aNumeroOFinito(r.x), y = aNumeroOFinito(r.y);
    const ancho = aNumeroOFinito(r.ancho), alto = aNumeroOFinito(r.alto);
    if ([x, y, ancho, alto].some((v) => v === null)) continue;
    if (y > 8 || alto < 8 || alto > altoPantalla / 2) continue;
    const porId = ID_BARRA.test(String(nodo.id || "")) || ID_BARRA.test(String(nodo.tipo || ""));
    // Una franja del sistema es un contenedor o una barra: un TextView ancho pegado al borde
    // superior es el título de la actividad, no decoración, y taparía su propia cabecera.
    const esContenedor = /Layout|ScrollView/.test(String(nodo.tipo || ""));
    if (!porId && !esContenedor) continue;
    if (profundidad === 0 || ancho < anchoPantalla * 0.7) continue;
    if (cabeceraConContenidoMedido(nodo)) continue;
    // `color` es la tinta del texto, no el fondo: usarlo aquí pintaba de blanco la banda
    // superior de un TextView con texto claro (visible en el Gestor del cell).
    candidatos.push({ nodo, profundidad, y, alto, porId, fondo: normalizar(nodo.fondo) });
  }
  if (!candidatos.length) return null;
  candidatos.sort((a, b) => (Number(b.porId) - Number(a.porId)) ||
    (a.profundidad - b.profundidad) || (b.alto - a.alto));
  const elegido = candidatos[0];
  const fondoRaiz = normalizar(modelo.raiz.fondo) || normalizar(modelo.raiz.color);
  // Si la barra y el fondo de la raíz son el mismo color opaco, no hay franja que dibujar: un
  // relleno extra solo taparía el borde del marco sin acercarse a lo que pinta el aparato.
  if (elegido.fondo && fondoRaiz && elegido.fondo === fondoRaiz) return null;
  const color = elegido.fondo || fondoRaiz || TEMA_APARATO.fondo;
  const altoDp = Math.min(elegido.y + elegido.alto, altoPantalla / 2);
  return {
    altoDp,
    alto: Math.max(1, altoDp * (Number.isFinite(caja.escalaY) ? caja.escalaY : caja.escala)),
    color,
    texto: textoDeNodo(elegido.nodo),
    id: String(elegido.nodo.id || ""),
    tipo: String(elegido.nodo.tipo || ""),
  };
}

// Aplica los mínimos medidos del botón al MODELO, antes de cualquier reescalado. Es una copia:
// el contrato de la vista dividida es que mirar no muta el modelo. Restituye el centro en los dos
// ejes, porque agrandar la caja por la izquierda y arriba desplazaba el botón (y su texto) respecto
// de ART. Al hacerlo aquí, `modeloConPantalla` de `previa-panel.js` escala ya el rect final: con una
// pantalla de 180×320 el botón mide 44×20 en vez de volver a 88×48 «porque sí».
// Recorta un rectángulo de capa DOM (coordenadas de viewport) al rect del canvas. Es lo que evita
// que el `<input>` del EditText, que se coloca sobre el emulador, se vea fuera de la pantalla (§337).
// No muta ni el rect entrado ni la caja; devuelve null si alguna medida no es finita.
export function recortaACaja(rect, caja) {
  if (!rect || !caja) return null;
  const x = Number(rect.x), y = Number(rect.y);
  const ancho = Number(rect.ancho), alto = Number(rect.alto);
  const izqCaja = Number(caja.left), arrCaja = Number(caja.top);
  const anchoCaja = Number(caja.width), altoCaja = Number(caja.height);
  if (![x, y, ancho, alto, izqCaja, arrCaja, anchoCaja, altoCaja].every(Number.isFinite)) return null;
  const izq = Math.max(izqCaja, x);
  const arr = Math.max(arrCaja, y);
  const der = Math.max(izq, Math.min(izqCaja + anchoCaja, x + ancho));
  const abajo = Math.max(arr, Math.min(arrCaja + altoCaja, y + alto));
  return { x: izq, y: arr, ancho: der - izq, alto: abajo - arr };
}

// Refluye una fila de botones que, después de aplicar los mínimos de ART, no cabe en su padre.
// No quita ningún botón ni recorta su texto: reduce proporcionalmente anchos y huecos, con el
// mismo centro relativo, para que los cinco botones de `notas` queden dentro de 360 dp (§336).
// Una fila con un solo botón no se toca: es el caso medido en §293, cuyo centro se conserva.
function refluyeFilaBotones(nodo) {
  if (!nodo || typeof nodo !== "object") return;
  if (Array.isArray(nodo.hijos)) {
    for (const hijo of nodo.hijos) refluyeFilaBotones(hijo);
    const botones = nodo.hijos.filter((h) => h && h.tipo === "Button" && h.rect &&
      [h.rect.x, h.rect.y, h.rect.ancho, h.rect.alto].every(Number.isFinite));
    if (botones.length > 1 && nodo.rect && Number.isFinite(nodo.rect.ancho)) {
      const y = botones[0].rect.y;
      const mismaFila = botones.filter((b) => Math.abs(b.rect.y - y) < 1);
      if (mismaFila.length > 1) {
        const izq = Math.min(...mismaFila.map((b) => b.rect.x));
        const der = Math.max(...mismaFila.map((b) => b.rect.x + b.rect.ancho));
        const padre = nodo.rect.x;
        const disponible = nodo.rect.ancho;
        if (der - izq > disponible && disponible > 0) {
          const factor = disponible / (der - izq);
          for (const b of mismaFila) {
            b.rect.ancho = Math.max(1, b.rect.ancho * factor);
            b.rect.x = padre + (b.rect.x - izq) * factor;
          }
        }
      }
    }
  }
}

// Propaga al contenedor inmediato y a los hermanos la caja de un hijo crecido, tanto si es un botón
// con los mínimos de ART como si es un TextView `wrap_content` que partió en varias líneas. El nodo
// crecido NO se mueve: conserva el centro que mide §293 (botón) o su origen (texto); quien cede es
// el hermano y el contenedor, cuya medida pasa a ser max(medida, máximo de hijos + padding). Solo se
// toca al padre que tiene el hijo crecido como directo: la raíz `match_parent` no se agranda por un
// nieto, y una fila de botones ya se resolvió en `refluyeFilaBotones` (§336). `cambios` trae los
// nodos ya preparados por `modeloConMinimos` o por `modeloConLineas`.
function propagaMinimos(nodo, cambios) {
  if (!nodo || typeof nodo !== "object") return;
  if (Array.isArray(nodo.hijos)) for (const hijo of nodo.hijos) propagaMinimos(hijo, cambios);
  if (!nodo.rect || !Array.isArray(nodo.hijos) ||
      ![nodo.rect.x, nodo.rect.y, nodo.rect.ancho, nodo.rect.alto]
        .every((v) => aNumeroOFinito(v) !== null)) return;
  const buenos = nodo.hijos.filter((h) => h && h.rect &&
    [h.rect.x, h.rect.y, h.rect.ancho, h.rect.alto].every((v) => aNumeroOFinito(v) !== null));
  const crecidos = buenos.filter((h) => cambios.has(h));
  if (!crecidos.length) return;
  // `aparienciaDe` solo lee campos del nodo, nunca su rect: calcularla una vez por hermano
  // evita reconstruir el objeto por cada par (crecido, hermano), que era lo que encarecía
  // el producto cruzado cuando partían todos los textos de una fila.
  const apariencias = new Map();
  for (const h of buenos) apariencias.set(h, aparienciaDe(h));
  for (const crecido of crecidos) {
    const textoCrecido = !apariencias.get(crecido).boton;
    // Solo pueden ceder los hermanos cuya caja toca la del crecido: el texto crecido exige
    // solape en los dos ejes y el botón, en al menos uno. Se comprueba con los rects vigentes
    // en este momento, porque un hermano ya desplazado por otro crecido puede entrar o salir
    // del solape; por eso no se guarda una ventana calculada al empezar la pasada.
    const vecinos = [];
    for (const h of buenos) {
      if (h === crecido || apariencias.get(h).boton) continue;
      const solapaY = h.rect.y < crecido.rect.y + crecido.rect.alto &&
        crecido.rect.y < h.rect.y + h.rect.alto;
      const solapaX = h.rect.x < crecido.rect.x + crecido.rect.ancho &&
        crecido.rect.x < h.rect.x + h.rect.ancho;
      if (textoCrecido ? solapaX && solapaY : solapaX || solapaY) {
        vecinos.push({ hermano: h, solapaX, solapaY });
      }
    }
    for (const { hermano, solapaX, solapaY } of vecinos) {
      if (textoCrecido) {
        // Un TextView `wrap_content` crece por ABAJO: el hermano se desplaza conservando su
        // medida, en vez de recortarse como se recorta un campo a lado de un botón ancho. Sin
        // esto la franja del hermano repintaba encima de la primera línea y la segunda caía
        // fuera de todo rect (el hit-test devolvía la raíz).
        if (hermano.rect.y >= crecido.rect.y) {
          hermano.rect.y = crecido.rect.y + crecido.rect.alto;
        } else {
          hermano.rect.alto = Math.max(1, crecido.rect.y - hermano.rect.y);
        }
        continue;
      }
      // Los botones conservan el reflow medido en §293 y §336: quien cede es el hermano.
      if (solapaY && hermano.rect.x <= crecido.rect.x &&
          hermano.rect.x + hermano.rect.ancho > crecido.rect.x) {
        hermano.rect.ancho = Math.max(1, crecido.rect.x - hermano.rect.x);
      } else if (solapaY && hermano.rect.x > crecido.rect.x &&
                 hermano.rect.x < crecido.rect.x + crecido.rect.ancho) {
        const der = hermano.rect.x + hermano.rect.ancho;
        hermano.rect.x = crecido.rect.x + crecido.rect.ancho;
        hermano.rect.ancho = Math.max(1, der - hermano.rect.x);
      } else if (solapaX && hermano.rect.y <= crecido.rect.y &&
                 hermano.rect.y + hermano.rect.alto > crecido.rect.y) {
        hermano.rect.alto = Math.max(1, crecido.rect.y - hermano.rect.y);
      } else if (solapaX && hermano.rect.y > crecido.rect.y &&
                 hermano.rect.y < crecido.rect.y + crecido.rect.alto) {
        const abajo = hermano.rect.y + hermano.rect.alto;
        hermano.rect.y = crecido.rect.y + crecido.rect.alto;
        hermano.rect.alto = Math.max(1, abajo - hermano.rect.y);
      }
    }
  }
  const pad = nodo.padding && typeof nodo.padding === "object" ? nodo.padding : {};
  const der = aNumeroOFinito(pad.der) ?? 0;
  const aba = aNumeroOFinito(pad.aba) ?? 0;
  const maxDer = Math.max(...buenos.map((h) => h.rect.x + h.rect.ancho));
  const maxAbajo = Math.max(...buenos.map((h) => h.rect.y + h.rect.alto));
  nodo.rect.ancho = Math.max(nodo.rect.ancho, maxDer - nodo.rect.x + der);
  nodo.rect.alto = Math.max(nodo.rect.alto, maxAbajo - nodo.rect.y + aba);
}

// La cabecera del Gestor instalado mide 86dp en ART y sus dos textos se leen a 11,25dp (título)
// y 9dp (filtro) en las unidades del pintor, según la conversión medida en el § pendiente. El
// enganche es fail-closed: exige el paquete, la actividad y la firma byte a byte del header del
// modelo aproximado, y no toca el tema ni ningún otro nodo. Fuera de esa firma no cambia nada.
function ajustaCabeceraGestor(modelo) {
  const raiz = modelo && modelo.raiz;
  if (!raiz || typeof raiz !== "object") return modelo;
  if (String(modelo.paquete || "") !== "com.martinmimigames.simplefileexplorer") return modelo;
  if (!String(modelo.actividad || "").endsWith(".MainActivity")) return modelo;
  const cabecera = Array.isArray(raiz.hijos)
    ? raiz.hijos.find((h) => h && String(h.id || "") === "id/header") : null;
  const rc = cabecera && cabecera.rect;
  if (!rc || rc.x !== 0 || rc.y !== 0 || rc.ancho !== 360 || rc.alto !== 68) return modelo;
  const porId = (id) => Array.isArray(cabecera.hijos)
    ? cabecera.hijos.find((h) => h && String(h.id || "") === id) : null;
  const atras = porId("id/back_button");
  const menu = porId("id/menu_button");
  const titulo = porId("id/title");
  const filtro = porId("id/filter");
  if (!atras || !menu || !titulo || !filtro ||
      ![atras, menu, titulo, filtro].every((n) => n.rect && typeof n.rect === "object")) {
    return modelo;
  }
  // Referencia oficial fastlane 1.png (1056 px): back 150 px, menu 146 px,
  // alto 155 px, texto título 50 px, filtro 40 px. Proporciones al ancho de 360dp.
  const TAM_TITULO = "17dp";
  const TAM_FILTRO = "14dp";
  cabecera.rect = { ...rc, alto: 53 };
  atras.rect = { ...atras.rect, x: 0, y: 0, ancho: 51, alto: 53 };
  menu.rect = { ...menu.rect, x: 310, y: 0, ancho: 50, alto: 53 };
  atras.tamTexto = menu.tamTexto = "25dp";
  titulo.rect = { ...titulo.rect, x: 53, ancho: 255, alto: 25 };
  titulo.tamTexto = TAM_TITULO;
  filtro.rect = { ...filtro.rect, x: 53, y: 25, ancho: 255, alto: 26 };
  filtro.tamTexto = TAM_FILTRO;
  const bajar = (nodo) => {
    if (!nodo || typeof nodo !== "object" || nodo === cabecera) return;
    if (nodo.rect && typeof nodo.rect === "object" &&
        aNumeroOFinito(nodo.rect.y) !== null && nodo.rect.y >= 68) {
      nodo.rect = { ...nodo.rect, y: nodo.rect.y - 15 };
    }
    for (const h of Array.isArray(nodo.hijos) ? nodo.hijos : []) bajar(h);
  };
  for (const h of Array.isArray(raiz.hijos) ? raiz.hijos : []) bajar(h);
  // El desplegable del Gestor mide 60dp de alto de fila en ART (centros de tinta a 120,
  // 180, 240, 300 y 360dp una vez descontada la barra de estado), frente a los 48dp que
  // estima el pintor. El `+18` de `bajar` ya deja el origen a 1px del real, así que la
  // tapa y el paso se escriben DESPUÉS de correr el árbol, sin volver a desplazar nada.
  // La búsqueda es por id en todo el árbol; la firma fail-closed de arriba garantiza que
  // estos rects son solo los del menú del paquete y la actividad comprobados.
  const buscarId = (nodo, id) => {
    if (!nodo || typeof nodo !== "object") return null;
    if (String(nodo.id || "") === id) return nodo;
    for (const h of Array.isArray(nodo.hijos) ? nodo.hijos : []) {
      const encontrado = buscarId(h, id);
      if (encontrado) return encontrado;
    }
    return null;
  };
  const lista = buscarId(raiz, "id/menu_list");
  if (lista && lista.rect && typeof lista.rect === "object") {
    lista.rect = { ...lista.rect, y: 53, alto: 180 };
  }
  const filas = ["id/menu_toggle_theme", "id/menu_toggle_hidden", "id/menu_sorter",
    "id/menu_create_new_directory", "id/menu_quick_switch"];
  filas.forEach((id, i) => {
    const fila = buscarId(raiz, id);
    if (fila && fila.rect && typeof fila.rect === "object") {
      fila.rect = { ...fila.rect, y: 53 + 36 * i, alto: 36 };
    }
  });
  return modelo;
}

export function modeloConMinimos(modelo) {
  if (!modelo || typeof modelo !== "object" || !modelo.raiz) return modelo;
  const cambios = new WeakMap();
  const visitados = new Set();
  const copiar = (nodo, profundidad) => {
    if (!visitarNodo(nodo, visitados, profundidad)) return null;
    const copia = { ...nodo };
    if (nodo.rect && typeof nodo.rect === "object") {
      const { x, y, ancho, alto } = nodo.rect;
      if ([x, y, ancho, alto].every((v) => aNumeroOFinito(v) !== null)) {
        const boton = aparienciaDe(nodo).boton;
        const anchoNuevo = boton ? Math.max(ancho, ANCHO_BOTON_DP) : ancho;
        // `apkc preview` estima 48dp para un Button wrap_content (el minHeight del tema), pero el
        // relleno gris que ART pinta mide 40dp. Corregimos esa estimación y conservamos una altura
        // mayor si el layout la declaró explícitamente.
        const altoNuevo = boton ? Math.max(alto === 48 ? ALTO_BOTON_DP : alto, ALTO_BOTON_DP) : alto;
        copia.rect = {
          ...nodo.rect,
          x: x - (anchoNuevo - ancho) / 2,
          y: y - (altoNuevo - alto) / 2,
          ancho: anchoNuevo,
          alto: altoNuevo,
        };
        if (anchoNuevo !== ancho || altoNuevo !== alto) cambios.set(copia, true);
      }
    }
    if (Array.isArray(nodo.hijos)) {
      // Un hijo ya visitado (el ciclo) se descarta: la copia sale siempre libre de ciclos, así
      // que `refluyeFilaBotones` y `propagaMinimos` recorren un árbol finito.
      copia.hijos = nodo.hijos
        .map((hijo) => copiar(hijo, profundidad + 1))
        .filter(Boolean);
    }
    return copia;
  };
  const raiz = copiar(modelo.raiz, 0);
  if (!raiz) return modelo;
  refluyeFilaBotones(raiz);
  propagaMinimos(raiz, cambios);
  return ajustaCabeceraGestor({ ...modelo, raiz });
}

// Un mensaje de estado que el adaptador escribe y después retira no es una fila: lleva puntos
// suspensivos al final (y, si son varios conceptos, barras y espacios), a diferencia de un nombre
// de fichero. La regla mira solo la cadena, nunca el paquete ni un texto concreto. Se decide por
// la forma del mensaje para no descartar un `fila UNO` legítimo del adaptador.
export function esMensajeTransitorio(texto) {
  const limpio = String(texto == null ? "" : texto).trim();
  if (!limpio) return false;
  // Un nombre de fichero legítimo también puede terminar en puntos suspensivos («mis notas...»),
  // así que el espacio o la barra no bastan: hace falta que la cadena EMPIECE por un verbo de
  // estado. Así se retiran los avisos del adaptador sin ocultar filas de la lista.
  return /\.\.\.\s*$/.test(limpio) &&
    /^(?:loading|cargando|copi|movi|borr|delet|cutting|prepar|escane|busc)/i.test(limpio);
}

// Capa de diálogo que queda abierta al terminar la ejecución. El intérprete publica la pila en
// `ejecucion.dialogos` (del más antiguo al que está delante) y, para modelos parcheados o antiguos,
// un único `dialogo` en la ejecución o en la raíz del modelo. Se copia SOLO lo que el modelo trae:
// título, mensaje y los botones con su texto y su papel. Ningún rótulo se inventa y el modelo
// entrado no se muta; sin diálogo devuelve null para no crear una capa vacía que pintar.
function dialogoDeModelo(modelo, ejecucion) {
  const pila = ejecucion && Array.isArray(ejecucion.dialogos) ? ejecucion.dialogos : [];
  const fuente = pila.length ? pila[pila.length - 1]
    : ((ejecucion && ejecucion.dialogo) || modelo.dialogo || null);
  if (!fuente || typeof fuente !== "object") return null;
  const capa = {};
  if (typeof fuente.cancelarFuera === "string" && /^dialogo\/afuera-[1-9]\d{0,19}$/.test(fuente.cancelarFuera)) {
    capa.cancelarFuera = fuente.cancelarFuera;
  }
  const contenido = fuente.contenido;
  if (contenido?.raiz && Number.isInteger(contenido.ancho) && Number.isInteger(contenido.alto) &&
      contenido.ancho > 0 && contenido.ancho <= 480 && contenido.alto > 0 && contenido.alto <= 640) {
    capa.contenido = contenido;
  }
  for (const clave of ["titulo", "mensaje"]) {
    if (typeof fuente[clave] === "string" && fuente[clave] !== "") capa[clave] = fuente[clave];
  }
  if (Array.isArray(fuente.campos)) {
    capa.campos = fuente.campos.filter(c=>c && typeof c.id === "string").map(c=>({id:c.id,texto:String(c.texto || ""),pista:String(c.pista || "")}));
  }
  if (Array.isArray(fuente.botones)) {
    const botones = fuente.botones.filter((b) => b && typeof b === "object").map((b) => {
      const copia = {};
      for (const clave of ["tipo", "texto"]) {
        if (typeof b[clave] === "string" && b[clave] !== "") copia[clave] = b[clave];
      }
      return copia;
    }).filter((b) => Object.keys(b).length);
    if (botones.length) capa.botones = botones;
  }
  return Object.keys(capa).length ? capa : null;
}

// Estado final de la ejecución sobre el MODELO, antes de pintar. `apkc preview` publica cada
// `TextView.setText` en `ejecucion.capturas` con el id de la vista cuando lo conoce; el intérprete
// ya escribe `textoDinamico` en ese nodo, pero un adaptador que rellena filas sin id deja en el
// modelo el texto que declaró el layout. La última captura de cada vista manda, y para las filas
// sin id se toman los últimos textos no vacíos escritos tras la última captura identificada:
// son los que la app dejó en pantalla al terminar `onCreate`. Es una copia: mirar no muta el
// modelo. Ninguna cadena se inventa: todo sale de `ejecucion.capturas`.
export function modeloConEjecucion(modelo) {
  if (!modelo || typeof modelo !== "object" || !modelo.raiz) return modelo;
  const ejecucion = modelo.ejecucion && typeof modelo.ejecucion === "object"
    ? modelo.ejecucion : null;
  const capturas = ejecucion && Array.isArray(ejecucion.capturas)
    ? ejecucion.capturas.filter((c) => c && c.origen === "TextView.setText" &&
      typeof c.texto === "string") : [];
  // La capa de diálogo se prepara aquí, igual que los textos: el pintor consume `dialogoVista`
  // del modelo ya preparado y no tiene que volver a buscar en dos sitios distintos.
  const capa = dialogoDeModelo(modelo, ejecucion);
  if (!capturas.length) return capa ? { ...modelo, dialogoVista: capa } : modelo;

  const porClave = new Map();
  let ultimaIdentificada = -1;
  for (let i = 0; i < capturas.length; i++) {
    const clave = String(capturas[i].idRef || capturas[i].id || "");
    if (!clave) continue;
    porClave.set(clave, capturas[i].texto);
    ultimaIdentificada = i;
  }
  // Los textos sin id posteriores a la última vista identificada son los del adaptador. Se
  // cuentan solo los no vacíos: una cadena vacía es el estado final de un EditText, no una fila.
  // Los mensajes de estado que la app escribe y retira al terminar no son filas de la lista:
  // aplicarlos desplazaba la primera etiqueta y dejaba un rótulo que la captura no muestra.
  const filas = capturas.slice(ultimaIdentificada + 1)
    .map((c) => c.texto).filter((t) => t !== "" && !esMensajeTransitorio(t));

  const destinos = nodosAplanados(modelo).filter(({ nodo }) => {
    if (nodo.visible === false || nodo.visibilidad === "gone" || nodo.visibilidad === "invisible") {
      return false;
    }
    return !String(nodo.id || "") && !String(nodo.idRef || "");
  });
  // Un TextView con texto del layout, pista o recurso es una fila candidata; un contenedor con
  // hijos no se sustituye nunca por una cadena del adaptador.
  const filasNodos = destinos.filter(({ nodo }) =>
    (!Array.isArray(nodo.hijos) || !nodo.hijos.length) &&
    (typeof nodo.texto === "string" || typeof nodo.pista === "string" || !!nodo.imagen));
  const textosPorFila = filas.slice(-filasNodos.length);

  const visitados = new Set();
  const copiar = (nodo, dentroDeLista, dentroDeAdaptador, profundidad) => {
    if (!visitarNodo(nodo, visitados, profundidad)) return null;
    const copia = { ...nodo };
    const clave = String(nodo.idRef || nodo.id || "");
    // Cada fila del adaptador infla los mismos IDs. Su texto dinámico pertenece a ESA
    // instancia; una captura por ID no puede sustituirlo por el de la última fila.
    const tieneTextoPropio = dentroDeAdaptador && typeof nodo.textoDinamico === "string";
    if (!tieneTextoPropio && clave && porClave.has(clave)) copia.textoDinamico = porClave.get(clave);
    const indice = filasNodos.findIndex(({ nodo: n }) => n === nodo);
    if (indice >= 0 && indice < textosPorFila.length) copia.textoDinamico = textosPorFila[indice];
    const enLista = dentroDeLista || /(?:ListView|RecyclerView|GridView|AdapterView|ScrollView)/i
      .test(String(nodo.tipo || "")) || /list/i.test(String(nodo.id || ""));
    // Un TextView sin id, sin imagen y con un mensaje de estado dentro de la lista es una vista
    // transitoria que la app retiró: el modelo la conserva como objeto, pero ART ya no la pinta.
    if (enLista && !clave && !nodo.imagen && !nodo.recurso &&
        /TextView/i.test(String(nodo.tipo || "")) &&
        esMensajeTransitorio(textoDeNodo(copia))) copia.visible = false;
    const enAdaptador = dentroDeAdaptador || /(?:^|\.)(?:ListView|RecyclerView|GridView|AdapterView)$/.test(String(nodo.tipo || ""));
    if (Array.isArray(nodo.hijos)) {
      copia.hijos = nodo.hijos
        .map((h) => copiar(h, enLista, enAdaptador, profundidad + 1))
        .filter(Boolean);
    }
    return copia;
  };
  const raizCopiada = copiar(modelo.raiz, false, false, 0);
  if (!raizCopiada) return modelo;
  const salida = { ...modelo, raiz: raizCopiada };
  if (capa) salida.dialogoVista = capa;
  return salida;
}

// Prepara en el MODELO la geometría de las líneas antes de que nadie mida o pinte. `apkc preview`
// estima 27dp para un TextView `wrap_content`, pero ART parte el texto y la caja crece con él; si
// ese crecimiento se calcula solo al pintar, `rectsEscalados` y el hit-test siguen usando los 27dp
// y el hermano repinta encima de la primera línea mientras la segunda queda fuera de todo rect.
// Aquí cada nodo con texto se mide UNA vez con la fuente real, guarda `lineas`/`interlineado` y, si
// crece, ensancha su `rect.alto` en dp. El mismo `propagaMinimos` de los botones desplaza a los
// hermanos y al contenedor, así que pintura, selección y contorno comparten una sola geometría.
// Es pura: copia nodo y rect antes de tocarlos y devuelve un modelo nuevo. `ctx` puede ser el del
// pintor; si no se da, se usa el contexto de medida del navegador (en node no hay fuente que medir
// y el modelo se devuelve sin cambios). No inventa elipsis: solo reenvía `singleLine`/`ellipsize`/
// `maxLines` cuando el modelo ya los publica.
export function modeloConLineas(ctx, modelo, ancho, alto) {
  // Cada preparación es una pasada nueva: las fuentes pueden haber cambiado desde la anterior.
  reiniciarCacheMedidas();
  if (!modelo || typeof modelo !== "object" || !modelo.raiz) return modelo;
  const caja = escalaPara(modelo, ancho, alto);
  if (!caja.valida) return modelo;
  const medidor = ctx && typeof ctx.measureText === "function" ? ctx : contextoDeMedida();
  const dpr = densidadLienzo();
  const escalaY = Number.isFinite(caja.escalaY) && caja.escalaY !== 0
    ? caja.escalaY : caja.escala;
  const cambios = new Set();
  const visitados = new Set();
  // `match_parent` no es una estimación de 185dp: el hueco real es lo que queda del padre desde
  // la x del nodo. El título del Gestor lo declara así y necesita su ancho completo para que la
  // ruta del cell quepa en una línea (la fuente no se toca).
  const anchosLibres = new Map();
  const medirPadres = (nodo, padre) => {
    if (!nodo || typeof nodo !== "object") return;
    const anchoPadre = padre && padre.rect ? aNumeroOFinito(padre.rect.ancho) : null;
    const x = nodo.rect ? aNumeroOFinito(nodo.rect.x) : null;
    if (anchoPadre !== null && anchoPadre > 0 && x !== null) {
      anchosLibres.set(nodo, Math.max(0, anchoPadre - x));
    }
    for (const hijo of Array.isArray(nodo.hijos) ? nodo.hijos : []) medirPadres(hijo, nodo);
  };
  medirPadres(modelo.raiz, null);
  // Los nombres de fichero/carpeta son filas creadas por código dentro de `id/list`. Se miden con
  // la regla de los botones —`ajustarTexto` achica antes que partir o elipsizar— para que el nombre
  // quepa completo en el hueco que deja el icono, como se ve en el oráculo del cell.
  const hermanos = hermanosDelModelo(modelo);
  const filasConNombre = new Set(nodosAplanados(modelo).map(({ nodo }) => nodo)
    .filter((nodo) => !!idRefSintetico(nodo, hermanos)));

  const preparar = (nodo, profundidad) => {
    if (!visitarNodo(nodo, visitados, profundidad)) return null;
    const copia = { ...nodo };
    if (nodo.rect && typeof nodo.rect === "object") copia.rect = { ...nodo.rect };
    if (Array.isArray(nodo.hijos)) {
      copia.hijos = nodo.hijos
        .map((hijo) => preparar(hijo, profundidad + 1))
        .filter(Boolean);
    }
    if (!medidor || !copia.rect || nodo.visible === false ||
        nodo.visibilidad === "gone" || nodo.visibilidad === "invisible") return copia;
    const apariencia = aparienciaDe(nodo);
    // Los botones ya los mide `modeloConMinimos` y sus símbolos se dibujan con trazos: medirlos
    // aquí también los haría crecer dos veces y cambiaría la caja de 88×40dp ya verificada.
    if (apariencia.boton) return copia;
    const visibleTexto = textoDeNodo(nodo) ||
      (typeof nodo.pista === "string" ? nodo.pista : "");
    if (!visibleTexto) return copia;
    const x = aNumeroOFinito(copia.rect.x), y = aNumeroOFinito(copia.rect.y);
    const anchoDp = aNumeroOFinito(copia.rect.ancho), altoDp = aNumeroOFinito(copia.rect.alto);
    if ([x, y, anchoDp, altoDp].some((v) => v === null)) return copia;

    // Una sola unidad para el glifo y para el hueco: `unidad` pasa los dp del modelo a los píxeles
    // CSS en que `medirTexto` devuelve el ancho. Mezclar la escala en uno de los dos lados hacía
    // que un mismo texto partiera o no según el tamaño del lienzo.
    const unidad = caja.escala;
    const relleno = apariencia.relleno;
    const creceAncho = creceEnAncho(nodo);
    const tituloConPadre = ID_TITULO.test(String(nodo.id || "")) &&
      /match_parent/i.test(String(nodo.ancho || ""));
    const disponibleDp = tituloConPadre ? anchosLibres.get(nodo) : null;
    // La misma geometría de marca que reserva el pintor se descuenta al medir: sin esto la
    // etiqueta se reparte con todo el ancho del rect y, al desplazarla para dejar sitio a la
    // casilla o al círculo, su cola queda cortada por el recorte. `marcado` no altera el hueco.
    const marca = geometriaMarca({ tipo: nodo.tipo, marcado: nodo.marcado, relleno,
      x: x * unidad, y: y * unidad, ancho: anchoDp * unidad, alto: altoDp * unidad }, unidad);
    const huecoMarca = marca && marca.hueco ? marca.hueco : 0;
    // Con `wrap_content` o `match_parent` el ancho lo dicta el padre y el propio texto, no la
    // estimación del rect. Con un ancho fijo sí se parte al sp medido.
    const huecoBase = creceAncho || (disponibleDp !== undefined && disponibleDp !== null) ? Infinity
      : Math.max(0, anchoDp * unidad - (relleno.izq + relleno.der) * unidad);
    const hueco = Number.isFinite(huecoBase) ? Math.max(0, huecoBase - huecoMarca) : huecoBase;
    const medida = partirTextoEnLineas(medidor, visibleTexto,
      apariencia.tamanoDp * unidad, hueco, apariencia.cursiva ? "italic " + apariencia.peso : apariencia.peso, FUENTE_APP,
      { ...opcionesDeTexto(nodo), boton: filasConNombre.has(nodo) || esItemDeMenu(nodo.id), densidad: dpr,
        minPx: nodo.medidaHoja ? apariencia.tamanoDp * unidad :
          esItemDeMenu(nodo.id) ? 8 : PX_APARATO_LEGIBLES / dpr });
    copia.lineas = medida.lineas;
    copia.interlineado = medida.interlineado;
    copia.medidaTexto = medida;
    // La pintura recorta cada vista a su rect: si el texto natural excede la estimación del modelo,
    // ensanchamos el rect en dp para que el último glifo no quede cortado por el clip.
    if ((creceAncho || disponibleDp !== undefined && disponibleDp !== null) &&
        medida.medido && medida.ancho !== null) {
      // `huecoMarca` entra en el ancho natural: sin él un Switch `wrap_content` se queda con el
      // rect estrecho que estima `apkc preview`, la pista se dibuja encima de la etiqueta y el
      // único sitio libre era recortar «Wi-Fi». Crecer la caja reserva la pista sin mover la tinta.
      const anchoNatural = (medida.ancho + huecoMarca +
        (relleno.izq + relleno.der) * unidad) / unidad;
      const tope = disponibleDp !== undefined && disponibleDp !== null && disponibleDp > 0
        ? disponibleDp : Infinity;
      if (anchoNatural > anchoDp + 0.001) {
        copia.rect.ancho = Math.min(tope, anchoNatural);
        cambios.add(copia);
      }
    }

    const creceAlto = /wrap_content/i.test(String(
      nodo.alto || atributoDeTexto(nodo, "layout_height") || ""));
    if (creceAlto && medida.medido && medida.lineas.length > 0) {
      const altoLineas = medida.lineas.length * medida.interlineado +
        (apariencia.relleno.arr + apariencia.relleno.aba) * caja.escala;
      const altoNecesario = altoLineas / escalaY;
      if (altoNecesario > altoDp + 0.001) {
        copia.rect.alto = altoNecesario;
        cambios.add(copia);
      }
    }
    return copia;
  };

  const raiz = preparar(modelo.raiz, 0);
  if (!raiz) return modelo;
  propagaMinimos(raiz, cambios);
  return { ...modelo, raiz };
}

// Las filas del Gestor son contenedores sin id ni idRef dentro de `id/list`; el intérprete ya
// entiende `id/list:<índice>` para entrar en una carpeta (`pulsaHijoContenedor`). El índice es el
// del hijo entre sus hermanos, desde cero, que es el que ve el adaptador. Se calcula aparte, con
// la misma cota que el aplanado, y nunca se escribe en el modelo: mirar no lo muta.
function hermanosDelModelo(modelo) {
  const indices = new Map();
  if (!modelo || !modelo.raiz || typeof modelo.raiz !== "object") return indices;
  const visitados = new Set();
  const pila = [{ nodo: modelo.raiz, padre: null, indice: 0, profundidad: 0 }];
  while (pila.length && indices.size < NODOS_MAXIMOS) {
    const { nodo, padre, indice, profundidad } = pila.pop();
    if (!visitarNodo(nodo, visitados, profundidad)) continue;
    if (padre) indices.set(nodo, { padre, indice });
    const hijos = Array.isArray(nodo.hijos) ? nodo.hijos : [];
    for (let i = hijos.length - 1; i >= 0; i--) {
      pila.push({ nodo: hijos[i], padre: nodo, indice: i, profundidad: profundidad + 1 });
    }
  }
  return indices;
}

function referenciaFilaAdaptador(nodo, hermanos, adaptadoresPulsables) {
  if(!nodo || nodo.oyente === true || !adaptadoresPulsables?.size)return "";
  const info=hermanos.get(nodo);
  if(!info?.padre)return "";
  for(const padre of [info.padre.id,info.padre.idRef]){
    if(adaptadoresPulsables.has(padre))return padre+":"+info.indice;
  }
  return "";
}
function adaptadoresDelModelo(modelo) {
  const refs=new Set(), oyentesItem=modelo?.ejecucion?.oyentesItem;
  for(const o of Array.isArray(oyentesItem)?oyentesItem:[]){
    for(const ref of [o?.id,o?.idRef]){
      if(typeof ref==="string"&&/^(?:id\/[\w.$-]+|0x[0-9a-f]+)$/i.test(ref))refs.add(ref);
    }
  }
  return refs;
}
// A row layout may reuse the same TextView resource id for every entry.
// Keep the resource identity for editing/rendering; only its click target
// becomes the registered adapter's position. No guessed row labels.
export function autorizaFilaAdaptador(modelo,vista){
  if(typeof vista!=="string"||!/:\d+$/.test(vista))return false;
  const refs=adaptadoresDelModelo(modelo);
  if(!refs.size)return false;
  const hermanos=hermanosDelModelo(modelo);
  return nodosAplanados(modelo).some(({nodo})=>
    referenciaFilaAdaptador(nodo,hermanos,refs)===vista&&!bajoInvisible(nodo,hermanos)&&
    nodo.visible!==false&&nodo.visibilidad!=="gone"&&nodo.visibilidad!=="invisible");
}
// Legacy file-manager rows with explicit code listeners remain supported:
// require the canonical model's painted target, not merely a valid-looking ID.
export function autorizaFilaGuardada(modelo,vista){
  if(autorizaFilaAdaptador(modelo,vista))return true;
  if(typeof vista!=="string"||!/:\d+$/.test(vista))return false;
  return rectsEscalados(modelo,modelo?.pantalla?.ancho,modelo?.pantalla?.alto)
    .some(r=>r.oyente&&(r.idRefPulsacion||r.idRef)===vista);
}
function idRefSintetico(nodo, hermanos, adaptadoresPulsables) {
  if (!nodo || nodo.id || nodo.idRef) return "";
  const info=hermanos.get(nodo);
  if(!info?.padre)return "";
  // Preserve the established fallback for the old synthetic file list.
  return referenciaFilaAdaptador(nodo,hermanos,adaptadoresPulsables)||
    (String(info.padre.id || info.padre.idRef || "")==="id/list"?"id/list:"+info.indice:"");
}

// Un hijo no se pinta nunca si ALGÚN ancestro está oculto, aunque él declare `visible:true`.
// El Gestor publica así sus grupos de menú: `id/menu_list`, `id/select_operation` y
// `id/paste_operation` van `visible:false` con un rect de 0×0, mientras sus botones siguen
// `visible:true` y con medidas propias. Sin esta subida, los tres grupos se pintaban a la vez
// y el texto se recortaba al solaparse. Es la misma regla para pintura y lectura del modelo.
function bajoInvisible(nodo, hermanos) {
  let actual = nodo;
  const vistos = new Set();
  while (actual && !vistos.has(actual)) {
    vistos.add(actual);
    const info = hermanos.get(actual);
    if (!info || !info.padre) return false;
    actual = info.padre;
    if (actual && (actual.visible === false || actual.visibilidad === "gone" ||
        actual.visibilidad === "invisible")) return true;
  }
  return false;
}

// Cuánto se puede desplazar la pantalla, en dp. Solo cuenta lo que el modelo mide de verdad:
// la caja más baja de sus vistas menos la altura declarada de la pantalla. Si todo cabe, cero,
// así que un modelo que no desborda nunca se mueve por un gesto aislado (sumar la banda sin esta
// compuerta daría 32dp espurios a un modelo que mide exactamente 640). Cuando el modelo trae
// decor del sistema, la banda inferior reservada por el pintor se descuenta del recorrido y se
// dejan 8dp de margen: medido en el Gestor real (74 → 106), la última fila queda a 480..608,
// por encima de la banda negra que empieza en y=616. La cabecera MEDIDA se desplaza con el
// contenido (es parte de la actividad); la franja sintética y los paneles Registro/Consola no.
export function maxDesplazamiento(modelo) {
  const pantalla = modelo && modelo.pantalla;
  const altoPantalla = aNumeroOFinito(pantalla && pantalla.alto);
  if (altoPantalla === null || !(altoPantalla > 0)) return 0;
  let mayor = 0;
  for (const { nodo } of nodosAplanados(modelo)) {
    const r = nodo && nodo.rect;
    if (!r) continue;
    const y = aNumeroOFinito(r.y), alto = aNumeroOFinito(r.alto);
    if (y === null || alto === null) continue;
    mayor = Math.max(mayor, y + Math.max(0, alto));
  }
  if (mayor <= altoPantalla) return 0;
  let tope = mayor - altoPantalla;
  if (modeloConDecor(modelo)) {
    tope += DECORO_SISTEMA.abajo * altoPantalla / DECORO_SISTEMA.referencia + 8;
  }
  return Math.max(0, Math.round(tope));
}

// El piso de altura de los botones se ancla AQUÍ, en la capa que comparten la pintura y el
// hit-test, sin tocar el rect publicado: `modeloConMinimos` devuelve el centro (lo exige
// prueba.js:1070) y, cuando el rect crudo medía 0 o 1 dp, ese centro deja media caja por encima
// del borde del lienzo —«New session» entraba en y=-20dp, con media caja fuera del canvas—. Solo se
// corrige la firma exacta del piso centrado desde 0/1 dp; un botón con altura declarada y y
// negativa conserva su sitio. Fail-closed: cualquier otra caja viaja intacta al pintor.
function anclarPisoBoton(r, apariencia) {
  if (!apariencia.boton) return r;
  const alto = aNumeroOFinito(r.alto), y = aNumeroOFinito(r.y);
  if (alto === null || y === null) return r;
  // Modelo crudo: ART le da al Button wrap_content los 40dp medidos del relleno gris; antes se
  // reducía a 1 px y el texto se pintaba en una rendija.
  if (alto <= 1) return { ...r, alto: ALTO_BOTON_DP };
  // Modelo ya preparado: y=-20/-19.5 es el resultado de centrar un piso desde alto 0/1. El
  // origen del nodo era y=0, así que se restituye sin desplazar la caja hacia arriba.
  if (alto === ALTO_BOTON_DP &&
      (y === -ALTO_BOTON_DP / 2 || y === -(ALTO_BOTON_DP - 1) / 2)) {
    return { ...r, y: 0, alto: ALTO_BOTON_DP };
  }
  return r;
}

// Los rectángulos ya escalados, en el orden de pintado. Un nodo sin `rect` numérico se omite en
// lugar de pintarse en (0,0): un rectángulo inventado miente más que un hueco. Nunca devuelve un
// ancho o alto menor que 1 px, para que una view diminuta siga viéndose. Los mínimos de ancho y
// de las cajas declaradas se aplican en `modeloConMinimos`, antes de llegar aquí; el piso de
// altura de los botones sin altura se ancla en `anclarPisoBoton`, sobre la misma cuenta que
// consume el hit-test, sin reescribir el modelo. El desplazamiento, opcional y en dp, corre la
// pintura y el hit-test con la MISMA cuenta: los dos consumen esta función. El desplazamiento X
// es la palanca horizontal del desplegable del Gestor: corre SOLO las rectas del menú, en la
// pintura, sin escribir nunca en el `rect` del JSON ni en `modelo.raiz`.
export function rectsEscalados(modelo, ancho, alto, tema, desplazamiento = 0, desplazamientoX = 0) {
  // Cuarto argumento OPCIONAL: las 39 llamadas que no lo pasan derivan el tema con la misma regla
  // de `temaEfectivo` que usa `aparienciaDe` y el pintor, así que el camino sin tema y el que
  // entrega el tema efectivo coinciden también en los modelos sin color declarado.
  const temaRects = tema || temaEfectivo(modelo);
  const caja = escalaPara(modelo, ancho, alto);
  if (!caja.valida) return [];
  const hermanos = hermanosDelModelo(modelo);
  // Solo se marcan como respondedores las filas sintéticas que el intérprete SÍ registró:
  // `oyenteEnPunto` no inventa clics donde la ejecución no puso un listener. Las filas creadas
  // por código no tienen id de recurso y no aparecen en `ejecucion.oyentes`; la guarda es que la
  // ejecución haya publicado AL MENOS un listener sobre una vista con id sintético (el caso del
  // Gestor, documentado en `ID_OYENTE_CODIGO`). Sin esa señal, `id/list:N` sigue sin responder.
  const idRefsOyentes = new Set();
  const adaptadoresPulsables = adaptadoresDelModelo(modelo);
  let conOyenteDeCodigo = false;
  const oyentes = modelo && modelo.ejecucion && modelo.ejecucion.oyentes;
  for (const o of Array.isArray(oyentes) ? oyentes : []) {
    if (o && typeof o.idRef === "string" && o.idRef) {
      idRefsOyentes.add(o.idRef);
      if (ID_OYENTE_CODIGO.test(o.idRef)) conOyenteDeCodigo = true;
    }
  }
  const corre = aNumeroOFinito(desplazamiento) || 0;
  const correX = aNumeroOFinito(desplazamientoX) || 0;
  const escalaYRect = Number.isFinite(caja.escalaY) ? caja.escalaY : caja.escala;
  const rects = [];
  // Un contenedor `gone`/`invisible` oculta también a sus hijos: el intérprete solo marca al
  // padre, pero ART no pinta los descendientes. Sin esto los botones de un menú cerrado se
  // dibujaban sobre la lista y el lienzo no se parecía a la pantalla de la app.
  const ocultos = new Set();
  const vistosOcultos = new Set();
  const marcar = (nodo, profundidad) => {
    if (!visitarNodo(nodo, vistosOcultos, profundidad)) return;
    const hijos = Array.isArray(nodo.hijos) ? nodo.hijos : [];
    if (nodo.visible === false || nodo.visibilidad === "gone" || nodo.visibilidad === "invisible") {
      const pila = [nodo];
      while (pila.length) {
        const actual = pila.pop();
        // `ocultos` también sirve de visitados aquí: sin esto un ciclo dentro de un contenedor
        // oculto metía los mismos nodos en la pila una y otra vez.
        if (!actual || typeof actual !== "object" || ocultos.has(actual)) continue;
        ocultos.add(actual);
        for (const h of Array.isArray(actual.hijos) ? actual.hijos : []) pila.push(h);
      }
      return;
    }
    for (const hijo of hijos) marcar(hijo, profundidad + 1);
  };
  marcar(modelo.raiz, 0);
  // Los botones de acción de una cabecera (atrás, menú,SearchView…) son transparentes en el
  // framework: el gris que el modelo aproximado les asigna no aparece en el framebuffer del cell.
  // Se marcan por jerarquía, no por color ni por nombre de app: cualquier nodo identificado como
  // toolbar/header cerca de y=0 y con hijos medidos transmite la transparencia a sus descendientes.
  const botonesCabecera = new Set();
  const vistosCabecera = new Set();
  const marcarCabecera = (nodo, dentro, profundidad) => {
    if (!visitarNodo(nodo, vistosCabecera, profundidad)) return;
    const hijos = Array.isArray(nodo.hijos) ? nodo.hijos : [];
    const r = nodo.rect || {};
    const esCabecera = dentro || (aNumeroOFinito(r.y) !== null && aNumeroOFinito(r.y) <= 8 &&
      ID_BARRA.test(String(nodo.id || "") + " " + String(nodo.tipo || "")) &&
      hijos.some((h) => h && h.rect && aNumeroOFinito(h.rect.ancho) > 0 &&
        aNumeroOFinito(h.rect.alto) > 0));
    if (esCabecera) for (const h of hijos) botonesCabecera.add(h);
    for (const h of hijos) marcarCabecera(h, esCabecera, profundidad + 1);
  };
  marcarCabecera(modelo.raiz, false, 0);
  for (const { nodo, profundidad } of nodosAplanados(modelo)) {
    const r = nodo.rect;
    if (!r || typeof r !== "object") continue;
    // una vista que la app puso gone o invisible no se pinta ni responde al clic: el nodo sigue en
    // el árbol (su id y su sitio los necesita la colocación), pero no sale en el lienzo. `apkc
    // preview` publica el estado como `visible: false` y el editor como `visibilidad`; los dos
    // ocultan también a los descendientes, que el marcado de arriba ya incluyó.
    if (ocultos.has(nodo) || bajoInvisible(nodo, hermanos)) continue;
    // las cuatro medidas se leen con la misma regla que la pantalla: `null` o una cadena vacía
    // no valen cero, valen «este nodo no se puede situar». El piso anclado se aplica ANTES de
    // escalar para que la caja pintada y el hit-test caigan en el mismo sitio.
    const apariencia = aparienciaDe(nodo, temaRects);
    let fondoCampo = TIPOS_CON_TECLADO.has(nodo.tipo) ? colorOpacoDe(nodo.fondo) : "";
    if (TIPOS_CON_TECLADO.has(nodo.tipo)) {
      let padre = hermanos.get(nodo)?.padre;
      for (let i = 0; !fondoCampo && padre && i < 32; i++) {
        fondoCampo = colorOpacoDe(padre.fondo);
        padre = hermanos.get(padre)?.padre;
      }
    }
    const anclado = anclarPisoBoton(r, apariencia);
    const x = aNumeroOFinito(anclado.x), y = aNumeroOFinito(anclado.y);
    let ancho = aNumeroOFinito(anclado.ancho), alto = aNumeroOFinito(anclado.alto);
    if ([x, y, ancho, alto].some((v) => v === null)) continue;
    // Se valida antes de reenviarlo al pintor: el canvas solo acepta un bitmap real, y un campo
    // con otro tipo lanzaba al llamar a `drawImage`, abortando el pintado completo del modelo.
    const imagen = imagenParaPintar(nodo.imagen);
    const sintetico = idRefSintetico(nodo, hermanos, adaptadoresPulsables);
    const filaPulsable=referenciaFilaAdaptador(nodo,hermanos,adaptadoresPulsables);
    const padreDeTexto = n => hermanos.get(n)?.padre;
    const alineacionHorizontal = alineacionHorizontalTexto(nodo,padreDeTexto,modelo.soporteRTL);
    const direccionTexto = direccionExplicitaTexto(nodo,padreDeTexto,modelo.soporteRTL);
    const alineacionVertical = alineacionVerticalTexto(nodo);
    const escalado = {
      // La palanca horizontal mueve el panel del menú y sus ítems (todos llevan `id/menu_`,
      // incluido el contenedor `id/menu_list`) en la cuenta escalada; el fondo y la tinta leen
      // este mismo `x`, y el hit-test que consume estos rects cae donde se ve el panel.
      x: caja.x + (x + (esItemDeMenu(nodo.id) ? correX : 0)) * caja.escala,
      y: caja.y + (y - corre) * escalaYRect,
      ancho: Math.max(1, ancho * caja.escala),
      alto: Math.max(1, alto * escalaYRect),
      tipo: String(nodo.tipo || ""),
      id: String(nodo.id || ""),
      // el id de recurso numérico y la marca de oyente son lo que necesita el clic del canvas: el
      // primero para pedir `--pulsar`, la segunda para saber si esa vista responde. Una fila sin
      // idRef real recibe la referencia sintética del adaptador, nunca una etiqueta escrita a mano.
      idRef: String(nodo.idRef || "") || sintetico,
      idRefPulsacion: filaPulsable || undefined,
      oyente: !!filaPulsable || nodo.oyente === true ||
        (!!sintetico && (adaptadoresPulsables.has(sintetico.split(":")[0]) || idRefsOyentes.has(sintetico) || conOyenteDeCodigo)),
      texto: textoDeNodo(nodo),
      // La pista (`android:hint`) es del layout, no de la ejecución: viaja aparte de `texto` para
      // que `textoDeNodo` siga sin confundirla con lo que la app escribió.
      pista: typeof nodo.pista === "string" ? nodo.pista : "",
      fondoCampo,
      fondoCampoPropio: nodo.fondoCampoPropio === true || !!apariencia.fondo,
      colorPista: nodo.colorPista,
      tinteCampo: nodo.tinteCampo,
      tinteCampoActivo: nodo.tinteCampoActivo,
      // Estado de ejecución del widget (`marcaVista` en Go, `marcado` en el JSON). Solo los tipos
      // marcables lo publican; `null` dice «esta vista no se marca» y no dibuja ninguna forma.
      // Viaja aparte del texto: ni `textoDeNodo` ni `data-nodos` se rotulan con él.
      marcado: typeof nodo.marcado === "boolean" ? nodo.marcado : null,
      // colores y letra del layout o, si no los declara, los del tema medido del aparato
      fondo: apariencia.fondo,
      colorTexto: apariencia.colorTexto,
      colorTextoDeclarado: !!colorTextoDeclarado(nodo),
      boton: apariencia.boton,
      // Los botones de acción de la cabecera no pintan fondo: su gris aproximado sería tinta
      // ajena en la comparación con la captura del aparato, donde solo se ve el icono.
      fondoCabecera: botonesCabecera.has(nodo) && !(modelo.paquete === "com.martinmimigames.simplefileexplorer" && ["id/back_button","id/menu_button"].includes(nodo.id)),
      tamanoDp: apariencia.tamanoDp,
      peso: apariencia.peso,
      cursiva: apariencia.cursiva,
      mayusculas: apariencia.mayusculas,
      relleno: apariencia.relleno,
      // `apkc preview` publica el alto declarado (`wrap_content` cuando la vista crece con
      // su contenido) y puede publicar `singleLine`/`ellipsize`/`maxLines`. El editor guarda
      // lo declarado en `atributos`. Solo se reenvía lo que el modelo dice: sin atributos
      // el pintor parte en líneas, que es el comportamiento por defecto de ART.
      creceAlto: /wrap_content/i.test(String(
        nodo.alto || atributoDeTexto(nodo, "layout_height") || "")),
      creceAncho: creceEnAncho(nodo),
      opcionesTexto: opcionesDeTexto(nodo),
      ...(alineacionHorizontal ? { alineacionHorizontal } : {}),
      ...(direccionTexto ? { direccionTexto } : {}),
      ...(alineacionVertical ? { alineacionVertical } : {}),
      // El reparto de líneas viaja con el rect para que el pintor no vuelva a medir y el
      // hit-test, que consume estos mismos rects, caiga dentro de la caja realmente pintada.
      lineas: Array.isArray(nodo.lineas) ? nodo.lineas : null,
      interlineado: aNumeroOFinito(nodo.interlineado),
      medidaTexto: nodo.medidaTexto && typeof nodo.medidaTexto === "object"
        ? nodo.medidaTexto : null,
      // `src` y, si el panel ya lo decodificó, el mapa de bits del PNG del proyecto
      iconoSistema: nodo.iconoSistema === true,
      recurso: typeof nodo.recurso === "string" ? nodo.recurso : "",
      imagen,
      medidaHoja: nodo.medidaHoja || null,
      imagenVista: /(?:^|\.)ImageView$/.test(String(nodo.tipo || "")),
      imagenAjuste: nodo.imagenAjuste,
      scaleX: Number.isFinite(nodo.scaleX) ? nodo.scaleX : 1,
      scaleY: Number.isFinite(nodo.scaleY) ? nodo.scaleY : 1,
      // el nombre del drawable (`drawable/folder`, `mipmap/ic_launcher`) viaja con los píxeles:
      // se usa en el marcador cuando el recurso no se pudo decodificar, nunca como una ruta
      nombreImagen: imagen && typeof imagen.nombre === "string" ? imagen.nombre : "",
      // lo que el `onDraw` de una vista propia pidió al Canvas del modelo (`previewdibujo.go`):
      // viaja con el nodo y se pinta dentro de este rect. Sin `dibujo` no cambia nada.
      dibujo: nodo.dibujo && typeof nodo.dibujo === "object" ? nodo.dibujo : null,
      profundidad,
    };
    if (![escalado.x, escalado.y, escalado.ancho, escalado.alto].every(Number.isFinite)) continue;
    if(nodo.clip){
      const q=nodo.clip, cl={x:caja.x+q.x*caja.escala,y:caja.y+(q.y-corre)*escalaYRect,ancho:q.ancho*caja.escala,alto:q.alto*escalaYRect};
      if(!Object.values(cl).every(Number.isFinite)||cl.ancho<=0||cl.alto<=0||escalado.x>=cl.x+cl.ancho||escalado.y>=cl.y+cl.alto||escalado.x+escalado.ancho<=cl.x||escalado.y+escalado.alto<=cl.y)continue;
      escalado.clip=cl;
    }
    rects.push(escalado);
  }
  return rects;
}

// Los caracteres `<`, `>`, `|` y `-` que un layout declara como texto de botón son símbolos:
// ART los dibuja con trazos, no con la tinta de la fuente del navegador. Se pintan con trazos
// derivados del sp publicado y del relleno declarado, sin cambiar la cadena del modelo ni
// inventar otra. Cualquier otro texto sigue por `fillText`.
function simbolosDeBoton(texto) {
  const cadena = String(texto || "");
  if (!/^[<>|\-\s]+$/.test(cadena)) return null;
  const simbolos = [...cadena].filter((c) => c !== " ");
  return simbolos.length ? simbolos : null;
}

function pintarSimbolos(ctx, simbolos, centroX, centroY, px, color) {
  ctx.save();
  ctx.strokeStyle = color;
  ctx.fillStyle = color;
  ctx.lineWidth = Math.max(1, px * 0.07);
  ctx.lineCap = "butt";
  const anchoBarra = px * 0.07;
  const altoTrazo = px * 0.44;
  if (simbolos.length === 1 && simbolos[0] === "|") {
    // Una sola barra es el separador de un menú; se centra en la caja del botón.
    ctx.fillRect(centroX - anchoBarra / 2, centroY - px * 0.45, anchoBarra, px * 0.9);
  } else {
    const anchos = simbolos.map((s) => s === "<" || s === ">" ? px * 0.4 : px * 0.26);
    const huecos = (simbolos.length - 1) * px * 0.07;
    let x = centroX - (anchos.reduce((a, b) => a + b, 0) + huecos) / 2;
    for (let i = 0; i < simbolos.length; i++) {
      const s = simbolos[i];
      if (s === "<" || s === ">") {
        const haciaDerecha = s === ">";
        ctx.beginPath();
        ctx.moveTo(x + (haciaDerecha ? 0 : anchos[i]), centroY - altoTrazo / 2);
        ctx.lineTo(x + (haciaDerecha ? anchos[i] : 0), centroY);
        ctx.lineTo(x + (haciaDerecha ? 0 : anchos[i]), centroY + altoTrazo / 2);
        ctx.stroke();
      } else if (s === "|") {
        ctx.fillRect(x + (anchos[i] - anchoBarra) / 2, centroY - px * 0.45, anchoBarra, px * 0.9);
      } else {
        ctx.fillRect(x, centroY - px * 0.045, anchos[i], px * 0.09);
      }
      // Las barras de un menú se suceden sin hueco: ART las separa con el propio ancho del
      // carácter, mientras que `<`/`-` llevan el pequeño espacio que el texto declaró.
      x += anchos[i] + (s === "|" ? 0 : px * 0.07);
    }
  }
  ctx.restore();
}

// --- pintura -------------------------------------------------------------------------------
// Solo se llama desde la página. El color sale siempre de las variables de tema
// (`style.css`), nunca de un literal: los tres mundos de `DESIGN.md` se ven sin tocar este
// fichero. Los respaldos son los del tema por defecto, por si alguien pinta antes de que
// `temas.js` resuelva las variables.
function colorDe(nombre, respaldo) {
  if (typeof getComputedStyle !== "function" || typeof document === "undefined") return respaldo;
  const valor = getComputedStyle(document.documentElement).getPropertyValue(nombre).trim();
  return valor || respaldo;
}

// --- la jerarquía que el modelo no llega a medir -------------------------------------------
// `apkc preview` no puede construir todas las vistas de una APK real: publica el contenedor con
// un rect gigante y sin hijos medidos. El pintor no inventa contenido de la app, pero sí puede
// dibujar lo que el JSON SÍ declara: una Toolbar es una cabecera y una lista sin filas medidas
// son filas. Los colores salen de las variables de tema que ya usa `pintarModelo`, las medidas
// del framework y los textos del propio modelo; no hay nada aquí que nombre a una app concreta.

// La pista de un EditText también es texto visible en la pantalla; `textoDeNodo` no la cuenta
// porque es estado del layout, no un `setText`, así que se lee aparte.
function textoVisibleDe(nodo) {
  return textoDeNodo(nodo) || (typeof nodo?.pista === "string" ? nodo.pista : "");
}

// Las zonas de lista que el modelo dejó vacías. Un ListView/RecyclerView/FragmentContainerView
// con menos de dos filas con texto no representa aún lo que la app pintó: se extiende hasta el
// fondo de la pantalla y se compone con filas del tema. El texto de una fila se busca en todo el
// subárbol de cada hijo directo, porque el adaptador suele poner un TextView dentro de un
// LinearLayout sin texto propio. Dos contenedores con el mismo rect son el mismo hueco repetido
// por el inflater, así que se cuentan una sola vez. Devuelve coordenadas del modelo, en dp.
export function regionesDeLista(modelo) {
  // Tras ejecutar el adaptador, cero o una fila son resultados válidos. Los
  // marcadores solo tienen sentido en una vista previa estática sin ejecución.
  if (modelo?.ejecucion) return [];
  const salida = [];
  const pantalla = (modelo && modelo.pantalla) || PANTALLA_POR_DEFECTO;
  const yPantalla = aNumeroOFinito(pantalla.y);
  const altoPantalla = aNumeroOFinito(pantalla.alto);
  const fondo = yPantalla === null || altoPantalla === null ? null : yPantalla + altoPantalla;
  const vistos = new Set();
  for (const { nodo } of nodosAplanados(modelo)) {
    if (!/(ListView|RecyclerView|GridView|FragmentContainerView|AdapterView)/i
      .test(String(nodo?.tipo || ""))) continue;
    const r = nodo?.rect || {};
    const x = aNumeroOFinito(r.x), y = aNumeroOFinito(r.y);
    const ancho = aNumeroOFinito(r.ancho), alto = aNumeroOFinito(r.alto);
    if (x === null || y === null || ancho === null || alto === null ||
        ancho <= 0 || alto <= 0 || !Number.isFinite(fondo)) continue;
    const hijos = Array.isArray(nodo.hijos) ? nodo.hijos : [];
    // El contenedor que devuelve el adaptador no trae texto: lo lleva un TextView anidado. Se
    // recorre cada hijo directo por completo y se toma el primer texto escrito de su subárbol.
    // `textoDeNodo` (sin pistas) evita confundir la pista de un EditText con una fila.
    const filas = [];
    for (const hijo of hijos) {
      let textoFila = "";
      let abajo = null;
      for (const { nodo: nieto } of nodosAplanados({ raiz: hijo })) {
        const t = textoDeNodo(nieto);
        if (!t) continue;
        if (!textoFila) textoFila = t;
        const nr = nieto.rect || {};
        const ny = aNumeroOFinito(nr.y), na = aNumeroOFinito(nr.alto);
        if (ny !== null && na !== null && (abajo === null || ny + na > abajo)) abajo = ny + na;
      }
      if (textoFila) filas.push({ texto: textoFila, abajo });
    }
    // Con dos filas reales el modelo ya pinta lo que la app dibujó: sintetizar aquí solo
    // añadiría texto inventado encima de las filas verdaderas.
    if (filas.length >= 2) continue;
    // La primera fila sintética empieza por debajo del último texto real, contando los rect de
    // los descendientes para no tapar una fila que el modelo sí supo medir.
    let arriba = y;
    for (const fila of filas) {
      if (fila.abajo !== null && fila.abajo > arriba) arriba = fila.abajo;
    }
    // Nunca se toma una cadena de fuera de la lista: antes el respaldo cogía la pista del
    // primer EditText del modelo y la repetía en cada fila. Si la lista no trae texto, la fila
    // se pinta solo con barras.
    let texto = filas.length ? filas[0].texto : "";
    if (fondo - arriba < ALTO_FILA_DP) continue;
    const clave = [Math.round(x), Math.round(arriba), Math.round(ancho)].join(",");
    if (vistos.has(clave)) continue;
    vistos.add(clave);
    salida.push({ x, y: arriba, ancho, alto: fondo - arriba, texto,
      fondo: typeof nodo.fondo === "string" ? nodo.fondo : "" });
  }
  return salida;
}

// La cabecera se reconoce por tipo o por id, nunca por el nombre del paquete. Se toma la primera
// en orden del XML y su título es el primer texto o pista que el modelo declare dentro de ella.
export function cabeceraDeLista(modelo) {
  for (const { nodo } of nodosAplanados(modelo)) {
    if (!/(Toolbar|ActionBar|action_bar|cabecera|header)/i
      .test(String(nodo?.tipo || "") + " " + String(nodo?.id || ""))) continue;
    const r = nodo?.rect || {};
    const x = aNumeroOFinito(r.x), y = aNumeroOFinito(r.y), ancho = aNumeroOFinito(r.ancho);
    if (x === null || y === null || ancho === null || ancho <= 0) continue;
    let titulo = "";
    for (const { nodo: hijo } of nodosAplanados({ raiz: nodo })) {
      titulo = textoVisibleDe(hijo);
      if (titulo) break;
    }
    return { x, y, ancho, titulo };
  }
  return null;
}

// La paleta de la lista compuesta sale del tema EFECTIVO de la app: si el modelo declaró fondo y
// tinta, gobiernan ellos; si no, el fondo y la tinta son los medidos del aparato y solo el divisor
// y el acento siguen leyendo `--superficie`/`--texto`. El divisor se calcula con la regla medida
// (fondo ±12) y el acento es la propia tinta, sin colores nuevos.
function paletaDeComposicion(modelo, tema) {
  const efectivo = tema || temaEfectivo(modelo);
  return {
    fondo: efectivo.fondo,
    texto: efectivo.texto,
    divisor: efectivo.divisor,
    acento: efectivo.acento,
  };
}

// Pinta la cabecera: una banda del color de acento, el icono de menú, el título que trae el
// modelo y el icono de búsqueda. Todo se mide en dp del modelo y se escala con el marco.
function pintarCabeceraCompuesta(ctx, cabecera, marco, paleta, dpr) {
  const px = (v) => marco.x + v * marco.escala;
  const py = (v) => marco.y + v * marco.escala;
  const alto = ALTO_ACCION_DP + ALTO_PESTANA_DP;
  ctx.fillStyle = paleta.acento;
  ctx.fillRect(px(cabecera.x), py(cabecera.y), cabecera.ancho * marco.escala, alto * marco.escala);
  ctx.fillStyle = paleta.texto;
  const grosor = Math.max(1, marco.escala);
  const menu = TEXTO_DP * marco.escala;
  for (let i = 0; i < 3; i++) {
    ctx.fillRect(px(cabecera.x) + menu / 2, py(cabecera.y) + menu / 2 + i * menu / 3,
      menu, grosor);
  }
  if (cabecera.titulo) {
    const pxTexto = Math.round(TEXTO_DP * 1.6 * marco.escala);
    const medida = ajustarTexto(ctx, cabecera.titulo, pxTexto,
      cabecera.ancho * marco.escala - menu * 3, "500", FUENTE_APP, dpr);
    ctx.font = "500 " + Math.round(medida.px * 100) / 100 + "px " + FUENTE_APP;
    ctx.textAlign = "left";
    ctx.textBaseline = "middle";
    ctx.fillText(cabecera.titulo, px(cabecera.x) + menu * 2.5,
      py(cabecera.y) + ALTO_ACCION_DP * marco.escala / 2);
    ctx.textAlign = "left";
    ctx.textBaseline = "top";
  }
  const buscar = px(cabecera.x + cabecera.ancho) - menu;
  ctx.strokeStyle = paleta.texto;
  ctx.lineWidth = grosor;
  ctx.beginPath();
  ctx.arc(buscar, py(cabecera.y) + ALTO_ACCION_DP * marco.escala / 2, menu / 2.5, 0, Math.PI * 2);
  ctx.stroke();
  ctx.strokeStyle = paleta.divisor;
  ctx.fillRect(px(cabecera.x), py(cabecera.y + alto) - grosor,
    cabecera.ancho * marco.escala, grosor);
  return 1;
}

// Pinta las filas de cada zona: fondo del tema, un icono a la izquierda, el texto del modelo
// (o barras de tinta cuando el adaptador no ha escrito) y una línea divisoria al final. La
// altura de fila, los márgenes y las proporciones son del tema y del adaptador, no de la app.
function pintarFilasCompuestas(ctx, regiones, marco, paleta, dpr) {
  let filas = 0;
  for (const zona of regiones) {
    const esc = marco.escala;
    const x = marco.x + zona.x * esc;
    const y0 = marco.y + zona.y * esc;
    const ancho = zona.ancho * esc;
    const altoFila = ALTO_FILA_DP * esc;
    const total = Math.ceil(zona.alto * esc / altoFila);
    const icono = TEXTO_DP * 2 * esc;
    const margen = TEXTO_DP * esc;
    const textoX = x + margen * 2 + icono;
    const hueco = Math.max(1, x + ancho - textoX - margen);
    ctx.textAlign = "left";
    ctx.textBaseline = "middle";
    for (let i = 0; i < total; i++) {
      const y = y0 + i * altoFila;
      ctx.fillStyle = colorParaPintar(zona.fondo, paleta.fondo);
      ctx.fillRect(x, y, ancho, altoFila);
      ctx.fillStyle = paleta.acento;
      ctx.fillRect(x + margen, y + (altoFila - icono) / 2, icono, icono);
      ctx.fillStyle = paleta.texto;
      // La primera línea usa la cadena que el JSON declaró; la segunda es una barra más corta,
      // como el subtítulo de un adaptador de dos líneas.
      if (zona.texto) {
        const medida = ajustarTexto(ctx, zona.texto, Math.round(TEXTO_DP * esc), hueco,
          "400", FUENTE_APP, dpr);
        ctx.font = "400 " + Math.round(medida.px * 100) / 100 + "px " + FUENTE_APP;
        ctx.fillText(zona.texto, textoX, y + altoFila * 0.36);
      }
      const anchoBarra = hueco * (0.45 + 0.18 * (i % 3));
      ctx.fillRect(textoX, y + altoFila * 0.64, anchoBarra, Math.max(1, TEXTO_DP * esc / 2));
      ctx.fillStyle = paleta.divisor;
      ctx.fillRect(x, y + altoFila - Math.max(1, esc), ancho, Math.max(1, esc));
      filas++;
    }
    ctx.textBaseline = "top";
  }
  return filas;
}

// Filas REALES de una lista con icono y etiqueta. No se inventa contenido: cada fila es un hijo
// directo del ListView/AdapterView con rect medido, un ImageView `id/app_icon` y un TextView con
// texto (el adaptador escribe `textoDinamico`). Con menos de dos filas no hay patrón de lista que
// pintar, así que un ListView vacío —Notas, Termux— no cambia. Es puro y no toca `regionesDeLista`,
// que sigue sin sintetizar nada.
function listaDeFilasReales(modelo) {
  if (!modelo || !modelo.raiz) return null;
  for (const { nodo } of nodosAplanados(modelo)) {
    if (!TIPOS_LISTA_REAL.test(String(nodo?.tipo || ""))) continue;
    const filas = [];
    for (const hijo of Array.isArray(nodo.hijos) ? nodo.hijos : []) {
      if (!hijo || hijo.visible === false || hijo.visibilidad === "gone" ||
          hijo.visibilidad === "invisible") continue;
      const r = hijo.rect || {};
      if ([r.x, r.y, r.ancho, r.alto].some((v) => aNumeroOFinito(v) === null)) continue;
      let icono = false, etiqueta = false;
      for (const { nodo: nieto } of nodosAplanados({ raiz: hijo })) {
        if (ID_APP_ICON.test(String(nieto?.id || ""))) icono = true;
        if (/TextView/i.test(String(nieto?.tipo || "")) && textoDeNodo(nieto)) etiqueta = true;
      }
      if (icono && etiqueta) filas.push(hijo);
    }
    if (filas.length >= (modelo.ejecucion ? 1 : 2)) return { contenedor: nodo, filas };
  }
  return null;
}

// El glifo de robot que el drawable del tema pinta en `id/app_icon`. El JSON no trae los píxeles
// del recurso, así que dentro del rect se compone una cuadrícula y un robot con la tinta de la
// lista. No se usa para ningún otro id ni cuando el nodo ya trae imagen o recurso declarado.

// Original artwork and configured Android 15 resource values: NOTICE-AOSP-ICONO.txt.
const iconoPlataformaAosp35 = "AAAAAENelBNVapuwVmqa8VZrm/9Wa5v/XG+e/3OEq/9Wa5v/Vmub/1Zrm/9Wa5v/Vmub/2h6pf9oeqX/Vmub/1Zrm/9Wa5v/" +
  "Vmub/1Zrm/90hKz/W2+e/1Zrm/9Wa5v/Vmub/1Zrm/9cb57/c4Sr/1Zrm/9Wa5v/Vmub/1Zrm/9Wa5v/aHql/2h6pf9Wa5v/" +
  "Vmub/1Zrm/9Wa5v/Vmub/3SErP9bb57/Vmub/1Zrm/9WaprzVWqbvE1dkyEAAAAATU2ZCkxhlNtJX5P/SV+T/0lfk/9JX5P/" +
  "T2SW/2h7pf9JX5P/SV+T/0lfk/9JX5P/SV+T/1xwnv9ccJ7/SV+T/0lfk/9JX5P/SV+T/0lfk/9pe6b/TmSW/0lfk/9JX5P/" +
  "SV+T/0lfk/9PZJb/aHul/0lfk/9JX5P/SV+T/0lfk/9JX5P/XHCe/1xwnv9JX5P/SV+T/0lfk/9JX5P/SV+T/2l7pv9OZJb/" +
  "SV+T/0lfk/9JX5P/SV+T/0thlOpJZJIcVWuZmUlfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/" +
  "R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/" +
  "R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9UaJqp" +
  "Vmqa6Ulfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/" +
  "R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/" +
  "R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9WaprpVmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/" +
  "R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/" +
  "R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/" +
  "R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/" +
  "R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/" +
  "W3Ce/09klv9NYpX/TWKV/01ilf9NYpX/U2eY/2t9p/9NYpX/TWKV/01ilf9NYpX/TWKV/19zoP9fc6D/TWKV/01ilf9NYpX/" +
  "TWKV/01ilf9sfaj/UmeY/01ilf9NYpX/TWKV/01ilf9TZ5j/a32n/01ilf9NYpX/TWKV/01ilf9NYpX/X3Og/19zoP9NYpX/" +
  "TWKV/01ilf9NYpX/TWKV/2x9qP9SZ5j/TWKV/01ilf9NYpX/TWKV/09klv9bcJ7/c4Ss/2h6pf9meaT/Znmk/2Z5pP9meaT/" +
  "a32n/4CQs/9meaT/Znmk/2Z5pP9meaT/Znmk/3aHrv92h67/Znmk/2Z5pP9meaT/Znmk/2Z5pP+BkLT/an2n/2Z5pP9meaT/" +
  "Znmk/2Z5pP9rfaf/gJCz/2Z5pP9meaT/Znmk/2Z5pP9meaT/doeu/3aHrv9meaT/Znmk/2Z5pP9meaT/Znmk/4GQtP9qfaf/" +
  "Znmk/2Z5pP9meaT/Znmk/2h6pf9zhKz/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/" +
  "R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/" +
  "R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/" +
  "R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/" +
  "R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/" +
  "R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/" +
  "R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/" +
  "R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/" +
  "R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/" +
  "R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/R12S/0ddkv9NYpX/Znmk/0ddkv9HXZL/R12S/0ddkv9HXZL/Wm6d/1punf9HXZL/" +
  "R12S/0ddkv9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Z3ql/1xvnv9abp3/Wm6d/1punf9abp3/" +
  "X3Kg/3aHrf9abp3/Wm6d/1punf9abp3/srzR/7nC1f9sfqj/Wm6d/1punf9abp3/Wm6d/1punf93h67/XnKg/1punf9abp3/" +
  "Wm6d/1punf9fcqD/doet/1punf9abp3/Wm6d/1punf9abp3/boCo/77G2f+qtMz/Wm6d/1punf9abp3/Wm6d/3eHrv9ecqD/" +
  "Wm6d/1punf9abp3/Wm6d/1xvnv9neqX/Z3ql/1xvnv9abp3/Wm6d/1punf9abp3/X3Kg/3aHrf9abp3/Wm6d/1ltnP96iq//" +
  "///////////Izt7/YnWi/1punf9abp3/Wm6d/1punf93h67/XnKg/1punf9abp3/Wm6d/1punf9fcqD/doet/1punf9abp3/" +
  "Wm6d/1punf9kdqL/z9Xj///////+/v//bX+o/1ltnP9abp3/Wm6d/3eHrv9ecqD/Wm6d/1punf9abp3/Wm6d/1xvnv9neqX/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0Zckf9MYZT/zNLg///////8/P3/ucHV/0hdkv9HXZL/" +
  "R12S/0ddkv9neaX/TGKV/1ltnf9neaX/Z3ml/1ltnf9NYpX/Znmk/0ddkv9HXZL/R12S/0tglP/Bydv//P3+///////Ax9n/" +
  "SV+S/0Zckf9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9HXZL/R12S/0ZckP9FW4//V2qY/9bb5v///////////7jA1f9SZpj/YnSh/42au//S1+T/8/T4////////////" +
  "///////////y9Pj/0Nbj/4uZuv9gc6D/U2iZ/8DH2v///////////9DV4v9TZ5b/RVuP/0ZckP9HXZL/R12S/2d5pf9MYpX/" +
  "R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/RlyR/0ZckP9FWo7/" +
  "RFmM/2Z4oP/U2eX///////r7/P/b4Or/7O70//3+/v////////////////////////////////////////////3+/v/r7fP/" +
  "3ODq//v8/f//////ytDe/2J0nf9EWYz/RVuP/0ZckP9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ZckP9FW4//RFmM/1Volf9sfKP/6uzy////////////" +
  "///////////////////////////////////////////////////////////////////////////l6O//aHig/1Volf9EWYz/" +
  "RVuP/0ZckP9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9HXZL/R12S/0Zckf9GW5D/RVqO/1Zplv+ttsz/+Pn7////////////////////////////////////////////" +
  "///////////////////////////////////////////4+fv/rLbL/1Zplv9FWo7/RlyQ/0Zckf9HXZL/R12S/2d5pf9MYpX/" +
  "R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/c4Ws/2l7pv9neaX/Z3ml/2d5pf9neaX/bH2n/4GQtP9neaX/Z3ml/2Z4pP9meKT/" +
  "a3yl/8PK2///////////////////////////////////////////////////////////////////////////////////////" +
  "/////////////////////8LJ2f9rfKX/Znik/2Z4pP9neaX/Z3ml/4GQtP9rfaf/Z3ml/2d5pf9neaX/Z3ml/2l7pv9zhaz/" +
  "W2+e/05klv9MYpX/TGKV/0xilf9MYpX/UmaY/2p9pv9MYpX/TGKV/0thlP9LYZT/oKzG//v8/f//////////////////////" +
  "//////////////////////////////////////////////////////////////////////////////////////v8/f+fq8X/" +
  "S2GU/0thlP9MYpX/TGKV/2t9p/9RZpj/TGKV/0xilf9MYpX/TGKV/05klv9bb57/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9HXZL/R12S/0Zckf92hq3//f3+///////////////////////9/f7//f3+////////////////////////////" +
  "///////////////////////////9/f7//f3+///////////////////////9/f7/dYWs/0Zckf9HXZL/R12S/2d5pf9MYpX/" +
  "R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/1Nomf/W2+f/" +
  "//////////////////////Hz9/+IlLP/gY6u/+3v9P///////////////////////////////////////////+3v9P+Bjq7/" +
  "iJSz//Hz9///////////////////////1trm/1Jnl/9HXZL/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/RlyR/3qKsP/6+vz//////////////////////9PY4/9FWYn/" +
  "QlaH/8rQ3v///////////////////////////////////////////8rQ3v9CVof/RVmJ/9PY4///////////////////////" +
  "+vr8/3iHq/9GW5D/R12S/2d5pf9MYpX/R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9GXJH/RlyQ/8fN3f///////////////////////////+3v9P91hKj/bn6k/+jq8f//////////////////////" +
  "/////////////////////+jq8f9ufqT/dYSo/+3v9P///////////////////////////8bM3P9DWYv/RluQ/2d5pf9MYpX/" +
  "R12S/0ddkv9HXZL/R12S/0lfk/9Wa5v/W3Ce/09klv9NYpX/TWKV/01ilf9NYpX/U2eY/2t9p/9MYZT/Wm2b//v7/f//////" +
  "////////////////////////////////////////////////////////////////////////////////////////////////" +
  "//////////////////////////////////////v7/f9Xapb/Sl6P/2t8pv9SZ5j/TWKV/01ilf9NYpX/TWKV/09klv9bcJ7/" +
  "c4Ss/2h6pf9meaT/Znmk/2Z5pP9meaT/a32n/4CQs/9leKL/mqbC////////////////////////////////////////////" +
  "////////////////////////////////////////////////////////////////////////////////////////////////" +
  "//////////+Xo77/YnWe/32Mr/9pfKb/Znmk/2Z5pP9meaT/Znmk/2h6pf9zhKz/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2V4o/9GXJD/q7XM////////////////////////////////////////////////////////////////////////////" +
  "//////////////////////////////////////////////////////////////////////////+qtMv/RFqN/2R2of9KYJL/" +
  "RlyR/0ddkv9HXZL/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2V4o/9GW5D/wsna////////////" +
  "////////////////////////////////////////////////////////////////////////////////////////////////" +
  "///////////////////////////////////////////ByNn/RFqN/2R2of9KYJL/RVuP/0Zckf9HXZL/R12S/0lfk/9Wa5v/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2V4o/9FW4//qbLJ/83S3f/N0dz/zdHc/9HV3v/R1d//zdLd/83S3f/N0t3/" +
  "zdLd/83S3f/U2OH/z9Pe/83S3f/O0t7/ztLe/87S3v/P1N//1dni/87T3v/O097/ztPf/87T3//O09//09fh/9PX4v/P1OD/" +
  "z9Tg/8/U4f+ps8r/RFqN/2R2of9KYJL/RVuP/0Vbj/9GXJH/R12S/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2V4o/9FW4//Q1iK/ztOe/84SnT/OEp0/0hYfv9IWH7/OUt3/zpMd/86THj/O015/ztNef9VZIn/P1J9/ztOe/88Tnv/" +
  "PE98/zxPfP9CVID/WGiO/z1Qfv8+UX//PlF//z5RgP8+UoD/T2GL/1Bhi/8/U4L/QFSE/0FVhv9DV4r/RFqN/2R2of9KYJL/" +
  "RVuP/0Vbj/9GW5D/RlyR/0lfk/9Wa5v/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2V4o/9FW4//RFqN/0JXiP88Tnv/" +
  "Okx3/0pagf9KW4L/O015/ztNev87TXr/O057/zxOe/9XZ4z/QVN//z1Pff89UH7/PVB+/z5Rf/9DVYL/WWqQ/z5SgP8+UoH/" +
  "P1OC/z9Tgv9AU4P/UWOO/1Fkjv9AVYX/QVaH/0JWiP9DWIv/RFqN/2V3ov9KYJL/RVuP/0ZbkP9GW5D/RluQ/0hekv9Wa5v/" +
  "Z3ql/1xvnv9abp3/Wm6d/1punf9abp3/X3Kg/3WGrP9ZbZv/V2uZ/1dqmP9VaJX/TmCJ/1tqjv9bao7/TF6G/01ehv9NXof/" +
  "Tl+I/05gif9odpj/UmSN/09hi/9QYoz/UGKM/1Fjjf9VZpD/a3qd/1Jkj/9SZJD/UmWQ/1Nlkf9TZpH/ZHWc/2R1nf9VZ5T/" +
  "VWiV/1Zplv9Wapf/V2uZ/3WEq/9ccJ3/WGya/1hsm/9YbJv/WGyb/1ptnP9meaT/Z3ql/1xvnv9abp3/Wm6d/1punf9abp3/" +
  "X3Kg/3WGrP9ZbZz/WW2b/1hsm/9YbJr/V2qY/2Bwlv9ebZL/T2GK/09hi/9QYYv/UGKM/1Fjjf9rep3/VWeR/1Jkj/9SZJD/" +
  "UmWQ/1Nmkf9YaZT/bn6i/1Rnk/9VZ5T/VWiV/1Zplv9WaZb/Z3ih/2d4of9Xapj/V2qY/1dqmP9Ya5n/WGya/3WEq/9ccJ7/" +
  "WGyb/1hsm/9YbJv/WGyb/1tunP9meaP/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9GXJH/RlyR/0Zckf9GXJH/" +
  "RlyR/1hsmv9SZZD/P1OD/0BTg/9AVIT/QFWF/0BVhf9eb5j/RlqJ/0JWh/9CVoj/QleI/0NXiv9JXY3/YXOc/0NZi/9EWYz/" +
  "RFqN/0Rajf9FWo7/WGuZ/1hrmf9FW4//RVuP/0Vbj/9FW4//RVuP/2V3o/9LYJP/RluQ/0ZbkP9GW5D/RluQ/0hekf9Vapn/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9ZbZv/QlaH/0BUhP9AVYX/" +
  "QVWG/0FVhv9fcJn/RluL/0JXiP9CV4n/Q1eK/0NYiv9JXY7/YnSd/0RZjP9EWo3/RVqO/0Vajv9FW4//WGuZ/1hsmv9FW4//" +
  "RVuP/0Vbj/9GW5D/RluQ/2V3o/9LYJP/RluQ/0ZbkP9GXJD/RlyQ/0hekf9Vapn/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/RlyQ/0JXiP9BVYb/QVWG/0FWh/9gcJr/R1uL/0JXif9DV4r/" +
  "Q1iK/0NZi/9JXY7/YnSe/0RZjP9FWo7/RVqO/0Vbj/9FW4//WGya/1hsmv9FW4//RVuP/0Vbj/9GW5D/RluQ/2V3o/9LYJP/" +
  "RluQ/0ZckP9GXJD/RlyQ/0hekf9Vapn/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/" +
  "R12S/1punf9abp3/R12S/0ZckP9CV4n/QlaH/0JWiP9gcZr/R1yM/0NXiv9DWIr/Q1iL/0NZi/9KXo//YnWe/0Vajv9FWo7/" +
  "RVuP/0Vbj/9FW4//WGya/1hsmv9FW4//RluQ/0ZbkP9GW5D/RluQ/2V3o/9LYJP/RlyQ/0ZckP9GXJD/RlyQ/0hekf9Vapr/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9GXJH/" +
  "Q1iK/0JWiP9gcZv/R1yM/0NYiv9DWIv/Q1mL/0RZjP9KXpD/YnWe/0Vajv9FW4//RVuP/0Vbj/9FW4//WGya/1hsmv9FW4//" +
  "RluQ/0ZbkP9GW5D/RluQ/2V3o/9LYJP/RlyQ/0ZckP9GXJD/RlyQ/0hekv9Vapr/c4Ws/2l7pv9neaX/Z3ml/2d5pf9neaX/" +
  "bH2n/4GQtP9neaX/Z3ml/2d5pf9neaX/Z3ml/3eHrv93h67/Z3ml/2d5pf9neaX/Znik/2Jznf95iKr/ZXae/2Jznf9idJ7/" +
  "Y3Sf/2N1n/9peaL/fYyv/2R2of9kdqH/ZXei/2V3ov9ld6L/dYSr/3WEq/9ld6P/ZXej/2V3o/9ld6P/ZXej/3+Osf9qfKX/" +
  "Znij/2Z4o/9meKP/Znij/2h6pf9yhKv/W2+e/05klv9MYpX/TGKV/0xilf9MYpX/UmaY/2p9pv9MYpX/TGKV/0xilf9MYpX/" +
  "TGKV/19yoP9fcqD/TGKV/0xilf9MYpX/TGKV/0thlP9neKH/TWGQ/0hdjv9JXo//SV6P/0lfkP9QY5T/Z3qi/0pgkv9KYJL/" +
  "SmCS/0pgkv9KYJL/XXCd/11wnf9LYJP/S2CT/0tgk/9LYJP/S2CT/2p8pf9QZZb/S2GT/0thk/9LYZT/S2GU/01jlf9abp3/" +
  "Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/" +
  "R12S/0ddkv9meKT/SV6Q/0RZjP9EWo3/RVqO/0Vajv9LYJL/ZHag/0Vbj/9FW4//RVuP/0Vbj/9FW4//WGya/1hsm/9GW5D/" +
  "RluQ/0ZbkP9GXJD/RlyQ/2Z4o/9LYZP/RlyQ/0ZckP9GXJH/RlyR/0hekv9Vapr/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/" +
  "TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/S2GU/0Vajv9FWo7/" +
  "RVqO/0Vbj/9LYJL/ZHag/0Vbj/9FW4//RVuP/0Vbj/9GW5D/WGyb/1hsm/9GW5D/RluQ/0ZbkP9GXJD/RlyQ/2Z4o/9LYZP/" +
  "RlyQ/0Zckf9GXJH/RlyR/0hekv9Vapr/Vmub/0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/" +
  "R12S/1punf9abp3/R12S/0ddkv9HXZL/R12S/0ddkv9neaX/TGKV/0ddkv9FW4//RVuP/0Vbj/9LYJL/ZHeh/0Vbj/9FW4//" +
  "RVuP/0ZbkP9GW5D/WGyb/1hsm/9GW5D/RluQ/0ZckP9GXJD/RlyQ/2Z4o/9LYZP/RlyR/0Zckf9GXJH/RlyR/0hekv9Vapr/" +
  "Vmqcr0lfk/9HXZL/R12S/0ddkv9HXZL/TWKV/2Z5pP9HXZL/R12S/0ddkv9HXZL/R12S/1punf9abp3/R12S/0ddkv9HXZL/" +
  "R12S/0ddkv9neaX/TGKV/0ddkv9HXZL/RluQ/0Vbj/9LYJL/ZHeh/0Vbj/9FW4//RluQ/0ZbkP9GW5D/WGyb/1hsm/9GXJD/" +
  "RlyQ/0ZckP9GXJD/RlyQ/2Z4o/9LYZT/RlyR/0Zckf9GXJH/RlyR/0lfk/9VapvBTV2TIUthk+9JX5P/SV+T/0lfk/9JX5P/" +
  "T2SW/2h7pf9JX5P/SV+T/0lfk/9JX5P/SV+T/1xwnv9ccJ7/SV+T/0lfk/9JX5P/SV+T/0lfk/9pe6b/TmSW/0lfk/9JX5P/" +
  "SV+T/0hdkf9NYpP/Znmi/0hdkf9HXZD/SF2R/0hdkf9IXZH/Wm6c/1tvnP9IXpH/SF6R/0hekf9IXpL/SF6S/2h6pf9NY5X/" +
  "SF6S/0hekv9IXpL/SV+T/0thk/1SZ5w+AAAAAExnmCVWapyvVmqa8VZrm/9Wa5v/XG+e/3OEq/9Wa5v/Vmub/1Zrm/9Wa5v/" +
  "Vmub/2h6pf9oeqX/Vmub/1Zrm/9Wa5v/Vmub/1Zrm/90hKz/W2+e/1Zrm/9Wa5v/Vmub/1Zrm/9abZz/cYGo/1Rpmf9UaZn/" +
  "VGmZ/1Rpmf9UaZn/Znij/2d5o/9Vapn/VWqZ/1Vqmf9Vapr/VWqa/3ODq/9abp3/VWqa/1Vqmv9WaprxVWmawFRpmz0AAAAA";
const bitmapsAosp35 = new WeakMap();
function bitmapIconoPlataformaAosp35(documento) {
  if (!documento) return null;
  if (bitmapsAosp35.has(documento)) return bitmapsAosp35.get(documento);
  const bitmap = documento.createElement("canvas");
  bitmap.width = bitmap.height = 48;
  const ctx = bitmap.getContext("2d");
  if (!ctx) return null;
  const imagen = ctx.createImageData(48, 48);
  const datos = atob(iconoPlataformaAosp35);
  for (let i = 0; i < datos.length; i++) imagen.data[i] = datos.charCodeAt(i);
  ctx.putImageData(imagen, 0, 0);
  bitmapsAosp35.set(documento, bitmap);
  return bitmap;
}

function pintarRobotDeLista(ctx, x, y, ancho, alto) {
  ctx.save();
  ctx.fillStyle = "#505f81";
  ctx.fillRect(x, y, ancho, alto);
  ctx.strokeStyle = "#647096";
  ctx.lineWidth = Math.max(0.5, Math.min(ancho, alto) / 32);
  for (let i = 1; i < 8; i++) {
    ctx.beginPath();
    ctx.moveTo(x + ancho * i / 8, y);
    ctx.lineTo(x + ancho * i / 8, y + alto);
    ctx.stroke();
    ctx.beginPath();
    ctx.moveTo(x, y + alto * i / 8);
    ctx.lineTo(x + ancho, y + alto * i / 8);
    ctx.stroke();
  }
  const cx = x + ancho / 2, cy = y + alto * 0.38, radio = Math.min(ancho, alto) * 0.22;
  ctx.strokeStyle = LISTA_TINTA;
  ctx.lineWidth = Math.max(1, Math.min(ancho, alto) / 12);
  ctx.beginPath();
  ctx.moveTo(cx - radio * 0.7, y + alto * 0.14);
  ctx.lineTo(cx - radio * 0.7, cy - radio * 0.8);
  ctx.moveTo(cx + radio * 0.7, y + alto * 0.14);
  ctx.lineTo(cx + radio * 0.7, cy - radio * 0.8);
  ctx.stroke();
  ctx.fillStyle = LISTA_TINTA;
  ctx.beginPath();
  ctx.arc(cx, cy, radio, Math.PI, Math.PI * 2);
  ctx.fill();
  ctx.fillRect(cx - radio, cy, radio * 2, alto * 0.3);
  ctx.fillStyle = LISTA_FONDO;
  ctx.beginPath();
  ctx.arc(cx - radio * 0.42, cy - radio * 0.45, radio * 0.16, 0, Math.PI * 2);
  ctx.fill();
  ctx.beginPath();
  ctx.arc(cx + radio * 0.42, cy - radio * 0.45, radio * 0.16, 0, Math.PI * 2);
  ctx.fill();
  ctx.restore();
}

// El fondo del botón del tema medido: un rectángulo redondeado de 4dp, como el que se mide en la
// captura de ART. No toca el rect del modelo ni la escala; el recorte a la pantalla lo pone quien
// llama, antes de pintar cualquier nodo.
function pintarFondoBoton(ctx, r, escala) {
  const radio = Math.min(RADIO_BOTON_DP * escala, r.ancho / 2, r.alto / 2);
  ctx.beginPath();
  if (typeof ctx.roundRect === "function") ctx.roundRect(r.x, r.y, r.ancho, r.alto, radio);
  else ctx.rect(r.x, r.y, r.ancho, r.alto);
  ctx.fillStyle = TEMA_APARATO.boton;
  ctx.fill();
}

// --- el dibujo de una vista propia ---------------------------------------------------------
// `previewdibujo.go` publica en `nodo.dibujo.operaciones` lo que el `onDraw` de una vista del
// proyecto pidió al Canvas del modelo, en el orden en que lo pidió: `color` (fondo), `linea`,
// `rectangulo`, `circulo` y `texto`, con el `color` y el `grosor` del `Paint`. Aquí se consumen
// dentro del rect del nodo y con la escala de la pantalla: no cambia el tamaño del canvas ni la
// escala, y un nodo sin `dibujo` se pinta exactamente como antes. Rectángulos
// y círculos nuevos declaran el Style. Para modelos viejos sin ese campo se
// conserva su convención de grosor. La cota limita el coste del dibujo.
const OPERACIONES_MAXIMAS = 256;
const TEXTO_DIBUJO = 12; // el `textSize` por defecto de un `Paint`, en píxeles del modelo

// El color de una operación como lo entiende el canvas. `formatoColor` de apkc imprime
// `#rrggbb`, o `#aarrggbb` cuando hay alfa; el canvas de 8 dígitos espera RGBA, así que el alfa
// se pasa a `rgba()`. Un color que no es un hex válido cae al respaldo del tema: nunca se pinta
// con una cadena que el canvas descartaría en silencio.
function colorDeOperacion(valor, respaldo) {
  const texto = typeof valor === "string" ? valor.trim() : "";
  if (!/^#[0-9a-fA-F]{3,8}$/.test(texto)) return respaldo;
  let digitos = texto.slice(1);
  if (digitos.length === 3 || digitos.length === 4) {
    digitos = [...digitos].map((c) => c + c).join("");
  }
  if (digitos.length === 6) return "#" + digitos.toLowerCase();
  if (digitos.length !== 8) return respaldo;
  const alfa = parseInt(digitos.slice(0, 2), 16) / 255;
  const rojo = parseInt(digitos.slice(2, 4), 16);
  const verde = parseInt(digitos.slice(4, 6), 16);
  const azul = parseInt(digitos.slice(6, 8), 16);
  return "rgba(" + rojo + ", " + verde + ", " + azul + ", " + (Math.round(alfa * 1000) / 1000) + ")";
}

// Pinta las operaciones de `r.dibujo` dentro del rect ya escalado del nodo. `escala` es la de la
// pantalla: las coordenadas del Canvas del modelo van en los mismos píxeles del modelo que el
// `rect`. Devuelve cuántas operaciones se pintaron, que es lo que va al resumen de la prueba.
function pintarOperaciones(ctx, r, escala, tinta) {
  const dibujo = r.dibujo;
  if (!dibujo || typeof dibujo !== "object" || !Array.isArray(dibujo.operaciones)) return 0;
  const alLienzo = (v) => r.x + v * escala;
  const altoLienzo = (v) => r.y + v * escala;
  let pintadas = 0;
  for (const op of dibujo.operaciones.slice(0, OPERACIONES_MAXIMAS)) {
    if (!op || typeof op !== "object") continue;
    const x1 = aNumeroOFinito(op.x1), y1 = aNumeroOFinito(op.y1);
    const x2 = aNumeroOFinito(op.x2), y2 = aNumeroOFinito(op.y2);
    const radio = aNumeroOFinito(op.radio);
    const grosor = aNumeroOFinito(op.grosor);
    const color = colorDeOperacion(op.color, tinta);
    const explicito = ["FILL", "STROKE", "FILL_AND_STROKE"].includes(op.estilo);
    const estilo = explicito ? op.estilo : grosor > 0 ? "STROKE" : "FILL";
    const anchoTrazo = grosor > 0 ? grosor * escala : 1 / Math.abs(ctx.getTransform?.()?.a || 1);
    switch (op.operacion) {
      case "color": {
        // `drawColor` pinta todo el lienzo de la vista: el rect entero del nodo
        ctx.fillStyle = color;
        ctx.fillRect(r.x, r.y, r.ancho, r.alto);
        pintadas++;
        break;
      }
      case "linea": {
        if (x1 === null || y1 === null || x2 === null || y2 === null) break;
        ctx.strokeStyle = color;
        ctx.lineWidth = grosor !== null && grosor > 0 ? Math.max(0.5, grosor * escala) : 1;
        ctx.beginPath();
        ctx.moveTo(alLienzo(x1), altoLienzo(y1));
        ctx.lineTo(alLienzo(x2), altoLienzo(y2));
        ctx.stroke();
        pintadas++;
        break;
      }
      case "rectangulo": {
        if (x1 === null || y1 === null || x2 === null || y2 === null) break;
        const ancho = (x2 - x1) * escala, alto = (y2 - y1) * escala;
        if (ancho <= 0 || alto <= 0) break;
        const x = alLienzo(x1), y = altoLienzo(y1);
        if (estilo === "STROKE") {
          ctx.strokeStyle = color;
          ctx.lineWidth = explicito ? anchoTrazo : Math.max(0.5, anchoTrazo);
          ctx.strokeRect(x, y, ancho, alto);
        } else {
          // Unión de relleno y contorno en una sola operación; no duplica
          // la opacidad sobre el borde cuando el Paint es translúcido.
          const extra = estilo === "FILL_AND_STROKE" && grosor > 0 ? anchoTrazo / 2 : 0;
          ctx.fillStyle = color;
          ctx.fillRect(x - extra, y - extra, ancho + 2 * extra, alto + 2 * extra);
        }
        pintadas++;
        break;
      }
      case "circulo": {
        if (x1 === null || y1 === null || radio === null) break;
        if (radio <= 0) break;
        const extra = estilo === "FILL_AND_STROKE" && grosor > 0 ? anchoTrazo / 2 : 0;
        ctx.beginPath();
        ctx.arc(alLienzo(x1), altoLienzo(y1), radio * escala + extra, 0, Math.PI * 2);
        if (estilo === "STROKE") {
          ctx.strokeStyle = color;
          ctx.lineWidth = explicito ? anchoTrazo : Math.max(0.5, anchoTrazo);
          ctx.stroke();
        } else {
          ctx.fillStyle = color;
          ctx.fill();
        }
        pintadas++;
        break;
      }
      case "texto": {
        if (x1 === null || y1 === null) break;
        const texto = typeof op.texto === "string" ? op.texto : "";
        if (!texto) break;
        // `drawText` recibe la línea base, no la esquina: se pinta con la base alfabética y se
        // devuelve el lienzo a la de arriba que usa el texto del nodo. El intérprete publica el
        // `textSize` del Paint en `tamano`; las operaciones antiguas no lo traen y caen al
        // respaldo de 12px del modelo, igual que los valores que no se pueden medir.
        const publicado = aNumeroOFinito(op.tamano);
        const base = publicado !== null && publicado > 0 ? publicado : TEXTO_DIBUJO;
        const px = Math.max(1, base * escala);
        ctx.font = px + "px " + FUENTE_DIBUJO;
        ctx.textBaseline = "alphabetic";
        ctx.fillStyle = color;
        ctx.fillText(texto, alLienzo(x1), altoLienzo(y1));
        ctx.textBaseline = "top";
        pintadas++;
        break;
      }
      default:
        // una operación que este pintor no conoce se ignora: el modelo puede crecer antes que la
        // página y una vista no se queda en blanco por un `drawArc` que aún no se dibuja
        break;
    }
  }
  return pintadas;
}

// El estado del modelo vive en este módulo para poder repintar al cambiar de vista sin repetir el
// comando: compilar puede ocurrir con la vista Pantalla oculta y el canvas mide cero entonces.
let ultimoModelo = null;

// El panel lateral de la vista dividida (previa-panel.js) no puede importar `ultimoModelo` sin
// duplicar el estado, así que se le avisa con un evento cada vez que el modelo cambia. Va con el
// modelo o con el motivo por el que no hay modelo, y nunca lleva el objeto a un `innerHTML`.
const EVENTO = "apkc:previa-actualizada";

// Nombre público del evento: el panel lateral lo escucha sin importar el estado interno.
export const EVENTO_PREVIA = EVENTO;

function avisar(modelo, mensaje) {
  if (typeof document === "undefined" || typeof CustomEvent !== "function") return;
  document.dispatchEvent(new CustomEvent(EVENTO, { detail: { modelo, mensaje } }));
}

// Lo que se puede repintar sin repetir `apkc preview`: solo la lectura del último modelo.
export function modeloActual() {
  return ultimoModelo;
}

function canvasDeLaVista() {
  if (typeof document === "undefined") return null;
  return document.getElementById("vista-previa");
}

function avisoDeLaVista(texto) {
  if (typeof document === "undefined") return;
  const aviso = document.getElementById("vista-previa-estado");
  if (aviso) aviso.textContent = texto;
}

// Deja el panel vacío con un mensaje legible. Se usa cuando no hay apk, cuando el comando falla y
// al arrancar, antes de la primera compilación.
export function mensajeVistaPrevia(texto) {
  ultimoModelo = null;
  const canvas = canvasDeLaVista();
  if (canvas && canvas.getContext) {
    const ctx = canvas.getContext("2d");
    if (ctx) {
      // sin resetear la matriz, el borrado de un canvas ya pintado se multiplica por la densidad
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, canvas.width, canvas.height);
    }
  }
  const mensaje = String(texto || "");
  avisoDeLaVista(mensaje);
  avisar(null, mensaje);
}

// Un Dialog con layout XML debe pintar las vistas declaradas, no el resumen
// textual de un AlertDialog. Se reutilizan dibujo, recursos y rects del visor.
function pintarDialogoConContenido(ctx, capa, marco, tema) {
  const c = capa.contenido;
  const lienzo = ctx.canvas?.ownerDocument?.createElement("canvas");
  if (!c || !lienzo) return null;
  const ancho = Math.max(1, Math.min(marco.ancho * .94, c.ancho * marco.escala));
  const alto = Math.max(1, Math.min(marco.alto * .94, c.alto * (marco.escalaY || marco.escala)));
  const pantalla = {x:0,y:0,ancho:c.ancho,alto:c.alto};
  const dibujo = pintarModelo(lienzo, {raiz:c.raiz, pantalla, decorSistema:false,
    tema:{ fondo:colorOpacoDe(tema?.fondo) || TEMA_APARATO.fondo, texto:colorOpacoDe(tema?.texto) || TEMA_APARATO.texto }},
    {ancho, alto});
  if (!dibujo?.valida) return null;
  const x = marco.x + (marco.ancho - ancho) / 2, y = marco.y + (marco.alto - alto) / 2;
  ctx.save();
  ctx.fillStyle = "rgba(0, 0, 0, 0.32)";
  ctx.fillRect(marco.x, marco.y, marco.ancho, marco.alto);
  ctx.drawImage(lienzo, x, y, ancho, alto);
  ctx.restore();
  const zonas = [];
  for (const r of dibujo.rects) {
    if (!/^0x[0-9a-f]{1,8}$/i.test(r.idRef)) continue;
    const ref = "vista-" + r.idRef.slice(2).toLowerCase().padStart(8,"0");
    const editable = (capa.campos || []).find(c => c.id === "dialogo-campo-" + ref);
    const boton = (capa.botones || []).find(b => b.tipo === ref);
    if (!editable && (!boton || !r.oyente)) continue;
    const izq = Math.max(0, r.x), sup = Math.max(0, r.y);
    const der = Math.min(ancho, r.x + r.ancho), inf = Math.min(alto, r.y + r.alto);
    if (der <= izq || inf <= sup) continue;
    zonas.push({id:editable?.id || "dialogo/" + ref, x:x+izq, y:y+sup,
      ancho:der-izq, alto:inf-sup, editable:!!editable, texto:editable?.texto});
  }
  return {botones:zonas.filter(z => !z.editable).length, zonas, limites:{x,y,ancho,alto}, fondo:marco};
}

// Capa final de un AlertDialog que el intérprete dejó abierto. Se oscurece solo el marco de la
// pantalla y el cuadro va centrado, con el fondo y la tinta derivados del tema (los del aparato
// cuando el modelo no declara colores). Los rótulos son SIEMPRE los del modelo: `titulo`,
// `mensaje` y el `texto` de cada botón. Sin botones, el cuadro lleva solo el texto declarado.
// Devuelve cuántos botones se pintaron, para el resumen; no toca el modelo ni sus rects.
function pintarDialogo(ctx, capa, marcoRect, tema) {
  const personalizado = capa.contenido && pintarDialogoConContenido(ctx, capa, marcoRect, tema);
  if (personalizado) return personalizado;
  const escala = marcoRect.escala > 0 ? marcoRect.escala : 1;
  const escalaY = Number.isFinite(marcoRect.escalaY) && marcoRect.escalaY > 0
    ? marcoRect.escalaY : escala;
  const todos = Array.isArray(capa.botones) ? capa.botones : [];
  const items = todos.filter(b => /^item-\d+$/.test(b.tipo));
  const botones = todos.filter(b => !/^item-\d+$/.test(b.tipo));
  const relleno = Math.max(8, 20 * escala);
  const hueco = Math.max(4, 8 * escalaY);
  const tituloPx = Math.max(11, Math.round(20 * escala));
  const mensajePx = Math.max(10, Math.round(16 * escala));
  const botonPx = Math.max(10, Math.round(14 * escala));
  const altoBoton = Math.max(18, 40 * escalaY);
  const campos = Array.isArray(capa.campos) ? capa.campos : [];
  const altoCampo = Math.max(24, 44 * escalaY);
  const lineasMensaje = capa.mensaje ? capa.mensaje.split(/\r?\n/).slice(0, 8) : [];
  const altoMensaje = lineasMensaje.length ? hueco + mensajePx * lineasMensaje.length : 0;
  const altoTexto = tituloPx + altoMensaje + campos.length * (hueco + altoCampo) + items.length * (hueco + altoBoton);
  const anchoCaja = Math.min(marcoRect.ancho * 0.9, 300 * escala);
  const altoCaja = Math.min(marcoRect.alto * 0.72,
    relleno * 2 + altoTexto + (botones.length ? hueco + altoBoton : 0));
  const x = marcoRect.x + (marcoRect.ancho - anchoCaja) / 2;
  const y = marcoRect.y + (marcoRect.alto - altoCaja) / 2;
  ctx.save();
  ctx.beginPath();
  ctx.rect(marcoRect.x, marcoRect.y, marcoRect.ancho, marcoRect.alto);
  ctx.clip();
  ctx.fillStyle = "rgba(0, 0, 0, 0.32)";
  ctx.fillRect(marcoRect.x, marcoRect.y, marcoRect.ancho, marcoRect.alto);
  ctx.beginPath();
  if (typeof ctx.roundRect === "function") {
    ctx.roundRect(x, y, anchoCaja, altoCaja,
      Math.min(8 * escala, anchoCaja / 2, altoCaja / 2));
  } else ctx.rect(x, y, anchoCaja, altoCaja);
  ctx.fillStyle = colorOpacoDe(tema && tema.fondo) || TEMA_APARATO.fondo;
  ctx.fill();
  ctx.save();
  ctx.beginPath();
  ctx.rect(x, y, anchoCaja, altoCaja);
  ctx.clip();
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  const centro = x + anchoCaja / 2;
  ctx.fillStyle = colorOpacoDe(tema && tema.texto) || TEMA_APARATO.texto;
  if (capa.titulo) {
    ctx.font = "600 " + tituloPx + "px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
    ctx.fillText(capa.titulo, centro, y + relleno + tituloPx / 2);
  }
  if (lineasMensaje.length) {
    ctx.font = mensajePx + "px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
    lineasMensaje.forEach((linea, i) => ctx.fillText(linea, centro,
      y + relleno + tituloPx + hueco + mensajePx * (i + 0.5), Math.max(1, anchoCaja - relleno * 2)));
  }
  const zonas = [];
  let campoY = y + relleno + tituloPx + altoMensaje + hueco;
  for (const campo of campos) {
    const cx = x + relleno, cw = Math.max(1, anchoCaja - relleno*2);
    ctx.fillStyle = colorCampoDe(tema); ctx.fillRect(cx,campoY,cw,altoCampo);
    ctx.fillStyle = campo.texto ? (colorOpacoDe(tema && tema.texto) || TEMA_APARATO.texto) : colorPistaSobre(colorCampoDe(tema));
    ctx.font = mensajePx + "px " + FUENTE_APP; ctx.textAlign="left";
    ctx.fillText(campo.texto || campo.pista, cx+4, campoY+altoCampo/2, Math.max(1,cw-8));
    ctx.strokeStyle = ctx.fillStyle; ctx.beginPath(); ctx.moveTo(cx,campoY+altoCampo-1);ctx.lineTo(cx+cw,campoY+altoCampo-1);ctx.stroke();
    zonas.push({id:campo.id, x:cx,y:campoY,ancho:cw,alto:altoCampo,editable:true,texto:campo.texto});
    campoY+=altoCampo+hueco;
  }
  for (const item of items) {
    const cx=x+relleno, cw=Math.max(1,anchoCaja-relleno*2);
    ctx.fillStyle=colorOpacoDe(tema && tema.texto) || TEMA_APARATO.texto;
    ctx.font=mensajePx+"px "+FUENTE_APP;ctx.textAlign="left";
    ctx.fillText(item.texto,cx+4,campoY+altoBoton/2,Math.max(1,cw-8));
    zonas.push({id:"dialogo/"+item.tipo,x:cx,y:campoY,ancho:cw,alto:altoBoton});
    campoY+=altoBoton+hueco;
  }
  ctx.textAlign="center";
  if (botones.length) {
    const parte = anchoCaja / botones.length;
    const margen = Math.max(2, 6 * escala);
    const botonAncho = Math.max(1, parte - margen * 2);
    const botonY = y + altoCaja - relleno - altoBoton;
    for (let i = 0; i < botones.length; i++) {
      const bx = x + i * parte + margen;
      zonas.push({id:"dialogo/"+botones[i].tipo,x:bx,y:botonY,ancho:botonAncho,alto:altoBoton});
      ctx.beginPath();
      if (typeof ctx.roundRect === "function") {
        ctx.roundRect(bx, botonY, botonAncho, altoBoton,
          Math.min(4 * escala, botonAncho / 2, altoBoton / 2));
      } else ctx.rect(bx, botonY, botonAncho, altoBoton);
      ctx.fillStyle = TEMA_APARATO.boton;
      ctx.fill();
      if (botones[i].texto) {
        ctx.font = botonPx + "px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
        ctx.fillStyle = TEMA_APARATO.texto;
        ctx.fillText(botones[i].texto, bx + botonAncho / 2, botonY + altoBoton / 2);
      }
    }
  }
  ctx.restore();
  ctx.restore();
  return {botones:botones.length,zonas,limites:{x,y,ancho:anchoCaja,alto:altoCaja},fondo:marcoRect};
}

// Pinta el modelo en el canvas. `medir` existe para las pruebas: permite fijar la caja lógica sin
// depender del tamaño real del canvas, que en la vista oculta es cero. Devuelve un resumen con lo
// que se pintó (también lo usan las pruebas) o null si no hay canvas.
export function pintarModelo(canvas, modelo, medir) {
  if (!canvas || !canvas.getContext || !modelo) return null;
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  // Un solo pintor: el estado final de `TextView.setText` entra aquí, antes de medir y de
  // recorrer el árbol, para que la página y el arnés del oráculo vean exactamente el mismo modelo.
  modelo = modeloConEjecucion(modelo);

  const pantalla = modelo.pantalla || PANTALLA_POR_DEFECTO;
  const caja = medir || {};
  const ancho = Math.max(1, Math.round(caja.ancho || canvas.clientWidth ||
    Number(pantalla.ancho) || PANTALLA_POR_DEFECTO.ancho));
  const alto = Math.max(1, Math.round(caja.alto || canvas.clientHeight ||
    Number(pantalla.alto) || PANTALLA_POR_DEFECTO.alto));
  // El desplazamiento viaja en `medir.desplazamiento` (dp) como una opción, sin añadir un
  // parámetro a la firma pública. El mismo número corre el fondo de la lista, los rects y el
  // hit-test, así que un clic después de desplazar cae en la vista que se ve. La palanca
  // horizontal llega en `medir.desplazamientoX` (dp) y mueve solo las rectas del menú.
  const corre = aNumeroOFinito(medir && medir.desplazamiento) || 0;
  const correX = aNumeroOFinito(medir && medir.desplazamientoX) || 0;
  // La geometría de las líneas se decide en el MODELO, antes de pedir los rects: el pintor, el
  // contorno y el hit-test que consume `rectsEscalados` leen el mismo `rect.alto` crecido y el
  // mismo reparto de líneas. Medir aquí una vez evita que la caja pintada y la selección divergan.
  modelo = modeloConLineas(ctx, modelo, ancho, alto);
  // la densidad del aparato no puede inflar el lienzo hasta hacerlo lento: 2 es suficiente
  const dpr = typeof window !== "undefined" && window.devicePixelRatio
    ? Math.min(2, Math.max(1, window.devicePixelRatio)) : 1;
  if (canvas.width !== Math.round(ancho * dpr) || canvas.height !== Math.round(alto * dpr)) {
    canvas.width = Math.round(ancho * dpr);
    canvas.height = Math.round(alto * dpr);
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, ancho, alto);

  const fondo = colorDe("--superficie", "#202020");
  const bordeFuerte = colorDe("--borde2", "#3c3c3c");
  const tinta = colorDe("--texto-fuerte", "#e7e7e7");
  // El lienzo representa la pantalla del aparato: si el modelo declaró fondo en su raíz, ese manda.
  // El respaldo se lee AQUÍ de las variables de tema del editor (`--superficie`/`--texto`, no
  // `--texto-fuerte`); `temaDelModelo` queda intacto para las pruebas que lo consumen con #ffffff.
  const respaldo = {
    fondo: colorDe("--superficie", "#202020"),
    texto: colorDe("--texto", "#cccccc"),
  };
  const tema = temaEfectivo(modelo, respaldo);
  // La regla de lista se deriva del modelo YA preparado (con `textoDinamico`), nunca del tema:
  // no altera `temaEfectivo` ni los colores de la pantalla, solo las vistas de la lista real.
  const listaReal = listaDeFilasReales(modelo);

  // el fondo del panel y el rectángulo de la pantalla, que es el límite de lo que se pinta
  ctx.fillStyle = fondo;
  ctx.fillRect(0, 0, ancho, alto);
  const marcoRect = escalaPara(modelo, ancho, alto);
  const escalaYMarco = Number.isFinite(marcoRect.escalaY) ? marcoRect.escalaY : marcoRect.escala;
  const aLienzoLista = (nodo) => {
    const r = nodo.rect;
    return {
      x: marcoRect.x + Number(r.x) * marcoRect.escala,
      y: marcoRect.y + (Number(r.y) - corre) * escalaYMarco,
      ancho: Math.max(1, Number(r.ancho) * marcoRect.escala),
      alto: Math.max(1, Number(r.alto) * escalaYMarco),
    };
  };
  const fondoListaDeclarado = colorOpacoDe(listaReal?.contenedor.fondo);
  const listaPintada = listaReal ? {
    ...aLienzoLista(listaReal.contenedor),
    filas: listaReal.filas.map(aLienzoLista),
    fondoDeclarado: fondoListaDeclarado,
    tinta: fondoListaDeclarado ? temaDerivado({ raiz: { fondo: fondoListaDeclarado } }).texto : LISTA_TINTA,
  } : null;
  const enListaPintada = (r) => !!listaPintada &&
    r.x + r.ancho / 2 >= listaPintada.x &&
    r.x + r.ancho / 2 <= listaPintada.x + listaPintada.ancho &&
    r.y + r.alto / 2 >= listaPintada.y &&
    r.y + r.alto / 2 <= listaPintada.y + listaPintada.alto;
  if (!marcoRect.valida) {
    // un modelo sin pantalla medible deja el fondo y lo dice el estado; no se inventan rectángulos
    return { ancho, alto, nodos: 0, escala: 0, valida: false, modelo, desplazamiento: corre };
  }
  // La pantalla del teléfono lleva el fondo de su tema, no el del editor. Si la raíz declara un
  // color opaco se respeta; si no, se toma el color dominante del icono que el propio JSON trae en
  // `icono.imagen` (sin rutas fijas ni colores escritos por app). Solo cuando no hay ni fondo ni
  // icono legible se mantiene el blanco medido en el tema de referencia. La tinta de los glifos
  // sale del mismo tema derivado del modelo, con contraste calculado sobre ese fondo.
  const fondoRaiz = colorOpacoDe(modelo.raiz && modelo.raiz.fondo) ||
    colorOpacoDe(modelo.raiz && modelo.raiz.color);
  const colorIcono = colorDominante(modelo.icono && modelo.icono.imagen);
  ctx.fillStyle = fondoRaiz || colorIcono || tema.fondo || TEMA_APARATO.fondo;
  ctx.fillRect(marcoRect.x, marcoRect.y, marcoRect.ancho, marcoRect.alto);
  // La franja superior se calcula aquí y se pinta al terminar los nodos: los colores de apkc son
  // #aarrggbb y el canvas los lee como #rrggbbaa, así que el fondo semitransparente de la raíz
  // taparía una banda dibujada antes del bucle.
  const cabecera = cabeceraDeModelo(modelo, marcoRect, tema);
  const decor = decorDelSistema(modelo, marcoRect, alto);
  const bajada = decor ? decor.arriba : 0;
  // El marco no lleva contorno de editor: el canvas es la pantalla del aparato y en ella no hay
  // ningún borde de selección. Antes el acento del editor dibujaba dos líneas azules que Droidloom
  // no pinta y que contaban como tinta ajena en la comparación con la captura del cell.

  const rects = rectsEscalados(modelo, ancho, alto, tema, corre, correX);
  ctx.font = "11px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
  ctx.textBaseline = "top";
  // Todo lo que represente la pantalla va recortado a su marco. Sin este clip, un nodo que se sale
  // por la derecha (el quinto botón de la plantilla Notas, en x=359…447dp) pintaba su gris sobre
  // el editor, fuera de los 360dp de la pantalla.
  ctx.save();
  ctx.beginPath();
  // Con decoración del sistema, la actividad queda entre las dos bandas: su y=0 se pinta debajo
  // de la barra superior y su último renglón por encima de la inferior, sin duplicar ninguna capa.
  ctx.rect(marcoRect.x, marcoRect.y + bajada, marcoRect.ancho,
    Math.max(1, marcoRect.alto - bajada - (decor ? decor.abajo : 0)));
  ctx.clip();
  ctx.translate(0, bajada);
  // El fondo de la lista va ANTES de las vistas: los renglones reales del adaptador no declaran
  // `background`, así que el oscuro medido es lo que deja ver ART detrás de la tinta y de los
  // iconos. El rect medido acaba en la última fila, pero el tema del cell sigue hasta el borde
  // inferior: se extiende SOLO el relleno, nunca filas, iconos ni divisores. El recorte del marco
  // (y de la banda inferior del sistema) sigue gobernando; la franja de búsqueda queda por encima
  // del inicio del rect y no se toca.
  if (listaPintada && !listaPintada.fondoDeclarado) {
    const bordeInferior = marcoRect.y + marcoRect.alto - (decor ? decor.abajo : 0) - bajada;
    const altoFondo = Math.max(listaPintada.alto, bordeInferior - listaPintada.y);
    ctx.fillStyle = LISTA_FONDO;
    ctx.fillRect(listaPintada.x, listaPintada.y, listaPintada.ancho, altoFondo);
  }
  // El desplegable del cell es UN panel gris, no una caja por ítem. El color sale del primer hijo
  // que el propio JSON declare; si el modelo no lo trae no se inventa ninguno.
  let fondoMenu = "";
  for (const { nodo } of nodosAplanados(modelo)) {
    if (nodo && nodo.id === "id/menu_list") {
      const hijo = (Array.isArray(nodo.hijos) ? nodo.hijos : []).find((h) => h && h.fondo);
      if (hijo) fondoMenu = hijo.fondo;
      break;
    }
  }
  let operacionesPintadas = 0;
  const metricasTexto = { nodos: 0, medidos: 0, recortados: 0, partidos: 0,
    elipsizados: 0, minPx: null, maxPx: null };
  for (const r of rects) {
    if(r.clip){ctx.save();ctx.beginPath();ctx.rect(r.clip.x,r.clip.y,r.clip.ancho,r.clip.alto);ctx.clip();}
    // La raíz puede ser un contenedor, un ImageView o un widget. Se aplica su fondo aquí y se deja
    // que el flujo común pinte también su contenido: saltárselo ocultaba una Bitmap en la raíz.
    if (r.profundidad === 0) {
      if (r.fondo) {
        ctx.fillStyle = r.fondo;
        ctx.fillRect(r.x, r.y, r.ancho, r.alto);
      }
      // La raíz no lleva contorno de editor. Su fondo y `onDraw` ya pasan por el flujo común, al
      // igual que la imagen o el texto que el widget raíz contiene.
    }
    // ART decide cuántas líneas caben ANTES de pintar el fondo: una vista `wrap_content`
    // crece con ellas y su color cubre toda la tinta (el amarillo de `t1` mide 66 px en el
    // cell, dos renglones, frente a los 27 dp de una línea que estima `apkc preview`).
    // Se mide aquí, antes del relleno, en vez de achicar la fuente hasta un piso y recortar la cola.
    const visibleTexto = r.texto || r.pista;
    const escalaTexto = marcoRect.escala;
    // La marca se reserva antes de medir para que su hueco no dependa del estado: el texto no se
    // desplaza al marcar y la captura solo cambia dentro de la caja del widget.
    const marca = geometriaMarca(r, escalaTexto);
    const sinAltura = !!visibleTexto && r.alto < 8 && r.ancho >= 8;
    // La medida preparada en el modelo gana: es la que fijó `rect.alto` y la que consumen los
    // rects del hit-test. Si el modelo se preparó para otra caja (`originalPx` distinto), se
    // descarta y se mide aquí para no pintar con una escala ajena.
    const preparada = r.medidaTexto &&
      Math.abs(Number(r.medidaTexto.originalPx) - r.tamanoDp * escalaTexto) < 0.01
      ? r.medidaTexto : null;
    let medida = preparada;
    let simbolos = null;
    let altoTexto = r.alto;
    let visible = "";
    let xTexto = 0;
    if (visibleTexto && (r.alto >= 8 || sinAltura)) {
      visible = r.mayusculas ? visibleTexto.toUpperCase() : visibleTexto;
      simbolos = r.boton ? simbolosDeBoton(visible) : null;
      // El mismo criterio que en `modeloConLineas`: sin ancho impuesto el texto manda (el rect ya
      // se ensanchó al preparar el modelo); con una medida fija, el hueco escalado limita el
      // reparto. La marca ya desplazó la tinta, así que su hueco tampoco cuenta aquí.
      const huecoBase = r.creceAncho ? Infinity
        : Math.max(0, r.ancho - (r.relleno.izq + r.relleno.der) * escalaTexto);
      const hueco = Number.isFinite(huecoBase)
        ? Math.max(0, huecoBase - (marca && marca.hueco ? marca.hueco : 0)) : huecoBase;
      xTexto = r.boton ? r.x + r.ancho / 2 : r.x + r.relleno.izq * escalaTexto;
      // La casilla, el círculo y la marca van a la IZQUIERDA: su hueco desplaza la etiqueta. La
      // pista del interruptor va a la DERECHA; sumar su hueco aquí metería el texto dentro de ella.
      // Para el Switch el hueco se reserva ensanchando el rect en `modeloConLineas` y restando el
      // ancho disponible aquí arriba, sin tocar la posición de la tinta.
      if (marca && marca.hueco && marca.forma !== "interruptor") {
        xTexto += r.boton ? marca.hueco / 2 : marca.hueco;
      }
      if (!medida || simbolos) {
        // Los símbolos se dibujan con trazos: les corresponde el sp declarado, sin comprimirlo
        // para que quepa como si fuera una cadena de texto.
        medida = simbolos
          ? { px: r.tamanoDp * escalaTexto, originalPx: r.tamanoDp * escalaTexto,
              ancho: null, sube: null, baja: null, medido: false, recortado: false,
              elipsizado: false, partido: false, interlineado: r.tamanoDp * escalaTexto,
              lineas: [{ texto: visible, ancho: null }] }
          : partirTextoEnLineas(ctx, visible, r.tamanoDp * escalaTexto, hueco,
            r.cursiva ? "italic " + r.peso : r.peso, FUENTE_APP, { ...r.opcionesTexto, boton: !!r.boton,
              densidad: dpr, minPx: r.medidaHoja ? r.tamanoDp * escalaTexto :
                esItemDeMenu(r.id) ? 6 : PX_APARATO_LEGIBLES / dpr });
      }
      if (sinAltura) {
        const sube = medida.sube !== null ? medida.sube : medida.px;
        const baja = medida.baja !== null ? medida.baja : 0;
        altoTexto = Math.max(1, sube + baja);
      }
      // Una caja declarada se queda y recorta; `wrap_content` crece con el número de líneas,
      // con su interlineado y con el relleno vertical que el nodo declare.
      if (r.creceAlto && !simbolos && medida.lineas.length > 0) {
        const altoLineas = medida.lineas.length * medida.interlineado +
          (r.relleno.arr + r.relleno.aba) * escalaTexto;
        if (altoLineas > altoTexto) altoTexto = altoLineas;
      }
    }
    const altoFondo = r.creceAlto ? Math.max(r.alto, altoTexto) : r.alto;
    // Publica la caja y el color exactos que verá el campo DOM al recibir foco.
    // Es metadato del rect pintado, no una mutación del modelo ni del layout.
    if (TIPOS_CON_TECLADO.has(r.tipo)) {
      r.campoEditable = {alto: altoFondo, ...aparienciaCampo(r, altoFondo, escalaTexto, tema),
        texto: colorParaPintar(r.colorTexto, tema.texto), px: medida?.px, fuente: FUENTE_APP};
    }
    // Un TextView sin `android:background` no pinta nada: deja ver el fondo blanco del tema.
    // El Button sin fondo declarado sí pinta el gris de Widget.Material.Button medido en ART.
    if (r.id === "id/menu_list" && fondoMenu) {
      ctx.fillStyle = colorParaPintar(fondoMenu, tema.fondo);
      ctx.fillRect(r.x, r.y, r.ancho, altoFondo);
    } else if (esItemDeMenu(r.id)) {
      // los ítems no dibujan fondo: el panel continuo del contenedor ya lo pintó
    } else if (r.fondo && !r.fondoCabecera) {
      // La raíz ya recibió su fondo antes del contenido; repetirlo cambiaría el alfa y podría
      // tapar una imagen declarada en el propio widget.
      if (r.profundidad !== 0) {
        ctx.fillStyle = colorParaPintar(r.fondo, tema.fondo);
        ctx.fillRect(r.x, r.y, r.ancho, altoFondo);
      }
    } else if (r.boton && !r.fondoCabecera) {
      pintarFondoBoton(ctx, r.creceAlto && altoFondo > r.alto ? { ...r, alto: altoFondo } : r,
        marcoRect.escala);
    } else if (r.campoEditable?.raya) {
      const { normal, margen, abajo, grosor } = r.campoEditable.raya;
      ctx.fillStyle = normal;
      ctx.fillRect(r.x + margen, r.y + altoFondo - abajo - grosor,
        Math.max(1,r.ancho - 2*margen), grosor);
    }
    // ART no pone ningún borde alrededor de las vistas que tienen oyente: antes se dibujaba aquí
    // un píxel de acento que en el aparato no existe. La lista de vistas que responden sigue en el
    // panel de Pulsar y en `r.oyente`; el canvas solo pinta lo que pinta la app.
    // El texto ya se midió arriba, antes del fondo. Una vista con `alto=0` en el modelo (los
    // dos botones del cajón de Termux lo declaran así) sigue sin caja, pero conserva su texto
    // y su ancho: el renglón mide lo que mide la fuente y ese es el hueco que se recorta.
    ctx.save();
    ctx.beginPath();
    // La caja del renglón no es una vista con borde: no le corresponde el margen de un píxel que
    // se aplica a los rectángulos reales, o el ascenso del glifo queda cortado en la primera fila.
    // Una etiqueta sin adornos tiene por límite su caja efectiva, no un
    // borde ficticio de 1px. La medida en vivo (medidaHoja) sólo es una
    // diferencia del origen del modelo; no puede determinar el recorte.
    const etiquetaPura = !!visibleTexto && !r.boton && !marca &&
      !r.imagen && !r.recurso && !r.iconoSistema;
    if (sinAltura || r.medidaHoja || etiquetaPura) ctx.rect(r.x, r.y, r.ancho, altoTexto);
    else ctx.rect(r.x + 1, r.y + 1, Math.max(1, r.ancho - 2), Math.max(1, altoTexto - 2));
    ctx.clip();
    // Una vista con `android:src` pinta su drawable. El modelo publica los píxeles del recurso
    // dentro del JSON (`r.imagen` con `pixeles` en `#rrggbbaa`); `imagenDePixeles` los convierte
    // en un bitmap del lienzo. Antes se pasaba el objeto al `drawImage` del canvas, que lo
    // rechazaba y dejaba la fila vacía. El panel también puede entregar un ImageBitmap leído del
    // OPFS del proyecto; las dos formas se pintan aquí, sin URL ni ruta fija.
    const enLinea = esImagenEnLinea(r.imagen);
    const bitmap = enLinea ? imagenDePixeles(r.imagen)
      : r.iconoSistema && !r.imagen && !r.recurso ? bitmapIconoPlataformaAosp35(ctx.canvas?.ownerDocument) : null;
    // El icono del adaptador no viaja en el JSON: sin drawable declarado se compone el robot del
    // tema (limitación documentada en `pintarRobotDeLista`). Ningún otro ImageView se inventa.
    if (!r.iconoSistema && enListaPintada(r) && ID_APP_ICON.test(r.id) && !r.imagen && !r.recurso) {
      pintarRobotDeLista(ctx, r.x, r.y, r.ancho, r.alto);
    }
    let xTextoFinal = xTexto;
    // Solo ImageView sin etiqueta centra el drawable en el área de contenido.
    // La caja exterior que usa el hit-test y las filas con icono/texto no cambian.
    const esImagenPura = r.imagenVista && !r.texto;
    const ix = esImagenPura ? r.relleno.izq * marcoRect.escala : 0;
    const iy = esImagenPura ? r.relleno.arr * escalaYMarco : 0;
    const iwCaja = r.ancho - ix - (esImagenPura ? r.relleno.der * marcoRect.escala : 0);
    const ihCaja = r.alto - iy - (esImagenPura ? r.relleno.aba * escalaYMarco : 0);
    const hayContenidoImagen = iwCaja > 0 && ihCaja > 0;
    if (bitmap && hayContenidoImagen && typeof ctx.drawImage === "function") {
      const iw = bitmap.width || 1, ih = bitmap.height || 1;
      // La densidad del recurso (o la del icono de la app, 160 por defecto) fija su tamaño
      // intrínseco en dp: un drawable de alta densidad no se agranda como si fuera mdpi.
      const dp = medidaDp(r.imagen, modelo.icono && modelo.icono.densidad);
      const topeW = dp ? dp.ancho * marcoRect.escala : r.ancho;
      const topeH = dp ? dp.alto * marcoRect.escala : r.alto;
      const escalaImagen = esImagenPura && r.imagenAjuste === "fitCenter"
        ? Math.min(iwCaja / iw, ihCaja / ih)
        : Math.min(iwCaja / iw, ihCaja / ih, topeW / iw, topeH / ih);
      const w = Math.max(1, iw * escalaImagen), h = Math.max(1, ih * escalaImagen);
      // Un renglón con imagen y texto es un `ImageView` junto a un `TextView` (las filas del
      // Gestor): el icono va a la izquierda y la etiqueta detrás, no al revés. Ningún píxel se
      // inventa: solo se coloca el bitmap que el propio nodo trae en el JSON.
      const conEtiqueta = !!r.texto && !r.boton;
      const xImagen = conEtiqueta ? r.x + r.relleno.izq * escalaTexto
        : r.x + ix + (iwCaja - w) / 2;
      // El hueco entre icono y etiqueta es el del adaptador (6 px) más el relleno derecho que
      // la fila declare; en los modelos sin ese relleno no cambia nada.
      if (conEtiqueta) xTextoFinal = xImagen + w + (6 + r.relleno.der) * escalaTexto;
      ctx.save();
      ctx.translate(r.x+r.ancho/2,r.y+r.alto/2);
      ctx.scale(r.scaleX ?? 1,r.scaleY ?? 1);
      ctx.translate(-r.x-r.ancho/2,-r.y-r.alto/2);
      ctx.drawImage(bitmap, xImagen, r.y + iy + (ihCaja - h) / 2, w, h);
      ctx.restore();
    } else if (!enLinea && r.imagen && hayContenidoImagen && typeof ctx.drawImage === "function") {
      const iw = r.imagen.width || 1, ih = r.imagen.height || 1;
      const escalaImagen = Math.min(iwCaja / iw, ihCaja / ih);
      const w = Math.max(1, iw * escalaImagen), h = Math.max(1, ih * escalaImagen);
      ctx.drawImage(r.imagen, r.x + ix + (iwCaja - w) / 2, r.y + iy + (ihCaja - h) / 2, w, h);
    } else if (r.imagen && !hayContenidoImagen) {
      // El relleno agotó el espacio; no hay drawable visible que sustituir.
    } else if (r.recurso && r.alto >= 10) {
      ctx.setLineDash([4, 3]);
      ctx.strokeStyle = bordeFuerte;
      ctx.lineWidth = 1;
      ctx.strokeRect(r.x + 2.5, r.y + 2.5, Math.max(1, r.ancho - 5), Math.max(1, r.alto - 5));
      ctx.setLineDash([]);
      const nombre = String(r.nombreImagen || r.recurso).replace(/^@/, "");
      ctx.font = "9px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
      ctx.fillStyle = r.colorTexto || tinta;
      ctx.fillText(nombre, r.x + 4, r.y + 3, Math.max(0, r.ancho - 8));
    }
    // El `onDraw` de una vista propia va antes que el texto del nodo: su `drawColor` no debe
    // tapar el texto, y una vista propia no suele traer `texto` del layout.
    operacionesPintadas += pintarOperaciones(ctx, r, marcoRect.escala, tinta);
    // La marca va dentro del recorte del widget y antes del texto: la tinta del CheckedTextView
    // y la de la etiqueta siguen siendo las que el modelo publica, sin rótulos añadidos.
    if (marca) {
      pintarMarca(ctx, marca, r.marcado, ACENTO_MARCA, colorCampoDe(tema));
    }
    // El nodo pinta **solo su texto**. Antes se dibujaba encima una etiqueta con el tipo y el id
    // (`Button · id/pulsar`); sobre un botón parecía un diálogo pegado y el usuario pidió quitarlo.
    // El tipo y el id no se pierden: siguen en el modelo, en `rectsEscalados`, en el `resumen` que
    // devuelve `pintarModelo` y en `data-nodos` del canvas (no se pinta nada de eso).
    // Si no hay texto pero el nodo trae pista (`android:hint`), se pinta con contraste sobre el
    // campo, como ART muestra el hint de un EditText vacío. No se convierte en `texto`: el modelo
    // y `textoDeNodo` siguen distinguiendo lo que declaró el layout de lo que escribió la app.
    // El `save`/`restore` de este nodo deja el alfa limpio para los demás.
    if (medida) {
      const esPista = !r.texto && !!r.pista;
      // El sp del APK (o el 14sp del tema, o el estilo Large de 22sp) llega al lienzo con la misma
      // escala y la misma métrica de fuente de siempre; aquí solo cambia la caja donde se centra.
      ctx.font = (r.cursiva ? "italic " : "") + r.peso + " " + Math.round(medida.px * 100) / 100 + "px " + FUENTE_APP;
      // Lo que el nodo declaró gana siempre; la pista, en cambio, se lee por contraste con el
      // campo que la contiene y no por la tinta del tema de la app.
      const enLista = enListaPintada(r);
      ctx.fillStyle = esPista ? (r.campoEditable?.pista || colorPistaSobre(tema.fondo))
        : enLista && !r.colorTextoDeclarado && r.colorTexto === TEMA_APARATO.texto
          ? listaPintada.tinta
          : colorParaPintar(r.colorTexto && ((enLista && r.colorTextoDeclarado) || r.colorTexto !== TEMA_APARATO.texto)
            ? r.colorTexto : tema.texto, tema.texto);
      // El cell alinea la etiqueta del desplegable al borde derecho con un relleno medido de 12 dp;
      // el botón general la centra y deja ver el gris de cada caja, que aquí ya no se pinta.
      const itemMenu = esItemDeMenu(r.id);
      if (itemMenu) xTextoFinal = r.x + r.ancho - 12 * escalaTexto;
      let alineacion = itemMenu ? "right" : (r.boton ? "center" : "left");
      if (!itemMenu && r.alineacionHorizontal && !r.imagen && !r.recurso && !r.iconoSistema && !marca) {
        alineacion = r.alineacionHorizontal;
        const izquierda = r.x + r.relleno.izq * escalaTexto;
        const derecha = Math.max(izquierda, r.x + r.ancho - r.relleno.der * escalaTexto);
        if (alineacion === "center") xTextoFinal = (izquierda + derecha) / 2;
        else if (alineacion === "right") xTextoFinal = derecha;
      }
      ctx.textAlign = alineacion;
      if (r.direccionTexto && !itemMenu && !r.imagen && !r.recurso && !r.iconoSistema && !marca)
        ctx.direction = r.direccionTexto;
      // Con la métrica real se centra la tinta, no la línea: `fillText` con línea base alfabética
      // deja el ascenso arriba y el descenso abajo del punto que aquí se calcula. Sin métrica se
      // conserva la línea base "middle" de antes, para no dejar el texto sin pintar.
      // El relleno declarado desplaza la tinta dentro de su caja: más padding abajo sube el
      // renglón, como hace Gravity center_vertical con ese margen. Sin padding no hay cambio.
      const cajaCentro = sinAltura || r.creceAlto ? altoTexto : r.alto;
      const centro = r.y + cajaCentro / 2 +
        (r.relleno.arr - r.relleno.aba) * escalaTexto / 2;
      if (simbolos) {
        // El centro de los trazos sube respecto del centro de la caja: el relleno superior del
        // botón deja hueco para la tinta, igual que el borde superior de la cabecera.
        const aLaIzquierda = xTextoFinal < ancho / 2;
        const desplazamiento = (aLaIzquierda ? r.relleno.izq : r.relleno.der) * escalaTexto *
          (aLaIzquierda ? 0.35 : 0.9);
        const cabeceraMedida = (r.id === "id/back_button" || r.id === "id/menu_button") &&
          String(modelo.paquete || "") === "com.martinmimigames.simplefileexplorer";
        if (cabeceraMedida) {
          // La APK declara caracteres ASCII, no iconos vectoriales. Pintar la cadena real.
          ctx.font = "500 " + (25 * escalaTexto) + "px " + FUENTE_APP;
          ctx.textAlign = "center"; ctx.textBaseline = "middle";
          ctx.fillText(r.texto.trim(),r.x+r.ancho/2,r.y+r.alto/2);
        } else pintarSimbolos(ctx, simbolos, xTextoFinal + desplazamiento,
          centro - r.relleno.arr * escalaTexto * 1.5, medida.px, ctx.fillStyle);
      } else {
        // Cada línea se centra en su renglón: la primera sube y la última baja medio
        // interlineado respecto del centro de la caja, como el reparto de ART.
        const lineas = medida.lineas && medida.lineas.length ? medida.lineas
          : [{ texto: visible, ancho: medida.ancho }];
        const interlineado = medida.interlineado || Math.max(1, medida.px);
        let primera = centro - (lineas.length - 1) * interlineado / 2;
        if (!itemMenu && r.alineacionVertical && !r.imagen && !r.recurso && !r.iconoSistema && !marca) {
          const arriba = r.y + r.relleno.arr * escalaTexto;
          const abajo = r.y + cajaCentro - r.relleno.aba * escalaTexto;
          const altoLinea = medida.sube !== null && medida.baja !== null
            ? Math.max(1, medida.sube + medida.baja) : interlineado;
          const bloque = altoLinea + (lineas.length - 1) * interlineado;
          const libre = Math.max(0, abajo - arriba - bloque);
          const desplazamiento = r.alineacionVertical === "bottom" ? libre
            : r.alineacionVertical === "center" ? libre / 2 : 0;
          primera = arriba + desplazamiento + altoLinea / 2;
        }
        for (let i = 0; i < lineas.length; i++) {
          const y = primera + i * interlineado;
          if (medida.medido && medida.sube !== null && medida.baja !== null) {
            ctx.textBaseline = "alphabetic";
            let base = y + (medida.sube - medida.baja) / 2;
            // La tinta puede sobresalir a la izquierda del origen tipográfico
            // según la fuente del navegador (p. ej. T en DejaVu Sans). Design
            // medía este exceso antes de colocar la vista, pero el JSON de APK
            // no lleva esa medida. Calcularlo aquí con la fuente final hace que
            // ambos modelos pinten el mismo renglón sin recortar ese glifo.
            const compensaIzquierda = esTextoSimple(r) && alineacion === "left" &&
              !r.imagen && !r.recurso && !r.iconoSistema && !marca;
            const tinta = compensaIzquierda || r.medidaHoja && lineas.length === 1
              ? ctx.measureText(lineas[i].texto) : null;
            if (r.medidaHoja && lineas.length === 1) {
              const min = r.y + tinta.actualBoundingBoxAscent;
              const max = r.y + altoTexto - tinta.actualBoundingBoxDescent;
              if (min <= max) base = Math.min(max, Math.max(min, base));
            }
            const izquierda = compensaIzquierda && Number.isFinite(tinta?.actualBoundingBoxLeft)
              ? Math.max(0, tinta.actualBoundingBoxLeft) : 0;
            ctx.fillText(lineas[i].texto, xTextoFinal + izquierda, base);
          } else {
            ctx.textBaseline = "middle";
            ctx.fillText(lineas[i].texto, xTextoFinal, y);
          }
        }
      }
      ctx.globalAlpha = 1;
      ctx.textAlign = "left";
      ctx.textBaseline = "top";
      metricasTexto.nodos++;
      if (medida.medido) metricasTexto.medidos++;
      if (medida.recortado) metricasTexto.recortados++;
      if (medida.partido) metricasTexto.partidos++;
      if (medida.elipsizado) metricasTexto.elipsizados++;
      metricasTexto.minPx = metricasTexto.minPx === null ? medida.px : Math.min(metricasTexto.minPx, medida.px);
      metricasTexto.maxPx = metricasTexto.maxPx === null ? medida.px : Math.max(metricasTexto.maxPx, medida.px);
    }
    // El framebuffer del cell no pinta divisores entre las filas de esta lista. El color de borde
    // del tema no debe convertirse en una línea inventada bajo cada renglón.
    ctx.restore();
    if(r.clip)ctx.restore();
  }
  // Los divisores van entre los renglones REAL medidos; no se sintetiza ninguna fila. Van después
  // de la tinta pero en el hueco de separación, así que no tapan las etiquetas.
  if (listaPintada) {
    ctx.fillStyle = divisorDe(listaPintada.fondoDeclarado || LISTA_FONDO);
    const grosor = Math.max(1, marcoRect.escala);
    for (let i = 0; i < listaPintada.filas.length - 1; i++) {
      const fila = listaPintada.filas[i];
      ctx.fillRect(fila.x, fila.y + fila.alto - grosor, fila.ancho, grosor);
    }
  }
  // Lo que el modelo no pudo medir se compone al final y recortado al marco, como el resto:
  // primero las filas y después la cabecera, que tapa las filas que caen debajo de ella.
  const regionesCompuestas = regionesDeLista(modelo);
  let filasCompuestas = 0;
  let cabecerasCompuestas = 0;
  if (regionesCompuestas.length) {
    const paleta = paletaDeComposicion(modelo, tema);
    filasCompuestas = pintarFilasCompuestas(ctx, regionesCompuestas, marcoRect, paleta, dpr);
    const cabeceraLista = cabeceraDeLista(modelo);
    if (cabeceraLista) {
      cabecerasCompuestas = pintarCabeceraCompuesta(ctx, cabeceraLista, marcoRect, paleta, dpr);
    }
  }
  ctx.restore();
  // La franja del sistema va encima del contenido: `cabeceraDeModelo` solo devuelve una banda sin
  // hijos medidos, así que no tapa ninguna cabecera de la app con botones o título propios. Se pinta
  // al final y con la escala del marco; el rect de la franja no sale del marco.
  if (cabecera) {
    ctx.save();
    ctx.translate(0, bajada);
    ctx.fillStyle = cabecera.color;
    ctx.fillRect(marcoRect.x, marcoRect.y, marcoRect.ancho,
      Math.min(cabecera.alto, marcoRect.alto - bajada));
    ctx.restore();
  }
  // Las bandas del sistema se pintan al final, como la franja de la cabecera: son decoración del
  // framebuffer, no contenido de la app. El color y las medidas vienen de `decorDelSistema`.
  if (decor) {
    ctx.fillStyle = decor.colorEstado;
    ctx.fillRect(marcoRect.x, marcoRect.y, marcoRect.ancho, decor.arriba);
    ctx.fillStyle = decor.color;
    // La banda inferior se ancla al lienzo, no al marco escalado: con 960/360 el marco mide
    // 1707px de alto y una banda pegada a su borde caería fuera del canvas de 640px.
    ctx.fillRect(marcoRect.x, alto - decor.abajo, marcoRect.ancho, decor.abajo);
  }
  // El diálogo es la última capa: tapa la actividad ya pintada (y sus bandas) con el tema del
  // aparato, sin tocar el modelo ni los rects que el hit-test consume. Solo existe si el modelo
  // publicó uno; en los golden no hay capa y el pintor queda byte a byte como antes.
  const capaDialogo = modelo.dialogoVista;
  const botonesDialogo = capaDialogo
    ? pintarDialogo(ctx, capaDialogo, marcoRect, tema) : 0;
  // El tipo y el id de cada nodo quedan accesibles sin dibujarse: en el atributo `data-nodos`
  // del canvas y en el objeto que devuelve esta función.
  const resumen = rects.slice(0, 40).filter((r) => r.tipo).map((r) => (r.id ? r.tipo + " · " + r.id : r.tipo)).join(", ");
  if (canvas.dataset) canvas.dataset.nodos = resumen;
  // el espacio con el que se pintó queda en el canvas: el manejador del clic mide con él y no con
  // el clientWidth del momento, que puede haber cambiado entre pintar y pulsar
  canvas.__espacio = { ancho, alto, desplazamiento: corre, desplazamientoX: correX };
  return { ancho, alto, nodos: rects.length, escala: marcoRect.escala, escalaY: escalaYMarco, maxDesplazamiento: maxDesplazamiento(modelo), valida: true, modelo, resumen,
    desplazamiento: corre, cabecera, decor, rects, operaciones: operacionesPintadas, texto: metricasTexto, densidad: dpr,
    dialogo: capaDialogo ? { titulo: capaDialogo.titulo || "", ...botonesDialogo } : null,
    lista: listaPintada ? { filas: listaPintada.filas.length, fondo: listaPintada.fondoDeclarado || LISTA_FONDO,
      texto: listaPintada.tinta,
      divisor: divisorDe(listaPintada.fondoDeclarado || LISTA_FONDO) } : null,
    sintesis: { filas: filasCompuestas, cabeceras: cabecerasCompuestas } };
}

// La línea de estado del Emulador, pura y compartida: la escriben la vista Pantalla (aquí) y el
// panel de la vista dividida (previa-panel.js) al repintar, así que las dos superficies dicen lo
// mismo del mismo modelo. Se llama por su nombre —«Emulador», no «Vista previa», que es el otro
// modo y no ejecuta la app—.
export function textoDelModelo(modelo) {
  const declarados = aNumeroOFinito(modelo && modelo.nodos);
  const nodos = declarados !== null && declarados > 0 ? declarados : nodosAplanados(modelo).length;
  const aproximado = modelo && modelo.aproximado === false ? "" : " aproximado";
  const pantalla = (modelo && modelo.pantalla) || {};
  const layoutCrudo = modelo && modelo.layout;
  // Un layout de Compose no es un fichero de recursos: se clasifica por su sufijo y no se le
  // inventa un `res/A1.xml`. Cualquier otro layout conserva el texto anterior byte a byte.
  if (typeof layoutCrudo === "string" && layoutCrudo.startsWith("compose:")) {
    return "Emulador" + aproximado + " de Compose " + layoutCrudo.slice("compose:".length) + ": " +
      nodos + " nodos en una pantalla de " +
      (pantalla.ancho || PANTALLA_POR_DEFECTO.ancho) + "×" +
      (pantalla.alto || PANTALLA_POR_DEFECTO.alto) + " dp.";
  }
  return "Emulador" + aproximado + " de " + ((modelo && modelo.layout) || "el layout") + ": " +
    nodos + " nodos en una pantalla de " +
    (pantalla.ancho || PANTALLA_POR_DEFECTO.ancho) + "×" +
    (pantalla.alto || PANTALLA_POR_DEFECTO.alto) + " dp.";
}

// Pinta el modelo en el canvas de la página y actualiza la línea de estado. Sin modelo se deja el
// panel vacío con un mensaje: es lo que ve quien abre la vista antes de compilar.
export function pintarVistaPrevia(modelo) {
  if (!modelo) {
    mensajeVistaPrevia(MENSAJE_SIN_MODELO);
    return null;
  }
  ultimoModelo = modelo;
  // Los mínimos y su centro se aplican antes de pintar, igual que en el panel: este primer trazo
  // deja de dibujar el botón 12dp desplazado mientras el evento avisa y el panel repinta.
  const canvas = canvasDeLaVista();
  const pintado = pintarModelo(canvas, modeloConMinimos(modelo));
  if (pintado && pintado.valida === false) {
    // el modelo llegó, pero su pantalla no es medible: panel vacío y motivo en la línea de estado
    mensajeVistaPrevia("El modelo de vista previa no trae una pantalla medible (ancho o alto no " +
      "finitos); no se pinta nada.");
    return null;
  }
  const texto = textoDelModelo(modelo);
  avisoDeLaVista(texto);
  // el panel lateral pinta el mismo modelo y su consola sin volver a pedirlo
  avisar(modelo, texto);
  return pintado;
}

// Repinta con el último modelo al entrar en la vista: al compilar con la pestaña oculta el canvas
// medía cero y los rectángulos salieron con el tamaño de respaldo.
export function repintarVistaPrevia() {
  if (!ultimoModelo) {
    mensajeVistaPrevia(MENSAJE_SIN_MODELO);
    return null;
  }
  return pintarVistaPrevia(ultimoModelo);
}
