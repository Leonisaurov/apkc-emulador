// Chromium actual keyboard/click/tap; protocol fixture for a mapped Swing
// window. Asserts guest serial command order, not actual guest execution.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const vendor=process.argv[2]||__dirname;
const server=http.createServer((q,r)=>{
  if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name="viewport" content="width=device-width,initial-scale=1"><button id="outside">Otro</button><canvas width="640" height="480" tabindex="0" style="display:block;width:320px;touch-action:none"></canvas>');
  if(!["/desktop-panel.js","/desktop-session.js"].includes(q.url))return r.writeHead(404).end();
  r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(vendor,q.url)));
});
(async()=>{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  try{
    for(const touch of [false,true]){
      const page=await browser.newPage({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720}});
      const errors=[];page.on("pageerror",e=>errors.push(String(e)));
      await page.goto("http://127.0.0.1:"+server.address().port);
      await page.evaluate(async()=>{
        const {desktopPanel}=await import("/desktop-panel.js"),{desktopSession}=await import("/desktop-session.js");
        const canvas=document.querySelector("canvas"),session=desktopSession();let listener;
        window.sent=[];window.frames=0;
        window.panel=desktopPanel({add_listener(_,cb){listener=cb;},remove_listener(){listener=null;},
          serial_send_bytes(port,bytes){sent.push([port,new TextDecoder().decode(bytes).trim()]);}},
          canvas,session,line=>session.marker(line),()=>++frames);
        window.rx=line=>{for(const b of new TextEncoder().encode(line+"\n"))listener(b);};
        window.png=(prefix="SWING_FRAME_PNG ")=>{
          const pic=document.createElement("canvas");pic.width=640;pic.height=480;
          pic.getContext("2d").fillRect(0,0,640,480);
          rx(prefix+pic.toDataURL().split(",")[1]);
        };
        rx("APKC_LOCAL_JAR_STARTED_AS_UID_1000");rx("APKC_LOCAL_JAR_WINDOW_MAPPED");
        rx("APKC_LOCAL_JAR_POINTER_V1");rx("APKC_LOCAL_JAR_CLICK_RECEIPT_V1");
        rx("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_V1");panel.setInitialKeyFocus(true);
        png();
      });
      await page.waitForFunction(()=>frames===1);
      const canvas=page.locator("canvas");
      const click=()=>touch?canvas.tap({position:{x:20,y:20}}):canvas.click({position:{x:20,y:20}});
      const commands=()=>page.evaluate(()=>sent.map(([,s])=>s).filter(s=>/^(T2?|C2|E|F)\b/.test(s)));
      await canvas.focus();await page.keyboard.press("a");await page.keyboard.press("b");
      await click();
      await page.waitForFunction(()=>sent.some(([,s])=>s==="T ab"));
      const afterText=await commands();
      if(process.env.APKC_BASELINE==="1")assert.deepEqual(afterText,["C2 1 40 40","T ab"]);
      else assert.deepEqual(afterText,["T ab","C2 1 40 40"]);
      await page.evaluate(()=>png("SWING_FRAME_CLICK 1 "));
      await page.waitForFunction(()=>frames===2);

      await page.keyboard.press("c");await page.keyboard.press("Enter");await click();
      await page.evaluate(()=>png("SWING_FRAME_CLICK 2 "));
      await page.waitForFunction(()=>frames===3);
      const afterEnter=await commands();
      if(process.env.APKC_BASELINE==="1")assert.deepEqual(afterEnter.slice(2),["T c","C2 2 40 40","F E"]);
      else assert.deepEqual(afterEnter.slice(2),["T c","F E","C2 2 40 40"]);

      // Browser focus loss still cancels unsent text and a delayed Enter.
      await page.keyboard.press("d");await page.locator("#outside").focus();
      await page.waitForTimeout(400);assert.deepEqual(await commands(),afterEnter);
      await canvas.focus();await page.keyboard.press("e");await page.keyboard.press("Enter");
      await page.evaluate(()=>panel.suspendPresentation());
      await page.evaluate(()=>{png();panel.resumePresentation();png();});
      await page.waitForFunction(()=>frames===4);
      assert.deepEqual((await commands()).slice(afterEnter.length),["T e"]);
      assert.deepEqual(errors,[]);
      console.log(JSON.stringify({touch,afterText,afterEnter,final:await commands()}));
      await page.evaluate(()=>panel.close());await page.close();
    }
  }finally{await browser.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
