// Only locales supported by the same Studio runtime. Empty preserves the APK's
// base resources; do not infer a guest locale from navigator or the host UI.
const opciones = Object.freeze([
  ["", "Predeterminado"], ["es", "Español"], ["es-MX", "Español (México)"],
]);
const clave = "apkc-laboratorio:locale-app";
export function localeAppValido(valor) {
  return typeof valor === "string" && opciones.some(([id]) => id === valor);
}
export function argumentosLocaleApp(valor) {
  return typeof valor === "string" && opciones.some(([id]) => id !== "" && id === valor)
    ? ["--locale", valor] : [];
}

export function crearControlLocaleApp(contenedor, almacenamiento, {id="idioma-app"}={}) {
  if (!almacenamiento) {
    try { almacenamiento = globalThis.sessionStorage; } catch { /* session storage optional */ }
  }
  let preferencia = "", select=null, ayuda=null;
  try { preferencia = argumentosLocaleApp(almacenamiento?.getItem(clave))[1] || ""; } catch {}
  if (contenedor) {
    const doc = contenedor.ownerDocument;
    const etiqueta = doc.createElement("label");
    etiqueta.className = "previa-control-campo";
    const titulo = doc.createElement("span");
    titulo.textContent = "Idioma de la app";
    select = doc.createElement("select");
    select.id = id;
    select.setAttribute("aria-label", "Idioma de la app");
    select.setAttribute("aria-describedby", id+"-ayuda");
    for (const [valor, texto] of opciones) {
      const option = doc.createElement("option");
      option.value = valor;
      option.textContent = texto;
      select.append(option);
    }
    ayuda = doc.createElement("small");
    ayuda.id = id+"-ayuda";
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
  return {
    argumentos: () => argumentosLocaleApp(preferencia),
    valor: () => preferencia,
    actualizar(ocupado,actual=null) {
      if(select) select.disabled=!!ocupado;
      if(ayuda){
        const texto=opciones.find(([v])=>v===(actual==="default"?"":actual))?.[1];
        ayuda.textContent="Aplica al abrir o reiniciar. No cambia el idioma de esta página."+
          (texto?" Actual: "+texto+".":"");
      }
    },
  };
}
