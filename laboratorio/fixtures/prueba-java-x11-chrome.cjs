// Usage: node prueba-java-x11-chrome.cjs dist chrome swing.jar negative.jar [console.jar] [apkc-window.jar] [swing-edt.jar]
const {chromium} = require("playwright");
const assert = require("node:assert/strict");
const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");
const [dist, binary, swing, bad, consoleJar, apkcJar, edtJar] = process.argv.slice(2);
assert(dist && binary && swing && bad);
const types = {".html":"text/html", ".js":"application/javascript", ".css":"text/css", ".wasm":"application/wasm"};
const routes = new Set(["java-preview.html","java-preview.js","java-preview.css","java-preview-worker.js","wasm_exec.js","java-preview.wasm"]);
const hits = [];
const server = http.createServer((req, res) => {
  hits.push([req.method, req.url, req.headers["content-length"]]);
  const file = req.url.slice(1);
  if (req.method !== "GET" || !routes.has(file)) return void res.writeHead(404).end();
  res.writeHead(200, {"Content-Type":types[path.extname(file)]});
  res.end(fs.readFileSync(path.join(dist,file)));
});
(async () => {
  await new Promise(resolve => server.listen(0,"127.0.0.1",resolve));
  const origin = "http://127.0.0.1:" + server.address().port;
  const browser = await chromium.launch({executablePath:binary,args:["--disable-background-networking"]});
  try {
    const context = await browser.newContext({serviceWorkers:"block"});
    const blocked = [];
    await context.route("**/*", route => {
      if (!route.request().url().startsWith(origin+"/") || route.request().method() !== "GET") {
        blocked.push(route.request().url());
        return route.abort();
      }
      return route.continue();
    });
    const page = await context.newPage();
    page.setDefaultTimeout(6000);
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    await page.goto(origin+"/java-preview.html");
    const status = page.getByRole("status");
    const open = async file => {
      const chooser = page.waitForEvent("filechooser");
      await page.getByLabel("JAR local").click();
      await (await chooser).setFiles(file);
      await page.getByRole("button",{name:"Ejecutar"}).click();
    };
    const expectText = async (loc,text) => {
      await loc.getByText(text,{exact:true}).waitFor();
    };
    await page.getByLabel("Usar pantalla X11 local").check();
    const x11 = page.locator("#java-x11");
    const regular = page.locator("#java-swing-button");
    const panel = page.locator("#java-swing");
    const waitLabel = label => x11.and(page.getByRole("button",{name:label,exact:true})).waitFor();
    const data = async () => x11.evaluate(el => {
      const ctx = el.getContext("2d");
      return {wire:Number(el.dataset.wire),width:el.width,height:el.height,
              pixels:Array.from(ctx.getImageData(0,0,el.width,el.height).data)};
    });
    const settleX11 = () => page.waitForTimeout(80);
    const ws = [];
    page.on("websocket", item => ws.push(item.url()));
    await open(swing);
    await expectText(status,"Ventana Java activa en X11 local.");
    await panel.getByRole("heading",{name:"Swing en APKC"}).waitFor();
    await waitLabel("Pulsa");
    assert(!(await regular.isVisible()));
    const first = await data();
    assert.equal(first.wire,13);
    assert.equal(first.width,320);
    assert.equal(first.height,100);
    const pixel = ({width,pixels},x,y) => pixels.slice((y*width+x)*4,(y*width+x)*4+4);
    assert.deepEqual(pixel(first,0,0),[0x17,0x23,0x33,255]);
    assert.deepEqual(pixel(first,30,30),[0x86,0xbb,0xfc,255]);
    await x11.click({position:{x:3,y:3}});
    const box = await x11.boundingBox();
    await page.mouse.move(box.x+box.width/2,box.y+box.height/2);
    await page.mouse.down();
    await page.mouse.move(box.x+2,box.y+2);
    await page.mouse.up();
    await settleX11();
    assert.deepEqual(await data(),first);
    await x11.click();
    await waitLabel("Pulsa!");
    const second = await data();
    assert.equal(second.wire,21);
    assert.notDeepEqual(first.pixels,second.pixels);
    await x11.press("Enter");
    await waitLabel("Pulsa!!");
    const third = await data();
    assert.equal(third.wire,29);
    assert.notDeepEqual(second.pixels,third.pixels);
    await x11.press("Space");
    await waitLabel("Pulsa!!!");
    assert.equal((await data()).wire,37);
    await open(swing);
    await waitLabel("Pulsa");
    assert.deepEqual(await data(),first);
    await open(bad);
    await waitLabel("Pulsa");
    await x11.evaluate(el => {
      window.x11Committed = [];
      new MutationObserver(() => window.x11Committed.push(el.getAttribute("aria-label")))
        .observe(el,{attributes:true,attributeFilter:["aria-label"]});
    });
    await x11.click();
    await status.getByText(/^No se pudo ejecutar:/).waitFor();
    assert(!(await x11.isVisible()));
    assert(!(await page.evaluate(() => window.x11Committed.includes("Cambio no confirmado"))));
    if (apkcJar) {
      await open(apkcJar);
      await expectText(status,"Ventana Java activa en X11 local.");
      await panel.getByRole("heading",{name:"APKC Swing"}).waitFor();
      await waitLabel("Increment");
      assert.equal(await x11.getAttribute("aria-disabled"),"true");
      await x11.click({force:true});
      await settleX11();
      assert.equal((await data()).wire,13);
    }
    if (edtJar) {
      await open(edtJar);
      await expectText(status,"Ventana Java activa en X11 local.");
      await waitLabel("En EDT");
      await x11.click();
      await waitLabel("En EDT!");
      await x11.press("Enter");
      await waitLabel("En EDT!!");
      assert.equal((await data()).wire,29);
    }
    if (consoleJar) {
      await open(consoleJar);
      await expectText(status,"Ejecución terminada.");
      assert.equal(await page.locator("#java-output").textContent(),"APKC_JAVA_SE=21\n");
      assert(!(await panel.isVisible()));
    }
    assert.deepEqual(ws,[]);
    assert.deepEqual(blocked,[]);
    assert.deepEqual(errors,[]);
    assert(hits.every(([method,url,len]) => method === "GET" && routes.has(url.slice(1)) && !len));
    console.log("JAVA_X11_WASM_PROTOCOL_CHROME_CLICKS_KEYS_RESET_REJECT_AND_NO_WEBSOCKET_OK");
  } finally { await browser.close(); }
})().catch(error=>{console.error(error);process.exitCode=1;}).finally(()=>server.close());
