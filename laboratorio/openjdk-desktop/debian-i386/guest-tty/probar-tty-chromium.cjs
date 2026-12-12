'use strict';
// Guest transport acceptance, not the terminal UI. Run the prepared distribution,
 // then attach the same local optical media and boot argument as its terminal view.
const assert=require('node:assert/strict'),fs=require('node:fs');
const {spawn}=require('node:child_process');
const {resolve}=require('node:path');
const {chromium}=require('playwright');
const [dist,lineJar,tuiJar,only]=process.argv.slice(2);
assert(dist&&lineJar&&tuiJar,'Usage: node probar-tty-chromium.cjs DIST LINE_JAR TUI_JAR [line|tui]');
const server=spawn('python3',[resolve(__dirname,'../../../servir.py'),resolve(dist),'--port','0'],{stdio:['ignore','pipe','inherit']});
(async()=>{
  const url=await new Promise((ok,fail)=>{
    server.stdout.once('data',s=>ok(s.toString().trim()));server.once('error',fail);
  });
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  try{
    for(const [sample,jar] of [['line',lineJar],['tui',tuiJar]]){
      if(only&&only!==sample)continue;
      const page=await browser.newPage(), errors=[], blocked=[], ws=[];
      page.on('pageerror',e=>errors.push(e.message));page.on('websocket',x=>ws.push(x.url()));
      await page.route('**/*',r=>{
        const q=r.request();
        if(q.url().startsWith(url)&&q.method()==='GET'&&q.postData()===null)return r.continue();
        blocked.push(q.url());return r.abort();
      });
      try {
        await page.goto(new URL('java-desktop/',url).href);
        await page.evaluate(async bytes=>{
          const {localJarIso}=await import('./local-jar-iso.js');
          const iso=localJarIso(new Uint8Array(bytes));
          const info=await (await fetch('./sizes')).json();
          await new Promise((ok,fail)=>{
            const script=document.createElement('script');script.src='./libv86.js';script.onload=ok;script.onerror=fail;
            document.head.append(script);
          });
          let line='',installed=false;
          window.trace='';window.text='';window.totalTTYBytes=0;
          const decoder=new TextDecoder('utf-8');
          const resolveAsset=n=>new URL(n,document.baseURI).href;
          const screen=document.getElementById('screen');
          window.vm=new V86({
            wasm_path:resolveAsset('v86.wasm'),memory_size:512*1024*1024,vga_memory_size:8*1024*1024,
            uart1:true,disable_keyboard:true,disable_mouse:true,disable_speaker:true,net_device:{type:'none'},
            screen_container:screen,bios:{url:resolveAsset('seabios.bin')},vga_bios:{url:resolveAsset('vgabios.bin')},
            bzimage:{url:resolveAsset('guest-kernel'),size:info.kernel,async:false},
            initrd:{url:resolveAsset('guest-initrd'),size:info.boot,async:false},
            hda:{url:resolveAsset('guest-disk'),size:info.disk,async:true},
            cmdline:'tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init apkc.terminal=1',
            autostart:false,
          });
          window.sendTTY=command=>window.vm.serial_send_bytes(1,new TextEncoder().encode(command+'\n'));
          window.vm.add_listener('serial0-output-byte',n=>{
            if(n!==10){if(n!==13&&line.length<2300)line+=String.fromCharCode(n);return;}
            if(line==='DEBIAN_I386_DISK_BOOTSTRAP'&&!installed){
              installed=true;window.vm.set_cdrom({buffer:iso});
            }
            if(line.startsWith('APKC_TTY_DATA ')){
              const data=Uint8Array.from(atob(line.slice(14)),c=>c.charCodeAt(0));
              if(data.length<1||data.length>256)throw new Error('invalid TTY frame');
              window.totalTTYBytes+=data.length;
              window.text+=decoder.decode(data,{stream:true});
            }else{
              if(line.startsWith('APKC_TTY_EXIT'))window.text+=decoder.decode();
              window.trace=(window.trace+line+'\n').slice(-16000);
            }
            line='';
          });
          window.vm.add_listener('emulator-loaded',()=>void window.vm.run());
        },Array.from(fs.readFileSync(jar)));
        const text=async value=>{
          await page.waitForFunction(word=>window.text?.includes(word)||
            window.trace?.includes('APKC_TTY_ERROR')||window.trace?.includes('APKC_TTY_EXIT'),value,{timeout:200000});
          assert((await page.evaluate(()=>window.text)).includes(value),'missing Terminal output '+JSON.stringify(value));
        };
        const send=bytes=>page.evaluate(b64=>window.sendTTY('I '+b64),Buffer.from(bytes).toString('base64'));
        if(sample==='line'){
          await text('Nombre: ');
          assert.match(await page.evaluate(()=>window.text),/READY-CONSOLA/);
          await send('Martín\n');
          await text('Hola, Martín\r\n');
        }else{
          await text('\x1b[2J\x1b[HAPKC-TUI:0\x1b[2;3H');
          await send('\x1b[A');
          await text('APKC-TUI:1');
          await page.evaluate(()=>window.sendTTY('R 34 111'));
          await send('r');
          await text('APKC-SIZE:34 111');
          await send('q');
          await text('APKC-TUI-FIN');
        }
        await page.waitForFunction(()=>window.trace.includes('APKC_TTY_EXIT 0'),undefined,{timeout:12000});
        const trace=await page.evaluate(()=>window.trace);
        for(const word of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_VALIDATED',
          'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_TTY_READY 24 80']) assert(trace.includes(word),word);
        assert(!/Xvfb|X11/.test(trace)&&!trace.includes('APKC_TTY_ERROR'));
        assert.deepEqual(errors,[]);assert.deepEqual(blocked,[]);assert.deepEqual(ws,[]);
        console.log('OPENJDK17_V86_REAL_LINUX_PTY_'+sample.toUpperCase()+'_OK',
          await page.evaluate(()=>window.totalTTYBytes));
      }catch(error){
        console.error(await page.evaluate(()=>[window.trace?.slice(-6000),window.text]));
        throw error;
      }finally{await page.close();}
    }
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>server.kill());
