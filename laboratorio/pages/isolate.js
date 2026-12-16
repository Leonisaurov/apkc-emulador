const button = document.querySelector('#abrir');
const status = document.querySelector('#estado');
async function prepare() {
  if (crossOriginIsolated) return;
  button.disabled = true;
  status.textContent = 'Preparando el aislamiento local de Android…';
  try {
    const sw = navigator.serviceWorker;
    if (!sw) throw new Error('El navegador no permite service workers.');
    const key = 'apkc-pages-isolation:' + new URL('./', location.href).pathname;
    // At most one automatic reload. Do not take over this origin or sibling sites.
    if (sessionStorage.getItem(key)) {
      sessionStorage.removeItem(key);
      throw new Error('El navegador no aplicó COOP/COEP. Recarga la página o usa Chromium.');
    }
    const controller = new Promise(resolve => sw.addEventListener('controllerchange', resolve, {once: true}));
    await sw.register('./isolate-sw.js', {scope: './'});
    if (!sw.controller) {
      let timeout;
      try {
        await Promise.race([controller, new Promise((_, reject) => {
          timeout = setTimeout(() => reject(new Error('Tiempo de espera al activar el aislamiento.')), 8000);
        })]);
      } finally { clearTimeout(timeout); }
    }
    sessionStorage.setItem(key, '1');
    location.reload();
  } catch (error) {
    status.textContent = 'No se puede abrir Android: ' + error.message;
  }
}
if (crossOriginIsolated) {
  try { sessionStorage.removeItem('apkc-pages-isolation:' + new URL('./', location.href).pathname); } catch {}
}
prepare();
