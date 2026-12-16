const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const sha=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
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
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await canvas.waitFor({timeout:190000});
  const state=await serial();
  for(const marker of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED'])assert(state.includes(marker),marker);
  console.log('ISOLATION_READY',sha);
  const target=await waitFor(async()=> canvas.evaluate(c=>{
   const w=c.width,h=c.height,data=c.getContext('2d').getImageData(0,0,w,h).data;
   let x0=w,y0=h,x1=-1,y1=-1;
   for(let y=0;y<h;y++)for(let x=0;x<w;x++){
    const i=(y*w+x)*4;
    if(data[i]===21&&data[i+1]===162&&data[i+2]===83){
     x0=Math.min(x,x0);y0=Math.min(y,y0);x1=Math.max(x,x1);y1=Math.max(y,y1);
    }
   }
   if(x1-x0===179&&y1-y0===139)return [x0+90,y0+70];
  }),"Native Robot did not produce the first color");
  const [x,y]=target;
  assert(x>10&&x<630&&y>10&&y<470);
  async function check(round,rgb){
   const signature=await waitFor(async()=>{
    const result=await canvas.evaluate((c,[x,y,round])=>{
     const ctx=c.getContext('2d'),px=(x,y)=>Array.from(ctx.getImageData(x,y,1,1).data).slice(0,3);
     return {cell:px(x+5,y+25),steps:[0,1,2].map(k=>px(x+179+28*k,y-104+(round-1)*35))};
    },[x,y,round]);
    if(String(result.cell)===String(rgb))return result;
   },'Nested JLabel round '+round+' did not receive clicked and repaint');
   assert(signature.steps.every(([x,y,n]) => x<180&&y<140&&(n&15)===1&&(n>>4)<=9), JSON.stringify(signature));
   const events=signature.steps.map(([x,y,n],i)=>({event:"PRC"[i],x,y,button:n&15,count:n>>4}));
   console.log('NESTED_LABEL_ROUND',round,JSON.stringify({events,cell:signature.cell}));
   return events;
  }
  const native=await check(1,[21,162,83]);
  await canvas.scrollIntoViewIfNeeded();
  const rect=await canvas.boundingBox();
  assert(rect);
  const a=rect.x+(x+.5)*rect.width/640, b=rect.y+(y+.5)*rect.height/480;
  await page.mouse.click(a,b);
  const mouse=await check(2,[173,61,179]);
  await page.touchscreen.tap(a,b);
  const touch=await check(3,[217,99,24]);
  await page.getByRole('button',{name:'Cerrar sesión'}).tap();
  await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
  assert.deepEqual([blocked,errors],[[],[]]);
  const expected=(x,y)=>[..."PRC"].map(event=>({event,x,y,button:1,count:1}));
  assert.deepEqual(mouse,expected(90,70));
  assert.deepEqual(touch,mouse);
  // Xvfb in this pinned profile measured the native hit at the content
  // offset, while browser gestures used the actual pixel-centred hit.
  assert.deepEqual(native,expected(82,58));
  console.log('APKC_NESTED_LABEL_ROBOT_MOUSE_TOUCH',x,y,
   JSON.stringify({nativeDisplacement:[native[0].x-mouse[0].x,native[0].y-mouse[0].y],closed:true}));
 }catch(e){
  console.error((await serial().catch(()=>'')).slice(-2500));throw e;
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
