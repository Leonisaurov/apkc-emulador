// El campo nativo y la geometría son comunes; solo el anfitrión escribe en la sesión.
function recortaACaja(r, c) {
  if (!r || !c) return null;
  const x = Math.max(r.x,c.left), y = Math.max(r.y,c.top);
  const ancho = Math.min(r.x+r.ancho,c.left+c.width)-x;
  const alto = Math.min(r.y+r.alto,c.top+c.height)-y;
  return ancho > 0 && alto > 0 ? {x,y,ancho,alto} : null;
}

// La primera pulsación viene del lienzo, no del input HTML; aproximamos la
// posición en el renglón con la fuente que se aplicó al campo. Las demás
// pulsaciones y selecciones se dejan al control nativo. Nunca se selecciona
// toda una cadena sólo por recibir foco.
export function posicionCaretPorX(texto, x, medir) {
  const total = texto.length;
  if (!Number.isFinite(x) || total > 4096 || typeof medir !== 'function') return total;
  if (x <= 0) return 0;
  if (typeof Intl.Segmenter !== 'function') return total;
  // No hacer una resta de avances LTR en texto de dirección mixta. La
  // siguiente pulsación sobre el input nativo sí tiene su hit-test propio.
  if (/[\u0590-\u08ff\ufb1d-\ufeff]/u.test(texto)) return total;
  const limites = [0, ...Array.from(new Intl.Segmenter(undefined,{granularity:'grapheme'}).segment(texto),
    s => s.index + s.segment.length)];
  const ancho = medir(texto);
  if (!Number.isFinite(ancho) || ancho < 0 || x >= ancho) return total;
  let izq = 0, der = limites.length - 1;
  while (der - izq > 1) {
    const mitad = (izq + der) >>> 1, avance = medir(texto.slice(0,limites[mitad]));
    if (!Number.isFinite(avance)) return total;
    if (avance < x) izq = mitad;
    else der = mitad;
  }
  const a = medir(texto.slice(0,limites[izq])), b = medir(texto.slice(0,limites[der]));
  if (!Number.isFinite(a) || !Number.isFinite(b)) return total;
  return limites[x - a < b - x ? izq : der];
}

function caretInicial(input, origenX) {
  if (!Number.isFinite(origenX)) return input.value.length;
  const caja = input.getBoundingClientRect();
  if (!(caja.width > 0)) return input.value.length;
  const s = input.ownerDocument.defaultView?.getComputedStyle(input);
  if (!s || s.direction !== 'ltr') return input.value.length;
  const contexto = input.ownerDocument.createElement('canvas').getContext('2d');
  if (!contexto) return input.value.length;
  contexto.font = [s.fontStyle,s.fontWeight,s.fontSize,s.fontFamily].join(' ');
  const inicio = caja.left + (parseFloat(s.borderLeftWidth)||0) + (parseFloat(s.paddingLeft)||0);
  return posicionCaretPorX(input.value,origenX-inicio,t=>contexto.measureText(t).width);
}

export function montarCampoEditable(input, {
  activo, cambiar, confirmar, cancelar, perderFoco, diferirBlur = true,
}) {
  let componiendo = false, blur = null;
  const desarmarBlur = () => { clearTimeout(blur); blur = null; };
  input.type = 'text';
  input.autocomplete = 'off';
  input.spellcheck = false;
  input.hidden = true;
  input.addEventListener('focus',desarmarBlur);
  input.addEventListener('blur',() => {
    desarmarBlur();
    if (!activo()) return;
    // Studio oculta la entrada ya durante blur; la entrega asíncrona sigue
    // en su cola. Standalone puede juntar lo escrito y el toque en una orden.
    if (!diferirBlur) { perderFoco?.(); return; }
    blur = setTimeout(() => {
      blur = null;
      if (activo()) perderFoco?.();
    },0);
  });
  input.addEventListener('compositionstart',() => { componiendo = true; });
  input.addEventListener('compositionend',() => {
    componiendo = false;
    if (activo()) cambiar?.(input.value);
  });
  input.addEventListener('input',e => {
    if (activo() && !componiendo && !e.isComposing) cambiar?.(input.value);
  });
  input.addEventListener('keydown',e => {
    if (!activo() || componiendo || e.isComposing || e.keyCode === 229) return;
    const accion = e.key === 'Enter' ? confirmar : e.key === 'Escape' ? cancelar : null;
    if (accion) { e.preventDefault(); accion(); }
  });
  // El foco conserva la caja; el pintor indica si realmente hay un drawable
  // predeterminado que deba pasar al estado activado.
  Object.assign(input.style,{
    position:'fixed', boxSizing:'border-box', appearance:'none',
    minWidth:'0', minHeight:'0', margin:'0', padding:'0', border:'0 solid transparent',
    borderRadius:'0', outline:'none', boxShadow:'none',
  });
  return {
    abrir({valor, pista = '', etiqueta, origenX}) {
      desarmarBlur();
      componiendo = false;
      input.placeholder = pista;
      input.setAttribute('aria-label',etiqueta);
      input.value = valor;
      input.hidden = false;
      const caret = caretInicial(input,origenX);
      input.focus({preventScroll:true});
      input.setSelectionRange(caret, caret);
    },
    cerrar() {
      desarmarBlur();
      componiendo = false;
      input.hidden = true;
      if (input.ownerDocument.activeElement === input) input.blur();
    },
  };
}

