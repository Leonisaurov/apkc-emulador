// Node fallback: executes the real dedicated-worker script, not the page DOM.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const {Worker} = require("node:worker_threads");

const [distArg, ...jars] = process.argv.slice(2);
assert(distArg && jars.length, "uso: node prueba-java-worker.cjs dist jar...");
// Adapt only browser platform IO. wasm_exec.js and the actual worker are unchanged.
const workerAdapter = `
const {parentPort, workerData} = require("node:worker_threads");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
globalThis.self = globalThis;
globalThis.crypto ??= require("node:crypto").webcrypto;
globalThis.postMessage = m => parentPort.postMessage(m);
globalThis.importScripts = file => {
  if (file !== "wasm_exec.js") throw Error("Unexpected script");
  vm.runInThisContext(fs.readFileSync(path.join(workerData, file), "utf8"));
};
globalThis.fetch = async (file, options) => {
  if (file !== "java-preview.wasm" || options.mode !== "same-origin" || options.redirect !== "error") {
    throw Error("Unexpected request");
  }
  return new Response(fs.readFileSync(path.join(workerData, file)));
};
vm.runInThisContext(fs.readFileSync(path.join(workerData, "java-preview-worker.js"), "utf8"));
parentPort.once("message", data => self.onmessage({data}));
`;

async function run(data) {
  const worker = new Worker(workerAdapter, {eval: true, workerData: path.resolve(distArg)});
  let timer;
  try {
    return await new Promise((resolve, reject) => {
      timer = setTimeout(() => reject(new Error("Worker timeout")), 12000);
      worker.once("message", resolve);
      worker.once("error", reject);
      worker.postMessage(data);
    });
  } finally {
    clearTimeout(timer);
    await worker.terminate();
  }
}
(async () => {
  for (const jar of jars) {
    assert.deepEqual(await run(new Blob([fs.readFileSync(jar)])), {output: "APKC_JAVA_SE=21\n"});
  }
  for (const invalid of [new Blob(["content not a ZIP"]), new Blob(), "not a Blob", new Blob([new Uint8Array((16 << 20) + 1)])]) {
    const result = await run(invalid);
    assert.equal(typeof result.error, "string");
    assert(!Object.hasOwn(result, "output"));
  }
  console.log("JAVA_PREVIEW_WORKER_OK");
})().catch(error => { console.error(error); process.exitCode = 1; });
