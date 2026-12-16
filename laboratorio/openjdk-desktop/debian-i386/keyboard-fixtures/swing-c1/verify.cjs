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
  function view(){return canvas.evaluate(c=>{
   const ctx=c.getContext('2d');
   const [r,g,b]=ctx.getImageData(773,25,1,1).data;
   const idx=[0x2c3caf,0x16a06e,0xe87521,0x964ac7,0xb8223c,0x559ca6].indexOf(r*65536+g*256+b);
   const window=ctx.getImageData(50,50,700,500).data;
   let gray=0,nonblack=0; const colors=new Set();
   for(let i=0;i<window.length;i+=4){
    const r=window[i],g=window[i+1],b=window[i+2];
    if(r===238&&g===238&&b===238)gray++;
    if(r||g||b)nonblack++;
    if(colors.size<512) colors.add(r*65536+g*256+b);
   }
   const [cr,cg,cb]=ctx.getImageData(773,54,1,1).data;
   return {badge:idx,gray,nonblack,colors:colors.size,calibrated:(cr*65536+cg*256+cb)===0x16a06e};
  });}
  const first=await waitFor(async()=>{
   const probe=await view();
   if(probe.badge>=0&&probe.calibrated&&probe.nonblack>300000)return probe;
  },"No C1 calibration with visible CharMap window");
  const firstAt=Date.now(),series=[first];
  console.log("C1_FIRST_SAMPLE",JSON.stringify(first));
  for(let i=0;i<9&&series.at(-1).colors<100;i++){
   await refresh.tap();await page.waitForTimeout(8500);
   series.push(await view());
  }
  console.log("C1_PAINT_SERIES",JSON.stringify({elapsedMs:Date.now()-firstAt,samples:series}));
  if(process.env.C1_LOCAL_CAPTURE){
   const data=await canvas.evaluate(c=>c.toDataURL('image/png').split(',')[1]);
   fs.writeFileSync(process.env.C1_LOCAL_CAPTURE,Buffer.from(data,'base64'),{flag:'wx'});
  }
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log("CLOSED");
 }catch(e){console.error((await serial().catch(()=>'')).slice(-4000));throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
