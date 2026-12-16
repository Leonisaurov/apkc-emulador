const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
const sha='a6a955380b42d198993b67c4e5e58728669339340951828b00e5424416274a74';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,321084);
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
 const rects=[[180,122,168,128],[150,148,498,202]];
 async function fingerprint(roi){
  const channels=await canvas.evaluate((c,[x,y,w,h])=>{
    const bytes=c.getContext('2d').getImageData(x,y,w,h).data;
    const rgb=[];
    for(let i=0;i<bytes.length;i+=4)rgb.push(bytes[i],bytes[i+1],bytes[i+2]);
    return rgb;
  },rects[roi]);
  return crypto.createHash('sha256').update(Buffer.from(channels)).digest('hex');
 }
 async function until(roi,want){
  for(let i=0;i<48;i++){
   if(await fingerprint(roi)===want)return;
   if(i%6===5)await refresh.tap();
   await page.waitForTimeout(2000);
  }
  assert.equal(await fingerprint(roi),want);
 }
 await tap(202,111);
 await until(0,'3c922ef14461fd37e9f5cabf3e7da28560f1ac6ce03b8a62eeac8f70416a620e');
 await tap(264,134);
 await until(1,'0471018bb344b5145b4aacc1ecb48a30920f5b132051aa71ab7b5b0cc858cec9');
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log('APKC_JPLOT_ORIGINAL_FILE_CHOOSER_OBSERVED',sha);
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
