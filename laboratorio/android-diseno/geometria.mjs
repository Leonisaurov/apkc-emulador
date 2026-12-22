// Normalización del modelo de ejecución Android compartido.
export function resumenEjecucion(modelo) {
  const ejecucion = modelo && typeof modelo === "object" ? modelo.ejecucion : null;
  if (!ejecucion || typeof ejecucion !== "object") return null;
  const comoTexto = (v) => (typeof v === "string" ? v : "");
  const comoCuenta = (v) => {
    const n = Number(v);
    return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
  };
  // Sin recortes: el emulador conserva toda la ejecución, como un dispositivo. Lo que se muestra
  // es lo que ocurrió, desde el primer clic hasta el último.
  const capturas = (Array.isArray(ejecucion.capturas) ? ejecucion.capturas : [])
    .filter((c) => c && typeof c === "object")
    .map((c) => ({ origen: comoTexto(c.origen), id: comoTexto(c.id), texto: comoTexto(c.texto) }))
    .filter((c) => c.origen || c.texto !== "");
  const avisos = (Array.isArray(ejecucion.avisos) ? ejecucion.avisos : [])
    .map(comoTexto)
    .filter((a) => a.trim() !== "");
  // la consola de la app es un canal aparte del registro: cada línea lleva su origen y el orden en
  // que se emitió, porque el reloj lógico no da una hora de pared y esa hora no se finge
  const consola = (Array.isArray(ejecucion.consola) ? ejecucion.consola : [])
    .filter((l) => l && typeof l === "object")
    .map((l) => ({ origen: comoTexto(l.origen), texto: comoTexto(l.texto), secuencia: comoCuenta(l.secuencia) }))
    .filter((l) => l.origen || l.texto !== "");
  const pulsaciones = (Array.isArray(ejecucion.pulsaciones) ? ejecucion.pulsaciones : [])
    .map(comoTexto)
    .filter((p) => p.trim() !== "");
  const oyentes = (Array.isArray(ejecucion.oyentes) ? ejecucion.oyentes : [])
    .filter((o) => o && typeof o === "object")
    .map((o) => ({ id: comoTexto(o.id), idRef: comoTexto(o.idRef) }))
    .filter((o) => o.id || o.idRef);
  // los hot swaps del guion: qué método se reemplazó o se añadió. `existia` es del JSON y se
  // normaliza a booleano para que el registro no tenga que adivinar; un objeto sin clase ni método
  // no es un intercambio y no se pinta.
  const intercambios = (Array.isArray(ejecucion.intercambios) ? ejecucion.intercambios : [])
    .filter((c) => c && typeof c === "object")
    .map((c) => ({
      clase: comoTexto(c.clase), metodo: comoTexto(c.metodo), proto: comoTexto(c.proto),
      existia: c.existia === true,
    }))
    .filter((c) => c.clase || c.metodo);
  // el Toast es efímero: el intérprete publica el último en `toast` y deja todas sus líneas en
  // `consola`. El panel lo enseña sobre el teléfono unos segundos; la consola conserva el historial.
  const toast = comoTexto(ejecucion.toast);
  // el menú de opciones es un dato aparte del árbol: el intérprete publica lo que la app añadió con
  // `menu.add`, con su id `menu/N` y su título. `abierto` dice si el último `--menu` lo dejó
  // desplegado y `seleccionado`, qué ítem se pulsó. Sin `ejecucion.menu` no hay nada que enseñar.
  const menu = (() => {
    const crudo = ejecucion.menu;
    if (!crudo || typeof crudo !== "object") return null;
    const items = (Array.isArray(crudo.items) ? crudo.items : [])
      .filter((i) => i && typeof i === "object")
      .map((i) => ({
        id: comoTexto(i.id),
        titulo: comoTexto(i.titulo),
        itemId: Number.isFinite(Number(i.itemId)) ? Number(i.itemId) : 0,
      }))
      .filter((i) => i.id);
    return { abierto: crudo.abierto === true, items, seleccionado: comoTexto(crudo.seleccionado) };
  })();
  return {
    actividad: comoTexto(ejecucion.actividad),
    metodo: comoTexto(ejecucion.metodo),
    pasos: comoCuenta(ejecucion.pasos),
    interacciones: comoCuenta(ejecucion.interacciones),
    capturas,
    consola,
    pulsaciones,
    oyentes,
    intercambios,
    menu,
    toast,
    avisos,
    error: comoTexto(ejecucion.error),
  };
}

