// Host-neutral Android emulator toolbar. The mounted host keeps ownership of
// the rendering surface, WASM worker, registry and OPFS lifecycle.
export const emulatorActions = Object.freeze({
  power: 'Apagar', restart: 'Reiniciar', back: 'Atrás Android',
  openLast: 'Abrir última APK', permissions: 'Permisos', reload: 'Recargar APK',
  locale: 'Idioma', screenSize: 'Tamaño de pantalla', fullscreen: 'Pantalla completa',
  dex: 'DEX avanzado', menu: 'Menú Android', buildRun: 'Compilar y abrir',
});

export function mountEmulatorControls(root, adapters, { existing = null, reportStatus = null, interruptPower = false } = {}) {
  if (!root || !adapters?.state || !adapters?.actions ||
      typeof adapters.state.read !== 'function' || typeof adapters.state.subscribe !== 'function')
    throw new TypeError('Se requieren raíz, estado y acciones del anfitrión.');
  const {state, actions, compiler, registry, storage} = adapters;
  const doc = root.ownerDocument;
  const toolbar = doc.createElement('div');
  toolbar.setAttribute('role', 'toolbar');
  toolbar.setAttribute('aria-label', 'Controles del emulador Android');
  const status = doc.createElement('p');
  status.setAttribute('role', 'status');
  const nodes = new Map();
  const listeners = new AbortController();
  const running = new Set();
  let disposed = false;
  // Async operations belong to the host; it can honor signal on teardown.
  // This component never stores APK data or passes ROM paths across hosts.
  const context = Object.freeze({registry, storage, signal: listeners.signal});
  const handler = key => key === 'buildRun' ? compiler?.buildRun : actions[key];
  const supported = key => typeof handler(key) === 'function';
  // Power may cancel an in-flight open on hosts whose owner already supports
  // cancellation. A second power action is never admitted while it is running.
  const ocupado = key => running.size > 0 &&
    !(key === 'power' && interruptPower === true && !running.has('power'));
  function refresh() {
    if (disposed) return;
    const enabled = state.read()?.enabled ?? {};
    for (const [key, button] of nodes) {
      const available = supported(key);
      // Never blur a host-owned focused control by disabling it mid-click.
      // run() still rejects concurrent activation, while the host keeps focus.
      button.disabled = (!existing && ocupado(key)) || !available || enabled[key] !== true;
      if (!existing || !available)
        button.title = available ? '' : 'No disponible en este modo';
    }
  }
  async function run(key) {
    if (disposed || ocupado(key) || !supported(key) || state.read()?.enabled?.[key] !== true) return;
    running.add(key);
    if (!existing) status.textContent = '';
    refresh();
    try {
      if (key === 'buildRun') await compiler.buildRun(context);
      else await actions[key](context);
    } catch {
      // Do not expose internal host paths, package metadata or diagnostic logs.
      if (!disposed) {
        const message = 'No se pudo completar: ' + emulatorActions[key] + '.';
        if (reportStatus) reportStatus(message);
        else status.textContent = message;
      }
    } finally {
      running.delete(key);
      refresh();
    }
  }
  for (const [key, label] of Object.entries(emulatorActions)) {
    const button = existing ? existing[key] : doc.createElement('button');
    if (!button) continue;
    if (!root.contains(button) && existing) throw new TypeError('El botón debe pertenecer a la raíz.');
    if (!existing) {
      button.type = 'button';
      button.dataset.emulatorAction = key;
      button.textContent = label;
    }
    button.addEventListener('click', () => { void run(key); }, {signal: listeners.signal});
    if (!existing) toolbar.append(button);
    nodes.set(key, button);
  }
  const unsubscribe = state.subscribe(refresh);
  if (typeof unsubscribe !== 'function') {
    listeners.abort();
    throw new TypeError('La suscripción al estado debe permitir desconectar.');
  }
  refresh();
  if (!existing) root.append(toolbar, status);
  return Object.freeze({
    dispose() {
      if (disposed) return;
      disposed = true;
      listeners.abort();
      try { unsubscribe(); }
      finally { toolbar.remove(); status.remove(); }
    }
  });
}

