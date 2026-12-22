// Production X11 panel and real PNG decoding; the guest serial stream is supplied
// by a protocol fixture. No VM or untrusted executable is invoked here.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const vendor=process.argv[2]||__dirname;
const server=http.createServer((q,r)=>{
  if(q.url==="/")return r.writeHead(200,{"Content-Type":"text/html"}).end('<meta name="viewport" content="width=device-width,initial-scale=1"><canvas width="640" height="480" tabindex="0" style="width:320px;touch-action:none"></canvas>');
  if(!["/desktop-panel.js","/desktop-session.js"].includes(q.url))return r.writeHead(404).end();
  r.writeHead(200,{"Content-Type":"text/javascript"}).end(fs.readFileSync(path.join(vendor,q.url)));
});
(async()=>{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  try{
    for(const touch of [false,true]){
      const page=await browser.newPage({isMobile:touch,hasTouch:touch,viewport:{width:390,height:720}});
      const errors=[];page.on("pageerror",e=>errors.push(String(e)));
      await page.goto("http://127.0.0.1:"+server.address().port);
      await page.evaluate(async()=>{
        const {desktopPanel}=await import("/desktop-panel.js"),{desktopSession}=await import("/desktop-session.js");
        const canvas=document.querySelector("canvas"),ctx=canvas.getContext("2d"),session=desktopSession();
        let listener;window.sent=[];window.frames=0;window.decodes=0;
        const NativeImage=window.Image;
        window.Image=class extends NativeImage{constructor(){super();++decodes;}};
        window.panel=desktopPanel({add_listener(_,cb){listener=cb;},remove_listener(){listener=null;},
          serial_send_bytes(port,bytes){sent.push([port,new TextDecoder().decode(bytes).trim()]);}},
          canvas,session,line=>session.marker(line),()=>++frames);
        window.raw=text=>{for(const b of new TextEncoder().encode(text))listener(b);};
        window.png=color=>{
          const pic=document.createElement("canvas");pic.width=640;pic.height=480;
          const ink=pic.getContext("2d");ink.fillStyle=color;ink.fillRect(0,0,640,480);
          return "SWING_FRAME_PNG "+pic.toDataURL().split(",")[1]+"\n";
        };
        window.tab=visible=>{
          if(visible)delete document.hidden;
          else Object.defineProperty(document,"hidden",{configurable:true,value:true});
          document.dispatchEvent(new Event("visibilitychange"));
        };
        window.state=()=>({pixel:[...ctx.getImageData(20,20,1,1).data],frames,decodes,sent:[...sent]});
        raw("APKC_LOCAL_JAR_STARTED_AS_UID_1000\nAPKC_LOCAL_JAR_WINDOW_MAPPED\nAPKC_LOCAL_JAR_POINTER_V1\n");
        raw(png("#0000ff"));
      });
      await page.waitForFunction(()=>frames===1);
      // Partial payload started visible and crossing hidden/visible.
      await page.evaluate(()=>{
        const stale=png("#ff0000");raw(stale.slice(0,40));tab(false);raw(stale.slice(40,120));tab(true);raw(stale.slice(120));
      });
      if(process.env.APKC_BASELINE==="1")await page.waitForFunction(()=>frames===2);
      else await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
      const afterVisible=await page.evaluate(()=>state());
      if(process.env.APKC_BASELINE==="1"){
        assert.deepEqual(afterVisible.pixel,[255,0,0,255]);assert.equal(afterVisible.frames,2);assert.equal(afterVisible.decodes,2);
      }else{
        assert.deepEqual(afterVisible.pixel,[0,0,255,255]);assert.equal(afterVisible.frames,1);assert.equal(afterVisible.decodes,1);
        assert.deepEqual(afterVisible.sent,[[1,"S"]],"request one fresh image instead of decoding discarded serial bytes");
      }
      // A partial header begins hidden and completes visible. No image decode
      // or publication may cross the visibility boundary even then.
      await page.evaluate(()=>{
        const stale=png("#ff00ff");tab(false);raw(stale.slice(0,8));tab(true);raw(stale.slice(8));
      });
      if(process.env.APKC_BASELINE==="1")await page.waitForFunction(()=>frames===3);
      else await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
      const afterHidden=await page.evaluate(()=>state());
      if(process.env.APKC_BASELINE==="1"){
        assert.deepEqual(afterHidden.pixel,[255,0,255,255]);assert.equal(afterHidden.frames,3);
      }else{
        assert.deepEqual(afterHidden.pixel,[0,0,255,255]);assert.equal(afterHidden.frames,1);assert.equal(afterHidden.decodes,1);
      }
      await page.evaluate(()=>raw(png("#00ff00")));
      await page.waitForFunction(()=>state().pixel.join(",")==="0,255,0,255");
      const canvas=page.locator("canvas");
      if(touch)await canvas.tap({position:{x:20,y:20}});
      else await canvas.click({position:{x:20,y:20}});
      assert.match((await page.evaluate(()=>state())).sent.at(-1)[1],/^C 40 40$/);
      assert.deepEqual(errors,[]);
      console.log(JSON.stringify({touch,afterVisible,afterHidden,recovered:await page.evaluate(()=>state())}));
      await page.evaluate(()=>panel.close());await page.close();
    }
  }finally{await browser.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
