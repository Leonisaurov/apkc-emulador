const {chromium}=require("playwright");
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
const crypto=require("node:crypto");
const [origin,consoleJar,tuiJar,screens]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)&&consoleJar&&tuiJar&&tuiJar!=="-",
 "usage: http://127.0.0.1:port line.jar|- tui.jar [local-screenshots-dir]");
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
 try{
  for(const [jar,isTui] of [[consoleJar,false],[tuiJar,true]].filter(([file])=>file!=="-")){
   const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
   const forbidden=[],errors=[];
   page.on("pageerror",e=>errors.push(e.message));
   page.on("websocket",ws=>forbidden.push(ws.url()));
   await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
    forbidden.push(q.method()+" "+q.url());return r.abort();
   });
   const hash=crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex");
   try{
    await page.goto(origin+"/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.getByRole("button",{name:"Abrir consola"}).click();
    const tick=setInterval(async()=>{
     try{ console.log("TTY_PROGRESS",isTui?"tui":"line",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-105)); }catch{}
    },12000);
    try{
     const term=page.getByRole("region",{name:"Terminal Java"});
     await term.getByText(isTui?"APKC-TUI:0":"READY-CONSOLA").waitFor({timeout:220000});
     assert.equal(await page.locator("#openjdk").isVisible(),false);
     assert.equal(await page.locator("#terminal-input").isVisible(),true);
     const transcript=await page.evaluate(()=>window.serial);
     for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000","APKC_LOCAL_JAR_SHA256 "+hash]){
      assert(transcript.includes(marker),marker);
     }
     const textField=page.getByLabel("Escribir en la consola",{exact:true});
     const send=async text=>{
      await textField.fill(text);
      await page.getByRole("button",{name:"Enviar texto",exact:true}).tap();
     };
     if(isTui){
      await page.locator("#terminal-up").tap();
      await term.getByText("APKC-TUI:1").waitFor({timeout:30000});
      assert.equal(await term.getByText("APKC-TUI:0").count(),0);
      await page.getByLabel("Tamaño",{exact:true}).selectOption("large");
      await send("r");
      await term.getByText("APKC-SIZE:30 100").waitFor({timeout:30000});
      if(screens)await term.screenshot({path:path.join(screens,"tui-tty-viewport.png")});
      await send("q");
      await term.getByText("APKC-TUI-FIN").waitFor({timeout:30000});
     }else{
      await send("Luz");
      await page.locator("#terminal-enter").tap();
      await term.getByText("Hola, Luz").waitFor({timeout:30000});
      if(screens)await term.screenshot({path:path.join(screens,"cli-tty-viewport.png")});
     }
     await page.getByText("La consola Java terminó. Código: 0.").waitFor({timeout:30000});
     assert.equal(await page.locator("#terminal-input").isVisible(),false);
     assert.deepEqual([errors,forbidden],[[],[]]);
     console.log(isTui?"APKC_TERMINAL_CHOOSER_REAL_TUI_ARROW_RESIZE_EXIT_OK":"APKC_TERMINAL_CHOOSER_REAL_JAVA_CLI_VISIBLE_INPUT_EXIT_OK");
    }finally{clearInterval(tick);}
   }catch(error){
    console.error({status:await page.locator("#status").innerText(),serial:(await page.evaluate(()=>window.serial||"")).slice(-2000),errors,forbidden});
    throw error;
   }finally{await page.close();}
  }
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
