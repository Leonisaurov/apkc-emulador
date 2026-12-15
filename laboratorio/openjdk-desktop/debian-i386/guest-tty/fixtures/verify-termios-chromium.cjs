"use strict";
const assert=require("node:assert/strict");
const {chromium}=require("playwright");
const [origin,jar,startupMode]=process.argv.slice(2);
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert(startupMode===undefined||startupMode==="--require-sane-startup");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:425,height:825},hasTouch:true,isMobile:true});
  if(startupMode)await page.addInitScript(()=>{
    let vm=null;
    window.proofTTYFrames=[];
    Object.defineProperty(window,"vm",{configurable:true,get:()=>vm,set(value){
      vm=value;
      let pending="";
      vm?.add_listener("serial0-output-byte",byte=>{
        if(byte===10){
          if(pending.startsWith("APKC_TTY_DATA ")&&window.proofTTYFrames.length<2048)
            window.proofTTYFrames.push(pending.slice("APKC_TTY_DATA ".length));
          pending="";
        }else if(byte!==13&&pending.length<384)pending+=String.fromCharCode(byte);
      });
    }});
  });
  const errors=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>errors.push(w.url()));
  await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&!q.postData())return r.continue();
    errors.push(q.url());return r.abort();
  });
  const expect=(token,timeout=20000)=>page.waitForFunction(token=>
     document.querySelector(".apkc-terminal-grid")?.textContent.includes(token),token,{timeout});
  try{
    await page.goto(origin+"/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.getByRole("button",{name:"Abrir consola",exact:true}).tap();
    await expect("TERM_COOKED_READY",230000);
    await page.getByRole("button",{name:"Abrir teclado de la terminal",exact:true}).tap();
    await page.keyboard.insertText("abx");
    await page.keyboard.press("Backspace");
    await page.keyboard.insertText("c");
    await page.keyboard.press("Enter");
    await expect("TERM_COOKED_VALUE=abc");
    await expect("TERM_RAW_READY");
    await page.keyboard.insertText("z");
    await page.keyboard.press("Control+c");
    await page.keyboard.press("Enter");
    await expect("TERM_RAW=7a,03,0d");
    await expect("TERM_CBREAK_READY");
    await page.keyboard.insertText("q");
    await expect("TERM_CBREAK=71");
    await expect("TERM_RESTORED");
    await page.getByText("La consola Java terminó. Código: 0.",{exact:true}).waitFor({timeout:20000});
    const serial=await page.evaluate(()=>window.serial||"");
    for(const m of ["NIC_FREE","CD_READ_ONLY","CONTROLLING_TTY_READY"])assert(serial.includes("APKC_LOCAL_JAR_"+m),m);
    if(startupMode){
      const frames=await page.evaluate(()=>window.proofTTYFrames);
      const data=Buffer.concat(frames.map(s=>Buffer.from(s,"base64"))).toString("utf8");
      const initial=data.match(/^TERM_INITIAL=([^\r\n]+)/m)?.[1];
      const sane=data.match(/^TERM_SANE=([^\r\n]+)/m)?.[1];
      assert(initial&&sane,"missing guest termios snapshots");
      assert.equal(initial,sane,"startup PTY differs from BusyBox stty sane");
      console.log("APKC_V86_STARTUP_EXACTLY_MATCHES_PINNED_BUSYBOX_STTY_SANE",initial);
    }
    assert.deepEqual(errors,[]);
    console.log("APKC_JAVA_STTY_COOKED_RAW_CBREAK_SANE_GUEST_OK");
  }catch(e){
    console.error(await page.evaluate(()=>({status:document.querySelector("#status")?.textContent,screen:document.querySelector(".apkc-terminal-grid")?.textContent,serial:(window.serial||"").slice(-2000)})).catch(()=>null));
    throw e;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
