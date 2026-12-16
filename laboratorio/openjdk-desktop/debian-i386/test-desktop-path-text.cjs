// Run with Node. The UART, page state, and pointer are intentionally local stubs.
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
(async()=>{
  let source=fs.readFileSync(path.join(__dirname,"desktop-panel.js"),"utf8");
  const marker="APKC_LOCAL_JAR_PATH_TEXT_V1";
  if(process.env.BASELINE_WITHOUT_PATH_TEXT)source=source.replace('complete === "'+marker+'"','false');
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
    guest(marker); // Premature marker is ignored.
    acceptsFrame=true;
    assert.equal(panel.supportsPathText(),false);
    assert.equal(panel.typeText("d/proof.txt"),false);
    assert.equal(panel.typeText("normal"),true);
    guest(marker+" extra");
    assert.equal(panel.supportsPathText(),false);
    guest(marker);
    assert.equal(panel.supportsPathText(),true);
    for(const invalid of ["","x y","é","x\ny","d/x\n","\\.","a".repeat(13),null])
      assert.equal(panel.typeText(invalid),false);
    assert.equal(key("-",{ctrlKey:true}),false,"do not swallow browser shortcut");
    assert.equal(key("."),true);
    assert.equal(panel.typeText("d/proof.txt"),true);
    assert.deepEqual(output,["T normal","T2 .","T2 d/proof.txt"]);
    doc.hidden=true;
    assert.equal(panel.typeText("a-b.txt"),false);
    doc.hidden=false;
  }finally{panel.close();}
  assert.equal(panel.supportsPathText(),false);
  assert.equal(panel.typeText("a-b.txt"),false);
  console.log("APKC_DESKTOP_PATH_TEXT_VERSION_ORDER_BOUNDS_OK");
})().catch(e=>{console.error(e);process.exitCode=1;});
