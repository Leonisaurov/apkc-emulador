// Real browser form/keyboard and PNG; a local V86 stub records UART commands.
const assert=require('node:assert/strict'),fs=require('node:fs'),http=require('node:http'),path=require('node:path');
const {chromium}=require('playwright');
const served=new Set(['local-jar-view.js','local-jar.css','local-jar-iso.js','desktop-session.js','desktop-panel.js']);
const server=http.createServer((q,r)=>{
  if(q.method!=="GET")return r.writeHead(405).end();
  if(q.url==='/sizes')return r.writeHead(200,{'Content-Type':'application/json'}).end('{"kernel":1,"boot":2,"disk":3}');
  const name=q.url==='/'?'local-jar-view.html':q.url.slice(1);
  if(q.url!=='/'&&!served.has(name))return r.writeHead(404).end();
  const type=name.endsWith('.css')?'text/css':name.endsWith('.html')?'text/html':'text/javascript';
  r.writeHead(200,{'Content-Type':type}).end(fs.readFileSync(path.join(__dirname,name)));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
  const origin='http://127.0.0.1:'+server.address().port;
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  const page=await browser.newPage({viewport:{width:390,height:720},isMobile:true,hasTouch:true});
  const bad=[];
  page.on('pageerror',e=>bad.push(String(e)));
  await page.route('**/*',r=>r.request().url().startsWith(origin+'/')&&r.request().method()==='GET'?r.continue():(bad.push(r.request().url()),r.abort()));
  await page.addInitScript(()=>{
    window.V86=class {
      constructor(){this.listeners={};window.serialCommands=[];}
      add_listener(name,cb){this.listeners[name]=cb;}
      remove_listener(name){delete this.listeners[name];}
      serial_send_bytes(port,value){window.serialCommands.push([port,new TextDecoder().decode(value).trim()]);}
    };
  });
  const start=async(caseMarker)=>{
    await page.goto(origin);
    await page.locator('#jar-file').setInputFiles({name:'fixture.jar',mimeType:'application/java-archive',buffer:Buffer.from([80,75,3,4,9])});
    await page.getByRole('button',{name:'Abrir JAR'}).tap();
    await page.waitForFunction(()=>window.vm?.listeners['serial0-output-byte']);
    await page.evaluate(caseMarker=>{
      const rx=line=>{for(const b of new TextEncoder().encode(line+'\n'))vm.listeners['serial0-output-byte'](b);};
      const cap='APKC_LOCAL_JAR_CASE_TEXT_V1';
      rx(cap); // ignore before a legitimate mapped window
      rx('APKC_LOCAL_JAR_STARTED_AS_UID_1000');
      rx('APKC_LOCAL_JAR_WINDOW_MAPPED');
      rx('APKC_LOCAL_JAR_PATH_TEXT_V1');
      rx(cap+' suffix');
      if(caseMarker)rx(cap);
      const sample=document.createElement('canvas');
      sample.width=640;sample.height=480;
      sample.getContext('2d').fillRect(0,0,640,480);
      rx('SWING_FRAME_PNG '+sample.toDataURL().split(',')[1]);
      window.serialCommands.length=0;
    },caseMarker);
    await page.locator('#guest-keys').waitFor({state:'visible'});
  };
  const typed=()=>page.evaluate(()=>window.serialCommands.filter(([p,c])=>p===1&&/^T2? /.test(c)).map(([,c])=>c));
  const textField=page.getByRole('textbox',{name:'Escribir en la ventana'});
  const send=page.locator('#guest-keys').getByRole('button',{name:'Enviar',exact:true});
  try{
    await start(false);
    await textField.fill('A/b-Z.txt');
    await send.tap();
    assert.deepEqual(await typed(),['T2 a/b-z.txt'],"older bridge only receives original lowercase grammar");
    await start(true);
    await textField.fill('A/b-Z.txt');await send.tap();
    assert.equal(await textField.inputValue(),'');
    assert.match(await page.locator('#guest-key-hint').textContent(),/mayúsculas/);
    await page.locator('#openjdk').focus();
    await page.keyboard.press('Shift+KeyQ');
    await page.keyboard.press('KeyX');
    await page.keyboard.press('Digit7');
    await page.waitForFunction(()=>window.serialCommands.some(([,c])=>c==='T Qx7'));
    await page.keyboard.press('Control+Shift+KeyA');
    await textField.fill('a/b é');
    await send.tap();
    assert.equal(await textField.inputValue(),'a/b é',"invalid text remains editable");
    assert.deepEqual(await typed(),['T2 A/b-Z.txt','T Qx7']);
    const burst='AbCdEfGhIjKl/MnOpQrStUvWx-Yz12';
    await page.locator('#openjdk').focus();
    for(const letter of burst)await page.keyboard.press(letter);
    await page.waitForTimeout(450);
    const pieces=(await typed()).slice(2);
    assert.deepEqual(pieces,['T AbCdEfGhIjKl', 'T2 /MnOpQrStUvW','T2 x-Yz12'],
      "typing past one 12-byte packet must retain every character in order");
    console.log('APKC_X11_CHROMIUM_HARDWARE_TEXT_BURST_PRESERVES_ALL_12_BYTE_PACKETS_OK');
    assert.deepEqual(bad,[]);
    console.log('APKC_X11_CHROMIUM_TOUCH_AND_KEYBOARD_PRESERVE_NEGOTIATED_CASE_OK');
  }finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
