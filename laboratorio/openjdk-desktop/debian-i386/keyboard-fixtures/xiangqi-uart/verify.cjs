const {chromium}=require('playwright');
const {pacedPair}=require('./pace.cjs');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,dependency,mode="mouse",timing="unpaced"]=process.argv.slice(2);
assert(['unpaced','paced'].includes(timing));
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert(['mouse','touch'].includes(mode));
const sha=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(crypto.createHash("sha256").update(fs.readFileSync(dependency)).digest("hex"),"3b6fddf9b3d179b64f97b2263e5c0fbe9c08eec408f35a87c942f03cc940c56e");
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const blocked=[],errors=[];
 await page.addInitScript(()=>{
  const records=[];
  window.apkcClickTrace=records;
  let vm=null;
  Object.defineProperty(window,"vm",{configurable:true,get:()=>vm,set(next){
   vm=next;
   if(!next||typeof next.serial_send_bytes!=="function")return;
   const send=next.serial_send_bytes;
   next.serial_send_bytes=function(port,data){
    const text=new TextDecoder().decode(data).replace(/^C2 [1-9][0-9]* /,"C ");
    if(port===1&&/^[CPMRX]( |\n)/.test(text))records.push({serial:text.trim(),port});
    return send.call(this,port,data);
   };
  }});
  for(const name of ["pointerdown","pointerup","pointercancel","lostpointercapture","click"]){
   document.addEventListener(name,e=>{
    const c=document.getElementById("openjdk"), r=c?.getBoundingClientRect();
    records.push({dom:name,target:e.target?.id||e.target?.tagName,
     hit:document.elementFromPoint(e.clientX,e.clientY)?.id||null,x:e.clientX,y:e.clientY,
     mapped:r&&[Math.floor((e.clientX-r.left)*c.width/r.width),Math.floor((e.clientY-r.top)*c.height/r.height)],
     primary:e.isPrimary,button:e.button,kind:e.pointerType,canvas:r&&[r.x,r.y,r.width,r.height]});
   },true);
  }
 });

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
  const cells=()=>canvas.evaluate(c=>[[206,457],[206,390]].map(([x,y])=>{
   const data=c.getContext('2d').getImageData(x-32,y-32,65,65).data;
   let red=0,yellow=0;
   for(let i=0;i<data.length;i+=4)if(data[i]>220&&data[i+2]<80){
    if(data[i+1]<80)red++;if(data[i+1]>220)yellow++;
   }
   return {red,yellow};
  }));
  const initial=await waitFor(async()=>{
   const marks=await cells();
   if(marks[0].red>180&&marks[1].red<10)return marks;
  },"Red soldier not visible");
  // Let the guest finish its initial asynchronous layout observer.
  await page.waitForTimeout(20000);
  async function input(x,y){
   await canvas.scrollIntoViewIfNeeded();
   const r=await canvas.boundingBox();assert(r);
   const a=r.x+(x+.5)*r.width/800,b=r.y+(y+.5)*r.height/600;
   if(mode==="touch")await page.touchscreen.tap(a,b);else await page.mouse.click(a,b);
  }
  await page.evaluate(()=>window.apkcClickTrace.length=0);
  if(timing==="paced"){
   const report=await pacedPair({input,serial,cells,pause:ms=>page.waitForTimeout(ms)},[[206,457],[206,390]]);
   console.log("XIANGQI_PACED_PAIR",JSON.stringify({initial,...report}));
  }else{
   await input(206,457);
   let selected=null;
   for(let i=0;i<8;i++){
    const marks=await cells();
    if(marks[0].yellow>20){selected=marks;break;}
    if(i===3||i===6)await refresh.tap();
    await page.waitForTimeout(2500);
   }
   console.log("FIRST_CHROMIUM_CLICK",mode,JSON.stringify({initial,selected}));
   await input(206,390);
  }
  console.log("BROWSER_INPUT_ROUTE",JSON.stringify(await page.evaluate(()=>window.apkcClickTrace.splice(0))));
  const flags=await waitFor(async()=>canvas.evaluate(c=>{
   const ctx=c.getContext('2d'),w=c.width,h=c.height;
   const data=ctx.getImageData(0,0,w,Math.min(80,h)).data;
   let idx=-1;
   for(let i=0;i<data.length;i+=4)if(data[i]===29&&data[i+1]===69&&data[i+2]===205){idx=i/4;break;}
   if(idx<0)return null;
   const x=idx%w+20,y=Math.floor(idx/w)+10;
   return Array.from({length:11},(_,i)=>Array.from(ctx.getImageData(x-(11-i)*55,y,1,1).data).slice(0,3));
  }),"No hit-test receipt");
  const values=flags.map(rgb=>{
   if(String(rgb)==="17,169,88")return true;
   assert.equal(String(rgb),"185,36,51");return false;
  });
  console.log("XIANGQI_UART_ORACLE",mode,JSON.stringify(Object.fromEntries(
    ['initial','hitFrom','hitTo','browserClicks','browserLabelClicks','browserMoved','exactOrderedLabels','anySwingPressed','anySwingReleased','anySwingClicked','pointerAtDestination'].map((x,i)=>[x,values[i]]))));
  const receipts=(await serial()).split(/\r?\n/).filter(l=>l.startsWith('APKC_POINTER_C '));
  console.log('XIANGQI_GUEST_POINTER_RECEIPTS',JSON.stringify(receipts));
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log("CLOSED");
 }catch(e){console.error((await serial().catch(()=>'')).slice(-4000));throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
