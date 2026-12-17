// Presentación canónica del reproductor Android. Los anfitriones aportan transporte,
// almacenamiento y acciones de proyecto, no otra copia del teléfono o de sus controles.
const SVG = "http://www.w3.org/2000/svg";
const iconos = {
  energia: ["M12 3v8", "M6.6 6.6a8 8 0 1010.8 0"],
  atras: ["M19 12H5m7-7-7 7 7 7"],
  reiniciar: ["M20 11a8 8 0 10-2.3 5.7", "M20 4v7h-7"],
  completa: ["M4 9V4h5", "M20 9V4h-5", "M4 15v5h5", "M20 15v5h-5"],
  salir: ["M9 4v5H4", "M15 4v5h5", "M9 20v-5H4", "M15 20v-5h5"],
};

function fabrica(doc) {
  return function crear(tag, attrs = {}, ...hijos) {
    const nodo = ["svg", "path", "circle"].includes(tag) ? doc.createElementNS(SVG, tag) : doc.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (v != null && v !== false) nodo.setAttribute(k, v === true ? "" : String(v));
    }
    nodo.append(...hijos.filter(x => x != null));
    return nodo;
  };
}

const presets = [["360x640", "360 × 640 dp"], ["411x823", "411 × 823 dp"], ["personalizado", "Personalizado"]];
const idiomas = [["", "Predeterminado"], ["es", "Español"], ["es-MX", "Español (México)"]];
const botones = {
  energia: ["Encendido", "Apagar el emulador"],
  atras: ["Atrás", "Atrás de Android"],
  reiniciar: ["Reiniciar", "Reiniciar el emulador desde onCreate"],
  ultima: ["Usar última APK", "Usar la última apk guardada"],
  completa: ["Pantalla completa"],
  salir: ["Salir", "Salir de pantalla completa"],
  recursos: ["Actualizar recursos del proyecto", "Aplicar los recursos de la última compilación de este proyecto sin reiniciar"],
};

export function montarBotonReproductor(destino, clave, {id, idTexto, etiqueta, titulo, ...attrs} = {}) {
  const crear = fabrica(destino.ownerDocument);
  const [nombre, ayuda] = botones[clave];
  const texto = etiqueta ?? nombre;
  const accesible = titulo ?? ayuda ?? nombre;
  const icono = iconos[clave];
  const boton = crear("button", { id, class: "previa-control", type: "button", title: accesible,
    "aria-label": accesible, ...attrs },
    icono && crear("svg", {viewBox: "0 0 24 24", "aria-hidden": "true"},
      ...icono.map(d => crear("path", {d}))),
    (icono || idTexto) ? crear("span", {id: idTexto, class: "texto-boton"}, texto) : texto);
  destino.append(boton);
  return boton;
}

export function montarLienzoReproductor(marco, {id, lateral = false, estado, etiqueta = "Pantalla del APK"} = {}) {
  const crear = fabrica(marco.ownerDocument);
  const lienzo = crear("canvas", {
    id, class: "previa-canvas previa-canvas-" + (lateral ? "lateral" : "vista"),
    width: 360, height: 640, tabindex: 0, role: "img", "aria-label": etiqueta, "aria-describedby": estado,
    "data-apkc-pantalla": "android",
  });
  marco.prepend(lienzo);
  return lienzo;
}

