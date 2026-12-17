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
