const assert=require("node:assert/strict"), crypto=require("node:crypto"), fs=require("node:fs");
const {chromium}=require("playwright");
const [origin,jar]=process.argv.slice(2);
const sha="4768e9e108f8dbf32e053ec6a73438d21b1b04ae0278d92f8b34378cac18d803";
assert.equal(crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex"),sha);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:["--disable-background-networking"]});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const violations=[];
 page.on("pageerror",e=>violations.push(e.message));
 page.on("websocket",ws=>violations.push(ws.url()));
 await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/java-desktop/")?r.continue():(violations.push(r.request().url()),r.abort()));
 const wire=()=>page.evaluate(()=>({input:window.snakeInput??[],serial:(window.serial||"").slice(-3000),status:document.querySelector("#status")?.textContent}));
 const head=()=>page.evaluate(()=>{
   const c=document.querySelector("#openjdk");
   if(c.hidden||c.width!==1024||c.height!==768)return null;
   const d=c.getContext("2d").getImageData(0,0,1024,768).data;
   let l=1024,t=768,r=-1,b=-1,n=0;
   for(let i=0;i<d.length;i+=4){
     if(d[i]!==34||d[i+1]!==148||d[i+2]!==64)continue;
     const q=i/4,x=q%1024,y=Math.floor(q/1024);
     l=Math.min(l,x);r=Math.max(r,x);t=Math.min(t,y);b=Math.max(b,y);n++;
   }
   return n===100&&r-l===9&&b-t===9?[l,t]:null;
 });
 const positions=[];
 try{
   await page.goto(origin+"/java-desktop/");
   await page.waitForFunction(()=>document.querySelector("#executable-mode").value==="mixed");
   await page.locator("#wide-desktop").check();
   await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
   await page.locator("#boot-jar").tap();
   await page.waitForFunction(()=>window.vm?.add_listener);
   await page.evaluate(()=>{
     const vm=window.vm, send=vm.serial_send_bytes.bind(vm);
     window.snakeInput=[];
     vm.serial_send_bytes=(port,bytes)=>{
       if(port===1&&snakeInput.length<320)snakeInput.push(new TextDecoder().decode(bytes).trim());
       return send(port,bytes);
     };
   });
   const opt=page.locator("#guest-key-focus");
   await opt.waitFor({state:"visible",timeout:220_000});
   // Let a horizontal sample get inside the observable 1024-pixel aperture.
   // Snake wraps around its original 1280-pixel playfield.
   const ready=Date.now();
   let initial=null;
   while(Date.now()-ready<120_000){
     const p=await head();
     if(p&&p[0]<=750&&p[1]===360){initial=p;break;}
     await page.waitForTimeout(150);
   }
   assert(initial,"no horizontal green head with room to turn");
   positions.push(initial);
   console.log("SNAKE_HORIZONTAL_HEAD",initial);
   const started=Date.now();
   await opt.check();
   await page.locator("#guest-up").tap();
   console.log("SNAKE_TOUCH_SENT",Date.now()-started);
   for(let i=0;i<125;i++){
     const p=await head();
     if(p&&!positions.some(q=>q[0]===p[0]&&q[1]===p[1])){positions.push(p);console.log("SNAKE_HEAD_FRAME",p);}
     if(positions.length>=2){
       const [one,two]=positions.slice(-2);
       if(one[0]===two[0]&&two[1]<=one[1]-10&&two[1]<360)break;
     }
     await page.waitForTimeout(750);
   }
   const diag=await wire();
   console.log("SNAKE_REAL_OBSERVATION",{positions,...diag});
   assert(diag.input.includes("F N up"),"opted-in arrow absent on UART");
   assert(!diag.input.some(c=>c.startsWith("C ")||c.startsWith("C2 ")),"no pointer assist");
   for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
      "APKC_LOCAL_JAR_SHA256 "+sha,"APKC_LOCAL_JAR_MIXED_X11_V1","APKC_LOCAL_JAR_SCREEN_1024_768_V1","APKC_LOCAL_JAR_NAVIGATION_KEYS_V1"])
     assert(diag.serial.includes(marker),marker);
   assert.deepEqual(violations,[]);
   assert(positions.some((p,i)=>i&&positions[i-1][0]===p[0]&&p[1]<=positions[i-1][1]-10&&p[1]<360),
          "did not verify an upward turn in two full distinct 10×10 head frames");
   console.log("APKC_SNAKE_ORIGINAL_FIRST_UP_FULL_GREEN_HEAD_CLIMBS",positions);
   await page.getByRole("button",{name:"Ver consola",exact:true}).tap();
   await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
   await page.getByText("Sesión cerrada. Puedes volver a abrir el mismo JAR.",{exact:true}).waitFor({timeout:35000});
   assert.deepEqual(violations,[]);
 }catch(e){console.error("SNAKE_FAILURE",positions,await wire().catch(()=>null),violations);throw e;}
 finally{await browser.close();}
})().catch(err=>{ console.error(err);process.exitCode=1; });
