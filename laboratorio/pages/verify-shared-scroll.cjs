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
const hashA=createHash("sha256").update(original).digest("hex");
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
        window.pulsos=[];
        const WorkerReal=Worker;
        window.Worker=class extends WorkerReal {
          constructor(url,...args){ super(url,...args); if(String(url).endsWith('/vendor/hospedador.js'))window.workersAndroid++; }
          postMessage(m,...a){if(m?.args?.includes("--pulsar"))pulsos.push(m.args[m.args.indexOf("--pulsar")+1]);return super.postMessage(m,...a);}
        };
        const proto=CanvasRenderingContext2D.prototype,real=proto.fillText,clear=proto.clearRect;
        proto.clearRect=function(...a){if(this.canvas.getAttribute("aria-label")==="Pantalla Android compartida")dibujado.clear();return clear.apply(this,a);};
        CanvasRenderingContext2D.prototype.fillText=function(text,x,y,...rest){
          if(this.canvas.getAttribute('aria-label')==='Pantalla Android compartida'){
            const m=this.measureText(String(text));if(this.textAlign==="left"||this.textAlign==="start")x+=m.width/2;
            y+=(m.actualBoundingBoxDescent-m.actualBoundingBoxAscent)/2;
            const p=new DOMPoint(x,y).matrixTransform(this.getTransform());
            window.dibujado.set(String(text),[p.x/this.canvas.width,p.y/this.canvas.height]);
          }
          return real.call(this,text,x,y,...rest);
        };
      });
      await page.goto(origin+'android/');
      const status=page.locator('#apk-activa'), select=page.locator('#instaladas');
      const label=hash=>page.waitForFunction(h=>document.querySelector('#apk-activa').textContent.includes(h.slice(0,8)),hash);
      await page.locator('#apk').setInputFiles({name:"list.apk",mimeType:'application/vnd.android.package-archive',buffer:original});
      await label(hashA);
      await page.waitForFunction(()=>document.querySelector('#vista-previa').getAttribute('aria-busy') === 'false');
      assert(await page.locator('#superficie-compartida').isHidden());
      await page.goto(origin+'android/?superficie=1'+(mobile?'&fullscreen-fallback=1':''));
      await page.waitForFunction(()=>document.querySelector('#instaladas').options.length===2);
      assert.equal(await page.locator('iframe').count(),0);
      const panel=page.locator('#montaje-compartido'), canvas=panel.locator('canvas');
      const open=panel.getByRole('button',{name:'Abrir APK',exact:true});
      const back=panel.getByRole('button',{name:'Atrás Android',exact:true});
      const close=panel.getByRole('button',{name:'Cerrar Android',exact:true});
      const restart=panel.getByRole('button',{name:'Reiniciar Android',exact:true});
      assert.equal(await restart.isDisabled(),true);
      const tocar=async l=>mobile?l.tap():l.click();
      assert(await page.locator('#vista-previa').isHidden());
      await select.selectOption(hashA);await tocar(open);await label(hashA);
      await page.waitForFunction(()=>[...dibujado.keys()].some(k=>/^Fila 0:/i.test(k)));
      await canvas.scrollIntoViewIfNeeded();
      const offset=()=>canvas.evaluate(c=>c.__espacio?.desplazamiento);
      const row=()=>page.evaluate(()=>[...dibujado.entries()].map(([name,xy])=>[name.match(/^Fila (\d+):/i)?.[1],xy]).filter(([i,[x,y]])=>i!==undefined&&x>0&&x<1&&y>.15&&y<.75).sort((a,b)=>a[1][1]-b[1][1])[0]);
      const inicio=await row();assert(inicio);
      assert.equal(await offset(),0);
      const b=await canvas.boundingBox(),x=b.x+b.width*.5,y=b.y+b.height*.75,delta=b.height*.55;
      if(mobile){
        const cd=await context.newCDPSession(page),send=(type,yy)=>cd.send("Input.dispatchTouchEvent",{type,touchPoints:type==="touchEnd"?[]:[{x,y:yy}]});
        await send("touchStart",y);await send("touchMove",y-delta/2);await send("touchMove",y-delta);await send("touchEnd");await cd.detach();
      }else{
        await page.mouse.move(x,y);await page.mouse.down();await page.mouse.move(x,y-delta,{steps:6});await page.mouse.up();
      }
      await page.waitForFunction(()=>document.querySelector("#montaje-compartido canvas").__espacio?.desplazamiento>0);
      const after=await offset();
      assert.deepEqual(await page.evaluate(()=>pulsos),[]);
      if(!mobile){
        await page.mouse.move(x,b.y+b.height*.5);await page.mouse.wheel(0,b.height*.3);
        await page.waitForFunction(prev=>document.querySelector("#montaje-compartido canvas").__espacio?.desplazamiento>prev,after);
      }
      if(process.env.APKC_VERIFICAR_MARCO){
        const antes=await offset(),workers=await page.evaluate(()=>workersAndroid);
        const marco=panel.locator(".apkc-marco-visual");
        await tocar(panel.locator(".apkc-selector-marco-compacto summary"));
        await tocar(panel.getByRole("button",{name:"Girar marco",exact:true}));
        await page.waitForFunction(()=>{const m=document.querySelector("#montaje-compartido .apkc-marco-visual").getBoundingClientRect();return m.width>m.height;});
        assert.equal(await offset(),antes);
        await tocar(panel.locator(".apkc-selector-marco-compacto summary"));
        const controles=panel.locator(".apkc-controles-marco");
        await controles.getByLabel("Tamaño del marco",{exact:true}).selectOption("personalizado");
        await controles.getByLabel("Ancho",{exact:true}).fill("600");
        await controles.getByLabel("Alto",{exact:true}).fill("960");
        await tocar(controles.getByRole("button",{name:"Aplicar",exact:true}));
        await page.waitForFunction(()=>{const m=document.querySelector("#montaje-compartido .apkc-marco-visual").getBoundingClientRect();return Math.abs(m.width/m.height-600/960)<.004;});
        for(const width of [320,360,600]){
          await page.setViewportSize({width,height:900});
          await page.waitForFunction(w=>{const c=document.querySelector("#montaje-compartido canvas"),m=c.parentElement.getBoundingClientRect(),b=c.getBoundingClientRect();return m.width<=w&&Math.abs(m.width/m.height-600/960)<.004&&b.width<=m.width+.15&&b.height<=m.height+.15;},width);
          const m=await marco.boundingBox(),c=await canvas.boundingBox();
          assert(c&&m&&c.width>0&&c.height>0);
          assert(Math.abs(c.width/c.height-360/640)<.004,{c,m});
          assert.equal(await offset(),antes);
        }
        assert.equal(await page.evaluate(()=>workersAndroid),workers,"frame must not restart guest");
        assert.deepEqual(await page.evaluate(()=>pulsos),[]);
        await canvas.scrollIntoViewIfNeeded();
      }
      const antes=await offset(),visible=await row();
      assert(visible&&Number(visible[0])>Number(inicio[0]),JSON.stringify({inicio,visible,antes}));
      const dims=await canvas.boundingBox(),px=dims.x+dims.width*visible[1][0],py=dims.y+dims.height*visible[1][1];
      if(mobile)await page.touchscreen.tap(px,py);else await page.mouse.click(px,py);
      await page.waitForFunction(i=>[...dibujado.keys()].some(k=>k==="Elegido "+i),visible[0]);
      assert.equal(await offset(),antes);
      await tocar(restart);
      await page.waitForFunction(()=>document.querySelector("#montaje-compartido canvas").__espacio?.desplazamiento===0);
      assert.deepEqual([errores,ajenas],[[],[]]);
      console.log("Emulator saved surface: real BaseAdapter scroll, row "+visible[0]+", restart; touch="+mobile);
      await context.close();
    }
  } finally { await browser?.close(); await new Promise(resolve=>server.close(resolve)); }
})().catch(error=>{ console.error(error); process.exitCode=1; });
