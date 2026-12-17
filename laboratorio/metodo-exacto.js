// Dialog only supplies a local DEX from the developer's own project. The exact
// original method declaration and body-only compatibility are verified by Go.
export function crearControlMetodoExacto(montaje, obtenerFicha, aplicar) {
  const boton = document.createElement('button');
  boton.id = 'metodoExacto';
  boton.className = 'previa-control';
  boton.type = 'button';
  boton.textContent = 'Cambiar solo un método';
  const dialogo = document.createElement('dialog');
  dialogo.id = 'dialogoMetodoExacto';
  dialogo.setAttribute('aria-labelledby', 'tituloMetodoExacto');
  // Fixed markup. Package, descriptor, and other user data never enter HTML.
  dialogo.innerHTML = `<form method="dialog">
    <h2 id="tituloMetodoExacto">Cambiar solo un método</h2>
    <p id="paqueteMetodoExacto"></p>
    <p>Usa un DEX de tu propia compilación que cambie únicamente el cuerpo del método. No modifica el APK ni se guarda.</p>
    <label>Firma DEX exacta <input id="firmaMetodoExacto" required maxlength="1600"
      autocomplete="off" autocapitalize="off" spellcheck="false"
      placeholder="Lmi/app/Clase;/metodo()V"></label>
    <label>Archivo DEX <input id="archivoMetodoExacto" type="file" accept=".dex" required></label>
    <label class="confirmacion-metodo"><input id="propioMetodoExacto" type="checkbox" required> Es mi aplicación o mi proyecto de prueba</label>
    <div class="acciones-metodo"><button type="button" class="previa-control" id="cancelarMetodoExacto">Cancelar</button>
      <button class="previa-control" id="aplicarMetodoExacto" type="submit" disabled>Aplicar al método</button></div>
  </form>`;
  const form = dialogo.querySelector('form');
  const firma = form.querySelector('#firmaMetodoExacto');
  const archivo = form.querySelector('#archivoMetodoExacto');
  const propio = form.querySelector('#propioMetodoExacto');
  const aplicarBoton = form.querySelector('#aplicarMetodoExacto');
  let ficha = null, archivoElegido = null, confirmado = false, permiteElegir = false;
  function actualizaFormulario() {
    aplicarBoton.disabled = !ficha || !archivoElegido || !confirmado || !firma.value.trim();
  }
  function limpia() {
    ficha = archivoElegido = null;
    confirmado = permiteElegir = false;
    form.reset();
    actualizaFormulario();
  }
  boton.addEventListener('click', e => {
    if (!e.isTrusted || dialogo.open) return;
    limpia();
    ficha = obtenerFicha();
    if (!ficha) return;
    form.querySelector('#paqueteMetodoExacto').textContent = ficha.paquete;
    document.getElementById('opciones').open = false;
    dialogo.showModal();
    firma.focus();
  });
  firma.addEventListener('input', actualizaFormulario);
  archivo.addEventListener('click', e => {
    permiteElegir = e.isTrusted && dialogo.open && !!ficha;
    if (!permiteElegir) e.preventDefault();
  });
  archivo.addEventListener('change', () => {
    archivoElegido = permiteElegir ? archivo.files[0] || null : null;
    permiteElegir = false;
    if (!archivoElegido) archivo.value = '';
    actualizaFormulario();
  });
  archivo.addEventListener('cancel', () => { permiteElegir = false; });
  propio.addEventListener('change', e => {
    if (e.isTrusted) confirmado = propio.checked;
    else propio.checked = confirmado;
    actualizaFormulario();
  });
  form.querySelector('#cancelarMetodoExacto').addEventListener('click', e => {
    if (e.isTrusted) { dialogo.close(); limpia(); }
  });
  dialogo.addEventListener('cancel', limpia);
  dialogo.addEventListener('close', () => { if (!dialogo.open) limpia(); });
  form.addEventListener('submit', e => {
    e.preventDefault();
    // requestSubmit() may dispatch a trusted submit event. Require the actual
    // activation on the button below, not a programmatic form submission.
  });
  aplicarBoton.addEventListener('click', e => {
    e.preventDefault();
    if (!e.isTrusted || aplicarBoton.disabled || !ficha || !dialogo.open) return;
    const destino = ficha, seleccion = firma.value.trim(), f = archivoElegido;
    if (!f || archivo.files[0] !== f || !propio.checked || !confirmado) return;
    dialogo.close();
    limpia();
    void aplicar(destino, seleccion, f);
  });
  montaje.append(boton);
  document.body.append(dialogo);
  return { actualizar() {
    boton.disabled = !obtenerFicha();
    if (dialogo.open && !obtenerFicha(ficha)) { dialogo.close(); limpia(); }
  }};
}
