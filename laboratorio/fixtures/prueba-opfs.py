"""Gate auténtico: perfil persistente de Chromium, sin sustitución de FS o worker."""
import hashlib, json, sys, tempfile
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright

dist, apk, out = map(Path, sys.argv[1:4])
origin = sys.argv[4]
u = urlsplit(origin)
assert u.scheme in ('http','https') and u.hostname in ('127.0.0.1','localhost','::1') and not u.username and not u.password
assert u.path in ('','/') and not u.query and not u.fragment
out.mkdir(parents=True, exist_ok=True)
expected = hashlib.sha256(apk.read_bytes()).hexdigest()
manifest = json.loads((dist/'wasm-manifest.json').read_text())
assert hashlib.sha256((dist/'apkc.wasm').read_bytes()).hexdigest() == manifest['sha256']
read_hash = """async()=>{const root=await navigator.storage.getDirectory();const lab=await root.getDirectoryHandle('apkc-laboratorio-v1');const dir=await lab.getDirectoryHandle('laboratorio');const file=await(await dir.getFileHandle('entrada.apk')).getFile();return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',await file.arrayBuffer())),b=>b.toString(16).padStart(2,'0')).join('')}"""
with tempfile.TemporaryDirectory(prefix='apkc-profile-') as profile, sync_playwright() as p:
    requests, errors = [], []
    def abrir():
        ctx=p.chromium.launch_persistent_context(profile, headless=True, viewport={'width':760,'height':1120})
        page=ctx.pages[0] if ctx.pages else ctx.new_page()
        page.on('pageerror',lambda e: errors.append(str(e)))
        ctx.on('request',lambda req: requests.append(req.url))
        page.goto(origin,wait_until='load',timeout=30000)
        assert page.evaluate('isSecureContext && crossOriginIsolated && typeof navigator.storage.getDirectory === "function"')
        page.wait_for_function("document.querySelector('canvas').getAttribute('aria-busy')==='false'")
        return ctx,page
    ctx,page=abrir()
    page.locator('#apk').set_input_files(str(apk.resolve()))
    page.wait_for_function("document.querySelector('canvas').getAttribute('data-instancias-sesion')==='1' && document.querySelector('canvas').getAttribute('aria-busy')==='false'",timeout=90000)
    assert not page.locator('#estado').inner_text().startswith('Error:')
    assert page.evaluate(read_hash)==expected
    page.locator('#marco').screenshot(path=str(out/'antes.png'))
    page.reload(wait_until='load')
    assert page.evaluate(read_hash)==expected
    print('PASS: APK exacta en OPFS después de recarga')
    ctx.close()
    ctx,page=abrir()
    assert page.evaluate(read_hash)==expected
    page.locator('#marco').screenshot(path=str(out/'reapertura.png'))
    # Se conserva el archivo, pero no se finge que la actividad sobreviva a cerrar el navegador.
    assert page.locator('canvas').evaluate('c=>Array.from(c.getContext("2d").getImageData(c.width/2,c.height/2,1,1).data)')==[0,0,0,255]
    assert not errors,errors
    assert all(urlsplit(x).netloc==u.netloc and urlsplit(x).scheme==u.scheme for x in requests if x.startswith(('http:','https:'))),requests
    print('PASS: OPFS persistente tras cerrar y reabrir Chromium; SHA-256',expected)
    print('PASS: pantalla negra tras reapertura, sin red externa ni errores JS')
    ctx.close()
