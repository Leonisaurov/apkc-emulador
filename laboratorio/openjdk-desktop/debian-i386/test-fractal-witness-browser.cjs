// Fractal witness controls in Chromium; guest UART frames are synthetic.
const {chromium}=require("playwright");
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const html='<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">'+
  '<canvas id="openjdk" tabindex="0" width="640" height="480" style="width:360px;touch-action:none"></canvas>';
const {viewportPoints,observe,requireGesture,afterReleaseTrace,afterReleaseRequests,freshAfterRelease,presentedAfter}=require("./keyboard-fixtures/fractal-generator/witness-touch.cjs");
const server=http.createServer((req,res)=>{
  if(req.url==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end(html);
  if(!["/desktop-panel.js","/desktop-session.js"].includes(req.url))return res.writeHead(404).end();
  res.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(__dirname,req.url)));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  try{
    const page=await browser.newPage({isMobile:true,hasTouch:true,viewport:{width:390,height:720}});
    await page.goto("http://127.0.0.1:"+server.address().port);
    await page.evaluate(async()=>{
      const {desktopPanel}=await import("/desktop-panel.js"),{desktopSession}=await import("/desktop-session.js");
      const canvas=document.querySelector("canvas"),session=desktopSession();
      let listener;
      const fifo=[];
      window.sent=[];
      const listeners=[];
      window.vm={v86:{cpu:{devices:{uart1:{input:fifo}}}},add_listener(_,cb){listeners.push(cb);},serial_send_bytes(port,bytes){
        sent.push([port,new TextDecoder().decode(bytes).trim()]);
        if(port===1)fifo.push(...bytes);
      }};
      desktopPanel(window.vm,canvas,session,line=>session.marker(line),()=>window.ready=true);
      listener=byte=>listeners.forEach(cb=>cb(byte));
      const rx=line=>{for(const byte of new TextEncoder().encode(line+"\n"))listener(byte);};
      rx("APKC_LOCAL_JAR_STARTED_AS_UID_1000");
      rx("APKC_LOCAL_JAR_WINDOW_MAPPED");
      window.rx=rx;
      rx("APKC_LOCAL_JAR_POINTER_V1");
      rx("SWING_FRAME_PNG "+canvas.toDataURL().split(",")[1]);
    });
    await page.waitForFunction(()=>window.ready);
    const cdp=await page.context().newCDPSession(page);
    const touch=(type,x,y)=>cdp.send("Input.dispatchTouchEvent",{type,touchPoints:x===undefined?[]:[{id:1,x,y}]});
    const canvas=page.locator('#openjdk');
    const coords=[[140,160],[300,310],[450,400]];
    const hit=await viewportPoints(canvas,coords);
    assert(hit.every(p=>p.hit));
    await page.evaluate(({x,y})=>{
      const e=document.createElement('div');
      Object.assign(e.style,{position:'fixed',left:(x-4)+'px',top:(y-4)+'px',
        width:'8px',height:'8px',zIndex:'8'});
      e.id='occluder';document.body.append(e);
    },hit[1]);
    assert.equal((await viewportPoints(canvas,coords))[1].hit,false,'covered point is rejected');
    await page.locator('#occluder').evaluate(e=>e.remove());
    assert.equal((await viewportPoints(canvas,[[640,240]]))[0].hit,false,'outside point is rejected');
    await observe(page,'#openjdk',true);
    const receipt=()=>page.evaluate(()=>window.fractalTouch);
    await touch('touchStart',hit[0].x,hit[0].y);
    await touch('touchMove',hit[1].x,hit[1].y);
    await touch('touchMove',hit[2].x,hit[2].y);
    await touch('touchEnd');
    const actual=await receipt();
    requireGesture(actual,hit);
    assert.throws(()=>requireGesture({...actual,commands:actual.commands.map(c=>c.startsWith('R ')?'X':c)},hit));
    await page.evaluate(()=>{
      rx('SWING_FRAME_REFRESH_PNG 15 29 AAAA');
      vm.serial_send_bytes(1,new TextEncoder().encode('S3 15 0\n'));
      rx('SWING_FRAME_REFRESH_PNG 14 30 AAAA');
      rx('SWING_FRAME_REFRESH_SAME 15 29');
      rx('SWING_FRAME_REFRESH_DONE 15');
      rx('SWING_FRAME_REFRESH_TOO_LARGE 16');
    });
    assert.deepEqual(afterReleaseTrace(await receipt()).slice(-5),
      ['S3 15 0',[14,30],'SAME 15 29','DONE 15','TOO_LARGE 16']);
    assert.deepEqual(afterReleaseRequests([[16,5],'S3 17 0']),[
      {id:17,png:null,same:false,done:false,tooLarge:false}]);
    assert.deepEqual(afterReleaseRequests(['SAME 17 2','S3 17 0','S3 18 0',
      'SAME 17 3','DONE 17','TOO_LARGE 18','DONE 18','S3 19 0',[19,6]]),[
      {id:17,png:null,same:true,done:true,tooLarge:false},
      {id:18,png:null,same:false,done:true,tooLarge:true},
      {id:19,png:6,same:false,done:false,tooLarge:false}]);
    assert.equal(freshAfterRelease(await receipt()),null,'wrong receipt must stay stale');
    await page.evaluate(()=>rx('SWING_FRAME_REFRESH_PNG 15 31 AAAA'));
    assert.deepEqual(freshAfterRelease(await receipt()),[15,31]);
    const checkpoint=(await receipt()).order.length;
    await page.evaluate(()=>{
      document.querySelector('canvas').getContext('2d').drawImage(document.createElement('canvas'),0,0);
      rx('SWING_FRAME_REFRESH_PNG 71 41 AAAA');
      vm.serial_send_bytes(1,new TextEncoder().encode('S3 71 0\n'));
      rx('SWING_FRAME_REFRESH_PNG 70 42 AAAA');
      document.querySelector('canvas').getContext('2d').drawImage(document.createElement('canvas'),0,0);
      rx('SWING_FRAME_REFRESH_PNG 71 43 AAAA');
    });
    assert.equal(presentedAfter(await receipt(),checkpoint),null,'stale paint and header alone cannot unblock the gesture test');
    await page.evaluate(()=>document.querySelector('canvas').getContext('2d').drawImage(document.createElement('canvas'),0,0));
    assert.deepEqual(presentedAfter(await receipt(),checkpoint),[71,43]);
    await page.evaluate(()=>{
      const queue=vm.v86.cpu.devices.uart1.input;
      while(queue.length)queue.shift();
      vm.serial_send_bytes(1,new TextEncoder().encode('S3 72 0\n'));
      vm.serial_send_bytes(1,new TextEncoder().encode('S3 73 0\n'));
      for(let i=0;i<8;i++)queue.shift();
      rx('APKC_LOCAL_JAR_DISPLAY_FAILED private text not to be captured');
    });
    const {transport}=await receipt();
    assert.deepEqual(transport.tx.slice(-2).map(({id,end})=>[id,transport.shifted>=end]),[[72,true],[73,false]]);
    assert.deepEqual(transport.rx.at(-1),{kind:'APKC_LOCAL_JAR_DISPLAY_FAILED',bytes:61});
    assert.equal(transport.partial,null);
    console.log('APKC_FRACTAL_WITNESS_TRUSTED_TOUCH_AND_TAG_CORRELATION_COMPONENT_OK');
  }finally{await browser.close();server.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
