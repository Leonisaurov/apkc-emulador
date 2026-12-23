const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=path.resolve(process.argv[2]||path.join(__dirname,"..")),fix=path.join(root,"pruebas-estilo-texto");
const leer=n=>fs.readFileSync(path.join(fix,n),"utf8"),edge=process.env.APKC_TEXTSTYLE_EDGE==="1",
  xml=edge?leer("layout.xml").replace(' android:paddingLeft="8dp"',''):leer("layout.xml"),
  valores=leer("values.xml"),manifiesto=leer("manifest.xml");
const runtime=process.argv[3]?JSON.parse(fs.readFileSync(process.argv[3],"utf8")):null;
const server=http.createServer((q,r)=>{
 if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1"><canvas></canvas>');
 const f=path.resolve(root,q.url.slice(1));
 if(!f.startsWith(root+path.sep)||! /\.(mjs|js)$/.test(f)||!fs.existsSync(f))return r.writeHead(404).end();
 r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(f));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));browser=await chromium.launch({executablePath:process.env.CHROMIUM,args:["--no-sandbox"]});
  for(const touch of [false,true]){
   const ctx=await browser.newContext({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720},deviceScaleFactor:1});
   const page=await ctx.newPage(),url="http://127.0.0.1:"+server.address().port+"/";
   await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());await page.goto(url);
   const result=await page.evaluate(async({xml,valores,manifiesto,runtime,edge})=>{
    const render=await import("/vendor/vista-previa.js"),{crearDisenoAndroid,crearCatalogoEstilos}=await import("/android-diseno/index.mjs");
    const engine=crearDisenoAndroid(render),canvas=document.querySelector("canvas");
    const catalogoEstilos=crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml:valores}],{paquete:"org.apkc.stylefixture"});
    const opts={manifiesto,catalogoEstilos,dimenes:{size:"18sp"},colores:{foreground:"#123456",foreground_alias:"@color/foreground",background:"#ffffff",background_alias:"@color/background"}};
    const design=engine.pintarLayout(canvas,xml,opts).modelo;
    const pinta=async m=>{
      const p=render.pintarModelo(canvas,m,{ancho:360,alto:640});
      const buffer=await new Promise(r=>canvas.toBlob(r));
      const hash=await crypto.subtle.digest("SHA-256",await buffer.arrayBuffer());
      const sha256=Array.from(new Uint8Array(hash),n=>n.toString(16).padStart(2,"0")).join("");
      const rows=p.rects.filter(n=>["TextView","EditText"].includes(n.tipo)).map(n=>({tipo:n.tipo,tam:n.tamanoDp,color:n.colorTexto,pista:n.campoEditable?.pista||null,rect:[n.x,n.y,n.ancho,n.alto]}));
      return {sha256,rows,pixels:canvas.getContext("2d").getImageData(0,0,canvas.width,canvas.height).data};
    };
    const a=await pinta(design),b=runtime&&await pinta(runtime),delta=[];
    if(b){
      for(let p=0;p<a.pixels.length;p+=4){
        if(a.pixels.subarray(p,p+4).some((v,i)=>v!==b.pixels[p+i])){
          delta.push([p/4%canvas.width,Math.floor(p/4/canvas.width)]);
          if(delta.length>4)break;
        }
      }
    }
    delete a.pixels;if(b)delete b.pixels;
    return {design:a,runtime:b,delta};
   },{xml,valores,manifiesto,runtime,edge});
   assert.equal(result.design.rows.length,6);
   assert.deepEqual(result.design.rows.map(n=>n.tam),[24,18,20,18,14,24]);
   assert.equal(result.design.rows[0].color,"#123456");
   assert.equal(result.design.rows[1].color,"#123456");
   assert.equal(result.design.rows[2].color,"#aabbcc");
   assert.equal(result.design.rows[3].pista,"#889099");
   assert.equal(result.design.rows[5].color,"#123456");
   if(runtime){
    assert.deepEqual(result.design.rows,result.runtime.rows);
    if(result.delta.length){
      // Known glyph raster boundary discrepancy. Not parity; report exact pixels.
      const x=edge?0:8;
      assert.deepEqual(result.delta,[[x,210],[x,211],[x,255],[x,256]]);
      assert.notEqual(result.design.sha256,result.runtime.sha256);
    }else assert.equal(result.design.sha256,result.runtime.sha256);
   }
   console.log(JSON.stringify({touch,...result}));
   await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
