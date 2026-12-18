const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const {chromium} = require('playwright');

const assets = path.resolve(process.argv[2] ?? path.join(__dirname,'..'));
const moduleName = 'panel-archivo-compartido.mjs';
const html = `<!doctype html><meta charset="utf-8"><button id="guest">Lienzo de prueba</button><main></main>
  <script type=module>
  import {montarPanelArchivoCompartido} from "/${moduleName}";
  window.acciones = {leer:0,retirar:0, compartir:[], URLs:0,revocaciones:0,abortos:0};
  const crear=URL.createObjectURL,revo=URL.revokeObjectURL;
  URL.createObjectURL=(b)=>{acciones.URLs++; return crear.call(URL,b);};
  URL.revokeObjectURL=(s)=>{acciones.revocaciones++; return revo.call(URL,s);};
  const hasShare = new URL(location).searchParams.get("share")!=="no";
  Object.defineProperties(navigator,{
    canShare:{value:hasShare ? ({files})=>files.length===1&&files[0].type==="text/plain" : undefined},
    share:{value:hasShare ? ({files})=>{
      acciones.compartir.push([files[0].name,files[0].type,files[0].size,navigator.userActivation.isActive]);
      return Promise.reject(new DOMException("Cancelado","AbortError"));
    } : undefined}
  });
  window.oferta=(i,tipo='text/plain',nombre='nota.txt',bytes=5)=>Object.freeze({
    id:String(i).padStart(32,'0'),sha256:'1'.repeat(64),bytes,nombre,tipo
  });
  const adaptador={
    async materializar(o,{signal}){
      acciones.leer++;
      if(window.interrumpir) {
        await new Promise((res)=>{
          signal.addEventListener("abort",()=>{acciones.abortos++;},{once:true});
          window.completarTarde=res;
        });
      }
      return new Blob(["hola!"]);
    },
    retirar(o){ acciones.retirar++; acciones.ultima=o.id;}
  };
  window.panel=montarPanelArchivoCompartido(document.querySelector("main"),adaptador);
  </script>`;
