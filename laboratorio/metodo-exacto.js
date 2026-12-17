import {listarMetodosDex} from "./metodos-dex.mjs";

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
    <div id="inventarioMetodoExacto" hidden>
      <label>Buscar método en el DEX <input id="buscarMetodoExacto" type="search" maxlength="1600" autocomplete="off"></label>
      <label>Métodos de esta app <select id="elegirMetodoExacto" aria-describedby="estadoMetodosExactos"></select></label>
    </div>
    <small id="estadoMetodosExactos" role="status"></small>
    <label class="confirmacion-metodo"><input id="propioMetodoExacto" type="checkbox" required> Este DEX es de mi aplicación o proyecto de prueba</label>
    <div class="acciones-metodo"><button type="button" class="previa-control" id="cancelarMetodoExacto">Cancelar</button>
      <button class="previa-control" id="aplicarMetodoExacto" type="submit" disabled>Aplicar al método</button></div>
  </form>`;
  const form = dialogo.querySelector('form');
  const firma = form.querySelector('#firmaMetodoExacto');
  const archivo = form.querySelector('#archivoMetodoExacto');
  const propio = form.querySelector('#propioMetodoExacto');
  const aplicarBoton = form.querySelector('#aplicarMetodoExacto');
  const inventario = form.querySelector('#inventarioMetodoExacto');
  const buscar = form.querySelector('#buscarMetodoExacto'), elegir = form.querySelector('#elegirMetodoExacto');
  const estado = form.querySelector('#estadoMetodosExactos');
  let ficha = null, archivoElegido = null, confirmadoPara = null, firmaSugerida = false, permiteElegir = false;
  let metodos = [], lectura = 0;
  function pintarMetodos() {
    const termino = buscar.value.trim().toLowerCase();
    const visibles = metodos.filter(m=>m.toLowerCase().includes(termino));
    elegir.replaceChildren(new Option('Selecciona un método', ''),
      ...visibles.slice(0,150).map(m=>new Option(m,m)));
    inventario.hidden = !metodos.length;
    estado.textContent = visibles.length > 150
      ? `150 de ${visibles.length} métodos; filtra para ver los demás.`
      : visibles.length ? `${visibles.length} métodos con cuerpo.` : 'Sin métodos coincidentes.';
  }
  buscar.addEventListener('input',pintarMetodos);
  elegir.addEventListener('change',e=>{
    if (!e.isTrusted || !ficha || !dialogo.open || !metodos.includes(elegir.value)) return;
    firma.value=elegir.value;
    firmaSugerida = true;
    actualizaFormulario();
  });
  async function leerMetodos(file) {
    const token = ++lectura, activa = ficha;
    metodos = []; elegir.replaceChildren(); inventario.hidden = true; buscar.value = ''; estado.textContent = '';
    if (!file || !activa) return;
    if (!/\.dex$/i.test(file.name) || file.size===0 || file.size>2*1024*1024) {
      estado.textContent = 'Selecciona un DEX de hasta 2 MiB.';
      return;
    }
    const vigente = ()=>token===lectura && ficha===activa && archivoElegido===file && dialogo.open && !!obtenerFicha(activa);
    estado.textContent = 'Leyendo las firmas de este DEX…';
    try {
      const bytes=new Uint8Array(await file.arrayBuffer());
      if (!vigente()) return;
      metodos=listarMetodosDex(bytes,activa.paquete);
      pintarMetodos();
      if(!metodos.length) estado.textContent = 'Este DEX no declara métodos con cuerpo para la app activa.';
    } catch {
      if(vigente()) estado.textContent = 'No se pudo leer el índice del DEX.';
    }
  }
  function actualizaFormulario() {
    propio.disabled = !archivoElegido;
    propio.checked = !!archivoElegido && confirmadoPara === archivoElegido;
    aplicarBoton.disabled = !ficha || !archivoElegido || confirmadoPara !== archivoElegido || !firma.value.trim();
  }
  function limpia() {
    ficha = archivoElegido = null;
    confirmadoPara = null;
    firmaSugerida = permiteElegir = false;
    form.reset();
    void leerMetodos(null);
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
  firma.addEventListener('input', () => { firmaSugerida = false; actualizaFormulario(); });
  archivo.addEventListener('click', e => {
    permiteElegir = e.isTrusted && dialogo.open && !!ficha;
    if (!permiteElegir) e.preventDefault();
  });
  archivo.addEventListener('change', () => {
    const siguiente = permiteElegir ? archivo.files[0] || null : null;
    // La firma seleccionada del inventario y la confirmación pertenecen al
    // archivo escogido, no a cualquier DEX que aparezca después en el diálogo.
    if (siguiente !== archivoElegido) {
      confirmadoPara = null;
      if (firmaSugerida) firma.value = '';
      firmaSugerida = false;
    }
    archivoElegido = siguiente;
    permiteElegir = false;
    if (!archivoElegido) archivo.value = '';
    void leerMetodos(archivoElegido);
    actualizaFormulario();
  });
  archivo.addEventListener('cancel', () => { permiteElegir = false; });
  propio.addEventListener('change', e => {
    if (e.isTrusted && dialogo.open && ficha && archivoElegido && archivo.files[0] === archivoElegido)
      confirmadoPara = propio.checked ? archivoElegido : null;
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
    if (!f || archivo.files[0] !== f || !propio.checked || confirmadoPara !== f) return;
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
