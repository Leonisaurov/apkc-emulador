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
 const slider=page.getByRole("slider",{name:"Deslizador Java",exact:true}),panel=page.locator("#java-swing"),status=page.getByRole("status");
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
 await page.locator("#java-use-x11").check();await open(jar);
 const xs=page.getByRole("slider",{name:"Deslizador Java X11",exact:true});
 async function expectX(n){
   await page.waitForFunction(v=>document.querySelector("#java-x11").getAttribute("aria-valuenow")===String(v),n);
   assert(await slider.isHidden());
   const painted=await xs.evaluate(canvas=>{
     const {width,height}=canvas, pixels=canvas.getContext("2d").getImageData(0,Math.floor(height/2),width,1).data;
     const thumb=[];
     for(let i=0;i<width;i++)if(pixels[i*4]===0x86&&pixels[i*4+1]===0xbb&&pixels[i*4+2]===0xfc)thumb.push(i);
     return {width,thumb};
   });
   const lo=14,hi=painted.width-15,center=lo+Math.round((hi-lo)*n/100);
   assert.deepEqual(painted.thumb,Array.from({length:11},(_,i)=>center-5+i));
 }
 await expectX(20);
 const xb=await xs.boundingBox();const center={x:Math.floor(xb.width*.93),y:Math.floor(xb.height/2)};
 if(touch)await xs.tap({position:center});
 else {
   await page.mouse.move(xb.x+xb.width*.2,xb.y+xb.height*.5);
   await page.mouse.down();
   await page.mouse.move(xb.x+xb.width+10,xb.y+xb.height*.5);
   await page.mouse.up();
 }
 await expectX(80);
 await xs.focus();await xs.press("ArrowLeft");await expectX(79);
 await xs.press("ArrowRight");await expectX(80);
 await xs.press("Home");await expectX(10);
 await xs.press("End");await expectX(80);
 await open(reject);await expectX(50);await xs.press("End");
 await status.getByText(/^No se pudo ejecutar:/).waitFor();assert(await panel.isHidden());
 assert.deepEqual(errors,[]);
 console.log("APKC_REAL_WASM_JSLIDER_HTML_PRIVATE_X11_CLAMP_NESTED_ROLLBACK touch="+touch);
 await page.close();
 }
 }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1});
