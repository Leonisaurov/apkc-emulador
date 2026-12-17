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
                window.drawn = new Map(); window.commands = [];
                const ctx = CanvasRenderingContext2D.prototype;
                const fill = ctx.fillText, clear = ctx.clearRect, send = Worker.prototype.postMessage;
                ctx.clearRect = function(...args) {
                    if (this.canvas.id === 'vista-previa') drawn.clear();
                    return clear.apply(this, args);
                };
                ctx.fillText = function(text,x,y,...args) {
                    if (this.canvas.id === 'vista-previa') {
                        const t=this.getTransform(), m=this.measureText(String(text));
                        if (this.textAlign==='left' || this.textAlign==='start') x+=m.width/2;
                        y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
                        drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,
                                               (t.b*x+t.d*y+t.f)/this.canvas.height]);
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
                box = canvas.bounding_box()
                x, y = box['x'] + box['width']*xy[0], box['y'] + box['height']*xy[1]
                if touch:
                    page.touchscreen.tap(x, y)
                else:
                    page.mouse.click(x, y)
                return x, y

            x, y = press_painted('Edit here')
            original_session = canvas.get_attribute('data-sesion')
            expect(field).to_be_focused()
            box = field.bounding_box()
            assert box['x'] <= x < box['x'] + box['width'] and box['y'] <= y < box['y'] + box['height'], box
            page.keyboard.type('abc')
            page.keyboard.press('ArrowLeft')
            page.keyboard.insert_text('Z')
            expect(field).to_have_value('abZc')
            field.dispatch_event('compositionstart')
            field.dispatch_event('keydown', {'key': 'Enter', 'isComposing': True, 'keyCode': 229})
            expect(field).to_be_focused()
            assert not page.evaluate("commands.some(o => o.includes('--escribir'))")
            field.dispatch_event('compositionend')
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
            assert not errors and all(r.startswith(origin) for r in requests), (errors, requests)
            print(f'Android inline EditText: caret, composition guard and Search passed (touch={touch})')
            ctx.close()
