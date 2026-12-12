'use strict';
// Synthetic browser control test; never claims to execute a JAR.
const assert = require('node:assert/strict');
const { spawn } = require('node:child_process');
const { resolve } = require('node:path');
const { chromium } = require('playwright');
const dist = process.argv[2];
assert(dist, 'Usage: node probar-ciclo-desktop.cjs PREPARED_DIST');
const server=spawn('python3',[resolve(__dirname,'../../servir.py'),resolve(dist),'--port','0'],
  {stdio:['ignore','pipe','ignore']});
const mock=String.raw`
window.sessions=[];
window.V86=class {
  constructor(){
    this.listeners=new Map();
    this.destroyed=false;
    this.runCount=0;
    window.sessions.push(this);
    const surface=document.createElement('canvas');
    surface.width=640; surface.height=480;
    this.picture='SWING_FRAME_PNG '+surface.toDataURL().split(',')[1];
    setTimeout(()=>this.event('emulator-loaded'),1000);
  }
  add_listener(name,fn){this.listeners.set(name,fn);}
  remove_listener(name){this.listeners.delete(name);}
  event(name){this.listeners.get(name)?.();}
  line(text){for(const b of new TextEncoder().encode(text+'\n'))
      this.listeners.get('serial0-output-byte')?.(b);}
  async run(){this.runCount++;}
  async destroy(){this.destroyed=true;}
  set_cdrom(){this.mounted=true;}
  serial_send_bytes(){}
};
`;
(async()=>{
  const url=await new Promise((ok,fail)=>{
    server.stdout.once('data',s=>ok(s.toString().trim()));
    server.once('error',fail);
  });
  const browser=await chromium.launch({executablePath:process.env.CHROME || undefined,args:['--disable-background-networking']});
  try {
    const page=await browser.newPage(), errors=[];
    page.on('pageerror',e=>errors.push(e.message));
    await page.route(url+'java-desktop/libv86.js',r=>r.fulfill({contentType:'text/javascript',body:mock}));
    await page.goto(url);
    await page.getByRole('link',{name:'Java de escritorio'}).click();
    const button=page.getByRole('button',{name:'Abrir JAR'});
    const status=page.getByRole('status');
    const canvas=page.getByLabel('Pantalla de OpenJDK');
    const select=()=>page.getByLabel('JAR local').setInputFiles({name:'simulation.jar',mimeType:'application/java-archive',
      buffer:Buffer.from('PK\x03\x04synthetic')});
    await select();
    await button.click();
    await page.waitForFunction(()=>window.sessions?.length===1);
    await page.getByRole('button',{name:'Cerrar sesión'}).click();
    await status.getByText(/Sesión cerrada/).waitFor();
    await button.click();
    await page.waitForFunction(()=>window.sessions.length===2 && window.sessions[0].destroyed &&
      window.sessions[1].runCount===1);
    assert.equal(await page.evaluate(()=>window.sessions[0].runCount),0);
    await page.evaluate(()=> {
      const current=window.sessions[1];
      current.line('DEBIAN_I386_DISK_BOOTSTRAP');
      current.line('APKC_LOCAL_JAR_STARTED_AS_UID_1000');
      current.line(current.picture);
    });
    await status.getByText(/Esperando la primera ventana/).waitFor();
    assert.equal(await canvas.isVisible(),false);
    await page.evaluate(()=> {
      window.sessions[0].line('APKC_LOCAL_JAR_WINDOW_MAPPED');
      window.sessions[0].line(window.sessions[0].picture);
      window.sessions[1].line('APKC_LOCAL_JAR_EXITED 6');
    });
    await status.getByText(/sin presentar una ventana X11.*6/).waitFor();
    assert.equal(await canvas.isVisible(),false);
    await button.click();
    await page.waitForFunction(()=>window.sessions.length===3 && window.sessions[2].runCount===1);
    await page.evaluate(()=>{
      const current=window.sessions[2];
      current.line('APKC_LOCAL_JAR_STARTED_AS_UID_1000');
      current.line('APKC_LOCAL_JAR_WINDOW_MAPPED');
      current.line(current.picture);
    });
    await status.getByText('Ventana X11 de la aplicación lista.').waitFor();
    assert.equal(await canvas.isVisible(),true);
    await page.getByRole('button',{name:'Cerrar sesión'}).click();
    await status.getByText(/Sesión cerrada/).waitFor();
    assert.equal(await canvas.isVisible(),false);
    assert.deepEqual(errors,[]);
    console.log('DESKTOP_BROWSER_SYNTHETIC_DELAY_EXIT_RESTART_AND_CLEANUP_OK');
  } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>server.kill());
