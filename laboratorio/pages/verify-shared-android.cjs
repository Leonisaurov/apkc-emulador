/* Test the opt-in native Android surface with two byte-distinct APKs of one package.
 * Usage: node verify-shared-android.cjs path/to/apkc-emulador callback.apk
 */
const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require('playwright');
const [, , artifact, apk] = process.argv;
const site = fs.realpathSync(artifact);
const prefix = '/apkc-emulador/';
const original = fs.readFileSync(apk);
const eocd = Buffer.from([0x50, 0x4b, 5, 6]);
const end = original.lastIndexOf(eocd);
assert.equal(end + 22, original.length, 'expected synthetic ZIP with no comment');
const version = Buffer.concat([original, Buffer.from('library witness B')]);
version.writeUInt16LE(version.length - original.length, end + 20);
const dig = b => createHash('sha256').update(b).digest('hex');
const hashA = dig(original), hashB = dig(version);
assert.notEqual(hashA, hashB);
const mime = {'.js':'text/javascript','.mjs':'text/javascript','.html':'text/html','.css':'text/css','.wasm':'application/wasm','.json':'application/json','.svg':'image/svg+xml'};
const server = http.createServer((req,res) => {
  const url = new URL(req.url, 'http://127.0.0.1');
  if (!url.pathname.startsWith(prefix) || req.method !== 'GET') return res.writeHead(404).end();
  let rel = url.pathname.slice(prefix.length);
  if (!rel || rel.endsWith('/')) rel += 'index.html';
  const file = path.resolve(site, rel);
  if (!file.startsWith(site + path.sep)) return res.writeHead(404).end();
  try {
    const policy=rel==='android/index.html'&&url.searchParams.get('fullscreen-fallback')==='1'?
      {'Permissions-Policy':'fullscreen=()'}:{};
    res.writeHead(200, {'Content-Type':mime[path.extname(file)] || 'application/octet-stream',
      'Cross-Origin-Opener-Policy':'same-origin', 'Cross-Origin-Embedder-Policy':'require-corp',...policy});
    res.end(fs.readFileSync(file));
  } catch { if (!res.headersSent) res.writeHead(404); res.end(); }
});
(async () => {
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    browser=await chromium.launch({executablePath:process.env.CHROME || undefined,args:['--no-sandbox','--disable-dev-shm-usage']});
    for (const mobile of [false,true]) {
      const context=await browser.newContext({viewport:{width:mobile ? 320 : 1040,height:760},hasTouch:mobile,isMobile:mobile});
      const page=await context.newPage(), errores=[], ajenas=[];
      const origin='http://127.0.0.1:'+server.address().port+prefix;
      page.on('pageerror',e=>errores.push(e.message));
      await context.route('**/*',r=>{
        if(r.request().method()==='GET'&&r.request().url().startsWith(origin))return r.continue();
        ajenas.push(r.request().url());return r.abort();
      });
      await page.addInitScript(()=>{
        window.workersAndroid=0;
        window.dibujado=new Map();
        const WorkerReal=Worker;
        window.Worker=class extends WorkerReal {
          constructor(url,...args){ super(url,...args); if(String(url).endsWith('/vendor/hospedador.js'))window.workersAndroid++; }
        };
        const real=CanvasRenderingContext2D.prototype.fillText;
        CanvasRenderingContext2D.prototype.fillText=function(text,x,y,...rest){
          if(this.canvas.getAttribute('aria-label')==='Pantalla Android compartida'){
            const p=new DOMPoint(x,y).matrixTransform(this.getTransform());
            window.dibujado.set(String(text),[p.x/this.canvas.width,p.y/this.canvas.height]);
          }
          return real.call(this,text,x,y,...rest);
        };
      });
      await page.goto(origin+'android/');
      const status=page.locator('#apk-activa'), select=page.locator('#instaladas');
      const label=hash=>page.waitForFunction(h=>document.querySelector('#apk-activa').textContent.includes(h.slice(0,8)),hash);
      for(const [name,buffer,hash] of [['B.apk',version,hashB],['A.apk',original,hashA]]){
        await page.locator('#apk').setInputFiles({name,mimeType:'application/vnd.android.package-archive',buffer});
        await label(hash);
        await page.waitForFunction(()=>document.querySelector('#vista-previa').getAttribute('aria-busy') === 'false');
      }
      assert(await page.locator('#superficie-compartida').isHidden());
      await page.goto(origin+'android/?superficie=1'+(mobile?'&fullscreen-fallback=1':''));
      await page.waitForFunction(()=>document.querySelector('#instaladas').options.length===3);
      assert.equal(await page.locator('iframe').count(),0);
      const panel=page.locator('#montaje-compartido'), canvas=panel.locator('canvas');
      const open=panel.getByRole('button',{name:'Abrir APK',exact:true});
      const back=panel.getByRole('button',{name:'Atrás Android',exact:true});
      const close=panel.getByRole('button',{name:'Cerrar Android',exact:true});
      const restart=panel.getByRole('button',{name:'Reiniciar Android',exact:true});
      assert.equal(await restart.isDisabled(),true);
      const tocar=async l=>mobile?l.tap():l.click();
      assert(await page.locator('#vista-previa').isHidden());
      await select.selectOption(hashB);
      await tocar(open);
      await label(hashB);
      const dibujo=texto=>page.waitForFunction(t=>window.dibujado.has(t),texto);
      await dibujo('Pulsos: 0');
      assert.equal(await page.evaluate(()=>window.workersAndroid),1);
      await select.selectOption(hashA);
      assert.equal(await open.isDisabled(),true);
      assert.match(await status.textContent(),new RegExp(hashB.slice(0,8)));
      const dims=await canvas.boundingBox();
      const p=await page.evaluate(()=>[...window.dibujado].find(([s])=>s.toUpperCase()==='ABRIR')?.[1]);
      assert(dims&&p,p);
      const [x,y]=[dims.x+p[0]*dims.width,dims.y+p[1]*dims.height];
      if(mobile) await page.touchscreen.tap(x,y); else await page.mouse.click(x,y);
      await dibujo('Pantalla 2');
      const before=await page.evaluate(()=>[location.href,history.length]);
      await tocar(back);
      await dibujo('Android recibió Atrás');
      await tocar(back);
      await dibujo('Pulsos: 1');
      assert.deepEqual(await page.evaluate(()=>[location.href,history.length]),before);
      assert.equal(await page.evaluate(()=>window.workersAndroid),1);
      const expandir=panel.getByRole('button',{name:'Pantalla completa',exact:true});
      const reducir=panel.getByRole('button',{name:'Salir de pantalla completa',exact:true});
      await page.evaluate(()=>window.dibujado.clear());
      await tocar(expandir);
      await reducir.waitFor();
      assert.equal(await reducir.getAttribute('aria-pressed'),'true');
      assert.equal(await page.evaluate(mobile=>{
        const seccion=document.querySelector('#montaje-compartido>section');
        return mobile?seccion.classList.contains('apkc-superficie-expandida'):
          document.fullscreenElement===seccion;
      },mobile),true);
      await dibujo('Pulsos: 1');
      assert.equal(await page.evaluate(()=>window.workersAndroid),1);
      assert.match(await status.textContent(),new RegExp(hashB.slice(0,8)));
      if(mobile) await page.keyboard.press('Escape'); else await tocar(reducir);
      await expandir.waitFor();
      assert.equal(await expandir.getAttribute('aria-pressed'),'false');
      assert.equal(await page.evaluate(()=>window.workersAndroid),1);
      assert.equal(await page.evaluate(()=>document.getElementById('vista-previa').dataset.instanciasSesion),'1');
      await page.evaluate(()=>window.dibujado.clear());
      await tocar(restart);
      await page.waitForFunction(()=>window.workersAndroid===2);
      await label(hashB);
      await dibujo('Pulsos: 0');
      assert.equal(await select.inputValue(),hashA);
      assert.equal(await page.evaluate(()=>window.workersAndroid),2);
      assert.deepEqual(await page.evaluate(()=>[location.href,history.length]),before);
      await tocar(close);
      await canvas.waitFor({state:'hidden'});
      await page.waitForFunction(()=>document.querySelector('#apk-activa').textContent==='');
      assert.equal(await status.textContent(),'');
      assert.equal(await restart.isDisabled(),true);
      assert.equal(await select.locator('option').count(),3);
      await page.goto(origin+'android/');
      await page.waitForFunction(()=>!document.getElementById('abrirUltima').disabled);
      await tocar(page.locator('#abrirUltima'));
      await label(hashB);
      assert.deepEqual([errores,ajenas],[[],[]]);
      console.log('APKC_SHARED_ANDROID_OWNER_DIGEST_BACK_FULLSCREEN_RESTART_CLOSE_OK touch='+mobile);
      await context.close();
    }
  } finally { await browser?.close(); await new Promise(resolve=>server.close(resolve)); }
})().catch(error=>{ console.error(error); process.exitCode=1; });