const server = http.createServer((req,res)=>{
  const file = new URL(req.url,'http://localhost').pathname;
  if(file === '/') return res.writeHead(200,{'Content-Type':'text/html; charset=utf-8'}).end(html);
  if(file === '/'+moduleName) return res.writeHead(200,{'Content-Type':'text/javascript'}).end(fs.readFileSync(path.join(assets,moduleName)));
  return res.writeHead(404).end();
});
(async()=>{
  await new Promise(r=>server.listen(0,'127.0.0.1',r));
  const origin = 'http://127.0.0.1:'+server.address().port;
  let browser;
  try {
    browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined,args:['--no-sandbox']});
    for (const touch of [false,true]) {
      const ctx=await browser.newContext({hasTouch:touch,acceptDownloads:true});
      let downloads=0, external=0;
      await ctx.route('**/*',r=>{
        if(r.request().url().startsWith(origin))return r.continue();
        external++; return r.abort();
      });
      const p=await ctx.newPage(), errors=[];
      p.on('pageerror',e=>errors.push(String(e)));
      p.on('download',()=>downloads++);
      await p.goto(origin+(touch?'/?share=no':'/'));
      const panel=p.getByRole('region',{name:'Archivo ofrecido por Android'});
      const boton=(name)=>panel.getByRole('button',{name,exact:true});
      const pulsa=async n=>touch ? n.tap() : n.click();
      await p.locator('#guest').focus();
      assert(await p.evaluate(()=>window.panel.ofrecer(oferta(1))));
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(1)))));
      await panel.waitFor({state:'visible'});
      assert.equal(await p.locator(':focus').getAttribute('id'),'guest');
      assert.match(await panel.innerText(),/nota.txt[\s\S]*text\/plain · 5 bytes/);
      assert.equal(await p.evaluate(()=>acciones.leer),0);
      if(touch)assert.equal(await boton('Compartir…').count(),0);
      await p.evaluate(()=>document.querySelector('[data-apkc-archivo-compartido] button').click());
      assert.equal(await p.evaluate(()=>acciones.leer),0);
      if(!touch) {
        await boton('Compartir…').focus();
        await p.keyboard.press('Enter');
        await boton('Abrir selector para compartir').waitFor();
        assert.equal(await p.evaluate(()=>acciones.compartir.length),0);
        await pulsa(boton('Abrir selector para compartir'));
        await panel.getByRole('status').getByText('No se compartió el archivo.').waitFor();
        assert.deepEqual(await p.evaluate(()=>acciones.compartir),[['nota.txt','text/plain',5,true]]);
        assert.equal(downloads,0);
      } else {
        await pulsa(boton('Descargar'));
        await boton('Guardar archivo').waitFor();
      }
      assert.equal(await p.evaluate(()=>acciones.leer),1);
      assert.equal(await p.evaluate(()=>acciones.URLs),0);
      assert.equal(downloads,0);
      await p.evaluate(()=>[...document.querySelectorAll('[data-apkc-archivo-compartido] button')].find(x=>x.textContent==='Guardar archivo').click());
      assert.equal(await p.evaluate(()=>acciones.URLs),0);
      const [download] = await Promise.all([p.waitForEvent('download'),pulsa(boton('Guardar archivo'))]);
      assert.equal(download.suggestedFilename(),'nota.txt');
      assert.equal(fs.readFileSync(await download.path(),'utf8'),'hola!');
      assert.equal(await p.evaluate(()=>acciones.URLs),1);
      assert.equal(await p.evaluate(()=>acciones.retirar),1);
      await pulsa(boton('Cerrar'));
      assert.equal(await p.locator(':focus').getAttribute('id'),'guest');
      await panel.waitFor({state:'hidden'});

      // Declared but unsupported MIME: native selector must never be invoked.
      assert(await p.evaluate(()=>window.panel.ofrecer(oferta(2,'application/vnd.android.package-archive'))));
      if(!touch) {
        await pulsa(boton('Compartir…'));
        await panel.getByRole('status').getByText(/no puede compartir este tipo/).waitFor();
        assert.equal(await boton('Abrir selector para compartir').count(),0);
        assert.equal(downloads,1);
      }
      await pulsa(boton('Cancelar'));
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(3,'text/plain','../otra.txt')))));
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(3,'text/plain','otro\u202etxt.exe')))));
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(3,'text/plain','otra.txt',4*1024*1024+1)))));

      // Cancelling or switching sessions while the local worker prepares a file
      // must drop a late positive reply and keep the next offer unmaterialized.
      await p.evaluate(()=>{window.interrumpir=true;window.panel.ofrecer(oferta(4));});
      await pulsa(boton('Descargar'));
      await p.waitForFunction(()=>typeof window.completarTarde==='function');
      await pulsa(boton('Cancelar'));
      await panel.waitFor({state:'hidden'});
      await p.evaluate(()=>{window.panel.ofrecer(oferta(5));window.completarTarde();});
      await boton('Descargar').waitFor();
      assert.equal(await boton('Guardar archivo').count(),0);
      assert.equal(await p.evaluate(()=>acciones.abortos),1);
      assert.equal(downloads,1);
      // A verified result received after backgrounding must not expose ready
      // actions. Offer admission while hidden must not fetch either.
      await pulsa(boton('Descargar'));
      await p.waitForFunction(()=>typeof window.completarTarde==='function');
      await p.evaluate(()=>{
        window.visibilidad='hidden';
        Object.defineProperty(document,'visibilityState',{configurable:true,get:()=>window.visibilidad});
        document.dispatchEvent(new Event('visibilitychange'));
      });
      await panel.waitFor({state:'hidden'});
      const antesOculto=await p.evaluate(()=>acciones.retirar);
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(6)))));
      assert.equal(await p.evaluate(()=>acciones.retirar),antesOculto+1);
      await p.evaluate(()=>{
        window.completarTarde(); window.visibilidad='visible';
        document.dispatchEvent(new Event('visibilitychange'));
      });
      await panel.waitFor({state:'hidden'});
      assert.equal(await p.evaluate(()=>acciones.abortos),2);
      assert.equal(downloads,1);

      // Hide also drops an already materialized Blob.
      await p.evaluate(()=>{window.interrumpir=false;window.panel.ofrecer(oferta(7));});
      await pulsa(boton('Descargar'));
      await boton('Guardar archivo').waitFor();
      await p.evaluate(()=>{
        window.visibilidad='hidden'; document.dispatchEvent(new Event('visibilitychange'));
        window.visibilidad='visible'; document.dispatchEvent(new Event('visibilitychange'));
      });
      await panel.waitFor({state:'hidden'});
      assert.equal(downloads,1);

      // A duplicate must not keep an old offer alive. Late completion and
      // requests issued after the deadline cannot start a browser action.
      await p.clock.install();
      await p.evaluate(()=>{window.interrumpir=true;window.panel.ofrecer(oferta(8));});
      await pulsa(boton('Descargar'));
      await p.waitForFunction(()=>typeof window.completarTarde==='function');
      const antesCaducidad=await p.evaluate(()=>acciones.retirar);
      await p.clock.fastForward(20_000);
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(8)))));
      await p.clock.fastForward(10_001);
      await panel.waitFor({state:'hidden'});
      assert.equal(await p.evaluate(()=>acciones.retirar),antesCaducidad+1);
      await p.evaluate(()=>window.completarTarde());
      await panel.waitFor({state:'hidden'});
      assert.equal(downloads,1);
      assert.equal(await p.evaluate(()=>acciones.abortos),3);
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(8)))));

      // A malformed result revokes once; rematerialization is not retries.
      await p.evaluate(()=>{window.interrumpir=false;window.panel.ofrecer(oferta(9,'text/plain','nota.txt',12));});
      const antesRechazo=await p.evaluate(()=>acciones.retirar);
      await pulsa(boton('Descargar'));
      await panel.getByRole('status').getByText(/Vuelve a compartirlo desde Android/).waitFor();
      assert.equal(await p.evaluate(()=>acciones.retirar),antesRechazo+1);
      assert.equal(await boton('Descargar').count(),0);
      assert.equal(await boton('Guardar archivo').count(),0);
      assert.equal(downloads,1);
      await p.evaluate(()=>window.panel.desmontar());
      assert.equal(await p.evaluate(()=>acciones.revocaciones),1);
      assert.equal(external,0);
      assert.deepEqual(errors,[]);
      await ctx.close();
      console.log('APKC_PANEL_ARCHIVO_COMPARTIDO_OK',touch?'táctil':'escritorio');
    }
  } finally {await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
