const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path"),{chromium}=require("playwright");
const root=path.resolve(process.argv[2]||path.join(__dirname,".."));
const server=http.createServer((q,r)=>{
 if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1"><style>canvas{display:block;width:360px;height:640px}</style><canvas id="design"></canvas><canvas id="literal"></canvas>');
 const f=path.resolve(root,q.url.slice(1));
 if(!f.startsWith(root+path.sep)||!/\.(mjs|js)$/.test(f)||!fs.existsSync(f))return r.writeHead(404).end();
 r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(f));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  browser=await chromium.launch({executablePath:process.env.CHROMIUM});
  for(const touch of [false,true]){
   const ctx=await browser.newContext({viewport:{width:390,height:720},isMobile:touch,hasTouch:touch,deviceScaleFactor:touch?2:1});
   const page=await ctx.newPage(),url="http://127.0.0.1:"+server.address().port+"/";
   await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());
   await page.goto(url);
   const result=await page.evaluate(async()=>{
    const render=await import("/vendor/vista-previa.js"),{crearDisenoAndroid,escribirPropiedad}=await import("/android-diseno/index.mjs");
    const engine=crearDisenoAndroid(render),c=document.querySelector("#design"),literal=document.querySelector("#literal");
    const base='<FrameLayout xmlns:a="http://schemas.android.com/apk/res/android" a:layout_width="match_parent" a:layout_height="match_parent" a:background="#ffffff"><View a:layout_width="20dp" a:layout_height="30dp" a:background="#ff0000"/></FrameLayout>';
    const dimenes={pad:"11dp",margen:"7dp",h:"12dp",v:"6dp"};
    function editar(x,r,k,v){const q=escribirPropiedad(x,r,"android:"+k,v);if(!q.ok)throw Error(q.error);return q.xml;}
    const casos=[
      ["uniformes",[[[],"padding","@dimen/pad"],[[0],"layout_margin","@dimen/margen"]],{pad:"11dp",margen:"7dp"}],
      ["lados",[[[],"paddingLeft","@dimen/pad"],[[0],"layout_marginTop","@dimen/margen"]],{pad:"11dp",margen:"7dp"}],
      ["ejes",[[[],"paddingHorizontal","@dimen/h"],[[],"paddingVertical","0dp"],[[0],"layout_marginHorizontal","@dimen/margen"],[[0],"layout_marginVertical","@dimen/v"]],{h:"12dp",margen:"7dp",v:"6dp"}],
    ];
    const pixels=x=>x.getContext("2d").getImageData(0,0,x.width,x.height).data;
    const hash=async x=>Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",pixels(x))),n=>n.toString(16).padStart(2,"0")).join("");
    const pixel=(x,a,b)=>[...x.getContext("2d").getImageData(Math.floor(a*x.width/360),Math.floor(b*x.height/640),1,1).data];
    const salida=[];
    for(const [nombre,operaciones,refs] of casos){
      let x=base;
      for(const [r,k,v] of operaciones)x=editar(x,r,k,v);
      // Expected equivalent by substituting the independently specified literal
      // dimensions, never by mutating the model or tuning individual pixels.
      const y=x.replace(/@dimen\/([A-Za-z_]+)"/g,(_,n)=>refs[n]+'"');
      const a=engine.pintarLayout(c,x,{dimenes}),b=engine.pintarLayout(literal,y);
      if(!a.ok||!b.ok)throw Error("Layout inválido");
      const p=pixels(c),q=pixels(literal);let delta=0;
      if(p.length!==q.length)throw Error("Diferencia de framebuffer");
      for(let i=0;i<p.length;i+=4)if(p.subarray(i,i+4).some((v,j)=>v!==q[i+j]))delta++;
      const r=a.modelo.raiz.hijos[0].rect;
      salida.push({nombre,delta,hashes:[await hash(c),await hash(literal)],rect:[r.x,r.y,r.ancho,r.alto],
        esquina:pixel(c,r.x+1,r.y+1),fuera:pixel(c,1,1)});
    }
    return salida;
   });
   console.log(JSON.stringify({touch,result}));
   const rects=[[18,18,20,30],[11,7,20,30],[19,6,20,30]];
   for(const [i,r] of result.entries()){
    assert.deepEqual(r.rect,rects[i]);assert.equal(r.delta,0);assert.equal(r.hashes[0],r.hashes[1]);
    assert.deepEqual(r.esquina,[255,0,0,255]);assert.deepEqual(r.fuera,[255,255,255,255]);
   }
   await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
