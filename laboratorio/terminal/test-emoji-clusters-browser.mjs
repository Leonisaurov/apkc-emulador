// Native ncurses terminfo positioning + a trusted local UTF-8 output fixture.
// Real Chromium rendering, no host input injection or clipboard.
import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
const setup={
  text:Array.from(execFileSync("printf",["%s",cap("cup","0","0")+"A👍🏽👩‍💻👨‍👩‍👧‍👦B"])),
  edit:cap("cup","0","2")+cap("dch1"),
};
assert.equal(setup.edit,"\x1b[1;3H\x1b[P");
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
    const errors=[],outside=[];page.on("pageerror",e=>errors.push(e.message));page.on("websocket",ws=>outside.push(ws.url()));
    await page.route("**/*",r=>r.request().url().startsWith(url+"/")&&r.request().method()==="GET"?r.continue():(outside.push(r.request().url()),r.abort()));
    await page.goto(url+"/fixture.html");await page.getByText("Vista de terminal ANSI").waitFor();
    await page.evaluate(async setup=>{
      const {mountTerminal}=await import("/view.mjs"),e=new TextEncoder(),d=new TextDecoder();
      const mount=document.createElement("div");mount.id="emoji-probe";document.body.append(mount);
      const replies=window.emojiReplies=[];
      const term=mountTerminal(mount,{cols:16,rows:8,onInput:bytes=>{replies.push(d.decode(bytes));return true;}});
      const out=s=>term.output(e.encode(s)),button=(id,label,fn)=>{const b=document.createElement("button");b.id=id;b.textContent=label;b.onclick=fn;mount.before(b);};
      for(const byte of setup.text)term.output(Uint8Array.of(byte));
      out("\x1b[6n");
      button("erase","Editar mitad de casilla",()=>out(setup.edit+"\x1b[6n"));
      button("wrap","Probar fin de línea",()=>out("\x1bc"+"x".repeat(14)+"👩‍💻Z\x1b[6n"));
      button("emoji-resize","Redimensionar con unión pendiente",()=>{
        out("\x1bc👩‍");term.resize(18,8);out("💻Z\x1b[6n");
      });
    },setup);
    const screen=page.locator("#emoji-probe"),rows=screen.locator(".apkc-terminal-row"),wide=rows.first().locator(".apkc-terminal-wide"),press=loc=>touch?loc.tap():loc.click();
    await rows.first().filter({hasText:"A👍🏽👩‍💻👨‍👩‍👧‍👦B"}).waitFor();
    assert.deepEqual(await wide.allTextContents(),["👍🏽","👩‍💻","👨‍👩‍👧‍👦"]);
    const probe=await screen.locator(".apkc-terminal-cell-probe").boundingBox();
    for(const box of await Promise.all((await wide.all()).map(loc=>loc.boundingBox())))
      assert(box&&probe&&Math.abs(box.width-probe.width*2)<0.2,"each cluster occupies exactly two CSS cell widths");
    assert.deepEqual(await page.evaluate(()=>emojiReplies),["\x1b[1;9R"]);
    await press(page.locator("#erase"));
    await page.waitForFunction(()=>document.querySelector("#emoji-probe .apkc-terminal-row").textContent.startsWith("A 👩‍💻👨‍👩‍👧‍👦B"));
    assert.deepEqual(await wide.allTextContents(),["👩‍💻","👨‍👩‍👧‍👦"]);
    assert.equal((await page.evaluate(()=>emojiReplies)).at(-1),"\x1b[1;3R");
    await press(page.locator("#wrap"));await rows.nth(1).filter({hasText:/^Z +$/}).waitFor();
    assert.equal(await rows.first().textContent(),"x".repeat(14)+"👩‍💻");
    assert.equal((await page.evaluate(()=>emojiReplies)).at(-1),"\x1b[2;2R");
    await press(page.locator("#emoji-resize"));
    await rows.first().filter({hasText:/^👩💻Z +$/}).waitFor();
    assert.deepEqual(await wide.allTextContents(),["👩","💻"]);
    assert.equal((await page.evaluate(()=>emojiReplies)).at(-1),"\x1b[1;6R");
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_EMOJI_CLUSTERS_NATIVE_TUI_RENDER_AND_WIDE_EDIT_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
