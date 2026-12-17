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

// Default Android component: bind the host's existing canvas and toolbar to
// one lifetime. The host owns workers, guest sessions, OPFS and layout/input
// policy; mounting this component never opens an APK or creates an iframe.
const componentesAndroid = new WeakMap();
export function montarAndroidPredeterminado({canvas, visor, raizControles, controles, interfaz} = {}) {
  if (!canvas?.ownerDocument || raizControles?.ownerDocument !== canvas.ownerDocument ||
      componentesAndroid.has(canvas))
    throw new TypeError('La superficie Android necesita su propio lienzo y controles.');
  const eventos = new AbortController();
  const {signal} = eventos;
  const pantalla = montarVisorAndroid(canvas, visor);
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