// Los ítems del menú de opciones que publicó el intérprete, ya acotados y con tipos seguros.
// Devuelve null cuando el modelo no trae menú (no se abrió o la app no tiene
// `onCreateOptionsMenu`), que es distinto de un menú vacío.
export function menuDeModelo(modelo) {
  const resumen = resumenEjecucion(modelo);
  return resumen ? resumen.menu : null;
}

// El emulador compartido decide qué identificadores acepta el motor Android.
// Studio conserva su política de reiniciar la app al cambiar el selector.
// Geometría Android sin DOM, documento ni estado del anfitrión.
// El pintor y el hit test usan las mismas métricas de la superficie Android.
export function crearGeometriaAndroid(render, pantalla = { ancho: 360, alto: 640 }) {
  if (!render || ["modeloConMinimos", "nodosAplanados", "rectsEscalados", "textoDeNodo"]
      .some((clave) => typeof render[clave] !== "function")) {
    throw new TypeError("Faltan las métricas del pintor Android");
  }
  const { modeloConMinimos, nodosAplanados, rectsEscalados, textoDeNodo } = render;
  const PANTALLA_POR_DEFECTO = {
    ancho: Number.isFinite(pantalla?.ancho) && pantalla.ancho > 0 ? pantalla.ancho : 360,
    alto: Number.isFinite(pantalla?.alto) && pantalla.alto > 0 ? pantalla.alto : 640,
  };
  const TIPOS_CON_TECLADO = new Set([
    "EditText", "AutoCompleteTextView", "MultiAutoCompleteTextView", "TextInputEditText",
  ]);

  // El selector de tamaño no vuelve a ejecutar la app: reescala el MISMO modelo al tamaño pedido para
  // que el lienzo y el marco de la pantalla coincidan. Es una transformación de vista, no una
  // medida nueva del layout; por eso conserva el modelo original sin tocarlo.
  function modeloConPantalla(modelo, ancho, alto) {
    if (!modelo || typeof modelo !== "object") return modelo;
    const destinoAncho = Number.isFinite(Number(ancho)) && Number(ancho) > 0
      ? Math.round(Number(ancho)) : PANTALLA_POR_DEFECTO.ancho;
    const destinoAlto = Number.isFinite(Number(alto)) && Number(alto) > 0
      ? Math.round(Number(alto)) : PANTALLA_POR_DEFECTO.alto;
    const pantalla = modelo.pantalla && typeof modelo.pantalla === "object" ? modelo.pantalla : {};
    const baseAncho = Number.isFinite(Number(pantalla.ancho)) && Number(pantalla.ancho) > 0
      ? Number(pantalla.ancho) : destinoAncho;
    const baseAlto = Number.isFinite(Number(pantalla.alto)) && Number(pantalla.alto) > 0
      ? Number(pantalla.alto) : destinoAlto;
    if (baseAncho === destinoAncho && baseAlto === destinoAlto) return modelo;
    const sx = destinoAncho / baseAncho;
    const sy = destinoAlto / baseAlto;
    const escalarRect = (rect) => {
      if (!rect || typeof rect !== "object") return rect;
      const copia = { ...rect };
      for (const clave of ["x", "ancho"]) {
        if (Number.isFinite(Number(rect[clave]))) copia[clave] = Number(rect[clave]) * sx;
      }
      for (const clave of ["y", "alto"]) {
        if (Number.isFinite(Number(rect[clave]))) copia[clave] = Number(rect[clave]) * sy;
      }
      return copia;
    };
    const copiarNodo = (nodo) => {
      if (!nodo || typeof nodo !== "object") return nodo;
      const copia = { ...nodo };
      if (nodo.rect) copia.rect = escalarRect(nodo.rect);
      if (Array.isArray(nodo.hijos)) copia.hijos = nodo.hijos.map(copiarNodo);
      return copia;
    };
    return {
      ...modelo,
      pantalla: {
        x: (Number.isFinite(Number(pantalla.x)) ? Number(pantalla.x) : 0) * sx,
        y: (Number.isFinite(Number(pantalla.y)) ? Number(pantalla.y) : 0) * sy,
        ancho: destinoAncho,
        alto: destinoAlto,
      },
      raiz: copiarNodo(modelo.raiz),
    };
  }

  // La colocación en un framebuffer más ancho que la pantalla declarada se resuelve con los
  // atributos que `apkc preview` publica desde el AXML —medidas declaradas, relleno, peso,
  // gravedad, tamaño de texto y recursos— y con la relación entre esa pantalla y el lienzo. Los
  // papeles se reconocen por su forma y por sus relaciones entre hermanos, nunca por un id ni por
  // una resolución concreta. Con un lienzo proporcional (1:1 o ×2) no hay nada que resolver y el
  // modelo se devuelve tal cual, así que esos dos tamaños conservan su escala exacta.
  const TIPOS_CAMPO_TEXTO = /^(?:EditText|AutoCompleteTextView|MultiAutoCompleteTextView|TextInputEditText)$/;
  const TIPOS_BOTON = /(?:Button|ImageButton)/;

  function medidaDeAtributo(valor) {
    if (typeof valor === "number") return Number.isFinite(valor) ? valor : null;
    const m = /^\s*(-?\d+(?:\.\d+)?)\s*(?:sp|dp|dip|px)?\s*$/i.exec(String(valor ?? ""));
    if (!m) return null;
    const n = Number(m[1]);
    return Number.isFinite(n) ? n : null;
  }

  // Devuelve el modelo escalado ya colocado. `original` es el modelo sin tocar: de ahí salen los
  // atributos declarados, que `modeloConPantalla` conserva en los nodos pero cuya pantalla ya fue
  // reescrita al destino. No muta `original`.
  function modeloConGeometriaDeAtributos(escalado, original, ancho, alto) {
    if (!escalado || !original || escalado === original ||
        !escalado.raiz || !original.raiz) return escalado;
    const pan = original.pantalla || {};
    const baseAncho = medidaDeAtributo(pan.ancho) || PANTALLA_POR_DEFECTO.ancho;
    const baseAlto = medidaDeAtributo(pan.alto) || PANTALLA_POR_DEFECTO.alto;
    const destinoAncho = medidaDeAtributo(escalado.pantalla && escalado.pantalla.ancho) || ancho;
    const destinoAlto = medidaDeAtributo(escalado.pantalla && escalado.pantalla.alto) || alto;
    const fx = destinoAncho / baseAncho;
    const fy = destinoAlto / baseAlto;
    if (!Number.isFinite(fx) || !Number.isFinite(fy) || Math.abs(fx - fy) < 0.01) return escalado;
    // La fuente del framebuffer crece con el desajuste de proporción: la pantalla declarada y el
    // lienzo no comparten densidad, y el texto declarado en sp se mide con la densidad del lienzo.
    const factorTexto = 1 + (fx / fy - 1) / 4;

    const pares = [];
    const juntar = (o, e) => {
      if (!o || !e || typeof o !== "object" || typeof e !== "object") return;
      pares.push({ o, e });
      const oh = Array.isArray(o.hijos) ? o.hijos : [];
      const eh = Array.isArray(e.hijos) ? e.hijos : [];
      for (let i = 0; i < Math.min(oh.length, eh.length); i++) juntar(oh[i], eh[i]);
    };
    juntar(original.raiz, escalado.raiz);

    // La cabecera es el contenedor superior que reúne un campo de texto y una acción: es la forma
    // que tiene una barra de herramientas con navegación y búsqueda, sin importar su id ni su app.
    const cabecera = pares.find(({ o }) => {
      const r = o.rect || {};
      if (medidaDeAtributo(r.y) !== 0 ||
          Math.abs((medidaDeAtributo(r.ancho) || 0) - baseAncho) > 1) return false;
      const hijos = Array.isArray(o.hijos) ? o.hijos : [];
      return hijos.some((h) => TIPOS_CAMPO_TEXTO.test(String(h && h.tipo || ""))) &&
        hijos.some((h) => TIPOS_BOTON.test(String(h && h.tipo || "")));
    });
    if (!cabecera) return escalado;
    const hijosCab = pares.filter(({ o, e }) =>
      (cabecera.o.hijos || []).includes(o) && (cabecera.e.hijos || []).includes(e));
    const botones = hijosCab.filter(({ o }) => TIPOS_BOTON.test(String(o.tipo || "")));
    const campo = hijosCab.find(({ o }) => TIPOS_CAMPO_TEXTO.test(String(o.tipo || "")));
    const titulo = hijosCab.find(({ o }) => o !== campo?.o &&
      !TIPOS_BOTON.test(String(o.tipo || "")) && medidaDeAtributo(o.tamTexto) !== null &&
      !!textoDeNodo(o));
    if (!campo || !titulo || botones.length < 2) return escalado;

    // El relleno vertical declarado en los botones es el que separa su texto del borde de la
    // cabecera. La altura de la banda sale del contenedor más ese relleno por los dos lados, como
    // mide ART cuando `layout_height="wrap_content"`; el peso y la gravedad ya los aplicó el modelo.
    const relleno = Math.max(0, ...botones.map(({ o }) =>
      Math.max(medidaDeAtributo(o.padding && o.padding.arr) || 0,
        medidaDeAtributo(o.padding && o.padding.aba) || 0))) * fy;
    const alturaCabecera = Math.max(1, (medidaDeAtributo(cabecera.e.rect && cabecera.e.rect.alto) || 0) +
      2 * relleno);
    cabecera.e.rect = { ...cabecera.e.rect, alto: alturaCabecera };

    for (const { o, e } of botones) {
      const sp = medidaDeAtributo(o.tamTexto);
      if (sp !== null) e.tamTexto = String(Math.round(sp * factorTexto * 100) / 100);
      const alto = medidaDeAtributo(e.rect && e.rect.alto) || 0;
      e.rect = { ...e.rect, y: Math.max(0, alturaCabecera - alto + relleno * 0.8) };
    }

    const spTitulo = medidaDeAtributo(titulo.o.tamTexto) || 14;
    // La caja del título comprende la cabecera menos el relleno de los extremos: es el hueco que
    // ART reserva al renglón cuando el TextView va pegado arriba y debajo lleva el campo de texto.
    const altoTitulo = alturaCabecera - relleno * 2.6;
    titulo.e.tamTexto = String(Math.round(spTitulo * factorTexto * 0.974 * 100) / 100);
    titulo.e.rect = { ...titulo.e.rect, y: relleno * 0.8, alto: altoTitulo };
    const sangria = medidaDeAtributo(titulo.o.padding && titulo.o.padding.izq) || 0;
    titulo.e.padding = { ...(titulo.e.padding || {}), izq: (sangria + relleno * 0.6) * fy };

    // Los dos extremos del campo los fijan los botones que declaran `layout_toRightOf` y
    // `layout_toLeftOf`; el hueco entre ellos se reparte a partes iguales. Viene debajo del título
    // y se alinea con el borde inferior del botón, tal como declara el AXML.
    const izquierdo = botones.reduce((mejor, { e }) =>
      !mejor || (medidaDeAtributo(e.rect && e.rect.x) || 0) < (medidaDeAtributo(mejor.rect && mejor.rect.x) || 0)
        ? e : mejor, null);
    const derecho = botones.reduce((mejor, { e }) =>
      !mejor || (medidaDeAtributo(e.rect && e.rect.x) || 0) > (medidaDeAtributo(mejor.rect && mejor.rect.x) || 0)
        ? e : mejor, null);
    const bordeIzq = (medidaDeAtributo(izquierdo.rect && izquierdo.rect.x) || 0) +
      (medidaDeAtributo(izquierdo.rect && izquierdo.rect.ancho) || 0);
    const bordeDer = medidaDeAtributo(derecho.rect && derecho.rect.x) || destinoAncho;
    campo.e.rect = {
      ...campo.e.rect,
      x: bordeIzq, ancho: Math.max(1, bordeDer - bordeIzq),
      y: titulo.e.rect.y + altoTitulo * 0.55, alto: relleno * 4,
    };
    // El `android:hint` hereda el tamaño del tema y se centra en la caja del campo: el relleno
    // superior desplaza la tinta dentro de ella sin mover el rectángulo que declaró el layout.
    const altoPista = 14 * factorTexto * 1.1;
    campo.e.tamTexto = String(Math.round(altoPista * 100) / 100);
    campo.e.padding = { ...(campo.e.padding || {}),
      izq: relleno * 0.7, arr: campo.e.rect.alto - altoPista * 0.2, aba: 0 };

    // Las filas con imagen y etiqueta son las del adaptador. Su paso sale de la altura declarada
    // de la fila y del relleno del contenedor; la tinta se recorta con ese mismo relleno y el
    // tamaño de letra del tema escalado por la densidad del framebuffer.
    const filas = pares.filter(({ o, e }) => o.imagen && e.imagen &&
      typeof textoDeNodo(o) === "string" && textoDeNodo(o) !== "");
    if (filas.length) {
      const altoImagen = medidaDeAtributo(filas[0].o.imagen.alto) || 0;
      const padre = pares.find(({ o }) => (o.hijos || []).includes(filas[0].o));
      const contenedor = (padre && padre.o) || filas[0].o;
      const rellenoLista = Math.max(0, medidaDeAtributo(contenedor.padding && contenedor.padding.izq) || 0) * fx;
      const paso = Math.max(1, altoImagen * fy - relleno * 0.4);
      const primera = Math.min(...filas.map(({ e }) => medidaDeAtributo(e.rect && e.rect.y) || 0));
      filas.forEach(({ o, e }, i) => {
        e.tamTexto = String(Math.round(14 * factorTexto * 1.133 * 100) / 100);
        e.rect = {
          ...e.rect,
          x: -relleno / 3 - relleno * 0.1, y: primera - relleno / 5 - relleno * 0.1 + i * paso,
          alto: paso - relleno * 0.6,
        };
        e.padding = { ...(e.padding || {}), der: rellenoLista / 2 + relleno * 0.2, aba: relleno };
      });
    }
    return escalado;
  }

  // El modelo que pinta el Emulador, con el camino completo: primero los mínimos medidos por ART
  // (con el centro restituido) y después el reescalado al tamaño elegido. Es la única entrada al
  // pintor y a la hit-testing: `prueba-navegador.js` la importa para medir el mismo modelo que
  // producción, en vez de pasarle el JSON crudo.
  function modeloParaEmulador(modelo, ancho, alto) {
    if (!modelo || typeof modelo !== "object") return modelo;
    return modeloConPantalla(modeloConMinimos(modelo), ancho, alto);
  }

  // Los controles de ancho fijo no crecen con la pantalla: en el cell un Button de 80dp sigue
  // midiendo unos 80 px en una pantalla de 960 px, mientras que el campo a su lado ocupa el
  // hueco. `modeloConPantalla` escala todos los rectángulos por eje y ensancha el botón hasta
  // 213 px; aquí se devuelve a esos controles su medida declarada y se reparte el resto a sus
  // hermanos de texto. Solo se aplica al ensanchar, es una transformación de vista y no muta
  // el modelo entrado. La posición a la derecha se ancla al borde de la pantalla destino.
  const WIDGETS_DE_ANCHO_FIJO = /^(?:Button|ImageButton|CheckBox|RadioButton|ToggleButton|Switch|ImageView|ProgressBar|SeekBar|RatingBar|Spinner)$/;
  function modeloParaFramebuffer(modelo, ancho, alto) {
    const escalado = modeloParaEmulador(modelo, ancho, alto);
    if (!escalado || escalado === modelo || !modelo || typeof modelo !== "object") return escalado;
    const pantalla = modelo.pantalla && typeof modelo.pantalla === "object" ? modelo.pantalla : {};
    const baseAncho = Number.isFinite(Number(pantalla.ancho)) && Number(pantalla.ancho) > 0
      ? Number(pantalla.ancho) : PANTALLA_POR_DEFECTO.ancho;
    const destinoAncho = escalado.pantalla && Number.isFinite(Number(escalado.pantalla.ancho))
      ? Number(escalado.pantalla.ancho) : baseAncho;
    if (!(destinoAncho > baseAncho)) return escalado;
    const visitar = (n, o) => {
      if (!n || !o || typeof n !== "object" || typeof o !== "object") return;
      const hijos = Array.isArray(n.hijos) ? n.hijos : [];
      const originales = Array.isArray(o.hijos) ? o.hijos : [];
      if (hijos.length === originales.length && hijos.length > 1) {
        const fijos = [], flexibles = [];
        for (let i = 0; i < hijos.length; i++) {
          const hn = hijos[i], ho = originales[i];
          if (!hn || !ho || !hn.rect || !ho.rect ||
              ![hn.rect.x, hn.rect.ancho, ho.rect.x, ho.rect.ancho].every(Number.isFinite)) continue;
          (WIDGETS_DE_ANCHO_FIJO.test(String(ho.tipo || "")) ? fijos : flexibles)
            .push({ n: hn, o: ho });
        }
        if (fijos.length && flexibles.length) {
          for (const { n, o } of fijos) {
            const aLaDerecha = o.rect.x + o.rect.ancho >= baseAncho * 0.9;
            n.rect = { ...n.rect,
              x: aLaDerecha ? destinoAncho - o.rect.ancho : o.rect.x,
              ancho: o.rect.ancho };
          }
          for (const { n, o } of flexibles) {
            const izquierdos = fijos.filter((f) => f.o.rect.x + f.o.rect.ancho <= o.rect.x);
            const derechos = fijos.filter((f) => f.o.rect.x >= o.rect.x + o.rect.ancho);
            const x = izquierdos.length
              ? Math.max(...izquierdos.map((f) => f.n.rect.x + f.n.rect.ancho)) : n.rect.x;
            const der = derechos.length
              ? Math.min(...derechos.map((f) => f.n.rect.x)) : destinoAncho;
            if (der > x) n.rect = { ...n.rect, x, ancho: der - x };
          }
        }
      }
      for (let i = 0; i < hijos.length; i++) visitar(hijos[i], originales[i]);
    };
    visitar(escalado.raiz, modelo.raiz);
    return modeloConGeometriaDeAtributos(escalado, modelo, ancho, alto);
  }

  // Las vistas que responden a un clic, con su aspecto en el modelo. `ejecucion.oyentes` es la fuente
  // (lo que el intérprete registró); el árbol solo aporta el tipo y el texto para la etiqueta. El
  // `idRef` es lo que se manda a `apkc preview --pulsar`, porque no depende del idioma ni del nombre.
  function oyentesDeModelo(modelo) {
    const resumen = resumenEjecucion(modelo);
    if (!resumen || !resumen.oyentes.length) return [];
    const porRef = new Map();
    for (const { nodo } of nodosAplanados(modelo)) {
      if (nodo && typeof nodo.idRef === "string" && nodo.idRef) porRef.set(nodo.idRef, nodo);
    }
    return resumen.oyentes.map((o) => {
      const nodo = o.idRef ? porRef.get(o.idRef) : null;
      return {
        id: o.id || o.idRef,
        idRef: o.idRef,
        tipo: nodo && typeof nodo.tipo === "string" ? nodo.tipo : "",
        texto: nodo ? textoDeNodo(nodo) : "",
      };
    });
  }

  // Anclaje del hot swap sobre la ejecución, no sobre el fuente. `ejecucion.oyentes` trae cada vista
  // con su `oyenteRegistrado.oyente.clase`: esa clase es la que la máquina tiene realmente en memoria
  // y NO cambia cuando `javac` renumera las anónimas al borrar una intermedia. Se busca por `idRef`
  // (o por id), que es lo que el panel envía a `--pulsar`. Devuelve "" si el modelo no publica clase:
  // en ese caso la firma derivada del fuente es solo un recurso de la interfaz, no una prueba.
  function claseOyenteDe(modelo, idRef) {
    const ejecucion = modelo && typeof modelo === "object" ? modelo.ejecucion : null;
    const buscado = String(idRef == null ? "" : idRef);
    if (!ejecucion || !buscado || !Array.isArray(ejecucion.oyentes)) return "";
    const oyente = ejecucion.oyentes.find((o) => o && (o.idRef === buscado || o.id === buscado));
    if (!oyente) return "";
    const lugares = [oyente.oyenteRegistrado, oyente.oyente, oyente];
    for (const lugar of lugares) {
      if (!lugar || typeof lugar !== "object") continue;
      const clase = lugar.clase || (lugar.oyente && lugar.oyente.clase);
      if (typeof clase === "string" && clase) return clase;
    }
    return "";
  }

  // La vista bajo un punto del canvas, en coordenadas lógicas del panel (las mismas que usa el
  // pintor). Gana la más profunda, que es la que un dedo tocaría. Devuelve null fuera del dibujo.
  function nodoEnPunto(modelo, ancho, alto, x, y, desplazamiento = 0, desplazamientoX = 0) {
    if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
    let elegido = null;
    for (const r of rectsEscalados(modelo, ancho, alto, null, desplazamiento, desplazamientoX)) {
      if (x < r.x || y < r.y || x > r.x + r.ancho || y > r.y + r.alto) continue;
      if (!elegido || r.profundidad >= elegido.profundidad) elegido = r;
    }
    return elegido;
  }

  // Compara el árbol XML de origen con el que está pintado. Interacciones,
  // geometría y texto dinámico no son identidad. Los adaptadores, inclusiones,
  // vistas propias y árboles que no se corresponden se dejan en solo lectura.
  const TIPOS_EDITABLES_DESDE_EMULADOR = new Set([
    "LinearLayout", "FrameLayout", "RelativeLayout", "ScrollView", "HorizontalScrollView",
    "TextView", "EditText", "Button", "ImageView", "ImageButton", "CheckBox", "RadioButton",
    "RadioGroup", "Switch", "Space", "View", "ProgressBar", "SeekBar",
  ]);
  function rutaXmlDeVistaEjecutada(real, xml, objetivo) {
    if (!objetivo || !/^id\/[a-zA-Z_][a-zA-Z0-9_]*$/.test(objetivo.id || "") ||
        !/^0x7f[0-9a-f]{6}$/i.test(objetivo.idRef || "")) return null;
    const rutas = [];
    let visitados = 0;
    function mismos(a, b, ruta) {
      if (!a || !b || ++visitados > 512 || ruta.length > 32 ||
          !TIPOS_EDITABLES_DESDE_EMULADOR.has(a.tipo) || a.tipo !== b.tipo ||
          (a.id || "") !== (b.id || "") || a.dibujo) return false;
      if (a.id === objetivo.id || a.idRef === objetivo.idRef) {
        if (a.id !== objetivo.id || a.idRef !== objetivo.idRef || a.tipo !== objetivo.tipo) return false;
        rutas.push(ruta);
      }
      const aa = a.hijos || [], bb = b.hijos || [];
      return aa.length === bb.length && aa.every((n, i) => mismos(n, bb[i], [...ruta, i]));
    }
    return mismos(real, xml, []) && rutas.length === 1 ? rutas[0] : null;
  }

  // La caja del pintor lleva dos escalas: `escala` manda en X y `escalaY` en Y. Solo coinciden cuando
  // el lienzo guarda la proporción de la pantalla; usar una sola para los dos ejes desplaza el
  // hit-test, el contorno y el arrastre respecto a lo que está pintado. Una caja antigua sin `escalaY`
  // cae a `escala`, igual que hace `rectsEscalados`.
  function escalaYDe(caja) {
    return caja && Number.isFinite(caja.escalaY) && caja.escalaY > 0 ? caja.escalaY : caja.escala;
  }

  // Punto del lienzo, ya en píxeles CSS corregidos del borde, pasado a dp con la caja del pintor.
  function puntoModeloEnCaja(caja, p) {
    if (!caja || !caja.valida || !p || !Number.isFinite(p.x) || !Number.isFinite(p.y)) return null;
    return { x: (p.x - caja.x) / caja.escala, y: (p.y - caja.y) / escalaYDe(caja) };
  }

  // Coordenada del evento a píxeles CSS del lienzo. `getBoundingClientRect` incluye el borde de 1 px
  // que `clientWidth` y `clientHeight` no cuentan, así que el factor se calcula en cada eje.
  function puntoDePunteroEn(rect, anchoCss, altoCss, clientX, clientY) {
    const factorX = rect && rect.width > 0 && anchoCss ? anchoCss / rect.width : 1;
    const factorY = rect && rect.height > 0 && altoCss ? altoCss / rect.height : 1;
    return {
      x: (clientX - (rect ? rect.left : 0)) * factorX,
      y: (clientY - (rect ? rect.top : 0)) * factorY,
    };
  }

  // Los nodos que el pintor no dibuja: `visible: false` o `visibilidad` gone/invisible ocultan también
  // a los descendientes. El hit-test aplica la misma regla para que un menú cerrado no robe la selección
  // al nodo visible que hay debajo.
  function nodosOcultos(modelo) {
    const ocultos = new Set();
    const marcar = (nodo) => {
      if (!nodo || typeof nodo !== "object" || ocultos.has(nodo)) return;
      if (nodo.visible === false || nodo.visibilidad === "gone" || nodo.visibilidad === "invisible") {
        const pila = [nodo];
        while (pila.length) {
          const actual = pila.pop();
          ocultos.add(actual);
          for (const hijo of Array.isArray(actual.hijos) ? actual.hijos : []) pila.push(hijo);
        }
        return;
      }
      for (const hijo of Array.isArray(nodo.hijos) ? nodo.hijos : []) marcar(hijo);
    };
    marcar(modelo && modelo.raiz);
    return ocultos;
  }

  // El nodo más profundo cuyo `rect` contiene el punto. Si no hay ningún hijo bajo el punto pero el
  // punto cae dentro de la raíz, se selecciona la raíz (`[]`): su tipo, orientación, padding y fondo
  // también se editan. La raíz no se borra ni se mueve.
  function golpeEn(modelo, x, y) {
    const ocultos = nodosOcultos(modelo);
    let mejor = null;
    const dentro = (r) => r && Number.isFinite(r.ancho) && Number.isFinite(r.alto) &&
      x >= r.x && x <= r.x + r.ancho && y >= r.y && y <= r.y + r.alto;
    const recorrer = (nodo, ruta, profundidad) => {
      if (ocultos.has(nodo)) return;
      const r = nodo && nodo.rect;
      if (profundidad > 0 && dentro(r)) {
        if (!mejor || profundidad >= mejor.profundidad) mejor = { ruta, profundidad, nodo };
      }
      const hijos = nodo && Array.isArray(nodo.hijos) ? nodo.hijos : [];
      hijos.forEach((hijo, i) => recorrer(hijo, ruta.concat(i), profundidad + 1));
    };
    if (modelo && modelo.raiz) recorrer(modelo.raiz, [], 0);
    if (mejor) return mejor;
    if (modelo && modelo.raiz && !ocultos.has(modelo.raiz) && dentro(modelo.raiz.rect)) {
      return { ruta: [], profundidad: 0, nodo: modelo.raiz };
    }
    return null;
  }

  // PRIORIDAD_MENU: el desplegable de la app se pinta encima de las filas que hay detrás y el
  // framework entrega el toque a lo que ve el usuario, no al contenedor más profundo. Se reconoce
  // por el prefijo declarado `id/menu_` del modelo —nunca por un texto ni por un idRef escrito a
  // mano— y solo gana sobre las filas sintéticas `id/list:N` que `vista-previa.js` inventa para el
  // adaptador. `rectsEscalados` ya descartó los nodos ocultos y los descendientes de un padre
  // invisible, así que todo candidato aquí está visible. Entre dos ítems del desplegable, o entre
  // dos vistas cualesquiera que no sean ese par, sigue mandando la profundidad de siempre.
  const esItemDeMenu = (id) => String(id || "").startsWith("id/menu_");
  const esFilaSintetica = (idRef) => /^id\/list:\d+$/.test(String(idRef || ""));

  // La vista que ATIENDE un clic en ese punto: la más profunda que además registró el listener. Un
  // toque sobre el hijo de un contenedor con `OnClickListener` sube hasta el contenedor, como el
  // reparto de eventos del framework; si ninguna de las que contienen el punto escucha, no hay clic.
  function oyenteEnPunto(modelo, ancho, alto, x, y, desplazamiento = 0, desplazamientoX = 0, rectsPintados = null) {
    if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
    let elegido = null;
    for (const r of (rectsPintados || rectsEscalados(modelo, ancho, alto, null, desplazamiento, desplazamientoX))) {
      if (!r.oyente || !r.idRef) continue;
      if (x < r.x || y < r.y || x > r.x + r.ancho || y > r.y + r.alto) continue;
      if(r.clip && (x<r.clip.x||y<r.clip.y||x>=r.clip.x+r.clip.ancho||y>=r.clip.y+r.clip.alto))continue;
      const ganaAlMenu = esItemDeMenu(r.id) && elegido && esFilaSintetica(elegido.idRef);
      const filaNoRoba = esFilaSintetica(r.idRef) && elegido && esItemDeMenu(elegido.id);
      if (filaNoRoba) continue;
      if (!elegido || ganaAlMenu || r.profundidad >= elegido.profundidad) elegido = r;
    }
    return elegido?.idRefPulsacion ? {...elegido,idRef:elegido.idRefPulsacion} : elegido;
  }

  // ¿Esta vista admite texto del usuario? Es la misma lista que el intérprete rechaza con `--escribir`
  // sobre cualquier otro tipo; mantenerla aquí evita abrir un campo donde el aparato no dejaría teclear.
  function esEditableTexto(tipo) {
    return TIPOS_CON_TECLADO.has(String(tipo || ""));
  }

  // El texto propio de una vista editable, con el rect que recibió el toque como prueba de identidad.
  // Solo cuenta el MISMO idRef y un tipo que admita teclado: un contenedor con el mismo idRef (o con
  // cualquier otra clave `texto*`) no puede prestarle su texto al EditText. `textoDeNodo` sigue
  // rigiendo la pintura; aquí se leen solo `texto` y `textoDinamico` del nodo tocado.
  function textoEditableDe(rect, nodo) {
    if (!rect || !nodo || nodo.idRef !== rect.idRef || !esEditableTexto(nodo.tipo)) return "";
    if (typeof nodo.textoDinamico === "string" && nodo.textoDinamico !== "") return nodo.textoDinamico;
    return typeof nodo.texto === "string" ? nodo.texto : "";
  }

  // La vista editable bajo un punto, en las mismas coordenadas lógicas que el pintor. Se elige la más
  // profunda, como en `oyenteEnPunto`, para que un EditText dentro de un contenedor con listener se
  // quede con el toque en vez de disparar el clic del padre.
  function editableEnPunto(modelo, ancho, alto, x, y, desplazamiento = 0, desplazamientoX = 0) {
    if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
    let elegido = null;
    for (const r of rectsEscalados(modelo, ancho, alto, null, desplazamiento, desplazamientoX)) {
      if (!r.idRef || !esEditableTexto(r.tipo)) continue;
      if (x < r.x || y < r.y || x > r.x + r.ancho || y > r.y + r.alto) continue;
      if (!elegido || r.profundidad >= elegido.profundidad) elegido = r;
    }
    return elegido;
  }

  return Object.freeze({
    modeloConPantalla,
    modeloConGeometriaDeAtributos,
    modeloParaEmulador,
    modeloParaFramebuffer,
    oyentesDeModelo,
    claseOyenteDe,
    nodoEnPunto,
    rutaXmlDeVistaEjecutada,
    escalaYDe,
    puntoModeloEnCaja,
    puntoDePunteroEn,
    nodosOcultos,
    golpeEn,
    oyenteEnPunto,
    esEditableTexto,
    textoEditableDe,
    editableEnPunto,
  });
}
