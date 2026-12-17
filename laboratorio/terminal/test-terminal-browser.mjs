import assert from "node:assert/strict";
import {ncursesZeroWidthFixture} from "./ncurses-zero-width-fixture.mjs";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile,mkdtemp,writeFile,rm} from "node:fs/promises";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {createRequire} from "node:module";
import {fileURLToPath} from "node:url";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const types={"/fixture.html":"text/html","/terminal.css":"text/css","/view.mjs":"text/javascript","/model.mjs":"text/javascript","/wire.mjs":"text/javascript","/sixel.mjs":"text/javascript","/iterm-image.mjs":"text/javascript","/kitty-image.mjs":"text/javascript","/iterm-multipart.mjs":"text/javascript","/kitty-multipart.mjs":"text/javascript","/image-geometry.mjs":"text/javascript"};
const server=http.createServer(async(req,res)=>{
  if(req.method!=="GET"||!Object.hasOwn(types,req.url)){res.writeHead(404).end();return;}
  const payload=await readFile(new URL(req.url.slice(1),root));
  res.writeHead(200,{"Content-Type":types[req.url],"Cache-Control":"no-store","X-Content-Type-Options":"nosniff"});
  res.end(payload);
});
await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
const url="http://127.0.0.1:"+server.address().port;
let browser;
try{
  browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:420,height:720},isMobile:true,hasTouch:true});
  const errors=[], blocked=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>blocked.push(w.url()));
  await page.route("**/*",route=>{
    const q=route.request();
    if(q.url().startsWith(url+"/")&&q.method()==="GET"&&!q.postData())return route.continue();
    blocked.push(q.url());return route.abort();
  });
  await page.goto(url+"/fixture.html");
  const surface=page.getByRole("region",{name:"Terminal Java"});
  await surface.getByText("Vista de terminal ANSI").waitFor();
  assert.equal(await surface.getByText("Vista de terminal ANSI").evaluate(n=>getComputedStyle(n).color),"rgb(124, 203, 126)");
  assert.equal(await surface.locator(".apkc-terminal-cursor").count(),1);
  {
    await page.evaluate(async()=>{
      const {mountTerminal}=await import("/view.mjs");
      const host=document.createElement("div");
      host.id="ime-blur-probe";
      document.body.append(host);
      window.imePackets=[];
      const term=mountTerminal(host,{directTyping:true,onInput:bytes=>{
        imePackets.push(new TextDecoder().decode(bytes));
      }});
      window.imeBlurProbe=term;
      term.openKeyboard();
      const editor=host.querySelector("textarea");
      editor.addEventListener("compositionend",()=>{
        queueMicrotask(()=>document.querySelector("#resize").focus());
      },{once:true});
    });
    const cdp=await page.context().newCDPSession(page);
    await cdp.send("Input.imeSetComposition",{text:"日",selectionStart:1,selectionEnd:1});
    assert.deepEqual(await page.evaluate(()=>imePackets),[]);
    await cdp.send("Input.insertText",{text:"日本"});
    await page.waitForFunction(()=>document.activeElement.id==="resize");
    assert.deepEqual(await page.evaluate(()=>imePackets),["日本"]);
    await page.evaluate(()=>imeBlurProbe.openKeyboard());
    await cdp.send("Input.imeSetComposition",{text:"未",selectionStart:1,selectionEnd:1});
    await cdp.send("Input.imeSetComposition",{text:"",selectionStart:0,selectionEnd:0});
    await page.evaluate(()=>document.querySelector("#resize").focus());
    assert.deepEqual(await page.evaluate(()=>imePackets),["日本"],"cancelled composition is not sent");
    await page.evaluate(()=>{
      imeBlurProbe.openKeyboard();
      document.querySelector("#ime-blur-probe textarea").addEventListener("compositionend",()=>{
        queueMicrotask(()=>imeBlurProbe.suspend());
      },{once:true});
    });
    await cdp.send("Input.imeSetComposition",{text:"東",selectionStart:1,selectionEnd:1});
    assert.deepEqual(await page.evaluate(()=>imePackets),["日本"]);
    await cdp.send("Input.insertText",{text:"東京"});
    await page.waitForFunction(()=>document.querySelector("#ime-blur-probe .apkc-terminal").hidden);
    assert.deepEqual(await page.evaluate(()=>imePackets),["日本","東京"],"confirmed IME before GUI switch");
    await page.evaluate(()=>{
      imeBlurProbe.resume();
      imeBlurProbe.openKeyboard();
    });
    await cdp.send("Input.imeSetComposition",{text:"未",selectionStart:1,selectionEnd:1});
    await page.evaluate(()=>imeBlurProbe.suspend());
    await cdp.send("Input.imeSetComposition",{text:"",selectionStart:0,selectionEnd:0});
    assert.deepEqual(await page.evaluate(()=>imePackets),["日本","東京"],"view switch never sends a candidate");
    await page.evaluate(bytes=>{
      imeBlurProbe.resume();
      imeBlurProbe.openKeyboard();
      imeBlurProbe.output(Uint8Array.from(bytes));
      imePackets.length=0;
      document.querySelector("#ime-blur-probe textarea").addEventListener("compositionend",()=>{
        queueMicrotask(()=>document.querySelector("#resize").focus());
      },{once:true});
    },[...execFileSync("tput",["-T","xterm-256color","fe"])]);
    await cdp.send("Input.imeSetComposition",{text:"京",selectionStart:1,selectionEnd:1});
    assert.deepEqual(await page.evaluate(()=>imePackets),[],"candidate must stay in the editor");
    await cdp.send("Input.insertText",{text:"京都"});
    await page.waitForFunction(()=>document.activeElement.id==="resize");
    assert.deepEqual(await page.evaluate(()=>imePackets),["京都","\x1b[O"],
      "the focused application must receive its text before negotiated focus-out");
    await page.evaluate(()=>{
      imeBlurProbe.openKeyboard();
      imePackets.length=0;
    });
    await cdp.send("Input.imeSetComposition",{text:"未",selectionStart:1,selectionEnd:1});
    await cdp.send("Input.imeSetComposition",{text:"",selectionStart:0,selectionEnd:0});
    await page.locator("#resize").focus();
    assert.deepEqual(await page.evaluate(()=>imePackets),["\x1b[O"],
      "canceled composition cannot enter the PTY even when focus-out is negotiated");
    console.log("APKC_CHROMIUM_IME_TEXT_PRECEDES_NEGOTIATED_FOCUS_OUT_OK");
    await page.evaluate(()=>{
      imeBlurProbe.openKeyboard();
      imePackets.length=0;
      document.querySelector("#ime-blur-probe textarea").addEventListener("compositionend",()=>{
        queueMicrotask(()=>imeBlurProbe.pressKey("ArrowRight"));
      },{once:true});
    });
    await cdp.send("Input.imeSetComposition",{text:"東",selectionStart:1,selectionEnd:1});
    assert.deepEqual(await page.evaluate(()=>imePackets),[],"interim composition stays local");
    await cdp.send("Input.insertText",{text:"東京"});
    await page.waitForFunction(()=>imePackets.length===2);
    assert.deepEqual(await page.evaluate(()=>imePackets),["東京","\x1b[C"],
      "accepted accessory arrow cannot overtake confirmed IME text");
    console.log("APKC_CHROMIUM_IME_TEXT_PRECEDES_ACCESSORY_ARROW_OK");
    await cdp.detach();
    await page.evaluate(()=>{imeBlurProbe.destroy();document.querySelector("#ime-blur-probe").remove();});
    console.log("APKC_TERMINAL_CONFIRMED_IME_SURVIVES_FOCUS_AND_GUI_HANDOFF_OK");
  }
  await surface.focus();
  {
    await page.context().grantPermissions(["clipboard-read","clipboard-write"],{origin:url});
    const receipt=page.locator("#receipt");
    await surface.getByText("Vista de terminal ANSI").evaluate(node=>{
      const range=document.createRange();
      range.selectNodeContents(node);
      const selection=window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      document.querySelector("#receipt").textContent="unchanged";
    });
    await page.keyboard.press("Control+Shift+C");
    assert.equal(await receipt.innerText(),"unchanged","copy must not send Ctrl+C");
    await page.waitForFunction(async()=>await navigator.clipboard.readText()==="Vista de terminal ANSI");
    await page.evaluate(()=>{
      const selection=window.getSelection(),range=document.createRange();
      range.selectNodeContents(document.querySelector("#receipt"));
      selection.removeAllRanges();
      selection.addRange(range);
    });
    await page.keyboard.press("Control+Shift+C");
    assert.equal(await receipt.innerText(),"unchanged","out-of-pane copy never sends input");
    assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),"Vista de terminal ANSI");
    await page.evaluate(async()=>{
      window.getSelection().removeAllRanges();
      await navigator.clipboard.writeText("pega🙂");
    });
    await page.keyboard.press("Control+Shift+V");
    await page.waitForFunction(()=>document.querySelector("#receipt").textContent==="bytes: 70 65 67 61 f0 9f 99 82");
    const pasteMode=(cap)=>[...execFileSync("tput",["-T","xterm-256color",cap])];
    const expectBytes=text=>"bytes: "+Array.from(Buffer.from(text),b=>b.toString(16).padStart(2,"0")).join(" ");
    await page.evaluate(async enable=>{
      window.apkcTerminalFixture.output(Uint8Array.from(enable));
      await navigator.clipboard.writeText("uno\r\ndos🙂\n");
    },pasteMode("BE"));
    await page.keyboard.press("Control+Shift+V");
    await page.waitForFunction(expected=>document.querySelector("#receipt").textContent===expected,
      expectBytes("\x1b[200~uno\ndos🙂\n\x1b[201~"));
    assert(await surface.evaluate(n=>document.activeElement===n),"paste must leave focus in the terminal");
    await page.evaluate(disable=>window.apkcTerminalFixture.output(Uint8Array.from(disable)),pasteMode("BD"));
    await page.evaluate(()=>{document.querySelector("#receipt").textContent="unchanged";});
    await page.keyboard.press("Control+Shift+V");
    assert.equal(await receipt.innerText(),"unchanged","normal mode must not send or merge multiline");
    await page.keyboard.press("Enter");
    assert.equal(await receipt.innerText(),"bytes: 0d");
    assert(await surface.evaluate(n=>document.activeElement===n),"Enter keeps focus");
    await page.keyboard.press("Control+C");
    assert.equal(await receipt.innerText(),"bytes: 03");
    console.log("APKC_CHROMIUM_TERMINAL_CLIPBOARD_SHORTCUTS_KEEP_CTRL_C_OK");
    console.log("APKC_CHROMIUM_TRUSTED_MULTILINE_PASTE_NEGOTIATED_AND_ATOMIC_OK");
  }
  const cursor=surface.locator(".apkc-terminal-cursor");
  const styleCommand=async code=>{
    // Compile the exact escape using the installed ncurses xterm terminfo.
    const bytes=[...execFileSync("tput",["-T","xterm-256color","Ss",String(code)])];
    assert.deepEqual(bytes,[27,91,48+code,32,113]);
    await page.evaluate(bytes=>window.apkcTerminalFixture.output(Uint8Array.from(bytes)),bytes);
    await cursor.and(surface.locator(`[data-cursor-style="${code||1}"]`)).waitFor();
  };
  const css=prop=>cursor.evaluate((n,p)=>getComputedStyle(n)[p],prop);
  await page.emulateMedia({reducedMotion:"reduce"});
  await styleCommand(6);
  assert.match(await css("boxShadow"),/2px 0px 0px 0px inset/);
  await styleCommand(3);
  assert.match(await css("boxShadow"),/0px -2px 0px 0px inset/);
  assert.equal(await css("animationName"),"none");
  await page.emulateMedia({reducedMotion:"no-preference"});
  assert.equal(await css("animationName"),"apkc-cursor-line");
  await styleCommand(0);
  assert.equal(await css("animationName"),"apkc-cursor-block");
  await styleCommand(2);
  assert.equal(await css("animationName"),"none");
  console.log("APKC_TERMINAL_CHROMIUM_REAL_TERMINFO_CURSOR_SHAPES_REDUCED_MOTION_OK");
  const ncurses=cap=>[...execFileSync("tput",["-T","xterm-256color",cap])];
  const emit=bytes=>page.evaluate(bytes=>window.apkcTerminalFixture.output(Uint8Array.from(bytes)),bytes);
  const keyBytes=cap=>"bytes: "+ncurses(cap).map(b=>b.toString(16).padStart(2,"0")).join(" ");
  const frameAlignment=await page.evaluate(async packets=>{
    const {mountTerminal}=await import("/view.mjs");
    const host=document.createElement("div"), e=new TextEncoder();
    document.body.append(host);
    const responses=[];
    const t=mountTerminal(host,{cols:16,rows:8,onInput:bytes=>responses.push(new TextDecoder().decode(bytes))});
    t.output(e.encode("BASE\x1b[?1049h"));
    for(const packet of packets)t.output(Uint8Array.from(packet));
    t.output(e.encode("\x1b[?6h\x1b#8"));
    await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
    const rows=[...host.querySelectorAll(".apkc-terminal-row")].map(x=>x.textContent);
    const cursor=host.querySelector(".apkc-terminal-row .apkc-terminal-cursor")?.textContent;
    t.output(e.encode("\x1b[6n\x1b[?1049l"));
    await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
    const restore=host.querySelector(".apkc-terminal-row").textContent.trimEnd();
    t.destroy(); host.remove();
    return [rows,cursor,responses,restore];
  },[[...execFileSync("tput",["-T","xterm-256color","csr","1","5"])],[...execFileSync("tput",["-T","xterm-256color","cup","4","5"])],ncurses("bold")]);
  assert.deepEqual(frameAlignment,[Array(8).fill("E".repeat(16)),"E",["\x1b[1;1R"],"BASE"]);
  console.log("APKC_CHROMIUM_TOUCH_DECALN_ALIGN_AND_RESTORE_ACTIVE_ALT_PAGE_OK");

  const bell=ncurses("bel");
  assert.deepEqual(bell,[7]);
  const bellMark=page.locator(".apkc-terminal-bell");
  assert.equal(await bellMark.count(),1);
  await emit([27,93,48,59,88,...bell]);
  assert(await bellMark.isHidden(),"BEL-terminated OSC is not itself an alarm");
  await emit(bell);
  await bellMark.waitFor({state:"visible"});
  assert.equal(await bellMark.getAttribute("aria-hidden"),"true");
  assert.equal(await bellMark.evaluate(node=>getComputedStyle(node).animationName),"none");
  await emit(Array(500).fill(7));
  await bellMark.waitFor({state:"hidden",timeout:1800});
  await emit(bell);
  assert(await bellMark.isHidden(),"an output flood cannot immediately repeat a transient notification");
  const states=await page.evaluate(async bytes=>{
    const {mountTerminal}=await import("/view.mjs"), host=document.createElement("div");
    document.body.append(host);
    const term=mountTerminal(host), notice=host.querySelector(".apkc-terminal-bell");
    const pulse=()=>term.output(Uint8Array.from(bytes));
    term.suspend();
    pulse();
    term.resume();
    const hiddenBell=notice.hidden;
    pulse();
    const liveBell=!notice.hidden;
    term.finish();
    const stopped=notice.hidden;
    pulse();
    const finished=notice.hidden;
    term.destroy();
    const removed=!host.querySelector(".apkc-terminal-bell");
    host.remove();
    return [hiddenBell,liveBell,stopped,finished,removed];
  },bell);
  assert.deepEqual(states,[true,true,true,true,true],"no replay, no alert after exit, clean teardown");
  console.log("APKC_CHROMIUM_NCURSES_BEL_LOCAL_NONFLASHING_NOTICE_OK");

  const flashResult=await page.evaluate(async bytes=>{
    const {mountTerminal}=await import("/view.mjs"), host=document.createElement("div");
    document.body.append(host);
    const term=mountTerminal(host), notice=host.querySelector(".apkc-terminal-bell");
    const emit=text=>term.output(new TextEncoder().encode(text));
    emit("KEEP\x1b[?5h");
    const persistent=notice.hidden;
    emit("\x1b[?5l");
    const clear=notice.hidden;
    term.output(Uint8Array.from(bytes));
    const alert=!notice.hidden;
    await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
    const kept=host.querySelector(".apkc-terminal-row")?.textContent.trimEnd();
    const nonFlashing=getComputedStyle(notice).animationName;
    term.destroy();host.remove();
    return [persistent,clear,alert,kept,nonFlashing];
  },ncurses("flash"));
  assert.deepEqual(flashResult,[true,true,true,"KEEP","none"],"coalesced real ncurses flash remains visible as a nonflashing notice");
  console.log("APKC_CHROMIUM_TOUCH_COALESCED_NCURSES_FLASH_NOTICE_OK");
  const alertDb=await mkdtemp(join(tmpdir(),"apkc-visual-alert-"));
  try{
    const source=fileURLToPath(new URL("./terminfo/apkc-256color.ti",root));
    const env={...process.env,TERM:"apkc-256color",TERMINFO:alertDb,TERMINFO_DIRS:alertDb,HOME:alertDb,LC_ALL:"C"};
    execFileSync("tic",["-x","-o",alertDb,source],{env});
    const alert=[...execFileSync("tput",["flash"],{env})];
    assert.deepEqual(alert,[7]);
    const result=await page.evaluate(async bytes=>{
      const {mountTerminal}=await import("/view.mjs");
      const host=document.createElement("div"), e=new TextEncoder();
      document.body.append(host);
      const writes=[];
      const term=mountTerminal(host,{onInput:input=>writes.push([...input])});
      const notice=host.querySelector(".apkc-terminal-bell");
      try{
        term.output(e.encode("KEEP"));
        term.suspend();
        term.output(Uint8Array.from(bytes));
        term.resume();
        const noReplay=notice.hidden;
        term.output(Uint8Array.from(bytes));
        const visible=!notice.hidden;
        await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
        return [noReplay,visible,host.querySelector(".apkc-terminal-row").textContent.trimEnd(),
          getComputedStyle(notice).animationName,writes];
      }finally{term.destroy();host.remove();}
    },alert);
    assert.deepEqual(result,[true,true,"KEEP","none",[]]);
  }finally{await rm(alertDb,{recursive:true,force:true});}
  console.log("APKC_CHROMIUM_TOUCH_CUSTOM_TERMINFO_VISUAL_ALERT_NO_REPLAY_OK");
  await emit(ncurses("smkx"));
  await page.keyboard.press("Numpad7");
  assert.equal(await page.locator("#receipt").innerText(),keyBytes("ka1"));
  await page.keyboard.press("NumpadEnter");
  assert.equal(await page.locator("#receipt").innerText(),keyBytes("kent"));
  await page.keyboard.press("Enter");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 0d");
  await emit(ncurses("rmkx"));
  console.log("APKC_TERMINAL_CHROMIUM_NCURSES_REAL_KEYPAD_CODES_OK");
  {
    await page.evaluate(async([sc,rc])=>{
      const {mountTerminal}=await import("/view.mjs");
      const host=document.createElement("div");
      host.id="wrap-probe";
      document.body.append(host);
      const term=mountTerminal(host,{cols:16,rows:8});
      const emit=text=>term.output(new TextEncoder().encode(text));
      emit("0123456789abcdef"+sc+"\x1b[4;4H!");
      emit(rc.slice(0,1));emit(rc.slice(1)+"Z");
      window.removeWrapProbe=()=>{term.destroy();host.remove();};
    },[ncurses("sc"),ncurses("rc")].map(seq=>String.fromCharCode(...seq)));
    const wrapRows=page.locator("#wrap-probe .apkc-terminal-row");
    await wrapRows.nth(1).getByText(/^Z/).waitFor();
    assert.equal((await wrapRows.nth(0).innerText()).trim(),"0123456789abcdef");
    assert.equal((await wrapRows.nth(1).innerText()).trim(),"Z");
    assert.equal((await wrapRows.nth(3).innerText()).trim(),"!");
    await page.evaluate(()=>removeWrapProbe());
    console.log("APKC_TOUCH_CHROMIUM_NCURSES_RESTORE_PENDING_WRAP_OK");
  }
  {
    const caps=[...execFileSync("tput",["-T","linux","initc","2","1000","0","500"])];
    const reset=[...execFileSync("tput",["-T","linux","oc"])];
    await page.evaluate(async({caps,reset})=>{
      const {mountTerminal}=await import("/view.mjs");
      const host=document.createElement("div");
      host.id="palette-drain-probe";
      document.body.append(host);
      const term=mountTerminal(host,{cols:24,rows:8});
      const emit=text=>term.output(new TextEncoder().encode(text));
      emit("\x1b[32mBEFORE ");
      for(const byte of caps)term.output(Uint8Array.of(byte));
      emit("AFTER ");
      for(const byte of reset)term.output(Uint8Array.of(byte));
      emit("RESET");
      window.removePaletteDrainProbe=()=>{term.destroy();host.remove();};
    },{caps,reset});
    const paletteRow=page.locator("#palette-drain-probe .apkc-terminal-row").first();
    await paletteRow.getByText("BEFORE AFTER RESET",{exact:true}).waitFor();
    assert.equal(await paletteRow.getByText("BEFORE AFTER RESET",{exact:true}).evaluate(n=>getComputedStyle(n).color),"rgb(124, 203, 126)");
    await page.evaluate(()=>removePaletteDrainProbe());
    console.log("APKC_TOUCH_CHROMIUM_NCURSES_LINUX_PALETTE_DRAIN_FIXED_COLOR_OK");
  }
  const decBytes=txt=>emit([...new TextEncoder().encode(txt)]);
  await decBytes("\x1b[?6");await decBytes("6h");
  await page.keyboard.press("Numpad7");
  assert.equal(await page.locator("#receipt").innerText(),keyBytes("ka1"));
  await page.keyboard.press("NumpadEnter");
  assert.equal(await page.locator("#receipt").innerText(),keyBytes("kent"));
  await page.keyboard.press("Enter");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 0d");
  await decBytes("\x1b[?66l");
  await page.keyboard.press("NumpadEnter");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 0d");
  console.log("APKC_TOUCH_CHROMIUM_DECNKM_KEYPAD_AND_PRIMARY_ENTER_OK");
  const centerKeyboard=await page.context().newCDPSession(page);
  async function physicalClear(code){
    for(const type of ["rawKeyDown","keyUp"])
      await centerKeyboard.send("Input.dispatchKeyEvent",{type,key:"Clear",code,
        windowsVirtualKeyCode:12,location:code==="Numpad5"?3:0,isKeypad:code==="Numpad5"});
  }
  await physicalClear("Numpad5");
  assert.equal(await page.locator("#receipt").innerText(),keyBytes("kbeg"));
  await decBytes("\x1b[?66h");
  await physicalClear("Numpad5");
  assert.equal(await page.locator("#receipt").innerText(),keyBytes("kb2"));
  await decBytes("\x1b[?66l");
  await physicalClear("Clear");
  assert.equal(await page.locator("#receipt").innerText(),keyBytes("kb2"),"standalone Clear sends nothing");
  await centerKeyboard.detach();
  console.log("APKC_TOUCH_CHROMIUM_NCURSES_NUMPAD_CENTER_MODES_OK");
  for(const [key,cap] of [["Shift+Tab","kcbt"],["F1","kf1"],["F12","kf12"],
    ["Shift+F1","kf13"],["Shift+F12","kf24"]]){
    await page.keyboard.press(key);
    assert.equal(await page.locator("#receipt").innerText(),keyBytes(cap),key);
  }
  console.log("APKC_TOUCH_CHROMIUM_NCURSES_FUNCTION_AND_BACKTAB_BYTES_OK");


  {
    await page.evaluate(async()=>{
      const {mountTerminal}=await import("/view.mjs");
      const host=document.createElement("div");
      host.id="keypad-direct-probe";
      document.body.append(host);
      window.directKeypadPackets=[];
      window.directKeypadProbe=mountTerminal(host,{directTyping:true,onInput:bytes=>{
        directKeypadPackets.push(new TextDecoder().decode(bytes));
      }});
    });
    const grid=page.locator("#keypad-direct-probe .apkc-terminal-grid");
    await grid.tap({position:{x:20,y:10}});
    assert(await page.locator("#keypad-direct-probe textarea").evaluate(n=>document.activeElement===n),
      "touch activates direct keyboard input");
    const setKeypad=mode=>page.evaluate(sequence=>directKeypadProbe.output(new TextEncoder().encode(sequence)),mode);
    const packets=()=>page.evaluate(()=>directKeypadPackets);
    await setKeypad("\x1b[?66h");
    await page.keyboard.press("NumpadAdd");
    assert.deepEqual(await packets(),["\x1bOk"],"direct editor sends negotiated keypad instead of literal +");
    await page.keyboard.press("+");
    assert.deepEqual(await packets(),["\x1bOk","+"],"ordinary + remains printable in application keypad mode");
    await setKeypad("\x1b[?66l");
    await page.keyboard.press("NumpadAdd");
    assert.deepEqual(await packets(),["\x1bOk","+","+"],"numeric keypad mode restores literal + without duplicates");
    assert(await page.locator("#keypad-direct-probe textarea").evaluate(n=>document.activeElement===n),
      "negotiating keypad does not blur the editor");
    await page.evaluate(()=>{directKeypadProbe.destroy();document.querySelector("#keypad-direct-probe").remove();});
    await surface.focus();
    console.log("APKC_TOUCH_CHROMIUM_DIRECT_APPLICATION_KEYPAD_OK");
  }

  // Exact Setulc bytes emitted by tmux's RGB terminfo extension, fragmented as over a PTY.
  await decBytes("\x1b[?25l\x1b[9;53;32;4:3m\x1b[58::2::12:");
  await decBytes("34:56mRGB\x1b[58:5:196mINDEX\x1b[59mDEFAULT");
  const underlineDecorations=async label=>surface.getByText(label,{exact:true}).evaluate(n=>{
    const inline=getComputedStyle(n),outer=getComputedStyle(n.parentElement);
    return [inline.color,inline.textDecorationColor,inline.textDecorationStyle,inline.textDecorationLine,
      outer.textDecorationColor,outer.textDecorationLine];
  });
  const green="rgb(124, 203, 126)";
  assert.deepEqual(await underlineDecorations("RGB"),[green,"rgb(12, 34, 56)","wavy","underline",green,"overline line-through"]);
  assert.deepEqual(await underlineDecorations("INDEX"),[green,"rgb(255, 0, 0)","wavy","underline",green,"overline line-through"]);
  assert.deepEqual(await underlineDecorations("DEFAULT"),[green,green,"wavy","underline",green,"overline line-through"]);
  await decBytes("\x1b[0m\x1b[?25h");
  console.log("APKC_TOUCH_CHROMIUM_TMUX_UNDERLINE_COLOR_INDEPENDENT_OK");
  await page.keyboard.press("ArrowLeft");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 1b 5b 44");
  await page.keyboard.press("Control+c");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 03");
  await page.keyboard.press("Shift+Escape");
  assert.equal(await surface.evaluate(n=>n===document.activeElement),false);
  await page.keyboard.press("ArrowRight");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 03");

  await page.locator("#resize").click();
  assert.equal(await page.locator("#receipt").innerText(),"tamaño: 100×32");
  await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row").length===32);

  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1b[?1049h\x1b[?25l"));
    term.output(e.encode("\x1b]8;;https://outside.invalid/stolen\x1b\\<img src=x onerror=alert(1)>"));
  });
  await surface.getByText("<img src=x onerror=alert(1)>").waitFor();
  assert.equal(await surface.locator("script,img,a").count(),0);
  assert.equal(await surface.locator(".apkc-terminal-cursor").count(),0);
  assert.equal(await surface.getByText("Vista de terminal ANSI").count(),0);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?1049l\x1b[?25h")));
  await surface.getByText("Vista de terminal ANSI").waitFor();
  assert.equal(await surface.getByText("<img src=x onerror=alert(1)>").count(),0);
  // Real renderer on a touch viewport. The authored terminal stream scrolls
  // only the data region; the fixed TUI header and footer remain visible.
  await page.evaluate(()=>{
    window.apkcTerminalFixture.output(new TextEncoder().encode(
      "\x1b[2J\x1b[1;1HFIXED TOP\x1b[2;1HALPHA\x1b[3;1HBETA"+
      "\x1b[4;1HGAMMA\x1b[5;1HFIXED BOTTOM\x1b[2;4r\x1b[4;1H\n"
    ));
  });
  const visibleRows=surface.locator(".apkc-terminal-row");
  await visibleRows.nth(1).getByText("BETA").waitFor();
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,5).map(r=>r.trim()),
    ["FIXED TOP","BETA","GAMMA","","FIXED BOTTOM"]);
  await page.evaluate(()=>{
    const rows=document.querySelectorAll(".apkc-terminal-row");
    window.apkcRowsBeforeEdit=[rows[0],rows[1],rows[4]];
  });
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1b[2;1Habcdefgh\x1b[2;3H\x1b[2@\x1b[1P\x1b[2;5H\x1b[2X"
  )));
  await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row")[1]?.textContent.trim()==="ab c  fgh");
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,5).map(r=>r.trim()),
    ["FIXED TOP","ab c  fgh","GAMMA","","FIXED BOTTOM"]);
  assert.deepEqual(await page.evaluate(()=>{
    const rows=document.querySelectorAll(".apkc-terminal-row");
    return [0,1,4].map((row,i)=>rows[row]===window.apkcRowsBeforeEdit[i]);
  }),[true,false,true]);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1b[?25l\x1b[44m\x1b[4;1H\n\x1b[0m"
  )));
  await visibleRows.nth(1).getByText("GAMMA").waitFor();
  const painted=await visibleRows.nth(3).locator("span").evaluateAll(
    nodes=>nodes.map(n=>[n.textContent.length,getComputedStyle(n).backgroundColor]));
  assert.deepEqual(painted,[[100,"rgb(106, 155, 224)"]],"the replacement row stays blue after SGR reset");
  assert.equal(await visibleRows.nth(4).locator("span").first().evaluate(n=>getComputedStyle(n).backgroundColor),"rgb(16, 21, 29)");
  await page.evaluate(()=>{
    window.apkcTerminalFixture.resize(20,8);
    window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?25l"));
  });
  await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row").length===8&&
    !document.querySelector(".apkc-terminal-cursor"));
  assert.equal((await visibleRows.nth(0).textContent()).length,20);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1bc\x1b[?7l"+ "x".repeat(20)+"YZ"
  )));
  await page.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("xxxxx"));
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,2),["x".repeat(19)+"Z"," ".repeat(20)]);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?7h!?")));
  await visibleRows.nth(1).getByText("?").waitFor();
  assert.equal(await visibleRows.nth(0).textContent(),"x".repeat(19)+"!");
  await page.evaluate(()=>{
    const e=new TextEncoder(),terminal=window.apkcTerminalFixture;
    terminal.output(e.encode("\x1bcTOP\x1b[5;1HFOOT\x1b[2;4r\x1b[?"));
    terminal.output(e.encode("6h\x1b[3;1HREL\x1b[?6l\x1b[1;6HABS"));
  });
  await visibleRows.nth(0).getByText("ABS").waitFor();
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,5).map(row=>row.trimEnd()),
    ["TOP  ABS","","","REL","FOOT"],"origin relative only inside the requested band");
  await page.evaluate(()=>{
    const e=new TextEncoder(),terminal=window.apkcTerminalFixture;
    terminal.output(e.encode("\x1bc\x1b[3g\x1b[6G\x1b"));
    terminal.output(e.encode("H\x1b[13G\x1bH\rA\tB\x1b[1IC\x1b[2ZD"));
  });
  await visibleRows.nth(0).getByText("D").waitFor();
  assert.equal((await visibleRows.nth(0).textContent()).trimEnd(),"A    D      C",
    "programmed tabs align output and back-tab returns to the previous custom stop");
  // Fragmented terminfo-style REP through the real touch-layout DOM renderer.
  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[32m-\x1b[1"));
    term.output(e.encode("2bDONE"));
  });
  await visibleRows.nth(0).getByText("-------------DONE").waitFor();
  assert.equal(await visibleRows.nth(0).getByText("-------------DONE").evaluate(n=>getComputedStyle(n).color),
    "rgb(124, 203, 126)");
  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[?25l\x1b[3;"));
    term.output(e.encode("4mBoth\x1b[23mUnder\x1b[24mPlain"));
  });
  await visibleRows.nth(0).getByText("Under",{exact:true}).waitFor();
  const decorations=await visibleRows.nth(0).locator("span").evaluateAll(nodes=>nodes.map(node=>{
    const style=getComputedStyle(node);
    return [node.textContent.trimEnd(),style.fontStyle,style.textDecorationLine];
  }));
  assert.deepEqual(decorations,[["Both","italic","underline"],["Under","normal","underline"],["Plain","normal","none"]]);
  // ECMA-48 overline, independent of adjacent SGR styles and concealment.
  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[?25l\x1b[4;9;5"));
    term.output(e.encode("3mA\x1b[55mB\x1b[53;8mX\x1b[28;24;29mC\x1b[0mD"));
  });
  await visibleRows.nth(0).getByText("C",{exact:true}).waitFor();
  const overlined=await visibleRows.nth(0).locator("span").evaluateAll(nodes=>nodes.map(node=>[
    node.textContent.trimEnd(),getComputedStyle(node).textDecorationLine.split(" ").sort().join(" ")
  ]));
  assert.deepEqual(overlined.slice(0,5),[
    ["A","line-through overline underline"],["B","line-through underline"],
    ["","none"],["C","overline"],["D","none"]
  ]);
  console.log("APKC_TERMINAL_CHROMIUM_ECMA48_OVERLINE_OK");
  const smulx=n=>execFileSync("tput",["-T","tmux-256color","Smulx",String(n)]);
  const styled=Buffer.concat([
    Buffer.from("\x1bc\x1b[?25l\x1b[9;53m"),
    ...[0,1,2,3,4,5].flatMap((n)=>[smulx(n),Buffer.from(String(n))]),Buffer.from("\x1b[8mX\x1b[0mStyled")
  ]);
  await page.evaluate(bytes=>{
    for(const byte of bytes)window.apkcTerminalFixture.output(Uint8Array.of(byte));
  },[...styled]);
  await visibleRows.nth(0).getByText("Styled",{exact:true}).waitFor();
  const styledRows=await visibleRows.nth(0).locator(":scope > span").evaluateAll(nodes=>nodes.map(node=>{
    const outer=getComputedStyle(node),inner=node.firstElementChild;
    const normalized=s=>s.split(" ").sort().join(" ");
    return [node.textContent.trimEnd(),normalized(outer.textDecorationLine),outer.textDecorationStyle,
      inner?getComputedStyle(inner).textDecorationStyle:null];
  }));
  assert.deepEqual(styledRows.slice(0,7),[
    ["0","line-through overline","solid",null],["1","line-through overline underline","solid",null],
    ...["double","wavy","dotted","dashed"].map((style,i)=>[String(i+2),"line-through overline","solid",style]),
    [" Styled","none","solid",null]
  ]);
  assert(!(await visibleRows.nth(0).textContent()).includes("X"));
  console.log("APKC_CHROMIUM_REAL_NCURSES_SMULX_STYLE_AND_DECORATION_ISOLATION_OK");

  // The installed xterm terminfo supplies the faint and strike sequences.
  const tputAttr=name=>execFileSync("tput",["-T","xterm-256color",name]);
  const hidden=Buffer.concat([Buffer.from("\x1bc\x1b[?25l\x1b[44;4;9m["),
    tputAttr("invis"),Buffer.from("probe\x1b[28m]\x1b[0mDone")]);
  await page.evaluate(bytes=>{
    for(const byte of bytes)window.apkcTerminalFixture.output(Uint8Array.of(byte));
  },[...hidden]);
  await visibleRows.nth(0).getByText("Done",{exact:true}).waitFor();
  const conceal=await visibleRows.nth(0).locator("span").evaluateAll(nodes=>nodes.map(node=>{
    const style=getComputedStyle(node);
    return [node.textContent,style.backgroundColor,style.textDecorationLine];
  }));
  assert.deepEqual(conceal.slice(0,3),[
    ["[","rgb(106, 155, 224)","underline line-through"],
    ["     ","rgb(106, 155, 224)","none"],
    ["]","rgb(106, 155, 224)","underline line-through"]
  ]);
  assert(!(await visibleRows.nth(0).textContent()).includes("probe"));
  console.log("APKC_TERMINAL_CHROMIUM_REAL_TERMINFO_CONCEAL_PRESERVES_BACKGROUND_OK");
  const contrast=Buffer.concat([Buffer.from("\x1bc\x1b[?25l\x1b[1;31;44;4m"),
    tputAttr("dim"),tputAttr("smxx"),Buffer.from("A\x1b[22mB"),
    tputAttr("rmxx"),Buffer.from("C\x1b[2;7mD\x1b[0mE")]);
  await page.evaluate(bytes=>{
    for(const byte of bytes)window.apkcTerminalFixture.output(Uint8Array.of(byte));
  },[...contrast]);
  await visibleRows.nth(0).getByText("E",{exact:true}).waitFor();
  const attributes=await visibleRows.nth(0).locator("span").evaluateAll(nodes=>nodes.map(node=>{
    const style=getComputedStyle(node);
    return [node.textContent.trimEnd(),style.color,style.backgroundColor,style.fontWeight,style.textDecorationLine];
  }));
  assert.deepEqual(attributes,[
    ["A","rgb(177, 117, 148)","rgb(106, 155, 224)","700","underline line-through"],
    ["B","rgb(224, 91, 98)","rgb(106, 155, 224)","400","underline line-through"],
    ["C","rgb(224, 91, 98)","rgb(106, 155, 224)","400","underline"],
    ["D","rgb(153, 129, 174)","rgb(224, 91, 98)","400","underline"],
    ["E","rgb(228, 233, 240)","rgb(16, 21, 29)","400","none"]
  ]);
  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[?25l\x1b[38;5;19"));
    term.output(e.encode("6;48;5;25mHot\x1b[38;5;232;48;5;255mGray\x1b[7mInv\x1b[0mDone"));
  });
  await visibleRows.nth(0).getByText("Done",{exact:true}).waitFor();
  console.log("APKC_TERMINAL_CHROMIUM_REAL_TERMINFO_FAINT_STRIKE_OK");
  const palette=await visibleRows.nth(0).locator("span").evaluateAll(nodes=>nodes.map(node=>{
    const style=getComputedStyle(node);
    return [node.textContent.trimEnd(),style.color,style.backgroundColor];
  }));
  assert.deepEqual(palette,[
    ["Hot","rgb(255, 0, 0)","rgb(0, 95, 175)"],
    ["Gray","rgb(8, 8, 8)","rgb(238, 238, 238)"],
    ["Inv","rgb(238, 238, 238)","rgb(8, 8, 8)"],
    ["Done","rgb(228, 233, 240)","rgb(16, 21, 29)"]
  ]);
  console.log("APKC_TERMINAL_CHROMIUM_MOBILE_INDEXED_PALETTE_OK");
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1bc\x1b[?25l\x1b[38;2;4;136;251;48:2::255:91:0mRGB\x1b[0mRESET")));
  const direct=visibleRows.nth(0).getByText("RGB",{exact:true});
  await direct.waitFor();
  assert.deepEqual(await direct.evaluate(n=>[getComputedStyle(n).color,getComputedStyle(n).backgroundColor]),
    ["rgb(4, 136, 251)","rgb(255, 91, 0)"]);
  console.log("APKC_TERMINAL_CHROMIUM_RGB_TEXT_DIRECT_COLOR_OK");
  if(process.argv.includes("--graphics")) {
    const output=async s=>page.evaluate(s=>window.apkcTerminalFixture.output(new TextEncoder().encode(s)),s);
    const cancelledTiles=surface.locator("canvas.apkc-terminal-image");
    await output("\x1bc\x1bP7;1q\"1;1;2;2#2;2;100;0;0@@");
    await output("\x18RECUPERADO");
    await visibleRows.nth(0).getByText("RECUPERADO",{exact:true}).waitFor();
    assert.equal(await cancelledTiles.count(),0,"cancelled SIXEL cannot draw");
    await output("\x1b[2;1H\x1bP7;1q\"1;1;2;2#2;2;100;0;0@@\x1b\\");
    await cancelledTiles.first().waitFor();
    assert.equal(await cancelledTiles.count(),1,"next valid SIXEL paints");
    await output("\x1b[3;1H\x1b]1337;File=inline=1:unfinished");
    await output("\x1aSIGUE");
    await visibleRows.nth(2).getByText("SIGUE",{exact:true}).waitFor();
    assert.equal(await cancelledTiles.count(),1,"cancelled OSC leaves committed SIXEL intact");
    console.log("APKC_TERMINAL_CHROMIUM_CANCELLED_IMAGES_RESUME_PLAIN_OUTPUT_OK");
    const jpeg=execFileSync("convert",["-size","16x8","xc:red","-fill","blue","-draw","rectangle 8,0 15,7",
      "-sampling-factor","1x1","-set","comment","PRIVATE_TEST","jpeg:-"],{maxBuffer:32768});
    const b64=jpeg.toString("base64");
    const upstream=process.env.APKC_IMGCAT;
    const real=upstream?[["--legacy"],[]].map(flags=>execFileSync("bash",[upstream,...flags],{
      input:jpeg,env:{...process.env,TERM:"xterm"},maxBuffer:32768
    }).toString("ascii")):null;
    if(real) {
      assert.ok(real[0].includes("1337;File="));
      assert.ok(real[1].includes("1337;MultipartFile=")&&real[1].includes("1337;FileEnd"));
    }
    const jpegTiles=surface.locator("canvas.apkc-terminal-image");
    await page.evaluate(({b64,bytes,real})=>{
      const e=new TextEncoder(),t=window.apkcTerminalFixture;
      const feed=record=>t.output(e.encode("\x1b]1337;"+record+"\x07"));
      t.output(e.encode("\x1bc\x1b[?25l"));
      if(real)t.output(e.encode(real[0]));
      else feed("File=inline=1;size="+bytes+":"+b64);
      feed("File=inline=0:"+b64);
      feed("File=inline=1;type=image/png:"+b64);
      t.output(e.encode("\x1b[5;4H"));
      if(real)t.output(e.encode(real[1]));
      else {
        feed("MultipartFile=inline=1;type=image/jpeg;size="+bytes);
        for(let i=0;i<b64.length;i+=91)feed("FilePart="+b64.slice(i,i+91));
        feed("FileEnd");
      }
    },{b64,bytes:jpeg.length,real});
    await page.waitForFunction(()=>[...document.querySelectorAll("canvas.apkc-terminal-image")].length===2&&
      [...document.querySelectorAll("canvas.apkc-terminal-image")].every(c=>c.getContext("2d").getImageData(2,4,1,1).data[3]===255));
    const samples=await jpegTiles.evaluateAll(nodes=>nodes.map(c=>{
      const ctx=c.getContext("2d");
      return [c.width,c.height,...ctx.getImageData(2,4,1,1).data,...ctx.getImageData(13,4,1,1).data];
    }));
    assert.deepEqual(samples[0],samples[1]);
    assert.deepEqual(samples[0].slice(0,2),[16,8]);
    assert.ok(samples[0].slice(2).every((v,i)=>Math.abs(v-[255,0,0,255,0,0,255,255][i])<8));
    console.log("APKC_TERMINAL_CHROMIUM_ITERM_JPEG_SINGLE_AND_MULTIPART_PIXELS_OK"+(real?" official imgcat":" authored OSC"));
    // Independent encoder outputs. In Chromium the terminal must paint each
    // RGBA pixel; the reference is the PPM source, not our decoder.
    const columns=11, rows=7;
    const rgb=Buffer.from(Uint8Array.from({length:columns*rows*3},(_,i)=>
      ((Math.floor(i/3)+i%3)%3===0?255:0)));
    const source=Buffer.concat([Buffer.from(`P6\n${columns} ${rows}\n255\n`),rgb]);
    const sixel=execFileSync("convert",["ppm:-","sixel:-"],{input:source,maxBuffer:32768}).toString("ascii");
    const png=execFileSync("convert",["ppm:-","PNG32:-"],{input:source,maxBuffer:32768});
    const iterm="\x1b]1337;File=inline=1;type=image/png;size="+png.length+":"+png.toString("base64")+"\x07";
    const kitty="\x1b_Ga=T,t=d,f=32,s=2,v=1,q=2;"+Buffer.from([14,153,208,255,9,240,18,111]).toString("base64")+"\x1b\\";
    await page.evaluate(({sixel,iterm,kitty})=>{
      const e=new TextEncoder(),t=window.apkcTerminalFixture;
      const feed=value=>{const data=e.encode(value);for(let i=0;i<data.length;i+=7)t.output(data.slice(i,i+7));};
      feed("\x1bc\x1b[?25l\x1b[2;3H");feed(sixel);feed("\x1b[4;5H");feed(iterm);
      feed("\x1b[6;7H");feed(kitty);
      feed("\x1b]1337;File=inline=0:"+btoa("<html>")+"\x07");
      feed("\x1b]52;c;SGVsbG8=\x07\x1b]8;;https://outside.invalid/test\x1b\\");
    },{sixel,iterm,kitty});
    const images=surface.locator("canvas.apkc-terminal-image");
    await page.waitForFunction(()=>[...document.querySelectorAll(".apkc-terminal-image")].slice(0,2).length===2&&
      document.querySelectorAll(".apkc-terminal-image")[1].getContext("2d").getImageData(0,0,1,1).data[3]===255);
    assert.equal(await images.count(),3);
    const sourceRGBA=Array.from({length:columns*rows},(_,i)=>[...rgb.subarray(i*3,i*3+3),255]).flat();
    const read=async i=>images.nth(i).evaluate(c=>Array.from(c.getContext("2d").getImageData(0,0,c.width,c.height).data));
    assert.deepEqual(await read(0),sourceRGBA);
    assert.deepEqual(await read(1),sourceRGBA);
    const raw=await read(2);
    assert.deepEqual(raw.slice(0,4),[14,153,208,255]);
    assert.ok(raw.slice(4,7).every((n,i)=>Math.abs(n-[9,240,18][i])<=2));
    assert.equal(raw[7],111);
    await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?1049h")));
    await page.waitForFunction(()=>!document.querySelector(".apkc-terminal-image"));
    await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?1049l")));
    await images.nth(2).waitFor();
    await output("\x1b[6;8H"+kitty); // neighboring anonymous placement
    await images.nth(3).waitFor();
    await output("\x1b_Ga=d,d=p,x=7,y=6,q=2;");
    await output("\x1b\\");
    await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-image[aria-label='Imagen Kitty']").length===1);
    assert.equal(await images.nth(2).evaluate(c=>c.style.left),"7ch");
    await output("\x1b_Ga=d,d=i,i=17;\x1b\\");
    await output("\x1b[?1049h"+kitty+"\x1b_Ga=d,d=A;\x1b\\");
    await page.waitForFunction(()=>!document.querySelector(".apkc-terminal-image"));
    await output("\x1b[?1049l");
    await images.nth(2).waitFor();
    await output("\x1b_Ga=d,q=2\x1b\\");
    await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-image").length===2);
    assert.deepEqual(await read(0),sourceRGBA);
    assert.deepEqual(await read(1),sourceRGBA);
    console.log("APKC_CHROMIUM_KITTY_CELL_AND_ALL_DELETES_PRESERVE_SIXEL_ITERM_PIXELS_OK");
    await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[2J")));
    await page.waitForFunction(()=>!document.querySelector(".apkc-terminal-image"));
    // ECH touching the left half of a wide cell also removes the image
    // deposited on its right half. Kitty retains its independent lifetime.
    await output("\x1b[2;2H漢\x1b[2;3H"+sixel+kitty);
    await images.nth(1).waitFor();
    await output("\x1b[2;2H\x1b[X");
    await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-image").length===1,
      undefined,{timeout:2500});
    assert.equal(await images.first().getAttribute("aria-label"),"Imagen Kitty");
    await output("\x1b[2J");
    await page.waitForFunction(()=>!document.querySelector(".apkc-terminal-image"));
    console.log("APKC_CHROMIUM_ERASE_WIDE_PARTNER_CLEARS_TEXT_COUPLED_GRAPHIC_OK");
    const oscBody=value=>"\x1b]1337;"+value+"\x07";
    const escG=value=>"\x1b_G"+value+"\x1b\\";
    const supplied=process.env.APKC_REAL_IMGCAT_MULTIPART;
    const pngBytes=png.toString("base64");
    const split=pngBytes.match(/.{1,24}/g);
    const oscParts=split.map(value=>oscBody("FilePart="+value)).join("");
    const first=oscBody("MultipartFile=inline=1;size="+png.length)+"\x1b[2;2H"+oscParts;
    const final=oscBody("FileEnd");
    const rawMultipart=[14,153,208,255,9,240,18,111];
    const kittyStart=escG("a=T,t=d,f=32,s=2,v=1,q=2,m=1;"+Buffer.from(rawMultipart.slice(0,3)).toString("base64"));
    const kittyEnd=escG("m=0;"+Buffer.from(rawMultipart.slice(3)).toString("base64"));
    await page.evaluate(({first,kittyStart})=>{
      const e=new TextEncoder(),t=window.apkcTerminalFixture;
      t.output(e.encode(first));t.output(e.encode(kittyStart));
    },{first,kittyStart});
    assert.equal(await images.count(),0,"neither incomplete image may paint");
    await page.evaluate(({final,kittyEnd})=>{
      const e=new TextEncoder(),t=window.apkcTerminalFixture;
      t.output(e.encode(final));t.output(e.encode("\x1b[4;4H"));
      for(const ch of kittyEnd)t.output(e.encode(ch));
    },{final,kittyEnd});
    await page.waitForFunction(()=>[...document.querySelectorAll(".apkc-terminal-image")].length===2&&
      document.querySelector(".apkc-terminal-image").getContext("2d").getImageData(0,0,1,1).data[3]===255);
    assert.deepEqual(await read(0),sourceRGBA);
    const assembled=await read(1);
    assert.ok(assembled.every((n,i)=>Math.abs(n-rawMultipart[i])<=2));
    assert.equal(await images.nth(1).evaluate(c=>c.style.left),"3ch","Kitty anchors at final chunk cursor");
    await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[2J\x1b[2;2H")));
    const pngParts=pngBytes.match(/.{1,64}/g);
    assert.ok(pngParts.length>1);
    const kittyPng=pngParts.map((part,i)=>escG((i===0?"a=T,t=d,f=100,q=2,":"")+
      "m="+(i===pngParts.length-1?"0":"1")+";"+part));
    await page.evaluate(parts=>{
      const e=new TextEncoder(),t=window.apkcTerminalFixture;
      for(const part of parts)t.output(e.encode(part));
    },kittyPng.slice(0,-1));
    await page.waitForFunction(()=>!document.querySelector(".apkc-terminal-image"));
    await page.evaluate(final=>window.apkcTerminalFixture.output(new TextEncoder().encode(final)),kittyPng.at(-1));
    await page.waitForFunction(()=>document.querySelector(".apkc-terminal-image")?.getContext("2d").getImageData(0,0,1,1).data[3]===255);
    assert.deepEqual(await read(0),sourceRGBA);
    assert.equal(await images.nth(0).getAttribute("aria-label"),"Imagen Kitty");
    await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
      '\x1b[2J\x1b[2;3H\x1bP7;1q"2;1;2;2#1;2;100;0;0@@\x1b\\')));
    await page.waitForFunction(()=>document.querySelector(".apkc-terminal-image")?.getAttribute("aria-label")==="Imagen SIXEL");
    assert.deepEqual(await images.nth(0).evaluate(c=>[c.width,c.height,c.style.width,c.style.height]),
      [2,2,"2px","4px"],"SIXEL CSS honors aspect, original raster stays intact");
    console.log("APKC_TERMINAL_CHROMIUM_KITTY_PNG_AND_SIXEL_ASPECT_OK");
    if(supplied){
      const official=(await readFile(supplied)).toString("ascii");
      assert.match(official,/^\x1b\]1337;MultipartFile=/);
      await page.evaluate(data=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[2J\x1b[2;2H"+data)),official);
      await page.waitForFunction(()=>{
        const el=document.querySelector(".apkc-terminal-image");
        return el?.getAttribute("aria-label")==="Imagen iTerm2"&&
          document.querySelectorAll(".apkc-terminal-image").length===1&&el.getContext("2d").getImageData(0,0,1,1).data[3]===255;
      });
      const actual=await read(0);
      assert.deepEqual(actual,[255,0,0,255,0,0,255,127]);
      const measure=()=>images.nth(0).evaluate(c=>{
        const probe=document.querySelector(".apkc-terminal-cell-probe").getBoundingClientRect();
        return [parseFloat(c.style.width),parseFloat(c.style.height),probe.width,c.width,c.height];
      });
      const firstGeometry=await measure();
      assert.ok(Math.abs(firstGeometry[0]-20*firstGeometry[2]*.4)<.02);
      assert.deepEqual([firstGeometry[1],...firstGeometry.slice(3)],[16,2,1]);
      await page.evaluate(()=>window.apkcTerminalFixture.resize(36,8));
      await page.waitForFunction(()=>parseFloat(document.querySelector(".apkc-terminal-image")?.style.width)>80);
      const resized=await measure();
      assert.ok(Math.abs(resized[0]-36*resized[2]*.4)<.02);
      assert.deepEqual(await read(0),actual);
      console.log("APKC_TERMINAL_CHROMIUM_REAL_DEFAULT_IMGCAT_EXACT_OK");
      console.log("APKC_TERMINAL_CHROMIUM_ITERM_PERCENT_PX_RESIZE_EXACT_OK");
    }
    assert.equal(await surface.locator("script,img,a").count(),0);
    console.log("APKC_TERMINAL_CHROMIUM_SIXEL_ITERM_KITTY_EXACT_PIXELS_OK");
    console.log("APKC_TERMINAL_CHROMIUM_MULTIPART_ITERM_KITTY_ATOMIC_PIXELS_OK");
  }
  const backdrop=await page.evaluate(async()=>{
    const {mountTerminal}=await import("/view.mjs");
    const host=document.createElement("div"), e=new TextEncoder();
    document.body.append(host);
    const term=mountTerminal(host,{cols:12,rows:8});
    const raster=(params)=>'\x1bP7;'+params+'q"1;1;1;2#2;2;100;0;0@\x1b\\';
    try{
      for(const byte of e.encode(raster(0)+"\x1b[?5h\x1b[2;1H"+raster(2)+
          "\x1b[3;1H"+raster(1)+"\x1b[?5l"))term.output(Uint8Array.of(byte));
      await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
      return [...host.querySelectorAll("canvas.apkc-terminal-image")].map(c=>
        [...c.getContext("2d").getImageData(0,0,1,2).data]);
    }finally{term.destroy();host.remove();}
  });
  assert.deepEqual(backdrop,[[255,0,0,255,16,21,29,255],[255,0,0,255,228,233,240,255],[255,0,0,255,0,0,0,0]]);
  console.log("APKC_CHROMIUM_TOUCH_SIXEL_OPAQUE_AND_TRANSPARENT_BACKGROUND_OK");
  // The actual view emits the response into the same byte input as keystrokes,
  // even when unfocused; screen mutations that follow the query cannot change it.
  const query=execFileSync("tput",["-T","xterm-256color","u7"]);
  assert.deepEqual(Array.from(query),[27,91,54,110]);
  await page.evaluate(sequence=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[3;7r\x1b[?6h\x1b[2;8H"));
    term.output(Uint8Array.from(sequence.slice(0,2)));
    term.output(Uint8Array.from([...sequence.slice(2),...e.encode("\x1b[5n\x1b[2;4H")]));
  },Array.from(query));
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 1b 5b 32 3b 38 52 1b 5b 30 6e");
  const flood=await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture,receipt=document.querySelector("#receipt");
    const now=window.performance.now();
    // Make the two writes adjacent at the same monotonic instant.
    Object.defineProperty(window.performance,"now",{configurable:true,value:()=>now});
    try {
      term.output(e.encode("\x1b[5n".repeat(8)));
      const admitted=receipt.textContent.split(" ").length-1;
      receipt.textContent="no reply";
      term.output(e.encode("\x1bc\x1b[5n\x1b[6n\x1b]52;c;?\x07"));
      return [admitted,receipt.textContent];
    } finally {
      delete window.performance.now;
    }
  });
  // Host scheduling between Playwright calls may replenish, never past 8.
  assert.ok(flood[0]>=24&&flood[0]<=32&&flood[0]%4===0);
  assert.equal(flood[1],"no reply","same-turn reset cannot refill response budget");
  const reports=await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture,receipt=document.querySelector("#receipt");
    const now=window.performance.now()+2000;
    Object.defineProperty(window.performance,"now",{configurable:true,value:()=>now});
    const read=()=>String.fromCharCode(...receipt.textContent.slice(7).split(" ").map(s=>parseInt(s,16)));
    try {
      term.output(e.encode("\x1b[?2;4;"));
      term.output(e.encode("0S\x1b[?1;1;0S\x1b[5n"));
      const ordered=read();
      term.output(e.encode("\x1b[?2;4;0S".repeat(12)));
      const remaining=read();
      receipt.textContent="no reply";
      term.output(e.encode("\x1b[6n\x1b[?1;1S"));
      return [ordered,remaining,receipt.textContent];
    }finally{delete window.performance.now;}
  });
  assert.deepEqual(reports,["\x1b[?2;0;512;512S\x1b[?1;0;256S\x1b[0n","\x1b[?2;0;512;512S".repeat(5),"no reply"]);
  console.log("APKC_TERMINAL_CHROMIUM_SIXEL_QUERIES_SHARE_BOUNDED_PTY_INPUT_OK");
  const pasteMode=["BE","BD"].map(cap=>[...execFileSync("tput",["-T","xterm-256color",cap])]);
  const bracket=await page.evaluate(([enable,disable])=>{
    const term=window.apkcTerminalFixture,receipt=document.querySelector("#receipt"),surface=term.element;
    const read=()=>new TextDecoder().decode(Uint8Array.from(receipt.textContent.slice(7).split(" "),s=>parseInt(s,16)));
    term.output(Uint8Array.from(enable.slice(0,3)));
    term.output(Uint8Array.from(enable.slice(3)));
    const sent=term.pasteText("México🙂");
    const bytes=read();
    receipt.textContent="no reply";
    const oversize=term.pasteText("X".repeat(181));
    const invalid=term.pasteText("nueva\n\x1b[201~orden");
    const fake=new DataTransfer();fake.setData("text/plain","synthetic");
    surface.focus();
    surface.dispatchEvent(new ClipboardEvent("paste",{clipboardData:fake,bubbles:true}));
    const suppressed=receipt.textContent;
    term.output(Uint8Array.from(disable));
    const plain=term.pasteText("texto");
    return [sent,bytes,oversize,invalid,suppressed,plain,read()];
  },pasteMode);
  assert.deepEqual(bracket,["sent","\x1b[200~México🙂\x1b[201~","invalid","invalid","no reply","sent","texto"]);
  console.log("APKC_CHROMIUM_REAL_TERMINFO_BRACKETED_PASTE_SAFE_ON_USER_TEXT_OK");
  const paneGeometry=await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture,receipt=document.querySelector("#receipt");
    const cell=document.querySelector(".apkc-terminal-cell-probe").getBoundingClientRect();
    const now=window.performance.now()+4000;
    Object.defineProperty(window.performance,"now",{configurable:true,value:()=>now});
    const read=()=>String.fromCharCode(...receipt.textContent.slice(7).split(" ").map(s=>parseInt(s,16)));
    try{
      term.resize(68,22);
      term.output(e.encode("\x1b[14t\x1b[16t\x1b[18t"));
      const actual=read();
      const expected=`\x1b[4;${Math.round(22*cell.height)};${Math.round(68*cell.width)}t`+
          `\x1b[6;${Math.round(cell.height)};${Math.round(cell.width)}t\x1b[8;22;68t`;
      receipt.textContent="no reply";
      term.output(e.encode("\x1b[14;2t\x1b[15t\x1b[13t\x1b[21t\x1b[8;70;230t"));
      return [actual,expected,receipt.textContent];
    }finally{delete window.performance.now;}
  });
  assert.equal(paneGeometry[0],paneGeometry[1]);
  assert.equal(paneGeometry[2],"no reply");
  console.log("APKC_CHROMIUM_TACTILE_VIRTUAL_PANE_GEOMETRY_OK");
  const modeReplies=await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture,receipt=document.querySelector("#receipt");
    const read=()=>String.fromCharCode(...receipt.textContent.slice(7).split(" ").map(s=>parseInt(s,16)));
    const now=window.performance.now()+6000;
    Object.defineProperty(window.performance,"now",{configurable:true,value:()=>now});
    try{
      receipt.textContent="no reply";
      term.output(e.encode("\x1b[?200"));
      const before=receipt.textContent;
      term.output(e.encode("4$p\x1b[?2004h\x1b[?2004$p\x1b[?1003$p\x1b[5n"));
      const ordered=read();
      term.output(e.encode("\x1b[?25$p".repeat(20)));
      const remaining=read();
      receipt.textContent="no reply";
      term.output(e.encode("\x1b[?2;4S\x1b[5n"));
      return [before,ordered,remaining,receipt.textContent];
    }finally{delete window.performance.now;}
  });
  assert.deepEqual(modeReplies,["no reply","\x1b[?2004;2$y\x1b[?2004;1$y\x1b[?1003;2$y\x1b[0n","\x1b[?25;1$y".repeat(4),"no reply"]);
  console.log("APKC_CHROMIUM_DECRQM_SHARED_PTY_REPLY_BUDGET_OK");
  const devices=["vt100","xterm-256color"].map(term=>[...execFileSync("tput",["-T",term,"u9"])]);
  assert.deepEqual(devices,[[27,90],[27,91,99]]);
  const identification=await page.evaluate(([decid,da1])=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture,receipt=document.querySelector("#receipt");
    const read=()=>String.fromCharCode(...receipt.textContent.slice(7).split(" ").map(s=>parseInt(s,16)));
    const now=window.performance.now()+12000;
    Object.defineProperty(window.performance,"now",{configurable:true,value:()=>now});
    try{
      term.output(e.encode("\x1bc\x1b[?25l\x1b[31mKEEP"));
      receipt.textContent="no reply";
      term.output(Uint8Array.from(decid.slice(0,1)));
      const incomplete=receipt.textContent;
      term.output(Uint8Array.from([...decid.slice(1),...da1,...e.encode("\x1b[5n")]));
      const ordered=read();
      term.output(e.encode("\x1b[c".repeat(20)));
      const remaining=read();
      receipt.textContent="no reply";
      term.output(e.encode("\x1b[?1;0c\x1b[>c\x1b[=c"+ "\x1b[c"));
      return [incomplete,ordered,remaining,receipt.textContent];
    }finally{delete window.performance.now;}
  },devices);
  assert.deepEqual(identification,["no reply","\x1b[?1;0c\x1b[?1;0c\x1b[0n","\x1b[?1;0c".repeat(5),"no reply"]);
  await visibleRows.first().getByText("KEEP",{exact:true}).waitFor();
  assert.equal(await visibleRows.first().getByText("KEEP",{exact:true}).evaluate(n=>getComputedStyle(n).color),"rgb(224, 91, 98)");
  console.log("APKC_TOUCH_CHROMIUM_REAL_TERMINFO_DA1_DECID_STATIC_REPLY_OK");
  const narrowUnicode=await page.evaluate(async bytes=>{
    const {mountTerminal}=await import("/view.mjs");
    const host=document.createElement("div"), e=new TextEncoder();
    document.body.append(host);
    const replies=[];
    const term=mountTerminal(host,{cols:12,rows:8,onInput:input=>replies.push(new TextDecoder().decode(input))});
    try{
      for(const byte of bytes)term.output(Uint8Array.of(byte));
      term.output(e.encode("\x1b[6n"));
      await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
      const first=host.querySelector(".apkc-terminal-row");
      return [first.textContent.trimEnd(),first.querySelector(".apkc-terminal-cursor")?.textContent,replies];
    }finally{term.destroy();host.remove();}
  },[...ncursesZeroWidthFixture()]);
  assert.deepEqual(narrowUnicode,["ABCD"," ",["\x1b[1;5R"]]);
  console.log("APKC_CHROMIUM_TOUCH_NCURSES_ZERO_WIDTH_SEPARATORS_KEEP_COLUMNS_OK");
  const marginBytes=execFileSync("tput",["-x","-T","xterm-256color","smglr","2","7"]);
  const guardedRestore=await page.evaluate(async bytes=>{
    const {mountTerminal}=await import("/view.mjs");
    const host=document.createElement("div"), e=new TextEncoder();
    document.body.append(host);
    const replies=[];
    const term=mountTerminal(host,{cols:12,rows:8,onInput:input=>replies.push(new TextDecoder().decode(input))});
    const output=text=>term.output(e.encode(text));
    try{
      output("\x1b[2;3H\x1b[s\x1b[4;5H");
      for(const byte of bytes)term.output(Uint8Array.of(byte));
      output("\x1b[0uA");
      output("\x1b[uB\x1b[6n");
      await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
      const rows=host.querySelectorAll(".apkc-terminal-row");
      return [rows[1].textContent.trimEnd(),rows[3].textContent.trimEnd(),replies];
    }finally{term.destroy();host.remove();}
  },[...marginBytes]);
  assert.deepEqual(guardedRestore,["  B","    A",["\x1b[2;4R"]]);
  console.log("APKC_CHROMIUM_TOUCH_NCURSES_HORIZONTAL_MARGIN_DOES_NOT_TOUCH_SAVED_CURSOR_OK");
  const irm=["smir","rmir"].map(cap=>[...execFileSync("tput",["-T","vt220",cap])]);
  assert.deepEqual(irm,[[27,91,52,104],[27,91,52,108]]);
  await page.evaluate(([on,off])=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[2;1HAC\x1b[2;2H"));
    term.output(Uint8Array.from(on.slice(0,2)));
    term.output(Uint8Array.from(on.slice(2)));
    term.output(e.encode("B"));
    term.output(Uint8Array.from(off));
    term.output(e.encode("D"));
  },irm);
  await surface.getByText("ABD",{exact:false}).waitFor();
  console.log("APKC_CHROMIUM_REAL_TERMINFO_VT220_IRM_INSERT_AND_OVERWRITE_OK");
  await page.evaluate(()=>{
    const term=window.apkcTerminalFixture,e=new TextEncoder();
    term.output(e.encode("\x1bcQQ\x1b[20"));
    term.output(e.encode("h\nNEXT"));
  });
  const lnmLine=surface.getByText("NEXT",{exact:false});
  await lnmLine.waitFor();
  assert.match(await lnmLine.innerText(),/^NEXT/);
  await surface.focus();
  await page.keyboard.press("Enter");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 0d 0a");
  await page.evaluate(()=>window.apkcTerminalFixture.pressKey("Enter"));
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 0d 0a");
  await page.evaluate(()=>{
    const term=window.apkcTerminalFixture;
    term.output(new TextEncoder().encode("\x1b[20l"));
    term.pressKey("Enter");
  });
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 0d");
  await page.locator("#receipt").evaluate(n=>n.textContent="no reply");
  console.log("APKC_CHROMIUM_ANSI_LNM_PHYSICAL_AND_TOUCH_ENTER_BYTES_OK");
  await page.evaluate(()=>{
    const t=window.apkcTerminalFixture;
    const bytes=new TextEncoder().encode("\x1bc\x1b[?25l\x1b[20h\x1b[1;4H\u0084IND\u0085NEL\u008d\x1b[2;7H\u0088\r\tHTS");
    for(let i=0;i<bytes.length;i++)t.output(bytes.slice(i,i+1));
  });
  await visibleRows.nth(1).getByText(/INDHTS/).waitFor();
  await visibleRows.nth(2).getByText("NEL",{exact:true}).waitFor();
  assert.match(await visibleRows.nth(1).innerText(),/^ {3}INDHTS/);
  assert.match(await visibleRows.nth(2).innerText(),/^NEL/);
  console.log("APKC_CHROMIUM_C1_UTF8_FRAGMENTED_MOVEMENT_HTS_OK");
  const c1Page=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await c1Page.goto(url+"/fixture.html");
  await c1Page.waitForFunction(()=>Boolean(window.apkcTerminalFixture));
  const c1CsiOutput=payload=>c1Page.evaluate(s=>{
    const terminal=window.apkcTerminalFixture;
    for(const byte of new TextEncoder().encode(s))terminal.output(Uint8Array.of(byte));
  },payload);
  await c1CsiOutput("\x1bc\x1b[9;\u009b3;5HRECOVERED");
  await c1Page.locator(".apkc-terminal-row").nth(2).filter({hasText:/^ {4}RECOVERED/}).waitFor({timeout:2000});
  const c1Receipt=c1Page.locator("#receipt");
  const noC1Reply=await c1Receipt.innerText();
  await c1CsiOutput("\x1b]0;\u009b1;1H\u009b6n\x1b\\");
  assert.equal(await c1Receipt.innerText(),noC1Reply);
  await c1CsiOutput("\u009b6n");
  const expectedC1Cursor=Array.from(new TextEncoder().encode("\x1b[3;14R"),byte=>byte.toString(16).padStart(2,"0")).join(" ");
  assert.equal(await c1Receipt.innerText(),"bytes: "+expectedC1Cursor);
  await c1Page.close();
  console.log("APKC_TOUCH_CHROMIUM_C1_CSI_RESTART_FRAGMENTED_AND_STRING_ISOLATED_OK");

  await page.evaluate(()=>{
    const e=new TextEncoder(),t=window.apkcTerminalFixture;
    for(const s of ["\x1bc\x1b[?25l\x1b[1;38;2;255;0;0m\x1b[88;2;3;4;9$", "x\x1b[3;5;3;7$", "z\x1b[1;1HDONE"])t.output(e.encode(s));
  });
  await visibleRows.nth(1).getByText("XXXXXXX",{exact:true}).waitFor();
  await visibleRows.nth(0).getByText("DONE",{exact:true}).waitFor();
  assert.match(await visibleRows.nth(2).innerText(),/^ {2}XX {3}XX/);
  assert.equal(await visibleRows.nth(3).getByText("XXXXXXX",{exact:true}).evaluate(n=>getComputedStyle(n).color),"rgb(255, 0, 0)");
  console.log("APKC_CHROMIUM_DEC_RECTANGULAR_FILL_ERASE_FRAGMENTED_OK");
  await page.evaluate(()=>{
    const e=new TextEncoder(),t=window.apkcTerminalFixture;
    for(const s of ["\x1bc\x1b[?25l\x1b[38;2;255;0;0mABCDE\x1b[2;1HFGHIJ\x1b[m\x1b[1;1;2;4;1;", "2;3;1$v"])t.output(e.encode(s));
  });
  await visibleRows.nth(2).getByText("FGHI",{exact:true}).waitFor();
  assert.match(await visibleRows.nth(1).innerText(),/^FGABCD/);
  assert.equal(await visibleRows.nth(2).getByText("FGHI",{exact:true}).evaluate(n=>getComputedStyle(n).color),"rgb(255, 0, 0)");
  console.log("APKC_CHROMIUM_VT_DECCRA_OVERLAP_RENDERED_OK");
  const scrollDb=await mkdtemp(join(tmpdir(),"apkc-scroll-terminfo-"));
  let up,down;
  try{
    const source=fileURLToPath(new URL("./terminfo/apkc-256color.ti",root));
    const env={...process.env, TERM:"apkc-256color", TERMINFO:scrollDb, TERMINFO_DIRS:scrollDb, HOME:scrollDb, LC_ALL:"C"};
    execFileSync("tic",["-x","-o",scrollDb,source],{env});
    const scrollBytes=(cap,n)=>[...execFileSync("tput",[cap,String(n)],{env})];
    up=scrollBytes("indn",2);down=scrollBytes("rin",1);
  }finally{await rm(scrollDb,{recursive:true,force:true});}
  assert.deepEqual(up,[27,91,50,83]);
  assert.deepEqual(down,[27,91,49,84]);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1bc\x1b[?25lTOP\x1b[2;1HAAA\x1b[3;1HBBB\x1b[4;1HCCC\x1b[5;1HDDD\x1b[6;1HBOTTOM\x1b[2;5r\x1b[6;9H\x1b[44m"
  )));
  await emit(up.slice(0,-1));await emit(up.slice(-1));
  await visibleRows.nth(1).getByText("CCC",{exact:true}).waitFor();
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,6).map(r=>r.trim()),["TOP","CCC","DDD","","","BOTTOM"]);
  assert.equal(await visibleRows.nth(4).locator("span").evaluate(n=>getComputedStyle(n).backgroundColor),"rgb(106, 155, 224)");
  await emit(down);
  await visibleRows.nth(2).getByText("CCC",{exact:true}).waitFor();
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,6).map(r=>r.trim()),["TOP","","CCC","DDD","","BOTTOM"]);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[0m!")));
  await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row")[5]?.textContent.startsWith("BOTTOM  !"));
  console.log("APKC_CHROMIUM_REAL_TERMINFO_SU_SD_FIXED_MARGINS_CURSOR_AND_BCE_OK");
  await page.evaluate(()=>{
    const t=window.apkcTerminalFixture,e=new TextEncoder();
    for(const s of ["\x1bc\x1b[?25l\x1b[2;5r\x1b[?6h\x1b[1;3H\x1b[2","aA\x1b[2e",
      "\x1b[3"+String.fromCharCode(96)+"B\x1b[3g\x1b[?5W\r\tC"])t.output(e.encode(s));
  });
  await visibleRows.nth(3).getByText("B C").waitFor();
  assert.equal((await visibleRows.nth(1).innerText()).slice(0,5),"    A");
  assert.equal((await visibleRows.nth(3).innerText()).slice(0,9),"  B     C");
  console.log("APKC_CHROMIUM_FRAGMENTED_ALTERNATE_CURSOR_ADDRESS_AND_TAB_RESET_OK");
  await page.evaluate(()=>{
    const t=window.apkcTerminalFixture,e=new TextEncoder();
    for(const s of ["\x1bc\x1b[1;2H\x1b[31mKEEP\x1b[?25l\x1b[?1h\x1b[4h\x1b[3;4H\x1b[!", "pNEW"])t.output(e.encode(s));
  });
  await visibleRows.nth(0).getByText("KEEP",{exact:true}).waitFor();
  await visibleRows.nth(2).getByText("NEW",{exact:true}).waitFor();
  assert.equal(await visibleRows.nth(0).getByText("KEEP",{exact:true}).evaluate(n=>getComputedStyle(n).color),"rgb(224, 91, 98)");
  assert.equal(await visibleRows.nth(2).getByText("NEW",{exact:true}).evaluate(n=>getComputedStyle(n).color),"rgb(228, 233, 240)");
  assert.equal(await surface.locator(".apkc-terminal-cursor").count(),1);
  await surface.focus();
  await page.keyboard.press("ArrowUp");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 1b 5b 41");
  await page.locator("#receipt").evaluate(n=>n.textContent="no reply");
  console.log("APKC_CHROMIUM_DECSTR_KEEPS_SCREEN_AND_RESETS_INPUT_AND_RENDITION_OK");

  await page.evaluate(()=>{
    const t=window.apkcTerminalFixture,e=new TextEncoder();
    for(const s of ["\x1bc\x1b[?25lTOP\x1b[3;", "\n\x00\x7f", "4HOK"])t.output(e.encode(s));
  });
  await visibleRows.nth(2).getByText("OK",{exact:true}).waitFor();
  assert.equal((await visibleRows.nth(0).innerText()).slice(0,5),"TOP  ");
  assert.equal((await visibleRows.nth(2).innerText()).slice(0,5),"   OK");
  console.log("APKC_CHROMIUM_FRAGMENTED_C0_DEL_CURSOR_ADDRESS_OK");

  await page.evaluate(()=>{
    const e=new TextEncoder(),t=window.apkcTerminalFixture;
    for(const s of ["\x1bc\x1b[?25l\x1b[31m\x1b[1",'"qLOCK\x1b[0m\x1b[2"q\x1b[44mtest',
      "\x1b[1;5H\x1b[?","0K"])t.output(e.encode(s));
  });
  const locked=visibleRows.nth(0).getByText("LOCK",{exact:true});
  await locked.waitFor();
  assert.equal(await locked.evaluate(n=>getComputedStyle(n).color),"rgb(224, 91, 98)");
  assert.equal((await visibleRows.nth(0).innerText()).trim(),"LOCK");
  assert.equal(await visibleRows.nth(0).locator("span").nth(1).evaluate(n=>getComputedStyle(n).backgroundColor),"rgb(106, 155, 224)");
  console.log("APKC_CHROMIUM_SELECTIVE_ERASE_PRESERVES_PROTECTED_LABEL_AND_RENDITION_OK");

  await page.evaluate(()=>{
    const e=new TextEncoder(),t=window.apkcTerminalFixture;
    for(const s of ["\x1bc\x1b[?25l\x1b*", "0\x1b+0\x1b", "Nlq"])
      t.output(e.encode(s));
    const shift=e.encode("\u008f");
    t.output(shift.slice(0,1));t.output(shift.slice(1));
    t.output(e.encode("qx\x1bnqx\x0fq"));
  });
  await visibleRows.nth(0).getByText("┌q─x─│q").waitFor();
  assert.equal((await visibleRows.nth(0).innerText()).trim(),"┌q─x─│q");
  console.log("APKC_CHROMIUM_G2_G3_FRAGMENTED_SINGLE_AND_LOCKING_SHIFTS_OK");

  await page.evaluate(()=>{
    const e=new TextEncoder(),t=window.apkcTerminalFixture;
    for(const s of ["\x1bc\x1b[?25l\x1b[31m\x1b[30#", "{\x1b[32;4mNEW",
      "\x1b[#", "}OLD"])t.output(e.encode(s));
  });
  const oldStyle=visibleRows.nth(0).getByText("OLD",{exact:true});
  await oldStyle.waitFor();
  assert.equal(await oldStyle.evaluate(n=>getComputedStyle(n).color),"rgb(224, 91, 98)");
  assert.equal(await oldStyle.evaluate(n=>getComputedStyle(n).textDecorationLine),"underline");
  assert.equal(await visibleRows.nth(0).getByText("NEW",{exact:true}).evaluate(n=>getComputedStyle(n).color),"rgb(124, 203, 126)");
  console.log("APKC_CHROMIUM_SGR_STACK_RESTORES_ONLY_SELECTED_ATTRS_OK");

  await page.evaluate(()=>{
    const e=new TextEncoder(),t=window.apkcTerminalFixture;
    t.output(e.encode("\x1bc\x1b[?25lBASE\x1b[31;44mCOLOR\x1b[0;7mINV\x1b[0;30;107mBW\x1b[0m"));
  });
  const rendition=txt=>visibleRows.nth(0).getByText(txt,{exact:true}).evaluate(n=>{
    const css=getComputedStyle(n);return [css.color,css.backgroundColor];
  });
  const baseColors=await rendition("BASE"),colorColors=await rendition("COLOR");
  const invertedColors=await rendition("INV"),bwColors=await rendition("BW");
  await page.evaluate(()=>{
    const t=window.apkcTerminalFixture,e=new TextEncoder();
    t.output(e.encode("\x1b[?"));t.output(e.encode("5h\x1b[?5h"));
  });
  await page.waitForFunction(()=>getComputedStyle(document.querySelector(".apkc-terminal")).backgroundColor==="rgb(228, 233, 240)");
  assert.deepEqual(await rendition("BASE"),[...baseColors].reverse());
  assert.deepEqual(await rendition("COLOR"),colorColors,"chromatic palette entries do not flip");
  assert.deepEqual(await rendition("INV"),[...invertedColors].reverse());
  assert.deepEqual(await rendition("BW"),["rgb(203, 213, 223)","rgb(105, 119, 138)"]);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?5l")));
  await page.waitForFunction(()=>getComputedStyle(document.querySelector(".apkc-terminal")).backgroundColor==="rgb(16, 21, 29)");
  assert.deepEqual(await rendition("BASE"),baseColors);
  assert.deepEqual(await rendition("BW"),bwColors);
  console.log("APKC_CHROMIUM_DECSCNM_REPAINTS_STORED_TEXT_AND_NEUTRAL_PALETTE_OK");

  await page.evaluate(()=>{
    const t=window.apkcTerminalFixture,e=new TextEncoder();
    for(const part of ["\x1bc\x1b[?25lBASE\x1b[2;6r\x1b[?6h\x1b[2;3H\x1b[31m\x1b[?",
        "1048h\x1b[?6l\x1b[6;8H\x1b[32m\x1b[?1048","lQ"])t.output(e.encode(part));
  });
  assert.equal(await visibleRows.nth(0).getByText("BASE",{exact:true}).count(),1);
  const savedQ=visibleRows.nth(2).getByText("Q",{exact:true});
  assert.equal(await savedQ.evaluate(n=>getComputedStyle(n).color),"rgb(224, 91, 98)");
  assert.equal(await visibleRows.nth(5).getByText("Q",{exact:true}).count(),0);
  console.log("APKC_TOUCH_CHROMIUM_DEC1048_RESTORES_CURSOR_AND_RENDITION_OK");

  await surface.focus();
  const cvvis=ncurses("cvvis"),cnorm=ncurses("cnorm"),civis=ncurses("civis");
  assert.deepEqual(cvvis,[27,91,63,49,50,59,50,53,104]);
  assert.deepEqual(cnorm,[27,91,63,49,50,108,27,91,63,50,53,104]);
  const modeCursor=surface.locator(".apkc-terminal-cursor");
  await emit([...new TextEncoder().encode("\x1bc\x1b[4 q\x1b[31mTEXT\r"),...civis]);
  await modeCursor.waitFor({state:"detached"});
  await emit(cvvis.slice(0,-1));await emit(cvvis.slice(-1));
  await modeCursor.and(surface.locator('[data-cursor-style="3"]')).waitFor();
  assert.equal(await modeCursor.evaluate(n=>getComputedStyle(n).animationName),"apkc-cursor-line");
  await emit(cnorm);
  await modeCursor.and(surface.locator('[data-cursor-style="4"]')).waitFor();
  assert.equal(await modeCursor.evaluate(n=>getComputedStyle(n).animationName),"none");
  assert.match(await visibleRows.first().innerText(),/^TEXT/);
  assert.equal(await modeCursor.evaluate(n=>getComputedStyle(n).color),"rgb(224, 91, 98)");
  console.log("APKC_TOUCH_CHROMIUM_TERMINFO_CVVIS_CNORM_CONTROL_CURSOR_BLINK_OK");
  const legacyCap=cap=>[...execFileSync("tput",["-T","xterm-r6",cap])];
  const enterLegacy=legacyCap("smcup"),exitLegacy=legacyCap("rmcup");
  assert.deepEqual(enterLegacy,[27,55,27,91,63,52,55,104]);
  assert.deepEqual(exitLegacy,[27,91,50,74,27,91,63,52,55,108,27,56]);
  await emit([...new TextEncoder().encode("\x1bc\x1b[?25lMAIN"),...enterLegacy.slice(0,-1)]);
  await emit([...enterLegacy.slice(-1),...new TextEncoder().encode("\x1b[34mMENU")]);
  await visibleRows.first().getByText("MENU",{exact:true}).waitFor();
  assert.doesNotMatch(await visibleRows.first().innerText(),/MAIN/);
  await emit([...exitLegacy,33]);
  await page.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("MAIN!"));
  await emit(enterLegacy);
  await page.waitForFunction(()=>!document.querySelector(".apkc-terminal-row")?.textContent.trim());
  await emit(exitLegacy);
  await page.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("MAIN!"));
  console.log("APKC_TOUCH_CHROMIUM_XTERM_R6_REAL_ALT_PAGE_ENTRY_AND_EXIT_OK");
  // A fresh page avoids sharing the frequency budget with earlier clock mocks.
  const altPage=await browser.newPage({viewport:{width:420,height:720},isMobile:true,hasTouch:true});
  await altPage.route("**/*",route=>{
    const q=route.request();
    if(q.url().startsWith(url+"/")&&q.method()==="GET"&&!q.postData())return route.continue();
    throw new Error("Unexpected request in alternate page fixture");
  });
  await altPage.goto(url+"/fixture.html");
  await altPage.getByText("Vista de terminal ANSI").waitFor();
  const altOutput=txt=>altPage.evaluate(txt=>window.apkcTerminalFixture.output(new TextEncoder().encode(txt)),txt);
  await altOutput("\x1bc\x1b[?25lMAIN\x1b[?47hOLD\x1b[?47l\x1b[?1047h");
  await altPage.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("OLD"));
  await altOutput("\x1b[3;7r\x1b[?6h\x1b[2;4H\x1b[?6");
  await altOutput("n");
  assert.equal(await altPage.locator("#receipt").innerText(),"bytes: 1b 5b 3f 32 3b 34 52");
  await altOutput("\x1b[?1047l");
  await altPage.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("MAIN"));
  await altOutput("\x1b[?47h");
  await altPage.waitForFunction(()=>!document.querySelector(".apkc-terminal-row")?.textContent.trim());
  await altOutput("\x1b[?47l");
  await altPage.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("MAIN"));
  console.log("APKC_TOUCH_CHROMIUM_1047_CLEAR_AND_PRIVATE_CPR_IN_PTY_FIXTURE_OK");

  await altPage.close();
  const blink=ncurses("blink");
  assert.deepEqual(blink,[27,91,53,109]);
  await emit([...new TextEncoder().encode("\x1bc\x1b[44;4m"),...blink,89,
    ...new TextEncoder().encode("\x1b[25mN")]);
  const blinking=surface.locator(".apkc-terminal-text-blink");
  await blinking.filter({hasText:"Y"}).waitFor();
  assert.equal(await blinking.count(),1);
  assert.equal(await surface.getByText("N",{exact:true}).count(),1);
  assert.deepEqual(await blinking.evaluate(n=>{
    const a=n.getAnimations()[0], outer=n.parentElement;
    if(!a)return null;
    a.pause();
    a.currentTime=100;
    const shown=+getComputedStyle(n).opacity, bg=getComputedStyle(outer).backgroundColor;
    a.currentTime=900;
    return [shown,+getComputedStyle(n).opacity,bg,getComputedStyle(outer).backgroundColor,
      getComputedStyle(n).textDecorationLine];
  }),[1,0,"rgb(106, 155, 224)","rgb(106, 155, 224)","underline"]);
  await page.emulateMedia({reducedMotion:"reduce"});
  assert.equal(await blinking.evaluate(n=>getComputedStyle(n).animationName),"none");
  assert.equal(await blinking.evaluate(n=>+getComputedStyle(n).opacity),1);
  await page.emulateMedia({reducedMotion:"no-preference"});
  console.log("APKC_TERMINAL_CHROMIUM_NCURSES_BLINK_GLYPH_ONLY_AND_REDUCED_MOTION_OK");
  // JVM text can arrive as decomposed UTF-8, even across transport chunks.
  const accent=[...new TextEncoder().encode("\u0301")];
  await decBytes("\x1bc\x1b[?25l\x1b[31mCafe");
  await emit(accent.slice(0,1));await emit(accent.slice(1));
  await decBytes("Z");
  const decomposed=surface.locator(".apkc-terminal-row").first().locator("span").first();
  await decomposed.filter({hasText:"Cafe\u0301Z"}).waitFor();
  assert.deepEqual(await decomposed.evaluate(el=>{
    const node=el.firstChild;
    const width=(from,to)=>{
      const range=document.createRange();
      range.setStart(node,from);range.setEnd(node,to);
      return range.getBoundingClientRect().width;
    };
    return [node.textContent,getComputedStyle(el).color,
      Math.abs(width(3,5)-width(5,6))<0.3,Math.abs(width(0,6)-width(0,1)*5)<0.5];
  }),["Cafe\u0301Z","rgb(224, 91, 98)",true,true]);
  console.log("APKC_CHROMIUM_DECOMPOSED_ACCENT_ONE_CELL_WITH_STYLE_AND_TEXT_OK");
  const focusDb=await mkdtemp(join(tmpdir(),"apkc-focus-terminfo-"));
  let focusCaps;
  try{
    const source=fileURLToPath(new URL("./terminfo/apkc-256color.ti",root));
    const env={...process.env,TERM:"apkc-256color",TERMINFO:focusDb,TERMINFO_DIRS:focusDb,HOME:focusDb,LC_ALL:"C"};
    execFileSync("tic",["-x","-o",focusDb,source],{env});
    focusCaps=["fe","fd"].map(cap=>[...execFileSync("tput",[cap],{env})]);
  }finally{await rm(focusDb,{recursive:true,force:true});}
  assert.deepEqual(focusCaps,[[27,91,63,49,48,48,52,104],[27,91,63,49,48,48,52,108]]);
  const previousReceipt=await page.locator("#receipt").innerText();
  const noFocusReport=()=>page.evaluate(()=>{document.querySelector("#receipt").textContent="quiet";});
  const focusReport=()=>page.locator("#receipt").innerText();
  await surface.focus();
  await decBytes("\x1bc");
  await noFocusReport();
  await emit(focusCaps[0]);
  assert.equal(await focusReport(),"quiet","enabling does not send an unsolicited report");
  await surface.evaluate(el=>el.dispatchEvent(new FocusEvent("blur")));
  assert.equal(await focusReport(),"quiet","synthetic focus notification is not trusted");
  await page.keyboard.press("Shift+Escape");
  assert.equal(await focusReport(),"bytes: 1b 5b 4f");
  await surface.tap({position:{x:10,y:10}});
  assert.equal(await focusReport(),"bytes: 1b 5b 49");
  assert.equal(await page.evaluate(()=>window.apkcTerminalFixture.suspend()),true);
  assert.equal(await focusReport(),"bytes: 1b 5b 4f","automatic view switch closes active terminal focus");
  await noFocusReport();
  assert.equal(await page.evaluate(()=>window.apkcTerminalFixture.suspend()),false);
  assert.equal(await focusReport(),"quiet","repeated suspension cannot report again");
  await page.evaluate(()=>window.apkcTerminalFixture.resume());
  await surface.focus();
  assert.equal(await focusReport(),"bytes: 1b 5b 49","returning to a visible focused terminal reopens focus");
  await page.keyboard.press("Shift+Escape");
  await noFocusReport();
  await page.evaluate(()=>window.apkcTerminalFixture.suspend());
  assert.equal(await focusReport(),"quiet","ordinary prior blur isn't reported twice");
  await page.evaluate(()=>window.apkcTerminalFixture.resume());
  await surface.focus();
  await noFocusReport();
  await emit(focusCaps[1]);
  await page.keyboard.press("Shift+Escape");
  await surface.focus();
  assert.equal(await focusReport(),"quiet","unsubscribed guest sees no focus transitions");
  await emit(focusCaps[0]);
  await decBytes("\x1bc");
  await page.keyboard.press("Shift+Escape");
  await surface.focus();
  assert.equal(await focusReport(),"quiet","full reset clears the subscription");
  await page.evaluate(text=>{document.querySelector("#receipt").textContent=text;},previousReceipt);
  console.log("APKC_CHROMIUM_MOBILE_TERMINAL_FOCUS_APKC_TERMINFO_FE_FD_OK");

  const historyToggle=page.getByText("Salida anterior",{exact:true});
  const history=page.locator(".apkc-terminal-history");
  const historyText=history.getByLabel("Texto de la salida anterior");
  const clearHistory=history.getByRole("button",{name:"Borrar salida anterior"});
  await decBytes("\x1bcUsage: demo\r\n<img src=x onerror=alert(1)>\r\n"+Array.from({length:42},(_,i)=>"Opción "+i+"\r\n").join(""));
  await historyToggle.tap();
  await historyText.filter({hasText:"Usage: demo"}).waitFor();
  assert.match(await historyText.textContent(),/<img src=x onerror=alert\(1\)>/);
  assert.equal(await history.locator("img,script,a").count(),0);
  assert((await historyToggle.boundingBox()).height>=44);
  assert((await clearHistory.boundingBox()).height>=44);
  console.log("APKC_CHROMIUM_MOBILE_SCROLLBACK_RETAINS_HELP_HEADER_WITH_INERT_TEXT_OK");
  await historyText.focus();
  await historyText.evaluate(node=>{
    // Model the backward selection a mobile user can hold with native handles.
    const selected="Usage: demo";
    window.getSelection().setBaseAndExtent(node.firstChild,selected.length,node.firstChild,0);
  });
  await decBytes(Array.from({length:30},(_,i)=>"Nuevo "+i+"\r\n").join(""));
  await historyText.filter({hasText:"Nuevo 0"}).waitFor();
  assert.deepEqual(await historyText.evaluate(node=>{
    const range=window.getSelection();
    return [range.toString(),range.anchorNode===node.firstChild,range.anchorOffset,range.focusOffset];
  }),["Usage: demo",true,11,0],"continued guest output must preserve the backward scrollback selection");
  await page.keyboard.press("Control+Shift+C");
  await page.waitForFunction(async()=>await navigator.clipboard.readText()==="Usage: demo");
  console.log("APKC_CHROMIUM_MOBILE_SCROLLBACK_SELECTION_SURVIVES_NEW_OUTPUT_OK");


  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1b[?1004h"));
    term.finish();
    term.focus();
    term.element.blur();
    term.output(e.encode("\x1b[5n"));
  });
  assert.equal(await page.locator("#receipt").innerText(),"no reply","finished sessions never answer");
  console.log("APKC_TERMINAL_CHROMIUM_REAL_TERMINFO_DSR_RETURNS_BOUNDED_INPUT_OK");
  assert.match(await historyText.textContent(),/^Usage: demo/,"history persists after terminal exit");
  await clearHistory.tap();
  await historyText.filter({hasText:"Todavía no hay salida anterior."}).waitFor();
  assert(await clearHistory.isDisabled());
  assert.equal(await page.evaluate(()=>window.getSelection().toString()),"",
    "explicit scrollback clear cannot preserve a stale range");
  console.log("APKC_CHROMIUM_SCROLLBACK_INSPECTABLE_AFTER_EXIT_AND_EXPLICIT_CLEAR_OK");
  await page.evaluate(()=>window.apkcTerminalFixture.destroy());
  assert.equal(await surface.count(),0);
  assert.equal(await history.count(),0);
  assert.deepEqual(errors,[]);
  assert.deepEqual(blocked,[]);
  console.log("APKC_TERMINAL_CHROMIUM_ACTUAL_VIEW_KEYS_RESIZE_SAFE_TEXT_OK");
  const txctl=enabled=>[...execFileSync("tput",["-T","xterm-256color","XM",String(+enabled)])];
  const txclick=(left,down)=>[...new TextEncoder().encode(`\x1b[<${left};5;4${down?"M":"m"}`)];
  const textBytes=bytes=>"bytes: "+bytes.map(v=>v.toString(16).padStart(2,"0")).join(" ");
  assert.deepEqual(new Uint8Array(txctl(true)),new TextEncoder().encode("\x1b[?1006;1000h"));
  assert.deepEqual(new Uint8Array(txctl(false)),new TextEncoder().encode("\x1b[?1006;1000l"));
  for(const mobile of [false,true]){
    const mpage=await browser.newPage({viewport:{width:mobile?420:900,height:720},isMobile:mobile,hasTouch:mobile});
    await mpage.route("**/*",route=>{
      if(route.request().url().startsWith(url+"/")&&route.request().method()==="GET")return route.continue();
      throw new Error("Unexpected network in mouse fixture");
    });
    await mpage.goto(url+"/fixture.html");
    await mpage.getByText("Vista de terminal ANSI").waitFor();
    const receipt=mpage.locator("#receipt");
    const mark=()=>receipt.evaluate(node=>node.textContent="quiet");
    const status=()=>receipt.innerText();
    const output=bytes=>mpage.evaluate(v=>window.apkcTerminalFixture.output(Uint8Array.from(v)),bytes);
    const hit=await mpage.locator(".apkc-terminal-grid").evaluate(el=>{
      const rect=el.getBoundingClientRect();
      const size=el.parentElement.querySelector(".apkc-terminal-cell-probe").getBoundingClientRect();
      return [rect.left+size.width*4.5,rect.top+size.height*3.5];
    });
    const tap=()=>mobile?mpage.touchscreen.tap(...hit):mpage.mouse.click(...hit);
    // Real hardware-style keyboard events in both browser profiles. The
    // system's installed terminfo supplies the wire oracle, not our encoder.
    await mpage.getByRole("region",{name:"Terminal Java"}).focus();
    const reports=[];
    for(const appCursor of [false,true]){
      await output([...new TextEncoder().encode(appCursor?"\x1b[?1h":"\x1b[?1l")]);
      for(const [key,cap] of [
        ["Control+ArrowLeft","kLFT5"],["Shift+ArrowLeft","kLFT"],
        ["Control+Shift+ArrowLeft","kLFT6"],["Control+PageDown","kNXT5"]]){
        const expected=[...execFileSync("tput",["-T","xterm-256color",cap])];
        await mpage.keyboard.press(key);
        assert.equal(await status(),textBytes(expected));
        reports.push(Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex"));
      }
    }
    execFileSync("python3",["-c",`
import curses
w=curses.initscr()
w.keypad(True)
expected=[b'kLFT5',b'KEY_SLEFT',b'kLFT6',b'kNXT5']*2
assert [curses.keyname(w.getch()) for _ in expected]==expected
`],{input:Buffer.concat(reports),timeout:3000,env:{...process.env,TERM:"xterm-256color",LINES:"24",COLUMNS:"80"}});

    const functionCdp=await mpage.context().newCDPSession(mpage);
    const hardwareKey=async(n,modifiers=0)=>{
      const key="F"+n;
      for(const type of ["rawKeyDown","keyUp"])
        await functionCdp.send("Input.dispatchKeyEvent",{type,key,code:key,windowsVirtualKeyCode:111+n,modifiers});
    };
    const functionBytes=[];
    for(let n=13;n<=24;n++){
      await mark();
      await hardwareKey(n);
      const expected=[...execFileSync("tput",["-T","xterm-256color","kf"+n])];
      assert.equal(await status(),textBytes(expected),"extended function key should match terminfo");
      functionBytes.push(Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex"));
    }
    for(const modifiers of [1,2,4,8]){
      await mark();
      await hardwareKey(13,modifiers);
      assert.equal(await status(),"quiet","modified extended function key is not intercepted");
    }
    execFileSync("python3",["-c",`
import curses
w=curses.initscr()
w.keypad(True)
assert [curses.keyname(w.getch()) for _ in range(12)]==[("KEY_F(%d)" % n).encode() for n in range(13,25)]
`],{input:Buffer.concat(functionBytes),timeout:3000,env:{...process.env,TERM:"xterm-256color",LINES:"24",COLUMNS:"80"}});
    const altFunctionBytes=[],altFunctionNames=[];
    for(const [modifiers,offset,last] of [[1,48,12],[9,60,3]])for(let n=1;n<=last;n++){
      await mark();
      await hardwareKey(n,modifiers);
      const expected=[...execFileSync("tput",["-T","xterm-256color","kf"+(n+offset)])];
      assert.equal(await status(),textBytes(expected),"Alt function key should match terminfo");
      altFunctionBytes.push(Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex"));
      altFunctionNames.push("KEY_F("+(n+offset)+")");
    }
    for(const [n,modifiers] of [[4,9],[1,3],[2,11],[13,1],[3,5]]){
      await mark();
      await hardwareKey(n,modifiers);
      assert.equal(await status(),"quiet","unsupported Alt function key is not intercepted");
    }
    execFileSync("python3",["-c",`
import curses, sys
w=curses.initscr()
w.keypad(True)
expected=[name.encode() for name in sys.argv[1:]]
assert [curses.keyname(w.getch()) for _ in expected]==expected
`,...altFunctionNames],{input:Buffer.concat(altFunctionBytes),timeout:3000,
      env:{...process.env,TERM:"xterm-256color",LINES:"24",COLUMNS:"80"}});
    await mark();
    await mpage.getByRole("region",{name:"Terminal Java"}).evaluate(el=>el.dispatchEvent(
      new KeyboardEvent("keydown",{key:"F2",code:"F2",altKey:true,bubbles:true})));
    assert.equal(await status(),"quiet","synthetic Alt function key cannot be forwarded");
    const outside=mpage.locator("#outside-keyboard");
    await mpage.evaluate(()=>{
      const button=document.createElement("button");
      button.id="outside-keyboard";
      document.body.append(button);
    });
    await outside.focus();
    await mark();
    await hardwareKey(2,1);
    assert.equal(await status(),"quiet","an unfocused terminal cannot forward Alt function keys");
    await outside.evaluate(node=>node.remove());
    await mpage.getByRole("region",{name:"Terminal Java"}).focus();
    await mpage.evaluate(()=>window.apkcTerminalFixture.suspend());
    await mark();
    await hardwareKey(2,1);
    assert.equal(await status(),"quiet","a suspended terminal cannot forward Alt function keys");
    await mpage.evaluate(()=>window.apkcTerminalFixture.resume());
    await functionCdp.detach();
    console.log("APKC_CHROMIUM_NCURSES_EXTENDED_AND_ALT_FUNCTION_KEYBOARD_OK",mobile?"touch":"desktop");

    await mark();
    await tap();
    assert.equal(await status(),"quiet","normal pointer interaction is silent when guest didn't opt in");
    await output(txctl(true));
    await mpage.locator(".apkc-terminal-grid").evaluate(el=>el.dispatchEvent(new PointerEvent("pointerdown",{
      pointerId:9, isPrimary:true, clientX:20, clientY:20, button:0})));
    assert.equal(await status(),"quiet","untrusted JavaScript PointerEvent is never forwarded");
    if(mobile){
      await tap();
      assert.equal(await status(),textBytes([...txclick(0,true),...txclick(0,false)]));
      // Feed the bytes emitted by Chromium to actual ncurses SCREEN parsing.
      const reports=Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex");
      execFileSync("python3",["-c",`
import curses
w=curses.initscr()
w.keypad(True)
curses.mouseinterval(0)
curses.mousemask(curses.BUTTON1_PRESSED | curses.BUTTON1_RELEASED)
events=[]
for _ in range(2):
    w.getch()
    _, x, y, z, state=curses.getmouse()
    assert (x,y,z)==(4,3,0)
    events.append(state)
assert sorted(events)==sorted([curses.BUTTON1_PRESSED,curses.BUTTON1_RELEASED])
`],{input:reports,timeout:3000,env:{...process.env,TERM:"xterm-256color",LINES:"24",COLUMNS:"80"}});

    }else{
      await mpage.mouse.move(...hit);
      await mpage.mouse.down();
      assert.equal(await status(),textBytes(txclick(0,true)));
      await mpage.mouse.up();
      assert.equal(await status(),textBytes(txclick(0,false)));
      await mpage.keyboard.down("Shift");
      await mark();await tap();assert.equal(await status(),"quiet","Shift leaves text interaction local");
      await mpage.keyboard.up("Shift");
      await mpage.mouse.down();
      await output([...txctl(false),...txctl(true)]);
      await mark();await mpage.mouse.up();
      assert.equal(await status(),"quiet","a stale release cannot reach the new tracking mode");
      await mpage.locator(".apkc-terminal-grid").evaluate(el=>el.dispatchEvent(new WheelEvent("wheel",{
        clientX:20, clientY:20, deltaY:-120, cancelable:true})));
      assert.equal(await status(),"quiet","forged wheel is not forwarded");
      for(const [dy,btn] of [[-120,64],[120,65]]){
        await mark();
        await mpage.mouse.wheel(0,dy);
        await mpage.waitForFunction(want=>document.querySelector("#receipt").textContent===want,textBytes(txclick(btn,true)),{timeout:3000});
        const report=Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex");
        execFileSync("python3",["-c",`
import curses, sys
w=curses.initscr()
w.keypad(True)
curses.mousemask(curses.ALL_MOUSE_EVENTS)
assert w.getch()==curses.KEY_MOUSE
_,x,y,z,flags=curses.getmouse()
assert (x,y,z)==(4,3,0)
assert flags==getattr(curses, "BUTTON"+sys.argv[1]+"_PRESSED")
`,String(btn===64?4:5)],{input:report,timeout:3000,env:{...process.env,
          TERM:"xterm-256color",LINES:"24",COLUMNS:"80"}});
      }
      await mark();await mpage.mouse.wheel(100,0);
      await mpage.waitForTimeout(100);
      assert.equal(await status(),"quiet","horizontal wheel stays local");
      await mpage.keyboard.down("Shift");
      await mpage.mouse.wheel(0,-120);
      await mpage.waitForTimeout(100);
      assert.equal(await status(),"quiet","Shift wheel stays local");
      await mpage.keyboard.up("Shift");
      console.log("APKC_CHROMIUM_SGR_WHEEL_POSITIONS_ACCEPTED_BY_REAL_NCURSES_OK");

    }
    // Alternate Scroll sends cursor input only inside the alternate page,
    // and leaves explicit mouse reports and normal scrollback unchanged.
    await mpage.mouse.move(...hit);
    const altctl=seq=>output([...new TextEncoder().encode(seq)]);
    const altwheel=async(dy,wanted)=>{
      await mark();
      await mpage.mouse.wheel(0,dy);
      if(wanted)await mpage.waitForFunction(text=>document.querySelector("#receipt").textContent===text,textBytes(wanted),{timeout:3000});
      else{await mpage.waitForTimeout(100);assert.equal(await status(),"quiet");}
    };
    await altctl("\x1bc\x1b[?1007h");
    await altwheel(-120);
    await altctl("\x1b[?1049h");
    await altwheel(-120,[27,91,65]);
    await altctl("\x1b[?1h");
    await altwheel(120,[...execFileSync("tput",["-T","xterm-256color","kcud1"])]);
    await altctl("\x1b[?1000;1006h");
    await altwheel(-120,txclick(64,true));
    await altctl("\x1b[?1000;1006;1007l");
    await altwheel(-120);
    await altctl("\x1bc");
    console.log("APKC_CHROMIUM_ALTERNATE_SCROLL_NORMAL_APPLICATION_AND_SGR_PRECEDENCE_OK");

    // xterm button-event mouse tracking (1002) with SGR encoding (1006).
    await output([...new TextEncoder().encode("\x1b[?1002;1006h")]);
    await mark();
    if(mobile){
      await tap();
      assert.equal(await status(),textBytes([...txclick(0,true),...txclick(0,false)]));
      await mark();
      const cdp=await mpage.context().newCDPSession(mpage);
      await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x:hit[0],y:hit[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:hit[0]+31,y:hit[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
      assert.equal(await status(),"quiet","touch dragging remains browser scrolling under 1002");
      // A second finger outside the grid must cancel the first tap.
      // Exercise delivery when the browser does not cancel the first pointer for a native pinch.
      await mpage.evaluate(()=>{document.documentElement.style.touchAction="none";});
      const first={x:hit[0],y:hit[1],id:1};
      const second={x:1,y:1,id:2};
      await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[first]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[first,second]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
      assert.equal(await status(),"quiet","two fingers cannot activate a guest cell");
      await mpage.evaluate(()=>{document.documentElement.style.touchAction="";});
      await tap();
      assert.equal(await status(),textBytes([...txclick(0,true),...txclick(0,false)]),
        "a fresh single-finger tap still activates the cell");
      console.log("APKC_CHROMIUM_TERMINAL_SECOND_FINGER_CANCELS_GUEST_TAP_OK");
      await cdp.detach();
    }else{
      const cellWidth=await mpage.locator(".apkc-terminal-cell-probe").evaluate(el=>el.getBoundingClientRect().width);
      await mpage.mouse.move(...hit);
      assert.equal(await status(),"quiet","non-pressed motion is never sent");
      await mpage.mouse.down();
      assert.equal(await status(),textBytes(txclick(0,true)));
      const press=Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex");
      await mark();
      await mpage.mouse.move(hit[0]+cellWidth/4,hit[1]);
      assert.equal(await status(),"quiet","motion within the same terminal cell is silent");
      await mpage.mouse.move(hit[0]+cellWidth,hit[1]);
      const motion=Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex");
      assert.deepEqual(motion,Buffer.from("\x1b[<32;6;4M"));
      await mpage.mouse.up();
      const release=Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex");
      assert.deepEqual(release,Buffer.from("\x1b[<0;6;4m"));
      execFileSync("python3",["-c",`
import curses
w=curses.initscr()
w.keypad(True)
curses.mouseinterval(0)
curses.mousemask(curses.ALL_MOUSE_EVENTS | curses.REPORT_MOUSE_POSITION)
events=[]
while w.getch()==curses.KEY_MOUSE:
    _,x,y,z,flags=curses.getmouse()
    events.append((x,y,z,flags))
assert (5,3,0,curses.REPORT_MOUSE_POSITION) in events
`],{input:Buffer.concat([press,motion,release]),timeout:3000,env:{...process.env,TERM:"xterm-256color",LINES:"24",COLUMNS:"80"}});
      await mpage.mouse.move(...hit);
      await mpage.mouse.down();
      await output([...Buffer.from("\x1b[?1000h")]);
      await mark();
      await mpage.mouse.move(hit[0]+cellWidth,hit[1]);
      await mpage.mouse.up();
      assert.equal(await status(),"quiet","tracking changes invalidate held pointers and stale releases");
      console.log("APKC_CHROMIUM_CELL_DRAG_MOTION_ACCEPTED_BY_REAL_NCURSES_OK");
    }
    await output([...Buffer.from("\x1b[?1003;1006h")]);
    const termRegion=mpage.getByRole("region",{name:"Terminal Java"});
    await termRegion.focus();
    await mark();
    if(mobile){
      const cdp=await mpage.context().newCDPSession(mpage);
      await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x:hit[0],y:hit[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:hit[0]+35,y:hit[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
      assert.equal(await status(),"quiet","touch pan remains local under 1003");
      await cdp.detach();
    }else{
      const cw=await mpage.locator(".apkc-terminal-cell-probe").evaluate(el=>el.getBoundingClientRect().width);
      await mpage.mouse.move(...hit);
      assert.equal(await status(),textBytes(txclick(35,true)));
      const hover=Buffer.from((await status()).slice(7).replaceAll(" ",""),"hex");
      execFileSync("python3",["-c",`
import curses
w=curses.initscr()
w.keypad(True)
curses.mousemask(curses.REPORT_MOUSE_POSITION)
assert w.getch()==curses.KEY_MOUSE
assert curses.getmouse()[1:]==(4,3,0,curses.REPORT_MOUSE_POSITION)
`],{input:hover,timeout:3000,env:{...process.env,TERM:"xterm-256color",LINES:"24",COLUMNS:"80"}});
      await mpage.waitForTimeout(30);
      await mark();await mpage.mouse.move(hit[0]+cw/4,hit[1]);
      assert.equal(await status(),"quiet","in-cell hover is not duplicated");
      await termRegion.evaluate(el=>el.blur());await mpage.mouse.move(hit[0]+cw,hit[1]);
      assert.equal(await status(),"quiet","a background/unfocused terminal receives no hover");
      console.log("APKC_CHROMIUM_BOUNDED_FOCUSED_SGR_HOVER_ACCEPTED_BY_REAL_NCURSES_OK");
    }
    await output([...Buffer.from("\x1b[?1003l")]);
    await output([...Buffer.from("\x1b[?1002l"),...txctl(false)]);
    await mark();await tap();
    assert.equal(await status(),"quiet","disable leaves pointer local again");
    if(!mobile){
      await mpage.mouse.wheel(0,-120);
      await mpage.waitForTimeout(100);
      assert.equal(await status(),"quiet","disabled wheel stays local");
    }
    await mpage.close();
  }
  console.log("APKC_CHROMIUM_DESKTOP_AND_TOUCH_SGR_MOUSE_REAL_TERMINFO_XM_AND_NCURSES_OK");
  console.log("APKC_CHROMIUM_DESKTOP_MOBILE_MODIFIED_NAVIGATION_ACCEPTED_BY_REAL_NCURSES_OK");
  // This is a fresh terminal instance; no coincidental earlier terminal work
  // can satisfy the paint and device response assertions.
  const statusPage=await browser.newPage({viewport:{width:420,height:720},isMobile:true,hasTouch:true});
  await statusPage.route("**/*",r=>r.request().url().startsWith(url+"/")?
    r.continue():r.abort());
  await statusPage.goto(url+"/fixture.html");
  await statusPage.getByText("Vista de terminal ANSI").waitFor();
  const statusSetup=[...Buffer.concat([
    execFileSync("tput",["-T","xterm-256color","csr","1","4"]),
    execFileSync("tput",["-T","xterm-256color","Ss","5"]),
    execFileSync("tput",["-T","xterm-256color","bold"]),
    execFileSync("tput",["-T","xterm-256color","setaf","196"]),
    execFileSync("tput",["-T","xterm-256color","setab","17"])
  ])];
  const status=await statusPage.evaluate(setup=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture,receipt=document.querySelector("#receipt");
    const q=value=>"\x1bP$q"+value+"\x1b\\";
    const now=window.performance.now()+6000;
    Object.defineProperty(window.performance,"now",{configurable:true,value:()=>now});
    try{
      term.output(Uint8Array.from(setup));
      receipt.textContent="no reply";
      term.output(e.encode("\x1bP$q"));
      const before=receipt.textContent;
      term.output(e.encode("r\x1b\\"+q(" q")+q("m")+"\x1b[5n"));
      const ordered=String.fromCharCode(...receipt.textContent.slice(7).split(" ").map(s=>parseInt(s,16)));
      receipt.textContent="no reply";
      term.output(e.encode("\x1bP$qr\x18"+q("https://outside.invalid/never")));
      return [before,ordered,receipt.textContent];
    }finally{delete window.performance.now;}
  },statusSetup);
  assert.deepEqual(status,["no reply","\x1bP1$r2;5r\x1b\\\x1bP1$r5 q\x1b\\\x1bP1$r0;1;38:5:196;48:5:17m\x1b\\\x1b[0n","no reply"]);
  console.log("APKC_CHROMIUM_TACTILE_DECRQSS_NCURSES_CURSOR_MARGINS_AND_RENDITION_OK");
  await statusPage.close();

  const parked=await browser.newPage({viewport:{width:420,height:720},isMobile:true,hasTouch:true});
  await parked.addInitScript(()=>{
    const originalRequest=window.requestAnimationFrame;
    const originalRect=Element.prototype.getBoundingClientRect;
    const originalPut=CanvasRenderingContext2D.prototype.putImageData;
    window.terminalCosts={frames:0,metrics:0,rasters:0};
    window.requestAnimationFrame=function(...args){
      terminalCosts.frames++;return originalRequest.apply(this,args);
    };
    Element.prototype.getBoundingClientRect=function(...args){
      if(this.matches(".apkc-terminal-cell-probe"))terminalCosts.metrics++;
      return originalRect.apply(this,args);
    };
    CanvasRenderingContext2D.prototype.putImageData=function(...args){
      terminalCosts.rasters++;return originalPut.apply(this,args);
    };
  });
  await parked.goto(url+"/fixture.html");
  const parkedScreen=parked.locator(".apkc-terminal"),parkedReceipt=parked.locator("#receipt");
  await parkedScreen.getByText("Vista de terminal ANSI").waitFor();
  await parked.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),txctl(true));
  const firstCell=await parked.locator(".apkc-terminal-grid").evaluate(el=>{
    const b=el.getBoundingClientRect();return [b.left+3,b.top+3];
  });
  await parked.mouse.move(...firstCell);
  await parked.mouse.down();
  assert.equal(await parkedReceipt.innerText(),"bytes: 1b 5b 3c 30 3b 31 3b 31 4d");

  assert.deepEqual(await parked.evaluate(()=>{
    const t=apkcTerminalFixture; t.focus();
    return [t.suspend(),t.suspend(),document.activeElement===t.element,t.element.hidden];
  }),[true,false,false,true]);
  assert(await parkedScreen.isHidden());
  assert.equal(await parkedReceipt.innerText(),"bytes: 1b 5b 3c 30 3b 31 3b 31 6d",
    "suspend releases a sent press before yielding input ownership");
  await parkedReceipt.evaluate(n=>n.textContent="quiet");
  await parked.mouse.up();
  assert.equal(await parkedReceipt.innerText(),"quiet","old pointerup is ignored after suspension");

  const before=await parked.evaluate(()=>({...terminalCosts,screen:apkcTerminalFixture.element.textContent}));
  const after=await parked.evaluate(()=>{
    const e=new TextEncoder(), t=apkcTerminalFixture, write=s=>t.output(e.encode(s));
    for(let i=0;i<35;i++)write("historia "+i+"\r\n");
    write("\x1b[?1049h\x1b[?25lNUEVO");
    const multibyte=e.encode(" México");t.output(multibyte.slice(0,3));t.output(multibyte.slice(3));
    write("\x1b[4;2H\x1bPq#0;2;100;0;0#0~~\x1b\\");
    write("\x1b[5;8H");
    const resized=t.resize(100,32);
    write("\x1b[6n");
    const receipt=document.querySelector("#receipt").textContent;
    t.pressKey("A");t.focus();
    const paste=t.pasteText("no se envía");
    window.dispatchEvent(new Event("resize"));
    return {resized,receipt,paste,active:document.activeElement===t.element,
      still:receipt===document.querySelector("#receipt").textContent};
  });
  assert.deepEqual(after,{resized:true,receipt:"bytes: 1b 5b 35 3b 38 52",paste:"not-ready",active:false,still:true});
  await parked.keyboard.press("q");
  await parked.waitForTimeout(120);
  assert.equal(await parkedReceipt.innerText(),after.receipt);
  assert.deepEqual(await parked.evaluate(()=>({...terminalCosts,screen:apkcTerminalFixture.element.textContent})),before,
    "hidden output, resize and window events schedule no frames, layouts, raster uploads or text writes");
  assert.deepEqual(await parked.evaluate(()=>[apkcTerminalFixture.resume(),apkcTerminalFixture.resume()]),[true,false]);
  assert(await parkedScreen.isVisible());
  await parkedScreen.getByText("NUEVO México").waitFor();
  await parkedScreen.getByRole("img",{name:"Imagen SIXEL"}).waitFor();
  assert.deepEqual(await parked.evaluate(()=>terminalCosts),{
    frames:before.frames+1,metrics:before.metrics+1,rasters:before.rasters+1});
  assert.equal(await parkedScreen.locator(".apkc-terminal-row").count(),32);
  await parked.evaluate(()=>apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?1049l")));
  await parked.getByText("Salida anterior",{exact:true}).tap();
  await parked.getByLabel("Texto de la salida anterior").filter({hasText:"historia 0"}).waitFor();
  console.log("APKC_CHROMIUM_SUSPENDED_TERMINAL_NO_DOM_LAYOUT_RASTER_AND_FRESH_RESUME_OK");

  // System terminfo supplies the scrolling region and cursor placement;
  // the ECMA SL/SR final bytes are explicit (not advertised by terminfo).
  const horizontal=await browser.newPage({viewport:{width:420,height:720},isMobile:true,hasTouch:true});
  await horizontal.goto(url+"/fixture.html");
  const horizontalOutput=bytes=>horizontal.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),bytes);
  const terminalCap=(name,...args)=>[...execFileSync("tput",["-T","xterm-256color",name,...args.map(String)])];
  const tx=text=>[...new TextEncoder().encode(text)];
  await horizontalOutput([...terminalCap("clear"),
    ...terminalCap("cup",0,0),...tx("HEADER"),
    ...terminalCap("cup",1,0),...tx("ABCDEFGH"),
    ...terminalCap("cup",2,0),...tx("12345678"),
    ...terminalCap("cup",3,0),...tx("FOOTER"),
    ...terminalCap("csr",1,2),...terminalCap("cup",2,3)]);
  await horizontalOutput(tx("\x1b[2 "));
  await horizontalOutput(tx("@"));
  const hrows=horizontal.locator(".apkc-terminal-row");
  await hrows.nth(1).getByText("CDEFGH").waitFor();
  assert.deepEqual((await hrows.allTextContents()).slice(0,4).map(r=>r.trim()),
    ["HEADER","CDEFGH","345678","FOOTER"]);
  await horizontalOutput(tx("\x1b[ A\x1b[6n"));
  await horizontal.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row")[1]?.textContent.startsWith(" CDEFGH"));
  assert.equal(await horizontal.locator("#receipt").innerText(),"bytes: 1b 5b 33 3b 34 52");
  await horizontal.close();
  console.log("APKC_TOUCH_CHROMIUM_ECMA_HORIZONTAL_SCROLL_PRESERVES_HEADER_FOOTER_AND_CURSOR_OK");

  // An actual PNG decoding may already be in flight when terminal rendering
  // is suspended. Let it finish while hidden, then demand authentic pixels.
  await parked.evaluate(()=>{
    const original=window.createImageBitmap;
    window.decodeCount=0;
    window.drawCount=0;
    const originalDraw=CanvasRenderingContext2D.prototype.drawImage;
    CanvasRenderingContext2D.prototype.drawImage=function(...args){
      window.drawCount++;return originalDraw.apply(this,args);
    };
    window.createImageBitmap=(...args)=>{
      window.decodeCount++;
      if(window.decodeCount!==1)return original(...args);
      return new Promise((resolve,reject)=>{window.releaseDecode=()=>original(...args).then(resolve,reject);});
    };
    const png="iVBORw0KGgoAAAANSUhEUgAAAAIAAAABCAYAAAD0In+KAAAADklEQVR4nGP4z8AAQvUAD3kDfRVnCwAAAAAASUVORK5CYII=";
    apkcTerminalFixture.output(new TextEncoder().encode("\x1b[1;1H\x1b_Ga=T,t=d,f=100,q=2;"+png+"\x1b\\"));
  });
  await parked.waitForFunction(()=>decodeCount===1);
  await parked.evaluate(async()=>{apkcTerminalFixture.suspend();await window.releaseDecode();});
  await parked.waitForTimeout(100);
  assert.deepEqual(await parked.evaluate(()=>[decodeCount,drawCount]),[1,0]);
  await parked.evaluate(()=>apkcTerminalFixture.resume());
  await parked.waitForFunction(()=>drawCount===1);
  assert.deepEqual(await parked.evaluate(()=>[
    decodeCount,drawCount,...document.querySelector(".apkc-terminal-image").getContext("2d").getImageData(0,0,1,1).data
  ]),[2,1,255,0,0,255]);
  await parked.close();
  console.log("APKC_CHROMIUM_SUSPENDED_INFLIGHT_BITMAP_DISCARDED_AND_RETRIED_OK");

  const backward=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await backward.goto(url+"/fixture.html");
  await backward.evaluate(cpr=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    // Send HPB split across two serial chunks, VPB as a C1 CSI, then real tput u7.
    term.output(e.encode("\x1bc\x1b[4;8H\x1b[2"));
    term.output(e.encode("j\u009b1k"));
    term.output(Uint8Array.from(cpr));
    term.output(e.encode("backward"));
  },Array.from(query));
  assert.equal(await backward.locator("#receipt").innerText(),"bytes: 1b 5b 33 3b 36 52");
  await backward.getByText("backward",{exact:true}).waitFor();
  await backward.close();
  console.log("APKC_CHROMIUM_ECMA_BACKWARD_CURSOR_TPUT_REPORT_OK");

  const intl=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await intl.goto(url+"/fixture.html");
  await intl.getByRole("region",{name:"Terminal Java"}).focus();
  const altGraph=await intl.evaluate(()=>{
    const source=document.activeElement,receipt=document.querySelector("#receipt");
    const send=(key,extra)=>{
      receipt.textContent="quiet";
      const event=new KeyboardEvent("keydown",{bubbles:true,cancelable:true,key,ctrlKey:true,altKey:true,...extra});
      source.dispatchEvent(event);
      return [event.getModifierState("AltGraph"),event.defaultPrevented,receipt.textContent];
    };
    // Chromium DOM keyboard fixture: the local VM has no international
    // physical keyboard. The modifier is set by KeyboardEventInit itself.
    return [send("@",{modifierAltGraph:true}),send("€",{modifierAltGraph:true}),
      send("@",{}),send("Dead",{modifierAltGraph:true}),send("@",{modifierAltGraph:true,isComposing:true})];
  });
  assert.deepEqual(altGraph,[[true,true,"bytes: 40"],[true,true,"bytes: e2 82 ac"],
    [false,false,"quiet"],[true,false,"quiet"],[true,false,"quiet"]]);
  await intl.close();
  console.log("APKC_CHROMIUM_ALTGRAPH_EXPLICIT_INTERNATIONAL_LAYOUT_INPUT_OK");

  const wide=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await wide.goto(url+"/fixture.html");
  await wide.evaluate(cpr=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bcA漢\u20ddBé"));
    term.output(Uint8Array.from(cpr));
  },Array.from(query));
  await wide.locator(".apkc-terminal-wide").getByText("漢\u20dd",{exact:true}).waitFor();
  assert.equal(await wide.locator("#receipt").innerText(),"bytes: 1b 5b 31 3b 36 52");
  const geometry=await wide.evaluate(()=>{
    const glyph=document.querySelector(".apkc-terminal-wide");
    const measure=el=>el.getBoundingClientRect();
    const next=document.createRange(), t=glyph.nextSibling.firstChild;
    next.setStart(t,0);next.setEnd(t,1);
    const base=measure(document.querySelector(".apkc-terminal-cell-probe")).width;
    return [measure(glyph).width/base,
      (measure(next).left-measure(glyph).left)/base];
  });
  assert.ok(geometry.every(value=>Math.abs(value-2)<0.03),String(geometry));
  await wide.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[1;3HX")));
  await wide.getByText("A XBé",{exact:false}).waitFor();
  assert.equal(await wide.locator(".apkc-terminal-wide").count(),0);
  await wide.close();
  console.log("APKC_CHROMIUM_CJK_WIDE_COMBINING_AND_EXACT_COLUMN_LAYOUT_OK");

  {
    const scratch=await mkdtemp(join(tmpdir(),"apkc-rep-"));
    const native=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
    try{
      const source=fileURLToPath(new URL("./terminfo/apkc-256color.ti",root));
      const env={...process.env,TERM:"apkc-256color",TERMINFO:scratch,
        TERMINFO_DIRS:scratch,LC_ALL:"C",COLUMNS:"80",LINES:"24"};
      execFileSync("tic",["-x","-o",scratch,source],{env,timeout:3000});
      const bytes=execFileSync("python3",["-c",`
import curses, os, sys
w=curses.initscr()
w.addstr(0, 0, "X" * 38 + "done")
w.addstr(1, 0, "HIDE", curses.A_BOLD | curses.A_INVIS)
w.addstr(1, 4, "VISIBLE")
w.addstr(2, 0, "RING", curses.A_BLINK | curses.A_UNDERLINE)
w.addstr(2, 4, "STOP")
w.refresh()
sys.stdout.flush()
os._exit(0)
`],{env,timeout:3000});
      assert.ok(bytes.includes(Buffer.from("X\x1b[37b")),"native curses uses APKC REP");
      await native.goto(url+"/fixture.html");
      await native.evaluate(packet=>{
        const t=window.apkcTerminalFixture;
        t.output(Uint8Array.of(27,99));
        for(const byte of packet)t.output(Uint8Array.of(byte));
      },[...bytes]);
      await native.getByText("X".repeat(38)+"done",{exact:true}).waitFor();
      assert.equal((await native.locator(".apkc-terminal-row").first().textContent()).trimEnd(),"X".repeat(38)+"done");
      console.log("APKC_CHROMIUM_CUSTOM_TERMINFO_NCURSES_REP_OK");
      const nativeGrid=native.locator(".apkc-terminal-grid");
      const nativeRows=nativeGrid.locator(".apkc-terminal-row");
      assert.equal((await nativeRows.nth(1).textContent()).slice(0,11),"    VISIBLE");
      assert.equal(await nativeGrid.getByText("HIDE").count(),0);
      assert.equal(await nativeRows.nth(2).locator(".apkc-terminal-text-blink").textContent(),"RING");
      assert.equal(await nativeRows.nth(2).locator(".apkc-terminal-text-blink").getByText("STOP").count(),0);
      console.log("APKC_CHROMIUM_CUSTOM_TERMINFO_NCURSES_CONCEAL_BLINK_TRANSITIONS_OK");
      const focus=native.getByRole("region",{name:"Terminal Java"});
      await focus.focus();
      for(const [key,cap] of [["Shift+ArrowLeft","kLFT"],["Control+Home","kHOM5"],
        ["Control+Shift+PageDown","kNXT6"],["Control+Delete","kDC5"],
        ["Alt+ArrowRight","kRIT3"],["Alt+Shift+Home","kHOM4"],["Control+Alt+Delete","kDC7"]]){
        const expected=[...execFileSync("tput",["-x",cap],{env,timeout:3000})];
        await native.keyboard.press(key);
        assert.equal(await native.locator("#receipt").innerText(),
          "bytes: "+expected.map(b=>b.toString(16).padStart(2,"0")).join(" "),key);
      }
      console.log("APKC_TOUCH_CHROMIUM_CUSTOM_TERMINFO_MODIFIED_NAVIGATION_OK");
    }finally{
      await native.close();
      await rm(scratch,{recursive:true,force:true});
    }
  }

  const synchronized=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  const syncTi=await mkdtemp(join(tmpdir(),"apkc-sync-"));
  let begin,end;
  try{
    const source=join(syncTi,"source");
    await writeFile(source,"apkc-sync|APKC synchronization test,\n\tSync=\\E[?2026%?%p1%{1}%=%th%el%;,\n\tuse=xterm-256color,\n");
    execFileSync("tic",["-x","-o",syncTi,source]);
    const cap=n=>execFileSync("tput",["-T","apkc-sync","Sync",String(n)],{env:{...process.env,TERMINFO:syncTi}});
    begin=cap(1).toString("ascii");end=cap(0).toString("ascii");
    assert.equal(begin,"\x1b[?2026h");assert.equal(end,"\x1b[?2026l");
  }finally{await rm(syncTi,{recursive:true,force:true});}
  await synchronized.goto(url+"/fixture.html");
  const now=Date.UTC(2025,0,1);
  await synchronized.clock.install({time:now});
  await synchronized.clock.pauseAt(now+1000);
  const syncOutput=s=>synchronized.evaluate(value=>apkcTerminalFixture.output(new TextEncoder().encode(value)),s);
  const syncRow=()=>synchronized.locator(".apkc-terminal-row").first().textContent();
  await syncOutput("\x1bcANTES");
  await synchronized.clock.runFor(32);
  assert.match(await syncRow(),/^ANTES/);
  await syncOutput(begin+"\x1b[HMITAD");
  await synchronized.clock.runFor(40);
  assert.match(await syncRow(),/^ANTES/);
  await syncOutput("\x1b[HFINAL"+end);
  await synchronized.clock.runFor(32);
  assert.match(await syncRow(),/^FINAL/);

  await syncOutput(begin+"\x1b[HTIEMPO");
  await synchronized.clock.runFor(120);
  await syncOutput(begin); // does not renew the first deadline
  assert.match(await syncRow(),/^FINAL/);
  await synchronized.clock.runFor(112);
  assert.match(await syncRow(),/^TIEMPO/);
  await syncOutput("\x1b[?2026$p");
  assert.equal(await synchronized.locator("#receipt").textContent(),"bytes: 1b 5b 3f 32 30 32 36 3b 32 24 79");

  await syncOutput(begin+"\x1b[HOCULTO");
  await synchronized.evaluate(()=>apkcTerminalFixture.suspend());
  await syncOutput(begin+"\x1b[HVUELTA");
  await synchronized.evaluate(()=>apkcTerminalFixture.resume());
  await synchronized.clock.runFor(32);
  assert.match(await syncRow(),/^VUELTA/);
  await syncOutput(begin+"\x1b[HSALIDA");
  await synchronized.evaluate(()=>apkcTerminalFixture.finish());
  await synchronized.clock.runFor(32);
  assert.match(await syncRow(),/^SALIDA/);
  await synchronized.close();

  const realWallClock=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await realWallClock.goto(url+"/fixture.html");
  await realWallClock.evaluate(b=>apkcTerminalFixture.output(new TextEncoder().encode(b+"\x1b[HRELOJ")),begin);
  await realWallClock.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("RELOJ"),
    undefined,{timeout:2000});
  await realWallClock.close();
  console.log("APKC_CHROMIUM_NCURSES_SYNCHRONIZED_FRAME_TIMEOUT_RESUME_FINISH_OK");

  const colors=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await colors.goto(url+"/fixture.html");
  const bgReport=await colors.evaluate(()=>{
    const e=new TextEncoder(),t=apkcTerminalFixture,receipt=document.querySelector("#receipt");
    t.output(e.encode("\x1bc\x1b[?25lA\x1b]11;?\x07"));
    return receipt.textContent;
  });
  const wire=text=>Buffer.from(text.slice(7).replaceAll(" ",""),"hex").toString("utf8");
  assert.equal(wire(bgReport),"\x1b]11;rgb:1010/1515/1d1d\x07");
  const screenColor=()=>colors.locator(".apkc-terminal").evaluate(el=>getComputedStyle(el).backgroundColor);
  assert.equal(await screenColor(),"rgb(16, 21, 29)");
  const entry=execFileSync("tput",["-T","xterm-256color","smcup"]);
  const mixed=await colors.evaluate(entry=>{
    const t=apkcTerminalFixture,e=new TextEncoder(),r=document.querySelector("#receipt");
    t.output(Uint8Array.from(entry));
    r.textContent="silent";
    t.output(e.encode("\x1b]11;https://outside.invalid\x1b\\\x1b]52;c;?\x07"));
    const negative=r.textContent;
    t.output(e.encode("\x1b[?5h\x1b]11;?\x1b\\"));
    return [negative,r.textContent];
  },Array.from(entry));
  assert.deepEqual([mixed[0],wire(mixed[1])],["silent","\x1b]11;rgb:e4e4/e9e9/f0f0\x1b\\"]);
  await colors.waitForFunction(()=>getComputedStyle(document.querySelector(".apkc-terminal")).backgroundColor==="rgb(228, 233, 240)");
  await colors.close();
  const colorBurst=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await colorBurst.goto(url+"/fixture.html");
  const burst=await colorBurst.evaluate(()=>{
    const e=new TextEncoder(),t=apkcTerminalFixture,r=document.querySelector("#receipt");
    t.output(e.encode("\x1b]11;?\x1b\\".repeat(16)));
    return r.textContent;
  });
  const frame="\x1b]11;rgb:1010/1515/1d1d\x1b\\";
  assert.equal(wire(burst),frame.repeat(Math.min(8,Math.floor(192/Buffer.byteLength(frame)))));
  await colorBurst.close();
  console.log("APKC_CHROMIUM_VIRTUAL_COLOR_OSC_MATCHES_DRAWN_REVERSE_PANE_OK");


  const indexed=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await indexed.goto(url+"/fixture.html");
  const indexedReceipt=await indexed.evaluate(()=>{
    const e=new TextEncoder(),t=apkcTerminalFixture,r=document.querySelector("#receipt");
    r.textContent="silent";
    t.output(e.encode("\x1bc\x1b[31mBASE\x1b[38;5;196mCUBE\x1b]4;1;#000000\x07"));
    const negative=r.textContent;
    t.output(e.encode("\x1b]4;1;?;196;?\x1b\\"));
    const replies=r.textContent;
    t.output(e.encode("\x1b[?5h\x1b[30mINV\x1b]4;0;?\x07"));
    return [negative,replies,r.textContent];
  });
  assert.deepEqual(indexedReceipt.map((value,i)=>i===0?value:wire(value)),[
    "silent","\x1b]4;1;rgb:e0e0/5b5b/6262\x1b\\\x1b]4;196;rgb:ffff/0000/0000\x1b\\",
    "\x1b]4;0;rgb:cbcb/d5d5/dfdf\x07"]);
  const indexedPainted=word=>indexed.getByText(word,{exact:true}).evaluate(n=>getComputedStyle(n).color);
  assert.equal(await indexedPainted("BASE"),"rgb(224, 91, 98)");
  assert.equal(await indexedPainted("CUBE"),"rgb(255, 0, 0)");
  assert.equal(await indexedPainted("INV"),"rgb(203, 213, 223)");
  await indexed.close();
  console.log("APKC_CHROMIUM_OSC4_REPORT_MATCHES_ANSI_AND_INDEXED_PAINT_OK");

  const ctcPage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await ctcPage.goto(url+"/fixture.html");
  const ncTabs=["ht","cbt"].map(cap=>Array.from(execFileSync("tput",["-T","xterm-256color",cap])));
  const ctcReceipt=await ctcPage.evaluate(([ht,cbt])=>{
    const e=new TextEncoder(),t=apkcTerminalFixture;
    const text=s=>t.output(e.encode(s)), key=bytes=>t.output(Uint8Array.from(bytes));
    const receipt=()=>document.querySelector("#receipt").textContent;
    text("\x1bc\x1b[?25l\x1b[1;5H\x1b[5;");
    text("0W\x1b[1;11H\x1b[W\r");
    key(ht);text("A");key(ht);text("B");
    key(cbt);key(cbt);text("X\x1b[6n");
    const before=receipt();
    text("\x1b[1;5H\x1b[2W\r");key(ht);text("Y\x1b[6n");
    return [before,receipt()];
  },ncTabs);
  assert.deepEqual(ctcReceipt.map(wire),["\x1b[1;6R","\x1b[1;12R"]);
  await ctcPage.waitForFunction(()=>document.querySelector(".apkc-terminal-grid .apkc-terminal-row")?.textContent.slice(0,12)==="    X     Y ");
  await ctcPage.close();
  console.log("APKC_TOUCH_CHROMIUM_ECMA_CTC_CUSTOM_STOPS_WITH_NCURSES_TAB_AND_BACKTAB_OK");

  const charset=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await charset.goto(url+"/fixture.html");
  const cap=capability=>Array.from(execFileSync("tput",["-T","xterm-256color",capability]));
  await charset.evaluate(({acs,ascii})=>{
    const e=new TextEncoder(),t=apkcTerminalFixture;
    t.output(e.encode("\x1bc"));
    t.output(Uint8Array.from(acs));
    t.output(e.encode("lqk\x1b("));
    t.output(e.encode("A#q"));
    t.output(Uint8Array.from(ascii));
    t.output(e.encode("#"));
    t.output(Uint8Array.from(acs));
    t.output(e.encode("mqj"));
  },{acs:cap("smacs"),ascii:cap("rmacs")});
  await charset.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("┌─┐£q#└─┘"));
  await charset.close();
  console.log("APKC_CHROMIUM_DEC_UK_SWITCH_WITH_REAL_NCURSES_ACS_OK");

  const region=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await region.goto(url+"/fixture.html");
  const nc=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]);
  const moving=Buffer.concat([
    Buffer.from("\x1bc"),nc("csr","2","5"),nc("cup","3","4"),nc("cuu","9"),nc("u7"),
    nc("cud","9"),nc("u7"),nc("cup","1","4"),nc("cuu","9"),nc("u7"),
    nc("cup","8","4"),nc("cud","99"),nc("u7")
  ]);
  await region.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(moving));
  const receipt=await region.locator("#receipt").textContent();
  assert.equal(Buffer.from(receipt.slice(7).replaceAll(" ",""),"hex").toString("ascii"),
    "\x1b[3;5R\x1b[6;5R\x1b[1;5R\x1b[24;5R");
  await region.close();
  console.log("APKC_CHROMIUM_NCURSES_VERTICAL_MOTION_STOPS_AT_SCROLLING_REGION_OK");

  const modePage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await modePage.goto(url+"/fixture.html");
  const modeBytes=Buffer.concat([nc("smkx"),Buffer.from("\x1b[?1;66s"),nc("rmkx"),
    Buffer.from("\x1b[?1r\x1b[?1$p\x1b[?66$p")]);
  await modePage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(modeBytes));
  assert.equal(wire(await modePage.locator("#receipt").textContent()),"\x1b[?1;1$y\x1b[?66;2$y");
  await modePage.close();
  console.log("APKC_TOUCH_CHROMIUM_RESTORES_NCURSES_CURSOR_MODE_INDEPENDENTLY_OK");


  const colsPage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await colsPage.goto(url+"/fixture.html");
  const cut=Buffer.concat([Buffer.from("\x1bcHEADER\r\nABCDE\r\nFGHIJ\r\nFOOTER"),nc("csr","1","2"),
    nc("cup","2","2"),Buffer.from("\x1b[2'}"),nc("u7")]);
  await colsPage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(cut));
  const colRows=colsPage.locator(".apkc-terminal-grid .apkc-terminal-row");
  await colsPage.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-grid .apkc-terminal-row")[2]?.textContent.startsWith("FG  HIJ"));
  const lead=async()=>Promise.all([0,1,2,3].map(async y=>(await colRows.nth(y).textContent()).slice(0,7)));
  assert.deepEqual(await lead(),["HEADER ","AB  CDE","FG  HIJ","FOOTER "]);
  assert.equal(wire(await colsPage.locator("#receipt").textContent()),"\x1b[3;3R");
  const undoCols=Buffer.concat([nc("cup","0","2"),Buffer.from("\x1b[2'~"),nc("cup","1","2"),
    Buffer.from("\x1b[2'~"),nc("u7")]);
  await colsPage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(undoCols));
  await colsPage.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-grid .apkc-terminal-row")[2]?.textContent.startsWith("FGHIJ"));
  assert.deepEqual(await lead(),["HEADER ","ABCDE  ","FGHIJ  ","FOOTER "]);
  assert.equal(wire(await colsPage.locator("#receipt").textContent()),"\x1b[2;3R");
  await colsPage.close();
  console.log("APKC_TOUCH_CHROMIUM_DEC_COLUMNS_WITH_NCURSES_MARGINS_OK");

  const presentationPage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await presentationPage.goto(url+"/fixture.html");
  await presentationPage.waitForFunction(()=>Boolean(window.apkcTerminalFixture));
  const reportReceipt=presentationPage.locator("#receipt");
  const sendReports=async bytes=>presentationPage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(bytes));
  // Real ncurses CUP + HTS; no direct access to the tab list or geometry.
  await sendReports(Buffer.concat([Buffer.from("\x1bc\x1b[5W"),nc("cup","0","4"),nc("hts"),
    nc("cup","0","14"),nc("hts"),Buffer.from('\x1b[2$w\x1b["v')]));
  assert.equal(wire(await reportReceipt.textContent()),'\x1bP2$u5/15\x1b\\\x1b[24;80;1;1;1"w');
  const tabSave=wire(await reportReceipt.textContent()).split('\x1b[24;')[0];
  await sendReports(Buffer.from("\x1b[?5W"));
  for(const byte of Buffer.from(tabSave.replace("$u","$t")))await sendReports([byte]);
  await sendReports(Buffer.concat([nc("cup","0","0"),Buffer.from("A"),nc("ht"),Buffer.from("B"),
    nc("ht"),Buffer.from("C\x1b[2$w")]));
  assert.equal(wire(await reportReceipt.textContent()),"\x1bP2$u5/15\x1b\\");
  await presentationPage.waitForFunction(()=>document.querySelector(".apkc-terminal-grid .apkc-terminal-row")?.textContent.startsWith("A   B         C"));
  console.log("APKC_TOUCH_CHROMIUM_DEC_TAB_RESTORE_AND_NCURSES_HT_OK");
  await presentationPage.locator("#resize").tap();
  await presentationPage.waitForFunction(()=>document.querySelector("#receipt")?.textContent==="tamaño: 100×32");
  await sendReports(Buffer.from('\x1b["v'));
  assert.equal(wire(await reportReceipt.textContent()),'\x1b[32;100;1;1;1"w');
  await presentationPage.close();
  console.log("APKC_TOUCH_CHROMIUM_NCURSES_TAB_AND_VIRTUAL_PAGE_REPORTS_OK");

  const linuxCursorPage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await linuxCursorPage.goto(url+"/fixture.html");
  await linuxCursorPage.waitForFunction(()=>Boolean(window.apkcTerminalFixture));
  const linuxCursor=linuxCursorPage.locator(".apkc-terminal-cursor");
  const linuxOutput=async bytes=>linuxCursorPage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(bytes));
  const linuxCap=cap=>execFileSync("tput",["-T","linux",cap]);
  for(const byte of linuxCap("cnorm"))await linuxOutput([byte]);
  await linuxCursorPage.locator('.apkc-terminal-cursor[data-cursor-style="4"]').waitFor();
  await linuxOutput(linuxCap("cvvis"));
  await linuxCursorPage.locator('.apkc-terminal-cursor[data-cursor-style="2"]').waitFor();
  await linuxOutput(linuxCap("civis"));
  await linuxCursor.waitFor({state:"hidden"});
  await linuxOutput(Buffer.from("\x1b[?25h"));
  assert.equal(await linuxCursor.count(),0,"hardware-hidden and DECTCEM remain independent");
  await linuxOutput(linuxCap("cnorm"));
  await linuxCursorPage.locator('.apkc-terminal-cursor[data-cursor-style="4"]').waitFor();
  await linuxCursorPage.close();
  console.log("APKC_TOUCH_CHROMIUM_LINUX_NCURSES_CURSOR_SHAPES_OK");


  const screenCursorPage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await screenCursorPage.goto(url+"/fixture.html");
  await screenCursorPage.waitForFunction(()=>Boolean(window.apkcTerminalFixture));
  const screenCursor=screenCursorPage.locator(".apkc-terminal-cursor");
  const visibleEmphasis=screenCursorPage.locator('.apkc-terminal-cursor[data-cursor-style="6"][data-cursor-emphasis="high"]');
  const scOutput=async bytes=>screenCursorPage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(bytes));
  const scCap=cap=>execFileSync("tput",["-T","screen-256color",cap]);
  await scOutput(Buffer.from("\x1b[6 q"));
  await screenCursorPage.locator('.apkc-terminal-cursor[data-cursor-style="6"]').waitFor();
  const originalBox=await screenCursor.boundingBox();
  await scOutput(scCap("civis"));
  await screenCursor.waitFor({state:"hidden"});
  for(const byte of scCap("cvvis"))await scOutput([byte]);
  assert.equal(await screenCursor.count(),0,"Screen cvvis must not reveal a hidden cursor");
  await scOutput(Buffer.from("\x1b[?25h"));
  await visibleEmphasis.waitFor({timeout:2000});
  assert.equal(await visibleEmphasis.evaluate(n=>getComputedStyle(n).outlineStyle),"solid");
  assert.deepEqual(await visibleEmphasis.boundingBox(),originalBox,"emphasis cannot move or resize the cursor cell");
  await scOutput(scCap("cnorm"));
  await visibleEmphasis.waitFor({state:"hidden",timeout:2000});
  assert.equal(await screenCursor.evaluate(n=>getComputedStyle(n).outlineStyle),"none");
  await screenCursorPage.close();
  console.log("APKC_TOUCH_CHROMIUM_SCREEN_NCURSES_CURSOR_EMPHASIS_OK");

  const archivePage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await archivePage.goto(url+"/fixture.html");
  await archivePage.waitForFunction(()=>Boolean(window.apkcTerminalFixture));
  const hist=archivePage.getByLabel("Texto de la salida anterior");
  await archivePage.getByText("Salida anterior",{exact:true}).tap();
  const archiveOutput=bytes=>archivePage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(bytes));
  const archiveCap=(term,cap,...args)=>execFileSync("tput",["-T",term,cap,...args]);
  await archiveOutput(Buffer.concat([Buffer.from("\x1bcHEAD\r\nSECOND"),archiveCap("vt220","cup","23","4"),Buffer.from("END")]));
  const ind=archiveCap("vt220","ind"), nel=archiveCap("xterm-256color","nel");
  for(const bytes of [ind,nel])for(const byte of bytes)await archiveOutput([byte]);
  await hist.filter({hasText:"SECOND"}).waitFor({timeout:2000});
  assert.equal(await hist.textContent(),"HEAD\nSECOND");
  await archiveOutput(Buffer.concat([archiveCap("xterm-256color","csr","3","23"),
    archiveCap("xterm-256color","cup","23","4"),ind,nel,Buffer.from("REGIONAL")]));
  await archivePage.locator(".apkc-terminal-row").filter({hasText:"REGIONAL"}).waitFor({timeout:2000});
  assert.equal(await hist.textContent(),"HEAD\nSECOND","regional redraw cannot add scrollback");
  await archiveOutput(Buffer.concat([archiveCap("xterm-256color","smcup"),archiveCap("xterm-256color","csr","0","23"),
    archiveCap("xterm-256color","cup","23","4"),ind,nel,archiveCap("xterm-256color","rmcup"),Buffer.from("RESTORED")]));
  await archivePage.locator(".apkc-terminal-row").filter({hasText:"RESTORED"}).waitFor({timeout:2000});
  assert.equal(await hist.textContent(),"HEAD\nSECOND","alternate screen cannot add scrollback");
  await archivePage.close();
  console.log("APKC_TOUCH_CHROMIUM_NCURSES_INDEX_NEXTLINE_PRESERVE_PRIMARY_SCROLLBACK_OK");

  const horizontalPage=await browser.newPage({viewport:{width:390,height:740},isMobile:true,hasTouch:true});
  await horizontalPage.goto(url+"/fixture.html");
  await horizontalPage.waitForFunction(()=>Boolean(window.apkcTerminalFixture));
  const hOutput=bytes=>horizontalPage.evaluate(bytes=>apkcTerminalFixture.output(Uint8Array.from(bytes)),Array.from(bytes));
  const hRows=horizontalPage.locator(".apkc-terminal-row");
  const vcap=(cap,...args)=>execFileSync("tput",["-T","xterm-256color",cap,...args]);
  await hOutput(Buffer.concat([Buffer.from("\x1bcHEAD\r\nABCDE\r\nSTAY"),vcap("csr","1","2"),
    vcap("cup","1","2"),Buffer.from("\x1b")]));
  await hOutput(Buffer.from("6X"));
  await hRows.nth(1).filter({hasText:"AXCDE"}).waitFor({timeout:2000});
  await hOutput(Buffer.concat([vcap("cup","1","0"),Buffer.from("\x1b6")]));
  await hRows.nth(1).filter({hasText:/^ AXCDE/}).waitFor({timeout:2000});
  await hRows.nth(2).filter({hasText:/^ STAY/}).waitFor({timeout:2000});
  await hRows.nth(0).filter({hasText:/^HEAD/}).waitFor({timeout:2000});
  await hOutput(Buffer.concat([vcap("cup","2","79"),Buffer.from("\x1b9")]));
  await hRows.nth(1).filter({hasText:/^AXCDE/}).waitFor({timeout:2000});
  await hRows.nth(2).filter({hasText:/^STAY/}).waitFor({timeout:2000});
  assert.match(await hRows.nth(0).textContent(),/^HEAD/);
  await horizontalPage.close();
  console.log("APKC_TOUCH_CHROMIUM_VT420_HORIZONTAL_INDEX_OK");

}finally{
  if(browser)await browser.close();
  server.close();
}
