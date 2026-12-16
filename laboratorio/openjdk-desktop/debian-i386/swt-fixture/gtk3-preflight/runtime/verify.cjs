const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),crypto=require('node:crypto'),path=require('node:path');
const [origin,jar]=process.argv.slice(2), dir=process.env.SWT_DIR;
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin) && dir);
const tag='APKC_REAL_SWT49_GTK3_I386_X11_EXACT_KEYBOARD_CANVAS_OK';
const send='function send(msg) { if (!closed) vm.serial_send_bytes(1, encoder.encode(msg + "\\n")); }';
const traced='function send(msg) { if (!closed) { vm.serial_send_bytes(1, encoder.encode(msg + "\\n")); if (/^(?:C [0-9]+ [0-9]+|T [a-z0-9]{1,12}|[PR] 1 [0-9]+ [0-9]+|M [0-9]+ [0-9]+|X)$/.test(msg) && globalThis.__swtTrace.length<64) globalThis.__swtTrace.push(msg); } }';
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
      'APKC_SWT_GTK_OPEN version=4919'])assert(boot.includes(x),x);
  for(const name of ['libgtk-3.so.0.2406.32','libgdk-3.so.0.2406.32','libswt-pi3-gtk-4919.so'])
    await page.waitForFunction(name=>(window.serial||'').split('\n').some(line=>line.startsWith('APKC_SWT_MAPPED_GTK ')&&line.endsWith('/'+name)),name,{timeout:20000});
  const start=await serial();
  assert(!start.includes('libgtk-x11-2.0.so'),'no GTK2 fallback');
  const targets=start.match(/APKC_SWT_DIAG TARGETS entry=(\d+),(\d+) apply=(\d+),(\d+)/);
  assert(targets,'native widget coordinates');
  const coords=targets.slice(1).map(Number), click={field:coords.slice(0,2), apply:coords.slice(2)};
  assert(coords.every((v,i)=>v>=0&&v<(i%2?480:640)));
  console.log('SWT_TARGETS',JSON.stringify(click));
  assert.equal(hooked,1);
  assert(pre.blue>10000,'fixture blue before input');
  async function location([x,y]){
    await canvas.scrollIntoViewIfNeeded();
    const rect=await canvas.boundingBox();assert(rect);
    return [rect.x+(x+0.5)*rect.width/640,rect.y+(y+0.5)*rect.height/480];
  }
  async function ack(marker, timeout=42000) {
    await page.waitForFunction(marker=>(window.serial||'').includes(marker),marker,{timeout});
  }
  await page.mouse.click(...await location(click.field));
  await ack('APKC_SWT_ROBOT_ACK C '+click.field.join(' ')+' @'+click.field.join(','));
  await ack('APKC_SWT_DIAG POINTER_DOWN widget=Text xy='+click.field.join(','));
  await newFrameAfter(pre.frames,14000);
  const postFocus=await capture('01-post-focus');
  await canvas.focus();
  for(const k of ['a','p','k','c'])await page.keyboard.press(k);
  await ack('APKC_SWT_DIAG MODIFY length=4 prefix=true exact=true');
  await newFrameAfter(postFocus.frames,14000);
  const postKeys=await capture('02-post-keys');
  await page.mouse.click(...await location(click.apply));
  await ack('APKC_SWT_ROBOT_ACK C '+click.apply.join(' ')+' @'+click.apply.join(','));
  await ack('APKC_SWT_DIAG POINTER_DOWN widget=Button xy='+click.apply.join(','));
  await ack('APKC_SWT_DIAG APPLY_SELECTION exact=true');
  await newFrameAfter(postKeys.frames,14000);
  let post=await capture('03-first-post-click-frame');
  for(let i=1;i<=4&&post.green<18900;i++){
    const prev=post.frames; await refresh.click(); await newFrameAfter(prev,16000);
    post=await capture('04-refreshed-'+i);
  }
  const log=await serial(), diagnostics=log.split('\n').filter(x=>/^APKC_SWT_/.test(x));
  console.log('SWT_GUEST',JSON.stringify(diagnostics));
  assert.deepEqual([errors,forbidden],[[],[]]);
  assert.deepEqual(post.trace,['C '+click.field.join(' '),'T apkc','C '+click.apply.join(' ')]);
  assert(!log.includes('libgtk-x11-2.0.so'),'no GTK2 fallback in final markers');
  assert.equal(pre.blue,18900);
  assert.equal(post.blue,0);
  assert.equal(post.green,18900);
  console.log(tag,pin);
 }catch(e){
  if(page){
    await page.locator('#openjdk:visible').screenshot({path:path.join(dir,'99-failure.png'),timeout:2500}).catch(()=>{});
    console.error('SWT_STATUS',e.message,await page.locator('#status').innerText().catch(()=>''),(await page.evaluate(()=>window.serial||'').catch(()=>'')).split('\n').filter(x=>/^APKC_/.test(x)));
  }
  throw e;
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
