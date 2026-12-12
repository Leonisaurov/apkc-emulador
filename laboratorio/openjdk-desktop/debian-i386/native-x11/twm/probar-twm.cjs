const {chromium}=require('playwright');
const fs=require('node:fs'),http=require('node:http'),path=require('node:path'),assert=require('node:assert/strict');
// Local test server only. It serves fixed artifact paths and accepts only GET.
const [pinned, kernel, initrd, disk, mode] = process.argv.slice(2);
assert(pinned && kernel && initrd && disk,
  "usage: probar-twm.cjs pinned-inputs tinycore-vmlinuz boot.gz desktop.ext2 [dialog]");
assert(mode===undefined||mode==="dialog");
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
hda:{url:'/guest-disk',size:${size('/guest-disk')},async:true},cmdline:'tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init',autostart:true});
${fs.readFileSync(path.join(__dirname,'visible-twm-panel.js'),'utf8')}</script>`;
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
await page.route('**/*',r=>r.request().url().startsWith(url+'/')&&r.request().method()==='GET'&&r.request().postData()===null?
  r.continue():(blocked.push(r.request().url()),r.abort()));
await page.goto(url);
const report=setInterval(async()=>{
 try { console.log('PROGRESS',ranges,diskBytes,(await page.evaluate(()=>window.serial)).slice(-350).trim()); } catch {}
},12000);
try {
await page.waitForFunction(()=>window.frames>=1,undefined,{timeout:wait})
  .catch(async e=>{console.error(errors,methods,await page.evaluate(()=>window.serial));throw e});
const canvas=page.locator('#openjdk');
const script = await page.evaluate(()=>window.serial);
assert.match(script,/GUEST_TWM_RUNNING/);
if (mode === 'dialog') {
  assert.match(script,/X11_NATIVE_DIALOG_NIC_FREE/);
  async function nextFrame(after) {
    await page.waitForFunction(after=>window.frames>after,after,{timeout:45000});
  }
  async function refresh() {
    const previous = await page.evaluate(()=>{
      window.vm.serial_send_bytes(1,new TextEncoder().encode('S\n'));
      return window.frames;
    });
    await nextFrame(previous);
  }
  const settled = async (at,rgb) => {
    for(let i=0;i<4;i++){
      const observed=await page.evaluate(at=>Array.from(
        document.querySelector('#openjdk').getContext('2d').getImageData(...at,1,1).data),at);
      if(observed.join() === [...rgb,255].join())return;
      await refresh();
    }
    throw new Error('Unexpected X11 pixel at '+at+'; expected '+rgb);
  };
  const main=[140,112];
  const key = async (at, name, receipt) => {
    const oldFrames = await page.evaluate(()=>window.frames);
    await canvas.click({position:{x:at[0],y:at[1]}});
    await nextFrame(oldFrames);
    const previous = await page.evaluate(m=>window.serial.split(m).length, receipt);
    const previousKeyFrame = await page.evaluate(()=>window.frames);
    await page.keyboard.press(name);
    await page.waitForFunction(([m,n])=>window.serial.split(m).length>n,[receipt,previous],{timeout:45000});
    await nextFrame(previousKeyFrame);
  };
  await settled(main,[36,78,196]);
  await key(main,'a','X11_NATIVE_MAIN_KEY_A');
  await settled(main,[131,46,199]);
  await page.evaluate(()=>window.beforeDialog=document.querySelector('#openjdk').getContext('2d').getImageData(0,0,640,480).data);
  await key(main,'Enter','X11_NATIVE_TRANSIENT_REAL_PARENT');
  let dialog;
  for(let i=0;;i++){
    dialog=await page.evaluate(()=>{
      const pixels=document.querySelector('#openjdk').getContext('2d').getImageData(0,0,640,480).data;
      let minX=640,minY=480,maxX=-1,maxY=-1,count=0;
      for(let p=0;p<pixels.length;p+=4) {
        if(pixels[p]!==195||pixels[p+1]!==75||pixels[p+2]!==33)continue;
        const index=p/4,x=index%640,y=Math.floor(index/640);
        minX=Math.min(minX,x);maxX=Math.max(maxX,x);minY=Math.min(minY,y);maxY=Math.max(maxY,y);count++;
      }
      // Authored solid fill, not the desktop viewer's app detection.
      return count>=210*130?[Math.floor((minX+maxX)/2),Math.floor((minY+maxY)/2)]:null;
    });
    if(dialog)break;
    if(i>=3)throw new Error('Native dialog content did not paint');
    await refresh();
  }
  const background=await page.evaluate(([x,y])=>Array.from(window.beforeDialog.slice(
    (y*640+x)*4,(y*640+x)*4+3)),dialog);
  console.log('TWM_NATIVE_DIALOG_CENTER',dialog);
  await key(dialog,'b','X11_NATIVE_DIALOG_KEY_B');
  await settled(dialog,[40,126,174]);
  await key(main,'c','X11_NATIVE_MAIN_KEY_C');
  await settled(main,[54,161,69]);
  await settled(dialog,[40,126,174]); // switching back didn't change dialog
  await key(dialog,'Enter','X11_NATIVE_DIALOG_CLOSED');
  await settled(dialog,background);
  await settled(main,[54,161,69]);
  await key(main,'a','X11_NATIVE_MAIN_KEY_A');
  await settled(main,[131,46,199]);
  const trace = (await page.evaluate(()=>window.serial)).split('X11_NATIVE_MAIN_CREATED').at(-1);
  const expected = ['X11_NATIVE_MAIN_KEY_A', 'X11_NATIVE_TRANSIENT_REAL_PARENT',
    'X11_NATIVE_DIALOG_KEY_B', 'X11_NATIVE_MAIN_KEY_C', 'X11_NATIVE_DIALOG_CLOSED', 'X11_NATIVE_MAIN_KEY_A'];
  assert.deepEqual(trace.match(/X11_NATIVE_[A-Z_]+/g), expected);
} else {
assert.match(script,/GUEST_STOCK_X11_CLIENTS_READY/);
assert.match(script,/"Guest Xmessage"/);
assert.match(script,/"Guest Xev"/);
const readGeom = async label => page.evaluate(name=>{
  const s=window.serial.split('WM_GEOMETRY '+name).at(-1).split('WM_GEOMETRY ')[0];
  const get=key=>Number(s.match(new RegExp(key+':\\s*(\\d+)'))?.[1]);
  return {x:get('Absolute upper-left X'),y:get('Absolute upper-left Y'),w:get('Width'),h:get('Height'),
          visible:s.includes('Map State: IsViewable')};
},label);
const a0=await readGeom('Guest Xmessage'), b0=await readGeom('Guest Xev');
assert(a0.visible&&b0.visible);
assert.equal(b0.w,190); assert.equal(b0.h,130);
const canvasBox=()=>canvas.boundingBox();
async function drag(x,y,positions,button){
  const box=await canvasBox();
  await page.mouse.move(box.x+x,box.y+y);
  await page.mouse.down({button});
  for(const [nx,ny] of positions){
    await page.mouse.move(box.x+nx,box.y+ny,{steps:4});
    await page.waitForTimeout(35);
  }
  await page.mouse.up({button});
}
const first=await canvas.screenshot({path:path.join(path.dirname(disk),'twm-native-before.png')});
await drag(b0.x+95,b0.y-8,[[b0.x+105,b0.y+4],[b0.x+125,b0.y+28]],'left');
await page.waitForFunction(()=>window.frames>=2,undefined,{timeout:45000});
const a1=await readGeom('Guest Xmessage'),b1=await readGeom('Guest Xev');
console.log('TWM_MOVE_BOUNDS',JSON.stringify({a0,b0,a1,b1}));
assert.deepEqual(a1,a0);
assert.equal(b1.x-b0.x,30); assert.equal(b1.y-b0.y,36);
assert.equal(b1.w,b0.w); assert.equal(b1.h,b0.h);
const moved=await canvas.screenshot({path:path.join(path.dirname(disk),'twm-native-moved.png')});
assert.notDeepEqual(moved,first);
await drag(b1.x+95,b1.y-8,[[b1.x+b1.w+7,b1.y+b1.h+7],[b1.x+b1.w+46,b1.y+b1.h+39]],'right');
await page.waitForFunction(()=>window.frames>=3,undefined,{timeout:45000});
const a2=await readGeom('Guest Xmessage'),b2=await readGeom('Guest Xev');
console.log('TWM_RESIZE_BOUNDS',JSON.stringify({a2,b2}));
assert.deepEqual(a2,a0);
assert.equal(b2.x,b1.x); assert.equal(b2.y,b1.y);
assert(b2.w>=b1.w+30&&b2.h>=b1.h+25);
const resized=await canvas.screenshot({path:path.join(path.dirname(disk),'twm-native-resized.png')});
assert.notDeepEqual(resized,moved);
await canvas.click({position:{x:b2.x+b2.w-35,y:b2.y+90}});
await page.waitForFunction(()=>window.frames>=4,undefined,{timeout:45000});
await page.keyboard.press('a');
await page.waitForFunction(()=>window.serial.includes('keysym 0x61, a')&&window.frames>=5,undefined,{timeout:45000});
const trace=await page.evaluate(()=>window.serial);
assert.match(trace,/WM_INPUT_DOWN 1[\s\S]*WM_INPUT_MOVE[\s\S]*WM_INPUT_UP 1/);
assert.match(trace,/WM_INPUT_DOWN 3[\s\S]*WM_INPUT_MOVE[\s\S]*WM_INPUT_UP 3/);
}
} finally {clearInterval(report);}
console.log('GUEST_TAIL:',(await page.evaluate(()=>window.serial)).slice(-3000));
assert.deepEqual(errors,[]);assert.deepEqual(blocked,[]);assert.deepEqual(ws,[]);
console.log(mode==='dialog'?'V86_GUEST_TWM_NATIVE_XLIB_DIALOG_FOCUS_ROUNDTRIP_OK':
 'V86_GUEST_STOCK_TWM_TWO_WINDOWS_MOVE_RESIZE_AND_KEY_OK',marker,[...methods].join(';'),ranges,diskBytes);
} finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>srv.close());
