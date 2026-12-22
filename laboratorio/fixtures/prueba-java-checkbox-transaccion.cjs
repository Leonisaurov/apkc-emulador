const {chromium}=require("playwright"),assert=require("node:assert/strict"),http=require("node:http"),fs=require("node:fs"),path=require("node:path");
const lab=process.argv[2],browserBin=process.argv[3];
const server=http.createServer((q,r)=>{const f=q.url.slice(1); if(!["java-preview.html","java-preview.css","java-preview.js"].includes(f))return r.writeHead(404).end();r.writeHead(200,{"Content-Type":f.endsWith(".html")?"text/html":f.endsWith(".css")?"text/css":"text/javascript"}).end(fs.readFileSync(path.join(lab,f)));});
(async()=>{await new Promise(r=>server.listen(0,"127.0.0.1",r));let browser;try{
browser=await chromium.launch({executablePath:browserBin,args:["--disable-background-networking"]});
const page=await browser.newPage();await page.addInitScript(()=>{
window.clicks=0;window.Worker=class {
 postMessage(msg){if(msg==="click"){clicks++;window.pending=this;return;}
 queueMicrotask(()=>this.onmessage({data:{swing:{title:"Test",button:"On",checkbox:true,selected:true,interactive:true,width:0,height:0}}}));}
 terminate(){}
};
window.finish=()=>pending.onmessage({data:{swing:{title:"Test",button:"Off",checkbox:true,selected:false,interactive:true,width:0,height:0}}});
});
await page.goto("http://127.0.0.1:"+server.address().port+"/java-preview.html");
await page.locator("#java-file").setInputFiles({name:"test.jar",mimeType:"application/java-archive",buffer:Buffer.from([1])});await page.locator("#java-run").click();
const box=page.locator("#java-checkbox");
await box.waitFor();assert(await box.isChecked());
await box.click();assert(await box.isChecked());assert.equal(await page.evaluate(()=>clicks),1);
await box.press("Space");assert(await box.isChecked());assert.equal(await page.evaluate(()=>clicks),1);
assert(await box.evaluate(b=>document.activeElement===b));
await page.evaluate(()=>finish());assert(!await box.isChecked());assert(await box.evaluate(b=>document.activeElement===b));
console.log("APKC_CHECKBOX_HTML_TRANSACTION_AND_FOCUS_STUB_OK");
}finally{await browser?.close();await new Promise(r=>server.close(r));}})().catch(e=>{console.error(e);process.exitCode=1});
