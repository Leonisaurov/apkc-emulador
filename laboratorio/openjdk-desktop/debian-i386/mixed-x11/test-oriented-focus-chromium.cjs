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
 await page.addInitScript(()=>{
   window.proofDraws=0;
   const original=CanvasRenderingContext2D.prototype.drawImage;
   CanvasRenderingContext2D.prototype.drawImage=function(...args){
     const result=original.apply(this,args);
     if(this.canvas.id==="openjdk")window.proofDraws++;
     return result;
   };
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
 const log=()=>page.evaluate(()=>({input:window.focusInput,output:window.focusOutput,serial:window.serial||""}));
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
   await page.getByRole("button",{name:"Ver consola",exact:true}).tap();
   await page.locator("#guest-terminal").waitFor({state:"visible"});
   assert(await canvas.isHidden());
   await page.setViewportSize({width:825,height:425});
   await page.waitForFunction(()=>window.innerWidth===825&&window.innerHeight===425);
   const priorDraw=await page.evaluate(()=>window.proofDraws);
   await page.getByRole("button",{name:"Ver ventana",exact:true}).tap();
   await canvas.waitFor({state:"visible"});
   await page.waitForFunction(n=>window.proofDraws>n,priorDraw,{timeout:120_000});
   await pixel([33,67,171]);
   console.log("APKC_ORIENTED_FOCUS_LANDSCAPE_FRESH_DRAW",priorDraw,await page.evaluate(()=>window.proofDraws));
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
   await page.waitForFunction(()=>/APKC_AWT_EXPLICIT_FOCUS_NATIVE_OWNER [0-9]+/.test(focusOutput),undefined,{timeout:30_000});
   await pixel([47,210,114]);
   await page.setViewportSize({width:425,height:825});
   await page.waitForFunction(()=>window.innerWidth===425&&window.innerHeight===825);
   await pixel([47,210,114]);
   const end=await log();
   assert(end.serial.includes("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED"),"focus transition must be proved by the guest bridge");
   assert(!end.output.includes("APKC_AWT_EXPLICIT_FOCUS_KEY 37"),"unarmed Left unexpectedly reached the app");
   assert.equal((end.output.match(/APKC_AWT_EXPLICIT_FOCUS_KEY 38/g)||[]).length,1);
   assert(end.serial.includes("APKC_LOCAL_JAR_NIC_FREE")&&end.serial.includes("APKC_LOCAL_JAR_CD_READ_ONLY")&&
      end.serial.includes("APKC_LOCAL_JAR_STARTED_AS_UID_1000"));
   await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
   await page.waitForFunction(()=>window.vm===null,undefined,{timeout:45000});
   assert.deepEqual(violations,[]);
   console.log("APKC_ORIENTED_FOCUS_NATIVE_OWNER_AND_JAVA_UP_OK",end.output);
 }catch(error){console.error("APKC_FOCUS_WITNESS_FAILURE",await log().catch(()=>null),violations);throw error;}
 finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