// The native interpreter treats a final decimal suffix as an indexed row.
// Use a separate guarded command, never the unversioned generic click.
export function destinoFilaAndroid(vista){
  return typeof vista==="string"&&/:\d+$/.test(vista);
}

// El estado crudo del intérprete no contiene necesariamente dialogoVista (que
// es una capa preparada por el pintor). La última entrada es la única activa.
export function dialogoModeloAndroid(modelo) {
  const pila=modelo?.ejecucion?.dialogos;
  return (Array.isArray(pila)&&pila.length?pila.at(-1):
    modelo?.ejecucion?.dialogo||modelo?.dialogo||modelo?.dialogoVista)||null;
}

// Solo rutas declaradas por el diálogo superior; nunca vistas de Activity
// ni campos editables. La revisión de la máquina se verifica en el hospedador.
export function dialogoAutorizaAccion(modelo, vista) {
  const d=dialogoModeloAndroid(modelo);
  if(!d||typeof vista!=="string")return false;
  if(/^dialogo\/afuera-[1-9]\d{0,19}$/.test(vista))return vista===d.cancelarFuera;
  if(!/^dialogo\/(positivo|negativo|neutro|item-[0-9]{1,9}|vista-[0-9a-f]{8})$/.test(vista))return false;
  const tipo=vista.slice("dialogo/".length);
  return Array.isArray(d.botones)&&d.botones.filter(b=>b?.tipo===tipo&&typeof b.texto==="string").length===1;
}

// Modal geometry is taken only from the current painted frame. A modal still
// captures clicks outside its controls; those clicks never reach the Activity below.
export function objetivoDialogoAndroid(dibujo, {x,y} = {}) {
  if (!dibujo?.modelo?.dialogoVista) return null;
  const zonas = dibujo.dialogo?.zonas;
  const zona = Number.isFinite(x) && Number.isFinite(y) && Array.isArray(zonas)
    ? zonas.find(z => x >= z.x && x < z.x + z.ancho && y >= z.y && y < z.y + z.alto) : null;
  // A background tap may cancel only the dialog painted in this frame.
  const contiene = r => r && x >= r.x && x < r.x + r.ancho && y >= r.y && y < r.y + r.alto;
  const {fondo,limites} = dibujo.dialogo || {};
  const cancelar = dibujo.modelo.dialogoVista.cancelarFuera;
  if (!zona && limites && contiene(fondo) && !contiene(limites) &&
      typeof cancelar === 'string' && /^dialogo\/afuera-[1-9]\d{0,19}$/.test(cancelar)) {
    return {zona:null,cancelar};
  }
  return {zona:zona ?? null};
}

// The same Android viewport may bind to a canvas already owned by an editor.
// Painting never opens/closes an APK or listens for input: those remain host
// decisions. A failed/cleared frame cannot subsequently receive a hit.
export function montarVisorAndroid(canvas, { pintar, geometria } = {}) {
  if (!canvas || typeof pintar !== 'function')
    throw new TypeError('Se requiere un lienzo Android y su pintor.');
  let dibujo = null;
  return Object.freeze({
    pintar(modelo, opciones) {
      dibujo = null;
      const siguiente = pintar(canvas, modelo, opciones);
      if (!siguiente || !Number.isFinite(siguiente.ancho) || siguiente.ancho <= 0 ||
          !Number.isFinite(siguiente.alto) || siguiente.alto <= 0) return siguiente;
      geometria?.(canvas, siguiente);
      dibujo = siguiente;
      return dibujo;
    },
    limpiar() { dibujo = null; },
    dibujo: () => dibujo,
    punto({clientX, clientY}) {
      if (!dibujo?.valida || !Number.isFinite(clientX) || !Number.isFinite(clientY)) return null;
      const rect = canvas.getBoundingClientRect();
      if (!(rect.width > 0) || !(rect.height > 0)) return null;
      return {x: (clientX - rect.left) * dibujo.ancho / rect.width,
        y: (clientY - rect.top) * dibujo.alto / rect.height};
    },
  });
}

