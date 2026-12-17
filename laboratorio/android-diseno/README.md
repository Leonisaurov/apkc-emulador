# Diseño Android reutilizable

APKC Emulator mantiene el motor de diseño y el pintor Android. APKC Studio es
el anfitrión: abre XML, resuelve recursos del proyecto, administra el documento
y su historial, y presenta las herramientas de autoría. La página del simulador
no monta ni importa herramientas de edición.

Importa `index.mjs` como módulo y pasa el pintor Android del **mismo** commit
(`import * as render from ".../vendor/vista-previa.js"`):

- `crearDisenoAndroid(render, { pantalla })` construye la instancia sin un DOM,
  OPFS, eventos globales, servidor ni editor particular. Ni lee ni escribe archivos.
- `modeloDeLayout(xml, opciones)` acepta un snapshot con mapas de strings,
  colores y dimensiones. `pintarLayout(canvas, xml, opciones)` delega el dibujo
  al pintor y no toca el último cuadro si el XML es incompleto.
- `rutaXmlDeVistaEjecutada` solo vincula nodos editables con evidencia de la
  misma identidad y estructura. `nodoEnPunto`, `editableEnPunto` y
  `oyenteEnPunto` comparten geometría con el pintor.
- Las operaciones puras `leerPropiedades`, `escribirPropiedad`,
  `insertarElemento`, `moverEnMarco`, `reordenarHijo` y `borrarElemento`
  devuelven resultados sobre XML. El anfitrión decide cuándo aplicarlos.
- `diagnosticarXml`, autocompletado XML e indexación de recursos siguen siendo
  utilizables incluso sin canvas.

El layout estático es una aproximación Android; no ejecuta el APK ni presenta
como escribible una propiedad runtime sin un origen XML inequívoco.
