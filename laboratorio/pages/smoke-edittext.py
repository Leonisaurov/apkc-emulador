#!/usr/bin/env python3
"""Verify direct Android text entry and the real guest Search callback."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument('site', type=Path)
parser.add_argument('apk', type=Path)
parser.add_argument('--chromium')
args = parser.parse_args()
site = args.site.resolve(strict=True)
with ThreadingHTTPServer(('127.0.0.1', 0),
                         partial(SimpleHTTPRequestHandler, directory=site.parent)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    origin = f'http://127.0.0.1:{server.server_port}/'
    with sync_playwright() as worker:
        browser = worker.chromium.launch(executable_path=args.chromium)
        for touch in (False, True):
            ctx = browser.new_context(viewport={'width': 390 if touch else 1040, 'height': 844},
                                      has_touch=touch, is_mobile=touch)
            errors, requests = [], []
            ctx.add_init_script(r'''
                window.drawn = new Map(); window.commands = []; window.clips = new Map();
                const paths = new WeakMap(), activeClips = new WeakMap();
                const ctx = CanvasRenderingContext2D.prototype;
                const fill = ctx.fillText, clear = ctx.clearRect, rect = ctx.rect, clip = ctx.clip;
                const begin = ctx.beginPath, save = ctx.save, restore = ctx.restore, saved = new WeakMap();
                const send = Worker.prototype.postMessage;
                ctx.clearRect = function(...args) {
                    if (this.canvas.id === 'vista-previa') { drawn.clear(); clips.clear(); }
                    return clear.apply(this, args);
                };
                ctx.save = function(...args) {
                    if (this.canvas.id === 'vista-previa') {
                        if (!saved.has(this)) saved.set(this, []);
                        saved.get(this).push(activeClips.get(this));
                    }
                    return save.apply(this, args);
                };
                ctx.restore = function(...args) {
                    if (this.canvas.id === 'vista-previa') activeClips.set(this, saved.get(this)?.pop());
                    return restore.apply(this, args);
                };
                ctx.beginPath = function(...args) {
                    if (this.canvas.id === 'vista-previa') paths.delete(this);
                    return begin.apply(this, args);
                };
                ctx.rect = function(x,y,w,h) {
                    if (this.canvas.id === 'vista-previa') {
                        const t=this.getTransform();
                        paths.set(this, [t.a*x+t.e, t.d*y+t.f, t.a*w, t.d*h, t.a, t.d]);
                    }
                    return rect.call(this,x,y,w,h);
                };
                ctx.clip = function(...args) {
                    if (this.canvas.id === 'vista-previa' && paths.has(this)) activeClips.set(this, paths.get(this));
                    return clip.apply(this, args);
                };
                ctx.fillText = function(text,x,y,...args) {
                    if (this.canvas.id === 'vista-previa') {
                        const t=this.getTransform(), m=this.measureText(String(text));
                        if (this.textAlign==='left' || this.textAlign==='start') x+=m.width/2;
                        y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
                        drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,
                                               (t.b*x+t.d*y+t.f)/this.canvas.height]);
                        if (activeClips.get(this)) clips.set(String(text),activeClips.get(this));
                    }
                    return fill.call(this,text,x,y,...args);
                };
                Worker.prototype.postMessage = function(m,...args) {
                    if (m?.argv?.includes('--sesion')) commands.push(m.argv);
                    return send.call(this,m,...args);
                };
            ''')
            page = ctx.new_page()
            page.on('pageerror', lambda e: errors.append(str(e)))
            page.on('request', lambda q: requests.append(q.url))
            page.goto(f'{origin}{site.name}/android/')
            page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
            page.locator('#apk').set_input_files(str(args.apk.resolve()))
            canvas, field = page.locator('#vista-previa'), page.locator('#texto')
            def press_painted(text):
                xy = page.wait_for_function('label => drawn.get(label)', arg=text).json_value()
                expect(canvas).to_have_attribute('aria-busy', 'false', timeout=15000)
                box = canvas.bounding_box()
                x, y = box['x'] + box['width']*xy[0], box['y'] + box['height']*xy[1]
                # Use the actual Android text clip drawn on the canvas, not the native input
                # geometry or an obsolete solid background. This authored field uses a 1px
                # inset around its measured box; sample a clear part for the visible backdrop.
                b = page.evaluate("""label => {
                    const r = clips.get(label), c = document.getElementById('vista-previa');
                    if (!r) return null;
                    const [x,y,w,h,px,py] = r, unpack=(u,v)=>[u/c.width,v/c.height];
                    const rgb = Array.from(c.getContext('2d').getImageData(
                        Math.floor(x+w-3*px), Math.floor(y+3*py), 1, 1).data).slice(0,3);
                    return [...unpack(x-px,y-py), ...unpack(w+2*px,h+2*py), rgb];
                }""", text)
                if touch:
                    page.touchscreen.tap(x, y)
                else:
                    page.mouse.click(x, y)
                return x, y, b, box

            expect(field).to_be_hidden()
            botones = page.get_by_role('button').count()
            x, y, pintado, lienzo = press_painted('Edit here')
            original_session = canvas.get_attribute('data-sesion')
            expect(field).to_be_focused()
            box = field.bounding_box()
            assert box['x'] <= x < box['x'] + box['width'] and box['y'] <= y < box['y'] + box['height'], box
            assert pintado, 'no canvas clip for the painted EditText label'
            l,t,w,h,tono = pintado
            esperado = (lienzo['x']+l*lienzo['width'],lienzo['y']+t*lienzo['height'],w*lienzo['width'],h*lienzo['height'])
            assert all(abs(box[k]-e)<0.51 for k,e in zip(('x','y','width','height'),esperado)), (box,esperado)
            assert page.get_by_role('button').count() == botones
            estilo = field.evaluate('(e)=>{const s=getComputedStyle(e);return [s.backgroundColor,s.color,s.caretColor,s.borderTopWidth,s.animationName]}')
            rgb = 'rgb(' + ', '.join(map(str, tono)) + ')'
            assert estilo[0]==rgb and estilo[1]==estilo[2] and estilo[3:]==['0px','none'], estilo
            expect(field).to_have_value('Edit here')
            inicio, fin = field.evaluate('(e)=>[e.selectionStart,e.selectionEnd]')
            assert 0 < inicio == fin < len('Edit here'), (inicio,fin)
            page.keyboard.press('Control+a')
            page.keyboard.type('abc')
            page.keyboard.press('ArrowLeft')
            page.keyboard.insert_text('Z')
            expect(field).to_have_value('abZc')
            field.dispatch_event('compositionstart')
            field.evaluate("""e => {e.value='provisional漢';
                e.dispatchEvent(new InputEvent('input',{isComposing:true,bubbles:true}));}""")
            field.dispatch_event('keydown', {'key': 'Enter', 'isComposing': True, 'keyCode': 229})
            expect(field).to_be_focused()
            # Las escrituras en vivo que ya estaban pendientes pueden salir.
            # Nunca se envía el búfer de composición provisional.
            assert not page.evaluate("commands.some(o => o.some(v => String(v).includes('provisional漢')))")
            field.evaluate("e=>{e.value='abZc'}")
            field.dispatch_event('compositionend')
            press_painted('SEARCH')
            page.wait_for_function("drawn.has('RECEIVED ABZC') || drawn.has('RECEIVED abZc')")
            orders = page.evaluate("commands.filter(o => o.includes('--escribir') || o.includes('--pulsar'))")
            assert not any('provisional漢' in str(o) for o in orders)
            # Una escritura viva puede adelantarse al botón; si se juntan en
            # una orden, --escribir debe aparecer antes de --pulsar.
            secuencia = [(a,v) for o in orders for a,v in zip(o,o[1:]) if a in ('--escribir','--pulsar')]
            ultimo = max(i for i,(a,v) in enumerate(secuencia) if a=='--escribir')
            assert secuencia[ultimo][1].endswith('/abZc') and ultimo < len(secuencia)-1 and secuencia[-1][0]=='--pulsar',secuencia
            expect(field).to_be_hidden()

            press_painted('abZc')
            expect(field).to_have_value('abZc')
            inicio, fin = field.evaluate('(e)=>[e.selectionStart,e.selectionEnd]')
            assert 0 < inicio == fin < len('abZc'), (inicio,fin)
            page.keyboard.type('Q')
            editada = 'abZc'[:inicio] + 'Q' + 'abZc'[inicio:]
            expect(field).to_have_value(editada)
            page.keyboard.press('Enter')
            expect(field).to_be_hidden()
            page.wait_for_function('t=>drawn.has(t)', arg=editada)
            press_painted(editada)
            expect(field).to_have_value(editada)
            # Una selección explícita sí reemplaza el texto: tocar inicialmente no.
            page.keyboard.press('Control+a')
            page.keyboard.type('final')
            page.keyboard.press('Enter')
            expect(field).to_be_hidden()
            page.wait_for_function("drawn.has('final')")
            assert canvas.get_attribute('data-sesion') == original_session
            assert not errors and all(r.startswith(origin) for r in requests), (errors, requests)
            print(f'Android inline EditText: caret, composition guard and Search passed (touch={touch})')
            ctx.close()
