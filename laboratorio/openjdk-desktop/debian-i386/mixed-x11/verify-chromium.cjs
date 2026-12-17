const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin, jar, variant='gui']=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)&&['gui','cli','clipboard','focus','multiline','rotation','tui','tabstops'].includes(variant));
const base=process.env.MIXED_BASE_PATH||'/java-desktop/';
assert(/^(?:\/[a-z0-9-]+)*\/java-desktop\/$/.test(base));
const digest=crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
 const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
 await page.addInitScript(()=>{
  let inst;
  window.proof={boots:0, tx:[], tty:[]};
  Object.defineProperty(window,'vm',{configurable:true,get:()=>inst,set(vm){
   inst=vm;if(!vm?.serial_send_bytes)return;
   window.proof.boots++;
   const send=vm.serial_send_bytes;
   vm.serial_send_bytes=function(port,bytes){
    if(port===1||port===2)window.proof.tx.push([port,new TextDecoder().decode(bytes).trim()]);
    return send.call(this,port,bytes);
   };
   let line='';
   vm.add_listener('serial2-output-byte', byte=>{
    if(byte===10){if(line.length<350)window.proof.tty.push(line);line='';}
    else if(byte!==13&&line.length<350)line+=String.fromCharCode(byte);
   });
  }});
 });
 const errors=[],blocked=[];
 page.on('pageerror',e=>errors.push(String(e)));page.on('websocket',w=>blocked.push(w.url()));
 await page.route('**/*',route=>{
  const r=route.request();
  if(r.url().startsWith(origin+base)&&r.method()==='GET'&&r.postData()===null)return route.continue();
  blocked.push(r.url());return route.abort();
 });
 const term=page.locator('#guest-terminal'),canvas=page.locator('#openjdk');
 const visibleText=pattern=>page.waitForFunction(pattern=>{
  const texts=Array.from(document.querySelectorAll('#guest-terminal .apkc-terminal-row'),r=>r.textContent.trimEnd()).join('\n');
  return new RegExp(pattern).test(texts)?texts:null;
 },pattern,{timeout:250000});
 const typeLine=async value=>{
  if(!await page.locator("#terminal-manual-text").evaluate(e=>e.open))
    await page.locator("#terminal-manual-text > summary").tap();
  await page.locator('#terminal-text').fill(value);
  await page.locator('#terminal-send').tap();
  await page.locator('#terminal-enter').tap();
 };
 const color=rgb=>page.waitForFunction(rgb=>{
  const c=document.querySelector('#openjdk'), p=c.getContext('2d').getImageData(110,155,1,1).data;
  return !c.hidden&&rgb.every((v,i)=>p[i]===v)&&p[3]===255;
 },rgb,{timeout:200000});
 let debugTimer;
 try {
  if(process.env.MIXED_PROGRESS)debugTimer=setInterval(async()=>{try{console.log("PROGRESS",await page.evaluate(()=>({s:document.querySelector("#status")?.textContent, t:window.proof?.tty?.length,x:window.proof?.tx?.slice(-4),markers:(window.serial||"").split("\n").filter(x=>x.startsWith("APKC")).slice(-5)})));}catch{}},12000);
  await page.goto(origin+base);
  await page.waitForFunction(()=>!document.querySelector('option[value="mixed"]').disabled&&!document.querySelector('option[value="mixed"]').hidden);
  // Validate the shipped default rather than silently correcting it in the test.
  assert.equal(await page.locator('#executable-mode').inputValue(),'mixed','the standard distribution opens JARs in mixed mode by default');
  await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
  await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
  await term.waitFor({timeout:300000});
  const started=await (await visibleText('MIXED_START pid=\\d+ count=1')).jsonValue();
  const pid=started.match(/MIXED_START pid=(\d+) count=1/)[1];
  console.log('APKC_MIXED_PTY_STARTED',pid);
  assert(await canvas.isHidden());
  const serial=await page.evaluate(()=>window.serial||'');
  for(const marker of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_SHA256 '+digest,'APKC_LOCAL_JAR_MIXED_X11_V1'])assert(serial.includes(marker), marker);
  if(variant==='gui'||variant==='rotation'){
   await typeLine('ventana');
   await canvas.waitFor({timeout:250000});assert(await term.isHidden());
   await color([38,73,186]);
   console.log('APKC_MIXED_GUI_AUTO_VISIBLE',pid);
   if(variant==='rotation'){
    const portrait=await canvas.boundingBox();assert(portrait);
    await page.setViewportSize({width:825,height:425});
    await page.waitForFunction(width=>document.querySelector('#openjdk').getBoundingClientRect().width>width+100,portrait.width);
    await color([38,73,186]);
   }
   await canvas.scrollIntoViewIfNeeded();
   const b=await canvas.boundingBox();assert(b);
   await page.touchscreen.tap(b.x+(160.5/640)*b.width,b.y+(110.5/480)*b.height);
   await color([42,165,76]);
   if(variant==='rotation'){
    await page.setViewportSize({width:425,height:825});
    await page.waitForFunction(width=>document.querySelector('#openjdk').getBoundingClientRect().width<width-100,b.width);
    await color([42,165,76]);
   }
   await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
   await term.waitFor();assert(await canvas.isHidden());
   await visibleText('MIXED_FROM_GUI pid='+pid+' count=2');
   await typeLine('volver');await visibleText('MIXED_RESUMED pid='+pid+' count=2');
  }else if(variant==='focus'){
   await page.getByRole('button',{name:'Ampliar terminal',exact:true}).tap();
   await page.getByRole('button',{name:'Ajustar ancho de terminal',exact:true}).tap();
   await page.getByRole('button',{name:'Abrir teclado de la terminal',exact:true}).tap();
   const assertEditor=async()=>assert.equal(await page.evaluate(()=>document.activeElement.matches('.apkc-terminal-ime')),true,'terminal editor lost focus after Enter');
   await assertEditor();
   await page.keyboard.insertText('solo');
   await page.locator('#terminal-enter').tap();
   await assertEditor();
   await visibleText('MIXED_STAYS_TERMINAL pid='+pid+' count=1');
   await assertEditor();
   // No locator focus, tap, click or other user gesture in between commands.
   await page.keyboard.insertText('salir');
   await visibleText('Comando: salir');
   await page.keyboard.press('Enter');
   await visibleText('MIXED_TERMINAL_EXIT pid='+pid);
   await page.waitForFunction(()=>window.proof.tty.includes("APKC_TTY_EXIT 0"),null,{timeout:15000});
   const submitted=await page.evaluate(()=>window.proof.tx.filter(([port,data])=>port===2&&data==='I DQ==').length);
   assert.equal(submitted,2,'each Enter must send exactly one CR');
   console.log('APKC_REAL_CONSECUTIVE_COMMANDS_NO_REFOCUS_OK',pid);
  }else if(variant==='tui'){
   await page.getByRole('button',{name:'Abrir teclado de la terminal',exact:true}).tap();
   await page.keyboard.insertText('s');
   const initial=await (await visibleText('> Rojo')).jsonValue();
   assert(!initial.includes('MIXED_START'),'primary screen remained visible');
   assert(await canvas.isHidden());
   await page.locator('#terminal-down').tap();
   await visibleText('> Verde');
   await page.locator('#terminal-up').tap();
   await visibleText('TUI_VERIFIED');
   await page.locator('#terminal-enter').tap();
   const restored=await (await visibleText('CURSOR_NORMAL')).jsonValue();
   assert(restored.includes('MIXED_START pid='+pid));
   assert(!restored.includes('TUI_VERIFIED'),'alternate screen content leaked');
   await page.locator('#terminal-down').tap();
   await visibleText('TUI_RESTORED pid='+pid);
   await page.waitForFunction(()=>window.proof.tty.includes('APKC_TTY_EXIT 0'),null,{timeout:15000});
   const sent=await page.evaluate(()=>window.proof.tx.filter(([port,data])=>port===2&&data.startsWith('I ')).map(([,data])=>data));
   assert.deepEqual(sent,['I cw==','I G09C','I G09B','I DQ==','I G1tC']);
   console.log('APKC_REAL_TUI_ALTERNATE_SCREEN_APPLICATION_KEYS_EXACT_OK',pid);
  }else if(variant==='tabstops'){
   await page.getByRole('button',{name:'Abrir teclado de la terminal',exact:true}).tap();
   await page.keyboard.insertText('s');
   await visibleText('TAB_REPORT_READY');
   assert(await canvas.isHidden());
   await page.locator('#terminal-tab').tap();
   await visibleText('TAB_REPORT_RESTORED pid='+pid);
   await page.waitForFunction(()=>window.proof.tty.includes('APKC_TTY_EXIT 0'),null,{timeout:15000});
   const actual=await page.evaluate(()=>window.proof.tx.filter(([port,data])=>port===2&&data.startsWith('I '))
     .map(([,data])=>data));
   const expected=['s','\x1bP2$u4/12\x1b\\','\x1bP2$u\x1b\\','\x1bP2$u4/12\x1b\\','\t','\x1b[6;4R'];
   assert.deepEqual(actual,expected.map(data=>'I '+Buffer.from(data).toString('base64')));
   console.log('APKC_REAL_TUI_DEC_TAB_STOP_READBACK_AND_TOUCH_TAB_OK',pid);
  }else if(variant==='multiline'){
   await page.context().grantPermissions(["clipboard-read","clipboard-write"],{origin});
   await page.getByRole("button",{name:"Abrir teclado de la terminal",exact:true}).tap();
   const focus=()=>page.evaluate(()=>document.activeElement.matches('.apkc-terminal-ime'));
   assert(await focus());
   const paste=async text=>{
    await page.evaluate(async text=>{
      await navigator.clipboard.writeText(text);
      window.trustedMultilinePaste=false;
      document.activeElement.addEventListener('paste',function witness(event){
        if(event.isTrusted){
          window.trustedMultilinePaste=true;
          this.removeEventListener('paste',witness);
        }
      });
    },text);
    await page.keyboard.press('Control+Shift+V');
    await page.waitForFunction(()=>window.trustedMultilinePaste);
   };
   await paste("ignorar\nesto");
   await page.keyboard.insertText("a");
   await visibleText("PASTE_ENABLED");
   await paste("uno\r\ndos🙂\n");
   await visibleText("PASTE_EXACT");
   await paste("ignorar\n\x1b[201~esto");
   await page.keyboard.press("Enter");
   assert(await focus(),"explicit Enter did not retain terminal focus");
   await page.keyboard.press("Control+C");
   await visibleText("PASTE_DISABLED");
   await paste("ignorar\nesto");
   await page.keyboard.insertText("z");
   await visibleText("PASTE_RESTORED");
   await page.waitForFunction(()=>window.proof.tty.includes("APKC_TTY_EXIT 0"),null,{timeout:15000});
   const sent=await page.evaluate(()=>window.proof.tx.filter(([,msg])=>msg.startsWith("I ")));
   assert.deepEqual(sent,["a","\x1b[200~uno\ndos🙂\n\x1b[201~","\r","\x03","z"]
      .map(text=>[2,"I "+Buffer.from(text).toString("base64")]));
   console.log("APKC_REAL_BRACKETED_MULTILINE_PASTE_EXACT_RAW_PTY_EXIT_OK",pid);
  }else if(variant==='clipboard'){
   await page.getByRole("button",{name:"Ampliar terminal",exact:true}).tap();
   await page.getByRole("button",{name:"Ajustar ancho de terminal",exact:true}).tap();
   await visibleText("Comando:");
   await page.context().grantPermissions(["clipboard-read","clipboard-write"],{origin});
   await page.locator('.apkc-terminal-grid').tap({position:{x:16,y:15}});
   assert(await page.evaluate(()=>document.activeElement.matches('.apkc-terminal-ime')));
   await page.evaluate(()=>{
     const walker=document.createTreeWalker(document.querySelector('#guest-terminal .apkc-terminal-grid'),NodeFilter.SHOW_TEXT);
     while(walker.nextNode()){
       const n=walker.currentNode, at=n.nodeValue.indexOf("Comando:");
       if(at<0)continue;
       const range=document.createRange();range.setStart(n,at);range.setEnd(n,at+8);
       const selection=window.getSelection();selection.removeAllRanges();selection.addRange(range);
       return;
     }
     throw Error('prompt text not found');
   });
   const before=await page.evaluate(()=>window.proof.tx.length);
   await page.keyboard.press('Control+Shift+C');
   await page.waitForFunction(async()=>await navigator.clipboard.readText()==="Comando:");
   assert.equal(await page.evaluate(()=>window.proof.tx.length),before);
   await page.evaluate(async()=>{window.getSelection().removeAllRanges();await navigator.clipboard.writeText("solo");});
   await page.keyboard.press('Control+Shift+V');
   await visibleText("Comando: solo");
   const pasted=await page.evaluate(i=>window.proof.tx.slice(i),before);
   assert.equal(pasted.length,1);assert.equal(pasted[0][0],2);
   const payload=Buffer.from(pasted[0][1].split(' ')[1],'base64');
   assert.equal(payload.toString('utf8'),'solo');
   await page.keyboard.press("Enter");
   await visibleText('MIXED_STAYS_TERMINAL pid='+pid+' count=1');
   console.log("APKC_REAL_TERMINAL_COPY_AND_PASTE_SAME_PTY_OK",pid,payload.toString('hex'));
   if (!await page.evaluate(()=>document.activeElement.matches('.apkc-terminal-ime'))) await page.getByRole('button',{name:'Abrir teclado de la terminal',exact:true}).tap();
   await page.keyboard.insertText('salir'); await page.keyboard.press('Enter');await visibleText('MIXED_TERMINAL_EXIT pid='+pid);
   await page.waitForFunction(()=>!document.body.classList.contains("terminal-expanded-page"),null,{timeout:15000});
   await page.waitForFunction(()=>window.proof.tty.includes("APKC_TTY_EXIT 0"),null,{timeout:15000});
  }else{
   await typeLine('solo');await visibleText('MIXED_STAYS_TERMINAL pid='+pid+' count=1');
   await page.waitForTimeout(8000);assert(await canvas.isHidden());assert(await term.isVisible());
   await typeLine('salir');await visibleText('MIXED_TERMINAL_EXIT pid='+pid);
  }
  const proof=await page.evaluate(()=>window.proof);
  assert.equal(proof.boots,1);
  assert(proof.tx.some(([port,data])=>port===2&&/^I [A-Za-z0-9+/]+=*$/.test(data)));
  assert(!proof.tx.some(([port,data])=>port===1&&/^I [A-Za-z0-9+/]+=*$/.test(data)));
  if(variant==='gui'||variant==='rotation'){
    const clicks=proof.tx.filter(([port,data])=>port===1&&/^C2 1 /.test(data));
    assert.equal(clicks.length,1,'resizing must not synthesize a guest click');
  }
  assert.deepEqual([errors,blocked],[[],[]]);
  console.log(variant==='tabstops'?'APKC_REAL_TUI_DEC_TAB_STATE_EXIT_ZERO_OK':variant==='tui'?'APKC_REAL_TUI_QUIT_ZERO_ONE_VM_OK':variant==='rotation'?'APKC_REAL_MIXED_LANDSCAPE_TOUCH_PORTRAIT_RESUME_OK':variant==='gui'?'APKC_REAL_MIXED_ONE_PID_PTY_TOUCH_RETURN_OK':'APKC_REAL_MIXED_CLI_STAYS_TERMINAL_OK',pid,proof.boots);
 }catch(e){
  console.error(await page.evaluate(()=>({status:document.querySelector('#status')?.textContent,serial:(window.serial||'').split('\n').filter(x=>!x.startsWith('SWING_FRAME_')).slice(-19),proof:window.proof,screenHidden:document.querySelector('#openjdk')?.hidden,term:document.querySelector('#guest-terminal')?.textContent?.slice(-2000)}))); throw e;
 }finally {clearInterval(debugTimer);await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
