'use strict';
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const load = name => import('data:text/javascript;base64,' +
  readFileSync(join(__dirname,name)).toString('base64'));
(async () => {
  const {desktopSession,desktopStartup} = await load('desktop-session.js');
  const {desktopPanel,desktopRefresh} = await load('desktop-panel.js');
  let id=0,time=0;
  const calls=[], tasks=new Map(), callbackHistory=new Map();
  const opts={schedule:(fn,delay)=>{
    const next=++id;
    tasks.set(next,{at:time+delay,fn});
    callbackHistory.set(next,fn);
    return next;
  },cancel:id=>tasks.delete(id),watchdogMs:10};
  function advance(until) {
    time=until;
    for(const [key,task] of [...tasks])if(task.at<=time){tasks.delete(key);task.fn();}
  }
  const prior=desktopRefresh(()=>calls.push(['prior',time]),opts);
  for(let i=0;i<100;i++)prior.request();
  assert.deepEqual(calls,[['prior',0]]);
  advance(3);prior.frame();
  assert.deepEqual(calls,[['prior',0],['prior',3]]);
  assert.equal(tasks.size,1);
  for(let i=0;i<100;i++)prior.request();
  advance(12);
  assert.equal(calls.length,2);
  advance(13);
  assert.deepEqual(calls,[['prior',0],['prior',3],['prior',13]]);
  prior.request();
  prior.close();
  const fresh=desktopRefresh(()=>calls.push(['fresh',time]),opts);
  fresh.request();fresh.request();
  callbackHistory.get(3)();prior.frame();prior.request();
  assert.deepEqual(calls.at(-1),['fresh',13]);
  advance(23);
  assert.deepEqual(calls.at(-1),['fresh',23]);
  fresh.close();
  advance(100);
  assert.equal(calls.length,5);
  assert.equal(tasks.size,0);
  // Looking for a window retains the old cadence. Once the guest says it
  // has mapped one, an expensive first PNG may still take multiple deadlines.
  const slowCalls=[];
  const slow=desktopRefresh(()=>slowCalls.push(time),opts);
  for(let t=100;t<=122;t+=2){advance(t);slow.request();}
  assert.deepEqual(slowCalls,[100,110,120],"discovery retains fast bounded retries");
  slow.mapped();
  for(let t=124;t<=222;t+=2){advance(t);slow.request();}
  assert.deepEqual(slowCalls,[100,110,120,142,182,222],"mapped guest does not queue shots every 10ms");
  slow.mapped(); // duplicate marker must not reset the watchdog
  advance(228);slow.frame();
  assert.deepEqual(slowCalls,[100,110,120,142,182,222,228]);
  slow.request();
  advance(238);assert.equal(slowCalls.at(-1),238,"returns to normal cadence after presentation");
  slow.close();
  advance(300);assert.equal(tasks.size,0);
  console.log("APKC_X11_MAPPED_FIRST_FRAME_BACKOFF_NO_DISCOVERY_DELAY_OK");
  const namedResults=[];
  const startTime=time;
  const budget={...opts,now:()=>time,bootMs:210,appMs:90,frameMs:90};
  const lifetime=desktopStartup(phase=>namedResults.push(phase),budget);
  const originalBoot=id;
  advance(startTime+170);lifetime.started();
  lifetime.started(); // duplicated ready markers cannot extend the lifetime
  lifetime.mapped();
  advance(startTime+211);
  callbackHistory.get(originalBoot)();
  assert.deepEqual(namedResults,[]);
  lifetime.mapped();lifetime.started();
  advance(startTime+260);
  assert.deepEqual(namedResults,[2]);
  lifetime.mapped();lifetime.started();
  advance(startTime+1000);assert.deepEqual(namedResults,[2]);
  const phase2Time=time;
  const consoleLife=desktopStartup(phase=>namedResults.push(phase),budget);
  consoleLife.mapped(); // unverified out of order is ignored
  advance(phase2Time+100);consoleLife.started();
  advance(phase2Time+150);consoleLife.started();
  advance(phase2Time+190);assert.deepEqual(namedResults,[2],"early receipt cannot shorten original boot allowance");
  advance(phase2Time+210);assert.deepEqual(namedResults,[2,1]);
  const closed=desktopStartup(phase=>namedResults.push(phase),budget);
  closed.close();advance(time+300);assert.deepEqual(namedResults,[2,1]);
  assert.equal(tasks.size,0);
  console.log("APKC_X11_STARTUP_PHASE_DEADLINES_NO_DUPLICATE_EXTENSION_OK");
  const events = new Map(), canvasEvents = new Map(), images = [], frames = [], output = [];
  global.Image = class { constructor(){images.push(this); this.width=640; this.height=480;} };
  const vm = {
    add_listener:(name,fn)=>events.set(name,fn), remove_listener:name=>events.delete(name),
    serial_send_bytes:(uart,chunk)=>output.push([uart,Buffer.from(chunk).toString()]),
  };
  const pageEvents=new Map(), windowEvents=new Map();
  const targetEvents=map=>({addEventListener:(name,fn)=>map.set(name,fn),removeEventListener:name=>map.delete(name)});
  const canvas = {
    ownerDocument:{...targetEvents(pageEvents),defaultView:targetEvents(windowEvents)},
    width:640,height:480,hidden:true,
    getBoundingClientRect:()=>({left:0,top:0,width:640,height:480}),
    setPointerCapture(){}, focus(){},
    getContext:()=>({drawImage:img=>frames.push(img), clearRect:()=>frames.push('clear')}),
    addEventListener:(name,fn)=>canvasEvents.set(name,fn),
    removeEventListener:name=>canvasEvents.delete(name),
  };
  const send = line => { for(const b of Buffer.from(line+'\n')) events.get('serial0-output-byte')(b); };
  const start = "APKC_LOCAL_JAR_STARTED_AS_UID_1000", mapped = "APKC_LOCAL_JAR_WINDOW_MAPPED";
  const picture = "SWING_FRAME_PNG AAAA";
  const session = desktopSession();
  let readyFrames=0;
  const target=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>readyFrames++);
  assert(pageEvents.has("visibilitychange") && windowEvents.has("blur"));
  send(picture); assert.equal(readyFrames,0); assert.equal(images.length,0);
  send(mapped); send(picture); assert.equal(images.length,0); // requires start, then observed map
  send(start); send(picture); assert.equal(images.length,0);
  target.probe(); assert.deepEqual(output,[[1,'S\n']]);
  send(mapped); send(picture); send(picture);
  assert.equal(images.length,2); assert.equal(readyFrames,0);
  images[1].onload(); images[0].onload();
  assert.equal(readyFrames,1); assert.deepEqual(frames,[images[1]]);
  canvas.hidden=false;
  target.probe();target.probe();
  const inputStart=output.length;
  const tap={button:0,isPrimary:true,clientX:42,clientY:61,pointerId:1};
  canvasEvents.get('pointerdown')(tap);canvasEvents.get('pointerup')(tap);
  assert(target.typeText('apkcproof'));
  assert.deepEqual(output.slice(inputStart),[[1,'C 42 61\n'],[1,'T apkcproof\n']]);
  send("SWING_FRAME_SAME 1"); // no negotiated receiver yet
  assert.equal(readyFrames,1);
  send("APKC_LOCAL_JAR_FRAME_REUSE_V1");
  send(picture); images[2].onload();
  assert.deepEqual(output.at(-1),[1,'S2 0\n']);
  send("SWING_FRAME_PNG_V2 1 AAAA");
  send("SWING_FRAME_SAME 1"); // image isn't decoded
  assert.equal(readyFrames,2);
  images[3].onload();
  assert.equal(readyFrames,3);
  target.probe();
  assert.deepEqual(output.at(-1),[1,'S2 1\n']);
  target.probe();
  send("SWING_FRAME_SAME 01"); send("SWING_FRAME_SAME 2");
  send("SWING_FRAME_SAME 2147483648");
  assert.equal(readyFrames,3);
  send("SWING_FRAME_SAME 1");
  assert.equal(readyFrames,4);
  assert.deepEqual(frames,[images[1],images[2],images[3]]);
  send("SWING_FRAME_PNG_V2 2 AAAA");
  send("SWING_FRAME_SAME 1"); // older version while newer PNG is decoding
  assert.equal(readyFrames,4);
  send(picture);
  images[5].onload(); images[4].onload(); // normal input frame invalidates the reusable id
  target.probe(); assert.deepEqual(output.at(-1),[1,'S2 0\n']);
  send("SWING_FRAME_SAME 1");
  assert.equal(readyFrames,5);
  const keyboard = key => canvasEvents.get('keydown')({key,preventDefault(){}});
  const keystrokesAfter = start => output.slice(start).map(x=>x[1]).filter(x=>/^[ET](?: |\n)/.test(x));
  let mark=output.length;
  keyboard('a'); windowEvents.get('blur')();
  await new Promise(resolve=>setTimeout(resolve,390));
  assert.deepEqual(keystrokesAfter(mark),[],"queued character must not flush after window blur");
  mark=output.length;
  keyboard('b'); keyboard('Enter'); // 'b' sent; Enter awaits a picture.
  canvasEvents.get('blur')();
  send("SWING_FRAME_PNG_V2 3 AAAA"); images.at(-1).onload();
  assert.deepEqual(keystrokesAfter(mark),["T b\n"],"delayed Enter must not submit after canvas blur");
  mark=output.length;
  keyboard('c'); canvas.ownerDocument.hidden=true;
  pageEvents.get('visibilitychange')();
  keyboard('d'); target.pressEnter(); assert(!target.typeText('hidden'));
  await new Promise(resolve=>setTimeout(resolve,390));
  assert.deepEqual(keystrokesAfter(mark),[],"a hidden page cannot flush or send keys");
  canvas.ownerDocument.hidden=false;
  pageEvents.get('visibilitychange')();
  keyboard('e'); keyboard('Enter');
  send("SWING_FRAME_PNG_V2 4 AAAA"); images.at(-1).onload();
  assert.deepEqual(keystrokesAfter(mark),["T e\n","E\n"],"a refocused session still submits fresh input");
  console.log('DESKTOP_QUEUED_KEYBOARD_CANCELS_ON_FOCUS_LOSS_OK');
  send("SWING_FRAME_PNG_V2 3 AAAA");
  session.terminate(); target.close(); images[8].onload();
  assert.equal(readyFrames,7); assert.equal(events.size,0); assert.equal(canvasEvents.size,0);
  assert.equal(pageEvents.size,0); assert.equal(windowEvents.size,0);
  assert.deepEqual(frames,[images[1],images[2],images[3],images[5],images[6],images[7],'clear']);
  const retry=desktopSession();
  assert.equal(retry.acceptsFrame(),false);
  retry.marker(start);
  assert.match(retry.marker("APKC_LOCAL_JAR_EXITED 17"),/sin presentar.*17/);
  retry.marker(mapped);
  assert.equal(retry.activeFrame(),false);
  const rejections = {
    "media-file": /límites del perfil/,
    archive: /no es válido/,
    manifest: /clase de inicio/,
    module: /requiere módulos/,
    classpath: /exactamente las bibliotecas/,
    "java-version": /versión de Java más reciente/,
    "java-preview": /vista previa/,
    "bundle-size": /tamaño total/,
  };
  for(const [code,expected] of Object.entries(rejections)){
    const rejected=desktopSession();
    assert.equal(rejected.marker("APKC_LOCAL_JAR_REJECTED bundle "+code+" untrusted.jar"),null);
    assert.match(rejected.marker("APKC_LOCAL_JAR_REJECTED bundle "+code),expected);
    rejected.marker(start); rejected.marker(mapped);
    assert.equal(rejected.acceptsFrame(),false);
  }
  assert.match(desktopSession().marker("APKC_LOCAL_JAR_REJECTED bundle"),/Comprueba los JAR/);
  assert.match(desktopSession().marker("APKC_LOCAL_JAR_REJECTED isolation"),/aislamiento/);
  console.log('APKC_TYPED_JAR_REJECTIONS_SAFE_BOUNDED_OK');
  const failed=desktopSession();
  assert.match(failed.marker("APKC_LOCAL_JAR_DISPLAY_FAILED"),/pantalla X11/);
  const rejected=desktopSession();
  assert.match(rejected.marker("APKC_LOCAL_JAR_DISK_REJECTED"),/solo lectura/);
  console.log('DESKTOP_WINDOW_MAP_DELAY_FAILURE_RESTART_NO_STALE_FRAMES_OK');
})().catch(e=>{console.error(e);process.exitCode=1;});
