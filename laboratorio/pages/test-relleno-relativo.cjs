// Same XML fixture compiled to AXML by Go. No physical Android claim.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=process.argv[2]||path.join(__dirname,"..");
const model=process.argv[3]?JSON.parse(fs.readFileSync(process.argv[3],"utf8")):null;
const legacy=process.argv[4]?JSON.parse(fs.readFileSync(process.argv[4],"utf8")):null;
const xml=fs.readFileSync(path.join(__dirname,"../../previewrellenorelativo_test.go"),"utf8").match(/const fixtureRellenoRelativoXML = `([\s\S]*?)`/)[1];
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
    const canvas=document.querySelector("canvas");
    const paint=m=>{
      const out=pintarModelo(canvas,m,{ancho:360,alto:640});
      const root=out.rects.find(x=>x.tipo==="LinearLayout");
      const boxes=out.rects.filter(r=>r.tipo==="TextView"&&r.texto==="Label").map(r=>{
        const data=canvas.getContext("2d").getImageData(r.x,r.y,r.ancho,r.alto).data;
        let izq=r.ancho,der=-1;
        for(let y=0;y<r.alto;y++)for(let x=0;x<r.ancho;x++){
          const q=(y*r.ancho+x)*4;if(data[q]<90&&data[q+1]<90&&data[q+2]<90){izq=Math.min(izq,x);der=Math.max(der,x);}
        }
        return {rect:[r.x,r.y,r.ancho,r.alto],padding:r.relleno,izq,der};
      });
      return {root:root.relleno,boxes};
    };
    return {design:paint(modeloDeLayout(xml,{soporteRTL:true}).modelo),compat:paint(modeloDeLayout(xml,{soporteRTL:false}).modelo),runtime:model&&paint(model),legacy:legacy&&paint(legacy)};
   },{xml,model,legacy});
   console.log(JSON.stringify({touch,...result}));
   const array=x=>x.boxes.map(r=>[r.padding.izq,r.padding.der,r.padding.arr,r.padding.aba]);
   if(process.env.APKC_BASELINE==="1"){
     assert.equal(result.design.root.izq,7);assert.equal(result.design.root.der,9);
     assert.deepEqual(result.design,result.compat);
     assert.deepEqual(array(result.design).slice(0,2),[[4,8,0,0],[4,8,0,0]]);
   }else{
     assert.deepEqual(result.design.root,{izq:10,der:30,arr:2,aba:0});
     assert.deepEqual(result.compat.root,{izq:7,der:9,arr:2,aba:0});
     assert.deepEqual(array(result.design),[[6,20,0,0],[20,6,0,0],[5,0,0,0],[15,8,0,0],[6,25,12,12],[0,21,9,9],[4,8,0,0],[4,8,0,0],[3,11,7,9]]);
     assert.deepEqual(array(result.compat),[[4,8,0,0],[4,8,0,0],[5,9,0,0],[0,8,0,0],[12,12,12,12],[14,14,9,9],[4,8,0,0],[4,8,0,0],[11,3,7,9]]);
     for(const [r,x] of [[result.design,10],[result.compat,7]]){
       assert.deepEqual(r.boxes.map(b=>b.rect),Array.from({length:9},(_,i)=>[x,2+i*64,240,64]));
       assert.ok(r.boxes.every(b=>Math.abs(b.izq-b.padding.izq-1)<=2));
     }
     if(model)assert.deepEqual(result.runtime,result.design);
     if(legacy)assert.deepEqual(result.legacy,result.compat);
   }
   await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
