import assert from "node:assert/strict";
import http from "node:http";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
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
    await page.evaluate(async()=>{
      const {mountTerminal}=await import("/view.mjs"),mount=document.createElement("div");
      mount.id="caps";document.body.append(mount);
      const packets=window.capPackets=[];
      const d=new TextDecoder(),e=new TextEncoder(),term=mountTerminal(mount,{cols:20,rows:8,directTyping:true,
        onInput:bytes=>{packets.push(d.decode(bytes));return true;}});
      term.output(e.encode("TUI QUERY"));
      const button=document.createElement("button");button.id="cap-query";button.textContent="Consultar capacidades";
      button.onclick=()=>{for(const part of ["\x1bP+","q436F;","6B75;4D73","\x1b\\"])term.output(e.encode(part));};
      mount.before(button);
      const invalid=document.createElement("button");invalid.id="cap-invalid";invalid.textContent="Consulta no válida";
      invalid.onclick=()=>{for(const part of ["\x1bP+q436F;GG\x1b\\","\x1bP+p436F=31\x1b\\","\x1bP+q436F\x18"])term.output(e.encode(part));};
      mount.before(invalid);
      const type=document.createElement("button");type.id="cap-type";type.textContent="Tecla de aplicación";
      type.onclick=()=>{term.output(e.encode("\x1b[?1h"));term.pressKey("ArrowUp");};
      mount.before(type);
    });
    const rows=page.locator("#caps .apkc-terminal-row");
    await rows.first().filter({hasText:"TUI QUERY"}).waitFor();
    const press=loc=>touch?loc.tap():loc.click(),before=await rows.allTextContents();
    await press(page.locator("#cap-query"));
    const expected=["\x1bP1+r436F=323536\x1b\\\x1bP1+r6B75=1B4F41\x1b\\\x1bP0+r4D73\x1b\\"];
    await page.waitForFunction(()=>capPackets.length===1);
    assert.deepEqual(await page.evaluate(()=>capPackets),expected);
    await press(page.locator("#cap-invalid"));
    assert.deepEqual(await page.evaluate(()=>capPackets),expected,"malformed and mutation requests do not enter stdin");
    await press(page.locator("#cap-type"));
    assert.deepEqual(await page.evaluate(()=>capPackets),[...expected,"\x1bOA"]);
    assert.deepEqual(await rows.allTextContents(),before);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_XTGETTCAP_RENDER_AND_INPUT_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
