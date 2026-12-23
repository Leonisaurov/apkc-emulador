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
La discrepancia de raster conocida se informa explícitamente abajo.

El fixture por defecto desplaza las vistas 8dp a la derecha; el caso
complementario sin ese relleno permite distinguir la frontera del
widget de la frontera global del canvas. Ambas comparaciones con el
modelo AAPT2 en Chromium 151.0.7922.34 registraron cuatro píxeles
diferentes: `(x,210), (x,211), (x,255), (x,256)`, donde x=8 o x=0
respectivamente. No son una prueba de equivalencia de raster general.
La discrepancia acompaña el borde izquierdo del widget, no el borde de
la pantalla. Los rectángulos, colores, tamaño de texto y pista son
idénticos; también se inspeccionaron las seis llamadas fillText
(texto, coordenadas, fuente, alineación, baseline, dirección).
El origen exacto de esos píxeles todavía no se ha determinado.
Repetir el flujo de compilación/modelo/pintura con
`APKC_TEXTSTYLE_EDGE=1` tanto al compilar como al ejecutar el navegador.
El arnés reporta todos los píxeles diferentes hasta cinco, y sólo
reconoce el defecto de cuatro coordenadas exactas o su desaparición;
cualquier otra diferencia falla. Los primeros cuatro widgets no
presentaron discrepancias de píxeles en ninguna variante.
