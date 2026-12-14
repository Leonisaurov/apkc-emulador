'use strict';
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require('playwright');
const {performance} = require('node:perf_hooks');

const [work, server, jar, diagnostic] = process.argv.slice(2);
assert(diagnostic === undefined || diagnostic === '--verify-writing' || diagnostic === '--diagnose-tab-retention' || diagnostic === '--verify-static-refresh');
const digest = crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(digest, 'cb68e4d0e8cf8b3a8ab158720688788a994324319e46a708c91501236033c6f0');
const serv = spawn('python3', [server, path.join(work, 'dist'), '--port', '0'],
  {stdio:['ignore','pipe','inherit']});
(async () => {
  const base = await new Promise((resolve,reject) => {
    serv.stdout.once('data', b => resolve(b.toString().trim()));
    serv.once('error',reject);
  });
  const browser = await chromium.launch({executablePath:process.env.CHROME,
    args:['--disable-background-networking']});
  const page = await browser.newPage({viewport:{width:1100,height:900}});
  const errors=[], sockets=[], denied=[];
  page.on('pageerror', e => errors.push(e.message));
  page.on('websocket', socket => sockets.push(socket.url()));
  await page.route('**/*', route => {
    const request = route.request();
    if (new URL(request.url()).origin === new URL(base).origin
        && request.method() === 'GET' && request.postData() === null) return route.continue();
    denied.push(request.url());
    return route.abort();
  });
  const staticRefresh=diagnostic==='--verify-static-refresh';
  const requireReuse=staticRefresh || process.env.APKC_TEST_REQUIRE_REUSE==='1';
  if (requireReuse) await page.addInitScript(()=>{
    const stats={legacy:0,full:0,same:0,request:0,frameBytes:0,receiptBytes:0,requestedVersions:[]};
    window.reuseProbe=stats;
    let running,watch;
    Object.defineProperty(window,'vm',{configurable:true,get:()=>running,set(vm){
      if (running && watch) running.remove_listener("serial0-output-byte",watch);
      running=vm; watch=undefined;
      if (!vm) return;
      let prefix="",length=0;
      watch=n=>{
        length++;
        if (n===10) {
          if ((prefix.startsWith("SWING_FRAME_PNG_V2 ") || prefix.startsWith("SWING_FRAME_REFRESH_PNG "))) { stats.full++; stats.frameBytes+=length; }
          else if (prefix.startsWith("SWING_FRAME_PNG ")) stats.legacy++;
          else if ((prefix.startsWith("SWING_FRAME_SAME ") || prefix.startsWith("SWING_FRAME_REFRESH_SAME "))) { stats.same++; stats.receiptBytes+=length; }
          prefix="";length=0;
        } else if (prefix.length<32) prefix+=String.fromCharCode(n);
      };
      vm.add_listener("serial0-output-byte",watch);
      const original=vm.serial_send_bytes.bind(vm);
      vm.serial_send_bytes=(port,raw)=>{
        if (port===1 && raw[0]===83 && (raw[1]===50 || raw[1]===51)) {
          const fields=new TextDecoder().decode(raw).trim().split(" ");
          stats.request++;
          if(stats.requestedVersions.length<100)
            stats.requestedVersions.push(Number(fields.at(-1)));
        }
        return original(port,raw);
      };
    }});
  });
  let report;
  try {
    await page.goto(new URL('java-desktop/',base).href);
    await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
    await page.getByRole('button',{name:'Abrir JAR',exact:true}).click();
    report = setInterval(async()=>{try{
      console.log('RUNE_STATE', ...(await page.evaluate(()=>[window.frames,document.querySelector('#status')?.textContent])));
    }catch{}}, 12000);
    await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
    const serial = await page.evaluate(() => window.serial);
    for (const mark of ['NIC_FREE','CD_READ_ONLY','UID_CAPS_GUARD_OK','SHA256 '+digest])
      assert(serial.includes('APKC_LOCAL_JAR_'+mark),mark);
    const canvas = page.getByLabel('Pantalla de OpenJDK');
    const click = (x,y) => canvas.click({position:{x,y}});
    let capture = 0;
    async function scan(stage, bounds, psm, accept, expectedTab) {
      const started=performance.now(), deadline=started+90_000;
      while (performance.now()<deadline) {
        const old = await page.evaluate(()=>window.frames);
        await page.getByRole('button',{name:'Actualizar pantalla'}).click({timeout: Math.max(1,deadline-performance.now())});
        await page.waitForFunction(old=>window.frames>old,old,{timeout:Math.ceil(Math.max(1,deadline-performance.now()))});
        const picture = await page.evaluate(([x,y,w,h])=>{
          const canvas=document.querySelector('#openjdk');
          const buf=document.createElement('canvas');
          buf.width=w*6; buf.height=h*6;
          const ctx=buf.getContext('2d');
          ctx.drawImage(canvas,x,y,w,h,0,0,buf.width,buf.height);
          return buf.toDataURL('image/png').split(',')[1];
        }, bounds);
        const id=++capture;
        const file=path.join(work,'rune-'+stage+'-'+id+'.png');
        fs.writeFileSync(file,Buffer.from(picture,'base64'));
        const text=execFileSync('tesseract',[file,'stdout','--psm',String(psm)],
          {timeout:15000,stdio:['ignore','pipe','ignore']}).toString().trim();
        const tab=expectedTab === undefined ? undefined : await page.evaluate(()=>{
          const context=document.querySelector('#openjdk').getContext('2d');
          const isBlue=x=>{
            const p=context.getImageData(x,38,1,1).data;
            return p[0]===200 && p[1]===221 && p[2]===242;
          };
          return isBlue(83) && !isBlue(175) ? 1 : isBlue(175) && !isBlue(83) ? 2 : 0;
        });
        console.log('RUNE_SCREEN',stage,id,Math.round(performance.now()-started),tab,JSON.stringify(text));
        if (accept(text) && tab===expectedTab) { await canvas.screenshot({path:path.join(work,'rune-'+stage+'.png')}); return; }
      }
      assert.fail('No se observó '+stage);
    }
    await scan('first',[0,20,230,24],7,t=>/Untitled\s*1/.test(t)&&!/Untitled\s*2/.test(t));
    await click(18,9);
    await scan('menu',[0,22,146,126],6,t=>/New\s+Tab/.test(t)&&/Close\s+Tab/.test(t));
    if (staticRefresh) {
      const digestPixels=()=>page.evaluate(async ()=>{
        const data=document.getElementById("openjdk").getContext("2d").getImageData(0,0,640,480).data;
        return Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",data)));
      });
      const pixels=await digestPixels();
      const start=await page.evaluate(()=>window.reuseProbe);
      for(let i=0;i<7;i++) {
        const old=await page.evaluate(()=>window.frames);
        await page.getByRole('button',{name:'Actualizar pantalla'}).click();
        await page.waitForFunction(old=>window.frames>old,old,{timeout:30_000});
        const counts=await page.evaluate(()=>window.reuseProbe);
        console.log('RUNE_STATIC_REUSE_PROGRESS',i,JSON.stringify(counts));
        assert.deepEqual(await digestPixels(),pixels,"Static Rune menu pixels changed");
      }
      const observed=await page.evaluate(()=>window.reuseProbe);
      const delta=Object.fromEntries(['legacy','full','same','request','frameBytes','receiptBytes']
        .map(key=>[key,observed[key]-start[key]]));
      console.log('RUNE_STATIC_REFRESH_SEVEN_FRAME_BYTES',JSON.stringify(delta));
      const control=process.env.APKC_TEST_ALLOW_LEGACY_CAPTURE==='1';
      if(!control)
        assert(observed.legacy>0&&observed.full>0&&delta.same>0&&observed.request>0,JSON.stringify(observed));
      assert.deepEqual([denied,errors,sockets],[[],[],[]]);
      console.log(control ? 'APKC_RUNE_STATIC_CAPTURE_CONTROL_OK' : 'APKC_RUNE_NEGOTIATED_STATIC_FULL_AND_IDENTICAL_RECEIPT_OK',JSON.stringify(observed));
      await page.getByRole('button',{name:'Cerrar sesión'}).click();
      await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled&&
        document.getElementById('stop-jar').hidden, null, {timeout:30_000});
      return;
    }
    await click(59,33);
    await scan('new',[0,20,250,24],7,t=>/Untitled\s*1/.test(t)&&/Untitled\s*2/.test(t));
    assert.deepEqual([denied,errors,sockets],[[],[],[]]);
    console.log('APKC_RUNE_REAL_FILE_NEW_TAB_OK',digest);
    if (diagnostic === undefined) return;
    await page.evaluate(()=>{
      const vm=window.vm, send=vm.serial_send_bytes.bind(vm);
      window.sentText=[];
      vm.serial_send_bytes=(uart,raw)=>{
        const line=new TextDecoder().decode(raw);
        if(uart===1&&line.startsWith('T '))window.sentText.push(line.trim());
        return send(uart,raw);
      };
    });
    // A tab title alone does not indicate that the editor owns keyboard focus.
    // Wait for the real Swing text caret before testing the single deliberate send.
    await click(35,54);
    let caret=false;
    const focusStart=Date.now();
    for (let i=0;i<22;i++) {
      const old=await page.evaluate(()=>window.frames);
      await page.getByRole('button',{name:'Actualizar pantalla'}).click();
      await page.waitForFunction(old=>window.frames>old,old,{timeout:45000});
      caret=await page.evaluate(()=>{
        const canvas=document.querySelector('#openjdk');
        const data=canvas.getContext('2d').getImageData(10,47,7,20).data;
        for (let x=0;x<7;x++) {
          let run=0;
          for (let y=0;y<20;y++) {
            const o=(y*7+x)*4;
            run=(data[o]+data[o+1]+data[o+2] < 540) ? run+1 : 0;
            if (run>=12) return true;
          }
        }
        return false;
      });
      console.log('RUNE_NEW_TAB_CARET',i,caret,Date.now()-focusStart);
      if (caret) break;
    }
    assert(caret,'No se observó el cursor de texto en la pestaña nueva');
    await canvas.screenshot({path:path.join(work,'rune-second-caret.png')});
    await page.getByLabel('Escribir en la ventana',{exact:true}).fill('apkcproof');
    await page.getByRole('button',{name:'Enviar',exact:true}).click();
    assert.deepEqual(await page.evaluate(()=>window.sentText),['T apkcproof']);
    await scan('typed',[16,47,150,24],7,t=>/^apkcproof\|?$/.test(t),2);
    assert.deepEqual([denied,errors,sockets],[[],[],[]]);
    console.log('APKC_RUNE_REAL_SECOND_TAB_EXACT_SINGLE_WRITE_OK',digest);
    if (diagnostic !== '--diagnose-tab-retention') return;
    await click(57,31);
    await scan('first-empty',[16,47,150,24],7,t=>!/apkcproof|[a-z]{3}/i.test(t),1);
    await click(156,31);
    await scan('second-restored',[16,47,150,24],7,t=>/^apkcproof\|?$/.test(t),2);
    assert.deepEqual([denied,errors,sockets],[[],[],[]]);
    console.log('APKC_RUNE_REAL_NEW_TAB_EXACT_TYPING_ISOLATED_AND_RETAINED_OK',digest);
    if (requireReuse) {
      const observed=await page.evaluate(()=>window.reuseProbe);
      assert(observed.legacy>0&&observed.full>0&&observed.request>0,JSON.stringify(observed));
      console.log('APKC_RUNE_NEGOTIATED_FULL_REFRESH_DURING_INPUT_OK',JSON.stringify(observed));
    }
    await page.getByRole('button',{name:'Cerrar sesión'}).click();
    await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled&&document.getElementById('stop-jar').hidden, null, {timeout:30_000});
    assert.deepEqual([denied,errors,sockets],[[],[],[]]);
    console.log('APKC_RUNE_DESKTOP_CLOSED_OK');
  } catch (e) {
    console.error(await page.evaluate(()=>[window.frames,window.serial?.slice(-6000)]));
    throw e;
  } finally { clearInterval(report); await page.close(); await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>serv.kill());
