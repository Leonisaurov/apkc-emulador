const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,mode]=process.argv.slice(2);
assert(mode === undefined || mode === "--probe-move");
const sha='3b6fddf9b3d179b64f97b2263e5c0fbe9c08eec408f35a87c942f03cc940c56e';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,338245);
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
 for (const item of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_SCREEN_800_600_V1']) assert(state.includes(item),item);
 const rects=[[40,25,610,533],[728,165,62,48]];
 async function fingerprint(roi){
  const channels=await canvas.evaluate((c,[x,y,w,h])=>{
    const bytes=c.getContext('2d').getImageData(x,y,w,h).data;
    const rgb=[];
    for(let i=0;i<bytes.length;i+=4)rgb.push(bytes[i],bytes[i+1],bytes[i+2]);
    return rgb;
  },rects[roi]);
  return crypto.createHash('sha256').update(Buffer.from(channels)).digest('hex');
 }
 async function until(fn,label){
  for(let i=0;i<72;i++){
   if(await fn())return;
   if(i%7===6)await refresh.tap();
   await page.waitForTimeout(2000);
  }
  assert(await fn(),label);
 }
 const board='e2398851c180994bc9cdcded10433efa9872358c60f6054a3c07e55185596014';
 assert.notEqual(await fingerprint(0),board);
 await tap(448,507);
 await until(async()=>await fingerprint(0)===board,'Starting Xiangqi must replace settings by game board');
 const clock=await fingerprint(1);
 await until(async()=>await fingerprint(0)===board&&await fingerprint(1)!==clock,'Game board clock must update independently');
 if (mode === "--probe-move") {
  async function pieces(){
   return canvas.evaluate(c => [[206,457],[206,390]].map(([x,y]) => {
    const rgb=c.getContext('2d').getImageData(x-30,y-30,60,60).data;
    let red=0,yellow=0;
    for(let i=0;i<rgb.length;i+=4) {
     if(rgb[i]>220&&rgb[i+2]<80){
      if(rgb[i+1]<80)red++;
      if(rgb[i+1]>220)yellow++;
     }
    }
    return {red,yellow};
   }));
  }
  async function observe(accept){
   let state=await pieces();
   for(let i=0;i<5&&!accept(state);i++){
    await page.waitForTimeout(15000); await refresh.tap();
    await page.waitForTimeout(4500); state=await pieces();
   }
   return state;
  }
  const initial=await pieces();
  assert(initial[0].red>100&&initial[1].red<10,"Expected red soldier and empty destination");
  await tap(206,457);
  const selected=await observe(s=>s[0].yellow>10);
  await tap(206,390);
  const after=await observe(s=>s[0].red<10&&s[1].red>100);
  // The GUI launcher sends application stdout to a private guest file,
  // not the serial bridge. Only report observations available here.
  console.log("APKC_XIANGQI_MOVE_PROBE",JSON.stringify({initial,selected,after,observedFrom:"canvas"}));
 }
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log('APKC_XIANGQI_ORIGINAL_BOARD_CLOCK_OK',sha);
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
