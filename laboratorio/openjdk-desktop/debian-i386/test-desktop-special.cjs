// Run with Node. The UART, page state, and pointer are intentionally local stubs.
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
(async()=>{
  let source=fs.readFileSync(path.join(__dirname,"desktop-panel.js"),"utf8");
  const marker="APKC_LOCAL_JAR_SPECIAL_KEYS_V1";
  if(process.env.BASELINE_WITHOUT_SPECIAL)source=source.replace('complete === "'+marker+'"','false');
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
    assert.equal(panel.supportsSpecial(),false);
    assert.equal(panel.specialKey("tab"),false);
    guest(marker+" extra");
    assert.equal(panel.supportsSpecial(),false);
    guest(marker);
    assert.equal(panel.supportsSpecial(),true);
    for(const invalid of ["","TAB","tab shift","é","0","tab\n",null])assert.equal(panel.specialKey(invalid),false);
    for(const [name,mods] of [["Tab",{}],["Tab",{shiftKey:true}],["Escape",{}],["m",{ctrlKey:true}]])
      assert.equal(key(name,mods),false,"browser shortcut must not be swallowed");
    assert.equal(key("1"),true);
    assert.equal(panel.specialKey("tab"),true);
    assert.deepEqual(output,["T 1","I tab"],"always preserve pending text order");
    doc.hidden=true;
    assert.equal(panel.specialKey("tab"),false);
    doc.hidden=false;
    const e=new Event("pointerdown");
    Object.assign(e,{button:0,isPrimary:true,pointerId:7,clientX:1,clientY:1});
    canvas.dispatchEvent(e);
    assert.equal(panel.specialKey("escape"),false);
    canvas.dispatchEvent(new Event("blur"));
    assert.equal(panel.specialKey("backtab"),true);
    assert.equal(panel.specialKey("escape"),true);
    acceptsFrame=false;
    assert.equal(panel.specialKey("tab"),false);
  }finally{panel.close();}
  assert.equal(panel.specialKey("backtab"),false);
  assert.deepEqual(output,["T 1","I tab","I backtab","I escape"]);
  console.log("APKC_DESKTOP_EXPLICIT_SPECIAL_KEYS_VERSION_ORDER_FOCUS_OK");
})().catch(e=>{console.error(e);process.exitCode=1;});
