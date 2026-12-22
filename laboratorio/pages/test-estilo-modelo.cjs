const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=path.resolve(process.argv[2]||path.join(__dirname,".."));
const fixture=path.join(__dirname,"../pruebas-estilos");
const read=name=>fs.readFileSync(path.join(fixture,name),"utf8");
const sources={xml:read("layout.xml"),valores:read("values.xml"),manifiesto:read("manifest.xml"),temaXml:read("layout-theme.xml"),temaValores:read("values-theme.xml")};
const modelos=process.argv.slice(3).map(p=>JSON.parse(fs.readFileSync(p,"utf8")));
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
    const url="http://127.0.0.1:"+server.address().port+"/",page=await ctx.newPage();
    await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());await page.goto(url);
    const result=await page.evaluate(async({sources,modelos})=>{
      const render=await import("/vendor/vista-previa.js"),{crearDisenoAndroid,crearCatalogoEstilos}=await import("/android-diseno/index.mjs");
      const engine=crearDisenoAndroid(render),canvas=document.querySelector("canvas");
      const cat=xml=>crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml}],{paquete:"org.apkc.stylefixture"});
      function pinta(modelo){
        const out=render.pintarModelo(canvas,modelo,{ancho:360,alto:640});
        return out.rects.filter(r=>r.tipo==="TextView").map(r=>({texto:r.texto,rect:[r.x,r.y,r.ancho,r.alto],pad:r.relleno}));
      }
      function diseño(xml,values,manifiesto){
        const d=engine.pintarLayout(canvas,xml,{manifiesto,catalogoEstilos:cat(values),medirHoja:undefined});
        return {pintado:pinta(d.modelo),fuente:d.modelo.raiz.hijos.map(n=>n.atributos),estado:d.modelo.raiz.hijos.map(n=>n.estiloGeometria?.estado)};
      }
      const modernos=diseño(sources.xml,sources.valores,sources.manifiesto);
      const legacy=diseño(sources.xml,sources.valores,sources.manifiesto.replace('supportsRtl="true"','supportsRtl="false"'));
      const tema=diseño(sources.temaXml,sources.temaValores,sources.manifiesto);
      return {modernos,legacy,tema,runtime:modelos.map(pinta)};
    },{sources,modelos});
    console.log(JSON.stringify({touch,...result}));
    const rects=m=>m.pintado.map(x=>x.rect);
    if(process.env.APKC_BASELINE==="1"){
      assert.equal(result.modernos.pintado[0].rect[0],0);assert.equal(result.modernos.pintado[0].pad.der,14);
    }else{
      assert.deepEqual(rects(result.modernos),[[9,0,240,40],[0,40,240,40]]);
      assert.deepEqual(result.modernos.pintado.map(r=>r.pad),[{izq:14,der:0,arr:0,aba:0},{izq:5,der:0,arr:0,aba:0}]);
      assert.deepEqual(rects(result.legacy),[[4,0,240,40],[0,40,240,40]]);
      assert.deepEqual(result.legacy.pintado[0].pad,{izq:0,der:14,arr:0,aba:0});
      assert.equal(result.modernos.fuente[0]["android:paddingEnd"],"14dp");
      assert.ok(!Object.hasOwn(result.modernos.fuente[0],"android:paddingStart"));
      assert.equal(result.tema.estado[0],"parcial");
      assert.deepEqual(result.tema.pintado[0].pad,{izq:9,der:0,arr:0,aba:0});
      for(const [i,d] of [result.modernos,result.legacy,result.tema].entries())if(result.runtime[i])assert.deepEqual(d.pintado,result.runtime[i]);
    }
    await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
