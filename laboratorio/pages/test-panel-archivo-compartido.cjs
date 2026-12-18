const assert = require('node:assert/strict');
const fs = require('node:fs');
const {createHash} = require('node:crypto');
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
  if(['/'+moduleName,'/archivo-compartido.mjs'].includes(file)) return res.writeHead(200,{'Content-Type':'text/javascript'}).end(fs.readFileSync(path.join(assets,file.slice(1))));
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
      assert(!(await p.evaluate(()=>window.panel.ofrecer(oferta(3,'text/plain','otra.txt',16*1024*1024+1)))));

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
      // Bounded 16 MiB transport through a real transferable Worker, trusted
      // download clicks, and a Node SHA oracle independent of the browser.
      const grande = 16*1024*1024, bloque = 256*1024;
      const original = createHash('sha256');
      for (let i=0;i<grande/bloque;i++) original.update(Buffer.alloc(bloque,i));
      const huella = original.digest('hex');
      const cdp = await ctx.newCDPSession(p);
      const usage = async () => (await cdp.send('Runtime.getHeapUsage')).backingStorageSize;
      await cdp.send('HeapProfiler.collectGarbage');
      const base = await usage();
      await p.evaluate(async ({grande,bloque,huella})=>{
        const {materializarArchivoCompartido}=await import('/archivo-compartido.mjs');
        const {montarPanelArchivoCompartido}=await import('/panel-archivo-compartido.mjs');
        const fuente=`onmessage=({data:m})=>{
          const datos=new Uint8Array(${bloque}).fill(m.offset/${bloque}).buffer;
          postMessage({tipo:'share-bloque',idArchivo:m.idArchivo,selloArchivo:m.selloArchivo,
            offset:m.offset,fin:m.offset+datos.byteLength===${grande},datos,
            ...(!m.offset?{sha256:'${huella}'}:{})},[datos]);
        }`;
        const url=URL.createObjectURL(new Blob([fuente],{type:'text/javascript'}));
        const worker=new Worker(url);
        URL.revokeObjectURL(url);
        window.pedidosGrandes=0;
        window.disponerGrande=()=>worker.terminate();
        window.panelGrande=montarPanelArchivoCompartido(document.querySelector("main"),{
          materializar:(o,{signal})=>materializarArchivoCompartido(o,{signal,pedir:m=>{
            if (m.offset!==window.pedidosGrandes++*bloque) throw Error('out of sequence');
            return new Promise(resolve=>{
              worker.addEventListener('message',e=>resolve(e.data),{once:true});
              worker.postMessage(m);
            });
          }}),
        });
        window.panelGrande.ofrecer({...window.oferta(10,'text/html','archivo-grande.html',grande),
          sesion:'sesion-prueba',selloArchivo:crypto.randomUUID(),sha256:undefined});
      },{grande,bloque,huella});
      await panel.waitFor({state:'visible'});
      assert.equal(await p.evaluate(()=>window.pedidosGrandes),0);
      assert.match(await panel.innerText(),/Verifícalo antes de abrirlo o instalarlo/);
      let peak = base;
      const start = Date.now();
      await pulsa(boton('Descargar'));
      const guardar = boton('Guardar archivo');
      for (let i=0;i<100;i++) {
        peak = Math.max(peak,await usage());
        if (await guardar.isVisible()) break;
        await new Promise(r=>setTimeout(r,10));
      }
      await guardar.waitFor();
      assert.equal(await p.evaluate(()=>window.pedidosGrandes),grande/bloque);
      assert.equal(downloads,1);
      const descarga = await Promise.all([p.waitForEvent('download'),pulsa(guardar)]).then(a=>a[0]);
      assert.equal(descarga.suggestedFilename(),'archivo-grande.html');
      const datos = fs.readFileSync(await descarga.path());
      assert.equal(datos.length,grande);
      assert.equal(createHash('sha256').update(datos).digest('hex'),huella);
      assert.equal(await p.evaluate(()=>window.acciones.compartir.length),touch?0:1);
      assert.equal(external,0);
      console.log('APKC_SHARE_CHROMIUM_MAX',{touch,chunks:grande/bloque,bytes:grande,
        ms:Date.now()-start,mainIsolateBackingStorageDelta:peak-base});
      await p.evaluate(()=>{window.panelGrande.desmontar();window.disponerGrande();});
      await ctx.close();
      console.log('APKC_PANEL_ARCHIVO_COMPARTIDO_OK',touch?'táctil':'escritorio');
    }
  } finally {await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
