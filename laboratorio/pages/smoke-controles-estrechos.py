#!/usr/bin/env python3
"""Small viewport, large catalog label and native keyboard/touch settings access."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import expect, sync_playwright

p = argparse.ArgumentParser()
p.add_argument("site", type=Path)
p.add_argument("--chromium")
o = p.parse_args()
site = o.site.resolve(strict=True)
assert site.name == "apkc-emulador"

class Loopback(SimpleHTTPRequestHandler):
    def end_headers(self):
        # Exact packaged controls, without a service-worker reload or a guest.
        self.send_header("Cross-Origin-Opener-Policy", "same-origin")
        self.send_header("Cross-Origin-Embedder-Policy", "require-corp")
        super().end_headers()
    def log_message(self, *_):
        pass

with ThreadingHTTPServer(("127.0.0.1", 0), partial(Loopback, directory=site.parent)) as h, sync_playwright() as pw:
    Thread(target=h.serve_forever, daemon=True).start()
    root = f"http://127.0.0.1:{h.server_port}/apkc-emulador/android/"
    b = pw.chromium.launch(executable_path=o.chromium, args=["--no-sandbox", "--disable-background-networking"])
    for w, height, touch in [(320, 568, True), (720, 320, True), (1040, 768, False)]:
        c = b.new_context(viewport={"width": w, "height": height}, has_touch=touch)
        page = c.new_page()
        errores = []
        page.on("pageerror", lambda err: errores.append(str(err)))
        page.goto(root)
        page.wait_for_function("crossOriginIsolated")
        page.locator("#instaladas").evaluate("""s=>{
          const largo='Catálogo de prueba — '.repeat(9).trim();
          s.add(new Option(largo,'fixture-local'));
          s.value='fixture-local';
        }""")
        sizes = page.evaluate("""()=>{
          const b=s=>document.querySelector(s).getBoundingClientRect();
          return [document.documentElement.scrollWidth,b('#instaladas').width,b('#opciones').right];
        }""")
        assert sizes[0] == w and 0 < sizes[1] < 250 and sizes[2] <= w, (w,sizes)
        assert (page.locator("#instaladas option").last.text_content() or "").count("Catálogo") == 9

        summary = page.locator("#opciones > summary")
        panel = page.locator(".previa-opciones-contenido")
        ultimo = page.get_by_role("button", name="Ver registro")
        summary.focus()
        page.keyboard.press("Enter")
        expect(panel).to_be_visible()
        page.wait_for_function("document.querySelector('#opciones').style.getPropertyValue('--previa-opciones-alto')")
        box = panel.bounding_box()
        assert box and box["x"] >= 0 and box["x"] + box["width"] <= w and box["y"] + box["height"] <= height, box
        for _ in range(25):
            if ultimo.evaluate("b=>b===document.activeElement"):
                break
            page.keyboard.press("Tab")
        expect(ultimo).to_be_focused()
        button = ultimo.bounding_box()
        assert button and button["y"] + button["height"] <= height, button
        page.keyboard.press("Escape")
        expect(panel).to_be_hidden()
        expect(summary).to_be_focused()

        if touch:
            summary.tap()
            expect(panel).to_be_visible()
            panel.evaluate("p=>p.scrollTop=0")
            box = panel.bounding_box()
            client = c.new_cdp_session(page)
            x = box["x"] + box["width"] - 24
            y = box["y"] + box["height"] - 16
            ytop = box["y"] + 18
            for _ in range(3):
                client.send("Input.dispatchTouchEvent", {"type":"touchStart","touchPoints":[{"x":x,"y":y}]})
                for q in range(1, 9):
                    client.send("Input.dispatchTouchEvent", {"type":"touchMove", "touchPoints":[{"x":x,"y":y+(ytop-y)*q/8}]})
                client.send("Input.dispatchTouchEvent", {"type":"touchEnd","touchPoints":[]})
                if ultimo.bounding_box()["y"] + ultimo.bounding_box()["height"] <= height:
                    break
            assert panel.evaluate("p=>p.scrollTop") > 0 or panel.evaluate("p=>p.scrollHeight===p.clientHeight")
            button = ultimo.bounding_box()
            assert button and button["y"] + button["height"] <= height, button
            ultimo.tap()
            expect(page.locator("#registro-panel")).to_be_visible()
        assert not errores, errores
        assert page.evaluate("scrollX") == 0
        print("STANDALONE_NARROW_TOOLBAR_SCROLL_FOCUS_OK",w,height,touch, flush=True)
        c.close()
    b.close()
