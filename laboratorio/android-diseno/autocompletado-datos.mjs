// Datos del autocompletado: nombres de recursos del proyecto, R.java y el índice de un zip
// (el android.jar). Todo son funciones puras sobre texto y bytes: no tocan el DOM ni OPFS, y
// prueba.js las ejercita en node. Quien lee del proyecto y del jar es autocompletado.js.
//
// La regla 4 del AGENTS.md manda: nada de red. Los recursos salen de los ficheros del proyecto
// que ya están en OPFS y los nombres de API, del propio android.jar que la página guardó allí.

// Carpeta de `res/` -> tipo de R. Las carpetas pueden llevar calificadores (`drawable-hdpi`), así
// que se mira el primer tramo antes del guion. `values` no está aquí: sus nombres están dentro
// del XML, no en el nombre del fichero.
const TIPO_POR_CARPETA = {
  layout: "layout", drawable: "drawable", mipmap: "mipmap", menu: "menu", xml: "xml",
  raw: "raw", anim: "anim", animator: "animator", color: "color", font: "font",
  transition: "transition", interpolator: "interpolator",
};

// Etiqueta de res/values -> tipo de R. Los arreglos (`string-array`, `integer-array`) producen
// `R.array`, y los `<declare-styleable>` solo viven en R.java como clase `styleable`.
const TIPO_POR_ETIQUETA = {
  string: "string", color: "color", dimen: "dimen", integer: "integer", bool: "bool",
  style: "style", "string-array": "array", "integer-array": "array", array: "array",
  plurals: "plurals", fraction: "fraction", attr: "attr", "declare-styleable": "styleable",
};

// Tipo de una carpeta de recursos: `layout-land` es `layout`, `values-es` es `values`.
function tipoDeCarpeta(carpeta) {
  const base = String(carpeta || "").split("-")[0];
  return base === "values" ? "values" : (TIPO_POR_CARPETA[base] || null);
}

// Un recurso de fichero pierde su extensión: `main.xml` es `main`, y una nueve piezas
// `icono.9.png` también es `icono`.
function nombreDeFicheroDeRecurso(nombre) {
  return String(nombre || "")
    .replace(/\.9\.png$/i, "")
    .replace(/\.[^.]+$/, "");
}

// Añade al mapa `tipos` (tipo -> Set de nombres) los recursos que declaran las rutas de OPFS.
// Solo cuentan las que están bajo `res/` y en una carpeta de recursos con nombre de fichero.
function recursosDeRutas(rutas, tipos) {
  const destino = tipos || {};
  for (const ruta of rutas || []) {
    const m = /\/res\/([^/]+)\/([^/]+)$/.exec(String(ruta));
    if (!m) continue;
    const tipo = tipoDeCarpeta(m[1]);
    if (!tipo || tipo === "values") continue;
    const nombre = nombreDeFicheroDeRecurso(m[2]);
    if (!nombre) continue;
    if (!destino[tipo]) destino[tipo] = new Set();
    destino[tipo].add(nombre);
  }
  return destino;
}

// Los comentarios XML y el contenido de `<![CDATA[ … ]]>` no son marcado: se tapan con espacios
// (conservando los saltos de línea) antes de buscar declaraciones. Sin esto un `<string
// name="fantasma">` dentro de un comentario o de un CDATA entraba en `R.string.` y un
// `@+id/fantasma` ahí dentro entraba en `R.id.`. `xml-editor.js` ya trata el CDATA como texto;
// aquí se aplica el mismo contrato para que el barrido y el linter no discrepen. El texto se
// recorre una sola vez y se devuelve con la misma longitud, así que los índices siguen siendo
// válidos.
function sinComentariosXml(texto) {
  const fuente = String(texto || "");
  const salida = fuente.split("");
  let i = 0;
  while (i < fuente.length) {
    const esComentario = fuente.startsWith("<!--", i);
    const esCdata = !esComentario && fuente.startsWith("<![CDATA[", i);
    if (!esComentario && !esCdata) { i++; continue; }
    const cierre = fuente.indexOf(esComentario ? "-->" : "]]>", i + (esComentario ? 4 : 9));
    const fin = cierre < 0 ? fuente.length : cierre + 3;
    for (let j = i; j < fin; j++) {
      if (fuente[j] !== "\n" && fuente[j] !== "\r") salida[j] = " ";
    }
    i = fin;
  }
  return salida.join("");
}

