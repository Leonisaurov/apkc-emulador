import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(name,...args)=>execFileSync("tput",["-T","vt52",name,...args.map(String)]).toString();
const setup={clear:cap("clear"),cup:cap("cup",2,4),acs:cap("smacs"),ascii:cap("rmacs"),
  keypad:cap("smkx"),normal:cap("rmkx"),identify:cap("u9")};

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
      const {mountTerminal}=await import("/view.mjs"),mount=document.createElement("div");
      mount.id="vt52";document.body.append(mount);
      const packets=window.vt52Packets=[],d=new TextDecoder(),e=new TextEncoder();
      const term=mountTerminal(mount,{cols:16,rows:8,directTyping:true,onInput:b=>{packets.push(d.decode(b));return true;}});
      const output=s=>term.output(e.encode(s));
      output("ANSI BEFORE");
      const button=(id,text,fn)=>{const b=document.createElement("button");b.id=id;b.textContent=text;b.onclick=fn;mount.before(b);};
      button("compat","VT52",()=>{
        for(const part of ["\x1b[?2l",setup.clear,setup.cup.slice(0,-1),setup.cup.slice(-1),"VT52",setup.acs,"p",setup.ascii,setup.keypad,setup.identify])output(part);
      });
      button("ansi","ANSI",()=>output(setup.normal+"\x1b<\x1b[1;1H\x1b[32mANSI AFTER\x1b[0m"));
    },setup);
    const screen=page.locator("#vt52 .apkc-terminal"),rows=page.locator("#vt52 .apkc-terminal-row");
    await rows.first().filter({hasText:"ANSI BEFORE"}).waitFor();
    const press=loc=>touch?loc.tap():loc.click();
    await press(page.locator("#compat"));
    await rows.nth(2).filter({hasText:"    VT52─"}).waitFor();
    assert.equal(await rows.nth(2).textContent(),"    VT52─       ");
    assert.equal(await rows.first().textContent(),"                ");
    assert.deepEqual(await page.evaluate(()=>vt52Packets),["\x1b/K"]);
    await screen.scrollIntoViewIfNeeded();
    if(touch)await screen.tap({position:{x:40,y:40}});else await screen.click({position:{x:40,y:40}});
    await page.waitForFunction(()=>document.querySelector("#vt52").contains(document.activeElement));
    await page.keyboard.press("ArrowUp");
    await page.keyboard.press("F1");
    await page.keyboard.press("Backspace");
    await page.keyboard.press("Numpad1");
    await page.keyboard.press("NumpadEnter");
    await page.keyboard.press("Enter");
    assert.deepEqual(await page.evaluate(()=>vt52Packets),["\x1b/K",cap("kcuu1"),cap("kf1"),cap("kbs"),cap("ka1"),"\x1b?M","\r"]);
    await press(page.locator("#ansi"));
    const after=rows.first().locator("span").filter({hasText:"ANSI AFTER"});
    await after.waitFor();
    assert.equal(await after.evaluate(n=>getComputedStyle(n).color),"rgb(124, 203, 126)");
    assert.equal(await rows.nth(2).textContent(),"    VT52─       ","return to ANSI preserves output");
    if(touch)await screen.tap({position:{x:40,y:40}});else await screen.click({position:{x:40,y:40}});
    await page.waitForFunction(()=>document.querySelector("#vt52").contains(document.activeElement));
    await page.keyboard.press("ArrowUp");
    assert.deepEqual(await page.evaluate(()=>vt52Packets),["\x1b/K",cap("kcuu1"),cap("kf1"),cap("kbs"),cap("ka1"),"\x1b?M","\r","\x1b[A"]);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_VT52_NATIVE_TERMINFO_RENDER_KEYBOARD_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
