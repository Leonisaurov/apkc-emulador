"""UI -> worker clásico real -> WASM -> FS volátil -> UI, sin servidor.
Por defecto no es OPFS ni worker de módulos. --url usa producción sin adaptador.
No cambia permisos ni política del navegador.
Los módulos de producción siguen intactos; las sustituciones solo son del arnés.
"""
import argparse, base64, hashlib, json
from urllib.parse import urlsplit
from pathlib import Path
from playwright.sync_api import sync_playwright
lab=Path(__file__).resolve().parents[1]
parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('dist',type=Path);parser.add_argument('apk',type=Path);parser.add_argument('out',type=Path)
parser.add_argument('caso',nargs='?',choices=['contador','navegacion','semantica','cronometro','lienzo','explorador','input','d13','d14','d15','d16','d17','d18','d19','d21','rv','solitaire','fdroid'],default='contador')
parser.add_argument('--winning-round',action='store_true',help='Reproducir las 73 jugadas originales de Aces Up en worker volátil')
parser.add_argument('--url',help='Origen local permitido; prueba producción sin sustituciones')
args=parser.parse_args();dist,apk,out=map(Path.resolve,(args.dist,args.apk,args.out));out.mkdir(parents=True,exist_ok=True);caso=args.caso
if args.winning_round and (args.url or caso!='solitaire'):parser.error('--winning-round requiere solitaire y worker volátil')
if args.url:
    url=urlsplit(args.url)
    if url.scheme not in ('http','https') or url.hostname not in ('127.0.0.1','localhost','::1') or url.username or url.password or url.path not in ('','/') or url.query or url.fragment:parser.error('--url debe ser el origen loopback exclusivo del laboratorio')
def rep(s,old,new):
    if s.count(old)!=1: raise RuntimeError('Contrato cambió: '+old)
    return s.replace(old,new)
def mod(s):return 'data:text/javascript;base64,'+base64.b64encode(s.encode()).decode()
wasm=(dist/'apkc.wasm').read_bytes();manifest=json.loads((dist/'wasm-manifest.json').read_text());assert len(wasm)==manifest['bytes'] and hashlib.sha256(wasm).hexdigest()==manifest['sha256']
fs=(lab/'vendor/fs-fragmento.js').read_text().replace('export const N','const N').replace('export function crearFs','function crearFs')
w=(lab/'vendor/hospedador.js').read_text();w=rep(w,'import { crearFs } from "./fs-fragmento.js";','');w=rep(w,'export function reiniciarContadorDeSesion','function reiniciarContadorDeSesion');w=rep(w,'export function jsonWispGet','function jsonWispGet');w=rep(w,'export async function responderWisp','async function responderWisp');w=rep(w,'if (!crossOriginIsolated) {','if (!modoVolatil) {');w=rep(w,'await import("/wasm_exec.js");',(dist/'wasm_exec.js').read_text());w=rep(w,'entregarRaiz(m.raiz);','''if (m.modo !== 'volatil' || !m.wasm || m.wasm.byteLength !== TAMANO_WASM || !magicoWasm(new Uint8Array(m.wasm))) throw Error('Arranque volátil inválido');
      if (modoVolatil) throw Error('Raíz ya iniciada');
      modoVolatil = true; bytesModule = new Uint8Array(m.wasm); entregarRaiz(crearRaizVolatil());''')
