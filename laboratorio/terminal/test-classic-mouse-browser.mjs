import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const env={...process.env,TERM:"screen",LC_ALL:"C",LINES:"24",COLUMNS:"80"};
const setup=execFileSync("python3",["-c",`
import curses
w=curses.initscr()
w.keypad(True)
curses.mouseinterval(0)
curses.mousemask(curses.BUTTON1_PRESSED|curses.BUTTON1_RELEASED)
w.refresh()
`],{env,timeout:3000});
assert.deepEqual(execFileSync("tput",["-T","screen","kmous"]),Buffer.from("\x1b[M"));
assert(setup.includes(Buffer.from("\x1b[?1000h"))&&!setup.includes(Buffer.from("1006")));
const types=new Map([["fixture.html","text/html"],["terminal.css","text/css"],
  ...["view","model","wire","sixel","iterm-image","kitty-image","iterm-multipart","kitty-multipart","image-geometry"].map(x=>[x+".mjs","text/javascript"])]);
const server=http.createServer(async(req,res)=>{
  const name=req.url.slice(1);
  if(req.method!=="GET"||!types.has(name)){res.writeHead(404).end();return;}
  res.writeHead(200,{"Content-Type":types.get(name),"Cache-Control":"no-store"});
  res.end(await readFile(new URL(name,root)));
});
await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
const url="http://127.0.0.1:"+server.address().port;
let browser;
try{
  browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const expected=(b,col=5,row=4)=>Buffer.from([27,91,77,b+32,col+32,row+32]);
  for(const touch of [false,true]){
    const page=await browser.newPage({viewport:{width:touch?420:900,height:720},isMobile:touch,hasTouch:touch});
    const outside=[],errors=[];page.on("pageerror",e=>errors.push(e.message));
    await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(url+"/")?r.continue():(outside.push(r.request().url()),r.abort()));
    await page.goto(url+"/fixture.html");
    await page.getByText("Vista de terminal ANSI").waitFor();
    const receipt=page.locator("#receipt");
    const mark=()=>receipt.evaluate(e=>e.textContent="quiet");
    const status=()=>receipt.innerText();
    const bytes=async()=>{const s=await status();assert.match(s,/^bytes: /,"classic mode must deliver input");return Buffer.from(s.slice(7).replaceAll(" ",""),"hex");};
    const output=b=>page.evaluate(v=>window.apkcTerminalFixture.output(Uint8Array.from(v)),[...Buffer.from(b)]);
    const hit=()=>page.locator(".apkc-terminal-grid").evaluate(el=>{
      const r=el.getBoundingClientRect(),c=el.parentElement.querySelector(".apkc-terminal-cell-probe").getBoundingClientRect();
      return [r.left+c.width*4.5,r.top+c.height*3.5];
    });
    const tap=async()=>{const p=await hit();return touch?page.touchscreen.tap(...p):page.mouse.click(...p);};
    await mark();await tap();assert.equal(await status(),"quiet","no unsolicited mouse report");
    await output(setup);await mark();
    const point=await hit();
    let captured;
    if(touch){
      await tap();captured=await bytes();
      assert.deepEqual(captured,Buffer.concat([expected(0),expected(3)]));
    }else{
      await page.mouse.move(...point);await page.mouse.down();
      const down=await bytes();assert.deepEqual(down,expected(0));await mark();
      await page.mouse.up();const up=await bytes();assert.deepEqual(up,expected(3));
      captured=Buffer.concat([down,up]);
    }
    // Parse the browser's actual bytes with real ncurses screen terminfo.
    execFileSync("python3",["-c",`
import curses
w=curses.initscr()
w.keypad(True)
curses.mouseinterval(0)
curses.mousemask(curses.BUTTON1_PRESSED|curses.BUTTON1_RELEASED)
events=[]
for _ in range(2):
    w.getch()
    _,x,y,z,flags=curses.getmouse()
    assert (x,y,z)==(4,3,0)
    events.append(flags)
assert sorted(events)==sorted([curses.BUTTON1_PRESSED,curses.BUTTON1_RELEASED])
`],{input:captured,env,timeout:3000});
    if(!touch){
      for(const [dy,b,number] of [[-120,64,4],[120,65,5]]){
        await mark();await page.mouse.wheel(0,dy);
        await receipt.filter({hasText:"bytes:"}).waitFor();
        const wheel=await bytes();assert.deepEqual(wheel,expected(b));
        execFileSync("python3",["-c",`
import curses,sys
w=curses.initscr()
w.keypad(True)
curses.mousemask(curses.ALL_MOUSE_EVENTS)
assert w.getch()==curses.KEY_MOUSE
assert curses.getmouse()[1:]==(4,3,0,getattr(curses,"BUTTON"+sys.argv[1]+"_PRESSED"))
`,String(number)],{input:wheel,env,timeout:3000});
      }
      await page.keyboard.down("Shift");await mark();await tap();assert.equal(await status(),"quiet");await page.keyboard.up("Shift");
      await page.mouse.down();assert.deepEqual(await bytes(),expected(0));
      await output("\x1b[?1006h");await mark();await page.mouse.up();
      assert.equal(await status(),"quiet","stale release cannot use changed encoding");
    }else{
      await mark();
      const cdp=await page.context().newCDPSession(page);
      await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x:point[0],y:point[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:point[0]+35,y:point[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
      assert.equal(await status(),"quiet","panning stays local");await cdp.detach();
    }
    await output("\x1b[?1000;1006h");await mark();await tap();
    const sgrRelease=Buffer.from("\x1b[<0;5;4m");
    assert.deepEqual(await bytes(),touch?Buffer.concat([Buffer.from("\x1b[<0;5;4M"),sgrRelease]):sgrRelease);
    for(const unsupported of [1005,1015,1016]){
      await output("\x1b[?"+unsupported+"h");await mark();await tap();assert.equal(await status(),"quiet","unsupported encoding must not fall back to classic");
      await output("\x1b[?"+unsupported+"l");await mark();await tap();
      assert.deepEqual(await bytes(),touch?Buffer.concat([expected(0),expected(3)]):expected(3));
    }
    await output("\x1b[?1000l");await mark();await tap();assert.equal(await status(),"quiet","disabled modes leave pointer local");
    assert.deepEqual([outside,errors],[[],[]]);
    console.log("APKC_CHROMIUM_CLASSIC_MOUSE_REAL_NCURSES_SCREEN_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
