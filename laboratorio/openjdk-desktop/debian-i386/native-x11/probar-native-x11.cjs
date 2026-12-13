const {chromium}=require('playwright');
const fs=require('node:fs'),http=require('node:http'),path=require('node:path'),assert=require('node:assert/strict');
// Local test server only. It serves fixed artifact paths and accepts only GET.
const [pinned, kernel, initrd, disk, scenario] = process.argv.slice(2);
assert(pinned && kernel && initrd && disk,
  "usage: probar-native-x11.cjs pinned-inputs tinycore-vmlinuz boot.gz desktop.ext2");
const choice=scenario==='--choice';
assert(scenario===undefined || choice);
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
let ranges=0, diskBytes=0; const methods=new Set(); const pageHTML=`<!doctype html><meta charset=utf-8><div id="screen"><div style="white-space: pre; font:14px monospace"></div><canvas style="display:none"></canvas></div><canvas id="openjdk" width="640" height="480" tabindex="0" hidden></canvas><script src="/libv86.js"></script><script>
window.vm=new V86({wasm_path:'/v86.wasm',memory_size:${mem}*1024*1024,vga_memory_size:8*1024*1024,uart1:true,net_device:{type:'none'},
screen_container:document.getElementById('screen'),bios:{url:'/seabios.bin'},vga_bios:{url:'/vgabios.bin'},
bzimage:{url:'/guest-kernel',size:${size('/guest-kernel')},async:false},initrd:{url:'/guest-initrd',size:${size('/guest-initrd')},async:false},
hda:{url:'/guest-disk',size:${size('/guest-disk')},async:true},cmdline:'tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init${choice?' apkc.x11-choice=1':''}',autostart:true});
${fs.readFileSync(path.join(__dirname,'..','visible-panel.js'),'utf8')}</script>`;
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
try {
await page.waitForFunction(()=>window.frames>=1,undefined,{timeout:wait})
  .catch(async e=>{console.error(errors,methods,await page.evaluate(()=>window.serial));throw e});
const canvas=page.locator('#openjdk');
assert.match(await page.evaluate(()=>window.serial),/GUEST_STOCK_X11_CLIENTS_READY/);
assert.match(await page.evaluate(()=>window.serial),/"Guest Xmessage"/);
assert.match(await page.evaluate(()=>window.serial),/"Guest Xev"[^\n]*190x130\+340\+180/);
const px=(x,y)=>canvas.evaluate((el,[x,y])=>[...el.getContext('2d').getImageData(x,y,1,1).data],[x,y]);
const beforeA = await px(180,85), beforeB=await px(500,250);
assert.notDeepEqual(beforeA,[0,0,0,255]);assert.notDeepEqual(beforeB,[0,0,0,255]);
const first = await canvas.screenshot({path:path.join(path.dirname(disk),'x11-native-before.png')});
await canvas.click({position:{x:410,y:225}});
await page.waitForFunction(()=>/ButtonPress event/.test(window.serial)&&/ButtonRelease event/.test(window.serial)&&window.frames>=2,undefined,{timeout:45000});
if (choice) {
 assert.match(await page.evaluate(()=>window.serial),/GUEST_X11_CHOICE_NIC_FREE/);
 // The immutable lab fixture uses two buttons, and Cancel is the default.
 await canvas.click({position:{x:126,y:129}});
 await page.waitForFunction(()=>/\bApprove\b[\s\S]*GUEST_XMESSAGE_EXIT 37[\s\S]*GUEST_XEV_REMAINING_BOUNDS[\s\S]*IsViewable/.test(window.serial), undefined, {timeout:60000});
 assert.doesNotMatch(await page.evaluate(()=>window.serial),/GUEST_XMESSAGE_EXIT 17/);
 const beforeFrame=await page.evaluate(()=>window.frames);
 await page.waitForFunction(beforeFrame=>window.frames>beforeFrame||document.querySelector('#openjdk').getContext('2d').getImageData(180,85,1,1).data[0]===0,beforeFrame,{timeout:30_000});
} else {
// Press a key over the xev window. Then move the X pointer into xmessage's
// text area (not its Close button), press another key and Return.
await canvas.focus();
await page.keyboard.press('a');
await page.waitForFunction(()=>/KeyPress event[\s\S]*keysym 0x61, a[\s\S]*KeyRelease event/.test(window.serial)&&window.frames>=3,undefined,{timeout:45000});
await canvas.click({position:{x:180,y:85}});
await page.waitForFunction(()=>window.frames>=4,undefined,{timeout:45000});
assert(!((await page.evaluate(()=>window.serial)).includes('GUEST_XMESSAGE_EXIT')));
await page.keyboard.press('b');
await page.waitForFunction(()=>window.frames>=5,undefined,{timeout:45000});
assert(!((await page.evaluate(()=>window.serial)).includes('keysym 0x62, b')));
await page.keyboard.press('Enter');
await page.waitForFunction(()=>window.serial.includes('GUEST_XMESSAGE_EXIT 17')&&window.frames>=6&&/GUEST_XEV_REMAINING_BOUNDS[\s\S]*Map State: IsViewable/.test(window.serial),undefined,{timeout:45000});
 }
const finalSerial = await page.evaluate(()=>window.serial);
const remaining = finalSerial.split('GUEST_XEV_REMAINING_BOUNDS').at(-1);
assert.match(remaining,/Absolute upper-left X:\s+340/);
assert.match(remaining,/Absolute upper-left Y:\s+180/);
assert.match(remaining,/Width: 190/);
assert.match(remaining,/Height: 130/);
assert.match(remaining,/Map State: IsViewable/);
assert.doesNotMatch(finalSerial,/keysym 0x62, b|keysym 0xff0d, Return/);
assert.deepEqual(await px(180,85),[0,0,0,255]);
assert.deepEqual(await px(500,250),beforeB);
const after=await canvas.screenshot({path:path.join(path.dirname(disk),'x11-native-after.png')});
assert.notDeepEqual(after,first);
} finally {clearInterval(report);}
console.log('GUEST_TAIL:',(await page.evaluate(()=>window.serial)).slice(-3000));
assert.deepEqual(errors,[]);assert.deepEqual(blocked,[]);assert.deepEqual(ws,[]);
console.log(choice ? 'V86_STOCK_XMESSAGE_NONDEFAULT_APPROVE_RETURN37_OK' : 'V86_GUEST_X11_KEY_TARGET_SWITCH_AND_WINDOW_BOUNDS_OK',marker,[...methods].join(';'),ranges,diskBytes);
} finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>srv.close());
