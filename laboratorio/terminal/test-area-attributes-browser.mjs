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
      mount.id="attributes";document.body.append(mount);
      const term=mountTerminal(mount,{cols:8,rows:4});
      window.areaTerm=term;
      const e=new TextEncoder();
      term.output(e.encode("\x1b[?25l\x1b[31mABCDEFGH\x1b[2;1Habcdefgh\x1b[3;1H12345678\x1b[4;1HKEEP"));
      const button=document.createElement("button");button.id="change-area";button.textContent="Cambiar atributos";
      button.onclick=()=>{for(const part of ["\x1b[2*","x\x1b[1;2;3;3;1;4",";7$r"])term.output(e.encode(part));};
      mount.before(button);
      const reverse=document.createElement("button");reverse.id="reverse-area";reverse.textContent="Invertir atributos";
      reverse.onclick=()=>term.output(e.encode("\x1b[1;2;3;3;1;4;7$t"));
      mount.before(reverse);
    });
    const rows=page.locator("#attributes .apkc-terminal-row");
    await rows.first().filter({hasText:"ABCDEFGH"}).waitFor();
    const press=loc=>touch?loc.tap():loc.click();
    await press(page.locator("#change-area"));
    const bold=rows.first().locator("span").filter({hasText:/^BC$/});
    await bold.waitFor();
    assert.deepEqual(await bold.evaluate(n=>{const s=getComputedStyle(n);return [s.fontWeight,s.textDecorationLine,s.color,s.backgroundColor]}),
      ["700","underline","rgb(16, 21, 29)","rgb(224, 91, 98)"]);
    assert.equal(await rows.nth(1).locator("span").filter({hasText:/^bc$/}).evaluate(n=>getComputedStyle(n).fontWeight),"700");
    assert.equal(await rows.nth(2).locator("span").filter({hasText:/^23$/}).evaluate(n=>getComputedStyle(n).fontWeight),"700");
    assert.deepEqual((await rows.allTextContents()).map(x=>x.trimEnd()),["ABCDEFGH","abcdefgh","12345678","KEEP","","","",""]);
    await press(page.locator("#reverse-area"));
    await rows.first().locator("span").filter({hasText:/^ABCDEFGH$/}).waitFor();
    assert.deepEqual(await rows.first().locator("span").first().evaluate(n=>{const s=getComputedStyle(n);return [s.fontWeight,s.textDecorationLine,s.color,s.backgroundColor]}),
      ["400","none","rgb(224, 91, 98)","rgb(16, 21, 29)"]);
    assert.deepEqual((await rows.allTextContents()).map(x=>x.trimEnd()),["ABCDEFGH","abcdefgh","12345678","KEEP","","","",""]);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_DEC_ATTRIBUTE_AREAS_RENDER_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
