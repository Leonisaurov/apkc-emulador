const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
const sha='9f12ee258faba76efe54ce1ca0247d3c4ec91e28084f85375c1f8528502ad48a';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,335479);
assert.equal(crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex'),sha);
(async()=>{
const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
const blocked=[],errors=[];
page.on('pageerror',e=>errors.push(e.message));page.on('websocket',w=>blocked.push(w.url()));
await page.route('**/*',r=>{
 const q=r.request(); if(q.url().startsWith(origin+'/java-desktop/')&&q.method()==='GET'&&q.postData()===null)return r.continue();
 blocked.push(q.url());return r.abort();
});
const canvas=page.getByLabel('Pantalla de OpenJDK'), refresh=page.getByRole('button',{name:'Actualizar pantalla'});
const tap=async(x,y)=>{
 assert(x>=0&&x<800&&y>=0&&y<600);await canvas.scrollIntoViewIfNeeded();
 const r=await canvas.boundingBox();assert(r);
 await page.touchscreen.tap(r.x+(x+.5)*r.width/800,r.y+(y+.5)*r.height/600);
};
const serial=()=>page.evaluate(()=>window.serial||'');
try{
 await page.goto(origin+'/java-desktop/');
 await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
 await page.getByLabel('Pantalla X11 amplia').check();
 await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
 await canvas.waitFor({timeout:190000});
 const state=await serial();
 for(const m of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK',
   'APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_SCREEN_800_600_V1',
   'APKC_PALENQUE_PRIVATE_TMPFS_WITNESS_ARMED','APKC_PALENQUE_AUTHORED_SETTINGS_ONLY'])assert(state.includes(m),m);
 const field=page.getByLabel('Escribir en la ventana');
 const send=page.getByRole('button',{name:'Enviar',exact:true});
 async function type(text){
  await field.fill(text);
  assert(await field.evaluate(e=>e.validity.valid));
  await send.tap();
  assert.equal(await field.inputValue(),'');
 }
 // The app restores only authored settings. No GIF exists in the guest at launch.
 await page.waitForFunction(()=>(window.serial||'').includes('APKC_PALENQUE_PRIVATE_TARGET_ABSENT_AT_START'),
   null,{timeout:90_000});
 await tap(245,529);
 await type('movie.gif');
 // Frames after each action are transmitted serially. In particular wait for
 // the exact region around the former disabled Generate button to repaint.
 const enabled=()=>canvas.evaluate(c=>{
  const data=c.getContext('2d').getImageData(517,565,63,19).data;
  let dark=0;
  for(let i=0;i<data.length;i+=4)if(Math.max(data[i],data[i+1],data[i+2])<70)dark++;
  return dark>30;
 });
 for(let n=0;n<55&&!await enabled();n++){
  await refresh.tap();await page.waitForTimeout(3400);
 }
 assert(await enabled(),'Generate never enabled after setting a private destination');
 await tap(548,575);
 const receipt=await page.waitForFunction(()=>(window.serial||'').split('\n').find(line=>
   /^APKC_PALENQUE_GUEST_PRIVATE_GIF89A_OK 128 128 13 [1-9]\d{1,5}$/.test(line)),null,
 {timeout:150000});
 const result=await receipt.jsonValue();
 const records=await serial();
 assert(records.indexOf('APKC_PALENQUE_PRIVATE_TARGET_ABSENT_AT_START')<records.indexOf(result));
 if(process.env.APKC_PALENQUE_DEBUG){
  const png=await canvas.evaluate(c=>c.toDataURL('image/png').split(',')[1]);
  fs.writeFileSync(process.env.APKC_PALENQUE_DEBUG+'/export-ui.png',Buffer.from(png,'base64'));
 }
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log(result);
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
