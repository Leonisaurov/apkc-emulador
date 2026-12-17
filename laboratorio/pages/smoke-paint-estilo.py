#!/usr/bin/env python3
"""Actual browser APK upload, isolated WASM guest and backing pixels."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from playwright.sync_api import sync_playwright

p = argparse.ArgumentParser()
p.add_argument("site", type=Path)
p.add_argument("apk", type=Path)
p.add_argument("--chromium")
p.add_argument("--dpr", type=int, choices=[1, 2], default=1)
a = p.parse_args()
assert a.site.name == "apkc-emulador"
with ThreadingHTTPServer(("127.0.0.1", 0), partial(SimpleHTTPRequestHandler, directory=a.site.parent)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    origin = f"http://127.0.0.1:{server.server_port}"
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=a.chromium, args=[
            "--no-sandbox", "--disable-background-networking", "--disable-dev-shm-usage",
            "--js-flags=--liftoff-only", "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
        ])
        ctx = browser.new_context(viewport={"width": 390, "height": 844}, has_touch=True,
                                  device_scale_factor=a.dpr)
        ctx.add_init_script("""{
          const c=CanvasRenderingContext2D.prototype;
          const fill=c.fillRect, stroke=c.stroke;
          window.paintLab={bounds:null,hairline:null};
          c.fillRect=function(x,y,w,h) {
            if(this.canvas.id==="vista-previa" && this.fillStyle==="#102030") {
              const t=this.getTransform();
              paintLab.bounds=[t.a*x+t.e,t.d*y+t.f,t.a*w/360,t.d*w/360];
            }
            return fill.apply(this,arguments);
          };
          c.stroke=function() {
            if(this.canvas.id==="vista-previa" && this.strokeStyle==="#22ee44")
              paintLab.hairline=this.lineWidth*this.getTransform().a;
            return stroke.apply(this,arguments);
          };
        }""")
        page = ctx.new_page()
        out, errors = [], []
        page.on("pageerror", lambda e: errors.append(str(e)))
        ctx.route("**/*", lambda r: r.continue_() if r.request.url.startswith(origin + "/") else
                  (out.append(r.request.url), r.abort()))
        page.goto(origin + "/apkc-emulador/android/")
        page.wait_for_function("crossOriginIsolated && !!navigator.serviceWorker.controller && typeof document.getElementById('apk')?.onchange === 'function'")
        page.locator("#apk").set_input_files(str(a.apk))
        page.wait_for_function("paintLab.bounds", timeout=45_000)
        result = page.evaluate("""()=>{
          const [x,y,sx,sy]=paintLab.bounds;
          const ctx=document.querySelector('#vista-previa').getContext('2d');
          const p=(dx,dy)=>Array.from(ctx.getImageData(Math.floor(x+dx*sx),Math.floor(y+dy*sy),1,1).data);
          const edge=[];
          for(let px=-3;px<=3;px++) {
            const i=Math.floor(x+95*sx)+px,j=Math.floor(y+40*sy);
            edge.push(Array.from(ctx.getImageData(i,j,1,1).data));
          }
          return {fill:p(20,40),outside:p(43,40),hollow:p(75,40),hairline:paintLab.hairline,
                  center:p(135,40),inner:p(153,40),outer:p(158,40),beyond:p(165,40),
                  fillAgain:p(190,40),edge};
        }""")
        bg = [16, 32, 48, 255]
        blend = [40, 80, 136, 255]
        assert result["fill"] == [204, 25, 51, 255], result
        assert result["outside"] == result["hollow"] == result["beyond"] == bg, result
        assert result["hairline"] == 1 and any(p[1] > 32 for p in result["edge"]), result
        assert result["center"] == result["inner"] == result["outer"] == blend, result
        assert result["fillAgain"] == [170, 187, 17, 255], result
        assert not out and not errors, (out, errors)
        print("APKC_PAINT_STYLE_STROKE_HAIRLINE_AND_ALPHA_UNION_PIXELS_OK", a.dpr, result)
