"use strict";
const assert=require("node:assert/strict"), fs=require("node:fs"), path=require("node:path");
const load=name=>import("data:text/javascript;base64,"+fs.readFileSync(path.join(__dirname,name)).toString("base64"));
(async()=>{
 const {desktopPanel}=await load("desktop-panel.js"),{desktopSession}=await load("desktop-session.js");
 for(const [wide,delay,width,height] of [[false,1200,640,480],[true,1800,1024,768]]){
  const timers=new Map(), sent=[], images=[], paints=[];
  let now=0,id=0,serial;
  const old=[global.Image,global.setTimeout,global.clearTimeout];
  global.Image=class {constructor(){this.width=width;this.height=height;images.push(this);}};
  global.setTimeout=(fn,ms)=>{timers.set(++id,{fn,time:now+ms});return id;};
  global.clearTimeout=id=>timers.delete(id);
  const step=ms=>{
   const finish=now+ms;
   for(;;){
    const next=[...timers].sort((a,b)=>a[1].time-b[1].time)[0];
    if(!next||next[1].time>finish)break;
    now=next[1].time;timers.delete(next[0]);next[1].fn();
   }
   now=finish;
  };
  const doc=Object.assign(new EventTarget(),{hidden:false,defaultView:new EventTarget()});
  const canvas=Object.assign(new EventTarget(),{
   ownerDocument:doc,width,height,hidden:true,focus(){},setPointerCapture(){},hasPointerCapture:()=>false,
   getBoundingClientRect:()=>({width,height,left:0,top:0}),
   getContext:()=>({drawImage:img=>paints.push(img),clearRect(){}}),
  });
  const vm={add_listener:(name,cb)=>serial=cb,remove_listener:()=>serial=null,
   serial_send_bytes:(uart,bytes)=>{assert.equal(uart,1);sent.push(Buffer.from(bytes).toString().trim());}};
  const session=desktopSession();
  const panel=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>{}, {wide,liveFrames:true});
  const line=msg=>Buffer.from(msg+"\n").forEach(byte=>serial?.(byte));
  const frame=(receipt,id)=>line("SWING_FRAME_REFRESH_PNG "+receipt+" "+id+" AAAA");
  const done=receipt=>line("SWING_FRAME_REFRESH_DONE "+receipt);
  const ptr=type=>canvas.dispatchEvent(Object.assign(new Event(type),{pointerId:1,isPrimary:true,button:0,clientX:20,clientY:20}));
  const visible=flag=>{doc.hidden=!flag;doc.dispatchEvent(new Event("visibilitychange"));};
  try{
   visible(false);
   line("APKC_LOCAL_JAR_STARTED_AS_UID_1000");
   line("APKC_LOCAL_JAR_REFRESH_RECEIPT_V1");
   line("APKC_LOCAL_JAR_WINDOW_MAPPED");
   if(wide)line("APKC_LOCAL_JAR_SCREEN_1024_768_V1");
   line("APKC_LOCAL_JAR_POINTER_V1");
   line("APKC_LOCAL_JAR_CLICK_RECEIPT_V1");
   panel.pollStartup();
   step(15_000);
   assert.equal(sent.length,0,"initial discovery waits for a visible tab");
   visible(true);
   step(15_000);
   assert.deepEqual(sent,["S3 1 0"],"first window must not create a capture queue");
   frame(1,1);images.at(-1).onload();done(1);
   step(15_000);
   assert.deepEqual(sent,["S3 1 0"],"hidden Canvas must not request background frames");
   canvas.hidden=false;panel.resumePresentation();
   step(delay-1);assert.equal(sent.length,1);
   step(1);assert.equal(sent.at(-1),"S3 2 1");
   step(100_000);assert.equal(sent.length,2,"slow transport must not retry");
   frame(2,2);done(2);
   step(4*delay);assert.equal(sent.length,2,"no sampling while decoding current frame");
   images.at(-1).onload();
   step(delay);assert.equal(sent.at(-1),"S3 3 2");
   line("SWING_FRAME_REFRESH_SAME 3 2");done(3);
   assert.equal(paints.length,2,"unchanged capture performs no Canvas draw");
   ptr("pointerdown");ptr("pointerup");
   assert.equal(sent.at(-1),"C2 1 20 20");
   step(6*delay);assert.equal(sent.length,4,"awaiting exact click cannot queue polling");
   line("SWING_FRAME_CLICK 1 AAAA");images.at(-1).onload();
   panel.suspendPresentation();canvas.hidden=true;
   step(30_000);assert.equal(sent.length,4);assert.equal(timers.size,0);
   canvas.hidden=false;panel.resumePresentation();
   assert.equal(sent.at(-1),"S3 4 0","return needs a fresh full capture");
   frame(4,4);images.at(-1).onload();done(4);
   visible(false);step(30_000);assert.equal(sent.length,5);assert.equal(timers.size,0);
   visible(true);step(delay);assert.equal(sent.at(-1),"S3 5 4");
   panel.probe(); // queue a visible demand behind the in-flight S3.
   visible(false);
   panel.probe(); // stale UI callbacks and late receipts cannot send behind the tab.
   done(5);
   step(30_000);
   assert.equal(sent.length,6,"tab-hidden DONE cannot flush an obsolete queued capture");
   visible(true);
   step(delay);
   assert.equal(sent.at(-1),"S3 6 4","the visible scheduler resumes once");
   done(6);
   panel.close();step(30_000);
   assert.equal(sent.length,7);assert.equal(timers.size,0);
   assert.equal(serial,null);
  }finally{panel.close();[global.Image,global.setTimeout,global.clearTimeout]=old;}
 }
 console.log("APKC_X11_LIVE_VISIBLE_ONLY_BOUNDED_REFRESH_NO_RETRY_OR_CLICK_QUEUE_OK");
})().catch(error=>{console.error(error);process.exitCode=1;});