// Añade los recursos declarados por un XML de `res/values*`. Se leen las etiquetas con `name`
// (string, color, dimen, integer, bool, style, arreglos, plurals, fraction, attr y
// declare-styleable) y los `<item name="x" type="id|string|…">`, que es como se declara un id
// suelto fuera de un layout. No es un parser de XML: se buscan las etiquetas del texto ya sin
// comentarios, que es donde pueden estar las declaraciones reales.
function agregarValores(xml, tipos) {
  const destino = tipos || {};
  const texto = sinComentariosXml(xml);
  for (const m of texto.matchAll(/<([\w-]+)\b([^>]*)>/g)) {
    const etiqueta = m[1];
    const atributos = m[2] || "";
    const nombre = /\bname="([^"]+)"/.exec(atributos);
    if (!nombre) continue;
    const declarado = /\btype="([^"]+)"/.exec(atributos);
    const tipo = TIPO_POR_ETIQUETA[etiqueta] ||
      (etiqueta === "item" && declarado ? declarado[1] : null);
    if (!tipo) continue;
    if (!destino[tipo]) destino[tipo] = new Set();
    destino[tipo].add(nombre[1]);
  }
  return destino;
}

// Los ids que declara un layout (o un drawable) con `@+id/nombre`. Sin esto `R.id.` estaría
// vacío: los ids no tienen fichero propio y solo existen dentro del XML que los usa. Los que
// están dentro de un comentario se tapan antes de buscar, igual que en `agregarValores`.
function agregarIdsDeXml(xml, tipos) {
  const destino = tipos || {};
  const texto = sinComentariosXml(xml);
  for (const m of texto.matchAll(/@\+id\/([A-Za-z_]\w*)/g)) {
    if (!destino.id) destino.id = new Set();
    destino.id.add(m[1]);
  }
  return destino;
}

// R.java que deja el build, del enlazador de apkc o de aapt2: una clase estática por tipo y
// dentro `public static final int nombre=…` (y en `styleable` también arreglos y offsets).
function recursosDeRJava(texto, tipos) {
  const destino = tipos || {};
  let actual = null;
  for (const linea of String(texto || "").split("\n")) {
    const clase = /^\s*public static final class (\w+)\s*\{/.exec(linea);
    if (clase) {
      actual = clase[1];
      if (!destino[actual]) destino[actual] = new Set();
      continue;
    }
    if (actual && /^\s*\}\s*$/.test(linea)) { actual = null; continue; }
    if (!actual) continue;
    const campo = /^\s*public static (?:final )?int(?:\[\])?\s+(\w+)\s*[=;]/.exec(linea);
    if (campo) destino[actual].add(campo[1]);
  }
  return destino;
}

// --- zip: solo lo que hace falta para leer un jar sin descargarlo -------------------------
// El android.jar tiene decenas de miles de entradas y 50 MB largos. La página no lo baja ni lo
// copia: pide el final del fichero (el directorio central), y después solo la entrada que el
// usuario está completando. Estas dos funciones trabajan sobre el trozo que les llega.

const FIRMA_EOCD = 0x06054b50;
const FIRMA_CENTRAL = 0x02014b50;
const FIRMA_LOCAL = 0x04034b50;

function vistaDe(bytes) {
  const b = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  return new DataView(b.buffer, b.byteOffset, b.byteLength);
}

function decodificar(bytes) {
  try {
    return new TextDecoder("utf-8").decode(bytes);
  } catch (e) {
    let fuera = "";
    for (let i = 0; i < bytes.length; i++) fuera += String.fromCharCode(bytes[i]);
    return fuera;
  }
}

