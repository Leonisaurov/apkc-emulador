# Iconos locales de APK instaladas

El emulador Android independiente puede pintar PNG de la biblioteca local si
la aplicación de la lista usa `ApplicationInfo.loadIcon` y la aplica a un
`ImageView`. La prueba no depende de ApkShare ni de archivos de terceros.

Se elige la misma versión de cada paquete que publica la ROM de arranque; el
APK activo prevalece. Se intentan rasterizar hasta 8 iconos. El catálogo de bytes locales usado
también por la preparación de una APK admite 32 fuentes, hasta 8 MiB en total
y 4 MiB por fuente. Una APK sin bytes disponibles o que exceda estos límites
puede figurar en la lista, pero no puede prepararse y se indica al solicitarla.
Solo se admite PNG con dimensiones de hasta 256 × 256, resuelto por el
manifiesto y la tabla de recursos del mismo paquete. Si está ausente, es
adaptativo/XML, vectorial, WebP/JPEG, excede las cotas, está dañado o su
paquete/huella no coincide, se conserva el comportamiento genérico previo.

El catálogo del arranque pasa solo paquete y huella. El APK original queda en
la biblioteca OPFS; la copia de arranque no sale de la memoria efímera del
worker. El volcado descarta el metadato del icono y conserva el estado del
invitado. El navegador no contacta a servidores de imágenes ni ejecuta otros
APK para leer su icono. No es una prueba de fidelidad de temas ni de Android
nativo.

## Prueba local completa

Construir el sitio con `laboratorio/pages/build.sh` usando el clon desechable
de APKC Web que pide el script. Después, copiar la fuente de prueba al
directorio ensamblado `apkc/` (solo en el clon desechable):

```sh
cp laboratorio/pages/iconos-fixture_test.go "$WEB/apkc/iconos_pages_fixture_test.go"
mkdir -p "$FIXTURES"
(cd "$WEB/apkc" && ICON_FIXTURE_DIR="$FIXTURES" APKC_ANDROID_JAR="$SDK_JAR" \
  go test -run '^TestEmitBrowserIconFixtures$' -v .)
python3 laboratorio/pages/smoke-iconos.py "$SITE/apkc-emulador" "$FIXTURES"
```

El guion instala y abre APK sintéticos en Chromium bajo un origen de bucle
local, sobre COOP/COEP y OPFS reales. Verifica colores de ambas filas aun con
ids de recurso y de vista iguales, iconos faltantes/dañados sin píxeles
prestados, recarga, limpieza del lote y ningún metadato de iconos en el volcado.
No publicar los APK de prueba: se generan fuera del directorio desplegado.

## Escalado explícito en la vista Android

Un `ImageView` con `android:scaleType="fitCenter"` puede ampliar un bitmap
pequeño para aprovechar el área interior: centra la imagen manteniendo su
proporción y dejando intacto el relleno asimétrico. El campo opcional
`imagenAjuste` conecta el AXML compilado con el render común. La prueba en
Chromium de escritorio y táctil distingue este caso del dibujo anterior
(`8×4` frente a `24×12` en un bitmap sintético con padding); no altera la
escala para una vista sin ese atributo ni implementa el resto de ScaleType.

[Referencia de Android: ImageView.ScaleType](https://developer.android.com/reference/android/widget/ImageView.ScaleType)

Para comprobar la lista que ve la propia app invitada, sin comprobar colores:

```sh
python3 laboratorio/pages/smoke-inventario-invitado.py "$SITE/apkc-emulador" "$FIXTURES"
```

La biblioteca conserva cuatro SHA-256 distintos: dos paquetes de prueba, una
segunda revisión de uno de ellos y el visor. En el modelo de la lista que
construye el visor mediante `PackageManager.getInstalledPackages(0)`, cada
paquete figura una sola vez, también al alternar Android y Java sin reiniciar
y al volver a abrir el visor después de recargar. Son APK sintéticos; no
se prueba APK Share directamente ni el Android del dispositivo anfitrión.

## Color declarado de la barra de estado

Si el visor ya dibuja la decoración clásica, la banda superior usa un
`android:statusBarColor` opaco del tema activo que se pueda resolver. El
fondo de la actividad, la banda inferior y el criterio para mostrar las bandas
no cambian. No se añaden iconos de sistema, no se emula
`windowLightStatusBar` y no se interpreta edge-to-edge ni colores
translúcidos. Esto no demuestra fidelidad de toda una app.

[Referencia de Android: statusBarColor](https://developer.android.com/reference/android/R.attr#statusBarColor)

## Estilo de lista declarado por la app

El fondo opaco declarado por la lista y su divisor quedan dentro de su área
medida. Los renglones conservan su color de texto declarado, aunque coincida
con el color por defecto del visor. Sin un estilo declarado, se mantiene
el respaldo visual de la lista anterior.

## Host integrado en APKC Studio

Ambos anfitriones comparten en `shared-emulator.mjs` la selección por
paquete, la precedencia de la versión activa y el presupuesto del catálogo.
Cada uno conserva su almacén OPFS existente, sin fusionar proyectos ni
migrar las APK guardadas. Studio toma sus fichas de identidad medida, lee
solo las candidatas que caben en el presupuesto y comprueba el SHA-256
antes de enviarlas junto con la orden de arranque. El nonce liga esos
bytes al comando y a la primera sesión viva que lo reproduce. Cuando se
abre otro APK se sustituye esa copia en RAM; no se escriben bitmaps ni
copias del APK para el icono. La ROM de arranque solo cita la huella.
El mismo decodificador Go verifica que el icono PNG pertenece al paquete.
