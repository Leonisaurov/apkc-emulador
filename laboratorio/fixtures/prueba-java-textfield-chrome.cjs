// Usage: node prueba-java-textfield-chrome.cjs dist chrome field.jar plain.jar rollback.jar
const {chromium}=require("playwright");
const assert=require("node:assert/strict");
const http=require("node:http");
const fs=require("node:fs");
const path=require("node:path");
const [dist,binary,field,plain,rollback]=process.argv.slice(2);
assert(dist&&binary&&field&&plain&&rollback);
const types={".html":"text/html",".js":"application/javascript",".css":"text/css",".wasm":"application/wasm"};
const routes=new Set(["java-preview.html","java-preview.js","java-preview.css","java-preview-worker.js","wasm_exec.js","java-preview.wasm"]);
const server=http.createServer((req,res)=>{
  const file=req.url.slice(1);
  if(req.method!=="GET"||!routes.has(file))return void res.writeHead(404).end();
  res.writeHead(200,{"Content-Type":types[path.extname(file)]});
  res.end(fs.readFileSync(path.join(dist,file)));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  const origin="http://127.0.0.1:"+server.address().port;
  const browser=await chromium.launch({executablePath:binary,args:["--disable-background-networking"]});
  try {
    for(const mobile of [false,true]){
      const context=await browser.newContext({serviceWorkers:"block",isMobile:mobile,hasTouch:mobile,viewport:mobile?{width:390,height:780}:{width:1000,height:800}});
      const blocked=[],errors=[];
      await context.route("**/*",route=>{
        if(!route.request().url().startsWith(origin+"/")||route.request().method()!=="GET"){blocked.push(route.request().url());return route.abort();}
        return route.continue();
      });
      const page=await context.newPage();
      page.on("pageerror",e=>errors.push(e.message));
      await page.goto(origin+"/java-preview.html");
      const status=page.getByRole("status"),input=page.getByRole("textbox",{name:"Campo de texto Java"});
      const open=async name=>{
        await page.locator('input[type="file"]').setInputFiles(name);
        await page.getByRole("button",{name:"Ejecutar"}).click();
      };
      const waitValue=async value=>{
        await page.waitForFunction(value=>{
          const el=document.querySelector("#java-text-field");return !el.readOnly&&el.value===value;
        },value);
      };
      await open(field);await status.getByText("Ventana Java activa.",{exact:true}).waitFor();
      await waitValue("inicio");assert(await input.isVisible());
      if(mobile)await input.tap();
      await input.fill("edición");await input.press("Tab");await waitValue("edición");
      // Blurring is not a submission. Enter invokes the verified Java callback.
      await input.focus();await input.press("Enter");await waitValue("enviado:edición:mutado");
      assert(await input.evaluate(el=>document.activeElement===el));
      await input.fill("");await input.press("Enter");await waitValue("enviado::mutado");
      assert(await input.evaluate(el=>document.activeElement===el));
      await open(plain);await status.getByText("Ventana Java activa.",{exact:true}).waitFor();
      await waitValue("hola");await input.fill("mundo");await input.press("Enter");await waitValue("mundo");
      await open(rollback);await status.getByText("Ventana Java activa.",{exact:true}).waitFor();
      await waitValue("original");
      await input.fill("nueva");await input.press("Enter");
      await status.getByText(/^No se pudo ejecutar:/).waitFor();
      assert(!(await page.locator("#java-text-field").isVisible()));assert.equal(await page.locator("#java-text-field").inputValue(),"");
      await page.locator("#java-use-x11").check();
      await open(field);await status.getByText(/JTextField is supported in HTML preview only/).waitFor();
      assert(!(await input.isVisible()));
      assert.deepEqual(errors,[]);assert.deepEqual(blocked,[]);
      await context.close();
      console.log("JAVA_JTEXTFIELD_CHROME_"+(mobile?"MOBILE":"DESKTOP")+"_OK");
    }
  }finally{await browser.close();server.close();}
})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
