// Chromium pixel checks for authored adapter-shaped lists, including empty and single results.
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
        const root = { x: 0, y: 0, ancho: 160, alto: 120 };
        const row = (y, color, imagen) => ({
          tipo: "LinearLayout", rect: { x: 0, y, ancho: 160, alto: 32 }, hijos: [
            { tipo: "ImageView", id: "id/app_icon", imagen, rect: { x: 2, y: y+4, ancho: 24, alto: 24 } },
            { tipo: "TextView", texto: "MMMM", color, tamTexto: "20sp",
              rect: { x: 39, y: y+3, ancho: 111, alto: 27 } },
          ],
        });
        function measure(background, rowColor) {
          const model = { pantalla: root, raiz: { tipo: "FrameLayout", fondo: "#ffffff", rect: root,
            hijos: [{ tipo: "ListView", fondo: background, rect: { x: 0, y: 16, ancho: 160, alto: 64 },
              hijos: [row(16, rowColor), row(48, rowColor)] }] } };
          const rendered = pintarModelo(canvas, model, { ancho: 160, alto: 120 });
          const ctx = canvas.getContext("2d");
          const sample = (x,y) => [...ctx.getImageData(x,y,1,1).data].slice(0,3);
          const data = ctx.getImageData(42,19,86,26).data;
          let explicit = 0, legacy = 0;
          for (let i = 0; i < data.length; i += 4) {
            if (data[i] === 48 && data[i+1] === 50 && data[i+2] === 58) explicit++;
            if (data[i] === 238 && data[i+1] === 238 && data[i+2] === 238) legacy++;
          }
          return { row: sample(150,22), separator: sample(150,47), outside: sample(150,90),
            explicit, legacy, color: rendered.lista?.fondo };
        }
        function measureSparse(count, imagen) {
          const model = { pantalla: root, ejecucion: {}, raiz: { tipo: "FrameLayout", fondo: "#ffffff",
            rect: root, hijos: [{ tipo: "ListView", fondo: "#333333",
              rect: { x: 0, y: 16, ancho: 160, alto: 104 },
              hijos: count ? [row(16, "#eeeeee", imagen)] : [] }] } };
          const rendered = pintarModelo(canvas, model, { ancho: 160, alto: 120 });
          const ctx = canvas.getContext("2d");
          const sample = (x,y) => [...ctx.getImageData(x,y,1,1).data].slice(0,3);
          const blank = ctx.getImageData(0,49,160,71).data;
          let phantom = 0;
          for (let i = 0; i < blank.length; i += 4) {
            if (blank[i] !== 51 || blank[i+1] !== 51 || blank[i+2] !== 51) phantom++;
          }
          return { filas: rendered.lista?.filas ?? 0, phantom,
            synthesized: rendered.sintesis.filas, pixelIcon: sample(14,32) };
        }
        // El contenido tiene su propio fondo oscuro; el decor y el ListView no
        // deben taparlo con un blanco ni con el gris de otra aplicación.
        function measureInherited(count) {
          const rows = Array.from({length:count}, (_,i) => row(22+i*32, "#eeeeee"));
          const model = { pantalla: root, ejecucion: {}, raiz: { tipo: "LinearLayout",
            fondo: "#223344", rect: root, hijos: [{ tipo: "ListView",
              rect:{x:0,y:22,ancho:160,alto:98}, hijos:rows }] } };
          pintarModelo(canvas, model, {ancho:160,alto:120});
          const ctx = canvas.getContext("2d");
          const pix = (x,y) => [...ctx.getImageData(x,y,1,1).data].slice(0,3);
          let foreground = 0;
          const data = ctx.getImageData(39,25,105,28).data;
          for (let i=0; i<data.length; i+=4) {
            if (data[i]===238 && data[i+1]===238 && data[i+2]===238) foreground++;
          }
          return { outside:pix(155,8), list:pix(155,34), below:pix(155,110), foreground };
        }
        function measureDialog(legacy, stock = false, declared = false) {
          const rect=(x,y,ancho,alto)=>({x,y,ancho,alto});
          const action={tipo:"ImageView",idRef:"0x7f02000b",
            iconoSistema:stock, imagen:!stock || declared ? {ancho:1,alto:1,pixeles:["#ff7700ff"]} : undefined,visible:true,oyente:true,rect:rect(87,10,24,24)};
          const contenido={ancho:120,alto:44,raiz:{tipo:"LinearLayout",fondo:"#223344",
            visible:true,rect:rect(0,0,120,44),hijos:[
              {tipo:"TextView",texto:"Nombre",color:"#eeeeee",visible:true,rect:rect(4,4,75,35)},action
            ]}};
          const dialogo=legacy?{titulo:"Normal",botones:[{tipo:"positivo",texto:"OK"}]}:
            {contenido,botones:[{tipo:"vista-7f02000b",texto:"Acción"}]};
          const model={pantalla:root,raiz:{tipo:"LinearLayout",fondo:"#ffffff",rect:root},dialogo};
          const out=pintarModelo(canvas,model,{ancho:160,alto:120});
          const ctx=canvas.getContext("2d");
          const z=out.dialogo?.zonas?.[0];
          const sample=(x,y)=>[...ctx.getImageData(x,y,1,1).data].slice(0,3);
          return {id:z?.id,ancho:z?.ancho,alto:z?.alto,
            modal:sample(22,39), art:z&&sample(Math.floor(z.x+z.ancho/2),Math.floor(z.y+z.alto/2)),
            ...(stock && z ? { tienePaleta: [...Array(15)].some((_, i) => {
              const p = sample(z.x+4, z.y+4+i); return p[0]===71 && p[1]===93 && p[2]===146;
            }) } : {})};
        }
        const icono = { ancho: 8, alto: 8, pixeles: Array(64).fill("#24ab42ff") };
        return [measure("#f6e8c0", "#30323a"), measure(undefined, "#30323a"), measure(undefined,undefined),
          measureSparse(0), measureSparse(1), measureSparse(1, icono), ...[0,1,2].map(measureInherited), measureDialog(false), measureDialog(true), measureDialog(false,true), measureDialog(false,true,true)];
      });
      assert.deepEqual(result[0].row,[246,232,192],"explicit list background pixel");
      assert.deepEqual(result[0].separator,[234,220,180],"separator against declared background");
      assert.deepEqual(result[0].outside,[255,255,255],"no list color spill below explicit bounds");
      assert.ok(result[0].explicit > 25 && result[0].legacy === 0,"declared ink on styled list");
      assert.ok(result[1].explicit > 25 && result[1].legacy < 25,"declared ink even without explicit list background");
      assert.ok(result[2].legacy > 25 && result[2].explicit === 0 && result[2].color === "#333333",
        "unconfigured list keeps legacy fallback");
      assert.deepEqual(result[3], { filas: 0, phantom: 0, synthesized: 0,
        pixelIcon: [51,51,51] }, "empty runtime lists contain no synthetic marks");
      assert.equal(result[4].filas, 1, "singleton receives real list rendering");
      assert.equal(result[4].phantom, 0, "space below a singleton is blank");
      assert.equal(result[4].synthesized, 0, "singleton cannot fabricate rows");
      assert.notDeepEqual(result[4].pixelIcon, [51,51,51], "default icon instead of a blank item");
      assert.deepEqual(result[5].pixelIcon, [36,171,66], "the declared drawable takes precedence");
      for (const [count, colors] of result.slice(6,9).entries()) {
        assert.deepEqual(colors.outside, [34,51,68], "activity content color");
        assert.deepEqual(colors.list, [34,51,68], "transparent list inherits actual content color");
        assert.deepEqual(colors.below, [34,51,68], "list never extends its fallback over the content");
        assert.ok(count ? colors.foreground > 25 : colors.foreground === 0, "declared text stays distinct and empty has no rows");
      }
      assert.deepEqual(result[9],{id:"dialogo/vista-7f02000b",ancho:24,alto:24,
        modal:[34,51,68],art:[255,119,0]},"native custom panel owns colors, artwork and hit box");
      assert.equal(result[10].id,"dialogo/positivo","AlertDialog keeps its built-in button path");
      assert.equal(result[11].tienePaleta,true,"dialog paints the pinned AOSP default without a list heuristic");
      assert.deepEqual(result[12].art,[255,119,0],"declared/native drawable takes precedence even over an inconsistent stock marker");
      await context.close();
    }
    console.log("CHROMIUM_LIST_DECLARED_STYLE_PIXELS_OK desktop+touch");
  } finally {
    await browser?.close();
    server.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
