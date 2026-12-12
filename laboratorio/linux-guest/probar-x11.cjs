'use strict';
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require('playwright');

const assets = new Map(Object.entries({
  'libv86.js': ['application/javascript','512855811e6888bc85dbd3d7a3b0b54f28232d9eb0ec7252bd9f01cc60691d04'],
  'v86.wasm': ['application/wasm','89743e8a7cceb91f8a702b0bd84b975711e7feacff7803f577cde3cb4087502a'],
  'seabios.bin': ['application/octet-stream','73e3f359102e3a9982c35fce98eb7cd08f18303ac7f1ba6ebfbe6cdc1c244d98'],
  'vgabios.bin': ['application/octet-stream','a4bc0d80cc3ca028c73dafa8fee396b8d054ce87ebd8abfbd31b06b437607880'],
  'TinyCore-11.0.iso': ['application/octet-stream','778fc3788d9df3de72970827968b2b195aca827401db6f6f9cbdb737d4300bda']
}));
const [root, evidence] = process.argv.slice(2);
assert(root && evidence, 'Usage: node probar-x11.cjs ASSET_DIR EVIDENCE_DIR');
fs.mkdirSync(evidence, { recursive: true });

const nonce = crypto.randomBytes(16).toString('base64');
const home = `<!doctype html><meta charset="utf-8"><title>APKC Linux guest lab</title>
<div id="screen"><div style="white-space:pre;font:14px monospace"></div><canvas style="display:none"></canvas></div>
<script src="/libv86.js"></script><script nonce="${nonce}">
window.vm=new V86({wasm_path:'/v86.wasm',memory_size:256*1024*1024,vga_memory_size:8*1024*1024,
  disable_speaker:true,screen_container:document.getElementById('screen'),bios:{url:'/seabios.bin'},vga_bios:{url:'/vgabios.bin'},
  cdrom:{url:'/TinyCore-11.0.iso'},autostart:true});
</script>`;
const sources = new Map([...assets].map(([name,[type,hash]]) => {
  const data = fs.readFileSync(path.join(root,name));
  assert.equal(crypto.createHash('sha256').update(data).digest('hex'),hash,'Digest mismatch: '+name);
  return ['/'+name,[type,data]];
}));
const seen = new Set();
const srv = http.createServer((request,response)=>{
  seen.add(request.method+' '+request.url);
  if(request.method !== 'GET') return response.writeHead(405).end();
  if(request.url === '/') return response.writeHead(200,{
    'Content-Type':'text/html; charset=utf-8',
    'X-Content-Type-Options':'nosniff',
    'Content-Security-Policy':"default-src 'none'; script-src 'self' 'wasm-unsafe-eval' 'nonce-"+nonce+"'; worker-src blob:; connect-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'"
  }).end(home);
  const entry = sources.get(request.url);
  if(!entry) return response.writeHead(404).end();
  response.writeHead(200,{'Content-Type':entry[0],'X-Content-Type-Options':'nosniff'}).end(entry[1]);
});
(async()=>{
  await new Promise(resolve=>srv.listen(0,'127.0.0.1',resolve));
  const origin='http://127.0.0.1:'+srv.address().port;
  const browser=await chromium.launch({executablePath:process.env.CHROME || undefined,args:['--disable-background-networking']});
  try {
    const page=await browser.newPage({viewport:{width:1250,height:900}});
    const ws=[], errors=[], external=[];
    page.on('websocket',socket=>ws.push(socket.url()));
    page.on('pageerror',error=>errors.push(error.message));
    await page.route('**/*',route=>{
      const allowed=route.request().url().startsWith(origin+'/')&&route.request().method()==='GET';
      if(!allowed) external.push(route.request().url());
      return allowed?route.continue():route.abort();
    });
    await page.goto(origin);
    page.on("console",m=>{if(m.type()==="error")console.error(m.text());});
    await page.getByText(/Press ENTER to boot/).waitFor({timeout:30000}).catch(async error=>{console.error(errors,seen,await page.locator("body").innerText());throw error;});
    await page.evaluate(()=>window.vm.keyboard_send_scancodes([0x1c,0x9c]));
    await page.waitForFunction(()=>{
      const c=document.querySelector('canvas');return c.width===1024&&c.height===768&&getComputedStyle(c).display!=='none';
    },null,{timeout:90000});
    const c=page.locator('canvas');
    await page.waitForFunction(()=>{
      const c=document.querySelector('canvas');
      const p=c.getContext('2d').getImageData(0,0,c.width,c.height).data;
      // Distinct blue desktop gradient, not the blank VGA mode splash.
      const at=(x,y)=>(y*c.width+x)*4;
      return p[2]>100 && p[at(100,744)+1]>160 && p[at(409,741)+1]<85 && p[at(619,742)+1]<90;
    },null,{timeout:35000});
    await c.screenshot({path:path.join(evidence,'desktop.png')});
    assert.deepEqual(errors,[]);
    assert.deepEqual(ws,[]);
    assert.deepEqual(external,[]);
    assert.deepEqual(seen,new Set(['GET /',...[...sources.keys()].map(x=>'GET '+x)]));
    console.log('APKC_V86_TINYCORE_GRAPHICAL_GUEST_OK');
  } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;}).finally(()=>srv.close());
