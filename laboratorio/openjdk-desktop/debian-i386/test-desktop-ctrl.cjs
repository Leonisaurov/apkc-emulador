// Run with Node. The UART, page state, and pointer are intentionally local stubs.
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
(async()=>{
  let source=fs.readFileSync(path.join(__dirname,"desktop-panel.js"),"utf8");
  const marker="APKC_LOCAL_JAR_CTRL_V1";
  if(process.env.BASELINE_WITHOUT_CTRL)source=source.replace('complete === "'+marker+'"','false');
  const {desktopPanel}=await import("data:text/javascript;base64,"+Buffer.from(source).toString("base64"));
  const window=new EventTarget(), doc=new EventTarget(), canvas=new EventTarget();
  Object.assign(doc,{defaultView:window,hidden:false});
  Object.assign(canvas,{ownerDocument:doc,hidden:false,width:640,height:480,
    getContext:()=>({clearRect(){}}),getBoundingClientRect:()=>({left:0,top:0,width:640,height:480}),
    setPointerCapture(){},hasPointerCapture:()=>false,focus(){}});
  let acceptsFrame=false,read,output=[];
  const vm={add_listener:(e,f)=>{read=f;},remove_listener(){},
    serial_send_bytes:(n,bytes)=>{assert.equal(n,1);output.push(Buffer.from(bytes).toString("ascii").trim());}};
  const panel=desktopPanel(vm,canvas,{acceptsFrame:()=>acceptsFrame},()=>{},()=>{});
  const guest=line=>Buffer.from(line+"\n").forEach(byte=>read(byte));
  const key=(letter,extra={})=>{
    const e=new Event("keydown",{cancelable:true});Object.assign(e,{key:letter,...extra});
    canvas.dispatchEvent(e);return e.defaultPrevented;
  };
  try{
    guest(marker);
    acceptsFrame=true;
    assert.equal(panel.supportsCtrl(),false);
    assert.equal(panel.ctrlLetter("m"),false);
    guest(marker+" extra");
    assert.equal(panel.supportsCtrl(),false);
    guest(marker);
    assert.equal(panel.supportsCtrl(),true);
    for(const invalid of ["","MM","m j","é","0","m\n"])assert.equal(panel.ctrlLetter(invalid),false);
    assert.equal(key("m",{ctrlKey:true}),false,"browser shortcut must not be swallowed");
    assert.equal(key("1"),true);
    assert.equal(panel.ctrlLetter("m"),true);
    assert.deepEqual(output,["T 1","K m"],"always preserve pending text order");
    doc.hidden=true;
    assert.equal(panel.ctrlLetter("m"),false);
    doc.hidden=false;
    const e=new Event("pointerdown");
    Object.assign(e,{button:0,isPrimary:true,pointerId:7,clientX:1,clientY:1});
    canvas.dispatchEvent(e);
    assert.equal(panel.ctrlLetter("x"),false);
    canvas.dispatchEvent(new Event("blur"));
    assert.equal(panel.ctrlLetter("z"),true);
    acceptsFrame=false;
    assert.equal(panel.ctrlLetter("m"),false);
  }finally{panel.close();}
  assert.equal(panel.ctrlLetter("z"),false);
  assert.deepEqual(output,["T 1","K m","K z"]);
  console.log("APKC_DESKTOP_EXPLICIT_CTRL_VERSION_ORDER_FOCUS_OK");
})().catch(e=>{console.error(e);process.exitCode=1;});
