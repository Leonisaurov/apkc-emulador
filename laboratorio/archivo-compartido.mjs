// Transporte privado entre el Worker de Android y el anfitrión. Una oferta no
// lee bytes; el anfitrión solo llama al materializador desde la acción explícita
// del usuario. Este módulo no abre enlaces, descarga, comparte ni usa OPFS.
export const MAX_ARCHIVO_COMPARTIDO = 16 * 1024 * 1024;
export const BLOQUE_ARCHIVO_COMPARTIDO = 256 * 1024;
const ID = /^[a-f0-9]{32}$/;
const SELLO = /^[a-f0-9-]{36}$/;
const MIME = /^[a-z0-9][a-z0-9.+_-]{0,63}\/[a-z0-9][a-z0-9.+_-]{0,63}$/;
const SHA = /^[a-f0-9]{64}$/;
const huellaValida = s => typeof s === "string" && SHA.test(s);
const huellaAusente = s => s === undefined || s === "";
const TIPO_LEER = "share-leer", TIPO_RETIRAR = "share-retirar";

function nombreSeguro(nombre) {
  if (typeof nombre !== "string" || !nombre.length || nombre.length > 240) return "";
  const n = nombre.normalize("NFC").trim();
  return n && !/^\.+$/.test(n) && !/[\/\\:\p{Cc}\p{Cf}]/u.test(n) ? n : "";
}
function fichaValida(f) {
  return f && typeof f.id === "string" && ID.test(f.id) && !!nombreSeguro(f.nombre) &&
    typeof f.tipo === "string" && MIME.test(f.tipo) &&
    (huellaAusente(f.sha256) || huellaValida(f.sha256)) &&
    Number.isSafeInteger(f.bytes) && f.bytes >= 0 && f.bytes <= MAX_ARCHIVO_COMPARTIDO;
}

export function crearOfertaCompartida(ficha, { sesion, selloArchivo } = {}) {
  if (!fichaValida(ficha) || typeof sesion !== "string" || !sesion.length ||
      sesion.length > 96 || typeof selloArchivo !== "string" || !SELLO.test(selloArchivo)) return null;
  const { id, nombre, tipo, bytes, sha256 = "" } = ficha;
  return Object.freeze({ id, nombre:nombreSeguro(nombre), tipo, bytes, sha256, sesion, selloArchivo });
}

function pedirPara(oferta, tipo, extra = {}) {
  return { tipo, idArchivo: oferta.id, sesion: oferta.sesion, selloArchivo: oferta.selloArchivo, ...extra };
}

function abortado(signal) {
  if (signal?.aborted) throw new DOMException("Lectura cancelada.", "AbortError");
}

function lecturaAbortable(iniciar, signal) {
  if (!signal) return iniciar();
  return new Promise((resolve, reject) => {
    const cancelar = () => reject(new DOMException("Lectura cancelada.", "AbortError"));
    if (signal.aborted) { cancelar(); return; }
    signal.addEventListener("abort", cancelar, {once:true});
    Promise.resolve().then(() => {
      abortado(signal);
      return iniciar();
    }).then(resolve,reject).finally(() => signal.removeEventListener("abort", cancelar));
  });
}

export async function materializarArchivoCompartido(ficha, { pedir, signal } = {}) {
  const oferta = crearOfertaCompartida(ficha, ficha);
  if (!oferta || typeof pedir !== "function" || !globalThis.crypto?.subtle)
    throw new Error("Oferta de archivo inválida.");
  abortado(signal);
  // Una sola reserva de tamaño validado, sin cola de bloques ni copia OPFS.
  // WebCrypto verifica el contenido antes de crear el snapshot inmutable (File).
  const datos = new Uint8Array(oferta.bytes);
  let offset = 0, huella = oferta.sha256;
  do {
    const cantidad = Math.min(BLOQUE_ARCHIVO_COMPARTIDO, oferta.bytes - offset);
    const r = await lecturaAbortable(() => pedir(pedirPara(oferta, TIPO_LEER, { offset })), signal);
    abortado(signal);
    const fin = offset + cantidad === oferta.bytes;
    if (r?.tipo !== "share-bloque" || r.idArchivo !== oferta.id || r.offset !== offset ||
        r.selloArchivo !== oferta.selloArchivo || r.fin !== fin ||
        !(r.datos instanceof ArrayBuffer) || r.datos.byteLength !== cantidad)
      throw new Error("El archivo ofrecido cambió o llegó incompleto.");
    if (offset === 0 && huellaAusente(huella)) {
      if (!huellaValida(r.sha256)) throw new Error("El archivo recibido no tiene huella verificable.");
      huella = r.sha256;
    }
    if (!huellaAusente(r.sha256) && r.sha256 !== huella)
      throw new Error("La huella del archivo ofrecido cambió.");
    datos.set(new Uint8Array(r.datos), offset);
    offset += cantidad;
  } while (offset < oferta.bytes);
  const hash = new Uint8Array(await lecturaAbortable(() => crypto.subtle.digest("SHA-256", datos), signal));
  abortado(signal);
  if (Array.from(hash, b => b.toString(16).padStart(2, "0")).join("") !== huella)
    throw new Error("La copia no coincide con el archivo ofrecido.");
  return new File([datos], oferta.nombre, { type: oferta.tipo, lastModified: 0 });
}

export async function retirarArchivoCompartido(ficha, { pedir } = {}) {
  const oferta = crearOfertaCompartida(ficha, ficha);
  if (oferta && typeof pedir === "function") await pedir(pedirPara(oferta, TIPO_RETIRAR));
}

