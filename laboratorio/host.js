// Transporte privado del laboratorio al worker original de Studio. La raíz OPFS
// es distinta de la del editor; no se montan proyectos ni se instala un puente de red.
export function crearHost(aviso = () => {}, alCerrar = () => {}, {raizPrivada}={}) {
  let worker = null, siguiente = 0, arranque = null, generacion = 0;
  const pendientes = new Map();
  function cerrar(motivo = 'Emulador apagado') {
    generacion++;
    const viejo = worker;
    worker = null;
    arranque = null;
    if (viejo) viejo.terminate();
    for (const p of pendientes.values()) {
      clearTimeout(p.timer);
      p.reject(new Error(motivo));
    }
    pendientes.clear();
    alCerrar();
  }
  function pedir(mensaje) {
    if (!worker) return Promise.reject(new Error('El hospedador no está abierto'));
    return new Promise((resolve, reject) => {
      const id = ++siguiente;
      const timer = setTimeout(() => cerrar('Tiempo máximo de ejecución superado'), 45000);
      pendientes.set(id, { resolve, reject, timer });
      try { worker.postMessage({ ...mensaje, id }); }
      catch (e) { clearTimeout(timer); pendientes.delete(id); reject(e); }
    });
  }
  async function abrir() {
    if (arranque) return arranque;
    const actual = ++generacion;
    const init = async () => {
      if (!crossOriginIsolated || !navigator.storage?.getDirectory) {
        throw Error('Se requiere un origen local seguro con COOP/COEP y OPFS.');
      }
      const propio = new Worker(new URL('./vendor/hospedador.js', import.meta.url), { type: 'module' });
      worker = propio;
      propio.onmessage = ({ data: m }) => {
        if (worker !== propio) return;
        if (m.tipo === 'apkc:fin-orden') {
          propio.postMessage({ tipo: 'fin-orden', id: m.id, codigo: m.codigo });
          return;
        }
        if (m.tipo === 'aviso') { aviso(m.texto); return; }
        if (['salida', 'listo', 'wisp-nucleo', 'fin-orden-recibido'].includes(m.tipo)) return;
        const p = pendientes.get(m.id);
        if (!p) return;
        pendientes.delete(m.id);
        clearTimeout(p.timer);
        if (m.tipo === 'error' || m.ok === false) p.reject(Error(m.error || 'Error del núcleo'));
        else p.resolve(m);
      };
      propio.onerror = e => { if (worker === propio) cerrar(e.message || 'Error del worker'); };
      propio.onmessageerror = () => { if (worker === propio) cerrar('Mensaje ilegible del worker'); };
      const origen = await navigator.storage.getDirectory();
      const raiz = raizPrivada || await origen.getDirectoryHandle('apkc-laboratorio-v1', { create: true });
      if (worker !== propio) throw Error('Arranque cancelado');
      await pedir({ tipo: 'raiz', raiz });
    };
    arranque = init().catch(e => { if (generacion === actual) cerrar(e.message); throw e; });
    return arranque;
  }
  return { abrir, pedir, cerrar, generacion: () => generacion, activo: () => worker !== null };
}
