// Same XML fixture as the Go AXML test; actual compiled model optional for
// local test-only runs, required when comparing XML and authentic Go model.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=process.argv[2]||path.join(__dirname,"..");
const model=process.argv[3]?JSON.parse(fs.readFileSync(process.argv[3],"utf8")):null;
const legacy=process.argv[4]?JSON.parse(fs.readFileSync(process.argv[4],"utf8")):null;
const xml=fs.readFileSync(path.join(__dirname,"../../previewdirecciontexto_test.go"),"utf8").match(/const fixtureDireccionXML = `([\s\S]*?)`/)[1];
const assets={"/vista-previa.js":"vendor/vista-previa.js","/lienzo.js":"vendor/lienzo.js","/vista-xml.mjs":"android-diseno/vista-xml.mjs"};
const server=http.createServer((q,r)=>{
 if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1"><style>body{margin:0}canvas{display:block;width:360px;height:640px}</style><canvas></canvas>');
 if(!Object.hasOwn(assets,q.url))return r.writeHead(404).end();
 r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(root,assets[q.url])));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined});
  for(const touch of [false,true]){
   const ctx=await browser.newContext({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720},deviceScaleFactor:1});
   const page=await ctx.newPage();await page.goto("http://127.0.0.1:"+server.address().port);
   const result=await page.evaluate(async({xml,model,legacy})=>{
    const {pintarModelo}=await import("/vista-previa.js"),{modeloDeLayout}=await import("/vista-xml.mjs");
    const design=modeloDeLayout(xml,{soporteRTL:true});if(!design.ok)throw Error(design.error);
    const canvas=document.querySelector("canvas");
    const paint=m=>{
      const out=pintarModelo(canvas,m,{ancho:360,alto:640});
      return out.rects.filter(r=>r.tipo==="TextView"&&r.texto==="Label").map(r=>{
        const data=canvas.getContext("2d").getImageData(r.x,r.y,r.ancho,r.alto).data;
        let izq=r.ancho,der=-1;
        for(let y=0;y<r.alto;y++)for(let x=0;x<r.ancho;x++){
          const q=(y*r.ancho+x)*4;
          if(data[q]<90&&data[q+1]<90&&data[q+2]<90){izq=Math.min(izq,x);der=Math.max(der,x);}
        }
        return {rect:[r.x,r.y,r.ancho,r.alto],izq,der,alineacion:r.alineacionHorizontal||null,direccion:r.direccionTexto||null};
      });
    };
    return {design:paint(design.modelo),runtime:model&&paint(model),legacy:legacy&&paint(legacy)};
   },{xml,model,legacy});
   console.log(JSON.stringify({touch,...result}));
   assert.deepEqual(result.design.map(r=>r.rect),Array.from({length:9},(_,i)=>[0,i*64,240,64]));
   if(process.env.APKC_BASELINE==="1"){
     for(const r of result.design)assert.ok(r.izq<20&&r.der<60);
   }else{
     const expected=["right","left","left","left","right",null,null,"right",null];
     assert.deepEqual(result.design.map(r=>r.alineacion),expected);
     assert.deepEqual(result.design.map(r=>r.direccion),[null,null,null,"ltr","rtl",null,null,"ltr",null]);
     for(const [i,r] of result.design.entries()){
       if(expected[i]==="right")assert.ok(Math.abs(r.der-211)<=2);
       else assert.ok(r.izq<20&&r.der<60);
     }
     if(model)assert.deepEqual(result.runtime,result.design);
     if(legacy){
       assert.equal(legacy.soporteRTL,false);
       assert.deepEqual(result.legacy.map(r=>r.rect),result.design.map(r=>r.rect));
       assert.ok(result.legacy.every(r=>r.izq<20&&r.der<60&&!r.direccion));
     }
   }
   await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