// Go FlagSet también permite un solo guion y --bandera=valor.
export function ordenDeArchivoReservada(argv) {
  return Array.isArray(argv) && argv.some(v => typeof v === "string" &&
    /^--?(?:leer|retirar)-archivo-compartido(?:=|$)/.test(v));
}

// JSON impreso por el preview; nunca se reenvía stdout de la lectura al DOM.
function ultimoModelo(r, admite) {
  if (r?.codigo !== 0 || typeof r.consola !== "string" || r.consola.length > 16 * 1024 * 1024) return null;
  for (const l of r.consola.trim().split("\n").reverse()) {
    if (l[0] !== "{") continue;
    try { const o = JSON.parse(l); if (admite(o)) return o; } catch {}
  }
  return null;
}

export function crearPuenteArchivosInvitado({
  sesionActiva, ejecutarInterno, nuevoSello = () => globalThis.crypto?.randomUUID?.(),
}) {
  let concesion = null;
  const descartados = new WeakMap();
  const retirar = () => {
    if (concesion) {
      const { viva, oferta } = concesion;
      const ids = descartados.get(viva) || new Set();
      ids.add(oferta.id);
      if (ids.size > 64) ids.delete(ids.values().next().value);
      descartados.set(viva, ids);
    }
    concesion = null;
  };
  function registrar(r, viva) {
    if (!viva || sesionActiva() !== viva) return r;
    const modelo = ultimoModelo(r, o => !!o.raiz && !!o.pantalla);
    const ficha = modelo?.ejecucion?.archivoCompartido;
    if (!fichaValida(ficha) || descartados.get(viva)?.has(ficha.id)) { retirar(); return r; }
    if (!concesion || concesion.viva !== viva || concesion.oferta.id !== ficha.id) {
      retirar();
      const oferta = crearOfertaCompartida(ficha, { sesion: viva.id, selloArchivo: nuevoSello() });
      concesion = oferta ? { viva, oferta, huella:oferta.sha256, offset:0, ocupado:false, completo:false } : null;
    } else {
      const { oferta } = concesion;
      if (oferta.nombre !== nombreSeguro(ficha.nombre) ||
          oferta.sha256 !== (ficha.sha256 ?? "") || ["tipo", "bytes"].some(k => oferta[k] !== ficha[k])) {
        retirar();
        return r;
      }
    }
    return concesion ? { ...r, selloArchivo:concesion.oferta.selloArchivo, ofertaArchivo:concesion.oferta } : r;
  }
  const fallo = () => ({ tipo:"error", error:"La oferta de archivo ya no está disponible." });
  function coincide(m, c) {
    return !!c && c.viva === sesionActiva() && m.sesion === c.oferta.sesion &&
      m.selloArchivo === c.oferta.selloArchivo && m.idArchivo === c.oferta.id;
  }
  function prepararRetiro(m) {
    const c = concesion;
    if (m.tipo !== TIPO_RETIRAR || !coincide(m, c)) return fallo;
    // Esta barrera NO pasa por la cola: un bloque tardío ya no sale del
    // Worker, aunque se tenga que esperar a Go para soltar la memoria local.
    retirar();
    return async () => {
      if (c.viva === sesionActiva()) try {
        await ejecutarInterno(c.viva, ["--retirar-archivo-compartido", c.oferta.id]);
      } catch {}
      return { tipo:"share-retirado" };
    };
  }
  async function operar(m) {
    if (m.tipo === TIPO_RETIRAR) return prepararRetiro(m)();
    const c = concesion;
    if (m.tipo !== TIPO_LEER || !coincide(m, c) || c.ocupado) return fallo();
    if (!Number.isSafeInteger(m.offset) || m.offset !== c.offset || c.completo) return fallo();
    c.ocupado = true;
    try {
      const r = await ejecutarInterno(c.viva, ["--leer-archivo-compartido", c.oferta.id, String(m.offset)]);
      if (c !== concesion || c.viva !== sesionActiva()) return fallo();
      const b = ultimoModelo(r, o => !!o.archivoCompartidoBloque)?.archivoCompartidoBloque;
      const esperado = Math.min(BLOQUE_ARCHIVO_COMPARTIDO,c.oferta.bytes-c.offset);
      const fin = c.offset+esperado===c.oferta.bytes;
      if (!b || b.id !== c.oferta.id || b.offset !== m.offset || b.fin !== fin ||
          typeof b.datos !== "string" || b.datos.length !== 4 * Math.ceil(esperado / 3))
        throw new Error("bloque inválido");
      if (m.offset === 0 && huellaAusente(c.huella)) {
        if (!huellaValida(b.sha256)) throw new Error("falta huella");
        c.huella = b.sha256;
      }
      if (!huellaAusente(b.sha256) && b.sha256 !== c.huella) throw new Error("huella cambió");
      const texto = atob(b.datos);
      if (texto.length !== esperado || btoa(texto) !== b.datos) throw new Error("base64 inválida");
      const datos = new Uint8Array(esperado);
      for (let i=0; i<esperado; i++) datos[i] = texto.charCodeAt(i);
      c.offset += esperado;
      c.completo = fin;
      return { tipo:"share-bloque", idArchivo:c.oferta.id, selloArchivo:c.oferta.selloArchivo,
        offset:m.offset, fin, datos:datos.buffer, ...(m.offset === 0 ? {sha256:c.huella} : {}) };
    } catch {
      if (concesion === c) retirar();
      return fallo();
    } finally { c.ocupado = false; }
  }
  return { registrar, retirar, operar, prepararRetiro };
}
