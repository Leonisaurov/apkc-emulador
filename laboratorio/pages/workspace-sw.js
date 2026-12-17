// Opt in to isolation only within this project. No caching, proxy or sibling scope.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));
const scope = new URL(self.registration.scope);
self.addEventListener('fetch', event => {
  const url = new URL(event.request.url);
  if (url.origin !== scope.origin || !url.pathname.startsWith(scope.pathname)) return;
  const path = url.pathname.slice(scope.pathname.length);
  if (!['', 'index.html', 'home.css', 'workspace.js'].includes(path) &&
      !path.startsWith('android/') && !path.startsWith('java/')) return;
  if (event.request.method !== 'GET' || event.request.mode === 'no-cors') return;
  event.respondWith(fetch(event.request).then(response => {
    if (response.type === 'opaque' || response.type === 'opaqueredirect' || !response.ok) return response;
    const headers = new Headers(response.headers);
    headers.set('Cross-Origin-Opener-Policy', 'same-origin');
    headers.set('Cross-Origin-Embedder-Policy', 'require-corp');
    return new Response(response.body, {status: response.status, statusText: response.statusText, headers});
  }));
});
