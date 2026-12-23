# Atributos visuales declarados en bolsas de estilo

XML Design consume los cuatro atributos Android efectivos `textSize`,
`textColor`, `background`, `textColorHint` del catálogo existente. Se
aplica la misma prioridad bolsa padre/hijo → atributo explícito que en
el modelo compilado. Un `@null` o valor desconocido explícito no revive
el valor heredado. No se modifica el XML fuente. El fondo explícito de
un campo editable conserva el indicador correspondiente del modelo.

Local `@dimen` se normaliza a dp al igual que la referencia compilada
(incluidas cadenas acotadas y detección de ciclo); no se resuelven
recursos de framework por su nombre local. El catálogo de colores y
el pintor conservan sus límites preexistentes: no se reconstruyen
selectores/drawables, variantes de recursos ni una cascada de tema
Android completa. El alfa de la pista conserva el contrato ARGB del
pintor; la representación general de alfa de texto/fondo no cambia.

Pruebas reproducibles desde la raíz:

```sh
node laboratorio/prueba-estilo-texto.mjs
CHROMIUM=/ruta/chromium node laboratorio/pages/test-estilo-texto.cjs

APKC_AAPT2=/ruta/aapt2 APKC_ANDROID_JAR=/ruta/android.jar \
  laboratorio/pruebas-estilo-texto/compilar-fixture.sh /tmp/estilo-texto.apk
# WEB es una copia desechable de APKC Web en el pin de pages/build.sh.
sh laboratorio/materializar-preview.sh "$PWD" "$WEB"
(cd "$WEB/apkc" && APKC_ESTILOTEXTO_APK=/tmp/estilo-texto.apk \
APKC_ESTILOTEXTO_MODELO=/tmp/estilo-texto.json go test -run '^TestEstiloTextoAPK$')
CHROMIUM=/ruta/chromium node laboratorio/pages/test-estilo-texto.cjs laboratorio /tmp/estilo-texto.json
```

El último comando compara los resultados del pintor y cada píxel de
XML Design contra el modelo de APK compilado, con Chromium de escritorio
y táctil. Sin JSON independiente únicamente se comprueba XML Design.
Se conserva una prueba de regresión del recorte del glifo, descrita abajo.

El fixture por defecto desplaza las vistas 8dp a la derecha; el caso
complementario sin ese relleno evalúa la frontera de la pantalla. Antes
de corregir el recorte se observaron cuatro píxeles diferentes en
`(x,210), (x,211), (x,255), (x,256)`, con x=8 o x=0. Se instrumentaron
53 operaciones de Canvas por modelo: todas eran iguales salvo cinco
rectángulos de recorte; Design usaba la caja completa, el compilado
un borde ficticio de 1px en las etiquetas. La regla ahora usa los
límites completos del widget textual sin adornos, independientemente
de si el modelo trae la medida de hoja de Design; conserva las
condiciones existentes para otros tipos de vista.
El arnés exige igualdad exacta de los píxeles, metadata y SHA de captura
en ambos perfiles del navegador. Repetir también con
`APKC_TEXTSTYLE_EDGE=1` al compilar y al pintar.
Esta prueba no afirma una paridad general de todos los drawables,
fuentes o temas Android.
