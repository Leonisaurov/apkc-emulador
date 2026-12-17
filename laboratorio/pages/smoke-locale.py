#!/usr/bin/env python3
"""Exercise the real standalone Android worker with a synthetic localized APK."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from hashlib import sha256
from pathlib import Path
from threading import Thread
from playwright.sync_api import expect, sync_playwright

p = argparse.ArgumentParser()
p.add_argument('site', type=Path)
p.add_argument('apk', type=Path)
p.add_argument('--chromium')
args = p.parse_args()
site = args.site.resolve(strict=True)
assert site.name == 'apkc-emulador'
with ThreadingHTTPServer(('127.0.0.1', 0), partial(SimpleHTTPRequestHandler, directory=site.parent)) as http:
    Thread(target=http.serve_forever, daemon=True).start()
    url = 'http://127.0.0.1:%s/apkc-emulador/android/' % http.server_port
    with sync_playwright() as probe:
        browser = probe.chromium.launch(executable_path=args.chromium, args=['--no-sandbox','--disable-dev-shm-usage'])
        for mobile in (False, True):
            ctx = browser.new_context(viewport={'width':390 if mobile else 1040, 'height':844},
                                      has_touch=mobile, is_mobile=mobile, locale='en-US')
            ctx.add_init_script(r'''
                window.drawn=new Map(); window.boots=[];
                const proto=CanvasRenderingContext2D.prototype, paint=proto.fillText;
                const clear=proto.clearRect, send=Worker.prototype.postMessage;
                proto.clearRect=function(...args){
                    if(this.canvas.id==='vista-previa') drawn.clear();
                    return clear.apply(this,args);
                };
                proto.fillText=function(text,x,y,...args){
                    if(this.canvas.id==='vista-previa'){
                        const t=this.getTransform(), m=this.measureText(String(text));
                        if(this.textAlign==='left'||this.textAlign==='start') x+=m.width/2;
                        y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
                        drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,
                                               (t.b*x+t.d*y+t.f)/this.canvas.height]);
                    }
                    return paint.call(this,text,x,y,...args);
                };
                Worker.prototype.postMessage=function(msg,...rest){
                    const a=msg?.argv;
                    if(a?.[0]==='preview'&&a.at(-1)==='/laboratorio/entrada.apk'&&!a.includes('--sin-ejecutar')){
                        const l=a.indexOf('--locale'); boots.push(l<0?'':a[l+1]);
                    }
                    return send.call(this,msg,...rest);
                };
            ''')
            page=ctx.new_page()
            page.on("pageerror",lambda e: print("PAGE_ERROR", e, flush=True))
            page.goto(url)
            page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
            page.locator("#idioma-app").wait_for(state="attached")
            locale=page.get_by_label('Idioma de la app', exact=True)
            def open_locale():
                if not locale.is_visible():
                    summary=page.locator('#opciones > summary')
                    summary.tap() if mobile else summary.click()
                expect(locale).to_be_visible()
            open_locale()
            expect(locale).to_have_value('')
            assert page.evaluate('async()=> (await import("./locale-app.js")).argumentosLocaleApp("fr-CA")')==[]
            host_lang=page.evaluate('()=>[document.documentElement.lang,navigator.language]')
            canvas=page.locator('#vista-previa')
            aplicar=page.locator('#aplicarIdiomaActivo')
            expect(aplicar).to_be_disabled()
            locale.select_option('es-MX')
            expect(aplicar).to_be_disabled()  # a preference does not boot a stopped app
            assert page.evaluate('()=>boots.length===0')
            locale.select_option('')
            def wait_picture(label, session=None):
                expect(canvas).to_have_attribute('aria-busy','false',timeout=60000)
                page.wait_for_function('(t)=>drawn.has(t)',arg=label,timeout=60000)
                got=canvas.get_attribute('data-sesion')
                assert got and (session is None or got==session), (got,session)
                return got
            apk=args.apk.read_bytes()
            fin=apk.rfind(b"PK\x05\x06")
            assert fin+22==len(apk)
            comentario=b'otra copia instalada'
            otro=apk[:fin+20]+len(comentario).to_bytes(2,'little')+comentario
            page.locator('#apk').set_input_files(dict(name='otra.apk',mimeType='application/vnd.android.package-archive',buffer=otro))
            prep=wait_picture('LOCALE_BASE')
            page.wait_for_function('(h)=>[...document.querySelectorAll("#instaladas option")].some(o=>o.value===h)',arg=sha256(otro).hexdigest())
            page.locator('#apk').set_input_files(str(args.apk.resolve()))
            first=wait_picture('LOCALE_BASE')
            assert first!=prep
            hash_activo=sha256(apk).hexdigest()
            page.wait_for_function('(h)=>[...document.querySelectorAll("#instaladas option")].some(o=>o.value===h)',arg=hash_activo)
            page.locator('#instaladas').select_option(sha256(otro).hexdigest())
            # The real settings menu overlays the app. Close it deliberately before
            # directing a trusted touch to the app, not to anything above the canvas.
            summary=page.locator('#opciones > summary')
            summary.tap() if mobile else summary.click()
            expect(locale).to_be_hidden()
            pos=page.evaluate('()=>drawn.get("PULSAR")')
            assert pos, page.evaluate('()=>[...drawn.keys()]')
            box=canvas.bounding_box()
            x,y=box['x']+pos[0]*box['width'],box['y']+pos[1]*box['height']
            if mobile: page.touchscreen.tap(x,y)
            else: page.mouse.click(x,y)
            wait_picture('1',first)
            open_locale()
            locale.select_option('es')
            wait_picture('1',first)
            assert page.evaluate('()=>drawn.has("LOCALE_BASE")&&boots.length===2')
            expect(aplicar).to_be_enabled()
            # A retained File can disappear or change on disk. Mutate only the
            # bytes this browser test sees before confirmation; do not replace
            # either library entry, and do not allow a failed hash to restart.
            page.evaluate('''()=>{const read=File.prototype.arrayBuffer;
              File.prototype.arrayBuffer=async function(...a){
                File.prototype.arrayBuffer=read;
                const b=await read.apply(this,a);
                new Uint8Array(b)[b.byteLength-1]^=1;
                return b;
              };}''')
            aplicar.tap() if mobile else aplicar.click()
            expect(page.locator('#estado')).to_contain_text('ya no coincide')
            wait_picture('1',first)
            assert page.evaluate('()=>boots.length===2')
            aplicar.tap() if mobile else aplicar.click()
            second=wait_picture('LOCALE_ESPANA')
            assert first!=second
            expect(page.locator('#apk-activa')).to_contain_text(hash_activo[:8])
            open_locale()
            expect(aplicar).to_be_disabled()
            locale.select_option('es-MX')
            wait_picture('LOCALE_ESPANA',second)
            page.locator('#reiniciar').click()
            third=wait_picture('LOCALE_MEXICO')
            assert second!=third
            assert page.evaluate('()=>boots')==['','','es','es-MX']
            assert page.evaluate('()=>[document.documentElement.lang,navigator.language]')==host_lang
            # SessionStorage is scoped to this tab, and never written to the APK.
            fresh=ctx.new_page()
            fresh.goto(url)
            expect(fresh.get_by_label('Idioma de la app')).to_have_value('')
            fresh.close()
            page.reload()
            expect(page.get_by_label('Idioma de la app')).to_have_value('es-MX')
            print('STANDALONE_LOCALE_OK', 'touch' if mobile else 'desktop', first, second, third, host_lang)
            ctx.close()
        browser.close()
