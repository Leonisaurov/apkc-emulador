import assert from "node:assert/strict";
import http from "node:http";
import {readFile} from "node:fs/promises";
import {createRequire} from "node:module";
const {chromium}=createRequire(import.meta.url)("playwright");
const root=new URL("./",import.meta.url);
const types={"/fixture.html":"text/html","/terminal.css":"text/css","/view.mjs":"text/javascript","/model.mjs":"text/javascript","/wire.mjs":"text/javascript"};
const server=http.createServer(async(req,res)=>{
  if(req.method!=="GET"||!Object.hasOwn(types,req.url)){res.writeHead(404).end();return;}
  const payload=await readFile(new URL(req.url.slice(1),root));
  res.writeHead(200,{"Content-Type":types[req.url],"Cache-Control":"no-store","X-Content-Type-Options":"nosniff"});
  res.end(payload);
});
await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
const url="http://127.0.0.1:"+server.address().port;
let browser;
try{
  browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:420,height:720},isMobile:true,hasTouch:true});
  const errors=[], blocked=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>blocked.push(w.url()));
  await page.route("**/*",route=>{
    const q=route.request();
    if(q.url().startsWith(url+"/")&&q.method()==="GET"&&!q.postData())return route.continue();
    blocked.push(q.url());return route.abort();
  });
  await page.goto(url+"/fixture.html");
  const surface=page.getByRole("region",{name:"Terminal Java"});
  await surface.getByText("Vista de terminal ANSI").waitFor();
  assert.equal(await surface.getByText("Vista de terminal ANSI").evaluate(n=>getComputedStyle(n).color),"rgb(124, 203, 126)");
  assert.equal(await surface.locator(".apkc-terminal-cursor").count(),1);
  await surface.focus();
  await page.keyboard.press("ArrowLeft");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 1b 5b 44");
  await page.keyboard.press("Control+c");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 03");
  await page.keyboard.press("Shift+Escape");
  assert.equal(await surface.evaluate(n=>n===document.activeElement),false);
  await page.keyboard.press("ArrowRight");
  assert.equal(await page.locator("#receipt").innerText(),"bytes: 03");

  await page.locator("#resize").click();
  assert.equal(await page.locator("#receipt").innerText(),"tamaño: 100×32");
  await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row").length===32);

  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1b[?1049h\x1b[?25l"));
    term.output(e.encode("\x1b]8;;https://outside.invalid/stolen\x1b\\<img src=x onerror=alert(1)>"));
  });
  await surface.getByText("<img src=x onerror=alert(1)>").waitFor();
  assert.equal(await surface.locator("script,img,a").count(),0);
  assert.equal(await surface.locator(".apkc-terminal-cursor").count(),0);
  assert.equal(await surface.getByText("Vista de terminal ANSI").count(),0);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?1049l\x1b[?25h")));
  await surface.getByText("Vista de terminal ANSI").waitFor();
  assert.equal(await surface.getByText("<img src=x onerror=alert(1)>").count(),0);
  // Real renderer on a touch viewport. The authored terminal stream scrolls
  // only the data region; the fixed TUI header and footer remain visible.
  await page.evaluate(()=>{
    window.apkcTerminalFixture.output(new TextEncoder().encode(
      "\x1b[2J\x1b[1;1HFIXED TOP\x1b[2;1HALPHA\x1b[3;1HBETA"+
      "\x1b[4;1HGAMMA\x1b[5;1HFIXED BOTTOM\x1b[2;4r\x1b[4;1H\n"
    ));
  });
  const visibleRows=surface.locator(".apkc-terminal-row");
  await visibleRows.nth(1).getByText("BETA").waitFor();
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,5).map(r=>r.trim()),
    ["FIXED TOP","BETA","GAMMA","","FIXED BOTTOM"]);
  await page.evaluate(()=>{
    const rows=document.querySelectorAll(".apkc-terminal-row");
    window.apkcRowsBeforeEdit=[rows[0],rows[1],rows[4]];
  });
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1b[2;1Habcdefgh\x1b[2;3H\x1b[2@\x1b[1P\x1b[2;5H\x1b[2X"
  )));
  await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row")[1]?.textContent.trim()==="ab c  fgh");
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,5).map(r=>r.trim()),
    ["FIXED TOP","ab c  fgh","GAMMA","","FIXED BOTTOM"]);
  assert.deepEqual(await page.evaluate(()=>{
    const rows=document.querySelectorAll(".apkc-terminal-row");
    return [0,1,4].map((row,i)=>rows[row]===window.apkcRowsBeforeEdit[i]);
  }),[true,false,true]);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1b[?25l\x1b[44m\x1b[4;1H\n\x1b[0m"
  )));
  await visibleRows.nth(1).getByText("GAMMA").waitFor();
  const painted=await visibleRows.nth(3).locator("span").evaluateAll(
    nodes=>nodes.map(n=>[n.textContent.length,getComputedStyle(n).backgroundColor]));
  assert.deepEqual(painted,[[100,"rgb(106, 155, 224)"]],"the replacement row stays blue after SGR reset");
  assert.equal(await visibleRows.nth(4).locator("span").first().evaluate(n=>getComputedStyle(n).backgroundColor),"rgb(16, 21, 29)");
  await page.evaluate(()=>{
    window.apkcTerminalFixture.resize(20,8);
    window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?25l"));
  });
  await page.waitForFunction(()=>document.querySelectorAll(".apkc-terminal-row").length===8&&
    !document.querySelector(".apkc-terminal-cursor"));
  assert.equal((await visibleRows.nth(0).textContent()).length,20);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode(
    "\x1bc\x1b[?7l"+ "x".repeat(20)+"YZ"
  )));
  await page.waitForFunction(()=>document.querySelector(".apkc-terminal-row")?.textContent.startsWith("xxxxx"));
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,2),["x".repeat(19)+"Z"," ".repeat(20)]);
  await page.evaluate(()=>window.apkcTerminalFixture.output(new TextEncoder().encode("\x1b[?7h!?")));
  await visibleRows.nth(1).getByText("?").waitFor();
  assert.equal(await visibleRows.nth(0).textContent(),"x".repeat(19)+"!");
  await page.evaluate(()=>{
    const e=new TextEncoder(),terminal=window.apkcTerminalFixture;
    terminal.output(e.encode("\x1bcTOP\x1b[5;1HFOOT\x1b[2;4r\x1b[?"));
    terminal.output(e.encode("6h\x1b[3;1HREL\x1b[?6l\x1b[1;6HABS"));
  });
  await visibleRows.nth(0).getByText("ABS").waitFor();
  assert.deepEqual((await visibleRows.allTextContents()).slice(0,5).map(row=>row.trimEnd()),
    ["TOP  ABS","","","REL","FOOT"],"origin relative only inside the requested band");
  await page.evaluate(()=>{
    const e=new TextEncoder(),terminal=window.apkcTerminalFixture;
    terminal.output(e.encode("\x1bc\x1b[3g\x1b[6G\x1b"));
    terminal.output(e.encode("H\x1b[13G\x1bH\rA\tB\x1b[1IC\x1b[2ZD"));
  });
  await visibleRows.nth(0).getByText("D").waitFor();
  assert.equal((await visibleRows.nth(0).textContent()).trimEnd(),"A    D      C",
    "programmed tabs align output and back-tab returns to the previous custom stop");
  // Fragmented terminfo-style REP through the real touch-layout DOM renderer.
  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[32m-\x1b[1"));
    term.output(e.encode("2bDONE"));
  });
  await visibleRows.nth(0).getByText("-------------DONE").waitFor();
  assert.equal(await visibleRows.nth(0).getByText("-------------DONE").evaluate(n=>getComputedStyle(n).color),
    "rgb(124, 203, 126)");
  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[?25l\x1b[3;"));
    term.output(e.encode("4mBoth\x1b[23mUnder\x1b[24mPlain"));
  });
  await visibleRows.nth(0).getByText("Under",{exact:true}).waitFor();
  const decorations=await visibleRows.nth(0).locator("span").evaluateAll(nodes=>nodes.map(node=>{
    const style=getComputedStyle(node);
    return [node.textContent.trimEnd(),style.fontStyle,style.textDecorationLine];
  }));
  assert.deepEqual(decorations,[["Both","italic","underline"],["Under","normal","underline"],["Plain","normal","none"]]);
  await page.evaluate(()=>{
    const e=new TextEncoder(),term=window.apkcTerminalFixture;
    term.output(e.encode("\x1bc\x1b[?25l\x1b[38;5;19"));
    term.output(e.encode("6;48;5;25mHot\x1b[38;5;232;48;5;255mGray\x1b[7mInv\x1b[0mDone"));
  });
  await visibleRows.nth(0).getByText("Done",{exact:true}).waitFor();
  const palette=await visibleRows.nth(0).locator("span").evaluateAll(nodes=>nodes.map(node=>{
    const style=getComputedStyle(node);
    return [node.textContent.trimEnd(),style.color,style.backgroundColor];
  }));
  assert.deepEqual(palette,[
    ["Hot","rgb(255, 0, 0)","rgb(0, 95, 175)"],
    ["Gray","rgb(8, 8, 8)","rgb(238, 238, 238)"],
    ["Inv","rgb(238, 238, 238)","rgb(8, 8, 8)"],
    ["Done","rgb(228, 233, 240)","rgb(16, 21, 29)"]
  ]);
  console.log("APKC_TERMINAL_CHROMIUM_MOBILE_INDEXED_PALETTE_OK");
  await page.evaluate(()=>window.apkcTerminalFixture.destroy());
  assert.equal(await surface.count(),0);
  assert.deepEqual(errors,[]);
  assert.deepEqual(blocked,[]);
  console.log("APKC_TERMINAL_CHROMIUM_ACTUAL_VIEW_KEYS_RESIZE_SAFE_TEXT_OK");
}finally{
  if(browser)await browser.close();
  server.close();
}
