'use strict';
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require('playwright');
const [work,server,bin]=process.argv.slice(2);
const builtin=process.env.APKC_XCALC_BUILTIN==='1';
const knownSha='da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362';
const data=builtin ? null : fs.readFileSync(bin);
const sha=builtin ? knownSha : crypto.createHash('sha256').update(data).digest('hex');
assert.equal(sha,knownSha);
const external=process.env.APKC_XCALC_URL;
const svr=external ? null : spawn('python3',[server,path.join(work,'dist'),'--port','0'],{stdio:['ignore','pipe','inherit']});
(async()=>{
 const base=external || await new Promise((r,j)=>{svr.stdout.once('data',d=>r(d.toString().trim()));svr.once('error',j);svr.once('exit',c=>j(Error('server exited '+c)));});
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:1100,height:900}}),denied=[],errors=[],ws=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('websocket',w=>ws.push(w.url()));
 await page.route('**/*',route=>{
  const req=route.request();
  if(new URL(req.url()).origin===new URL(base).origin&&req.method()==='GET'&&req.postData()===null)return route.continue();
  denied.push(req.url());return route.abort();
 });
 let t;
 try{
  assert.match(base,/^http:\/\/127\.0\.0\.1:[0-9]+\//);
  await page.goto(new URL('/java-desktop/',base).href);
  await page.waitForFunction(() => {
    const option = document.querySelector('#executable-mode option[value="elf"]');
    return !option.hidden && !option.disabled && option.textContent === "X11 i386 · XCalc (Debian)";
  });
  if (builtin) {
   assert.equal(await page.locator('#jar-file').evaluate(input=>input.files.length),0);
   await page.getByRole('button',{name:'Abrir XCalc',exact:true}).click();
  } else {
  await page.getByLabel('Formato').selectOption('elf');
  const chooser=page.getByLabel('ELF local');
  const launch=page.getByRole('button',{name:'Abrir ELF'});
  const changed=Buffer.from(data); changed[changed.length-1]^=1;
  await chooser.setInputFiles({name:'xcalc.elf',mimeType:'application/x-elf',buffer:changed});
  await launch.click();
  await page.getByRole('status').getByText(/no coincide con el binario aprobado/).waitFor({timeout:10000});
  assert.equal(await page.evaluate(()=>Boolean(window.vm)),false);
  console.log('XCALC_CHANGED_BYTE_REJECTED_BEFORE_VM');
  await chooser.setInputFiles({name:'xcalc.elf',mimeType:'application/x-elf',buffer:data});
  await launch.click();
  }
  t=setInterval(async()=>{try{console.log('XCALC_STATE',await page.evaluate(()=>[window.frames,document.querySelector('#status')?.textContent]));}catch{}},12000);
  await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
  const serial=await page.evaluate(()=>window.serial);
  for(const m of ['APKC_LOCAL_JAR_NIC_FREE',
   builtin ? 'APKC_LOCAL_XCALC_BUILTIN_VERIFIED' : 'APKC_LOCAL_JAR_CD_READ_ONLY', 'APKC_LOCAL_ELF_SHA256 '+sha,
   'APKC_LOCAL_ELF_ADMITTED_PINNED_COPY','APKC_LOCAL_ELF_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_WINDOW_MAPPED'])
    assert(serial.includes(m),m);
  if (builtin) assert(!serial.includes('APKC_LOCAL_JAR_CD_READ_ONLY'));
  const canvas=page.getByLabel('Pantalla de OpenJDK');
  console.log('APKC_XCALC_ORIGINAL_X11_UID_READONLY_READY',sha);
  for(let i=0;i<35;i++){
    const n=path.join(work,'cmd-'+i);
    for(let j=0;!fs.existsSync(n);j++){
     if(j>=1800)throw Error('waiting for bounded input');
     await new Promise(r=>setTimeout(r,300));
    }
    const [kind,x,y]=fs.readFileSync(n,'utf8').trim().split(' ');
    if(kind==='close')break;
    if(kind==='click')await canvas.click({position:{x:Number(x),y:Number(y)}});
    else assert.equal(kind,'screen');
    const prev=await page.evaluate(()=>window.frames);
    await page.getByRole('button',{name:'Actualizar pantalla'}).click();
    await page.waitForFunction(prev=>window.frames>prev,prev,{timeout:45_000});
    const shot=await page.evaluate(()=>document.getElementById('openjdk').toDataURL('image/png').split(',')[1]);
    fs.writeFileSync(path.join(work,'xcalc-'+i+'.png'),Buffer.from(shot,'base64'));
    console.log('XCALC_CAPTURE',i,kind,x,y);
  }
  await page.getByRole('button',{name:'Cerrar sesión'}).click();
  await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled,null,{timeout:30_000});
  assert.deepEqual([denied,errors,ws],[[],[],[]]);
  console.log('XCALC_GUEST_CLOSED');
 }catch(e){console.error(await page.evaluate(()=>[window.frames,window.serial?.slice(-6000)]));throw e;}
 finally{clearInterval(t);await page.close();await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>svr?.kill());