// Las dos ubicaciones de Studio usan la misma receta. Los prefijos son parte del
// adaptador de compatibilidad con el anfitrión (persistencia, inspector y Gestor OPFS).
export function montarReproductorAndroid(montaje, {pantalla = false} = {}) {
  if (montaje.dataset.apkcReproductor === "android") return;
  montaje.dataset.apkcReproductor = "android";
  const doc = montaje.ownerDocument;
  const crear = fabrica(doc);
  const p = pantalla ? "vista" : "previa";
  const control = sufijo => p + "-" + sufijo;
  const idEstado = pantalla ? "vista-previa-estado" : "previa-render-estado";
  const barra = crear("div", {id: control("emulador-controles"), class: "previa-controles",
    role: "toolbar", "aria-label": "Controles del emulador"});
  const boton = (clave, sufijo, attrs) => montarBotonReproductor(barra, clave, {id: control(sufijo), ...attrs});
  boton("energia", "energia", {"aria-pressed": "true"});
  boton("atras", "atras");
  boton("reiniciar", "reiniciar");
  boton("recursos", "actualizar-recursos", {disabled: true});
  boton("ultima", "usar-ultima");
  if (pantalla) {
    barra.append(crear("button", {id: "vista-pedir-red", type: "button", class: "previa-control",
      title: "Pedir una URL por el túnel general, solo tras aceptar su aviso", "aria-label": "Pedir red general"},
      crear("span", {class: "texto-boton"}, "Pedir red")),
    crear("label", {class: "previa-control-campo"}, "URL ",
      crear("input", {id: "vista-red-url", type: "url", inputmode: "url", spellcheck: "false",
        placeholder: "https://dominio/ruta", "aria-label": "URL a pedir por la red general"})));
  }
  const selector = (id, nombre, aria, opciones, title) => crear("label", {class: "previa-control-campo"}, nombre + " ",
    crear("select", {id: control(id), "aria-label": aria, title},
      ...opciones.map(([value, etiqueta]) => crear("option", {value}, etiqueta))));
  barra.append(
    selector("idioma-app", "Idioma de la app", "Idioma de la app en el emulador", idiomas,
      "Cambia solo los textos de la app; reinicia la ejecución desde onCreate"),
    selector("pantalla-tamano", "Tamaño", "Tamaño de pantalla del emulador", presets),
    crear("span", {id: control("pantalla-personalizada"), class: "previa-control-campo", hidden: true},
      ...[["Ancho", "ancho", 200, 1600, 360], ["Alto", "alto", 240, 2000, 640]].map(([label, id, min, max, value]) =>
        crear("label", {}, label + " ", crear("input", {id: control("pantalla-" + id), type: "number", min, max, value, step: 1})))),
    crear("span", {id: control("pantalla-ayuda"), hidden: true},
      "Cambia el tamaño de la vista sin reiniciar. No cambia la resolución Android."),
    crear("span", {id: control("pantalla-estado"), role: "status", class: "previa-estado-oculto"}));
  boton("completa", "pantalla-completa", {title: "Expandir el emulador a toda la ventana"});
  boton("salir", "salir-completa", {hidden: true});
  const marco = crear("div", {class: "previa-marco previa-marco-" + (pantalla ? "vista" : "lateral"),
    "data-modulo": pantalla ? "previa" : undefined});
  montarLienzoReproductor(marco, {id: pantalla ? "vista-previa" : "previa-lateral-canvas",
    lateral: !pantalla, estado: idEstado,
    etiqueta: "Emulador: pantalla del APK con los eventos de la app; puedes pulsar las vistas interactivas"});
  if (pantalla) {
    marco.prepend(crear("div", {class: "modulo-tiradores", "aria-hidden": "true"},
      ...["norte","sur","este","oeste","noreste","noroeste","sureste","suroeste"].map(eje =>
        crear("span", {class: "modulo-tirador", "data-eje": eje}))),
    crear("button", {class: "modulo-asa modulo-asa-flotante", type: "button", tabindex: -1,
      title: "Mover el emulador", "aria-label": "Mover el emulador"}));
  }
  marco.append(crear("div", {id: pantalla ? "vista-previa-progreso" : "previa-lateral-progreso",
    class: "previa-progreso", role: "status", "aria-live": "polite", hidden: true},
    crear("span", {class: "previa-progreso-barra", "aria-hidden": "true"}), crear("p", {class: "previa-progreso-texto"})));
  const estado = crear("p", {id: idEstado, class: "previa-estado previa-estado-oculto",
    role: "status", "aria-live": "polite"}, "Compila el proyecto para ver aquí la pantalla del emulador.");
  const extras = montaje.querySelector("[data-apkc-entre-barra-y-pantalla]");
  montaje.prepend(barra);
  if (extras) extras.replaceWith(...extras.childNodes, marco, estado);
  else barra.after(estado, marco);
}

export function montarIntercambioReproductor(barra, ids) {
  const document = barra.ownerDocument;
  const avanzado = document.createElement("details");
  avanzado.className = "previa-control-avanzado";
  const titulo = document.createElement("summary");
  titulo.textContent = "swap con .dex (avanzado)";
  titulo.title = "Intercambiar un método con un .dex elegido en el equipo";
  avanzado.appendChild(titulo);
  const caja = document.createElement("label");
  caja.className = "previa-control-campo";
  caja.title = "Descriptor de la clase y, si es un método, /metodo(proto). Sin /metodo se " +
    "cambian todos los métodos que el dex declare para esa clase.";
  const rotulo = document.createElement("span");
  rotulo.textContent = "referencia DEX";
  const campo = document.createElement("input");
  campo.id = ids.firma;
  campo.type = "text";
  campo.autocomplete = "off";
  campo.spellcheck = false;
  campo.placeholder = "Lcom/hola/Saludo;/metodo()I";
  // el ancho del CSS de `.previa-control-campo input` es para los números de pantalla: una
  // firma no cabe, y el ancho es de esta pieza, no del tema
  campo.style.width = "15em";
  campo.setAttribute("aria-label", "Firma de referencia del delta DEX");
  caja.appendChild(rotulo);
  caja.appendChild(campo);
  avanzado.appendChild(caja);

  const boton = document.createElement("button");
  boton.id = ids.boton;
  boton.type = "button";
  boton.className = "previa-control";
  boton.textContent = "Aplicar cambios del DEX…";
  boton.title = "Aplicar el delta completo del DEX en la sesión viva";
  boton.setAttribute("aria-label", "Aplicar cambios del DEX en la sesión");
  const fichero = document.createElement("input");
  fichero.id = ids.fichero;
  fichero.type = "file";
  fichero.accept = ".dex,application/x-dex,application/octet-stream";
  fichero.hidden = true;
  avanzado.appendChild(boton);
  avanzado.appendChild(fichero);
  barra.appendChild(avanzado);
  return {avanzado, campo, boton, fichero};
}


// El botón y la capa de opciones son comunes; cada host decide cómo enviar el evento a su sesión.
export function montarMenuReproductor(barra, marco, ids, {disabled = false} = {}) {
  const crear = fabrica(barra.ownerDocument);
  const boton = crear("button", {id: ids.control, type: "button", class: "previa-control previa-menu-opciones",
    title: "Abrir el menú de opciones de la app (onCreateOptionsMenu)", "aria-label": "Abrir el menú de opciones de la app",
    "aria-expanded": "false", "aria-controls": ids.lista, disabled},
    crear("svg", {viewBox: "0 0 24 24", "aria-hidden": "true"},
      ...[5, 12, 19].map(cy => crear("circle", {cx: 12, cy, r: 1.6}))),
    crear("span", {class: "texto-boton"}, "Menú"));
  const lista = crear("div", {id: ids.lista, class: "previa-menu-lista", role: "group",
    "aria-label": "Menú de opciones de la app", hidden: true});
  barra.append(boton);
  marco.append(lista);
  return {boton, lista};
}
