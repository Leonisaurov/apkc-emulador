// The real desktopPanel in Chromium; only the guest UART/PNG source is a fixture.
// No host input injection, network connections outside loopback or guest boot.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const html='<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">'+
  '<style>body{height:1800px;margin:0}canvas{display:block;width:min(320px,100%);height:auto;touch-action:none}</style>'+
  '<button id="other">Other</button><canvas id="screen" width="640" height="480" tabindex="0"></canvas>';
const server=http.createServer((q,r)=>{
  if(q.method!=="GET")return r.writeHead(405).end();
  if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end(html);
  if(!["/desktop-panel.js","/desktop-session.js"].includes(q.url))return r.writeHead(404).end();
  r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(__dirname,q.url.slice(1))));
});
(async()=>{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  let browser;
  try{
    browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
    const origin="http://127.0.0.1:"+server.address().port;
    for(const touch of [false,true]){
      const page=await browser.newPage(touch?{isMobile:true,hasTouch:true,viewport:{width:390,height:700}}:{viewport:{width:1000,height:800}});
      const faults=[];page.on("pageerror",e=>faults.push(e.message));
      await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():(faults.push(r.request().url()),r.abort()));
      await page.goto(origin);
      await page.evaluate(async()=>{
        const {desktopPanel}=await import("/desktop-panel.js"),{desktopSession}=await import("/desktop-session.js");
        const canvas=document.querySelector("#screen"),s=desktopSession();
        let listener;
        window.sent=[];window.wheelFrames=0;
        const vm={add_listener(_,f){listener=f;},remove_listener(){listener=null;},
          serial_send_bytes(port,bytes){sent.push([port,new TextDecoder().decode(bytes).trim()]);}};
        const panel=window.panel=desktopPanel(vm,canvas,s,line=>s.marker(line),()=>wheelFrames++);
        window.rx=line=>{for(const b of new TextEncoder().encode(line+"\n"))listener(b);};
        window.paint=(color,id)=>{
          const p=document.createElement("canvas");p.width=640;p.height=480;
          const ctx=p.getContext("2d");ctx.fillStyle=color;ctx.fillRect(0,0,640,480);
          rx((id?"SWING_FRAME_CLICK "+id+" ":"SWING_FRAME_PNG ")+p.toDataURL().split(",")[1]);
        };
        rx("APKC_LOCAL_JAR_STARTED_AS_UID_1000");rx("APKC_LOCAL_JAR_WINDOW_MAPPED");
        paint("red");
      });
      await page.waitForFunction(()=>wheelFrames===1);
      const canvas=page.locator("#screen"),other=page.locator("#other");
      await canvas.focus();
      const move=async()=>{
        await page.evaluate(()=>window.scrollTo(0,0));
        const b=await canvas.boundingBox();
        await page.mouse.move(b.x+b.width/2,b.y+b.height/2);
      };
      const wheels=()=>page.evaluate(()=>sent.filter(([,m])=>m.startsWith("W2 ")));
      const wheel=async(y,x=0)=>{await move();await page.mouse.wheel(x,y);await page.waitForTimeout(100);};
      await wheel(200);assert.deepEqual(await wheels(),[]);
      assert((await page.evaluate(()=>scrollY))>0,"legacy scroll remains page scroll");
      await page.evaluate(()=>rx("APKC_LOCAL_JAR_WHEEL_V1"));
      await wheel(200);assert.deepEqual(await wheels(),[],"requires correlated input support");
      await page.evaluate(()=>rx("APKC_LOCAL_JAR_CLICK_RECEIPT_V1"));
      await other.focus();await wheel(200);assert.deepEqual(await wheels(),[]);
      await canvas.focus();await wheel(500);
      assert.deepEqual(await wheels(),[[1,"W2 1 320 240 3"]]);
      assert.equal(await page.evaluate(()=>scrollY),0,"focused active guest receives wheel rather than page");
      await wheel(-200);assert.equal((await wheels()).length,1,"no queue before receipt");
      await page.evaluate(()=>paint("blue",99));await wheel(-100);
      assert.equal((await wheels()).length,1,"wrong receipt does not release");
      await page.evaluate(()=>paint("blue",1));await page.waitForFunction(()=>wheelFrames===2);
      await wheel(-1);assert.deepEqual((await wheels()).at(-1),[1,"W2 2 320 240 -1"]);
      await page.evaluate(()=>paint("green",2));await page.waitForFunction(()=>wheelFrames===3);
      await page.keyboard.down("Control");await wheel(100);await page.keyboard.up("Control");
      await wheel(0,300);assert.equal((await wheels()).length,2);
      await page.evaluate(()=>document.querySelector("#screen").dispatchEvent(new WheelEvent("wheel",{deltaY:100,bubbles:true,cancelable:true})));
      assert.equal((await wheels()).length,2,"synthetic input is ignored");
      if(touch){
        await move();await canvas.tap({position:{x:30,y:30}});
        // A tap belongs to the ordinary pointer path, not a synthetic wheel.
        assert.equal((await wheels()).length,2);
      }
      await page.evaluate(()=>{panel.suspendPresentation();});
      await wheel(200);assert.equal((await wheels()).length,2);
      await page.evaluate(()=>panel.close());await wheel(200);assert.equal((await wheels()).length,2);
      assert.deepEqual(faults,[]);
      console.log("APKC_DESKTOP_REAL_WHEEL_CORRELATED_GUEST_SCOPE_OK touch="+touch);
      await page.close();
    }
  }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
