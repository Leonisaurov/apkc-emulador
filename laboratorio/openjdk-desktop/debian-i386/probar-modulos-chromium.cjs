'use strict';
const assert=require('node:assert/strict');
const {spawn}=require('node:child_process');
const {resolve}=require('node:path');
const {chromium}=require('playwright');
const [dist, fixtures, ordinary, only]=process.argv.slice(2);
assert(dist&&fixtures&&ordinary,'Usage: node probar-modulos-chromium.cjs DIST FIXTURES SINGLE_JAR [gui|cli|reject|ordinary]');
const server=spawn('python3',[resolve(__dirname,'../../servir.py'),resolve(dist),'--port','0'],
  {stdio:['ignore','pipe','inherit']});
(async()=>{
  const base=await new Promise((ok,reject)=>{
    server.stdout.once('data',x=>ok(x.toString().trim()));server.once('error',reject);
  });
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  try {
    for(const id of ['gui','cli','reject','ordinary']){
      if(only&&only!==id)continue;
      const page=await browser.newPage({viewport:{width:1100,height:900}});
      const errors=[],deny=[],ws=[];
      page.on('pageerror',e=>errors.push(e.message));page.on('websocket',s=>ws.push(s.url()));
      await page.route('**/*',r=>{
        const q=r.request();
        if(q.url().startsWith(base)&&q.method()==='GET'&&q.postData()===null)return r.continue();
        deny.push(q.url());return r.abort();
      });
      try {
        await page.goto(new URL('java-desktop/',base).href);
        if(id==='cli') await page.getByLabel('Formato').selectOption('terminal');
        const jar=id==='ordinary'?ordinary:resolve(fixtures,id==='reject'?'no-module-main.jar':id+'.jar');
        await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
        await page.getByRole('button',{name:id==='cli'?/Abrir.*consola/:/Abrir JAR/}).click();
        const status=page.getByRole('status');
        const canvas=page.getByLabel('Pantalla de OpenJDK');
        const trace=()=>page.evaluate(()=>window.serial||'');
        if(id==='reject'){
          await status.getByText(/rechazó el archivo.*(?:módulo|bibliotecas)/).waitFor({timeout:175000});
          assert(!await canvas.isVisible());
          assert(!(await trace()).includes('STARTED_AS_UID_1000'));
          console.log('OPENJDK17_BROWSER_MODULE_WITHOUT_MAIN_REJECTED_BEFORE_EXECUTION_OK');
        }else if(id==='cli'){
          const terminal=page.getByRole('region',{name:'Terminal Java'});
          await terminal.getByText(/JPMS>/).waitFor({timeout:175000});
          const input=page.getByLabel('Escribir en la consola',{exact:true});
          await input.fill('qué');
          await page.getByRole('button',{name:'Enviar texto'}).click();
          await page.locator('#terminal-enter').click();
          await terminal.getByText(/example\.commandline\s+qué/).waitFor();
          assert(!(await trace()).includes('X11'));
          assert((await trace()).includes('APKC_LOCAL_JAR_MODULE example.commandline'));
          console.log('OPENJDK17_BROWSER_JPMS_DESCRIPTOR_ONLY_PTY_UTF8_OK');
        }else{
          await status.getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:200000});
          if(id==='gui')assert((await trace()).includes('APKC_LOCAL_JAR_MODULE example.desktoppulse'));
          else assert(!(await trace()).includes('APKC_LOCAL_JAR_MODULE '));
          const pixel=async rgb=>{
            for(let i=0;;i++){
              try{
                await page.waitForFunction(rgb=>Array.from(document.querySelector('#openjdk').getContext('2d')
                   .getImageData(300,250,1,1).data).join()===[...rgb,255].join(),rgb,{timeout:9500});
                return;
              }catch(e){
                if(i>=5)throw e;
                await page.getByRole('button',{name:'Actualizar pantalla'}).click();
              }
            }
          };
          await pixel(id==='ordinary'?[21,71,181]:[19,82,176]);
          await canvas.click({position:{x:280,y:70}});
          await pixel(id==='ordinary'?[71,181,21]:[152,50,114]);
          console.log(id==='ordinary'?'OPENJDK17_BROWSER_PLAIN_JAR_REGRESSION_OK':
            'OPENJDK17_BROWSER_JPMS_DESCRIPTOR_ONLY_SWING_CLICK_OK');
        }
        const boundary=await trace();
        for(const x of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK']){
          assert(boundary.includes(x),x);
        }
        assert.deepEqual(errors,[]);assert.deepEqual(deny,[]);assert.deepEqual(ws,[]);
      }catch(e){
        console.error(id,await page.evaluate(()=>[window.serial?.slice(-5000),document.querySelector('#status')?.textContent]));
        throw e;
      }finally{await page.close();}
    }
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>server.kill());
