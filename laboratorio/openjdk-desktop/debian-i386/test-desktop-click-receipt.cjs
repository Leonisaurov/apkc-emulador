// A slow guest must get a useful resample after handling input, not before.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
(async()=>{
  const src=fs.readFileSync(path.join(__dirname,"desktop-panel.js"));
  const {desktopPanel}=await import("data:text/javascript;base64,"+src.toString("base64"));
  let now=0,id=0,listener,draws=0;
  const timers=new Map(),sends=[],sent=()=>sends.map(([_,value])=>value);
  const advance=duration=>{
    const until=now+duration;
    for(;;){
      const pending=[...timers].filter(([,t])=>t.at<=until).sort((a,b)=>a[1].at-b[1].at)[0];
      if(!pending)break;
      const [key,t]=pending;timers.delete(key);now=t.at;t.fn();
    }
    now=until;
  };
  global.setTimeout=(fn,ms)=>{timers.set(++id,{at:now+ms,fn});return id;};
  global.clearTimeout=key=>timers.delete(key);
  const page=new EventTarget(),win=new EventTarget(),canvas=new EventTarget();
  Object.assign(page,{defaultView:win,hidden:false});
  Object.assign(canvas,{ownerDocument:page,width:640,height:480,focus(){},
    getBoundingClientRect:()=>({width:640,height:480,left:0,top:0}),
    setPointerCapture(){},hasPointerCapture:()=>false,
    getContext:()=>({drawImage(){draws++;},clearRect(){}})});
  const vm={add_listener:(e,f)=>{listener=f;},remove_listener:()=>{listener=null;},
    serial_send_bytes:(port,bin)=>{assert.equal(port,1);sends.push([now,Buffer.from(bin).toString("ascii").trim()]);}};
  const rx=line=>Buffer.from(line+"\n").forEach(n=>listener?.(n));
  let images=[];
  global.Image=class {set src(value){images.push(this);this.width=canvas.width;this.height=canvas.height;}};
  const paint=(fail=false)=>{const image=images.shift();assert(image);if(fail)image.onerror();else image.onload();};
  const tap=(x=206,y=457)=>{
    for(const name of ["pointerdown","pointerup"]){
      const event=Object.assign(new Event(name),{pointerId:1,button:0,isPrimary:true,clientX:x,clientY:y});
      canvas.dispatchEvent(event);
    }
  };
  const session={acceptsFrame:()=>true,activeFrame:()=>true};
  const panel=desktopPanel(vm,canvas,session,()=>{},()=>{});
  rx("APKC_LOCAL_JAR_FRAME_REUSE_V1");
  rx("APKC_LOCAL_JAR_CLICK_RECEIPT_V1");
  tap();
  assert.deepEqual(sent(),["C2 1 206 457"]);
  advance(45_000);
  rx("SWING_FRAME_PNG_V2 7 AA==");paint();
  advance(35_000);
  assert.deepEqual(sent(),["C2 1 206 457"]);
  rx("SWING_FRAME_CLICK 1 AA==");
  advance(3000);
  assert.deepEqual(sent(),["C2 1 206 457"],"must wait for decode and presentation");
  paint();
  advance(649);assert.equal(sent().length,1);
  advance(1);assert.deepEqual(sends[1],[83_650,"S2 0"]);
  assert.equal(draws,2);
  rx("SWING_FRAME_PNG_V2 8 AA==");paint();
  tap(206,390);tap(340,457);
  assert.deepEqual(sent().slice(-2),["C2 2 206 390","C2 3 340 457"]);
  rx("SWING_FRAME_CLICK 2 AA==");
  assert.equal(images.length,0,"stale click receipt cannot retire current input");
  rx("SWING_FRAME_CLICK 3 AA==");paint(true);
  advance(650);assert.equal(sent().at(-1),"S2 0","current decode failure keeps bounded fallback");
  rx("SWING_FRAME_PNG_V2 8 AA==");paint();
  tap();
  assert.equal(sent().at(-1),"C2 4 206 457");
  advance(120_649);assert.equal(sent().at(-1),"C2 4 206 457");
  advance(1);assert.equal(sent().at(-1),"S2 8","lost click receipt has a bounded watchdog");
  rx("SWING_FRAME_SAME 8");
  tap();
  const count=sent().length;
  panel.close();advance(240_000);
  assert.equal(sent().length,count,"no callbacks after teardown");
  assert.equal(timers.size,0);
  // Model the real wide-screen queue: an ordinary frame is on the wire
  // and another refresh was queued just before the tap. Neither that old
  // frame nor repeated manual/watchdog probes may put a capture ahead of
  // the click confirmation. Resume only once the matching frame paints.
  const backlog=desktopPanel(vm,canvas,session,()=>{},()=>{});
  rx("APKC_LOCAL_JAR_FRAME_REUSE_V1");
  rx("APKC_LOCAL_JAR_CLICK_RECEIPT_V1");
  const start=sent().length;
  backlog.probe();backlog.probe();
  tap();
  advance(30_000);
  for(let i=0;i<15;i++)backlog.probe();
  rx("SWING_FRAME_PNG_V2 1 AA==");paint();
  advance(50_000);backlog.probe();
  assert.deepEqual(sent().slice(start),["S2 0","C2 1 206 457"],"old capture and manual probes cannot queue ahead of click");
  rx("SWING_FRAME_CLICK 1 AA==");paint();
  advance(650);
  assert.deepEqual(sent().slice(start),["S2 0","C2 1 206 457","S2 0"],"one useful follow-up after click");
  backlog.close();
  const legacy=desktopPanel(vm,canvas,session,()=>{},()=>{});
  tap();
  assert.equal(sent().at(-1),"C 206 457");
  advance(650);
  assert.equal(sent().at(-1),"S");
  legacy.close();
  const ordered=desktopPanel(vm,canvas,session,()=>{},()=>{});
  rx("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_V1");
  ordered.setInitialKeyFocus(true);
  const key=key=>canvas.dispatchEvent(Object.assign(new Event("keydown",{cancelable:true}),{key}));
  const orderedStart=sent().length;
  key("x");key("y");tap(206,390);
  assert.deepEqual(sent().slice(orderedStart),["T xy","C 206 390"]);
  key("z");key("Enter");tap(340,457);
  assert.deepEqual(sent().slice(orderedStart),["T xy","C 206 390","T z","F E","C 340 457"]);
  advance(400);assert.deepEqual(sent().slice(orderedStart),["T xy","C 206 390","T z","F E","C 340 457"]);
  ordered.close();
  canvas.width=1024;canvas.height=768;
  const wide=desktopPanel(vm,canvas,session,()=>{},()=>{},{wide:true});
  rx("APKC_LOCAL_JAR_SCREEN_1024_768_V1");
  rx("APKC_LOCAL_JAR_FRAME_REUSE_V1");
  rx("APKC_LOCAL_JAR_CLICK_RECEIPT_V1");
  const wideStart=sent().length;
  tap(100,100);
  assert.match(sent().at(-1),/^C2 1 /);
  advance(134_000);
  assert.equal(sent().length,wideStart+1,"wide profile still quarantines earlier refreshes at the measured delay");
  rx("SWING_FRAME_CLICK 1 AA==");
  paint();
  advance(650);
  assert.equal(sent().at(-1),"S2 0","wide late receipt still presents and requests a useful sample");
  rx("SWING_FRAME_PNG_V2 1 AA==");paint();
  tap(100,100);
  advance(180_649);
  assert.match(sent().at(-1),/^C2 2 /,"wide watchdog remains finite");
  advance(1);
  assert.equal(sent().at(-1),"S2 1");
  wide.close();
  console.log("APKC_X11_DELAYED_CLICK_RECEIPT_SETTLES_AFTER_PAINT_NOT_QUEUE_OK");
})().catch(error=>{console.error(error);process.exitCode=1;});
