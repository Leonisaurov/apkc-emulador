// Add the headers required by the local OPFS/Wasm worker to same-origin
// responses under this repository's Android route. No cache or proxy.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));
self.addEventListener('fetch', event => {
  const url = new URL(event.request.url);
  if (!url.href.startsWith(self.registration.scope)) return;
  if (event.request.method !== 'GET' || event.request.mode === 'no-cors') return;
  event.respondWith(fetch(event.request).then(response => {
    if (response.type === 'opaque' || response.type === 'opaqueredirect' || !response.ok) return response;
    const headers = new Headers(response.headers);
    headers.set('Cross-Origin-Opener-Policy', 'same-origin');
    headers.set('Cross-Origin-Embedder-Policy', 'require-corp');
    return new Response(response.body, {status: response.status, statusText: response.statusText, headers});
  }));
});
