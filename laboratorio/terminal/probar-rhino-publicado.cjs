"use strict";
const assert=require("node:assert/strict");
const crypto=require("node:crypto");
const fs=require("node:fs");
const {chromium}=require("playwright");

const [origin,jar]=process.argv.slice(2);
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin),
  "usage: http://127.0.0.1:port /path/to/unchanged/js-1.7R2.jar");
const bytes=fs.readFileSync(jar);
const digest=crypto.createHash("sha256").update(bytes).digest("hex");
assert.equal(bytes.length,871260,"unexpected upstream artifact size");
assert.equal(digest,"27bd29f36b9b483b64bc7e113c7990f3561d117206e25eac17aa00fb8ceb3551","unexpected upstream artifact");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
  const blocked=[],errors=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>blocked.push(w.url()));
  await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
    blocked.push(q.method()+" "+q.url());return r.abort();
  });
  const waitRow=want=>page.waitForFunction(expected=>Array.from(document.querySelectorAll(".apkc-terminal-row"))
    .some(row=>row.textContent.trim()===expected),want,{timeout:35000});
  const baseline=process.env.APKC_EXPECT_RHINO_LIMIT==="1";
  const field=page.getByLabel("Escribir en la consola",{exact:true});
  const runLine=async line=>{
    await field.fill(line);
    await page.getByRole("button",{name:"Enviar texto",exact:true}).tap();
    await page.locator("#terminal-enter").tap();
  };
  const info=()=>page.evaluate(()=>({status:document.querySelector("#status")?.textContent,serial:(window.serial||"").slice(-1500)}));
  const pulse=setInterval(()=>info().then(s=>console.log("RHINO_PROGRESS",s.status,s.serial.slice(-280))).catch(()=>{}),15000);
  try{
    await page.goto(origin+"/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.getByRole("button",{name:"Abrir consola",exact:true}).tap();
    await page.waitForFunction(()=>{
      const status=document.querySelector("#status")?.textContent??"";
      return document.querySelector(".apkc-terminal-grid")?.textContent.includes("js>") ||
        status.startsWith("El entorno aislado rechazó") ||
        status.startsWith("La consola Java terminó.");
    },undefined,{timeout:220000});
    const {serial}=await info();
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_SHA256 "+digest,"APKC_LOCAL_JAR_UID_CAPS_GUARD_OK"]){
      assert(serial.includes(marker),marker);
    }
    if(baseline){
      assert(serial.includes("APKC_LOCAL_JAR_REJECTED bundle"));
      assert(!serial.includes("APKC_LOCAL_JAR_STARTED_AS_UID_1000"));
      assert.deepEqual([errors,blocked],[[],[]]);
      console.log("APKC_OFFICIAL_RHINO_1_7R2_BASELINE_BUNDLE_REJECTED_BEFORE_RUN_OK",digest);
      return;
    }
    assert(serial.includes("APKC_LOCAL_JAR_STARTED_AS_UID_1000"),serial);
    await page.getByRole("region",{name:"Terminal Java"}).getByText(/js>/).first().waitFor();
    assert.equal(await page.locator("#openjdk").isVisible(),false);
    await runLine("6*7");
    await waitRow("42");
    await runLine('print("hola, " + "México")');
    await waitRow("hola, México");
    await runLine("quit()");
    await page.getByText("La consola Java terminó. Código: 0.",{exact:true}).waitFor({timeout:35000});
    assert.equal(await page.locator("#terminal-input").isVisible(),false);
    await waitRow("hola, México");
    assert.deepEqual([errors,blocked],[[],[]]);
    console.log("APKC_OFFICIAL_RHINO_1_7R2_UNMODIFIED_PTY_ARITHMETIC_UTF8_EXIT0_OK",digest);
  }catch(error){
    console.error("RHINO_FAIL",await info().catch(()=>({state:"browser page unavailable"})),errors,blocked);
    throw error;
  }finally{clearInterval(pulse);await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
