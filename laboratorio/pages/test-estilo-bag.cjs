const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const root=path.resolve(process.argv[2]||path.join(__dirname,".."));
const xml=fs.readFileSync(path.join(__dirname,"../pruebas-estilos/values.xml"),"utf8");
const server=http.createServer((q,r)=>{
 if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name=viewport content="width=device-width,initial-scale=1">');
 if(q.url!=="/vista-xml.mjs")return r.writeHead(404).end();
 r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(root,"android-diseno/vista-xml.mjs")));
});
(async()=>{
 let browser;
 try{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined});
  for(const touch of [false,true]){
    const ctx=await browser.newContext({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720}});
    const url="http://127.0.0.1:"+server.address().port+"/",page=await ctx.newPage();
    await ctx.route("**/*",r=>r.request().url().startsWith(url)?r.continue():r.abort());
    await page.goto(url);
    const result=await page.evaluate(async xml=>{
      const {crearCatalogoEstilos,atributosAndroidConEstilo}=await import("/vista-xml.mjs");
      const cat=crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml}],{paquete:"org.apkc.stylefixture"});
      const b=atributosAndroidConEstilo({style:"@style/Alternate","xmlns:a":"http://schemas.android.com/apk/res/android","a:paddingEnd":"14dp"},cat);
      return {estado:b.bolsa.estado,efectivos:Object.fromEntries(b.efectivos),reset:cat.resolver("@style/Alternate.Reset").items};
    },xml);
    assert.equal(result.estado,"resuelto");
    assert.deepEqual(result.efectivos,{paddingStart:"0dp",paddingEnd:"14dp",layoutDirection:"rtl",layout_marginLeft:"4dp",layout_marginEnd:"9dp"});
    assert.deepEqual(result.reset.map(i=>[i.nombre,i.valor]),[["paddingLeft","5dp"]]);
    console.log(JSON.stringify({touch,...result}));await ctx.close();
  }
 }finally{await browser?.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
