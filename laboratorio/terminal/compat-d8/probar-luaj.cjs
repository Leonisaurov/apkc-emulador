"use strict";
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const [origin, bundles] = process.argv.slice(2);
assert(bundles && /^http:\/\/127\.0\.0\.1:\d+$/.test(origin),
  "usage: http://127.0.0.1:port /path/to/output-from-check-luaj.sh");
const app = path.join(bundles, "app.jar");
const upstream = path.join(bundles, "luaj.jar");
const digest = file => crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex");
assert.equal(digest(upstream), "9b1f0a3e8f68427c6d74c2bf00ae0e6dbfce35994d3001fed4cef6ecda50be55");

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
  const pulse = setInterval(() => info().then(s => console.log("LUAJ_PROGRESS", s.status)).catch(() => {}), 15000);
  const waitRow = (needle, exact = false) => page.waitForFunction(({ value, exact }) =>
    Array.from(document.querySelectorAll(".apkc-terminal-row"))
      .some(row => {
        const content = row.textContent.trim().replace(/\s+/g, " ");
        return exact ? content === value || content === "> " + value : content.includes(value);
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
    await page.getByLabel("Bibliotecas JAR (opcional)", { exact: true }).setInputFiles(upstream);
    await page.getByRole("button", { name: "Abrir consola", exact: true }).tap();
    await page.waitForFunction(() => {
      const status = document.querySelector("#status")?.textContent ?? "";
      return status.startsWith("El entorno aislado rechazó") || status.startsWith("La consola Java terminó")
        || document.querySelector(".apkc-terminal-grid")?.textContent.includes("> ");
    }, undefined, { timeout: 220000 });

    const observed = await info();
    for (const marker of ["APKC_LOCAL_JAR_NIC_FREE", "APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_SHA256 " + digest(app), "APKC_LOCAL_JAR_UID_CAPS_GUARD_OK",
      "APKC_LOCAL_JAR_LOCAL_LIBRARIES 1", "APKC_LOCAL_JAR_STARTED_AS_UID_1000", "APKC_LOCAL_JAR_CONTROLLING_TTY_READY"]) {
      assert(observed.serial.includes(marker), marker);
    }
    assert.equal(await page.locator("#openjdk").isVisible(), false);
    await line('print("APKC-LUA-COROUTINE", coroutine.resume(coroutine.create(function() return 6*7 end)))');
    await waitRow("APKC-LUA-COROUTINE true 42", true);
    await line('print(("lua"):upper(), string.reverse("abc"))');
    await waitRow("LUA cba", true);
    await line("os.exit(0)");
    await page.getByText("La consola Java terminó. Código: 0.", { exact: true }).waitFor({ timeout: 35000 });
    await page.waitForFunction(() => window.vm === null);
    assert.equal(await page.locator("#terminal-input").isVisible(), false);
    await waitRow("LUA cba", true);
    assert.deepEqual([errors, blocked], [[], []]);
    console.log("APKC_OFFICIAL_LUAJ_301_CHILD_JAR_REPL_PTY_COROUTINE_TEXT_EXIT0_OK", digest(upstream));
  } catch (error) {
    console.error("LUAJ_FAIL", await info().catch(() => ({ status: "browser page unavailable" })), errors, blocked);
    throw error;
  } finally {
    clearInterval(pulse);
    await browser.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
