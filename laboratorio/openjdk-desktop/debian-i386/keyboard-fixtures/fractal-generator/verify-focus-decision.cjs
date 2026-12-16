"use strict";
const {chromium}=require("playwright");
const assert=require("node:assert/strict"),crypto=require("node:crypto"),fs=require("node:fs");
const [origin,jar]=process.argv.slice(2);
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const sha="8136f4da83cfb300d176ec94c820be86c3552484a12aedd1273bbf2501695012",bytes=fs.readFileSync(jar);
assert.equal(bytes.length,16519);
assert.equal(crypto.createHash("sha256").update(bytes).digest("hex"),sha);
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:["--disable-background-networking"]});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const errors=[],blocked=[];
 page.on("pageerror",e=>errors.push(e.message)); page.on("websocket",w=>blocked.push(w.url()));
 await page.route("**/*",route=>{
  const req=route.request();
  if(req.method()==="GET"&&req.url().startsWith(origin+"/java-desktop/")&&req.postData()===null)return route.continue();
  blocked.push(req.url()); return route.abort();
 });
 await page.addInitScript(()=>{
  let instance;
  window.proof={boots:0,draws:0,keys:[]};
  const raw=CanvasRenderingContext2D.prototype.drawImage;
  CanvasRenderingContext2D.prototype.drawImage=function(...args){
   const result=raw.apply(this,args);
   if(this.canvas.id==="openjdk")window.proof.draws++;
   return result;
  };
  Object.defineProperty(window,"vm",{configurable:true,get:()=>instance,set(vm){
   instance=vm;
   if(vm?.serial_send_bytes){
    window.proof.boots++;
    const send=vm.serial_send_bytes;
    vm.serial_send_bytes=function(port,bytes){
     const msg=new TextDecoder().decode(bytes).trim();
     if(port===1&&/^F N (?:left|right|up|down)$/.test(msg)) window.proof.keys.push(msg);
     return send.call(this,port,bytes);
    };
   }
  }});
 });
 const canvas=page.locator("#openjdk");
 const decision=()=>page.evaluate(()=>[...(window.serial||"").matchAll(/^APKC_DIAGNOSTIC_FOCUS_DECISION (acquired|already-owned|refused)$/gm)].map(m=>m[1]));
 const getDecision=async(direction,before)=>{
  await page.locator("#guest-"+direction).tap();
  await page.waitForFunction(count=>((window.serial||"").match(/^APKC_DIAGNOSTIC_FOCUS_DECISION /gm)||[]).length>count,
    before,{timeout:40000});
  const actual=await decision();
  assert.equal(actual.length,before+1);
  return actual.at(-1);
 };
 try{
  await page.goto(origin+"/java-desktop/");
  await page.waitForFunction(()=>document.querySelector("#executable-mode").value==="mixed");
  assert.equal(await page.locator("#executable-mode").inputValue(),"mixed");
  await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
  await page.locator("#boot-jar").tap();
  await canvas.waitFor({state:"visible",timeout:160000});
  const serial=await page.evaluate(()=>window.serial||"");
  for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_UID_CAPS_GUARD_OK",
       "APKC_LOCAL_JAR_SHA256 "+sha,"APKC_LOCAL_JAR_WINDOW_MAPPED","APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_V1"])
   assert(serial.includes(marker),marker);
  await page.waitForFunction(()=>{
   const c=document.querySelector("#openjdk"), a=c.getContext("2d").getImageData(32,32,576,416).data;
   const colors=new Set();
   for(let i=0;i<a.length;i+=64)if(a[i]!==a[i+1]||a[i+1]!==a[i+2])colors.add(a[i]+","+a[i+1]+","+a[i+2]);
   return colors.size>=25;
  },null,{timeout:90000});
  const option=page.locator("#guest-key-focus");
  assert(!(await option.isChecked()));
  await option.check();
  assert.deepEqual(await decision(),[]);
  const portrait=await getDecision("up",0);
  console.log("APKC_FRACTAL_NATIVE_FOCUS_PORTRAIT",portrait);
  await page.getByRole("button",{name:"Ver consola",exact:true}).tap();
  assert(await canvas.isHidden());
  await page.setViewportSize({width:825,height:425});
  await page.waitForFunction(()=>window.innerWidth===825&&window.innerHeight===425);
  const baseline=await page.evaluate(()=>window.proof.draws);
  await page.getByRole("button",{name:"Ver ventana",exact:true}).tap();
  await page.waitForFunction(n=>window.proof.draws>n,baseline,{timeout:65000});
  assert(await option.isChecked());
  const landscape=await getDecision("right",1);
  console.log("APKC_FRACTAL_NATIVE_FOCUS_LANDSCAPE",landscape);
  const proof=await page.evaluate(()=>window.proof);
  assert.equal(proof.boots,1); assert.deepEqual(proof.keys,["F N up","F N right"]);
  await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log("APKC_FRACTAL_NATIVE_FOCUS_DECISIONS_OBSERVED",portrait,landscape,sha);
 }catch(e){
  console.error("APKC_FRACTAL_FOCUS_TRACE",await decision().catch(()=>[]),
    await page.evaluate(()=>({status:document.querySelector("#status").textContent,proof:window.proof})).catch(()=>null));
  throw e;
 }finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
