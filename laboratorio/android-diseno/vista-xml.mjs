// El modelo en vivo del layout: toma el `res/layout/*.xml` tal como está en el editor y lo convierte
// en el mismo modelo que entiende `vista-previa.js` (pantalla + árbol de nodos con `rect`), sin
// compilar, sin `apkc` y sin tocar el dex. La MEDIDA sigue las reglas de `apkc preview`
// (`studio/apkc-emulador/preview.go`), que es lo que dibuja el modo Emulador; así el layout dibujado
// y el emulado parten de las mismas cajas y el reparto en líneas del pintor cae en huecos reales.
// Sigue siendo una aproximación declarada (dp≈px a 160 dpi), no un medidor de Android.
//
// Lo que sí entiende del subconjunto que usan las plantillas y el editor:
//   - jerarquía de vistas y los contenedores lineales (`LinearLayout`, `RadioGroup`, `TableRow`,
//     `TableLayout`, `ScrollView` y `HorizontalScrollView`, como `preview.go:3855`) y los de marco
//     (`FrameLayout`, `RelativeLayout`, `ConstraintLayout`…; `RelativeLayout` aplica sus reglas);
//   - un tipo propio totalmente cualificado (`com.ejemplo.lienzo.Lienzo`) cuenta como contenedor
//     por declaración: el editor no resuelve la herencia de Java, así que se dibuja como lineal
//     (vertical u horizontal según `android:orientation`) para que sus hijos se repartan y no se
//     apilen en (0,0). Frontera: un tipo propio que en realidad herede de `View` también se dibuja
//     como contenedor, y un tipo desconocido SIN cualificar sigue tratándose como hoja;
//   - `android:text` literal y `@string/nombre` con el mapa que se le pase (OPFS lo lee el panel),
//     y `android:hint` como `pista` del campo vacío, sin contarla en la medida;
//   - `android:background` y `android:textColor` (`#RGB`, `#ARGB`, `#RRGGBB`, `#AARRGGBB` o
//     `@color/nombre` con el mapa de colores que también lee el panel), que el canvas usa al pintar;
//     `android:textColorHint` se publica como `colorPista`, independiente del texto normal;
//   - `layout_width`/`layout_height` con `match_parent`, `wrap_content`, `Ndp` y `@dimen/…` (si el
//     panel pasa el mapa `dimenes`; `preview.go:3626-3638` sigue la referencia en la tabla);
//   - medidas con especificaciones (`preview.go:3743-3809`): `weight`, `weightSum`, el contenido de
//     los hijos con peso y la segunda pasada de `match_parent`; `gravity` y `layout_gravity` con
//     márgenes asimétricos; `textSize`, `padding`, `layout_margin` y las siete reglas relativas.
//
// El parser es propio y mínimo (no hay DOMParser en node): etiquetas, atributos, comentarios y
// cabecera. Un XML a medias no inventa un árbol: devuelve `{ok:false, error, linea}` y el panel
// conserva el último render bueno. Todo esto es puro y se prueba en `prueba.js`.

const PANTALLA_POR_DEFECTO = { ancho: 360, alto: 640 };
// Constantes de la aproximación de `preview.go:47-58` y `:105-107`. El ancho por carácter es 8 dp
// (NO 7), el alto de línea 24 dp y el del botón 48 dp; NO hay minWidth de 88 dp: el JSON real de
// `apkc preview` da 64 dp para «Pulsar» (6 × 8 + 16 de relleno).
const DP_POR_CARACTER = 8;
const DP_RELLENO_TEXTO = 16;
const DP_ALTO_TEXTO = 24;
const DP_ALTO_BOTON = 48;
const DP_TEXTO_REFERENCIA = 16;
// Los mismos centinelas que aapt2 usa en `preview.go:60-62`.
const MEDIDA_MATCH = -1;
const MEDIDA_WRAP = -2;

function decodificar(texto) {
  return String(texto)
    .replace(/&lt;/g, "<").replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"').replace(/&apos;/g, "'")
    .replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(Number(n)))
    .replace(/&#x([0-9a-fA-F]+);/g, (_, n) => String.fromCodePoint(parseInt(n, 16)))
    .replace(/&amp;/g, "&");
}

// El panel lee `strings.xml` de OPFS y necesita las mismas entidades que el parser del layout.
export function decodificarEntidades(texto) {
  return decodificar(texto);
}

function lineaDe(fuente, posicion) {
  return fuente.slice(0, Math.max(0, posicion)).split("\n").length;
}

// El `>` de dentro de un valor entre comillas no cierra la etiqueta.
function finDeEtiqueta(fuente, desde) {
  let comilla = null;
  for (let i = desde; i < fuente.length; i++) {
    const c = fuente[i];
    if (comilla) {
      if (c === comilla) comilla = null;
    } else if (c === '"' || c === "'") {
      comilla = c;
    } else if (c === ">") {
      return i;
    }
  }
  return -1;
}

function leerAtributos(texto, estricto = false) {
  const atributos = estricto ? Object.create(null) : {};
  if(estricto){
    const patron=/\s+([A-Za-z_][\w.:-]*)\s*=\s*("([^"<]*)"|'([^'<]*)')/y;
    let pos=0;
    while(texto.slice(pos).trim()){
      patron.lastIndex=pos;
      const m=patron.exec(texto);
      if(!m||Object.hasOwn(atributos,m[1]))throw Error("atributo XML inválido o duplicado");
      atributos[m[1]]=decodificar(m[3]??m[4]);
      pos=patron.lastIndex;
    }
    return atributos;
  }
  if (!texto) return atributos;
  const patron = /([A-Za-z_][\w.:-]*)\s*(?:=\s*("([^"]*)"|'([^']*)'))?/g;
  let m;
  while ((m = patron.exec(texto))) {
    const nombre = m[1];
    const valor = m[3] !== undefined ? m[3] : (m[4] !== undefined ? m[4] : "");
    atributos[nombre] = decodificar(valor);
  }
  return atributos;
}

// Un árbol de elementos. `#texto` no entra: el layout no aporta texto suelto, solo atributos.
export function analizarXml(texto, {estricto=false} = {}) {
  const fuente = String(texto == null ? "" : texto);
  const documento = { nombre: "#documento", atributos: {}, hijos: [] };
  const pila = [documento];
  const fallo = (posicion, mensaje) => {
    const error = new Error(mensaje + " (línea " + lineaDe(fuente, posicion) + ")");
    error.linea = lineaDe(fuente, posicion);
    throw error;
  };
  let i = 0;
  while (i < fuente.length) {
    const abre = fuente.indexOf("<", i);
    const textoPlano = fuente.slice(i, abre === -1 ? fuente.length : abre);
    if (textoPlano.trim()) pila[pila.length - 1].hijos.push({ nombre: "#texto", texto: textoPlano.trim() });
    if (abre === -1) break;
    i = abre;
    if (fuente.startsWith("<!--", i)) {
      const fin = fuente.indexOf("-->", i + 4);
      if (fin === -1) fallo(i, "comentario sin cerrar");
      i = fin + 3;
      continue;
    }
    if (fuente.startsWith("<?", i)) {
      const fin = fuente.indexOf("?>", i + 2);
      if (fin === -1) fallo(i, "cabecera sin cerrar");
      i = fin + 2;
      continue;
    }
    if (fuente.startsWith("<!", i)) {
      if(estricto)fallo(i,"declaración XML no admitida");
      const fin = finDeEtiqueta(fuente, i + 2);
      if (fin === -1) fallo(i, "declaración sin cerrar");
      i = fin + 1;
      continue;
    }
    const fin = finDeEtiqueta(fuente, i + 1);
    if (fin === -1) fallo(i, "etiqueta sin cerrar");
    const interior = fuente.slice(i + 1, fin).trim();
    if (interior.startsWith("/")) {
      const nombre = interior.slice(1).trim();
      const actual = pila[pila.length - 1];
      if (pila.length === 1) fallo(i, "cierra </" + nombre + "> sin abrir nada");
      if (actual.nombre !== nombre) {
        fallo(i, "cierra </" + nombre + "> pero estaba abierto <" + actual.nombre + ">");
      }
      pila.pop();
      actual.fin = fin + 1;
    } else {
      const autocierre = interior.endsWith("/");
      const cuerpo = autocierre ? interior.slice(0, -1).trim() : interior;
      const m = /^([A-Za-z_][\w.:-]*)([^]*)$/.exec(cuerpo);
      if (!m) fallo(i, "etiqueta inválida");
      // `desde`/`hasta` son el tramo de la ETIQUETA de apertura (donde viven los atributos) y
      // `fin`, el final de todo el elemento; el editor de layout reescribe el XML con ellos. El
      // modelo no los copia.
      const nodo = {
        nombre: m[1], atributos: leerAtributos(m[2],estricto), hijos: [], desde: i, hasta: fin + 1,
        fin: fin + 1,
      };
      pila[pila.length - 1].hijos.push(nodo);
      if (!autocierre) pila.push(nodo);
    }
    i = fin + 1;
  }
  if (pila.length !== 1) fallo(fuente.length, "quedan etiquetas sin cerrar: " + pila[pila.length - 1].nombre);
  if(estricto&&(documento.hijos.length!==1||documento.hijos[0].nombre==="#texto"))
    fallo(fuente.length,"se necesita un único elemento XML");
  const elemento = documento.hijos.find((h) => h.nombre !== "#texto");
  if (!elemento) {
    const error = new Error("el fichero no tiene ni una etiqueta (línea 1)");
    error.linea = 1;
    throw error;
  }
  return elemento;
}

