"use strict";
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const { chromium } = require("playwright");

const [origin, app] = process.argv.slice(2);
assert(app && /^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const digest = file => crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
assert.equal(fs.statSync(app).size,809991);
assert.equal(digest(app),'cde9f637c75ef9fb5327b600388722860801b108c80646e6d2a24081a9f880ef');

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
  const pulse = setInterval(() => info().then(s => console.log("LICENSE3J_PROGRESS", s.status)).catch(() => {}), 15000);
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
    await page.getByRole("button", { name: "Abrir consola", exact: true }).tap();
    await page.waitForFunction(() => {
      const status = document.querySelector("#status")?.textContent ?? "";
      return status.startsWith("El entorno aislado rechazó") || status.startsWith("La consola Java terminó")
        || document.querySelector(".apkc-terminal-grid")?.textContent.includes("L3j>");
    }, undefined, { timeout: 220000 });

    const observed = await info();
    for (const marker of ["APKC_LOCAL_JAR_NIC_FREE", "APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_SHA256 " + digest(app), "APKC_LOCAL_JAR_UID_CAPS_GUARD_OK",
      "APKC_LOCAL_JAR_LOCAL_LIBRARIES 0", "APKC_LOCAL_JAR_STARTED_AS_UID_1000", "APKC_LOCAL_JAR_CONTROLLING_TTY_READY"]) {
      assert(observed.serial.includes(marker), marker);
    }
    assert.equal(await page.locator("#openjdk").isVisible(), false);
    await line("help");
    await waitRow("Available commands:");
    await waitRow("No license in memory");
    await line("dumpLicense");
    await page.waitForFunction(()=>document.querySelector(".apkc-terminal-grid")?.textContent.includes("dumpLicense"),null,{timeout:35000});
    await line("exit");
    await page.getByText("La consola Java terminó. Código: 0.", { exact: true }).waitFor({ timeout: 55000 });
    await page.waitForFunction(() => window.vm === null);
    assert.equal(await page.locator("#terminal-input").isVisible(), false);
    assert.deepEqual([errors, blocked], [[], []]);
    console.log("APKC_OFFICIAL_LICENSE3J_REPL_PTY_HELP_EMPTY_EXIT0_OK", digest(app));
  } catch (error) {
    console.error("LICENSE3J_FAIL", await info().catch(() => ({ status: "browser page unavailable" })), errors, blocked);
    throw error;
  } finally {
    clearInterval(pulse);
    await browser.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
