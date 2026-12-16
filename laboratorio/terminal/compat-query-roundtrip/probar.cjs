"use strict";
const assert=require("node:assert/strict"), fs=require("node:fs"), crypto=require("node:crypto");
const {chromium}=require("playwright");
const [origin,jar,expectedTerminfo]=process.argv.slice(2);
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert(expectedTerminfo===undefined||/^[a-f0-9]{64}$/.test(expectedTerminfo));
const hash=crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:390,height:844},hasTouch:true,isMobile:true});
  const errors=[],forbidden=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",ws=>forbidden.push(ws.url()));
  await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
    forbidden.push(q.method()+" "+q.url());return r.abort();
  });
  try{
    await page.goto(origin+"/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.getByRole("button",{name:"Abrir consola",exact:true}).tap();
    await page.waitForFunction(()=>/PTY-CONSULTAS-EXACTAS|terminal reply mismatch|La consola Java terminó|rechazó el archivo/.test(
      (document.querySelector(".apkc-terminal-grid")?.textContent||"")+" "+document.querySelector("#status").textContent),
      undefined,{timeout:220000});
    await page.getByText("La consola Java terminó. Código: 0.",{exact:true}).waitFor({timeout:25000});
    const grid=await page.locator(".apkc-terminal-grid").textContent();
    assert.match(grid,/PTY-CONSULTAS-EXACTAS:SGR,RGB,NO-SOPORTADA/);
    if(expectedTerminfo)assert.ok(grid.includes("PTY-TERMINFO:apkc-256color:/opt/apkc-terminfo:"+expectedTerminfo),
      "the guest TERM, TERMINFO and authenticated digest must match the exact prepared image");
    const serial=await page.evaluate(()=>window.serial||"");
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
      "APKC_LOCAL_JAR_CONTROLLING_TTY_READY","APKC_LOCAL_JAR_SHA256 "+hash])assert(serial.includes(marker),marker);
    assert.deepEqual([errors,forbidden],[[],[]]);
    console.log("APKC_REAL_JAVA_PTY_SGR_OSC_EXACT_ROUNDTRIP_WITH_NEGATIVE_EXIT0_OK",hash);
    if(expectedTerminfo)console.log("APKC_REAL_JAVA_PTY_OPT_IN_TERMINFO_DIGEST_AND_ROOT_READ_ONLY_OK",expectedTerminfo);
  }catch(error){
    console.error("QUERY_ROUNDTRIP_CONTEXT",await page.evaluate(()=>({
      status:document.querySelector("#status")?.textContent,
      serial:(window.serial||"").slice(-1800),grid:document.querySelector(".apkc-terminal-grid")?.textContent.trim()
    })).catch(()=>null),errors,forbidden);
    throw error;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
