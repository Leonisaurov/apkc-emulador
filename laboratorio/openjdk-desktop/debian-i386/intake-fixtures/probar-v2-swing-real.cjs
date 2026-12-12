const {chromium}=require("playwright");
const assert=require("node:assert/strict"), fs=require("node:fs"), crypto=require("node:crypto");
const [rawOrigin,jar]=process.argv.slice(2), origin=rawOrigin?.replace(/\/$/,"");
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME,args:["--disable-background-networking"]});
  let page,timer;
  try {
    page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
    const errors=[], forbidden=[];
    page.on("pageerror",e=>errors.push(e.message));
    page.on("websocket",ws=>forbidden.push(ws.url()));
    await page.route("**/*",r=>{
      const q=r.request();
      if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
      forbidden.push(q.method()+" "+q.url());return r.abort();
    });
    await page.goto(origin+"/java-desktop/");
    const launch=page.getByRole("button",{name:"Abrir JAR"});
    await page.getByText("Selecciona un JAR de hasta 2 MiB.").waitFor();
    const data=fs.readFileSync(jar);
    assert.equal(data.length,2*1024*1024,"exact fixture size");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await launch.tap();
    timer=setInterval(async()=>{try {console.log("V2_PROGRESS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-260));}catch{}},12000);
    await page.waitForFunction(()=>window.serial?.includes("APKC_LOCAL_JAR_STARTED_AS_UID_1000"),null,{timeout:150000});
    const hash=crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex"), serial=await page.evaluate(()=>window.serial);
    for(const value of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
                        "APKC_LOCAL_JAR_VALIDATED","APKC_LOCAL_JAR_INTAKE_V2",
                        "APKC_LOCAL_JAR_LOCAL_LIBRARIES 0","APKC_LOCAL_JAR_SHA256 "+hash])assert(serial.includes(value),value);
    const canvas=page.locator("#openjdk"), refresh=page.getByRole("button",{name:"Actualizar pantalla"});
    await canvas.waitFor({timeout:120000});
    const pixel=async expected=>{
      for(let i=0;i<10;i++){
        try{
          await page.waitForFunction(expected=>Array.from(document.getElementById("openjdk")?.getContext("2d")
            .getImageData(300,235,1,1).data??[]).join()===expected.join(),expected,{timeout:5500});
          return;
        }catch(e){if(i===9)throw e;await refresh.click();}
      }
    };
    await pixel([21,71,181,255]);
    await canvas.scrollIntoViewIfNeeded();
    const box=await canvas.boundingBox();
    await page.touchscreen.tap(box.x+280*box.width/640,box.y+70*box.height/480);
    await pixel([71,181,21,255]);
    assert.deepEqual([errors,forbidden],[[],[]]);
    console.log("APKC_REAL_SWING_JAR_V2_EXACT_2MIB_FAR_RESOURCE_TOUCH_OK",hash);
  }catch(e){if(page)console.error("V2_STATUS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-4000));throw e;}
  finally{clearInterval(timer);await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
