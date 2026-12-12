'use strict';
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require('playwright');
const [work,server,jar,mode]=process.argv.slice(2);
assert(['positive','original','raw-original'].includes(mode));
const sha=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
if(mode!=='positive')assert.equal(sha,'caa8f522db7e7304d48eeca28ef3948ac04c9d89d64db2e4ae4bc56e041b676c');
const serverProcess=spawn('python3',[server,path.join(work,'dist'),'--port','0'],{stdio:['ignore','pipe','inherit']});
(async()=>{
 const base=await new Promise((resolve,reject)=>{
   serverProcess.stdout.once('data',d=>resolve(d.toString().trim()));
   serverProcess.once('error',reject);
   serverProcess.once('exit',c=>reject(new Error('Server exited with '+c)));
 });
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:1100,height:900}}), denied=[],errors=[],sockets=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('websocket',w=>sockets.push(w.url()));
 await page.route('**/*',r=>{
   const req=r.request();
   if(new URL(req.url()).origin===new URL(base).origin&&req.method()==='GET'&&req.postData()===null)return r.continue();
   denied.push(req.url());return r.abort();
 });
 let report;
 try{
  await page.goto(new URL('java-desktop/',base).href);
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).click();
  report=setInterval(async()=>{try{console.log('STATE',await page.evaluate(()=>[window.frames,document.querySelector('#status')?.textContent]));}catch{}},12000);
  await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
  const serial=await page.evaluate(()=>window.serial);
  for (const mark of ['NIC_FREE','CD_READ_ONLY','UID_CAPS_GUARD_OK','SHA256 '+sha])
   assert(serial.includes('APKC_LOCAL_JAR_'+mark),mark);
  const contrast=()=>page.evaluate(()=>{
    const ctx=document.getElementById('openjdk').getContext('2d');
    const pixel=(x,y)=>Array.from(ctx.getImageData(x,y,1,1).data.slice(0,3));
    const sample=new Set();
    for(let x=170;x<480;x+=17)for(let y=100;y<350;y+=17)sample.add(pixel(x,y).join(','));
    return {early:pixel(80,90),late:pixel(350,90),colors:sample.size};
  });
  const raw=async command=>page.evaluate(c=>{
   window.vm.serial_send_bytes(1,new TextEncoder().encode(c+'\n'));
  },command);
  const refresh=async()=>{
    const prev=await page.evaluate(()=>window.frames);
    await page.getByRole('button',{name:'Actualizar pantalla'}).click();
    await page.waitForFunction(n=>window.frames>n,prev,{timeout:45_000});
  };
  const save=async stage=>{
    const shot=await page.evaluate(()=>document.getElementById('openjdk').toDataURL('image/png').split(',')[1]);
    fs.writeFileSync(path.join(work,mode+'-'+stage+'.png'),Buffer.from(shot,'base64'));
  };
  let before;
  for(let i=0;i<4;i++) {
    await refresh();before=await contrast();console.log('BEFORE',before);
    if(mode==='positive'&&before.early.join(',')==='18,180,109'&&before.late.join(',')!=='28,115,228') break;
  }
  if(mode==='positive'){
    assert.deepEqual(before.early,[18,180,109]);
    assert.notDeepEqual(before.late,[28,115,228]);
  } else assert(before.colors<=2,'original positive at baseline, no nudge needed in this run');
  await save('before');
  await raw('N');
  await page.waitForFunction(()=>window.serial.includes('APKC_LAYOUT_CHANGED_BY_ONE_PIXEL'),null,{timeout:70_000});
  if(mode==='positive') {
    for(let i=0;i<8;i++) {
      await refresh();
      const after=await contrast();console.log('AFTER',after);
      if(after.late.join(',')==='28,115,228')break;
    }
    const after=await contrast();
    assert.deepEqual(after.early,[18,180,109]);
    assert.deepEqual(after.late,[28,115,228]);
    await save('after');
    await page.getByRole('button',{name:'Cerrar sesión'}).click();
    await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled,null,{timeout:30_000});
    console.log('APKC_AUTHORED_AFTER_SHOW_PANEL_RESIZE_PIXELS_OK',JSON.stringify({before,after}));
  } else if (mode==='raw-original') {
    const sampled=await page.waitForFunction(()=>{
      const samples=[...window.serial.matchAll(/APKC_LAYOUT_RAW_PIXEL_COLORS ([0-9]+)/g)].map(m=>Number(m[1]));
      return samples.some(n=>n>40)||samples.length>=4 ? samples : false;
    },null,{timeout:90_000});
    const samples=await sampled.jsonValue();
    console.log('APKC_SIMPLE_SHOOTER_ORIGINAL_PRE_PNG_GUEST_PIXELS',JSON.stringify(samples));
    await page.getByRole('button',{name:'Cerrar sesión'}).click();
    await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled,null,{timeout:30_000});
  } else {
    const cap=await page.waitForFunction(()=>{
      const match=window.serial.match(/APKC_LAYOUT_DIAGNOSTIC_SCREENSHOT_CAP ([0-9]+)/);
      if(match)return Number(match[1]);
      const ctx=document.getElementById('openjdk').getContext('2d');
      const colors=new Set();
      for(let x=170;x<480;x+=17)for(let y=100;y<350;y+=17)colors.add(ctx.getImageData(x,y,1,1).data.join(','));
      return colors.size>40?'image':false;
    },null,{timeout:120_000});
    const v=await cap.jsonValue();
    if(v==='image') { await save('after'); console.log('APKC_SIMPLE_SHOOTER_ORIGINAL_VISIBLE_AFTER_CONFIGURE'); }
    else {
      assert(v>140000);
      console.log('APKC_SIMPLE_SHOOTER_ORIGINAL_CONFIGURED_HITS_SCREENSHOT_CAP',v);
    }
  }
  assert.deepEqual([denied,errors,sockets],[[],[],[]]);
 }catch(e){console.error(await page.evaluate(()=>[window.frames,window.serial?.slice(-6000)]));throw e;}
 finally{clearInterval(report);await page.close();await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>serverProcess.kill());
