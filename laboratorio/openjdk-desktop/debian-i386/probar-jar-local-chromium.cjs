const crypto=require('node:crypto');
const fs=require('node:fs'),http=require('node:http'),path=require('node:path'),assert=require('node:assert/strict');
// Local test server only. It serves fixed artifact paths and accepts only GET.
const [pinned, kernel, initrd, disk] = process.argv.slice(2);
assert(pinned && kernel && initrd && disk,
  "usage: probar-canvas-en-chromium.cjs pinned-inputs tinycore-vmlinuz boot.gz desktop.ext2");
const marker='SWING_FRAME_PNG';
const mem=512, wait=225000;
const files = new Map([
  ['/libv86.js', path.join(pinned,'libv86.js')],
  ['/v86.wasm', path.join(pinned,'v86.wasm')],
  ['/seabios.bin', path.join(pinned,'seabios.bin')],
  ['/vgabios.bin', path.join(pinned,'vgabios.bin')],
  ['/guest-kernel', kernel], ['/guest-initrd', initrd], ['/guest-disk', disk],
]);
const size=q=>fs.statSync(files.get(q)).size;
const assets=__dirname;
const readAsset=name=>path.join(assets,name);
for(const name of ['desktop-session.js','desktop-panel.js','local-jar-view.js','local-jar-iso.js','local-jar.css']){
  files.set('/'+name,readAsset(name));
}
const [painter, gauge, invalid] = process.argv.slice(6);
const serveOnly=process.env.APKC_SERVE_ONLY==="1";
if(!serveOnly)assert(painter&&gauge&&invalid,"expected two independent fixture JARs and an invalid ZIP/JAR");
let ranges=0, diskBytes=0; const methods=new Set(); const pageHTML=fs.readFileSync(readAsset('local-jar-view.html'));
const srv=http.createServer((q,r)=>{methods.add(q.method+' '+q.url); if(q.method!=='GET')return r.writeHead(405).end();
if(q.url==='/')return r.writeHead(200,{'Content-Type':'text/html'}).end(pageHTML);
if(q.url==='/sizes')return r.writeHead(200,{'Content-Type':'application/json'}).end(JSON.stringify({
 kernel:size('/guest-kernel'), boot:size('/guest-initrd'), disk:size('/guest-disk'),
}));
const f=files.get(q.url);if(!f)return r.writeHead(404).end();
if(q.url==='/guest-disk'){
 const match=/^bytes=(\d+)-(\d+)$/.exec(q.headers.range || '');
 const total=size(q.url);
 if(!match)return r.writeHead(416).end();
 const [start,end]=match.slice(1).map(Number);
 if(!Number.isSafeInteger(start)||!Number.isSafeInteger(end)||start<0||start>end||end>=total||end-start+1>1024*1024)return r.writeHead(416).end();
 r.writeHead(206,{'Content-Type':'application/octet-stream','Accept-Ranges':'bytes','Content-Range':`bytes ${start}-${end}/${total}`,'Content-Length':end-start+1});
 ranges++; diskBytes+=end-start+1;
 return fs.createReadStream(f,{start,end}).pipe(r);
}
r.writeHead(200,{'Content-Type':q.url.endsWith('css')?'text/css':q.url.endsWith('wasm')?'application/wasm':q.url.endsWith('js')?'application/javascript':'application/octet-stream','Content-Length':size(q.url)});
fs.createReadStream(f).pipe(r);});
(async()=>{await new Promise(r=>srv.listen(0,'127.0.0.1',r));const url='http://127.0.0.1:'+srv.address().port;
if(serveOnly){
  console.log('APKC_LOCAL_JAR_URL',url);
  await new Promise(resolve=>process.once("SIGINT",resolve));
  return;
}
const {chromium}=require('playwright');
const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
try {
for (const sample of [
  {file:painter, at:[300,250], initial:[21,71,181,255], click:[280,70], changed:[71,181,21,255]},
  {file:gauge, at:[300,235], initial:[182,72,22,255], click:[450,344], changed:[22,182,72,255]},
  {file:invalid},
]) {
  const page=await browser.newPage({viewport:{width:1100,height:900}});const errors=[],blocked=[],ws=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.on('websocket',w=>ws.push(w.url()));
  await page.route('**/*',r=>{
    const q=r.request();
    if(q.url().startsWith(url+'/') && q.method()==='GET' && q.postData()===null)return r.continue();
    blocked.push(q.method()+' '+q.url());return r.abort();
  });
  await page.goto(url);
  await page.getByLabel("JAR local").setInputFiles(sample.file);
  await page.getByRole("button",{name:"Abrir JAR"}).click();
  const report=setInterval(async()=>{
    try { console.log('PROGRESS',path.basename(sample.file),ranges,diskBytes,(await page.evaluate(()=>window.serial||"")).slice(-400).trim()); } catch {}
  },15000);
  try{
    await page.waitForFunction(()=>/APKC_LOCAL_JAR_(?:STARTED_AS_UID_1000|REJECTED|NETWORK_REJECTED|DISK_REJECTED)/
      .test(window.serial??''),undefined,{timeout:230000});
    const transcript=await page.evaluate(()=>window.serial);
    assert(transcript.includes('APKC_LOCAL_JAR_NIC_FREE') && transcript.includes('APKC_LOCAL_JAR_CD_READ_ONLY'));
    const expectedHash = crypto.createHash("sha256").update(fs.readFileSync(sample.file)).digest("hex");
    assert(transcript.includes('APKC_LOCAL_JAR_SHA256 '+expectedHash));
    if (!sample.at) {
      assert(transcript.includes('APKC_LOCAL_JAR_REJECTED'));
      assert(!transcript.includes('STARTED_AS_UID'));
      await page.getByText("El entorno aislado rechazó el archivo.").waitFor();
      assert(!(await page.locator('#openjdk').isVisible()));
      console.log('APKC_BROWSER_USER_JAR_REJECTED_BEFORE_EXECUTION_OK');
    } else {
      assert(transcript.includes('APKC_LOCAL_JAR_VALIDATED') && transcript.includes('APKC_LOCAL_JAR_STARTED_AS_UID_1000'));
      const canvas=page.locator('#openjdk');
      await canvas.waitFor({timeout:120000});
      const pixel=(at, expected)=>page.waitForFunction(([p,c])=>{
        const el=document.getElementById('openjdk');
        const current=el?.getContext('2d').getImageData(p[0],p[1],1,1).data;
        return Array.from(current??[]).every((x,i)=>x===c[i]) && current?.length===4;
      },[at,expected],{timeout:6000});
      for(let i=0;;i++){
        try { await pixel(sample.at,sample.initial); break; } catch(e) {
          if(i>=9)throw e;
          await page.getByRole('button',{name:'Actualizar pantalla'}).click();
        }
      }
      await canvas.click({position:{x:sample.click[0],y:sample.click[1]}});
      await pixel(sample.at,sample.changed);
      console.log('APKC_BROWSER_USER_JAR_GUI_ROUND_TRIP_OK',path.basename(sample.file),sample.initial,sample.changed);
    }
    assert.deepEqual(errors,[]);
    assert.deepEqual(blocked,[]);
    assert.deepEqual(ws,[]);
  } catch(error) {
    console.error(await page.evaluate(()=>({transcript:window.serial,frames:window.frames,status:document.querySelector("#status").textContent})));
    if(await page.locator('#openjdk').isVisible()){
      await page.locator('#openjdk').screenshot({path:path.join(path.dirname(disk),'failed-'+path.basename(sample.file)+'.png')});
    }
    throw error;
  }
  finally {clearInterval(report);await page.close();}
}
console.log('APKC_BROWSER_TWO_JARS_NO_HOST_UPLOAD_OK',[...methods].join(';'),ranges,diskBytes);
} finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>srv.close());
