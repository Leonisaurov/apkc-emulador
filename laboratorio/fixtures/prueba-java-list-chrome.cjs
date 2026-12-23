const {chromium}=require("playwright"),assert=require("node:assert/strict"),http=require("node:http"),fs=require("node:fs"),path=require("node:path");
const [dist,chrome,fixtures]=process.argv.slice(2);
const routes=new Set(["java-preview.html","java-preview.js","java-preview-worker.js","java-preview.css","wasm_exec.js","java-preview.wasm"]);
const types={".html":"text/html",".js":"application/javascript",".css":"text/css",".wasm":"application/wasm"};
const server=http.createServer((q,r)=>{const f=q.url.slice(1);if(q.method!=="GET"||!routes.has(f))return r.writeHead(404).end();r.writeHead(200,{"Content-Type":types[path.extname(f)]}).end(fs.readFileSync(path.join(dist,f)));});
(async()=>{await new Promise(r=>server.listen(0,"127.0.0.1",r));let b;try{
 const origin="http://127.0.0.1:"+server.address().port;
 b=await chromium.launch({executablePath:chrome,args:["--disable-background-networking"]});
 for(const mobile of [false,true]){
 const p=await b.newPage(mobile?{viewport:{width:390,height:844},hasTouch:true,isMobile:true}:{viewport:{width:1000,height:800}});
 await p.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():r.abort());
 await p.goto(origin+"/java-preview.html");
 const errors=[];p.on("pageerror",e=>errors.push(e.message));p.on("websocket",e=>errors.push(e.url()));
 const status=p.getByRole("status"),list=p.locator("#java-combo");
 const load=async(n,x11=false)=>{await p.reload();await p.locator("#java-file").setInputFiles(path.join(fixtures,n+".jar"));if(x11)await p.locator("#java-use-x11").check();await p.locator("#java-run").click();};
 const choose=async(n,want)=>{await list.focus();await list.press(n===0?"Home":n===2?"End":"ArrowDown");await p.waitForFunction(([n])=>{const e=document.querySelector("#java-combo");return e.selectedIndex===n&&!document.querySelector("#java-combo-group").hasAttribute("aria-busy")},[want]);};
 await load("JavaPreviewList");await list.waitFor();
 assert.equal(await list.evaluate(e=>e.size),3);assert.equal(await list.evaluate(e=>e.selectedIndex),-1);
 assert.deepEqual(await list.locator("option").allTextContents(),["Alpha","Beta","Alpha"]);
 if(mobile){const box=await list.boundingBox();await p.touchscreen.tap(box.x+box.width/2,box.y+box.height/6);await p.waitForFunction(()=>document.querySelector("#java-combo").selectedIndex===0&&!document.querySelector("#java-combo-group").hasAttribute("aria-busy"));}else await choose(0,0);await choose(2,1);
 await load("JavaPreviewListClear");await list.waitFor();assert.equal(await list.evaluate(e=>e.selectedIndex),1);await choose(2,-1);
 await load("JavaPreviewListRollback");await list.waitFor();await list.focus();await list.press("End");await status.getByText(/^No se pudo ejecutar:/).waitFor();assert(await list.isHidden());
 await load("JavaPreviewListIncomplete");await status.getByText(/^No se pudo ejecutar:/).waitFor();
 await load("JavaPreviewList",true);await status.getByText(/^No se pudo ejecutar:/).waitFor();assert.match(await status.textContent(),/JList is supported in HTML preview only/);
 assert.deepEqual(errors,[]);
 console.log("JLIST_CHROME_"+(mobile?"TOUCH":"DESKTOP")+"_PASS");
 await p.close();
 }
 }finally{if(b)await b.close();server.close();}})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
