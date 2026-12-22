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
  // El lienzo centra la tinta en el interior del padding vertical, no
  // en la caja exterior. Conservar ese interior evita que el texto salte
  // al recibir foco, también cuando parte del padding queda recortada.
  let arriba = Math.max(0,(Number(r.relleno?.arr)||0)*escala*sy-(dentro.y-rect.y));
  let abajoRelleno = Math.max(0,(Number(r.relleno?.aba)||0)*escala*sy-(rect.y+rect.alto-dentro.y-dentro.alto));
  // En rects degenerados, el padding CSS no debe ensanchar el overlay
  // más allá de la caja que realmente se pintó.
  const maxRelleno = Math.max(0,dentro.alto-1);
  if (arriba + abajoRelleno > maxRelleno) {
    const factor = maxRelleno / (arriba + abajoRelleno);
    arriba *= factor;
    abajoRelleno *= factor;
  }
  Object.assign(textoAndroid.style, {
    left:dentro.x+'px', top:dentro.y+'px', width:dentro.ancho+'px', height:dentro.alto+'px',
    fontSize:font+'px', fontFamily:visto.fuente || 'system-ui, sans-serif', fontWeight:r.peso || '400',
    backgroundColor:fondo, color:texto, caretColor:texto,
    paddingLeft:Math.max(0,(Number(r.relleno?.izq)||0)*escala*sx-(dentro.x-rect.x))+'px',
    paddingRight:Math.max(0,(Number(r.relleno?.der)||0)*escala*sx)+'px',
    paddingTop:arriba+'px', paddingBottom:abajoRelleno+'px',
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

// Contrato de campos para superficies guardadas. La identidad sale del
// modelo vivo crudo, no de una ruta/orden del anfitrión. No admite diálogos
// todavía ni IDs ambiguos (incluidos duplicados ocultos).
const TIPOS_GUARDADOS=new Set(["EditText","AutoCompleteTextView","MultiAutoCompleteTextView","TextInputEditText"]);
export function textoGuardadoValido(valor) {
  return typeof valor==="string"&&valor.length<=4096&&!valor.includes("\0")&&
    new TextEncoder().encode(valor).length<=16384;
}
export function campoModeloGuardado(modelo,vista) {
  if(!modelo?.actividad||modelo.dialogoVista||modelo.ejecucion?.menu?.abierto||
     typeof vista!=="string"||!/^[a-zA-Z0-9_][a-zA-Z0-9_:/.-]{0,127}$/.test(vista))return null;
  // --escribir acepta id/nombre, hexadecimal, decimal y referencias de
  // vistas dinámicas. Nunca interpretar varias barras como parte de un ID.
  if(vista.includes("/")&&!/^id\/[a-zA-Z0-9_.-]+$/.test(vista))return null;
  const pendientes=[[modelo.raiz,true]],vistos=new Set();
  let encontrado=null,total=0;
  while(pendientes.length) {
    const [n,padreVisible]=pendientes.pop();
    if(!n||typeof n!=="object"||vistos.has(n))continue;
    vistos.add(n);if(++total>10000)return null;
    const visible=padreVisible&&n.visible!==false&&n.visibilidad!=="gone"&&n.visibilidad!=="invisible";
    if(n.idRef===vista) {
      if(encontrado)return null;
      encontrado={n,visible};
    }
    const hijos=Array.isArray(n.hijos)?n.hijos:[];
    if(total+pendientes.length+hijos.length>10000)return null;
    for(const h of hijos)pendientes.push([h,visible]);
  }
  if(!encontrado?.visible||!TIPOS_GUARDADOS.has(encontrado.n.tipo))return null;
  const n=encontrado.n;
  let valor=typeof n.textoDinamico==="string"?n.textoDinamico:typeof n.texto==="string"?n.texto:"";
  const capturas=modelo.ejecucion?.capturas;
  if(Array.isArray(capturas))for(const c of capturas.slice(-10000)) {
    if(c?.idRef===vista&&["TextView.setText","TextView.append","usuario.escribir"].includes(c.origen)&&typeof c.texto==="string")
      valor=c.texto;
  }
  if(!textoGuardadoValido(valor))return null;
  return {vista,actividad:modelo.actividad,tipo:n.tipo,recurso:typeof n.id==="string"?n.id:"",
    valor,pista:typeof n.pista==="string"?n.pista.slice(0,512):""};
}
export function campoGuardadoEnPunto(dibujo,modelo,x,y) {
  if(!dibujo?.valida||!Number.isFinite(x)||!Number.isFinite(y)||modelo?.dialogoVista||modelo?.ejecucion?.menu?.abierto)return null;
  const arriba=dibujo.decor?.arriba||0,abajo=dibujo.decor?.abajo||0;
  if(y<arriba||y>=dibujo.alto-abajo)return null;
  y-=arriba;
  let elegido=null;
  for(const r of dibujo.rects||[]) {
    if(!TIPOS_GUARDADOS.has(r.tipo)||!r.idRef||x<r.x||y<r.y||x>=r.x+r.ancho||y>=r.y+r.alto)continue;
    if(r.clip&&(x<r.clip.x||y<r.clip.y||x>=r.clip.x+r.clip.ancho||y>=r.clip.y+r.clip.alto))continue;
    if(!elegido||r.profundidad>=elegido.profundidad)elegido=r;
  }
  if(!elegido)return null;
  // Una única búsqueda de modelo; si el campo superior es ambiguo no
  // se elige silenciosamente otro campo que esté pintado detrás.
  const campo=campoModeloGuardado(modelo,elegido.idRef);
  return {campo:campo&&campo.tipo===elegido.tipo&&campo.recurso===(elegido.id||"")?campo:null,rect:elegido};
}