function local(atributos, nombre) {
  if (!atributos) return "";
  if (Object.prototype.hasOwnProperty.call(atributos, "android:" + nombre)) return atributos["android:" + nombre];
  const clave = Object.keys(atributos).find((k) => k.endsWith(":" + nombre));
  return clave ? atributos[clave] : "";
}

// El `android:` primero y, si no está, cualquier prefijo con el mismo nombre local. Lo usan el
// mediador del modelo y el editor de layout (para la orientación del LinearLayout).
export function atributoLocal(atributos, nombre) {
  return local(atributos, nombre);
}

// Una medida del layout, con 0 cuando no lo es. Ojo: no es `aNumeroOFinito` de `vista-previa.js`,
// que devuelve null para distinguir «no hay medida» de un cero legítimo; aquí el 0 es el respaldo
// que esperan `paddingDe` y el reparto de pesos.
function aNumeroOCero(valor) {
  const n = Number(valor);
  return Number.isFinite(n) ? n : 0;
}

// Un color del layout en la forma que entiende el canvas. Android escribe `#ARGB` y `#AARRGGBB`;
// el canvas espera `#RGBA`/`#RRGGBBAA`, así que se reordenan los canales. `@color/nombre` se resuelve
// con el mapa que lee el panel de `res/values*/colors.xml`; una referencia que no está se deja sin
// color en vez de inventar uno.
function colorDeCanvas(valor, colores, profundidad = 0) {
  if (typeof valor !== "string") return "";
  const v = valor.trim();
  if (!v) return "";
  if (/^#[0-9a-fA-F]{3}$/.test(v) || /^#[0-9a-fA-F]{6}$/.test(v)) return v;
  if (/^#[0-9a-fA-F]{4}$/.test(v)) {
    const [a, r, g, b] = v.slice(1).split("");
    return "#" + r + r + g + g + b + b + a + a;
  }
  if (/^#[0-9a-fA-F]{8}$/.test(v)) return "#" + v.slice(3) + v.slice(1, 3);
  const m = /^@color\/([A-Za-z_][A-Za-z0-9_]*)$/.exec(v);
  if (m && colores && profundidad < 2 && Object.prototype.hasOwnProperty.call(colores, m[1])) {
    return colorDeCanvas(String(colores[m[1]]), colores, profundidad + 1);
  }
  return "";
}

// Unidades de `preview.go:3671-3691` (`dpDeTexto`): dp/dip/sp y px valen lo mismo a 160 dpi y pt,
// in y mm se convierten a esa densidad. `@dimen/…` se sigue en el mapa que pase el panel, como hace
// `preview.go:3626-3638` en la tabla de recursos; sin mapa no se inventa una medida.
function aDp(valor, dimenes, signo = false) {
  if (typeof valor !== "string" || !valor.trim()) return null;
  let v = valor.trim();
  const referencia = /^@(?:android:)?dimen\/([A-Za-z_][\w]*)$/.exec(v);
  if (referencia) {
    if (!dimenes || !Object.prototype.hasOwnProperty.call(dimenes, referencia[1])) return null;
    v = String(dimenes[referencia[1]]).trim();
  }
  const m = /^(-?\d+(?:\.\d+)?)\s*(dip|dp|sp|px|pt|in|mm)?$/.exec(v);
  if (!m) return null;
  const factor = { dip: 1, dp: 1, sp: 1, px: 1, pt: 160 / 72, in: 160, mm: 160 / 25.4 }[m[2] || "px"];
  const dp=Number(m[1])*factor;
  return signo?Math.sign(dp)*Math.round(Math.abs(dp)):Math.max(0, Math.round(dp));
}

// Relleno y márgenes: una referencia o una unidad no reconocida valen 0 (`preview.go:3613-3640`).
function longitud(valor, dimenes) {
  const n = aDp(valor, dimenes);
  return n === null ? 0 : n;
}

// La declaración de `layout_width`/`layout_height`, con los centinelas de `preview.go:60-62`.
function atributoLayout(nodo,nombre){
  return nodo.estiloGeometria?espaciado(nodo,nombre):local(nodo.atributos,nombre);
}
function declaracion(nodo, nombre) {
  const v = String(atributoLayout(nodo,nombre) || "").trim();
  if (/^match_parent$|^fill_parent$/.test(v)) return MEDIDA_MATCH;
  if (v === "wrap_content") return MEDIDA_WRAP;
  const n = aDp(v, nodo.dimenes);
  return n === null ? MEDIDA_WRAP : n;
}

// Geometría de espaciado: no confundir tools:/app: con atributos Android.
const ESPACIO_ANDROID = "http://schemas.android.com/apk/res/android";
const atributosEspaciado = new WeakMap();

// Soporte del manifiesto, no una inferencia por idioma. undefined significa
// falta/conflicto/XML inválido/valor no resoluble; false es un manifiesto
// legible que no habilita RTL (default de Android o target anterior a 17).
// El host sólo aporta XML. No se lee ningún archivo o recurso externamente.
export function soporteRTLDeManifiesto(xml) {
  if(typeof xml!=="string"||new TextEncoder().encode(xml).byteLength>64*1024)return undefined;
  try{
    const raiz=analizarXml(xml,{estricto:true});
    if(raiz.nombre!=="manifest"||raiz.atributos.xmlns)return undefined;
    const aplicaciones=raiz.hijos.filter(h=>h.nombre==="application");
    const sdks=raiz.hijos.filter(h=>h.nombre==="uses-sdk");
    if(aplicaciones.length!==1||sdks.length>1)return undefined;
    const espacios=(n,padre=new Map())=>{
      const ns=new Map(padre);
      for(const [k,v] of Object.entries(n.atributos))
        if(k.startsWith("xmlns:"))ns.set(k.slice(6),v);
      return ns;
    };
    const attr=(n,ns,nombre)=>{
      const valores=Object.entries(n.atributos).filter(([k])=>{
        const i=k.indexOf(":");
        if(i<=0||k.slice(i+1)!==nombre)return false;
        const prefijo=k.slice(0,i);
        if(prefijo!=="xmlns"&&!ns.has(prefijo))throw Error("prefijo XML desconocido");
        return ns.get(prefijo)===ESPACIO_ANDROID;
      });
      if(valores.length>1)throw Error("atributo Android duplicado");
      return valores[0]?.[1];
    };
    const base=espacios(raiz),app=aplicaciones[0];
    if(app.atributos.xmlns||sdks[0]?.atributos.xmlns)return undefined;
    const soporta=attr(app,espacios(app,base),"supportsRtl");
    if(soporta===undefined||soporta==="false")return false;
    if(soporta!=="true")return undefined;
    let target="1";
    if(sdks.length){
      const sdk=sdks[0],ns=espacios(sdk,base);
      target=attr(sdk,ns,"targetSdkVersion")??attr(sdk,ns,"minSdkVersion")??"1";
    }
    if(!/^\d+$/.test(target)||!Number.isSafeInteger(Number(target))||Number(target)<1)return undefined;
    return Number(target)>=17;
  }catch(_){return undefined;}
}

// Catálogo puro de bolsas style de values/ sin configuración. Android usa
// nombres de recursos (paquete:atributo) en los items, no nombres XML de
// atributos. AAPT2 también resuelve aliases de paquete por el xmlns.
// No se infiere ningún tema ni se consulta el almacenamiento.
const STYLE_NAME=/^[A-Za-z_][A-Za-z0-9_.]*$/;
const PACKAGE_NAME=/^[A-Za-z_][A-Za-z0-9_.]*$/;
const ATTR_NAME=/^[A-Za-z_][A-Za-z0-9_.]*$/;
const URI_PACKAGE="http://schemas.android.com/apk/res/";
function espaciosEstilo(atributos,heredados=new Map()){
  const ns=new Map(heredados);
  for(const [k,v] of Object.entries(atributos)){
    if(k.startsWith("xmlns:"))ns.set(k.slice(6),v);
  }
  return ns;
}
function paqueteEstilo(prefijo,ns,paquete){
  if(!prefijo)return paquete;
  const uri=ns.get(prefijo);
  if(uri===URI_PACKAGE+"android")return "android";
  if(uri==="http://schemas.android.com/apk/res-auto")return paquete;
  if(uri?.startsWith(URI_PACKAGE)&&PACKAGE_NAME.test(uri.slice(URI_PACKAGE.length)))return uri.slice(URI_PACKAGE.length);
  // Un prefijo declarado ajeno (tools, XML, etc.) no es Android.
  if(uri!==undefined)return null;
  return PACKAGE_NAME.test(prefijo)?prefijo:null;
}
function referenciaEstilo(valor,ns,paquete,esPadre=false){
  const v=String(valor??"").trim();
  let m=/^@(?:(\w[\w.]*):)?style\/([A-Za-z_][\w.]*)$/.exec(v);
  if(!m&&esPadre)m=/^(?:(\w[\w.]*):)?([A-Za-z_][\w.]*)$/.exec(v);
  if(!m)return null;
  const pkg=paqueteEstilo(m[1],ns,paquete);
  return pkg===null?null:{paquete:pkg,nombre:m[2]};
}
function claveEstilo(ref){return ref.paquete+":"+ref.nombre}
function nombreItemEstilo(v,ns,paquete){
  const m=/^(?:(\w[\w.]*):)?([A-Za-z_][\w.]*)$/.exec(String(v??"").trim());
  if(!m||!ATTR_NAME.test(m[2]))return null;
  const pkg=paqueteEstilo(m[1],ns,paquete);
  return pkg===null?null:{paquete:pkg,nombre:m[2]};
}

/**
 * Construir a partir de un snapshot de res/values/*.xml (sin qualifiers).
 * Cada fuente es {ruta,xml}; el host selecciona archivos y paquete real.
 * Devuelve errores estructurales y resolver(ref) con items separados por
 * paquete; incompleto/ajeno no se presenta como tema resuelto.
 */
export function crearCatalogoEstilos(fuentes, {paquete=""}={}){
  if(typeof paquete!=="string"||(paquete&&!PACKAGE_NAME.test(paquete)))throw TypeError("paquete de estilos inválido");
  if(!Array.isArray(fuentes))throw TypeError("se requiere un snapshot de fuentes");
  const bolsas=new Map(),duplicados=new Set(),diagnosticos=[],vistos=new Set(),limite=2*1024*1024;
  let bytes=0,entradas=0;
  const diag=(ruta,estilo,motivo)=>diagnosticos.push({ruta,estilo,motivo});
  if(fuentes.length>256)throw RangeError("demasiados archivos values");
  for(const f of fuentes){
    const ruta=String(f?.ruta??"");
    if(!/^res\/values\/[A-Za-z0-9_.-]+\.xml$/.test(ruta)){diag(ruta,"","fuera de values base");continue;}
    if(vistos.has(ruta))throw TypeError("ruta values duplicada: "+ruta);
    vistos.add(ruta);
    if(typeof f.xml!=="string"){diag(ruta,"","XML no disponible");continue;}
    bytes+=f.xml.length;if(bytes>limite)throw RangeError("snapshot values excesivo");
    let raiz;
    try{raiz=analizarXml(f.xml,{estricto:true});}
    catch(e){diag(ruta,"",e.message);continue;}
    if(raiz.nombre!=="resources"||raiz.atributos.xmlns){diag(ruta,"","raíz resources sin namespace requerida");continue;}
    const ns=espaciosEstilo(raiz.atributos);
    for(const nodo of raiz.hijos){
      if(nodo.nombre!=="style"||nodo.atributos.xmlns)continue;
      const nombre=String(nodo.atributos.name??"").trim();
      if(!STYLE_NAME.test(nombre)){diag(ruta,nombre,"nombre style inválido");continue;}
      const clave=claveEstilo({paquete,nombre});
      if(bolsas.has(clave)||duplicados.has(clave)){
        bolsas.delete(clave);duplicados.add(clave);diag(ruta,nombre,"style duplicado");continue;
      }
      const nsStyle=espaciosEstilo(nodo.atributos,ns);
      let padre=null,invalido=false;
      // No se decide una variante de producto ni un feature flag sin el
      // mismo contexto de selección del compilador.
      if(Object.hasOwn(nodo.atributos,"product")||
         resolverEspaciado(nodo.atributos,nsStyle,true).propios.has("featureFlag")){
        diag(ruta,nombre,"style condicionado sin resolver");invalido=true;
      }
      if(Object.hasOwn(nodo.atributos,"parent")){
        if(nodo.atributos.parent.trim()){
          padre=referenciaEstilo(nodo.atributos.parent,nsStyle,paquete,true);
          if(!padre){diag(ruta,nombre,"parent no soportado");invalido=true;}
        }
      }else if(nombre.includes(".")){
        padre={paquete,nombre:nombre.slice(0,nombre.lastIndexOf("."))};
      }
      const items=new Map();
      for(const item of nodo.hijos){
        if(item.nombre==="#texto")continue;
        if(item.nombre!=="item"||item.atributos.xmlns){diag(ruta,nombre,"elemento style no soportado");invalido=true;continue;}
        if(++entradas>10000)throw RangeError("demasiados items style");
        const nsItem=espaciosEstilo(item.atributos,nsStyle);
        if(Object.hasOwn(item.atributos,"product")||
           resolverEspaciado(item.atributos,nsItem,true).propios.has("featureFlag")){
          diag(ruta,nombre,"item condicionado sin resolver");invalido=true;continue;
        }
        const ref=nombreItemEstilo(item.atributos.name,nsItem,paquete);
        if(!ref){diag(ruta,nombre,"nombre de item no soportado");invalido=true;continue;}
        const k=claveEstilo(ref);
        if(items.has(k)){diag(ruta,nombre,"item duplicado: "+k);invalido=true;continue;}
        // Sólo valores escalares: un item complejo no se confunde con el
        // del padre, ni se ejecuta, ni se resuelve ?attr sin tema.
        const escalar=item.hijos.every(h=>h.nombre==="#texto");
        let valor;
        try{valor=escalar?decodificar(item.hijos.map(h=>h.texto).join(" ")):undefined;}
        catch(_){diag(ruta,nombre,"valor XML inválido");invalido=true;continue;}
        items.set(k,Object.freeze({...ref,valor,estilo:nombre,ruta,
          ...(escalar?{}:{noResuelto:"item complejo"})}));
      }
      bolsas.set(clave,{padre,items,invalido});
    }
  }
  function resolver(ref,ns=new Map()){
    const inicial=referenciaEstilo(ref,ns,paquete);
    const errores=[],pila=new Set();
    function visita(r,depth) {
      const k=claveEstilo(r);
      if(depth>=32||pila.has(k)){errores.push({referencia:k,motivo:"linaje circular o demasiado profundo"});return null;}
      if(duplicados.has(k)){errores.push({referencia:k,motivo:"style duplicado"});return null;}
      const bolsa=bolsas.get(k);
      if(!bolsa){errores.push({referencia:k,motivo:"style no presente en snapshot"});return new Map();}
      if(bolsa.invalido){errores.push({referencia:k,motivo:"style inválido"});return null;}
      pila.add(k);
      const padre=bolsa.padre?visita(bolsa.padre,depth+1):new Map();
      pila.delete(k);
      if(padre===null)return null;
      for(const [k,item] of bolsa.items)padre.set(k,item);
      return padre;
    }
    const items=inicial?visita(inicial,0):null;
    if(!inicial)errores.push({referencia:String(ref??""),motivo:"referencia style no soportada"});
    const lista=items?[...items.values()]:[];
    for(const item of lista)if(item.noResuelto)errores.push({referencia:item.paquete+":"+item.nombre,motivo:item.noResuelto});
    return {estado:items===null||!inicial?"invalido":!bolsas.has(claveEstilo(inicial))?"no-resuelto":errores.length?"parcial":"resuelto",
      items:lista,diagnosticos:errores};
  }
  return Object.freeze({paquete,diagnosticos:Object.freeze(diagnosticos.map(Object.freeze)),resolver});
}

/** Atributos efectivos Android: bolsa primero, atributo de layout
 * auténtico después. Nunca muta el XML ni copia items de otro paquete. */
export function atributosAndroidConEstilo(atributos,catalogo,heredados=new Map()){
  const {prefijos,propios}=resolverEspaciado(atributos,heredados,true);
  const ref=atributos.style;
  const bolsa=ref&&catalogo?.resolver?catalogo.resolver(ref,prefijos):null;
  const efectivos=new Map();
  for(const item of bolsa?.items||[]){
    if(item.paquete==="android"&&item.valor!==undefined)efectivos.set(item.nombre,item.valor);
  }
  for(const [k,v] of propios)efectivos.set(k,v);
  return {prefijos,propios,efectivos,bolsa};
}

function espaciado(nodo, nombre) {
  const propios = atributosEspaciado.get(nodo);
  return propios ? propios.get(nombre) ?? "" : local(nodo.atributos, nombre);
}
function resolverEspaciado(atributos, heredados, exigirNamespace=false) {
  const prefijos = new Map(heredados);
  const propios = new Map();
  for (const [k, v] of Object.entries(atributos)) {
    if (k.startsWith("xmlns:")) prefijos.set(k.slice(6), v);
  }
  for (const [k, v] of Object.entries(atributos)) {
    const separador = k.indexOf(":");
    if (separador < 0) continue;
    const prefijo = k.slice(0, separador), nombre = k.slice(separador + 1);
    if (prefijos.get(prefijo) === ESPACIO_ANDROID || !exigirNamespace && prefijo === "android" && !prefijos.has(prefijo)) {
      propios.set(nombre, v);
    }
  }
  return { prefijos, propios };
}

// La misma precedencia que contextoVista.ladosDe en el modelo compilado:
// general, eje, relativo (LTR) y físico. Un 0 explícito también sustituye
// al valor previo; no se suma un eje al relleno general.
function ladosDeEspaciado(nodo, prefijo) {
  const dimenes = nodo && nodo.dimenes;
  const resultado = { izq: 0, der: 0, arriba: 0, abajo: 0 };
  function aplicar(sufijo, lados) {
    const valor = aDp(espaciado(nodo, prefijo + sufijo), dimenes);
    if (valor !== null) for (const lado of lados) resultado[lado] = valor;
  }
  aplicar("", ["izq", "der", "arriba", "abajo"]);
  aplicar("Horizontal", ["izq", "der"]);
  aplicar("Vertical", ["arriba", "abajo"]);
  aplicar("Start", ["izq"]); aplicar("End", ["der"]);
  aplicar("Left", ["izq"]); aplicar("Right", ["der"]);
  aplicar("Top", ["arriba"]); aplicar("Bottom", ["abajo"]);
  return resultado;
}

const direccionesEspaciado = new WeakMap();
export function paddingDe(nodo) {
  const dir=direccionesEspaciado.get(nodo);
  const dp=sufijo=>aDp(espaciado(nodo,"padding"+sufijo),nodo?.dimenes);
  const inicio=dp("Start"),fin=dp("End");
  if(!dir||!["ltr","rtl"].includes(dir.d)||(inicio===null&&fin===null))
    return ladosDeEspaciado(nodo,"padding");
  const general=dp(""),h=dp("Horizontal"),v=dp("Vertical"),izq=dp("Left"),der=dp("Right");
  const pad={izq:general??h??izq??0,der:general??h??der??0,
    arriba:general??v??dp("Top")??0,abajo:general??v??dp("Bottom")??0};
  if(dir.soporte!==false){
    const a=dir.d==="rtl"?fin:inicio,b=dir.d==="rtl"?inicio:fin;
    if(a!==null)pad.izq=a;
    if(b!==null)pad.der=b;
  }else{
    if(general===null&&h===null&&izq===null&&inicio!==null)pad.izq=inicio;
    if(general===null&&h===null&&der===null&&fin!==null)pad.der=fin;
  }
  return pad;
}
function margenDe(nodo) {
  const dir=direccionesEspaciado.get(nodo);
  const dp=s=>aDp(espaciado(nodo,"layout_margin"+s),nodo?.dimenes,true);
  const inicio=dp("Start"),fin=dp("End");
  if(!dir||!["ltr","rtl"].includes(dir.d)||(inicio===null&&fin===null))
    return ladosDeEspaciado(nodo,"layout_margin");
  // AOSP MarginLayoutParams: general ignora relativos; horizontal/vertical
  // ganan a físicos; con relativos modernos, el lado ausente vale cero.
  const general=dp("");
  if(general!==null&&general>=0)
    return {izq:general,der:general,arriba:general,abajo:general};
  const h=dp("Horizontal"),v=dp("Vertical");
  const izq=h!==null&&h>=0?h:dp("Left"),der=h!==null&&h>=0?h:dp("Right");
  const arriba=v!==null&&v>=0?v:dp("Top")??0,abajo=v!==null&&v>=0?v:dp("Bottom")??0;
  if(dir.soporte!==false)
    return {izq:(dir.d==="rtl"?fin:inicio)??0,der:(dir.d==="rtl"?inicio:fin)??0,arriba,abajo};
  return {izq:izq??inicio??0,der:der??fin??0,arriba,abajo};
}

function esBoton(tipo) {
  return /^(Button|ImageButton|MaterialButton|AppCompatButton)$/.test(tipo);
}

export function esLineal(tipo) {
  // `ScrollView` y `HorizontalScrollView` van aquí y no en el marco: `preview.go:3855` los pone en
  // la rama lineal, así que con más de un hijo los reparte en vez de apilarlos en el origen.
  return /^(LinearLayout|RadioGroup|TableRow|TableLayout|ScrollView|HorizontalScrollView)$/.test(tipo);
}

// Los contenedores no lineales que el modelo reconoce por nombre simple: se dibujan como marco.
// No es la lista de Android, sino la del subconjunto que dibuja este fichero; lo que falte y llegue
// cualificado se trata como contenedor propio (ver `tipoDeContenedor`).
const CONTENEDORES_MARCO = /^(FrameLayout|RelativeLayout|GridLayout|ConstraintLayout|CoordinatorLayout|DrawerLayout|NestedScrollView|ViewPager|ViewPager2)$/;

// Las vistas que no admiten hijos, por nombre simple. Sirve para no confundir un tipo del framework
// escrito con su paquete (`android.widget.TextView`) con un contenedor propio sin resolver.
const HOJAS_CONOCIDAS = /^(View|Space|TextView|EditText|AutoCompleteTextView|MultiAutoCompleteTextView|CheckedTextView|TextInputEditText|MaterialTextView|AppCompatTextView|Button|CompoundButton|ImageButton|MaterialButton|AppCompatButton|CheckBox|RadioButton|MaterialCheckBox|MaterialRadioButton|AppCompatCheckBox|AppCompatRadioButton|Switch|SwitchCompat|SwitchMaterial|MaterialSwitch|ToggleButton|ImageView|AppCompatImageView|MaterialImageView|AppCompatImageButton|ProgressBar|SeekBar|AppCompatSeekBar|MaterialSeekBar|RatingBar|Spinner|AppCompatSpinner|WebView|VideoView|SurfaceView|TextureView|Chronometer|AnalogClock|CalendarView|DatePicker|TimePicker|NumberPicker|ViewStub|SearchView|Toolbar|ScrollBar)$/;

// El tipo de contenedor de una etiqueta, por su nombre tal como aparece en el XML: "lineal", "marco"
// o "" (una vista que no admite hijos). Los tipos del framework se reconocen por el nombre simple
// (lista explícita). Precedencia: el PAQUETE manda sobre el sufijo. Un tipo TOTALMENTE CUALIFICADO
// que no sea conocido se trata como contenedor por declaración: no hay forma de resolver la
// herencia de Java desde el editor y el nombre con paquete es la señal de que es una clase del
// proyecto; se dibuja como lineal, que es lo único que reparte a los hijos en vez de apilarlos en el
// origen (`android:orientation` decide el eje). Un nombre desconocido SIN paquete no se adivina: se
// queda hoja aunque acabe en `Layout`, porque el sufijo no dice de qué hereda (`MiLayout extends
// View` es legal) y la frontera declarada es que solo lo cualificado se asume contenedor.
export function tipoDeContenedor(nombre) {
  const completo = String(nombre == null ? "" : nombre).trim();
  const tipo = completo.replace(/^.*\./, "");
  if (esLineal(tipo)) return "lineal";
  if (CONTENEDORES_MARCO.test(tipo)) return "marco";
  if (HOJAS_CONOCIDAS.test(tipo)) return "";
  if (completo.includes(".")) return "lineal";
  return "";
}

// La forma de contenedor de un nodo del modelo. `nodo.contenedor` lo deja `crearNodo`; el respaldo
// por nombre cubre los modelos de `apkc preview` y los nodos construidos a mano en las pruebas.
export function contenedorDe(nodo) {
  if (!nodo) return "";
  if (nodo.contenedor === "lineal" || nodo.contenedor === "marco") return nodo.contenedor;
  return tipoDeContenedor(nodo.tipo || nodo.nombre || "");
}

function resolverTexto(valor, strings, resolucion) {
  if (typeof valor !== "string" || !valor) return "";
  if (valor.startsWith("@string/")) {
    const nombre = valor.slice("@string/".length);
    if (Object.prototype.hasOwnProperty.call(strings, nombre)) return String(strings[nombre]);
    resolucion.sinStrings++;
    return "";
  }
  if (valor.startsWith("@")) return "";
  return decodificar(valor);
}

// La primera integración aplica sólo las familias geométricas que
// comparten ya el modelo Go: padding, margen, mínimos, gravedad,
// visibilidad y dirección. El catálogo puede contener otras entradas,
// pero no se presentan como soportadas por el renderer.
const atributosGeomEstilo = new Set([
  ...["","Horizontal","Vertical","Start","End","Left","Right","Top","Bottom"].flatMap(s=>["padding"+s,"layout_margin"+s]),
  "minWidth","minHeight","gravity","visibility","layoutDirection","textDirection","textAlignment",
  "layout_width","layout_height","layout_weight","layout_gravity"
]);
const enumsGeomEstilo = {
  layoutDirection:new Set(["ltr","rtl","inherit","locale"]),
  textDirection:new Set(["inherit","firstStrong","anyRtl","ltr","rtl","locale","firstStrongLtr","firstStrongRtl"]),
  textAlignment:new Set(["inherit","gravity","textStart","textEnd","center","viewStart","viewEnd"]),
  visibility:new Set(["visible","invisible","gone"]),
};
function leerGeometriaEstilo(datos,propios){
  if(!datos.bolsa)return null;
  const declaraciones=[];
  for(const item of datos.bolsa.items){
    const {nombre,valor}=item;
    if(item.paquete!=="android"||!atributosGeomEstilo.has(nombre)||propios.has(nombre))continue;
    // No deducimos valores de tema ni de un enum no conocido. Los otros
    // valores raw entran en el medidor existente (p. ej. @dimen).
    if(valor===undefined||enumsGeomEstilo[nombre]&&!enumsGeomEstilo[nombre].has(valor))continue;
    propios.set(nombre,valor);
    declaraciones.push(item);
  }
  return {estado:datos.bolsa.estado,declaraciones,diagnosticos:datos.bolsa.diagnosticos};
}

// Al igual que el modelo compilado, la referencia local de textSize se
// publica como medida dp resuelta (el pintor no lee la tabla de recursos).
function tamanoTextoDeclarado(valor, dimenes) {
  let v = String(valor ?? "").trim();
  const vistos = new Set();
  while (v.startsWith("@")) {
    const ref = /^@dimen\/([A-Za-z_][\w]*)$/.exec(v);
    if (!ref || vistos.has(ref[1]) || vistos.size >= 32 ||
        !Object.hasOwn(dimenes || {}, ref[1])) return "";
    vistos.add(ref[1]);
    v = String(dimenes[ref[1]]).trim();
  }
  const dp = aDp(v);
  if (dp === null) return "";
  return vistos.size ? dp + "dp" : v;
}

function estiloTextoDeclarado(valor) {
  const partes=String(valor??"").trim().split("|").map(p=>p.trim());
  if(partes.length===1&&["bold","italic"].includes(partes[0]))return partes[0];
  return partes.length===2&&partes.includes("bold")&&partes.includes("italic")?"bold|italic":"";
}

function crearNodo(elemento, resolucion, strings, colores, dimenes, medirHoja, heredados, dirPadre="") {
  const { prefijos, propios } = resolverEspaciado(elemento.atributos, heredados);
  const datosEstilo = atributosAndroidConEstilo(elemento.atributos, resolucion.catalogoEstilos, heredados);
  const tipo = elemento.nombre.replace(/^.*\./, "");
  // Sólo atributos Android auténticos; el style no altera el XML fuente y
  // cualquier declaración explícita (incluido @null) gana a la bolsa.
  const efectivosTexto = datosEstilo.efectivos;
  // Compatibilidad con fragmentos editoriales que aún no declaran xmlns.
  for (const [nombre, valor] of propios) efectivosTexto.set(nombre, valor);
  const geometriaEstilo=leerGeometriaEstilo(datosEstilo,propios);
  const id = (() => {
    const crudo = local(elemento.atributos, "id");
    if (!crudo) return "";
    const m = /^@\+?id\/(.+)$/.exec(crudo.trim());
    return m ? "id/" + m[1] : crudo;
  })();
  const texto = resolverTexto(local(elemento.atributos, "text"), strings, resolucion);
  // `android:hint` es la pista del campo vacío: el emulador ya la publica como `pista`
  // (`preview.go:2694`) y el pintor la lee con ese mismo nombre. `@string/…` se resuelve igual que
  // el texto. La medida NO la cuenta: `contenidoHoja` de `preview.go:3864` mide `Texto`, no `Pista`.
  const pista = resolverTexto(local(elemento.atributos, "hint"), strings, resolucion);
  const colorTextoDeclarado = colorDeCanvas(efectivosTexto.get("textColor"), colores);
  // colorDeCanvas devuelve RGBA para atributos visuales CSS, pero el
  // contrato colorPista del renderer (nodoVista de Go) recibe Android ARGB.
  // Conservar el alfa original permite combinarlo con el fondo efectivo.
  const colorPistaCanvas = colorDeCanvas(efectivosTexto.get("textColorHint"), colores);
  const colorPistaDeclarado = /^#[0-9a-f]{8}$/i.test(colorPistaCanvas)
    ? "#" + colorPistaCanvas.slice(7) + colorPistaCanvas.slice(1, 7) : colorPistaCanvas;
  const nodo = {
    tipo,
    contenedor: tipoDeContenedor(elemento.nombre),
    id,
    texto,
    pista,
    fondo: colorDeCanvas(efectivosTexto.get("background"), colores),
    ...(/^(?:EditText|AutoCompleteTextView|MultiAutoCompleteTextView|TextInputEditText)$/.test(tipo) &&
        efectivosTexto.has("background") ? {fondoCampoPropio:true} : {}),
    // Igual que el modelo compilado: la pista nunca sustituye la tinta que
    // usará el campo cuando el usuario empiece a escribir.
    colorTexto: colorTextoDeclarado,
    colorPista: colorPistaDeclarado,
    // El pintor comparte la apariencia por defecto con el emulador: lo declarado gana y lo que
    // falta cae al tema del aparato (texto de 14sp, botón gris, relleno del botón).
    tamTexto: tamanoTextoDeclarado(efectivosTexto.get("textSize"), dimenes),
    estilo: String(elemento.atributos.style || local(elemento.atributos, "style") || "").trim(),
    // Explicit Android attributes override the verified own style, never tools:.
    // The compiled model uses a canonical order for its two bit flags.
    estiloTexto: estiloTextoDeclarado(efectivosTexto.get("textStyle")),
    // El panel puede pasar `dimenes` junto a `strings` y `colores` para resolver `@dimen/…`.
    dimenes: dimenes || {},
    // `android:src` tal cual (`@drawable/foto`, `@android:drawable/ic_delete`): el panel lee el PNG
    // del proyecto para pintarlo; el modelo de `apkc preview` no trae esta clave.
    recurso: String(local(elemento.atributos, "src") || "").trim(),
    // Mismo contrato que nodoVista: enum Android declarado. La herencia
    // se resuelve en el árbol compartido, nunca por el idioma del editor.
    layoutDirection: propios.get("layoutDirection"),
    textDirection: propios.get("textDirection"),
    textAlignment: propios.get("textAlignment"),
    atributos: elemento.atributos,
    ...(geometriaEstilo?{estiloGeometria:geometriaEstilo,...(propios.has("gravity")?{gravity:propios.get("gravity")}:{})}:{}),
    hijos: [],
    rect: { x: 0, y: 0, ancho: 0, alto: 0 },
  };
  atributosEspaciado.set(nodo, propios);
  if(geometriaEstilo){
    for(const [nombre,campo] of [["layout_width","ancho"],["layout_height","alto"]]){
      const v=String(espaciado(nodo,nombre)).trim();
      const dp=aDp(v,dimenes);
      if(v==="match_parent"||v==="fill_parent")nodo[campo]="match_parent";
      else if(v==="wrap_content")nodo[campo]=v;
      else if(dp!==null)nodo[campo]=dp+"dp";
    }
    const peso=aNumeroOCero(espaciado(nodo,"layout_weight"));
    if(peso!==0)nodo.peso=peso;
  }

  const dir=(!nodo.layoutDirection||nodo.layoutDirection==="inherit")?dirPadre:nodo.layoutDirection;
  direccionesEspaciado.set(nodo,{d:dir,soporte:resolucion.soporteRTL});
  // Android INVISIBLE conserva la caja; GONE ni se mide ni participa en
  // peso, márgenes o gravedad. Conservamos el nodo para editar su XML.
  const visibilidad = String(espaciado(nodo, "visibility")).trim();
  if (visibilidad === "gone" || visibilidad === "invisible") {
    nodo.visibilidad = visibilidad;
    nodo.visible = false;
  }
  nodo.padding = paddingDe(nodo);
  // Igual que el modelo compilado, solo transmite el valor explícito reconocido.
  if (elemento.atributos["android:scaleType"] === "fitCenter") nodo.imagenAjuste = "fitCenter";
  resolucion.elementos++;
  for (const hijo of elemento.hijos) {
    if (hijo.nombre === "#texto") continue;
    nodo.hijos.push(crearNodo(hijo, resolucion, strings, colores, dimenes, medirHoja, prefijos, dir));
  }
  if (!nodo.hijos.length && typeof medirHoja === "function") {
    const medida = medirHoja(nodo);
    if (medida && Number.isFinite(medida.ancho) && medida.ancho > 0 &&
        Number.isFinite(medida.alto) && medida.alto > 0) nodo.medidaHoja = medida;
  }
  return nodo;
}

// `contenidoHoja` de `preview.go:3811-3848`: el ancho sale del texto visible y el alto del tipo,
// escalados ambos por `textSize` (referencia 16 sp). El relleno declarado sustituye al del tema
// (16 dp) y se suma al alto; NO hay minWidth de 88 dp para el botón, solo su alto mínimo de 48 dp
// (`preview.go:3836-3838`). El JSON real da 64 dp para «Pulsar»: 6 × 8 + 16.
function contenidoHoja(nodo) {
  const pad = paddingDe(nodo);
  if (nodo.medidaHoja) return {
    ancho: nodo.medidaHoja.ancho + pad.izq + pad.der,
    alto: nodo.medidaHoja.alto + pad.arriba + pad.abajo,
  };
  const visible = nodo.texto || "";
  const sp = aDp(nodo.tamTexto, nodo.dimenes);
  let porCaracter = DP_POR_CARACTER;
  let alto = DP_ALTO_TEXTO;
  if (sp > 0) {
    // `preview.go:3824-3834`: round(8 × sp / 16) por carácter y round(sp × 1.5) de alto.
    porCaracter = Math.max(1, Math.round(DP_POR_CARACTER * sp / DP_TEXTO_REFERENCIA));
    alto = Math.max(1, Math.round(sp * 1.5));
  }
  if (esBoton(nodo.tipo) && alto < DP_ALTO_BOTON) alto = DP_ALTO_BOTON;
  let relleno = pad.izq + pad.der;
  if (relleno === 0) relleno = DP_RELLENO_TEXTO;
  let ancho = [...visible].length * porCaracter + relleno;
  if (ancho < 2 * DP_RELLENO_TEXTO) ancho = 2 * DP_RELLENO_TEXTO;
  if (nodo.imagenAncho > 0 && nodo.imagenAlto > 0) {
    // `preview.go:3815-3817`: un PNG conocido mide lo que mide la imagen.
    return { ancho: nodo.imagenAncho + pad.izq + pad.der, alto: nodo.imagenAlto + pad.arriba + pad.abajo };
  }
  if (/Image/.test(nodo.tipo)) {
    // Frontera: el editor todavía no conoce el PNG, así que conserva la caja de la paleta.
    return { ancho: 48 + pad.izq + pad.der, alto: 48 + pad.arriba + pad.abajo };
  }
  return { ancho, alto: alto + pad.arriba + pad.abajo };
}

// `especDeHijo` y `tamanoPropio` de `preview.go:3752-3809`. `limita` es AT_MOST y `exacto` EXACTLY:
// un `match_parent` bajo un padre sin límite mide su contenido (era el bug del contenedor
// `wrap_content` con un hijo `match_parent`, que antes colapsaba a 0 dp).
function especDeHijo(esp, relleno, margenes, decl) {
  const disponible = Math.max(0, esp.tam - relleno - margenes);
  if (decl >= 0) return { tam: decl, limita: true, exacto: true };
  if (decl === MEDIDA_MATCH) {
    if (!esp.limita) return { tam: 0, limita: false, exacto: false };
    return { tam: disponible, limita: true, exacto: esp.exacto };
  }
  if (esp.limita) return { tam: disponible, limita: true, exacto: false };
  return { tam: 0, limita: false, exacto: false };
}

function tamanoPropio(decl, esp, contenido, minimo = 0) {
  if (esp.exacto) return esp.tam;
  if (decl >= 0) return decl;
  // El mínimo es tamaño deseado, no permiso para sobrepasar AT_MOST.
  const c = Math.max(0, contenido, minimo);
  return esp.limita && c > esp.tam ? esp.tam : c;
}

// `medir` de `preview.go:3871-3888`: un contenedor mide a sus hijos con SU espec y después decide.
function estaGone(nodo) { return nodo.visibilidad === "gone"; }
function minimoDe(nodo, nombre) {
  return aDp(espaciado(nodo, nombre), nodo.dimenes) || 0;
}

function medir(nodo, espAncho, espAlto) {
  if (estaGone(nodo)) { nodo.med = { ancho: 0, alto: 0 }; return; }
  const pad = paddingDe(nodo);
  const declAncho = declaracion(nodo, "layout_width");
  const declAlto = declaracion(nodo, "layout_height");
  const tipo = contenedorDe(nodo);
  if (tipo === "lineal") {
    medirLineal(nodo, local(nodo.atributos, "orientation") !== "horizontal",
      espAncho, espAlto, pad, declAncho, declAlto);
    return;
  }
  if (tipo === "marco") {
    medirApilado(nodo, espAncho, espAlto, pad, declAncho, declAlto);
    return;
  }
  const c = contenidoHoja(nodo);
  nodo.med = {
    ancho: tamanoPropio(declAncho, espAncho, c.ancho, minimoDe(nodo, "minWidth")),
    alto: tamanoPropio(declAlto, espAlto, c.alto, minimoDe(nodo, "minHeight")),
  };
}

// `medirLineal` de `preview.go:3893-3995`: suma de hijos y márgenes, reparto del hueco por peso con
// `weightSum` como denominador, medida EXACTLY de cada hijo con peso y segunda pasada de los
// `match_parent`. El contenido de un hijo con peso se conserva: el reparto se SUMA a lo ya medido.
function medirLineal(nodo, vertical, espAncho, espAlto, pad, declAncho, declAlto) {
  const padAncho = pad.izq + pad.der;
  const padAlto = pad.arriba + pad.abajo;
  const espPrincipal = vertical ? espAlto : espAncho;
  let total = 0;
  const pesados = [];
  for (const h of nodo.hijos) {
    if (estaGone(h)) continue;
    const m = margenDe(h);
    const espHijoAncho = especDeHijo(espAncho, padAncho, m.izq + m.der, declaracion(h, "layout_width"));
    const espHijoAlto = especDeHijo(espAlto, padAlto, m.arriba + m.abajo, declaracion(h, "layout_height"));
    medir(h, espHijoAncho, espHijoAlto);
    total += (vertical ? h.med.alto : h.med.ancho) +
      (vertical ? m.arriba + m.abajo : m.izq + m.der);
    const peso = aNumeroOCero(atributoLayout(h,"layout_weight"));
    if (peso > 0) pesados.push({ hijo: h, espAncho: espHijoAncho, espAlto: espHijoAlto, peso });
  }
  const sumaPesos = pesados.reduce((s, p) => s + p.peso, 0);
  if (sumaPesos > 0 && espPrincipal.limita) {
    let restante = espPrincipal.tam - (vertical ? padAlto : padAncho) - total;
    let denominador = sumaPesos;
    const pesoSuma = aNumeroOCero(local(nodo.atributos, "weightSum"));
    if (pesoSuma > 0) denominador = pesoSuma;
    if (restante !== 0) {
      for (const p of pesados) {
        if (denominador <= 0) break;
        const reparto = Math.trunc(p.peso * restante / denominador);
        restante -= reparto;
        denominador -= p.peso;
        const antes = vertical ? p.hijo.med.alto : p.hijo.med.ancho;
        const tam = Math.max(0, antes + reparto);
        if (vertical) medir(p.hijo, p.espAncho, { tam, limita: true, exacto: true });
        else medir(p.hijo, { tam, limita: true, exacto: true }, p.espAlto);
        total += (vertical ? p.hijo.med.alto : p.hijo.med.ancho) - antes;
      }
    }
  }
  let contenidoAncho = 0, contenidoAlto = 0;
  if (vertical) {
    contenidoAlto = total;
    for (const h of nodo.hijos) {
      if (estaGone(h)) continue;
      const m = margenDe(h);
      contenidoAncho = Math.max(contenidoAncho, h.med.ancho + m.izq + m.der);
    }
  } else {
    contenidoAncho = total;
    for (const h of nodo.hijos) {
      if (estaGone(h)) continue;
      const m = margenDe(h);
      contenidoAlto = Math.max(contenidoAlto, h.med.alto + m.arriba + m.abajo);
    }
  }
  nodo.med = {
    ancho: tamanoPropio(declAncho, espAncho, contenidoAncho + padAncho, minimoDe(nodo, "minWidth")),
    alto: tamanoPropio(declAlto, espAlto, contenidoAlto + padAlto, minimoDe(nodo, "minHeight")),
  };
  for (const h of nodo.hijos) {
    if (estaGone(h)) continue;
    const dAncho = declaracion(h, "layout_width");
    const dAlto = declaracion(h, "layout_height");
    // Un hijo con peso ya recibió su medida exacta: remedirlo lo devolvería a su `0dp`.
    if (aNumeroOCero(atributoLayout(h,"layout_weight")) > 0 ||
        (dAncho !== MEDIDA_MATCH && dAlto !== MEDIDA_MATCH)) continue;
    const m = margenDe(h);
    medir(h,
      especDeHijo({ tam: nodo.med.ancho, limita: true, exacto: true }, padAncho, m.izq + m.der, dAncho),
      especDeHijo({ tam: nodo.med.alto, limita: true, exacto: true }, padAlto, m.arriba + m.abajo, dAlto));
  }
}

// `medirApilado` de `preview.go:4000-4025`: el mayor de los hijos, con segunda pasada para quien
// declare `match_parent`.
function medirApilado(nodo, espAncho, espAlto, pad, declAncho, declAlto) {
  const padAncho = pad.izq + pad.der;
  const padAlto = pad.arriba + pad.abajo;
  let maxAncho = 0, maxAlto = 0;
  for (const h of nodo.hijos) {
    if (estaGone(h)) continue;
    const m = margenDe(h);
    medir(h,
      especDeHijo(espAncho, padAncho, m.izq + m.der, declaracion(h, "layout_width")),
      especDeHijo(espAlto, padAlto, m.arriba + m.abajo, declaracion(h, "layout_height")));
    maxAncho = Math.max(maxAncho, h.med.ancho + m.izq + m.der);
    maxAlto = Math.max(maxAlto, h.med.alto + m.arriba + m.abajo);
  }
  nodo.med = {
    ancho: tamanoPropio(declAncho, espAncho, maxAncho + padAncho, minimoDe(nodo, "minWidth")),
    alto: tamanoPropio(declAlto, espAlto, maxAlto + padAlto, minimoDe(nodo, "minHeight")),
  };
  for (const h of nodo.hijos) {
    if (estaGone(h)) continue;
    const dAncho = declaracion(h, "layout_width");
    const dAlto = declaracion(h, "layout_height");
    if (dAncho !== MEDIDA_MATCH && dAlto !== MEDIDA_MATCH) continue;
    const m = margenDe(h);
    medir(h,
      especDeHijo({ tam: nodo.med.ancho, limita: true, exacto: true }, padAncho, m.izq + m.der, dAncho),
      especDeHijo({ tam: nodo.med.alto, limita: true, exacto: true }, padAlto, m.arriba + m.abajo, dAlto));
  }
}

// Los bits de gravity como dos ejes independientes (`preview.go:3694-3741`): `center` lo es de
// ambos, y se añaden `top`, `left` y `start`, que el medidor viejo ignoraba.
function gravedadDe(valor) {
  const partes = String(valor || "").split(/[\s|]+/);
  const horizontal = partes.includes("center") || partes.includes("center_horizontal") ? "centro"
    : (partes.includes("right") || partes.includes("end")) ? "derecha"
      : (partes.includes("left") || partes.includes("start")) ? "izquierda" : "";
  const vertical = partes.includes("center") || partes.includes("center_vertical") ? "centro"
    : partes.includes("bottom") ? "abajo" : partes.includes("top") ? "arriba" : "";
  return { horizontal, vertical };
}

function gravedadHijo(hijo, gravedadPadre) {
  return gravedadDe(atributoLayout(hijo,"layout_gravity") || gravedadPadre);
}

// `colocarVertical`/`colocarHorizontal` de `preview.go:4227-4320`. El bloque se centra en el hueco
// interior (descontado el padding) y cada hijo se alinea en el eje cruzado con
// `(hueco − medido)/2 + margenInicio − margenFin`, de modo que los márgenes asimétricos cuentan.
// El reflujo proporcional existe SOLO en la fila horizontal (`:4280-4291`): la pila vertical
// desborda sin encoger hijos, que era el reflujo inventado por el medidor anterior.
function colocarLineal(nodo, vertical) {
  const pad = paddingDe(nodo);
  const interiorAncho = nodo.med.ancho - (pad.izq + pad.der);
  const interiorAlto = nodo.med.alto - (pad.arriba + pad.abajo);
  const principal = vertical ? interiorAlto : interiorAncho;
  let total = 0;
  for (const h of nodo.hijos) {
    if (estaGone(h)) continue;
    const m = margenDe(h);
    total += (vertical ? h.med.alto : h.med.ancho) +
      (vertical ? m.arriba + m.abajo : m.izq + m.der);
  }
  if (!vertical && total > interiorAncho && interiorAncho > 0 && nodo.hijos.length > 1) {
    const factor = interiorAncho / total;
    for (const h of nodo.hijos) {
      if (estaGone(h)) continue;
      const m = margenDe(h);
      h.med.ancho = Math.max(1, Math.trunc(h.med.ancho * factor));
      h.margenAjustado = { ...m, izq: Math.trunc(m.izq * factor), der: Math.trunc(m.der * factor) };
    }
    total = interiorAncho;
  }
  const gravedad = nodo.estiloGeometria?espaciado(nodo,"gravity"):local(nodo.atributos,"gravity");
  const g = gravedadDe(gravedad);
  const dir = direccionesEspaciado.get(nodo);
  const rtl = !vertical && dir?.d === "rtl" && dir.soporte !== false;
  if (rtl) {
    const partes=String(espaciado(nodo,"gravity")||"").split(/[\s|]+/);
    const bits={left:3,right:5,start:3,end:5,center:1,center_horizontal:1,fill:7,fill_horizontal:7};
    let mayor=partes.reduce((b,x)=>b|(Object.hasOwn(bits,x)?bits[x]:0),0);
    // Misma máscara y precedencia de Gravity.getAbsoluteGravity, incluso
    // cuando XML combina banderas que tiran en direcciones opuestas.
    if (!mayor) mayor=5;
    else if (partes.includes("start")||partes.includes("end")) {
      if ((mayor&3)===3) mayor=(mayor&~3)|5;
      else if ((mayor&5)===5) mayor=(mayor&~5)|3;
    }
    g.horizontal=mayor===5?"derecha":mayor===1?"centro":"izquierda";
  }
  let cursor = vertical ? nodo.rect.y + pad.arriba : nodo.rect.x + pad.izq;
  if (vertical) {
    if (g.vertical === "abajo") cursor += principal - total;
    else if (g.vertical === "centro") cursor += Math.trunc((principal - total) / 2);
  } else {
    if (g.horizontal === "derecha") cursor += principal - total;
    else if (g.horizontal === "centro") cursor += Math.trunc((principal - total) / 2);
  }
  // Recorremos índices sin mutar el árbol (identidad/orden XML).
  for (let i=0;i<nodo.hijos.length;i++) {
    const h=nodo.hijos[rtl?nodo.hijos.length-1-i:i];
    if (estaGone(h)) continue;
    const m = h.margenAjustado || margenDe(h);
    if (vertical) {
      let x = nodo.rect.x + pad.izq + m.izq;
      const gh = gravedadHijo(h, gravedad).horizontal;
      if (gh === "centro") {
        x = nodo.rect.x + pad.izq + Math.trunc((interiorAncho - h.med.ancho) / 2) + m.izq - m.der;
      } else if (gh === "derecha") {
        x = nodo.rect.x + pad.izq + interiorAncho - h.med.ancho + m.izq - m.der;
      }
      colocar(h, x, cursor + m.arriba);
      cursor += m.arriba + h.med.alto + m.abajo;
    } else {
      let y = nodo.rect.y + pad.arriba + m.arriba;
      const gv = gravedadHijo(h, gravedad).vertical;
      if (gv === "centro") {
        y = nodo.rect.y + pad.arriba + Math.trunc((interiorAlto - h.med.alto) / 2) + m.arriba - m.abajo;
      } else if (gv === "abajo") {
        y = nodo.rect.y + pad.arriba + interiorAlto - h.med.alto + m.arriba - m.abajo;
      }
      colocar(h, cursor + m.izq, y);
      cursor += m.izq + h.med.ancho + m.der;
    }
  }
}

// El id de una referencia relativa: `@id/uno` y `@+id/uno` apuntan al mismo nodo `id/uno`.
function idRelativo(valor) {
  const v = String(valor || "").trim();
  const m = /^@\+?(?:(id)\/)?(.+)$/.exec(v);
  if (!m) return "";
  return m[1] ? "id/" + m[2] : v;
}

function referenciaDe(hijo, atributo) {
  const v = idRelativo(local(hijo.atributos, atributo));
  return /^id\//.test(v) ? v : "";
}

function banderaDe(hijo, atributo) {
  return /^(true|1)$/i.test(String(espaciado(hijo, atributo) || "").trim());
}

function tieneReglas(hijo) {
  return !!(referenciaDe(hijo, "layout_toRightOf") || referenciaDe(hijo, "layout_toLeftOf") ||
    referenciaDe(hijo, "layout_below") || referenciaDe(hijo, "layout_above") ||
    banderaDe(hijo, "layout_alignParentRight") || banderaDe(hijo, "layout_alignParentBottom") ||
    banderaDe(hijo, "layout_centerInParent"));
}

// Las siete reglas que resuelve `preview.go:2616-2644` y `:4056-4221`, en dos pasadas para que las
// referencias adelantadas se resuelvan. Un ancla ausente conserva el rectángulo inicial en vez de
// inventar una posición; el resto de `layout_*` relativos siguen sin aplicarse.
function resolverRelativas(nodo) {
  const porId = {};
  for (const h of nodo.hijos) {
    if (estaGone(h)) continue;
    h.resueltoRel = !tieneReglas(h);
    if (h.id) porId[h.id] = h;
  }
  for (let pasada = 0; pasada < 2; pasada++) {
    for (const h of nodo.hijos) {
      if (estaGone(h)) continue;
      if (!tieneReglas(h)) continue;
      const m = margenDe(h);
      const der = porId[referenciaDe(h, "layout_toRightOf")] || null;
      const izq = porId[referenciaDe(h, "layout_toLeftOf")] || null;
      const abajo = porId[referenciaDe(h, "layout_below")] || null;
      const arriba = porId[referenciaDe(h, "layout_above")] || null;
      let pendiente = false;
      let x = h.rect.x;
      let y = h.rect.y;
      if (der) {
        if (!der.resueltoRel) pendiente = true;
        else {
          x = der.rect.x + der.rect.ancho + m.izq;
          if (izq && izq.resueltoRel) {
            const ancho = Math.max(0, izq.rect.x - m.der - x);
            h.med.ancho = ancho;
          } else if (declaracion(h, "layout_width") === MEDIDA_MATCH) {
            const ancho = nodo.rect.x + nodo.med.ancho - m.der - x;
            if (ancho > 0) h.med.ancho = ancho;
          }
        }
      } else if (izq) {
        if (!izq.resueltoRel) pendiente = true;
        else x = izq.rect.x - h.med.ancho - m.der;
      } else if (banderaDe(h, "layout_alignParentRight")) {
        x = nodo.rect.x + nodo.med.ancho - h.med.ancho - m.der;
      } else if (banderaDe(h, "layout_centerInParent")) {
        x = nodo.rect.x + Math.trunc((nodo.med.ancho - h.med.ancho) / 2);
      }
      if (abajo) {
        if (!abajo.resueltoRel) pendiente = true;
        else {
          y = abajo.rect.y + abajo.rect.alto + m.arriba;
          if (declaracion(h, "layout_height") === MEDIDA_MATCH) {
            const alto = nodo.rect.y + nodo.med.alto - m.abajo - y;
            if (alto > 0) h.med.alto = alto;
          }
        }
      } else if (arriba) {
        if (!arriba.resueltoRel) pendiente = true;
        else y = arriba.rect.y - h.med.alto - m.abajo;
      } else if (banderaDe(h, "layout_alignParentBottom")) {
        y = nodo.rect.y + nodo.med.alto - paddingDe(nodo).abajo - m.abajo - h.med.alto;
      } else if (banderaDe(h, "layout_centerInParent")) {
        y = nodo.rect.y + Math.trunc((nodo.med.alto - h.med.alto) / 2);
      }
      if (pendiente) continue;
      h.rect.x = x;
      h.rect.y = y;
      h.resueltoRel = true;
      colocar(h, x, y);
    }
  }
}

// `colocarFrame` de `preview.go:4324-4348`: cada hijo nace en el origen del padding y su propio
// `layout_gravity` lo desplaza dentro del hueco interior, con los márgenes a cada lado de la cuenta.
// `RelativeLayout` no es un marco: sus hijos arrancan en el origen y solo se mueven por sus reglas.
function colocarMarco(nodo, relativo) {
  const pad = paddingDe(nodo);
  const interiorAncho = nodo.med.ancho - (pad.izq + pad.der);
  const interiorAlto = nodo.med.alto - (pad.arriba + pad.abajo);
  for (const h of nodo.hijos) {
    if (estaGone(h)) continue;
    const m = margenDe(h);
    let x = nodo.rect.x + pad.izq + m.izq;
    let y = nodo.rect.y + pad.arriba + m.arriba;
    if (!relativo) {
      const g = gravedadDe(espaciado(h, "layout_gravity"));
      if (g.horizontal === "centro") {
        x = nodo.rect.x + pad.izq + Math.trunc((interiorAncho - h.med.ancho) / 2) + m.izq - m.der;
      } else if (g.horizontal === "derecha") {
        x = nodo.rect.x + pad.izq + interiorAncho - h.med.ancho - m.der;
      }
      if (g.vertical === "centro") {
        y = nodo.rect.y + pad.arriba + Math.trunc((interiorAlto - h.med.alto) / 2) + m.arriba - m.abajo;
      } else if (g.vertical === "abajo") {
        y = nodo.rect.y + pad.arriba + interiorAlto - h.med.alto - m.abajo;
      }
    }
    colocar(h, x, y);
  }
  if (relativo) resolverRelativas(nodo);
}

// `colocar` de `preview.go:4037-4087`: deja el rect con lo ya medido y reparte a los hijos.
function colocar(nodo, x, y) {
  if (estaGone(nodo)) { nodo.rect = { x, y, ancho: 0, alto: 0 }; return; }
  nodo.rect = { x, y, ancho: nodo.med.ancho, alto: nodo.med.alto };
  if (!nodo.hijos.length) return;
  if (contenedorDe(nodo) === "lineal") {
    colocarLineal(nodo, local(nodo.atributos, "orientation") !== "horizontal");
  } else {
    colocarMarco(nodo, /RelativeLayout/.test(nodo.tipo));
  }
}

// `coloca` de `preview.go:4028-4034`: la raíz se mide EXACTamente contra la pantalla (`setContentView`).
function coloca(nodo, x, y, ancho, alto) {
  medir(nodo, { tam: ancho, limita: true, exacto: true }, { tam: alto, limita: true, exacto: true });
  colocar(nodo, x, y);
}

// El modelo de la vista en vivo. La raíz ocupa la pantalla (como el `setContentView`), y el resto
// se reparte con las reglas de arriba. `ok:false` es un XML que no se puede leer: el panel conserva
// el render anterior en vez de pintar basura.
export function modeloDeLayout(xml, opciones = {}) {
  let elemento;
  try {
    elemento = analizarXml(xml);
  } catch (e) {
    return { ok: false, error: String(e && e.message ? e.message : e), linea: (e && e.linea) || 0 };
  }
  const pantalla = {
    ancho: Number(opciones.pantalla && opciones.pantalla.ancho) > 0
      ? Number(opciones.pantalla.ancho) : PANTALLA_POR_DEFECTO.ancho,
    alto: Number(opciones.pantalla && opciones.pantalla.alto) > 0
      ? Number(opciones.pantalla.alto) : PANTALLA_POR_DEFECTO.alto,
  };
  const conManifiesto=Object.hasOwn(opciones,"manifiesto");
  const soporteRTL=conManifiesto?soporteRTLDeManifiesto(opciones.manifiesto):opciones.soporteRTL;
  const resolucion = { elementos: 0, sinStrings: 0, catalogoEstilos:opciones.catalogoEstilos,
    soporteRTL:conManifiesto&&soporteRTL===undefined?false:soporteRTL };
  const raiz = crearNodo(elemento, resolucion, opciones.strings || {}, opciones.colores || {},
    opciones.dimenes || {}, opciones.medirHoja);
  coloca(raiz, 0, 0, pantalla.ancho, pantalla.alto);
  const modelo = {
    layout: typeof opciones.layout === "string" ? opciones.layout : "",
    pantalla,
    aproximado: true,
    ...(typeof soporteRTL==="boolean"?{soporteRTL}:
      conManifiesto?{soporteRTL:false,soporteRTLDesconocido:true}:{}),
    origen: "editor",
    nodos: resolucion.elementos,
    sinStrings: resolucion.sinStrings,
    raiz,
  };
  return { ok: true, modelo };
}
