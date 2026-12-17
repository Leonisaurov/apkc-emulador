#!/usr/bin/env python3
"""Run the local exact method dialog against the authored contador APK fixtures."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from zipfile import ZipFile

from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument("site", type=Path, help="fresh built apkc-emulador site")
parser.add_argument("fixtures", type=Path, help="output of crea-fixtures-recarga.sh")
parser.add_argument("--chromium")
parser.add_argument("--touch", action="store_true")
parser.add_argument("--hosted", action="store_true", help="SDK-free fixtures from hosted-menu-fixture.sh")
parser.add_argument("--multidex", action="store_true", help="authored fixture from TestSesionIntercambiaMetodoExactoEnSegundoDex")
args = parser.parse_args()
site = args.site.resolve(strict=True)
assert site.name == "apkc-emulador"
if args.multidex:
    apk_inicial = args.fixtures / "start.apk"
    paquete = "com.hola.contador"
    codigo = (args.fixtures / "modified.dex").read_bytes()
    original = (args.fixtures / "original.dex").read_bytes()
    ajeno = (args.fixtures / "main.dex").read_bytes()
    vecino = (args.fixtures / "adjacent.dex").read_bytes()
    boton_texto = "PULSAR"
    contador = "Pulsos: "
else:
    apk_inicial = args.fixtures / "original.apk"
    boton_texto = "SUMAR"
    contador = ""
    with ZipFile(args.fixtures / "codigo.apk") as apk:
        codigo = apk.read("classes.dex")
    with ZipFile(args.fixtures / "original.apk") as apk:
        original = apk.read("classes.dex")
    paquete = "com.hola.contador" if args.hosted else "com.apkc.lab"
    ajena = args.fixtures.parent / "simulated-permission.apk" if args.hosted else args.fixtures / "paquete.apk"
    with ZipFile(ajena) as apk:
        ajeno = apk.read("classes.dex")

with ThreadingHTTPServer(("127.0.0.1", 0), partial(SimpleHTTPRequestHandler, directory=site.parent)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    root = f"http://127.0.0.1:{server.server_port}/apkc-emulador/"
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=args.chromium, args=[
            "--no-sandbox", "--disable-background-networking", "--disable-dev-shm-usage", "--js-flags=--liftoff-only",
            "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1, EXCLUDE localhost",
        ])
        ctx = browser.new_context(viewport={"width": 390 if args.touch else 1040, "height": 844},
                                  has_touch=args.touch)
        ctx.add_init_script(r"""{
          const p = CanvasRenderingContext2D.prototype, fill = p.fillText, clear = p.clearRect;
          window.drawn = new Map();
          window.wire = [];
          const post = Worker.prototype.postMessage;
          Worker.prototype.postMessage = function(m,...extra) {
            wire.push([m.tipo, m.ruta || null, m.sesion || null]);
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
        page.goto(root+"android/")
        page.wait_for_function("crossOriginIsolated && !!navigator.serviceWorker.controller")
        canvas, status = page.locator("#vista-previa"), page.locator("#estado")
        menu = page.locator("#opciones > summary")
        trigger = page.locator("#metodoExacto")
        dialog = page.locator("#dialogoMetodoExacto")
        apply = page.locator("#aplicarMetodoExacto")
        menu.click()
        expect(trigger).to_be_disabled()
        menu.click()
        page.locator("#apk").set_input_files(str(apk_inicial))

        def esperar(texto):
            page.wait_for_function("([texto,boton])=>drawn.has(texto) && [...drawn.keys()].some(k=>k.toUpperCase()===boton)",
                                   arg=[contador + texto, boton_texto], timeout=30000)

        def sumar():
            pos = canvas.evaluate("(_canvas,boton)=>[...drawn].find(([k])=>k.toUpperCase()===boton)?.[1]", boton_texto)
            box = canvas.bounding_box()
            x, y = box["x"] + pos[0] * box["width"], box["y"] + pos[1] * box["height"]
            (page.touchscreen.tap if args.touch else page.mouse.click)(x, y)

        def seleccionar(nombre, dex, firma):
            menu.click()
            trigger.click()
            expect(dialog).to_be_visible()
            expect(page.locator("#paqueteMetodoExacto")).to_have_text(paquete)
            if firma:
                page.locator("#firmaMetodoExacto").fill(firma)
            with page.expect_file_chooser() as picker:
                page.locator("#archivoMetodoExacto").click()
            picker.value.set_files(
                {"name": nombre + ".dex", "mimeType": "application/octet-stream", "buffer": dex})
            expect(apply).to_be_disabled()
            page.locator("#propioMetodoExacto").check()
            if firma:
                expect(apply).to_be_enabled()

        if args.multidex:
            exacta = "Lcom/hola/contador/Aux;/diez()I"
            esperar("0")
            sumar()
            esperar("1")
            session = canvas.get_attribute("data-sesion")
            assert session
            page.evaluate("wire.length=0")
            for nombre, dex, mensaje in [("principal", ajeno, "el DEX no declara"),
                                         ("otro-método", vecino, "otro cambio de código")]:
                seleccionar(nombre, dex, exacta)
                apply.click()
                expect(status).to_contain_text(mensaje)
                esperar("1")
            seleccionar("segundo-dex", codigo, exacta)
            apply.click()
            expect(status).to_contain_text("Método actualizado en esta sesión")
            esperar("1")
            sumar()
            esperar("6")
            seleccionar("restaurar-segundo", original, exacta)
            apply.click()
            expect(status).to_contain_text("Método actualizado en esta sesión")
            esperar("6")
            sumar()
            esperar("7")
            assert canvas.get_attribute("data-sesion") == session
            expect(canvas).to_have_attribute("data-instancias-sesion", "1")
            trace = page.evaluate("()=>wire.filter(x=>x[0]==='metodo-exacto-local' || x[0]==='montar')")
            assert trace == [["metodo-exacto-local", None, int(session)]] * 4, trace
            assert not errors, errors
            assert all(r.startswith(root) for r in requests), requests
            print("PAGES_EXACT_METHOD_SECONDARY_DEX_1_6_7_AND_BAD_SHARDS_REFUSED", "touch" if args.touch else "desktop")
            ctx.close()
            browser.close()
            raise SystemExit(0)
        exacta = "L" + paquete.replace(".", "/") + "/MainActivity$1;/onClick(Landroid/view/View;)V"
        esperar("0")
        sumar()
        esperar("1")
        session = canvas.get_attribute("data-sesion")
        assert session
        page.evaluate("wire.length=0")
        seleccionar("compilado", codigo, exacta.replace("onClick", "noExiste"))
        # Only real activation, not synthetic click, starts the command.
        apply.evaluate("b=>b.click()")
        expect(dialog).to_be_visible()
        assert page.evaluate("wire.filter(x=>x[0]==='metodo-exacto-local').length") == 0
        apply.click()
        expect(status).to_contain_text("el método seleccionado no está declarado")
        esperar("1")
        seleccionar("otro-proyecto", ajeno, exacta)
        expect(page.locator("#estadoMetodosExactos")).to_contain_text("no declara métodos con cuerpo")
        expect(page.locator("#inventarioMetodoExacto")).to_be_hidden()
        apply.click()
        expect(status).to_contain_text("el DEX no declara")
        esperar("1")
        seleccionar("no-es-dex", b"dex\x00", "")
        expect(page.locator("#estadoMetodosExactos")).to_contain_text("No se pudo leer el índice")
        expect(page.locator("#inventarioMetodoExacto")).to_be_hidden()
        expect(apply).to_be_disabled()
        page.locator("#cancelarMetodoExacto").click()
        seleccionar("compilado", codigo, "")
        expect(page.locator("#inventarioMetodoExacto")).to_be_visible()
        page.locator("#buscarMetodoExacto").fill("onClick")
        opcion=page.locator("#elegirMetodoExacto")
        expect(opcion.locator("option").nth(1)).to_have_attribute("value",exacta)
        opcion.press("ArrowDown")
        expect(page.locator("#firmaMetodoExacto")).to_have_value(exacta)
        expect(apply).to_be_enabled()
        # A different DEX invalidates its predecessor's suggested signature
        # and confirmation even with the same filename and an overlapping method.
        with page.expect_file_chooser() as picker:
            page.locator("#archivoMetodoExacto").click()
        picker.value.set_files({"name": "compilado.dex", "mimeType": "application/octet-stream", "buffer": original})
        expect(page.locator("#firmaMetodoExacto")).to_have_value("")
        expect(page.locator("#propioMetodoExacto")).not_to_be_checked()
        expect(apply).to_be_disabled()
        expect(page.locator("#inventarioMetodoExacto")).to_be_visible()
        with page.expect_file_chooser() as picker:
            page.locator("#archivoMetodoExacto").click()
        picker.value.set_files({"name": "compilado.dex", "mimeType": "application/octet-stream", "buffer": codigo})
        expect(page.locator("#inventarioMetodoExacto")).to_be_visible()
        page.locator("#buscarMetodoExacto").fill("onClick")
        opcion.press("ArrowDown")
        expect(page.locator("#firmaMetodoExacto")).to_have_value(exacta)
        expect(apply).to_be_disabled()
        assert page.evaluate("wire.filter(x=>x[0]==='metodo-exacto-local').length") == 2
        page.locator("#propioMetodoExacto").check()
        expect(apply).to_be_enabled()
        apply.click()
        expect(status).to_contain_text("Método actualizado en esta sesión")
        esperar("1")
        sumar()
        esperar("8")
        seleccionar("restaurar", original, exacta)
        apply.click()
        expect(status).to_contain_text("Método actualizado en esta sesión")
        esperar("8")
        sumar()
        esperar("9")
        assert canvas.get_attribute("data-sesion") == session
        expect(canvas).to_have_attribute("data-instancias-sesion", "1")
        trace = page.evaluate("()=>wire.filter(x=>x[0]==='metodo-exacto-local' || x[0]==='montar')")
        assert trace == [["metodo-exacto-local", None, int(session)]] * 4, trace
        assert not errors, errors
        assert all(r.startswith(root) for r in requests), requests
        print("PAGES_EXACT_METHOD_DEX_EXISTING_SESSION_1_8_9_FOREIGN_AND_UNDECLARED_REFUSED", "touch" if args.touch else "desktop")
        ctx.close()
