"use strict";
const LIMIT = 16 * 1024 * 1024;

self.onmessage = async ({data: file}) => {
  self.onmessage = null; // One execution, one Worker.
  try {
    if (!(file instanceof Blob) || file.size < 1 || file.size > LIMIT) {
      throw new Error("Selecciona un JAR de hasta 16 MiB.");
    }
    importScripts("wasm_exec.js");
    const go = new Go();
    const response = await fetch("java-preview.wasm", {mode: "same-origin", redirect: "error"});
    if (!response.ok) throw new Error("No se encontró el motor Java del laboratorio.");
    const {instance} = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
    const bytes = new Uint8Array(await file.arrayBuffer());
    self.runJavaSEPreview = (execute, click) => {
      const result = execute(bytes);
      if (result.swing?.interactive) {
        self.onmessage = ({data}) => {
          if (data === "click") self.postMessage(click());
        };
      }
      self.postMessage(result);
    };
    await go.run(instance);
  } catch (error) {
    self.postMessage({error: error.message});
  }
};
