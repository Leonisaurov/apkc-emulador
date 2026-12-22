const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=path.resolve(process.argv[2]||path.join(__dirname,".."));
const fix=path.join(__dirname,"../pruebas-layoutparams");
const leer=n=>fs.readFileSync(path.join(fix,n),"utf8"),xml=leer("layout.xml"),valores=leer("values.xml"),manifiesto=leer("manifest.xml");
const ref=process.argv[3]?JSON.parse(fs.readFileSync(process.argv[3],"utf8")):null;
const temaRef=process.argv[4]?JSON.parse(fs.readFileSync(process.argv[4],"utf8")):null,temaXml=leer("layout-theme.xml");
const server=http.createServer((q,r)=>{
 if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1"><style>body{margin:0}canvas{display:block;width:360px;height:640px}</style><canvas></canvas>');
 const f=path.resolve(root,q.url.slice(1));
 if(!f.startsWith(root+path.sep)||! /\.(mjs|js)$/.test(f)||!fs.existsSync(f))return r.writeHead(404).end();
 r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(f));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));browser=await chromium.launch({executablePath:process.env.CHROMIUM});
  for(const touch of [false,true]){
    const ctx=await browser.newContext({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720},deviceScaleFactor:1});
    const page=await ctx.newPage(),url="http://127.0.0.1:"+server.address().port+"/";
    await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());await page.goto(url);
    const result=await page.evaluate(async({xml,valores,manifiesto,ref,temaRef,temaXml})=>{
      const render=await import("/vendor/vista-previa.js"),{crearDisenoAndroid,crearCatalogoEstilos}=await import("/android-diseno/index.mjs");
      const engine=crearDisenoAndroid(render),canvas=document.querySelector("canvas");
      const catalogoEstilos=crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml:valores}],{paquete:"org.apkc.stylefixture"});
      const d=engine.pintarLayout(canvas,xml,{manifiesto,catalogoEstilos,dimenes:{ancho:"70dp"},medirHoja:undefined});
      function pinta(m){
        const p=render.pintarModelo(canvas,m,{ancho:360,alto:640});
        const cajas=m.raiz.hijos.map(row=>row.hijos.map(n=>({texto:n.texto,rect:[n.rect.x,n.rect.y,n.rect.ancho,n.rect.alto],ancho:n.ancho,alto:n.alto,peso:n.peso||0})));
        const pintados=p.rects.filter(r=>r.tipo==="TextView").map(r=>({texto:r.texto,rect:[r.x,r.y,r.ancho,r.alto]}));
        return {cajas,pintados};
      }
      const design=pinta(d.modelo);
      const target=d.modelo.raiz.hijos[1].hijos[0].rect;
      const tema=engine.pintarLayout(canvas,temaXml,{manifiesto,catalogoEstilos,dimenes:{ancho:"70dp"},medirHoja:undefined}).modelo.raiz.hijos[0];
      const meta=n=>({ancho:n.ancho,alto:n.alto,peso:n.peso||0,rect:n.rect});
      return {design,hit:engine.golpeEn(d.modelo,target.x+1,target.y+1)?.ruta,runtime:ref&&pinta(ref),tema:{...meta(tema),estado:tema.estiloGeometria?.estado},temaRuntime:temaRef&&meta(temaRef.raiz.hijos[0])};

    },{xml,valores,manifiesto,ref,temaRef,temaXml});
    console.log(JSON.stringify({touch,...result}));
    const esperado=[[[10,30,40,30],[50,10,80,40],[130,0,160,20]],[[230,140,70,20],[100,95,100,30]],[[4,160,292,40],[0,200,32,24]],[[10,270,40,30],[50,250,50,40],[100,250,190,40]],[[300,330,0,20],[230,350,70,0]]];
    const rects=result.design.cajas.map(r=>r.map(n=>n.rect));
    if(process.env.APKC_BASELINE==="1"){assert.notDeepEqual(rects,esperado);assert.notDeepEqual(rects[0][1],[50,10,80,40]);}
    else{
      assert.deepEqual(rects,esperado);
      assert.deepEqual(result.hit,[1,0]);
      assert.deepEqual(result.design.cajas[0].map(n=>n.peso),[0,1,2]);
      assert.deepEqual(result.design.cajas[3].map(n=>n.peso),[0,0,2]);
      assert.equal(result.design.cajas[1][0].ancho,"70dp");
      assert.equal(result.design.cajas[2][0].ancho,"match_parent");
      assert.equal(result.design.cajas[2][1].ancho,"wrap_content");
      if(ref)assert.deepEqual(result.design,result.runtime);
      assert.equal(result.tema.estado,"parcial");assert.equal(result.tema.ancho,undefined);assert.equal(result.tema.alto,"30dp");assert.equal(result.tema.peso,0);
      if(temaRef){const {estado,...meta}=result.tema;assert.deepEqual(meta,result.temaRuntime);}
    }
    await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
