import argparse
import hashlib
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright, expect
parser = argparse.ArgumentParser(description="Standalone Pages: exact per-package PNG pixels across reload")
parser.add_argument("site", type=Path, help="output site named apkc-emulador")
parser.add_argument("fixtures", type=Path, help="private output of TestEmitBrowserIconFixtures")
parser.add_argument("--chromium", help="executable path when not using Playwright-managed Chromium")
args = parser.parse_args()
site = args.site.resolve(strict=True)
assert site.name == 'apkc-emulador'
out = site.parent
fixtures = args.fixtures.resolve(strict=True)
with ThreadingHTTPServer(('127.0.0.1',0), partial(SimpleHTTPRequestHandler,directory=out)) as http:
    Thread(target=http.serve_forever,daemon=True).start()
    root=f'http://127.0.0.1:{http.server_port}/apkc-emulador/'
    with sync_playwright() as p:
        browser=p.chromium.launch(executable_path=args.chromium,args=['--no-sandbox','--disable-background-networking'])
        context=browser.new_context(viewport={'width':390,'height':844},has_touch=True)
        context.add_init_script(r'''{
          window.audit={kinds:[], models:[], persisted:[]};
          const f=Worker.prototype.postMessage;
          Worker.prototype.postMessage=function(m,...xs){
            if(m?.tipo?.startsWith('iconos-locales')) audit.kinds.push(m.tipo);
            if(!this.__audit){
              this.__audit=true;
              this.addEventListener('message',({data})=>{
                for(const l of (data?.consola||'').split('\n')){try{
                  const x=JSON.parse(l);
                  if(x.raiz && x.paquete) {audit.models.push(x); if(audit.models.length>16)audit.models.shift();}
                }catch{}}
              });
            }
            return f.call(this,m,...xs);
          };
        }''')
        page=context.new_page(); errors=[];net=[]
        page.on('pageerror',lambda e:errors.append(str(e)))
        page.on('request',lambda r:net.append(r.url))
        page.goto(root+'android/')
        page.wait_for_function('crossOriginIsolated && !!navigator.serviceWorker.controller')
        for j,name in enumerate(['org.fixture.a','org.fixture.b','org.fixture.c','viewer'],2):
            page.locator('#apk').set_input_files(str(fixtures/f'{name}.apk'))
            try: expect(page.locator('#instaladas option')).to_have_count(j,timeout=30000)
            except Exception: print('FAILED INSTALL', name, page.locator('#estado').inner_text(), errors, flush=True); raise
            expect(page.locator('#abrir')).to_be_enabled(timeout=75000)
            print('INSTALLED', name, flush=True)
        sample=r'''() => {
           const m = audit.models.findLast(m=>m.paquete==='com.hola.listas' && m.ejecucion);
           const rows=m?.raiz?.hijos?.[0]?.hijos || [];
           if(rows.length!==4) return null;
           const c=document.querySelector('#vista-previa'), x=c.getContext('2d');
           const data=x.getImageData(0,0,c.width,c.height).data;
           const colors=[0,0];
           for (let i=0;i<data.length;i+=4) {
             if(data[i]===222&&data[i+1]===17&&data[i+2]===74&&data[i+3]===255) colors[0]++;
             if(data[i]===21&&data[i+1]===91&&data[i+2]===237&&data[i+3]===255) colors[1]++;
           }
           return {colors, rows:rows.map(r=>[
               r.hijos?.find(n=>n.tipo==='TextView')?.textoDinamico,
               r.hijos?.find(n=>n.tipo==='ImageView')?.imagen?.pixeles?.[0] || null
           ]), kinds:audit.kinds};
        }'''
        def check():
            page.wait_for_function("() => { const a = ("+sample+")(); return !!a && a.colors.every(n=>n>300) && a.kinds.at(-1)==='iconos-locales-limpiar'; }",timeout=60000)
            a=page.evaluate(sample)
            assert sorted(a['rows'])==[['com.hola.listas',None],['org.fixture.a','#de114aff'],['org.fixture.b','#155bedff'],['org.fixture.c',None]],a
            assert all(n>300 for n in a['colors']),a
            assert a['kinds'][-2:]==['iconos-locales-preparar','iconos-locales-limpiar'],a
            print('PIXELS',a,flush=True)
        check()
        disk = r'''async () => {
          const top=await navigator.storage.getDirectory();
          const lib=await top.getDirectoryHandle('apkc-emulador-pages-instaladas-v1');
          const worker=await top.getDirectoryHandle('apkc-laboratorio-v1');
          const sub=await worker.getDirectoryHandle('laboratorio');
          const f=[]; for await (const [name] of sub.entries()) f.push(name);
          const stage=f.filter(n=>n.includes('iconos-')||n.startsWith('inicio-'));
          const roms=f.filter(n=>n.startsWith('rom-'));
          const count=[]; for await (const [name] of lib.entries()) if(name.endsWith('.apkpack')) count.push(name);
          const leaked=[]; for(const n of roms) {
             const h=await sub.getFileHandle(n);
             const a=JSON.parse(await (await h.getFile()).text()).apps||[];
             if(a.some(x=>'iconoSha256' in x)) leaked.push(n);
          }
          return [stage,count.length,leaked];
        }'''
        assert page.evaluate(disk)==[[],4,[]],page.evaluate(disk)
        viewer=hashlib.sha256((fixtures/'viewer.apk').read_bytes()).hexdigest()
        page.reload()
        expect(page.locator('#instaladas option')).to_have_count(5,timeout=30000)
        page.locator('#instaladas').select_option(viewer)
        page.get_by_role('button',name='Abrir instalada').click()
        expect(page.locator('#abrir')).to_be_enabled(timeout=60000)
        check()
        assert page.evaluate(disk)==[[],4,[]],page.evaluate(disk)
        assert not errors,errors
        assert all(n.startswith(root) for n in net),net
        print('PAGES_LOCAL_ICON_PNG_ISOLATED_LIFETIME_OK',flush=True)
