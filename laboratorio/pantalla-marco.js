const presets = Object.freeze({
  "360x640": Object.freeze({ancho: 360, alto: 640}),
  "411x823": Object.freeze({ancho: 411, alto: 823}),
});
const clave = "apkc-laboratorio:tamano-marco";
const base = presets["360x640"];

export function medidasMarcoValidas(ancho, alto) {
  return Number.isInteger(ancho) && ancho >= 200 && ancho <= 1600 &&
    Number.isInteger(alto) && alto >= 240 && alto <= 2000;
}

export function crearControlMarco(contenedor, cambiar, almacenamiento) {
  if (!almacenamiento) {
    try { almacenamiento = globalThis.sessionStorage; } catch {}
  }
  let medidas = base;
  try {
    const previa = JSON.parse(almacenamiento?.getItem(clave) || "null");
    if (medidasMarcoValidas(previa?.ancho, previa?.alto)) medidas = previa;
  } catch {}
  function aplicar(ancho, alto) {
    if (!medidasMarcoValidas(ancho, alto)) return false;
    medidas = {ancho, alto};
    try { almacenamiento?.setItem(clave, JSON.stringify(medidas)); } catch {}
    cambiar();
    return true;
  }
  if (contenedor) {
    const doc = contenedor.ownerDocument;
    const nodo = (tag, texto) => {
      const e = doc.createElement(tag);
      if (texto) e.textContent = texto;
      return e;
    };
    const etiqueta = nodo("label", "Tamaño del marco");
    const select = nodo("select");
    select.id = "tamano-marco";
    select.setAttribute("aria-label", "Tamaño del marco");
    select.setAttribute("aria-describedby", "tamano-marco-ayuda");
    for (const [valor, texto] of [["360x640","360 × 640"],["411x823","411 × 823"],["personalizado","Personalizado"]]) {
      const opcion = nodo("option", texto);
      opcion.value = valor;
      select.append(opcion);
    }
    const ayuda = nodo("small", "Ajusta la vista sin reiniciar. No cambia la resolución de la app.");
    ayuda.id = "tamano-marco-ayuda";
    const formulario = nodo("form");
    formulario.id = "marco-personalizado";
    const campo = (titulo, eje, min, max) => {
      const l = nodo("label", titulo);
      const e = nodo("input");
      e.type = "number"; e.name = eje; e.min = String(min); e.max = String(max); e.step = "1"; e.required = true;
      e.value = String(medidas[eje]);
      l.append(e);
      formulario.append(l);
      return e;
    };
    const x = campo("Ancho", "ancho", 200, 1600);
    const y = campo("Alto", "alto", 240, 2000);
    const guardar = nodo("button", "Aplicar");
    guardar.type = "submit"; guardar.className = "previa-control";
    formulario.append(guardar);
    const estado = nodo("small");
    estado.setAttribute("role","status");
    formulario.append(estado);
    const modo = `${medidas.ancho}x${medidas.alto}`;
    select.value = Object.hasOwn(presets, modo) ? modo : "personalizado";
    formulario.hidden = select.value !== "personalizado";
    select.addEventListener("change", () => {
      const personalizada = select.value === "personalizado";
      formulario.hidden = !personalizada;
      estado.textContent = "";
      x.value = String(medidas.ancho); y.value = String(medidas.alto);
      if (Object.hasOwn(presets, select.value)) {
        const p = presets[select.value];
        aplicar(p.ancho, p.alto);
      }
    });
    formulario.addEventListener("submit", (e) => {
      e.preventDefault();
      estado.textContent = aplicar(x.valueAsNumber, y.valueAsNumber)
        ? "Tamaño aplicado" : "Usa valores enteros dentro de los límites.";
    });
    etiqueta.append(select);
    contenedor.replaceChildren(etiqueta, ayuda, formulario);
  }
  return { medida: () => ({ancho: medidas.ancho, alto: medidas.alto}) };
}
