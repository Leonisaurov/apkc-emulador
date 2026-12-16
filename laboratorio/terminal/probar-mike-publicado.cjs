"use strict";
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const {chromium} = require("playwright");

const [origin, jar] = process.argv.slice(2);
assert(jar && /^http:\/\/127\.0\.0\.1:\d+$/.test(origin),
  "usage: http://127.0.0.1:port /path/to/MikesTextAdventure.jar");
const digest = crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex");
assert.equal(digest, "a50eb578ec369ba0b710dd00f4194efb372ed9e8b0cfb370156fee56926e0f5d");

(async () => {
  const browser = await chromium.launch({executablePath: process.env.CHROME || undefined,
    args: ["--disable-background-networking"]});
  try {
    const page = await browser.newPage({viewport: {width: 425, height: 825}, isMobile: true, hasTouch: true});
    const unexpected = [];
    page.on("websocket", socket => unexpected.push(socket.url()));
    page.on("pageerror", error => unexpected.push(error.message));
    await page.route("**/*", route => {
      const request = route.request();
      if (request.method() === "GET" && request.url().startsWith(origin + "/java-desktop/") &&
          request.postData() === null) return route.continue();
      unexpected.push(request.method() + " " + request.url());
      return route.abort();
    });
    await page.goto(origin + "/java-desktop/");
    await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local", {exact: true}).setInputFiles(jar);
    await page.getByRole("button", {name: "Abrir consola", exact: true}).tap();
    await page.waitForFunction(() => /APKC_LOCAL_JAR_(STARTED_AS_UID_1000|REJECTED)/.test(window.serial || ""),
      null, {timeout: 200_000});
    const serial = await page.evaluate(() => window.serial || "");
    for (const required of ["NIC_FREE", "CD_READ_ONLY", "SHA256 " + digest, "UID_CAPS_GUARD_OK",
      "LOCAL_LIBRARIES 0", "STARTED_AS_UID_1000"])
      assert(serial.includes("APKC_LOCAL_JAR_" + required), required);
    const expect = text => page.waitForFunction(want =>
      document.querySelector(".apkc-terminal-grid")?.innerText.includes(want), text, {timeout: 45_000});
    const enter = () => page.locator("#terminal-enter").tap();
    const send = async command => {
      await page.getByLabel("Escribir en la consola", {exact: true}).fill(command);
      await page.getByRole("button", {name: "Enviar texto", exact: true}).tap();
      await enter();
    };
    await expect("1. NEW");
    await send("1");
    await expect("You awake in a strange room");
    await expect("Press Enter...");
    await enter();
    await expect("Command:");
    await send("EXAMINE ROOM");
    await expect("dark wood floor");
    await send("EXIT");
    await page.getByText("La consola Java terminó. Código: 0.", {exact: true}).waitFor({timeout: 45_000});
    assert.deepEqual(unexpected, []);
    console.log("APKC_OFFICIAL_MIKES_TEXT_ADVENTURE_NEW_EXAMINE_EXIT_OK", digest);
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
