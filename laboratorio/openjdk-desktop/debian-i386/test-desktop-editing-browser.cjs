// Actual production host and guest controls in Chromium; guest UART is a test double.
// No guest boot, host clipboard access or host input injection.
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const {chromium}=require("playwright");
const toolkit=path.resolve(__dirname,"../../terminal");
const served=new Map([["/","local-jar-view.html"],...["local-jar-view.js","local-jar.css","gamepad-input.js","local-jar-iso.js","desktop-session.js","desktop-panel.js"].map(f=>["/"+f,f])]);
for(const f of fs.readdirSync(toolkit))if(/^[a-z-]+\.(css|mjs)$/.test(f))served.set("/terminal/"+f,path.join(toolkit,f));
const server=http.createServer((q,r)=>{
  if(q.method!=="GET")return r.writeHead(405).end();
  if(q.url==="/sizes")return r.writeHead(200,{"Content-Type":"application/json"}).end(JSON.stringify({kernel:1,boot:2,disk:3,ttyVersion:1,mixedX11Version:1}));
  const name=served.get(q.url);
  if(!name)return r.writeHead(404).end();
  const type=name.endsWith(".css")?"text/css":name.endsWith(".html")?"text/html":"text/javascript";
  r.writeHead(200,{"Content-Type":type,"X-Content-Type-Options":"nosniff"}).end(fs.readFileSync(path.resolve(__dirname,name)));
});
(async()=>{
  await new Promise(r=>server.listen(0,"127.0.0.1",r));let browser;
  const origin="http://127.0.0.1:"+server.address().port;
  try{
    browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
    for(const touch of [false,true]){
      const page=await browser.newPage(touch?{isMobile:true,hasTouch:true,viewport:{width:320,height:640}}:{viewport:{width:1000,height:800}});
      const errors=[];page.on("pageerror",e=>errors.push(e.message));page.on("response",r=>{if(r.status()>=400)errors.push(r.url());});
      await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():(errors.push(r.request().url()),r.abort()));
      await page.addInitScript(()=>{
        window.sent=[];window.V86=class {
          constructor(){this.listeners={};}
          add_listener(event,cb){this.listeners[event]=cb;}
          remove_listener(event){delete this.listeners[event];}
          set_cdrom(){}
          serial_send_bytes(port,bytes){sent.push([port,new TextDecoder().decode(bytes).trim()]);}
        };
        window.line=(p,text)=>{for(const byte of new TextEncoder().encode(text+"\n"))vm.listeners["serial"+p+"-output-byte"](byte);};
        window.png=()=>{
          const c=document.createElement("canvas");c.width=640;c.height=480;
          c.getContext("2d").fillRect(0,0,640,480);
          line(0,"SWING_FRAME_PNG "+c.toDataURL().split(",")[1]);
        };
      });
      const press=loc=>touch?loc.tap():loc.click();
      await page.goto(origin);
      const canvas=page.locator("#openjdk"),editing=page.locator("#guest-editing"),toggle=page.locator("#toggle-mixed-view");
      const summary=editing.locator("summary"),key=name=>page.locator("#guest-"+name);
      const commands=()=>page.evaluate(()=>sent.filter(([p,s])=>p===1&&/^[DTN] /.test(s)).map(([,s])=>s));
      await page.locator("#jar-file").setInputFiles({name:"fixture.jar",mimeType:"application/java-archive",buffer:Buffer.from([80,75,3,4,9])});
      await press(page.locator("#boot-jar"));
      await page.waitForFunction(()=>window.vm?.listeners["serial0-output-byte"]&&vm.listeners["serial2-output-byte"]);
      await page.evaluate(()=>{
        for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000","APKC_LOCAL_JAR_MIXED_X11_V1"])
          line(0,marker);
        line(2,"APKC_TTY_READY 24 80");
      });
      await page.waitForFunction(()=>sent.some(([p,s])=>p===1&&/^S(?:[23])?(?: |$)/.test(s)));
      await page.evaluate(()=>{line(0,"APKC_LOCAL_JAR_WINDOW_MAPPED");png();});
      await canvas.waitFor();
      assert(await editing.isHidden());
      await canvas.focus();await page.keyboard.press("PageDown");assert.deepEqual(await commands(),[]);
      await page.evaluate(()=>{line(0,"APKC_LOCAL_JAR_EDIT_KEYS_V1");png();});
      await editing.waitFor();
      assert(!await editing.evaluate(el=>el.open));
      await press(summary);await key("backspace").waitFor();
      assert(await key("pageup").isHidden());
      await press(key("backspace"));assert.deepEqual(await commands(),["D backspace"]);
      await page.evaluate(()=>{line(0,"APKC_LOCAL_JAR_LINE_EDGE_KEYS_V1");png();});
      await key("home").waitFor();await press(key("home"));
      assert.deepEqual(await commands(),["D backspace","D home"]);
      await page.evaluate(()=>{line(0,"APKC_LOCAL_JAR_PAGE_KEYS_V1");line(0,"APKC_LOCAL_JAR_NAVIGATION_KEYS_V1");png();});
      await key("pagedown").waitFor();
      for(const k of ["backspace","delete","home","end","pageup","pagedown"]){
        const rect=await key(k).boundingBox();assert(rect&&rect.width>=44&&rect.height>=44);
      }
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
      await canvas.focus();
      await page.keyboard.press("x");await page.keyboard.press("PageDown");
      assert.deepEqual((await commands()).slice(-2),["T x","D pagedown"]);
      await page.keyboard.down("PageUp");await page.keyboard.down("PageUp");await page.keyboard.up("PageUp");
      assert.equal((await commands()).filter(x=>x==="D pageup").length,1);
      const count=(await commands()).length;
      for(const combo of ["Control+PageDown","Shift+PageUp","Alt+PageUp","Control+Shift+C","Control+Shift+V"])await page.keyboard.press(combo);
      assert.equal((await commands()).length,count);
      await canvas.evaluate(el=>el.dispatchEvent(new KeyboardEvent("keydown",{key:"PageUp",bubbles:true,cancelable:true})));
      assert.equal((await commands()).length,count);
      await press(key("pagedown"));assert.equal((await commands()).at(-1),"D pagedown");
      await press(key("end"));assert.equal((await commands()).at(-1),"D end");
      await canvas.focus();await page.keyboard.press("ArrowUp");assert.equal((await commands()).at(-1),"N up");
      await key("pageup").evaluate(el=>el.click());assert.equal((await commands()).at(-1),"N up","untrusted button cannot send");
      const before=(await commands()).length;
      await press(toggle);await canvas.waitFor({state:"hidden"});
      assert(await editing.isHidden());await page.keyboard.press("PageDown");
      await key("pageup").evaluate(el=>el.click());assert.equal((await commands()).length,before);
      await press(toggle);await canvas.waitFor();await page.evaluate(()=>png());
      await key("pageup").waitFor();await press(key("pageup"));assert.equal((await commands()).at(-1),"D pageup");
      assert.deepEqual(errors,[]);
      console.log("APKC_GUI_PAGE_EDIT_KEYS_NEGOTIATED_COMPACT_REAL_CONTROLS_OK touch="+touch);
      await page.close();
    }
  }finally{await browser?.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
