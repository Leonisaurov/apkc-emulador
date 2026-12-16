"use strict";
const assert=require("node:assert/strict"),crypto=require("node:crypto"),fs=require("node:fs");
const {chromium}=require("playwright");
const [origin,jar]=process.argv.slice(2);
const hash="734383bd25e79d8a05720cedde0a14810f8e029ed3073445c7cf9a6b910d5b65";
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin),"expected loopback and original JAR");
const bytes=fs.readFileSync(jar);
assert.equal(bytes.length,86647);
assert.equal(crypto.createHash("sha256").update(bytes).digest("hex"),hash);
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
  const bad=[];
  page.on("pageerror",e=>bad.push(e.message));
  page.on("websocket",ws=>bad.push(ws.url()));
  await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&!q.postData())return r.continue();
    bad.push(q.method()+" "+q.url());return r.abort();
  });
  const terminal=()=>page.locator("#terminal-surface").innerText();
  const enter=async line=>{
    if(!await page.locator("#terminal-manual-text").evaluate(e=>e.open))
      await page.locator("#terminal-manual-text > summary").tap();
    await page.locator("#terminal-text").fill(line);
    await page.locator("#terminal-send").tap();
    await page.locator("#terminal-enter").tap();
  };
  const expectText=(wanted,limit=18000)=>page.waitForFunction(w=>
    (document.querySelector("#terminal-surface")?.innerText??"").replace(/\s+/g," ").includes(w),
    wanted,{timeout:limit});
  try{
    await page.goto(origin+"/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.locator("#boot-jar").tap();
    await expectText("would like to use the example files",220000);
    const serial=await page.evaluate(()=>window.serial);
    for(const marker of ["APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_NIC_FREE",
      "APKC_LOCAL_JAR_SHA256 "+hash,"APKC_RPG_TEST_ASSETS","APKC_LOCAL_JAR_CONTROLLING_TTY_READY"])
      assert(serial.includes(marker),marker);
    await enter("Y");
    await expectText("Enter command:");
    console.log("APKC_REAL_RPG_EXAMPLE_FILES_ACCEPTED");
    await enter("martin: look");
    await expectText("A log cabin in the woods");
    const heals="your health improves";
    assert(!(await terminal()).includes(heals));
    await enter("martin: get potion");
    await expectText("placed it in your inventory.");
    assert(!(await terminal()).includes(heals),"action must not run merely after picking up potion");
    await enter("martin: drink potion");
    await expectText(heals);
    await enter("exit");
    await expectText("Thank you for playing");
    await page.waitForFunction(()=>document.querySelector("#status").textContent.includes("Código: 0"));
    assert(await page.locator("#openjdk").isHidden());
    assert.deepEqual(bad,[]);
    console.log("APKC_REAL_RPG_JAR_TTY_AUTHORED_EXTERNAL_ASSETS_LOOK_GET_DRINK_EXIT_OK",hash);
  }catch(e){
    console.error((await terminal()).trim().slice(-1600),await page.locator("#status").textContent(),
      (await page.evaluate(()=>window.serial||"")).slice(-1850),bad);
    throw e;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
