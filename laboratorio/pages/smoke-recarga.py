#!/usr/bin/env python3
"""Test Android Pages resources-only hot reload and protected-field refusals."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument("site", type=Path, help="fresh built apkc-emulador site")
parser.add_argument("fixtures", type=Path, help="directory produced by crea-fixtures-recarga.sh")
parser.add_argument("--chromium")
args = parser.parse_args()
site = args.site.resolve(strict=True)
assert site.name == "apkc-emulador"

with ThreadingHTTPServer(("127.0.0.1", 0), partial(SimpleHTTPRequestHandler, directory=site.parent)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    root = f"http://127.0.0.1:{server.server_port}/apkc-emulador/"
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=args.chromium, args=[
            "--no-sandbox", "--disable-background-networking",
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
            page = ctx.new_page()
            requests, errors = [], []
            page.on("request", lambda r: requests.append(r.url))
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.goto(root)
            page.wait_for_function("crossOriginIsolated && !!navigator.serviceWorker.controller")
            child = page.frame_locator('iframe[title="Modo Android"]')
            canvas = child.locator("#vista-previa")
            estado = child.locator("#estado")
            menu = child.locator("#opciones > summary")
            action = child.get_by_role("button", name="Actualizar recursos sin reiniciar")
            menu.click()
            expect(action).to_be_disabled()
            menu.click()
            child.locator("#apk").set_input_files(str(args.fixtures / "original.apk"))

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

            def actualizar(nombre):
                menu.click()
                expect(action).to_be_enabled()
                with page.expect_file_chooser() as picker:
                    action.click()
                picker.value.set_files(str(args.fixtures / (nombre + ".apk")))

            esperar_pintado(["0", "SUMAR"])
            session = canvas.get_attribute("data-sesion")
            assert session
            accion("SUMAR")
            esperar_pintado(["1", "SUMAR"])
            accion("SUMAR")
            esperar_pintado(["2", "SUMAR"])
            biblioteca = child.locator("#instaladas").evaluate("s => [...s.options].map(o=>o.value)")
            child.locator("body").evaluate("()=>wire.length=0")
            actualizar("recursos")
            expect(estado).to_contain_text("Recursos actualizados sin reiniciar")
            esperar_pintado(["2", "CONTAR AHORA"])
            for mal in ("codigo", "manifiesto", "paquete"):
                actualizar(mal)
                expect(estado).to_contain_text("No se actualizaron los recursos: cambió el código")
                esperar_pintado(["2", "CONTAR AHORA"])
            assert canvas.get_attribute("data-sesion") == session
            expect(canvas).to_have_attribute("data-instancias-sesion", "1")
            assert biblioteca == child.locator("#instaladas").evaluate("s => [...s.options].map(o=>o.value)")
            trace = child.locator("body").evaluate("()=>wire.filter(x=>x[0]!=='fin-orden')")
            assert trace == [["recarga-recursos-local", None, int(session)]]*4, trace
            accion("CONTAR AHORA")
            esperar_pintado(["3", "CONTAR AHORA"])
            child.get_by_role("button", name="Reiniciar").click()
            esperar_pintado(["0", "SUMAR"])
            assert not errors, errors
            assert all(r.startswith(root) for r in requests), requests
            print("STANDALONE_HOT_RESOURCES_PROTECTED_AND_EPHEMERAL", "touch" if touch else "desktop")
            ctx.close()
