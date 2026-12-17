#!/usr/bin/env python3
"""Exercise guest Menu callbacks through the opt-in shared surface."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from playwright.sync_api import expect, sync_playwright

p = argparse.ArgumentParser()
p.add_argument('site', type=Path)
p.add_argument('menu_apk', type=Path)
p.add_argument('plain_apk', type=Path, help='counter fixture without menu callbacks')
p.add_argument('--chromium')
args = p.parse_args()
site=args.site.resolve(strict=True)
assert site.name=='apkc-emulador'
with ThreadingHTTPServer(('127.0.0.1',0),partial(SimpleHTTPRequestHandler,directory=site.parent)) as server:
    Thread(target=server.serve_forever,daemon=True).start()
    url=f'http://127.0.0.1:{server.server_port}/apkc-emulador/android/'
    with sync_playwright() as worker:
        browser=worker.chromium.launch(executable_path=args.chromium,args=['--no-sandbox','--disable-dev-shm-usage'])
        for mobile in (False,True):
            ctx=browser.new_context(viewport={'width':320 if mobile else 1040,'height':844},
                                    has_touch=mobile,is_mobile=mobile)
            ctx.add_init_script(r'''
                window.drawn=new Map(); window.commands=[]; window.menus=[]; window.exactos=[];
                const proto=CanvasRenderingContext2D.prototype,send=Worker.prototype.postMessage;
                const base=proto.fillText,clear=proto.clearRect;
                proto.clearRect=function(...a){if(this.canvas.getAttribute('aria-label')==='Pantalla Android compartida')drawn.clear();return clear.apply(this,a)};
                proto.fillText=function(text,x,y,...a){
                  if(this.canvas.getAttribute('aria-label')==='Pantalla Android compartida'){
                    const t=this.getTransform(),m=this.measureText(String(text));
                    if(this.textAlign==='left'||this.textAlign==='start')x+=m.width/2;
                    y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
                    drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,(t.b*x+t.d*y+t.f)/this.canvas.height]);
                  }
                  return base.call(this,text,x,y,...a);
                };
                Worker.prototype.postMessage=function(m,...a){
                    if(m?.argv?.includes('--sesion')) commands.push(m.argv);
                    if(m?.tipo==='metodo-exacto-local') exactos.push([m.paquete,m.sesion]);
                    if(!this.witness){this.witness=true;this.addEventListener('message',({data})=>{
                      for(const l of (data?.consola||'').split('\n'))try{
                        const m=JSON.parse(l);if(m.ejecucion?.menu)menus.push(m.ejecucion.menu);
                      }catch{}
                    });}
                    return send.call(this,m,...a);
                };
            ''')
            page=ctx.new_page()

            errors=[]
            page.on('pageerror',lambda e:errors.append(str(e)))
            page.goto(url)
            page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
            from hashlib import sha256
            select=page.locator("#instaladas")
            digests=[sha256(f.read_bytes()).hexdigest() for f in (args.menu_apk,args.plain_apk)]
            for f,digest in zip((args.menu_apk,args.plain_apk),digests):
                page.locator('#apk').set_input_files(str(f.resolve()))
                expect(page.locator('#apk-activa')).to_contain_text(digest[:8],timeout=60000)
                expect(page.locator('#vista-previa')).to_have_attribute('aria-busy','false')
            page.goto(url+'?superficie=1')
            panel=page.locator('#montaje-compartido')
            menu=panel.get_by_role('button',name='Menú Android',exact=True)
            items=panel.get_by_role('group',name='Opciones de la aplicación')
            abrir=panel.get_by_role('button',name='Abrir APK',exact=True)
            cerrar=panel.get_by_role('button',name='Cerrar Android',exact=True)
            def press(loc):
                loc.tap() if mobile else loc.click()
            expect(menu).to_be_disabled()
            select.select_option(digests[0])
            press(abrir)
            expect(menu).to_be_enabled(timeout=60000)
            target=page.locator('#vista-previa')
            first=target.get_attribute('data-sesion')
            page.wait_for_function('()=>drawn.has("SUMAR") || drawn.has("PULSAR")')
            xy=page.evaluate('()=>drawn.get("SUMAR") || drawn.get("PULSAR")')
            box=panel.locator("canvas").bounding_box()
            x,y=box['x']+xy[0]*box['width'],box['y']+xy[1]*box['height']
            page.touchscreen.tap(x,y) if mobile else page.mouse.click(x,y)
            page.wait_for_function('()=>drawn.has("Count 1")')
            press(menu)
            action=items.get_by_role('button',name='Guest action 1')
            disabled=items.get_by_role('button',name='Disabled guest item')
            expect(disabled).to_be_disabled()
            expect(items.get_by_role('button',name='Hidden guest item')).to_have_count(0)
            expect(action).to_have_attribute('data-id-menu','menu/1')
            if mobile:
                press(menu)
            else:
                expect(action).to_be_focused()
                page.keyboard.press('Escape')
            expect(items).to_be_hidden()
            assert page.evaluate('()=>commands.at(-1).includes("--atras")&&!commands.at(-1).includes("--pulsar")')
            press(menu)
            press(action)
            expect(items).to_be_hidden()
            page.wait_for_function('()=>drawn.has("MENU_OK 1")')
            expect(target).to_have_attribute('data-sesion',first)
            expect(target).to_have_attribute('data-instancias-sesion','1')
            expect(page.locator('#apk-activa')).to_contain_text(digests[0][:8])
            press(cerrar)
            expect(menu).to_be_disabled()
            select.select_option(digests[1])
            press(abrir)
            expect(menu).to_be_enabled(timeout=60000)
            press(menu)
            expect(panel.get_by_role('status')).to_have_text('La app no publicó un menú de opciones.')
            expect(items).to_be_hidden()
            assert page.evaluate('()=>commands.filter(a=>a.includes("--menu-item")).map(a=>a[a.indexOf("--menu-item")+1])')==['menu/1']
            assert page.locator('iframe').count()==0 and not errors, errors
            print(f'APKC_SHARED_ANDROID_MENU_OWNER_OK touch={mobile}',flush=True)
            ctx.close()
        browser.close()
