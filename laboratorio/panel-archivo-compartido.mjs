// El panel vive fuera del lienzo. Recibe ofertas de un adaptador anfitrión de
// confianza; nunca convierte una ruta, URL o URI del invitado a un archivo web.
import {MAX_ARCHIVO_COMPARTIDO as MAXIMO} from "./archivo-compartido.mjs";
// Tope local defensivo; el anfitrión/Go puede retirar antes su concesión.
const VIGENCIA_MS = 30_000;
const ID = /^[a-f0-9]{32}$/;
const SHA = /^[a-f0-9]{64}$/;
const TIPO = /^[a-z0-9][a-z0-9.+_-]{0,63}\/[a-z0-9][a-z0-9.+_-]{0,63}$/;
const TAMANO = new Intl.NumberFormat('es');

function metadatos(oferta) {
  if (!oferta || typeof oferta.id !== 'string' || !ID.test(oferta.id) ||
      (oferta.sha256 !== undefined && oferta.sha256 !== '' &&
       (typeof oferta.sha256 !== 'string' || !SHA.test(oferta.sha256))) ||
      !Number.isSafeInteger(oferta.bytes) || oferta.bytes < 0 || oferta.bytes > MAXIMO ||
      typeof oferta.nombre !== 'string' || oferta.nombre.length === 0 || oferta.nombre.length > 240 ||
      typeof oferta.tipo !== 'string' || !TIPO.test(oferta.tipo)) return null;
  const nombre = oferta.nombre.normalize('NFC').trim();
  // Nada de rutas, controles ni caracteres de formato que puedan esconder la extensión.
  if (!nombre || /^\.+$/.test(nombre) || /[\/\\:\p{Cc}\p{Cf}]/u.test(nombre)) return null;
  return Object.freeze({id: oferta.id, nombre, tipo: oferta.tipo, bytes: oferta.bytes});
}

/**
 * materializar(oferta,{signal}) resuelve un Blob de la oferta exacta, ya verificado
 * por el anfitrión. La petición nace solo de la primera acción explícita.
 * retirar(oferta) revoca tras Cancelar/Descartar o una transferencia elegida.
 * limpiar() invalida la vista y aborta el trabajo local sin hablar con el invitado.
 */
