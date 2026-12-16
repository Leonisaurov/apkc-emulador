"use strict";
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const [origin, bundles] = process.argv.slice(2);
assert(bundles && /^http:\/\/127\.0\.0\.1:\d+$/.test(origin),
  "usage: http://127.0.0.1:port /path/to/guest-input-from-check.sh");
const app = path.join(bundles, "app.jar");
const bsh = path.join(bundles, "beanshell.jar");
const digest = file => crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex");
assert.equal(digest(bsh), "f6f9495bfc8ce9217d7e7c43cb669edc4d16e9837c9a1e0d9997d6aa8760f202");

(async () => {
  const browser = await chromium.launch({
    executablePath: process.env.CHROME || undefined,
    args: ["--disable-background-networking"],
  });
  const page = await browser.newPage({ viewport: { width: 425, height: 825 }, isMobile: true, hasTouch: true });
  const blocked = [], errors = [];
  page.on("pageerror", e => errors.push(e.message));
  page.on("websocket", socket => blocked.push(socket.url()));
  await page.route("**/*", route => {
    const q = route.request();
    if (q.method() === "GET" && q.url().startsWith(origin + "/java-desktop/") && q.postData() === null)
      return route.continue();
    blocked.push(q.method() + " " + q.url());
    return route.abort();
  });
  const info = () => page.evaluate(() => ({
    status: document.querySelector("#status")?.textContent,
    serial: (window.serial || "").slice(-1600),
    screen: document.querySelector(".apkc-terminal-grid")?.textContent,
  }));
  const pulse = setInterval(() => info().then(s => console.log("BEANSHELL_PROGRESS", s.status)).catch(() => {}), 15000);
  const waitRow = (needle, exact = false) => page.waitForFunction(({ value, exact }) =>
    Array.from(document.querySelectorAll(".apkc-terminal-row"))
      .some(row => {
        const content = row.textContent.trim();
        return exact ? content === value || content === "bsh % " + value : content.includes(value);
      }),
    { value: needle, exact }, { timeout: 35000 });
  const line = async value => {
    const field = page.getByLabel("Escribir en la consola", { exact: true });
    await field.fill(value);
    await page.getByRole("button", { name: "Enviar texto", exact: true }).tap();
    await page.locator("#terminal-enter").tap();
  };
  try {
    await page.goto(origin + "/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local", { exact: true }).setInputFiles(app);
    await page.getByLabel("Bibliotecas JAR (opcional)", { exact: true }).setInputFiles(bsh);
    await page.getByRole("button", { name: "Abrir consola", exact: true }).tap();
    await page.waitForFunction(() => {
      const status = document.querySelector("#status")?.textContent ?? "";
      return status.startsWith("El entorno aislado rechazó") || status.startsWith("La consola Java terminó")
        || document.querySelector(".apkc-terminal-grid")?.textContent.includes("bsh %");
    }, undefined, { timeout: 220000 });

    const observed = await info();
    for (const marker of ["APKC_LOCAL_JAR_NIC_FREE", "APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_SHA256 " + digest(app), "APKC_LOCAL_JAR_UID_CAPS_GUARD_OK",
      "APKC_LOCAL_JAR_LOCAL_LIBRARIES 1", "APKC_LOCAL_JAR_STARTED_AS_UID_1000", "APKC_LOCAL_JAR_CONTROLLING_TTY_READY"]) {
      assert(observed.serial.includes(marker), marker);
    }
    await waitRow("BeanShell 3.0.0");
    assert.equal(await page.locator("#openjdk").isVisible(), false);
    await line("int total=0;");
    await waitRow("$0 = 0I :int");
    await line("for(int i=1;i<=7;i++) total+=i;");
    await line('print("APKC_BSH_SUM " + total);');
    await waitRow("APKC_BSH_SUM 28", true);
    await line("int twice(int n) { return n * 2; }");
    await line('print("APKC_BSH_METHOD " + twice(total));');
    await waitRow("APKC_BSH_METHOD 56", true);
    await line('print("APKC_BSH_UTF8 México");');
    await waitRow("APKC_BSH_UTF8 México", true);
    if (process.env.APKC_BEANSHELL_SIXEL === "1") {
      // Input remains source text from the touch keyboard. BeanShell emits
      // the actual DCS and ST bytes, and the browser paints the guest output.
      await line(String.raw`print("\u001bP7;1q\"1;1;2;2#2;2;100;0;0@@\u001b\\");`);
      await page.waitForFunction(() => {
        const canvas = document.querySelector("canvas.apkc-terminal-image[aria-label='Imagen SIXEL']");
        return canvas?.width === 2 && canvas?.height === 2 &&
          Array.from(canvas.getContext("2d").getImageData(0, 0, 1, 1).data).join(",") === "255,0,0,255";
      }, undefined, { timeout: 35000 });
      console.log("APKC_BEANSHELL_REAL_PTY_SIXEL_RED_PIXEL_OK");
    }
    await line("exit();");
    await page.getByText("La consola Java terminó. Código: 0.", { exact: true }).waitFor({ timeout: 35000 });
    await page.waitForFunction(() => window.vm === null);
    assert.equal(await page.locator("#terminal-input").isVisible(), false);
    await waitRow("APKC_BSH_UTF8 México", true);
    assert.deepEqual([errors, blocked], [[], []]);
    console.log("APKC_OFFICIAL_BEANSHELL_30_CHILD_JAR_REPL_PTY_UTF8_EXIT0_OK", digest(bsh));
  } catch (error) {
    console.error("BEANSHELL_FAIL", await info().catch(() => ({ status: "browser page unavailable" })), errors, blocked);
    throw error;
  } finally {
    clearInterval(pulse);
    await browser.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
