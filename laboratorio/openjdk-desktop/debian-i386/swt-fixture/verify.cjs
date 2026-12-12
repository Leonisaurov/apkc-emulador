const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),crypto=require('node:crypto');
const [origin, jar]=process.argv.slice(2); assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
(async()=>{
 const b=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 let page;
 try {
  page=await b.newPage({viewport:{width:800,height:860}});
  const forbidden=[],errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.on('websocket',ws=>forbidden.push(ws.url()));
  await page.route('**/*',r=>{
    const q=r.request();
    if(q.method()==='GET' && q.url().startsWith(origin+'/java-desktop/') && q.postData()===null)return r.continue();
    forbidden.push(q.method()+' '+q.url()); return r.abort();
  });
  await page.goto(origin+'/java-desktop/');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR'}).click();
  await page.waitForFunction(()=>window.serial?.includes('APKC_LOCAL_JAR_WINDOW_MAPPED'),null,{timeout:125000});
  const serial=await page.evaluate(()=>window.serial), pin=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
  for(const x of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_STARTED_AS_UID_1000','APKC_LOCAL_JAR_VALIDATED','APKC_LOCAL_JAR_SHA256 '+pin,'APKC_SWT_PINNED_FIXTURE']) assert(serial.includes(x),x);
  const canvas=page.locator('#openjdk'), refresh=page.getByRole('button',{name:'Actualizar pantalla'});
  await canvas.waitFor();
  const color=async(rgb)=>{
    for(let i=0;i<12;i++){
      try {
        await page.waitForFunction(rgb=>{
          const d=document.getElementById('openjdk')?.getContext('2d').getImageData(0,0,640,480).data;
          let n=0; for(let i=0;i<d.length;i+=4)
            if(d[i]===rgb[0]&&d[i+1]===rgb[1]&&d[i+2]===rgb[2]&&d[i+3]===255)++n;
          return n>10000;
        },rgb,{timeout:4300}); return;
      } catch (e) {if(i===11)throw e; await refresh.click();}
    }
  };
  await color([0,0,255]);
  const view=await canvas.boundingBox();
  const blueTop=await canvas.evaluate(c=>{ const d=c.getContext('2d').getImageData(0,0,640,480).data; for(let i=0;i<d.length;i+=4) if(d[i]===0&&d[i+1]===0&&d[i+2]===255) return Math.floor(i/2560); });
  console.log('SWT_PROBE_BLUE',blueTop);
  await canvas.screenshot({path:process.env.SWT_DIR+'/before.png'});
  await page.waitForFunction(()=>/APKC_SWT_MAPPED_GTK .*libgtk-x11-2[.]0[.]so/.test(window.serial||''),null,{timeout:12000});
  console.log((await page.evaluate(()=>window.serial)).split('\n').find(line=>line.includes('APKC_SWT_MAPPED_GTK')));
  await page.mouse.click(view.x+70*view.width/640,view.y+(blueTop-50)*view.height/480); await canvas.focus();
  for(const k of ['a','p','k','c']) await page.keyboard.press(k); await page.waitForTimeout(1000);
  const y=await canvas.evaluate(c=>{ const d=c.getContext('2d').getImageData(0,0,640,480).data; for(let i=0;i<d.length;i+=4) if(d[i]===0&&d[i+1]===0&&d[i+2]===255) return Math.floor(i/2560); });
  const rect=await canvas.boundingBox(); await page.mouse.click(rect.x+70*rect.width/640,rect.y+(y-20)*rect.height/480);
  await page.waitForFunction(()=>window.serial?.includes('APKC_SWT_GTK_INPUT_OK'),null,{timeout:45000});
  await color([0,255,0]); await canvas.screenshot({path:process.env.SWT_DIR+'/after.png'});
  assert.deepEqual([errors,forbidden],[[],[]]);
  console.log('APKC_REAL_SWT49_GTK2_I386_X11_EXACT_KEYBOARD_CANVAS_OK',pin);
 } catch(e) { if(page) console.error('SWT_STATUS',await page.locator('#status').innerText(),(await page.evaluate(()=>window.serial||'')).slice(-6000)); throw e; }
 finally { await b.close(); }
})().catch(e=>{console.error(e);process.exitCode=1});
