const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
const sha='12d84603ddfa4a59a090e16b7fc22786f1c58b377f833d82a41e30270ce63b27';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,6148);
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
 const points=[[381,292],[418,292],[455,292],[418,255],[418,329],[381,255]];
 const colors=()=>canvas.evaluate((c,pts)=>{
   const ctx=c.getContext('2d');return pts.map(([x,y])=>Array.from(ctx.getImageData(x,y,1,1).data));
 },points);
 const empty=[255,204,204,255],alive=[204,255,255,255];
 const newborn=[102,204,102,255],dead=[153,153,204,255];
 const expected=[
   [empty,empty,empty,empty,empty,empty],
   [alive,alive,alive,empty,empty,empty],
   [dead,alive,dead,newborn,newborn,empty],
 ];
 const counts=()=>canvas.evaluate(c=>{
  const data=c.getContext('2d').getImageData(66,126,667,408).data;
  let alive=0,newborn=0,dead=0;
  for(let i=0;i<data.length;i+=4){
   if(data[i]===204&&data[i+1]===255&&data[i+2]===255)alive++;
   if(data[i]===102&&data[i+1]===204&&data[i+2]===102)newborn++;
   if(data[i]===153&&data[i+1]===153&&data[i+2]===204)dead++;
  }
  return [alive,newborn,dead];
 });
 async function until(stage){
   for(let i=0;i<48;i++){
     if(JSON.stringify(await colors())===JSON.stringify(expected[stage]))return;
     if(i%6===5)await refresh.tap();
     await page.waitForTimeout(2000);
   }
   assert.deepEqual(await colors(),expected[stage],'Conway generation '+stage);
 }
 await until(0);
 assert.deepEqual(await counts(),[0,0,0]);
 for(const [x,y] of points.slice(0,3))await tap(x,y);
 await until(1);
 assert.deepEqual(await counts(),[2658,0,0]);
 await tap(566,67);
 await until(2);
 assert.deepEqual(await counts(),[886,1772,1772]);
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log('APKC_ORIGINAL_LIFE3B_AWT_BLINKER_GENERATION_OK',sha);
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
