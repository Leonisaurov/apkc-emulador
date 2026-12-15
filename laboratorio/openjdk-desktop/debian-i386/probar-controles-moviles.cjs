const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");
const assert = require("node:assert/strict");
const { chromium } = require("playwright");

// Host UI proof: real picker, canvas and browser input; only the guest serial peer is a fixture.
const stub = String.raw`
window.sentToGuest = [];
window.V86 = class {
  constructor() {
    this.listeners = {};
    setTimeout(() => this.listeners["emulator-loaded"]?.(), 0);
  }
  add_listener(event, callback) { this.listeners[event] = callback; }
  remove_listener(event) { delete this.listeners[event]; }
  frame() {
    const image = document.createElement("canvas");
    image.width = 640; image.height = 480;
    this.emit("SWING_FRAME_PNG " + image.toDataURL().split(",")[1]);
  }
  emit(line) {
    for (const char of line + "\n") this.listeners["serial0-output-byte"]?.(char.charCodeAt(0));
  }
  async run() {
    this.emit("DEBIAN_I386_DISK_BOOTSTRAP");
    this.emit("APKC_LOCAL_JAR_STARTED_AS_UID_1000");
    this.emit("APKC_LOCAL_JAR_WINDOW_MAPPED");
    this.emit("APKC_LOCAL_JAR_POINTER_V1");
    this.frame();
  }
  serial_send_bytes(port, bytes) {
    if (port !== 1) throw Error("wrong guest port");
    const line = new TextDecoder().decode(bytes).trim();
    window.sentToGuest.push(line);
    if (line === "S" || line.startsWith("T ")) this.frame();
  }
  set_cdrom({buffer}) {
    window.fixtureMedia = new TextDecoder().decode(buffer);
  }
  async destroy() {}
};
`;
const assets = new Set(["local-jar-view.html","local-jar-view.js","local-jar.css","desktop-session.js","desktop-panel.js","local-jar-iso.js"]);
const server = http.createServer((req,res) => {
  if (req.method !== "GET") return res.writeHead(405).end();
  if (req.url === "/sizes") return res.writeHead(200,{"Content-Type":"application/json"}).end('{"kernel":1,"boot":1,"disk":1}');
  if (req.url === "/libv86.js") return res.writeHead(200,{"Content-Type":"text/javascript"}).end(stub);
  const name = req.url === "/" ? "local-jar-view.html" : req.url.slice(1);
  if (!assets.has(name)) return res.writeHead(404).end();
  const types={".html":"text/html",".js":"text/javascript",".css":"text/css"};
  res.writeHead(200,{"Content-Type":types[path.extname(name)]}).end(fs.readFileSync(path.join(__dirname,name)));
});
(async () => {
  await new Promise(resolve => server.listen(0,"127.0.0.1",resolve));
  let browser;
  try {
    browser = await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  } catch (error) {
    server.close();
    throw error;
  }
  const context = await browser.newContext({viewport:{width:360,height:600},isMobile:true,hasTouch:true,deviceScaleFactor:2});
  const page = await context.newPage();
  const cdp = await context.newCDPSession(page);
  const url = "http://127.0.0.1:"+server.address().port;
  await context.route("**/*",route=>route.request().url().startsWith(url+"/")?route.continue():route.abort());
  const errors = [];
  page.on("pageerror",error=>errors.push(error.message));
  const commands = () => page.evaluate(()=>window.sentToGuest.filter(line => line !== "S"));
  const control = CSS => page.locator(CSS);
  const dimensionsOK = () => page.evaluate(()=>document.documentElement.scrollWidth === window.innerWidth);
  const tapCanvas = async () => {
    const box = await control("#openjdk").boundingBox();
    await page.touchscreen.tap(box.x + box.width*.25,box.y + box.height*.25);
  };
  const touch = (type,x,y) => cdp.send("Input.dispatchTouchEvent",{type,touchPoints:x===undefined?[]:[{x,y,id:1}]});
  try {
    await page.goto(url);
    assert(await dimensionsOK(),"portrait picker must not overflow");
    assert(await control("#guest-keys").isHidden());
    await control("#jar-file").setInputFiles({name:"qa.jar",mimeType:"application/java-archive",buffer:Buffer.from([80,75,3,4])});
    const libs = page.getByLabel("Bibliotecas JAR (opcional)");
    await libs.setInputFiles({name:"palette.jar",mimeType:"application/java-archive",buffer:Buffer.from([80,75,3,4])});
    assert(await dimensionsOK(),"picker and selected dependency must fit in portrait");
    await page.getByRole("button",{name:"Abrir JAR"}).tap();
    await control("#openjdk").waitFor({state:"visible"});
    assert(await libs.isDisabled());
    assert(await page.evaluate(()=>/palette[.]jar/i.test(window.fixtureMedia)), "mobile picker attaches selected library to optical media");
    await control("#openjdk").scrollIntoViewIfNeeded();
    assert(await dimensionsOK(),"portrait canvas must not overflow");
    await tapCanvas();
    assert.deepEqual(await commands(),["C 160 120"],"one scaled guest click, no synthetic duplicate");
    const box=await control("#openjdk").boundingBox(),x=box.x+25,y=box.y+25;
    await touch("touchStart",x,y);
    await touch("touchMove",x+25,y+16);
    await page.waitForFunction(()=>window.sentToGuest.some(line=>line.startsWith("M ")));
    for (let i=0;i<8;i++) await touch("touchMove",x+30+i*4,y+20+i*3);
    await touch("touchEnd");
    const first = await commands();
    assert.equal(first[0],"C 160 120");
    assert.match(first[1],/^P 1 /);
    assert(first.slice(2,-1).every(line=>/^M /.test(line)));
    assert(first.length<10,"drag moves must coalesce");
    assert.match(first.at(-1),/^R 1 /);
    await touch("touchStart",x,y);
    await touch("touchMove",x+58,y+38);
    await touch("touchCancel");
    const canceled = (await commands()).slice(first.length);
    assert.match(canceled.map(line=>line[0]).join(""),/^PMX$/);
    assert(canceled.length===3,"quick cancel follows the immediate first M and clears deferred movement");
    assert.notEqual(canceled[0].slice(4),canceled[1].slice(2),"release must not be at the initial press origin");
    const afterCancel=await commands();
    await touch("touchStart",x,y);
    await touch("touchMove",x+58,y+38);
    await touch("touchMove",box.x-5,y);
    await touch("touchEnd");
    const afterBounds=await commands();
    assert.match(afterBounds.slice(afterCancel.length).map(line=>line[0]).join(""),/^PMX$/);
    await touch("touchStart",x,y);
    await touch("touchMove",x+58,y+38);
    await control("#guest-text").evaluate(input=>input.focus({preventScroll:true}));
    await touch("touchEnd");
    const afterBlur=await commands();
    assert.match(afterBlur.slice(afterBounds.length).map(line=>line[0]).join(""),/^PMX$/);
    await touch("touchStart",x,y);
    await touch("touchCancel");
    const gestureCommands=await commands();
    assert.equal(gestureCommands.length,afterBlur.length,"a canceled tap sends nothing");
    await page.keyboard.press("Control+a");
    await page.waitForTimeout(400);
    assert.deepEqual(await commands(),gestureCommands,"browser shortcuts are not sent as guest text");

    await control("#guest-text").tap();
    await page.keyboard.insertText("PoKe42");
    await page.getByRole("button",{name:"Enviar",exact:true}).tap();
    await page.getByRole("button",{name:"Enter",exact:true}).tap();
    assert.deepEqual(await commands(),[...gestureCommands,"T poke42","E"]);
    await control("#guest-text").fill("a%b");
    await page.getByRole("button",{name:"Enviar",exact:true}).tap();
    assert.deepEqual(await commands(),[...gestureCommands,"T poke42","E"],"unsupported characters never reach serial");
    const validation=control("#guest-text-error");
    assert(await validation.isVisible(),"unsupported X11 text must explain why it stayed unsent");
    assert.match(await validation.textContent(),/Solo se admiten los caracteres/);
    assert.equal(await control("#guest-text").inputValue(),"a%b");
    assert.equal(await control("#guest-text").getAttribute("aria-invalid"),"true");
    assert.match(await control("#guest-text").getAttribute("aria-describedby"),/guest-text-error/);
    await control("#guest-text").fill("ab");
    assert(await validation.isHidden(),"editing the retained draft clears the old warning");
    assert.equal(await control("#guest-text").getAttribute("aria-invalid"),null);

    await page.setViewportSize({width:680,height:360});
    assert(await dimensionsOK(),"landscape fits");
    await control("#openjdk").scrollIntoViewIfNeeded();
    await tapCanvas();
    assert.deepEqual(await commands(),[...gestureCommands,"T poke42","E","C 160 120"],"landscape preserves guest coordinate mapping");
    assert.equal(await control("#openjdk").evaluate(n=>getComputedStyle(n).touchAction),"none");
    assert.equal(await control("main").evaluate(n=>getComputedStyle(n).touchAction),"auto");
    await page.evaluate(()=>window.scrollTo(0,0));
    await touch("touchStart",2,310);
    await touch("touchMove",2,255);
    await touch("touchMove",2,160);
    await touch("touchEnd");
    await page.waitForFunction(()=>window.scrollY>0);
    assert.deepEqual(await commands(),[...gestureCommands,"T poke42","E","C 160 120"],"scroll outside the canvas stays in the page");
    const ctrl=page.getByRole("button",{name:"Enviar Ctrl más la letra escrita",includeHidden:true});
    assert(await ctrl.isHidden(),"legacy guest has no Ctrl button");
    await page.evaluate(()=>{window.vm.emit("APKC_LOCAL_JAR_CTRL_V1");window.vm.frame();});
    await ctrl.waitFor({state:"visible"});
    assert(await dimensionsOK(),"landscape still fits with the shortcut button");
    await page.setViewportSize({width:360,height:600});
    assert(await dimensionsOK(),"portrait still fits with the shortcut button");
    // A short viewport also occurs with the on-screen keyboard open.
    await page.setViewportSize({width:320,height:320});
    const compact=await control("#guest-text").boundingBox();
    assert(await dimensionsOK() && compact.width>=140 && compact.height>=44,
      `compact X11 text stays usable: ${JSON.stringify(compact)}`);
    assert.equal(await control(".session-actions").evaluate(n=>getComputedStyle(n).position),"static");
    const compactBefore=await commands();
    const editor=control("#guest-text");
    await editor.tap();
    await editor.fill("");
    await page.evaluate(()=>{window.sawX11Composition=false;document.querySelector("#guest-text")
      .addEventListener("compositionstart",()=>window.sawX11Composition=true,{once:true});});
    // Use Chromium's IME API to create genuine composition events with
    // text that would already pass the legacy X11 ASCII input policy.
    await cdp.send("Input.imeSetComposition",{text:"Roma",selectionStart:4,selectionEnd:4});
    assert(await page.evaluate(()=>window.sawX11Composition));
    assert.equal(await editor.inputValue(),"Roma");
    await editor.evaluate(input=>input.form.requestSubmit());
    assert.deepEqual(await commands(),compactBefore,"implicit submit cannot leak composing text");
    assert.equal(await editor.inputValue(),"Roma");
    await cdp.send("Input.insertText",{text:"Roma"});
    // Some IMEs finish composition before dispatching form submission.
    await editor.evaluate(input=>input.form.requestSubmit());
    assert.deepEqual(await commands(),compactBefore,"a late implicit submit cannot send the candidate");
    assert.equal(await editor.inputValue(),"Roma");
    await page.keyboard.press("Enter");
    assert.deepEqual(await commands(),[...compactBefore,"T roma"],"plain hardware Enter still sends once");
    assert.equal(await editor.inputValue(),"");
    console.log("APKC_MOBILE_X11_IME_IMPLICIT_SUBMIT_GUARDED_OK");
    const afterComposition=await commands();
    await control("#guest-text").fill("z");
    await ctrl.tap();
    assert.deepEqual(await commands(),[...afterComposition,"K z"]);
    console.log("APKC_MOBILE_COMPACT_X11_KEYBOARD_TARGET_AND_CHORD_OK");
    await page.setViewportSize({width:360,height:600});
    const prior=await commands();
    await control("#guest-text").fill("mx");
    await ctrl.tap();
    assert.deepEqual(await commands(),prior,"multi-character input cannot send a chord");
    await control("#guest-text").fill("M");
    await ctrl.tap();
    assert.deepEqual(await commands(),[...prior,"K m"],"one explicit mobile tap sends one chord");
    assert.equal(await control("#guest-text").inputValue(),"");
    console.log("APKC_MOBILE_EXPLICIT_CTRL_NEGOTIATION_OK");
    const special=control("#guest-special");
    assert(await special.isHidden(),"Ctrl-only guest cannot send the new special keys");
    await page.evaluate(()=>{window.vm.emit("APKC_LOCAL_JAR_SPECIAL_KEYS_V1");window.vm.frame();});
    await special.waitFor({state:"visible"});
    assert(await dimensionsOK(),"portrait fits with explicit special keys");
    const beforeSpecial=await commands();
    await control("#openjdk").focus();
    await page.keyboard.press("Tab");
    await page.keyboard.press("Shift+Tab");
    await page.keyboard.press("Escape");
    assert.deepEqual(await commands(),beforeSpecial,"host physical keys remain with the browser");
    for(const name of ["Tab","Mayús + Tab","Esc"])await special.getByRole("button",{name,exact:true}).tap();
    assert.deepEqual(await commands(),[...beforeSpecial,"I tab","I backtab","I escape"]);
    console.log("APKC_MOBILE_EXPLICIT_SPECIAL_KEYS_OK");
    await page.getByRole("button",{name:"Cerrar sesión"}).tap();
    await control("#guest-keys").waitFor({state:"hidden"});
    assert.equal(await control("#guest-text").inputValue(),"");
    assert(await special.isHidden());
    assert(await libs.isEnabled());
    assert.deepEqual(errors,[]);
    console.log("APKC_MOBILE_PICKER_TOUCH_SERIAL_PORTRAIT_LANDSCAPE_OK");
  } finally { await browser.close(); server.close(); }
})().catch(error=>{console.error(error);process.exitCode=1;});
