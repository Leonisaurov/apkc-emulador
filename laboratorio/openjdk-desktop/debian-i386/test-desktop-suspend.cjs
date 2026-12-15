const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const load=name=>import('data:text/javascript;base64,'+fs.readFileSync(path.join(__dirname,name)).toString('base64'));
(async()=>{
  const {desktopPanel}=await load('desktop-panel.js'),{desktopSession}=await load('desktop-session.js');
  let now=0,timerId=0,read;
  const timers=new Map(),sent=[],images=[],drawn=[];
  const originals=[global.setTimeout,global.clearTimeout,global.Image];
  global.Image=class{constructor(){this.width=640;this.height=480;images.push(this);}};
  global.setTimeout=(run,delay)=>{timers.set(++timerId,{run,due:now+delay});return timerId;};
  global.clearTimeout=id=>timers.delete(id);
  const advance=ms=>{
    now+=ms;
    for(const [id,task] of [...timers])if(task.due<=now&&timers.delete(id))task.run();
  };
  const canvas=new EventTarget();
  Object.assign(canvas,{width:640,height:480,focus(){},setPointerCapture(){},hasPointerCapture:()=>false,
    getBoundingClientRect:()=>({width:640,height:480,left:0,top:0}),
    getContext:()=>({drawImage(img){drawn.push(img);},clearRect(){}})});
  const vm={add_listener(name,cb){read=cb;},remove_listener(){read=null;},serial_send_bytes(port,bytes){
    assert.equal(port,1);sent.push(Buffer.from(bytes).toString().trim());
  }};
  const session=desktopSession();
  let frames=0;
  const panel=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>frames++);
  const line=msg=>Buffer.from(msg+'\n').forEach(byte=>read?.(byte));
  const pointer=(name,x=20,y=20)=>canvas.dispatchEvent(Object.assign(new Event(name),{
    pointerId:1,isPrimary:true,button:0,clientX:x,clientY:y
  }));
  const tap=()=>{pointer('pointerdown');pointer('pointerup');};
  const key=letter=>{
    const event=Object.assign(new Event('keydown',{cancelable:true}),{key:letter});
    canvas.dispatchEvent(event);return event.defaultPrevented;
  };
  const force=number=>line('SWING_FRAME_REFRESH_DONE '+number);
  const capture=(ticket,id)=>line('SWING_FRAME_REFRESH_PNG '+ticket+' '+id+' AAAA');
  try {
    line('APKC_LOCAL_JAR_STARTED_AS_UID_1000');
    line('APKC_LOCAL_JAR_REFRESH_RECEIPT_V1');
    line('APKC_LOCAL_JAR_WINDOW_MAPPED');
    for(const cap of ['POINTER','CLICK_RECEIPT','CTRL','SPECIAL_KEYS','FRAME_REUSE'])
      line('APKC_LOCAL_JAR_'+cap+'_V1');
    capture(1,1);images[0].onload();force(1);
    panel.settle();panel.probe();panel.probe();
    capture(2,2);
    assert.equal(key('x'),true);
    panel.suspendPresentation();panel.suspendPresentation();
    assert.equal(key('q'),false);
    assert.equal(panel.typeText('no'),false);
    assert.equal(panel.ctrlLetter('a'),false);
    assert.equal(panel.specialKey('tab'),false);
    panel.pressEnter();tap();panel.probe();panel.pollStartup();panel.warmup();panel.settle();
    line('SWING_FRAME_PNG_V2 3 AAAA');
    assert.equal(images.length,2,"capture not decoded while in console");
    advance(5000);
    assert.deepEqual(sent,['S3 1 0','S3 2 1'],"all background demand and queued text cancelled");
    panel.resumePresentation();panel.resumePresentation();
    assert.equal(panel.typeText('still'),false,"don't touch old visual while resuming");
    line('SWING_FRAME_REFRESH_SAME 2 1');force(12);
    assert.equal(frames,1);
    assert.equal(sent.length,2,"no second command while older exact receipt pending");
    force(2);
    assert.equal(sent.at(-1),'S3 3 0',"resume must ask for a complete fresh image");
    images[1].onload();
    assert.equal(frames,1,"decode that started before suspension can't repaint afterward");
    line('SWING_FRAME_REFRESH_SAME 3 1');
    line('SWING_FRAME_PNG_V2 4 AAAA');
    capture(2,10);
    assert.equal(frames,1);
    assert.equal(images.length,2,"new session epoch can't use hidden or old cache IDs");
    capture(3,5);images[2].onload();force(3);
    assert.equal(frames,2);
    assert.equal(panel.typeText('yes'),true);
    assert.equal(sent.at(-1),'T yes');
    tap();assert.equal(sent.at(-1),'C2 1 20 20');
    panel.suspendPresentation();panel.resumePresentation();
    assert.equal(sent.at(-1),'C2 1 20 20');
    line('SWING_FRAME_CLICK 2 AAAA');
    assert.equal(sent.at(-1),'C2 1 20 20',"wrong click receipt does not unlock capture");
    panel.suspendPresentation();
    line('SWING_FRAME_CLICK 1 '+ 'A'.repeat(188001));
    line('SWING_FRAME_CLICK 1 AAAA!');
    assert.equal(sent.at(-1),'C2 1 20 20',"oversize and invalid hidden payloads cannot settle the click");
    panel.resumePresentation();
    line('SWING_FRAME_CLICK 1 AAAA');
    assert.equal(sent.at(-1),'S3 4 0',"a valid receipt unlocks exactly one refresh without hidden paint");
    assert.equal(images.length,3);
    capture(4,6);images[3].onload();force(4);
    pointer('pointerdown');pointer('pointermove',45,45);
    assert.deepEqual(sent.slice(-2),['P 1 20 20','M 45 45']);
    panel.suspendPresentation();
    assert.equal(sent.at(-1),'X',"pause releases a held guest button");
    const count=sent.length;
    advance(300_000);
    assert.equal(sent.length,count,"pause can't leave drag or capture timers running");
    assert.equal(timers.size,0);
    panel.close();panel.resumePresentation();
    assert.equal(sent.length,count);
    assert.equal(drawn.length,3);
    assert.equal(read,null);
    console.log('APKC_X11_CONSOLE_SUSPEND_DRAINS_OLD_RECEIPTS_AND_RESUMES_ONE_FRESH_FRAME_OK');
  } finally {
    panel.close();
    [global.setTimeout,global.clearTimeout,global.Image]=originals;
  }
})().catch(e=>{console.error(e);process.exitCode=1;});
