const {chromium}=require('playwright');
const assert=require('node:assert/strict'), crypto=require('node:crypto'), fs=require('node:fs');
const [origin, jar, mode]=process.argv.slice(2);
assert(mode===undefined||mode==='--editing-keys'||mode==='--line-edge-keys');
const lineEdges=mode==='--line-edge-keys';
const editing=mode==='--editing-keys';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const digest=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 await page.addInitScript(()=>{
  let instance;
  window.keysActual=[];
  Object.defineProperty(window,'vm',{configurable:true,get:()=>instance,set(vm){
   instance=vm;if(!vm?.serial_send_bytes)return;
   const send=vm.serial_send_bytes;
   vm.serial_send_bytes=function(port,bytes){
    const msg=new TextDecoder().decode(bytes).trim();
    if(port===1&&/^(?:T2?|D) /.test(msg))window.keysActual.push(msg);
    return send.call(this,port,bytes);
   };
  }});
 });
 const errors=[],blocked=[];
 page.on('pageerror',e=>errors.push(String(e)));
 page.on('websocket',w=>blocked.push(w.url()));
 await page.route('**/*', route=>{
  const r=route.request();
  if(r.url().startsWith(origin+'/java-desktop/')&&r.method()==='GET'&&r.postData()===null)return route.continue();
  blocked.push(r.url());return route.abort();
 });
 const frame=page.getByLabel('Pantalla de OpenJDK');
 const pixel=rgb=>page.waitForFunction(expect=>{
  const c=document.querySelector('#openjdk');
  const actual=c.getContext('2d').getImageData(46,103,1,1).data;
  return actual[3]===255&&expect.every((v,i)=>v===actual[i]);
 },rgb,{timeout:120000});
 try{
  await page.goto(origin+'/java-desktop/');
  // Finish fetching the local console modules before submitting this fixture.
  if(lineEdges)await page.evaluate(()=>import('./terminal/view.mjs'));
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await frame.waitFor({timeout:330000});
  await pixel([38,73,186]);
  const serial=await page.evaluate(()=>window.serial||"");
  for(const marker of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+digest,'APKC_LOCAL_JAR_CASE_TEXT_V1','APKC_LOCAL_JAR_PATH_TEXT_V1'])assert(serial.includes(marker),marker);
  const input=page.getByLabel('Escribir en la ventana');
  const send=page.getByRole('button',{name:'Enviar', exact:true});
  await input.fill('Ab9');await send.tap();await pixel([42,165,76]);
  console.log('APKC_REAL_SWING_MOBILE_ASCII_CASE_OK');
  if(editing||lineEdges){
   assert(serial.includes(lineEdges ? 'APKC_LOCAL_JAR_LINE_EDGE_KEYS_V1' : 'APKC_LOCAL_JAR_EDIT_KEYS_V1'));
   const bridge=process.env.APKC_PROOF_BRIDGE_SHA256;
   if(bridge){
    assert(/^[0-9a-f]{64}$/.test(bridge));
    assert(serial.includes('APKC_LOCAL_PROOF_BRIDGE '+bridge));
   }
   await frame.focus();
   if(lineEdges){
    await page.keyboard.press('Home');await page.keyboard.press('x');await pixel([245,203,47]);
    await page.keyboard.press('End');await page.keyboard.press('y');await pixel([114,89,224]);
    assert.deepEqual(await page.evaluate(()=>window.keysActual),['T Ab9','D home','T x','D end','T y']);
    console.log('APKC_REAL_SWING_LINE_EDGE_KEYS_XAB9Y_OK');
   }else{
    await page.keyboard.press('Backspace');await pixel([235,91,45]);
    await page.keyboard.press('ArrowLeft');await page.keyboard.press('ArrowLeft');
    await page.keyboard.press('Delete');await pixel([52,195,231]);
    assert.deepEqual(await page.evaluate(()=>window.keysActual),['T Ab9','D backspace','D delete']);
    console.log('APKC_REAL_SWING_EDIT_KEYS_AB9_AB_B_OK');
   }
  }else{
   await input.fill('A/b-Z.txt');await send.tap();await pixel([214,127,33]);
   console.log('APKC_REAL_SWING_MOBILE_CASE_SENSITIVE_PATH_TEXT_OK');
   await frame.focus();await page.keyboard.press('Shift+KeyQ');await page.keyboard.press('KeyK');await pixel([191,45,166]);
   assert.deepEqual(await page.evaluate(()=>window.keysActual),['T Ab9','T2 A/b-Z.txt','T Qk']);
   console.log('APKC_REAL_SWING_PHYSICAL_SHIFT_AFTER_MOBILE_CASE_OK');
  }
  assert.deepEqual([blocked,errors],[[],[]]);
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 }catch(e){
  console.error(await page.evaluate(()=>({status:document.querySelector('#status')?.textContent,keys:window.keysActual,tail:(window.serial||'').split('\n').filter(x=>!x.startsWith('SWING_FRAME_')).slice(-15)})));
  throw e;
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
