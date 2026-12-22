// Native xterm-256color terminfo Cs/Cr, actual terminal DOM/CSS and virtual
// replies. No browser/system palette access or clipboard.
import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
const setup={set:cap("Cs","#ff0022"),reset:cap("Cr"),block:cap("Ss","2"),line:cap("Ss","4"),bar:cap("Ss","6"),position:cap("cup","0","0")};
assert.equal(setup.set,"\x1b]12;#ff0022\x07");assert.equal(setup.reset,"\x1b]112\x07");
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
    await page.route("**/*",r=>r.request().url().startsWith(url+"/")&&r.request().method()==="GET"?r.continue():(outside.push(r.request().url()),r.abort()));
    await page.goto(url+"/fixture.html");await page.getByText("Vista de terminal ANSI").waitFor();
    await page.evaluate(async setup=>{
      const {mountTerminal}=await import("/view.mjs"),e=new TextEncoder(),d=new TextDecoder();
      const a=document.createElement("div"),b=document.createElement("div");a.id="cursor-a";b.id="cursor-b";document.body.append(a,b);
      const replies=window.cursorReplies=[];
      const pane=mountTerminal(a,{cols:16,rows:8,onInput:bytes=>{replies.push(d.decode(bytes));return true;}}),other=mountTerminal(b,{cols:16,rows:8});
      const initial="\x1b[31mABC\x1b[0m XYZ"+setup.position+setup.block;
      for(const term of [pane,other])term.output(e.encode(initial));
      const out=s=>pane.output(e.encode(s)),button=(id,label,fn)=>{const b=document.createElement("button");b.id=id;b.textContent=label;b.onclick=fn;a.before(b);};
      button("cursor-color-set","Color de cursor",()=>{for(const byte of e.encode(setup.set))pane.output(Uint8Array.of(byte));out("\x1b]12;?\x07");});
      button("cursor-color-line","Cursor subrayado",()=>out(setup.line));
      button("cursor-color-bar","Cursor barra",()=>out(setup.bar+"\x1b[34l"));
      button("cursor-color-reverse","Vídeo inverso",()=>out("\x1b[?5h\x1b]12;?\x07"));
      button("cursor-color-reset","Restaurar cursor",()=>out(setup.reset+"\x1b]12;?\x07"));
      button("cursor-color-batch","Paleta dinámica",()=>out("\x1b[?5l\x1b]10;#123456;#abcdef;#ff8800\x07"+setup.block+"\x1b[34h"));
    },setup);
    const a=page.locator("#cursor-a"),b=page.locator("#cursor-b"),cursor=a.locator(".apkc-terminal-cursor"),otherCursor=b.locator(".apkc-terminal-cursor");
    await cursor.waitFor();
    const colors=loc=>loc.evaluate(n=>{const s=getComputedStyle(n);return [s.color,s.backgroundColor,s.boxShadow,s.outlineColor];});
    const panel=loc=>loc.locator(".apkc-terminal").evaluate(n=>[getComputedStyle(n).color,getComputedStyle(n).backgroundColor]);
    const originalPanel=await panel(a),originalOther=await colors(otherCursor),text=await a.locator(".apkc-terminal-row").allTextContents();
    const body=await page.evaluate(()=>[getComputedStyle(document.body).color,getComputedStyle(document.body).backgroundColor]);
    const press=loc=>touch?loc.tap():loc.click();
    const check=async(prop,value)=>page.waitForFunction(({prop,value})=>getComputedStyle(document.querySelector("#cursor-a .apkc-terminal-cursor"))[prop]===value,{prop,value});
    await press(page.locator("#cursor-color-set"));await check("backgroundColor","rgb(255, 0, 34)");
    assert.deepEqual((await colors(cursor)).slice(0,2),["rgb(16, 21, 29)","rgb(255, 0, 34)"]);
    assert.deepEqual(await panel(a),originalPanel);assert.deepEqual(await colors(otherCursor),originalOther);
    assert.deepEqual(await page.evaluate(()=>cursorReplies),["\x1b]12;rgb:ffff/0000/2222\x07"]);
    await press(page.locator("#cursor-color-line"));await check("color","rgb(224, 91, 98)");
    assert.match((await colors(cursor))[2],/^rgb\(255, 0, 34\) 0px -2px/);
    await press(page.locator("#cursor-color-bar"));await check("outlineColor","rgb(255, 0, 34)");
    assert.match((await colors(cursor))[2],/^rgb\(255, 0, 34\) 2px 0px/);
    assert.equal((await colors(cursor))[0],"rgb(224, 91, 98)","cursor paint never recolors a glyph for line/bar");
    await press(page.locator("#cursor-color-reverse"));await check("backgroundColor","rgb(228, 233, 240)");
    assert.equal((await colors(cursor))[3],"rgb(255, 0, 34)");
    await press(page.locator("#cursor-color-reset"));await check("outlineColor","rgb(16, 21, 29)");
    assert.deepEqual(await page.evaluate(()=>cursorReplies),["\x1b]12;rgb:ffff/0000/2222\x07","\x1b]12;rgb:ffff/0000/2222\x07","\x1b]12;rgb:1010/1515/1d1d\x07"]);
    await press(page.locator("#cursor-color-batch"));await check("backgroundColor","rgb(255, 136, 0)");
    assert.deepEqual(await panel(a),["rgb(18, 52, 86)","rgb(171, 205, 239)"]);
    assert.deepEqual(await panel(b),originalPanel);assert.deepEqual(await colors(otherCursor),originalOther);
    assert.deepEqual(await a.locator(".apkc-terminal-row").allTextContents(),text);
    assert.deepEqual(await page.evaluate(()=>[getComputedStyle(document.body).color,getComputedStyle(document.body).backgroundColor]),body);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_CURSOR_COLOR_NATIVE_CS_CR_REPAINT_SHAPES_ISOLATION_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
