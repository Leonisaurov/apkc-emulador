/* Extracto Studio 7333393: hit-test y campos editables. */
import {rectsEscalados, escalaPara} from "./vendor/vista-previa.js";
const esItemDeMenu = (id) => String(id || "").startsWith("id/menu_");
const esUnidad = (r) => /^id\/drive_list:\d+$/.test(String(r?.idRef || ""));
const esFilaSintetica = (idRef) => /^(?:id\/[^:]+|0x[0-9a-f]+):\d+$/i.test(String(idRef || ""));
const TIPOS_CON_TECLADO = new Set(["EditText", "AutoCompleteTextView", "MultiAutoCompleteTextView", "TextInputEditText"]);
export function oyenteEnPunto(modelo, ancho, alto, x, y, desplazamiento = 0, desplazamientoX = 0, rectsPintados = null) {
  if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
  let elegido = null;
  for (const r of (rectsPintados || rectsEscalados(modelo, ancho, alto, null, desplazamiento, desplazamientoX))) {
    if (!r.oyente || !r.idRef) continue;
    if (x < r.x || y < r.y || x > r.x + r.ancho || y > r.y + r.alto) continue;
    if(r.clip && (x<r.clip.x||y<r.clip.y||x>=r.clip.x+r.clip.ancho||y>=r.clip.y+r.clip.alto))continue;
    const ganaAlMenu = esItemDeMenu(r.id) && elegido && esFilaSintetica(elegido.idRef);
    const filaNoRoba = esFilaSintetica(r.idRef) && elegido && esItemDeMenu(elegido.id);
    // Un selector de unidades visible es una capa sobre la lista de archivos.
    // El texto del botón no debe activar la fila situada detrás.
    if (esUnidad(elegido) && !esUnidad(r)) continue;
    if (esUnidad(r)) { elegido = r; continue; }
    if (filaNoRoba) continue;
    if (!elegido || ganaAlMenu || r.profundidad >= elegido.profundidad) elegido = r;
  }
  return elegido?.idRefPulsacion ? {...elegido,idRef:elegido.idRefPulsacion} : elegido;
}

// ¿Esta vista admite texto del usuario? Es la misma lista que el intérprete rechaza con `--escribir`
// sobre cualquier otro tipo; mantenerla aquí evita abrir un campo donde el aparato no dejaría teclear.
export function esEditableTexto(tipo) {
  return TIPOS_CON_TECLADO.has(String(tipo || ""));
}

// El texto propio de una vista editable, con el rect que recibió el toque como prueba de identidad.
// Solo cuenta el MISMO idRef y un tipo que admita teclado: un contenedor con el mismo idRef (o con
// cualquier otra clave `texto*`) no puede prestarle su texto al EditText. `textoDeNodo` sigue
// rigiendo la pintura; aquí se leen solo `texto` y `textoDinamico` del nodo tocado.
export function textoEditableDe(rect, nodo) {
  if (!rect || !nodo || nodo.idRef !== rect.idRef || !esEditableTexto(nodo.tipo)) return "";
  if (typeof nodo.textoDinamico === "string" && nodo.textoDinamico !== "") return nodo.textoDinamico;
  return typeof nodo.texto === "string" ? nodo.texto : "";
}

// La vista editable bajo un punto, en las mismas coordenadas lógicas que el pintor. Se elige la más
// profunda, como en `oyenteEnPunto`, para que un EditText dentro de un contenedor con listener se
// quede con el toque en vez de disparar el clic del padre.
export function editableEnPunto(modelo, ancho, alto, x, y, desplazamiento = 0, desplazamientoX = 0, rectsPintados = null) {
  if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
  let elegido = null;
  for (const r of (rectsPintados || rectsEscalados(modelo, ancho, alto, null, desplazamiento, desplazamientoX))) {
    if (!r.idRef || !esEditableTexto(r.tipo)) continue;
    if (x < r.x || y < r.y || x > r.x + r.ancho || y > r.y + r.alto) continue;
    if(r.clip && (x<r.clip.x||y<r.clip.y||x>=r.clip.x+r.clip.ancho||y>=r.clip.y+r.clip.alto))continue;
    if (!elegido || r.profundidad >= elegido.profundidad) elegido = r;
  }
  return elegido;
}


// El pintor publica los rectángulos que realmente dibujó. No se repite su geometría.
export function controlDialogoEnPunto(pintado,x,y) {
  if (!Number.isFinite(x)||!Number.isFinite(y)) return null;
  return (pintado?.dialogo?.zonas || []).find(z=>x>=z.x && x<=z.x+z.ancho && y>=z.y && y<=z.y+z.alto) || null;
}
export function botonDialogoEnPunto(pintado,x,y) {
  const z=controlDialogoEnPunto(pintado,x,y); return z && !z.editable ? z.id : null;
}
