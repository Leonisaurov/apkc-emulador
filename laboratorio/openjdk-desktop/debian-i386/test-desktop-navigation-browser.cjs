// Real Chromium input and the production button markup; the guest UART is a stub.
const {chromium}=require("playwright");
const assert=require("node:assert/strict"),fs=require("node:fs"),http=require("node:http"),path=require("node:path");
const read=file=>fs.readFileSync(path.join(__dirname,file));
const buttons=read("local-jar-view.html").toString().match(/<div id="guest-navigation"[^>]*>[\s\S]*?<\/div>/)[0];
const html='<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">'+
  '<link rel="stylesheet" href="/local-jar.css"><main><button id="other">Otro</button><button id="console">Consola</button><button id="gui">Ventana</button>'+
  '<canvas id="openjdk" tabindex="0" width="640" height="480"></canvas>'+buttons+'</main>';
const server=http.createServer((req,res)=>{
  if(req.url==="/")return res.writeHead(200,{"Content-Type":"text/html"}).end(html);
  if(!["/desktop-panel.js","/desktop-session.js","/local-jar.css"].includes(req.url))return res.writeHead(404).end();
  res.writeHead(200,{"Content-Type":req.url.endsWith(".css")?"text/css":"text/javascript"}).end(read(req.url.slice(1)));
});
(async()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  try {
    const page=await browser.newPage({isMobile:true,hasTouch:true,viewport:{width:390,height:720}});
    const errors=[];
    page.on("pageerror",e=>errors.push(String(e)));
    await page.goto("http://127.0.0.1:"+server.address().port);
    await page.evaluate(async()=>{
      const {desktopPanel}=await import("/desktop-panel.js"),{desktopSession}=await import("/desktop-session.js");
      const canvas=document.querySelector("canvas"),session=desktopSession();
      const group=document.querySelector("#guest-navigation"),buttons=group.querySelectorAll("button");
      let listener;
      const sent=window.sent=[];
      const vm={add_listener(_,cb){listener=cb;},remove_listener(){listener=null;},
        serial_send_bytes(port,bytes){sent.push([port,new TextDecoder().decode(bytes).trim()]);}};
      window.framesShown=0;
      function shown(){
        ++window.framesShown;
        group.hidden=!panel.supportsNavigation();
        document.querySelector("#console").onclick=()=>{panel.suspendPresentation();canvas.hidden=true;};
      document.querySelector("#gui").onclick=()=>{canvas.hidden=false;panel.resumePresentation();};
      for(const b of buttons)b.disabled=group.hidden;
      }
      const panel=window.panel=desktopPanel(vm,canvas,session,line=>session.marker(line),shown);
      for(const b of buttons)b.onclick=()=>panel.navigationKey(b.id.slice(6));
      window.rx=line=>{for(const byte of new TextEncoder().encode(line+"\n"))listener(byte);};
      window.paint=(ticket,version)=>{
        const pic=document.createElement("canvas");pic.width=640;pic.height=480;
        const ctx=pic.getContext("2d");ctx.fillStyle="blue";ctx.fillRect(0,0,640,480);
        rx((ticket ? "SWING_FRAME_REFRESH_PNG "+ticket+" "+version+" " : "SWING_FRAME_PNG ")+pic.toDataURL().split(",")[1]);
      };
      rx("APKC_LOCAL_JAR_STARTED_AS_UID_1000");
      rx("APKC_LOCAL_JAR_WINDOW_MAPPED");
      rx("APKC_LOCAL_JAR_SPECIAL_KEYS_V1");
      paint();
    });
    const canvas=page.locator("#openjdk"), group=page.getByRole("group",{name:"Flechas de la ventana"});
    const commands=()=>page.evaluate(()=>sent.filter(([,msg])=>msg.startsWith("N ")));
    await canvas.focus();
    await page.keyboard.press("ArrowLeft");
    assert.deepEqual(await commands(),[]);
    assert(await group.isHidden());
    await page.evaluate(()=>{rx("APKC_LOCAL_JAR_NAVIGATION_KEYS_V1");paint();});
    await group.waitFor();
    await canvas.focus();
    const editing=()=>page.evaluate(()=>sent.filter(([,msg])=>/^[DT] /.test(msg)));
    await page.keyboard.press("Backspace");
    await page.keyboard.press("Delete");
    assert.deepEqual(await editing(),[],"legacy guests receive no editing commands");
    await page.evaluate(()=>rx("APKC_LOCAL_JAR_EDIT_KEYS_V1"));
    await page.keyboard.press("x");
    await page.keyboard.press("Backspace");
    await page.keyboard.press("Delete");
    assert.deepEqual(await editing(),[[1,"T x"],[1,"D backspace"],[1,"D delete"]],
      "buffered text arrives before the requested guest edit");
    await page.keyboard.press("Shift+Delete");
    await page.keyboard.press("Control+Backspace");
    await page.keyboard.down("Delete");await page.keyboard.down("Delete");await page.keyboard.up("Delete");
    assert.deepEqual((await editing()).slice(3),[[1,"D delete"]],"ignore keyboard modifiers and repeat");
    await page.getByRole("button",{name:"Otro"}).focus();
    await page.keyboard.press("Backspace");
    assert.equal((await editing()).length,4,"editing requires the active canvas");
    await canvas.focus();
    await page.keyboard.press("Home");
    await page.keyboard.press("End");
    assert.equal((await editing()).length,4,"an editing-capable old guest still receives no line-edge commands");
    await page.evaluate(()=>rx("APKC_LOCAL_JAR_LINE_EDGE_KEYS_V1"));
    await page.keyboard.press("x");
    await page.keyboard.press("Home");
    await page.keyboard.press("End");
    await page.keyboard.press("Shift+Home");
    await page.keyboard.press("Control+End");
    await page.keyboard.down("Home");await page.keyboard.down("Home");await page.keyboard.up("Home");
    await page.getByRole("button",{name:"Otro"}).focus();
    await page.keyboard.press("End");
    assert.deepEqual((await editing()).slice(4),[[1,"T x"],[1,"D home"],[1,"D end"],[1,"D home"]]);
    await canvas.focus();
    await page.keyboard.down("ArrowDown");await page.keyboard.down("ArrowDown");await page.keyboard.up("ArrowDown");
    await page.keyboard.press("Shift+ArrowLeft");
    await page.keyboard.press("Control+ArrowLeft");
    await page.getByRole("button",{name:"Otro"}).focus();await page.keyboard.press("ArrowRight");
    assert.deepEqual(await commands(),[[1,"N down"]]);
    for(const [name,code] of [["Flecha izquierda","left"],["Flecha arriba","up"],["Flecha abajo","down"],["Flecha derecha","right"]]){
      const b=group.getByRole("button",{name});
      const bounds=await b.boundingBox();assert(bounds&&bounds.width>=44&&bounds.height>=44);
      await b.tap();assert.deepEqual((await commands()).at(-1),[1,"N "+code]);
    }
    assert.equal(await page.evaluate(()=>panel.navigationKey("escape")),false);
    const focusCommands=()=>page.evaluate(()=>sent.filter(([,msg])=>msg.startsWith("F ")));
    await page.evaluate(()=>{panel.setInitialKeyFocus(true);panel.navigationKey("up");});
    assert.deepEqual(await focusCommands(),[],"old bridge never receives tagged commands");
    await page.evaluate(()=>rx("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_V1"));
    assert.deepEqual(await focusCommands(),[],"negotiation does not itself request focus");
    await page.evaluate(()=>panel.setInitialKeyFocus(true));
    assert.deepEqual(await focusCommands(),[],"opt-in without input does not request focus");
    await group.getByRole("button",{name:"Flecha arriba"}).tap();
    await canvas.focus();await page.keyboard.press("Enter");
    assert.deepEqual(await focusCommands(),[[1,"F N up"],[1,"F E"]]);

    // Enter is queued behind the paint that follows its typed letter. Switch
    // views before the guest replies. A stale paint and a view switch must
    // not replay Enter or ask the guest to grab native focus.
    await page.keyboard.press("a");
    await page.keyboard.press("Enter");
    assert.equal(await page.evaluate(()=>sent.filter(([,msg])=>msg==="T a").length),1);
    const [framesBefore,oldTicket]=await page.evaluate(()=>{
      rx("APKC_LOCAL_JAR_REFRESH_RECEIPT_V1");
      panel.probe();
      return [framesShown, sent.at(-1)[1].split(" ")[1]];
    });
    await page.getByRole("button",{name:"Consola"}).tap();
    await page.evaluate(ticket=>{paint(ticket,1);rx("SWING_FRAME_REFRESH_DONE "+ticket);},oldTicket);
    await page.getByRole("button",{name:"Ventana"}).tap();
    assert.equal(await page.evaluate(()=>panel.navigationKey("left")),false,"pre-resume capture must not admit keys");
    const freshTicket=await page.evaluate(()=>sent.at(-1)[1].split(" ")[1]);
    assert.match(oldTicket,/^[1-9][0-9]*$/);assert.match(freshTicket,/^[1-9][0-9]*$/);
    assert.notEqual(freshTicket,oldTicket);
    await page.evaluate(ticket=>{paint(ticket,2);rx("SWING_FRAME_REFRESH_DONE "+ticket);},freshTicket);
    await page.waitForFunction(before=>framesShown>before,framesBefore);
    assert.equal(await page.evaluate(()=>framesShown),framesBefore+1,"only the fresh capture painted");
    assert.deepEqual(await focusCommands(),[[1,"F N up"],[1,"F E"]],"borrowing the GUI does not request focus or replay pending Enter");
    await group.getByRole("button",{name:"Flecha derecha"}).tap();
    assert.deepEqual(await focusCommands(),[[1,"F N up"],[1,"F E"],[1,"F N right"]]);
    console.log("APKC_X11_MOBILE_FOCUS_OPT_IN_SILENT_ACROSS_VIEW_SWITCH_UNTIL_EXPLICIT_TOUCH_OK");

    await page.evaluate(()=>panel.suspendPresentation());
    await canvas.focus();await page.keyboard.press("ArrowLeft");
    await group.getByRole("button",{name:"Flecha arriba"}).tap();
    await page.evaluate(()=>panel.close());
    assert.equal(await page.evaluate(()=>panel.navigationKey("up")),false);
    assert.deepEqual(await commands(),[[1,"N down"],[1,"N left"],[1,"N up"],[1,"N down"],[1,"N right"],[1,"N up"]]);
    assert.deepEqual(await focusCommands(),[[1,"F N up"],[1,"F E"],[1,"F N right"]],"hidden/closed view cannot request focus");
    assert.deepEqual(errors,[]);
    console.log("APKC_X11_MOBILE_NAVIGATION_GATE_ACTUAL_TOUCH_FOCUS_AND_STALE_INPUT_OK");
  }finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
})().catch(e=>{console.error(e);server.close();process.exitCode=1;});
