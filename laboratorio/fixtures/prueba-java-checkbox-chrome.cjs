// Java 8 JARs compiled with JDK 17, actual WASM and browser in both profiles.
const {chromium}=require("playwright"),assert=require("node:assert/strict");
const fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const [dist,chrome,jar,plain,reject]=process.argv.slice(2);
assert(dist&&chrome&&jar&&plain&&reject);
const types={".html":"text/html",".js":"application/javascript",".css":"text/css",".wasm":"application/wasm"};
const routes=new Set(["java-preview.html","java-preview.js","java-preview-worker.js","java-preview.css","wasm_exec.js","java-preview.wasm"]);
const server=http.createServer((q,r)=>{
  const file=q.url.slice(1);
  if(q.method!=="GET"||!routes.has(file))return r.writeHead(404).end();
  r.writeHead(200,{"Content-Type":types[path.extname(file)],"Cache-Control":"no-store"}).end(fs.readFileSync(path.join(dist,file)));
});
(async()=>{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  let browser;
  try{
    browser=await chromium.launch({executablePath:chrome,args:["--disable-background-networking"]});
    const origin="http://127.0.0.1:"+server.address().port;
    for(const touch of [false,true]){
      const page=await browser.newPage(touch?{isMobile:true,hasTouch:true,viewport:{width:360,height:720}}:{viewport:{width:1000,height:800}});
      const errors=[];page.on("pageerror",e=>errors.push(e.message));page.on("websocket",ws=>errors.push(ws.url()));
      await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():(errors.push(r.request().url()),r.abort()));
      const press=loc=>touch?loc.tap():loc.click();
      await page.goto(origin+"/java-preview.html");
      const panel=page.locator("#java-swing"),status=page.getByRole("status"),checkbox=page.locator("#java-checkbox"),x11=page.locator("#java-x11");
      async function open(file){
        await page.locator("#java-file").setInputFiles(file);
        await press(page.getByRole("button",{name:"Ejecutar"}));
      }
      const expectBox=async(selected,label)=>{
        await panel.getByRole("checkbox",{name:label,exact:true,checked:selected}).waitFor();
        assert(await checkbox.isChecked()===selected);
      };
      await open(jar);await expectBox(true,"Activado");
      await press(checkbox);await expectBox(false,"Desactivado");
      await checkbox.focus();await checkbox.press("Space");await expectBox(true,"Activado");
      await open(plain);await expectBox(true,"Opcion");await press(checkbox);await expectBox(false,"Opcion");
      await open(reject);await expectBox(true,"Sin cambios");await press(checkbox);
      await status.getByText(/^No se pudo ejecutar:/).waitFor();
      assert(await panel.isHidden());assert.equal(await page.locator("#java-checkbox-label").textContent(),"");
      await press(page.locator("#java-use-x11"));
      const before=async()=>x11.evaluate(el=>Number(el.dataset.wire));
      const expectX=async(selected,label)=>panel.getByRole("checkbox",{name:label,exact:true,checked:selected}).waitFor();
      await open(jar);await expectX(true,"Activado");
      assert(await checkbox.isHidden());assert.equal(await before(),13);
      await x11.focus();await x11.press("Enter");assert.equal(await before(),13);
      await press(x11);await expectX(false,"Desactivado");assert.equal(await before(),21);
      await x11.focus();await x11.press("Space");await expectX(true,"Activado");assert.equal(await before(),29);
      await open(plain);await expectX(true,"Opcion");
      await press(x11);await expectX(false,"Opcion");
      await open(reject);await expectX(true,"Sin cambios");await press(x11);
      await status.getByText(/^No se pudo ejecutar:/).waitFor();assert(await panel.isHidden());
      assert.deepEqual(errors,[]);
      console.log("APKC_WASM_JCHECKBOX_REAL_JAR_HTML_X11_AND_ROLLBACK_OK touch="+touch);
      await page.close();
    }
  }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
