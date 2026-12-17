#!/usr/bin/env python3
"""Verify Android Back in the standalone Pages workspace on a static local server."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument("site", type=Path, help="built Pages site named apkc-emulador")
parser.add_argument("fixtures", type=Path, help="output of TestEmitBrowserBackFixtures")
parser.add_argument("jar", type=Path, help="authored Java 8 JAR printing PAGES_JAVA_OK")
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
            android = page.get_by_role("tab", name="Android APK")
            java = page.get_by_role("tab", name="Java 8 JAR")
            child = page.frame_locator('iframe[title="Modo Android"]')
            jvm = page.frame_locator('iframe[title="Modo Java 8"]')
            canvas = child.locator("#vista-previa")
            atras = child.get_by_role("button", name="Atrás de Android")
            expect(atras).to_be_disabled()
            java.click()
            jvm.locator("#java-file").set_input_files(str(args.jar))
            jvm.get_by_role("button", name="Ejecutar").click()
            expect(jvm.locator("#java-output")).to_contain_text("PAGES_JAVA_OK")
            jvm.locator("body").evaluate("() => window.__sessionWitness = 'original'")
            android.click()

            def snapshot():
                return [page.evaluate("[location.href, history.length]"),
                        canvas.evaluate("()=>[location.href, history.length]")]

            def wait_drawn(text):
                canvas.evaluate("""(_, s) => new Promise((resolve,reject)=>{
                  const until = Date.now() + 10000;
                  function tick(){
                    if (drawn.has(s)) resolve();
                    else if (Date.now() > until) reject(Error([...drawn.keys()].join(',')));
                    else requestAnimationFrame(tick);
                  }
                  tick();
                })""", text)

            for callback in (True, False):
                child.locator("#apk").set_input_files(str(args.fixtures / ("callback.apk" if callback else "fallback.apk")))
                expect(atras).to_be_enabled(timeout=60000)
                wait_drawn("Pulsos: 0")
                session = canvas.get_attribute("data-sesion")
                assert session
                pos = canvas.evaluate("()=>[...drawn].find(([label])=>label.toUpperCase()==='ABRIR')?.[1]")
                box = canvas.bounding_box()
                assert pos and box
                x, y = box["x"] + pos[0] * box["width"], box["y"] + pos[1] * box["height"]
                if mobile:
                    page.touchscreen.tap(x, y)
                    atras_go = atras.tap
                else:
                    page.mouse.click(x, y)
                    atras_go = atras.click
                wait_drawn("Pantalla 2")
                location_before = snapshot()
                atras_go()
                if callback:
                    wait_drawn("Android recibió Atrás")
                    assert snapshot() == location_before
                    atras_go()
                wait_drawn("Pulsos: 1")
                assert snapshot() == location_before
                assert canvas.get_attribute("data-sesion") == session
                expect(canvas).to_have_attribute("data-instancias-sesion", "1")
                atras_go()
                expect(child.locator("#estado")).to_contain_text("el lanzador Android no se emula")
                wait_drawn("Pulsos: 1")
                assert snapshot() == location_before
            java.click()
            expect(jvm.locator("#java-output")).to_contain_text("PAGES_JAVA_OK")
            assert jvm.locator("body").evaluate("() => window.__sessionWitness") == "original"
            assert not errors, errors
            assert all(r.startswith(root) for r in requests), requests
            print(f"PAGES_ANDROID_BACK_WASM_CALLBACK_FALLBACK_HISTORY_JAVA_OK mobile={mobile}", flush=True)
            context.close()
        browser.close()
