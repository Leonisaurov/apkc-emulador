#!/usr/bin/env python3
"""Verify the actual guest PackageManager ListView, not the launcher's mirror."""
import argparse
import hashlib
import io
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from zipfile import ZipFile

from playwright.sync_api import expect, sync_playwright

p = argparse.ArgumentParser()
p.add_argument("site", type=Path, help="built Pages tree named apkc-emulador")
p.add_argument("fixtures", type=Path, help="authored fixtures from TestEmitBrowserIconFixtures")
p.add_argument("--chromium")
args = p.parse_args()
site = args.site.resolve(strict=True)
assert site.name == "apkc-emulador"

a = (args.fixtures / "org.fixture.a.apk").read_bytes()
b = (args.fixtures / "org.fixture.b.apk").read_bytes()
viewer = (args.fixtures / "viewer.apk").read_bytes()
# A distinct unsigned revision with identical executable/resources and package.
copia = io.BytesIO(a)
with ZipFile(copia, "a") as apk:
    apk.comment = b"authored regression fixture revision B"
revisado = copia.getvalue()
entradas = [a, b, revisado, viewer]
sumas = [hashlib.sha256(datos).hexdigest() for datos in entradas]
assert len(set(sumas)) == 4
esperados = ["com.hola.listas", "org.fixture.a", "org.fixture.b"]

with ThreadingHTTPServer(("127.0.0.1", 0), partial(SimpleHTTPRequestHandler, directory=site.parent)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    root = f"http://127.0.0.1:{server.server_port}/apkc-emulador/"
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox", "--disable-background-networking"])
        for touch in (False, True):
            context = browser.new_context(viewport={"width":390 if touch else 1120,"height":844},has_touch=touch,is_mobile=touch)
            context.add_init_script(r"""{
              const post=Worker.prototype.postMessage;
              window.guestModels=[];
              Worker.prototype.postMessage=function(msg,...args){
                if(!this.__seenGuest){
                  this.__seenGuest=true;
                  this.addEventListener('message',({data})=>{
                    for(const linea of (data?.consola||'').split('\n'))try{
                      const m=JSON.parse(linea);
                      if(m.paquete==='com.hola.listas'&&m.ejecucion&&m.raiz){
                        guestModels.push(m); if(guestModels.length>16)guestModels.shift();
                      }
                    }catch{}
                  });
                }
                return post.call(this,msg,...args);
              };
            }""")
            page=context.new_page()
            errores, red = [], []
            page.on("pageerror",lambda e:errores.append(str(e)))
            page.on("request",lambda r:red.append(r.url) if not r.url.startswith(root) else None)
            page.goto(root)
            page.wait_for_function("crossOriginIsolated && !!navigator.serviceWorker.controller")
            android=page.get_by_role("tab",name="Android APK")
            java=page.get_by_role("tab",name="Java 8 JAR")
            iframe=page.locator('iframe[title="Modo Android"]')
            child=iframe.content_frame
            canvas=child.locator("#vista-previa")
            biblioteca=child.locator("#instaladas")
            control=child.locator("#apk")
            def accionar(c):
                c.tap() if touch else c.click()
            def comprobar_lista():
                expect(biblioteca.locator("option")).to_have_count(5,timeout=30000)
                opciones=biblioteca.locator("option").evaluate_all("opciones=>opciones.map(o=>o.value).filter(Boolean)")
                assert sorted(opciones)==sorted(sumas), opciones
            def comprobar_invitado():
                filas=canvas.evaluate(r"""(_, esperado)=>new Promise((ok,fallo)=>{
                  const plazo=performance.now()+15000;
                  function leer(){
                    const m=guestModels.at(-1);
                    const filas=(m?.raiz?.hijos?.[0]?.hijos||[]).map(r=>
                      r.hijos?.find(n=>n.tipo==='TextView')?.textoDinamico).filter(Boolean).sort();
                    if(JSON.stringify(filas)===JSON.stringify(esperado))return ok(filas);
                    if(performance.now()>=plazo)return fallo(Error('PackageManager: '+JSON.stringify(filas)));
                    requestAnimationFrame(leer);
                  }
                  leer();
                })""",esperados)
                assert filas==esperados,filas
                expect(canvas).to_have_attribute("data-instancias-sesion","1")
                expect(canvas).to_have_attribute("aria-busy","false")
            for indice, datos in enumerate(entradas):
                expect(canvas).to_have_attribute("aria-busy","false",timeout=60000)
                expect(child.locator("#abrir")).to_be_enabled(timeout=60000)
                assert control.evaluate("e=>typeof e.onchange==='function'")
                control.set_input_files({"name":f"fixture-{indice}.apk","mimeType":"application/vnd.android.package-archive","buffer":datos})
                expect(biblioteca.locator("option")).to_have_count(indice+2,timeout=30000)
            comprobar_lista()
            comprobar_invitado()
            sesion=canvas.get_attribute("data-sesion")
            assert sesion
            accionar(java)
            expect(java).to_have_attribute("aria-selected","true")
            expect(iframe).to_be_hidden()
            expect(page.locator('iframe[title="Modo Java 8"]').content_frame.locator("#java-run")).to_be_enabled()
            accionar(android)
            expect(iframe).to_be_visible()
            assert canvas.get_attribute("data-sesion")==sesion
            comprobar_lista()
            comprobar_invitado()
            page.reload()
            expect(android).to_have_attribute("aria-selected","true")
            comprobar_lista()
            biblioteca.select_option(sumas[-1])
            accionar(child.get_by_role("button",name="Abrir instalada"))
            comprobar_invitado()
            assert not errores,errores
            assert not red,red
            print(f"PAGES_GUEST_PACKAGE_MANAGER_TWO_PACKAGES_ONE_PER_REVISION_PERSISTED touch={touch}",flush=True)
            context.close()
        browser.close()
