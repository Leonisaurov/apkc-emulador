// Local real Java/X11 proof: the indicator and button are beyond 800x600.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const fs=require('node:fs'),crypto=require('node:crypto');
const [origin,jar]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:[0-9]+$/.test(origin)&&jar);
const digest=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const blocked=[],errors=[];
 page.on('pageerror',e=>errors.push(String(e)));
 page.on('websocket',w=>blocked.push(w.url()));
 await page.route('**/*',r=>r.request().url().startsWith(origin+'/java-desktop/')&&r.request().method()==='GET'&&r.request().postData()===null
  ?r.continue():(blocked.push(r.request().url()),r.abort()));
 try{
  await page.goto(origin+'/java-desktop/');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.locator('#wide-desktop').check();
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  const canvas=page.getByLabel('Pantalla de OpenJDK');
  await canvas.waitFor({timeout:330000});
  const snapshot=()=>page.evaluate(()=>window.serial||"");
  const transcript=await snapshot();
  for(const exact of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
    'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+digest,'APKC_LOCAL_JAR_SCREEN_1024_768_V1',
    'APKC_LOCAL_JAR_CLICK_RECEIPT_V1'])assert(transcript.includes(exact),exact);
  const pixel=expected=>page.waitForFunction(([r,g,b])=>{
    const c=document.querySelector('#openjdk');
    const pixel=c?.getContext('2d').getImageData(927,725,1,1).data;
    return c.width===1024&&c.height===768&&pixel[0]===r&&pixel[1]===g&&pixel[2]===b&&pixel[3]===255;
  },expected,{timeout:90000});
  await pixel([38,73,186]);
  await canvas.scrollIntoViewIfNeeded();
  await page.evaluate(()=>{
    window.pointerCommands=[];
    const send=window.vm.serial_send_bytes.bind(window.vm);
    window.vm.serial_send_bytes=(port,bytes)=>{
      const msg=new TextDecoder().decode(bytes).trim();
      if(port===1&&/^C2 /.test(msg))window.pointerCommands.push(msg);
      send(port,bytes);
    };
  });
  const bounds=await canvas.boundingBox();assert(bounds.width<=425);
  await page.touchscreen.tap(bounds.x+920.5*bounds.width/1024,bounds.y+682.5*bounds.height/768);
  assert.deepEqual(await page.evaluate(()=>window.pointerCommands),['C2 1 920 682']);
  await pixel([42,165,76]);
  assert.deepEqual(await page.evaluate(()=>window.pointerCommands),['C2 1 920 682']);
  assert.deepEqual([blocked,errors],[[],[]]);
  console.log('APKC_X11_1024_TOUCH_REAL_BOTTOM_RIGHT_JAVA_COLOR_CHANGE_OK');
 }catch(error){
  console.error(await page.evaluate(()=>({state:document.querySelector('#status')?.textContent,serial:(window.serial||'').slice(-2300)})));
  throw error;
 } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
