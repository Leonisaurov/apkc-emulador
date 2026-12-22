const assert=require("node:assert/strict");
const fs=require("node:fs");
const http=require("node:http");
const path=require("node:path");
const {chromium}=require("playwright");
const vendor=process.argv[2]||path.join(__dirname,"../vendor");
const field=process.argv[3]||path.join(__dirname,"../campo-editable.js");
const assets={"/vista-previa.js":path.join(vendor,"vista-previa.js"),"/lienzo.js":path.join(vendor,"lienzo.js"),"/campo-editable.js":field};
const servidor=http.createServer((req,res)=>{
 if(req.url==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end("<meta name=viewport content='width=device-width, initial-scale=1'><style>body{margin:0}canvas{display:block;width:360px;height:640px}input{caret-color:transparent!important}input::placeholder{color:var(--android-pista);opacity:1}</style><canvas></canvas><input>");
 if(!Object.hasOwn(assets,req.url))return res.writeHead(404).end();
 res.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(assets[req.url]));
});
async function centroTinta(p,bytes){
 // Use the browser's own lossless PNG decoder; no package beyond Playwright.
 return p.evaluate(async b64=>{
  const data=Uint8Array.from(atob(b64),c=>c.charCodeAt(0));
  const img=await createImageBitmap(new Blob([data],{type:"image/png"}));
  const canvas=document.createElement("canvas");canvas.width=img.width;canvas.height=img.height;
  const ctx=canvas.getContext("2d");ctx.drawImage(img,0,0);
  const pix=ctx.getImageData(0,0,img.width,img.height).data;
  let arriba=img.height,abajo=-1;
  for(let y=0;y<img.height;y++)for(let x=0;x<img.width;x++){
   const n=(y*img.width+x)*4;
   if(pix[n]<90&&pix[n+1]<90&&pix[n+2]<90&&pix[n+3]===255){arriba=Math.min(arriba,y);abajo=Math.max(abajo,y);}
  }
  img.close();
  if(abajo<arriba)throw new Error("sin glifos visibles");
  return (arriba+abajo)/2;
 },Buffer.from(bytes).toString("base64"));
}
(async()=>{
 let browser;
 try{
  await new Promise(r=>servidor.listen(0,"127.0.0.1",r));
  browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined});
  for(const touch of [false,true]){
   const ctx=await browser.newContext({viewport:{width:390,height:720},hasTouch:touch,isMobile:touch,deviceScaleFactor:1});
   const p=await ctx.newPage();await p.goto("http://127.0.0.1:"+servidor.address().port);
   await p.evaluate(async()=>{
    const {pintarModelo}=await import("/vista-previa.js");
    const {montarCampoEditable,posicionarCampoEditable}=await import("/campo-editable.js");
    const canvas=document.querySelector("canvas"),input=document.querySelector("input");
    const rect=(x,y,ancho,alto)=>({x,y,ancho,alto});
    const root=rect(0,0,360,640);
    const hijo=(id,y,padding)=>({tipo:"EditText",id:"id/"+id,idRef:id==="normal"?"0x7f020001":"0x7f020002",
      texto:"Padding",tamTexto:"14sp",fondo:"#ffffff",color:"#000000",fondoCampoPropio:true,
      rect:rect(20,y,240,64),padding,visible:true});
    const model={pantalla:root,raiz:{tipo:"LinearLayout",rect:root,fondo:"#ffffff",visible:true,hijos:[
      hijo("normal",40,{izq:7,der:11,arr:4,aba:4}),
      hijo("alto",140,{izq:7,der:11,arr:24,aba:4})
    ]}};
    const pintado=pintarModelo(canvas,model,{ancho:360,alto:640});
    const controller=montarCampoEditable(input,{activo:()=>!input.hidden});
    window.campoPrueba={pintado,controller,abrir:id=>{
      const r=pintado.rects.find(x=>x.id==="id/"+id);
      if(!posicionarCampoEditable(input,canvas,pintado,{id:r.idRef,tipo:r.tipo,recurso:r.id}))throw new Error("campo sin geometría");
      controller.abrir({valor:r.texto,pista:"",etiqueta:id});
      const c=getComputedStyle(input),b=input.getBoundingClientRect();
      return {width:b.width,height:b.height,top:c.paddingTop,bottom:c.paddingBottom,left:c.paddingLeft,right:c.paddingRight};
    }};
   });
   const caja=await p.locator("canvas").boundingBox();
   const canvasNormal=await centroTinta(p,await p.screenshot({clip:{x:caja.x+20,y:caja.y+40,width:240,height:64}}));
   const canvasAlto=await centroTinta(p,await p.screenshot({clip:{x:caja.x+20,y:caja.y+140,width:240,height:64}}));
   let domNormal,domAlto;
   const normal=await p.evaluate(()=>campoPrueba.abrir("normal"));
   domNormal=await centroTinta(p,await p.locator("input").screenshot());
   const alto=await p.evaluate(()=>{campoPrueba.controller.cerrar();return campoPrueba.abrir("alto");});
   domAlto=await centroTinta(p,await p.locator("input").screenshot());
   const dCanvas=canvasAlto-canvasNormal,dDom=domAlto-domNormal;
   console.log(JSON.stringify({touch,normal,alto,dCanvas,dDom,canvasNormal,canvasAlto,domNormal,domAlto}));
   assert.equal(normal.width,240);assert.equal(alto.width,240);assert.equal(normal.height,64);assert.equal(alto.height,64);
   assert.equal(dCanvas,10,"el pintor desplaza la tinta diez píxeles");
   if(process.env.APKC_BASELINE==="1")assert.equal(dDom,0,"baseline pierde el padding vertical al enfocar");
   else{
    assert.equal(normal.top,"4px");assert.equal(normal.bottom,"4px");
    assert.equal(alto.top,"24px");assert.equal(alto.bottom,"4px");
    assert.ok(Math.abs(dDom-dCanvas)<=1,"el input debe conservar el desplazamiento del contenido");
   }
   const recorte=await p.evaluate(async()=>{
    const {posicionarRectEditable}=await import("/campo-editable.js");
    const canvas=document.querySelector("canvas"),input=document.querySelector("input");
    const {pintado}=campoPrueba,r=pintado.rects.find(x=>x.id==="id/alto");
    const datos=()=>{const c=getComputedStyle(input),b=input.getBoundingClientRect();return {alto:b.height,top:c.paddingTop,bottom:c.paddingBottom};};
    const parcial=posicionarRectEditable(input,canvas,pintado,{...r,clip:{x:r.x,y:r.y+10,ancho:r.ancho,alto:r.alto-12}});
    const recortado=datos();
    const grande=posicionarRectEditable(input,canvas,pintado,{...r,relleno:{...r.relleno,arr:500,aba:300}});
    return {parcial,grande,recortado,degenerado:datos()};
   });
   console.log(JSON.stringify({touch,recorte}));
   if(process.env.APKC_BASELINE!=="1"){
    assert.ok(recorte.parcial&&recorte.grande);
    assert.deepEqual(recorte.recortado,{alto:52,top:"14px",bottom:"2px"});
    assert.equal(recorte.degenerado.alto,64);
    assert.ok(parseFloat(recorte.degenerado.top)+parseFloat(recorte.degenerado.bottom)<=63.01);
   }
   await ctx.close();
  }
 }finally{await browser?.close();servidor.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
