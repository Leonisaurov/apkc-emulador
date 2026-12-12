'use strict';
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const load = name => import('data:text/javascript;base64,' +
  readFileSync(join(__dirname,name)).toString('base64'));
(async () => {
  const {desktopSession} = await load('desktop-session.js');
  const {desktopPanel} = await load('desktop-panel.js');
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
  send(picture);
  session.terminate(); target.close(); images[2].onload();
  assert.equal(readyFrames,1); assert.equal(events.size,0); assert.equal(canvasEvents.size,0);
  assert.equal(pageEvents.size,0); assert.equal(windowEvents.size,0);
  assert.deepEqual(frames,[images[1],'clear']);
  const retry=desktopSession();
  assert.equal(retry.acceptsFrame(),false);
  retry.marker(start);
  assert.match(retry.marker("APKC_LOCAL_JAR_EXITED 17"),/sin presentar.*17/);
  retry.marker(mapped);
  assert.equal(retry.activeFrame(),false);
  const failed=desktopSession();
  assert.match(failed.marker("APKC_LOCAL_JAR_DISPLAY_FAILED"),/pantalla X11/);
  const rejected=desktopSession();
  assert.match(rejected.marker("APKC_LOCAL_JAR_DISK_REJECTED"),/solo lectura/);
  console.log('DESKTOP_WINDOW_MAP_DELAY_FAILURE_RESTART_NO_STALE_FRAMES_OK');
})().catch(e=>{console.error(e);process.exitCode=1;});
