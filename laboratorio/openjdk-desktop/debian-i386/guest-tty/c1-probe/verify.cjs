'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const {createHash} = require('node:crypto');
const {chromium} = require('playwright');
const [origin, guestDisk, diskPin, jar, modeFlag] = process.argv.slice(2);
const prepared = modeFlag === '--prepared';
assert(modeFlag === undefined || prepared);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert(/^[a-f0-9]{64}$/.test(diskPin));
async function hash(file) {
 const sum=createHash('sha256');
 for await(const chunk of fs.createReadStream(file))sum.update(chunk);
 return sum.digest('hex');
}
(async()=>{
 assert.equal(await hash(guestDisk),diskPin);
 const jarPin=await hash(jar);
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const violations=[];
 page.on('pageerror', e=>violations.push(e.message));
 page.on('websocket', s=>violations.push(s.url()));
 await page.route('**/*',r=>{
   const q=r.request();
   if(q.url().startsWith(origin+'/java-desktop/')&&q.method()==='GET'&&q.postData()===null)return r.continue();
   violations.push(q.url());return r.abort();
 });
 // Prepared deployments supply the token only through the real UI. The
 // older disposable-disk test explicitly supplies its token and nothing else.
 await page.addInitScript(prepared=>{
   let klass;
   window.c1Probe={boot:'',pty:'',line:'',boots:0};
   Object.defineProperty(window,'V86',{configurable:true,get:()=>klass,set(original){
     klass=new Proxy(original,{construct(target,args,newTarget){
       const mode=args[0];
       if(window.c1Probe.boots++!==0||mode.net_device?.type!=='none'||mode.filesystem||
           !mode.uart2||!mode.cmdline.split(' ').includes('apkc.mixed=1')||
           mode.cmdline.split(' ').filter(p=>p.startsWith('apkc.mixed-c1=')).join(' ')!==(prepared?'apkc.mixed-c1=1':''))throw new Error('unexpected VM options');
       const vm=Reflect.construct(target,prepared?args:[{...mode,cmdline:mode.cmdline+' apkc.mixed-c1=1'}],newTarget);
       vm.add_listener('serial0-output-byte',b=>{
         if(window.c1Probe.boot.length<22000)window.c1Probe.boot+=String.fromCharCode(b);
       });
       vm.add_listener('serial2-output-byte',b=>{
         const t=window.c1Probe;
         if(b!==10){if(t.line.length<8192)t.line+=String.fromCharCode(b);return;}
         if(t.line.startsWith('APKC_TTY_DATA ')&&t.pty.length<16384)t.pty+=atob(t.line.slice(14).trim());
         t.line='';
       });
       return vm;
     }});
   }});
 },prepared);
 const dump=()=>page.evaluate(()=>window.c1Probe);
 const submit=async word=>{
   if(!await page.locator("#terminal-manual-text").evaluate(e=>e.open))
     await page.locator("#terminal-manual-text > summary").tap();
   await page.locator('#terminal-text').fill(word);
   await page.locator('#terminal-send').tap();
   await page.locator('#terminal-enter').tap();
 };
 let report;
 try{
   await page.goto(origin+'/java-desktop/');
   await page.waitForFunction(()=>document.querySelector('#executable-mode').value==='mixed');
   await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
   if(prepared){
     const toggle=page.locator('#mixed-c1');
     await toggle.waitFor({state:'visible'});
     assert(!(await toggle.isChecked()));
     await toggle.tap();
     assert(await toggle.isChecked());
   }
   await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
   report=setInterval(async()=>{try{const t=await dump();console.log('APKC_C1_PROBE_STAGE',t.boot.slice(-440),t.pty.slice(-500));}catch{}},22000);
   await page.waitForFunction(()=>/APKC_MIXED_C1_GUEST_BEFORE \d+/.test(window.c1Probe.pty),undefined,{timeout:240000});
   const before=await dump();
   for(const mark of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK',
       'APKC_LOCAL_JAR_SHA256 '+jarPin,'APKC_LOCAL_JAR_STARTED_AS_UID_1000','APKC_LOCAL_MIXED_C1_PROFILE_V1'])
     assert(before.boot.includes(mark),mark);
   assert(before.pty.includes('APKC_OPTIONAL_C1_FIXED_VM_OPTIONS_PTY_OK'));
   const pid=before.pty.match(/APKC_MIXED_C1_GUEST_BEFORE (\d+)/)[1];
   console.log('APKC_C1_PROBE_GUEST_ARGS_AND_PTY_READY',pid);
   await page.locator('#guest-terminal').waitFor({state:'visible'});
   await submit('abrir');
   await page.waitForFunction(()=>{
     const c=document.querySelector('#openjdk');
     if(c.hidden)return false;
     return String(c.getContext('2d').getImageData(150,130,1,1).data)==='42,177,122,255';
   },undefined,{timeout:150000});
   await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
   assert(await page.locator('#openjdk').isHidden());
   await submit('cerrar');
   await page.waitForFunction(()=>window.vm===null,undefined,{timeout:60000});
   const after=await dump();
   assert(after.pty.includes('APKC_MIXED_C1_GUEST_AFTER '+pid));
   assert.equal(after.boots,1);
   assert.match(await page.locator('#status').innerText(),/Código: 0\./);
   assert.deepEqual(violations,[]);
   console.log(prepared?'APKC_C1_PREPARED_UI_FIXED_FLAGS_ONE_PID_PTY_X11_AND_EXIT_OK':'APKC_C1_PROBE_V86_FIXED_FLAGS_ONE_PID_PTY_X11_AND_EXIT_OK',pid,diskPin,jarPin);
 }catch(e){console.error(await dump().catch(()=>null),violations);throw e;}
 finally{clearInterval(report);await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