worker='let modoVolatil=false; const TAMANO_WASM='+str(len(wasm))+';\n'+(lab/'fixtures/raiz-volatil.js').read_text()+'\n'+fs+'\n'+w
host=(lab/'host.js').read_text();host=rep(host,"if (!crossOriginIsolated || !navigator.storage?.getDirectory) {\n        throw Error('Se requiere un origen local seguro con COOP/COEP y OPFS.');\n      }\n      const propio = new Worker(new URL('./vendor/hospedador.js', import.meta.url), { type: 'module' });","const propio = new Worker(globalThis.__workerVolatilURL);")
host=rep(host,"const origen = await navigator.storage.getDirectory();\n      const raiz = await origen.getDirectoryHandle('apkc-laboratorio-v1', { create: true });\n      if (worker !== propio) throw Error('Arranque cancelado');\n      await pedir({ tipo: 'raiz', raiz });","if (worker !== propio) throw Error('Arranque cancelado');\n      await pedir({ tipo: 'raiz', modo: 'volatil', wasm: globalThis.__wasmVolatil });")
lienzo=mod((lab/'vendor/lienzo.js').read_text());vista=mod((lab/'vendor/vista-previa.js').read_text().replace('"./lienzo.js"',json.dumps(lienzo)));inter=mod((lab/'interaccion.js').read_text().replace('"./vendor/vista-previa.js"',json.dumps(vista)))
# Passive observation of the exact model received by the original renderer. No model mutation.
observer=mod('export * from '+json.dumps(vista)+'; import {pintarModelo as paint} from '+json.dumps(vista)+'''; export function pintarModelo(c,m,o){
 const r=paint(c,m,o);window.__guestClock=m.ejecucion?.reloj||0;
 if(window.__victoryCapture){
   const y=Math.floor(c.height*350/640),h=Math.floor(c.height*580/640)-y;
   const a=c.getContext('2d').getImageData(0,y,c.width,h).data;let n=0;
   for(let i=0;i<a.length;i+=4)if(a[i]>140&&a[i]>1.5*a[i+1]&&a[i]>1.5*a[i+2])n++;
   if(n>(window.__victoryRedPeak||0)){window.__victoryRedPeak=n;
     if(n>1000)window.__victoryPng=c.toDataURL('image/png');}
 }
 return r;}
''')
app=mod((lab/'app.js').read_text().replace("'./permisos-simulados.mjs'",json.dumps(mod((lab/'permisos-simulados.mjs').read_text()))).replace("'./pantalla-marco.js'",json.dumps(mod((lab/'pantalla-marco.js').read_text()))).replace("'./locale-app.js'",json.dumps(mod((lab/'locale-app.js').read_text()))).replace("'./shared-emulator.mjs'",json.dumps(mod((lab/'shared-emulator.mjs').read_text()))).replace("'./instaladas.mjs'",json.dumps(mod((lab/'instaladas.mjs').read_text()))).replace("'./vendor/vista-previa.js'",json.dumps(observer if args.winning_round else vista)).replace("'./interaccion.js'",json.dumps(inter)).replace("'./host.js'",json.dumps(mod(host))))
html=(lab/'index.html').read_text().replace('<link rel="stylesheet" href="style.css">','<style>'+(lab/'style.css').read_text()+'</style>').replace('<script type="module" src="app.js"></script>','').replace('<footer id="estado"','<aside style="text-align:center;font:12px system-ui">Prueba en worker real · almacenamiento volátil (sin OPFS)</aside><footer id="estado"')
with sync_playwright() as p:
    b=p.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox','--disable-dev-shm-usage'],headless=True);page=b.new_page(viewport={'width':760,'height':1120},device_scale_factor=1,has_touch=caso=='input')
    errors=[];requests=[];page.on('pageerror',lambda e:errors.append(str(e)));page.on('request',lambda r:requests.append(r.url) if r.url.startswith(('http:','https:')) else None)
    if args.url:
        page.goto(args.url,wait_until='load')
        assert page.evaluate('isSecureContext && crossOriginIsolated && typeof navigator.storage?.getDirectory === "function"'), 'Sin contexto seguro/aislado/OPFS'
        page.wait_for_function("document.querySelector('canvas')?.getAttribute('aria-busy')==='false'")
    else:
        print('Preparando worker clásico y bytes WASM',flush=True)
        page.set_content(html);page.evaluate('s=>{window.__workerVolatilURL=URL.createObjectURL(new Blob([s],{type:"text/javascript"}));window.__wasmVolatil=new Uint8Array('+str(len(wasm))+')}',worker)
        for pos in range(0,len(wasm),512*1024):page.evaluate('([pos,s])=>window.__wasmVolatil.set(Uint8Array.from(atob(s),c=>c.charCodeAt(0)),pos)',[pos,base64.b64encode(wasm[pos:pos+512*1024]).decode()])
        print('Bytes transferidos; cargando módulo de UI',flush=True)
        page.evaluate('(u)=>import(u)',app);page.wait_for_timeout(100)
    c=page.locator('canvas');marco=page.locator('#marco');status=page.locator('#estado')
    def black():return c.evaluate('c=>Array.from(c.getContext("2d").getImageData(c.width/2,c.height/2,1,1).data)')==[0,0,0,255]
    def shot(n):marco.screenshot(path=str(out/(n+'.png')))
    def idle():
        page.wait_for_function("document.querySelector('canvas').getAttribute('aria-busy')==='false'",timeout=90000 if args.winning_round else 50000)
        assert not status.inner_text().startswith('Error:'),(status.inner_text(),page.locator('#registro').text_content())
    def open_apk():
        page.locator('#apk').set_input_files(str(apk));page.wait_for_function("document.querySelector('canvas').getAttribute('aria-busy')==='true'",timeout=5000);idle();assert c.get_attribute('data-instancias-sesion')=='1'
    # Observa únicamente texto pintado, no modifica modelo ni simula eventos.
    page.evaluate('''()=>{const proto=CanvasRenderingContext2D.prototype, fn=proto.fillText, clear=proto.clearRect;window.__textos=[];
    proto.clearRect=function(...a){if(this.canvas.id==='vista-previa')window.__textos=[];return clear.apply(this,a)};
    proto.fillText=function(text,...a){if(this.canvas.id==='vista-previa'){const t=this.getTransform(),c=this.canvas,rect=c.getBoundingClientRect(),w=this.measureText(String(text)),dx=rect.width/c.width,dy=rect.height/c.height;
      const x=a[0]+(this.textAlign==='right'||this.textAlign==='end'?-w.width/2:this.textAlign==='center'?0:w.width/2);
      const y=a[1]+(w.actualBoundingBoxDescent-w.actualBoundingBoxAscent)/2;
      window.__textos.push({text:String(text),color:String(this.fillStyle),x:(t.a*x+t.c*y+t.e)*dx,y:(t.b*x+t.d*y+t.f)*dy})};return fn.call(this,text,...a)}}''')
    if args.url:
        vista_url = args.url.rstrip('/') + '/vendor/vista-previa.js'
    else:
        vista_url = vista
    ajuste = page.evaluate('''async u=>{const {partirTextoEnLineas}=await import(u);
      const ctx={font:'',textBaseline:'top',measureText(t){const n=Number(this.font.match(/([0-9.]+)px/)[1]);return {width:Math.ceil(n*10)*2,fontBoundingBoxAscent:n,fontBoundingBoxDescent:n/4}}};
      const a=partirTextoEnLineas(ctx,'Switch drive menu',20,191,'500','sans-serif',{boton:true,minPx:6,densidad:1});
      return {lineas:a.lineas,px:a.px,ancho:a.ancho,recortado:a.recortado};}''',vista_url)
    assert len(ajuste['lineas'])==1 and ajuste['lineas'][0]['texto']=='Switch drive menu' and ajuste['ancho']<=191 and not ajuste['recortado'],ajuste
    print('PASS: ajuste de texto con métricas cuantizadas',ajuste,flush=True)
    def txt(t):return page.evaluate('t=>window.__textos.some(v=>v.text===t)',t)
    def click_text(t, dx=0, primero=False):
        pos=page.evaluate('''([t,dx,primero])=>{let a=window.__textos.filter(v=>v.text===t).at(primero?0:-1);if(!a)throw Error('No se pintó '+t);let c=document.querySelector('canvas'),r=c.getBoundingClientRect();return {x:r.left+a.x+dx,y:r.top+a.y}}''',[t,dx,primero])
        page.mouse.click(pos['x'],pos['y']);idle()
    assert black();shot('D3-00-vacio');print('PASS: negro inicial',flush=True)
    page.locator('#apk').set_input_files({'name':'falso.apk','mimeType':'application/vnd.android.package-archive','buffer':b'bad'});page.wait_for_function("document.querySelector('#estado').textContent.startsWith('Error:')");assert black();print('PASS: APK inválida rechazada',flush=True)
    if caso=='explorador': page.locator('#permisoAlmacen').check()
    open_apk();print('ESTADO',status.inner_text(),page.evaluate('window.__textos'),flush=True);shot('D3-01-inicio');print('PASS: APK real a través de worker',flush=True)
    if caso == 'solitaire':
        assert 'GameSelector' in status.inner_text(),status.inner_text()
        pixels=c.evaluate('''c=>{const a=c.getContext('2d').getImageData(0,0,c.width,c.height).data;let green=0;for(let i=0;i<a.length;i+=4){if(a[i+1]>a[i]*1.3&&a[i+1]>a[i+2]*1.2)green++}return green}''')
        assert pixels>1000,('game thumbnails not visible',pixels)
        print('PASS: green pixels from actual bitmap thumbnails',pixels,flush=True)
        shot('D20-selector')
        c.screenshot(path=str(out/'D20-selector-canvas.png'))
        r=c.bounding_box();page.mouse.click(r['x']+52/360*r['width'],r['y']+79/640*r['height']);idle()
        print('DESPUES',status.inner_text(),page.evaluate('window.__textos'),flush=True)
        assert 'GameManager' in status.inner_text(),status.inner_text()
        shot('D20-game-manager');c.screenshot(path=str(out/'D20-game-manager-canvas.png'))
        print('PASS: selector y navegación real a GameManager',flush=True)
        if args.winning_round:
            # Use the guest's logical clock, not elapsed host time, to settle each animation.
            def settle(ms=1100):
                now=page.evaluate('window.__guestClock||0')
                page.wait_for_function('t=>window.__guestClock>=t',arg=now+ms,timeout=120000)
            settle(3500)
            c.screenshot(path=str(out/'round-00.png'))
            actions=[[204.5,67.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[254.5,89.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[254.5,89.5,32.5,67.5,360.0,640.0],[254.5,67.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[104.5,133.5,32.5,67.5,360.0,640.0],[254.5,67.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[154.5,155.5,32.5,67.5,360.0,640.0],[204.5,133.5,32.5,67.5,360.0,640.0],[204.5,111.5,32.5,67.5,360.0,640.0],[154.5,133.5,32.5,67.5,360.0,640.0],[254.5,67.5,32.5,67.5,360.0,640.0],[154.5,111.5,254.5,67.5,360.0,640.0],[154.5,89.5,32.5,67.5,360.0,640.0],[154.5,67.5,32.5,67.5,360.0,640.0],[204.5,89.5,154.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[254.5,111.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[104.5,199.5,32.5,67.5,360.0,640.0],[104.5,177.5,32.5,67.5,360.0,640.0],[204.5,133.5,32.5,67.5,360.0,640.0],[104.5,155.5,32.5,67.5,360.0,640.0],[104.5,133.5,32.5,67.5,360.0,640.0],[254.5,111.5,32.5,67.5,360.0,640.0],[254.5,89.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[254.5,89.5,32.5,67.5,360.0,640.0],[254.5,67.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[204.5,155.5,32.5,67.5,360.0,640.0],[254.5,67.5,32.5,67.5,360.0,640.0],[104.5,155.5,254.5,67.5,360.0,640.0],[104.5,133.5,32.5,67.5,360.0,640.0],[254.5,67.5,32.5,67.5,360.0,640.0],[104.5,111.5,254.5,67.5,360.0,640.0],[104.5,89.5,32.5,67.5,360.0,640.0],[104.5,67.5,32.5,67.5,360.0,640.0],[254.5,67.5,104.5,67.5,360.0,640.0],[154.5,177.5,254.5,67.5,360.0,640.0],[154.5,155.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[154.5,155.5,32.5,67.5,360.0,640.0],[204.5,155.5,32.5,67.5,360.0,640.0],[204.5,133.5,32.5,67.5,360.0,640.0],[204.5,111.5,32.5,67.5,360.0,640.0],[204.5,89.5,32.5,67.5,360.0,640.0],[204.5,67.5,32.5,67.5,360.0,640.0],[104.5,89.5,204.5,67.5,360.0,640.0],[204.5,67.5,32.5,67.5,360.0,640.0],[104.5,67.5,204.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[104.5,67.5,32.5,67.5,360.0,640.0],[154.5,155.5,104.5,67.5,360.0,640.0],[104.5,67.5,32.5,67.5,360.0,640.0],[154.5,133.5,104.5,67.5,360.0,640.0],[154.5,111.5,32.5,67.5,360.0,640.0],[154.5,89.5,32.5,67.5,360.0,640.0],[104.5,67.5,32.5,67.5,360.0,640.0],[326.5,67.5,326.5,67.5,360.0,640.0],[254.5,133.5,32.5,67.5,360.0,640.0],[104.5,67.5,32.5,67.5,360.0,640.0],[204.5,111.5,104.5,67.5,360.0,640.0],[204.5,89.5,32.5,67.5,360.0,640.0],[204.5,67.5,32.5,67.5,360.0,640.0],[254.5,111.5,204.5,67.5,360.0,640.0],[204.5,67.5,32.5,67.5,360.0,640.0],[254.5,89.5,204.5,67.5,360.0,640.0],[154.5,89.5,32.5,67.5,360.0,640.0]] # coordinates from TestD21SolitaireDeck in original 360x640 game
            def full_cards():
                return c.evaluate("""c=>{const w=c.width,h=Math.floor(c.height*490/640);return c.getContext('2d').getImageData(0,0,w,h).data.reduce((n,v,i)=>Math.imul(n^v,16777619)|0,2166136261)}""")
            import time
            started=time.monotonic()
            for i,(x,y,tx,ty,w,h) in enumerate(actions):
                old=full_cards();r=c.bounding_box();pt=lambda x,y:(r['x']+x/w*r['width'],r['y']+y/h*r['height'])
                if i==len(actions)-1:
                    baseline=c.evaluate("""c=>{const y=Math.floor(c.height*350/640),h=Math.floor(c.height*580/640)-y,a=c.getContext('2d').getImageData(0,y,c.width,h).data;let n=0;for(let i=0;i<a.length;i+=4)if(a[i]>140&&a[i]>1.5*a[i+1]&&a[i]>1.5*a[i+2])n++;return n}""")
                    assert baseline<=1000,('unexpected red pixels before victory',baseline)
                    page.evaluate('()=>{window.__victoryCapture=true;window.__victoryRedPeak=0;window.__victoryPng=null}')
                if (x,y)==(tx,ty):page.mouse.click(*pt(x,y))
                else:page.mouse.move(*pt(x,y));page.mouse.down();page.mouse.move(*pt(tx,ty),steps=4);page.mouse.up()
                idle();settle()
                new=full_cards();c.screenshot(path=str(out/f'round-{i+1:02d}.png'))
                assert old!=new,('move did not change actual cards',i,(x,y,tx,ty),status.inner_text())
                print('PASS: real UI move',i+1,'clock',page.evaluate('window.__guestClock'),'elapsed',round(time.monotonic()-started,2),flush=True)
            c.screenshot(path=str(out/'D214-win-canvas.png'));shot('D214-win')
            # The time penalty is guest-clock dependent, so the score is not an exact oracle.
            # Aces Up's original victory animation spreads red/black cards into the lower field.
            # Before the final move the region is empty of red card pixels; require the animation.
            score=page.evaluate("window.__textos.find(v=>/^Score: [0-9]+\\s*$/.test(v.text))?.text")
            # Observe every painted frame from before the final gesture. A completed game may
            # stop scheduling guest ticks, so wait for visual evidence, not another guest tick.
            page.wait_for_function('()=>window.__victoryRedPeak>1000 && !!window.__victoryPng',timeout=15000)
            red=page.evaluate('window.__victoryRedPeak')
            png=page.evaluate('window.__victoryPng')
            assert len(actions)==73 and score and int(score.split(':')[1])>0 and red>1000,(score,red)
            assert png.startswith('data:image/png;base64,')
            (out/'D214-win-canvas.png').write_bytes(base64.b64decode(png.split(',',1)[1],validate=True))
            page.evaluate('()=>{window.__victoryCapture=false}')
            print('PASS: original victory animation, red card pixels',red,'score',score,flush=True)
            print('FINAL LABELS',page.evaluate('window.__textos'),flush=True)
            print('PASS: 73 actual UI actions changed settled card region',flush=True)
        else:
            # The original game starts with a stacked deck. Give its real message queue time to initialize.
            # Compare the actual four tableau columns, not the timer or status text.
            def card_region():
                return c.evaluate("""c=>{let ctx=c.getContext('2d'),x=Math.floor(c.width*80/360),y=Math.floor(c.height*30/640),w=Math.floor(c.width*200/360),h=Math.floor(c.height*120/640);return Array.from(ctx.getImageData(x,y,w,h).data)}""")
            page.wait_for_timeout(5000)
            before=card_region();c.screenshot(path=str(out/'D21-before-deck.png'))
            r=c.bounding_box();page.mouse.click(r['x']+326/360*r['width'],r['y']+65/640*r['height']);idle()
            page.wait_for_timeout(5000)
            after=card_region();changed=sum(1 for i in range(0,len(before),4) if before[i:i+4]!=after[i:i+4])
            assert changed>1000,('No visible cards moved in the original tableau',changed)
            c.screenshot(path=str(out/'D21-after-deck.png'))
            print('PASS: original deck click changes tableau pixels',changed,status.inner_text(),flush=True)
            def labels():
                return page.evaluate("window.__textos.map(v=>v.text).filter(t=>t.startsWith('Time:')||t.startsWith('Score:'))")
            initial=labels();print('Original labels',initial,flush=True)
            assert any(t.startswith('Time:') for t in initial) and any(t.startswith('Score:') for t in initial),initial
            page.wait_for_function("old=>window.__textos.some(v=>v.text.startsWith('Time:')&&!old.includes(v.text))",arg=initial,timeout=25000)
            later=labels();print('Original labels after clock update',later,flush=True)
            assert later!=initial and any(t.startswith('Time:') for t in later), (initial,later)
            c.screenshot(path=str(out/'D211-clock-after.png'))
            print('PASS: original timer updates in Chromium',flush=True)
            # The deterministic original deck starts with 9♥, 4♣, 7♦, 8♦.
            # Compare the complete card region (including the waste and deck) but not the timer.
            def all_cards():
                return c.evaluate("""c=>{let ctx=c.getContext('2d'),h=Math.floor(c.height*140/640);return Array.from(ctx.getImageData(0,0,c.width,h).data)}""")
            click_text('Undo');page.wait_for_timeout(5000)
            restored=card_region();assert restored==before,('Undo did not restore the actual four columns',sum(a!=b for a,b in zip(before,restored)))
            c.screenshot(path=str(out/'D212-undo-deck.png'))
            print('PASS: original Undo restores all tableau pixels',flush=True)
            def drag(x,y,tx,ty):
                r=c.bounding_box();point=lambda x,y:(r['x']+x/360*r['width'],r['y']+y/640*r['height'])
                page.mouse.move(*point(x,y));page.mouse.down();page.mouse.move(*point(tx,ty),steps=12);page.mouse.up();idle();page.wait_for_timeout(5000)
            initial_cards=all_cards()
            # 9 hearts cannot be discarded with these exposed cards. 7 diamonds can, because 8 diamonds is exposed.
            drag(104,67,33,67)
            assert all_cards()==initial_cards,'illegal drag mutated cards'
            c.screenshot(path=str(out/'D212-invalid-drag.png'))
            print('PASS: invalid discard rejected by original DEX',flush=True)
            drag(204,67,33,67)
            discarded=all_cards();assert discarded!=initial_cards,'legal drag did not move a card'
            c.screenshot(path=str(out/'D212-valid-drag.png'))
            print('PASS: actual pointer drag changes card pixels',sum(1 for i in range(0,len(discarded),4) if discarded[i:i+4]!=initial_cards[i:i+4]),flush=True)
            click_text('Undo');page.wait_for_timeout(5000)
            assert all_cards()==initial_cards,'Undo did not restore discarded card'
            c.screenshot(path=str(out/'D212-undo-drag.png'))
            print('PASS: Undo restores dragged card, pixel-identical',flush=True)
            # The menu is constructed by the APK's real support-library DialogFragment.
            click_text('Menu');page.wait_for_function("window.__textos.some(v=>v.text==='Give cards again')",timeout=20000)
            assert txt('Start new game') and txt('Return to main menu') and txt('Cancel')
            c.screenshot(path=str(out/'D213-menu.png'));print('PASS: original DialogFragment menu',flush=True)
            click_text('Cancel');page.wait_for_function("!window.__textos.some(v=>v.text==='Give cards again')",timeout=20000)
            click_text('Menu');page.wait_for_function("window.__textos.some(v=>v.text==='Give cards again')",timeout=20000)
            click_text('Give cards again');page.wait_for_function("window.__textos.some(v=>v.text==='Confirm')",timeout=20000)
            c.screenshot(path=str(out/'D213-redeal-confirm.png'));click_text('Confirm');page.wait_for_timeout(5000)
            assert all_cards()==initial_cards,'original redeal did not restore original cards'
            c.screenshot(path=str(out/'D213-redeal.png'));print('PASS: original redeal confirmation and exact tableau',flush=True)
            click_text('Menu');page.wait_for_function("window.__textos.some(v=>v.text==='Return to main menu')",timeout=20000)
            click_text('Return to main menu');page.wait_for_function("document.querySelector('#estado').textContent.includes('GameSelector')",timeout=20000)
            c.screenshot(path=str(out/'D213-return.png'));print('PASS: original return to selector',flush=True)

    elif caso == 'fdroid':
        assert 'MainActivity' in status.inner_text(),status.inner_text()
        assert txt('F-Droid') and txt('Search') and txt('My apps'),page.evaluate('window.__textos')
        shot('D20-fdroid');c.screenshot(path=str(out/'D20-fdroid-canvas.png'))
        print('PASS: initial partial Compose content painted; not a full functional F-Droid',flush=True)
    elif caso == 'contador':
        assert txt('0');click_text('SUMAR');assert txt('1');shot('D3-02-uno');click_text('SUMAR');assert txt('2');shot('D3-03-dos');assert c.get_attribute('data-instancias-sesion')=='1';print('PASS: dos clics reales, una instancia WASM',flush=True)
        click_text('Escribe aquí',30);assert page.locator('#entrada').is_visible();page.locator('#texto').fill('Hola ñ / 42');page.locator('#entrada button[type=submit]').click();idle();click_text('COPIAR TEXTO');assert txt('Hola ñ / 42');shot('D3-04-texto');print('PASS: entrada Unicode y copia por clic',flush=True)
        click_text('Hola ñ / 42',30,True);assert page.locator('#entrada').is_visible();page.locator('#texto').fill('');page.locator('#entrada button[type=submit]').click();idle();click_text('COPIAR TEXTO');assert not txt('Hola ñ / 42');shot('D3-05-borrado');print('PASS: borrado del texto',flush=True)
        page.evaluate('window.__textos=[]');page.locator('#reiniciar').click();idle();assert txt('0');shot('D3-06-reinicio');print('PASS: reinicio restaura contador',flush=True)
    elif caso == 'navegacion':
        assert txt('0');click_text('SUMAR');assert txt('1');click_text('ABRIR DETALLES');assert txt('Recibido: 1'),page.evaluate('window.__textos');assert 'DetailsActivity' in status.inner_text();shot('D3-02-detalles');print('PASS: startActivity e Intent extra',flush=True)
        click_text('VOLVER');assert 'MainActivity' in status.inner_text();assert txt('1') and txt('Actividad reanudada'),page.evaluate('window.__textos');shot('D3-03-retorno');print('PASS: finish, estado y onRestart',flush=True)
        click_text('CONFIRMAR');assert txt('Confirmación') and txt('Aceptar');shot('D3-04-dialogo');print('PASS: diálogo real',flush=True)
        # Un botón de la actividad permanece dibujado debajo del modal, pero no debe recibir el clic.
        pos=page.evaluate('''()=>{let a=window.__textos.filter(v=>v.text==='SUMAR').at(-1),r=document.querySelector('canvas').getBoundingClientRect();return {x:r.left+a.x,y:r.top+a.y}}''');page.mouse.click(pos['x'],pos['y']);idle();assert txt('Confirmación') and txt('1');print('PASS: modal bloquea clic de fondo',flush=True)
        click_text('Aceptar');assert txt('Aceptado') and txt('1') and not txt('Confirmación'),page.evaluate('window.__textos');shot('D3-05-aceptado');print('PASS: callback positivo',flush=True)
        click_text('CONFIRMAR');assert txt('Cancelar');click_text('Cancelar');assert txt('Cancelado');shot('D3-06-cancelado');assert c.get_attribute('data-instancias-sesion')=='1';print('PASS: callback negativo, misma instancia',flush=True)
    elif caso == 'cronometro':
        assert txt('00:00.00')
        click_text('INICIAR');page.wait_for_function("window.__textos.some(v=>/^00:00\\.[1-9][0-9]$/.test(v.text))",timeout=15000)
        shot('D3-02-corriendo');print('PASS: reloj lógico se mueve por la cola real',flush=True)
        click_text('VUELTA');assert page.evaluate("window.__textos.some(v=>/ · pulso /.test(v.text))");shot('D3-03-vuelta')
        click_text('PAUSAR');assert page.evaluate("window.__textos.some(v=>/^parado /.test(v.text))")
        pausa=page.evaluate("window.__textos.filter(v=>/^\\d\\d:\\d\\d\\.\\d\\d$/.test(v.text)).at(-1).text")
        page.wait_for_timeout(350);assert page.evaluate("window.__textos.filter(v=>/^\\d\\d:\\d\\d\\.\\d\\d$/.test(v.text)).at(-1).text")==pausa
        shot('D3-04-pausa');print('PASS: vuelta, pausa y ausencia de latidos tras pausar',flush=True)
        click_text('REINICIAR');assert txt('00:00.00') and c.get_attribute('data-instancias-sesion')=='1';shot('D3-05-reiniciar');print('PASS: reinicio de app, misma instancia',flush=True)
    elif caso == 'lienzo':
        assert txt('toques 0'),page.evaluate('window.__textos')
        for i in (1,2):
            page.evaluate('window.__textos=[]');r=c.bounding_box();page.mouse.click(r['x']+r['width']/2,r['y']+r['height']/2);idle()
            assert txt(f'toques {i}') and c.get_attribute('data-instancias-sesion')=='1',page.evaluate('window.__textos')
            shot(f'D4-0{i+1}-toques-{i}')
        print('PASS: vista creada en código, dos clics y dibujo de la instancia real',flush=True)
    elif caso == 'explorador':
        assert all(txt(t) for t in ['Download','Documents','Music','Android','test_files']),page.evaluate('window.__textos')
        def cabecera(x):
            r=c.bounding_box();page.evaluate('window.__textos=[]');page.mouse.click(r['x']+r['width']*x,r['y']+r['height']*.14);idle()
        def menu():
            abierto=txt('New folder')
            click_text('|||')
            try:
                page.wait_for_function("abierto=>window.__textos.some(v=>v.text==='New folder')!==abierto",arg=abierto,timeout=8000)
            except Exception:
                shot('D6-fallo-menu');print('FALLO MENU',status.inner_text(),page.evaluate('window.__textos'),page.locator('#registro').text_content(),flush=True);raise
            idle()
        def orden_filas():
            return page.evaluate("""()=>window.__textos.filter(v=>['Download','Documents','Music','Android','test_files'].includes(v.text)).sort((a,b)=>a.y-b.y).map(v=>v.text)""")
        assert orden_filas()==['Android','Documents','Download','Music','test_files'],orden_filas()
        assert any(v['text'].startswith('Available size:') for v in page.evaluate('window.__textos')) and txt('Capacity size: 4.29GB'),page.evaluate('window.__textos')
        menu();shot('D8-menu-raiz');print('MENU RAIZ',page.evaluate('window.__textos'),flush=True);assert txt('Switch drive menu'),(page.evaluate('window.__textos'),page.locator('#registro').text_content());click_text('Switch drive menu');shot('D6-01-drive');assert txt('/storage/emulated/0');click_text('/STORAGE/EMULATED/0');shot('D6-01b-drive-selected');assert txt('Download'),(status.inner_text(),page.evaluate('window.__textos'),page.locator('#registro').text_content())
        for modo in ['By character ASC','By modified DESC','By modified ASC','By size DESC','By size ASC','By character DESC']:
            if not txt('New folder'): menu()
            assert txt(modo),page.evaluate('window.__textos');shot('D6-sort-'+modo.replace(' ','-'))
            if modo=='By character DESC': assert orden_filas()==['test_files','Music','Download','Documents','Android'],orden_filas()
            click_text(modo)
        assert orden_filas()==['Android','Documents','Download','Music','test_files'],orden_filas()
        if txt('New folder'): menu()
        print('PASS: menú de unidades y seis estados de orden; ASC/DESC carácter comprobados por posiciones reales',flush=True)
        click_text('Download');assert txt('leeme.txt') and txt('fotos'),page.evaluate('window.__textos');shot('D5-02-download')
        menu();assert txt('New folder');shot('D5-03-menu')
        click_text('New folder');assert txt('Create new folder') and txt('Enter folder name') and txt('Create') and txt('Cancel');shot('D5-04-dialogo')
        def nombre(t):
            click_text(next(v for v in ['Enter folder name','No_crear','Prueba_D5'] if txt(v)),30);assert page.locator('#entrada').is_visible();page.locator('#texto').fill(t);page.locator('#entrada button[type=submit]').click();idle();assert txt(t)
        nombre('Prueba_D5');shot('D5-05-nombre');click_text('Create');assert txt('Prueba_D5') and not txt('Create new folder');shot('D5-06-creada')
        menu();click_text('New folder');nombre('No_crear');click_text('Cancel');assert not txt('No_crear') and not txt('Create new folder');shot('D5-07-cancelada')
        menu();click_text('New folder');nombre('.oculto_D5');click_text('Create');assert not txt('.oculto_D5');shot('D5-08-oculto')
        menu();click_text('Toggle hidden');assert txt('.oculto_D5');shot('D5-09-visible')
        menu();click_text('Toggle hidden');assert not txt('.oculto_D5')
        menu();click_text('Theme: System');menu();assert txt('Theme: Light');shot('D5-10-tema-claro')
        click_text('Theme: Light');menu();assert txt('Theme: Dark');shot('D5-11-tema-oscuro')
        menu();click_text('<-');assert all(txt(t) for t in ['Download','Documents','Music','Android','test_files']),page.evaluate('window.__textos');shot('D5-12-regreso')
        assert c.get_attribute('data-instancias-sesion')=='1'
        print('PASS: APK externa: listar, navegar, crear/cancelar carpeta, ocultos, temas y volver en sesión WASM',flush=True)
    elif caso == 'input':
        assert txt('SAME=true') and txt('COUNT=0'),page.evaluate('window.__textos')
        click_text('CONSULTAR');assert txt('LAST=ADD 1') and txt('COUNT=1') and txt('APKC virtual mouse'),page.evaluate('window.__textos');shot('D12-mouse')
        c.focus();page.keyboard.press('a');idle();assert txt('LAST=ADD 4') and txt('COUNT=2') and txt('APKC virtual keyboard'),page.evaluate('window.__textos');shot('D12-keyboard')
        click_text('RETIRAR LISTENER');assert txt('LAST=UNREGISTERED') and txt('COUNT=2'),page.evaluate('window.__textos');shot('D12-unregister')
        pos=page.evaluate('''()=>{let a=window.__textos.filter(v=>v.text==='CONSULTAR').at(-1),r=document.querySelector('canvas').getBoundingClientRect();return {x:r.left+a.x,y:r.top+a.y}}''');page.touchscreen.tap(pos['x'],pos['y']);idle();assert txt('LAST=UNREGISTERED') and txt('COUNT=3') and txt('APKC virtual touch') and txt('ADD=2 CHANGE=0 REMOVE=0'),page.evaluate('window.__textos');shot('D12-touch-after-unregister')
        print('PASS: fuentes observadas por ratón, teclado y toque de Chromium; unregister mantiene inventario sin callback',flush=True)
    elif caso == 'rv':
        def rows():return page.evaluate("window.__textos.filter(x=>/^Row [0-9]+$/.test(x.text)).map(x=>x.text)")
        assert rows()==['Row '+str(i) for i in range(6)],rows();shot('D215-rv-initial');c.screenshot(path=str(out/'D215-rv-initial-canvas.png'))
        click_text('SCROLL +120');assert rows()==['Row '+str(i) for i in range(3,9)],rows();shot('D215-rv-scroll');c.screenshot(path=str(out/'D215-rv-scroll-canvas.png'))
        click_text('SCROLL -120');assert rows()==['Row '+str(i) for i in range(6)],rows();shot('D215-rv-back');c.screenshot(path=str(out/'D215-rv-back-canvas.png'))
        print('PASS: actual AndroidX row creation, scroll and clipped viewport',flush=True)
        def swipe(row,delta):
            pos=page.evaluate("""t=>{const a=window.__textos.find(v=>v.text===t),c=document.querySelector('canvas'),r=c.getBoundingClientRect();return {x:r.left+a.x,y:r.top+a.y,scale:r.width/360}}""",row)
            x,y=round(pos['x']),round(pos['y']);dy=round(delta*pos['scale'])
            page.mouse.move(x,y);page.mouse.down()
            for i in range(1,9):
                page.mouse.move(x,y+round(dy*i/8));page.wait_for_timeout(350)
            page.mouse.up();idle()
        swipe('Row 4',-128);assert rows()==['Row '+str(i) for i in range(3,9)],rows();shot('D217-rv-touch');c.screenshot(path=str(out/'D217-rv-touch-canvas.png'))
        swipe('Row 4',128);assert rows()==['Row '+str(i) for i in range(6)],rows();shot('D217-rv-touch-back');c.screenshot(path=str(out/'D217-rv-touch-back-canvas.png'))
        click_text('UPDATE ROW 2');assert page.evaluate("window.__textos.filter(x=>/^Row [0-9]+/.test(x.text)).map(x=>x.text)")==['Row 0','Row 1','Row 2 updated','Row 3','Row 4','Row 5'],page.evaluate('window.__textos');shot('D217-rv-adapter');c.screenshot(path=str(out/'D217-rv-adapter-canvas.png'))
        print('PASS: original AndroidX onTouchEvent with browser pointer drag and reverse, notifyItemChanged with animations disabled',flush=True)

    elif caso == 'd21':
        assert txt('VECTOR D21'),page.evaluate('window.__textos')
        def color_pixels(rgb):
            return c.evaluate("""(c,rgb)=>{let d=c.getContext('2d').getImageData(0,0,c.width,c.height).data,n=0;for(let i=0;i<d.length;i+=4)if(d[i]===rgb[0]&&d[i+1]===rgb[1]&&d[i+2]===rgb[2]&&d[i+3]===255)n++;return n}""",rgb)
        counts=[color_pixels(rgb) for rgb in ([23,107,145],[242,172,50],[214,70,78],[0,255,0])]
        assert min(counts)>100,counts
        shot('D21-vector');c.screenshot(path=str(out/'D21-vector-canvas.png'))
        print('PASS: vector compiled XML colors from actual Canvas',counts,flush=True)
        previous='VECTOR D21'
        for stage,colors in [('STATE DEFAULT',[[51,102,153],[34,34,34],[34,85,136]]),('STATE SELECTED',[[51,170,85],[170,34,221],[136,68,221]]),('STATE BOTH',[[238,119,34],[255,221,0],[255,170,0]]),('STATE DISABLED',[[122,34,51],[204,204,204],[136,85,34]]),('STATE RESTORED',[[51,102,153],[34,34,34],[34,85,136]])]:
            click_text(previous);assert txt(stage),page.evaluate('window.__textos')
            n=[color_pixels(rgb) for rgb in colors];assert min(n)>100,(stage,n)
            shot('D217-'+stage.lower().replace(' ','-'));c.screenshot(path=str(out/('D217-'+stage.lower().replace(' ','-')+'-canvas.png')))
            print('PASS: vector selector',stage,n,flush=True);previous=stage

    elif caso == 'd19':
        groups=['INFLATE','COPY','PIXELS','CANVAS','MUTABILITY','GEOMETRY','MEASURE_SPEC','MEASURE_GROUP','LAYOUT_REQUEST']
        assert all(txt(g+'=PASS') for g in groups),page.evaluate('window.__textos')
        def pixels(rgb):
            return c.evaluate('''(c,rgb)=>{const a=c.getContext('2d').getImageData(0,0,c.width,c.height).data;let n=0;for(let i=0;i<a.length;i+=4)if(a[i]===rgb[0]&&a[i+1]===rgb[1]&&a[i+2]===rgb[2]&&a[i+3]===255)n++;return n}''',rgb)
        assert txt('ARCO') and pixels([23,107,145])>100 and pixels([242,172,50])>100;shot('D19-arco')
        click_text('CAMBIAR IMAGEN');assert txt('CANVAS BITMAP') and pixels([214,70,78])>100 and pixels([242,172,50])>100;shot('D19-bitmap')
        click_text('CAMBIAR IMAGEN');assert txt('ARCO') and pixels([23,107,145])>100;shot('D19-arco-restaurado')
        print('PASS: D19/D214 nueve grupos, medición ViewGroup DEX, Canvas sobre Bitmap y arco rasterizados',flush=True)
    elif caso == 'd18':
        groups=['IDENTITY','GRAVITY','CHILDREN','PREFS','BITMAP','CROP_BOUNDS']
        assert all(txt(g+'=PASS') for g in groups),page.evaluate('window.__textos')
        def pixels(rgb):
            return c.evaluate('''(c,rgb)=>{const a=c.getContext('2d').getImageData(0,0,c.width,c.height).data;let n=0;for(let i=0;i<a.length;i+=4)if(a[i]===rgb[0]&&a[i+1]===rgb[1]&&a[i+2]===rgb[2]&&a[i+3]===255)n++;return n}''',rgb)
        assert txt('VECTOR') and pixels([23,107,145])>100 and pixels([242,172,50])>100, 'vector raster missing';shot('D18-vector')
        click_text('CAMBIAR IMAGEN');assert txt('BITMAP') and pixels([214,70,78])>100,'bitmap raster missing';shot('D18-bitmap')
        click_text('CAMBIAR IMAGEN');assert txt('VECTOR') and pixels([23,107,145])>100,'vector restore missing';shot('D18-vector-restored')
        print('PASS: seis grupos D18, vector y bitmap reales verificados por pixeles de Canvas',flush=True)
    elif caso == 'd17':
        grupos=['WINDOW','CONSTRUCT','INCLUDE','ATTACH','FACTORY','RESOURCES','CLASS','LAYOUT_PARAMS','XML_PARSER','OBSERVERS','ANIMATOR','XML_COLOR']
        assert all(txt(n+'=PASS') for n in grupos),page.evaluate('window.__textos')
        def color():return page.evaluate("window.__textos.filter(v=>v.text==='COLOR DE ESTADO').at(-1)?.color")
        assert color()=='#336699',color();shot('D17-default')
        for state,expected in [('SELECTED','#bb8800'),('DISABLED','#770000'),('DEFAULT','#336699')]:
            click_text('CAMBIAR ESTADO');assert txt('STATE=PASS '+state) and color()==expected,(state,color(),page.evaluate('window.__textos'))
            shot('D17-'+state.lower()+'-after');print('PASS: color Canvas',state,expected,flush=True)
        print('PASS: doce grupos D17 y tres transiciones de color reales',flush=True)
    elif caso == 'd16':
        assert all(txt(v) for v in ['PLAIN=PASS','SELECTOR=PASS','PRIORITY=PASS','FALLBACK=PASS','NOTFOUND=PASS','REFLECTION=PASS','EXCEPTION=PASS']),page.evaluate('window.__textos')
        shot('D16-colores-reflexion');click_text('COMPROBAR COLA')
        page.wait_for_function("window.__textos.some(v=>v.text==='QUEUE=PASS') && window.__textos.some(v=>v.text==='SAR')",timeout=15000)
        shot('D16-cola');print('PASS: ocho grupos D16 en DEX real, cola SAR',flush=True)
    elif caso == 'd15':
        assert all(txt(v) for v in ['SET=PASS','THREAD=PASS','THROWABLE=PASS','UTF8=PASS','REPLACE=PASS','SOURCE=PASS','CLASS=PASS','INCLUDE=PASS','WINDOW=PASS']),page.evaluate('window.__textos')
        shot('D15-semantic');print('PASS: nueve grupos semanticos D15 en DEX real',flush=True)
    elif caso == 'd14':
        assert all(txt(v) for v in ['SET=PASS','THREAD=PASS','THROWABLE=PASS','UTF8=PASS','REPLACE=PASS','SOURCE=PASS','INCLUDE=PASS']),page.evaluate('window.__textos')
        shot('D14-semantic');print('PASS: siete grupos semanticos D14 en DEX real',flush=True)
    elif caso == 'd13':
        assert all(txt(v) for v in ['SET=PASS','THREAD=PASS','THROWABLE=PASS','UTF8=PASS']),page.evaluate('window.__textos')
        shot('D13-semantic');print('PASS: cuatro grupos semanticos D13 en DEX real',flush=True)
    elif caso == 'semantica':
        assert txt('Sin ejecutar');click_text('EJECUTAR CASOS');assert txt('Casos correctos: 11 / 11'),page.evaluate('window.__textos');shot('D3-02-onclick');print('PASS: 11 casos de excepciones en APK real',flush=True)
    else:
        raise ValueError(caso)
    page.locator('#cerrar').click();assert black();shot('D3-07-apagado');print('PASS: apagado vuelve a negro',flush=True)
    assert not errors,errors
    if args.url:
        # Comprobar el archivo montado con el OPFS original, después de recargar la página.
        page.reload(wait_until='load')
        h=page.evaluate("""async()=>{let r=await navigator.storage.getDirectory();r=await r.getDirectoryHandle('apkc-laboratorio-v1');let d=await r.getDirectoryHandle('laboratorio');let f=await(await d.getFileHandle('entrada.apk')).getFile();let h=await crypto.subtle.digest('SHA-256',await f.arrayBuffer());return Array.from(new Uint8Array(h),x=>x.toString(16).padStart(2,'0')).join('')}""")
        assert h==hashlib.sha256(apk.read_bytes()).hexdigest(),h
        print('PASS: OPFS conserva APK exacta después de recarga',flush=True)
        if caso=='explorador':
            snap=page.evaluate("""async hash=>{let r=await navigator.storage.getDirectory();r=await r.getDirectoryHandle('apkc-laboratorio-v1');let d=await r.getDirectoryHandle('laboratorio');let f=await(await d.getFileHandle('rom-'+hash+'.json')).getFile();return JSON.parse(await f.text())}""",h)
            rutas={v['ruta'] for v in snap['arbol']}
            assert '/storage/emulated/0/Download/Prueba_D5' in rutas and '/storage/emulated/0/Download/No_crear' not in rutas
            assert '/storage/emulated/0/Download/.oculto_D5' in rutas
            print('PASS: árbol guest conserva directorios creados tras recarga',flush=True)
        assert all(urlsplit(r).netloc==url.netloc and urlsplit(r).scheme==url.scheme for r in requests),requests
        print('PASS: sin errores JS ni red externa; worker de módulos y OPFS',flush=True)
    else:
        assert not requests,requests
        print('PASS: sin errores JS ni peticiones HTTP; worker clásico, raíz volátil',flush=True)
    b.close()