// The dialog only coordinates lifecycle and focus. Permission decisions,
// identity and persistence always belong to the host adapter.
export function montarDialogoPermisosAndroid(boton, dialogo, { preparar, alCerrar, alError, primerFoco, soloConfiable = true } = {}) {
  if (!boton || !dialogo?.id || typeof preparar !== 'function')
    throw new TypeError('Faltan los controles del diálogo de permisos Android.');
  const eventos = new AbortController();
  const {signal} = eventos;
  let revision = 0, pendiente = false;
  const abierto = () => dialogo.open || dialogo.hasAttribute('open');
  boton.setAttribute('aria-haspopup', 'dialog');
  boton.setAttribute('aria-controls', dialogo.id);
  boton.setAttribute('aria-expanded', 'false');
  function restablecer() {
    boton.setAttribute('aria-expanded', 'false');
    alCerrar?.();
    if (!signal.aborted && boton.isConnected) {
      const plegado = boton.closest('details:not([open])');
      if (plegado) plegado.querySelector(':scope > summary')?.focus();
      else if (!boton.disabled) boton.focus();
    }
  }
  function cerrar() {
    ++revision;
    pendiente = false;
    if (!abierto()) return;
    if (typeof dialogo.close === 'function') dialogo.close();
    else {
      dialogo.removeAttribute('open');
      dialogo.hidden = true;
    }
    restablecer();
  }
  dialogo.addEventListener('close', () => {
    if (!abierto() && boton.getAttribute('aria-expanded') === 'true') restablecer();
  }, {signal});
  boton.addEventListener('click', async evento => {
    evento.preventDefault();
    if ((soloConfiable && !evento.isTrusted) || boton.disabled || pendiente || abierto()) return;
    const intento = ++revision;
    pendiente = true;
    try {
      const listo = await preparar({vigente: () => intento === revision && !signal.aborted});
      if (!listo || intento !== revision || signal.aborted || abierto() || boton.disabled || !boton.isConnected) return;
      boton.closest('details')?.removeAttribute('open');
      if (typeof dialogo.showModal === 'function') dialogo.showModal();
      else { dialogo.hidden = false; dialogo.setAttribute('open', ''); }
      boton.setAttribute('aria-expanded', 'true');
      primerFoco?.()?.focus();
    } catch (error) {
      if (intento === revision && !signal.aborted) alError?.(error);
    } finally {
      if (intento === revision) pendiente = false;
    }
  }, {signal});
  return Object.freeze({ cerrar, dispose() { eventos.abort(); cerrar(); } });
}

// The host selects and authorizes artifacts; this lifecycle rejects a result
// associated with an obsolete live session.
export async function actualizarRecursosEnSesion(identidad, {vigente, obtener, aplicar}) {
  const comprobar = () => {
    if (!identidad || !vigente(identidad)) throw Error('La sesión cambió.');
  };
  comprobar();
  const artefacto = await obtener(identidad);
  comprobar();
  const resultado = await aplicar(identidad, artefacto, comprobar);
  comprobar();
  return resultado;
}

// These are viewport dimensions. They never describe or change guest resolution.
export const tamanosAndroid = Object.freeze({
  '360x640': Object.freeze({ancho:360, alto:640}),
  '411x823': Object.freeze({ancho:411, alto:823}),
});
export const limitesTamanoAndroid = Object.freeze({
  ancho: Object.freeze({min:200, max:1600}),
  alto: Object.freeze({min:240, max:2000}),
});
const ejeValido = (eje, n) => Number.isInteger(n) &&
  n >= limitesTamanoAndroid[eje].min && n <= limitesTamanoAndroid[eje].max;
export function tamanoAndroidValido(ancho, alto) {
  return ejeValido('ancho', ancho) && ejeValido('alto', alto);
}
export function presetTamanoAndroid({ancho, alto}) {
  const clave = `${ancho}x${alto}`;
  return Object.hasOwn(tamanosAndroid, clave) ? clave : 'personalizado';
}

