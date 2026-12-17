#!/usr/bin/env python3
"""Exercise the shared panel against a real WASM virtual-permissions fixture."""
import argparse
from functools import partial
from hashlib import sha256
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument("site", type=Path, help="fresh built apkc-emulador site")
parser.add_argument("fixtures", type=Path, help="directory produced by TestEmitBrowserVirtualPermissionFixture")
parser.add_argument("--chromium")
args = parser.parse_args()
site = args.site.resolve(strict=True)
assert site.name == "apkc-emulador"

with ThreadingHTTPServer(("127.0.0.1", 0), partial(SimpleHTTPRequestHandler, directory=site.parent)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    root = f"http://127.0.0.1:{server.server_port}/apkc-emulador/"
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=args.chromium, args=[
            "--no-sandbox", "--disable-background-networking", "--disable-dev-shm-usage",
            "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1, EXCLUDE localhost",
        ])
        for touch in (False, True):
            ctx = browser.new_context(viewport={"width": 390 if touch else 1040, "height": 844}, has_touch=touch)
            ctx.add_init_script(r"""{
              const p = CanvasRenderingContext2D.prototype, fill = p.fillText, clear = p.clearRect;
              window.drawn = new Map();
              window.wire = [];
              const post = Worker.prototype.postMessage;
              Worker.prototype.postMessage = function(m,...extra) {
                wire.push([m.tipo,m.ruta||null,m.sesion||null]);
                return post.call(this,m,...extra);
              };
              p.clearRect = function (...a) {
                if (this.canvas.getAttribute("aria-label")==="Pantalla Android compartida") drawn.clear();
                return clear.apply(this, a);
              };
              p.fillText = function (...a) {
                if (this.canvas.getAttribute("aria-label")==="Pantalla Android compartida") {
                  let [text,x,y] = a;
                  const t = this.getTransform(), m = this.measureText(String(text));
                  x += this.textAlign === "center" ? 0 : this.textAlign === "end" || this.textAlign === "right"
                      ? -m.width/2 : m.width/2;
                  y += (m.actualBoundingBoxDescent - m.actualBoundingBoxAscent)/2;
                  drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,(t.b*x+t.d*y+t.f)/this.canvas.height]);
                }
                return fill.apply(this, a);
              };
            }""")
            page = ctx.new_page()
            requests, errors = [], []
            page.on("request", lambda r: requests.append(r.url))
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.goto(root+"android/")
            # The service worker can take control before the app module has installed the
            # file-input listener on the reloaded document.
            page.wait_for_function("""crossOriginIsolated && !!navigator.serviceWorker.controller
                && typeof document.querySelector('#apk')?.onchange === 'function'
                && document.querySelector('#vista-previa')?.getAttribute('aria-busy') === 'false'""")
            seed=args.fixtures / "simulated-permission.apk"
            page.locator("#apk").set_input_files(str(seed))
            expect(page.locator("#apk-activa")).to_contain_text(seed.name,timeout=60000)
            digest=sha256(seed.read_bytes()).hexdigest()
            lista=page.locator("#instaladas")
            expect(lista.locator('option[value="'+digest+'"]')).to_have_count(1,timeout=60000)
            expect(page.locator("#vista-previa")).to_have_attribute("aria-busy","false")
            page.goto(root+"android/?superficie=1")
            lista=page.locator("#instaladas")
            lista.select_option(digest)
            panel=page.locator("#montaje-compartido")
            canvas=panel.locator("canvas")
            sesiones=page.locator("#vista-previa")
            estado=panel.get_by_role("status")
            control=panel.get_by_role("button",name="Permisos de la app")
            dialogo=panel.get_by_role("dialog",name="Permisos simulados")
            expect(control).to_be_disabled()
            abrir=panel.get_by_role("button",name="Abrir APK",exact=True)
            pulsar=lambda boton: boton.tap() if touch else boton.click()
            pulsar(abrir)

            def esperar_pintado(textos):
                canvas.evaluate("""(_, s) => new Promise((resolve,reject)=>{
                  const until = Date.now() + 25000;
                  function tick(){
                    if (s.every(x=>drawn.has(x))) resolve();
                    else if (Date.now() > until) reject(Error([...drawn.keys()].join(',')));
                    else requestAnimationFrame(tick);
                  } tick();
                })""", textos)

            def accion(texto):
                pos = canvas.evaluate("(_,x)=>drawn.get(x)", texto)
                box = canvas.bounding_box()
                assert pos and box, (texto, pos, box)
                x, y = box["x"] + pos[0] * box["width"], box["y"] + pos[1] * box["height"]
                (page.touchscreen.tap if touch else page.mouse.click)(x, y)

            def pedir(texto):
                esperar_pintado(["PEDIR"])
                accion("PEDIR")
                esperar_pintado([texto])

            def permisos():
                pulsar(control)
                expect(dialogo).to_be_visible()
                expect(dialogo).to_contain_text("com.hola.navega")

            cerrar=dialogo.get_by_role("button",name="Cerrar",exact=True)
            lectura="android.permission.READ_EXTERNAL_STORAGE"
            conceder=dialogo.get_by_role("button",name="Conceder " + lectura)
            revocar=dialogo.get_by_role("button",name="Revocar " + lectura)
            pedir("Petición 1: -1/-1 PM -1/-1/-1")
            session=sesiones.get_attribute("data-sesion")
            assert session
            expect(dialogo).to_be_hidden()
            permisos()
            expect(dialogo).to_contain_text("android.permission.CAMERA")
            expect(dialogo.get_by_role("button",name="Conceder android.permission.CAMERA")).to_have_count(0)
            viejo=conceder.element_handle()
            conceder.evaluate("b=>b.click()")
            expect(conceder).to_be_enabled()
            pulsar(conceder)
            expect(revocar).to_be_enabled()
            pulsar(cerrar)
            pedir("Petición 2: 0/-1 PM 0/-1/-1")
            permisos()
            pulsar(revocar)
            expect(conceder).to_be_enabled()
            pulsar(cerrar)
            pedir("Petición 3: -1/-1 PM -1/-1/-1")
            assert sesiones.get_attribute("data-sesion")==session
            expect(sesiones).to_have_attribute("data-instancias-sesion","1")
            permisos()
            pulsar(conceder)
            expect(revocar).to_be_enabled()
            pulsar(cerrar)
            pulsar(panel.get_by_role("button",name="Reiniciar Android"))
            expect(estado).to_have_text("Android en ejecución",timeout=60000)
            expect(canvas).to_be_visible()
            expect(sesiones).not_to_have_attribute("data-sesion",session,timeout=60000)
            pedir("Petición 1: -1/-1 PM -1/-1/-1")
            permisos()
            viejo.evaluate("b=>b.click()")
            expect(conceder).to_be_enabled()
            pulsar(cerrar)
            pulsar(panel.get_by_role("button",name="Cerrar Android"))
            expect(estado).to_contain_text("Android cerrado")
            expect(control).to_be_disabled()
            expect(dialogo).to_be_hidden()
            assert not errors, errors
            assert all(url.startswith(root) or url.startswith("blob:"+root) for url in requests), requests
            ctx.close()
            print(f"shared permissions: {'touch' if touch else 'mouse'} grants/revokes without restart; reset and stale node verified")
