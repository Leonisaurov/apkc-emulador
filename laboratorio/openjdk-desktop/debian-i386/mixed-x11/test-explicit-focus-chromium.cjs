"use strict";
const assert=require("node:assert/strict");
const {chromium}=require("playwright");
const [origin,jar]=process.argv.slice(2);
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin),"loopback and authored witness JAR required");
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const violations=[];
 page.on("pageerror",e=>violations.push(e.message));
 page.on("websocket",ws=>violations.push(ws.url()));
 await page.route("**/*",route=>{
   const request=route.request();
   if(request.method()==="GET"&&request.url().startsWith(origin+"/java-desktop/")&&!request.postData())return route.continue();
   violations.push(request.method()+" "+request.url());return route.abort();
 });
 const canvas=page.locator("#openjdk");
 const pixel=(rgb)=>page.waitForFunction(rgb=>{
   const c=document.querySelector("#openjdk");
   if(c.hidden)return false;
   const d=c.getContext("2d").getImageData(0,0,c.width,c.height).data;
   for(let i=0;i<d.length;i+=4)
     if(d[i]===rgb[0]&&d[i+1]===rgb[1]&&d[i+2]===rgb[2])return true;
   return false;
 },rgb,{timeout:150_000});
 const log=()=>page.evaluate(()=>({input:window.focusInput,output:window.focusOutput,serial:(window.serial||"").slice(-1800)}));
 try{
   await page.goto(origin+"/java-desktop/");
   await page.waitForFunction(()=>document.querySelector("#executable-mode").value==="mixed");
   await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
   await page.locator("#boot-jar").tap();
   await page.waitForFunction(()=>window.vm?.add_listener);
   await page.evaluate(()=>{
     const vm=window.vm, send=vm.serial_send_bytes.bind(vm);
     window.focusInput=[];window.focusOutput="";
     let line="";
     vm.serial_send_bytes=(port,bytes)=>{
       const text=new TextDecoder().decode(bytes).trim();
       if(port===1&&window.focusInput.length<320)window.focusInput.push(text);
       return send(port,bytes);
     };
     vm.add_listener("serial2-output-byte",byte=>{
       if(byte===10){
         const p=/^APKC_TTY_DATA (.+)$/.exec(line);
         if(p&&window.focusOutput.length<16000)window.focusOutput+=atob(p[1]);
         line="";
       }else if(byte!==13&&line.length<4096)line+=String.fromCharCode(byte);
     });
   });
   await canvas.waitFor({state:"visible",timeout:220_000});
   await pixel([33,67,171]);
   await page.waitForFunction(()=>focusOutput.includes("APKC_AWT_EXPLICIT_FIXTURE_CONFIRMED_NONE"),
     undefined,{timeout:60_000});
   console.log("APKC_AWT_FIXTURE_NATIVE_NONE_READY");
   const checkbox=page.locator("#guest-key-focus");
   assert(await checkbox.isVisible());
   assert.equal(await checkbox.isChecked(),false);
   assert(!(await log()).input.some(c=>c.startsWith("F ")),"mere window visibility sends no focus request");
   await page.locator("#guest-left").tap();
   assert((await log()).input.includes("N left"),"unchecked gesture remains a legacy key");
   // Opting in is a host UI action, not an app/X11 input gesture on its own.
   await checkbox.check();
   assert(!(await log()).input.some(c=>c.startsWith("F ")),"checking option sends no focus request");
   assert(!(await log()).serial.includes("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED"));
   await page.locator("#guest-up").tap();
   assert((await log()).input.includes("F N up"),"expected opted-in physical GUI command");
   assert(!(await log()).input.some(c=>c.startsWith("C ")||c.startsWith("C2 ")),"no pointer focus supplied to guest");
   await page.waitForFunction(()=>focusOutput.includes("APKC_AWT_EXPLICIT_FOCUS_KEY 38"),undefined,{timeout:80_000});
   await pixel([47,210,114]);
   const end=await log();
   assert(end.serial.includes("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED"),"focus transition must be proved by the guest bridge");
   assert(!end.output.includes("APKC_AWT_EXPLICIT_FOCUS_KEY 37"),"unarmed Left unexpectedly reached the app");
   assert.deepEqual(violations,[]);
   console.log("APKC_REAL_XVFB_EXPLICIT_FOCUS_AWT_UP_WITHOUT_GUEST_CLICK_OK",await log());
 }catch(error){console.error("APKC_FOCUS_WITNESS_FAILURE",await log().catch(()=>null),violations);throw error;}
 finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
