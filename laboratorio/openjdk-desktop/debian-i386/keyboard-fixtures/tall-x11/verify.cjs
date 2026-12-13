const {chromium}=require('playwright');
const assert=require('node:assert/strict'), crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)&&jar);
const hash=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const denied=[],errors=[];
 page.on('pageerror',error=>errors.push(error.message));
 page.on('websocket',ws=>denied.push(ws.url()));
 await page.route('**/*',route=>{
  const r=route.request();
  if(r.method()==='GET'&&r.url().startsWith(origin+'/java-desktop/')&&r.postData()===null)return route.continue();
  denied.push(r.url());return route.abort();
 });
 const serial=()=>page.evaluate(()=>window.serial||'');
 const canvas=page.getByLabel('Pantalla de OpenJDK');
 const refresh=page.getByRole('button',{name:'Actualizar pantalla'});
 const pick=page.getByLabel('JAR local',{exact:true});
 const launch=page.getByRole('button',{name:'Abrir JAR',exact:true});
 const tall=page.getByLabel('Pantalla X11 amplia');
 async function pixel(x,y,rgb){
  return canvas.evaluate((c,[x,y,rgb])=>Array.from(c.getContext('2d').getImageData(x,y,1,1).data).join(',')===rgb+',255',[x,y,rgb]);
 }
 async function until(check,message){
  for(let i=0;i<20;i++){
   if(await check())return;
   await refresh.tap();await page.waitForTimeout(3000);
  }
  assert(await check(),message);
 }
 async function shot(which){
  if(!process.env.APKC_TALL_DEBUG)return;
  const r=await canvas.evaluate(c=>c.toDataURL('image/png').split(',')[1]);
  fs.writeFileSync(process.env.APKC_TALL_DEBUG+'/'+which+'.png',Buffer.from(r,'base64'));
 }
 try{
  // Sidecar absent/mismatch must hide the switch and preserve old canvas geometry.
  const sizes=origin+'/java-desktop/sizes';
  const without=async route=>{
   const response=await route.fetch(),json=await response.json();
   assert.equal(json.x11TallVersion,1);
   delete json.x11TallVersion;
   await route.fulfill({response,json});
  };
  await page.route(sizes,without);
  await page.goto(origin+'/java-desktop/');
  await page.getByRole('status').getByText(/Selecciona un JAR/).waitFor();
  assert(!await tall.isVisible());
  assert.deepEqual(await canvas.evaluate(c=>[c.width,c.height]),[640,480]);
  await page.unroute(sizes,without);
  await page.reload();
  await tall.waitFor({state:'visible'});
  assert(!await tall.isChecked(),'legacy geometry remains default even on capable disk');
  await tall.check();
  await pick.setInputFiles(jar);
  await launch.tap();
  await canvas.waitFor({timeout:195000});
  const boot=await serial();
  for(const mark of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
    'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+hash,
    'APKC_LOCAL_JAR_SCREEN_800_600_V1','APKC_LOCAL_JAR_WINDOW_MAPPED'])assert(boot.includes(mark),mark);
  assert.deepEqual(await canvas.evaluate(c=>[c.width,c.height]),[800,600]);
  await until(()=>pixel(135,80,'34,71,193'),'initial blue witness');
  await shot('before');
  await canvas.scrollIntoViewIfNeeded();
  const rect=await canvas.boundingBox();assert(rect && rect.width<425);
  await page.touchscreen.tap(rect.x+(710+.5)*rect.width/800,rect.y+(530+.5)*rect.height/600);
  await until(()=>pixel(135,80,'37,164,79'),'tall native button must turn witness green');
  await shot('after');
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual(await canvas.evaluate(c=>[c.width,c.height]),[640,480]);
  assert.deepEqual([denied,errors],[[],[]]);
  console.log('APKC_REAL_X11_TALL_TOUCH_BUTTON_OUTSIDE_640_480_OK',hash);
 }catch(e){
  console.error((await serial().catch(()=>"")).split('\n').filter(line=>line.startsWith('APKC_')));
  await shot('failed').catch(()=>{});throw e;
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
