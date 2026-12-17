// Android designer component. The simulator does not mount it automatically.
// Host owns files, active document, selections, canvas and writes. This module
// consumes snapshots and returns results; it does not open project storage.
import { modeloDeLayout } from "./vista-xml.mjs";
import { crearGeometriaAndroid } from "./geometria.mjs";

export * from "./vista-xml.mjs";
export * from "./layout-editor.mjs";
export * from "./xml-editor.mjs";
export * from "./autocompletado-datos.mjs";
export { crearGeometriaAndroid, resumenEjecucion, menuDeModelo } from "./geometria.mjs";

export function crearDisenoAndroid(render, { pantalla } = {}) {
  const geometria = crearGeometriaAndroid(render, pantalla);
  if (typeof render.pintarModelo !== "function") throw new TypeError("Falta el pintor Android");
  function prepararLayout(xml, opciones = {}) {
    return modeloDeLayout(xml, {
      pantalla, medirHoja: render.medirEtiquetaDelLayout, ...opciones,
    });
  }
  function pintarLayout(canvas, xml, opciones) {
    const resultado = prepararLayout(xml, opciones);
    // The host can keep its last good frame and show diagnostics on malformed XML.
    if (!resultado.ok) return resultado;
    return { ...resultado, pintado: render.pintarModelo(canvas, resultado.modelo) };
  }
  return Object.freeze({ ...geometria, modeloDeLayout: prepararLayout, pintarLayout });
}
