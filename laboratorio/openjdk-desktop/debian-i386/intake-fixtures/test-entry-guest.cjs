// Real browser + NIC-free guest: the JAR starts in the PTY, not on the host.
const assert=require('node:assert/strict'), fs=require('node:fs'), crypto=require('node:crypto');
const {chromium}=require('playwright');
const [origin,jar,kind='unicode']=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert(['unicode','too-new','preview'].includes(kind));
const digest=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
const markers=['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK'];
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 try{
  const page=await browser.newPage({viewport:{width:390,height:844},isMobile:true,hasTouch:true});
  const invalid=[];
  page.on('pageerror',e=>invalid.push(e.message));
  page.on('websocket',e=>invalid.push(e.url()));
  await page.route('**/*',route=>{
   const req=route.request();
   if(req.method()==='GET'&&req.url().startsWith(origin+'/java-desktop/')&&req.postData()===null)return route.continue();
   invalid.push(req.url());return route.abort();
  });
  await page.goto(origin+'/java-desktop/');
  await page.waitForFunction(()=>document.getElementById('executable-mode').value==='mixed');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  try {
   if(kind==='unicode'){
    await page.getByText('APKC_UNICODE_JAR_MAIN_LAUNCH_OK',{exact:true}).waitFor({timeout:220000});
    await page.waitForFunction(()=>document.querySelector('#status').textContent==='La consola Java terminó. Código: 0.',null,{timeout:20000});
    assert(await page.locator('#openjdk').isHidden());
    assert(await page.locator('#guest-terminal').isVisible());
    const serial=await page.evaluate(()=>window.serial||'');
    for(const mark of [...markers,'APKC_LOCAL_JAR_SHA256 '+digest,'APKC_LOCAL_JAR_MIXED_X11_V1'])assert(serial.includes(mark),mark);
    console.log('APKC_REAL_MIXED_UNICODE_ENTRY_AND_PTY_EXIT_OK');
   }else{
    const expected=kind==='too-new'?'versión de Java más reciente':'vista previa de Java';
    await page.waitForFunction(s=>document.querySelector('#status').textContent.includes(s),expected,{timeout:220000});
    assert(await page.locator('#openjdk').isHidden()); assert(await page.locator('#guest-terminal').isHidden());
    assert(!(await page.locator('body').textContent()).includes('APKC_UNICODE_JAR_MAIN_LAUNCH_OK'));
    console.log('APKC_REAL_GUEST_REJECTION_WITHOUT_ENTRYPOINT_OK',kind);
   }
   assert.deepEqual(invalid,[]);
  }catch(e){
   console.error(await page.evaluate(()=>({status:document.querySelector('#status')?.textContent,
    serial:(window.serial||'').split('\n').filter(l=>l.startsWith('APKC_')).slice(-24)})),invalid);
   throw e;
  }
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
