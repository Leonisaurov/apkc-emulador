const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,dependency]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const sha=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(crypto.createHash("sha256").update(fs.readFileSync(dependency)).digest("hex"),"df7ea9c0d9b53afc2d3c2474276011c744b7fa5c776adc1f65e745b5c59dff65");
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const blocked=[],errors=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('websocket',w=>blocked.push(w.url()));
 await page.route('**/*',r=>{
  const q=r.request();
  if(q.url().startsWith(origin+'/java-desktop/')&&q.method()==='GET'&&q.postData()===null)return r.continue();
  blocked.push(q.url());return r.abort();
 });
 const canvas=page.getByLabel('Pantalla de OpenJDK'),refresh=page.getByRole('button',{name:'Actualizar pantalla'});
 const serial=()=>page.evaluate(()=>window.serial||'');
 async function waitFor(fn,name){
  for(let j=0;j<96;j++){
   const result=await fn();
   if(result)return result;
   if(j%11===10)await refresh.tap();
   await page.waitForTimeout(1500);
  }
  throw new Error(name);
 }
 try{
  await page.goto(origin+'/java-desktop/');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.locator("#jar-deps").setInputFiles(dependency);
  await page.getByLabel("Pantalla X11 amplia").check();
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await canvas.waitFor({timeout:190000});
  const state=await serial();
  for(const marker of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_SCREEN_800_600_V1','APKC_LOCAL_JAR_LOCAL_LIBRARIES 1'])assert(state.includes(marker),marker);
  const observe=()=>canvas.evaluate(c=>{
   const ctx=c.getContext("2d"),px=(x,y)=>Array.from(ctx.getImageData(x,y,1,1).data).slice(0,3);
   const [x,y,low]=px(774,52),roi=ctx.getImageData(152,509,42,28).data;
   let ink=0;
   for(let i=0;i<roi.length;i+=4)if(roi[i]<120&&roi[i+1]<120&&roi[i+2]<120)ink++;
   return {ready:String(px(774,25))==="15,141,123",point:[x*4+(low>>2),y*4+(low&3)],
    sample:String(px(774,82)),ink};
  });
  const before=await waitFor(async()=>{
   const r=await observe();if(r.ready&&r.sample==="67,70,96")return r;
  },"CharMap did not paint with U+00E9 in view");
  const [x,y]=before.point;
  assert(x>50&&x<735&&y>80&&y<500);
  await canvas.scrollIntoViewIfNeeded();
  const rect=await canvas.boundingBox();assert(rect);
  await page.mouse.click(rect.x+(x+.5)*rect.width/800,rect.y+(y+.5)*rect.height/600);
  console.log("CHARMAP_REAL_CLICK",JSON.stringify(before));
  const after=await waitFor(async()=>{
   const r=await observe();if(r.sample==="21,170,91"&&r.ink>before.ink+10)return r;
  },"CharMap did not show exactly U+00E9 in the original sample field");
  console.log("CHARMAP_ORIGINAL_SAMPLETEXT_U00E9_OK",JSON.stringify(after));
  if(process.env.CHARMAP_LOCAL_CAPTURE){
   const data=await canvas.evaluate(c=>c.toDataURL('image/png').split(',')[1]);
   fs.writeFileSync(process.env.CHARMAP_LOCAL_CAPTURE,Buffer.from(data,'base64'),{flag:'wx'});
  }
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log("CLOSED");
 }catch(e){console.error((await serial().catch(()=>'')).slice(-4000));throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