export function montarSelectorTamanoAndroid({select, personalizada, ancho, alto, estado, ayuda,
    confirmar, medida, aplicar, personalizar} = {}) {
  const abortar = new AbortController();
  const opciones = {signal:abortar.signal};
  for (const [eje, campo] of [['ancho', ancho], ['alto', alto]]) {
    campo.min = String(limitesTamanoAndroid[eje].min);
    campo.max = String(limitesTamanoAndroid[eje].max);
    campo.step = '1';
    if (ayuda?.id) campo.setAttribute('aria-describedby', ayuda.id);
  }
  if (ayuda?.id) select.setAttribute('aria-describedby', ayuda.id);
  select.addEventListener('change', () => {
    estado.textContent = '';
    for (const campo of [ancho,alto]) campo.removeAttribute('aria-invalid');
    if (select.value === 'personalizado') {
      personalizada.hidden = false;
      const m = medida();
      ancho.value = String(m.ancho); alto.value = String(m.alto);
      personalizar?.();
    } else if (Object.hasOwn(tamanosAndroid, select.value)) {
      personalizada.hidden = true;
      aplicar(tamanosAndroid[select.value]);
    }
  }, opciones);
  function editar(evento) {
    evento.preventDefault();
    const candidato = {ancho:ancho.valueAsNumber, alto:alto.valueAsNumber};
    for (const [eje, campo] of [['ancho', ancho], ['alto', alto]]) {
      if (ejeValido(eje, candidato[eje])) campo.removeAttribute('aria-invalid');
      else campo.setAttribute('aria-invalid','true');
    }
    if (!tamanoAndroidValido(candidato.ancho,candidato.alto)) {
      estado.textContent = 'Usa valores enteros dentro de los límites.';
      return;
    }
    aplicar(candidato);
    estado.textContent = 'Tamaño aplicado';
  }
  if (confirmar) {
    confirmar.addEventListener('submit',editar,opciones);
    confirmar.addEventListener('invalid',evento => {
      evento.target.setAttribute('aria-invalid','true');
      estado.textContent = 'Usa valores enteros dentro de los límites.';
    },
      {signal:abortar.signal,capture:true});
  } else {
    ancho.addEventListener('change',editar,opciones);
    alto.addEventListener('change',editar,opciones);
  }
  return () => abortar.abort();
}

// One pointer lifecycle for live Android screens. The hosts only translate
// deltas and guest operations; neither binds an independent pointer surface.
export function montarGestosAndroid(canvas, adaptador, signal) {
  let gesto = null;
  const opciones = {signal};
  const noPasivo = {signal, passive:false};
  // El navegador no debe cancelar un arrastre Android al empezar a mover la página
  // anfitriona. Solo reclama el lienzo activo: las pestañas y el editor siguen desplazándose.
  const accionAnterior = canvas.style?.touchAction;
  if (canvas.style) canvas.style.touchAction = "none";

  const cancelar = () => { gesto = null; };
  canvas.addEventListener("pointerdown", e => {
    // isPrimary identifies the pointer, not the pressed button. A mouse's
    // secondary/middle clicks (or a pen barrel click) are not Android taps.
    if (e.button !== 0 || adaptador.admite?.(e) === false || gesto) return;
    if (adaptador.inmediato?.(e)) {
      adaptador.pulsar?.(e);
      return;
    }
    gesto = {id:e.pointerId, x:e.clientX, y:e.clientY, inicio:e.timeStamp, movido:false};
    gesto.datos = adaptador.preparar?.(e, gesto);
    try { canvas.setPointerCapture(e.pointerId); } catch { /* El navegador puede negar la captura. */ }
  }, opciones);
  canvas.addEventListener("pointermove", e => {
    if (!gesto || gesto.id !== e.pointerId || adaptador.admiteMover?.(e) === false) return;
    const dx = e.clientX - gesto.x, dy = e.clientY - gesto.y;
    gesto.movido ||= (adaptador.esArrastre ?? ((x,y) => Math.hypot(x,y) > 8))(dx,dy);
    if (gesto.movido) adaptador.mover?.(e, gesto, dx, dy);
  }, noPasivo);
  canvas.addEventListener("pointerup", async e => {
    if (!gesto || gesto.id !== e.pointerId) return;
    const g = gesto;
    cancelar();
    // Chorded mouse buttons can send pointerup only on the last release.
    // A non-primary release must not turn an unfinished primary gesture into a tap.
    if (e.button !== 0) {
      adaptador.cancelar?.(e);
      return;
    }
    adaptador.soltar?.(e, g);
    if (g.movido) {
      if (adaptador.arrastrar?.(e, g)) return;
    } else await adaptador.pulsar?.(e, g);
    adaptador.despues?.(e, g);
  }, opciones);
  const perder = e => {
    if (!gesto || gesto.id !== e.pointerId) return;
    cancelar();
    adaptador.cancelar?.(e);
  };
  canvas.addEventListener("pointercancel", perder, opciones);
  canvas.addEventListener("lostpointercapture", perder, opciones);
  canvas.addEventListener("keydown", e => adaptador.tecla?.(e), opciones);
  canvas.addEventListener("wheel", e => {
    if (adaptador.admiteRueda?.(e) === false || !adaptador.rueda) return;
    e.preventDefault();
    adaptador.rueda(e);
  }, noPasivo);
  signal?.addEventListener("abort", () => {
    cancelar();
    if (canvas.style?.touchAction === "none") canvas.style.touchAction = accionAnterior;
  }, {once:true});
  return Object.freeze({cancelar, actual:() => gesto});
}

