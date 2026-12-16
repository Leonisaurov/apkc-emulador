// The UI stages an argv record on the local CD; the V86 stub never runs a guest.
const assert=require('node:assert/strict'),fs=require('node:fs'),http=require('node:http'),path=require('node:path');
const {chromium}=require('playwright');
const toolkit=path.resolve(__dirname,'../../terminal');
const served=new Map([
  ['/','local-jar-view.html'],['/local-jar-view.js','local-jar-view.js'],['/local-jar.css','local-jar.css'],
  ['/local-jar-iso.js','local-jar-iso.js'],['/desktop-session.js','desktop-session.js'],['/desktop-panel.js','desktop-panel.js'],
]);
for(const f of fs.readdirSync(toolkit))if(/^[a-z-]+\.(css|mjs)$/.test(f))served.set('/terminal/'+f,path.join(toolkit,f));
let capability=false;
const server=http.createServer((q,r)=>{
  if(q.method!=="GET")return r.writeHead(405).end();
  if(q.url==='/sizes'){
    const profile={kernel:1,boot:2,disk:3,ttyVersion:1};
    if(capability){profile.ttyArgvVersion=1;profile.x11WideVersion=1;}
    return r.writeHead(200,{'Content-Type':'application/json'}).end(JSON.stringify(profile));
  }
  if(!served.has(q.url))return r.writeHead(404).end();
  const name=served.get(q.url);
  const type=name.endsWith('.css')?'text/css':name.endsWith('.html')?'text/html':'text/javascript';
  r.writeHead(200,{'Content-Type':type,'X-Content-Type-Options':'nosniff'}).end(fs.readFileSync(path.resolve(__dirname,name)));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
  const origin='http://127.0.0.1:'+server.address().port;
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  const page=await browser.newPage({viewport:{width:390,height:720},isMobile:true,hasTouch:true});
  const bad=[];
  page.on('pageerror',e=>bad.push(String(e)));
  page.on('response',response=>{if(response.status()>=400)bad.push(response.url()+" "+response.status());});
  await page.route('**/*',r=>r.request().url().startsWith(origin+'/')&&r.request().method()==='GET'?r.continue():(bad.push(r.request().url()),r.abort()));
  await page.addInitScript(()=>{
    window.V86=class {
      constructor(options){window.capturedOptions=options;this.listeners={};}
      add_listener(event,cb){this.listeners[event]=cb;}
      remove_listener(event){delete this.listeners[event];}
      set_cdrom({buffer}){window.capturedCD=new Uint8Array(buffer);}
      serial_send_bytes(){}
    };
  });
  const fill=async()=>{
    await page.goto(origin);
    await page.locator('#executable-mode').selectOption('terminal');
    await page.locator('#jar-file').setInputFiles({name:'fixture.jar',mimeType:'application/java-archive',buffer:Buffer.from([80,75,3,4,9])});
  };
  try{
    await fill();assert(!await page.locator('#launch-args-panel').isVisible());
    assert(await page.locator('#launch-args').isDisabled());
    capability=true;await fill();
    assert(!await page.locator('#wide-desktop-label').isVisible());
    assert(await page.locator('#wide-desktop').isDisabled());
    await page.getByText('Argumentos de consola',{exact:true}).tap();
    const input=page.getByLabel('Un argumento por línea',{exact:true});
    await input.fill('--help\ndos palabras\nMéxico🙂\n@archivo');
    await page.locator('#executable-mode').selectOption('jar');
    assert(!await page.locator('#launch-args-panel').isVisible());
    assert(await page.locator('#wide-desktop-label').isVisible());
    await page.locator('#wide-desktop').check();
    await page.locator('#executable-mode').selectOption('terminal');
    await page.getByText('Argumentos de consola',{exact:true}).tap();
    assert.equal(await input.inputValue(),'');
    await page.locator("#jar-file").setInputFiles({name:"fixture.jar",mimeType:"application/java-archive",buffer:Buffer.from([80,75,3,4,9])});
    await input.fill('--help\ndos palabras\nMéxico🙂\n@archivo');
    await page.getByRole('button',{name:'Abrir consola'}).tap();
    await page.waitForFunction(()=>window.capturedOptions&&window.vm?.listeners['serial0-output-byte'],null,{timeout:5000});
    const result=await page.evaluate(()=>{
      for(const b of new TextEncoder().encode("DEBIAN_I386_DISK_BOOTSTRAP\n"))window.vm.listeners['serial0-output-byte'](b);
      const cd=window.capturedCD;
      const rq=new DataView(cd.buffer);
      const records=[];
      for(let p=20*2048+68;cd[p];p+=cd[p]){
        const id=new TextDecoder().decode(cd.slice(p+33,p+33+cd[p+32]));
        const start=2048*rq.getUint32(p+2,true),size=rq.getUint32(p+10,true);
        records.push([id,[...cd.slice(start,start+size)]]);
      }
      return [window.capturedOptions.cmdline,records];
    });
    const [cmd,records]=result;
    assert(cmd.includes('apkc.terminal=1 apkc.terminal-argv=1'));
    assert(!cmd.includes('apkc.x11-screen'));
    for(const text of ['--help','dos palabras','México','@archivo'])assert(!cmd.includes(text));
    assert.deepEqual(records.map(x=>x[0]),['APP.JAR;1','APKCARGV.BIN;1']);
    const raw=Buffer.from(records[1][1]);
    let at=6;const restored=[];
    for(let i=0;i<raw[5];i++){const size=raw.readUInt16BE(at);at+=2;restored.push(raw.subarray(at,at+=size).toString('utf8'));}
    assert.deepEqual(restored,['--help','dos palabras','México🙂','@archivo']);
    assert.deepEqual(bad,[]);
    console.log('APKC_TOUCH_CONSOLE_ARGS_ONLY_WITH_PROFILE_FIXED_ISO_AND_NO_RAW_FLAGS_OK');
  }catch(error){console.error("fixture",await page.locator("#status").textContent(),bad);throw error;}
  finally{await browser.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
