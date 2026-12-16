"use strict";
const assert = require("node:assert/strict");
const {chromium} = require("playwright");
const [origin, jar] = process.argv.slice(2);
assert(jar && /^http:\/\/127\.0\.0\.1:\d+$/.test(origin),
       "usage: http://127.0.0.1:port /path/to/recovery.jar");
(async () => {
  const browser = await chromium.launch({executablePath:process.env.CHROME || undefined,
    args:["--disable-background-networking"]});
  const page = await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
  const blocked=[], errors=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>blocked.push(w.url()));
  await page.route("**/*", r => {
    const q = r.request();
    if (q.method()==="GET" && q.url().startsWith(origin+"/java-desktop/") && q.postData()===null)
      return r.continue();
    blocked.push(q.method()+" "+q.url());
    return r.abort();
  });
  const screen = () => page.locator(".apkc-terminal-grid").textContent();
  const waitScreen = (text, timeout=20000) => page.waitForFunction(s =>
    document.querySelector(".apkc-terminal-grid")?.textContent.includes(s),text,{timeout});
  const send = async value => {
    await page.getByLabel("Escribir en la consola",{exact:true}).fill(value);
    await page.getByRole("button",{name:"Enviar texto",exact:true}).tap();
    await page.locator("#terminal-enter").tap();
  };
  try {
    await page.goto(origin+"/java-desktop/");
    await page.waitForFunction(()=>document.querySelector("#executable-mode").value==="mixed");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.getByRole("button",{name:"Abrir JAR",exact:true}).tap();
    await waitScreen("RECOVERY BEFORE PID ",220000);
    const pid = (await screen()).match(/RECOVERY BEFORE PID (\d+)/)[1];
    await send("abrir");
    await page.waitForFunction(()=>{
      const c=document.querySelector("#openjdk");
      if(c.hidden)return false;
      const [r,g,b,a]=c.getContext("2d").getImageData(100,100,1,1).data;
      return r===194 && g===49 && b===190 && a===255;
    },undefined,{timeout:140000});
    assert(await page.locator("#guest-terminal").isHidden());
    await page.locator("#openjdk").tap({position:{x:55,y:53}});
    await page.locator("#guest-terminal").waitFor({timeout:30000});
    assert(await page.locator("#openjdk").isHidden());
    const serial=await page.evaluate(()=>window.serial);
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_CONTROLLING_TTY_READY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
      "APKC_LOCAL_JAR_MIXED_X11_V1","APKC_LOCAL_JAR_WINDOW_MAPPED","APKC_QA_CAPTURE_HALT_73",
      "APKC_LOCAL_JAR_DISPLAY_FAILED"])assert(serial.includes(marker),marker);
    assert(serial.indexOf("APKC_QA_CAPTURE_HALT_73")<serial.indexOf("APKC_LOCAL_JAR_DISPLAY_FAILED"));
    assert.equal((serial.match(/APKC_LOCAL_JAR_MIXED_X11_V1/g)||[]).length,1);
    assert.match(await page.locator("#status").textContent(),/consola Java sigue activa/);
    await waitScreen("RECOVERY GUI PID "+pid);
    assert((await screen()).includes("RECOVERY BEFORE PID "+pid));
    await send("Después");
    await waitScreen("RECOVERY AFTER PID "+pid);
    await page.getByText("La consola Java terminó. Código: 0.",{exact:true}).waitFor();
    assert((await screen()).includes("RECOVERY BEFORE PID "+pid));
    assert.deepEqual([blocked,errors],[[],[]]);
    console.log("APKC_REAL_MIXED_CAPTURE_HALT_RECOVERS_SAME_PID_PTY_AND_HISTORY_OK",pid);
  }catch(e){
    console.error(await page.evaluate(()=>({status:document.querySelector("#status")?.textContent,
      serial:(window.serial||"").slice(-1800),screen:document.querySelector(".apkc-terminal-grid")?.textContent})),
      blocked,errors);
    throw e;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
