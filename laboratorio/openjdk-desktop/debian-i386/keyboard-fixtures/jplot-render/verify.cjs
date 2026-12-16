const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,dependency]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const sha=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(crypto.createHash("sha256").update(fs.readFileSync(dependency)).digest("hex"),"a6a955380b42d198993b67c4e5e58728669339340951828b00e5424416274a74");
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
  const receipt=await waitFor(async()=>canvas.evaluate(c=>{
   const b=c.getContext('2d').getImageData(740,0,60,45).data;
   let success=0,failure=0;
   for(let i=0;i<b.length;i+=4){
    if(b[i]===27&&b[i+1]===174&&b[i+2]===111)success++;
    if(b[i]===193&&b[i+1]===38&&b[i+2]===71)failure++;
   }
   if(success>800||failure>800)return {success,failure};
  }),"JPlot did not present diagnostic window");
  console.log("JPLOT_VISIBLE_MODEL",JSON.stringify(receipt));
  if(process.env.JPLOT_PILOT_CAPTURE){
   const data=await canvas.evaluate(c=>c.toDataURL('image/png').split(',')[1]);
   fs.writeFileSync(process.env.JPLOT_PILOT_CAPTURE,Buffer.from(data,'base64'),{flag:'wx'});
  }
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log("CLOSED");
  assert(receipt.success>800,"Expected original visible Graph_2D with all six exact points");
 }catch(e){console.error((await serial().catch(()=>'')).slice(-4000));throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
