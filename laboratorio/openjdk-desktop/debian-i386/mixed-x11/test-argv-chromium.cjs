// Optional integration proof: requires a staged new disk, Chromium and playwright.
// On-device launch of a synthetic trusted JAR through the ordinary chooser.
"use strict";
const assert=require("node:assert/strict");
const fs=require("node:fs"),crypto=require("node:crypto");
const {chromium}=require("playwright");
const [origin,jar]=process.argv.slice(2);
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin),"loopback origin and authored witness JAR required");
const digest=crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
  const errors=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>errors.push(w.url()));
  await page.route("**/*",route=>{
    const request=route.request();
    if(request.method()==="GET"&&request.url().startsWith(origin+"/java-desktop/")&&!request.postData())
      return route.continue();
    errors.push(request.method()+" "+request.url()); return route.abort();
  });
  const text=()=>page.locator("#terminal-surface").textContent();
  async function enter(value){
    if(!await page.locator("#terminal-manual-text").evaluate(e=>e.open))
      await page.locator("#terminal-manual-text > summary").tap();
    await page.locator("#terminal-text").fill(value);
    await page.locator("#terminal-send").tap();
    await page.locator("#terminal-enter").tap();
  }
  try{
    await page.goto(origin+"/java-desktop/");
    await page.waitForFunction(()=>document.querySelector("#executable-mode").value==="mixed" &&
      !document.querySelector("#launch-args-panel").hidden);
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.locator("#launch-args-panel summary").tap();
    await page.locator("#launch-args").fill("--open\n dos palabras \nMéxico🙂\n@archivo\n-Xmx2m\n\nfinal");
    await page.locator("#boot-jar").tap();
    await page.waitForFunction(()=>/APKC_ARGV_PTY_PID=\d+|La consola Java terminó|El invitado rechazó/.test(
      (document.querySelector("#terminal-surface")?.textContent??"") + document.querySelector("#status").textContent
    ),undefined,{timeout:230000});
    assert.match(await text(),/APKC_ARGV_PTY_PID=\d+/);
    assert(await page.locator("#openjdk").isHidden(),"must start in the terminal");
    const p=(await text()).match(/APKC_ARGV_PTY_PID=(\d+)/)[1];
    const serial=await page.evaluate(()=>window.serial);
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_SHA256 "+digest,"APKC_LOCAL_JAR_STARTED_AS_UID_1000",
      "APKC_LOCAL_JAR_ARGV_VALIDATED","APKC_LOCAL_JAR_MIXED_X11_V1"]) assert(serial.includes(marker),marker);
    console.log("APKC_MIXED_ARGV_EXACT_IN_LIVE_PTY",p);
    await enter("mostrar");
    await page.waitForFunction(()=>{
      const c=document.querySelector("#openjdk");
      if(c.hidden)return false;
      const d=c.getContext("2d").getImageData(0,0,c.width,c.height).data;
      let count=0;
      for(let i=0;i<d.length;i+=4)if(d[i]===45&&d[i+1]===202&&d[i+2]===107&&++count===500)return true;
      return false;
    },undefined,{timeout:150000});
    assert(await page.locator("#guest-terminal").isHidden());
    await page.locator("#toggle-mixed-view").tap();
    await page.getByText("APKC_ARGV_GUI_PID="+p,{exact:true}).waitFor();
    assert.match(await text(),new RegExp("APKC_ARGV_PTY_PID="+p));
    await enter("cerrar");
    await page.getByText("APKC_ARGV_EXIT_PID="+p,{exact:true}).waitFor();
    await page.waitForFunction(()=>document.querySelector("#status").textContent.includes("Código: 0"));
    assert.deepEqual(errors,[]);
    console.log("APKC_MIXED_ARGV_REAL_V86_UTF8_LITERAL_CLI_TO_SWING_AND_SAME_PTY_OK",digest);
  }catch(e){console.error(await text(),(await page.evaluate(()=>window.serial||"")).slice(-2200),errors);throw e;}
  finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
