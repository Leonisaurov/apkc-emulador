const {chromium}=require('playwright');
const fs=require('node:fs'),http=require('node:http'),path=require('node:path'),assert=require('node:assert/strict');
// Local test server only. It serves fixed artifact paths and accepts only GET.
const [pinned, kernel, initrd, disk] = process.argv.slice(2);
assert(pinned && kernel && initrd && disk,
  "usage: probar-en-chromium.cjs pinned-inputs tinycore-vmlinuz boot.gz desktop.ext2");
const marker = 'V86_DEBIAN_I386_OPENJDK_DESKTOP_XVFB_ACCEPTED';
const mem = 512, wait = 230000;
const files = new Map([
  ['/libv86.js', path.join(pinned,'libv86.js')],
  ['/v86.wasm', path.join(pinned,'v86.wasm')],
  ['/seabios.bin', path.join(pinned,'seabios.bin')],
  ['/vgabios.bin', path.join(pinned,'vgabios.bin')],
  ['/guest-kernel', kernel], ['/guest-initrd', initrd], ['/guest-disk', disk],
]);
const size=q=>fs.statSync(files.get(q)).size;
let ranges=0, diskBytes=0; const methods=new Set(); const pageHTML=`<!doctype html><meta charset=utf-8><div id="screen"><div style="white-space: pre; font:14px monospace"></div><canvas style="display:none"></canvas></div><script src="/libv86.js"></script><script>
window.vm=new V86({wasm_path:'/v86.wasm',memory_size:${mem}*1024*1024,vga_memory_size:8*1024*1024,
screen_container:document.getElementById('screen'),bios:{url:'/seabios.bin'},vga_bios:{url:'/vgabios.bin'},
bzimage:{url:'/guest-kernel',size:${size('/guest-kernel')},async:false},initrd:{url:'/guest-initrd',size:${size('/guest-initrd')},async:false},
hda:{url:'/guest-disk',size:${size('/guest-disk')},async:true},cmdline:'tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init',autostart:true});
window.serial='';window.vm.add_listener('serial0-output-byte',n=>window.serial=(window.serial+String.fromCharCode(n)).slice(-16384));</script>`;
const srv=http.createServer((q,r)=>{methods.add(q.method+' '+q.url); if(q.method!=='GET')return r.writeHead(405).end();
if(q.url==='/')return r.writeHead(200,{'Content-Type':'text/html'}).end(pageHTML);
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
r.writeHead(200,{'Content-Type':q.url.endsWith('wasm')?'application/wasm':q.url.endsWith('js')?'application/javascript':'application/octet-stream','Content-Length':size(q.url)});
fs.createReadStream(f).pipe(r);});
(async()=>{await new Promise(r=>srv.listen(0,'127.0.0.1',r));const url='http://127.0.0.1:'+srv.address().port;
const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
try {const page=await browser.newPage({viewport:{width:1250,height:900}});const errors=[],blocked=[],ws=[];
page.on('pageerror',e=>errors.push(e.message));page.on('websocket',w=>ws.push(w.url()));
await page.route('**/*',r=>r.request().url().startsWith(url+'/')?r.continue():(blocked.push(r.request().url()),r.abort()));
await page.goto(url);
const report=setInterval(async()=>{
 try { console.log('PROGRESS',ranges,diskBytes,(await page.evaluate(()=>window.serial)).slice(-350).trim()); } catch {}
},12000);
try { await page.waitForFunction(marker=>window.serial?.includes(marker),marker,{timeout:wait}).catch(async e=>{console.error(errors,methods,await page.evaluate(()=>window.serial));throw e}); } finally {clearInterval(report);}
console.log('GUEST_TAIL:',(await page.evaluate(()=>window.serial)).slice(-3000));
assert.deepEqual(errors,[]);assert.deepEqual(blocked,[]);assert.deepEqual(ws,[]);
assert(ranges>0 && diskBytes<fs.statSync(disk).size);
const transcript=await page.evaluate(()=>window.serial);
assert(transcript.includes('DEBIAN_I386_ROOT_EXT2_MOUNTED'));
assert(transcript.includes('DEBIAN_I386_OPENJDK17_VM_READY'));
assert(transcript.includes('OPENJDK_SWING_READY sun.awt.X11.XToolkit'));
assert(transcript.includes('OPENJDK_SWING_RECORD 1 swing42'));
assert(transcript.includes('OPENJDK_DESKTOP_JAVA_SWING_X11_INPUT_LAYOUT_OK'));
console.log('V86_I386_GUEST_INITRD_MARKER',marker,[...methods].join(';'),ranges,diskBytes);
} finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>srv.close());