// Default Android component: bind the host's existing canvas and toolbar to
// one lifetime. The host owns workers, guest sessions, OPFS and layout/input
// policy; mounting this component never opens an APK or creates an iframe.
const componentesAndroid = new WeakMap();
export function montarAndroidPredeterminado({canvas, visor, raizControles, controles, interfaz, gestos} = {}) {
  if (!canvas?.ownerDocument || raizControles?.ownerDocument !== canvas.ownerDocument ||
      componentesAndroid.has(canvas))
    throw new TypeError('La superficie Android necesita su propio lienzo y controles.');
  const eventos = new AbortController();
  const {signal} = eventos;
  const pantalla = montarVisorAndroid(canvas, visor);
  const puntero = gestos ? montarGestosAndroid(canvas, gestos, signal) : null;
  const barra = mountEmulatorControls(raizControles, {
    ...controles,
    state:{
      ...controles.state,
      read:()=>canvas.isConnected && raizControles.isConnected ? controles.state.read() : {enabled:{}},
    },
  }, interfaz);
  const componente = Object.freeze({
    pintar:(modelo, opciones) => signal.aborted ? null : pantalla.pintar(modelo, opciones),
    limpiar:pantalla.limpiar,
    puntero,
    dibujo:pantalla.dibujo,
    punto:evento => signal.aborted || !canvas.isConnected ? null : pantalla.punto(evento),
    dispose() {
      if (signal.aborted) return;
      eventos.abort();
      pantalla.limpiar();
      try { barra.dispose(); }
      finally { componentesAndroid.delete(canvas); }
    },
  });
  componentesAndroid.set(canvas, componente);
  canvas.ownerDocument.defaultView?.addEventListener('pagehide', e => {
    if (!e.persisted) componente.dispose();
  }, {signal});
  return componente;
}


// Guest package inventory. Hosts supply only previously verified local metadata;
// persistence and credentials belong to each host, not the embedded emulator.
const sumaIconoValida = /^[0-9a-f]{64}$/;
// The PNG decoder has a separate eight-icon limit in Go. The source
// catalog also feeds local APK preparation for rows farther down the list.
const tamApkMax = 4 * 1024 * 1024;
const tamCatalogoMax = 8 * 1024 * 1024;
const cantCatalogoMax = 32;

function fichasPorPaquete(fichas, actual) {
  const mapa = new Map();
  for (const f of [...fichas, actual]) {
    if (!f || typeof f.paquete !== 'string' || !f.paquete || typeof f.etiqueta !== 'string' || !f.etiqueta) continue;
    mapa.set(f.paquete, f);
  }
  return mapa;
}

export function conInventarioAndroid(rom, fichas, actual, iconos = []) {
  const apps = new Map();
  for (const f of fichasPorPaquete(fichas, actual).values())
    apps.set(f.paquete, {paquete:f.paquete, etiqueta:f.etiqueta, actividad:f.actividad || ''});
  for (const i of iconos) {
    const fila = apps.get(i.paquete);
    if (fila && sumaIconoValida.test(i.sha256)) fila.iconoSha256 = i.sha256;
  }
  return { ...rom, apps:[...apps.values()] };
}

