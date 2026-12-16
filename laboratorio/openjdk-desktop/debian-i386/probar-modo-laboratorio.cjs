'use strict';
// CI/local black-box test: starts the same server as the manual workflow.
const assert = require('node:assert/strict');
const { spawn } = require('node:child_process');
const { resolve } = require('node:path');
const { chromium } = require('playwright');
const [bare, ready, jar] = process.argv.slice(2);
assert(bare && ready && jar, 'Usage: node probar-modo-laboratorio.cjs DIST_WITHOUT_IMAGES DIST_WITH_IMAGES PAINTER_JAR');

async function withServer(dist, test) {
  const server = spawn('python3', [resolve(__dirname,'../../servir.py'), resolve(dist), '--port', '0'],
    {stdio:['ignore','pipe','inherit']});
  try {
    const url = await new Promise((ok, fail) => {
      server.stdout.once('data', s => ok(s.toString().trim()));
      server.once('error',fail);
      server.once('exit',code => fail(new Error('Local server exited: '+code)));
    });
    await test(url);
  } finally { server.kill(); }
}
(async () => {
  const browser = await chromium.launch({executablePath:process.env.CHROME || undefined,args:['--disable-background-networking']});
  try {
    for (const [dist, hasImages] of [[bare,false],[ready,true]]) {
      await withServer(dist, async url => {
        const page = await browser.newPage({viewport:{width:1100,height:900}});
        const requests=[], unexpected=[], pageErrors=[];
        page.on('pageerror',e=>pageErrors.push(e.message));
        page.on('websocket',w=>unexpected.push(w.url()));
        await page.route('**/*',route=>{
          const r=route.request();
          if (!r.url().startsWith(url) || r.method() !== 'GET' || r.postData() !== null) {
            unexpected.push(r.url()); return route.abort();
          }
          requests.push(new URL(r.url()).pathname);
          return route.continue();
        });
        try {
          await page.goto(url);
          assert(await page.getByRole('button',{name:'Abrir APK'}).isVisible());
          assert(await page.getByRole('link',{name:'Consola Java (vista previa)'}).isVisible());
          await page.getByRole('link',{name:'Java de escritorio'}).click();
          const button=page.getByRole('button',{name:'Abrir JAR'});
          if (!hasImages) {
            await page.getByRole('status').getByText(/No está preparada la imagen local de Java/).waitFor();
            assert(await button.isDisabled());
            console.log('LAB_JAVA_DESKTOP_UNAVAILABLE_LINK_OK');
          } else {
            await page.getByRole('status').getByText(/Selecciona un JAR/).waitFor();
            assert(await button.isEnabled());
          }
          for(const n of ['/guest-kernel','/guest-initrd','/guest-disk','/libv86.js','/v86.wasm']){
            assert(!requests.includes('/java-desktop'+n));
          }
          if (hasImages) {
            const disk=new URL('java-desktop/guest-disk',url);
            assert.equal((await fetch(disk)).status,416);
            assert.equal((await fetch(disk,{headers:{Range:'bytes=0-1048576'}})).status,416);
            const ranged=await fetch(disk,{headers:{Range:'bytes=0-511'}});
            assert.equal(ranged.status,206);
            assert.equal((await ranged.arrayBuffer()).byteLength,512);
            assert.equal((await fetch(disk,{method:'POST',body:'not a JAR'})).status,501);
            await page.getByLabel('JAR local').setInputFiles(jar);
            await button.click();
            await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:230000});
            const canvas=page.getByLabel('Pantalla de OpenJDK');
            const pixel=rgb=>page.waitForFunction(expected=>{
              const c=document.getElementById('openjdk');
              return Array.from(c.getContext('2d').getImageData(300,250,1,1).data).join(',') === expected;
            }, rgb.join(','), {timeout:8000});
            for(let i=0;;i++) {
              try { await pixel([21,71,181,255]); break; }
              catch(error) {
                if(i>=9)throw error;
                await page.getByRole('button',{name:'Actualizar pantalla'}).click();
              }
            }
            await canvas.click({position:{x:280,y:70}});
            for (let i=0;;i++) {
              try { await pixel([71,181,21,255]); break; }
              catch(error) {
                if(i>=3)throw error;
                await page.getByRole('button',{name:'Actualizar pantalla'}).click();
              }
            }
            console.log('LAB_JAVA_DESKTOP_LINK_REAL_JAR_CLICK_NO_UPLOAD_OK');
          }
          assert.deepEqual(pageErrors,[]);
          assert.deepEqual(unexpected,[]);
        } catch(error) {
          console.error(await page.evaluate(()=>({transcript:window.serial?.slice(-6500),frames:window.frames,status:document.querySelector("#status")?.textContent})));
          throw error;
        } finally { await page.close(); }
      });
    }
  } finally { await browser.close(); }
})().catch(error=>{ console.error(error); process.exitCode=1; });
