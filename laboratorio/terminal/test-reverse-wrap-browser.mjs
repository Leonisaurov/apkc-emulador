import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
const setup={cub1:cap("cub1"),cub:cap("cub","3"),margins:cap("smglr","2","7"),scroll:cap("csr","1","4")};
assert.equal(setup.cub1,"\b");assert.equal(setup.cub,"\x1b[3D");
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
      const mount=document.createElement("div");mount.id="reverse-wrap";document.body.append(mount);
      const replies=window.wrapReplies=[];
      const term=mountTerminal(mount,{cols:16,rows:8,onInput:bytes=>{replies.push(d.decode(bytes));return true;}});
      const output=s=>term.output(e.encode(s));
      const button=(id,text,fn)=>{const b=document.createElement("button");b.id=id;b.textContent=text;b.onclick=fn;mount.before(b);};
      output("\x1b[2 qABCDEFGHIJKLMNOPQR");
      button("move-default","Retroceder normal",()=>output(setup.cub+"\x1b[6n"));
      button("move-wrap","Retroceder a línea anterior",()=>output("\x1b[?45h"+setup.cub1+"\x1b[6n"));
      button("edit-wrap","Cambiar último carácter",()=>output("Z"+setup.cub1+"\x1b[6n"));
      button("hard-break","Probar salto explícito",()=>output("\x1bc\x1b[2 q\x1b[?45hABCDEFGHIJKLMNOP\r\nQR"+setup.cub+"\x1b[6n"));
      button("pane-wrap","Probar panel dividido",()=>{
        output("\x1bc\x1b[2 q"+Array.from({length:8},(_,i)=>"\x1b["+(i+1)+";1H"+String.fromCharCode(65+i)+"|      |NEIGHBR").join(""));
        for(const part of ["\x1b[?45h",setup.margins.slice(0,-1),setup.margins.slice(-1),setup.scroll,"\x1b[?6hABCDEFgh",setup.cub,"\x1b[6n"])output(part);
      });
    },setup);
    const screen=page.locator("#reverse-wrap"),rows=screen.locator(".apkc-terminal-row"),press=loc=>touch?loc.tap():loc.click();
    await rows.first().filter({hasText:"ABCDEFGHIJKLMNOP"}).waitFor();
    const colCursor=async(y,text)=>{const loc=rows.nth(y).locator(".apkc-terminal-cursor").filter({hasText:new RegExp("^"+text+"$")});await loc.waitFor();};
    await press(page.locator("#move-default"));await colCursor(1,"Q");
    assert.deepEqual(await page.evaluate(()=>wrapReplies),["\x1b[2;1R"]);
    await press(page.locator("#move-wrap"));await colCursor(0,"P");
    assert.deepEqual(await page.evaluate(()=>wrapReplies),["\x1b[2;1R","\x1b[1;16R"]);
    await press(page.locator("#edit-wrap"));await colCursor(0,"Z");
    assert.equal(await rows.first().textContent(),"ABCDEFGHIJKLMNOZ");
    assert.equal(await rows.nth(1).textContent(),"QR              ");
    assert.deepEqual(await page.evaluate(()=>wrapReplies),["\x1b[2;1R","\x1b[1;16R","\x1b[1;16R"]);
    await press(page.locator("#hard-break"));await colCursor(1,"Q");
    assert.deepEqual(await page.evaluate(()=>wrapReplies),["\x1b[2;1R","\x1b[1;16R","\x1b[1;16R","\x1b[2;1R"]);
    await press(page.locator("#pane-wrap"));await colCursor(1,"F");
    assert.equal(await rows.nth(1).textContent(),"B|ABCDEF|NEIGHBR");
    assert.equal(await rows.nth(2).textContent(),"C|gh    |NEIGHBR");
    assert.deepEqual(await page.evaluate(()=>wrapReplies),["\x1b[2;1R","\x1b[1;16R","\x1b[1;16R","\x1b[2;1R","\x1b[1;6R"]);
    assert((await rows.allTextContents()).every((r,i)=>r.slice(0,2)===String.fromCharCode(65+i)+"|"&&r.slice(8)==="|NEIGHBR"));
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_REVERSE_WRAP_RENDER_NATIVE_CUB_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
