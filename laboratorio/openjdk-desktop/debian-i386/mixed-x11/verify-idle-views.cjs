const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,profile]=process.argv.slice(2);
const wide=profile==="--wide";
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const jarSHA=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 await page.addInitScript(()=>{
  window.counts={boots:0,draws:0,mutations:0,frameRequests:0,tty:[],uart2Rx:0};
  const draw=CanvasRenderingContext2D.prototype.drawImage;
  CanvasRenderingContext2D.prototype.drawImage=function(...args){
   if(this.canvas.id==='openjdk')window.counts.draws++;
   return draw.apply(this,args);
  };
  let inst;
  Object.defineProperty(window,'vm',{configurable:true,get:()=>inst,set(vm){
   inst=vm;if(!vm?.serial_send_bytes)return;
   window.counts.boots++;
   vm.add_listener("serial2-output-byte",byte=>{if(byte===10)window.counts.uart2Rx++;});
   const send=vm.serial_send_bytes;
   vm.serial_send_bytes=function(port,bytes){
    const msg=new TextDecoder().decode(bytes).trim();
    if(port===1&&/^S[23]?( |$)/.test(msg))window.counts.frameRequests++;
    if(port===2&&/^I /.test(msg))window.counts.tty.push(msg);
    return send.call(this,port,bytes);
   };
  }});
 });
 const errors=[],blocked=[];
 page.on('pageerror',e=>errors.push(String(e)));page.on('websocket',w=>blocked.push(w.url()));
 await page.route('**/*',route=>{
  const r=route.request();
  if(r.url().startsWith(origin+'/java-desktop/')&&r.method()==='GET'&&r.postData()===null)return route.continue();
  blocked.push(r.url());return route.abort();
 });
 const term=page.locator('#guest-terminal'),canvas=page.locator('#openjdk');
 const snapshot=()=>page.evaluate(()=>({...window.counts}));
 const contents=()=>page.locator('#terminal-surface').textContent();
 const visibleText=pattern=>page.waitForFunction(pattern=>{
  const texts=Array.from(document.querySelectorAll('#guest-terminal .apkc-terminal-row'),r=>r.textContent.trimEnd()).join('\n');
  return new RegExp(pattern).test(texts)?texts:null;
 },pattern,{timeout:150000});
 const color=rgb=>page.waitForFunction(({rgb,wide})=>{
  const c=document.querySelector('#openjdk'),p=c.getContext('2d').getImageData(wide?800:110,wide?625:155,1,1).data;
  return !c.hidden&&rgb.every((v,i)=>p[i]===v)&&p[3]===255;
 },{rgb,wide},{timeout:150000});
 const typeLine=async value=>{
  if(!await page.locator("#terminal-manual-text").evaluate(e=>e.open))
    await page.locator("#terminal-manual-text > summary").tap();
  await page.locator('#terminal-text').fill(value);
  await page.locator('#terminal-send').tap();
  await page.locator('#terminal-enter').tap();
 };
 let reporter;
 try{
  await page.goto(origin+'/java-desktop/');
  await page.waitForFunction(()=>document.querySelector('#executable-mode').value==='mixed');
  await page.evaluate(()=>new MutationObserver(x=>window.counts.mutations+=x.length)
   .observe(document.querySelector('#terminal-surface'),{subtree:true,childList:true,characterData:true,attributes:true}));
  if(process.env.VIEWS_PROGRESS)reporter=setInterval(async()=>{try{
   console.log('PROGRESS',await page.evaluate(()=>({status:document.querySelector('#status').textContent,c:window.counts})));
  }catch{}},15000);
  if(wide)await page.locator("#wide-desktop").check();
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await term.waitFor({timeout:300000});assert(await canvas.isHidden());
  const started=await (await visibleText('VIEWS_START pid=\\d+')).jsonValue();
  const pid=started.match(/VIEWS_START pid=(\d+)/)[1];
  const serial=await page.evaluate(()=>window.serial||"");
  for(const marker of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_SHA256 '+jarSHA,'APKC_LOCAL_JAR_MIXED_X11_V1'])assert(serial.includes(marker),marker);
  console.log('APKC_DEFAULT_MODE_FIRST_SHOWS_TTY',pid);
  await typeLine(wide?'ventana amplia':'ventana');await canvas.waitFor({timeout:150000});assert(await term.isHidden());
  assert.equal(await canvas.getAttribute('width'),wide?'1024':'640');
  assert.equal(await canvas.getAttribute('height'),wide?'768':'480');
  await color([38,73,186]);
  if(wide)console.log('APKC_REAL_WIDE_WINDOW_OUTSIDE_640_BOUND_OK');
  const hidden=await snapshot(),oldText=await contents();
  await page.waitForFunction(old=>window.counts.uart2Rx>=old+2,hidden.uart2Rx,{timeout:20000});
  assert.equal((await snapshot()).mutations,hidden.mutations,'hidden terminal did not update the DOM');
  assert.equal(await contents(),oldText,'pending terminal output was not drawn');
  console.log('APKC_HIDDEN_TTY_NO_DRAW');
  await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
  await visibleText('VIEWS_GUI_LOG pid='+pid);assert(await canvas.isHidden());
  const before=await snapshot();
  await typeLine('cambiar');await visibleText('VIEWS_CHANGED_WHILE_HIDDEN pid='+pid);
  await page.waitForTimeout(4500);
  const still=await snapshot();
  assert.deepEqual([still.draws,still.frameRequests],[before.draws,before.frameRequests],'hidden X11 did not draw or ask for a frame');
  console.log('APKC_HIDDEN_X11_NO_DRAW_OR_CAPTURE');
  await page.getByRole('button',{name:'Ver ventana',exact:true}).tap();
  await color([191,45,166]);assert(await term.isHidden());
  assert((await snapshot()).frameRequests>still.frameRequests);
  await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
  await typeLine('salir');await visibleText('VIEWS_EXIT pid='+pid);
  assert.equal((await snapshot()).boots,1);
  assert.deepEqual([errors,blocked],[[],[]]);
  console.log('APKC_REAL_MUTUAL_SUSPEND_RESUME_DEFAULT_ONE_PID_OK',pid);
 }catch(e){
  console.error(await page.evaluate(()=>({status:document.querySelector('#status')?.textContent,counts:window.counts,
    tail:(window.serial||'').split('\n').filter(x=>x.startsWith('APKC')).slice(-16)})));throw e;
 }finally{clearInterval(reporter);await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
