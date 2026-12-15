const {chromium}=require("playwright");
const assert=require("node:assert/strict"), fs=require("node:fs"), path=require("node:path");
const http=require("node:http"), crypto=require("node:crypto");
const bytes=Buffer.from("PK\x03\x04owned fixture bytes, no execution");
const pin=crypto.createHash("sha256").update(bytes).digest("hex");
let profile={}, demo=bytes, demoRequests=0;
const dir=path.resolve(__dirname,"..");
const server=http.createServer((q,r)=>{
  if(q.method!=="GET"){r.writeHead(405).end();return;}
  if(q.url==="/sizes"){
    r.writeHead(200,{"Content-Type":"application/json"}).end(JSON.stringify({kernel:1,boot:1,disk:1,...profile}));return;
  }
  if(q.url==="/fxcolor.jar"){
    demoRequests++;
    if(!demo){r.writeHead(404).end();return;}
    r.writeHead(200,{"Content-Type":"application/java-archive"});
    r.write(demo);r.end();return; // intentionally chunked; actual byte count must be bounded
  }
  if(q.url==="/libv86.js"){
    r.writeHead(200,{"Content-Type":"text/javascript"})
      .end("window.V86=class { constructor(opts){window.opts=opts; this.add_listener=()=>{}} };");return;
  }
  if(!/^\/$|^\/(local-jar-view\.js|local-jar-iso\.js|desktop-session\.js|desktop-panel\.js|local-jar\.css)$/.test(q.url)){
    r.writeHead(404).end();return;
  }
  const file=q.url==="/"? "local-jar-view.html" : q.url.slice(1);
  r.writeHead(200,{"Content-Type":file.endsWith(".html")?"text/html":file.endsWith(".css")?"text/css":"text/javascript"})
    .end(fs.readFileSync(path.join(dir,file)));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  const browser=await chromium.launch({executablePath:process.env.CHROME});
  try {
    const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
    const url="http://127.0.0.1:"+server.address().port;
    const mode=page.locator("#executable-mode"), button=page.getByRole("button",{name:"Abrir demo JavaFX"});
    await page.goto(url);
    await page.getByText("Selecciona un JAR de hasta 1 MiB.").waitFor();
    assert.equal(await mode.locator("option[value=javafx]").isDisabled(),true);
    profile={javafxSha256:pin, ttyVersion:1, elfSha256:"f".repeat(64)};
    await page.reload();
    await button.waitFor();
    assert.equal(await mode.inputValue(),"javafx");
    for(const legacy of ["jar","elf","terminal"])assert.equal(await mode.locator("option[value="+legacy+"]").isDisabled(),true);
    assert.equal(await page.locator("#jar-deps").isVisible(),false);
    const select=buffer=>page.getByLabel("JAR local",{exact:true}).setInputFiles({name:"fxcolor.jar",mimeType:"application/java-archive",buffer});
    await select(Buffer.concat([bytes,Buffer.from([0])]));
    await button.tap();
    await page.getByText("Este disco solo abre el demo JavaFX exacto con que se preparó.").waitFor();
    assert.equal(await page.evaluate(()=>typeof window.V86),"undefined");
    await select(bytes);
    await button.tap();
    await page.waitForFunction(()=>Boolean(window.opts));
    const opts=await page.evaluate(()=>window.opts);
    assert(opts.cmdline.includes(" apkc.javafx=1")&&!opts.cmdline.includes("apkc.terminal"));
    assert.equal(opts.net_device.type,"none");
    console.log("APKC_JAVAFX_PROFILE_CHOOSER_PIN_AND_DEFAULT_ISOLATION_OK");
    assert.equal(demoRequests,0,"legacy uploaded file never requests demo asset");
    profile={...profile,javafxDemoSize:bytes.length};
    await page.reload();
    await page.getByText("Abre el demo JavaFX incluido o selecciona su copia local.").waitFor();
    assert.equal(demoRequests,0,"loading the page does not fetch or execute the demo");
    assert.equal(await page.evaluate(()=>typeof window.V86),"undefined");
    await button.tap();
    await page.waitForFunction(()=>Boolean(window.opts));
    assert.equal(demoRequests,1);
    assert.match(await page.evaluate(()=>opts.cmdline),/apkc\.javafx=1/);
    assert.equal(await page.evaluate(()=>opts.net_device.type),"none");
    await page.reload();
    await page.getByText("Abre el demo JavaFX incluido o selecciona su copia local.").waitFor();
    await select(Buffer.from(bytes).fill(0,4,5));
    const beforeWrongFile=demoRequests;
    await button.tap();
    await page.getByText("Ese archivo no coincide con el demo de este disco. Pulsa Abrir demo JavaFX para usar el incluido.").waitFor({timeout:3000});
    assert.equal(demoRequests,beforeWrongFile,"rejecting a chosen file must never execute the fallback automatically");
    assert.equal(await page.evaluate(()=>typeof window.V86),"undefined");
    assert.equal(await page.locator("#jar-file").inputValue(),"");
    await button.tap();
    await page.waitForFunction(()=>Boolean(window.opts));
    assert.equal(demoRequests,beforeWrongFile+1);
    console.log("APKC_JAVAFX_TACTILE_WRONG_LOCAL_FILE_RECOVERS_WITH_EXPLICIT_RETRY_OK");
    for (const bad of [Buffer.from(bytes).fill(0,4,5),Buffer.concat([bytes,Buffer.of(5)]),null]) {
      demo=bad;
      await page.reload();
      await page.getByText("Abre el demo JavaFX incluido o selecciona su copia local.").waitFor();
      const prior=demoRequests;
      await button.tap();
      await page.getByText("El demo incluido no coincide con este disco o no está disponible. Selecciona su fxcolor.jar local.").waitFor();
      assert.equal(demoRequests,prior+1);
      assert.equal(await page.evaluate(()=>typeof window.V86),"undefined");
      await select(bytes);
      await button.tap();
      await page.waitForFunction(()=>Boolean(window.opts));
      assert.equal(demoRequests,prior+1,"manual fallback does not re-request invalid asset");
    }
    console.log("APKC_JAVAFX_TACTILE_ONE_TAP_PINNED_DEMO_AND_MANUAL_FALLBACK_OK");
  }finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;}).finally(()=>server.close());
