const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=path.resolve(process.argv[2]||path.join(__dirname,".."));
const model=process.argv[3]?JSON.parse(fs.readFileSync(process.argv[3],"utf8")):null;
const legacy=process.argv[4]?JSON.parse(fs.readFileSync(process.argv[4],"utf8")):null;
const xml=fs.readFileSync(path.join(__dirname,"../../previewfilartl_test.go"),"utf8").match(/const fixtureFilaRTLXML = `([\s\S]*?)`/)[1];
const server=http.createServer((q,r)=>{
 if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1"><style>body{margin:0}canvas{display:block;width:360px;height:640px}</style><canvas></canvas>');
 const f=path.resolve(root,q.url.slice(1));
 if(!f.startsWith(root+path.sep)||! /\.(mjs|js)$/.test(f)||!fs.existsSync(f))return r.writeHead(404).end();
 r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(f));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined});
  for(const touch of [false,true]){
   const ctx=await browser.newContext({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720},deviceScaleFactor:1});
   const page=await ctx.newPage(),url="http://127.0.0.1:"+server.address().port+"/";
   await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());
   await page.goto(url);
   const result=await page.evaluate(async({xml,model,legacy})=>{
    const render=await import("/vendor/vista-previa.js"),{crearDisenoAndroid}=await import("/android-diseno/index.mjs");
    const engine=crearDisenoAndroid(render),canvas=document.querySelector("canvas");
    const paint=m=>{
      const out=render.pintarModelo(canvas,m,{ancho:360,alto:640});
      const boxes=m.raiz.hijos.map((row,i)=>row.hijos.map((h,j)=>{
        const {x,y,ancho,alto}=h.rect;
        return {r:h.visibilidad==="gone"?null:[x,y,ancho,alto],text:h.texto,visibility:h.visibilidad||""};
      }));
      const painted=out.rects.filter(r=>r.tipo==="TextView").map(r=>({text:r.texto,rect:[r.x,r.y,r.ancho,r.alto]}));
      return {boxes,painted};
    };
    const design=(support)=>{
      const d=engine.pintarLayout(canvas,xml,{soporteRTL:support,medirHoja:undefined});
      const first=d.modelo.raiz.hijos[0].hijos[0].rect;
      const invisible=d.modelo.raiz.hijos[8].hijos[1].rect;
      return {...paint(d.modelo),hits:{first:engine.golpeEn(d.modelo,first.x+10,first.y+10)?.ruta,
        invisible:engine.golpeEn(d.modelo,invisible.x+10,invisible.y+10)?.ruta}};
    };
    return {design:design(true),compat:design(false),runtime:model&&paint(model),legacy:legacy&&paint(legacy)};
   },{xml,model,legacy});
   console.log(JSON.stringify({touch,...result}));
   const xs=m=>m.boxes.map(row=>row.map(b=>b.r?b.r[0]:-1));
   if(process.env.APKC_BASELINE==="1"){
     assert.deepEqual(xs(result.design)[0],[12,51,127]); // old geometry uses RTL margins, but no reversal/gravity
     assert.notDeepEqual(xs(result.design)[0],[260,191,143]);
   }else{
     const modern=[[260,191,143],[260,191,143],[136,67,19],[136,67,19],[260,191,143],[198,129,81],[12,51,121],[12,51,121],[260,191,143],[260,-1,215],[260,177,19]];
     const compat=[[12,51,121],[12,51,121],[136,175,245],[12,51,121],[136,175,245],[74,113,183],[12,51,121],[12,51,121],[12,51,121],[12,-1,49],[12,51,135]];
     for(const [r,expected,ref] of [[result.design,modern,result.runtime],[result.compat,compat,result.legacy]]){
       assert.deepEqual(xs(r),expected);
       assert.deepEqual(r.boxes.map(row=>row.map(b=>b.text)),Array.from({length:11},(_,i)=>["A","B","C"].map(x=>x+i)));
       assert.deepEqual(r.boxes[10].map(b=>b.r[2]),[30,74,150]);
       assert.ok(!r.painted.some(b=>["B8","B9"].includes(b.text)));
       assert.deepEqual(r.hits.first,[0,0]);assert.notDeepEqual(r.hits.invisible,[8,1]);
       if(ref)assert.deepEqual({boxes:r.boxes,painted:r.painted},ref);
     }
   }
   await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
