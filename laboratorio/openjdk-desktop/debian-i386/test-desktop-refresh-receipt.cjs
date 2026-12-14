'use strict';
const assert=require('node:assert/strict'),{readFileSync}=require('node:fs'),{join}=require('node:path');
const load=name=>import('data:text/javascript;base64,'+readFileSync(join(__dirname,name)).toString('base64'));
(async()=>{
  const {desktopPanel,desktopRefresh}=await load('desktop-panel.js'),{desktopSession}=await load('desktop-session.js');
  let time=0,seq=0;
  const tasks=new Map(),oldTimers=new Map(),sent=[];
  const controller=desktopRefresh(id=>sent.push([time,id]),{
    watchdogMs:12,schedule:(fn,delay)=>{tasks.set(++seq,{fn,at:time+delay});oldTimers.set(seq,fn);return seq;},
    cancel:id=>tasks.delete(id),
  });
  const advance=now=>{
    time=now;
    for(const [id,task] of [...tasks])if(task.at<=time){tasks.delete(id);task.fn();}
  };
  controller.request();advance(3);controller.negotiate();
  assert.deepEqual(sent,[[0,0],[3,1]]);
  oldTimers.get(1)();
  for(let t=4;t<42;t++){advance(t);controller.request();controller.frame();}
  assert.equal(tasks.size,0,"an outstanding capture must not have a resend timer");
  assert.deepEqual(sent,[[0,0],[3,1]],"a measured 20s+ guest queue must not retry");
  controller.done(2);controller.done(0);
  assert(controller.matches(1)&&!controller.matches(2));
  controller.done(1);assert.deepEqual(sent.at(-1),[41,2]);
  controller.holdForInput();controller.request();controller.done(1);controller.done(2);
  controller.releaseInput();controller.request();
  assert.deepEqual(sent.map(x=>x[1]),[0,1,2,3],"input pressures cannot queue captures");
  controller.close();controller.done(3);controller.request();
  assert(!controller.matches(3)&&sent.length===4);

  for(const [width,height,options] of [[640,480,{}],[800,600,{tall:true}],[1024,768,{wide:true}]]){
    const output=[],images=[],frames=[],events=new Map();
    global.Image=class{constructor(){this.width=width;this.height=height;images.push(this);}};
    const vm={add_listener:(name,f)=>events.set(name,f),remove_listener:name=>events.delete(name),
      serial_send_bytes:(uart,bytes)=>output.push([uart,Buffer.from(bytes).toString()])};
    const canvas={width,height,getContext:()=>({drawImage:img=>frames.push(img),clearRect:()=>{}}),
      addEventListener(){},removeEventListener(){}};
    const session=desktopSession();
    let presented=0;
    const panel=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>presented++,options);
    const send=line=>{for(const byte of Buffer.from(line+'\n'))events.get('serial0-output-byte')(byte);};
    const marker='APKC_LOCAL_JAR_REFRESH_RECEIPT_V1';
    send(marker);assert.equal(output.length,0,"pre-start marker ignored");
    send('APKC_LOCAL_JAR_STARTED_AS_UID_1000');send(marker);send(marker);
    assert.deepEqual(output,[[1,'S3 1 0\n']],"exactly one first correlated request before window");
    panel.probe();send('SWING_FRAME_REFRESH_DONE 01');send('SWING_FRAME_REFRESH_DONE 2');
    assert.equal(output.length,1);
    send('SWING_FRAME_REFRESH_DONE 1'); // not mapped yet, acknowledges without drawing
    assert.deepEqual(output.at(-1),[1,'S3 2 0\n']);
    send('APKC_LOCAL_JAR_WINDOW_MAPPED');
    if(width!==640)send('APKC_LOCAL_JAR_SCREEN_'+width+'_'+height+'_V1');
    send('APKC_LOCAL_JAR_FRAME_REUSE_V1');
    panel.probe();send('SWING_FRAME_PNG AAAA');images.at(-1).onload();
    send('SWING_FRAME_REFRESH_PNG 1 2 AAAA'); // old receipt
    assert.equal(images.length,1);
    send('SWING_FRAME_REFRESH_PNG 2 1 AAAA');images.at(-1).onload();
    assert.equal(presented,2);
    assert.equal(output.length,2,"decoded legacy or tagged frames alone cannot dispatch");
    send('SWING_FRAME_REFRESH_DONE 2');
    assert.deepEqual(output.at(-1),[1,'S3 3 1\n']); // latest decoded cache ID was sent
    panel.probe();send('SWING_FRAME_REFRESH_SAME 2 1');
    assert.equal(presented,2,"previous SAME cannot present or finish");
    send('SWING_FRAME_REFRESH_SAME 3 1');
    assert.equal(presented,3);
    send('SWING_FRAME_REFRESH_DONE 3');
    assert.deepEqual(output.at(-1),[1,'S3 4 1\n']);
    send('SWING_FRAME_REFRESH_PNG 4 2 !!!!');
    assert.equal(images.length,2,"malformed image cannot present");
    panel.probe();send('SWING_FRAME_REFRESH_DONE 4');
    assert.deepEqual(output.at(-1),[1,'S3 5 1\n'],"valid DONE retires a discarded PNG safely");
    assert.equal(frames.length,2);
    panel.close();
    assert.equal(events.size,0);
  }
  console.log('APKC_X11_TAGGED_REFRESH_SINGLE_OUTSTANDING_AND_FRESHNESS_OK');
})().catch(error=>{console.error(error);process.exitCode=1;});
