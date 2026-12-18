#!/usr/bin/env python3
"""End-to-end guest FileProvider → real host download. Runs only on a local origin."""
import argparse
import hashlib
import json
import re
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import expect, sync_playwright


class IsolatedHandler(SimpleHTTPRequestHandler):
    def __init__(self, *args, fixture, **kwargs):
        self.fixture = fixture
        super().__init__(*args, **kwargs)

    def end_headers(self):
        # The standalone host must exercise its genuine isolation service worker,
        # not skip registration because the test server already applied the headers.
        if self.path.startswith("/apkc-studio/"):
            self.send_header("Cross-Origin-Opener-Policy", "same-origin")
            self.send_header("Cross-Origin-Embedder-Policy", "require-corp")
        super().end_headers()

    def do_GET(self):
        if self.path == "/apkc-studio/__bridge_test.apk":
            content = self.fixture.read_bytes()
            self.send_response(200)
            self.send_header("Content-Type", "application/vnd.android.package-archive")
            self.send_header("Content-Length", str(len(content)))
            self.end_headers()
            self.wfile.write(content)
            return
        super().do_GET()


def exercise(browser, origin, fixture, expected, studio, mobile, large=False):
    context = browser.new_context(
        viewport={"width": 440 if mobile else 1100, "height": 920},
        has_touch=mobile, is_mobile=mobile, accept_downloads=True,
    )
    blocked = []
    errors = []
    downloads = []
    opened = []
    context.route("**/*", lambda route: route.continue_() if
                  route.request.url.startswith(origin + "/") else
                  (blocked.append(route.request.url), route.abort()))
    context.add_init_script(r"""
        // Explicit unsupported-Web-Share witness: no native share sheet can open.
        Object.defineProperty(navigator, "share", {configurable:true, value:undefined});
        Object.defineProperty(navigator, "canShare", {configurable:true, value:undefined});
        window.guestDrawn = {};
        window.guestOfferMessages = [];
        window.guestBridgeRequests=[]; window.guestBridgeReplies=[]; window.guestClicks=[];
        window.blockFingerprints=[];
        const c = CanvasRenderingContext2D.prototype;
        const fill = c.fillText;
        c.fillText = function (text, x, y, ...args) {
          if (this.canvas.id === "vista-previa") {
            const m=this.measureText(text), t=this.getTransform();
            if(this.textAlign==="left"||this.textAlign==="start") x+=m.width/2;
            y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
            guestDrawn[String(text).trim().toLowerCase()]=[
              (t.a*x+t.c*y+t.e)/this.canvas.width,(t.b*x+t.d*y+t.f)/this.canvas.height
            ];
          }
          return fill.call(this,text,x,y,...args);
        };
        globalThis.pasarPorPestanaOculta=()=>{
          Object.defineProperty(document,'hidden',{configurable:true,value:true});
          document.dispatchEvent(new Event('visibilitychange'));
        };
        globalThis.volverAPestana=()=>{
          delete document.hidden;
          document.dispatchEvent(new Event('visibilitychange'));
        };
        const send=Worker.prototype.postMessage;
        Worker.prototype.postMessage=function(message,...args){
          if(typeof message?.tipo==="string" && message.tipo.startsWith("share-")) guestBridgeRequests.push(message.tipo);
          if(Array.isArray(message?.argv)) {
            const i=message.argv.indexOf("--pulsar"); if(i!==-1) {
              guestClicks.push(message.argv[i+1]);
              if(globalThis.ocultarEnSiguientePulsacion){
                globalThis.ocultarEnSiguientePulsacion=false;
                pasarPorPestanaOculta();
                volverAPestana();
              }
            }
          }
          if(!this.bridgeFixtureObserver){
            this.bridgeFixtureObserver=true;
            this.addEventListener("message",({data})=>{
              if(typeof data?.tipo==="string" && data.tipo.startsWith("share-")) guestBridgeReplies.push(data.tipo);
              if(data?.tipo==="share-bloque" && data?.sha256) blockFingerprints.push(data.sha256);
              for(const line of (typeof data?.consola==="string"?data.consola:"").split("\n"))try{
                const m=JSON.parse(line);
                if(m.ejecucion?.archivoCompartido)guestOfferMessages.push(m.ejecucion.archivoCompartido);
              }catch{}
            });
          }
          return send.call(this,message,...args);
        };
    """)
    page = context.new_page()
    page.on("download", lambda event: downloads.append(event))
    page.on("popup", lambda event: opened.append(event))
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    try:
        page.goto(origin + ("/apkc-studio/" if studio else "/apkc-emulador/android/"))
        if studio:
            page.wait_for_function("crossOriginIsolated && !!window.PREVIA_PANEL")
            page.evaluate("""async () => {
              const {mostrar}=await import('./vistas.js');
              mostrar('vista');
              const response=await fetch('./__bridge_test.apk');
              if(!response.ok) throw new Error('Failed to load the authorized synthetic test file');
              await PREVIA_PANEL.abrirApkSoltada(new File([await response.arrayBuffer()],
                    'share-fixture.apk',{type:'application/vnd.android.package-archive'}));
            }""")
        else:
            page.wait_for_function(
                "crossOriginIsolated && navigator.serviceWorker.controller "
                "&& typeof document.querySelector('#apk')?.onchange==='function'"
            )
            page.locator("#apk").set_input_files(str(fixture))
            expect(page.locator("#apk-activa")).to_contain_text(
                hashlib.sha256(fixture.read_bytes()).hexdigest()[:8], timeout=60000,
            )

        canvas = page.locator("#vista-previa")
        panel = page.get_by_role("region", name="Archivo ofrecido por Android", exact=True)
        def guest_click(label):
            if studio:
                ident = {"Offer via chooser":"id/chooser","Offer without chooser":"id/direct",
                         "Offer without read grant":"id/no_grant","Offer 16 MiB":"id/size_limit"}[label]
                pos = page.wait_for_function("""id=>{
                  const c=document.querySelector('#vista-previa');
                  const r=c?.__rectsPintados?.find(r=>r.id===id);
                  const e=c?.__espacio;
                  return r && e?.ancho && e?.alto
                    ? [(r.x+r.ancho/2)/e.ancho,(r.y+r.alto/2+(c.__bajada||0))/e.alto] : false;
                }""",arg=ident,timeout=15000).json_value()
            else:
                pos = page.wait_for_function("label=>guestDrawn[label]", arg=label.lower(),
                                             timeout=60000).json_value()
            box = canvas.bounding_box()
            assert box is not None, label
            x, y = box["x"] + box["width"] * pos[0], box["y"] + box["height"] * pos[1]
            page.touchscreen.tap(x,y) if mobile else page.mouse.click(x,y)

        def click(button):
            button.tap() if mobile else button.click()

        def expect_host_warning():
            expect(panel).to_contain_text("Archivo de una app no confiable. Verifícalo antes de abrirlo o instalarlo.")
            assert panel.evaluate("""n=>{
              const r=n.getBoundingClientRect();
              return r.left>=-1 && r.right<=document.documentElement.clientWidth+1
                && n.scrollWidth<=n.clientWidth+1 && !n.closest('canvas');
            }"""), "The browser-owned warning must fit without horizontal overflow"

        def expect_offer(sequence):
            expect(panel).to_be_visible(timeout=20000)
            expect_host_warning()
            expect(panel).to_contain_text("bridge-fixture.txt")
            expect(panel.get_by_role("button", name=re.compile(r"^Compartir"))).to_have_count(0)
            offers = page.evaluate("()=>guestOfferMessages")
            assert len({m["id"] for m in offers}) >= sequence, offers
            state = offers[-1]
            assert state["bytes"] == len(expected)
            assert not state.get("sha256"), "Pre-consent hashing of unverified guest bytes"
            assert state["tipo"] == "text/plain"
            assert state["nombre"] == "bridge-fixture.txt"
            assert not any(k in state for k in ("ruta", "contenido", "blob", "data", "base64"))
            assert not downloads and not blocked and not opened, (downloads, blocked, opened)
            assert not page.evaluate("()=>guestBridgeRequests.includes('share-leer')"), "Reading without user consent"
            assert not page.evaluate("()=>guestBridgeReplies.includes('share-bloque')"), "Payload leaked before consent"

        expect(panel).to_be_hidden()
        if large:
            exact = b"".join(bytes([i + 1]) + bytes(256 * 1024 - 1) for i in range(64))
            sha = hashlib.sha256(exact).hexdigest()
            guest_click("Offer 16 MiB")
            expect(panel).to_be_visible(timeout=30000)
            expect_host_warning()
            expect(panel).to_contain_text("bridge-fixture-large.bin")
            assert page.evaluate("()=>guestBridgeRequests.length===0 && blockFingerprints.length===0")
            offer = page.evaluate("()=>guestOfferMessages.at(-1)")
            assert offer["bytes"] == len(exact) and not offer.get("sha256"), offer
            click(panel.get_by_role("button", name="Descargar", exact=True))
            save = panel.get_by_role("button", name="Guardar archivo", exact=True)
            expect(save).to_be_visible(timeout=30000)
            assert not downloads and not opened and not blocked
            assert page.evaluate("()=>guestBridgeRequests.filter(x=>x==='share-leer').length") == 64
            assert page.evaluate("()=>blockFingerprints") == [sha]
            with page.expect_download(timeout=15000) as event:
                click(save)
            assert event.value.path().read_bytes() == exact
            assert len(downloads) == 1 and not blocked and not opened and not errors
            return {"host": "studio" if studio else "emulador", "touch": mobile,
                    "bytes": len(exact), "sha256": sha, "chunks":64, "no_preconsent_sha":True}
        if not studio:
            # The real callback must still block commands without dimming
            # controls whose availability is unchanged by this guest turn.
            expect(canvas).to_have_attribute("aria-busy", "false")
            page.evaluate("""()=>{
              const canvas=document.querySelector('#vista-previa');
              const ids=['abrir','instaladas','abrirUltima','atrasAndroid','reiniciar'];
              window.barraDuranteTurno=[];
              const observer=new MutationObserver(()=>{
                if(canvas.getAttribute('aria-busy')!=='true')return;
                barraDuranteTurno.push(ids.map(id=>{
                  const boton=document.getElementById(id);
                  return [id,boton.disabled,getComputedStyle(boton).opacity];
                }));
                if(barraDuranteTurno.length===20)observer.disconnect();
              });
              observer.observe(document.querySelector('.previa-controles'),{
                subtree:true,attributes:true,attributeFilter:['disabled','data-turno-android'],
              });
              observer.observe(canvas,{attributes:true,attributeFilter:['aria-busy']});
            }""")
        marco_inicial = canvas.bounding_box()
        assert marco_inicial
        # Declining a genuine guest-originated chooser must not move bytes externally.
        guest_click("Offer via chooser")
        expect_offer(1)
        if not studio:
            muestras_barra = page.evaluate("()=>barraDuranteTurno")
            assert muestras_barra, "The callback must produce a locked toolbar frame"
            assert all(x[1] and x[2] == "1" for row in muestras_barra for x in row), muestras_barra
            assert canvas.bounding_box() == marco_inicial, "Opening the host UI shifted the guest screen"
        click(panel.get_by_role("button", name="Cancelar", exact=True))
        expect(panel).to_be_hidden(timeout=10000)
        assert downloads == []
        assert page.evaluate("()=>guestBridgeRequests.includes('share-retirar')"), "Cancel must revoke the offer"
        if not studio:
            assert canvas.bounding_box() == marco_inicial, "Closing the host UI shifted the guest screen"

        # Untrusted guest metadata is not a grant. No panel/offer follows this click.
        before_no_grant = page.evaluate("()=>guestClicks.length")
        before_denied_offer = page.evaluate("()=>guestOfferMessages.length")
        guest_click("Offer without read grant")
        page.wait_for_function("""n=>guestClicks.slice(n).some(
            id=>id==='id/no_grant' || id==='0x7f010002')""", arg=before_no_grant)
        page.wait_for_function("()=>guestBridgeReplies.includes('share-retirado')")
        if not studio:
            # A prior revocation receipt cannot prove that the Android tap
            # finished. The canvas intentionally ignores input while busy.
            expect(canvas).to_have_attribute("aria-busy", "false", timeout=20000)
        expect(panel).to_be_hidden()
        assert page.evaluate("()=>guestOfferMessages.length") == before_denied_offer
        assert downloads == []

        # Exercise APKC Emulador's host visibility handler, holding the Android
        # panel open. Headless Chromium doesn't reliably switch real tab visibility.
        ofertas_previas = 1
        if not studio:
            guest_click("Offer without chooser")
            ofertas_previas += 1
            expect_offer(ofertas_previas)
            retiros = page.evaluate("()=>guestBridgeRequests.filter(x=>x==='share-retirar').length")
            page.evaluate("()=>pasarPorPestanaOculta()")
            expect(panel).to_be_hidden()
            page.wait_for_function(
                "n=>guestBridgeReplies.filter(x=>x==='share-retirado').length>n", arg=retiros)
            assert page.evaluate("()=>guestBridgeRequests.filter(x=>x==='share-retirar').length") == retiros + 1
            page.evaluate("()=>volverAPestana()")
            expect(panel).to_be_hidden()
            assert not downloads
            # An old response still gets retired if the host is already visible
            # again by the time the genuine guest sends its metadata.
            page.evaluate("()=>{globalThis.ocultarEnSiguientePulsacion=true}")
            guest_click("Offer without chooser")
            ofertas_previas += 1
            page.wait_for_function(
                "n=>guestBridgeReplies.filter(x=>x==='share-retirado').length>n", arg=retiros + 1)
            expect(panel).to_be_hidden()
            assert not downloads

        # A direct Android ACTION_SEND is also mediated; both cancel and stale offers
        # leave a later successful user choice able to produce exactly one file.
        guest_click("Offer without chooser")
        expect_offer(ofertas_previas + 1)
        assert page.evaluate("()=>new Set(guestOfferMessages.map(m=>m.id)).size") == ofertas_previas + 1
        click(panel.get_by_role("button", name="Descargar", exact=True))
        save = panel.get_by_role("button", name="Guardar archivo", exact=True)
        expect(save).to_be_visible(timeout=15000)
        assert downloads == [], "Preparing bytes should not initiate a download"
        assert page.evaluate("()=>guestBridgeRequests.filter(x=>x==='share-leer').length === 1")
        assert page.evaluate("()=>guestBridgeReplies.filter(x=>x==='share-bloque').length === 1")
        assert page.evaluate("()=>blockFingerprints") == [hashlib.sha256(expected).hexdigest()]
        with page.expect_download(timeout=15000) as event:
            click(save)
        download = event.value
        assert download.suggested_filename == "bridge-fixture.txt", download.suggested_filename
        assert download.path().read_bytes() == expected
        assert len(downloads) == 1 and not blocked and not opened and not errors, (blocked, opened, errors)
        return {"host": "studio" if studio else "emulador", "touch": mobile,
                "bytes": len(expected), "sha256": hashlib.sha256(expected).hexdigest(),
                "downloads_after_consent_only": len(downloads), "network_outside_local_origin": 0}
    finally:
        context.close()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("site", type=Path, help="Pages output directory named apkc-emulador or apkc-studio")
    p.add_argument("fixture", type=Path, help="APK generated by crea-fixture-share.sh")
    p.add_argument("expected", type=Path, help="Independent byte witness from fixture build")
    p.add_argument("--chromium", type=Path)
    p.add_argument("--max-size", action="store_true", help="Write and download the genuine 16 MiB guest file")
    args = p.parse_args()
    site, fixture = args.site.resolve(strict=True), args.fixture.resolve(strict=True)
    assert site.name in ("apkc-emulador", "apkc-studio"), site
    expected = args.expected.read_bytes()
    assert expected == b"APKC bridge\n"
    with ThreadingHTTPServer(("127.0.0.1", 0), partial(
        IsolatedHandler, directory=site.parent, fixture=fixture,
    )) as server:
        Thread(target=server.serve_forever, daemon=True).start()
        with sync_playwright() as driver:
            launch = {"args": ["--no-sandbox", "--disable-dev-shm-usage", "--disable-background-networking",
                               "--js-flags=--liftoff-only --no-wasm-tier-up"]}
            if args.chromium:
                launch["executable_path"] = str(args.chromium)
            browser = driver.chromium.launch(**launch)
            try:
                for touch in (False, True):
                    print("APKC_SHARE_BRIDGE_E2E", json.dumps(exercise(
                        browser, f"http://127.0.0.1:{server.server_port}", fixture, expected,
                        site.name == "apkc-studio", touch, args.max_size,
                    )), flush=True)
            finally:
                browser.close()


if __name__ == "__main__":
    main()
