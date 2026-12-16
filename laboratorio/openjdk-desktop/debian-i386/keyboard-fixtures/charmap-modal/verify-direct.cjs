'use strict';
const assert=require('node:assert/strict'), crypto=require('node:crypto'), fs=require('node:fs'), path=require('node:path');
const {execFileSync}=require('node:child_process');
const {chromium}=require('playwright');
const [origin,guestDisk,diskPin,jar,out]=process.argv.slice(2);
const sha='df7ea9c0d9b53afc2d3c2474276011c744b7fa5c776adc1f65e745b5c59dff65';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,31405);
assert.equal(crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex'),sha);
assert(/^[a-f0-9]{64}$/.test(diskPin));
async function hash(file){
 const hash=crypto.createHash('sha256');
 for await(const chunk of fs.createReadStream(file)) hash.update(chunk);
 return hash.digest('hex');
}
(async()=>{
 assert.equal(await hash(guestDisk),diskPin);
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const errors=[], blocked=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('websocket',ws=>blocked.push(ws.url()));
 await page.route('**/*',r=>{
   const q=r.request(); if(q.url().startsWith(origin+'/java-desktop/')&&q.method()==='GET'&&q.postData()===null)return r.continue();
   blocked.push(q.url());return r.abort();
 });
 const canvas=page.getByLabel('Pantalla de OpenJDK'), refresh=page.getByRole('button',{name:'Actualizar pantalla'});
 const serial=()=>page.evaluate(()=>window.serial||'');
 let shots=0;
 async function scan(stage,regions,accept){
  if (!Array.isArray(regions[0])) regions=[regions];
  const until=Date.now()+140_000;
  while(Date.now()<until){
   const old=await page.evaluate(()=>window.frames);
   await refresh.tap({timeout:Math.max(1,until-Date.now())});
   await page.waitForFunction(old=>window.frames>old,old,{timeout:Math.max(1,until-Date.now())});
   const batch=await canvas.evaluate((c,regions)=>regions.map(([x,y,w,h])=>{
     const sample=document.createElement('canvas');sample.width=w*4;sample.height=h*4;
     sample.getContext('2d').drawImage(c,x,y,w,h,0,0,w*4,h*4);
     return sample.toDataURL('image/png').split(',')[1];
   }),regions);
   const id=++shots;
   const sightings=batch.map((data,index)=>{
     const [x,y,,,psm=11,whitelist]=regions[index];
     const file=path.join(out,stage+'-'+id+'-'+index+'.png');
     fs.writeFileSync(file,Buffer.from(data,'base64'));
     const targs=[file,'stdout','--psm',String(psm)];
     if(whitelist)targs.push('-c','tessedit_char_whitelist='+whitelist);
     const words=execFileSync('tesseract',[...targs,'tsv'],{timeout:15000,stdio:['ignore','pipe','ignore']})
       .toString().split('\n').map(line=>line.split('\t')).filter(c=>c[0]==='5'&&c[11]);
     const text=words.map(c=>c[11]).join(' ');
     return {text, point(regex){
       const row=words.find(c=>regex.test(c[11]));
       assert(row,'word not present in accepted frame');
       return [x+(Number(row[6])+Number(row[8])/2)/4,y+(Number(row[7])+Number(row[9])/2)/4];
     }};
   });
   console.log('CHARMAP_DIRECT_C1_CAPTURE',stage,id,sightings.map(x=>x.text));
   if(accept(...sightings.map(x=>x.text)))return sightings;
  }
  assert.fail('Missing '+stage);
 }
 async function tap(x,y){
   await canvas.scrollIntoViewIfNeeded();
   const box=await canvas.boundingBox();
   assert(box&&box.width>300&&box.width<425);
   await page.touchscreen.tap(box.x+x*box.width/1024,box.y+y*box.height/768);
 }
 async function text(value,button='Enviar'){
   await page.getByLabel('Escribir en la ventana',{exact:true}).fill(value);
   await page.getByRole('button',{name:button,exact:true}).tap();
 }
 try{
  await page.goto(origin+'/java-desktop/');
  await page.waitForFunction(()=>document.querySelector('#executable-mode').value==='mixed');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.locator('#wide-desktop').check();
  const c1=page.locator('#mixed-c1');
  assert(!(await c1.isChecked()),'C1 was selected by default');
  await c1.check();
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await canvas.waitFor({timeout:240000});
  const state=await serial();
  for(const marker of ['NIC_FREE','CD_READ_ONLY','UID_CAPS_GUARD_OK','STARTED_AS_UID_1000','SHA256 '+sha,'LOCAL_LIBRARIES 0','WINDOW_MAPPED','SCREEN_1024_768_V1','MIXED_X11_V1'])
    assert(state.includes('APKC_LOCAL_JAR_'+marker),marker);
  assert(state.includes('APKC_LOCAL_MIXED_C1_PROFILE_V1'));
  console.log('CHARMAP_DIRECT_C1_ISOLATED_X11_READY',sha,diskPin);
  const bar=[50,45,365,90];
  const main=t=>/\bMenu\b/i.test(t)&&/\bDialog\b/i.test(t)&&/\b30\b/.test(t);
  const [start]=await scan('default',bar,main);
  await tap(...start.point(/^30$/));
  await text('a','Enviar Ctrl más la letra escrita');
  await text('0');
  await page.locator('#guest-enter').tap();
  const warning=[213,267,420,34], dismiss=[388,311,25,17,7,'OK'];
  const warn=t=>/Point size <[0O]> must be from 10 to 999; using 30 instead\./i.test(t);
  const [,button]=await scan('warning',[warning,dismiss],(msg,ok)=>warn(msg)&&ok==='OK');
  console.log('APKC_CHARMAP_DIRECT_C1_ORIGINAL_MODAL_OPEN',sha);
  await tap(...button.point(/^OK$/));
  await scan('returned',[bar,warning,dismiss],(head,msg,ok)=>main(head)&&!warn(msg)&&ok!=='OK');
  console.log('APKC_CHARMAP_DIRECT_C1_ORIGINAL_MODAL_DISMISSED_AND_SIZE_30_OK',sha,diskPin);
  await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
  await page.getByRole('button',{name:'Cerrar sesión',exact:true}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:45000});
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log('CLOSED');
 }catch(e){console.error((await serial().catch(()=>'' )).slice(-5000));throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
