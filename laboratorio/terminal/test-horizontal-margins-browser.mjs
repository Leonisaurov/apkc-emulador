import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const margins=execFileSync("tput",["-T","xterm-256color","smglr","2","7"]).toString(),clear=execFileSync("tput",["-T","xterm-256color","mgc"]).toString();
assert.equal(margins,"\x1b[?69h\x1b[3;8s");assert.equal(clear,"\x1b[?69l");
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
    await page.evaluate(async({margins,clear})=>{
      const {mountTerminal}=await import("/view.mjs"),mount=document.createElement("div");
      mount.id="panes";document.body.append(mount);
      const result=window.marginReplies=[],e=new TextEncoder(),d=new TextDecoder();
      const term=mountTerminal(mount,{cols:12,rows:8,onInput:b=>{result.push(d.decode(b));return true;}});
      const output=s=>term.output(e.encode(s));
      output(Array.from({length:8},(_,i)=>"\x1b["+(i+1)+";1H"+String.fromCharCode(65+i)+"|"+String(i+1).repeat(6)+"|END").join(""));
      const button=(id,text,fn)=>{const b=document.createElement("button");b.id=id;b.textContent=text;b.onclick=fn;mount.before(b);};
      button("set-margins","Dividir región",()=>{
        for(const fragment of [margins.slice(0,-1),margins.slice(-1)+"\x1b[2;5r\x1b[?6h\x1b[4;6H","ZX"])output(fragment);
      });
      button("edit-margins","Editar región",()=>output("\x1b[1;1Habcdef\x1b[1;3H\x1b[2@"));
      button("report-margins","Consultar región",()=>output("\x1b[?69$p\x1bP$qs\x1b\\\x1b[6n"));
      button("reset-margins","Cerrar región",()=>output(clear+"\x1b[?6l\x1b[1;1H\x1b[?69$p\x1bP$qs\x1b\\"));
    },{margins,clear});
    const rows=page.locator("#panes .apkc-terminal-row");
    await rows.first().filter({hasText:"A|111111|END"}).waitFor();
    const press=loc=>touch?loc.tap():loc.click();
    const initial=await rows.allTextContents();
    assert.equal(initial.length,8);
    await press(page.locator("#set-margins"));
    await rows.nth(4).filter({hasText:"E|X     |END"}).waitFor();
    const scrolled=await rows.allTextContents();
    assert.deepEqual(scrolled,["A|111111|END    ","B|333333|END    ","C|444444|END    ","D|55555Z|END    ","E|X     |END    ","F|666666|END    ","G|777777|END    ","H|888888|END    "]);
    assert.deepEqual(scrolled.map(r=>r.slice(0,2)+r.slice(8)),initial.map(r=>r.slice(0,2)+r.slice(8)));
    await press(page.locator("#edit-margins"));
    await rows.nth(1).filter({hasText:"B|ab  cd|END"}).waitFor();
    assert.equal(await rows.nth(1).textContent(),"B|ab  cd|END    ");
    await press(page.locator("#report-margins"));
    await page.waitForFunction(()=>marginReplies.length===1);
    assert.deepEqual(await page.evaluate(()=>marginReplies),["\x1b[?69;1$y\x1bP1$r3;8s\x1b\\\x1b[1;3R"]);
    await press(page.locator("#reset-margins"));
    await page.waitForFunction(()=>marginReplies.length===2);
    assert.deepEqual(await page.evaluate(()=>marginReplies),["\x1b[?69;1$y\x1bP1$r3;8s\x1b\\\x1b[1;3R","\x1b[?69;2$y\x1bP1$r1;16s\x1b\\"]);
    assert.deepEqual((await rows.allTextContents()).map(r=>r.slice(0,2)+r.slice(8)),initial.map(r=>r.slice(0,2)+r.slice(8)));
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_HORIZONTAL_MARGINS_SPLIT_PANES_RENDER_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
