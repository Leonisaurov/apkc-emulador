/* Extracto Studio 7333393: hit-test y campos editables. */
import {rectsEscalados, escalaPara} from "./vendor/vista-previa.js";
const esItemDeMenu = (id) => String(id || "").startsWith("id/menu_");
const esFilaSintetica = (idRef) => /^id\/list:\d+$/.test(String(idRef || ""));
const TIPOS_CON_TECLADO = new Set(["EditText", "AutoCompleteTextView", "MultiAutoCompleteTextView", "TextInputEditText"]);
export function oyenteEnPunto(modelo, ancho, alto, x, y, desplazamiento = 0, desplazamientoX = 0) {
  if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
  let elegido = null;
  for (const r of rectsEscalados(modelo, ancho, alto, null, desplazamiento, desplazamientoX)) {
    if (!r.oyente || !r.idRef) continue;
    if (x < r.x || y < r.y || x > r.x + r.ancho || y > r.y + r.alto) continue;
    const ganaAlMenu = esItemDeMenu(r.id) && elegido && esFilaSintetica(elegido.idRef);
    const filaNoRoba = esFilaSintetica(r.idRef) && elegido && esItemDeMenu(elegido.id);
    if (filaNoRoba) continue;
    if (!elegido || ganaAlMenu || r.profundidad >= elegido.profundidad) elegido = r;
  }
  return elegido;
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
export function editableEnPunto(modelo, ancho, alto, x, y, desplazamiento = 0, desplazamientoX = 0) {
  if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
  let elegido = null;
  for (const r of rectsEscalados(modelo, ancho, alto, null, desplazamiento, desplazamientoX)) {
    if (!r.idRef || !esEditableTexto(r.tipo)) continue;
    if (x < r.x || y < r.y || x > r.x + r.ancho || y > r.y + r.alto) continue;
    if (!elegido || r.profundidad >= elegido.profundidad) elegido = r;
  }
  return elegido;
}


// Mismo cálculo que pintarDialogo de Studio 7333393. Coordenadas CSS sin restar
// decoraciones ni desplazamiento: el diálogo se pinta al final, sobre toda la actividad.
// Solo se entregan los tres tipos reconocidos por el intérprete.
export function botonDialogoEnPunto(pintado, x, y) {
  const capa = pintado?.modelo?.dialogoVista;
  if (!capa || !Number.isFinite(x) || !Number.isFinite(y)) return null;
  const marco = escalaPara(pintado.modelo, pintado.ancho, pintado.alto);
  if (!marco.valida || x < marco.x || x > marco.x + marco.ancho || y < marco.y || y > marco.y + marco.alto) return null;
  const escala = marco.escala > 0 ? marco.escala : 1;
  const escalaY = Number.isFinite(marco.escalaY) && marco.escalaY > 0 ? marco.escalaY : escala;
  const botones = Array.isArray(capa.botones) ? capa.botones : [];
  if (!botones.length) return null;
  const relleno = Math.max(8, 20 * escala), hueco = Math.max(4, 8 * escalaY);
  const tituloPx = Math.max(11, Math.round(20 * escala));
  const mensajePx = Math.max(10, Math.round(16 * escala));
  const altoBoton = Math.max(18, 40 * escalaY);
  const altoTexto = tituloPx + (capa.mensaje ? hueco + mensajePx : 0);
  const anchoCaja = Math.min(marco.ancho * 0.9, 300 * escala);
  const altoCaja = Math.min(marco.alto * 0.72, relleno * 2 + altoTexto + hueco + altoBoton);
  const cx = marco.x + (marco.ancho - anchoCaja) / 2, cy = marco.y + (marco.alto - altoCaja) / 2;
  const parte = anchoCaja / botones.length, margen = Math.max(2, 6 * escala);
  const bw = Math.max(1, parte - margen * 2), by = cy + altoCaja - relleno - altoBoton;
  if (y < by || y > by + altoBoton || y < cy || y > cy + altoCaja) return null;
  for (let i=0; i<botones.length; i++) {
    const bx=cx+i*parte+margen, tipo=botones[i].tipo;
    if (x >= bx && x <= bx+bw && x >= cx && x <= cx+anchoCaja && ['positivo','negativo','neutro'].includes(tipo)) return 'dialogo/'+tipo;
  }
  return null;
}
