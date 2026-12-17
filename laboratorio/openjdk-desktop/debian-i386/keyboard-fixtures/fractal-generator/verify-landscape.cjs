const {chromium}=require('playwright');
const assert=require('node:assert/strict'), crypto=require('node:crypto'), fs=require('node:fs');
const {viewportPoints,observe,requireGesture,afterReleaseTrace,afterReleaseRequests,freshAfterRelease,presentedAfter}=require('./witness-touch.cjs');
const [origin,jar]=process.argv.slice(2);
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
  await canvas.waitFor({timeout:210000});
  const boot=await serial();
  for(const known of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
    'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,
    'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_POINTER_V1'])assert(boot.includes(known),known);
  const portrait=await until(f=>f.palette>=25,'no colored fractal');
  console.log('FRACTAL_DRAWN',portrait.palette);
  await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
  assert(await canvas.isHidden());
  await page.setViewportSize({width:825,height:425});
  await page.waitForFunction(()=>window.innerWidth===825&&window.innerHeight===425);
  await observe(page,'#openjdk', process.env.APKC_FRACTAL_UART_DIAGNOSTIC==='1');
  const receipt=()=>page.evaluate(()=>window.fractalTouch);
  const resumeCheckpoint=(await receipt()).order.length;
  await page.getByRole('button',{name:'Ver ventana',exact:true}).tap();
  await canvas.waitFor();
  let resumed;
  for(let i=0;i<24;i++){
   resumed=presentedAfter(await receipt(),resumeCheckpoint);
   if(resumed)break;
   await refresh.tap(); await page.waitForTimeout(1500);
  }
  console.log('FRACTAL_RESUME_TAGGED_PAINT',JSON.stringify(resumed));
  assert(resumed,'landscape input is unproven: old pixels visible without a post-resume tagged paint');
  const before=await until(f=>f.palette>=25,'no colored fractal after orientation change');
  await refresh.tap(); await page.waitForTimeout(6000);
  assert.deepEqual((await sample()).data,before.data,'idle fractal changed before gesture');
  const points=await viewportPoints(canvas,[[270,170],[345,230],[470,325]]);
  console.log('FRACTAL_TOUCH_HIT_TEST',JSON.stringify(points));
  assert(points.every(p=>p.hit),'planned touch is clipped or occluded');
  const touch=(type,p)=>cdp.send('Input.dispatchTouchEvent',{type,
   touchPoints:p?[{id:1,x:p.x,y:p.y}]:[]});
  await touch('touchStart',points[0]);await touch('touchMove',points[1]);
  await touch('touchMove',points[2]);await touch('touchEnd');
  const delivered=await receipt();
  console.log('FRACTAL_TOUCH_TRANSPORT',JSON.stringify(delivered));
  requireGesture(delivered,points);
  let fresh;
  // The guest sends its untagged release paint before servicing S3. Give
  // the same request up to 120 seconds to drain; keep the fresh receipt gate.
  for(let i=0;i<80;i++){
   fresh=freshAfterRelease(await receipt());
   if(fresh)break;
   await refresh.tap(); await page.waitForTimeout(1500);
  }
  const tagged=await receipt();
  const trace=afterReleaseTrace(tagged);
  console.log('FRACTAL_TOUCH_POST_RELEASE_FRAME',JSON.stringify({fresh,tags:tagged.fresh,trace,requests:afterReleaseRequests(trace)}));
  if(tagged.transport){
   const {shifted,tx,rx,partial}=tagged.transport;
   const release=tx.findLastIndex(entry=>entry.kind==='R');
   console.log('FRACTAL_POST_RELEASE_UART',JSON.stringify({
    tx:release<0?[]:tx.slice(release).map(({kind,id,end})=>({kind,id,drained:shifted>=end})),
    rx,partial
   }));
  }
  assert(fresh,'no post-release tagged guest refresh PNG');
  const changed=f=>f.data.reduce((a,v,i)=>a+(i%3===0&&(v!==before.data[i]||
    f.data[i+1]!==before.data[i+1]||f.data[i+2]!==before.data[i+2])?1:0),0);
  const after=await until(f=>f.palette>=25&&changed(f)>before.data.length/3*.2,
    'no genuine crop redraw after touch release');
  await shot('zoomed');
  await page.setViewportSize({width:425,height:825});
  await page.waitForFunction(()=>window.innerWidth===425&&window.innerHeight===825);
  await refresh.tap(); await page.waitForTimeout(6000);
  assert.deepEqual((await sample()).data,after.data,'the zoomed pixels were not preserved on rotation back');
  const {commands}=await receipt();
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([denied,errors],[[],[]]);
  console.log('APKC_AUTHOR_FRACTAL_JAR_LANDSCAPE_TOUCH_X11_REDRAW_OK',JSON.stringify({
   sha, palette:[before.palette,after.palette], changed:changed(after), sample:before.data.length/3, commands
  }));
 }catch(e){
  console.error('FRACTAL_WITNESS_FAILURE',await page.evaluate(()=>window.fractalTouch??null).catch(()=>null));
  console.error(await page.locator('#status').innerText().catch(()=>''),(await serial()).slice(-4500));
  await shot('failed').catch(()=>{});
  throw e;
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
