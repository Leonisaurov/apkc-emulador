// Actual Chromium input, shell and terminal renderer. V86 is a protocol
// fixture, not a guest run: authenticate the existing two-lane UI markers.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const desktop=path.resolve(process.argv[2]||__dirname),toolkit=path.resolve(desktop,"../../terminal");
const served=new Map([["/","local-jar-view.html"],...[
  "local-jar-view.js","local-jar.css","gamepad-input.js","local-jar-iso.js","desktop-session.js","desktop-panel.js"
].map(f=>["/"+f,f])]);
for(const f of fs.readdirSync(toolkit))if(/^[a-z-]+\.(css|mjs)$/.test(f))served.set("/terminal/"+f,path.join(toolkit,f));
const server=http.createServer((q,r)=>{
  if(q.method!=="GET")return r.writeHead(405).end();
  if(q.url==="/sizes")return r.writeHead(200,{"Content-Type":"application/json"}).end(JSON.stringify({
    kernel:1,boot:2,disk:3,ttyVersion:1,mixedX11Version:1,ttyArgvVersion:1
  }));
  const file=served.get(q.url);
  if(!file)return r.writeHead(404).end();
  const type=file.endsWith(".css")?"text/css":file.endsWith(".html")?"text/html":"text/javascript";
  r.writeHead(200,{"Content-Type":type,"X-Content-Type-Options":"nosniff"}).end(fs.readFileSync(path.resolve(desktop,file)));
});
(async()=>{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));
  const origin="http://127.0.0.1:"+server.address().port;
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  try{
    for(const touch of [false,true]){
      const page=await browser.newPage({viewport:touch?{width:390,height:720}:{width:1366,height:900},isMobile:touch,hasTouch:touch});
      const errors=[];page.on("pageerror",e=>errors.push(String(e)));
      const external=[];await page.route("**/*",r=>r.request().url().startsWith(origin+"/")&&r.request().method()==="GET"?r.continue():(external.push(r.request().url()),r.abort()));
      await page.addInitScript(()=>{
        window.vmCount=0;window.sent=[];
        window.V86=class{
          constructor(){this.listeners={};window.vmCount++;}
          add_listener(e,cb){this.listeners[e]=cb;}
          remove_listener(e){delete this.listeners[e];}
          set_cdrom(){}
          serial_send_bytes(port,bytes){window.sent.push([port,new TextDecoder().decode(bytes)]);}
        };
        window.line=(port,text)=>{for(const b of new TextEncoder().encode(text+"\n"))vm.listeners["serial"+port+"-output-byte"](b);};
        window.png=()=>{const c=document.createElement("canvas");c.width=640;c.height=480;c.getContext("2d").fillRect(0,0,640,480);return "SWING_FRAME_PNG "+c.toDataURL().split(",")[1];};
      });
      const press=x=>touch?x.tap():x.click();
      const terminal=page.locator("#guest-terminal"),screen=terminal.locator(".apkc-terminal"),toggle=page.locator("#toggle-mixed-view"),canvas=page.locator("#openjdk"),expand=page.locator("#terminal-expand");
      const focused=locator=>locator.evaluate(x=>x===document.activeElement);
      const wires=()=>page.evaluate(()=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).map(([,s])=>s.trim().slice(2)));
      const encoded=s=>Buffer.from(s).toString("base64");
      await page.goto(origin);
      await page.locator("#executable-mode").waitFor();
      assert.equal(await page.locator("#executable-mode").inputValue(),"mixed");
      await page.locator("#jar-file").setInputFiles({name:"fixture.jar",mimeType:"application/java-archive",buffer:Buffer.from([80,75,3,4,9])});
      await press(page.locator("#boot-jar"));
      await page.waitForFunction(()=>window.vm?.listeners["serial0-output-byte"]&&vm.listeners["serial2-output-byte"]);
      await page.evaluate(()=>{
        for(const m of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000","APKC_LOCAL_JAR_MIXED_X11_V1"])line(0,m);
        line(2,"APKC_TTY_READY 24 80");
        line(2,"APKC_TTY_DATA "+btoa("local-console"));
      });
      await terminal.waitFor();
      await page.getByText("local-console",{exact:true}).waitFor();
      // Before first window, release goes to the visible expand control.
      await screen.focus();
      const pre=await wires();
      await page.keyboard.press("Shift+Escape");
      if(process.env.APKC_BASELINE==="1")assert.equal(await page.evaluate(()=>document.activeElement.tagName),"BODY");
      else assert(await focused(expand));
      assert.deepEqual(await wires(),pre);
      await page.waitForFunction(()=>sent.some(([p,s])=>p===1&&/^S(?:[23])?(?: |\n)/.test(s)),null,{timeout:10000});
      await page.evaluate(()=>{line(0,"APKC_LOCAL_JAR_WINDOW_MAPPED");line(0,png());});
      await canvas.waitFor();await press(toggle);await terminal.waitFor();
      await screen.focus();
      await page.keyboard.press("Tab");await page.keyboard.press("Shift+Tab");await page.keyboard.press("Escape");
      const ordinaryKeys=[encoded("\t"),encoded("\x1b[Z"),encoded("\x1b")];
      assert.deepEqual((await wires()).slice(pre.length),ordinaryKeys,"Tab, Shift+Tab and plain Escape still belong to guest");
      await page.keyboard.press("Shift+Escape");
      const normal=await page.evaluate(()=>({id:document.activeElement.id,tag:document.activeElement.tagName}));
      assert.deepEqual((await wires()).slice(pre.length),ordinaryKeys,"release sends no guest Escape");
      if(process.env.APKC_BASELINE==="1"){
        assert.equal(normal.tag,"BODY");
        await press(expand);await terminal.and(page.getByRole("dialog")).waitFor();await screen.focus();
        await page.keyboard.press("Shift+Escape");
        assert.equal(await page.evaluate(()=>document.activeElement.tagName),"BODY");
        console.log("BASELINE_BODY_FOCUS_LOST",touch?"touch":"desktop");await page.close();continue;
      }
      assert.equal(normal.id,"toggle-mixed-view");
      // Keyboard alone switches to GUI. Backwards tab navigation through
      // existing visible host controls reaches the same toggle.
      await page.keyboard.press("Enter");await canvas.waitFor();assert(await focused(canvas));
      for(let i=0;i<5&&!await focused(toggle);i++)await page.keyboard.press("Shift+Tab");
      assert(await focused(toggle));
      await page.keyboard.press("Enter");await terminal.waitFor();assert(await focused(screen));
      await press(expand);await terminal.and(page.getByRole("dialog")).waitFor();
      await screen.focus();
      await page.evaluate(()=>line(2,"APKC_TTY_DATA "+btoa("\x1b[?1004h")));
      // Input method and surface focus are the same negotiated focus region.
      await press(page.getByRole("button",{name:"Abrir teclado de la terminal",exact:true}));
      const ime=terminal.locator(".apkc-terminal-ime");assert(await focused(ime));
      const focusBefore=await wires();
      await page.keyboard.insertText("ñ");
      await page.keyboard.press("Shift+Escape");
      assert(await focused(expand));
      assert.deepEqual((await wires()).slice(focusBefore.length),[encoded("ñ"),encoded("\x1b[O")]);
      assert.equal(await page.evaluate(()=>document.querySelector("main > h1").inert),true);
      await page.keyboard.press("Tab");assert(await focused(page.locator("#terminal-workspace-window")));
      await page.keyboard.press("Enter");await canvas.waitFor();
      assert(await focused(canvas));
      assert.equal(await page.evaluate(()=>document.querySelector("main > h1").inert),false);
      assert.equal(await page.evaluate(()=>vmCount),1);
      assert.deepEqual(errors,[]);assert.deepEqual(external,[]);
      console.log("APKC_TERMINAL_HOST_ESCAPE_FOCUS_AND_KEYBOARD_SWITCH_OK",touch?"touch":"desktop");
      await page.close();
    }
  }finally{await browser.close();server.close();}
})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
