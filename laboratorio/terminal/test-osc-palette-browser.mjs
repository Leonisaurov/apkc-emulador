import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
const setup={init:cap("initc","42","1000","500","0"),reset:cap("oc")};
assert.equal(setup.init,"\x1b]4;42;rgb:FF/7F/00\x1b\\");assert.equal(setup.reset,"\x1b]104\x07");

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
      const before=document.createElement("div"),other=document.createElement("div");
      before.id="palette-a";other.id="palette-b";document.body.append(before,other);
      const responses=window.paletteResponses=[];
      const a=mountTerminal(before,{cols:32,rows:8,onInput:bytes=>{responses.push(d.decode(bytes));return true;}});
      const b=mountTerminal(other,{cols:32,rows:8});
      const text="\x1b[?25l\x1b[31mBASE\x1b[38;5;42mCUBE\x1b[0;48;5;42mBACK\x1b[0;4;58;5;42mUNDER\x1b[0;38;2;10;20;30mDIRECT\x1b[0m";
      a.output(e.encode(text));b.output(e.encode(text));
      const output=s=>a.output(e.encode(s));
      const button=(id,label,fn)=>{const x=document.createElement("button");x.id=id;x.textContent=label;x.onclick=fn;before.before(x);};
      button("native-init","Cambiar color",()=>{for(const ch of setup.init)output(ch);});
      button("set-base","Cambiar base",()=>output("\x1b]4;1;#002244;1;?\x07"));
      button("query-color","Consultar color",()=>output("\x1b]4;42;?\x07"));
      button("invalid-color","Rechazar color",()=>output("\x1b]4;42;rgb:0/0/0;1;https://outside.invalid/\x07\x1b]104;42;256\x07"));
      button("reset-selected","Restablecer uno",()=>output("\x1b]104;42\x07"));
      button("native-reset","Restablecer todos",()=>output(setup.reset));
    },setup);
    const a=page.locator("#palette-a"),b=page.locator("#palette-b"),press=loc=>touch?loc.tap():loc.click();
    await a.getByText("BASE",{exact:true}).waitFor();await b.getByText("BASE",{exact:true}).waitFor();
    const look=(pane,word,prop="color")=>pane.getByText(word,{exact:true}).evaluate((n,prop)=>getComputedStyle(n)[prop],prop);
    const awaitLook=(id,word,prop,wanted)=>page.waitForFunction(({id,word,prop,wanted})=>{
      const row=document.querySelector("#"+id+" .apkc-terminal-row");
      const n=[...(row?.querySelectorAll("span")||[])].find(n=>n.textContent===word);
      return n&&getComputedStyle(n)[prop]===wanted;
    },{id,word,prop,wanted});
    const body=await page.evaluate(()=>[getComputedStyle(document.body).color,getComputedStyle(document.body).backgroundColor]);
    const oldA=await look(a,"CUBE"),oldB=await look(b,"CUBE"),oldBack=await look(a,"BACK","backgroundColor");
    assert.equal(oldA,oldB);assert.equal(oldBack,oldA);assert.equal(oldA,"rgb(0, 215, 135)");
    assert.equal(await look(a,"DIRECT"),"rgb(10, 20, 30)");
    const texts=await a.locator(".apkc-terminal-row").allTextContents();
    await press(page.locator("#native-init"));
    await awaitLook("palette-a","CUBE","color","rgb(255, 127, 0)");
    assert.equal(await look(a,"BACK","backgroundColor"),"rgb(255, 127, 0)");
    assert.equal(await a.getByText("UNDER",{exact:true}).evaluate(n=>getComputedStyle(n).textDecorationColor),"rgb(255, 127, 0)");
    assert.equal(await look(b,"CUBE"),oldB);
    assert.equal(await look(a,"DIRECT"),"rgb(10, 20, 30)");
    await press(page.locator("#set-base"));await awaitLook("palette-a","BASE","color","rgb(0, 34, 68)");
    assert.equal(await look(b,"BASE"),"rgb(224, 91, 98)");
    await press(page.locator("#query-color"));
    await page.waitForFunction(()=>paletteResponses.length===2);
    assert.deepEqual(await page.evaluate(()=>paletteResponses),["\x1b]4;1;rgb:0000/2222/4444\x07","\x1b]4;42;rgb:ffff/7f7f/0000\x07"]);
    await press(page.locator("#invalid-color"));
    assert.equal(await look(a,"CUBE"),"rgb(255, 127, 0)");
    assert.equal(await look(a,"BASE"),"rgb(0, 34, 68)");
    assert.equal(await page.evaluate(()=>paletteResponses.length),2);
    await press(page.locator("#reset-selected"));await awaitLook("palette-a","CUBE","color",oldA);
    assert.equal(await look(a,"BASE"),"rgb(0, 34, 68)");
    await press(page.locator("#native-reset"));await awaitLook("palette-a","BASE","color","rgb(224, 91, 98)");
    assert.deepEqual(await a.locator(".apkc-terminal-row").allTextContents(),texts);
    assert.deepEqual(await page.evaluate(()=>[getComputedStyle(document.body).color,getComputedStyle(document.body).backgroundColor]),body);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_OSC4_104_NATIVE_PALETTE_REPAINT_ISOLATION_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