export async function iconosDeInventarioAndroid(fichas, actual, cargar) {
  const iconos = [], vistos = new Set();
  let restante = tamCatalogoMax, intentos = 0;
  for (const f of fichasPorPaquete(fichas, actual).values()) {
    if (intentos >= cantCatalogoMax || restante < 4) break;
    if (!sumaIconoValida.test(f.sha256) || vistos.has(f.sha256) ||
        !Number.isInteger(f.bytes) || f.bytes < 4 || f.bytes > tamApkMax || f.bytes > restante) continue;
    intentos++;
    try {
      const datos = f.datos ?? await cargar(f.sha256, f);
      if (!(datos instanceof Uint8Array) || datos.length !== f.bytes) continue;
      restante -= datos.length;
      vistos.add(f.sha256);
      iconos.push({paquete:f.paquete, sha256:f.sha256, datos});
    } catch { /* A missing or corrupt APK is never an icon source. */ }
  }
  return iconos;
}

export function catalogoIconosAndroid(nonce, iconos) {
  if (!/^[0-9a-f]{32}$/.test(nonce) || !Array.isArray(iconos) ||
      !iconos.length || iconos.length > cantCatalogoMax) throw new Error('catálogo efímero inválido');
  const datos = new Map();
  let total = 0;
  for (const i of iconos) {
    if (!i || !sumaIconoValida.test(i.sha256) || datos.has(i.sha256) ||
        !(i.datos instanceof Uint8Array) || i.datos.length < 4 || i.datos.length > tamApkMax ||
        (total += i.datos.length) > tamCatalogoMax) throw new Error('iconos locales inválidos');
    datos.set(i.sha256, i.datos);
  }
  return {nonce, datos};
}


// Only fixed diagnostic categories cross into host UI. Guest text is never rendered.
export function resumenLimitacionesAndroid(modelo) {
  const e = modelo?.ejecucion;
  const en = (valores, prueba) => Array.isArray(valores) && valores.some(prueba);
  const motivos = [];
  if (en(e?.diagnosticos, d => d?.categoria === 'api-aproximada'))
    motivos.push('La app usó funciones de Android que el emulador simula parcialmente.');
  if (en(e?.diagnosticos, d => d?.categoria === 'api-rechazada'))
    motivos.push('El emulador no ejecutó alguna función de Android solicitada por la app.');
  if (en(e?.intentosNativos, n => ['ausente','rechazada','fallida'].includes(n?.estado)))
    motivos.push('La app no pudo cargar alguna de las bibliotecas nativas que pidió.');
  if (en(e?.cortes, c => ['limite_pasos','limite_tareas','limite_pantallas'].includes(c?.tipo)))
    motivos.push('Un límite del emulador interrumpió parte de la ejecución.');
  if (typeof e?.error === 'string' && e.error.length)
    motivos.push('El motor informó de un error al ejecutar la app.');
  return motivos;
}

