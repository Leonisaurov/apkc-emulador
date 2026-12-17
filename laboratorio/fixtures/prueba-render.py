"""Chromium: pantalla vacía real de app.js y pintor original con modelos de la sesión WASM Node.
No prueba HTTP/OPFS ni sustituye la ejecución de APK: consume los modelos reales de prueba-sesion.cjs.
"""
import base64, json, sys
from pathlib import Path
from playwright.sync_api import sync_playwright

lab=Path(__file__).resolve().parents[1]; out=Path(sys.argv[1]).resolve()
def mod(code): return 'data:text/javascript;base64,'+base64.b64encode(code.encode()).decode()
lienzo=mod((lab/'vendor/lienzo.js').read_text())
vista=mod((lab/'vendor/vista-previa.js').read_text().replace('"./lienzo.js"',json.dumps(lienzo)))
inter=mod((lab/'interaccion.js').read_text().replace('"./vendor/vista-previa.js"',json.dumps(vista)))
host=mod((lab/'host.js').read_text())
app=mod((lab/'app.js').read_text().replace("'./permisos-simulados.mjs'",json.dumps(mod((lab/'permisos-simulados.mjs').read_text()))).replace("'./pantalla-marco.js'",json.dumps(mod((lab/'pantalla-marco.js').read_text()))).replace("'./locale-app.js'",json.dumps(mod((lab/'locale-app.js').read_text()))).replace("'./shared-emulator.mjs'",json.dumps(mod((lab/'shared-emulator.mjs').read_text()))).replace("'./instaladas.mjs'",json.dumps(mod((lab/'instaladas.mjs').read_text()))).replace("'./vendor/vista-previa.js'",json.dumps(vista)).replace("'./interaccion.js'",json.dumps(inter)).replace("'./host.js'",json.dumps(host)))
html=(lab/'index.html').read_text().replace('<link rel="stylesheet" href="style.css">','<style>'+(lab/'style.css').read_text()+'</style>').replace('<script type="module" src="app.js"></script>','')
with sync_playwright() as p:
    b=p.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox','--disable-dev-shm-usage'],headless=True)
    page=b.new_page(viewport={'width':750,'height':1100},device_scale_factor=1)
    errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
    page.set_content(html);page.evaluate('(u)=>import(u)',app);page.wait_for_timeout(200)
    c=page.locator('canvas'); marco=page.locator('#marco')
    pixel=c.evaluate("c=>Array.from(c.getContext('2d').getImageData(c.width/2,c.height/2,1,1).data)")
    assert pixel==[0,0,0,255],pixel
    assert page.locator('#estado').inner_text().startswith('Sin APK.')
    assert page.locator('#cerrar').is_disabled()
    marco.screenshot(path=str(out/'D2-01-marco-vacio.png'));page.screenshot(path=str(out/'D2-00-pagina.png'))
    print('PASS: estado real inicial negro, controles desactivados, sin launcher',flush=True)
    # Carga inválida: handler de archivo real, se rechaza antes de abrir worker.
    page.locator('#apk').set_input_files({'name':'invalido.apk','mimeType':'application/vnd.android.package-archive','buffer':b'not an APK'})
    page.wait_for_function("document.querySelector('#estado').textContent.startsWith('Error:')")
    assert c.evaluate("c=>Array.from(c.getContext('2d').getImageData(c.width/2,c.height/2,1,1).data)")==[0,0,0,255]
    print('PASS: APK inválida no cambia la pantalla negra',flush=True)
    page.evaluate('''async ([v,i])=>{window.pintor=await import(v);window.inter=await import(i)}''',[vista,inter])
    for n in (0,1,2,4,6):
        m=json.loads((out/f'modelo-{n}.json').read_text())
        res=page.evaluate('''m=>{let c=document.querySelector('canvas');let r=pintor.pintarModelo(c,pintor.modeloConMinimos(m),{ancho:c.clientWidth,alto:c.clientHeight,desplazamiento:0});let rs=pintor.rectsEscalados(r.modelo,r.ancho,r.alto);let boton=rs.find(x=>x.id==='id/sumar');let campo=rs.find(x=>x.id==='id/entrada');let hit=boton&&inter.oyenteEnPunto(r.modelo,r.ancho,r.alto,boton.x+boton.ancho/2,boton.y+boton.alto/2);let edit=campo&&inter.editableEnPunto(r.modelo,r.ancho,r.alto,campo.x+campo.ancho/2,campo.y+campo.alto/2);return {valida:r.valida,nodos:r.nodos,hit:hit?.idRef,edit:edit?.idRef,resumen:r.resumen}}''',m)
        assert res['valida'] and res['hit']=='0x7f010004' and res['edit']=='0x7f010002',res
        marco.screenshot(path=str(out/f'D2-modelo-{n}.png'))
        print('PASS: modelo real',n,json.dumps(res,ensure_ascii=False),flush=True)
    assert not errors,errors
    b.close()
