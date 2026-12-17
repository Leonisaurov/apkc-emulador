/* Pixel witness for the shipped browser renderer. No APK fixtures or external images. */
const assert=require("node:assert/strict");
const fs=require("node:fs");
const http=require("node:http");
const path=require("node:path");
const {chromium}=require("playwright");
const root=fs.realpathSync(process.argv[2]||path.resolve(__dirname,"../vendor"));
const server=http.createServer((req,res)=>{
  if(req.method!=="GET")return res.writeHead(405).end();
  if(req.url==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end("<!doctype html><canvas></canvas>");
  const m=/^\/vendor\/([a-zA-Z0-9-]+\.(?:js|mjs))$/.exec(req.url);
  if(!m)return res.writeHead(404).end();
  try{
    const data=fs.readFileSync(path.join(root,m[1]));
    res.writeHead(200,{"Content-Type":"text/javascript"}).end(data);
  }catch{res.writeHead(404).end();}
});
(async()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  let browser;
  try{
    browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--no-sandbox","--disable-dev-shm-usage"]});
    const page=await browser.newPage({viewport:{width:320,height:500},deviceScaleFactor:1});
    await page.goto("http://127.0.0.1:"+server.address().port+"/");
    const results=await page.evaluate(async()=>{
      const {pintarModelo}=await import("/vendor/vista-previa.js");
      const c=document.querySelector("canvas");
      const source=document.createElement("canvas");source.width=source.height=48;
      const ctx=source.getContext("2d");ctx.fillStyle="#1234ee";ctx.fillRect(0,0,48,48);
      const decoded=await createImageBitmap(source);
      const inline={ancho:48,alto:48,densidad:160,pixeles:Array(48*48).fill("#1234eeff")};
      const one=(imagen,padding)=>{
        const node={id:"id/icon",tipo:"ImageView",visible:true,rect:{x:8,y:8,ancho:40,alto:40},padding,imagen};
        const modelo={paquete:"qa.images",pantalla:{x:0,y:0,ancho:80,alto:80},decorSistema:false,
          raiz:{tipo:"LinearLayout",fondo:"#333333",rect:{x:0,y:0,ancho:80,alto:80},hijos:[node]}};
        const salida=pintarModelo(c,modelo,{ancho:80,alto:80});
        const r=salida.rects.find(v=>v.id==="id/icon");
        const ctx=c.getContext("2d");
        return {box:[r.x,r.y,r.ancho,r.alto],
          pixels:[[35,28],[41,28],[10,10]].map(([x,y])=>Array.from(ctx.getImageData(x,y,1,1).data))};
      };
      try{return [one(inline,{der:8}),one(decoded,{der:8}),one(inline,{}),one(decoded,{}),
        one(inline,{izq:40}),one(decoded,{izq:40})];}
      finally{decoded.close();}
    });
    const blue=[18,52,238,255], bg=[51,51,51,255];
    for(let i=0;i<results.length;i++){
      assert.deepEqual(results[i].box,[8,8,40,40]);
      assert.deepEqual(results[i].pixels,i<2?[blue,bg,bg]:i<4?[blue,blue,blue]:[bg,bg,bg]);
    }
    console.log("APKC_IMAGEVIEW_PADDING_PIXELS_AND_TOUCH_RECT_OK");
  }finally{
    await browser?.close();
    await new Promise(resolve=>server.close(resolve));
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