let secuenciaLimitaciones = 0;
export function montarLimitacionesAndroid(raiz, { id } = {}) {
  const doc = raiz?.ownerDocument;
  if (!doc) throw new TypeError('Falta la raíz de las limitaciones Android.');
  if (id === undefined) {
    do { id = 'limitaciones-android-' + (++secuenciaLimitaciones); }
    while ([id,'abrir-'+id,'titulo-'+id].some(valor=>doc.getElementById(valor)));
  }
  if (typeof id !== 'string' || !/^[a-z][a-z0-9-]*$/.test(id) ||
      [id,'abrir-'+id,'titulo-'+id].some(valor=>doc.getElementById(valor)))
    throw new TypeError('Las limitaciones Android necesitan un ID propio.');
  const boton = doc.createElement('button'), panel = doc.createElement('section');
  const titulo = doc.createElement('h2'), lista = doc.createElement('ul');
  boton.id = 'abrir-' + id;
  boton.type = 'button';
  boton.hidden = true;
  boton.textContent = 'Limitaciones';
  boton.className = 'apkc-abrir-limitaciones';
  boton.setAttribute('popovertarget', id);
  panel.id = id;
  panel.className = 'apkc-limitaciones';
  panel.setAttribute('popover', '');
  titulo.id = 'titulo-' + id;
  titulo.textContent = 'Limitaciones de esta sesión';
  panel.setAttribute('aria-labelledby', titulo.id);
  panel.append(titulo, lista);
  raiz.append(boton, panel);
  let clave = '', cerrado = false;

  return Object.freeze({
    actualizar(modelo) {
      if (cerrado) return;
      const motivos = resumenLimitacionesAndroid(modelo), nueva = motivos.join('|');
      if (nueva === clave) return;
      clave = nueva;
      if (!motivos.length && panel.matches(':popover-open')) panel.hidePopover();
      boton.hidden = !motivos.length;
      boton.textContent = motivos.length ? 'Limitaciones (' + motivos.length + ')' : 'Limitaciones';
      lista.replaceChildren(...motivos.map(texto => {
        const fila = doc.createElement('li');
        fila.textContent = texto;
        return fila;
      }));
    },
    dispose() {
      if (cerrado) return;
      cerrado = true;
      if (panel.matches(':popover-open')) panel.hidePopover();
      panel.remove(); boton.remove();
    },
  });
}

// The guest publishes ordered console lines in its model. Read this channel
// only; never copy the model's captures, shared preferences, terminal payload,
// input fields, host console, compiler output or physical-device logs.
const MAX_LINEAS_INVITADO=250, MAX_TEXTO_INVITADO=2048, MAX_TEXTO_TOTAL_INVITADO=65536, MAX_AVISOS_INVITADO=20;
const nivelesInvitado=Object.freeze({"Log.e":"error","Log.wtf":"error","Log.w":"aviso",
  "Log.i":"info","Log.d":"depuracion","Log.v":"depuracion","print":"salida",
  "println":"salida","log":"salida","Toast":"interfaz","Snackbar":"interfaz"});
function textoRegistroInvitado(texto) {
  if(typeof texto!=="string")return "";
  const acotado=texto.slice(0,MAX_TEXTO_INVITADO).replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/g,"�");
  return texto.length>MAX_TEXTO_INVITADO?acotado+"…":acotado;
}
export function crearRegistroInvitadoAndroid() {
  let sesion=null,lineas=[],errores=[],ultimoModelo=null,ultimoError=false,omitidas=0;
  function actualizar(estado) {
    if(!estado||typeof estado!=="object")return;
    if(typeof estado.sesion==="string"&&estado.sesion&&estado.sesion!==sesion){
      sesion=estado.sesion;lineas=[];errores=[];omitidas=0;ultimoModelo=null;ultimoError=false;
    }
    const modelo=estado.modelo?.ejecucion;
    if(!sesion||!modelo||modelo===ultimoModelo)return;
    ultimoModelo=modelo;
    const consola=Array.isArray(modelo.consola)?modelo.consola:null;
    // Model snapshots are cumulative for this execution. Replacing the
    // bounded tail, rather than appending snapshots, avoids duplicate lines
    // during redraws. The guest's sequence is the observed order, not a time.
    if(consola){
    const vistas=new Set(),nuevas=[];
    let descartadas=Math.max(0,consola.length-MAX_LINEAS_INVITADO);
    for(const l of consola.slice(-MAX_LINEAS_INVITADO)) {
      if(!l||typeof l.origen!=="string"||!Object.hasOwn(nivelesInvitado,l.origen)||
         typeof l.texto!=="string"||!Number.isSafeInteger(l.secuencia)||l.secuencia<1||vistas.has(l.secuencia)){
        descartadas++;continue;
      }
      vistas.add(l.secuencia);
      nuevas.push({secuencia:l.secuencia,origen:l.origen,nivel:nivelesInvitado[l.origen],texto:textoRegistroInvitado(l.texto)});
    }
    lineas=nuevas.sort((a,b)=>a.secuencia-b.secuencia);
    let largo=lineas.reduce((n,l)=>n+l.texto.length,0);
    while(largo>MAX_TEXTO_TOTAL_INVITADO&&lineas.length){
      largo-=lineas.shift().texto.length;descartadas++;
    }
    omitidas=descartadas;
    }
    // The raw interpreter diagnostic can contain internal paths or guest
    // data; the shared limitations panel already classifies it. Keep a
    // bounded marker of each transition into error, not the raw diagnostic.
    const error=typeof modelo.error==="string"&&!!modelo.error;
    if(error&&!ultimoError) {
      errores.push("El intérprete informó un error. Consulta las limitaciones de esta sesión.");
      if(errores.length>MAX_AVISOS_INVITADO)errores.shift();
    }
    ultimoError=error;
  }
  return Object.freeze({
    actualizar,
    estado:()=>({sesion,lineas:lineas.map(l=>({...l})),errores:[...errores],omitidas}),
    limpiar(){sesion=null;lineas=[];errores=[];omitidas=0;ultimoModelo=null;ultimoError=false;},
  });
}

