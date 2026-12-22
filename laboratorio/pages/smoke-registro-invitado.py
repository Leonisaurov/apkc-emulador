#!/usr/bin/env python3
"""Guest Log.i/e through APKC's real local runtime, never host log capture."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from hashlib import sha256
from playwright.sync_api import expect, sync_playwright

p=argparse.ArgumentParser()
p.add_argument("site",type=Path);p.add_argument("log_apk",type=Path);p.add_argument("plain_apk",type=Path);p.add_argument("--chromium")
a=p.parse_args();site=a.site.resolve(strict=True)
assert site.name=="apkc-emulador"
with ThreadingHTTPServer(("127.0.0.1",0),partial(SimpleHTTPRequestHandler,directory=site.parent)) as srv:
    Thread(target=srv.serve_forever,daemon=True).start()
    url=f"http://127.0.0.1:{srv.server_port}/apkc-emulador/android/"
    with sync_playwright() as pw:
        browser=pw.chromium.launch(executable_path=a.chromium,args=["--no-sandbox","--disable-dev-shm-usage"])
        for mobile in (False,True):
            ctx=browser.new_context(viewport={"width":390 if mobile else 1040,"height":844},has_touch=mobile,is_mobile=mobile)
            ctx.add_init_script(r"""
                window.drawn=new Map();
                const proto=CanvasRenderingContext2D.prototype,base=proto.fillText,clear=proto.clearRect;
                function objetivo(c){return c.id==="vista-previa"||c.getAttribute("aria-label")==="Pantalla Android compartida";}
                proto.clearRect=function(...a){if(objetivo(this.canvas))drawn.clear();return clear.apply(this,a)};
                proto.fillText=function(text,x,y,...a){if(objetivo(this.canvas)){
                    const t=this.getTransform(),m=this.measureText(String(text));
                    if(this.textAlign==="left"||this.textAlign==="start")x+=m.width/2;
                    y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
                    drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,(t.b*x+t.d*y+t.f)/this.canvas.height]);
                }return base.call(this,text,x,y,...a);};
            """)
            page=ctx.new_page();errs=[];page.on("pageerror",lambda e:errs.append(str(e)))
            page.goto(url);page.wait_for_function("crossOriginIsolated && !!navigator.serviceWorker.controller")
            digests=[]
            for f in (a.plain_apk,a.log_apk):
                digest=sha256(f.read_bytes()).hexdigest();digests.append(digest)
                page.locator("#apk").set_input_files(str(f.resolve()))
                expect(page.locator("#apk-activa")).to_contain_text(digest[:8],timeout=60000)
                expect(page.locator("#vista-previa")).to_have_attribute("aria-busy","false")
            def press(loc): loc.tap() if mobile else loc.click()
            def pulsar(c):
                page.wait_for_function('()=>drawn.has("PULSAR") || drawn.has("Pulsar") || drawn.has("SUMAR")')
                xy=page.evaluate('()=>drawn.get("PULSAR") || drawn.get("Pulsar") || drawn.get("SUMAR")')
                b=c.bounding_box();x,y=b["x"]+xy[0]*b["width"],b["y"]+xy[1]*b["height"]
                page.touchscreen.tap(x,y) if mobile else page.mouse.click(x,y)
            def verificar(panel,canvas,cerrar):
                expect(panel).to_be_visible(timeout=60000)
                expect(panel.locator("summary")).to_have_text("Registro de la app (1)")
                assert panel.locator("pre").text_content()==""
                pulsar(canvas)
                expect(panel.locator("summary")).to_have_text("Registro de la app (2)",timeout=60000)
                assert panel.locator("pre").text_content()==""
                press(panel.locator("summary"))
                expect(panel.locator("pre")).to_have_text("1 [Log.i] REGISTRO_INICIO\n2 [Log.e] REGISTRO_CLIC 1")
                panel.locator("select").select_option("error")
                expect(panel.locator("pre")).to_have_text("2 [Log.e] REGISTRO_CLIC 1")
                # Collapsing the panel and shutting down the guest don't erase
                # its last bounded record. A new session below resets it.
                press(panel.locator("summary"));press(cerrar)
                press(panel.locator("summary"))
                expect(panel.locator("pre")).to_have_text("2 [Log.e] REGISTRO_CLIC 1")
            verificar(page.locator("#registro-invitado-host .apkc-registro-invitado"),page.locator("#vista-previa"),page.locator("#cerrar"))
            page.goto(url+"?superficie=1")
            panel=page.locator("#montaje-compartido")
            page.locator("#instaladas").select_option(digests[1])
            abrir=panel.get_by_role("button",name="Abrir APK",exact=True);cerrar=panel.get_by_role("button",name="Cerrar Android",exact=True)
            press(abrir);expect(cerrar).to_be_enabled(timeout=60000)
            guest=panel.locator(".apkc-registro-invitado")
            verificar(guest,panel.locator("canvas"),cerrar)
            page.locator("#instaladas").select_option(digests[0]);press(abrir);expect(cerrar).to_be_enabled(timeout=60000)
            expect(guest).to_be_hidden()
            assert not errs,errs
            print(f"ANDROID_GUEST_LOGS_OK touch={mobile}",flush=True)
            ctx.close()
        browser.close()
