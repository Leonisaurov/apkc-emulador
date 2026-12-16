"use strict";
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const { chromium } = require("playwright");

const [origin, app, mode="ide"] = process.argv.slice(2);
assert(["ide","unix"].includes(mode));
assert(app && /^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const digest = file => crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
assert.equal(fs.statSync(app).size,49643);
assert.equal(digest(app),'bf19ea6fa688166604362a6daae4e03f869c0087e1864f9dc73bce920d900318');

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
  const pulse = setInterval(() => info().then(s => console.log("DRAGON_PROGRESS", s.status)).catch(() => {}), 15000);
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
        || document.querySelector(".apkc-terminal-grid")?.textContent.trim().length>10;
    }, undefined, { timeout: 220000 });

    const observed = await info();
    for (const marker of ["APKC_LOCAL_JAR_NIC_FREE", "APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_SHA256 " + digest(app), "APKC_LOCAL_JAR_UID_CAPS_GUARD_OK",
      "APKC_LOCAL_JAR_LOCAL_LIBRARIES 0", "APKC_LOCAL_JAR_STARTED_AS_UID_1000", "APKC_LOCAL_JAR_CONTROLLING_TTY_READY"]) {
      assert(observed.serial.includes(marker), marker);
    }
    assert.equal(await page.locator("#openjdk").isVisible(), false);
    await waitRow("Unix terminal eller Windows CMD [2]");
    if(mode==="unix"){
      await line("2");
      await page.getByText("La consola Java terminó. Código: 1.",{exact:true}).waitFor({timeout:35000});
      await waitRow('program "clear": error=2, No such file or directory');
    }else{
      await line("1");
      await waitRow("Välkommen till DragonTreasure");
      await line("DotProbe");
      await waitRow("Grottöppningen är öster.");
      await line("o");
      await waitRow("(Du befinner dig i rum nummer 1)");
      await line("o");
      await waitRow("(Du befinner dig i rum nummer 2)");
      await waitRow("Du ser en nyckel på golvet.");
      await line("p");
      await waitRow("Du tar upp en nyckel");
      await waitRow("En nyckel som öppnar rum nummer 6");
      await line("x");
      await page.getByText("La consola Java terminó. Código: 0.",{exact:true}).waitFor({timeout:35000});
      await waitRow("Slutstatistik");
      await waitRow("Namn: DotProbe");
    }
    await page.waitForFunction(()=>window.vm===null);
    assert.equal(await page.locator("#terminal-input").isVisible(),false);
    assert.deepEqual([errors, blocked], [[], []]);
    console.log(mode==="ide"?"APKC_DRAGON_TREASURE_REAL_PTY_ROOM1_ROOM2_KEY_EXIT0_OK":"APKC_DRAGON_TREASURE_UNIX_CLEAR_MISSING_EXIT1",digest(app));
  } catch (error) {
    console.error("DRAGON_FAIL", await info().catch(() => ({ status: "browser page unavailable" })), errors, blocked);
    throw error;
  } finally {
    clearInterval(pulse);
    await browser.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
