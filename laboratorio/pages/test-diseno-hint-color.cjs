// Compare the live XML designer and runtime-shaped model using the canonical
// painter. Chromium pixels and the native overlay placeholder, no Go/VM boot.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=process.argv[2]||path.join(__dirname,"..");
const assets={"/vista-previa.js":"vendor/vista-previa.js","/lienzo.js":"vendor/lienzo.js","/vista-xml.mjs":"android-diseno/vista-xml.mjs","/campo-editable.js":"campo-editable.js"};
const server=http.createServer((req,res)=>{
 if(req.url==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1"><style>body{margin:0}canvas{display:block;width:360px;height:640px}input::placeholder{color:var(--android-pista);opacity:1}</style><canvas></canvas><input>');
 if(!Object.hasOwn(assets,req.url))return res.writeHead(404).end();
 res.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(root,assets[req.url])));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined});
  for(const touch of [false,true]){
   const context=await browser.newContext({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720},deviceScaleFactor:1});
   const page=await context.newPage();await page.goto("http://127.0.0.1:"+server.address().port);
   const result=await page.evaluate(async()=>{
    const {pintarModelo}=await import("/vista-previa.js"),{modeloDeLayout}=await import("/vista-xml.mjs");
    const {posicionarCampoEditable}=await import("/campo-editable.js");
    const xml='<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" xmlns:d="http://schemas.android.com/apk/res/android" xmlns:tools="http://schemas.android.com/tools" android:layout_width="match_parent" android:layout_height="match_parent" android:orientation="vertical" android:background="#ffffff">'+
      ['android:textColorHint="#cc0000"','d:textColorHint="@color/translucent"','tools:textColorHint="#cc0000"','android:textColorHint="#cc0000" android:text="Texto real"',''].map((attrs,i)=>'<EditText android:id="@+id/h'+i+'" android:layout_width="240dp" android:layout_height="64dp" android:hint="Pista comprobable" android:textColor="#112233" android:textSize="16sp" android:padding="4dp" '+attrs+'/>').join('')+'</LinearLayout>';
    const parsed=modeloDeLayout(xml,{colores:{translucent:"#804000e0"}});if(!parsed.ok)throw Error(parsed.error);
    const nodes=parsed.modelo.raiz.hijos;
    const runtime={...parsed.modelo,raiz:{...parsed.modelo.raiz,hijos:nodes.map((n,i)=>({...n,atributos:undefined,idRef:"0x7f02000"+i,colorTexto:undefined,color:"#112233",colorPista:["#cc0000","#804000e0","","#cc0000",""][i]}))}};
    const canvas=document.querySelector("canvas"),input=document.querySelector("input");
    const draw=model=>{
      const out=pintarModelo(canvas,model,{ancho:360,alto:640});
      return out.rects.filter(r=>r.id?.startsWith("id/h")).map((r,i)=>{
        const data=canvas.getContext("2d").getImageData(r.x,r.y,r.ancho,r.alto-10).data;
        const rgb={};for(let q=0;q<data.length;q+=4){const key=Array.from(data.slice(q,q+3)).join(","); rgb[key]=(rgb[key]||0)+1;}
        const ok=posicionarCampoEditable(input,canvas,out,{id:r.idRef,tipo:r.tipo,recurso:r.id});
        input.placeholder=r.pista;
        return {rect:[r.x,r.y,r.ancho,r.alto],pista:r.campoEditable.pista,texto:r.campoEditable.texto,raya:r.campoEditable.raya?.normal,
          ink:rgb[["204,0,0","159,127,239","98,100,107","17,34,51","98,100,107"][i]]||0,
          overlay:ok?getComputedStyle(input,"::placeholder").color:null};
      });
    };
    return {metadata:nodes.map(n=>({pista:n.colorPista||"",texto:n.colorTexto})),runtime:draw(runtime),design:draw({...parsed.modelo,raiz:{...parsed.modelo.raiz,hijos:nodes.map((n,i)=>({...n,idRef:"0x7f02000"+i}))}})};
   });
   console.log(JSON.stringify({touch,...result}));
   assert.deepEqual(result.runtime.map(r=>r.rect),result.design.map(r=>r.rect));
   assert.equal(result.runtime[0].pista,"#cc0000");assert.equal(result.runtime[1].pista,"#9f7fef");
   assert.ok(result.runtime[0].ink>0&&result.runtime[1].ink>0&&result.runtime[3].ink>0);
   if(process.env.APKC_BASELINE==="1"){
     assert.equal(result.design[0].pista,result.design[4].pista);assert.equal(result.design[1].pista,result.design[4].pista);
     assert.equal(result.design[0].ink,0);assert.equal(result.design[1].ink,0);
   }else{
     assert.deepEqual(result.metadata.map(r=>r.pista),["#cc0000","#804000e0","","#cc0000",""]);
     assert.ok(result.metadata.every(r=>r.texto==="#112233"));
     assert.deepEqual(result.design,result.runtime);
     assert.ok(result.design.every(r=>r.raya===result.design[4].raya),"hint color does not change the stock underline");
     assert.equal(result.design[0].overlay,"rgb(204, 0, 0)");assert.equal(result.design[1].overlay,"rgb(159, 127, 239)");
   }
   await context.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
