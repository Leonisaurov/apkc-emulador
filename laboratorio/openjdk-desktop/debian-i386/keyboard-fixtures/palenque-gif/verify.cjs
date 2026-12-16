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
 assert(x>=0&&x<640&&y>=0&&y<480);await canvas.scrollIntoViewIfNeeded();
 const r=await canvas.boundingBox();assert(r);
 await page.touchscreen.tap(r.x+(x+.5)*r.width/640,r.y+(y+.5)*r.height/480);
};
// Track the last frame artwork, not widget border, labels or focus.
const boxes={art:[346,254,205,205],info:[60,180,500,26],fps:[402,44,56,25]};
function remember(){
 return canvas.evaluate((c,boxes)=>{
  window.palenqueProofBase=Object.fromEntries(Object.entries(boxes)
   .map(([key,rect])=>[key,c.getContext('2d').getImageData(...rect).data]));
 },boxes);
}
function diffs(){
 return canvas.evaluate((c,boxes)=>Object.fromEntries(Object.entries(boxes).map(([key,rect])=>{
  const a=window.palenqueProofBase[key],b=c.getContext('2d').getImageData(...rect).data;
  let changes=0;
  for(let i=0;i<a.length;i+=4)if(a[i]!==b[i]||a[i+1]!==b[i+1]||a[i+2]!==b[i+2])changes++;
  return [key,changes];
 })),boxes);
}
async function until(pred,label){
 for(let i=0;i<26;i++){
  const d=await diffs();
  if(pred(d))return d;
  await refresh.tap();
  await page.waitForTimeout(3500);
 }
 throw Error(label+' '+JSON.stringify(await diffs()));
}
const serial=()=>page.evaluate(()=>window.serial||'');
try{
 await page.goto(origin+'/java-desktop/');
 await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
 await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
 await canvas.waitFor({timeout:190000});
 const state=await serial();
 for(const m of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK',
   'APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED'])assert(state.includes(m),m);
 let painted=false;
 for(let i=0;i<15&&!painted;i++){
  painted=await canvas.evaluate((c,crop)=>{
   const p=c.getContext('2d').getImageData(...crop).data;
   let white=0,dark=0;
   for(let i=0;i<p.length;i+=4){
    if(p[i]===255&&p[i+1]===255&&p[i+2]===255)white++;
    if(Math.max(p[i],p[i+1],p[i+2])<128)dark++;
   }
   return white>=39000&&dark>=70;
  },boxes.art);
  if(!painted){await refresh.tap();await page.waitForTimeout(3500);}
 }
 assert(painted,'need the native last-frame artwork before testing input');
 // Only real mobile touch events; never inject a guest Java program or use UART input.
 await remember();
 await tap(540,108); // Grid on
 const grid=await until(d=>d.art>10000&&d.info===0,'grid must repaint the right-hand artwork');
 await tap(450,51);  // FPS 20 -> 21
 const fps=await until(d=>d.art===grid.art&&d.info>=30&&d.fps>=20,
   'native spinner must change duration/frames while the artwork remains on-grid');
 await tap(540,108); // Grid off again
 const restored=await until(d=>d.art===0&&d.info===fps.info,
   'grid only must reverse; the changed FPS must remain');
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log('APKC_AUTHOR_PALENQUE_GRID_AND_FPS_X11_OK',JSON.stringify({sha,grid,fps,restored}));
}catch(e){
 console.error((await serial()).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
