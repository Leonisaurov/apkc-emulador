// Real Android Pages route + WASM + OPFS. Pass a built site directory or
// an already-served loopback route, plus an authored Contador fixture.
const {chromium} = require('playwright');
const assert = require('node:assert/strict'), crypto = require('node:crypto'), fs = require('node:fs');
const http=require('node:http'),path=require('node:path');
const [siteOrOrigin, apk] = process.argv.slice(2);
const prefix = '/apkc-emulador/';
let origin=siteOrOrigin, server;
assert(apk);
if (!/^http:\/\/127\.0\.0\.1:\d+\/apkc-emulador\/$/.test(origin||'')) {
  const site=fs.realpathSync(siteOrOrigin);
  const mime={'.js':'text/javascript','.mjs':'text/javascript','.html':'text/html',
    '.css':'text/css','.wasm':'application/wasm','.json':'application/json'};
  server=http.createServer((req,res)=>{
    const u=new URL(req.url,'http://127.0.0.1');
    if(req.method!=='GET'||!u.pathname.startsWith(prefix))return res.writeHead(404).end();
    let rel=u.pathname.slice(prefix.length);if(!rel||rel.endsWith('/'))rel+='index.html';
    const f=path.resolve(site,rel);if(!f.startsWith(site+path.sep))return res.writeHead(404).end();
    try {
      const bytes=fs.readFileSync(f);
      res.writeHead(200,{'Content-Type':mime[path.extname(f)]||'application/octet-stream'}).end(bytes);
    } catch {res.writeHead(404).end();}
  });
}
(async () => {
  let browser;
  try {
    if(server){
      await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
      origin='http://127.0.0.1:'+server.address().port+prefix;
    }
    browser = await chromium.launch({executablePath: process.env.CHROME || undefined,args:['--disable-dev-shm-usage']});
    for (const mobile of [false, true]) {
      const page = await browser.newPage({viewport:{width:mobile?390:1040,height:844},hasTouch:mobile,isMobile:mobile});
      const errors=[];
      page.on('pageerror', error => errors.push(String(error)));
      await page.addInitScript(mobile=>{
        const original=Worker;
        window.workerAndroid=0;
        window.Worker=class extends original {
          constructor(...args) {
            super(...args);
            if(String(args[0]).includes('/vendor/hospedador.js')) window.workerAndroid++;
          }
        };
        if(mobile) Element.prototype.requestFullscreen=function(){
          return Promise.reject(new DOMException('Fullscreen disabled by test','NotAllowedError'));
        };
      },mobile);
      await page.route('**/*',r=>r.request().method()==='GET'&&r.request().url().startsWith(origin)?r.continue():r.abort());
      await page.goto(origin+'android/');
      await page.waitForFunction(() => crossOriginIsolated && !!navigator.serviceWorker.controller &&
        typeof document.querySelector('#apk')?.onchange==='function' &&
        document.querySelector('#vista-previa')?.getAttribute('aria-busy')==='false');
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
      await page.waitForFunction(() => (labels.has('Pulsos: 0')||labels.has('0')) && document.querySelector('canvas').getAttribute('aria-busy')==='false');
      const canvas=page.locator('#vista-previa');
      const attrs=()=>canvas.evaluate(c=>[c.dataset.sesion,c.dataset.instanciasSesion]);
      const initial=await attrs();
      assert(initial[0]&&initial[1]==='1');
      const digest=crypto.createHash('sha256').update(fs.readFileSync(apk)).digest('hex');
      assert.equal(await page.locator('#instaladas option').nth(1).getAttribute('value'),digest);
      async function bump(n) {
        const [x,y]=await page.evaluate(()=>labels.get('PULSAR')||labels.get('SUMAR'));
        const b=await canvas.boundingBox(), X=b.x+b.width*x, Y=b.y+b.height*y;
        if(mobile) await page.touchscreen.tap(X,Y); else await page.mouse.click(X,Y);
        await page.waitForFunction(n=>labels.has('Pulsos: '+n)||labels.has(String(n)),n);
      }
      await bump(1);
      const button=page.locator('#completa');
      assert.equal(await button.count(),1);
      const press=()=>mobile?button.tap():button.press('Enter');
      await press();
      await page.waitForFunction(mobile=>document.querySelector('#completa').getAttribute('aria-pressed')==='true' &&
        (mobile?document.body.classList.contains('previa-expandida'):!!document.fullscreenElement),mobile);
      assert.deepEqual(await attrs(),initial);
      assert(await page.evaluate(()=>labels.has('Pulsos: 1')||labels.has('1')));
      if(mobile) await page.keyboard.press('Escape'); else await press();
      await page.waitForFunction(()=>document.querySelector('#completa').getAttribute('aria-pressed')==='false' && document.fullscreenElement===null);
      await bump(2);
      assert.deepEqual(await attrs(),initial);
      // Unit-level composition/lifetime on real DOM without an extra guest.
      assert.equal(await page.evaluate(()=>workerAndroid),1);
      const lifecycle=await page.evaluate(async()=>{
        const {montarAndroidPredeterminado}=await import('./shared-emulator.mjs');
        const root=document.createElement('section'), canvas=document.createElement('canvas');
        const back=document.createElement('button');
        root.append(back,canvas); document.body.append(root);
        const calls={act:0,unsub:0,paint:0};
        const args={canvas,raizControles:root,visor:{pintar(){calls.paint++;return {valida:true,ancho:20,alto:20};}},
          controles:{state:{read:()=>({enabled:{back:true}}),subscribe:()=>()=>calls.unsub++},
            actions:{back:()=>calls.act++}}, interfaz:{existing:{back}}};
        const c=montarAndroidPredeterminado(args);c.pintar({});
        let duplicado=false;try{montarAndroidPredeterminado(args);}catch{duplicado=true;}
        back.click(); await Promise.resolve();
        root.remove(); back.click(); await Promise.resolve();
        c.dispose();c.dispose();back.click();c.pintar({});
        return {calls,duplicado,frame:c.dibujo()};
      });
      assert.deepEqual(lifecycle,{calls:{act:1,unsub:1,paint:1},duplicado:true,frame:null});
      assert.deepEqual(errors,[]);
      await page.close();
      console.log('PAGES_SHARED_CONTROL_REAL_FULLSCREEN_OPFS_SESSION_OK',mobile?'touch':'desktop');
    }
  } finally { await browser?.close(); if(server?.listening)await new Promise(resolve=>server.close(resolve)); }
})().catch(e=>{console.error(e);process.exitCode=1;});
