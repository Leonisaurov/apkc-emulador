#!/usr/bin/env python3
"""Exercise labels and stale-library repair using only authored unsigned fixtures."""
import argparse
from functools import partial
from hashlib import sha256
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import expect, sync_playwright

parser = argparse.ArgumentParser()
parser.add_argument('site', type=Path)
parser.add_argument('literal', type=Path)
parser.add_argument('referencia', type=Path)
parser.add_argument('--chromium')
args = parser.parse_args()
site = args.site.resolve(strict=True)
literal, referencia = (f.resolve(strict=True) for f in (args.literal, args.referencia))
identidades = [sha256(f.read_bytes()).hexdigest() for f in (literal, referencia)]

with ThreadingHTTPServer(('127.0.0.1', 0),
                         partial(SimpleHTTPRequestHandler, directory=site.parent)) as server, sync_playwright() as pw:
    Thread(target=server.serve_forever, daemon=True).start()
    url = f'http://127.0.0.1:{server.server_port}/{site.name}/android/'
    browser = pw.chromium.launch(executable_path=args.chromium)
    for touch in (False, True):
        ctx = browser.new_context(viewport={'width': 390 if touch else 1024, 'height': 860},
                                  has_touch=touch, is_mobile=touch)
        page = ctx.new_page()
        errores = []
        page.on('pageerror', lambda e: errores.append(str(e)))
        page.goto(url)
        page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
        selector = page.locator('#instaladas')
        fichas = '''async () => { const m=await import('./instaladas.mjs'); return m.listarInstaladas(); }'''
        locator = lambda suma: selector.locator(f'option[value="{suma}"]')
        def pulsar(control):
            control.tap() if touch else control.click()

        # New installation: the application label is resolved and saved before reload.
        page.locator('#apk').set_input_files(str(literal))
        expect(locator(identidades[0])).to_have_attribute('data-etiqueta', 'Contador', timeout=60000)
        expect(page.locator('#vista-previa')).to_have_attribute('aria-busy', 'false', timeout=60000)
        # Simulate a second APK recorded by a version that only stored its package name.
        page.evaluate('''async ({datos,suma}) => {
            const m=await import('./instaladas.mjs');
            await m.guardarInstalada(Uint8Array.from(datos),{
                paquete:'com.hola.etiqueta', actividad:'com.hola.contador.MainActivity',
                etiqueta:'com.hola.etiqueta',archivo:'nombre-anterior.apk',
            },suma);
        }''', {'datos': list(referencia.read_bytes()), 'suma': identidades[1]})
        page.reload()
        expect(locator(identidades[1])).to_have_text('com.hola.etiqueta', timeout=60000)
        antes = page.evaluate(fichas)
        assert len(antes) == 2, antes
        selector.select_option(identidades[1])
        pulsar(page.locator('#abrirInstalada'))
        expect(locator(identidades[1])).to_have_attribute('data-etiqueta', 'Recursos <b>Ω</b>', timeout=60000)
        expect(page.locator('#vista-previa')).to_have_attribute('aria-busy', 'false', timeout=60000)
        assert locator(identidades[1]).locator('b').count() == 0
        page.reload()
        expect(locator(identidades[0])).to_have_text('Contador', timeout=60000)
        expect(locator(identidades[1])).to_have_text('Recursos <b>Ω</b>', timeout=60000)
        despues = page.evaluate(fichas)
        assert len(despues) == 2, despues
        assert despues[0] == antes[0], (antes, despues)
        assert {k: v for k, v in despues[1].items() if k != 'inicio'} == {
            **{k: v for k, v in antes[1].items() if k != 'inicio'}, 'etiqueta': 'Recursos <b>Ω</b>',
        }, (antes, despues)
        assert page.evaluate('''async suma => {
            const {abrirInstalada}=await import('./instaladas.mjs');
            const bytes=await (await abrirInstalada(suma)).arrayBuffer();
            const hash=await crypto.subtle.digest('SHA-256',bytes);
            return [...new Uint8Array(hash)].map(x=>x.toString(16).padStart(2,'0')).join('');
        }''', identidades[1]) == identidades[1]
        assert not errores, errores
        ctx.close()
        print(f'ANDROID_LABELS_LITERAL_REFERENCE_PERSIST_LEGACY_UNCHANGED_BYTES touch={touch}')
    browser.close()
