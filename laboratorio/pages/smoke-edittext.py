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
                window.drawn = new Map(); window.dialogDrawn = new Set(); window.commands = []; window.clips = new Map();
                const paths = new WeakMap(), activeClips = new WeakMap();
                const ctx = CanvasRenderingContext2D.prototype;
                const fill = ctx.fillText, clear = ctx.clearRect, rect = ctx.rect, clip = ctx.clip;
                const begin = ctx.beginPath, save = ctx.save, restore = ctx.restore, saved = new WeakMap();
                const send = Worker.prototype.postMessage;
                ctx.clearRect = function(...args) {
                    if (this.canvas.id === 'vista-previa') { drawn.clear(); dialogDrawn.clear(); clips.clear(); }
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
                    } else if (!this.canvas.isConnected) dialogDrawn.add(String(text));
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
            limitations = page.locator('#abrir-limitaciones')
            expect(limitations).to_be_hidden()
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
            page.keyboard.type('abc')
            page.keyboard.press('ArrowLeft')
            page.keyboard.insert_text('Z')
            expect(field).to_have_value('abZc')
            field.dispatch_event('compositionstart')
            field.dispatch_event('keydown', {'key': 'Enter', 'isComposing': True, 'keyCode': 229})
            expect(field).to_be_focused()
            assert not page.evaluate("commands.some(o => o.includes('--escribir'))")
            field.dispatch_event('compositionend')
            page.evaluate("""()=>{
              const canvas=document.getElementById('vista-previa');
              const ids=['abrir','instaladas','abrirUltima','atrasAndroid','reiniciar'];
              const barra=()=>ids.map(id=>{
                const b=document.getElementById(id), s=getComputedStyle(b);
                const r=b.getBoundingClientRect();
                return {id,lock:b.disabled,opacity:s.opacity,color:s.color,
                  background:s.backgroundColor,rect:[r.x,r.y,r.width,r.height]};
              });
              window.snapshots=[]; window.toolbarInicial=barra();
              new MutationObserver(()=>{
                if(canvas.getAttribute('aria-busy')==='true')
                  snapshots.push(barra());
              }).observe(canvas,{attributes:true,attributeFilter:['aria-busy']});
            }""")
            press_painted('SEARCH')
            page.wait_for_function("drawn.has('RECEIVED ABZC') || drawn.has('RECEIVED abZc')")
            order = page.evaluate("commands.find(o => o.includes('--escribir') && o.includes('--pulsar'))")
            assert order.index('--escribir') < order.index('--pulsar'), order
            assert order[order.index('--escribir') + 1].endswith('/abZc'), order
            expect(field).to_be_hidden()

            press_painted('abZc')
            expect(field).to_have_value('abZc')
            page.keyboard.type('final')
            page.keyboard.press('Enter')
            expect(field).to_be_hidden()
            page.wait_for_function("drawn.has('final')")
            assert canvas.get_attribute('data-sesion') == original_session

            def label_visible(text):
                return page.wait_for_function("label => drawn.has(label)", arg=text)
            def turn_count():
                return page.evaluate("()=>snapshots.length")

            expect(canvas).to_have_attribute('aria-busy','false')
            n_turns = turn_count()
            x, y, _, canvas_box = press_painted('RECEIVED ABZC' if page.evaluate("drawn.has('RECEIVED ABZC')") else 'RECEIVED abZc')
            # A custom Dialog paints onto a detached layer composited onto the activity canvas.
            page.wait_for_function("dialogDrawn.has('GUEST DETAILS 1')")
            expect(canvas).to_have_attribute('aria-busy','false')
            assert turn_count() > n_turns
            assert canvas.bounding_box() == canvas_box
            n_turns = turn_count()
            before = page.evaluate("commands.length")
            # Tap the underlying Search control's coordinates, outside the custom
            # Dialog. A leaked click would reopen its Dialog or send another action.
            page.touchscreen.tap(x,y) if touch else page.mouse.click(x,y)
            label_visible('OPEN 1 CANCEL 1 DISMISS 1')
            expect(canvas).to_have_attribute('aria-busy','false')
            assert turn_count() > n_turns
            assert canvas.bounding_box() == canvas_box
            assert canvas.get_attribute('data-sesion') == original_session
            turns = page.evaluate("""from => commands.slice(from)
              .filter(a=>a.includes('--pulsar'))
              .map(a=>a[a.indexOf('--pulsar')+1])""", before)
            assert len(turns)==1 and turns[0].startswith('dialogo/afuera-'), turns
            assert not page.evaluate("dialogDrawn.has('GUEST DETAILS 1') || dialogDrawn.has('GUEST DETAILS 2')")
            assert page.evaluate("""()=>{
              return snapshots.length>=3 && snapshots.every(turn=>turn.every((c,i)=>{
                const old=toolbarInicial[i];
                return c.lock && c.opacity===old.opacity && c.color===old.color
                  && c.background===old.background && c.rect.every((v,k)=>v===old.rect[k]);
              }));
            }"""), page.evaluate("({toolbarInicial,snapshots})")
            expect(limitations).to_be_hidden()
            press_painted('OPEN 1 CANCEL 1 DISMISS 1')
            label_visible('MODELED SERVICE')
            expect(limitations).to_have_text('Limitaciones (1)')
            limitations.tap() if touch else limitations.click()
            details = page.get_by_role('region', name='Limitaciones de esta sesión')
            expect(details).to_be_visible()
            expect(details.get_by_role('listitem')).to_have_text(
                'La app usó funciones de Android que el emulador simula parcialmente.')
            assert 'PowerManager' not in details.inner_text()
            assert details.evaluate('e=>e.getBoundingClientRect().right<=innerWidth')
            page.keyboard.press('Escape')
            expect(details).to_be_hidden()
            power = page.locator('#cerrar')
            power.tap() if touch else power.click()
            expect(limitations).to_be_hidden()
            page.locator('#apk').set_input_files(str(args.apk.resolve()))
            label_visible('Edit here')
            expect(limitations).to_be_hidden()
            assert not errors and all(r.startswith(origin) for r in requests), (errors, requests)
            print(f'Android limitations: structured warning visible, no empty panel or raw text (touch={touch})')
            print(f'Android inline EditText: caret, IME, Search, guest Dialog dismiss, and stable toolbar passed (touch={touch})')
            ctx.close()
