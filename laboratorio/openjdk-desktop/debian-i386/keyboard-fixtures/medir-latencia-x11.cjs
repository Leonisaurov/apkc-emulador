'use strict';
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require('playwright');
const {performance} = require('node:perf_hooks');

const {makeRefreshGate} = require('./refresh-gate.cjs');
const [work, server, jar, policy='coalesced'] = process.argv.slice(2);
assert(['baseline','coalesced'].includes(policy));
const digest = crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(digest, '28dad2da5c0231beb7bcba050050f4458a9e0ea8b1d3981e8cc609f053233b26');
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
  let report;
  await page.addInitScript(({gateSource, policy})=>{
    const create=eval('('+gateSource+')');
    const records=[];
    const record=(event,cmd)=>records.push({t:performance.now(),event,cmd,frames:window.frames??0});
    window.refreshTrace=records;
    let vm,gate;
    Object.defineProperty(window,'vm',{configurable:true,get:()=>vm,set(value){
      gate?.close();gate=undefined;vm=value;
      if(!value)return;
      const rawSend=value.serial_send_bytes.bind(value);
      gate=create(({uart,bytes})=>{record('sent','S');rawSend(uart,bytes);},() => performance.now(),setTimeout,clearTimeout,8000);
      const decode=new TextDecoder();
      value.serial_send_bytes=(uart,bytes)=>{
        if(uart!==1)return rawSend(uart,bytes);
        const cmd=decode.decode(bytes).trim();
        record('submitted',cmd);
        if(cmd==='S'&&policy==='coalesced')gate.probe({uart,bytes});
        else{record('sent',cmd);rawSend(uart,bytes);}
      };
    }});
  },{gateSource:makeRefreshGate.toString(),policy});
  try {
    await page.goto(new URL('java-desktop/',base).href);
    await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
    await page.getByRole('button',{name:'Abrir JAR',exact:true}).click();
    report = setInterval(async()=>{try{
      console.log('IMAGEJ_STATE', ...(await page.evaluate(()=>[window.frames,document.querySelector('#status')?.textContent])));
    }catch{}}, 12000);
    await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
    const serial = await page.evaluate(() => window.serial);
    for (const mark of ['NIC_FREE','CD_READ_ONLY','UID_CAPS_GUARD_OK','SHA256 '+digest])
      assert(serial.includes('APKC_LOCAL_JAR_'+mark),mark);
    const canvas = page.getByLabel('Pantalla de OpenJDK');
    const click = (x,y) => canvas.click({position:{x,y}});
    let capture = 0;
    async function scan(stage, bounds, psm, accept, expectedTab) {
      const started=performance.now(), deadline=started+130_000;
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
        const file=path.join(work,'imagej-'+stage+'-'+id+'.png');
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
        console.log('IMAGEJ_SCREEN',stage,id,Math.round(performance.now()-started),tab,JSON.stringify(text));
        if (accept(text) && tab===expectedTab) { await canvas.screenshot({path:path.join(work,'imagej-'+stage+'.png')}); return; }
      }
      assert.fail('No se observó '+stage);
    }
    console.log('IMAGEJ_PRIVATE_NIC_FREE_GUEST_READY',digest);
    console.log('IMAGEJ_PRIVATE_NIC_FREE_GUEST_READY',digest);
    await scan('startup-tip',[141,96,357,92],6,t=>/Plugins folder not found/i.test(t));
    await click(320,170);
    await scan('toolbar',[150,77,462,23],7,t=>/1\.36b/.test(t));
    await click(171,44);
    await scan('file-menu',[151,57,203,275],6,t=>/New/.test(t)&&/Open/.test(t)&&/Quit/.test(t));
    await click(178,63);
    await scan('new-dialog',[228,66,185,251],6,t=>/8-bit/.test(t)&&/400/.test(t)&&/Height/i.test(t));
    console.log('IMAGEJ_LATENCY_REACHED_NEW_DIALOG', policy);
    await page.getByRole('button',{name:'Cerrar sesión'}).click();
    await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled, null, {timeout:30_000});
    assert.deepEqual([denied,errors,sockets],[[],[],[]]);
  }catch(e){console.error(await page.evaluate(()=>[window.frames,window.serial?.slice(-6000)]));throw e;}
  finally{
    fs.writeFileSync(path.join(work,'refresh-'+policy+'.json'),JSON.stringify(await page.evaluate(()=>window.refreshTrace)));
    clearInterval(report);await page.close();await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>serv.kill());
