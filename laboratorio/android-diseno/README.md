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

### Orden de hermanos

`reordenarHijo(xml, ruta, indice)` mueve un elemento a un índice final entero
dentro de **su mismo contenedor admitido** (lineal o marco). No cambia de
contenedor ni traslada las
reglas de layout. Se permutan exclusivamente los tramos de elemento; los
separadores (comentarios entre hermanos, espacios, CRLF, etiquetas contiguas)
permanecen en su posición del documento. Un comentario dentro del subárbol sí
viaja con él. Aplicar la ruta devuelta al índice original restaura la fuente
exacta; si dos tramos son idénticos, no se inventa un cambio. El anfitrión
continúa siendo responsable de validar la revisión, aplicar y registrar el undo.

Se rechazan raíz, rutas/índices fuera de rango o no enteros, padres sin soporte de contenedor,
rutas que atraviesen elementos sin soporte de contenedor, espacio de nombres
por defecto ajeno, contenido mixto del padre y XML rechazado por el parser
estricto compartido. La clasificación de contenedores sigue la aproximación
del diseñador, no una prueba de herencia Android de clases personalizadas.
La prueba `test-reordenar-hijo.mjs` verifica fuentes compactas, BOM/CRLF,
comentarios, atributos y namespaces preservados, permutaciones inversas y
rectángulos antes/después de dos contenedores lineales anidados y marcos
superpuestos. La API conserva la reordenación de marcos; el editor Studio
puede limitar las acciones de su jerarquía a los padres lineales.

### Espaciado por lado

La ficha ofrece los cuatro lados físicos y los atajos horizontal/vertical
de `padding` y, solo en hijos, de `layout_margin`. El valor general,
por eje o por lado admite medidas no negativas y referencias locales
`@dimen/nombre`. El anfitrión debe suministrar el mapa base de medidas
literales del proyecto; un nombre no resuelto no certifica el resultado.
La ficha no ofrece ni acepta nuevas referencias a dimen del framework;
conserva atributos importados sin reescribirlos automáticamente.

Una escritura cambia exclusivamente el atributo solicitado; una entrada
vacía lo quita. Si el nodo declara un atajo global, del eje correspondiente,
Start/End en el eje horizontal o un estilo que la vista previa no resuelve,
la ficha oculta el lado físico afectado y el mutador rechaza el cambio sin
tocar el XML. Un eje nuevo tampoco se ofrece cuando un atajo general, un
lado del mismo eje o un estilo puede competir con él. Si ese eje ya existe
en un XML importado ambiguo, `leerPropiedades` devuelve `soloQuitar: true`
con el motivo: el mutador permite retirar exclusivamente su atributo o
conservarlo intacto, no cambiarlo ni reescribir los afectados. Los valores
generales existentes conservan su comportamiento previo. Los atributos de
espaciado del espacio `tools:` no se aplican al modelo.

El contrato de precedencia heredado del modelo estático coincide con el
modelo compilado en su fixture de espaciado anterior, pero no demuestra
equivalencia con Android nativo cuando se superponen atajos o estilos.
Esta ficha no cambia esa precedencia, no convierte el layout a LTR ni
descompone atajos. Las medidas negativas de margen físico/eje siguen sin
ofrecerse: el modelo estático todavía las limita y no se afirma fidelidad.
Los tests nuevos comparan XML, rectángulos y cajas editadas con sus
equivalentes literales en el renderer compartido, sin un dispositivo Android.

### Bolsas de estilos propios (API pura y geometría opt-in)

El motor exporta `crearCatalogoEstilos(fuentes, {paquete})` y
`atributosAndroidConEstilo(atributos, catalogo, namespacesHeredados)`.
Las fuentes son un snapshot coherente `[{ruta:"res/values/styles.xml",xml}]`
de los XML de `res/values/` (no sólo "styles.xml": cualquier values base).
El host deberá suministrar el nombre de paquete real y los namespaces
heredados del nodo de layout. El motor no abre archivos ni selecciona
configuraciones. No hace falta duplicar el parser en el anfitrión.

```js
const catalogo = crearCatalogoEstilos(valuesSnapshot, {paquete: "org.ejemplo"});
const bolsa = catalogo.resolver("@style/Base.Child");
// bolsa.estado: resuelto | parcial | no-resuelto | invalido
// Cada item conserva {paquete, nombre, valor, estilo, ruta}.
const datos = atributosAndroidConEstilo(atributosXml, catalogo, nsHeredados);
// datos.propios: Map de atributos Android escritos directamente.
// datos.efectivos: Map con bolsa Android y sobreescritura XML exacta.
// datos.bolsa: diagnóstico de la referencia style, si existe.
```

