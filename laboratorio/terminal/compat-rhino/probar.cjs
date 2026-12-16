'use strict';
const assert=require('node:assert/strict'), {chromium}=require('playwright'), fs=require('node:fs'),crypto=require('node:crypto');
const [origin,jar]=process.argv.slice(2),sha='73b8d6bbbd1a6a3a87ea0eea301996deac83f8d40b404518a10afd4d320b5b31';
const digest=()=>crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(digest(),sha);
assert.match(origin,/^http:\/\/127\.0\.0\.1:\d+$/);
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 await page.addInitScript(()=>{
   let current; window.proof={boots:0,keys:[],wire:[],text:'',exit:null};
   Object.defineProperty(window,'vm',{configurable:true,get:()=>current,set(vm){
     current=vm;if(!vm?.serial_send_bytes)return; window.proof.boots++;
     const send=vm.serial_send_bytes;
     vm.serial_send_bytes=function(port,bytes){if(port===2)proof.keys.push(Array.from(bytes));return send.call(this,port,bytes);};
     const decoder=new TextDecoder();
     let row='';
     vm.add_listener('serial2-output-byte',byte=>{
       if(byte!==10){if(byte!==13 && row.length<65536)row+=String.fromCharCode(byte);return;}
       const packet=row; row=''; proof.wire.push(packet);
       if(packet.startsWith('APKC_TTY_DATA ')){
         const data=Uint8Array.from(atob(packet.slice(14)),c=>c.charCodeAt(0));
         proof.text+=decoder.decode(data,{stream:true});
       }else if(packet.startsWith('APKC_TTY_EXIT ')){
         proof.text+=decoder.decode();
         proof.exit=Number(packet.slice(14));
       }
     });
   }});
 });
 const errors=[],blocked=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('websocket',s=>blocked.push(s.url()));
 await page.route('**/*',r=>{let q=r.request(); if(q.method()==='GET'&&q.postData()===null&&q.url().startsWith(origin+'/java-desktop/'))return r.continue();blocked.push(q.url());return r.abort();});
 const info=()=>page.evaluate(()=>({status:document.querySelector('#status')?.textContent,serial:(window.serial||'').slice(-3000),tty:proof.text.slice(-2100),wire:proof.wire.slice(-8)}));
 const progress=setInterval(()=>info().then(console.log).catch(()=>{}),12000);
 try{
  await page.goto(origin+'/java-desktop/');
  await page.waitForFunction(()=>document.querySelector('#executable-mode')?.value==='mixed' && document.querySelector('#status')?.textContent.includes('hasta 2 MiB'));
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await page.waitForFunction(()=>proof.text.includes('js> '),null,{timeout:90000});
  const {serial}=await info();
  for(let marker of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_MIXED_X11_V1','APKC_LOCAL_JAR_INTAKE_V2','APKC_LOCAL_JAR_CONTROLLING_TTY_READY'])assert(serial.includes(marker),marker);
  assert(await page.locator('#openjdk').isHidden());
  await page.getByRole('button',{name:'Abrir teclado de la terminal',exact:true}).tap();
  async function line(s){
   assert.equal(await page.evaluate(()=>document.activeElement.matches('.apkc-terminal-ime')),true);
   await page.keyboard.insertText(s);await page.keyboard.press('Enter');
  }
  async function visible(output){
   await page.waitForFunction(output=>Array.from(document.querySelectorAll('#guest-terminal .apkc-terminal-row')).some(row=>row.textContent.trim()===output),output,{timeout:13000});
  }
  await line('var x = [3,7,11].reduce(function(a,b){return a+b;},0); x');
  await visible('21');
  await line('noExiste()');
  await page.waitForFunction(()=>proof.text.includes('ReferenceError'));
  await line('JSON.stringify({resultado:x*2, pais:"México"})');
  await visible('{"resultado":42,"pais":"México"}');
  await line('quit(0)');
  await page.waitForFunction(()=>vm===null&&proof.exit===0,null,{timeout:13000});
  assert.equal(await page.evaluate(()=>proof.boots),1);
  assert(await page.locator('#openjdk').isHidden());
  assert.deepEqual([blocked,errors],[[],[]]);assert.equal(digest(),sha);
  console.log('RHINO_ORIGINAL_MODERN_MIXED_REAL_PTY_REDUCE_ERROR_RECOVERY_JSON_UTF8_EXIT_0',sha);
 }catch(e){console.error(await info().catch(()=>null),errors,blocked,e);process.exitCode=1;}
 finally{clearInterval(progress);await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
