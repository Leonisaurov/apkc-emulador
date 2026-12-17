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
    // Pointer Events do not send pointerup until the last mouse button
    // is released. Releasing left while holding right is a pointermove.
    const mouse=(type,x,y,button,buttons)=>cdp.send("Input.dispatchMouseEvent",
      {type,x,y,button,buttons,clickCount:1});
    const afterTouch=await pointerLines();
    await mouse("mousePressed",110,120,"left",1);
    await mouse("mousePressed",110,120,"right",3);
    await mouse("mouseReleased",110,120,"left",2);
    await mouse("mouseReleased",110,120,"right",0);
    assert.deepEqual(await pointerLines(),afterTouch,"release of right cannot complete a pending left click");

    await mouse("mousePressed",110,120,"left",1);
    await mouse("mouseMoved",160,120,"none",1);
    await mouse("mousePressed",160,120,"right",3);
    await mouse("mouseReleased",160,120,"left",2);
    await mouse("mouseMoved",190,120,"none",2);
    await mouse("mouseReleased",190,120,"right",0);
    assert.match((await pointerLines()).slice(afterTouch.length).join(";"),/^P 1 [\d ]+;M [\d ]+;X$/,
      "left release while right stays held cancels the guest drag exactly once");
    const afterMouse=await pointerLines();
    await mouse("mousePressed",110,120,"left",1);
    await mouse("mouseReleased",110,120,"left",0);
    assert.match((await pointerLines()).slice(afterMouse.length).join(";"),/^C [\d ]+$/,
      "fresh primary click still works after the chord");
    console.log("APKC_X11_MOUSE_CHORD_CANNOT_DELAY_OR_REPLAY_LEFT_GESTURE_OK");
    const pen=(type,x,y,button,buttons)=>cdp.send("Input.dispatchMouseEvent",
      {type,x,y,button,buttons,clickCount:1,pointerType:"pen"});
    const beforePen=await pointerLines();
    await pen("mousePressed",100,120,"left",1);
    await pen("mousePressed",100,120,"right",3);
    await pen("mouseReleased",100,120,"left",2);
    await pen("mouseReleased",100,120,"right",0);
    assert.deepEqual(await pointerLines(),beforePen,"pen barrel release cannot replay a tip tap");
    await pen("mousePressed",100,120,"left",1);
    await pen("mouseMoved",160,120,"none",1);
    await pen("mousePressed",160,120,"right",3);
    await pen("mouseReleased",160,120,"left",2);
    await pen("mouseMoved",190,120,"none",2);
    await pen("mouseReleased",190,120,"right",0);
    assert.match((await pointerLines()).slice(beforePen.length).join(";"),/^P 1 [\d ]+;M [\d ]+;X$/,
      "lifting pen tip with a held barrel button cancels precisely one guest drag");
    const afterPen=await pointerLines();
    await pen("mousePressed",100,120,"left",1);
    await pen("mouseReleased",100,120,"left",0);
    assert.match((await pointerLines()).slice(afterPen.length).join(";"),/^C [\d ]+$/,
      "a subsequent unmodified pen tap still works");
    console.log("APKC_X11_PEN_BARREL_CANNOT_DELAY_OR_REPLAY_TIP_GESTURE_OK");
    // Inject packed history into one real Chromium PointerEvent, since CDP
    // dispatchTouchEvent does not guarantee the browser will coalesce input.
    async function packNextMove(x,y) {
      await page.evaluate(({x,y})=>{
        document.addEventListener("pointermove",ev=>{
          if (ev.pointerType!=="touch") return;
          Object.defineProperty(ev,"getCoalescedEvents",{value:()=>[
            {clientX:x,clientY:y}, {clientX:ev.clientX,clientY:ev.clientY}
          ]});
        },{capture:true,once:true});
      },{x,y});
    }
    const beforePacked=await pointerLines();
    await touch("touchStart",120,120);
    await packNextMove(170,120);
    await touch("touchMove",121,120);
    await touch("touchEnd");
    const afterInside=await pointerLines();
    const packedDrag=afterInside.slice(beforePacked.length);
    assert.match(packedDrag.join(";"),/^P 1 [\d ]+;M [\d ]+;(?:M [\d ]+;)?R 1 [\d ]+$/,
      "a packed excursion returning to the origin must be a drag, never a tap");
    assert.ok(Number(packedDrag[1].split(" ")[1])-Number(packedDrag[0].split(" ")[2])>=80,
      "the first guest move must represent the excursion, not a 1 px return");
    await touch("touchStart",120,120);
    await packNextMove(380,120);
    await touch("touchMove",121,120);
    await touch("touchEnd");
    assert.deepEqual(await pointerLines(),afterInside,"an out-of-canvas packed sample cancels before any guest gesture");
    await touch("touchStart",120,120);
    await touch("touchMove",170,120);
    await packNextMove(380,120);
    await touch("touchMove",125,120);
    await touch("touchEnd");
    assert.match((await pointerLines()).slice(afterInside.length).join(";"),/^P 1 [\d ]+;M [\d ]+;X$/,
      "already held drag cancels exactly once on packed out-of-canvas history");
    console.log("APKC_X11_PACKED_POINTER_HISTORY_DOES_NOT_FABRICATE_TAPS_OK");
  }finally{await browser.close();server.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
