#!/usr/bin/env python3
"""Verify explicit live Android permission changes on standalone Pages."""
import argparse
import hashlib
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument("site", type=Path, help="built Pages site named apkc-emulador")
parser.add_argument("fixtures", type=Path, help="output of TestEmitBrowserVirtualPermissionFixture")
parser.add_argument("--chromium")
args = parser.parse_args()
site = args.site.resolve(strict=True)
assert site.name == "apkc-emulador"

with ThreadingHTTPServer(("127.0.0.1", 0), partial(SimpleHTTPRequestHandler, directory=site.parent)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    root = f"http://127.0.0.1:{server.server_port}/apkc-emulador/"
    with sync_playwright() as browser_api:
        browser = browser_api.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
        for mobile in (False, True):
            context = browser.new_context(viewport={"width": 390 if mobile else 1040, "height": 844},
                                          has_touch=mobile, is_mobile=mobile)
            context.add_init_script(r"""{
              const p = CanvasRenderingContext2D.prototype, fill = p.fillText, clear = p.clearRect;
              window.drawn = new Map();
              p.clearRect = function (...a) {
                if (this.canvas.id === "vista-previa") drawn.clear();
                return clear.apply(this, a);
              };
              p.fillText = function (...a) {
                if (this.canvas.id === "vista-previa") {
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
            page = context.new_page()
            requests, errors = [], []
            page.on("request", lambda r: requests.append(r.url))
            page.on("pageerror", lambda error: errors.append(str(error)))
            page.goto(root)
            page.wait_for_function("crossOriginIsolated && !!navigator.serviceWorker.controller")
            child = page.frame_locator('iframe[title="Modo Android"]')
            canvas = child.locator("#vista-previa")
            menu = child.get_by_label("Opciones del emulador")
            panel = child.locator("#config-permisos button")
            popup = child.get_by_role("dialog", name="Permisos simulados")
            pedido = args.fixtures / "simulated-permission.apk"
            permiso = "android.permission.READ_EXTERNAL_STORAGE"
            apk_activa = child.locator("#apk-activa")
            hash_apk = hashlib.sha256(pedido.read_bytes()).hexdigest()[:8]

            def esperar_sesion():
                expect(canvas).to_have_attribute("data-instancias-sesion", "1", timeout=60000)
                expect(apk_activa).to_contain_text(hash_apk, timeout=60000)
                expect(canvas).to_have_attribute("aria-busy", "false", timeout=60000)

            def reiniciar():
                anterior = canvas.get_attribute("data-sesion")
                assert anterior
                child.get_by_role("button", name="Reiniciar").click()
                # The file/hash preflight leaves the old guest visible and idle.
                # aria-busy=false alone can still refer to that old session.
                expect(canvas).to_have_attribute("data-sesion", str(int(anterior) + 1), timeout=60000)
                esperar_sesion()

            menu.click()
            expect(panel).to_be_disabled()
            menu.click()
            child.locator("#apk").set_input_files(str(pedido))
            esperar_sesion()
            sesion = canvas.get_attribute("data-sesion")
            assert sesion

            def pedir(want):
                pos = canvas.evaluate("()=>[...drawn].find(([label])=>label.toUpperCase()==='PEDIR')?.[1]")
                box = canvas.bounding_box()
                assert pos and box
                x, y = box["x"] + pos[0] * box["width"], box["y"] + pos[1] * box["height"]
                if mobile:
                    page.touchscreen.tap(x, y)
                else:
                    page.mouse.click(x, y)
                canvas.evaluate("""(_, s) => new Promise((resolve,reject)=>{
                  const until = Date.now() + 10000;
                  function tick(){
                    if (drawn.has(s)) resolve();
                    else if (Date.now() > until) reject(Error([...drawn.keys()].join(',')));
                    else requestAnimationFrame(tick);
                  }
                  tick();
                })""", want)

            def abrir():
                menu.click()
                panel.click()
                expect(popup).to_be_visible()
                expect(panel).to_have_attribute("aria-expanded", "true")
                expect(popup).to_contain_text("com.hola.navega")

            def cerrar():
                popup.get_by_role("button", name="Cerrar", exact=True).click()
                expect(popup).to_be_hidden()
                expect(panel).to_have_attribute("aria-expanded", "false")
                expect(menu).to_be_focused()

            pedir("Petición 1: -1/-1 PM -1/-1/-1")
            expect(popup).to_be_hidden()  # the app request never opens or accepts this manual control
            abrir()
            page.keyboard.press("Escape")
            expect(popup).to_be_hidden()
            expect(panel).to_have_attribute("aria-expanded", "false")
            expect(menu).to_be_focused()
            abrir()
            expect(popup).to_contain_text("android.permission.CAMERA")
            expect(popup).to_contain_text("No configurable en esta simulación")
            expect(popup.get_by_role("button", name="Conceder android.permission.CAMERA")).to_have_count(0)
            conceder = popup.get_by_role("button", name="Conceder " + permiso)
            conceder.evaluate("b => b.click()")  # trusted user interaction is required
            expect(conceder).to_be_enabled()
            conceder.focus()
            page.keyboard.press("Enter")
            revocar = popup.get_by_role("button", name="Revocar " + permiso)
            expect(revocar).to_be_enabled()
            expect(revocar).to_be_focused()
            expect(popup.locator("fieldset")).to_have_attribute("aria-busy", "false")
            page.keyboard.press("Space")
            expect(conceder).to_be_focused()
            expect(popup.locator("fieldset")).to_have_attribute("aria-busy", "false")
            page.keyboard.press("Enter")
            expect(revocar).to_be_focused()
            expect(popup.locator("fieldset")).to_have_attribute("aria-busy", "false")
            cerrar()
            pedir("Petición 2: 0/-1 PM 0/-1/-1")
            abrir()
            popup.get_by_role("button", name="Revocar " + permiso).click()
            expect(popup.get_by_role("button", name="Conceder " + permiso)).to_be_enabled()
            cerrar()
            pedir("Petición 3: -1/-1 PM -1/-1/-1")
            assert canvas.get_attribute("data-sesion") == sesion
            expect(canvas).to_have_attribute("data-instancias-sesion", "1")
            abrir()
            popup.get_by_role("button", name="Conceder " + permiso).click()
            expect(popup.get_by_role("button", name="Revocar " + permiso)).to_be_enabled()
            cerrar()
            reiniciar()
            pedir("Petición 1: -1/-1 PM -1/-1/-1")
            anterior = canvas.get_attribute("data-sesion")
            child.get_by_role("button", name="Apagar el emulador").click()
            menu.click()
            arranque = child.locator("#permisoAlmacen")
            arranque.check()
            menu.click()
            child.locator("#apk").set_input_files(str(pedido))
            expect(canvas).to_have_attribute("data-sesion", str(int(anterior) + 1), timeout=60000)
            esperar_sesion()
            assert not arranque.is_checked()
            pedir("Petición 1: 0/-1 PM 0/-1/-1")
            reiniciar()
            pedir("Petición 1: -1/-1 PM -1/-1/-1")
            # Save only after an explicit live grant on the exact active SHA.
            abrir()
            popup.get_by_role("button", name="Conceder " + permiso).click()
            expect(popup.get_by_role("button", name="Revocar " + permiso)).to_be_enabled()
            cerrar()
            menu.click()
            child.locator("#guardarPermisos").click()
            expect(child.locator("#estado")).to_contain_text("Permisos guardados solo para esta APK")
            menu.click()
            reiniciar()
            pedir("Petición 1: -1/-1 PM -1/-1/-1")  # saved is not automatically reapplied

            def abrir_con_restauracion(archivo, digest):
                anterior = int(canvas.get_attribute("data-sesion"))
                child.get_by_role("button", name="Apagar el emulador").click()
                menu.click()
                reusar = child.locator("#reusarPermisos")
                expect(reusar).not_to_be_checked()
                reusar.evaluate("""b => { b.checked=true; b.dispatchEvent(new Event('change')); }""")
                expect(reusar).not_to_be_checked()  # no JS-driven opt-in
                reusar.check()
                expect(child.locator("#permisoAlmacen")).not_to_be_checked()
                menu.click()
                child.locator("#apk").set_input_files(archivo)
                expect(canvas).to_have_attribute("data-sesion", str(anterior+1), timeout=60000)
                expect(apk_activa).to_contain_text(digest, timeout=60000)
                expect(canvas).to_have_attribute("data-instancias-sesion", "1", timeout=60000)
                expect(canvas).to_have_attribute("aria-busy", "false", timeout=60000)
                expect(reusar).not_to_be_checked()

            abrir_con_restauracion(str(pedido), hash_apk)
            pedir("Petición 1: 0/-1 PM 0/-1/-1")  # explicit choice restores only supported read
            # Same package and name, different file digest (valid ZIP comment).
            cambiado = bytearray(pedido.read_bytes())
            comentario = b"distinta revision de APK de prueba"
            assert cambiado[-22:-18] == b"PK\x05\x06" and cambiado[-2:] == bytes(2)
            cambiado[-2:] = len(comentario).to_bytes(2, "little")
            cambiado += comentario
            otro = hashlib.sha256(cambiado).hexdigest()[:8]
            assert otro != hash_apk
            abrir_con_restauracion({"name": pedido.name, "mimeType": "application/vnd.android.package-archive",
                                    "buffer": bytes(cambiado)}, otro)
            pedir("Petición 1: -1/-1 PM -1/-1/-1")
            # Forget the exact active revision, never another saved digest.
            abrir_con_restauracion(str(pedido), hash_apk)
            pedir("Petición 1: 0/-1 PM 0/-1/-1")
            otra_clave = "apkc-emulador:permisos-virtuales-v1:" + hashlib.sha256(cambiado).hexdigest()
            otra_decision = '{"paquete":"com.hola.navega","concedidos":[]}'
            canvas.evaluate("(_, [clave, valor])=>localStorage.setItem(clave,valor)", [otra_clave, otra_decision])
            propia_clave = "apkc-emulador:permisos-virtuales-v1:" + hashlib.sha256(pedido.read_bytes()).hexdigest()
            menu.click()
            olvidar = child.get_by_role("button", name="Olvidar permisos guardados de esta APK")
            expect(olvidar).to_be_enabled()
            olvidar.evaluate("b=>b.click()")
            assert canvas.evaluate("(_, k)=>localStorage.getItem(k)", propia_clave) is not None
            anterior = canvas.get_attribute("data-sesion")
            olvidar.click()
            expect(child.locator("#estado")).to_contain_text("Los de esta sesión no cambian")
            assert canvas.evaluate("(_, k)=>localStorage.getItem(k)", propia_clave) is None
            assert canvas.evaluate("(_, k)=>localStorage.getItem(k)", otra_clave) == otra_decision
            menu.click()
            pedir("Petición 2: 0/-1 PM 0/-1/-1")
            expect(canvas).to_have_attribute("data-sesion", anterior)
            abrir_con_restauracion(str(pedido), hash_apk)
            pedir("Petición 1: -1/-1 PM -1/-1/-1")
            print(f"PAGES_FORGET_EXACT_PERMISSION_KEEP_LIVE_SESSION_OK mobile={mobile}", flush=True)
            assert not errors, errors
            assert all(r.startswith(root) for r in requests), requests
            print(f"PAGES_EXPLICIT_VIRTUAL_PERMISSION_REQUEST_DENY_ALLOW_REVOKE_RESET_OK mobile={mobile}", flush=True)
            context.close()
        browser.close()
