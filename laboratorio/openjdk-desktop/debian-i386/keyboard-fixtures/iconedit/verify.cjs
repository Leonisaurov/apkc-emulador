const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,mode]=process.argv.slice(2);
assert(mode===undefined||mode==='--wide');
const wide=mode==='--wide',width=wide?1024:800,height=wide?768:600;
const sha='8c6be4f3d5a6327357719bed19534e13cf12e345350c3b9d2910484561463823';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,25301);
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
 assert(x>=0&&x<width&&y>=0&&y<height);await canvas.scrollIntoViewIfNeeded();
 const r=await canvas.boundingBox();assert(r);
 await page.touchscreen.tap(r.x+(x+.5)*r.width/width,r.y+(y+.5)*r.height/height);
};
const serial=()=>page.evaluate(()=>window.serial||'');
try{
 await page.goto(origin+'/java-desktop/');
 await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
 await page.getByLabel(wide?'Pantalla X11 grande':'Pantalla X11 amplia').check();
 await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
 await canvas.waitFor({timeout:190000});
 const state=await serial();
 for (const item of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_SCREEN_'+width+'_'+height+'_V1']) assert(state.includes(item),item);
 assert.deepEqual(await canvas.evaluate(c=>[c.width,c.height]),[width,height]);
 const points=[[154,153],[173,172],[588,255],[589,256],[590,257]];
 const colors=()=>canvas.evaluate((c,pts)=>{
   const ctx=c.getContext('2d');return pts.map(([x,y])=>Array.from(ctx.getImageData(x,y,1,1).data));
 },points);
 const gray=[204,204,204,255],white=[255,255,255,255];
 const expected=[[gray,gray,gray,gray,gray],[white,gray,white,gray,gray],[white,white,white,white,gray]];
 async function until(stage){
   for(let i=0;i<45;i++){
     if(JSON.stringify(await colors())===JSON.stringify(expected[stage]))return;
     if(i%5===4)await refresh.tap();
     await page.waitForTimeout(2000);
   }
   assert.deepEqual(await colors(),expected[stage],'paint stage '+stage);
 }
 await until(0);
 await tap(154,153);
 await until(1);
 await tap(173,172);
 await until(2);
 console.log('APKC_ICONEDIT_ORIGINAL_PAINT_PREVIEW_OK',width,height,sha);
 await page.getByRole('button',{name:'Cerrar sesión'}).tap();
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]); console.log('APKC_ICONEDIT_ORIGINAL_TOUCH_TWO_PIXELS_PREVIEW_OK',sha);
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
