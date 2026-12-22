import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
const setup={margins:cap("smglr","2","7"),scroll:cap("csr","1","4"),up:cap("indn","1")};
assert.equal(setup.up,"\x1b[1S");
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
      const mount=document.createElement("div");mount.id="cell-placement";document.body.append(mount);
      const term=mountTerminal(mount,{cols:16,rows:8,onInput:()=>true});
      const output=s=>term.output(e.encode(s));
      const g=s=>"\x1b_G"+s+"\x1b\\";
      const button=(id,text,fn)=>{const b=document.createElement("button");b.id=id;b.textContent=text;b.onclick=fn;mount.before(b);};
      output("\x1b[3;4H");
      button("size-image","Imagen en celdas",()=>{
        output(g("a=T,f=24,s=2,v=1,c=3,r=2,m=1;AQID"));
        output(g("m=0;BAUG"));
      });
      button("shift","Desplazar panel",()=>output("\x1b[?69h"+setup.margins+setup.scroll+setup.up));
      button("delete","Borrar esquina",()=>output(g("a=d,d=p,x=6,y=3;")));
      button("clip","Imagen cruza límite",()=>output("\x1b[3;8H"+g("a=T,f=24,s=2,v=1,c=3,r=2;AQIDBAUG")+setup.up));
    },setup);
    const screen=page.locator("#cell-placement"),image=screen.locator(".apkc-terminal-image"),probe=screen.locator(".apkc-terminal-cell-probe"),press=loc=>touch?loc.tap():loc.click();
    await press(page.locator("#size-image"));await image.waitFor();
    const size=await probe.boundingBox(),first=await image.boundingBox();
    assert(size&&first);
    assert(Math.abs(first.width-size.width*3)<0.1&&Math.abs(first.height-size.height*2)<0.1);
    assert.deepEqual(await image.evaluate(c=>Array.from(c.getContext("2d").getImageData(0,0,2,1).data)),[1,2,3,255,4,5,6,255]);
    await press(page.locator("#shift"));
    await page.waitForFunction(({first,h})=>Math.abs(document.querySelector("#cell-placement .apkc-terminal-image")?.getBoundingClientRect().y-(first.y-h))<0.1,{first,h:size.height});
    const shifted=await image.boundingBox();
    assert(Math.abs(shifted.width-first.width)<0.1&&Math.abs(shifted.height-first.height)<0.1);
    await press(page.locator("#delete"));await image.waitFor({state:"detached"});
    await press(page.locator("#clip"));await page.waitForTimeout(150);
    assert.equal(await image.count(),0);
    assert.deepEqual([errors,outside],[[],[]]);
    console.log("APKC_KITTY_CELL_PLACEMENT_NATIVE_SCROLL_DELETE_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
