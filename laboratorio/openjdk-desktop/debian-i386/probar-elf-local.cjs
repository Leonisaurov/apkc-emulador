'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const crypto=require('node:crypto');
const {spawn}=require('node:child_process');
const {resolve}=require('node:path');
const {chromium}=require('playwright');
const [dist, input, wm]=process.argv.slice(2);
assert(dist&&input,'Usage: node probar-elf-local.cjs DIST ALLOWLISTED_ELF [twm]');
const server=spawn('python3',[resolve(__dirname,'../../servir.py'),resolve(dist),'--port','0'],{stdio:['ignore','pipe','inherit']});
const trusted=fs.readFileSync(input), changed=Buffer.from(trusted);
changed[changed.length-1]^=1;
const digest=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
(async()=>{
  const url=await new Promise((r,j)=>{
    server.stdout.once('data',s=>r(s.toString().trim()));server.once('error',j);
  });
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  try {
    for (const sample of [{bytes:trusted},{bytes:changed,guestReject:true}]) {
      const page=await browser.newPage({viewport:{width:1100,height:900}}), errors=[], denied=[], ws=[], seen=[];
      page.on('pageerror',e=>errors.push(e.message));page.on('websocket',s=>ws.push(s.url()));
      await page.route('**/*',async r=>{
        const request=r.request();
        if (!request.url().startsWith(url)||request.method()!=='GET'||request.postData()!==null) {
          denied.push(request.url()); return r.abort();
        }
        seen.push(request.url());
        if (sample.guestReject&&request.url().endsWith('/sizes')) {
          const response=await r.fetch(), info=await response.json();
          info.elfSha256=digest(changed); // host-side profile lies; fixed guest pin must still reject.
          return r.fulfill({json:info});
        }
        return r.continue();
      });
      await page.goto(url);
      await page.getByRole('link',{name:'Java de escritorio'}).click();
      await page.getByLabel('Formato').selectOption('elf');
      const button=page.getByRole('button',{name:'Abrir ELF'}), status=page.getByRole('status');
      const choose=bytes=>page.getByLabel('ELF local').setInputFiles({name:'trusted.elf',mimeType:'application/x-elf',buffer:bytes});
      if(!sample.guestReject) {
        await choose(changed);
        await button.click();
        await status.getByText(/no coincide con el binario aprobado/).waitFor();
        assert(!seen.some(x=>/libv86\.js|guest-disk/.test(x)));
        console.log('ELF_CHANGED_BYTE_REFUSED_BEFORE_VM_OK');
      }
      await choose(sample.bytes);
      await button.click();
      const canvas=page.getByLabel('Pantalla de OpenJDK');
      if(sample.guestReject) {
        await status.getByText(/huésped rechazó el ejecutable/).waitFor({timeout:210000});
        assert(!await canvas.isVisible());
        assert(!(await page.evaluate(()=>window.serial)).includes('APKC_LOCAL_ELF_ADMITTED_PINNED_COPY'));
        console.log('ELF_FALSE_BROWSER_PROFILE_REFUSED_BY_READONLY_GUEST_PIN_OK');
      } else {
        await status.getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
        const trace=await page.evaluate(()=>window.serial);
        for(const word of ['APKC_LOCAL_JAR_NIC_FREE', 'APKC_LOCAL_JAR_CD_READ_ONLY', 'APKC_LOCAL_ELF_SHA256 '+digest(trusted),
          'APKC_LOCAL_ELF_ADMITTED_PINNED_COPY','APKC_LOCAL_ELF_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_WINDOW_MAPPED']) {
          assert(trace.includes(word),word+' missing');
        }
        if (wm==="twm") assert(trace.includes('APKC_LOCAL_ELF_TWM_STARTED'));
        const pixel=async (at,rgb)=>{
          for(let i=0;;i++) {
            try {
              await page.waitForFunction(([at,rgb])=>Array.from(document.querySelector('#openjdk').getContext('2d')
                .getImageData(...at,1,1).data).join()===rgb.join(),[at,[...rgb,255]],{timeout:9500});
              return;
            } catch(error) {
              if(i>=5)throw error;
              await page.getByRole('button',{name:'Actualizar pantalla'}).click();
            }
          }
        };
        const main=[140,112],dialog=[430,220];
        const inputKey = async (at,key) => {
          const before=await page.evaluate(()=>window.frames);
          await canvas.click({position:{x:at[0],y:at[1]}});
          await page.waitForFunction(previous=>window.frames>previous,before,{timeout:35000});
          await canvas.press(key);
        };
        await pixel(main,[36,78,196]);
        if(wm==="twm"){
          await inputKey(main,'a');
          await pixel(main,[131,46,199]);
          const background=await page.evaluate(at=>Array.from(document.querySelector('#openjdk').getContext('2d')
            .getImageData(...at,1,1).data).slice(0,3),dialog);
          await inputKey(main,'Enter');
          await pixel(dialog,[195,75,33]);
          await inputKey(dialog,'b');
          await pixel(dialog,[40,126,174]);
          await inputKey(main,'c');
          await pixel(main,[54,161,69]);
          await pixel(dialog,[40,126,174]);
          await inputKey(dialog,'Enter');
          await pixel(dialog,background);
          await pixel(main,[54,161,69]);
          console.log('ELF_PICKER_TWM_REAL_KEY_FOCUS_DIALOG_AND_CLOSE_OK');
        }
        console.log('ELF_LOCAL_APPROVED_X11_REAL_WINDOW_AND_PIXELS_NO_UPLOAD_OK');
      }
      assert.deepEqual(errors,[]);assert.deepEqual(denied,[]);assert.deepEqual(ws,[]);
      await page.close();
    }
  } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;}).finally(()=>server.kill());
