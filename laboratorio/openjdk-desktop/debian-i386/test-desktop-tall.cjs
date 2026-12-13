// Prove the optional dimensions are negotiated before revealing data or input.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
(async()=>{
  const src=fs.readFileSync(path.join(__dirname,"desktop-panel.js"),"utf8");
  const {desktopPanel}=await import("data:text/javascript;base64,"+Buffer.from(src).toString("base64"));
  const w=new EventTarget(), d=new EventTarget(), c=new EventTarget();
  Object.assign(d,{defaultView:w,hidden:false});
  const drawn=[];
  Object.assign(c,{ownerDocument:d,width:800,height:600,hidden:false,focus(){},
    getContext:()=>({drawImage(){drawn.push("frame");},clearRect(){}})});
  let lookupKeys=[],listener,valid=false;
  const session={acceptsFrame:()=>valid,activeFrame:()=>true};
  const vm={add_listener:(e,f)=>{listener=f;},remove_listener(){},
    serial_send_bytes:(port,bin)=>{assert.equal(port,1);lookupKeys.push(Buffer.from(bin).toString("ascii").trim());}};
  let incomingWidth=800,incomingHeight=600;
  global.Image=class {
    set src(v){this.width=incomingWidth;this.height=incomingHeight;this.onload();}
  };
  const rx=line=>Buffer.from(line+'\n').forEach(n=>listener(n));
  const panel=desktopPanel(vm,c,session,()=>{},()=>{},{tall:true});
  try{
    const mark='APKC_LOCAL_JAR_SCREEN_800_600_V1';
    rx(mark); valid=true;
    rx('SWING_FRAME_PNG AA=='); assert.deepEqual(drawn,[]);
    assert(!panel.typeText('key'));
    rx(mark+' garbage');
    rx('SWING_FRAME_PNG AA=='); assert.deepEqual(drawn,[]);
    c.width=640;rx(mark);c.width=800;
    rx('SWING_FRAME_PNG AA=='); assert.deepEqual(drawn,[]);
    rx(mark);
    incomingWidth=640;incomingHeight=480;rx('SWING_FRAME_PNG AA==');assert.deepEqual(drawn,[]);
    incomingWidth=800;incomingHeight=600;rx('SWING_FRAME_PNG AA==');assert.deepEqual(drawn,['frame']);
    assert(panel.typeText('key')); assert(lookupKeys.includes('T key'));
  }finally{panel.close();}
  console.log('APKC_DESKTOP_TALL_MARKER_REQUIRED_AND_LEGACY_SIZE_REJECTED_OK');
})().catch(e=>{console.error(e);process.exitCode=1;});