// Busca el fin del directorio central (EOCD) en el trozo final del fichero. Se comprueba que el
// comentario declarado llegue justo al final: así no se confunde una firma casual dentro de los
// datos con el registro de verdad.
function buscarFinDirectorio(bytes) {
  const b = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  if (b.length < 22) return null;
  const vista = vistaDe(b);
  const minimo = Math.max(0, b.length - 65557);
  for (let i = b.length - 22; i >= minimo; i--) {
    if (vista.getUint32(i, true) !== FIRMA_EOCD) continue;
    const comentario = vista.getUint16(i + 20, true);
    if (i + 22 + comentario !== b.length) continue;
    const entradas = vista.getUint16(i + 10, true);
    const tamanoDirectorio = vista.getUint32(i + 12, true);
    const inicioDirectorio = vista.getUint32(i + 16, true);
    if (entradas === 0xffff || tamanoDirectorio === 0xffffffff || inicioDirectorio === 0xffffffff) {
      return { zip64: true };
    }
    return { entradas, tamanoDirectorio, inicioDirectorio };
  }
  return null;
}

// Entradas del directorio central: nombre, método de compresión, tamaños y offset de su cabecera
// local. El offset del registro central ya es **absoluto** en el fichero (se cuenta desde su primer
// byte), así que no se le suma el inicio del directorio: sumarlo mandaba a los métodos a leer más
// allá del final del jar y devolvía cero bytes (§200 y la prueba de `View.` en la pestaña).
function leerEntradasDirectorio(bytes) {
  const b = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  const vista = vistaDe(b);
  const salida = [];
  let i = 0;
  while (i + 46 <= b.length && vista.getUint32(i, true) === FIRMA_CENTRAL) {
    const metodo = vista.getUint16(i + 10, true);
    const comprimido = vista.getUint32(i + 20, true);
    const descomprimido = vista.getUint32(i + 24, true);
    const largoNombre = vista.getUint16(i + 28, true);
    const largoExtra = vista.getUint16(i + 30, true);
    const largoComentario = vista.getUint16(i + 32, true);
    const local = vista.getUint32(i + 42, true);
    const nombre = decodificar(b.subarray(i + 46, i + 46 + largoNombre));
    salida.push({ nombre, metodo, comprimido, descomprimido, local });
    i += 46 + largoNombre + largoExtra + largoComentario;
  }
  return salida;
}

