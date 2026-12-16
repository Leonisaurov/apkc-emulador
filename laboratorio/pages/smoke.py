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
        if not self.path.startswith('/apkc-emulador/'):
            self.send_error(404)
        else:
            super().do_GET()

with ThreadingHTTPServer(('127.0.0.1', 0), partial(ProjectOnly, directory=site.parent)) as http:
    Thread(target=http.serve_forever, daemon=True).start()
    prefix = f'http://127.0.0.1:{http.server_port}/apkc-emulador/'
    with sync_playwright() as p:
        b = p.chromium.launch(executable_path=args.chromium, args=['--no-sandbox'])
        context = b.new_context(viewport={'width':390,'height':844}, has_touch=True)
        page = context.new_page()
        errors, requests = [], []
        page.on('pageerror', lambda error: errors.append(str(error)))
        page.on('request', lambda request: requests.append(request.url))
        page.goto(prefix)
        assert not page.evaluate('crossOriginIsolated')
        page.get_by_role('link', name='Abrir Android').click()
        page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
        assert page.evaluate('''async () => (await navigator.serviceWorker.getRegistration(location.href)).scope''') == prefix+'android/'
        page.locator('#apk').set_input_files(str(args.apk))
        page.wait_for_function("""document.querySelector('#vista-previa').dataset.instanciasSesion==='1' ||
                                 document.querySelector('#estado').textContent.startsWith('Error:')""", timeout=60000)
        assert page.locator('#vista-previa').get_attribute('data-instancias-sesion') == '1', [page.locator('#estado').inner_text(), page.locator('#registro').inner_text(), errors]
        assert page.locator('#vista-previa').get_attribute('data-nodos')
        print('PAGES_ANDROID_APK_OPFS_OK')
        page.get_by_role('link', name='Inicio').click()
        assert page.evaluate('!navigator.serviceWorker.controller')
        page.get_by_role('link', name='Abrir Java').click()
        page.locator('#java-file').set_input_files(str(args.jar))
        page.get_by_role('button', name='Ejecutar').click()
        expect(page.locator("#java-output")).to_contain_text("PAGES_JAVA_OK", timeout=15000)
        print('PAGES_JAVA_WORKER_JAR_OK')
        assert not errors, errors
        assert all(url.startswith(prefix) for url in requests), requests
        print('PAGES_SCOPED_ROUTES_OK')
    http.shutdown()
