// Experimental shared session boundary; no DOM, storage, timers or worker ownership.
export const ANDROID_SESSION_CONTRACT_VERSION = 1;

const cancelado = () => new DOMException("La sesión Android ya no está activa.", "AbortError");

function esperarOperacion(operacion, signal) {
  return new Promise((resolve, reject) => {
    const cancelar = () => reject(cancelado());
    signal.addEventListener("abort", cancelar, { once: true });
    // Both outcomes are observed even after cancellation: late failures from
    // an old worker request must not become unhandled rejections.
    Promise.resolve(operacion).then(resolve, reject).finally(() =>
      signal.removeEventListener("abort", cancelar));
    if (signal.aborted) cancelar();
  });
}

// clave is unique within the host transport's worker. The adapter provides
// three scoped operations and owns all interpretation of reference/command.
export function crearSesionAndroid({ clave, transporte } = {}) {
  if (typeof clave !== "string" || !/^[a-zA-Z0-9_-]{1,64}$/.test(clave) ||
      !["abrir", "orden", "cerrar"].every(n => typeof transporte?.[n] === "function"))
    throw new TypeError("Se requieren una clave de montaje y un transporte Android.");
  let activo = null, siguiente = 0, revision = 0, retirada = Promise.resolve(), destruido = false;
  const oyentes = new Set();
  let estado = Object.freeze({ fase: "cerrada", visible: true, sesion: null, modelo: null, ocupada: false });

  function publicar(cambios) {
    const actual = estado = Object.freeze({ ...estado, ...cambios });
    for (const avisar of oyentes) {
      // An observer may synchronously trigger a newer publication.
      if (estado !== actual) break;
      try { avisar(actual); } catch { /* una vista no invalida la sesión */ }
    }
  }
  function vigente(peticion) {
    if (activo !== peticion || peticion.aborto.signal.aborted) throw cancelado();
  }
  function sacar() {
    const vieja = activo;
    activo = null;
    if (!vieja) return retirada;
    if (vieja.iniciada) {
      // Wait for session-only close, not stale dispatch replies. A failed
      // close quarantines this mount; do not start a second session on it.
      retirada = retirada.then(() => transporte.cerrar({ sesion: vieja.sesion }));
      retirada.catch(() => {});
    }
    // Abort listeners may synchronously request another open; the retirement
    // barrier must already exist before invoking them.
    vieja.aborto.abort();
    return retirada;
  }

  async function abrir(referencia) {
    if (destruido) throw cancelado();
    const solicitud = ++revision;
    const generacion = ++siguiente;
    const cierreAnterior = sacar();
    if (destruido || solicitud !== revision) throw cancelado();
    const propia = { sesion: clave + "-" + generacion, aborto: new AbortController(), iniciada: false };
    activo = propia;
    publicar({ fase: "abriendo", sesion: propia.sesion, modelo: null, ocupada: true });
    try {
      await cierreAnterior;
      vigente(propia);
      propia.iniciada = true;
      const signal = propia.aborto.signal;
      const modelo = await esperarOperacion(transporte.abrir({ sesion: propia.sesion, referencia, signal }), signal);
      vigente(propia);
      publicar({ fase: "lista", modelo, ocupada: false });
      vigente(propia);
      return modelo;
    } catch (error) {
      if (activo !== propia) throw cancelado();
      sacar();
      if (!activo && !destruido) publicar({ fase: "error", sesion: null, modelo: null, ocupada: false });
      throw error;
    }
  }

  async function ordenar(sesion, accion, datos) {
    const propia = activo;
    if (!propia || propia.sesion !== sesion || estado.fase !== "lista" || !estado.visible)
      throw cancelado();
    if (estado.ocupada) throw Error("Hay una orden Android en curso.");
    if (typeof accion !== "string" || !/^[a-z][a-z0-9-]{0,63}$/.test(accion))
      throw new TypeError("Acción Android inválida.");
    publicar({ ocupada: true });
    try {
      // A subscriber can close/reopen in response to the published busy state.
      vigente(propia);
      if (!estado.visible) throw cancelado();
      const signal = propia.aborto.signal;
      const modelo = await esperarOperacion(transporte.orden({ sesion, accion, datos, signal }), signal);
      vigente(propia);
      publicar({ modelo });
      vigente(propia);
      return modelo;
    } finally {
      if (activo === propia) publicar({ ocupada: false });
    }
  }

  function cerrar() {
    ++revision;
    const fin = sacar();
    if (!destruido && !activo && estado.fase !== "cerrada")
      publicar({ fase: "cerrada", sesion: null, modelo: null, ocupada: false });
    return fin;
  }
  function destruir() {
    if (destruido) return retirada;
    destruido = true;
    const fin = sacar();
    publicar({ fase: "destruida", sesion: null, modelo: null, ocupada: false });
    oyentes.clear();
    return fin;
  }

  return Object.freeze({
    abrir, ordenar, cerrar, destruir,
    estado: () => estado,
    visible(valor) {
      if (!destruido && estado.visible !== Boolean(valor)) publicar({ visible: Boolean(valor) });
    },
    suscribir(avisar) {
      if (destruido) throw cancelado();
      if (typeof avisar !== "function") throw new TypeError("El observador debe ser una función.");
      oyentes.add(avisar);
      return () => oyentes.delete(avisar);
    },
  });
}
