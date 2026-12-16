'use strict';
const assert=require('node:assert/strict'), crypto=require('node:crypto'), fs=require('node:fs');
const {chromium}=require('playwright');
const [origin,disk,jar]=process.argv.slice(2);
const diskPin='962893b57526e5d35693f020709812b40c77e19172cc6f84a9bacea38e9e79ed';
const jarPin='4768e9e108f8dbf32e053ec6a73438d21b1b04ae0278d92f8b34378cac18d803';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,15607);
assert.equal(crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex'),jarPin);
async function hash(path){
 const h=crypto.createHash('sha256');
 for await(const part of fs.createReadStream(path))h.update(part);
 return h.digest('hex');
}
(async()=>{
 assert.equal(await hash(disk),diskPin);
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const violations=[];
 page.on('pageerror',e=>violations.push(e.message));page.on('websocket',ws=>violations.push(ws.url()));
 await page.route('**/*',r=>{
   const q=r.request();
   if(q.method()==='GET'&&q.url().startsWith(origin+'/java-desktop/')&&!q.postData())return r.continue();
   violations.push(q.url());return r.abort();
 });
 const read=()=>page.evaluate(()=>({
   frames:window.frames,
   wire:window.probe?.wire??[],
   focus:window.probe?.focus??[],
   touches:window.probe?.touches??[],
   status:document.querySelector('#status')?.textContent,
   serial:(window.serial||'').slice(-4800),
 }));
 const frames=[];
 let selected, last=-1;
 const observe=()=>page.evaluate(()=>{
   const c=document.querySelector('#openjdk');
   if(c.hidden||c.width!==1024||c.height!==768||!Number.isInteger(window.frames))return null;
   const raw=c.getContext('2d').getImageData(0,0,1024,768).data;
   let l=1024,t=768,r=-1,b=-1,count=0;
   for(let i=0;i<raw.length;i+=4){
     if(raw[i]!==34||raw[i+1]!==148||raw[i+2]!==64||raw[i+3]!==255)continue;
     const q=i/4,x=q%1024,y=Math.floor(q/1024);
     l=Math.min(l,x);r=Math.max(r,x);t=Math.min(t,y);b=Math.max(b,y);count++;
   }
   return {frame:window.frames,now:performance.now(),count,head:count===100&&r-l===9&&b-t===9?[l,t]:null};
 });
 async function next(deadline){
   while(Date.now()<deadline){
     const row=await observe();
     if(row&&row.frame>last){
       last=row.frame;frames.push(row);console.log('SNAKE_C1_FRAME',JSON.stringify(row));return row;
     }
     await page.waitForTimeout(250);
   }
   return null;
 }
 try{
   await page.goto(origin+'/java-desktop/');
   await page.waitForFunction(()=>document.querySelector('#executable-mode').value==='mixed');
   await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
   await page.locator('#wide-desktop').check();
   const c1=page.locator('#mixed-c1');
   assert(!(await c1.isChecked()));
   await c1.check();
   await page.locator('#boot-jar').tap();
   await page.waitForFunction(()=>window.vm?.add_listener);
   await page.evaluate(()=>{
     const vm=window.vm, send=vm.serial_send_bytes.bind(vm);
     const p=window.probe={wire:[],focus:[],touches:[]};
     let line='';
     vm.add_listener('serial0-output-byte',b=>{
       if(b!==10){if(line.length<1000)line+=String.fromCharCode(b);return;}
       if(line.trim()==='APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED'&&p.focus.length<8)p.focus.push(performance.now());
       line='';
     });
     vm.serial_send_bytes=(port,bytes)=>{
       if(port===1&&p.wire.length<400)p.wire.push({text:new TextDecoder().decode(bytes).trim(),now:performance.now()});
       return send(port,bytes);
     };
     document.querySelector('#guest-up').addEventListener('pointerdown',e=>{
       if(p.touches.length<8)p.touches.push({type:e.pointerType,now:performance.now()});
     });
   });
   const option=page.locator('#guest-key-focus');
   await option.waitFor({state:'visible',timeout:240_000});
   await option.check();
   await page.locator('#guest-up').scrollIntoViewIfNeeded();
   // A prior full head at x≤750 did not leave enough observable margin.
   // Require a new frame near the left, and send one up arrow only.
   const pre=Date.now()+175_000;
   while(Date.now()<pre){
     const row=await next(pre);
     if(!row)break;
     if(row.head&&row.head[0]<=550&&row.head[1]===360){selected=row;break;}
   }
   assert(selected,'no full horizontal 10×10 head left of x=550 within the deadline');
   await page.locator('#guest-up').tap({timeout:2500});
   const diag=await read(), tap=diag.touches[0], commands=diag.wire.filter(x=>x.text==='F N up');
   assert.deepEqual(diag.touches.map(t=>t.type),['touch']);
   assert.equal(commands.length,1);
   assert(tap.now-selected.now<2000,'tactile actuation missed the displayed-frame window');
   for(const marker of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_STARTED_AS_UID_1000',
      'APKC_LOCAL_JAR_SHA256 '+jarPin,'APKC_LOCAL_JAR_MIXED_X11_V1','APKC_LOCAL_JAR_SCREEN_1024_768_V1',
      'APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_V1','APKC_LOCAL_MIXED_C1_PROFILE_V1'])
      assert(diag.serial.includes(marker),marker);
   assert(diag.serial.includes('APKC_LOCAL_JAR_LOCAL_LIBRARIES 0'));
   console.log('SNAKE_C1_ONE_TOUCH_SENT',JSON.stringify({selected,tap,command:commands[0]}));
   let confirmed;
   const post=Date.now()+185_000;
   while(Date.now()<post){
     const row=await next(post);
     if(!row)break;
     if(!row.head||row.head[1]>350)continue;
     const previous=frames.find(f=>f.frame>selected.frame&&f.frame<row.frame&&f.head&&
       f.head[0]===row.head[0]&&f.head[1]<=350&&row.head[1]<=f.head[1]-10);
     if(previous){confirmed=[previous,row];break;}
   }
   const result=await read();
   assert.equal(result.wire.filter(x=>x.text==='F N up').length,1);
   assert.equal(result.wire.filter(x=>/^C2? /.test(x.text)).length,0);
   assert.equal(result.focus.length,1,'cannot certify guest focus receipt');
   assert(result.focus[0]>=commands[0].now,'stale focus receipt');
   assert(confirmed&&confirmed.every(f=>f.now>=result.focus[0]),'no two witnessed rising full heads at the same x after receipt');
   console.log('APKC_SNAKE_DIRECT_C1_X11_TACTILE_TURN_OK',JSON.stringify({selected,tap,focus:result.focus,confirmed}),jarPin,diskPin);
   await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
   await page.getByRole('button',{name:'Cerrar sesión',exact:true}).tap();
   await page.getByText('Sesión cerrada. Puedes volver a abrir el mismo JAR.',{exact:true}).waitFor({timeout:45000});
   assert.deepEqual(violations,[]);
   console.log('CLOSED');
 }catch(e){console.error('SNAKE_C1_BOUNDED_RESULT',selected,frames,await read().catch(()=>null),violations);throw e;}
 finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
