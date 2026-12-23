const {chromium}=require("playwright"),assert=require("node:assert/strict"),http=require("node:http"),fs=require("node:fs"),path=require("node:path");
const [dist,chrome,jar,plain,rollback,unicode]=process.argv.slice(2);assert(dist&&chrome&&jar&&plain&&rollback&&unicode);
const routes=new Set(["java-preview.html","java-preview.js","java-preview-worker.js","java-preview.css","wasm_exec.js","java-preview.wasm"]);
const types={".html":"text/html",".js":"application/javascript",".css":"text/css",".wasm":"application/wasm"};
const server=http.createServer((q,r)=>{const f=q.url.slice(1);if(q.method!=="GET"||!routes.has(f))return r.writeHead(404).end();r.writeHead(200,{"Content-Type":types[path.extname(f)]}).end(fs.readFileSync(path.join(dist,f)));});
(async()=>{await new Promise(r=>server.listen(0,"127.0.0.1",r));let b;try{
 const origin="http://127.0.0.1:"+server.address().port;
 b=await chromium.launch({executablePath:chrome,args:["--disable-background-networking"]});
 for(const touch of [false,true]){
   const page=await b.newPage({isMobile:touch,hasTouch:touch,viewport:touch?{width:390,height:780}:{width:1000,height:800}});
   const errors=[];page.on("pageerror",e=>errors.push(e.message));page.on("websocket",e=>errors.push(e.url()));
   await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():(errors.push(r.request().url()),r.abort()));
   await page.goto(origin+"/java-preview.html");
   const combo=page.getByRole("combobox",{name:"Lista Java"}),status=page.getByRole("status");
   const open=async f=>{await page.locator("#java-file").setInputFiles(f);await page.locator("#java-run").click();};
   const expect=async(index,labels)=>{
     await page.waitForFunction(i=>{const e=document.querySelector("#java-combo");return !e.disabled&&e.selectedIndex===i&&!e.parentElement.hasAttribute("aria-busy");},index);
     assert.deepEqual(await combo.locator("option").allTextContents(),labels);
   };
   await open(jar);await expect(0,["Uno","Dos","Tres"]);
   if(touch){await combo.tap();await combo.press("Escape");}
   await combo.focus();
   await combo.press("ArrowDown");await expect(1,["Uno","Dos","Tres"]);
   await combo.press("ArrowDown");await expect(0,["Uno","Dos","Tres"]);
   assert(await combo.evaluate(el=>document.activeElement===el));
   await open(plain);await expect(-1,["A","B","A"]);
   await combo.focus();await combo.press("End");await expect(0,["A","B","A"]);
   await open(rollback);await expect(1,["A","B"]);
   await combo.focus();await combo.press("ArrowUp");await status.getByText(/^No se pudo ejecutar:/).waitFor();
   assert(await page.locator("#java-swing").isHidden());
   assert.equal(await page.locator("#java-combo option").count(),0);
   await page.locator("#java-use-x11").check();await open(jar);
   await status.getByText("Ventana Java activa en X11 local.",{exact:true}).waitFor();
   await expect(0,["Uno","Dos","Tres"]);
   const x11=page.locator("#java-x11");
   const rect=await combo.boundingBox(),surface=await x11.boundingBox();
   assert(rect.x>=surface.x&&rect.y>=surface.y&&rect.x+rect.width<=surface.x+surface.width+1&&rect.y+rect.height<=surface.y+surface.height+1);
   assert.equal(await x11.getAttribute("aria-hidden"),"true");
   if(touch){await combo.tap();await combo.press("Escape");}
   await combo.focus();
   const wire=()=>x11.getAttribute("data-wire").then(Number);
   let before=await wire();
   await combo.press("ArrowDown");await expect(1,["Uno","Dos","Tres"]);assert.equal(await wire()-before,9);
   before=await wire();
   await combo.press("ArrowDown");await expect(0,["Uno","Dos","Tres"]);assert.equal(await wire()-before,9);
   assert(await combo.evaluate(e=>document.activeElement===e));
   // Home requests the already selected row: no host transaction. Java's
   // programmatic setSelectedIndex(0) would fire and select row 1.
   before=await wire();await combo.press("Home");await expect(0,["Uno","Dos","Tres"]);assert.equal(await wire(),before);
   // Leaving the select and pressing Enter on the hidden canvas must not
   // trigger an action. Refocus to continue keyboard input.
   await combo.press("Tab");await x11.focus();await x11.press("Enter");assert.equal(await wire(),before);
   await open(plain);await status.getByText("Ventana Java activa en X11 local.",{exact:true}).waitFor();
   await expect(-1,["A","B","A"]);
   await combo.focus();await combo.press("End");await expect(0,["A","B","A"]);
   await open(rollback);await status.getByText("Ventana Java activa en X11 local.",{exact:true}).waitFor();
   await expect(1,["A","B"]);
   await combo.focus();await combo.press("ArrowUp");await status.getByText(/^No se pudo ejecutar:/).waitFor();
   assert(await page.locator("#java-swing").isHidden());assert.equal(await page.locator("#java-combo option").count(),0);
   assert(!(await x11.isVisible()));
   // Switching back to HTML does not leave stale overlay state.
   await page.locator("#java-use-x11").uncheck();await open(jar);await expect(0,["Uno","Dos","Tres"]);
   assert.equal(await page.locator("#java-combo-group").evaluate(e=>e.parentElement.id),"java-swing");
   // The shared modified-UTF8 literal decoder now carries BMP and
   // supplementary Unicode labels from a real Java class into both modes.
   const unicodeLabels=["Árbol","日本語🙂","Árbol"];
   await open(unicode);await expect(-1,unicodeLabels);
   await combo.focus();await combo.press("End");await expect(0,unicodeLabels);
   await page.locator("#java-use-x11").check();await open(unicode);
   await status.getByText("Ventana Java activa en X11 local.",{exact:true}).waitFor();
   await expect(-1,unicodeLabels);await combo.focus();await combo.press("End");await expect(0,unicodeLabels);
   assert.deepEqual(errors,[]);await page.close();
   console.log("JAVA_JCOMBOBOX_CHROME_HTML_PRIVATE_X11_"+(touch?"TOUCH":"DESKTOP")+"_OK");
 }
 }finally{if(b)await b.close();server.close();}})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
