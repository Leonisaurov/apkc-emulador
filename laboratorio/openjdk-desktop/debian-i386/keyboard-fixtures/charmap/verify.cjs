const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
const sha='df7ea9c0d9b53afc2d3c2474276011c744b7fa5c776adc1f65e745b5c59dff65';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,31405);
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
const serial=()=>page.evaluate(()=>window.serial||'');
try{
 await page.goto(origin+'/java-desktop/');
 await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
 await page.getByLabel('Pantalla X11 amplia').check();
 await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
 await canvas.waitFor({timeout:190000});
 const state=await serial();
 for (const item of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_SCREEN_800_600_V1']) assert(state.includes(item),item);
 // Report the first window and whether contents actually painted; no
 // arbitrary click assumptions if the app is still computing its glyphs.
 const windowColors=()=>canvas.evaluate(c=>{
  const raw=c.getContext('2d').getImageData(50,50,700,500).data;
  const colors=new Set();
  for(let i=0;i<raw.length;i+=4)colors.add(raw[i]*65536+raw[i+1]*256+raw[i+2]);
  return [...colors].sort((a,b)=>a-b);
 });
 const initial=await windowColors();
 let colors=initial;
 for(let i=0;i<14&&colors.length<=1;i++){
  await refresh.tap();
  await page.waitForTimeout(11500);
  colors=await windowColors();
 }
 console.log("APKC_CHARMAP_PAINT_PROBE",JSON.stringify({
  bounds:[50,50,700,500],initialColors:initial.length,lastColors:colors.length,
  uniformColor:colors.length===1?colors[0].toString(16).padStart(6,"0"):null
 }));
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log("CLOSED");
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