La resolución de padres sigue
[AAPT2 ResourceParser::ParseStyle](https://android.googlesource.com/platform/frameworks/base/+/refs/heads/main/tools/aapt2/ResourceParser.cpp):
padre explícito gana a inferencia por punto; `parent=""` impide inferir;
los hijos reemplazan los items del mismo paquete/nombre. Los prefijos
de paquetes en los items admiten aliases declarados de recursos, por
ejemplo `xmlns:a="http://schemas.android.com/apk/res/android"`, y
`res-auto` pertenece al paquete real. Un nombre propio sin paquete no
se convierte en atributo Android. XML Android explícito gana incluso
cuando vale cero o `@null`; un prefijo falso o no vinculado no gana.

La bolsa conserva **valores escalares fuente**, con entidades XML
decodificadas, no valores tipados como `resources.arsc`. Por tanto
`resuelto` sólo significa linaje local de la bolsa completo: las
referencias `@dimen/...`, `@color/...`, `?attr/...`, strings con
escapes Android, etc. se conservan sin resolver. No se decide tema,
`defStyleAttr`, tema de framework, variantes `values-*`, producto
ni feature flags. Las fuentes no disponibles o ajenas y los items
complejos se reportan; en una bolsa parcial sólo se publican las
declaraciones locales conocidas, no un estilo ficticio. Un item
complejo oculta el homónimo heredado y no se transmite como escalar.
Duplicados, ciclos, profundidad excesiva o estilo inválido no se
resuelven; el XML directo sigue disponible. Los límites del snapshot
son 256 archivos, 2 Mi caracteres, 10 000 items y 32 padres.

**Estado de integración:** el consumidor puro puede entregar
`modeloDeLayout(xml,{manifiesto,catalogoEstilos:catalogo})` (también
`pintarLayout`). Se aplican sólo las familias geométricas ya modeladas:
padding, margen, mínimos, gravedad, visibilidad, dirección explícita,
`layout_width/height`, `layout_weight` y `layout_gravity` dentro de
los contenedores ya modelados.
`nodo.atributos` sigue siendo el XML escrito; `nodo.estiloGeometria`
indica estado de la bolsa, declaraciones raw que entraron en el
modelo y diagnósticos. Una declaración raw no garantiza que su valor
haya sido resuelto (por ejemplo un `?attr` de un padding). Los enums
desconocidos no se publican como direcciones resueltas. Sin catálogo,
el comportamiento previo sigue intacto. Todavía no se aplican desde
style otras familias como textColor, textSize, drawables o temas,
ni se modifica el
inspector, OPFS o la página pública. El host debe transportar el
snapshot exacto de values (incluidos borrador/conflicto) y el paquete.
No se devuelve al editor un atributo que parezca escrito de forma
directa si procede de un estilo. Extracto del oráculo
AAPT2: cuatro estilos compilados con el padre inferido, padre
explícito y desactivación de inferencia, aliases y paquete local;
el AXML contiene style y la declaración explícita de paddingEnd.
`APKC_AAPT2=... APKC_ANDROID_JAR=... node laboratorio/prueba-estilo-oraculo.mjs`
compila el fixture propio y contrasta las bolsas e IDs.

Para comprobar el mismo XML compilado por AAPT2 y leído por Go,
`APKC_AAPT2=... APKC_ANDROID_JAR=... sh laboratorio/pruebas-estilos/compilar-fixture.sh <salida>`
genera tres APK inertes: modern, legacy y parent de framework con
referencias `?attr`. Materializar preview*.go y ejecutar con
`APKC_ESTILO_APK`, `APKC_ESTILO_APK_LEGACY`, `APKC_ESTILO_TEMA_APK`
apuntando a esas APK y `APKC_ESTILO_MODELO`,
`APKC_ESTILO_MODELO_LEGACY`, `APKC_ESTILO_TEMA_MODELO` apuntando a
salidas JSON: `go test -run '^TestEstilo(Geometria|Margen)' -v .`.
El navegador contrasta geometría/render con los JSON:
`CHROMIUM=... node laboratorio/pages/test-estilo-modelo.cjs laboratorio moderno.json legacy.json tema.json`.
El tema externo no se inventa, sólo se usa la declaración local
resoluble. No es una comparación contra un Android físico.

### LayoutParams de estilos propios

[AOSP ViewGroup.LayoutParams](https://android.googlesource.com/platform/frameworks/base/+/master/core/java/android/view/ViewGroup.java)
obtiene ancho/alto de los atributos estilados;
[AOSP LinearLayout.LayoutParams](https://android.googlesource.com/platform/frameworks/base/+/master/core/java/android/widget/LinearLayout.java)
obtiene peso y gravedad del mismo modo. Los cuatro se resuelven contra
la bolsa propia compilada/declarada, por ID de atributo Android, dando
prioridad al XML directo. Se conservan 0dp/peso 0 explícitos, @dimen local,
match_parent y wrap_content. La medida usa los valores efectivos sin
insertarlos como atributos fuente. La colocación mantiene los límites
previos de cada contenedor (no se añaden reglas RelativeLayout,
baselines ni una nueva política de medida). El modelo conserva cajas
cero; el pintor existente sigue usando su proyección visual mínima.
Si ancho/peso procede de ?attr sin tema, no se publica un valor
resuelto; se conserva el respaldo aproximado del medidor, no una
medición Android.

El fixture de
`laboratorio/pruebas-layoutparams/compilar-fixture.sh`
se genera con APKC_AAPT2 y APKC_ANDROID_JAR, incluyendo el layout
principal y "theme_limits". Ejecutar
`APKC_LAYOUTPARAMS_APK=... APKC_LAYOUTPARAMS_MODELO=... APKC_LAYOUTPARAMS_TEMA_MODELO=... go test -run '^TestEstiloLayoutParamsAPK$' -v .`
y comparar JSON con
`CHROMIUM=... node laboratorio/pages/test-estilo-layoutparams.cjs laboratorio main.json tema.json`.
La prueba Node
`node laboratorio/prueba-estilo-layoutparams.mjs`
comprueba doce hijos, override cero de ancho/alto/peso, herencia de
LayoutParams y el límite del tema sin contexto. No afirma compatibilidad
con todas las variantes de Android ni prueba un dispositivo físico.
