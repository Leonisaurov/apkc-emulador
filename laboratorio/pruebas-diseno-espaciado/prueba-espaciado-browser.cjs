const assert=require("node:assert/strict");
const {createServer}=require("node:http");
const {readFile}=require("node:fs/promises");
const {resolve,extname,sep}=require("node:path");
const {chromium}=require("playwright");
(async()=>{
 const base=resolve(__dirname,".."),ref=JSON.parse(await readFile(process.argv[2],"utf8"));
 const xml=await readFile(resolve(__dirname,process.argv[3]||"espaciado.xml"),"utf8");
 const mimes={".mjs":"text/javascript",".js":"text/javascript"};
 const s=createServer(async(req,res)=>{
  const ruta=new URL(req.url,"http://127.0.0.1").pathname;
  if(ruta==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end("<!doctype html><meta name=viewport content='width=device-width,initial-scale=1'><canvas id=diseno style='width:360px;height:640px'></canvas><canvas id=real style='width:360px;height:640px'></canvas>");
  const f=resolve(base,ruta.slice(1));if(!f.startsWith(base+sep))return res.writeHead(404).end();
  try{const b=await readFile(f);res.writeHead(200,{"Content-Type":mimes[extname(f)]||"application/octet-stream"}).end(b);}
  catch{res.writeHead(404).end();}
 });
 await new Promise(r=>s.listen(0,"127.0.0.1",r));
 let browser;
 try{
  browser=await chromium.launch({executablePath:process.env.CHROME});
  const ctx=await browser.newContext(process.env.APKC_PRUEBA_TACTIL?{viewport:{width:390,height:720},isMobile:true,hasTouch:true}:{viewport:{width:1000,height:760}});
  const url="http://127.0.0.1:"+s.address().port+"/";
  await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());
  const p=await ctx.newPage();await p.goto(url);
  const salida=await p.evaluate(async({xml,ref})=>{
   const render=await import("/vendor/vista-previa.js");
   const {crearDisenoAndroid}=await import("/android-diseno/index.mjs");
   const engine=crearDisenoAndroid(render);
   // Igualamos el contrato de medida del modelo Go (sin métrica tipográfica
   // del navegador), para aislar únicamente el espaciado y las cajas.
   const d=engine.pintarLayout(document.querySelector("#diseno"),xml,{medirHoja:undefined});
   const r=render.pintarModelo(document.querySelector("#real"),ref,{ancho:360,alto:640});
   if(!d.ok||!d.pintado||!r)throw Error("No se pintaron los dos modelos");
   function rects(n,p="raiz"){return [[p,n.rect],...(n.hijos||[]).flatMap((h,i)=>rects(h,p+"/"+i))];}
   const a=rects(d.modelo.raiz),b=rects(ref.raiz);
   const diferencias=a.filter(([p,v],i)=>p!==b[i][0]||["x","y","ancho","alto"].some(k=>v[k]!==b[i][1][k]));
   const ocultos=engine.nodosOcultos(d.modelo);
   const ocupacion=d.modelo.raiz.hijos[2]?.rect;
   const golpe=ocupacion&&engine.golpeEn(d.modelo,ocupacion.x+ocupacion.ancho/2,ocupacion.y+ocupacion.alto/2);
   const textos=panel=>panel.rects.map(v=>v.texto).filter(Boolean);
   return {diferencias,cajas:a,ocultos:ocultos.size,golpe:golpe?.ruta,pintadosNodos:[d.pintado.nodos,r.nodos],textos:[textos(d.pintado),textos(r)],pintados:[document.querySelector("#diseno").width,document.querySelector("#real").width],nodos:a.length};
  },{xml,ref});
  assert.equal(salida.pintados[0],salida.pintados[1]);assert.equal(salida.nodos,process.argv[3]==="peso-visibilidad.xml"?15:["minimos.xml","gravedad-marco.xml"].includes(process.argv[3])?10:8);
  if(process.argv[3]==="peso-visibilidad.xml"){
   assert.equal(salida.ocultos,7);assert.deepEqual(salida.golpe,[]);
   assert.deepEqual(salida.pintadosNodos,[8,8]);assert.deepEqual(salida.textos,[["Visible","Visible","Visible marco","Visible relativo"],["Visible","Visible","Visible marco","Visible relativo"]]);
  }
  if(process.argv[3]==="minimos.xml"){
   const cajas=Object.fromEntries(salida.cajas);
   assert.deepEqual(cajas["raiz/0"],{x:8,y:8,ancho:140,alto:90});
   assert.deepEqual(cajas["raiz/0/0"],{x:43,y:35,ancho:70,alto:36});
   assert.deepEqual(cajas["raiz/0/1"],{x:119,y:65,ancho:24,alto:28});
   assert.deepEqual(cajas["raiz/1/0"],{x:258,y:558,ancho:88,alto:68});
   assert.deepEqual(cajas["raiz/2"],{x:8,y:562,ancho:105,alto:70});
  }
  if(process.argv[3]==="gravedad-marco.xml"){
   // FrameLayout.layoutChildren (Android 35): right/bottom subtract only
   // that side; center uses the asymmetric difference of both margins.
   const cajas=Object.fromEntries(salida.cajas);
   const esperado=[
    [294,582,40,30],[144,313,50,20],[21,23,30,24],[301,24,36,18],
    [23,599,44,16],[17,20,20,22],[271,585,60,24],[122,277,110,80]
   ];
   esperado.forEach(([x,y,ancho,alto],i)=>assert.deepEqual(cajas["raiz/"+i],{x,y,ancho,alto}));
   assert.deepEqual(cajas["raiz/7/0"],{x:193,y:339,ancho:30,alto:10});
  }
  assert.deepEqual(salida.diferencias,[]);
  console.log(JSON.stringify(salida));
 }finally{await browser?.close();await new Promise(r=>s.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1});
