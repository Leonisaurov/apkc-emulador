import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const env={...process.env,TERM:"screen",LC_ALL:"C",LINES:"24",COLUMNS:"80"};
const flash=execFileSync("tput",["-T","screen","flash"]);
assert.deepEqual(flash,Buffer.from("\x1bg"));
const actual=execFileSync("python3",["-c",`
import curses, sys, os
w=curses.initscr()
w.refresh()
curses.flash()
sys.stdout.flush()
os._exit(0)
`],{env,timeout:3000});
assert.deepEqual(actual.subarray(-flash.length),flash,"native ncurses screen emits the exact visual-bell control");
const types=new Map([["fixture.html","text/html"],["terminal.css","text/css"],
  ...["view","model","wire","sixel","iterm-image","kitty-image","iterm-multipart","kitty-multipart","image-geometry"].map(x=>[x+".mjs","text/javascript"])]);
const server=http.createServer(async(req,res)=>{
  const name=req.url.slice(1);
  if(req.method!=="GET"||!types.has(name)){res.writeHead(404).end();return;}
  res.writeHead(200,{"Content-Type":types.get(name),"Cache-Control":"no-store"});
  res.end(await readFile(new URL(name,root)));
});
await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
const origin="http://127.0.0.1:"+server.address().port;
let browser;
try{
  browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  for(const touch of [false,true]){
    const page=await browser.newPage({viewport:{width:touch?390:900,height:720},isMobile:touch,hasTouch:touch,reducedMotion:"reduce"});
    const external=[],errors=[];page.on("pageerror",e=>errors.push(e.message));
    await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(origin+"/")?r.continue():(external.push(r.request().url()),r.abort()));
    await page.goto(origin+"/fixture.html");
    await page.locator(".apkc-terminal-row").first().filter({hasText:"Vista de terminal ANSI"}).waitFor();
    await page.evaluate(async setup=>{
      const {mountTerminal}=await import("/view.mjs"),host=document.createElement("div");
      host.id="screen-flash";document.body.append(host);
      const replies=[];
      const term=mountTerminal(host,{cols:16,rows:8,onInput:b=>{replies.push(Array.from(b));return true;}});
      const out=s=>term.output(typeof s==="string"?new TextEncoder().encode(s):Uint8Array.from(s));
      out(setup);out("\x1b[1;1H\x1b[31;44mKEEP\x1b[?5h");
      window.flashProbe={host,term,replies,out};
    },[...actual.subarray(0,-flash.length)]);
    const region=page.locator("#screen-flash"),notice=region.locator(".apkc-terminal-bell");
    const firstRow=region.locator(".apkc-terminal-row").first();
    await firstRow.filter({hasText:"KEEP"}).waitFor();
    const snapshot=()=>firstRow.evaluate(row=>({text:row.textContent,html:row.innerHTML}));
    const emit=bytes=>page.evaluate(v=>flashProbe.out(v),[...Buffer.from(bytes)]);
    // ESC g inside a string, an intermediate ESC or the VT52 dialect is inert.
    for(const s of ["\x1b]0;\x1bg\x07","\x1bP\x1bg\x1b\\","\x1b g","\x1b[?2l\x1bg\x1b<"]){
      await emit(s);assert(await notice.isHidden(),"non-ANSI Screen control must not alert");
    }
    // VT52 changes representation independently; restore a fresh, known state.
    await emit("\x1bc\x1b[1;1H\x1b[31;44mKEEP\x1b[?5h");
    await firstRow.filter({hasText:"KEEP"}).waitFor();
    const state=await snapshot();
    await emit("\x1b[6n\x1b[?5$p");
    await emit(flash.subarray(0,1));assert(await notice.isHidden(),"split ESC prefix cannot alert");
    await emit(flash.subarray(1));
    assert.equal(await notice.isVisible(),true,"native Screen visual bell must notify");
    assert.equal(await notice.getAttribute("aria-hidden"),"true");
    assert.equal(await notice.evaluate(e=>getComputedStyle(e).animationName),"none");
    await emit("\x1b[6n\x1b[?5$p");
    const replies=await page.evaluate(()=>flashProbe.replies.map(b=>new TextDecoder().decode(Uint8Array.from(b))));
    assert.deepEqual(replies,["\x1b[1;5R\x1b[?5;1$y","\x1b[1;5R\x1b[?5;1$y"],"visual alert does not change cursor or color mode");
    assert.deepEqual(await snapshot(),state,"visual alert must leave text and rendition alone");
    // Repeated output shares and cannot extend the existing local bell timer.
    await page.evaluate(bytes=>flashProbe.out(Array.from({length:200},()=>bytes).flat()),[...flash]);
    await notice.waitFor({state:"hidden",timeout:2200});
    await emit(flash);assert(await notice.isHidden(),"rate limit also covers Screen flash");
    const lifecycle=await page.evaluate(async bytes=>{
      const {mountTerminal}=await import("/view.mjs"),h=document.createElement("div");document.body.append(h);
      const t=mountTerminal(h),n=h.querySelector(".apkc-terminal-bell"),pulse=()=>t.output(Uint8Array.from(bytes));
      t.suspend();pulse();t.resume();const suppressed=n.hidden;
      pulse();const live=!n.hidden;
      t.finish();pulse();const finished=n.hidden;
      t.destroy();const removed=!h.querySelector(".apkc-terminal-bell");h.remove();
      return [suppressed,live,finished,removed];
    },[...flash]);
    assert.deepEqual(lifecycle,[true,true,true,true]);
    assert.deepEqual([external,errors],[[],[]]);
    console.log("APKC_CHROMIUM_REAL_NCURSES_SCREEN_FLASH_LOCAL_NOTICE_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
