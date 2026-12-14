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
  // Startup pulses are observational: do not bank a slow initial capture
  // ahead of the first touch, even when DONE beats the PNG decode.
  {
    const output=[],images=[],events=new Map();
    global.Image=class{constructor(){this.width=640;this.height=480;images.push(this);}};
    const vm={add_listener:(name,fn)=>events.set(name,fn),remove_listener:name=>events.delete(name),
      serial_send_bytes:(uart,bytes)=>output.push(Buffer.from(bytes).toString())};
    const canvas={width:640,height:480,getContext:()=>({drawImage(){},clearRect(){}}),
      addEventListener(){},removeEventListener(){}};
    const session=desktopSession();
    let frames=0;
    const panel=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>frames++);
    const send=line=>{for(const byte of Buffer.from(line+'\n'))events.get('serial0-output-byte')(byte);};
    send('APKC_LOCAL_JAR_STARTED_AS_UID_1000');send('APKC_LOCAL_JAR_REFRESH_RECEIPT_V1');
    for(let n=0;n<35;n++)panel.pollStartup();
    send('SWING_FRAME_REFRESH_DONE 1'); // no window yet
    assert.deepEqual(output,['S3 1 0\n']);
    panel.pollStartup();
    assert.deepEqual(output,['S3 1 0\n','S3 2 0\n']);
    send('APKC_LOCAL_JAR_WINDOW_MAPPED');
    send('SWING_FRAME_REFRESH_PNG 2 1 AAAA');
    send('SWING_FRAME_REFRESH_DONE 2');
    panel.pollStartup();
    assert.equal(output.length,2,"DONE cannot turn in-progress PNG decode into another startup capture");
    images[0].onerror();
    panel.pollStartup();
    assert.equal(output.at(-1),'S3 3 0\n',"bad image must not stall startup");
    send('SWING_FRAME_REFRESH_PNG 3 2 AAAA');
    for(let n=0;n<35;n++)panel.pollStartup();
    images[1].onload();
    send('SWING_FRAME_REFRESH_DONE 3');
    panel.pollStartup();
    assert.equal(output.length,3,"the first shown frame must not flush an obsolete startup pulse");
    assert.equal(frames,1);
    panel.probe(); // explicit refresh must still be allowed after readiness
    assert.equal(output.at(-1),'S3 4 2\n');
    panel.probe();
    send('SWING_FRAME_REFRESH_DONE 4');
    assert.equal(output.at(-1),'S3 5 2\n',"explicit trailing refresh is kept");
    panel.close();
  }
  {
    const sent=[];
    const legacy=desktopRefresh(id=>sent.push(id),{schedule:()=>99,cancel:()=>{}});
    legacy.poll();
    legacy.poll();
    legacy.frame();
    assert.deepEqual(sent,[0,0],"older bridge keeps original polling behavior");
    legacy.close();
  }
  {
    let now=0,next=0;
    const timers=new Map(),output=[],images=[],events=new Map();
    const saved=[global.setTimeout,global.clearTimeout];
    global.setTimeout=(fn,delay)=>{timers.set(++next,{fn,at:now+delay});return next;};
    global.clearTimeout=id=>timers.delete(id);
    const advance=time=>{
      now=time;
      for(const [id,timer] of [...timers])if(timer.at<=now && timers.delete(id))timer.fn();
    };
    global.Image=class{constructor(){this.width=640;this.height=480;images.push(this);}};
    const vm={add_listener:(name,fn)=>events.set(name,fn),remove_listener:name=>events.delete(name),
      serial_send_bytes:(uart,bytes)=>output.push(Buffer.from(bytes).toString())};
    const canvas={width:640,height:480,getContext:()=>({drawImage(){},clearRect(){}}),
      addEventListener(){},removeEventListener(){}};
    const session=desktopSession();
    let frames=0;
    try {
      const panel=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>{
        if (++frames===1) panel.warmup(); // same on-first-present entry point as the page
      });
      const send=line=>{for(const byte of Buffer.from(line+'\n'))events.get('serial0-output-byte')(byte);};
      send('APKC_LOCAL_JAR_STARTED_AS_UID_1000');send('APKC_LOCAL_JAR_REFRESH_RECEIPT_V1');
      send('APKC_LOCAL_JAR_WINDOW_MAPPED');
      send('SWING_FRAME_REFRESH_PNG 1 1 AAAA');images[0].onload();
      advance(650);
      assert.deepEqual(output,['S3 1 0\n'],"first-paint warmup cannot queue behind its initial receipt");
      send('SWING_FRAME_REFRESH_DONE 1');
      advance(1300);
      assert.equal(output.at(-1),'S3 2 1\n');
      advance(30_000);
      send('SWING_FRAME_REFRESH_DONE 1');
      advance(60_000);
      assert.equal(output.length,2,"second warmup needs exact receipt of first after long guest delay");
      send('SWING_FRAME_REFRESH_PNG 2 2 AAAA');
      send('SWING_FRAME_REFRESH_DONE 2');
      advance(70_000);
      assert.equal(output.length,2,"warmup spacing starts after decode too");
      images[1].onload();
      advance(71_899);
      assert.equal(output.length,2,"usable input window after first warmup");
      advance(71_900);
      assert.equal(output.at(-1),'S3 3 2\n');
      send('SWING_FRAME_REFRESH_DONE 3');
      advance(80_000);
      assert.equal(output.length,3,"warmup never loops after two samples");
      panel.warmup();
      panel.probe();
      assert.equal(output.at(-1),'S3 4 2\n',"explicit button remains immediate");
      send('SWING_FRAME_REFRESH_DONE 4');
      advance(90_000);
      assert.equal(output.length,4,"old warmup cannot jump ahead after explicit user action");
      panel.close();
      assert.equal(timers.size,0);
    } finally {
      [global.setTimeout,global.clearTimeout]=saved;
    }
  }
  console.log('APKC_X11_TAGGED_REFRESH_SINGLE_OUTSTANDING_AND_FRESHNESS_OK');
  console.log('APKC_X11_STARTUP_POLLS_AND_BOUNDED_TWO_STAGE_WARMUP_OK');
})().catch(error=>{console.error(error);process.exitCode=1;});
