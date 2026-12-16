"use strict";
const assert=require("node:assert/strict"),crypto=require("node:crypto"),fs=require("node:fs"),path=require("node:path");
const {chromium}=require("playwright");
const [origin,bundle,layout]=process.argv.slice(2);
assert(layout===undefined||layout==="expand","unknown layout variant");
assert(bundle&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin),"usage: node probar.cjs http://127.0.0.1:PORT bundle-dir");
const [main,dependency]=["lanterna-list.jar","lanterna-original.jar"].map(n=>path.join(bundle,n));
const hash=file=>crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex");
assert.equal(hash(dependency),"6bd4a2bcd65731f06a865622803a03362b7e36ac1e2d9a1c8f4d2ee69c89e64a");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:390,height:820},hasTouch:true,isMobile:true});
  const forbidden=[],errors=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>forbidden.push(w.url()));
  await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
    forbidden.push(q.method()+" "+q.url());
    return r.abort();
  });
  const grid=page.locator(".apkc-terminal-grid");
  const waitText=async(text,timeout)=>page.waitForFunction(text=>{
    const grid=document.querySelector(".apkc-terminal-grid");
    return grid&&!grid.closest("[hidden]")&&grid.textContent.includes(text);
  },text,{timeout});
  try{
    await page.goto(origin+"/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(main);
    await page.getByLabel("Bibliotecas JAR (opcional)",{exact:true}).setInputFiles(dependency);
    await page.getByRole("button",{name:"Abrir consola",exact:true}).tap();
    await waitText("ARCHIVO-VIVO",220000);
    // Lanterna sends border and body as different UART chunks. The title
    // alone does not establish a complete first frame.
    await waitText("01-ALFA",15000);
    await waitText("03-CHARLIE",15000);
    const before=await grid.textContent();
    assert.match(before,/01-ALFA/);
    assert.doesNotMatch(before,/06-LIMA|DETALLE-|DESTINO-CONFIRMADO/);
    console.log("LANTERNA_VISIBLE_INITIAL_LIST_NOT_SIXTH");
    for(let i=0;i<5;i++)await page.getByRole("button",{name:"Flecha abajo",exact:true}).tap();
    await waitText("06-LIMA",20000);
    console.log("LANTERNA_TACTILE_SCROLL_REVEALED_SIXTH");
    assert.doesNotMatch(await grid.textContent(),/DETALLE-|DESTINO-CONFIRMADO/);
    await page.locator("#terminal-enter").tap();
    await waitText("DETALLE-06-LIMA",20000);
    console.log("LANTERNA_MODAL_ACTUAL_SIXTH_SELECTION");
    assert.doesNotMatch(await grid.textContent(),/DESTINO-CONFIRMADO/);
    if(layout==="expand"){
      const status=()=>page.evaluate(()=>document.querySelector("#status")?.textContent);
      const previousStatus=await status();
      await page.getByRole("button",{name:"Ampliar terminal",exact:true}).tap();
      await page.waitForFunction(()=>document.body.classList.contains("terminal-expanded-page"));
      await waitText("DETALLE-06-LIMA",15000);
      await page.setViewportSize({width:700,height:394});
      await waitText("DETALLE-06-LIMA",15000);
      assert.doesNotMatch(await grid.textContent(),/DESTINO-CONFIRMADO/);
      await page.getByRole("button",{name:"Reducir terminal",exact:true}).tap();
      await page.waitForFunction(()=>!document.body.classList.contains("terminal-expanded-page"));
      await page.setViewportSize({width:390,height:820});
      await waitText("DETALLE-06-LIMA",15000);
      assert.equal(await status(),previousStatus);
      console.log("LANTERNA_MODAL_SURVIVES_EXPANSION_LANDSCAPE_AND_RETURN");
    }
    await page.locator("#terminal-enter").tap();
    await waitText("DESTINO-CONFIRMADO:06-LIMA",25000);
    await page.getByText("La consola Java terminó. Código: 0.",{exact:true}).waitFor({timeout:25000});
    const serial=await page.evaluate(()=>window.serial||"");
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
      "APKC_LOCAL_JAR_CONTROLLING_TTY_READY","APKC_LOCAL_JAR_LOCAL_LIBRARIES 1","APKC_LOCAL_JAR_SHA256 "+hash(main)])assert(serial.includes(marker),marker);
    assert.deepEqual([errors,forbidden],[[],[]]);
    console.log("APKC_LANTERNA_ORIGINAL_CLASSES_SCROLL_LIST_NESTED_CONFIRMATION_TOUCH_AND_EXIT0_OK",hash(main),hash(dependency));
  }catch(e){
    console.error("LANTERNA_GUEST_CONTEXT",await page.evaluate(()=>({
      status:document.querySelector("#status")?.textContent,
      serial:(window.serial||"").slice(-2200),screen:document.querySelector(".apkc-terminal-grid")?.textContent?.trim()
    })).catch(()=>null),errors,forbidden);
    throw e;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
