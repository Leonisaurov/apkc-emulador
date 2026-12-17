#!/usr/bin/env python3
"""Check the built site on a static loopback server *without* COOP/COEP."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument("site", type=Path, help="built artifact, named apkc-emulador")
parser.add_argument("apk", type=Path, help="public synthetic APK generated from the project")
parser.add_argument("jar", type=Path, help="Java 8 JAR with the PAGES_JAVA_OK witness")
parser.add_argument("--chromium")
args = parser.parse_args()
site = args.site.resolve(strict=True)
assert site.name == 'apkc-emulador'

class ProjectOnly(SimpleHTTPRequestHandler):
    def do_GET(self):
        if self.path == '/neighbor/':
            self.send_response(200)
            self.send_header('Content-Type', 'text/html')
            self.end_headers()
            self.wfile.write(b'<title>Sibling without service worker</title>')
        elif not self.path.startswith('/apkc-emulador/'):
            self.send_error(404)
        else:
            super().do_GET()

with ThreadingHTTPServer(('127.0.0.1', 0), partial(ProjectOnly, directory=site.parent)) as http:
    Thread(target=http.serve_forever, daemon=True).start()
    prefix = f'http://127.0.0.1:{http.server_port}/apkc-emulador/'
    with sync_playwright() as p:
        b = p.chromium.launch(executable_path=args.chromium, args=['--no-sandbox'])
        for mobile in (False, True):
            context = b.new_context(viewport={'width': 390 if mobile else 1040, 'height': 844},
                                    has_touch=mobile, is_mobile=mobile)
            context.add_init_script(r'''{
              const enviar = Worker.prototype.postMessage;
              window.__inventario = null;
              Worker.prototype.postMessage = function(m, ...transfer) {
                if (m?.tipo === 'montar' && /^\/laboratorio\/inicio-[^/]+\.json$/.test(m.ruta || ''))
                  window.__inventario = JSON.parse(new TextDecoder().decode(m.datos)).apps;
                return enviar.call(this, m, ...transfer);
              };
            }''')
            page = context.new_page()
            errors, requests = [], []
            page.on('pageerror', lambda error: errors.append(str(error)))
            page.on('request', lambda request: requests.append(request.url))
            if mobile:
                page.goto(prefix)
            else:
                # Existing installations can already have the older, narrower worker.
                page.goto(prefix + 'android/')
                page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
                assert page.evaluate(
                    'async () => (await navigator.serviceWorker.getRegistration(location.href)).scope') == prefix + 'android/'
                page.get_by_role('link', name='Inicio').click()
            page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
            android = page.get_by_role('tab', name='Android APK')
            java = page.get_by_role('tab', name='Java 8 JAR')
            expect(android).to_have_attribute('aria-selected', 'true')
            iframe = page.locator('iframe[title="Modo Android"]')
            child = iframe.content_frame
            expect(child.locator('#abrir')).to_be_enabled()
            assert child.locator('body').evaluate('() => crossOriginIsolated')
            scope = child.locator('body').evaluate(
                'async () => (await navigator.serviceWorker.getRegistration(location.href)).scope')
            assert scope in (prefix, prefix + 'android/'), scope
            assert page.evaluate(
                'async () => (await navigator.serviceWorker.getRegistration(location.href)).scope') == prefix
            # Observe the pixels' text labels without altering the paint or worker.
            child.locator('body').evaluate("""()=>{
                const proto=CanvasRenderingContext2D.prototype, paint=proto.fillText, clear=proto.clearRect;
                window.drawn=new Map();
                proto.clearRect=function(...args){
                    if(this.canvas.id==='vista-previa')window.drawn.clear();
                    return clear.apply(this,args);
                };
                proto.fillText=function(...args){
                    let [text,x,y]=args;
                    if(this.canvas.id==='vista-previa'){
                        const t=this.getTransform(), w=this.measureText(String(text));
                        x+=this.textAlign==='right'||this.textAlign==='end' ? -w.width/2 :
                          this.textAlign==='center' ? 0 : w.width/2;
                        y+=(w.actualBoundingBoxDescent-w.actualBoundingBoxAscent)/2;
                        window.drawn.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,
                                                       (t.b*x+t.d*y+t.f)/this.canvas.height]);
                    }
                    return paint.apply(this,args);
                };
            }""")
            canvas = child.locator('#vista-previa')
            child.locator('#apk').set_input_files(str(args.apk))
            expect(canvas).to_have_attribute('data-instancias-sesion', '1', timeout=60000)
            expect(canvas).to_have_attribute('aria-busy', 'false', timeout=60000)
            assert canvas.evaluate("()=>window.drawn.has('Pulsos: 0')"), canvas.evaluate("()=>[...window.drawn.keys()]")
            first_session = canvas.get_attribute('data-sesion')
            assert first_session is not None
            def change_counter(want):
                position = canvas.evaluate("()=>window.drawn.get('PULSAR')")
                assert position, canvas.evaluate('()=>[...window.drawn.keys()]')
                box = canvas.bounding_box()
                x = box['x'] + position[0] * box['width']
                y = box['y'] + position[1] * box['height']
                if mobile:
                    page.touchscreen.tap(x, y)
                else:
                    page.mouse.click(x, y)
                canvas.evaluate("""(_,want)=>new Promise((resolve,reject)=>{
                    const until=Date.now()+10000;
                    function tick(){
                        if(window.drawn.has(want))resolve();
                        else if(Date.now()>=until)reject(Error([...window.drawn.keys()].join(',')));
                        else requestAnimationFrame(tick);
                    }
                    tick();
                })""", f"Pulsos: {want}")
            installed = child.locator('#instaladas')
            expect(installed.locator('option')).to_have_count(2)
            package = child.locator('#estado').inner_text().split(' · ')[0]
            assert canvas.evaluate('()=>window.__inventario.map(x=>x.paquete)') == [package]
            digest = installed.locator('option').nth(1).get_attribute('value')
            assert len(digest) == 64 and all(c in '0123456789abcdef' for c in digest)
            change_counter(1)
            print(f'PAGES_ANDROID_APK_OPFS_OK mobile={mobile}', flush=True)
            if mobile:
                java.tap()
            else:
                android.focus()
                android.press('End')
                expect(java).to_be_focused()
                expect(android).to_have_attribute('aria-selected', 'true')
                assert page.locator('iframe').count() == 1
                java.press('Enter')
            expect(java).to_have_attribute('aria-selected', 'true')
            expect(iframe).to_be_hidden()
            assert iframe.count() == 1
            java_frame = page.locator('iframe[title="Modo Java 8"]').content_frame
            java_frame.locator('#java-file').set_input_files(str(args.jar))
            java_frame.get_by_role('button', name='Ejecutar').click()
            expect(java_frame.locator("#java-output")).to_contain_text("PAGES_JAVA_OK", timeout=15000)
            print(f'PAGES_JAVA_WORKER_JAR_OK mobile={mobile}', flush=True)
            page.go_back()
            expect(iframe).to_be_visible()
            expect(android).to_have_attribute('aria-selected', 'true')
            assert canvas.get_attribute('data-sesion') == first_session
            assert canvas.evaluate("()=>window.drawn.has('Pulsos: 1')")
            change_counter(2)
            assert canvas.get_attribute('data-instancias-sesion') == '1'
            page.go_forward()
            expect(java).to_have_attribute('aria-selected', 'true')
            expect(java_frame.locator("#java-output")).to_contain_text("PAGES_JAVA_OK")
            if mobile:
                android.tap()
            else:
                java.focus()
                java.press('Home')
                expect(android).to_be_focused()
                expect(java).to_have_attribute('aria-selected', 'true')
                android.press('Space')
            expect(iframe).to_be_visible()
            assert canvas.get_attribute('data-sesion') == first_session
            assert canvas.evaluate("()=>window.drawn.has('Pulsos: 2')")
            change_counter(3)
            print(f'PAGES_SWITCH_BACK_FORWARD_SAME_ANDROID_OK mobile={mobile}', flush=True)
            assert installed.locator('option').nth(1).get_attribute('value') == digest
            print(f'PAGES_ANDROID_LIBRARY_SURVIVES_JAVA_ROUTE_OK mobile={mobile}', flush=True)
            def action(control):
                control.tap() if mobile else control.click()
            power, restart, last = [child.locator('#'+name) for name in ('cerrar','reiniciar','abrirUltima')]
            action(restart)
            expect(canvas).to_have_attribute('data-sesion',str(int(first_session)+1),timeout=60000)
            expect(canvas).to_have_attribute('aria-busy','false',timeout=60000)
            assert canvas.evaluate("()=>window.drawn.has('Pulsos: 0')")
            change_counter(1)
            action(power)
            expect(power).to_have_attribute('aria-pressed','false')
            expect(restart).to_be_disabled()
            assert canvas.get_attribute('data-sesion') is None
            assert canvas.evaluate("""e=>[...e.getContext('2d').getImageData(
              Math.floor(e.width/2),Math.floor(e.height/2),1,1).data]""") == [0,0,0,255]
            action(power)
            expect(canvas).to_have_attribute('data-sesion',str(int(first_session)+2),timeout=60000)
            expect(canvas).to_have_attribute('aria-busy','false',timeout=60000)
            assert canvas.evaluate("()=>window.drawn.has('Pulsos: 0')")
            action(child.get_by_role('button',name='Pantalla completa',exact=True))
            expect(child.locator('#completa')).to_have_attribute('aria-pressed','true')
            assert child.locator('body').evaluate('e=>!!document.fullscreenElement || e.classList.contains("previa-expandida")')
            action(child.get_by_role('button',name='Salir de pantalla completa',exact=True))
            expect(child.locator('#completa')).to_have_attribute('aria-pressed','false')
            assert not child.locator('body').evaluate('e=>!!document.fullscreenElement || e.classList.contains("previa-expandida")')
            assert canvas.evaluate("()=>window.drawn.has('Pulsos: 0')")
            options = child.locator('#opciones')
            action(options.locator('summary'))
            assert options.evaluate('e=>e.open')
            expect(options.get_by_label('Permitir almacenamiento virtual al abrir una APK', exact=True)).to_be_disabled()
            action(options.get_by_role('button',name='Ver registro'))
            expect(child.locator('#registro-panel')).to_be_visible()
            assert not options.evaluate('e=>e.open')
            action(child.locator('#registro-panel summary'))
            expect(child.locator('#registro-panel')).to_be_hidden()
            print(f'PAGES_ANDROID_TOOLBAR_POWER_RESTART_OPTIONS_OK mobile={mobile}', flush=True)
            page.reload()
            expect(android).to_have_attribute('aria-selected', 'true')
            expect(installed.locator('option')).to_have_count(2)
            expect(last).to_be_enabled()
            action(last)
            expect(canvas).to_have_attribute('data-instancias-sesion','1', timeout=60000)
            expect(canvas).to_have_attribute('aria-busy','false', timeout=60000)
            assert canvas.evaluate('()=>window.__inventario.map(x=>x.paquete)') == [package]
            print(f'PAGES_ANDROID_APK_LIBRARY_RELOAD_EXACT_INVENTORY_OK mobile={mobile}', flush=True)
            assert not errors, errors
            assert all(url.startswith(prefix) for url in requests), requests
            # Sibling project shares the host, but not our worker's scope or headers.
            neighbor = context.new_page()
            neighbor.goto(prefix.split('/apkc-emulador/')[0] + '/neighbor/')
            assert neighbor.evaluate('!crossOriginIsolated && !navigator.serviceWorker.controller')
            print(f'PAGES_SCOPED_ROUTES_OK mobile={mobile}', flush=True)
            context.close()

        # When browser policy blocks workers, links preserve separate direct routes.
        fallback = b.new_context(service_workers='block')
        page = fallback.new_page()
        page.goto(prefix)
        expect(page.get_by_role('link', name='Abrir Android')).to_be_visible()
        expect(page.get_by_role('link', name='Abrir Java 8')).to_be_visible()
        page.get_by_role('link', name='Abrir Java 8').click()
        expect(page.locator('#java-run')).to_be_enabled()
        expect(page.get_by_role('link', name='← APKC Emulador')).to_be_visible()
        assert page.url == prefix + 'java/'
        fallback.close()
        print('PAGES_DIRECT_ROUTES_WITHOUT_WORKSPACE_SW_OK', flush=True)
    http.shutdown()
