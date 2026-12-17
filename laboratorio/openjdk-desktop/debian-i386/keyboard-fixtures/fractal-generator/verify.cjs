const {chromium}=require('playwright');
const assert=require('node:assert/strict'), crypto=require('node:crypto'), fs=require('node:fs');
const [origin,jar,mode]=process.argv.slice(2);
assert(mode===undefined||mode==='--verify-resume');
const sha='8136f4da83cfb300d176ec94c820be86c3552484a12aedd1273bbf2501695012';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const bytes=fs.readFileSync(jar);
assert.equal(bytes.length,16519);
assert.equal(crypto.createHash('sha256').update(bytes).digest('hex'),sha);
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const cdp=await page.context().newCDPSession(page);
 const denied=[],errors=[];
 page.on('pageerror',error=>errors.push(error.message));
 page.on('websocket',ws=>denied.push(ws.url()));
 await page.route('**/*',r=>{
  const q=r.request();
  if(q.method()==='GET'&&q.url().startsWith(origin+'/java-desktop/')&&q.postData()===null)return r.continue();
  denied.push(q.url());return r.abort();
 });
 const serial=()=>page.evaluate(()=>window.serial||'');
 const canvas=page.getByLabel('Pantalla de OpenJDK');
 const refresh=page.getByRole('button',{name:'Actualizar pantalla'});
 const crop=[32,32,576,416];
 async function sample(){
  const encoded=await canvas.evaluate((c,crop)=>{
   const a=c.getContext('2d').getImageData(...crop).data, small=[];
   for(let i=0;i<a.length;i+=64)small.push(a[i],a[i+1],a[i+2]);
   return small;
  },crop);
  let palette=new Set();
  for(let i=0;i<encoded.length;i+=3)if(encoded[i]!==encoded[i+1]||encoded[i+1]!==encoded[i+2])
   palette.add(encoded.slice(i,i+3).join(','));
  return {data:encoded,palette:palette.size};
 }
 async function shot(n){
  if(!process.env.APKC_FRACTAL_DEBUG)return;
  const png=await canvas.evaluate(c=>c.toDataURL('image/png').split(',')[1]);
  fs.writeFileSync(process.env.APKC_FRACTAL_DEBUG+'/'+n+'.png',Buffer.from(png,'base64'));
 }
 async function until(predicate,label){
  for(let i=0;i<45;i++){
   const f=await sample();
   if(predicate(f))return f;
   await refresh.tap();await page.waitForTimeout(3500);
  }
  throw Error(label);
 }
 try{
  await page.goto(origin+'/java-desktop/');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await canvas.waitFor({timeout:195000});
  const boot=await serial();
  for(const known of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
    'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,
    'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_POINTER_V1'])assert(boot.includes(known),known);
  const baseline=await until(f=>f.palette>=25,'no colored fractal');
  console.log('FRACTAL_DRAWN',baseline.palette);
  await shot('initial');
  const points=[[270,170],[345,230],[470,325]];
  // Sample once more after the progressive render starts and compare the interior,
  // well beyond any single-pixel selection rectangle. No direct UART input.
  await refresh.tap();await page.waitForTimeout(5000);
  const before=await sample();
  await shot('before');
  await canvas.scrollIntoViewIfNeeded();
  const box=await canvas.boundingBox();assert(box);
  const touch=(type,[x,y]=[])=>cdp.send("Input.dispatchTouchEvent",{type,
   touchPoints:x===undefined?[]:[{id:1,x:box.x+(x+.5)*box.width/640,y:box.y+(y+.5)*box.height/480}]});
  await page.evaluate(()=>{
   window.fractalPointer=[];
   const send=window.vm.serial_send_bytes.bind(window.vm);
   window.vm.serial_send_bytes=(port,bytes)=>{
    const line=new TextDecoder().decode(bytes).trim().replace(/^C2 [1-9][0-9]* /,"C ");
    if(port===1&&/^[CPMRX](?: |$)/.test(line))window.fractalPointer.push(line);
    send(port,bytes);
   };
  });
  await touch('touchStart',points[0]);await touch('touchMove',points[1]);
  await touch('touchMove',points[2]);await touch('touchEnd');
  const changed=f=>f.data.reduce((a,v,i)=>a+(i%3===0&&(v!==before.data[i]||
    f.data[i+1]!==before.data[i+1]||f.data[i+2]!==before.data[i+2])?1:0),0);
  const after=await until(f=>f.palette>=25&&changed(f)>before.data.length/3*.2,
    'no genuine crop redraw after touch release');
  await shot('zoomed');
  const commands=await page.evaluate(()=>window.fractalPointer);
  assert.match(commands.join(';'),/^P 1 [\d ]+;(?:M [\d ]+;)+R 1 [\d ]+$/);
  if (mode==='--verify-resume') {
   const fingerprint=f=>crypto.createHash('sha256').update(Buffer.from(f.data)).digest('hex');
   let previous='', consecutive=0;
   const settled=await until(f=>{
    if (f.palette<25||changed(f)<=before.data.length/3*.2) return false;
    const digest=fingerprint(f);
    consecutive=digest===previous?consecutive+1:1;
    previous=digest;
    return consecutive>=3;
   },'the zoomed application frame did not settle');
   const vmId=await page.evaluate(()=>{window.expectedFractalVM=window.vm;return Boolean(window.expectedFractalVM);});
   assert(vmId);
   await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
   assert(await canvas.isHidden());
   await page.setViewportSize({width:825,height:425});
   await page.waitForFunction(()=>innerWidth===825&&innerHeight===425);
   await page.getByRole('button',{name:'Ver ventana',exact:true}).tap();
   await canvas.waitFor();
   const painted=await page.evaluate(()=>window.frames);
   await refresh.tap();
   await page.waitForFunction(n=>window.frames>n,painted,{timeout:65000});
   const resumed=await sample();
   assert.equal(fingerprint(resumed),fingerprint(settled),'fresh frame changed the zoomed document after rotation');
   assert(await page.evaluate(()=>window.vm===window.expectedFractalVM));
   console.log('APKC_AUTHOR_FRACTAL_ZOOM_RETAINED_AFTER_TTY_AND_ROTATION',fingerprint(resumed));
  }
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([denied,errors],[[],[]]);
  console.log('APKC_AUTHOR_FRACTAL_JAR_TOUCH_X11_REDRAW_OK',JSON.stringify({
   sha, palette:[before.palette,after.palette], changed:changed(after), sample:before.data.length/3, commands
  }));
 }catch(e){
  console.error(await page.locator('#status').innerText().catch(()=>''),(await serial()).slice(-4500));
  await shot('failed').catch(()=>{});
  throw e;
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
