'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {spawn}=require('node:child_process');
const {resolve}=require('node:path');
const {chromium}=require('playwright');
const [dist, fixtures, only]=process.argv.slice(2);
assert(dist&&fixtures,'Usage: node probar-classpath-chromium.cjs DIST FIXTURES [positive|missing|remote|nested]');
const server=spawn('python3',[resolve(__dirname,'../../servir.py'),resolve(dist),'--port','0'],
  {stdio:['ignore','pipe','inherit']});
const sample=(name, source=name)=>({name,mimeType:'application/java-archive',
  buffer:fs.readFileSync(resolve(fixtures,source))});
(async()=>{
  const url=await new Promise((ok,fail)=>{server.stdout.once('data',s=>ok(s.toString().trim()));server.once('error',fail);});
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  try{
    for (const test of [
      {id:'positive',app:'thin.jar',deps:[sample('palette.jar')]},
      {id:'missing',app:'thin.jar',deps:[]},
      {id:'remote',app:'foreign.jar',deps:[]},
      {id:'nested',app:'thin.jar',deps:[sample('palette.jar','transitive.jar')]},
    ]) {
      if(only&&test.id!==only)continue;
      const page=await browser.newPage({viewport:{width:1100,height:900}}), errors=[], denied=[], ws=[];
      page.on('pageerror',e=>errors.push(e.message));page.on('websocket',w=>ws.push(w.url()));
      await page.route('**/*',r=>{
        const q=r.request(); if(q.url().startsWith(url)&&q.method()==='GET'&&q.postData()===null)return r.continue();
        denied.push(q.url());return r.abort();
      });
      try {
        await page.goto(url);
        await page.getByRole('link',{name:'Java de escritorio'}).click();
        await page.getByLabel('JAR local',{exact:true}).setInputFiles(sample(test.app));
        await page.getByLabel('Bibliotecas JAR (opcional)').setInputFiles(test.deps);
        await page.getByRole('button',{name:'Abrir JAR'}).click();
        const ready=page.getByRole('status');
        const canvas=page.getByLabel('Pantalla de OpenJDK');
        if(test.id==='positive') {
          await ready.getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
          const trace=await page.evaluate(()=>window.serial);
          for(const word of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
            'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_LOCAL_LIBRARIES 1']) assert(trace.includes(word),word);
          const pixel=async rgb=>{
            for(let i=0;;i++){
              try {
                return await page.waitForFunction(rgb=>Array.from(document.querySelector('#openjdk').getContext('2d')
                  .getImageData(300,250,1,1).data).join()===rgb.join(),[...rgb,255],{timeout:9000});
              } catch(err) {
                if(i>=5)throw err;
                await page.getByRole('button',{name:'Actualizar pantalla'}).click();
              }
            }
          };
          await pixel([35,94,184]); // Java 8 library deliberately uses a different color.
          await canvas.click({position:{x:275,y:70}});
          await pixel([19,138,85]);
          console.log('OPENJDK17_BROWSER_THIN_JAR_LOCAL_MULTIRELEASE_LIBRARY_AND_REAL_CLICK_OK');
        } else {
          await ready.getByText(/rechazó el archivo.*bibliotecas/).waitFor({timeout:210000});
          assert(!await canvas.isVisible());
          const trace=await page.evaluate(()=>window.serial);
          assert(trace.includes('APKC_LOCAL_JAR_REJECTED bundle')&&!trace.includes('STARTED_AS_UID_1000'));
          console.log('OPENJDK_BROWSER_LOCAL_CLASSPATH_REFUSED_BEFORE_EXECUTION',test.id);
        }
        assert.deepEqual(errors,[]);assert.deepEqual(denied,[]);assert.deepEqual(ws,[]);
      } catch(error){
        console.error(await page.evaluate(()=>[window.serial?.slice(-4400),window.frames,document.querySelector('#status')?.textContent]));
        throw error;
      } finally {await page.close();}
    }
  } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;}).finally(()=>server.kill());