// Nombres de clase del jar, sin leer ni un byte de las clases: el nombre vive en el directorio
// central. Se saltan las internas (`$`), cuyos nombres simples se confunden con los de su clase
// exterior en la lista.
function clasesDelJar(entradas) {
  const salida = [];
  for (const entrada of entradas || []) {
    if (!entrada || !/\.class$/.test(entrada.nombre)) continue;
    if (entrada.nombre.startsWith("META-INF/")) continue;
    const ruta = entrada.nombre.slice(0, -".class".length);
    if (ruta.includes("$")) continue;
    const simple = ruta.slice(ruta.lastIndexOf("/") + 1);
    if (!simple) continue;
    salida.push({ simple, ruta: ruta.replace(/\//g, "."), entrada });
  }
  return salida;
}

// Cabecera local del zip: dice dónde empiezan los datos comprimidos de una entrada.
function offsetDeDatosLocales(bytes) {
  const b = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  if (b.length < 30) return -1;
  const vista = vistaDe(b);
  if (vista.getUint32(0, true) !== FIRMA_LOCAL) return -1;
  return 30 + vista.getUint16(26, true) + vista.getUint16(28, true);
}

// Nombre de clase del pool de constantes: una referencia (tag 7) apunta a una cadena UTF-8 con
// barras (`android/view/View`). La lista del jar usa puntos, así que se normaliza aquí.
function nombreDeClase(utf8, referencias, indice) {
  const nombre = utf8.get(referencias.get(indice));
  if (!nombre || nombre.startsWith("[")) return null;
  return nombre.replace(/\//g, ".");
}

// Lo que se lee de un `.class`: su nombre, el de su superclase y sus métodos. Los dos nombres
// hacen falta para ofrecer los métodos heredados sin inflar todo el jar: de `Button` se sube a
// `TextView`, de ahí a `View`, y cada clase se lee una sola vez. Devuelve también el descriptor
// y si el método es público o estático: la lista enseña el descriptor y no las sobrecargas
// repetidas. Un fichero raro devuelve una lista vacía en vez de reventar la pestaña.
function infoDeClase(bytes) {
  const b = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  const vacio = { nombre: null, superclase: null, metodos: [] };
  if (b.length < 10) return vacio;
  const vista = vistaDe(b);
  if (vista.getUint32(0, false) !== 0xcafebabe) return vacio;

  let pos = 10;
  const total = vista.getUint16(8, false);
  const utf8 = new Map();
  const referencias = new Map();
  for (let k = 1; k < total; k++) {
    const tag = vista.getUint8(pos);
    pos += 1;
    if (tag === 1) {
      const largo = vista.getUint16(pos, false);
      utf8.set(k, decodificar(b.subarray(pos + 2, pos + 2 + largo)));
      pos += 2 + largo;
    } else if (tag === 3 || tag === 4 || tag === 9 || tag === 10 || tag === 11 || tag === 12) {
      pos += 4;
    } else if (tag === 5 || tag === 6) {
      pos += 8;
      k++; // long y double ocupan dos casillas del pool
    } else if (tag === 7 || tag === 8 || tag === 16 || tag === 19 || tag === 20) {
      const referencia = vista.getUint16(pos, false);
      if (tag === 7) referencias.set(k, referencia);
      pos += 2;
    } else if (tag === 15) {
      pos += 3;
    } else if (tag === 17 || tag === 18) {
      pos += 4;
    } else {
      return vacio;
    }
  }

  // access_flags, this_class, super_class e interfaces antes de los campos. Los 2 bytes de
  // `interfaces_count` también se saltan: si no, se leía como `fields_count` y la lista salía
  // siempre vacía.
  const nombre = nombreDeClase(utf8, referencias, vista.getUint16(pos + 2, false));
  const superclase = nombreDeClase(utf8, referencias, vista.getUint16(pos + 4, false));
  pos += 8 + 2 * vista.getUint16(pos + 6, false);
  const campos = vista.getUint16(pos, false);
  pos += 2;
  for (let i = 0; i < campos; i++) {
    pos += 6;
    const atributos = vista.getUint16(pos, false);
    pos += 2;
    for (let j = 0; j < atributos; j++) {
      pos += 2;
      pos += 4 + vista.getUint32(pos, false);
    }
  }
  if (pos + 2 > b.length) return { nombre, superclase, metodos: [] };
  const cuantos = vista.getUint16(pos, false);
  pos += 2;
  const salida = [];
  for (let i = 0; i < cuantos; i++) {
    if (pos + 6 > b.length) return { nombre, superclase, metodos: salida };
    const acceso = vista.getUint16(pos, false);
    const mNombre = utf8.get(vista.getUint16(pos + 2, false)) || "";
    const descriptor = utf8.get(vista.getUint16(pos + 4, false)) || "";
    pos += 6;
    const atributos = vista.getUint16(pos, false);
    pos += 2;
    for (let j = 0; j < atributos; j++) {
      if (pos + 6 > b.length) return { nombre, superclase, metodos: salida };
      pos += 2;
      pos += 4 + vista.getUint32(pos, false);
    }
    if (!mNombre) continue;
    salida.push({
      nombre: mNombre, descriptor,
      publico: (acceso & 0x0001) !== 0,
      estatico: (acceso & 0x0008) !== 0,
    });
  }
  return { nombre, superclase, metodos: salida };
}

// La interfaz que ya usaba el editor y las pruebas: solo los métodos del `.class`.
function metodosDeClase(bytes) {
  return infoDeClase(bytes).metodos;
}

// ¿El cursor está dentro de un comentario o de una cadena? Se recorre el texto desde el principio
// porque un bloque `/* … */` puede cruzar líneas y una cadena de Java no; mirar solo la línea
// dejaba abierta la lista dentro del bloque (frontera de D3, cerrada en D6). El recorrido es
// lineal y de un solo pase: no hay expresiones regulares sobre todo el fichero ni reparses.
// Los bloques de texto (`""" … """`) también cuentan como cadena: pueden cruzar líneas.
function estadoDeComentario(antes) {
  const fuente = String(antes || "");
  let estado = "codigo";
  let i = 0;
  while (i < fuente.length) {
    const c = fuente[i];
    if (estado === "linea") {
      if (c === "\n") estado = "codigo";
      i++;
      continue;
    }
    if (estado === "bloque") {
      if (c === "*" && fuente[i + 1] === "/") { estado = "codigo"; i += 2; }
      else i++;
      continue;
    }
    if (estado === "cadena" || estado === "caracter") {
      if (c === "\\") { i += 2; continue; }
      if ((estado === "cadena" && c === "\"") || (estado === "caracter" && c === "'")) {
        estado = "codigo";
      }
      i++;
      continue;
    }
    if (estado === "bloqueTexto") {
      if (c === "\\") { i += 2; continue; }
      if (fuente.startsWith("\"\"\"", i)) { estado = "codigo"; i += 3; }
      else i++;
      continue;
    }
    if (c === "\"") {
      if (fuente.startsWith("\"\"\"", i)) { estado = "bloqueTexto"; i += 3; }
      else { estado = "cadena"; i++; }
      continue;
    }
    if (c === "'") { estado = "caracter"; i++; continue; }
    if (c === "/" && fuente[i + 1] === "/") { estado = "linea"; i += 2; continue; }
    if (c === "/" && fuente[i + 1] === "*") { estado = "bloque"; i += 2; continue; }
    i++;
  }
  return estado;
}

function enComentarioOcadena(antes) {
  return estadoDeComentario(antes) !== "codigo";
}

// Igual que `estadoDeComentario`, pero devuelve el texto con comentarios, cadenas y bloques de
// texto tapados con espacios (los saltos de línea se conservan). Así una declaración escrita
// dentro de un `//`, de un `/* … */` o de una cadena no puede convertirse en una sugerencia de
// clase ni en el tipo de una variable. La longitud no cambia: los índices del editor siguen
// valiendo para recortar por ámbitos.
function sinComentariosJava(texto) {
  const fuente = String(texto || "");
  const salida = fuente.split("");
  const ocultar = (desde, hasta) => {
    for (let j = desde; j < hasta; j++) {
      if (fuente[j] !== "\n" && fuente[j] !== "\r") salida[j] = " ";
    }
  };
  let estado = "codigo";
  let i = 0;
  while (i < fuente.length) {
    if (estado === "codigo") {
      if (fuente.startsWith("\"\"\"", i)) { ocultar(i, i + 3); estado = "bloqueTexto"; i += 3; }
      else if (fuente[i] === "\"") { ocultar(i, i + 1); estado = "cadena"; i++; }
      else if (fuente[i] === "'") { ocultar(i, i + 1); estado = "caracter"; i++; }
      else if (fuente.startsWith("//", i)) { ocultar(i, i + 2); estado = "linea"; i += 2; }
      else if (fuente.startsWith("/*", i)) { ocultar(i, i + 2); estado = "bloque"; i += 2; }
      else i++;
      continue;
    }
    if (estado === "linea") {
      if (fuente[i] === "\n") { estado = "codigo"; i++; continue; }
      ocultar(i, i + 1); i++; continue;
    }
    if (estado === "bloque") {
      if (fuente.startsWith("*/", i)) { ocultar(i, i + 2); estado = "codigo"; i += 2; }
      else { ocultar(i, i + 1); i++; }
      continue;
    }
    // cadena, carácter o bloque de texto: la barra inversa escapa al siguiente carácter
    if (fuente[i] === "\\") { ocultar(i, Math.min(i + 2, fuente.length)); i += 2; continue; }
    const fin = estado === "bloqueTexto" ? 3 : 1;
    const cierre = estado === "bloqueTexto" ? "\"\"\"" : (estado === "cadena" ? "\"" : "'");
    if (fuente.startsWith(cierre, i)) {
      ocultar(i, i + fin); estado = "codigo"; i += fin;
    } else { ocultar(i, i + 1); i++; }
  }
  return salida.join("");
}

// Ámbitos visibles desde el cursor, de dentro hacia fuera. Cada bloque `{ … }` abierto guarda su
// cabecera (donde están los parámetros de un método o las variables de un `for`/`catch`) y los
// tramos de código que están directamente en él, sin el cuerpo de los bloques anidados. Así una
// declaración en `b()` no se cuela en `c()`, pero un campo de la clase sí se ve desde cualquier
// método. El texto ya viene sin comentarios ni cadenas.
function ambitosDe(texto) {
  const marcos = [{ cabecera: 0, apertura: 0, directo: [] }];
  let desde = 0;
  for (let i = 0; i < texto.length; i++) {
    const c = texto[i];
    if (c === "{") {
      // la cabecera empieza tras la última sentencia, llave o bloque cerrado de este nivel
      let cabecera = desde;
      for (let j = i - 1; j >= desde; j--) {
        if (texto[j] === ";" || texto[j] === "{" || texto[j] === "}") { cabecera = j + 1; break; }
      }
      marcos[marcos.length - 1].directo.push([desde, cabecera]);
      marcos.push({ cabecera, apertura: i, directo: [] });
      desde = i + 1;
    } else if (c === "}") {
      marcos[marcos.length - 1].directo.push([desde, i]);
      marcos.pop();
      if (!marcos.length) marcos.push({ cabecera: 0, apertura: 0, directo: [] });
      desde = i + 1;
    }
  }
  marcos[marcos.length - 1].directo.push([desde, texto.length]);
  return marcos.slice().reverse().map((marco) => {
    const partes = marco.directo.slice();
    if (marco.apertura > marco.cabecera) partes.unshift([marco.cabecera, marco.apertura]);
    return partes;
  });
}

// Tipo declarado de una variable local, un parámetro o un campo del propio buffer. Es lo que
// convierte `v.` en `TextView.` sin adivinar: si no hay declaración, no se inventa la clase y el
// contexto devuelve `null` (mejor ninguna lista que una lista de otro tipo). La búsqueda se
// limita al ámbito del caret y a sus padres; no cubre campos heredados de otra clase ni tipos
// que solo existen en otro fichero; eso se queda como frontera.
function tipoDeVariable(texto, nombre, hasta) {
  const corte = hasta == null ? undefined : hasta;
  const fuente = String(texto || "").slice(0, corte);
  if (!fuente || !nombre) return null;
  const limpio = sinComentariosJava(fuente);
  const re = /(?:^|[^\w$])(?:\bfinal\s+)?((?:[A-Za-z_$][\w$]*\.)*[A-Z][\w$]*)(?:\s*<[^<>;{}()=]*>)?(?:\s*\[\s*\])?\s+([a-z_$][\w$]*)\s*(?=[=;,):]|$)/g;
  for (const partes of ambitosDe(limpio)) {
    let tipo = null;
    for (const [desde, hastaParte] of partes) {
      if (hastaParte <= desde) continue;
      // el `;` final cierra una declaración que termina justo en el borde del tramo
      const tramo = limpio.slice(desde, hastaParte) + ";";
      let m;
      re.lastIndex = 0;
      while ((m = re.exec(tramo))) {
        if (m[2] === nombre) tipo = m[1];
        // Los declaradores que siguen a una coma comparten el tipo: `TextView a, v;` declara
        // también `v`. Se mira solo hasta el `;` de esta sentencia para no robar el tipo de una
        // declaración posterior (`TextView a, v; Button b;`).
        const fin = tramo.indexOf(";", m.index);
        const cola = tramo.slice(m.index + m[0].length, fin < 0 ? tramo.length : fin);
        for (const d of cola.matchAll(/,\s*([a-z_$][\w$]*)\s*(?=[=;,):]|$)/g)) {
          if (d[1] === nombre) tipo = m[1];
        }
      }
    }
    if (tipo) {
      // Los tipos del framework (`android.*`) se devuelven simples: el índice del jar ya los
      // prefiere sin ambigüedad (prioridad 0), así que recortar el paquete no pierde información.
      // Cualquier otro paquete se conserva: `java.util.Date` debe resolverse a esa clase exacta
      // y no a `java.sql.Date` por el orden alfabético entre dos clases con la misma prioridad.
      return tipo.startsWith("android.") ? tipo.slice(tipo.lastIndexOf(".") + 1) : tipo;
    }
  }
  return null;
}

// La extensión decide el lenguaje del completado, y los dos contextos no se mezclan: un `.xml`
// va a `contextoXml` y un `.java` a `contextoDeCompletado`. Es una función pura para poder
// probar el contrato en node; quien tiene `estadoPestana.ruta` es `autocompletado.js`.
function esRutaXml(ruta) {
  return /\.xml$/i.test(String(ruta || ""));
}

// Clases declaradas en el propio buffer (`class`, `interface`, `enum`, `record`): son los tipos
// del proyecto que se pueden sugerir sin leer OPFS ni el jar. Los comentarios y las cadenas se
// tapan antes: `// class Falso` no declara nada.
function clasesDeclaradas(texto) {
  const salida = [];
  const vistos = new Set();
  for (const m of sinComentariosJava(texto).matchAll(/\b(?:class|interface|enum|record)\s+([A-Z][\w$]*)/g)) {
    if (vistos.has(m[1])) continue;
    vistos.add(m[1]);
    salida.push(m[1]);
  }
  return salida;
}

// Nombres de clase del proyecto por la ruta de sus fuentes (`/proyecto/src/…/Foo.java`). Sale del
// árbol de OPFS que ya se recorre para los recursos: no hay una lectura más por tecla ni un parseo
// de los `.java`. `R.java` se salta porque es generado y no es una clase del usuario.
function clasesDeRutas(rutas) {
  const salida = [];
  const vistos = new Set();
  for (const ruta of rutas || []) {
    const m = /\/src(?:\/[^/]+)*\/([A-Z][\w$]*)\.java$/.exec(String(ruta));
    if (!m || m[1] === "R" || vistos.has(m[1])) continue;
    vistos.add(m[1]);
    salida.push(m[1]);
  }
  return salida;
}

// Superclase declarada de la clase que contiene el caret. Ni el prefijo suelto ni `this.` traen
// un tipo explícito, así que el tipo en curso se saca de la propia declaración
// (`class MainActivity extends Activity`):
// la clase del buffer no está en el android.jar, pero su superclase sí, y `metodosDe` ya recorre
// esa cadena. Es inferencia de la jerarquía escrita, no una lista de métodos: sin `extends`
// declarado no se inventa ningún tipo y la rama del prefijo suelto se queda sin contexto.
function tipoEnCurso(texto, hasta) {
  const fuente = sinComentariosJava(String(texto || "").slice(0, hasta));
  const declaracion = /\b(?:class|interface|enum|record)\s+[A-Z][\w$]*(?:\s+extends\s+([A-Z][\w$]*(?:\s*\.\s*[A-Z][\w$]*)*))?/g;
  let base = null;
  let m;
  // La última declaración vista antes del caret es la que contiene el cuerpo que se está editando.
  while ((m = declaracion.exec(fuente))) base = m[1] ? m[1].replace(/\s*\.\s*/g, ".") : null;
  return base;
}

// Lo que se está completando y qué rango se sustituye. `desde`/`hasta` son índices del textarea
// (unidades UTF-16, como el resto del editor) y `prefijo` es lo ya escrito que hay que filtrar.
//
//   R.            -> tipos      (layout, id, string…)
//   R.layout.ma   -> valores    (layout=layout, prefijo="ma")
//   View.         -> metodos    (clase=View, prefijo="")
//   v.            -> metodos    (clase = el tipo declarado de v en el buffer)
//   this.find     -> metodos    (clase = la superclase declarada del cuerpo en curso)
//   Acti          -> clases     (prefijo="Acti")
//   find          -> metodos    (clase = la superclase declarada del cuerpo en curso)
//
// `v.` no se adivina: se busca la declaración de `v` en el propio texto (`TextView v = …`,
// `private Button b;`, un parámetro o `this.b`). Si el tipo no está declarado en el buffer, la
// función devuelve `null` y no se ofrece la lista de otra clase; el caso de un campo heredado de
// otra clase o de otro fichero queda como frontera declarada, no como una sugerencia falsa.
// Palabras reservadas del lenguaje, no nombres de API: al teclear `return` o `new` no se abre una
// lista de métodos del tipo en curso.
const RESERVADAS_JAVA = new Set([
  "abstract", "assert", "boolean", "break", "byte", "case", "catch", "char", "class", "const",
  "continue", "default", "do", "double", "else", "enum", "extends", "false", "final", "finally",
  "float", "for", "goto", "if", "implements", "import", "instanceof", "int", "interface", "long",
  "native", "new", "null", "package", "private", "protected", "public", "return", "short",
  "static", "strictfp", "super", "switch", "synchronized", "this", "throw", "throws", "transient",
  "true", "try", "void", "volatile", "while", "record", "var", "yield",
]);

function contextoDeCompletado(texto, cursor) {
  const hasta = Math.max(0, Number(cursor) || 0);
  const antes = String(texto || "").slice(0, hasta);
  if (enComentarioOcadena(antes)) return null;

  let m = /(?:^|[^\w$.])(?:android\.)?R\.(\w*)$/.exec(antes);
  if (m) return { modo: "tipos", prefijo: m[1], desde: hasta - m[1].length, hasta };

  m = /(?:^|[^\w$.])(?:android\.)?R\.(\w+)\.(\w*)$/.exec(antes);
  if (m) return { modo: "valores", tipo: m[1], prefijo: m[2], desde: hasta - m[2].length, hasta };

  // Nombre cualificado (`android.view.View.`): el punto delante de la clase no puede tomarse por
  // un receptor de variable. Se prueba antes de la rama de minúsculas para que el paquete se
  // conserve y el editor pueda elegir la entrada exacta del jar entre nombres repetidos.
  m = /(?:^|[^\w$])((?:[a-z_$][\w$]*\.)*[A-Z][\w$]*)\.(\w*)$/.exec(antes);
  if (m) return { modo: "metodos", clase: m[1], prefijo: m[2], desde: hasta - m[2].length, hasta };

  m = /(?:^|[^\w$])(?:this\.)?([a-z_$][\w$]*)\.(\w*)$/.exec(antes);
  if (m) {
    // `this` no se declara como variable: si el receptor capturado es `this` (el `this.` de la
    // regex es opcional y retrocede), el tipo es el de la actividad en curso, que da `tipoEnCurso`
    // desde la jerarquía declarada. `this.v.` y `this.v.find` siguen resolviéndose por su
    // declaración, y `desde` deja el `this.` intacto al aceptar la sugerencia.
    const tipo = m[1] === "this"
      ? tipoEnCurso(texto, hasta)
      : tipoDeVariable(texto, m[1], hasta);
    // sin declaración no se sabe el tipo: no hay contexto que ofrecer, pero tampoco se cae a la
    // lista de clases (que en `v.` no tiene sentido)
    if (!tipo) return null;
    return {
      modo: "metodos", clase: tipo, variable: m[1], prefijo: m[2],
      desde: hasta - m[2].length, hasta,
    };
  }

  m = /(?:^|[^\w$.])([A-Z][\w$]*)\.(\w*)$/.exec(antes);
  if (m) return { modo: "metodos", clase: m[1], prefijo: m[2], desde: hasta - m[2].length, hasta };

  m = /(?:^|[^\w$.])([A-Z][\w$]*)$/.exec(antes);
  if (m && m[1].length >= 2) return { modo: "clases", prefijo: m[1], desde: hasta - m[1].length, hasta };

  // Prefijo suelto sin receptor: `find` dentro del cuerpo de `onCreate` antes caía en el `return
  // null` final y no se ofrecía ningún método. El tipo en curso sale de la jerarquía declarada en
  // el buffer; las palabras reservadas son sintaxis, no un prefijo de miembro. No se cruzan los
  // contextos: esta función solo se llama para `.java`, nunca desde la rama XML.
  m = /(?:^|[^\w$.])([a-z_$][\w$]*)$/.exec(antes);
  if (m && !RESERVADAS_JAVA.has(m[1])) {
    const clase = tipoEnCurso(texto, hasta);
    if (clase) return { modo: "metodos", clase, prefijo: m[1], desde: hasta - m[1].length, hasta };
  }

  return null;
}

export {
  TIPO_POR_CARPETA, TIPO_POR_ETIQUETA,
  tipoDeCarpeta, nombreDeFicheroDeRecurso,
  recursosDeRutas, agregarValores, agregarIdsDeXml, recursosDeRJava,
  sinComentariosXml, sinComentariosJava,
  buscarFinDirectorio, leerEntradasDirectorio, clasesDelJar, offsetDeDatosLocales,
  metodosDeClase, infoDeClase, enComentarioOcadena, estadoDeComentario, tipoDeVariable, esRutaXml,
  clasesDeclaradas, clasesDeRutas, tipoEnCurso, contextoDeCompletado,
};
