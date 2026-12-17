// Real Chromium canvas pixel witness for an authored 8x4 bitmap in a padded view.
// Run: node laboratorio/pages/test-imagen-fit-center.cjs [vendor-dir]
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
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ["--no-sandbox"] });
    for (const hasTouch of [false, true]) {
      const ctx = await browser.newContext({ viewport: { width: 320, height: 480 }, hasTouch, deviceScaleFactor: 1 });
      const page = await ctx.newPage();
      await page.goto("http://127.0.0.1:" + server.address().port + "/");
      const result = await page.evaluate(async () => {
        const { pintarModelo } = await import("/vista-previa.js");
        const canvas = document.querySelector("canvas");
        const root = { x: 0, y: 0, ancho: 100, alto: 100 };
        const v = { tipo: "ImageView", id: "id/picture", rect: { x: 10, y: 10, ancho: 40, alto: 40 },
          padding: { izq: 4, arr: 6, der: 12, aba: 10 },
          imagen: { ancho: 8, alto: 4, densidad: 160, pixeles: Array(32).fill("#d31383ff") } };
        function measure(ajuste) {
          const modelo = { pantalla: root, raiz: { tipo: "FrameLayout", fondo: "#ffffff", rect: root,
            hijos: [{ ...v, imagenAjuste: ajuste }] } };
          const p = pintarModelo(canvas, modelo, { ancho: 100, alto: 100 });
          if (!p?.valida) throw new Error("invalid fixture");
          const bytes = canvas.getContext("2d").getImageData(0, 0, 100, 100).data;
          let x0 = 100, y0 = 100, x1 = -1, y1 = -1, n = 0;
          for (let i = 0; i < 10000; i++) {
            const j = i * 4, x = i % 100, y = Math.floor(i / 100);
            if (bytes[j] !== 211 || bytes[j+1] !== 19 || bytes[j+2] !== 131 || bytes[j+3] !== 255) continue;
            x0 = Math.min(x0, x); y0 = Math.min(y0, y); x1 = Math.max(x1, x); y1 = Math.max(y1, y); ++n;
          }
          return [x0, y0, x1, y1, n];
        }
        return [measure("fitCenter"), measure(undefined), measure("centerCrop")];
      });
      assert.deepEqual(result, [[14, 22, 37, 33, 288], [22, 26, 29, 29, 32], [22, 26, 29, 29, 32]],
        "Only declared fitCenter expands to the padded content bounds; hasTouch=" + hasTouch);
      await ctx.close();
    }
    console.log("CHROMIUM_IMAGE_FIT_CENTER_PADDED_PIXELS_OK desktop+touch");
  } finally {
    await browser?.close();
    server.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
