// Prove the optional dimensions are negotiated before revealing data or input.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
(async()=>{
  const src=fs.readFileSync(path.join(__dirname,"desktop-panel.js"),"utf8");
  const {desktopPanel}=await import("data:text/javascript;base64,"+Buffer.from(src).toString("base64"));
  for (const [width,height,option] of [[800,600,{tall:true}],[1024,768,{wide:true}]]) {
  const w=new EventTarget(), d=new EventTarget(), c=new EventTarget();
  Object.assign(d,{defaultView:w,hidden:false});
  const drawn=[];
  Object.assign(c,{ownerDocument:d,width,height,hidden:false,focus(){},setPointerCapture(){},hasPointerCapture(){return false;},
    getBoundingClientRect:()=>({left:12,top:16,width:width/4,height:height/4}),
    getContext:()=>({drawImage(){drawn.push("frame");},clearRect(){}})});
  let lookupKeys=[],listener,valid=false;
  const session={acceptsFrame:()=>valid,activeFrame:()=>true};
  const vm={add_listener:(e,f)=>{listener=f;},remove_listener(){},
    serial_send_bytes:(port,bin)=>{assert.equal(port,1);lookupKeys.push(Buffer.from(bin).toString("ascii").trim());}};
  let incomingWidth=width,incomingHeight=height;
  global.Image=class {
    set src(v){this.width=incomingWidth;this.height=incomingHeight;this.onload();}
  };
  const rx=line=>Buffer.from(line+'\n').forEach(n=>listener(n));
  const panel=desktopPanel(vm,c,session,()=>{},()=>{},option);
  try{
    const mark='APKC_LOCAL_JAR_SCREEN_'+width+'_'+height+'_V1';
    rx(mark); valid=true;
    rx('SWING_FRAME_PNG AA=='); assert.deepEqual(drawn,[]);
    assert(!panel.typeText('key'));
    rx(mark+' garbage');
    rx(width===800?'APKC_LOCAL_JAR_SCREEN_1024_768_V1':'APKC_LOCAL_JAR_SCREEN_800_600_V1');
    rx('SWING_FRAME_PNG AA=='); assert.deepEqual(drawn,[]);
    c.width=640;rx(mark);c.width=width;
    rx('SWING_FRAME_PNG AA=='); assert.deepEqual(drawn,[]);
    rx(mark);
    incomingWidth=640;incomingHeight=480;rx('SWING_FRAME_PNG AA==');assert.deepEqual(drawn,[]);
    incomingWidth=width;incomingHeight=height;rx('SWING_FRAME_PNG AA==');assert.deepEqual(drawn,['frame']);
    const touch=(event,x,y)=>c.dispatchEvent(Object.assign(new Event(event),
        {button:0,isPrimary:true,pointerId:1,pointerType:'touch',clientX:12+x/4,clientY:16+y/4}));
    touch('pointerdown',width-1,height-1);touch('pointerup',width-1,height-1);
    assert(lookupKeys.includes('C '+(width-1)+' '+(height-1)));
    lookupKeys=[];
    touch('pointerdown',width,height-1);touch('pointerup',width,height-1);
    assert(!lookupKeys.some(line=>line.startsWith('C ')));
    assert(panel.typeText('key')); assert(lookupKeys.includes('T key'));
  }finally{panel.close();}
  }
  console.log('APKC_DESKTOP_WIDE_MOBILE_POINTER_AND_HANDSHAKE_OK');
  console.log('APKC_DESKTOP_TALL_MARKER_REQUIRED_AND_LEGACY_SIZE_REJECTED_OK');
})().catch(e=>{console.error(e);process.exitCode=1;});
