import { recortaACaja } from './vendor/vista-previa.js';

export function posicionarCampoEditable(textoAndroid, canvas, pintado, campo) {
  if (!campo || !pintado?.valida) return false;
  const r = campo.dialogo
    ? pintado.dialogo?.zonas?.find(z => z.id === campo.id && z.editable)
    : pintado.rects?.find(z => z.idRef === campo.id && z.tipo === campo.tipo && z.id === campo.recurso);
  if (!r) return false;
  const caja = canvas.getBoundingClientRect();
  const sx = caja.width / pintado.ancho, sy = caja.height / pintado.alto;
  const base = campo.dialogo ? 0 : (pintado.decor?.arriba || 0);
  const rect = {x:caja.left+r.x*sx, y:caja.top+(r.y+base)*sy, ancho:r.ancho*sx, alto:r.alto*sy};
  const clip = r.clip;
  const area = clip ? recortaACaja(rect, {
    left:caja.left+clip.x*sx, top:caja.top+(clip.y+base)*sy,
    width:clip.ancho*sx, height:clip.alto*sy,
  }) : rect;
  const dentro = recortaACaja(area,caja);
  if (!(dentro?.ancho > 0) || !(dentro?.alto > 0)) return false;
  const escala = Number(pintado.escala) || 1;
  const font = Math.max(8, Math.min(28, (Number(r.tamanoDp) || 14) * escala * sy));
  const tonoValido = c => typeof c === 'string' && /^#[0-9a-f]{6}$/i.test(c);
  Object.assign(textoAndroid.style, {
    left:dentro.x+'px', top:dentro.y+'px', width:dentro.ancho+'px', height:dentro.alto+'px',
    fontSize:font+'px', backgroundColor:tonoValido(r.fondo)?r.fondo:'',
    color:tonoValido(r.colorTexto) && (r.fondo || r.colorTextoDeclarado) ? r.colorTexto : '',
    paddingLeft:Math.max(2,(Number(r.relleno?.izq)||0)*escala*sx)+'px',
  });
  return true;
}
