const assert=require("node:assert/strict");
const {createServer}=require("node:http");
const {readFile,realpath}=require("node:fs/promises");
const {resolve,sep,extname,basename}=require("node:path");
const {createHash}=require("node:crypto");
const {chromium}=require("playwright");
(async()=>{
 const [dist,dialog,edit]=await Promise.all(process.argv.slice(2).map(p=>realpath(p)));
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
     window.ordenes=[];window.pintado=new Map();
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
     Worker.prototype.postMessage=function(m,...a){
        if(m?.argv?.includes("--sesion"))ordenes.push(m.argv);
        return post.call(this,m,...a);
     };
   });
   await page.goto(url+"android/");
   await page.waitForFunction(()=>crossOriginIsolated&&
     typeof document.querySelector("#apk")?.onchange==="function");
   for(const f of [dialog,edit]){
     const digest=createHash("sha256").update(await readFile(f)).digest("hex");
     await page.locator("#apk").setInputFiles(f);
     await page.locator("#instaladas option[value='"+digest+"']").waitFor({state:"attached",timeout:60000});
     await page.waitForFunction(()=>document.querySelector("#vista-previa")?.getAttribute("aria-busy")==="false");
   }
   await page.goto(url+"android/?superficie=1");
   const panel=page.locator("#montaje-compartido"),canvas=panel.locator("canvas"),campo=panel.locator(".apkc-campo-editable-compartido");
   const press=loc=>movil?loc.tap():loc.click();
   const wait=text=>page.waitForFunction(text=>[...pintado.keys()].some(k=>k.toUpperCase()===text.toUpperCase()),text);
   const xy=(...args)=>page.waitForFunction(text=>[...pintado.entries()].find(([k])=>k.toUpperCase()===text.toUpperCase())?.[1],...args);
   async function tocar(text){
     const p=await(await xy(text)).jsonValue(),b=await canvas.boundingBox(),x=b.x+b.width*p[0],y=b.y+b.height*p[1];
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
   await abrir(dialog);
   await wait("PULSAR");await tocar("PULSAR");await wait("Confirmar");await fondo();await wait("FUERA");
   await tocar("PULSAR");await wait("Confirmar");await fondo();await tocar("PULSAR");
   assert(await page.evaluate(()=>pintado.has("Confirmar")));
   await tocar("Aceptar");await wait("POSITIVO");await tocar("PULSAR");await wait("Confirmar");await tocar("Cancelar");await wait("NEGATIVO");
   const dialogs=await page.evaluate(()=>ordenes.flatMap(a=>{const i=a.indexOf("--pulsar");return i>=0?[a[i+1]]:[];}));
   assert.deepEqual(dialogs.filter(v=>v.startsWith("dialogo/")).map(v=>v.replace(/afuera-\d+/,"afuera")),["dialogo/afuera","dialogo/positivo","dialogo/negativo"]);
   assert.equal(dialogs.filter(v=>!v.startsWith("dialogo/")).length,3);
   await cerrar();await abrir(edit);
   await wait("Edit here");await tocar("Edit here");
   await page.waitForFunction(()=>document.activeElement?.classList.contains("apkc-campo-editable-compartido"));
   assert.equal(await campo.inputValue(),"Edit here");
   await page.keyboard.press("End");await page.keyboard.insertText("Z");await page.keyboard.press("Enter");
   await page.waitForFunction(()=>ordenes.some(a=>a.includes("--escribir")));
   await page.waitForFunction(()=>document.querySelector(".apkc-campo-editable-compartido")?.readOnly===false);
   assert.equal(await campo.inputValue(),"Edit hereZ");assert(await campo.isVisible());
   await page.keyboard.insertText("Q");await tocar("SEARCH");await wait("RECEIVED Edit hereZQ");
   assert.equal(await campo.isVisible(),false);
   const writes=await page.evaluate(()=>ordenes.flatMap(a=>{const i=a.indexOf("--escribir");return i>=0?[a[i+1]]:[];}));
   assert.equal(writes.length,2);assert(writes[0].endsWith("/Edit hereZ"));assert(writes[1].endsWith("/Edit hereZQ"));
   await cerrar();assert.deepEqual(errores,[]);assert.deepEqual(externas,[]);
   console.log("Standalone shared dialog and EditText passed, touch="+movil);
 }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
