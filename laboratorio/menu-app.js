// A guest menu is not the host's ⋮ settings. Only entries published by the
// Android runtime are actionable; do not infer IDs from visible positions.
function entradas(menu) {
  if (!menu?.abierto || !Array.isArray(menu.items)) return [];
  const ids = new Set();
  return menu.items.filter(i => {
    if (!i || typeof i.titulo !== 'string' || !/^menu\/\d+$/.test(i.id) || ids.has(i.id)) return false;
    ids.add(i.id); return true;
  });
}
export function menuAutorizaItem(menu, id) {
  return entradas(menu).some(item => item.id === id && item.deshabilitado !== true);
}
export function crearMenuApp(boton, lista, { abrir, cerrar, pulsar }) {
  let firma = '', visible = false, alAbrir = false, alCerrar = false;
  const doc = lista.ownerDocument;
  boton.addEventListener('click', () => {
    if (visible) { alCerrar = true; cerrar(); }
    else { alAbrir = true; abrir(); }
  });
  return {
    visible: () => visible,
    tiene(id) { return visible && [...lista.querySelectorAll('button')].some(b => b.dataset.idMenu === id && !b.dataset.noPermitido); },
    actualizar(menu, puedeAbrir, ocupado) {
      const items = puedeAbrir ? entradas(menu) : [];
      const previo = visible;
      const enfocado = lista.contains(doc.activeElement);
      visible = items.length > 0;
      const otra = JSON.stringify(items.map(({id,titulo,deshabilitado,marcado}) => [id,titulo,deshabilitado===true,marcado===true]));
      if (otra !== firma) {
        firma = otra;
        lista.replaceChildren(...items.map(item => {
          const fila = doc.createElement('button');
          fila.type = 'button'; fila.className = 'previa-control';
          fila.dataset.idMenu = item.id;
          if (item.deshabilitado === true) fila.dataset.noPermitido = '1';
          // Guest strings remain text, never HTML.
          fila.textContent = item.marcado ? '✓ ' + item.titulo : item.titulo;
          fila.addEventListener('click', () => { alCerrar = true; pulsar(item.id); });
          return fila;
        }));
      }
      lista.hidden = !visible;
      boton.disabled = !puedeAbrir || ocupado;
      boton.setAttribute('aria-expanded', String(visible));
      for (const fila of lista.querySelectorAll('button')) {
        // While a command is pending, keep focus in a stable element; guards in
        // the controller refuse execution. Guest-disabled items are truly disabled.
        fila.disabled = !!fila.dataset.noPermitido;
        fila.setAttribute('aria-disabled', String(fila.disabled || ocupado));
      }
      if (previo && !visible && enfocado) alCerrar = true;
      if (!ocupado) {
        if (visible && alAbrir) lista.querySelector('button:not(:disabled)')?.focus();
        if (!visible && alCerrar && !boton.disabled) boton.focus();
        alAbrir = alCerrar = false;
      }
    },
  };
}
