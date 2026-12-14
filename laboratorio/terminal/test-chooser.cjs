const {chromium}=require("playwright");
const assert=require("node:assert/strict");
const http=require("node:http");
const {execFileSync}=require("node:child_process");
const fs=require("node:fs");
const path=require("node:path");
const dir=path.resolve(__dirname,"../openjdk-desktop/debian-i386");
const js=["local-jar-view.js","local-jar-iso.js","desktop-session.js","desktop-panel.js","local-jar.css"];
const fake=`
window.fakeRuns=[];
window.V86=class {
 constructor(opts){this.options=opts; this.listeners=new Map(); this.calls=[]; fakeRuns.push(this); setTimeout(()=>this.emit("emulator-loaded"),0);}
 add_listener(k,f){this.listeners.set(k,[...(this.listeners.get(k)||[]),f]);}
 remove_listener(k,f){this.listeners.set(k,(this.listeners.get(k)||[]).filter(x=>x!==f));}
 emit(key,data){for(const fn of this.listeners.get(key)||[])fn(data);}
 line(s){for(const code of new TextEncoder().encode(s+"\\r\\n"))this.emit("serial0-output-byte",code);}
 async run(){
   this.line("DEBIAN_I386_DISK_BOOTSTRAP");
   if(this.options.cmdline.includes("apkc.terminal=1")){
     if(!window.omitIsolation)this.line("APKC_LOCAL_JAR_NIC_FREE");
     this.line("APKC_LOCAL_JAR_CD_READ_ONLY");
     this.line("APKC_LOCAL_JAR_STARTED_AS_UID_1000");
     this.line("APKC_TTY_READY 24 80");
     this.line("APKC_TTY_DATA "+btoa("\\x1b[32mPRUEBA-PTY\\x1b[0m"));
   }
 }
 set_cdrom(data){this.calls.push(["cd",data.buffer.byteLength]);}
 serial_send_bytes(port,bytes){
   const s=new TextDecoder().decode(bytes);
   this.calls.push([port,s]);
   if(s==="C\\n")setTimeout(()=>this.line("APKC_TTY_EXIT 130"),0);
 }
 async destroy(){this.destroyed=true;}
};`;
let version=1, jarIntakeVersion=1;
const server=http.createServer((q,r)=>{
 if(q.method!=="GET"){r.writeHead(405).end();return;}
 if(q.url==="/sizes"){r.writeHead(200,{"Content-Type":"application/json"}).end(JSON.stringify({kernel:1,boot:1,disk:1,ttyVersion:version,jarIntakeVersion}));return;}
 if(q.url==="/libv86.js"){r.writeHead(200,{"Content-Type":"text/javascript"}).end(fake);return;}
 let file;
 if(q.url==="/"){file=path.join(dir,"local-jar-view.html");}
 else if(js.includes(q.url.slice(1)))file=path.join(dir,q.url.slice(1));
 else if(/^\/terminal\/(model|wire|view|sixel|iterm-image|iterm-multipart|kitty-image|kitty-multipart|image-geometry)\.mjs$|^\/terminal\/terminal\.css$/.test(q.url))file=path.join(__dirname,path.basename(q.url));
 else {r.writeHead(404).end();return;}
 const type=file.endsWith(".css")?"text/css":file.endsWith(".html")?"text/html":"text/javascript";
 r.writeHead(200,{"Content-Type":type}).end(fs.readFileSync(file));
});
(async()=>{
 await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
 const url="http://127.0.0.1:"+server.address().port;
 const browser=await chromium.launch({executablePath:process.env.CHROME||undefined});
 try{
  const page=await browser.newPage();
  const failures=[];
  page.on("pageerror",e=>failures.push(String(e)));
  await page.goto(url);
  const mode=page.locator("#executable-mode");
  const file=page.getByLabel("JAR local");
  const jar={name:"owned-fixture.jar",mimeType:"application/java-archive",buffer:Buffer.from("PK\x03\x04fake terminal fixture, no execution")};
  await mode.waitFor();
  assert.equal(await mode.inputValue(),"jar");
  assert.equal(await mode.locator("option[value=elf]").isDisabled(),true);
  await mode.selectOption("terminal");
  await file.setInputFiles(jar);
  await page.getByRole("button",{name:"Abrir consola"}).click();
  const term=page.getByRole("region",{name:"Terminal Java"});
  await term.getByText("PRUEBA-PTY").waitFor();
  assert.equal(await page.locator("#openjdk").isVisible(),false);
  assert.equal(await page.locator("#guest-keys").isVisible(),false);
  await page.getByLabel("Escribir en la consola").fill("qué");
  await page.getByRole("button",{name:"Enviar texto"}).click();
  await page.locator("#terminal-enter").click();
  await page.locator("#terminal-up").click();
  await page.getByLabel("Tamaño",{exact:true}).selectOption("large");
  const found=await page.evaluate(()=>({options:fakeRuns[0].options,calls:fakeRuns[0].calls}));
  assert.equal(found.options.net_device.type,"none");
  assert(found.options.cmdline.includes("apkc.terminal=1"));
  assert(found.calls[0][0]==="cd"&&found.calls[0][1]>0);
  assert.deepEqual(found.calls.slice(1),[[1,"I cXXDqQ==\n"],[1,"I DQ==\n"],[1,"I G1tB\n"],[1,"R 30 100\n"]]);

  await page.evaluate(()=>fakeRuns[0].line("APKC_TTY_EXIT 0"));
  await page.getByText("La consola Java terminó. Código: 0.").waitFor();
  assert.equal(await term.getByText("PRUEBA-PTY").isVisible(),true);
  assert.equal(await page.locator("#terminal-input").isVisible(),false);
  await page.evaluate(()=>{window.omitIsolation=true;});
  await page.getByRole("button",{name:"Abrir consola"}).click();
  await page.getByText("No se pudo comprobar el aislamiento de la consola.").waitFor();
  assert.equal(await term.count(),0);

  await page.evaluate(()=>{window.omitIsolation=false;});
  await page.getByRole("button",{name:"Abrir consola"}).click();
  await term.getByText("PRUEBA-PTY").waitFor();
  await page.getByRole("button",{name:"Cerrar sesión"}).click();
  await page.getByText("Sesión cerrada. Puedes volver a abrir el mismo JAR.").waitFor();
  assert.deepEqual(await page.evaluate(()=>fakeRuns[2].calls.slice(-1)),[[1,"C\n"]]);
  assert.equal(await term.count(),0);

  await mode.selectOption("jar");
  await file.setInputFiles(jar);
  await page.getByRole("button",{name:"Abrir JAR"}).click();
  await page.waitForFunction(()=>window.fakeRuns.length===4);
  assert.equal(await page.evaluate(()=>fakeRuns[3].options.cmdline.includes("apkc.terminal=1")),false);
  assert.equal(await term.count(),0);
  assert.deepEqual(failures,[]);
  const mobile=await browser.newPage({viewport:{width:360,height:600},hasTouch:true,isMobile:true,deviceScaleFactor:2});
  mobile.on("pageerror",e=>failures.push(String(e)));
  await mobile.goto(url);
  await mobile.locator("#executable-mode").selectOption("terminal");
  await mobile.getByLabel("JAR local").setInputFiles(jar);
  await mobile.getByRole("button",{name:"Abrir consola"}).tap();
  await mobile.getByRole("region",{name:"Terminal Java"}).getByText("PRUEBA-PTY").waitFor();
  const calls=()=>mobile.evaluate(()=>fakeRuns[0].calls.slice(1));
  const txt=mobile.getByLabel("Escribir en la consola");
  await txt.tap();
  await txt.evaluate(el=>{
    window.imeEvents=[];
    for(const event of ["compositionstart","compositionend","input","keydown"])
      el.addEventListener(event,e=>window.imeEvents.push([e.type,e.isTrusted,e.isComposing??null,e.key??null]));
  });
  const cdp=await mobile.context().newCDPSession(mobile);
  await cdp.send("Input.imeSetComposition",{text:"にほん",selectionStart:3,selectionEnd:3});
  // Trusted DevTools IME key while candidate confirmation is still pending.
  await cdp.send("Input.dispatchKeyEvent",{type:"rawKeyDown",key:"Enter",code:"Enter",windowsVirtualKeyCode:229});
  await cdp.send("Input.dispatchKeyEvent",{type:"keyUp",key:"Enter",code:"Enter",windowsVirtualKeyCode:229});
  assert.deepEqual(await calls(),[],"IME confirmation must not send unfinished text");
  assert.equal(await txt.inputValue(),"にほん");
  const composed="日本🙂é";
  await cdp.send("Input.insertText",{text:composed});
  assert.equal(await txt.inputValue(),composed,"browser commits exact UTF-8 source text");
  assert.deepEqual(await calls(),[],"committing IME is not itself sending to PTY");
  await mobile.getByRole("button",{name:"Enviar texto"}).tap();
  const uart=bytes=>[1,"I "+Buffer.from(bytes).toString("base64")+"\n"];
  assert.deepEqual(await calls(),[uart(composed)]);
  assert.equal(await txt.inputValue(),"");
  const ime=await mobile.evaluate(()=>imeEvents);
  assert(ime.some(([t,trusted])=>t==="compositionstart"&&trusted));
  // Chromium CDP closes composition when focus moves; that end event need not be trusted.
  assert(ime.some(([t])=>t==="compositionend"));
  assert(ime.some(([t,trusted,composing,key])=>t==="keydown"&&trusted&&(composing||key==="Enter")));

  await txt.fill("🙂".repeat(49));
  await mobile.getByRole("button",{name:"Enviar texto"}).tap();
  await mobile.getByText("Texto de una línea: hasta 192 bytes UTF‑8 (180 en modo pegado), sin controles.").waitFor();
  assert.equal(await txt.inputValue(),"🙂".repeat(49),"over-budget paste isn't silently truncated");
  await txt.fill("test\u001b");
  await mobile.getByRole("button",{name:"Enviar texto"}).tap();
  assert.deepEqual(await calls(),[uart(composed)],"no oversize or embedded control text reaches PTY");
  await txt.fill("🙂".repeat(48));
  await txt.press("Enter");
  assert.deepEqual(await calls(),[uart(composed),uart("🙂".repeat(48))]);
  for(const label of ["Escape","Tab","Flecha izquierda","Flecha arriba","Flecha abajo","Flecha derecha","Ctrl+C"]){
    const key=mobile.getByRole("button",{name:label,exact:true});
    assert((await key.boundingBox()).height>=44);
    await key.tap();
  }
  const termMobile=mobile.getByRole("region",{name:"Terminal Java"});
  await termMobile.focus();
  await termMobile.press("Control+c");
  await termMobile.press("ArrowLeft");
  await mobile.getByLabel("Tamaño",{exact:true}).selectOption("compact");
  assert.deepEqual(await calls(),[uart(composed),uart("🙂".repeat(48)),uart("\x1b"),uart("\t"),
    uart("\x1b[D"),uart("\x1b[A"),uart("\x1b[B"),uart("\x1b[C"),uart("\x03"),
    uart("\x03"),uart("\x1b[D"),[1,"R 18 48\n"]]);
  const fn=name=>mobile.getByRole("button",{name,exact:true});
  assert.equal(await fn("F1").isVisible(),false);
  const beforeFunctionKeys=(await calls()).length;
  await mobile.getByText("Teclas F1–F12",{exact:true}).tap();
  for(const n of [1,4,5,12]){
    assert((await fn("F"+n).boundingBox()).height>=44);
    await fn("F"+n).tap();
  }
  await termMobile.focus();
  await termMobile.press("Shift+F2");
  await termMobile.press("Control+F7");
  await termMobile.press("Control+Shift+F12");
  const terminfo=n=>uart(execFileSync("tput",["-T","xterm-256color","kf"+n]));
  assert.deepEqual((await calls()).slice(beforeFunctionKeys),[1,4,5,12,14,31,48].map(terminfo));
  await mobile.getByText("Teclas F1–F12",{exact:true}).tap();
  assert.equal(await fn("F12").isVisible(),false);
  console.log("APKC_MOBILE_CHOOSER_NCURSES_FUNCTION_KEYS_UART_OK");
  // Feed guest output through the real UART adapter; tap actual chooser keypad.
  const guestOutput=data=>mobile.evaluate(data=>fakeRuns[0].line("APKC_TTY_DATA "+btoa(data)),data);
  const backspace=mobile.getByRole("button",{name:"Retroceso",exact:true});
  assert((await backspace.boundingBox()).height>=44);
  const beforeBackspace=(await calls()).length;
  await backspace.tap();
  await guestOutput("\x1b[?67");await guestOutput("h");
  await backspace.tap();
  await termMobile.focus();
  await termMobile.press("Backspace");
  await guestOutput("\x1b[?67l");
  await backspace.tap();
  assert.deepEqual((await calls()).slice(beforeBackspace),[
    uart("\x7f"),uart("\b"),uart("\b"),uart("\x7f"),
  ]);
  console.log("APKC_CHOOSER_TOUCH_AND_PHYSICAL_DECBKM_EXACT_WIRE_OK");
  const beforeCursorMode=(await calls()).length;
  await guestOutput("\x1b[?");
  await guestOutput("1h");
  await mobile.getByRole("button",{name:"Flecha arriba",exact:true}).tap();
  await termMobile.focus();
  await termMobile.press("ArrowLeft");
  await termMobile.press("Home");
  await guestOutput("\x1b]0;\x1b[?1l\x07\x1bP\x1b[?1l\x1b\\");
  await mobile.getByRole("button",{name:"Flecha abajo",exact:true}).tap();
  await guestOutput("\x1b[?1l");
  await mobile.getByRole("button",{name:"Flecha derecha",exact:true}).tap();
  await guestOutput("\x1b[?1h\x1bc");
  await termMobile.focus();
  await termMobile.press("ArrowLeft");
  assert.deepEqual((await calls()).slice(beforeCursorMode),
    [uart("\x1bOA"),uart("\x1bOD"),uart("\x1bOH"),uart("\x1bOB"),uart("\x1b[C"),uart("\x1b[D")]);
  assert(await mobile.evaluate(()=>document.documentElement.scrollWidth===window.innerWidth));
  await mobile.setViewportSize({width:680,height:360});
  assert(await mobile.evaluate(()=>document.documentElement.scrollWidth===window.innerWidth));
  await mobile.getByRole("button",{name:"Cerrar sesión"}).tap();
  await mobile.getByText("Sesión cerrada. Puedes volver a abrir el mismo JAR.").waitFor();
  assert.equal(await txt.inputValue(),"","closed session leaves no draft");
  assert.deepEqual(failures,[]);
  await mobile.close();
  console.log("APKC_TERMINAL_MOBILE_TRUSTED_IME_UTF8_AND_KEYPAD_OK");
  version=0;
  await page.reload();
  await page.getByText("Selecciona un JAR de hasta 1 MiB.").waitFor();
  assert.equal(await mode.isVisible(),false);
  assert.equal(await mode.locator("option[value=terminal]").isDisabled(),true);
  console.log("APKC_TERMINAL_CHOOSER_WIRE_ISOLATION_AND_DESKTOP_FALLBACK_OK");
  const fileOf=(name,size)=>{const buffer=Buffer.alloc(size);buffer.set([80,75,3,4]);
    return {name,mimeType:"application/java-archive",buffer};};
  const MiB=1024*1024, big=fileOf("big.jar",2*MiB);
  await page.evaluate(()=>{
    window.readCount=0;
    const original=Blob.prototype.arrayBuffer;
    Blob.prototype.arrayBuffer=function(){readCount++;return original.apply(this,arguments);};
  });
  await file.setInputFiles(big);
  await page.getByRole("button",{name:"Abrir JAR"}).click();
  await page.getByText("El archivo debe tener como máximo 1 MiB.").waitFor();
  assert.equal(await page.evaluate(()=>readCount),0,"legacy pre-reads nothing");
  jarIntakeVersion=2;
  await page.reload();
  await page.getByText("Selecciona un JAR de hasta 2 MiB.").waitFor();
  await page.evaluate(()=>{
    window.readCount=0;
    const original=Blob.prototype.arrayBuffer;
    Blob.prototype.arrayBuffer=function(){readCount++;return original.apply(this,arguments);};
  });
  const launch=page.getByRole("button",{name:"Abrir JAR"}), deps=page.locator("#jar-deps");
  await file.setInputFiles(fileOf("too-big.jar",2*MiB+1));await launch.click();
  await page.getByText("El archivo debe tener como máximo 2 MiB.").waitFor();
  await file.setInputFiles(big);
  await deps.setInputFiles(Array.from({length:12},(_,i)=>fileOf("dep"+i+".jar",MiB)));
  await launch.click();
  await page.getByText("Todos los JAR juntos deben ocupar hasta 13 MiB.").waitFor();
  assert.equal(await page.evaluate(()=>readCount),0,"no archive read before cumulative approval");
  assert.equal(await page.evaluate(()=>typeof window.V86),"undefined","VM not constructed on refusals");
  await deps.setInputFiles([]);
  await launch.click();
  await page.waitForFunction(()=>window.fakeRuns?.length===1);
  assert(await page.evaluate(()=>fakeRuns[0].options.cmdline.includes(" apkc.jar-intake=2")));
  assert.equal(await page.evaluate(()=>readCount),1);
  assert.deepEqual(failures,[]);
  console.log("APKC_JAR_V2_BROWSER_LEGACY_AND_PRE_READ_AGGREGATE_OK");

 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>server.close());
