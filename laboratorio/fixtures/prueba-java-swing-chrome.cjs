// Usage: node prueba-java-swing-chrome.cjs dist chrome swing.jar negative.jar [console.jar] [apkc-window.jar] [edt.jar edt-rejected.jar]
const {chromium} = require("playwright");
const assert = require("node:assert/strict");
const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");
const [dist, binary, swing, bad, consoleJar, apkcJar, edtJar, edtRejectedJar] = process.argv.slice(2);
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
    const panel = page.locator("#java-swing");
    const button = page.locator("#java-swing-button");
    const waitButton = name => panel.getByRole("button",{name,exact:true}).waitFor();
    await open(swing);
    await expectText(status,"Ventana Java activa.");
    await panel.getByRole("heading",{name:"Swing en APKC"}).waitFor();
    await waitButton("Pulsa");
    for (const next of ["Pulsa!","Pulsa!!","Pulsa!!!"]) {
      await button.click();
      await waitButton(next);
    }
    // Reset the application without a reload; no guest state can survive.
    await open(swing);
    await waitButton("Pulsa");
    await button.focus();
    await button.press("Space");
    await waitButton("Pulsa!");
    await panel.getByRole("button",{name:"Cerrar ventana Java"}).click();
    await expectText(status,"Ventana Java cerrada.");
    assert(!(await panel.isVisible()));
    await open(bad);
    await expectText(status,"Ventana Java activa.");
    await waitButton("Pulsa");
    await button.evaluate(el => {
      window.uncommittedChanges = [];
      new MutationObserver(() => window.uncommittedChanges.push(el.textContent))
        .observe(el, {childList:true,characterData:true,subtree:true});
    });
    await button.click();
    await status.getByText(/^No se pudo ejecutar:/).waitFor();
    assert(!(await page.evaluate(() => window.uncommittedChanges.includes("Cambio no confirmado"))));
    assert(!(await panel.isVisible()));
    assert.equal(await button.textContent(),"");
    if (apkcJar) {
      await open(apkcJar);
      await expectText(status,"Ventana Java activa.");
      await panel.getByRole("heading",{name:"APKC Swing"}).waitFor();
      assert(await button.isDisabled());
      assert.equal(await button.textContent(),"Increment");
    }
    if (edtJar) {
      await open(edtJar);
      await expectText(status,"Ventana Java activa.");
      await panel.getByRole("heading",{name:"Swing invokeLater"}).waitFor();
      await waitButton("En EDT");
      for (const next of ["En EDT!","En EDT!!"]) {
        await button.click();
        await waitButton(next);
      }
      if (edtRejectedJar) {
        await open(edtRejectedJar);
        await status.getByText(/unsupported Swing task bootstrap/).waitFor();
        assert(!(await panel.isVisible()));
      }
      console.log("JAVA_SWING_EDT_CHROME_STATIC_RUNNABLE_AND_ACTION_PHASE_OK");
    }
    if (consoleJar) {
      await open(consoleJar);
      await expectText(status,"Ejecución terminada.");
      assert.equal(await page.locator("#java-output").textContent(),"APKC_JAVA_SE=21\n");
      assert(!(await panel.isVisible()));
    }
    assert.deepEqual(blocked,[]);
    assert.deepEqual(errors,[]);
    assert(hits.every(([method,url,len]) => method === "GET" && routes.has(url.slice(1)) && !len));
    console.log("JAVA_SWING_CHROME_REAL_JAR_THREE_CLICKS_KEYBOARD_RELOAD_AND_ERROR_OK");
  } finally { await browser.close(); }
})().catch(error=>{console.error(error);process.exitCode=1;}).finally(()=>server.close());
