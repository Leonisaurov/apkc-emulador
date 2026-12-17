#!/usr/bin/env python3
"""Exercise guest Menu callbacks (not host ⋮) in the actual standalone worker."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from zipfile import ZipFile
from playwright.sync_api import expect, sync_playwright

p = argparse.ArgumentParser()
p.add_argument('site', type=Path)
p.add_argument('menu_apk', type=Path)
p.add_argument('plain_apk', type=Path, help='counter fixture without menu callbacks')
p.add_argument('--chromium')
p.add_argument('--hosted-exact-denial', action='store_true', help='exercise the authored APK denied exact DEX path')
args = p.parse_args()
site=args.site.resolve(strict=True)
assert site.name=='apkc-emulador'
with ThreadingHTTPServer(('127.0.0.1',0),partial(SimpleHTTPRequestHandler,directory=site.parent)) as server:
    Thread(target=server.serve_forever,daemon=True).start()
    url=f'http://127.0.0.1:{server.server_port}/apkc-emulador/android/'
    with sync_playwright() as worker:
        browser=worker.chromium.launch(executable_path=args.chromium,args=['--no-sandbox','--disable-dev-shm-usage'])
        for mobile in (False,True):
            ctx=browser.new_context(viewport={'width':390 if mobile else 1040,'height':844},
                                    has_touch=mobile,is_mobile=mobile)
            ctx.add_init_script(r'''
                window.drawn=new Map(); window.commands=[]; window.menus=[]; window.exactos=[];
                const proto=CanvasRenderingContext2D.prototype,send=Worker.prototype.postMessage;
                const base=proto.fillText,clear=proto.clearRect;
                proto.clearRect=function(...a){if(this.canvas.id==='vista-previa')drawn.clear();return clear.apply(this,a)};
                proto.fillText=function(text,x,y,...a){
                  if(this.canvas.id==='vista-previa'){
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
            requests=[]
            page.on('request',lambda q:requests.append(q.url))
            page.on('pageerror',lambda e:errors.append(str(e)))
            page.goto(url)
            page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
            canvas=page.locator('#vista-previa')
            menu=page.get_by_role('button',name='Menú de la app Android')
            items=page.locator('#menuAndroidItems')
            def press(loc):
                if mobile: loc.tap()
                else: loc.click()
            def click_count(outside=False):
                xy=page.evaluate('()=>drawn.get("SUMAR") || drawn.get("PULSAR")')
                assert xy, page.evaluate('()=>[...drawn.keys()]')
                box=canvas.bounding_box()
                x,y=box['x']+(0.18 if outside else xy[0])*box['width'],box['y']+xy[1]*box['height']
                if mobile: page.touchscreen.tap(x,y)
                else: page.mouse.click(x,y)
            expect(menu).to_be_disabled()
            page.locator('#apk').set_input_files(str(args.menu_apk.resolve()))
            expect(menu).to_be_enabled(timeout=60000)
            first=canvas.get_attribute('data-sesion')
            click_count()
            page.wait_for_function('()=>drawn.has("Count 1")')
            expect(menu).to_be_enabled()
            options=page.locator('#opciones > summary')
            before=page.evaluate('()=>commands.length')
            press(options)
            expect(page.locator('#config-locale')).to_be_visible()
            assert page.evaluate('()=>commands.length')==before
            press(options)
            press(menu)
            expect(items).to_be_visible()
            expect(items.get_by_role('button',name='Disabled guest item')).to_be_disabled()
            expect(items.get_by_role('button',name='Hidden guest item')).to_have_count(0)
            expect(items.get_by_role('button',name='Guest action 1')).to_have_attribute('data-id-menu','menu/1')
            assert page.evaluate('()=>menus.at(-1).items.some(i=>i.id==="menu/2"&&i.deshabilitado===true)')
            if not mobile: expect(items.get_by_role('button',name='Guest action 1')).to_be_focused()
            # Escape closes host settings first; only Escape of the guest menu
            # sends Android Back. Touch taps outside dismiss without click-through.
            if not mobile:
                press(options)
                page.keyboard.press('Escape')
                expect(items).to_be_visible()
                page.keyboard.press('Escape')
            else:
                click_count(outside=True)
            expect(items).to_be_hidden()
            expect(menu).to_be_enabled()
            assert page.evaluate('()=>drawn.has("Count 1")&&!drawn.has("Count 2")')
            assert page.evaluate('()=>commands.at(-1).includes("--atras")&&!commands.at(-1).includes("--pulsar")')
            press(menu)
            action=items.get_by_role('button',name='Guest action 1')
            expect(action).to_be_enabled()
            press(action)
            expect(items).to_be_hidden()
            page.wait_for_function('()=>drawn.has("MENU_OK 1")')
            assert page.evaluate('()=>menus.at(-1).seleccionado==="menu/1"')
            expect(canvas).to_have_attribute('data-sesion',first)
            assert page.evaluate('()=>commands.filter(a=>a.includes("--menu-item")).map(a=>a[a.indexOf("--menu-item")+1])')==['menu/1']
            if args.hosted_exact_denial:
                with ZipFile(args.menu_apk) as apk:
                    dex=apk.read("classes.dex")
                press(options)
                press(page.locator('#metodoExacto'))
                dialog=page.locator('#dialogoMetodoExacto')
                expect(dialog).to_be_visible()
                expect(page.locator('#paqueteMetodoExacto')).to_have_text('com.hola.contador')
                page.locator('#firmaMetodoExacto').fill(
                    'Lcom/hola/contador/MainActivity$1;/inexistente(Landroid/view/View;)V')
                with page.expect_file_chooser() as picker:
                    press(page.locator('#archivoMetodoExacto'))
                picker.value.set_files({'name':'authored.dex','mimeType':'application/octet-stream','buffer':dex})
                apply=page.locator('#aplicarMetodoExacto')
                expect(apply).to_be_disabled()
                page.locator('#propioMetodoExacto').check()
                apply.evaluate("b=>b.click()")
                expect(dialog).to_be_visible()
                assert page.evaluate("()=>exactos.length") == 0
                press(apply)
                expect(page.locator('#estado')).to_contain_text('el método seleccionado no está declarado')
                page.wait_for_function('()=>drawn.has("MENU_OK 1")')
                expect(canvas).to_have_attribute('data-sesion',first)
                expect(canvas).to_have_attribute('data-instancias-sesion','1')
                assert page.evaluate("()=>exactos")==[['com.hola.contador',int(first)]]
                print('ANDROID_EXACT_METHOD_UNTRUSTED_AND_UNDECLARED_WITHHELD', 'touch' if mobile else 'desktop')
            page.locator('#apk').set_input_files(str(args.plain_apk.resolve()))
            expect(menu).to_be_enabled(timeout=60000)
            expect(canvas).not_to_have_attribute('data-sesion',first)
            press(menu)
            expect(menu).to_be_enabled(timeout=60000)
            expect(items).to_be_hidden()
            assert 'onCreateOptionsMenu' in page.locator('#estado').inner_text() or 'no publicó' in page.locator('#estado').inner_text()
            expect(canvas).to_have_attribute('data-instancias-sesion','1')
            assert page.evaluate('()=>commands.filter(a=>a.includes("--menu-item")).length')==1
            assert not errors,errors
            assert all(r.startswith(url.rsplit('/android/',1)[0]+'/') for r in requests),requests
            print('ANDROID_APP_MENU_OK', 'touch' if mobile else 'desktop',first)
            ctx.close()
        browser.close()
