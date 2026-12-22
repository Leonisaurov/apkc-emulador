import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
const setup={keypad:cap("smkx"),normal:cap("rmkx")};

const types=new Map([["fixture.html","text/html"],["terminal.css","text/css"],
  ...["view","model","wire","sixel","iterm-image","kitty-image","iterm-multipart","kitty-multipart","image-geometry"].map(x=>[x+".mjs","text/javascript"])]);
const server=http.createServer(async(req,res)=>{
  const name=req.url.slice(1);
  if(req.method!=="GET"||!types.has(name)){res.writeHead(404).end();return;}
  res.writeHead(200,{"Content-Type":types.get(name),"Cache-Control":"no-store","X-Content-Type-Options":"nosniff"});
  res.end(await readFile(new URL(name,root)));
});
await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
const url="http://127.0.0.1:"+server.address().port;
let browser;
try{
  browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  for(const touch of [false,true]){
    const page=await browser.newPage(touch?{viewport:{width:360,height:720},isMobile:true,hasTouch:true}:{viewport:{width:1100,height:800}});
    const errors=[],outside=[];page.on("pageerror",e=>errors.push(e.message));
    await page.route("**/*",r=>r.request().url().startsWith(url+"/")?r.continue():(outside.push(r.request().url()),r.abort()));
    await page.goto(url+"/fixture.html");
    await page.getByText("Vista de terminal ANSI").waitFor();
    await page.evaluate(async setup=>{
      const {mountTerminal}=await import("/view.mjs"),e=new TextEncoder(),d=new TextDecoder();
      const mount=document.createElement("div");mount.id="kitty-keys";document.body.append(mount);
      const packets=window.kittyPackets=[],copies=window.kittyCopies=[];
      // Fixture-owned clipboard sink. Never read or write the real clipboard.
      Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async text=>{copies.push(text);}}});
      const term=window.kittyTerm=mountTerminal(mount,{cols:24,rows:8,directTyping:true,
        onInput:bytes=>{packets.push(d.decode(bytes));return true;}});
      const output=s=>term.output(e.encode(s));
      const button=(id,text,fn)=>{const x=document.createElement("button");x.id=id;x.textContent=text;x.onclick=fn;mount.before(x);};
      output("READY"+setup.keypad);
      button("kitty-open","Teclado",()=>term.openKeyboard());
      button("kitty-enable","Negociar",()=>{for(const part of ["\x1b[>","1","u\x1b[?u"])output(part);});
      button("kitty-alt","Alternativa",()=>output("\x1b[?1049h\x1b[?u"));
      button("kitty-main","Principal",()=>output("\x1b[?1049l\x1b[?u"));
      button("kitty-disable","Volver a teclas clásicas",()=>output("\x1b[<u\x1b[?u"+setup.normal));
      button("kitty-paste","Pegar fixture",()=>{output("\x1b[?2004h");term.pasteText("uno\ndos");});
    },setup);
    const pane=page.locator("#kitty-keys"),screen=pane.locator(".apkc-terminal"),press=loc=>touch?loc.tap():loc.click();
    const read=()=>page.evaluate(()=>kittyPackets.slice()),clear=()=>page.evaluate(()=>{kittyPackets.length=0;});
    await pane.getByText("READY",{exact:true}).waitFor();
    await press(page.locator("#kitty-open"));
    await page.waitForFunction(()=>document.activeElement===document.querySelector("#kitty-keys textarea"));
    await page.keyboard.press("Control+i");await page.keyboard.press("Escape");
    await page.keyboard.press("ArrowUp");await page.keyboard.press("F1");
    assert.deepEqual(await read(),["\t","\x1b",cap("kcuu1"),cap("kf1")]);
    await clear();await press(page.locator("#kitty-enable"));
    await page.waitForFunction(()=>kittyPackets.length===1);
    assert.deepEqual(await read(),["\x1b[?1u"]);await clear();
    await press(page.locator("#kitty-open"));
    await page.keyboard.press("Control+i");
    await page.keyboard.press("Control+m");
    await page.keyboard.press("Control+BracketLeft");
    await page.keyboard.press("Escape");
    await page.keyboard.press("Control+Shift+A");
    await page.keyboard.press("Alt+a");
    await page.keyboard.press("Shift+Enter");
    await page.keyboard.press("Shift+Tab");
    await page.keyboard.press("Tab");
    await page.keyboard.press("Backspace");
    await page.keyboard.press("Enter");
    await page.keyboard.press("ArrowUp");
    await page.keyboard.press("F1");
    assert.deepEqual(await read(),["\x1b[105;5u","\x1b[109;5u","\x1b[91;5u","\x1b[27u","\x1b[97;6u","\x1b[97;3u",
      "\x1b[13;2u","\x1b[9;2u","\t",cap("kbs"),"\r",cap("kcuu1"),cap("kf1")]);
    await clear();
    // A committed IME composition is still ordinary text; an incomplete
    // or cancelled composition never becomes a CSI-u packet.
    await press(page.locator("#kitty-open"));
    const cdp=await page.context().newCDPSession(page);
    await cdp.send("Input.imeSetComposition",{text:"日",selectionStart:1,selectionEnd:1});
    assert.deepEqual(await read(),[]);
    await cdp.send("Input.insertText",{text:"日本"});
    await page.waitForFunction(()=>kittyPackets.length===1);
    assert.deepEqual(await read(),["日本"]);
    await cdp.send("Input.imeSetComposition",{text:"未",selectionStart:1,selectionEnd:1});
    await cdp.send("Input.imeSetComposition",{text:"",selectionStart:0,selectionEnd:0});
    await page.locator("#kitty-enable").focus();
    assert.deepEqual(await read(),["日本"]);await cdp.detach();await clear();
    // Copy chord remains local under Kitty. The paste key chord is
    // synthetic (no browser/host clipboard access); explicitly supplied
    // fixture text exercises bracketed paste without changing the host.
    await page.evaluate(()=>{
      kittyTerm.focus();
      const node=[...document.querySelectorAll("#kitty-keys .apkc-terminal-row span")].find(n=>n.textContent==="READY");
      const range=document.createRange();range.selectNodeContents(node);
      const selection=getSelection();selection.removeAllRanges();selection.addRange(range);
    });
    await page.keyboard.press("Control+Shift+C");
    await page.waitForFunction(()=>kittyCopies.length===1);
    assert.deepEqual(await page.evaluate(()=>kittyCopies),["READY"]);assert.deepEqual(await read(),[]);
    await page.evaluate(()=>{
      getSelection().removeAllRanges();
      const screen=document.querySelector("#kitty-keys .apkc-terminal");
      screen.dispatchEvent(new KeyboardEvent("keydown",{key:"V",ctrlKey:true,shiftKey:true,bubbles:true,cancelable:true}));
    });
    assert.deepEqual(await read(),[]);
    await press(page.locator("#kitty-paste"));
    assert.deepEqual(await read(),["\x1b[200~uno\ndos\x1b[201~"]);await clear();
    // Separate screen protocol and return to previous negotiation.
    await press(page.locator("#kitty-alt"));await page.waitForFunction(()=>kittyPackets.length===1);
    await press(page.locator("#kitty-open"));await page.keyboard.press("Escape");
    assert.deepEqual(await read(),["\x1b[?0u","\x1b"]);await clear();
    await press(page.locator("#kitty-main"));await page.waitForFunction(()=>kittyPackets.length===1);
    await press(page.locator("#kitty-open"));await page.keyboard.press("Escape");
    assert.deepEqual(await read(),["\x1b[?1u","\x1b[27u"]);await clear();
    // Even negotiated Shift+Escape is an accessible local focus exit.
    await page.keyboard.press("Shift+Escape");assert.deepEqual(await read(),[]);
    assert(await page.evaluate(()=>document.activeElement!==document.querySelector("#kitty-keys textarea")));
    await press(page.locator("#kitty-disable"));await page.waitForFunction(()=>kittyPackets.length===1);
    await press(page.locator("#kitty-open"));await page.keyboard.press("Escape");await page.keyboard.press("Control+i");
    assert.deepEqual(await read(),["\x1b[?0u","\x1b","\t"]);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_KITTY_KEYBOARD_TRUSTED_INPUT_IME_CLIPBOARD_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
