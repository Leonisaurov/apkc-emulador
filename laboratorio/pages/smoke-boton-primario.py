#!/usr/bin/env python3
"""An actual synthetic guest Button is activated by primary click/tap only."""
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
            ctx.add_init_script(r"""
                window.drawn = new Map(); window.commands = [];
                const proto = CanvasRenderingContext2D.prototype;
                const fill=proto.fillText, clear=proto.clearRect, send=Worker.prototype.postMessage;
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
                    return fill.call(this,text,x,y,...args);
                };
                Worker.prototype.postMessage=function(m,...args){
                    if(m?.argv?.includes('--pulsar')) commands.push(m.argv);
                    return send.call(this,m,...args);
                };
            """)
            page = ctx.new_page()
            page.on('pageerror', lambda e: errors.append(str(e)))
            page.on('request', lambda q: requests.append(q.url))
            page.goto(f'{origin}{site.name}/android/')
            page.wait_for_function('() => crossOriginIsolated && !!navigator.serviceWorker.controller')
            page.locator('#apk').set_input_files(str(args.apk.resolve()))
            canvas = page.locator('#vista-previa')
            xy = page.wait_for_function("() => drawn.get('SEARCH')").json_value()
            expect(canvas).to_have_attribute('aria-busy', 'false', timeout=15000)
            canvas.scroll_into_view_if_needed()
            box = canvas.bounding_box()
            x, y = box['x'] + box['width']*xy[0], box['y'] + box['height']*xy[1]
            # Exercise desktop mouse and an attached mouse on a touch-capable viewport.
            for button in ('right', 'middle'):
                page.mouse.click(x, y, button=button)
                page.wait_for_timeout(250)
                expect(canvas).to_have_attribute('aria-busy', 'false', timeout=15000)
                state = page.evaluate("() => ({labels:[...drawn.keys()], taps:commands.length})")
                assert state['taps'] == 0 and 'SEARCH' in state['labels'], (touch, button, state)
            # The ordinary click path must remain functional, once per user action.
            if touch:
                page.touchscreen.tap(x, y)
            else:
                page.mouse.click(x, y)
            page.wait_for_function("() => [...drawn.keys()].some(s=>s.toUpperCase()==='RECEIVED EDIT HERE')")
            expect(canvas).to_have_attribute('aria-busy', 'false', timeout=15000)
            assert page.evaluate("commands.length") == 1, page.evaluate("commands")
            assert not errors and all(q.startswith(origin) for q in requests), (errors, requests)
            print(f'ANDROID_PRIMARY_BUTTON_OK touch={touch}', flush=True)
            ctx.close()
        browser.close()
