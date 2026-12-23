import assert from "node:assert/strict";
import http from "node:http";
import {execFileSync} from "node:child_process";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
import {fileURLToPath} from "node:url";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url),oracle=fileURLToPath(new URL("test-utf8-mouse-oracle.py",root));
const decode=(data,want)=>execFileSync(process.env.APKC_MOUSE_ORACLE_PYTHON||"python3",[oracle,JSON.stringify(want)],{input:data,timeout:5000});
const cap=execFileSync("tput",["-T","xterm-256color","XM","1"]).toString();
assert.equal(cap,"\x1b[?1006;1000h");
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
const utf8=(b,col=230,row=4)=>Buffer.from("\x1b[M"+String.fromCodePoint(b+32,col+32,row+32),"utf8");
const reply=(data)=>Buffer.from(data.slice(7).replaceAll(" ",""),"hex");
try{
  browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  for(const touch of [false,true]){
    const page=await browser.newPage({viewport:{width:touch?Number(process.env.APKC_MOUSE_TOUCH_WIDTH||420):900,height:720},isMobile:touch,hasTouch:touch,deviceScaleFactor:touch?Number(process.env.APKC_MOUSE_TOUCH_DPR||1):1});
    const outside=[],errors=[];page.on("pageerror",e=>errors.push(e.message));
    await page.route("**/*",r=>r.request().method()==="GET"&&r.request().url().startsWith(url+"/")?r.continue():(outside.push(r.request().url()),r.abort()));
    await page.goto(url+"/fixture.html");
    await page.getByText("Vista de terminal ANSI").waitFor();
    const receipt=page.locator("#receipt"),region=page.getByRole("region",{name:"Terminal Java"});
    const mark=()=>receipt.evaluate(e=>e.textContent="quiet");
    const status=()=>receipt.innerText();
    const bytes=async()=>{const s=await status();assert.match(s,/^bytes: /,"UTF-8 mouse mode must deliver input");return reply(s);};
    const output=s=>page.evaluate(v=>window.apkcTerminalFixture.output(Uint8Array.from(v)),[...Buffer.from(s)]);
    await page.evaluate(()=>window.apkcTerminalFixture.resize(240,24));
    await page.waitForFunction(()=>document.querySelector(".apkc-terminal-row").textContent.length===240);
    const grid=page.locator(".apkc-terminal-grid");
    // A CDP touch pan can keep scrolling on the compositor after touchEnd.
    // Reposition only after the old viewport is settled, then wait for the
    // actual right-edge geometry to stop moving before sampling any tap.
    await grid.evaluate(el=>{
      const screen=el.closest(".apkc-terminal"),probe=screen.querySelector(".apkc-terminal-cell-probe");
      const geometry=()=>{
        const r=el.getBoundingClientRect(),c=probe.getBoundingClientRect();
        return {left:r.left,top:r.top,cellWidth:c.width,cellHeight:c.height,scrollLeft:screen.scrollLeft,max:screen.scrollWidth-screen.clientWidth};
      };
      let scrollSerial=0;
      screen.addEventListener("scroll",()=>{scrollSerial++;},{passive:true});
      const settle=async()=>{
        const started=performance.now();
        let last=geometry(),serial=scrollSerial,quietSince=started,frames=0;
        while(performance.now()-started<3000){
          await new Promise(resolve=>requestAnimationFrame(resolve));
          const now=performance.now(),next=geometry();
          if(serial!==scrollSerial||Object.keys(next).some(k=>Math.abs(next[k]-last[k])>.125)){
            quietSince=now;frames=0;
          }else frames++;
          last=next;serial=scrollSerial;
          if(frames>=3&&now-quietSince>=120)return next;
        }
        throw new Error("terminal viewport did not settle: "+JSON.stringify(last));
      };
      const hits=[];
      for(const type of ["pointerdown","pointerup","pointercancel"])el.addEventListener(type,event=>{
        if(!event.isTrusted)return;
        const g=geometry();
        hits.push({type,clientX:event.clientX,clientY:event.clientY,...g,
          col:1+Math.floor((event.clientX-g.left)/g.cellWidth),
          row:1+Math.floor((event.clientY-g.top)/g.cellHeight)});
      },true);
      window.utf8MouseFixture={geometry,settle,hits,positionRight:async()=>{
        await settle();
        screen.scrollLeft=screen.scrollWidth;
        const g=await settle();
        if(Math.abs(g.scrollLeft-g.max)>1)throw new Error("terminal did not reach its right edge: "+JSON.stringify(g));
      }};
    });
    const positionRight=()=>page.evaluate(()=>utf8MouseFixture.positionRight());
    await positionRight();
    const hit=async(col=230,recordTap=false)=>grid.evaluate(async(el,{col,recordTap})=>{
      const fixture=window.utf8MouseFixture,g=await fixture.settle();
      const point=[g.left+g.cellWidth*(col-.5),g.top+g.cellHeight*3.5];
      if(!document.elementFromPoint(...point)?.closest(".apkc-terminal-grid"))
        throw new Error("grid target is not visible: "+JSON.stringify({col,point,g}));
      if(recordTap)fixture.hits.length=0;
      return point;
    },{col,recordTap});
    const tap=async(col=230)=>{
      const point=await hit(col,true);
      if(touch)await page.touchscreen.tap(...point);else await page.mouse.click(...point);
      const events=await page.evaluate(()=>utf8MouseFixture.hits.slice());
      // Verify the physical point in the trusted event-time geometry,
      // independently of the emitted bytes; a moved viewport is test
      // failure, never permission to change the expected column.
      assert.deepEqual(events.map(e=>[e.type,e.col,e.row]),[["pointerdown",col,4],["pointerup",col,4]],
        "trusted tap missed target cell: "+JSON.stringify({point,events}));
    };
    // Classic coordinates above 223 cannot be encoded. They stay local.
    await output("\x1b[?1000h");await mark();await tap();assert.equal(await status(),"quiet");
    await output("\x1b[?1005h");await mark();
    const point=await hit();
    let pair;
    if(touch){
      await tap();pair=await bytes();
      assert.deepEqual(pair,Buffer.concat([utf8(0),utf8(3)]));
    }else{
      await page.mouse.move(...point);await page.mouse.down();
      const down=await bytes();assert.deepEqual(down,utf8(0));await mark();await page.mouse.up();
      const up=await bytes();assert.deepEqual(up,utf8(3));pair=Buffer.concat([down,up]);
    }
    decode(pair,[[229,3,"MOUSE_DOWN","LEFT"],[229,3,"MOUSE_UP","UNKNOWN"]]);
    if(!touch){
      // Motion events under 1002 and 1003 keep the same UTF-8 encoding.
      await output("\x1b[?1002h");await mark();await page.mouse.down();const down=await bytes();
      const next=await hit(231);await mark();await page.mouse.move(...next);
      const drag=await bytes();assert.deepEqual(drag,utf8(32,231));
      await mark();await page.mouse.up();const up=await bytes();assert.deepEqual(up,utf8(3,231));
      decode(Buffer.concat([down,drag,up]),[[229,3,"MOUSE_DOWN","LEFT"],[230,3,"MOUSE_MOVE","LEFT"],[230,3,"MOUSE_UP","UNKNOWN"]]);
      await output("\x1b[?1003h");await region.focus();await mark();await page.mouse.move(...point);
      const hover=await bytes();assert.deepEqual(hover,utf8(35));decode(hover,[[229,3,"MOUSE_MOVE","NONE"]]);
      await mark();await page.mouse.wheel(0,-120);await receipt.filter({hasText:"bytes:"}).waitFor();
      const wheel=await bytes();assert.deepEqual(wheel,utf8(64));decode(wheel,[[229,3,"SCROLL_UP","NONE"]]);
      await page.mouse.down();await output("\x1b[?1006h");await mark();await page.mouse.up();assert.equal(await status(),"quiet");
    }else{
      await output("\x1b[?1003h");await mark();
      const cdp=await page.context().newCDPSession(page);
      await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x:point[0],y:point[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:point[0]+30,y:point[1]}]});
      await cdp.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
      assert.equal(await status(),"quiet","touch pan remains local");await cdp.detach();
      // Exercise a moving viewport deterministically even when the physical
      // pan has already settled: a stale point measured before this 9-cell
      // smooth scroll would actually hit column 221, not column 230.
      await region.evaluate(async screen=>{
        const fixture=window.utf8MouseFixture;
        screen.scrollTo({left:Math.max(0,screen.scrollLeft-9*fixture.geometry().cellWidth),behavior:"smooth"});
        await fixture.positionRight();
      });
    }
    // Actual xterm terminfo negotiates SGR normally; 1006 supersedes 1005.
    await output(cap);await mark();await tap();
    const sgrUp=Buffer.from("\x1b[<0;230;4m");
    assert.deepEqual(await bytes(),touch?Buffer.concat([Buffer.from("\x1b[<0;230;4M"),sgrUp]):sgrUp);
    if(!touch){
      await output("\x1b[?1002h");await page.mouse.move(...await hit());await mark();await page.mouse.down();
      const down=await bytes();assert.deepEqual(down,Buffer.from("\x1b[<0;230;4M"));
      await mark();await page.mouse.move(...await hit(231));
      const drag=await bytes();assert.deepEqual(drag,Buffer.from("\x1b[<32;231;4M"));
      await mark();await page.mouse.up();const up=await bytes();assert.deepEqual(up,Buffer.from("\x1b[<0;231;4m"));
      decode(Buffer.concat([down,drag,up]),[[229,3,"MOUSE_DOWN","LEFT"],[230,3,"MOUSE_MOVE","LEFT"],[230,3,"MOUSE_UP","LEFT"]]);
      await output("\x1b[?1003h");await region.focus();await mark();await page.mouse.move(...await hit());
      const hover=await bytes();assert.deepEqual(hover,Buffer.from("\x1b[<35;230;4M"));
      decode(hover,[[229,3,"MOUSE_MOVE","NONE"]]);await output("\x1b[?1000h");
    }
    // Unsupported encodings stay silent; resetting inactive UTF-8 must not
    // switch their wire protocol to either classic or SGR.
    for(const unsupported of [1015,1016]){
      await output("\x1b[?"+unsupported+"h\x1b[?1005l");await mark();await tap();
      assert.equal(await status(),"quiet");
      await output("\x1b[?"+unsupported+"l\x1b[?1005h");await mark();await tap();
      assert.deepEqual(await bytes(),touch?Buffer.concat([utf8(0),utf8(3)]):utf8(3));
    }
    await output("\x1b[?1005l");await mark();await tap();assert.equal(await status(),"quiet","disable extended encoding restores classic column limit");
    await output("\x1b[?1000l");await mark();await tap();assert.equal(await status(),"quiet");
    assert.deepEqual([outside,errors],[[],[]]);
    console.log("APKC_UTF8_MOUSE_HIGH_COLUMN_REAL_PROMPT_TOOLKIT_OK touch="+touch);
    await page.close();
  }
}finally{await browser?.close();await new Promise(r=>server.close(r));}
