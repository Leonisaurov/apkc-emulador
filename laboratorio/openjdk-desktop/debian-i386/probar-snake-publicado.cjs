"use strict";
const assert=require("node:assert/strict"),crypto=require("node:crypto"),fs=require("node:fs");
const {chromium}=require("playwright");
const [origin,jar]=process.argv.slice(2);
const liveSampling=process.argv.includes("--live-sampling");
const sha="4768e9e108f8dbf32e053ec6a73438d21b1b04ae0278d92f8b34378cac18d803";
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin),"expected loopback and original Snake JAR");
const input=fs.readFileSync(jar);
assert.equal(input.length,15607);
assert.equal(crypto.createHash("sha256").update(input).digest("hex"),sha);
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
  const violations=[];
  page.on("pageerror",e=>violations.push(e.message));
  page.on("websocket",ws=>violations.push(ws.url()));
  await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&!q.postData())return r.continue();
    violations.push(q.method()+" "+q.url());
    return r.abort();
  });
  const head=()=>{
    const c=document.querySelector("#openjdk");
    if(c.hidden||c.width!==1024||c.height!==768)return null;
    const pixels=c.getContext("2d").getImageData(0,0,c.width,c.height).data;
    let left=c.width,top=c.height,right=0,bottom=0,count=0;
    for(let i=0;i<pixels.length;i+=4){
      if(pixels[i]!==34||pixels[i+1]!==148||pixels[i+2]!==64)continue;
      const p=i/4, x=p%c.width,y=Math.floor(p/c.width);
      left=Math.min(left,x);right=Math.max(right,x);top=Math.min(top,y);bottom=Math.max(bottom,y);count++;
    }
    return count===100&&right-left===9&&bottom-top===9?[left,top]:null;
  };
  try{
    await page.goto(origin+"/java-desktop/");
    await page.waitForFunction(()=>document.querySelector("#executable-mode").value==="mixed");
    await page.locator("#wide-desktop").check();
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.locator("#boot-jar").tap();
    const handle=await page.waitForFunction(head,undefined,{timeout:240000});
    const initial=await handle.jsonValue();
    console.log("APKC_ORIGINAL_SNAKE_FIRST_WIDE_RGB_HEAD",initial);
    const wire=await page.evaluate(()=>window.serial);
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
      "APKC_LOCAL_JAR_SHA256 "+sha,"APKC_LOCAL_JAR_MIXED_X11_V1","APKC_LOCAL_JAR_SCREEN_1024_768_V1","APKC_LOCAL_JAR_NAVIGATION_KEYS_V1"])
      assert(wire.includes(marker),marker);
    await page.evaluate(()=>{
      window.snakeGuestInput=[];
      const vm=window.vm;
      if(!vm?.serial_send_bytes)throw new Error("desktop VM not available");
      const send=vm.serial_send_bytes.bind(vm);
      vm.serial_send_bytes=(port,bytes)=>{
        if(port===1&&window.snakeGuestInput.length<1000)
          window.snakeGuestInput.push(new TextDecoder().decode(bytes));
        return send(port,bytes);
      };
    });
    if(liveSampling){
      // No fake frames, input or manual refresh: the running game must
      // advance on the displayed X11 surface by itself.
      let next=null;
      for(let i=0;i<60;i++){
        const p=await page.evaluate(head);
        const samples=await page.evaluate(()=>snakeGuestInput.filter(value=>value.startsWith("S3 ")).length);
        if(samples>=3&&p&&p[0]!==initial[0]&&p[1]===initial[1]){next=p;break;}
        await page.waitForTimeout(1500);
      }
      assert(next,"visible Snake did not show a new autonomous position");
      assert(await page.evaluate(()=>snakeGuestInput.some(value=>value.startsWith("S3 "))),"no live refresh was requested");
      await page.getByRole("button",{name:"Ver consola",exact:true}).tap();
      await page.locator("#guest-terminal").waitFor({state:"visible"});
      const before=await page.evaluate(()=>snakeGuestInput.length);
      await page.waitForTimeout(4_000);
      assert(await page.locator("#openjdk").isHidden());
      assert.equal(await page.evaluate(()=>snakeGuestInput.length),before,"hidden GUI sent a refresh");
      await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
      await page.getByText("Sesión cerrada. Puedes volver a abrir el mismo JAR.",{exact:true}).waitFor({timeout:35_000});
      assert.deepEqual(violations,[]);
      console.log("APKC_ORIGINAL_SNAKE_JDK11_VISIBLE_AUTONOMOUS_FRAMES_NO_HIDDEN_CAPTURE_OK",initial,next,sha);
      return;
    }
    // Give the real game's JFrame a native pointer click before the direction key.
    const canvas=page.locator("#openjdk");
    const rect=await canvas.boundingBox();
    await canvas.tap({position:{x:Math.round(rect.width*0.47),y:Math.round(rect.height*0.47)}});
    await page.waitForTimeout(1250);
    const beforeUp=(await page.evaluate(head))??initial;
    await page.locator("#guest-up").tap();
    assert(await page.evaluate(()=>window.snakeGuestInput.includes("N up\n")),"touch arrow not forwarded to the display");
    let moved=null, positions=[];
    for(let i=0;i<36;i++){
      const p=await page.evaluate(head);
      if(p){positions.push(p);if(p[1]<=beforeUp[1]-10){moved=p;break;}}
      await page.waitForTimeout(450);
    }
    assert(moved,"touch Up did not move the original painted head vertically: "+JSON.stringify({beforeUp,positions}));
    await page.getByRole("button",{name:"Ver consola",exact:true}).tap();
    await page.locator("#guest-terminal").waitFor({state:"visible"});
    assert(await page.locator("#openjdk").isHidden());
    await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
    await page.getByText("Sesión cerrada. Puedes volver a abrir el mismo JAR.",{exact:true}).waitFor({timeout:35000});
    assert.deepEqual(violations,[]);
    console.log("APKC_ORIGINAL_SNAKE_JDK11_WIDE_TOUCH_UP_OK",beforeUp,moved,sha);
  }catch(e){
    console.error(await page.evaluate(()=>({status:document.querySelector("#status")?.textContent,serial:(window.serial||"").slice(-2200)})),violations);
    throw e;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
