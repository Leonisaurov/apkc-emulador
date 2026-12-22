import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
const setup={op:cap("op"),reset:cap("oc")};
assert.equal(setup.op,"\x1b[39;49m");assert.equal(setup.reset,"\x1b]104\x07");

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
      const a=document.createElement("div"),b=document.createElement("div");
      a.id="defaults-a";b.id="defaults-b";document.body.append(a,b);
      const responses=window.defaultResponses=[];
      const pane=mountTerminal(a,{cols:48,rows:8,onInput:bytes=>{responses.push(d.decode(bytes));return true;}});
      const other=mountTerminal(b,{cols:48,rows:8});
      const text="\x1b[?25lPLAIN\x1b[31mINDEX\x1b[38;2;10;20;30mDIRECT\x1b[0;48;5;42mBACK\x1b[0;7mINV\x1b[0;4mUNDER\x1b[0m";
      pane.output(e.encode(text));other.output(e.encode(text));
      const output=s=>pane.output(e.encode(s));
      const button=(id,label,fn)=>{const x=document.createElement("button");x.id=id;x.textContent=label;x.onclick=fn;a.before(x);};
      button("set-defaults","Cambiar ambos colores",()=>{
        for(const part of ["\x1b]10;rgb:2/4/","6;#1122","33\x1b\\"])output(part);
      });
      button("query-defaults","Consultar colores",()=>output("\x1b]10;?;?\x07"));
      button("cursor-defaults","Mostrar cursor",()=>output("\x1b[?25h\x1b[2 q\x1b[2;1H"));
      button("bad-defaults","Consulta inválida",()=>output("\x1b]10;#000000;bad\x07\x1b]11;?;?;?\x07\x1b]13;#ffffff\x07\x1b]110;5\x07"));
      button("reverse-defaults","Vídeo inverso",()=>output("\x1b[?5h\x1b]10;?;?\x07"));
      button("mutate-reverse","Cambiar fondo invertido",()=>output("\x1b]10;#345678\x07"));
      button("restore-reverse","Salir de vídeo inverso",()=>output("\x1b[?5l"));
      button("reset-fg","Restaurar texto",()=>output("\x1b]110\x07"));
      button("reset-bg","Restaurar fondo",()=>output("\x1b]111\x1b\\"));
      button("native-reset","Restablecer índices/SGR",()=>output(setup.reset+setup.op));
    },setup);
    const a=page.locator("#defaults-a"),b=page.locator("#defaults-b");
    const press=loc=>touch?loc.tap():loc.click();
    const look=(pane,word,prop="color")=>pane.getByText(word,{exact:true}).evaluate((n,prop)=>getComputedStyle(n)[prop],prop);
    const awaitLook=(id,word,prop,wanted)=>page.waitForFunction(({id,word,prop,wanted})=>{
      const row=document.querySelector("#"+id+" .apkc-terminal-row");
      const n=[...(row?.querySelectorAll("span")||[])].find(n=>n.textContent===word);
      return n&&getComputedStyle(n)[prop]===wanted;
    },{id,word,prop,wanted});
    const backdrop=pane=>pane.locator(".apkc-terminal").evaluate(n=>[getComputedStyle(n).color,getComputedStyle(n).backgroundColor]);
    await a.getByText("PLAIN",{exact:true}).waitFor();await b.getByText("PLAIN",{exact:true}).waitFor();
    const original=["rgb(228, 233, 240)","rgb(16, 21, 29)"];
    assert.deepEqual(await backdrop(a),original);assert.deepEqual(await backdrop(b),original);
    const body=await page.evaluate(()=>[getComputedStyle(document.body).color,getComputedStyle(document.body).backgroundColor]);
    const text=await a.locator(".apkc-terminal-row").allTextContents(),index=await look(a,"INDEX"),back=await look(a,"BACK","backgroundColor");
    assert.equal(index,"rgb(224, 91, 98)");assert.equal(back,"rgb(0, 215, 135)");
    await press(page.locator("#set-defaults"));await awaitLook("defaults-a","PLAIN","color","rgb(34, 68, 102)");
    assert.deepEqual(await backdrop(a),["rgb(34, 68, 102)","rgb(17, 34, 51)"]);
    assert.equal(await look(a,"PLAIN","backgroundColor"),"rgb(17, 34, 51)");
    assert.equal(await look(a,"INDEX"),index);assert.equal(await look(a,"INDEX","backgroundColor"),"rgb(17, 34, 51)");
    assert.equal(await look(a,"DIRECT"),"rgb(10, 20, 30)");
    assert.equal(await look(a,"BACK","backgroundColor"),back);assert.equal(await look(a,"BACK"),"rgb(34, 68, 102)");
    assert.equal(await look(a,"INV"),"rgb(17, 34, 51)");assert.equal(await look(a,"INV","backgroundColor"),"rgb(34, 68, 102)");
    assert.equal(await look(a,"UNDER"),"rgb(34, 68, 102)");
    await press(page.locator("#cursor-defaults"));
    const cursor=a.locator(".apkc-terminal-cursor");
    await cursor.waitFor();
    const cursorColors=()=>cursor.evaluate(n=>[getComputedStyle(n).color,getComputedStyle(n).backgroundColor]);
    assert.deepEqual(await cursorColors(),["rgb(17, 34, 51)","rgb(34, 68, 102)"]);
    assert.deepEqual(await backdrop(b),original);
    await press(page.locator("#query-defaults"));await page.waitForFunction(()=>defaultResponses.length===1);
    const first="\x1b]10;rgb:2222/4444/6666\x07\x1b]11;rgb:1111/2222/3333\x07";
    assert.deepEqual(await page.evaluate(()=>defaultResponses),[first]);
    await press(page.locator("#bad-defaults"));assert.deepEqual(await page.evaluate(()=>defaultResponses),[first]);
    assert.deepEqual(await backdrop(a),["rgb(34, 68, 102)","rgb(17, 34, 51)"]);
    await press(page.locator("#native-reset"));assert.deepEqual(await backdrop(a),["rgb(34, 68, 102)","rgb(17, 34, 51)"]);
    await press(page.locator("#reverse-defaults"));await awaitLook("defaults-a","PLAIN","color","rgb(17, 34, 51)");
    const second="\x1b]10;rgb:1111/2222/3333\x07\x1b]11;rgb:2222/4444/6666\x07";
    assert.deepEqual(await page.evaluate(()=>defaultResponses),[first,second]);
    await press(page.locator("#mutate-reverse"));await awaitLook("defaults-a","PLAIN","color","rgb(52, 86, 120)");
    await press(page.locator("#restore-reverse"));await awaitLook("defaults-a","PLAIN","backgroundColor","rgb(52, 86, 120)");
    assert.deepEqual(await backdrop(a),["rgb(34, 68, 102)","rgb(52, 86, 120)"]);
    await press(page.locator("#reset-fg"));await awaitLook("defaults-a","PLAIN","color",original[0]);
    assert.deepEqual(await backdrop(a),[original[0],"rgb(52, 86, 120)"]);
    await press(page.locator("#reset-bg"));await awaitLook("defaults-a","PLAIN","backgroundColor",original[1]);
    assert.deepEqual(await backdrop(a),original);assert.deepEqual(await backdrop(b),original);
    assert.deepEqual(await cursorColors(),[original[1],original[0]]);
    assert.deepEqual(await a.locator(".apkc-terminal-row").allTextContents(),text);
    assert.deepEqual(await page.evaluate(()=>[getComputedStyle(document.body).color,getComputedStyle(document.body).backgroundColor]),body);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_TERMINAL_OSC_DEFAULT_COLORS_REPAINT_REVERSE_ISOLATION_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
