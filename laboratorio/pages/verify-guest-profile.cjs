const assert=require("node:assert/strict");
const {createServer}=require("node:http");
const {readFile,realpath}=require("node:fs/promises");
const {resolve,sep,extname,basename}=require("node:path");
const {createHash}=require("node:crypto");
const {chromium}=require("playwright");
(async()=>{
 const [dist,fixture,invalid]=await Promise.all(process.argv.slice(2).map(p=>realpath(p)));
 const prefix="/apkc-emulador/",mime={".html":"text/html",".mjs":"text/javascript",".js":"text/javascript",".css":"text/css",".json":"application/json",".wasm":"application/wasm"};
 const server=createServer(async(req,res)=>{
   const path=new URL(req.url,"http://localhost").pathname,f=resolve(dist,path.slice(prefix.length)+(path.endsWith("/")?"index.html":""));
   if(!path.startsWith(prefix)||!f.startsWith(dist+sep))return res.writeHead(404).end();
   try{const bytes=await readFile(f);res.writeHead(200,{"Content-Type":mime[extname(f)]||"application/octet-stream","Cross-Origin-Opener-Policy":"same-origin","Cross-Origin-Embedder-Policy":"require-corp"}).end(bytes);}
   catch{res.writeHead(404).end();}
 });
 await new Promise(r=>server.listen(0,"127.0.0.1",r));
 let browser;
 try{
   browser=await chromium.launch({executablePath:process.env.CHROME});
   const movil=!!process.env.APKC_PRUEBA_TACTIL,ctx=await browser.newContext(movil?{viewport:{width:390,height:844},hasTouch:true,isMobile:true}:{viewport:{width:1040,height:844}});
   const url="http://127.0.0.1:"+server.address().port+prefix,externas=[];
   await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():(externas.push(r.request().url()),r.abort()));
   const page=await ctx.newPage(),errores=[];page.on("pageerror",e=>{errores.push(e.message);console.error(e.message)});page.on("console",m=>{if(m.type()==="error") console.error(m.text())});
   await page.addInitScript(()=>{
     window.ordenes=[];window.pintado=new Map();window.modelos=[];window.wirePerfil=[];window.workerIdPerfil=0;window.terminadosPerfil=[];window.retenerPreflight=false;
     const proto=CanvasRenderingContext2D.prototype,fill=proto.fillText,clear=proto.clearRect,post=Worker.prototype.postMessage;
     const pantalla=c=>c.getAttribute("aria-label")==="Pantalla Android compartida";
     proto.clearRect=function(...a){if(pantalla(this.canvas))pintado.clear();return clear.apply(this,a);};
     proto.fillText=function(text,x,y,...a){
       if(pantalla(this.canvas)){
         const t=this.getTransform(),m=this.measureText(String(text));
         if(this.textAlign==="left"||this.textAlign==="start")x+=m.width/2;
         y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
         pintado.set(String(text),[(t.a*x+t.c*y+t.e)/this.canvas.width,(t.b*x+t.d*y+t.f)/this.canvas.height]);
       }
       return fill.call(this,text,x,y,...a);
     };
     const terminar=Worker.prototype.terminate;
     Worker.prototype.terminate=function(){terminadosPerfil.push(this.wireId);return terminar.call(this);};
     Worker.prototype.postMessage=function(m,...a){
        if(!this.wireId)this.wireId=++workerIdPerfil;
        if(m?.argv)wirePerfil.push({worker:this.wireId,argv:m.argv});
        if(m?.argv?.includes("--sesion"))ordenes.push(m.argv);
        if(!this.obsPerfil){this.obsPerfil=true;this.addEventListener("message",({data})=>{
          for(const linea of String(data?.consola||"").split("\n"))try{
            const m=JSON.parse(linea);if(m.ejecucion&&m.raiz)modelos.push(m);
          }catch{}
        });}
        if(retenirPreflightGuard(m))return;
        return post.call(this,m,...a);
     };
     function retenirPreflightGuard(m){
       return window.retenerPreflight&&m?.argv?.includes("--variantes-pantalla")&&m.argv.at(-1)==="/entrada.apk";
     }
   });
   await page.goto(url+"android/");
   await page.waitForFunction(()=>crossOriginIsolated&&
     typeof document.querySelector("#apk")?.onchange==="function");
   for(const f of [fixture,invalid]){
     const digest=createHash("sha256").update(await readFile(f)).digest("hex");
     console.log("Importing",f);await page.locator("#apk").setInputFiles(f);
     await page.locator("#instaladas option[value='"+digest+"']").waitFor({state:"attached",timeout:60000});
     await page.waitForFunction(()=>document.querySelector("#vista-previa")?.getAttribute("aria-busy")==="false");
   }
   console.log("Opening shared");await page.goto(url+"android/?superficie=1");
   const panel=page.locator("#montaje-compartido"),canvas=panel.locator("canvas"),campo=panel.locator(".apkc-campo-editable-compartido");
   const press=loc=>movil?loc.tap():loc.click();
   const wait=text=>page.waitForFunction(text=>[...pintado.keys()].some(k=>k.toUpperCase()===text.toUpperCase()),text);
   const esperaMetrica=text=>page.waitForFunction(text=>{
      function busca(n){return n?.id==="id/metrics"?n.textoDinamico:(n?.hijos||[]).map(busca).find(Boolean);}
      return busca(modelos.at(-1)?.raiz)===text;
   },text).catch(async e=>{console.error("wanted",text,JSON.stringify(await page.evaluate(()=>[modelos.at(-1)?.configuracion,modelos.at(-1)?.raiz,[...pintado.entries()],wirePerfil.slice(-10)])),await panel.innerText());throw e;});
   const xy=(...args)=>page.waitForFunction(text=>[...pintado.entries()].find(([k])=>k.toUpperCase()===text.toUpperCase())?.[1],...args);
   async function tocar(text){
     await canvas.waitFor({state:"visible",timeout:60000});await canvas.scrollIntoViewIfNeeded();
     await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
     await wait(text);const b=await canvas.boundingBox();
     // The landscape frame can be letterboxed to <10 CSS px per button;
     // aim at the rendered hit rectangle center, not the text baseline.
     const p=await page.evaluate(async()=>{
       const c=document.querySelector("#montaje-compartido canvas"),v=await import("./vendor/vista-previa.js");
       const {ancho,alto}=c.__espacio,r=v.rectsEscalados(v.modeloConMinimos({...modelos.at(-1),decorSistema:false}),ancho,alto,null,0,0)
         .find(r=>r.id==="id/pulsar"&&r.oyente);
       return [(r.x+r.ancho/2)/ancho,(r.y+r.alto/2)/alto];
     });
     const x=b.x+b.width*p[0],y=b.y+b.height*p[1];
     if(movil)await page.touchscreen.tap(x,y);else await page.mouse.click(x,y);
   }
   async function fondo(){
     const b=await canvas.boundingBox(),x=b.x+b.width*.5,y=b.y+b.height*.8;
     if(movil)await page.touchscreen.tap(x,y);else await page.mouse.click(x,y);
   }
   async function abrir(f){
     await page.locator("#instaladas").selectOption(createHash("sha256").update(await readFile(f)).digest("hex"));
     await press(panel.getByRole("button",{name:"Abrir APK",exact:true}));
     await panel.getByText("Android en ejecución",{exact:true}).waitFor({timeout:60000});
   }
   async function cerrar(){
     await press(panel.getByRole("button",{name:"Cerrar Android",exact:true}));
     await panel.getByText("Android cerrado",{exact:true}).waitFor();
   }
   const detalles=panel.locator("details.apkc-perfil-invitado");
   async function mostrarPerfil(){if(!await detalles.evaluate(d=>d.open))await press(detalles.locator("summary"));}
   const medida=detalles.getByRole("combobox",{name:"Medida lógica Android",exact:true});
   const comprobar=detalles.getByRole("button",{name:"Comprobar perfil",exact:true});
   const confirmar=detalles.getByRole("button",{name:"Reiniciar APK con perfil",exact:true});
   const cancelar=detalles.getByRole("button",{name:"Cancelar perfil",exact:true});
   const guestSession=()=>page.locator("#vista-previa").getAttribute("data-sesion");
   const pulsa=async(text)=>{if(await detalles.evaluate(d=>d.open))await press(detalles.locator("summary"));await tocar(text);};
   console.log("Open valid");await abrir(fixture);console.log("Waiting BASE");await wait("BASE");await pulsa("PULSAR");await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:1");
   const primera=await guestSession();await mostrarPerfil();await medida.selectOption("960x600");console.log("Preflight valid");await press(comprobar);
   await confirmar.waitFor({timeout:60000});assert.equal(await guestSession(),primera);
   const wire=await page.evaluate(()=>wirePerfil);
   const preflight=wire.find(o=>o.argv.includes("--variantes-pantalla")&&o.argv.at(-1)==="/entrada.apk");
   assert(preflight&&preflight.argv.includes("--sin-ejecutar")&&!preflight.argv.includes("--rom")&&!preflight.argv.includes("--permiso"));
   assert(!wire.some(o=>o.worker===preflight.worker&&o.argv.includes("--sesion")));
   await press(cancelar);assert.equal(await confirmar.isVisible(),false);assert.equal(await guestSession(),primera);
   await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:1");
   async function sinTemporales(){
     await page.waitForFunction(async()=>{
       const raiz=await navigator.storage.getDirectory(),b=await raiz.getDirectoryHandle("apkc-perfil-preflight");
       for await(const _ of b.entries())return false;return true;
     });
   }
   await sinTemporales();
   // Cancel in flight after the disposable Worker has mounted exact bytes.
   const prev=await page.evaluate(()=>wirePerfil.length);
   await page.evaluate(()=>{retenerPreflight=true;});await press(comprobar);
   const cancelado=await page.waitForFunction(prev=>wirePerfil.slice(prev).find(o=>o.argv.includes("--variantes-pantalla")&&o.argv.at(-1)==="/entrada.apk")?.worker,prev);
   const idCancelado=await cancelado.jsonValue();
   await press(cancelar);await sinTemporales();
   await page.waitForFunction(id=>terminadosPerfil.includes(id),idCancelado);
   assert.equal(await guestSession(),primera);await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:1");
   // Teardown a real independent control while another guest remains open.
   const hashValido=createHash("sha256").update(await readFile(fixture)).digest("hex");
   await page.evaluate(async hash=>{
     const {montarPerfilInvitado}=await import("./perfil-invitado.mjs");
     const {preflightPerfilInvitado}=await import("./preflight-perfil-invitado.mjs");
     const {abrirInstalada}=await import("./instaladas.mjs");
     const bytes=new Uint8Array(await(await abrirInstalada(hash)).arrayBuffer());
     const mount=document.createElement("div");mount.id="test-perfil-dispose";document.body.append(mount);
     const aborto=new AbortController();
     const ctl=montarPerfilInvitado(mount,{signal:aborto.signal,puede:()=>true,
       comprobar:(perfil,signal)=>preflightPerfilInvitado(bytes,perfil,"com.hola.medida",signal),
       confirmar:()=>{throw Error("No se debe confirmar");}});
     window.disponerPerfil=async()=>{aborto.abort();await ctl.dispose();mount.remove();};
   },hashValido);
   const extra=page.locator("#test-perfil-dispose");
   await press(extra.locator("summary"));await extra.getByRole("combobox").selectOption("960x600");
   const prev2=await page.evaluate(()=>wirePerfil.length);
   await press(extra.getByRole("button",{name:"Comprobar perfil"}));
   const desmontado=await page.waitForFunction(prev=>wirePerfil.slice(prev).find(o=>o.argv.includes("--variantes-pantalla")&&o.argv.at(-1)==="/entrada.apk")?.worker,prev2);
   const idDesmontado=await desmontado.jsonValue();
   await page.evaluate(()=>disponerPerfil());await sinTemporales();
   await page.waitForFunction(id=>terminadosPerfil.includes(id),idDesmontado);
   assert.equal(await guestSession(),primera);await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:1");
   await page.evaluate(()=>{retenerPreflight=false;});
   await press(comprobar);await confirmar.waitFor({timeout:60000});assert.equal(await guestSession(),primera);
   await pulsa("PULSAR");await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:2");
   await mostrarPerfil();await press(confirmar);await detalles.getByText("Comprobación obsoleta; la sesión no cambió.",{exact:true}).waitFor();
   assert.equal(await guestSession(),primera);
   await press(comprobar);await confirmar.waitFor({timeout:60000});
   // A different library selection must not redirect the restart.
   await page.locator("#instaladas").selectOption(createHash("sha256").update(await readFile(invalid)).digest("hex"));
   await press(confirmar);await detalles.getByText("Perfil invitado aplicado.",{exact:true}).waitFor({timeout:60000});await esperaMetrica("SW_LAND/SW_LAND:960x600:600:2:160:960x600:960x600:35:0");
   assert.notEqual(await guestSession(),primera);
   await pulsa("PULSAR");await esperaMetrica("SW_LAND/SW_LAND:960x600:600:2:160:960x600:960x600:35:1");
   await mostrarPerfil();await medida.selectOption("");await press(comprobar);await confirmar.waitFor({timeout:60000});
   await press(confirmar);await detalles.getByText("Perfil invitado aplicado.",{exact:true}).waitFor({timeout:60000});await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:0");
   const idioma=panel.locator('select[aria-label="Idioma de la app"]'),ajustes=panel.locator(".apkc-selector-marco-compacto summary");
   async function elegirIdioma(valor){
     if(!await idioma.isVisible())await press(ajustes);
     await idioma.selectOption(valor);
   }
   await elegirIdioma("es");await press(panel.getByRole("button",{name:"Reiniciar Android",exact:true}));
   await page.waitForFunction(()=>modelos.at(-1)?.configuracion?.locale==="es");
   await panel.getByText("Android en ejecución",{exact:true}).waitFor();
   await mostrarPerfil();await medida.selectOption("600x960");assert(await comprobar.isDisabled());
   await elegirIdioma("");await press(panel.getByRole("button",{name:"Reiniciar Android",exact:true}));
   await page.waitForFunction(()=>modelos.at(-1)?.configuracion?.locale==="default");
   await panel.getByText("Android en ejecución",{exact:true}).waitFor();
   await cerrar();await abrir(invalid);await wait("BASE");await pulsa("PULSAR");await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:1");
   const segunda=await guestSession();await mostrarPerfil();await medida.selectOption("600x960");await press(comprobar);
   await detalles.getByText(/Perfil rechazado; la sesión no cambió/).waitFor({timeout:60000});
   assert.equal(await guestSession(),segunda);assert.equal(await confirmar.isVisible(),false);await sinTemporales();
   await esperaMetrica("BASE/BASE:360x640:360:1:160:360x640:360x640:35:1");
   await cerrar();assert.deepEqual(errores,[]);assert.deepEqual(externas,[]);
   console.log("Guest profile: static preflight, cancel/stale/reject preserve session, same APK restart and revert; touch="+movil);
 }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
