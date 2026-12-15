// Chromium touch input through production X11 view; only the guest UART is stubbed.
const {chromium}=require("playwright");
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const html='<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">'+
  '<canvas id="openjdk" tabindex="0" width="640" height="480" style="width:360px;touch-action:none"></canvas>';
const server=http.createServer((req,res)=>{
  if(req.url==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end(html);
  if(!["/desktop-panel.js","/desktop-session.js"].includes(req.url))return res.writeHead(404).end();
  res.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(__dirname,req.url)));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  try{
    const page=await browser.newPage({isMobile:true,hasTouch:true,viewport:{width:390,height:720}});
    await page.goto("http://127.0.0.1:"+server.address().port);
    await page.evaluate(async()=>{
      const {desktopPanel}=await import("/desktop-panel.js"),{desktopSession}=await import("/desktop-session.js");
      const canvas=document.querySelector("canvas"),session=desktopSession();
      let listener;
      window.sent=[];
      desktopPanel({add_listener(_,cb){listener=cb;},serial_send_bytes(port,bytes){
        sent.push([port,new TextDecoder().decode(bytes).trim()]);
      }},canvas,session,line=>session.marker(line),()=>window.ready=true);
      const rx=line=>{for(const byte of new TextEncoder().encode(line+"\n"))listener(byte);};
      rx("APKC_LOCAL_JAR_STARTED_AS_UID_1000");
      rx("APKC_LOCAL_JAR_WINDOW_MAPPED");
      rx("APKC_LOCAL_JAR_POINTER_V1");
      rx("SWING_FRAME_PNG "+canvas.toDataURL().split(",")[1]);
    });
    await page.waitForFunction(()=>window.ready);
    const cdp=await page.context().newCDPSession(page);
    const touch=(type,x,y)=>cdp.send("Input.dispatchTouchEvent",{type,touchPoints:x===undefined?[]:[{id:1,x,y}]});
    const width=value=>page.locator("#openjdk").evaluate((canvas,width)=>{canvas.style.width=width+"px";
      return canvas.getBoundingClientRect().width;},value);
    const pointerLines=()=>page.evaluate(()=>sent.map(([,m])=>m).filter(m=>/^[CPMRX](?: |$)/.test(m)));

    await touch("touchStart",178,120);
    assert.equal(await width(280),280);
    await touch("touchEnd");
    assert.deepEqual(await pointerLines(),[],"resized tap cannot click a remapped X11 position");

    await touch("touchStart",120,120);
    await touch("touchEnd");
    assert.match((await pointerLines()).at(-1),/^C 256 256$/,"a fresh gesture uses the new transform");

    await touch("touchStart",100,115);
    await touch("touchMove",150,115);
    assert.match((await pointerLines()).slice(1).join(";"),/^P 1 [\d ]+;M [\d ]+$/);
    assert.equal(await width(320),320);
    await touch("touchEnd");
    assert.equal((await pointerLines()).at(-1),"X","resized active drag releases via cancellation");
    assert.equal((await pointerLines()).filter(m=>m==="X").length,1);
    assert.equal((await pointerLines()).filter(m=>m.startsWith("R ")).length,0);
    console.log("APKC_X11_MOBILE_LAYOUT_CHANGE_DROPS_TAP_AND_CANCELS_DRAG_OK");
    const addOutsideTouch=(x,y)=>cdp.send("Input.dispatchTouchEvent",{type:"touchStart",
      touchPoints:[{id:1,x,y},{id:2,x:160,y:500}]});
    const beforeChord=await pointerLines();
    await touch("touchStart",100,120);
    await addOutsideTouch(100,120);
    await touch("touchEnd");
    assert.deepEqual(await pointerLines(),beforeChord,"a second finger off-canvas cancels a pending click");
    await touch("touchStart",100,120);
    await touch("touchMove",150,120);
    await addOutsideTouch(150,120);
    await touch("touchEnd");
    assert.match((await pointerLines()).slice(beforeChord.length).join(";"),/^P 1 [\d ]+;M [\d ]+;X$/,
      "a second finger off-canvas cancels the held guest button exactly once");
    const afterChord=await pointerLines();
    await touch("touchStart",100,120);
    await touch("touchEnd");
    assert.match((await pointerLines()).slice(afterChord.length).join(";"),/^C [\d ]+$/,
      "a fresh one-finger click still reaches the guest");
    console.log("APKC_X11_MOBILE_SECOND_FINGER_OFF_CANVAS_CANCELS_GUEST_GESTURE_OK");
  }finally{await browser.close();server.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
