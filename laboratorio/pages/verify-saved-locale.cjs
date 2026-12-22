const assert=require("node:assert/strict");
const {createServer}=require("node:http");
const {readFile,realpath}=require("node:fs/promises");
const {resolve,sep,extname,basename}=require("node:path");
const {createHash}=require("node:crypto");
const {chromium}=require("playwright");
(async()=>{
 const [dist,fixture]=await Promise.all(process.argv.slice(2).map(p=>realpath(p)));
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
   for(const f of [fixture]){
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
   const locale=panel.locator('select[aria-label="Idioma de la app"]');
   const ajustes=panel.locator(".apkc-selector-marco-compacto summary");
   async function elegirLocale(valor){
     if(!await locale.isVisible())await press(ajustes);
     await locale.waitFor({state:"visible"});
     assert(await panel.getByRole("combobox",{name:"Idioma de la app",exact:true}).isVisible());
     await locale.selectOption(valor);
     await locale.waitFor({state:"hidden"});
   }
   await abrir(fixture);await wait("Hello!");
   assert.equal(await locale.inputValue(),"");assert.equal(await locale.isVisible(),false);
   const host=await page.evaluate(()=>[document.documentElement.lang,navigator.language]);
   await elegirLocale("es");assert(await page.evaluate(()=>pintado.has("Hello!")));
   await press(panel.getByRole("button",{name:"Reiniciar Android",exact:true}));await wait("Hola!");
   await tocar("PULSAR");await wait("Pulsos: 1");assert(await page.evaluate(()=>pintado.has("Hola!")));
   await elegirLocale("es-MX");assert(await page.evaluate(()=>pintado.has("Hola!")));
   await press(panel.getByRole("button",{name:"Reiniciar Android",exact:true}));await wait("Hola MX!");
   await tocar("PULSAR");await wait("Pulsos: 1");assert(await page.evaluate(()=>pintado.has("Hola MX!")));
   await elegirLocale("");await press(panel.getByRole("button",{name:"Reiniciar Android",exact:true}));await wait("Hello!");
   assert.deepEqual(await page.evaluate(()=>[document.documentElement.lang,navigator.language]),host);
   await cerrar();assert.deepEqual(errores,[]);assert.deepEqual(externas,[]);
   console.log("Saved locale: base/es/es-MX and callbacks on same bytes, touch="+movil);
 }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
