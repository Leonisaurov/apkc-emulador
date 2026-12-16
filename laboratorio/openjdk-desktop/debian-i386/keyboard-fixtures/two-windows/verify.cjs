'use strict';
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const {chromium}=require('playwright');
const [origin,disk,jar]=process.argv.slice(2);
const diskPin='962893b57526e5d35693f020709812b40c77e19172cc6f84a9bacea38e9e79ed';
const jarPin='86945744f1f0b88d647359d81b3cc2818a75293db62dfcd920ca33a9627546b1';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
async function sha(file){
 const digest=crypto.createHash('sha256');
 for await(const bytes of fs.createReadStream(file)) digest.update(bytes);
 return digest.digest('hex');
}
(async()=>{
 assert.equal(await sha(disk),diskPin);assert.equal(await sha(jar),jarPin);
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const errors=[],denied=[];
 page.on('pageerror',e=>errors.push(e.message));
 page.on('websocket',ws=>denied.push(ws.url()));
 await page.route('**/*',route=>{
  const req=route.request();
  if(req.url().startsWith(origin+'/java-desktop/')&&req.method()==='GET'&&!req.postData())return route.continue();
  denied.push(req.url());return route.abort();
 });
 const canvas=page.getByLabel('Pantalla de OpenJDK');
 const pixels=()=>canvas.evaluate(c=>[100,450].map(x=>[...c.getContext('2d').getImageData(x,145,1,1).data]));
 const serial=()=>page.evaluate(()=>window.serial||'');
 const wire=()=>page.evaluate(()=>window.focusWire.slice());
 const button=name=>page.getByRole('button',{name,exact:true});
 const input=()=>page.locator('#terminal-surface').textContent();
 const alpha=[32,100,188,255],beta=[34,176,108,255],betaAfter=[222,154,34,255];
 async function receipts(pattern,limit=30000) {
  await page.waitForFunction(({pattern})=>new RegExp(pattern).test(document.querySelector('#terminal-surface').textContent),{pattern},{timeout:limit});
 }
 async function scan(phase,expect,max=120000){
   const stop=Date.now()+max;
   while(Date.now()<stop){
    const actual=await pixels();
    if(JSON.stringify(actual)===JSON.stringify(expect))return;
    const old=await page.evaluate(()=>window.frames);
    await button('Actualizar pantalla').tap({timeout:Math.max(1,stop-Date.now())});
    await page.waitForFunction(n=>window.frames>n,old,{timeout:Math.max(1,stop-Date.now())});
    console.log('TWO_WINDOWS_PIXELS',phase,await page.evaluate(()=>window.frames),JSON.stringify(await pixels()));
   }
   assert.fail('Missing colors for '+phase);
 }
 async function tap(x,y){
  await canvas.scrollIntoViewIfNeeded();
  const b=await canvas.boundingBox();
  assert(b&&b.width>300&&b.width<425);
  await page.touchscreen.tap(b.x+x*b.width/1024,b.y+y*b.height/768);
 }
 try{
  await page.goto(origin+'/java-desktop/');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.locator('#wide-desktop').check();
  const c1=page.locator('#mixed-c1');assert(!(await c1.isChecked()));await c1.check();
  await button('Abrir JAR').tap();
  await canvas.waitFor({timeout:180000});
  const start=await serial();
  for(const mark of ['NIC_FREE','CD_READ_ONLY','UID_CAPS_GUARD_OK','SHA256 '+jarPin,'LOCAL_LIBRARIES 0','SCREEN_1024_768_V1'])
   assert(start.includes('APKC_LOCAL_JAR_'+mark),mark);
  assert(start.includes('APKC_LOCAL_MIXED_C1_PROFILE_V1'));
  console.log('TWO_WINDOWS_GUEST_READY',diskPin,jarPin);
  await page.evaluate(()=>{
   window.focusWire=[];
   const send=window.vm.serial_send_bytes.bind(window.vm);
   window.vm.serial_send_bytes=(uart,bytes)=>{
    const line=new TextDecoder().decode(bytes).trim();
    if(uart===1&&/^(?:C2|F|N) /.test(line))window.focusWire.push(line);
    return send(uart,bytes);
   };
  });
  await scan('both-visible',[alpha,beta]);
  await page.locator('#guest-key-focus').check();
  await tap(100,145);
  // Wait for the first click's exact receipt and use the component's input gate.
  await page.waitForFunction(()=>window.frames>0);
  await page.waitForTimeout(1700);
  await tap(450,145);
  await page.waitForTimeout(1700);
  const taps=(await wire()).map(l=>l.split(' ').slice(-2).map(Number));
  assert.equal(taps.length,2);
  for(const [i,x] of [100,450].entries()) assert(Math.abs(taps[i][0]-x)<=3 && Math.abs(taps[i][1]-145)<=3,JSON.stringify(taps));
  console.log('TWO_WINDOWS_TOUCH_WIRE',JSON.stringify(await wire()));
  await button('Ver consola').tap();
  await receipts('TWO_WINDOWS_FOCUS ALPHA true[\\s\\S]*TWO_WINDOWS_FOCUS BETA true');
  const before=await input();
  console.log('TWO_WINDOWS_BEFORE',JSON.stringify(before.trim().replace(/ {2,}/g,' | ')));
  assert(!before.includes('TWO_WINDOWS_ARROW'));
  assert.equal([...before.matchAll(/TWO_WINDOWS_FOCUS (ALPHA|BETA) (true|false)/g)].at(-1)?.[0],
    'TWO_WINDOWS_FOCUS BETA true');
  const last=await page.evaluate(()=>window.frames);
  await button('Ver ventana').tap();
  // Bytes from the last window paint are retained in the canvas intentionally.
  // Waiting for the same colors alone admits no input until a fresh receipt.
  await page.waitForFunction(n=>window.frames>n,last,{timeout:120000});
  console.log('TWO_WINDOWS_FRESH_PAINT',last,await page.evaluate(()=>window.frames));
  await scan('resumed',[alpha,beta]);
  assert(!(await wire()).some(l=>l.startsWith('F ')||l.startsWith('N ')));
  await page.locator('#guest-right').tap();
  assert.deepEqual((await wire()).filter(l=>l.startsWith('F ')||l.startsWith('N ')),['F N right']);
  await scan('beta-only',[alpha,betaAfter]);
  assert(!(await serial()).includes('APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED'));
  await button('Ver consola').tap();
  await receipts('TWO_WINDOWS_ARROW BETA');
  const output=await input();
  assert.equal((output.match(/TWO_WINDOWS_ARROW BETA/g)||[]).length,1);
  assert(!output.includes('TWO_WINDOWS_ARROW ALPHA'));
  console.log('TWO_WINDOWS_AFTER',JSON.stringify(output.trim().replace(/ {2,}/g,' | ')));
  console.log('APKC_X11_REAL_TWO_SWING_WINDOWS_TOUCH_AND_RESUME_RETAIN_BETA_WITHOUT_STEAL_OK');
  await button('Cerrar sesión').tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:45000});
  assert.deepEqual([errors,denied],[[],[]]); console.log('CLOSED');
 }catch(e){console.error((await serial().catch(()=>'' )).slice(-5000));throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
