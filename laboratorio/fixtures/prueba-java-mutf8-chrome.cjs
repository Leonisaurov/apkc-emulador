// Usage: node prueba-java-mutf8-chrome.cjs dist chrome fixture-dir
const {chromium}=require("playwright"),assert=require("node:assert/strict"),http=require("node:http"),fs=require("node:fs"),path=require("node:path");
const [dist,chrome,fixture]=process.argv.slice(2);assert(dist&&chrome&&fixture);
const routes=new Set(["java-preview.html","java-preview.js","java-preview-worker.js","java-preview.css","wasm_exec.js","java-preview.wasm"]);
const types={".html":"text/html",".js":"application/javascript",".css":"text/css",".wasm":"application/wasm"};
const server=http.createServer((q,r)=>{const f=q.url.slice(1);if(q.method!=="GET"||!routes.has(f))return r.writeHead(404).end();r.writeHead(200,{"Content-Type":types[path.extname(f)]}).end(fs.readFileSync(path.join(dist,f)));});
const expected=fs.readFileSync(path.join(fixture,"jdk-valid.bin"),"utf8");
(async()=>{await new Promise(r=>server.listen(0,"127.0.0.1",r));let b;try{
 const origin="http://127.0.0.1:"+server.address().port;
 b=await chromium.launch({executablePath:chrome,args:["--disable-background-networking"]});
 for(const touch of [false,true]){
   const page=await b.newPage({isMobile:touch,hasTouch:touch,viewport:touch?{width:390,height:780}:{width:1000,height:800}});
   const errors=[];page.on("pageerror",e=>errors.push(e.message));page.on("websocket",e=>errors.push(e.url()));
   await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():(errors.push(r.request().url()),r.abort()));
   await page.goto(origin+"/java-preview.html");
   const status=page.getByRole("status"),output=page.locator("#java-output");
   async function open(n){
     await page.locator("#java-file").setInputFiles(path.join(fixture,"JavaPreviewModifiedUTF8"+n+".jar"));
     await page.locator("#java-run").click();
   }
   await open("");await status.getByText("Ejecución terminada.",{exact:true}).waitFor();
   assert.equal(await output.textContent(),expected);
   assert.equal(Buffer.from(await output.textContent(),"utf8").toString("hex"),Buffer.from(expected,"utf8").toString("hex"));
   const malformed=touch?["RawNul"]:["RawNul","InvalidContinuation","Overlong","StandardFourBytes","Truncated"];
   for(const n of malformed){
     await open(n);await status.getByText(/malformed JVM modified UTF-8/).waitFor();
     assert(await output.isHidden());assert.equal(await output.textContent(),"");
   }
   await open("Surrogate");await status.getByText(/unpaired UTF-16 surrogate/).waitFor();
   assert(await output.isHidden());assert.equal(await output.textContent(),"");
   assert.deepEqual(errors,[]);await page.close();
   console.log("JAVA_MUTF8_CHROME_EXACT_BYTES_AND_NEGATIVE_"+(touch?"TOUCH":"DESKTOP")+"_OK");
 }
 }finally{if(b)await b.close();server.close();}})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
