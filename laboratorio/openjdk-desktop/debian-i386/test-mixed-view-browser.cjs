// Real mobile Chromium UI and PNG decode; V86 is a serial-routing double.
const assert=require('node:assert/strict'),fs=require('node:fs'),http=require('node:http'),path=require('node:path');
const {chromium}=require('playwright');
const toolkit=path.resolve(__dirname,'../../terminal');
const served=new Map([
  ['/','local-jar-view.html'],['/local-jar-view.js','local-jar-view.js'],['/local-jar.css','local-jar.css'],
  ['/gamepad-input.js','gamepad-input.js'],
  ['/local-jar-iso.js','local-jar-iso.js'],['/desktop-session.js','desktop-session.js'],['/desktop-panel.js','desktop-panel.js'],
]);
for(const f of fs.readdirSync(toolkit))if(/^[a-z-]+\.(css|mjs)$/.test(f))served.set('/terminal/'+f,path.join(toolkit,f));
let capability=false, c1Profile=0, intakeV2=false;
const c1Test=process.argv.includes("--c1");
const wide=process.argv.includes("--wide");
const gamepad=process.argv.includes("--gamepad");
const live=process.argv.includes("--live");
const bridgeFailure=process.argv.includes("--bridge-failure");
const server=http.createServer((q,r)=>{
  if(q.method!=="GET")return r.writeHead(405).end();
  if(q.url==='/sizes'){
    const profile={kernel:1,boot:2,disk:3,ttyVersion:1};
    profile.ttyArgvVersion=1;profile.x11WideVersion=1;
    if(capability)profile.mixedX11Version=1;
    if(c1Test){
      if(c1Profile)profile.mixedX11C1Version=c1Profile;
      profile.mixedX11ArgvVersion=1;
      if(intakeV2)profile.jarIntakeVersion=2;
    }
    if(wide)profile.mixedX11WideVersion=1;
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
  if(gamepad)await page.addInitScript(()=>{
    window.padReads=0;
    window.pad={connected:true,index:0,id:"proof",mapping:"standard",axes:[0,0],
      buttons:Array.from({length:16},()=>({pressed:false}))};
    Object.defineProperty(navigator,"getGamepads",{value:()=>{padReads++;return [pad];}});
  });
  await page.addInitScript(()=>{
    window.vmCount=0;
    window.sent=[];
    window.V86=class {
      constructor(options){window.capturedOptions=options;this.listeners={};window.vmCount++;}
      add_listener(event,cb){this.listeners[event]=cb;}
      remove_listener(event){delete this.listeners[event];}
      set_cdrom(){}
      serial_send_bytes(port,bytes){window.sent.push([port,new TextDecoder().decode(bytes)]);}
    };
    window.line=(port,text)=>{
      for(const byte of new TextEncoder().encode(text+"\n"))vm.listeners["serial"+port+"-output-byte"](byte);
    };
    window.png=(w=640,h=480)=>{
      const canvas=document.createElement("canvas");
      canvas.width=w;canvas.height=h;
      const ctx=canvas.getContext("2d");ctx.fillStyle="#294abc";ctx.fillRect(0,0,w,h);
      return "SWING_FRAME_PNG "+canvas.toDataURL().split(",")[1];
    };
  });
  const terminal=page.locator("#guest-terminal"), canvas=page.locator("#openjdk");
  const toggle=page.locator("#toggle-mixed-view");
  const fixture={name:"fixture.jar",mimeType:"application/java-archive",buffer:Buffer.from([80,75,3,4,9])};
  const visible=async(locator,state)=>await locator.waitFor({state:state?"visible":"hidden"});
  try{
    if(c1Test){
      capability=true;
      const pick=page.locator("#jar-file"), c1=page.locator("#mixed-c1"), args=page.locator("#launch-args");
      const reopen=async()=>{
        await page.goto(origin);
        await page.locator("#executable-mode").waitFor();
        await pick.setInputFiles(fixture);
      };
      const cmd=async()=>{
        await page.locator("#boot-jar").tap();
        await page.waitForFunction(()=>window.capturedOptions);
        return (await page.evaluate(()=>capturedOptions.cmdline)).split(" ");
      };
      // An unsupported marker cannot reveal or force the checkbox.
      c1Profile="1";await reopen();
      assert(await c1.isHidden());
      await c1.evaluate(e=>{e.checked=true;e.disabled=false;e.dispatchEvent(new Event("change"));});
      assert(!(await cmd()).includes("apkc.mixed-c1=1"));
      c1Profile=1;await reopen();assert(await c1.isVisible());assert(!await c1.isChecked());
      await c1.evaluate(e=>{e.checked=true;e.dispatchEvent(new Event("change"));});
      assert(!(await cmd()).includes("apkc.mixed-c1=1"),"programmatically forged change does not opt in");
      await reopen();await c1.tap();const run=await cmd();
      assert.equal(run.filter(x=>x==="apkc.mixed-c1=1").length,1);
      assert(!run.includes("apkc.terminal-argv=1")&&!run.includes("apkc.jar-intake=2"));
      await reopen();await c1.tap();await page.locator("#launch-args-panel summary").tap();
      await args.fill("apkc.mixed-c1=1");
      assert(await c1.isDisabled()&&!await c1.isChecked());
      const withArgs=await cmd();
      assert(withArgs.includes("apkc.terminal-argv=1")&&!withArgs.includes("apkc.mixed-c1=1"));
      intakeV2=true;await reopen();
      assert(await c1.isDisabled());
      await c1.evaluate(e=>{e.checked=true;e.disabled=false;e.dispatchEvent(new Event("change"));});
      const v2=await cmd();
      assert(v2.includes("apkc.jar-intake=2")&&!v2.includes("apkc.mixed-c1=1"));
      intakeV2=false;await reopen();
      await c1.tap();await pick.setInputFiles(fixture);assert(!await c1.isChecked());
      await c1.tap();const select=page.locator("#executable-mode");
      await select.selectOption("terminal");await select.selectOption("mixed");
      assert(!await c1.isChecked(),"switching launch modes resets opt-in");
      assert.deepEqual(bad,[]);
      console.log("APKC_MIXED_C1_EXPLICIT_OPT_IN_AND_VARIANT_FENCES_OK");
      return;
    }
    await page.goto(origin);
    await page.locator("#executable-mode").waitFor();
    assert(await page.locator('option[value="mixed"]').isDisabled());
    assert.equal(await page.locator("#executable-mode").inputValue(),"jar");
    capability=true;
    await page.goto(origin);
    await page.locator("#executable-mode").waitFor();
    assert.equal(await page.locator("#executable-mode").inputValue(),"mixed");
    await page.locator("#executable-mode").selectOption("jar");
    assert(await page.locator("#wide-desktop-label").isVisible());
    await page.reload();
    await page.locator("#executable-mode").waitFor();
    assert.equal(await page.locator("#executable-mode").inputValue(),"mixed");
    assert.equal(await page.locator("#wide-desktop-label").isVisible(),wide);
    if(wide)await page.locator("#wide-desktop").check();
    assert(await page.locator("#launch-args-panel").isHidden());
    await page.locator("#jar-file").setInputFiles(fixture);
    await page.locator("#boot-jar").tap();
    await page.waitForFunction(()=>window.vm?.listeners["serial0-output-byte"]&&vm.listeners["serial2-output-byte"]);
    await page.evaluate(()=>{
      for(const line0 of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000","APKC_LOCAL_JAR_MIXED_X11_V1"])
        line(0,line0);
      line(0,"APKC_TTY_READY 24 80"); // incorrect lane is inert
      line(0,png());                // pixels alone cannot authorize desktop
    });
    assert(await terminal.isHidden());
    assert(await canvas.isHidden());
    const options=await page.evaluate(()=>capturedOptions);
    assert(options.uart1&&options.uart2&&options.net_device.type==="none");
    assert.match(options.cmdline,/ apkc\.mixed=1/);
    assert.match(options.cmdline,/ 8250\.share_irqs=1(?: |$)/);
    assert.doesNotMatch(options.cmdline,/apkc\.(terminal|javafx|xcalc)/);
    assert.equal(options.cmdline.includes("apkc.x11-screen=1024x768"),wide);
    await page.evaluate(()=>{
      line(2,"APKC_TTY_READY 24 80");
      line(2,"APKC_TTY_DATA "+btoa("first-local-line"));
      line(2,"APKC_LOCAL_JAR_WINDOW_MAPPED"); // incorrect lane
      line(0,png());
    });
    await visible(terminal,true);
    await page.getByText("first-local-line",{exact:true}).waitFor();
    assert(await canvas.isHidden() && await toggle.isHidden());
    await page.locator("#terminal-enter").tap();
    assert(await page.evaluate(()=>sent.some(([port,msg])=>port===2&&msg==="I DQ==\n")));
    if(gamepad){
      assert.equal(await page.evaluate(()=>padReads),0);
      await page.locator("#gamepad-enable").tap();
      await page.waitForFunction(()=>padReads>0);
      await page.evaluate(()=>{pad.buttons[12].pressed=true;});
      await page.waitForFunction(()=>sent.some(([p,s])=>p===2&&s==="I G1tB\n"));
    }
    // A real bridge checks mapping in response to a probe, not before.
    await page.waitForFunction(()=>sent.some(([port,msg])=>port===1&&/^S(?:[23])?(?: |\n)/.test(msg)),
      null,{timeout:5000});
    await page.evaluate(live=>{
      if(live)line(0,"APKC_LOCAL_JAR_REFRESH_RECEIPT_V1");
      line(0,"APKC_LOCAL_JAR_WINDOW_MAPPED");
      line(0,png(64,48)); // wrong geometry
    },live);
    assert(await canvas.isHidden());
    if(wide){
      await page.evaluate(()=>line(0,png(1024,768)));
      assert(await canvas.isHidden(),"wide frame without the guest geometry marker");
      await page.evaluate(()=>line(0,"APKC_LOCAL_JAR_SCREEN_1024_768_V1"));
    }
    await page.evaluate(wide=>line(0,wide?png(1024,768):png()),wide);
    await visible(canvas,true);
    await visible(terminal,false);
    assert.equal(await toggle.textContent(),"Ver consola");
    assert.equal(await toggle.getAttribute("aria-controls"),"guest-terminal");
    if(gamepad){
      await page.evaluate(()=>{
        line(0,"APKC_LOCAL_JAR_NAVIGATION_KEYS_V1");
        line(0,png());
        window.neutralRead=padReads;
      });
      await page.waitForFunction(()=>padReads>neutralRead+2);
      assert(!await page.evaluate(()=>sent.some(([p,s])=>p===1&&/^N /.test(s))));
      await page.evaluate(()=>{pad.buttons[12].pressed=false;window.neutralRead=padReads;});
      await page.waitForFunction(()=>padReads>neutralRead+2);
      await page.evaluate(()=>{pad.buttons[15].pressed=true;});
      await page.waitForFunction(()=>sent.some(([p,s])=>p===1&&s==="N right\n"));
    }
    if(live){
      // Let the receipt lane run past both bounded startup samples.
      for(let id=1;id<=4;id++){
        await page.waitForFunction(id=>sent.some(([port,command])=>port===1&&
          command.startsWith("S3 "+id+" ")),id,{timeout:9000});
        await page.evaluate(({id,wide})=>{
          const dim=wide?[1024,768]:[640,480], c=document.createElement("canvas");
          [c.width,c.height]=dim;
          const ctx=c.getContext("2d");
          ctx.fillStyle=id===4?"#2dca6b":"#294abc";
          ctx.fillRect(0,0,c.width,c.height);
          line(0,"SWING_FRAME_REFRESH_PNG "+id+" "+id+" "+c.toDataURL().split(",")[1]);
          line(0,"SWING_FRAME_REFRESH_DONE "+id);
        },{id,wide});
      }
      await page.waitForFunction(()=>{
        const ctx=document.querySelector("#openjdk").getContext("2d");
        return [...ctx.getImageData(0,0,1,1).data].join(",")==="45,202,107,255";
      });
      await page.waitForFunction(()=>sent.some(([p,c])=>p===1&&c.startsWith("S3 5 ")));
      const notice=page.locator("#guest-capture-warning");
      assert(await notice.isHidden());
      await page.evaluate(()=>{
        line(0,"SWING_FRAME_REFRESH_TOO_LARGE 4");
        line(0,"SWING_FRAME_REFRESH_TOO_LARGE 05");
      });
      assert(await notice.isHidden(),"wrong and malformed receipts cannot show a warning");
      await page.evaluate(()=>{
        line(0,"SWING_FRAME_REFRESH_TOO_LARGE 5");
        line(0,"SWING_FRAME_REFRESH_DONE 5");
      });
      await notice.waitFor({state:"visible"});
      assert.match(await notice.textContent(),/imagen era demasiado grande/);
      const previous=await page.evaluate(()=>[...document.querySelector("#openjdk").getContext("2d").getImageData(0,0,1,1).data]);
      assert.deepEqual(previous,[45,202,107,255],"failure cannot replace the currently visible frame");
      await page.waitForFunction(()=>sent.some(([p,c])=>p===1&&c.startsWith("S3 6 ")));
      await page.evaluate(wide=>{
        line(0,png(wide?1024:640,wide?768:480).replace("SWING_FRAME_PNG ","SWING_FRAME_REFRESH_PNG 6 6 "));
        line(0,"SWING_FRAME_REFRESH_DONE 6");
      },wide);
      await notice.waitFor({state:"hidden"});
      console.log("APKC_MIXED_VISIBLE_CAPTURE_BUDGET_WARNING_CLEARS_AFTER_FRESH_IMAGE_OK");
      await toggle.tap();
      await visible(terminal,true);
      const sentBefore=await page.evaluate(()=>sent.length);
      await page.waitForTimeout(4000);
      assert.equal(await page.evaluate(()=>sent.length),sentBefore,"console view cannot send an X11 probe");
      await page.getByText("first-local-line",{exact:true}).waitFor();
      assert.deepEqual(bad,[]);
      console.log("APKC_MIXED_MOBILE_LIVE_FOURTH_FRAME_AND_NO_HIDDEN_UART_OK",wide?"1024x768":"640x480");
      return;
    }
    await toggle.tap();
    await visible(terminal,true);
    assert.equal(await toggle.getAttribute("aria-controls"),"openjdk");
    await page.getByText("first-local-line",{exact:true}).waitFor();
    await page.evaluate(()=>{
      line(2,"APKC_TTY_DATA "+btoa("\r\nsecond-local-line"));
      line(0,png());
    });
    await page.getByText("second-local-line",{exact:true}).waitFor();
    assert(await canvas.isHidden(),"redraw cannot auto-switch twice");
    if(!bridgeFailure){
      const wire=()=>page.evaluate(()=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).map(([,s])=>s.trim().slice(2)));
      const before=await wire();
      assert(await page.locator("#terminal-text").isHidden(),"no separate text box by default");
      await page.getByText("second-local-line",{exact:true}).tap();
      assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")),"a real tap focuses the keyboard inside the terminal");
      await page.keyboard.insertText("x");
      const client=await page.context().newCDPSession(page);
      await client.send("Input.imeSetComposition",{text:"n",selectionStart:1,selectionEnd:1});
      assert.deepEqual((await wire()).slice(before.length),[Buffer.from("x").toString("base64")],"IME candidate is not sent");
      await client.send("Input.insertText",{text:"ñ"});
      await page.waitForFunction(n=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).length===n+2,before.length);
      await page.keyboard.press("Enter");
      await page.keyboard.press("Backspace");
      assert.deepEqual((await wire()).slice(before.length),["x","ñ","\r","\x7f"].map(s=>Buffer.from(s).toString("base64")));
      assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")&&!document.activeElement.value));
      console.log("APKC_MOBILE_DIRECT_TERMINAL_IME_STDIN_NO_VISIBLE_DRAFT_OK");
      await page.context().grantPermissions(["clipboard-read","clipboard-write"],{origin});
      const paste=async(text)=>{
        await page.evaluate(async text=>{
          await navigator.clipboard.writeText(text);
          window.nextTrustedTerminalPaste=false;
          document.activeElement.addEventListener("paste",function once(e){
            if(e.isTrusted){window.nextTrustedTerminalPaste=true;this.removeEventListener("paste",once);}
          });
        },text);
        await page.keyboard.press("Control+Shift+V");
        await page.waitForFunction(()=>window.nextTrustedTerminalPaste);
      };
      const pasteBefore=(await wire()).length;
      await paste("uno\r\ndos🙂");
      assert.equal((await wire()).length,pasteBefore,"unnegotiated multiline cannot reach the PTY");
      await page.evaluate(()=>line(2,"APKC_TTY_DATA "+btoa("\x1b[?2004h")));
      await paste("uno\r\ndos🙂");
      await page.waitForFunction(n=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).length===n+1,pasteBefore);
      assert.deepEqual((await wire()).slice(pasteBefore),[Buffer.from("\x1b[200~uno\ndos🙂\x1b[201~").toString("base64")]);
      assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")&&!document.activeElement.value));
      await paste("a\n\x1b[201~b");
      assert.equal((await wire()).length,pasteBefore+1,"forged end marker cannot reach the PTY");
      await page.keyboard.press("Enter");
      await page.keyboard.press("Control+C");
      assert.deepEqual((await wire()).slice(pasteBefore+1),["\r","\x03"].map(s=>Buffer.from(s).toString("base64")));
      assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")));
      await page.evaluate(()=>line(2,"APKC_TTY_DATA "+btoa("\x1b[?2004l")));
      const details=page.locator("#terminal-manual-text"),manual=page.locator("#terminal-text");
      await details.locator("summary").tap();
      await manual.fill("borrador");
      await paste("no\nmezclar");
      assert.equal(await manual.inputValue(),"borrador","monolínea no puede fusionar un pegado");
      assert.match(await page.locator("#terminal-text-error").innerText(),/varias líneas/);
      assert.equal((await wire()).length,pasteBefore+3);
      await manual.fill("");
      await details.locator("summary").tap();
      console.log("APKC_MIXED_MOBILE_BRACKETED_MULTILINE_PASTE_ON_REAL_FOCUS_OK");
    }
    if(process.argv.includes("--sticky-actions")){
      await page.setViewportSize({width:320,height:640});
      await page.locator("#terminal-size").scrollIntoViewIfNeeded();
      const sticky=await page.evaluate(()=>({
        y:window.scrollY,top:document.querySelector(".session-actions").getBoundingClientRect().top,
        h:document.querySelector(".session-actions").getBoundingClientRect().height,
        overflow:document.documentElement.scrollWidth>window.innerWidth,
      }));
      assert(sticky.y>0&&sticky.top>=0&&sticky.top<=1&&sticky.h>=44&&!sticky.overflow,
        "view toggle stays visible at 320px while scrolling through console controls");
      const visibleToggle=await toggle.boundingBox();
      assert(visibleToggle.y>=0&&visibleToggle.y+visibleToggle.height<=640);
      console.log("APKC_MIXED_MOBILE_VIEW_ACTIONS_STAY_VISIBLE_WITHOUT_OVERFLOW_OK");
      const size=page.locator("#terminal-size");
      const fit=page.getByRole("button",{name:"Ajustar al ancho",exact:true});
      const resizes=()=>page.evaluate(()=>sent.filter(([port,msg])=>port===2&&/^R /.test(msg)).map(([,msg])=>msg.trim()));
      await size.selectOption("compact");
      assert.deepEqual(await resizes(),["R 18 48"]);
      const metrics=()=>terminal.locator(".apkc-terminal").evaluate(screen=>{
        const css=getComputedStyle(screen),cell=screen.querySelector(".apkc-terminal-cell-probe").getBoundingClientRect();
        return {w:screen.clientWidth-parseFloat(css.paddingLeft)-parseFloat(css.paddingRight),cell:cell.width};
      });
      const portrait=await metrics();
      assert(portrait.w<portrait.cell*48,"the old compact preset still overflows on a narrow phone");
      const columns=({w,cell})=>Math.min(240, Math.max(16, Math.floor((w-1)/cell)));
      const p=columns(portrait);
      await fit.tap({timeout:3000});
      assert.deepEqual(await resizes(),["R 18 48","R 18 "+p],"explicit fit keeps the PTY height");
      assert.equal(await size.inputValue(),"fitted");
      await page.waitForFunction(()=>{const screen=document.querySelector("#guest-terminal .apkc-terminal");
        return screen.scrollWidth<=screen.clientWidth+1&&screen.scrollLeft===0;});
      await fit.tap();
      assert.deepEqual(await resizes(),["R 18 48","R 18 "+p],"fitting the same width sends nothing twice");
      await page.setViewportSize({width:640,height:500});
      const landscape=columns(await metrics());
      assert(landscape>p);
      assert.deepEqual(await resizes(),["R 18 48","R 18 "+p],"rotation alone never resizes the guest");
      await fit.tap();
      assert.deepEqual(await resizes(),["R 18 48","R 18 "+p,"R 18 "+landscape]);
      await page.getByText("first-local-line",{exact:true}).waitFor();
      await size.selectOption("normal");
      assert.equal((await resizes()).at(-1),"R 24 80");
      await page.setViewportSize({width:320,height:640});
      console.log("APKC_MIXED_MOBILE_EXPLICIT_FIT_TERMINAL_COLUMNS_WITHOUT_VM_RESTART_OK",p,landscape);
    }
    if(!bridgeFailure){
      const expand=page.getByRole("button",{name:"Ampliar terminal",exact:true});
      const sentBefore=await page.evaluate(()=>sent.length);
      await expand.tap();
      await terminal.and(page.getByRole("dialog")).waitFor();
      assert(await page.evaluate(()=>document.querySelector("main > h1").inert));
      assert(await page.getByRole("button",{name:"Ver ventana X11",exact:true}).isVisible());
      assert.equal(await page.evaluate(n=>sent.slice(n).some(([p,msg])=>p===2&&msg.startsWith("R ")),sentBefore),false);
      if(process.argv.includes("--sticky-actions")){
        await page.setViewportSize({width:425,height:825});
        await page.getByRole("button",{name:"Ajustar ancho de terminal",exact:true}).tap();
        await page.context().grantPermissions(["clipboard-read","clipboard-write"],{origin});
        const grid=page.locator("#guest-terminal .apkc-terminal-grid");
        const tap=()=>grid.tap({position:{x:16,y:15}});
        const packets=()=>page.evaluate(()=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).map(([,s])=>s.trim().slice(2)));
        const before=await packets();
        await tap();
        assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")));
        await page.evaluate(()=>{
          const walker=document.createTreeWalker(document.querySelector("#guest-terminal .apkc-terminal-grid"),NodeFilter.SHOW_TEXT);
          while(walker.nextNode()){
            const n=walker.currentNode, at=n.nodeValue.indexOf("first-local-line");
            if(at<0)continue;
            const range=document.createRange();range.setStart(n,at);range.setEnd(n,at+8);
            const selection=window.getSelection();selection.removeAllRanges();selection.addRange(range);
            return;
          }
          throw Error("line not found");
        });
        await page.keyboard.press("Control+Shift+C");
        await page.waitForFunction(async()=>await navigator.clipboard.readText()==="first-lo");
        await page.evaluate(async()=>{getSelection().removeAllRanges();await navigator.clipboard.writeText("solo");});
        assert.deepEqual(await packets(),before,"copy does not send Ctrl+C");
        await page.keyboard.press("Control+Shift+V");
        await page.waitForFunction(n=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).length===n+1,before.length);
        await page.keyboard.press("Enter");
        await page.evaluate(()=>{line(2,"APKC_TTY_DATA "+btoa("\r\nComando: solo\r\nComando: "));});
        await page.getByText("Comando: solo",{exact:true}).waitFor();
        await tap();
        assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")),"tap after clipboard and Enter should focus IME again");
        await page.keyboard.insertText("seguir");
        assert.deepEqual((await packets()).slice(before.length),["solo","\r","seguir"].map(s=>Buffer.from(s).toString("base64")));
        // New unbroken double tap, with no intervening submit, still selects text.
        await page.waitForTimeout(650);
        // Two independent locator.tap() calls can take seconds on a busy CI
        // runner, so Chromium sees two unrelated clicks (detail 1 each).
        // Deliver one physical gesture as a batch with valid touch timestamps.
        // Confirm the browser's trusted double-click recognition before
        // checking the native range; never manufacture the selection in JS.
        const touchPair=async(gap,details)=>{
          await grid.scrollIntoViewIfNeeded();
          const hit=await grid.boundingBox();
          assert(hit);
          const client=await page.context().newCDPSession(page);
          await grid.evaluate(el=>{
            window.deliberateTerminalClicks=[];
            window.deliberateTerminalPointers=[];
            window.deliberateTerminalListener=new AbortController();
            for(const type of ["pointerdown","pointerup","pointercancel"])
              el.addEventListener(type,event=>window.deliberateTerminalPointers.push({
                type,trusted:event.isTrusted,pointer:event.pointerType,time:event.timeStamp
              }),{capture:true,signal:window.deliberateTerminalListener.signal});
            el.addEventListener("click",event=>{
              window.deliberateTerminalClicks.push({trusted:event.isTrusted,detail:event.detail,
                pointer:event.pointerType,time:event.timeStamp});
            },{capture:true,signal:window.deliberateTerminalListener.signal});
          });
          try{
            const x=hit.x+16,y=hit.y+15,start=Date.now()/1000;
            if(gap<.5){
              await Promise.all([
                client.send("Input.dispatchTouchEvent",{type:"touchStart",timestamp:start,touchPoints:[{x,y,id:1}]}),
                client.send("Input.dispatchTouchEvent",{type:"touchEnd",timestamp:start+.025,touchPoints:[]}),
                client.send("Input.dispatchTouchEvent",{type:"touchStart",timestamp:start+gap,touchPoints:[{x,y,id:1}]}),
                client.send("Input.dispatchTouchEvent",{type:"touchEnd",timestamp:start+gap+.025,touchPoints:[]})
              ]);
            }else{
              const single=async()=>{
                // Preserve a short press even if the browser client is slow.
                // The inter-tap pause below remains a real elapsed wait.
                const t=Date.now()/1000;
                await Promise.all([
                  client.send("Input.dispatchTouchEvent",{type:"touchStart",timestamp:t,touchPoints:[{x,y,id:1}]}),
                  client.send("Input.dispatchTouchEvent",{type:"touchEnd",timestamp:t+.025,touchPoints:[]})
                ]);
              };
              await single();await page.waitForTimeout(gap*1000);await single();
            }
            await page.waitForFunction(()=>window.deliberateTerminalClicks.length>=2);
            const {clicks,pointers}=await page.evaluate(()=>({
              clicks:window.deliberateTerminalClicks,pointers:window.deliberateTerminalPointers
            }));
            assert.deepEqual(pointers.map(({type,trusted,pointer})=>({type,trusted,pointer})),
              ["pointerdown","pointerup","pointerdown","pointerup"].map(type=>({type,trusted:true,pointer:"touch"})));
            for(const i of [0,2])assert(Math.abs(pointers[i+1].time-pointers[i].time-25)<5,
              "each physical touch is a short 25ms tap");
            assert.deepEqual(clicks.map(({trusted,detail,pointer})=>({trusted,detail,pointer})),
              details.map(detail=>({trusted:true,detail,pointer:"touch"})));
            const intervalo=clicks[1].time-clicks[0].time;
            assert(gap<.5?Math.abs(intervalo-gap*1000)<5:intervalo>=gap*1000-5,
              "browser receives the intended separation between genuine touch clicks");
            console.log("APKC_TERMINAL_TRUSTED_TOUCH_PAIR",JSON.stringify({clicks,pointers}));
          }finally{
            await client.detach();
            await page.evaluate(()=>window.deliberateTerminalListener.abort());
          }
        };
        await touchPair(.140,[1,2]);
        assert(await page.evaluate(()=>getSelection()?.toString()==="first"),"deliberate double tap may select a terminal word");
        assert.equal((await packets()).length,before.length+3);
        await page.evaluate(()=>getSelection().removeAllRanges());
        // Negative control: identical coordinates, but separate taps. A
        // distant pair must keep keyboard focus, not select a word or inject
        // guest keys. Wait past the previous gesture's last timestamp.
        await page.waitForTimeout(850);
        await touchPair(.750,[1,1]);
        assert(await page.evaluate(()=>getSelection()?.isCollapsed===true),"distant taps cannot select a word");
        assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")));
        assert.deepEqual((await packets()).slice(before.length),["solo","\r","seguir"].map(s=>Buffer.from(s).toString("base64")));
        console.log("APKC_MOBILE_TERMINAL_CLIPBOARD_ENTER_RETAP_IME_AND_DELIBERATE_SELECTION_OK");
      }
      if(process.argv.includes("--enter-focus")){
        const ime=()=>page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime"));
        const packets=()=>page.evaluate(()=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).map(([,s])=>s.trim().slice(2)));
        const accessories=page.getByRole("group",{name:"Teclas de consola"});
        const enter=accessories.getByRole("button",{name:"Enter",exact:true});
        await accessories.getByRole("button",{name:"Abrir teclado de la terminal",exact:true}).tap();
        assert(await ime());
        const baseline=(await packets()).length;
        await page.keyboard.insertText("uno");
        await enter.tap();
        assert(await ime(),"accessory Enter must not take focus from the inline IME");
        await page.keyboard.insertText("dos");
        await page.keyboard.press("Enter");
        assert(await ime(),"physical Enter must not take focus from the inline IME");
        await page.keyboard.insertText("tres");
        // A Chromium editing command through CDP exercises trusted beforeinput
        // (virtual IME line break), without delivering a keydown handler first.
        const cdp=await page.context().newCDPSession(page);
        await cdp.send("Input.dispatchKeyEvent",{type:"rawKeyDown",key:"Unidentified",commands:["InsertLineBreak"]});
        await cdp.send("Input.dispatchKeyEvent",{type:"keyUp",key:"Unidentified"});
        assert(await ime(),"IME line break must not take focus from the inline IME");
        await page.keyboard.insertText("cuatro");
        const withoutComposition=await packets();
        await cdp.send("Input.imeSetComposition",{text:"日",selectionStart:1,selectionEnd:1});
        await enter.tap();
        assert(await ime(),"accessory Enter does not blur a pending IME candidate");
        assert.deepEqual(await packets(),withoutComposition,"a pending candidate is not submitted");
        await cdp.send("Input.insertText",{text:"日本"});
        await page.waitForFunction(n=>sent.filter(([p,s])=>p===2&&s.startsWith("I ")).length===n+1,withoutComposition.length);
        await cdp.detach();
        await enter.tap();
        assert(await ime());
        await page.keyboard.insertText("cinco");
        assert.deepEqual((await packets()).slice(baseline),["uno","\r","dos","\r","tres","\r","cuatro","日本","\r","cinco"].map(x=>Buffer.from(x).toString("base64")));
        console.log("APKC_MOBILE_TERMINAL_TACTILE_HARDWARE_IME_ENTER_KEEP_FOCUS_WITHOUT_RETAP_OK");
      }
      const sentBeforeViewport=await page.evaluate(()=>sent.length);
      const viewport=async()=>page.evaluate(()=>{
        const term=document.querySelector("#guest-terminal"),keys=document.querySelector("#terminal-input");
        const t=term.getBoundingClientRect(),k=keys.getBoundingClientRect(),v=window.visualViewport;
        return {top:t.top,bottom:t.bottom,keyBottom:k.bottom,visibleBottom:v.offsetTop+v.height};
      });
      await page.setViewportSize({width:320,height:350});
      await page.waitForFunction(()=>document.querySelector("#guest-terminal").getBoundingClientRect().height===visualViewport.height);
      const geometry=await viewport();
      assert(geometry.keyBottom<=geometry.visibleBottom&&geometry.bottom<=geometry.visibleBottom&&geometry.top>=0,
        "touch keys remain above the resized visual viewport");
      assert.equal(await page.evaluate(n=>sent.slice(n).some(([p,msg])=>p===2&&msg.startsWith("R ")),sentBeforeViewport),false);
      // Sticky-actions may have fitted the expanded terminal earlier. Depending
      // on Chromium's mobile layout scale, the new viewport can yield the same
      // column count. Seed a known PTY size before opening the inline keyboard.
      await page.evaluate(()=>{
        const size=document.getElementById("terminal-size");
        size.value="normal";
        size.dispatchEvent(new Event("change",{bubbles:true}));
      });
      const keyboard=page.getByRole("button",{name:"Abrir teclado de la terminal",exact:true});
      await keyboard.tap();
      assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")));
      await page.keyboard.insertText("z");
      assert(await page.evaluate(()=>sent.some(([p,msg])=>p===2&&msg==="I eg==\n")));
      {
        const fittedCols=await terminal.locator(".apkc-terminal").evaluate(screen=>{
          const css=getComputedStyle(screen),cell=screen.querySelector(".apkc-terminal-cell-probe").getBoundingClientRect().width;
          const inner=screen.clientWidth-parseFloat(css.paddingLeft)-parseFloat(css.paddingRight);
          return Math.min(240,Math.max(16,Math.floor((inner-1)/cell)));
        });
        assert(fittedCols<80,"narrow expanded view must require fewer than 80 columns");
        const snapshot=await page.evaluate(()=>sent.length);
        const fit=page.locator("#terminal-workspace-fit");
        await fit.tap();
        assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")),
          "touching width fit must keep ongoing terminal keyboard focus");
        await page.keyboard.insertText("ñ");
        const input=await page.evaluate(from=>sent.slice(from).filter(([p])=>p===2),snapshot);
        assert.equal(input.length,2,"one resize and one subsequent edit");
        assert.deepEqual(input[0],[2,`R 24 ${fittedCols}\n`]);
        assert.deepEqual(input[1],[2,"I w7E=\n"]);
        await fit.tap();
        assert(await page.evaluate(()=>document.activeElement.matches(".apkc-terminal-ime")),
          "fitting an already fitted terminal must also preserve focus");
        await page.keyboard.insertText("é");
        assert.deepEqual(await page.evaluate(from=>sent.slice(from).filter(([p])=>p===2),snapshot),
          [[2,`R 24 ${fittedCols}\n`],[2,"I w7E=\n"],[2,"I w6k=\n"]],
          "a repeated same-width fit sends input but no duplicate resize");
        console.log("APKC_MOBILE_TERMINAL_WIDTH_FIT_KEEPS_INLINE_KEYBOARD_OK");
      }
      await page.getByRole("button",{name:"Mostrar más teclas y opciones",exact:true}).tap();
      assert(await page.locator("#terminal-manual-text > summary").isVisible());
      await page.getByRole("button",{name:"Ocultar teclas y opciones adicionales",exact:true}).tap();
      assert(await page.locator("#terminal-manual-text > summary").isHidden());
      await page.getByRole("button",{name:"Ver ventana X11",exact:true}).tap();
      await visible(canvas,true);
      assert.equal(await page.evaluate(()=>document.querySelector("main > h1").inert||document.body.classList.contains("terminal-expanded-page")),false);
      await toggle.tap();
      await visible(terminal,true);
      assert(await expand.isVisible());
      assert(await page.evaluate(()=>vmCount===1));
      await page.setViewportSize({width:320,height:640});
      console.log("APKC_MOBILE_TERMINAL_EXPANDED_KEYS_FIT_VISUAL_VIEWPORT_WITHOUT_REBOOT_OK");
    }
    await toggle.tap();
    await visible(canvas,true);
    await page.locator("#refresh-frame").tap();
    assert(await page.evaluate(()=>sent.some(([port,msg])=>port===1&&/^S(?:[23])?(?: |\n)/.test(msg))));
    if(bridgeFailure){
      await page.evaluate(()=>{
        line(2,"APKC_TTY_DATA "+btoa("\nstill-in-same-console"));
        line(0,"APKC_LOCAL_JAR_DISPLAY_FAILED");
      });
      await visible(terminal,true);
      assert(await canvas.isHidden()&&await toggle.isHidden());
      await page.getByText("still-in-same-console",{exact:true}).waitFor();
      assert.match(await page.locator("#status").textContent(),/consola Java sigue activa/);
      assert(await page.evaluate(()=>vmCount===1 && !vm.listeners["serial0-output-byte"] && !!vm.listeners["serial2-output-byte"]));
      assert(await page.evaluate(()=>document.activeElement.closest("#guest-terminal")!==null));
      const requests=await page.evaluate(()=>sent.length);
      if(!await page.locator("#terminal-manual-text").evaluate(e=>e.open))
        await page.locator("#terminal-manual-text > summary").tap();
      await page.locator("#terminal-text").fill("Después");
      await page.locator("#terminal-send").tap();
      assert.deepEqual(await page.evaluate(requests=>sent.slice(requests),requests),
          [[2,"I "+Buffer.from("Después").toString("base64")+"\n"]]);
      console.log("APKC_MIXED_MOBILE_BRIDGE_FAILURE_RETURNS_TO_LIVE_ORIGINAL_TTY_OK");
    }
    await page.evaluate(()=>{
      line(2,"APKC_TTY_DATA "+btoa("\nfinal-hidden-line"));
      line(2,"APKC_TTY_EXIT 0");
    });
    await visible(terminal,true);
    assert(await canvas.isHidden()&&await toggle.isHidden());
    await page.getByText("second-local-line",{exact:true}).waitFor();
    await page.getByText("final-hidden-line",{exact:true}).waitFor();
    assert.equal(await page.evaluate(()=>vmCount),1);
    if(gamepad){
      assert(await page.locator("#gamepad-enable").isHidden());
      assert(!await page.locator("#gamepad-enable").isChecked());
      const stopReads=await page.evaluate(()=>padReads);
      await page.waitForTimeout(90);
      assert.equal(await page.evaluate(()=>padReads),stopReads);
      console.log("APKC_MIXED_GAMEPAD_OPT_IN_NEUTRAL_SWITCH_AND_EXIT_OK");
    }
    if(bridgeFailure){
      for(const mode of ["mixed","jar"]){
        await page.goto(origin);
        await page.locator("#executable-mode").selectOption(mode);
        await page.locator("#jar-file").setInputFiles(fixture);
        await page.locator("#boot-jar").tap();
        await page.waitForFunction(()=>window.vm?.listeners["serial0-output-byte"]);
        await page.evaluate(()=>line(0,"APKC_LOCAL_JAR_DISPLAY_FAILED"));
        await page.waitForFunction(()=>window.vm===null);
        assert(await terminal.isHidden()&&await canvas.isHidden());
        assert.match(await page.locator("#status").textContent(),/No se pudo abrir la pantalla X11/);
      }
      console.log("APKC_X11_EARLY_UNADMITTED_AND_LEGACY_DISPLAY_FAILURE_STILL_FATAL_OK");
    }
    assert.deepEqual(bad,[]);
    console.log("APKC_MIXED_MOBILE_ONE_VM_TWO_UARTS_VALID_FRAME_TOGGLE_AND_HISTORY_OK",wide?"1024x768":"640x480");
  }catch(error){console.error("fixture",await page.locator("#status").textContent(),bad);throw error;}
  finally{await browser.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
