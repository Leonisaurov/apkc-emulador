// Real Android Pages route + WASM + OPFS. Pass a site already served on
// loopback, plus the public synthetic Contador APK (same fixture as smoke.py).
const {chromium} = require('playwright');
const assert = require('node:assert/strict'), crypto = require('node:crypto'), fs = require('node:fs');
const [origin, apk] = process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+\/apkc-emulador\/$/.test(origin));
assert(apk);
(async () => {
  const browser = await chromium.launch({executablePath: process.env.CHROME || undefined});
  try {
    for (const mobile of [false, true]) {
      const page = await browser.newPage({viewport:{width:mobile?390:1040,height:844},hasTouch:mobile,isMobile:mobile});
      const errors=[];
      page.on('pageerror', error => errors.push(String(error)));
      await page.goto(origin+'android/');
      await page.waitForFunction(() => crossOriginIsolated && !!navigator.serviceWorker.controller);
      assert.equal(await page.locator('iframe').count(), 0);
      await page.evaluate(() => {
        window.labels=new Map();
        const p=CanvasRenderingContext2D.prototype, fill=p.fillText, clear=p.clearRect;
        p.clearRect=function(...args){
          if(this.canvas.id==='vista-previa')labels.clear();
          return clear.apply(this,args);
        };
        p.fillText=function(t,x,y,...args){
          if(this.canvas.id==='vista-previa'){
            const m=this.getTransform(), w=this.measureText(String(t));
            x+=this.textAlign==='right'||this.textAlign==='end'?-w.width/2:this.textAlign==='center'?0:w.width/2;
            y+=(w.actualBoundingBoxDescent-w.actualBoundingBoxAscent)/2;
            labels.set(t,[(m.a*x+m.c*y+m.e)/this.canvas.width,(m.b*x+m.d*y+m.f)/this.canvas.height]);
          }
          return fill.call(this,t,x,y,...args);
        };
      });
      await page.locator('#apk').setInputFiles(apk);
      await page.waitForFunction(() => labels.has('Pulsos: 0') && document.querySelector('canvas').getAttribute('aria-busy')==='false');
      const canvas=page.locator('#vista-previa');
      const attrs=()=>canvas.evaluate(c=>[c.dataset.sesion,c.dataset.instanciasSesion]);
      const initial=await attrs();
      assert(initial[0]&&initial[1]==='1');
      const digest=crypto.createHash('sha256').update(fs.readFileSync(apk)).digest('hex');
      assert.equal(await page.locator('#instaladas option').nth(1).getAttribute('value'),digest);
      async function bump(n) {
        const [x,y]=await page.evaluate(()=>labels.get('PULSAR'));
        const b=await canvas.boundingBox(), X=b.x+b.width*x, Y=b.y+b.height*y;
        if(mobile) await page.touchscreen.tap(X,Y); else await page.mouse.click(X,Y);
        await page.waitForFunction(want=>labels.has(want),'Pulsos: '+n);
      }
      await bump(1);
      const button=page.locator('#completa');
      assert.equal(await button.count(),1);
      const press=()=>mobile?button.tap():button.click();
      await press();
      await page.waitForFunction(()=>document.querySelector('#completa').getAttribute('aria-pressed')==='true' && !!document.fullscreenElement);
      assert.deepEqual(await attrs(),initial);
      assert(await page.evaluate(()=>labels.has('Pulsos: 1')));
      await press();
      await page.waitForFunction(()=>document.querySelector('#completa').getAttribute('aria-pressed')==='false' && document.fullscreenElement===null);
      await bump(2);
      assert.deepEqual(await attrs(),initial);
      assert.deepEqual(errors,[]);
      await page.close();
      console.log('PAGES_SHARED_CONTROL_REAL_FULLSCREEN_OPFS_SESSION_OK',mobile?'touch':'desktop');
    }
  } finally { await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
