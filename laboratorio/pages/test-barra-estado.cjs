// Chromium pixel check for the existing classic simulated decor, not Android System UI.
const assert = require("node:assert/strict");
const http = require("node:http");
const path = require("node:path");
const fs = require("node:fs");
const { chromium } = require("playwright");
const dir = path.resolve(process.argv[2] || path.join(__dirname, "../vendor"));
const files = new Set(["vista-previa.js", "lienzo.js"]);
const server = http.createServer((req, res) => {
  const file = req.url.slice(1);
  if (req.method !== "GET") return res.writeHead(405).end();
  if (!file) return res.writeHead(200, { "Content-Type": "text/html" }).end("<canvas></canvas>");
  if (!files.has(file)) return res.writeHead(404).end();
  res.writeHead(200, { "Content-Type": "text/javascript" }).end(fs.readFileSync(path.join(dir, file)));
});
(async () => {
  let browser;
  try {
    await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
    browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ["--no-sandbox"] });
    for (const hasTouch of [false, true]) {
      const context = await browser.newContext({ viewport: { width: 400, height: 720 }, hasTouch, deviceScaleFactor: 1 });
      const page = await context.newPage();
      await page.goto("http://127.0.0.1:" + server.address().port + "/");
      const result = await page.evaluate(async () => {
        const { pintarModelo } = await import("/vista-previa.js");
        const canvas = document.querySelector("canvas");
        const root = { x: 0, y: 0, ancho: 360, alto: 640 };
        const header = { tipo: "Toolbar", id: "id/toolbar", rect: { ...root, alto: 44 }, hijos: [
          { tipo: "TextView", texto: "Sample", rect: { x: 8, y: 4, ancho: 100, alto: 28 } },
        ] };
        function measure(color, show, hasToolbar = true) {
          const model = { pantalla: root, barraEstado: color, decorSistema: show,
            raiz: { tipo: "FrameLayout", fondo: "#f0e5d4", rect: root, hijos: hasToolbar ? [header] : [] } };
          const rendered = pintarModelo(canvas, model, { ancho: 360, alto: 640 });
          const ctx = canvas.getContext("2d");
          const sample = y => [...ctx.getImageData(300, y, 1, 1).data].slice(0, 3);
          return [sample(10),sample(300),sample(630),rendered.decor?.arriba || 0,rendered.decor?.abajo || 0];
        }
        return [measure("#d8e7f0"), measure(undefined), measure("#77d8e7f0"), measure("#d8e7f0",false), measure("#d8e7f0",undefined,false)];
      });
      const black = [0,0,0], window = [240,229,212], status = [216,231,240];
      assert.deepEqual(result, [
        [status,window,black,48,24], [black,window,black,48,24], [black,window,black,48,24],
        [window,window,window,0,0], [window,window,window,0,0],
      ], "only opaque declared legacy status color paints the existing top band");
      await context.close();
    }
    console.log("CHROMIUM_STATUS_BAR_THEME_PIXELS_OK desktop+touch");
  } finally {
    await browser?.close();
    server.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
