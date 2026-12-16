// Chromium touch and real image decode; guest serial bytes supplied by a local stub.
const assert=require('node:assert/strict'),fs=require('node:fs'),http=require('node:http'),path=require('node:path');
const {chromium}=require('playwright');
const html='<!doctype html><meta name="viewport" content="width=device-width, initial-scale=1">' +
  '<button id="console">Consola</button><button id="desktop">Ventana</button>' +
  '<canvas id="screen" width="640" height="480" tabindex="0" style="width: 320px; touch-action: none"></canvas>';
const server=http.createServer((q,r)=>{
  if(q.url==='/')return r.writeHead(200,{'Content-Type':'text/html'}).end(html);
  if(!['/desktop-panel.js','/desktop-session.js'].includes(q.url))return r.writeHead(404).end();
  r.writeHead(200,{'Content-Type':'text/javascript'}).end(fs.readFileSync(path.join(__dirname,q.url.slice(1))));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  try{
    const page=await browser.newPage({isMobile:true,hasTouch:true,viewport:{width:390,height:720}});
    const errors=[];
    page.on('pageerror',e=>errors.push(String(e)));
    await page.goto('http://127.0.0.1:'+server.address().port);
    await page.evaluate(async()=>{
      const {desktopPanel}=await import('/desktop-panel.js'),{desktopSession}=await import('/desktop-session.js');
      const canvas=document.querySelector('canvas'),context=canvas.getContext('2d'),session=desktopSession();
      const sent=window.sent=[];
      let listener;
      const vm={add_listener(name,cb){listener=cb;},remove_listener(){listener=null;},
        serial_send_bytes(port,bytes){sent.push([port,new TextDecoder().decode(bytes).trim()]);}};
      const panel=window.panel=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>++window.presented);
      window.presented=0;
      window.rx=line=>{for(const byte of new TextEncoder().encode(line+'\n'))listener(byte);};
      window.pixel=()=>Array.from(context.getImageData(20,20,1,1).data);
      window.png=(ticket,version,color)=>{
        const pic=document.createElement('canvas');pic.width=640;pic.height=480;
        const fill=pic.getContext('2d');
        fill.fillStyle=color;fill.fillRect(0,0,640,480);
        rx('SWING_FRAME_REFRESH_PNG '+ticket+' '+version+' '+pic.toDataURL().split(',')[1]);
      };
      document.getElementById('console').onclick=()=>{panel.suspendPresentation();canvas.hidden=true;};
      document.getElementById('desktop').onclick=()=>{canvas.hidden=false;panel.resumePresentation();};
      rx('APKC_LOCAL_JAR_STARTED_AS_UID_1000');rx('APKC_LOCAL_JAR_REFRESH_RECEIPT_V1');
      rx('APKC_LOCAL_JAR_WINDOW_MAPPED');rx('APKC_LOCAL_JAR_CLICK_RECEIPT_V1');
      png(1,1,'#0000ff');rx('SWING_FRAME_REFRESH_DONE 1');
    });
    await page.waitForFunction(()=>window.presented===1);
    await page.evaluate(()=>{panel.probe();panel.probe();});
    await page.getByRole('button',{name:'Consola'}).tap();
    await page.evaluate(()=>{
      rx('SWING_FRAME_REFRESH_TOO_LARGE 2');
      rx('SWING_FRAME_REFRESH_DONE 2');
      panel.probe();panel.pollStartup();
    });
    assert.deepEqual(await page.evaluate(()=>[pixel(),presented,sent]),[[0,0,255,255],1,[[1,'S3 1 0'],[1,'S3 2 1']]]);
    assert.equal(await page.locator('canvas').getAttribute('aria-description'),null);
    await page.getByRole('button',{name:'Ventana'}).tap();
    await page.locator('canvas').tap({position:{x:20,y:20}});
    assert.deepEqual(await page.evaluate(()=>sent),[[1,'S3 1 0'],[1,'S3 2 1'],[1,'S3 3 0']]);
    await page.evaluate(()=>{
      png(2,2,'#ff0000');
      png(3,3,'#00ff00');
      rx('SWING_FRAME_REFRESH_DONE 3');
    });
    await page.waitForFunction(()=>window.presented===2);
    assert.deepEqual(await page.evaluate(()=>pixel()),[0,255,0,255]);
    await page.evaluate(()=>{
      panel.probe();panel.probe();
      Object.defineProperty(document,'hidden',{configurable:true,value:true});
      document.dispatchEvent(new Event('visibilitychange'));
      png(4,4,'#ff0000');
      rx('SWING_FRAME_REFRESH_DONE 4');
      panel.probe();
    });
    assert.deepEqual(await page.evaluate(()=>sent.slice(-2)),[[1,'S3 3 0'],[1,'S3 4 3']]);
    await page.waitForTimeout(100);
    assert.deepEqual(await page.evaluate(()=>pixel()),[0,255,0,255],"tab-hidden PNG must not paint");
    await page.evaluate(()=>{
      delete document.hidden;
      document.dispatchEvent(new Event('visibilitychange'));
    });
    assert.deepEqual(await page.evaluate(()=>sent.at(-1)),[1,'S3 5 3']);
    await page.evaluate(()=>{
      png(5,5,'#ff00ff');rx('SWING_FRAME_REFRESH_DONE 5');
    });
    await page.waitForFunction(()=>pixel().join(',')==='255,0,255,255');
    await page.evaluate(()=>{
      panel.probe();panel.probe();
      rx('SWING_FRAME_REFRESH_TOO_LARGE 06');
      rx('SWING_FRAME_REFRESH_TOO_LARGE 6 garbage');
      rx('SWING_FRAME_REFRESH_TOO_LARGE 5');
      rx('SWING_FRAME_REFRESH_TOO_LARGE 7');
    });
    assert.equal(await page.locator('canvas').getAttribute('aria-description'),null);
    await page.evaluate(()=>{
      rx('SWING_FRAME_REFRESH_TOO_LARGE 6');
      rx('SWING_FRAME_REFRESH_TOO_LARGE 6');
      rx('SWING_FRAME_REFRESH_DONE 6');
    });
    assert.match(await page.locator('canvas').getAttribute('aria-description'),/demasiado grande/);
    assert.deepEqual(await page.evaluate(()=>[pixel(),sent.at(-1)]),[[255,0,255,255],[1,'S3 6 5']]);
    await page.evaluate(()=>{
      panel.probe();png(7,7,'#0000ff');rx('SWING_FRAME_REFRESH_DONE 7');
    });
    await page.waitForFunction(()=>pixel().join(',')==='0,0,255,255');
    assert.equal(await page.locator('canvas').getAttribute('aria-description'),null);
    console.log('APKC_X11_EXACT_OVER_BUDGET_RECEIPT_KEEPS_VISIBLE_FRAME_OK');
    await page.locator('canvas').tap({position:{x:20,y:20}});
    assert.equal(await page.evaluate(()=>sent.at(-1)[0]),1);
    assert.match(await page.evaluate(()=>sent.at(-1)[1]),/^C2 1 40 40$/);
    await page.evaluate(async()=>{
      panel.close();
      const {desktopPanel}=await import('/desktop-panel.js'),{desktopSession}=await import('/desktop-session.js');
      const canvas=document.querySelector('canvas'),session=desktopSession();
      let listener;
      const vm={add_listener(_,handler){listener=handler;},remove_listener(){listener=null;},serial_send_bytes(){}};
      const legacy=window.legacy=desktopPanel(vm,canvas,session,line=>session.marker(line),()=>++window.legacyFrames);
      window.legacyFrames=0;
      window.legacyRaw=text=>{for(const b of new TextEncoder().encode(text))listener(b);};
      window.legacyPNG=color=>{
        const pic=document.createElement('canvas');pic.width=640;pic.height=480;
        const fill=pic.getContext('2d');fill.fillStyle=color;fill.fillRect(0,0,640,480);
        return 'SWING_FRAME_PNG '+pic.toDataURL().split(',')[1]+'\n';
      };
      document.getElementById('console').onclick=()=>{legacy.suspendPresentation();canvas.hidden=true;};
      document.getElementById('desktop').onclick=()=>{canvas.hidden=false;legacy.resumePresentation();};
      legacyRaw('APKC_LOCAL_JAR_STARTED_AS_UID_1000\nAPKC_LOCAL_JAR_WINDOW_MAPPED\n');
      legacyRaw(legacyPNG('#0000ff'));
    });
    await page.waitForFunction(()=>window.legacyFrames===1);
    await page.evaluate(()=>{window.stale=legacyPNG('#ff0000');legacyRaw(stale.slice(0,30));});
    await page.getByRole('button',{name:'Consola'}).tap();
    await page.evaluate(()=>legacyRaw(stale.slice(30,300)));
    await page.getByRole('button',{name:'Ventana'}).tap();
    // Complete an old image after returning. Only a completely new image
    // may paint, even on a bridge too old to tag its replies.
    await page.evaluate(()=>legacyRaw(stale.slice(300)));
    await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done))));
    assert.deepEqual(await page.evaluate(()=>[legacyFrames,pixel()]),[1,[0,0,255,255]]);
    await page.evaluate(()=>legacyRaw(legacyPNG('#00ff00')));
    await page.waitForFunction(()=>window.legacyFrames===2);
    assert.deepEqual(await page.evaluate(()=>pixel()),[0,255,0,255]);
    // Start a real PNG decode, then hide and restore the tab in the same
    // browser task. Checking only document.hidden in onload cannot tell
    // that this decode belongs to a previous visibility epoch.
    await page.evaluate(()=>{
      const NativeImage=window.Image;
      window.Image=class extends NativeImage{
        constructor(){super();this.addEventListener('load',()=>window.previousTabDecodeDone=true,{once:true});}
      };
      try{legacyRaw(legacyPNG('#ff0000'));}finally{window.Image=NativeImage;}
      Object.defineProperty(document,'hidden',{configurable:true,value:true});
      document.dispatchEvent(new Event('visibilitychange'));
      delete document.hidden;
      document.dispatchEvent(new Event('visibilitychange'));
    });
    await page.waitForFunction(()=>window.previousTabDecodeDone===true);
    assert.deepEqual(await page.evaluate(()=>[legacyFrames,pixel()]),[2,[0,255,0,255]],
      'decode begun before hide/restore must not paint after restore');
    await page.evaluate(()=>legacyRaw(legacyPNG('#0000ff')));
    await page.waitForFunction(()=>window.legacyFrames===3);
    assert.deepEqual(await page.evaluate(()=>pixel()),[0,0,255,255]);
    console.log('APKC_X11_CHROMIUM_DECODE_IN_FLIGHT_ACROSS_TAB_EPOCH_OK');
    await page.evaluate(()=>legacy.close());
    assert.deepEqual(errors,[]);
    console.log('APKC_X11_CHROMIUM_TOUCH_STALE_RED_HIDDEN_AND_FRESH_GREEN_ACCEPTS_INPUT_OK');
    console.log('APKC_X11_CHROMIUM_LEGACY_PARTIAL_FRAME_DROPPED_ACROSS_VIEW_SWITCH_OK');
  }finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
