import {tamanosAndroid as presets, tamanoAndroidValido, presetTamanoAndroid, montarSelectorTamanoAndroid} from "./shared-emulator.mjs";
const clave = "apkc-laboratorio:tamano-marco";
const base = presets["360x640"];

export const medidasMarcoValidas = tamanoAndroidValido;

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
    for (const [valor, texto] of [...Object.keys(presets).map(id => [id,id.replace("x"," × ")]),["personalizado","Personalizado"]]) {
      const opcion = nodo("option", texto);
      opcion.value = valor;
      select.append(opcion);
    }
    const ayuda = nodo("small", "Ajusta la vista sin reiniciar. No cambia la resolución de la app.");
    ayuda.id = "tamano-marco-ayuda";
    const formulario = nodo("form");
    formulario.id = "marco-personalizado";
    const campo = (titulo, eje) => {
      const l = nodo("label", titulo);
      const e = nodo("input");
      e.type = "number"; e.name = eje; e.required = true;
      e.value = String(medidas[eje]);
      l.append(e);
      formulario.append(l);
      return e;
    };
    const x = campo("Ancho", "ancho");
    const y = campo("Alto", "alto");
    const guardar = nodo("button", "Aplicar");
    guardar.type = "submit"; guardar.className = "previa-control";
    formulario.append(guardar);
    const estado = nodo("small");
    estado.setAttribute("role","status");
    formulario.append(estado);
    select.value = presetTamanoAndroid(medidas);
    formulario.hidden = select.value !== "personalizado";
    montarSelectorTamanoAndroid({select, personalizada:formulario, ancho:x, alto:y, estado, ayuda,
      confirmar:formulario, medida:()=>medidas, aplicar:m=>aplicar(m.ancho,m.alto)});
    etiqueta.append(select);
    contenedor.replaceChildren(etiqueta, ayuda, formulario);
  }
  return { medida: () => ({ancho: medidas.ancho, alto: medidas.alto}) };
}
