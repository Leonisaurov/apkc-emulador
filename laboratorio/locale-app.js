// Only locales supported by the same Studio runtime. Empty preserves the APK's
// base resources; do not infer a guest locale from navigator or the host UI.
const opciones = Object.freeze([
  ["", "Predeterminado"], ["es", "Español"], ["es-MX", "Español (México)"],
]);
const clave = "apkc-laboratorio:locale-app";
export function argumentosLocaleApp(valor) {
  return typeof valor === "string" && opciones.some(([id]) => id !== "" && id === valor)
    ? ["--locale", valor] : [];
}

export function crearControlLocaleApp(contenedor, almacenamiento) {
  if (!almacenamiento) {
    try { almacenamiento = globalThis.sessionStorage; } catch { /* session storage optional */ }
  }
  let preferencia = "";
  try { preferencia = argumentosLocaleApp(almacenamiento?.getItem(clave))[1] || ""; } catch {}
  if (contenedor) {
    const doc = contenedor.ownerDocument;
    const etiqueta = doc.createElement("label");
    etiqueta.className = "previa-control-campo";
    const titulo = doc.createElement("span");
    titulo.textContent = "Idioma de la app";
    const select = doc.createElement("select");
    select.id = "idioma-app";
    select.setAttribute("aria-label", "Idioma de la app");
    select.setAttribute("aria-describedby", "idioma-app-ayuda");
    for (const [valor, texto] of opciones) {
      const option = doc.createElement("option");
      option.value = valor;
      option.textContent = texto;
      select.append(option);
    }
    const ayuda = doc.createElement("small");
    ayuda.id = "idioma-app-ayuda";
    ayuda.textContent = "Aplica al abrir o reiniciar. No cambia el idioma de esta página.";
    select.value = preferencia;
    select.addEventListener("change", () => {
      preferencia = argumentosLocaleApp(select.value)[1] || "";
      select.value = preferencia;
      try { almacenamiento?.setItem(clave, preferencia); } catch {}
    });
    etiqueta.append(titulo, select);
    contenedor.replaceChildren(etiqueta, ayuda);
  }
  return { argumentos: () => argumentosLocaleApp(preferencia) };
}
