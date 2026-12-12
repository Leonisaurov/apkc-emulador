const {chromium}=require('playwright'),assert=require('node:assert/strict');
const fs=require('node:fs'),crypto=require('node:crypto');
const {spawn,execFileSync}=require('node:child_process');
const [dir,server,kind='keyboard',variant='baseline']=process.argv.slice(2);
const jar=kind==='rune'?'rune-1.0.5.jar':'keyboard.jar';
const digest=crypto.createHash('sha256').update(fs.readFileSync(dir+'/'+jar)).digest('hex');
if(kind==='rune') assert.equal(digest,'cb68e4d0e8cf8b3a8ab158720688788a994324319e46a708c91501236033c6f0');
const srv=spawn('python3',[server,dir+'/dist','--port','0'],{stdio:['ignore','pipe','inherit']});
(async()=>{
 const base=await new Promise((r,j)=>{srv.stdout.once('data',x=>r(x.toString().trim()));srv.once('error',j);});
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:1100,height:900}}), denied=[],errors=[],sockets=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('websocket',s=>sockets.push(s.url()));
 await page.route('**/*',r=>{
   const q=r.request();if(q.url().startsWith(base)&&q.method()==='GET'&&q.postData()===null)return r.continue();
   denied.push(q.url());return r.abort();
 });
 let report;
 try{
  await page.goto(new URL('java-desktop/',base).href);
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(dir+'/'+jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).click();
  report=setInterval(async()=>{
   try{console.log('GUEST_STATUS',await page.evaluate(()=>[window.frames,document.querySelector('#status')?.textContent,window.serial?.slice(-500)]));}catch{}
  },12000);
  await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
  const serial=await page.evaluate(()=>window.serial);
  for(const m of ['NIC_FREE','CD_READ_ONLY','UID_CAPS_GUARD_OK','SHA256 '+digest])assert(serial.includes('APKC_LOCAL_JAR_'+m),m);
  await page.evaluate(()=>{
   const vm=window.vm, send=vm.serial_send_bytes.bind(vm);
   window.sentText=[];
   vm.serial_send_bytes=(uart,raw)=>{
    const line=new TextDecoder().decode(raw);
    if(uart===1 && line.startsWith('T '))window.sentText.push(line.trim());
    return send(uart,raw);
   };
  });
  const cv=page.getByLabel('Pantalla de OpenJDK');
  await cv.click({position:kind==='rune'?{x:35,y:54}:{x:46,y:45}});
  await page.getByLabel('Escribir en la ventana',{exact:true}).fill('apkcproof');
  await page.getByRole('button',{name:'Enviar',exact:true}).click();
  assert.deepEqual(await page.evaluate(()=>window.sentText),['T apkcproof']);
  let exact=false;
  for(let i=0;i<10;i++){
   const old=await page.evaluate(()=>window.frames);
   await page.getByRole('button',{name:'Actualizar pantalla'}).click();
   await page.waitForFunction(old=>window.frames>old,old,{timeout:45000});
   const file=dir+'/'+kind+'-'+variant+'-'+i+'.png';
   await cv.screenshot({path:file});
   const ocr=execFileSync('tesseract',[file,'stdout','--psm','11'],{stdio:['ignore','pipe','ignore']}).toString();
   const green=await page.evaluate(()=>Array.from(document.querySelector('#openjdk').getContext('2d').getImageData(400,170,1,1).data));
   console.log('GUEST_KEYS', JSON.stringify({ocr,green,i}));
   exact=kind==='rune'?ocr.includes('apkcproof'):green[0]===0&&green[1]===255&&green[2]===0;
   if(exact || /a{16}/i.test(ocr))break;
  }
  assert.deepEqual([denied,errors,sockets],[[],[],[]]);
  assert(exact,'exact text, press/typed/release not verified');
  console.log('APKC_SINGLE_T_EXACT_GUEST_KEYS_OK',kind,variant);
 }catch(e){console.error(await page.evaluate(()=>[window.frames,window.serial?.slice(-4500),document.querySelector('#status')?.textContent]));throw e;}
 finally{clearInterval(report);await page.close();await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>srv.kill());
