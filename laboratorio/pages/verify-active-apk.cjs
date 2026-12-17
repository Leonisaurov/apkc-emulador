/* Test the packaged Android/Java workspace with two byte-distinct APKs of one package.
 * Usage: node verify-active-apk.cjs path/to/apkc-emulador synthetic.apk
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
    res.writeHead(200, {'Content-Type':mime[path.extname(file)] || 'application/octet-stream',
      'Cross-Origin-Opener-Policy':'same-origin', 'Cross-Origin-Embedder-Policy':'require-corp'});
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
      const page=await context.newPage();
      await page.goto('http://127.0.0.1:'+server.address().port+prefix);
      const android=page.frameLocator('iframe[title="Modo Android"]');
      const frame=()=>page.frames().find(f=>f.url().includes('/android/'));
      const tab=p=>page.getByRole('tab',{name:p});
      const canvas=android.locator('#vista-previa');
      const list=android.locator('#instaladas');
      const status=android.locator('#apk-activa');
      const label=hash=>frame().waitForFunction(h=>document.querySelector('#apk-activa').textContent.includes(h.slice(0,8)),hash);
      async function open(name,buffer,hash) {
        await android.locator('#apk').setInputFiles({name,mimeType:'application/vnd.android.package-archive',buffer});
        await label(hash);
        await frame().waitForFunction(() => document.querySelector('#vista-previa').getAttribute('aria-busy') === 'false');
      }
      await open('B.apk',version,hashB);
      const pkg=(await android.locator('#estado').innerText()).split(' · ')[0];
      await open('A.apk',original,hashA);
      await list.selectOption(hashB);
      const session=await canvas.getAttribute('data-sesion');
      assert.ok(session);
      assert.equal((await android.locator('#estado').innerText()).split(' · ')[0],pkg);
      const marked=()=>list.locator('option').evaluateAll(opts=>opts.filter(o=>o.text.startsWith('En ejecución ·')).map(o=>o.value));
      assert.deepEqual(await marked(),[hashA]);
      assert.equal(await list.inputValue(),hashB);
      const observarLienzo = () => {
        const c = document.querySelector('#vista-previa');
        const contexto = c.getContext('2d');
        window.__pausaAndroid = {pintadas:0, dimensiones:0};
        for (const nombre of ['fillRect','clearRect','fillText','drawImage']) {
          const base = contexto[nombre];
          contexto[nombre] = function(...args) {
            window.__pausaAndroid.pintadas++;
            return base.apply(this,args);
          };
        }
        new MutationObserver(cambios => {
          window.__pausaAndroid.dimensiones += cambios.length;
        }).observe(c,{attributes:true,attributeFilter:['width','height']});
      };
      await frame().evaluate(observarLienzo);
      const captura = () => frame().evaluate(() => {
        const c = document.querySelector('#vista-previa');
        return {width:c.width,height:c.height,...window.__pausaAndroid,oculto:document.hidden};
      });
      const antes = await captura();
      await tab('Java 8 JAR').click();
      // Parent tab switching is not document visibility, even on touch.
      // A resize must not clear/paint the off-screen Android surface.
      await page.setViewportSize({width:mobile ? 390 : 990,height:780});
      await page.evaluate(() => new Promise(ok => requestAnimationFrame(() => requestAnimationFrame(ok))));
      assert.deepEqual(await captura(),antes,'hidden Android must not repaint or reset the surface');
      await tab('Android APK').click();
      await frame().waitForFunction(antes => window.__pausaAndroid.pintadas > antes.pintadas,antes);
      assert.equal((await captura()).oculto,false);
      assert.equal(await canvas.getAttribute('data-sesion'),session);
      console.log('ANDROID_HIDDEN_NOT_PAINTED_SESSION_PRESERVED mobile='+mobile);
      assert.equal(await list.inputValue(),hashB);
      assert.deepEqual(await marked(),[hashA]);
      await android.locator('#abrirInstalada').click();
      await label(hashB);
      await frame().waitForFunction(() => document.querySelector('#vista-previa').getAttribute('aria-busy') === 'false');
      assert.notEqual(await canvas.getAttribute('data-sesion'),session);
      assert.deepEqual(await marked(),[hashB]);
      const sessionB=await canvas.getAttribute('data-sesion');
      await android.locator('#atrasAndroid').click();
      await frame().waitForFunction(() => document.querySelector('#vista-previa').getAttribute('aria-busy') === 'false');
      assert.equal(await canvas.getAttribute('data-sesion'),sessionB);
      assert.equal(await canvas.getAttribute('data-instancias-sesion'),'1');
      await list.selectOption(hashA);
      await android.locator('#reiniciar').click();
      await frame().waitForFunction(previous=>document.querySelector('#vista-previa').dataset.sesion!==previous &&
        document.querySelector('#vista-previa').getAttribute('aria-busy')==='false',sessionB);
      await label(hashB);
      assert.deepEqual(await marked(),[hashB]);
      assert.equal(await list.inputValue(),hashA);
      const activeSession=await canvas.getAttribute('data-sesion');
      const instances=await canvas.getAttribute('data-instancias-sesion');
      const frameVisible=()=>canvas.evaluate(c=>Boolean(c.width && c.height &&
        c.getContext('2d').getImageData(0,0,c.width,c.height).data.some((v,i)=>i%4===3 && v)));
      assert.equal(await frameVisible(),true);
      // A File retained from the picker can become unreadable or yield changed
      // bytes. Inject that condition only for the actual active File, not for
      // the guest/registry, and prove the original presentation survives it.
      for (const failure of ['modificada','no legible']) {
        await frame().evaluate(({failure,wrong})=>{
          const proto=File.prototype, read=proto.arrayBuffer;
          const propio=Object.getOwnPropertyDescriptor(proto,'arrayBuffer');
          window.restaurarLectura=()=>{if(propio)Object.defineProperty(proto,'arrayBuffer',propio);else delete proto.arrayBuffer;};
          Object.defineProperty(proto,'arrayBuffer',{configurable:true, value(){
            if (this.name!=='B.apk') return read.call(this);
            if (failure==='no legible') return Promise.reject(new DOMException('Archivo original no legible','NotReadableError'));
            return Promise.resolve(Uint8Array.from(wrong).buffer);
          }});
        },{failure,wrong:[...original]});
        try {
          await android.locator('#reiniciar').click();
          await frame().waitForFunction(()=>document.querySelector('#estado').textContent.startsWith('No se reinició:'));
          assert.match(await android.locator('#estado').textContent(),failure==='modificada'?/no coincide/:/no legible/);
          await label(hashB);
          assert.equal(await canvas.getAttribute('data-sesion'),activeSession);
          assert.equal(await canvas.getAttribute('data-instancias-sesion'),instances);
          assert.equal(await frameVisible(),true);
          assert.deepEqual(await marked(),[hashB]);
          assert.equal(await list.inputValue(),hashA);
        } finally { await frame().evaluate(()=>window.restaurarLectura()); }
      }
      await android.locator('#reiniciar').click();
      await frame().waitForFunction(previous=>document.querySelector('#vista-previa').dataset.sesion!==previous &&
        document.querySelector('#vista-previa').getAttribute('aria-busy')==='false',activeSession);
      await label(hashB);
      await list.selectOption(hashB);
      await android.locator('#cerrar').click();
      assert.equal(await status.textContent(),'');
      assert.deepEqual(await marked(),[]);
      assert.equal(await list.inputValue(),hashB);
      await page.reload();
      await android.locator('#abrirUltima').waitFor();
      await frame().waitForFunction(() => !document.querySelector('#abrirUltima').disabled);
      assert.equal(await status.textContent(),'');
      await android.locator('#abrirUltima').click();
      await label(hashB);
      await frame().waitForFunction(() => document.querySelector('#vista-previa').getAttribute('aria-busy') === 'false');
      await android.locator('#apk').setInputFiles({name:'invalid.apk',mimeType:'application/vnd.android.package-archive',buffer:Buffer.from('FAIL')});
      await frame().waitForFunction(() => document.querySelector('#estado').textContent.includes('cabecera ZIP'));
      assert.equal(await status.textContent(),'');
      assert.deepEqual(await marked(),[]);
      assert.equal(await list.locator('option').count(),3);
      console.log('APKC_ACTIVE_APK_DIGEST_PAGES_OK mobile=' + mobile);
      await context.close();
    }
  } finally { await browser?.close(); await new Promise(resolve=>server.close(resolve)); }
})().catch(error=>{ console.error(error); process.exitCode=1; });
