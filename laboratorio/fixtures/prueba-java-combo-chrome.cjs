const {chromium}=require("playwright"),assert=require("node:assert/strict"),http=require("node:http"),fs=require("node:fs"),path=require("node:path");
const [dist,chrome,jar,plain,rollback]=process.argv.slice(2);assert(dist&&chrome&&jar&&plain&&rollback);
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
   await status.getByText(/JComboBox is supported in HTML preview only/).waitFor();
   assert(await page.locator("#java-swing").isHidden());
   assert.deepEqual(errors,[]);await page.close();
   console.log("JAVA_JCOMBOBOX_CHROME_HTML_"+(touch?"TOUCH":"DESKTOP")+"_OK");
 }
 }finally{if(b)await b.close();server.close();}})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
