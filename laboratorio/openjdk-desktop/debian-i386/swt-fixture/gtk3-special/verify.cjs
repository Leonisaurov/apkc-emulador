const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),crypto=require('node:crypto');
const [origin,jar]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)&&jar);
const pin=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 const denied=[],errors=[];
 page.on('pageerror',error=>errors.push(error.message));
 page.on('websocket',ws=>denied.push(ws.url()));
 await page.route('**/*',route=>{
   const r=route.request();
   if(r.method()==='GET'&&r.url().startsWith(origin+'/java-desktop/')&&r.postData()===null)return route.continue();
   denied.push(r.url());return route.abort();
 });
 const serial=()=>page.evaluate(()=>window.serial||'');
 const marker=(known)=>page.waitForFunction(x=>(window.serial||'').includes(x),known,{timeout:55000});
 const canvas=page.getByLabel('Pantalla de OpenJDK');
 const refresh=page.getByRole('button',{name:'Actualizar pantalla'});
 async function tap([x,y]){
   assert(x>=0&&x<640&&y>=0&&y<480);
   await canvas.scrollIntoViewIfNeeded();
   const rect=await canvas.boundingBox();assert(rect);
   await page.touchscreen.tap(rect.x+(x+.5)*rect.width/640,rect.y+(y+.5)*rect.height/480);
 }
 async function colors(){
   return canvas.evaluate(c=>{
     const px=c.getContext('2d').getImageData(0,0,640,480).data;
     const counts=[0,0,0]; // blue, red, green
     for(let i=0;i<px.length;i+=4){
       if(px[i+3]!==255)continue;
       if(px[i]===0&&px[i+1]===0&&px[i+2]===255)counts[0]++;
       if(px[i]===255&&px[i+1]===0&&px[i+2]===0)counts[1]++;
       if(px[i]===0&&px[i+1]===255&&px[i+2]===0)counts[2]++;
     }
     return counts;
   });
 }
 async function expectColors(expected){
   for(let i=0;i<6;i++){
     const got=await colors();
     console.log('SWT_MODAL_PIXELS',got);
     if(got.every((v,i)=>v===expected[i]))return;
     await refresh.tap(); await page.waitForTimeout(3500);
   }
   assert.deepEqual(await colors(),expected);
 }
 function point(re,log){
   const hit=log.match(re);assert(hit);
   return hit.slice(1).map(Number);
 }
 try{
   await page.goto(origin+'/java-desktop/');
   await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
   await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
   await canvas.waitFor({timeout:145000});
   const boot=await serial();
   for(const known of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
     'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+pin,'APKC_LOCAL_JAR_WINDOW_MAPPED',
     'APKC_SWT_GTK_OPEN version=4919'])assert(boot.includes(known),known);
   for(const so of ['libgtk-3.so.0.2406.32','libgdk-3.so.0.2406.32','libswt-pi3-gtk-4919.so']){
     assert(boot.split('\n').some(line=>line.startsWith('APKC_SWT_MAPPED_GTK ')&&line.endsWith('/'+so)),so);
   }
   assert(!boot.includes('libgtk-x11-2.0.so'),'GTK2 fallback');
   await expectColors([18900,0,0]);
   await tap(point(/APKC_SWT_DIAG MODAL_FIELD (\d+),(\d+)/,boot));
   const countField=(await serial()).split("APKC_SWT_DIAG SPECIAL_FIELD_FOCUS").length;
   await page.getByRole('button',{name:'Tab',exact:true}).tap();
   await marker('APKC_SWT_DIAG SPECIAL_BUTTON_FOCUS');
   await page.getByRole('button',{name:'Mayús + Tab',exact:true}).tap();
   await page.waitForFunction(n=>(window.serial||'').split('APKC_SWT_DIAG SPECIAL_FIELD_FOCUS').length>n,
                    countField,{timeout:55000});
   await page.getByLabel('Escribir en la ventana').fill('apkc42');
   await page.getByRole('button',{name:'Enviar',exact:true}).tap();
   await marker('APKC_SWT_DIAG MODAL_TEXT_EXACT');
   let log=await serial();
   assert(!log.includes('APKC_SWT_DIAG MODAL_OPEN'),'text alone cannot open the modal');
   await page.getByRole('button',{name:'Enter',exact:true}).tap();
   await marker('APKC_SWT_DIAG MODAL_OPEN');
   await expectColors([18900,10240,0]);
   log=await serial();
   assert(!log.includes('APKC_SWT_DIAG MODAL_ACCEPTED'),'modal open is not acceptance');
   // Xvfb's active window follows the pointer: tap the red witness, not Accept.
   await tap([380,210]);
   await page.getByRole('button',{name:'Esc',exact:true}).tap();
   await marker('APKC_SWT_DIAG SPECIAL_ESCAPE_DISMISSED');
   assert(!(await serial()).includes('APKC_SWT_DIAG MODAL_ACCEPTED'));
   await expectColors([0,0,18900]);
   await page.getByRole('button',{name:'Cerrar sesión'}).tap();
   await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
   assert.deepEqual([denied,errors],[[],[]]);
   console.log('APKC_REAL_SWT49_GTK3_TAB_BACKTAB_ESCAPE_OK',pin);
 } catch(error){
   console.error('SWT_STATUS',await page.locator('#status').innerText().catch(()=>''),(await serial().catch(()=>''))
      .split('\n').filter(line=>/^APKC_/.test(line)));
   throw error;
 } finally {
   await browser.close();
 }
})().catch(error=>{console.error(error);process.exitCode=1});
