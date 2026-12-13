const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),crypto=require('node:crypto');
const [origin,jar]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)&&jar);
const pin=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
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
 async function tap(x,y){
  assert(x>=0&&x<640&&y>=0&&y<480);
  await canvas.scrollIntoViewIfNeeded();
  const rect=await canvas.boundingBox();assert(rect);
  await page.touchscreen.tap(rect.x+(x+.5)*rect.width/640,rect.y+(y+.5)*rect.height/480);
 }
 async function shot(n){
  if(!process.env.APKC_CHOOSER_DEBUG)return;
  const png=await canvas.evaluate(c=>c.toDataURL('image/png').split(',')[1]);
  fs.writeFileSync(process.env.APKC_CHOOSER_DEBUG+'/'+n+'.png',Buffer.from(png,'base64'));
 }
 async function pixel(x,y,rgb){
  return canvas.evaluate((c,[x,y,rgb])=>Array.from(c.getContext('2d').getImageData(x,y,1,1).data).join(',')===rgb+',255',[x,y,rgb]);
 }
 async function waitFrame(check,description){
  for(let i=0;i<32;i++){
   if(await check())return;
   await refresh.tap();await page.waitForTimeout(2500);
  }
  assert(await check(),description);
 }
 const blue='34,71,193',orange='189,107,29',green='37,164,79';
 const witness=rgb=>pixel(320,372,rgb);
 const buttons={cancel:[526,379],filename:[250,311],open:[440,379]};
 try{
  await page.goto(origin+'/java-desktop/');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await canvas.waitFor({timeout:145000});
  const boot=await serial();
  for(const known of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
    'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+pin,'APKC_LOCAL_JAR_WINDOW_MAPPED'])
     assert(boot.includes(known),known);
  assert(boot.includes('APKC_LOCAL_JAR_PATH_TEXT_V1'));
  await waitFrame(()=>witness(blue),'initial blue witness');
  await shot('initial');
  await tap(140,82);
  await waitFrame(async()=>!await witness(blue),'file dialog must cover the witness');
  await shot('chooser');
  await tap(...buttons.cancel);
  await waitFrame(()=>witness(orange),'Cancel must return without accepting a file');
  await shot('cancelled');
  await tap(140,82);
  await waitFrame(async()=>!await witness(orange),'dialog opens again');
  await tap(...buttons.filename);
  const field=page.getByLabel('Escribir en la ventana');
  await field.fill('d/a-b.txt');
  assert(await field.evaluate(el=>el.validity.valid),'path allowed only after new guest marker');
  await page.getByRole('button',{name:'Enviar',exact:true}).tap();
  assert.equal(await field.inputValue(),'');
  // Do not use browser filesystem or setInputFiles for the chosen file:
  // the only file supplied by the browser was the fixture JAR.
  await tap(...buttons.open);
  await waitFrame(()=>witness(green),'only approved exact guest fixture bytes turn green');
  await shot('opened');
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([denied,errors],[[],[]]);
  console.log('APKC_REAL_SWING_X11_LOCAL_CHOOSER_CANCEL_AND_TYPED_PATH_OK',pin);
 } catch(error){
  console.error('CHOOSER_STATUS',await page.locator('#status').innerText().catch(()=>''),(await serial().catch(()=>'')));
  await shot('failed').catch(()=>{});
  throw error;
 } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1});
