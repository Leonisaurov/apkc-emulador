const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),crypto=require('node:crypto'),path=require('node:path');
const [origin,jar]=process.argv.slice(2), dir=process.env.SWT_DIR;
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin) && dir);
const tag='APKC_REAL_SWT49_GTK2_I386_X11_EXACT_KEYBOARD_CANVAS_OK';
const click={field:[70,51],apply:[70,81]};
const send='function send(msg) { if (!closed) vm.serial_send_bytes(1, encoder.encode(msg + "\\n")); }';
const traced='function send(msg) { if (!closed) { vm.serial_send_bytes(1, encoder.encode(msg + "\\n")); if (/^(?:C(?:2 [1-9][0-9]*)? [0-9]+ [0-9]+|T [a-z0-9]{1,12}|[PR] 1 [0-9]+ [0-9]+|M [0-9]+ [0-9]+|X)$/.test(msg) && globalThis.__swtTrace.length<64) globalThis.__swtTrace.push(msg.replace(/^C2 [1-9][0-9]* /,"C ")); } }';
function instrument(source) {
 assert.equal(source.split(send).length,2,'exact lab input sender');
 assert.equal(source.split('function presented() {').length,2,'exact lab frame presenter');
 return source.replace(send,traced).replace('function presented() {','function presented() { globalThis.__swtFrames++;');
}
if(process.argv[4]==='--check-hook'){instrument(fs.readFileSync(process.argv[5],'utf8')); process.exit(0);}
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 let page;
 try {
  page=await browser.newPage({viewport:{width:800,height:860}});
  await page.addInitScript(()=>{globalThis.__swtTrace=[];globalThis.__swtFrames=0;});
  const forbidden=[], errors=[], expectedHook=origin+'/java-desktop/desktop-panel.js';
  let hooked=0;
  page.on('pageerror',e=>errors.push(e.message));
  page.on('websocket',ws=>forbidden.push(ws.url()));
  await page.route('**/*',async r=>{
    const q=r.request();
    if(q.method()!=='GET'||!q.url().startsWith(origin+'/java-desktop/')||q.postData()!==null){
      forbidden.push(q.method()+' '+q.url());return r.abort();
    }
    if(q.url()!==expectedHook)return r.continue();
    const response=await r.fetch({maxRedirects:0});
    try {
      assert.equal(response.status(),200);
      const body=instrument(await response.text()); ++hooked;
      return r.fulfill({status:200,contentType:'text/javascript; charset=utf-8',body});
    }catch(e){errors.push(e.message);return r.abort();}
  });
  await page.goto(origin+'/java-desktop/');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR'}).click();
  await page.waitForFunction(()=>window.serial?.includes('APKC_LOCAL_JAR_WINDOW_MAPPED'),null,{timeout:120000});
  const pin=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
  const serial=()=>page.evaluate(()=>window.serial||'');
  const canvas=page.locator('#openjdk'), refresh=page.getByRole('button',{name:'Actualizar pantalla'});
  const sample=(name)=>canvas.evaluate((c,name)=>{
    const d=c.getContext('2d').getImageData(0,0,640,480).data;let blue=0,green=0;
    for(let i=0;i<d.length;i+=4) {
      if(d[i+3]!==255||d[i]!==0)continue;
      if(d[i+1]===0&&d[i+2]===255)++blue;
      if(d[i+1]===255&&d[i+2]===0)++green;
    }
    return {name,blue,green,frames:globalThis.__swtFrames,trace:[...globalThis.__swtTrace]};
  },name);
  async function capture(name){
    await canvas.screenshot({path:path.join(dir,name+'.png')});
    const result=await sample(name);
    console.log('SWT_SAMPLE',JSON.stringify(result));
    return result;
  }
  async function newFrameAfter(previous,timeout=13000){
    try{await page.waitForFunction(n=>globalThis.__swtFrames>n,previous,{timeout});return true;}
    catch(e){if(e.name!=='TimeoutError')throw e;return false;}
  }
  await canvas.waitFor();
  await canvas.scrollIntoViewIfNeeded();
  for(let i=0;i<3&&(await sample('check')).blue<10000;i++){
    const prior=(await sample('check')).frames; await refresh.click(); await newFrameAfter(prior,12000);
  }
  const pre=await capture('00-pre');
  const boot=await serial();
  for(const x of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_STARTED_AS_UID_1000',
      'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_VALIDATED','APKC_LOCAL_JAR_SHA256 '+pin,
      'APKC_SWT_MAPPED_GTK /usr/lib/i386-linux-gnu/libgtk-x11-2.0.so.0.2400.33','APKC_SWT_GTK_OPEN version=4919'])assert(boot.includes(x),x);
  assert.equal(hooked,1);
  assert(pre.blue>10000,'fixture blue before input');
  async function location([x,y]){
    await canvas.scrollIntoViewIfNeeded();
    const rect=await canvas.boundingBox();assert(rect);
    return [rect.x+x*rect.width/640,rect.y+y*rect.height/480];
  }
  async function ack(part, original='', timeout=44000){
    try{await page.waitForFunction(q=>(window.serial||'').slice(q[1]).includes(q[0]),[part,original.length],{timeout}); return true;}
    catch(e){if(e.name!=='TimeoutError')throw e;return false;}
  }
  await page.mouse.click(...await location(click.field));
  await ack('APKC_SWT_ROBOT_ACK C 70 51');
  await newFrameAfter(pre.frames,14000);
  const postFocus=await capture('01-post-focus');
  await canvas.focus();
  for(const k of ['a','p','k','c'])await page.keyboard.press(k);
  await ack('APKC_SWT_DIAG MODIFY length=4 prefix=true exact=true','',45000);
  await newFrameAfter(postFocus.frames,14000);
  const postKeys=await capture('02-post-keys');
  const priorClick=await serial();
  await page.mouse.click(...await location(click.apply));
  console.log('SWT_APPLY_ACK',await ack('APKC_SWT_ROBOT_ACK C 70 81',priorClick,38000));
  console.log('SWT_C_SELECT',await ack('APKC_SWT_DIAG APPLY_SELECTION exact=true',priorClick,13000));
  await newFrameAfter(postKeys.frames,13000);
  const firstClickFrame=await capture('03-after-native-click');
  if(firstClickFrame.green<10000 && !(await serial()).includes('APKC_SWT_DIAG APPLY_SELECTION exact=true')){
    const priorDrag=await serial();
    await page.mouse.move(...await location([275,80]));
    await page.mouse.down();
    await page.mouse.move(...await location([170,81]));
    await page.mouse.move(...await location(click.apply));
    await page.waitForTimeout(220);
    await page.mouse.up();
    console.log('SWT_DRAG_RELEASE_ACK',await ack('APKC_SWT_ROBOT_ACK R 1 70 81',priorDrag,38000));
    await capture('04-after-pointer-preposition');
    const beforeRetry=await serial();
    await page.mouse.click(...await location(click.apply));
    console.log('SWT_RETRY_ACK',await ack('APKC_SWT_ROBOT_ACK C 70 81',beforeRetry,35000));
    console.log('SWT_RETRY_SELECTION',await ack('APKC_SWT_DIAG APPLY_SELECTION exact=true',beforeRetry,10000));
  }
  const prev=(await sample('check')).frames;
  await refresh.click();
  await newFrameAfter(prev,14000);
  const post=await capture('05-final');
  const log=await serial(), diagnostics=log.split('\n').filter(x=>/^APKC_SWT_/.test(x));
  console.log('SWT_GUEST',JSON.stringify(diagnostics));
  assert.deepEqual([errors,forbidden],[[],[]]);
  const trace=post.trace;
  assert(trace.some(x=>/^C (69|70|71) (50|51|52)$/.test(x)),'entry C enqueued');
  assert(trace.includes('T apkc'),'exact T enqueued');
  assert(trace.some(x=>/^C (69|70|71) (80|81|82)$/.test(x)),'Apply C enqueued');
  assert(log.includes('APKC_SWT_DIAG MODIFY length=4 prefix=true exact=true'),'guest modify received exact input');
  assert(log.includes('APKC_SWT_DIAG APPLY_SELECTION exact=true'),'guest Apply selected');
  assert(post.green>10000||firstClickFrame.green>10000,'guest green frame');
  console.log(tag,pin);
 }catch(e){
  if(page){
    await page.locator('#openjdk:visible').screenshot({path:path.join(dir,'99-failure.png'),timeout:2500}).catch(()=>{});
    console.error('SWT_STATUS',e.message,await page.locator('#status').innerText().catch(()=>''),(await page.evaluate(()=>window.serial||'').catch(()=>'')).split('\n').filter(x=>/^APKC_/.test(x)));
  }
  throw e;
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
