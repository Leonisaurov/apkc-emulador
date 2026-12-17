const modes = ['android', 'java'];
const tabs = modes.map(mode => document.querySelector('#tab-' + mode));
const panels = modes.map(mode => document.querySelector('#panel-' + mode));
const tablist = document.querySelector('.tabs');
const direct = document.querySelector('#direct');
const status = document.querySelector('#workspace-status');
const current = () => location.hash === '#java' ? 1 : 0;
let active = -1;

function select(index, record = false) {
  if (active === index) return;
  const moveFocus = document.activeElement === panels[active]?.querySelector('iframe');
  active = index;
  if (record) history.pushState(null, '', '#' + modes[index]);
  for (let i = 0; i < modes.length; i++) {
    const selected = index === i;
    tabs[i].setAttribute('aria-selected', String(selected));
    tabs[i].tabIndex = selected ? 0 : -1;
    panels[i].hidden = !selected;
  }
  // Hide rather than detach: preserve the APK/app instance, OPFS handle and JAR worker.
  if (!panels[index].querySelector('iframe')) {
    const frame = document.createElement('iframe');
    frame.title = index === 0 ? 'Modo Android' : 'Modo Java 8';
    frame.setAttribute('allow', 'cross-origin-isolated; fullscreen');
    frame.src = './' + modes[index] + '/?panel=1';
    panels[index].append(frame);
  }
  if (moveFocus) tabs[index].focus();
}

function start() {
  direct.hidden = true;
  status.hidden = true;
  tablist.hidden = false;
  select(current());
  tabs.forEach((tab, index) => {
    tab.addEventListener('click', () => select(index, true));
    tab.addEventListener('keydown', event => {
      // Manual activation: arrows move focus; Enter/Space activate the native button.
      const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
      const next = event.key === 'Home' ? 0 : event.key === 'End' ? 1 :
        step ? (index + step + tabs.length) % tabs.length : -1;
      if (next < 0) return;
      event.preventDefault();
      tabs.forEach((button, i) => { button.tabIndex = i === next ? 0 : -1; });
      tabs[next].focus();
    });
  });
  tablist.addEventListener('focusout', event => {
    if (tablist.contains(event.relatedTarget)) return;
    tabs.forEach((button, i) => { button.tabIndex = i === active ? 0 : -1; });
  });
  window.addEventListener('popstate', () => select(current()));
  window.addEventListener('hashchange', () => select(current()));
}

async function prepare() {
  const once = 'apkc-pages-workspace:' + new URL('./', location.href).pathname;
  if (crossOriginIsolated) {
    try { sessionStorage.removeItem(once); } catch {}
    start();
    return;
  }
  status.hidden = false;
  status.textContent = 'Preparando el espacio local…';
  try {
    const sw = navigator.serviceWorker;
    if (!sw || sessionStorage.getItem(once)) throw new Error('workspace isolation unavailable');
    let changed;
    const controlled = new Promise(resolve => { changed = resolve; });
    sw.addEventListener('controllerchange', changed, {once: true});
    let timeout;
    try {
      await sw.register('./isolate-sw.js', {scope: './'});
      if (!sw.controller) await Promise.race([controlled, new Promise((_, reject) => {
        timeout = setTimeout(() => reject(new Error('workspace isolation timeout')), 8000);
      })]);
    } finally {
      clearTimeout(timeout);
      sw.removeEventListener('controllerchange', changed);
    }
    sessionStorage.setItem(once, '1');
    // Keep the selected hash but never reload again after an isolation failure.
    location.reload();
  } catch {
    status.textContent = 'No se pudo preparar el espacio compartido. Abre cada modo por separado.';
  }
}
prepare();
