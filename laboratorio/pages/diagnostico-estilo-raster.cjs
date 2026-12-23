// Diagnostic-only comparator. Never normalizes or tolerates pixels; exit status
// is nonzero when the full native/Design comparison fails, but logs all evidence.
const fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {spawnSync}=require("node:child_process");
const {chromium}=require("playwright");
const root=path.resolve(process.argv[2]||path.join(__dirname,".."));
if(!process.argv[3]) throw Error("usage: node diagnostico-estilo-raster.cjs laboratorio GO_MODEL_JSON [output-directory]");
const out=path.resolve(process.argv[4]||"./style-raster-diagnostic");
fs.mkdirSync(out,{recursive:true});
const runtime=JSON.parse(fs.readFileSync(process.argv[3],"utf8"));
const edge=process.env.APKC_TEXTSTYLE_EDGE==="1",read=n=>fs.readFileSync(path.join(root,"pruebas-estilo-texto",n),"utf8");
const xml=edge?read("layout.xml").replace(' android:paddingLeft="8dp"',''):read("layout.xml");
const valores=read("values.xml"),manifiesto=read("manifest.xml");
const server=http.createServer((q,r)=>{
 if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1"><canvas></canvas>');
 const f=path.resolve(root,q.url.slice(1));
 if(!f.startsWith(root+path.sep)||!/\.(mjs|js)$/.test(f)||!fs.existsSync(f))return r.writeHead(404).end();
 r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(f));
});
const host={node:process.version,sys:process.platform,arch:process.arch,fontMatches:["Roboto","Noto Sans","system-ui","sans-serif"].map(f=>({font:f,match:spawnSync("fc-match",["-f","%{family}|%{file}\\n",f],{encoding:"utf8"}).stdout?.trim()}))};
const sha=p=>require("node:crypto").createHash("sha256").update(fs.readFileSync(p)).digest("hex");
host.sourceSha={renderer:sha(path.join(root,"vendor/vista-previa.js")),design:sha(path.join(root,"android-diseno/vista-xml.mjs")),runtime:sha(process.argv[3])};
(async()=>{
 let browser,failed=false;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));browser=await chromium.launch({executablePath:process.env.CHROMIUM,args:["--no-sandbox"]});
  host.chromium=browser.version();
  console.log("HOST",JSON.stringify(host));
  fs.writeFileSync(path.join(out,"host.json"),JSON.stringify(host,null,2));
  for(const touch of [false,true]){
   const ctx=await browser.newContext({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720},deviceScaleFactor:1});
   const page=await ctx.newPage(),url="http://127.0.0.1:"+server.address().port+"/";
   await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());await page.goto(url);
   const result=await page.evaluate(async({xml,valores,manifiesto,runtime})=>{
    const render=await import("/vendor/vista-previa.js"),{crearDisenoAndroid,crearCatalogoEstilos}=await import("/android-diseno/index.mjs");
    const engine=crearDisenoAndroid(render),canvas=document.querySelector("canvas");
    const catalogoEstilos=crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml:valores}],{paquete:"org.apkc.stylefixture"});
    const opts={manifiesto,catalogoEstilos,dimenes:{size:"18sp"},colores:{foreground:"#123456",foreground_alias:"@color/foreground",background:"#ffffff",background_alias:"@color/background"}};
    const design=engine.pintarLayout(canvas,xml,opts).modelo;
    const proto=CanvasRenderingContext2D.prototype;
    const methods=["setTransform","resetTransform","translate","scale","rotate","save","restore","beginPath","closePath","rect","roundRect","moveTo","lineTo","arc","quadraticCurveTo","bezierCurveTo","clip","fill","stroke","fillRect","strokeRect","clearRect","fillText","strokeText","measureText","drawImage"];
    const fields=["width","actualBoundingBoxLeft","actualBoundingBoxRight","actualBoundingBoxAscent","actualBoundingBoxDescent","fontBoundingBoxAscent","fontBoundingBoxDescent","emHeightAscent","emHeightDescent","alphabeticBaseline","hangingBaseline","ideographicBaseline"];
    const snap=c=>({font:c.font,fontKerning:c.fontKerning,fontStretch:c.fontStretch,fontVariantCaps:c.fontVariantCaps,textRendering:c.textRendering,letterSpacing:c.letterSpacing,wordSpacing:c.wordSpacing,textAlign:c.textAlign,textBaseline:c.textBaseline,direction:c.direction,alpha:c.globalAlpha,composite:c.globalCompositeOperation,fill:String(c.fillStyle),stroke:String(c.strokeStyle),lineWidth:c.lineWidth,transform:Array.from(c.getTransform().toFloat64Array())});
    const asarg=x=>typeof x==="object"&&x!==null?{kind:x.constructor?.name||"object",width:x.width,height:x.height}:x;
    const tracePaint=async m=>{
      const trace=[],old={};
      for(const name of methods){
        if(typeof proto[name]!=="function")continue;
        old[name]=proto[name];
        proto[name]=function(...args){
          const state=snap(this),ret=old[name].apply(this,args);
          const metric=name==="measureText"?Object.fromEntries(fields.map(k=>[k,ret[k]])):undefined;
          const onScreen=this.canvas===canvas;
          trace.push({method:name,onScreen,args:args.map(asarg),state,...(metric?{metric}:{})});
          return ret;
        };
      }
      let p;try{p=render.pintarModelo(canvas,m,{ancho:360,alto:640});}
      finally{for(const name of Object.keys(old))proto[name]=old[name];}
      const pixels=canvas.getContext("2d").getImageData(0,0,canvas.width,canvas.height).data;
      return {trace,rects:p.rects,rows:p.rects.filter(n=>["TextView","EditText"].includes(n.tipo)),png:canvas.toDataURL(),pixels};
    };
    const a=await tracePaint(design),b=await tracePaint(runtime);
    const delta=[];
    for(let i=0;i<a.pixels.length;i+=4){
      if(a.pixels.subarray(i,i+4).some((v,j)=>v!==b.pixels[i+j]))delta.push({xy:[i/4%canvas.width,Math.floor(i/4/canvas.width)],design:Array.from(a.pixels.subarray(i,i+4)),runtime:Array.from(b.pixels.subarray(i,i+4))});
    }
    delete a.pixels;delete b.pixels;
    return {models:{design,runtime},a,b,delta,width:canvas.width,height:canvas.height,userAgent:navigator.userAgent};
   },{xml,valores,manifiesto,runtime});
   const stem=path.join(out,touch?"touch":"desktop");
   for(const [name,item] of [["design",result.a],["runtime",result.b]]){
     fs.writeFileSync(stem+"-"+name+".png",Buffer.from(item.png.split(",")[1],"base64"));
     delete item.png;
   }
   fs.writeFileSync(stem+".json",JSON.stringify(result,null,2));
   const a=result.a.trace.filter(x=>x.onScreen), b=result.b.trace.filter(x=>x.onScreen);
   const diff=[];
   for(let i=0;i<Math.max(a.length,b.length);i++)if(JSON.stringify(a[i])!==JSON.stringify(b[i]))diff.push({i,design:a[i],runtime:b[i]});
   // Draw operations only: measurement noise is fully preserved in the artifact.
   const visible=a.filter(x=>x.method!=="measureText"),actual=b.filter(x=>x.method!=="measureText"),drawDiff=[];
   for(let i=0;i<Math.max(visible.length,actual.length);i++)if(JSON.stringify(visible[i])!==JSON.stringify(actual[i]))drawDiff.push({i,design:visible[i],runtime:actual[i]});
   const textCalls=t=>t.filter(x=>x.method==="fillText").map(x=>({args:x.args,state:x.state}));
   const designRows=result.a.rows.map(n=>({text:n.texto,measure:n.medidaHoja,textMeasure:n.medidaTexto,rect:[n.x,n.y,n.ancho,n.alto]}));
   const runtimeRows=result.b.rows.map(n=>({text:n.texto,measure:n.medidaHoja,textMeasure:n.medidaTexto,rect:[n.x,n.y,n.ancho,n.alto]}));
   console.log("RESULT",JSON.stringify({touch,deltaCount:result.delta.length,delta:result.delta.slice(0,80),traceLengths:[a.length,b.length],drawDiffCount:drawDiff.length,drawDiff:drawDiff.slice(0,12),designText:textCalls(a),runtimeText:textCalls(b),designRows,runtimeRows}));
   if(result.delta.length)failed=true;
   await ctx.close();
  }
 }finally{await browser?.close();server.close();}
 if(failed)process.exitCode=1;
})().catch(e=>{console.error(e);process.exitCode=1;});
