'use strict';
// One local, offline-in-guest browser run of the fixed D8 package; no server upload or optical media.
const assert=require('node:assert/strict');
const crypto=require('node:crypto'), fs=require('node:fs'), http=require('node:http'), path=require('node:path');
const {chromium}=require('playwright');
const [pinned,kernel,stage]=process.argv.slice(2);
assert(pinned&&kernel&&stage,'Usage: node verify.cjs PINNED_V86 KERNEL STAGED_D8_DIRECTORY');
const d8='59753e70a74f918389cc87f1b7d66b5c0862932559167425708ded159e3de439';
const disk=path.join(stage,'desktop.ext2'),boot=path.join(stage,'boot.gz');
const [expected,pinnedD8]=fs.readFileSync(path.join(stage,'d8-proof.sha256'),'ascii').trim().split('\n');
assert.match(expected,/^[0-9a-f]{64}$/);
assert.equal(pinnedD8,d8);
async function main(){
  const hash=crypto.createHash('sha256');
  for await(const chunk of fs.createReadStream(disk))hash.update(chunk);
  assert.equal(hash.digest('hex'),expected,'staged boot disk checksum');
  const files=new Map([
    ['/libv86.js',[path.join(pinned,'libv86.js'),'application/javascript']],
    ['/v86.wasm',[path.join(pinned,'v86.wasm'),'application/wasm']],
    ['/seabios.bin',[path.join(pinned,'seabios.bin')]], ['/vgabios.bin',[path.join(pinned,'vgabios.bin')]],
    ['/kernel',[kernel]],['/boot',[boot]],['/disk',[disk]],
  ]);
  const size=f=>fs.statSync(f).size;
  const srv=http.createServer((q,r)=>{
    if(q.method!=='GET')return r.writeHead(405).end();
    if(q.url==='/')return r.writeHead(200,{'Content-Type':'text/html'}).end('<!doctype html><title>Fixed D8 proof</title><div id="screen"><div></div><canvas></canvas></div><script src="/libv86.js"></script>');
    const f=files.get(q.url);
    if(!f)return r.writeHead(404).end();
    const [file,type='application/octet-stream']=f,total=size(file);
    if(q.url==='/disk'){
      const m=/^bytes=(\d+)-(\d+)$/.exec(q.headers.range||'');
      if(!m)return r.writeHead(416).end();
      const [start,end]=m.slice(1).map(Number);
      if(!Number.isSafeInteger(start)||!Number.isSafeInteger(end)||start<0||start>end||end>=total||end-start+1>1048576)
        return r.writeHead(416).end();
      r.writeHead(206,{'Content-Type':type,'Accept-Ranges':'bytes','Content-Range':`bytes ${start}-${end}/${total}`,'Content-Length':end-start+1});
      fs.createReadStream(file,{start,end}).pipe(r);
      return;
    }
    r.writeHead(200,{'Content-Type':type,'Content-Length':total});
    fs.createReadStream(file).pipe(r);
  });
  await new Promise(ok=>srv.listen(0,'127.0.0.1',ok));
  try{
    const origin='http://127.0.0.1:'+srv.address().port;
    const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
    try{
      const page=await browser.newPage();
      const blocked=[], errors=[],ws=[];
      page.on('pageerror',e=>errors.push(e.message));page.on('websocket',x=>ws.push(x.url()));
      await page.route('**/*',route=>{
        const q=route.request();
        if(new URL(q.url()).origin===origin&&q.method()==='GET'&&!q.postData())return route.continue();
        blocked.push(q.method()+' '+q.url());return route.abort();
      });
      await page.goto(origin);
      try {
        await page.evaluate(([k,b,d])=>{
          let line='',longLine=false;
          const decoder=new TextDecoder('utf-8');
          window.trace='';window.pty='';
          window.vm=new V86({
            wasm_path:'/v86.wasm',memory_size:512*1024*1024,vga_memory_size:8*1024*1024,
            uart1:true,disable_keyboard:true,disable_mouse:true,disable_speaker:true,net_device:{type:'none'},
            screen_container:document.querySelector('#screen'),
            bios:{url:'/seabios.bin'},vga_bios:{url:'/vgabios.bin'},
            bzimage:{url:'/kernel',size:k,async:false},initrd:{url:'/boot',size:b,async:false},
            hda:{url:'/disk',size:d,async:true},autostart:false,
            cmdline:'tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init apkc.d8=1',
          });
          window.vm.add_listener('serial0-output-byte',byte=>{
            if(byte!==10){
              if(byte!==13&&line.length<2000)line+=String.fromCharCode(byte);
              else if(byte!==13)longLine=true;
              return;
            }
            if(!longLine&&line.startsWith('APKC_TTY_DATA ')){
              const bytes=Uint8Array.from(atob(line.slice(14)),c=>c.charCodeAt(0));
              if(bytes.length<1||bytes.length>256)throw new Error('invalid PTY frame');
              window.pty=(window.pty+decoder.decode(bytes,{stream:true})).slice(-8192);
            }else if(!longLine){
              if(line.startsWith('APKC_TTY_EXIT '))window.pty+=decoder.decode();
              window.trace=(window.trace+line+'\n').slice(-16384);
            }
            line='';longLine=false;
          });
          window.vm.add_listener('emulator-loaded',()=>void window.vm.run());
        },[size(kernel),size(boot),size(disk)]);
        await page.waitForFunction(()=>/APKC_TTY_(?:EXIT|ERROR)|APKC_D8_PROFILE_REJECTED|APKC_LOCAL_JAR_NETWORK_REJECTED/.test(window.trace),null,
          {timeout:300000});
        const {trace,pty}=await page.evaluate(()=>({trace:window.trace,pty:window.pty}));
        for(const marker of ['DEBIAN_I386_OPENJDK17_VM_READY','APKC_LOCAL_JAR_NIC_FREE','APKC_D8_PROFILE_SHA256 '+d8,
            'APKC_TTY_READY 24 80','APKC_TTY_EXIT 0'])assert(trace.includes(marker+'\n'),marker);
        assert(!/APKC_TTY_ERROR|APKC_D8_PROFILE_REJECTED|CD_READ_ONLY|Xvfb/.test(trace));
        assert.match(pty,/APKC_D8_UID1000_IMMUTABLE_INPUT/);
        assert.match(pty,/APKC_D8_GUEST_DEX_656_SHA256 c5250af361091d67c51e7bdf9622bcdc15a9d3d81abe9f829f4f94f10278b3a8\r?\n/);
        assert.deepEqual(blocked,[]);assert.deepEqual(errors,[]);assert.deepEqual(ws,[]);
        console.log('APKC_REAL_I386_D8_PINNED_OFFLINE_PTY_DEX_EXACT_OK');
      }catch(error){
        console.error(await page.evaluate(()=>({trace:window.trace?.slice(-6000),pty:window.pty})));
        throw error;
      }finally{
        await page.evaluate(async()=>{if(window.vm)await window.vm.destroy();window.vm=null;});
        await page.close();
      }
    }finally{await browser.close();}
  }finally{await new Promise(ok=>srv.close(ok));}
}
main().catch(error=>{console.error(error);process.exitCode=1;});
