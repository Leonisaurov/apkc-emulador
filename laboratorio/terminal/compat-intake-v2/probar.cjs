"use strict";
const assert=require("node:assert/strict"),fs=require("node:fs"),crypto=require("node:crypto");
const {chromium}=require("playwright");
const [standard,v2,jar]=process.argv.slice(2);
const loopback=/^http:\/\/127\.0\.0\.1:\d+$/;
assert(jar&&loopback.test(standard)&&loopback.test(v2)&&standard!==v2);
const bytes=fs.readFileSync(jar),hash=crypto.createHash("sha256").update(bytes).digest("hex");
assert(bytes.length>1024*1024&&bytes.length<=2*1024*1024,"main JAR must require v2 and remain below its cap");
const expected=crypto.createHash("sha256").update(Buffer.from(Array.from({length:1572864},(_,i)=>i&255))).digest("hex");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  async function setup(origin,allowBoot) {
    const page=await browser.newPage({viewport:{width:390,height:844},hasTouch:true,isMobile:true});
    const requests=[],errors=[],forbidden=[];
    page.on("pageerror",e=>errors.push(e.message));
    page.on("websocket",w=>forbidden.push(w.url()));
    await page.route("**/*",r=>{
      const q=r.request();
      requests.push(q.url());
      const bootAsset=/\/(?:guest-(?:disk|initrd|kernel)|libv86\.js|v86\.wasm|seabios\.bin|vgabios\.bin)$/.test(q.url());
      if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null&&
          (allowBoot||!bootAsset))return r.continue();
      forbidden.push(q.method()+" "+q.url());return r.abort();
    });
    await page.goto(origin+"/java-desktop/");
    await page.waitForFunction(n=>document.querySelector("#executable-mode")?.value==="mixed" &&
        document.querySelector("#status")?.textContent.includes("hasta "+n+" MiB"),allowBoot?2:1);
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    return {page,requests,errors,forbidden};
  }
  let active;
  try{
    const negative=active=await setup(standard,false);
    await negative.page.getByRole("button",{name:"Abrir JAR",exact:true}).tap();
    await negative.page.getByText(/El archivo debe tener como máximo 1 MiB\./).waitFor({timeout:10000});
    assert.deepEqual([negative.errors,negative.forbidden],[[],[]]);
    assert((await negative.page.evaluate(()=>window.serial||""))==="","standard rejection cannot reach a guest");
    console.log("APKC_STANDARD_CHOOSER_REJECTS_EXACT_WIDE_JAR_BEFORE_GUEST_OK",bytes.length,hash);
    await negative.page.close();

    const positive=active=await setup(v2,true);
    const page=positive.page;
    await page.getByRole("button",{name:"Abrir JAR",exact:true}).tap();
    const grid=page.locator(".apkc-terminal-grid");
    await page.waitForFunction(()=>{
      const t=document.querySelector(".apkc-terminal-grid");
      return (t?.textContent||"").includes("APKC-V2-RECURSO:1572864:") ||
        (document.querySelector("#status")?.textContent||"").includes("La consola Java terminó");
    },undefined,{timeout:220000});
    await page.getByText("La consola Java terminó. Código: 0.",{exact:true}).waitFor({timeout:25000});
    assert.match(await grid.textContent(),new RegExp("APKC-V2-RECURSO:1572864:"+expected));
    assert(await page.locator("#openjdk").isHidden(),"a TUI must stay in the console in mixed mode");
    const serial=await page.evaluate(()=>window.serial||"");
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
      "APKC_LOCAL_JAR_CONTROLLING_TTY_READY","APKC_LOCAL_JAR_MIXED_X11_V1","APKC_LOCAL_JAR_INTAKE_V2",
      "APKC_LOCAL_JAR_SHA256 "+hash])assert(serial.includes(marker),marker);
    assert.deepEqual([positive.errors,positive.forbidden],[[],[]]);
    console.log("APKC_MIXED_V2_GUEST_LARGE_STORED_RESOURCE_MATCHES_CLEAN_EXIT0_OK",bytes.length,hash,expected);
  }catch(error){
    if(active)console.error("V2_GUEST_CONTEXT",await active.page.evaluate(()=>({
       status:document.querySelector("#status")?.textContent, serial:(window.serial||"").slice(-2400),
       screen:document.querySelector(".apkc-terminal-grid")?.textContent.trim()
    })).catch(()=>null),active.errors,active.forbidden);
    throw error;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
