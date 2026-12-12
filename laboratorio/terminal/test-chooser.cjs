const {chromium}=require("playwright");
const assert=require("node:assert/strict");
const http=require("node:http");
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
let version=1;
const server=http.createServer((q,r)=>{
 if(q.method!=="GET"){r.writeHead(405).end();return;}
 if(q.url==="/sizes"){r.writeHead(200,{"Content-Type":"application/json"}).end(JSON.stringify({kernel:1,boot:1,disk:1,ttyVersion:version}));return;}
 if(q.url==="/libv86.js"){r.writeHead(200,{"Content-Type":"text/javascript"}).end(fake);return;}
 let file;
 if(q.url==="/"){file=path.join(dir,"local-jar-view.html");}
 else if(js.includes(q.url.slice(1)))file=path.join(dir,q.url.slice(1));
 else if(/^\/terminal\/(model|wire|view)\.mjs$|^\/terminal\/terminal\.css$/.test(q.url))file=path.join(__dirname,path.basename(q.url));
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
  version=0;
  await page.reload();
  await page.getByText("Selecciona un JAR de hasta 1 MiB.").waitFor();
  assert.equal(await mode.isVisible(),false);
  assert.equal(await mode.locator("option[value=terminal]").isDisabled(),true);
  console.log("APKC_TERMINAL_CHOOSER_WIRE_ISOLATION_AND_DESKTOP_FALLBACK_OK");
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>server.close());