export function montarPanelArchivoCompartido(raiz, {materializar, retirar} = {}) {
  if (!raiz?.ownerDocument?.defaultView || typeof materializar !== 'function')
    throw new TypeError('El panel necesita una raíz y un adaptador de archivos.');
  const d = raiz.ownerDocument;
  const w = d.defaultView;
  const vida = new w.AbortController();
  const botones = {};
  const retirados = new Set();
  const enlaces = new Map();
  let actual = null;
  let desmontado = false;

  function crear(tipo, texto = '') {
    const n = d.createElement(tipo);
    n.textContent = texto;
    return n;
  }
  const panel = crear('section');
  panel.setAttribute('aria-label','Archivo ofrecido por Android');
  panel.setAttribute('data-apkc-archivo-compartido','');
  panel.hidden = true;
  const cabecera = crear('p','Android ofreció un archivo al navegador.');
  const nombreNodo = crear('bdi');
  cabecera.append(' ', nombreNodo);
  const detalle = crear('p');
  const aviso = crear('p','Archivo de una app no confiable. Verifícalo antes de abrirlo o instalarlo.');
  const estado = crear('p');
  estado.setAttribute('role','status');
  estado.setAttribute('aria-atomic','true');
  const acciones = crear('div');
  acciones.className = 'previa-controles';
  panel.append(cabecera,detalle,aviso,acciones,estado);
  raiz.append(panel);

  function boton(nombre, etiqueta, fn) {
    const n = crear('button',etiqueta);
    n.className = 'previa-control';
    n.type = 'button';
    n.addEventListener('click', e => {
      // El documento huésped no puede iniciar una descarga o el selector
      // simulando clicks en nuestros controles, ni siquiera tras preparar el Blob.
      if (e.isTrusted && !desmontado && actual) fn(n);
    },{signal:vida.signal});
    botones[nombre] = n;
    acciones.append(n);
  }
  boton('descargar','Descargar',n=>actual?.archivo ? descargar() : preparar('descargar',n));
  boton('compartir','Compartir…',n=>actual?.archivo ? compartir() : preparar('compartir',n));
  boton('cancelar','Cancelar',()=>terminar());

  function soportaCompartir() {
    return w.isSecureContext === true &&
      typeof w.navigator?.share === 'function' && typeof w.navigator?.canShare === 'function';
  }
  function comparte(f) {
    if (!soportaCompartir()) return false;
    try { return w.navigator.canShare({files:[f]}) === true; } catch { return false; }
  }
  function visible() { return d.visibilityState === 'visible'; }
  function viva(a) {
    if (!a || actual !== a || a.control.signal.aborted) return false;
    if (visible() && w.performance.now() < a.vence) return true;
    terminar(false);
    return false;
  }
  function caducidad(a) {
    if (!viva(a)) return;
    a.temporizador = w.setTimeout(() => caducidad(a), Math.ceil(a.vence - w.performance.now()));
  }
  function procesando(a) { return a.cargando || a.selector; }
  function actualizar() {
    // No publiques información nueva en una pestaña oculta o después del plazo.
    if (actual && !viva(actual)) return;
    panel.hidden = !actual;
    if (!actual) return;
    const {meta,archivo,terminado} = actual;
    nombreNodo.textContent = meta.nombre;
    detalle.textContent = meta.tipo + ' · ' + TAMANO.format(meta.bytes) + ' bytes';
    panel.setAttribute('aria-busy', String(procesando(actual)));
    botones.descargar.textContent = archivo ? 'Guardar archivo' : 'Descargar';
    botones.compartir.textContent = archivo ? 'Abrir selector para compartir' : 'Compartir…';
    botones.compartir.hidden = terminado || !(archivo ? comparte(archivo) : soportaCompartir());
    botones.descargar.hidden = terminado;
    botones.descargar.setAttribute('aria-disabled', String(procesando(actual)));
    botones.compartir.setAttribute('aria-disabled', String(procesando(actual)));
    botones.cancelar.textContent = terminado ? 'Cerrar' : 'Cancelar';
    estado.textContent = actual.mensaje;
  }
  function marcarRetirado(id) {
    retirados.add(id);
    if (retirados.size > 32) retirados.delete(retirados.values().next().value);
  }
  function limpiar() {
    if (actual) {
      marcarRetirado(actual.meta.id);
      w.clearTimeout(actual.temporizador);
      actual.control.abort();
      actual.archivo = null;
    }
    actual = null;
    actualizar();
  }
  function notificarRetirada(a) {
    if (!a || a.retirada) return;
    a.retirada = true;
    try { Promise.resolve(retirar?.(a.oferta)).catch(()=>{}); } catch { /* sin otro efecto */ }
  }
  function terminar(conFoco = true) {
    const a = actual;
    const devolverFoco = conFoco && visible() && !!a && panel.contains(d.activeElement);
    limpiar();
    if (devolverFoco && a.enfoque?.isConnected) a.enfoque.focus({preventScroll:true});
    notificarRetirada(a);
  }
  function ofrecer(oferta) {
    const meta = metadatos(oferta);
    if (!meta || desmontado || retirados.has(meta.id)) return false;
    if (actual?.meta.id === meta.id) {
      viva(actual); // Un snapshot repetido nunca renueva el plazo.
      return false;
    }
    if (!visible()) {
      terminar(false);
      marcarRetirado(meta.id);
      notificarRetirada({oferta});
      return false;
    }
    const previo = actual;
    limpiar();
    actual = {meta,oferta,control:new w.AbortController(),enfoque:previo?.enfoque ?? d.activeElement,
      mensaje:'Elige qué hacer. Nada se guarda ni se envía automáticamente.',archivo:null,
      cargando:false,selector:false,terminado:false,retirada:false,
      vence:w.performance.now()+VIGENCIA_MS,temporizador:null};
    caducidad(actual);
    actualizar();
    return true;
  }
  async function preparar(accion,nodo) {
    const a = actual;
    if (!viva(a) || procesando(a) || a.terminado || (accion === 'compartir' && !soportaCompartir())) return;
    a.cargando = true;
    a.mensaje = 'Preparando el archivo en este navegador…';
    actualizar();
    try {
      const b = await materializar(a.oferta,{signal:a.control.signal});
      if (!viva(a)) return;
      if (!(b instanceof w.Blob) || b.size !== a.meta.bytes) throw new TypeError('Archivo incompleto');
      a.archivo = b instanceof w.File && b.name === a.meta.nombre && b.type === a.meta.tipo
        ? b : new w.File([b],a.meta.nombre,{type:a.meta.tipo,lastModified:0});
      a.mensaje = accion === 'compartir' && !comparte(a.archivo)
        ? 'El navegador no puede compartir este tipo. Puedes guardarlo si quieres.'
        : 'Listo. Confirma la acción para guardar o abrir el selector del navegador.';
    } catch {
      if (!viva(a)) return;
      completar(a,'No se pudo preparar el archivo. Vuelve a compartirlo desde Android.');
    } finally {
      if (viva(a)) {
        a.cargando = false;
        actualizar();
        if (a.archivo && botones.compartir.hidden && d.activeElement === nodo && nodo === botones.compartir)
          botones.descargar.focus({preventScroll:true});
      }
    }
  }
  function soltarEnlace(url) {
    const t = enlaces.get(url);
    if (t !== undefined) { w.clearTimeout(t); enlaces.delete(url); w.URL.revokeObjectURL(url); }
  }
  function completar(a,mensaje) {
    if (!viva(a)) return;
    a.archivo = null;
    a.terminado = true;
    a.mensaje = mensaje;
    marcarRetirado(a.meta.id);
    actualizar();
    botones.cancelar.focus({preventScroll:true});
    notificarRetirada(a);
  }
  function descargar() {
    const a = actual;
    if (!viva(a) || !a.archivo || procesando(a) || a.terminado) return;
    let url;
    try {
      // No se permite abrir/navegar un documento activo suministrado por el invitado.
      const bruto = new w.Blob([a.archivo],{type:'application/octet-stream'});
      url = w.URL.createObjectURL(bruto);
      enlaces.set(url,w.setTimeout(()=>soltarEnlace(url),15_000));
      const link = crear('a');
      link.href = url;
      link.download = a.meta.nombre;
      link.rel = 'noopener';
      link.hidden = true;
      panel.append(link);
      try {
        if (!viva(a)) { soltarEnlace(url); return; }
        link.click();
      } finally { link.remove(); }
      completar(a,'Se solicitó guardar el archivo.');
    } catch {
      if (url) soltarEnlace(url);
      a.mensaje = 'El navegador no pudo iniciar la descarga.';
      actualizar();
    }
  }
  function compartir() {
    const a = actual;
    if (!viva(a) || !a.archivo || procesando(a) || a.terminado || !comparte(a.archivo)) return;
    a.selector = true;
    actualizar();
    // Es deliberadamente síncrona hasta la llamada a share: no se interponen
    // promesas del worker que consuman la activación transitoria del usuario.
    if (!viva(a)) return;
    let peticion;
    try { peticion = w.navigator.share({files:[a.archivo]}); }
    catch (e) { peticion = Promise.reject(e); }
    Promise.resolve(peticion).then(
      () => { if (viva(a)) { a.selector = false; completar(a,'El archivo se entregó al selector del navegador.'); } },
      e => {
        if (!viva(a)) return;
        a.selector = false;
        a.mensaje = e?.name === 'AbortError' ? 'No se compartió el archivo.' :
          'El navegador no pudo compartir el archivo. Puedes guardarlo si quieres.';
        actualizar();
      });
  }
  d.addEventListener('visibilitychange',()=>{ if (!visible()) terminar(false); },{signal:vida.signal});
  w.addEventListener('pagehide',()=>terminar(false),{signal:vida.signal});
  panel.addEventListener('keydown',e=>{
    if (e.isTrusted && e.key === 'Escape' && actual) { e.preventDefault(); terminar(); }
  },{signal:vida.signal});
  function desmontar() {
    if (desmontado) return;
    desmontado = true;
    limpiar();
    vida.abort();
    for (const url of enlaces.keys()) soltarEnlace(url);
    panel.remove();
  }
  return Object.freeze({ofrecer,limpiar,desmontar});
}
