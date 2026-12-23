const {chromium}=require("playwright"),assert=require("node:assert/strict");
const fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const [dist,chrome,jar,reject]=process.argv.slice(2);assert(dist&&chrome&&jar&&reject);
const types={".html":"text/html",".js":"application/javascript",".css":"text/css",".wasm":"application/wasm"};
const routes=new Set(["java-preview.html","java-preview.js","java-preview-worker.js","java-preview.css","wasm_exec.js","java-preview.wasm"]);
const server=http.createServer((q,r)=>{
  const f=q.url.slice(1);if(q.method!=="GET"||!routes.has(f))return r.writeHead(404).end();
  r.writeHead(200,{"Content-Type":types[path.extname(f)],"Cache-Control":"no-store"}).end(fs.readFileSync(path.join(dist,f)));
});
(async()=>{
 await new Promise(r=>server.listen(0,"127.0.0.1",r));let browser;
 try{
 browser=await chromium.launch({executablePath:chrome,args:["--disable-background-networking"]});
 const origin="http://127.0.0.1:"+server.address().port;
 for(const touch of [false,true]){
 const page=await browser.newPage(touch?{isMobile:true,hasTouch:true,viewport:{width:360,height:720}}:{viewport:{width:1000,height:800}});
 const errors=[];page.on("pageerror",e=>errors.push(e.message));page.on("websocket",e=>errors.push(e.url()));
 await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():(errors.push(r.request().url()),r.abort()));
 await page.goto(origin+"/java-preview.html");
 const slider=page.getByRole("slider",{name:"Deslizador Java"}),panel=page.locator("#java-swing"),status=page.getByRole("status");
 async function open(file){await page.locator("#java-file").setInputFiles(file);await page.locator("#java-run").click();}
 async function expect(n){await page.waitForFunction(v=>document.querySelector("#java-slider-value").textContent===String(v),n);assert.equal(await slider.inputValue(),String(n));}
 await open(jar);await expect(20);
 const dimensions=await slider.boundingBox();const at=ratio=>({x:Math.floor(dimensions.width*ratio),y:Math.floor(dimensions.height/2)});
 if(touch) await slider.tap({position:at(.98)});else await slider.click({position:at(.98)});
 await expect(80);
 await slider.focus();await slider.press("ArrowLeft");await expect(79);
 assert(await slider.evaluate(e=>document.activeElement===e));
 await slider.press("Home");await expect(10);
 await slider.press("End");await expect(80);
 await open(reject);await expect(50);await slider.press("End");
 await status.getByText(/^No se pudo ejecutar:/).waitFor();assert(await panel.isHidden());
 await page.locator("#java-use-x11").check();await open(jar);await status.getByText(/JSlider is supported in HTML preview only/).waitFor();
 assert.deepEqual(errors,[]);
 console.log("APKC_REAL_WASM_JSLIDER_CLAMP_NESTED_ROLLBACK touch="+touch);
 await page.close();
 }
 }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1});
