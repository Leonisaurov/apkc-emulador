const assert=require("node:assert/strict");
const fs=require("node:fs");
const http=require("node:http");
const path=require("node:path");
const {chromium}=require("playwright");
const vendor=process.argv[2]||path.join(__dirname,"../vendor");
const diseno=process.argv[3]||path.join(__dirname,"../android-diseno/vista-xml.mjs");
const assets={"/vista-previa.js":path.join(vendor,"vista-previa.js"),"/lienzo.js":path.join(vendor,"lienzo.js"),"/vista-xml.mjs":diseno};
const server=http.createServer((req,res)=>{
 if(req.url==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end("<meta name=viewport content='width=device-width,initial-scale=1'><style>body{margin:0}canvas{display:block;width:360px;height:640px}</style><canvas></canvas>");
 if(!Object.hasOwn(assets,req.url))return res.writeHead(404).end();
 res.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(assets[req.url]));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined});
  for(const touch of [false,true]){
   const c=await browser.newContext({viewport:{width:390,height:720},isMobile:touch,hasTouch:touch,deviceScaleFactor:1});
   const p=await c.newPage();await p.goto("http://127.0.0.1:"+server.address().port);
   const r=await p.evaluate(async()=>{
    const {pintarModelo}=await import("/vista-previa.js");
    const {modeloDeLayout}=await import("/vista-xml.mjs");
    const canvas=document.querySelector("canvas"), rect=(x,y,ancho,alto)=>({x,y,ancho,alto});
    const root=rect(0,0,360,640), box=(i)=>rect(40,20+i*78,240,64);
    const textos=["left","center","right","center_horizontal","right",""];
    const hijos=textos.map((g,i)=>({tipo:"TextView",id:"id/label"+i,idRef:"0x7f02000"+i,
      rect:box(i),texto:i===4?"WIDE\nN":"Label",tamTexto:"16sp",visible:true,color:"#000000",fondo:"#ffffff",
      padding:{izq:12,der:28,arr:4,aba:4},...(i===3?{atributos:{"android:gravity":g}}:i===5?{atributos:{"tools:gravity":"right"}}:{gravity:g})}));
    const model={pantalla:root,raiz:{tipo:"LinearLayout",rect:root,fondo:"#ffffff",visible:true,hijos}};
    const pintado=pintarModelo(canvas,model,{ancho:360,alto:640});
    const ink=(r)=>{
      const data=canvas.getContext("2d").getImageData(r.x,r.y,r.ancho,r.alto);
      let lineas=[],q=null;
      for(let y=0;y<r.alto;y++){
        let izq=r.ancho,der=-1;
        for(let x=0;x<r.ancho;x++){
          const n=(y*r.ancho+x)*4;
          if(data.data[n]<90&&data.data[n+1]<90&&data.data[n+2]<90){izq=Math.min(izq,x);der=Math.max(der,x);}
        }
        if(der>=izq){if(!q)q={izq,der};else {q.izq=Math.min(q.izq,izq);q.der=Math.max(q.der,der);}}
        else if(q){lineas.push(q);q=null;}
      }
      if(q)lineas.push(q);
      return lineas;
    };
    const boxes=hijos.map((_,i)=>ink(box(i)));
    const geom=pintado.rects.filter(x=>x.id?.startsWith("id/label")).map(({x,y,ancho,alto})=>({x,y,ancho,alto}));
    const xml='<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" android:layout_width="match_parent" android:layout_height="match_parent" android:padding="10dp"><TextView android:id="@+id/xml" android:layout_width="240dp" android:layout_height="64dp" android:gravity="right" android:paddingLeft="12dp" android:paddingRight="28dp" android:text="Label" android:textSize="16sp" android:textColor="#000000" android:background="#ffffff"/></LinearLayout>';
    const m=modeloDeLayout(xml);if(!m.ok)throw new Error(m.error);
    const dibujado=pintarModelo(canvas,m.modelo,{ancho:360,alto:640}), b=dibujado.rects.find(x=>x.id==="id/xml");
    const xmlInk=ink(b);
    return {boxes,geom,xmlInk,xmlRect:{x:b.x,y:b.y,ancho:b.ancho,alto:b.alto}};
   });
   console.log(JSON.stringify({touch,...r}));
   assert.deepEqual(r.geom,Array.from({length:6},(_,i)=>({x:40,y:20+i*78,ancho:240,alto:64})));
   assert.deepEqual(r.xmlRect,{x:10,y:10,ancho:240,alto:64});
   assert.equal(r.boxes[0].length,1);assert.deepEqual(r.boxes[5],r.boxes[0]);
   const centro=b=>(b.izq+b.der)/2;
   if(process.env.APKC_BASELINE==="1"){
    assert.deepEqual(r.boxes[1],r.boxes[0]);assert.deepEqual(r.boxes[2],r.boxes[0]);assert.deepEqual(r.boxes[3],r.boxes[0]);assert.deepEqual(r.xmlInk,r.boxes[0]);
   }else{
    assert.ok(Math.abs(centro(r.boxes[1][0])-112)<=1.5);
    assert.deepEqual(r.boxes[3],r.boxes[1]);
    assert.ok(Math.abs(r.boxes[2][0].der-211)<=2);
    assert.equal(r.boxes[4].length,2);assert.ok(r.boxes[4].every(b=>Math.abs(b.der-211)<=2));
    assert.deepEqual(r.xmlInk,r.boxes[2]);
   }
   await c.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
