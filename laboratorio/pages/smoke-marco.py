#!/usr/bin/env python3
"""Measure Android display fit and live hit-testing in the real Pages worker."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from playwright.sync_api import expect, sync_playwright

p=argparse.ArgumentParser()
p.add_argument('site',type=Path)
p.add_argument('apk',type=Path,help='synthetic counter APK: SUMAR or PULSAR')
p.add_argument('--chromium')
args=p.parse_args()
site=args.site.resolve(strict=True)
assert site.name=='apkc-emulador'
with ThreadingHTTPServer(('127.0.0.1',0),partial(SimpleHTTPRequestHandler,directory=site.parent)) as http:
    Thread(target=http.serve_forever,daemon=True).start()
    url=f'http://127.0.0.1:{http.server_port}/apkc-emulador/android/'
    with sync_playwright() as pw:
        browser=pw.chromium.launch(executable_path=args.chromium,args=['--no-sandbox','--disable-dev-shm-usage'])
        for mobile in (False,True):
            ctx=browser.new_context(viewport={'width':390 if mobile else 1040,'height':844},
                                    has_touch=mobile,is_mobile=mobile)
            ctx.add_init_script(r'''
                window.drawn=new Map(); window.orders=0; window.guest=null;
                const send=Worker.prototype.postMessage, cp=CanvasRenderingContext2D.prototype;
                const paint=cp.fillText, clear=cp.clearRect;
                cp.clearRect=function(...a){if(this.canvas.id==='vista-previa') drawn.clear();return clear.apply(this,a)};
                cp.fillText=function(text,x,y,...a){
                    if(this.canvas.id==='vista-previa'){
                        const t=this.getTransform(),m=this.measureText(String(text));
                        if(this.textAlign==='left'||this.textAlign==='start') x+=m.width/2;
                        y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
                        drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,(t.b*x+t.d*y+t.f)/this.canvas.height]);
                    }
                    return paint.call(this,text,x,y,...a);
                };
                Worker.prototype.postMessage=function(m,...a){
                    if(m?.tipo==='ejecutar')orders++;
                    if(!this.__test){
                      this.__test=true;
                      this.addEventListener('message',({data})=>{
                        for(const l of (data?.consola||'').split('\n'))try{
                          const m=JSON.parse(l);if(m.ejecucion&&m.pantalla)guest=m.pantalla;
                        }catch{}
                      });
                    }
                    return send.call(this,m,...a);
                };
            ''')
            page=ctx.new_page()
            faults=[]
            page.on('pageerror',lambda e:faults.append(str(e)))
            page.goto(url)
            page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
            canvas=page.locator('#vista-previa')
            selector=page.get_by_role('combobox',name='Tamaño del marco')
            def option_panel():
                if not selector.is_visible():
                    page.locator('#opciones > summary').click()
            def shape(w,h):
                page.wait_for_function("""([w,h])=>{
                    const c=document.getElementById('vista-previa'),r=c.getBoundingClientRect();
                    return r.width>0 && Math.abs(r.width/r.height-w/h)<0.015;
                }""",arg=[w,h])
                return canvas.bounding_box()
            def tap_counter(want):
                label=page.evaluate('()=>drawn.get("PULSAR") || drawn.get("SUMAR")')
                assert label, page.evaluate('()=>[...drawn.keys()]')
                box=canvas.bounding_box()
                x,y=box['x']+label[0]*box['width'],box['y']+label[1]*box['height']
                if mobile:page.touchscreen.tap(x,y)
                else:page.mouse.click(x,y)
                page.wait_for_function('(t)=>drawn.has(t)',arg=str(want))
                expect(canvas).to_have_attribute('aria-busy','false')
            page.locator('#apk').set_input_files(str(args.apk.resolve()))
            expect(canvas).to_have_attribute('data-instancias-sesion','1',timeout=60000)
            expect(canvas).to_have_attribute('aria-busy','false',timeout=60000)
            first=canvas.get_attribute('data-sesion')
            prior=page.evaluate('()=>guest')
            assert prior and prior['ancho']==360 and prior['alto']==640,prior
            normal=shape(360,640)
            tap_counter(1)
            next_orders=page.evaluate('()=>orders')
            option_panel()
            selector.select_option('411x823')
            alternate=shape(411,823)
            assert abs(normal['width']/normal['height']-alternate['width']/alternate['height'])>0.035
            assert page.evaluate('()=>drawn.has("1")&&guest.ancho===360&&guest.alto===640')
            assert page.evaluate('()=>orders')==next_orders
            expect(canvas).to_have_attribute('data-sesion',first)
            selector.select_option('personalizado')
            page.get_by_role('spinbutton',name='Ancho').fill('0')
            page.get_by_role('spinbutton',name='Alto').fill('450')
            page.get_by_role('button',name='Aplicar',exact=True).click()
            assert shape(411,823)==alternate
            page.get_by_role('spinbutton',name='Ancho').fill('300')
            page.get_by_role('button',name='Aplicar',exact=True).click()
            shape(300,450)
            assert page.evaluate('()=>orders')==next_orders
            expect(canvas).to_have_attribute('data-sesion',first)
            page.locator('#opciones > summary').click()
            tap_counter(2)
            expect(canvas).to_have_attribute('data-sesion',first)
            page.reload()
            shape(300,450)
            option_panel()
            expect(selector).to_have_value('personalizado')
            assert not faults,faults
            print('STANDALONE_FRAME_SIZE_OK', 'touch' if mobile else 'desktop',first,prior)
            ctx.close()
        browser.close()
