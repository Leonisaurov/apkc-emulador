const {chromium}=require("playwright");
const assert=require("node:assert/strict"), fs=require("node:fs"), crypto=require("node:crypto");
const [rawOrigin,jar,...options]=process.argv.slice(2), origin=rawOrigin?.replace(/\/$/,"");
const prepared=options.includes("--prepared"), builtin=options.includes("--builtin"), recovery=options.includes("--wrong-file");
assert(!recovery || builtin);
assert(!builtin || prepared, "--builtin requires --prepared");
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME,args:["--disable-background-networking"]});
  let page,timer;
  try {
    page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
    const errors=[], forbidden=[];
    let demoRequests=0, engineRequests=0;
    page.on("pageerror",e=>errors.push(e.message));
    page.on("websocket",ws=>forbidden.push(ws.url()));
    await page.route("**/*",r=>{
      const q=r.request();
      if(q.method()==="GET"&&q.url()===origin+"/java-desktop/fxcolor.jar")demoRequests++;
      if(q.method()==="GET"&&q.url()===origin+"/java-desktop/libv86.js")engineRequests++;
      if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
      forbidden.push(q.method()+" "+q.url());return r.abort();
    });
    await page.goto(origin+"/java-desktop/");
    const launch=page.getByRole("button",{name:prepared ? "Abrir demo JavaFX" : "Abrir JAR"});
    if (prepared) {
      await launch.waitFor();
      assert.equal(await page.locator("#executable-mode").inputValue(),"javafx");
    }
    if(builtin) {
      await page.getByText("Abre el demo JavaFX incluido o selecciona su copia local.").waitFor();
      assert.equal(demoRequests,0,"the exact demo is not requested before the tap");
    } else {
      await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    }
    if(recovery) {
      const input=page.getByLabel("JAR local",{exact:true});
      const wrong=fs.readFileSync(jar);
      wrong[wrong.length-1]^=1;
      await input.setInputFiles({name:"fxcolor.jar",mimeType:"application/java-archive",buffer:wrong});
      await launch.tap();
      await page.getByText("Ese archivo no coincide con el demo de este disco. Pulsa Abrir demo JavaFX para usar el incluido.").waitFor();
      assert.equal(await input.inputValue(),"");
      assert.equal(await page.evaluate(()=>typeof window.V86),"undefined");
      assert.deepEqual([demoRequests,engineRequests],[0,0]);
      console.log("APKC_REAL_OPENJFX_WRONG_LOCAL_JAR_REJECTED_BEFORE_ANY_BOOT_OR_FETCH");
    }
    await launch.tap();
    timer=setInterval(async()=>{try {console.log("FX_PROGRESS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-260));}catch{}},12000);
    await page.waitForFunction(()=>window.serial?.includes("APKC_OPENJFX_PINNED_FIXTURE_SOFTWARE"),null,{timeout:110000});
    const hash=crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex"), serial=await page.evaluate(()=>window.serial);
    for(const value of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
                        "APKC_LOCAL_JAR_VALIDATED","APKC_LOCAL_JAR_SHA256 "+hash])assert(serial.includes(value),value);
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
    const tap = async (x,y) => {
      await canvas.scrollIntoViewIfNeeded();
      const box=await canvas.boundingBox();
      assert(box && box.width>0 && box.height>0, "visible JavaFX canvas");
      await page.touchscreen.tap(box.x+x*box.width/640,box.y+y*box.height/480);
    };
    await tap(320,116);
    await pixel([71,181,21,255]);
    if (options.includes("--slider")) {
      await tap(320,370);
      await pixel([213,104,27,255]);
      await tap(448,370);
      await pixel([132,63,178,255]);
      console.log("APKC_OPENJFX_SLIDER_TWO_DISTINCT_TOUCH_VALUES_OK",hash);
    }
    await page.getByRole("button",{name:"Cerrar sesión"}).click();
    await page.waitForFunction(()=>window.vm===null, null, {timeout:30_000});
    assert.deepEqual([errors,forbidden],[[],[]]);
    assert.equal(demoRequests,builtin?1:0,"only built-in launch requests the demo");
    if (recovery) {
      assert.equal(engineRequests,1);
      console.log("APKC_REAL_OPENJFX_EXPLICIT_RETRY_TOUCH_BUTTON_AND_CLOSE_OK");
    }
    if (builtin) console.log("APKC_REAL_OPENJFX_ONE_TAP_OFFLINE_DEMO_OK");
    console.log("APKC_REAL_OPENJFX11_GTK2_I386_SOFTWARE_TOUCH_CHANGES_PIXEL_OK",hash);
  }catch(e){if(page)console.error("FX_STATUS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-4000));throw e;}
  finally{clearInterval(timer);await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
