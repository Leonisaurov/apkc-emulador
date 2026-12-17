// Smoke-test only readiness over a plain static HTTP contract; no VM boot.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { spawn } = require("node:child_process");
const http = require("node:http");
const path = require("node:path");
const { chromium } = require("playwright");
const root = path.resolve(process.argv[2], "java-desktop");
const guestJar = process.argv[3] && path.resolve(process.argv[3]);
const prefix = "/preview/apkc-emulador/java-desktop/";
const manifest = JSON.parse(fs.readFileSync(path.join(root, "sizes.json"), "utf8"));
const media = {".html":"text/html", ".js":"text/javascript", ".mjs":"text/javascript",
  ".css":"text/css", ".json":"application/json"};
let scenario = "normal";
const probes = [];
const server = http.createServer((request, response) => {
  if (request.method !== "GET" || !request.url.startsWith(prefix)) return response.writeHead(404).end();
  const name = request.url.slice(prefix.length) || "index.html";
  if (name === "guest-disk") {
    if (scenario !== "guest") probes.push(request.headers.range);
    if (scenario === "full") return response.writeHead(200, {"Content-Length":"1"}).end(Buffer.of(0));
    const limits = /^bytes=(\d{1,10})-(\d{1,10})$/.exec(request.headers.range || "");
    if (!limits) return response.writeHead(416).end();
    const start = Number(limits[1]), end = Number(limits[2]);
    const length = end - start + 1;
    if (start > end || end >= manifest.disk || length > 1048576) return response.writeHead(416).end();
    const total = scenario === "wrong-total" ? manifest.disk + 1 : manifest.disk;
    response.writeHead(206, {"Content-Type":"application/octet-stream", "Accept-Ranges":"bytes",
      "Content-Range":`bytes ${start}-${end}/${total}`, "Content-Length":String(length)});
    return fs.createReadStream(path.join(root, name), {start, end}).pipe(response);
  }
  if (name === "sizes.json" && scenario === "unprepared") return response.writeHead(404).end();
  const binary = scenario === "guest" && ["guest-kernel","guest-initrd","seabios.bin","vgabios.bin","v86.wasm"].includes(name);
  if (!binary && (!/^(?:terminal\/)?[a-z0-9.-]+$/.test(name) || !media[path.extname(name)]))
    return response.writeHead(404).end();
  const file = path.join(root, name);
  if (!fs.existsSync(file)) return response.writeHead(404).end();
  const type = name === "v86.wasm" ? "application/wasm" : binary ? "application/octet-stream" : media[path.extname(name)];
  response.writeHead(200, {"Content-Type":type, "Content-Length":String(fs.statSync(file).size),
    "X-Content-Type-Options":"nosniff"});
  fs.createReadStream(file).pipe(response);
});

(async () => {
  let browser;
  try {
    await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
    const origin = "http://127.0.0.1:" + server.address().port;
    browser = await chromium.launch({executablePath:process.env.CHROME || undefined,
      args:["--disable-background-networking"]});
    const page = await browser.newPage({viewport:{width:390,height:720},isMobile:true,hasTouch:true});
    const errors = [];
    page.on("pageerror", e => errors.push(String(e)));
    await page.route("**/*", r => r.request().url().startsWith(origin + prefix) &&
      r.request().method() === "GET" ? r.continue() : (errors.push(r.request().url()), r.abort()));
    await page.goto(origin + prefix);
    await page.locator("#boot-jar:enabled").waitFor({state:"visible"});
    assert.equal(await page.locator("#executable-mode").inputValue(), "mixed");
    assert.deepEqual(probes, ["bytes=0-0"]);
    for (scenario of ["full", "wrong-total", "unprepared"]) {
      await page.reload();
      await page.getByText(scenario === "unprepared" ? "No está preparada la imagen local" :
        "El sitio no ofrece rangos HTTP correctos", {exact:false}).waitFor();
      assert.equal(await page.locator("#boot-jar").isDisabled(), true);
    }
    assert.deepEqual(probes, ["bytes=0-0","bytes=0-0","bytes=0-0"]);
    assert.deepEqual(errors, []);
    console.log("APKC_JAVA_DESKTOP_STATIC_SUBPATH_RANGE_GATE_OK (mobile Chromium; no VM boot)");
    if (guestJar) {
      await browser.close();
      browser = undefined;
      scenario = "guest";
      const witness = path.join(__dirname,"openjdk-desktop/debian-i386/mixed-x11/verify-chromium.cjs");
      await new Promise((resolve, reject) => {
        const child = spawn(process.execPath,[witness,origin,guestJar,"gui"],
          {stdio:"inherit",env:{...process.env,MIXED_BASE_PATH:prefix}});
        child.once("error",reject);
        child.once("exit",(code, signal) => code === 0 ? resolve() : reject(new Error(`Guest witness: ${code ?? signal}`)));
      });
    }
  } finally {
    if (browser) await browser.close();
    if (server.listening) await new Promise(resolve => server.close(resolve));
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
