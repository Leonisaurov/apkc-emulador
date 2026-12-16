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
   await pixel([32,58,143]); await pixel([150,55,37]);
   await page.waitForFunction(()=>/APKC_TWO_NONE \d+ \d+/.test(window.focusOutput),
     undefined,{timeout:60_000});
   console.log("APKC_REAL_TWO_X11_WINDOWS_NONE");
   const toggle=page.locator("#guest-key-focus");
   await toggle.check();
   await page.locator("#guest-left").tap();
   assert((await log()).input.includes("F N left"));
   await page.waitForTimeout(1200);
   assert(!(await log()).output.includes("APKC_TWO_KEY"));
   assert(!(await log()).serial.includes("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED"));
   const select=async(x,y)=>{
     await canvas.scrollIntoViewIfNeeded();
     const {width,height}=await canvas.boundingBox();
     await canvas.tap({position:{x:x*width/640,y:y*height/480}});
   };
   const mark=(kind,target)=>page.waitForFunction(([kind,target])=>
     window.focusOutput.includes("APKC_TWO_"+kind+" "+target+" "),[kind,target],{timeout:45_000});
   await select(130,135);
   await mark("SELECTED","A");
   await page.locator("#guest-up").tap();
   await mark("KEY","A");
   await pixel([41,210,107]);
   const before=await page.evaluate(()=>window.proofDraws);
   await page.getByRole("button",{name:"Ver consola",exact:true}).tap();
   await page.setViewportSize({width:825,height:425});
   await page.waitForFunction(()=>window.innerWidth===825&&window.innerHeight===425);
   await page.getByRole("button",{name:"Ver ventana",exact:true}).tap();
   await page.waitForFunction(n=>window.proofDraws>n,before,{timeout:120_000});
   await select(405,155);
   await mark("SELECTED","B");
   await page.locator("#guest-right").tap();
   await mark("KEY","B");
   await pixel([191,39,154]);
   await page.setViewportSize({width:425,height:825});
   await page.waitForFunction(()=>window.innerWidth===425&&window.innerHeight===825);
   await pixel([41,210,107]); await pixel([191,39,154]);
   const end=await log();
   assert.deepEqual(end.input.filter(s=>s.startsWith("F N ")),["F N left","F N up","F N right"]);
   assert(!end.serial.includes("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED"),"bridge must not choose or steal focus");
   const selected=[...end.output.matchAll(/APKC_TWO_SELECTED ([AB]) (\d+)/g)].map(m=>[m[1],m[2]]);
   assert.equal(selected.length,2);
   assert.notEqual(selected[0][1],selected[1][1]);
   const keys=[...end.output.matchAll(/APKC_TWO_KEY ([AB?]) (\d+) (\d+) ([^\r\n]+)/g)]
     .map(m=>m.slice(1));
   assert.deepEqual(keys,[["A","38",selected[0][1],"APKC test window A"],["B","39",selected[1][1],"APKC test window B"]]);
   assert.deepEqual(violations,[]);
   await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
   await page.waitForFunction(()=>window.vm===null,null,{timeout:20_000});
   console.log("APKC_REAL_TWO_X11_AMBIGUOUS_GUARD_AND_SELECTED_FOCUS_ROTATION_OK",keys);
 }catch(error){console.error("APKC_FOCUS_WITNESS_FAILURE",await log().catch(()=>null),violations);throw error;}
 finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