// A collapsed, filtered view is shared by both hosts. Keep text in memory
// while collapsed and do not repaint its DOM until the user opens it.
export function montarRegistroInvitadoAndroid(root) {
  if(!root?.ownerDocument)throw new TypeError("Falta la raíz del registro Android.");
  const d=root.ownerDocument, detalle=d.createElement("details"), resumen=d.createElement("summary"),
    etiqueta=d.createElement("label"), filtro=d.createElement("select"), salida=d.createElement("pre"),
    avisos=d.createElement("ul"), estado=d.createElement("p");
  detalle.className="apkc-registro-invitado";detalle.hidden=true;
  resumen.textContent="Registro de la app";
  etiqueta.textContent="Filtrar registro ";
  for(const [valor,titulo] of [["todos","Todos"],["error","Errores"],["aviso","Avisos"],["info","Información"],
    ["depuracion","Depuración"],["salida","Salida estándar"],["interfaz","Interfaz"]]){
    const o=d.createElement("option");o.value=valor;o.textContent=titulo;filtro.append(o);
  }
  etiqueta.append(filtro);
  salida.setAttribute("aria-label","Salida de la aplicación invitada");
  avisos.setAttribute("aria-label","Errores del intérprete");
  estado.setAttribute("role","status");
  detalle.append(resumen,etiqueta,estado,salida,avisos);root.append(detalle);
  const registro=crearRegistroInvitadoAndroid(),control=new AbortController();
  let anterior="",desmontado=false;
  function pintar() {
    if(desmontado||!detalle.open)return;
    const s=registro.estado(),fil=filtro.value;
    const filas=s.lineas.filter(l=>fil==="todos"||l.nivel===fil);
    const texto=filas.map(l=>l.secuencia+" ["+l.origen+"] "+l.texto).join("\n");
    const clave=JSON.stringify([texto,s.errores,s.omitidas,fil,s.sesion]);
    if(clave===anterior)return;anterior=clave;
    salida.textContent=texto;
    estado.textContent=filas.length+" líneas de la app"+(s.omitidas?" · "+s.omitidas+" omitidas por límites o formato":"")+
      ". Registro local del modelo; no es Logcat del sistema.";
    avisos.replaceChildren();
    if(fil==="todos"||fil==="error")for(const error of s.errores){
      const li=d.createElement("li");li.textContent=error;avisos.append(li);
    }
  }
  filtro.addEventListener("change",pintar,{signal:control.signal});
  detalle.addEventListener("toggle",pintar,{signal:control.signal});
  return Object.freeze({
    actualizar(s){
      if(desmontado)return;
      registro.actualizar(s);
      const foto=registro.estado();
      detalle.hidden=foto.lineas.length===0&&foto.errores.length===0;
      const titulo="Registro de la app ("+foto.lineas.length+(foto.errores.length?" · "+foto.errores.length+" errores":"")+")";
      if(resumen.textContent!==titulo)resumen.textContent=titulo;
      pintar();
    },
    dispose(){if(desmontado)return;desmontado=true;control.abort();registro.limpiar();detalle.remove();},
  });
}
