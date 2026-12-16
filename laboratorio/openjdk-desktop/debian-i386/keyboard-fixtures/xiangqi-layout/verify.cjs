const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,dependency]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const sha=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(crypto.createHash("sha256").update(fs.readFileSync(dependency)).digest("hex"),"3b6fddf9b3d179b64f97b2263e5c0fbe9c08eec408f35a87c942f03cc940c56e");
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
  const flags=await waitFor(async()=>canvas.evaluate(c=>{
   const ctx=c.getContext('2d'),w=c.width,h=c.height;
   const data=ctx.getImageData(0,0,w,Math.min(80,h)).data;
   let idx=-1;
   for(let i=0;i<data.length;i+=4)if(data[i]===29&&data[i+1]===69&&data[i+2]===205){idx=i/4;break;}
   if(idx<0)return null;
   const x=idx%w+20,y=Math.floor(idx/w)+10;
   return Array.from({length:7},(_,i)=>Array.from(ctx.getImageData(x-(7-i)*55,y,1,1).data).slice(0,3));
  }),"No hit-test receipt");
  const values=flags.map(rgb=>{
   if(String(rgb)==="17,169,88")return true;
   assert.equal(String(rgb),"185,36,51");return false;
  });
  console.log("XIANGQI_LAYOUT_ORACLE",JSON.stringify(Object.fromEntries(
    ['initial','hitFrom','hitTo','nativeClicks','nativeLabelClicks','nativeMoved','directMoved'].map((x,i)=>[x,values[i]]))));
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log("CLOSED");
 }catch(e){console.error((await serial().catch(()=>'')).slice(-4000));throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
