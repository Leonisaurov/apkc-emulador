'use strict';
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require('playwright');
const [work,server,bin]=process.argv.slice(2);
const data=fs.readFileSync(bin);
assert.equal(data.length,1092176);
const sha=crypto.createHash('sha256').update(data).digest('hex');
assert.equal(sha,'6c34c98f6c5166b06f075633d063a551071c168c09581da5010e71723924f50f');
const external=process.env.APKC_IMAGEJ_URL;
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
  const url=new URL('/java-desktop/',base).href;
  const theSizes=new URL('sizes',url).href;
  const legacy=async route=>{
   const response=await route.fetch();
   const sizes=await response.json();
   assert.equal(sizes.jarIntakeVersion,2);
   delete sizes.jarIntakeVersion;
   await route.fulfill({response,json:sizes});
  };
  await page.route(theSizes,legacy);
  await page.goto(url);
  const chooser=page.getByLabel('JAR local',{exact:true});
  const launch=page.getByRole('button',{name:'Abrir JAR',exact:true});
  await chooser.setInputFiles(bin);
  await launch.click();
  await page.getByRole('status').getByText(/como máximo 1 MiB/).waitFor({timeout:15000});
  assert(!await page.evaluate(()=>Boolean(window.vm)));
  console.log('IMAGEJ_137V_LEGACY_REJECTED_BEFORE_GUEST');
  await page.unroute(theSizes,legacy);
  await page.reload();
  await page.getByRole('status').getByText(/hasta 2 MiB/).waitFor({timeout:15000});
  await chooser.setInputFiles(bin);
  await launch.click();
  t=setInterval(async()=>{try{console.log('IMAGEJ_STATE',await page.evaluate(()=>[window.frames,document.querySelector('#status')?.textContent]));}catch{}},12000);
  await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
  const serial=await page.evaluate(()=>window.serial);
  for(const m of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_SHA256 '+sha,
   'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_WINDOW_MAPPED'])
    assert(serial.includes(m),m);
  const canvas=page.getByLabel('Pantalla de OpenJDK');
  console.log('APKC_IMAGEJ_137V_LOCAL_V2_X11_READY',sha);
  for(let i=0;i<65;i++){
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
    fs.writeFileSync(path.join(work,'ij137v-'+i+'.png'),Buffer.from(shot,'base64'));
    console.log('IMAGEJ_CAPTURE',i,kind,x,y);
  }
  await page.getByRole('button',{name:'Cerrar sesión'}).click();
  await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled,null,{timeout:30_000});
  assert.deepEqual([denied,errors,ws],[[],[],[]]);
  console.log('IMAGEJ_GUEST_CLOSED');
 }catch(e){console.error(await page.evaluate(()=>[window.frames,window.serial?.slice(-6000)]));throw e;}
 finally{clearInterval(t);await page.close();await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>svr?.kill());
