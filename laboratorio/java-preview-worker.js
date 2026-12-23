"use strict";
const LIMIT = 16 * 1024 * 1024;

self.onmessage = async ({data}) => {
  const file = data instanceof Blob ? data : data?.file;
  const useX11 = !(data instanceof Blob) && data?.useX11 === true;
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
      const result = execute(bytes, useX11 === true);
      if (result.swing?.interactive) {
        self.onmessage = ({data}) => {
          if (data === "click" && !result.swing.slider && !result.swing.textField && !result.swing.combo && !result.swing.list) self.postMessage(click());
          if (result.swing.textField && data?.kind === "textField" && typeof data.text === "string" && typeof data.submit === "boolean" && new TextEncoder().encode(data.text).length <= 160) self.postMessage(click(data.text,data.submit));
          if(result.swing.list && data?.kind==="list" && Number.isInteger(data.value) && data.value>=0 && data.value<16) self.postMessage(click("list",data.value));
          if(result.swing.combo && data?.kind==="combo" && Number.isInteger(data.value) && data.value>=-1 && data.value<16) self.postMessage(click("combo",data.value));
          if (result.swing.slider && data?.kind === "slider" && Number.isInteger(data.value) && data.value >= -2147483648 && data.value <= 2147483647) self.postMessage(click(data.value));
        };
      }
      if (result.x11) {
        self.onmessage = ({data}) => {
          if(result.list && data?.kind==="list" && Number.isInteger(data.value) && data.value>=0 && data.value<16) {self.postMessage(click("list",data.value));return;}
          if(result.combo && data?.kind==="combo" && Number.isInteger(data.value) && data.value>=0 && data.value<16) {self.postMessage(click("combo",data.value));return;}
          if (result.textField && data?.kind==="textField" && typeof data.text==="string" && typeof data.submit==="boolean" && new TextEncoder().encode(data.text).length<=160) { self.postMessage(click(data.text,data.submit)); return; }
          if (data && typeof data.kind === "string" && Number.isInteger(data.x) && Number.isInteger(data.y) &&
              Math.abs(data.x) <= 2048 && Math.abs(data.y) <= 2048) {
            self.postMessage(click(data.kind, data.x, data.y));
          }
        };
      }
      self.postMessage(result);
    };
    await go.run(instance);
  } catch (error) {
    self.postMessage({error: error.message});
  }
};