export function posicionarCampoEditable(textoAndroid, canvas, pintado, campo) {
  if (!campo || !pintado?.valida) return false;
  const r = campo.dialogo
    ? pintado.dialogo?.zonas?.find(z => z.id === campo.id && z.editable)
    : pintado.rects?.find(z => z.idRef === campo.id && z.tipo === campo.tipo && z.id === campo.recurso);
  if (!r) return false;
  return posicionarRectEditable(textoAndroid, canvas, pintado, r, {
    bajada: campo.dialogo ? 0 : (pintado.decor?.arriba || 0),
  });
}

export function posicionarRectEditable(textoAndroid, canvas, pintado, r, {
  bajada = 0,
} = {}) {
  const caja = canvas.getBoundingClientRect();
  if (!(pintado.ancho > 0 && pintado.alto > 0 && caja.width > 0 && caja.height > 0)) return false;
  const sx = caja.width / pintado.ancho, sy = caja.height / pintado.alto;
  const rect = {x:caja.left+r.x*sx, y:caja.top+(r.y+bajada)*sy,
    ancho:r.ancho*sx, alto:(r.campoEditable?.alto ?? r.alto)*sy};
  const clip = r.clip;
  const area = clip ? recortaACaja(rect, {
    left:caja.left+clip.x*sx, top:caja.top+(clip.y+bajada)*sy,
    width:clip.ancho*sx, height:clip.alto*sy,
  }) : rect;
  const dentro = recortaACaja(area,caja);
  if (!(dentro?.ancho > 0) || !(dentro?.alto > 0)) return false;
  const escala = Number(pintado.escala) || 1;
  const visto = r.campoEditable || {};
  const font = (Number(visto.px) || (Number(r.tamanoDp) || 14) * escala) * sy;
  const tonoValido = c => typeof c === 'string' && /^#[0-9a-f]{6}$/i.test(c);
  const fondo = [visto.fondo,r.fondo].find(tonoValido) || '#ffffff';
  const texto = [visto.texto,r.colorTexto].find(tonoValido) || '#30323a';
  Object.assign(textoAndroid.style, {
    left:dentro.x+'px', top:dentro.y+'px', width:dentro.ancho+'px', height:dentro.alto+'px',
    fontSize:font+'px', fontFamily:visto.fuente || 'system-ui, sans-serif', fontWeight:r.peso || '400',
    backgroundColor:fondo, color:texto, caretColor:texto,
    paddingLeft:Math.max(0,(Number(r.relleno?.izq)||0)*escala*sx-(dentro.x-rect.x))+'px',
    paddingRight:Math.max(0,(Number(r.relleno?.der)||0)*escala*sx)+'px',
  });
  const raya = visto.raya;
  const lineaVisible = raya && tonoValido(raya.activo) &&
    dentro.y + dentro.alto >= rect.y + rect.alto - raya.abajo*sy;
  const margen = lineaVisible ? Math.max(0, raya.margen*sx) : 0;
  const abajo = lineaVisible ? Math.max(0, raya.abajo*sy-(rect.y+rect.alto-dentro.y-dentro.alto)) : 0;
  Object.assign(textoAndroid.style, {
    backgroundImage:lineaVisible ? 'linear-gradient('+raya.activo+','+raya.activo+')' : 'none',
    backgroundRepeat:'no-repeat',
    backgroundPosition:lineaVisible ? 'center bottom '+abajo+'px' : '',
    backgroundSize:lineaVisible ? Math.max(1,dentro.ancho-2*margen)+'px '+Math.max(1,2*raya.grosor*sy)+'px' : '',
  });
  textoAndroid.style.setProperty('--android-pista',tonoValido(visto.pista) ? visto.pista : texto);
  return true;
}
