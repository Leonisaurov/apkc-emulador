const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
const sha='176667ad2247d82564fa45ec2d3c414f340c98ebe5b423b89bb7058a084a1e6f';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,246216);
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
 assert.deepEqual(await canvas.evaluate(c=>[c.width,c.height]),[800,600]);
 const field=page.getByLabel('Escribir en la ventana');
 const send=page.getByRole('button',{name:'Enviar',exact:true});
 const regions=[[66,160,106,18],[694,160,37,18],[193,162,413,179]];
 async function fingerprint(which){
  const rgb=await canvas.evaluate((c,[x,y,w,h])=>{
   const rgba=c.getContext('2d').getImageData(x,y,w,h).data;
   const rgb=[];
   for(let i=0;i<rgba.length;i+=4)rgb.push(rgba[i],rgba[i+1],rgba[i+2]);
   return rgb;
  },regions[which]);
  return crypto.createHash('sha256').update(Buffer.from(rgb)).digest('hex');
 }
 const hex='184ede1b0d538c4859fbd5a2e98b08dcd105f7b4d587db510d7c466fa4388e9d';
 const ascii='5452bc3097b09f446b89fa05b82064e270baa17d8f651c2f67b3000d7aecd901';
 const fileDialog='4087378e14395029cbfcb4590b1b287ea077712cabe93cddbb30cf4f4861dc95';
 async function until(fn,what){
  for(let i=0;i<55;i++){
   if(await fn())return;
   if(i%4===3)await refresh.tap();
   await page.waitForTimeout(2000);
  }
  assert(await fn(),what);
 }
 const entered=async()=>await fingerprint(0)===hex&&await fingerprint(1)===ascii;
 assert(!await entered());
 await tap(79,169);
 await field.fill('41505a');
 await send.tap();
 await until(entered,'byte render: 41 50 5A, APZ');
 await tap(164,104);
 await until(async()=>await fingerprint(2)===fileDialog,'Native AWT Save dialog with guest-private file list');
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log('APKC_BINED_BASIC_NATIVE_AWT_SAVE_DIALOG_OK',sha);
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
