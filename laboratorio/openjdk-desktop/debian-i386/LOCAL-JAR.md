# Selector experimental de JAR de escritorio

La página toma un archivo elegido mediante el selector del navegador,
hasta 1 MiB por defecto. Un disco preparado con el perfil opcional de
abajo admite un principal de hasta 2 MiB. Crea en memoria un CD ISO-9660 con una sola entrada y nombre
fijo `APP.JAR`. No envía el JAR por HTTP ni lo escribe en el anfitrión.
El CD se inserta después de que Linux arranca para que el firmware nunca
intente arrancar el archivo elegido. Linux lo monta en modo
`ro,nodev,nosuid,noexec`. Se compara el SHA-256 leído por el invitado con el
archivo de entrada en la prueba.

El invitado v86 no expone NIC, relay ni 9p. La comprobación del invitado
rechaza una interfaz enlazada a un dispositivo o una ruta IPv4. Linux
puede enumerar túneles/dummy puramente internos. El proceso de la
aplicación no tiene capacidades para configurarlos. La sesión tampoco
recibe credenciales ni archivos del anfitrión.

El preflight y `java -jar /mnt/apkc-input/app.jar` se ejecutan como
UID/GID 1000, sin capacidades y con `NoNewPrivs`. Se comprueban esos
indicadores en `/proc/self/status` desde Java y se rechazan archivos sin
`Main-Class`, manifiestos con `Class-Path` fuera de los JAR locales seleccionados, metadatos de agentes,
nombres de entradas no admitidos y expansiones declaradas mayores de 8 MiB por JAR.
Los recursos interiores admiten nombres UTF-8 de hasta 240 bytes. Se rechazan
rutas ambiguas y duplicados canónicos sin cambiar los nombres que usa Java.
La clase de entrada puede usar identificadores Java Unicode, por ejemplo
`méxico.Inicio`, sin caracteres de control o invisibles. No cambia la
política de nombres de bibliotecas. El preflight verifica solo el encabezado
de la clase de inicio (la variante que selecciona el JDK en un JAR
`Multi-Release`) y, para la entrada modular, el del descriptor. Si requiere
una versión de Java más reciente que la del invitado o funciones preview, la
interfaz muestra el motivo sin exponer datos del archivo. No interpreta
clases adicionales ni garantiza que las bibliotecas durante la ejecución
sean compatibles. [Formato JVM de referencia, §4.1](https://docs.oracle.com/javase/specs/jvms/se17/html/jvms-4.html#jvms-4.1).
Un atributo `Class-Path` vacío no declara dependencias; `.` y otras rutas
de directorio siguen sin admitirse.
Se admiten hasta 512 entradas ZIP por JAR y 2,048 en total con sus bibliotecas.
La prueba de estos límites no inicia la JVM invitada ni ejecuta el JAR elegido:
`javac -d /tmp/apkc-intake-check LocalJarGuard.java intake-fixtures/CheckArchiveLimits.java`,
luego `java -cp /tmp/apkc-intake-check CheckArchiveLimits` desde este directorio.
Para comprobar también la entrada internacional y las versiones, añade
`intake-fixtures/CheckEntryVersion.java intake-fixtures/Inicio.java` a
esa compilación y ejecuta `java -cp /tmp/apkc-intake-check CheckEntryVersion`.
Solo se ejecuta el pequeño JAR de prueba que esas fuentes construyen, no se
ejecutan archivos seleccionados por el usuario en la máquina anfitriona.
El preflight **no** certifica que el código Java sea seguro. Solo usa
JAR de confianza; el kernel invitado es un pin experimental. Cerrar la
pestaña descarta la máquina; no hay persistencia prevista.

Un proceso Java distinto captura el Xvfb del invitado para dibujarlo en
el Canvas y le envía clic/teclas. La aplicación no aporta los
fotogramas ni controla el descriptor del puerto serie de salida. No
utiliza Java del anfitrión. El laboratorio espera una ventana X11 realmente mapeada y un fotograma
válido antes de activar el Canvas. La detección usa el socket y la
autenticación privados del invitado; no identifica la aplicación por
sus colores ni depende del título. Un JAR de consola que se cierra
sin abrir una ventana muestra su código de salida. Si la máquina o el
JAR no presentan una ventana en 210 segundos, la sesión se descarta
y se puede volver a abrir. También se puede cancelar manualmente.

La prueba actual limita el teclado a pulsaciones
de texto ASCII y Enter. Con un puente compatible, también admite Ctrl
más una letra, Tab, Mayús + Tab y Esc mediante botones. No demuestra
compatibilidad universal, arranque
rápido, OpenGL, audio, impresoras o portapapeles.

La presentación X11 negocia un acuse para cada clic cuando el puente invitado lo permite.
La segunda captura se programa después de presentar la primera captura de ese clic, no al
ponerlo en cola en el navegador. Las capturas de arranque no cuentan como acuse. El puente
anterior sigue usando los clics y el refresco de siempre. Una captura puede confirmar que
el puente recibió el clic, no que la aplicación visitante lo aceptó.

## Puntero del puente serie

Una vez disponible el Canvas, el invitado acepta `P 1 x y` (presionar),
`M x y` (mover mientras se mantiene presionado), `R 1 x y` (soltar)
y `X` (soltar en la última posición, o no hacer nada si ya está suelto).
Solo usa el botón principal, con coordenadas enteras dentro de 640 × 480.
`P` y `M` no generan PNG; `R` y `X` sí, al igual que el ya existente
`S` que puede refrescar durante el arrastre. `C`, `T` y `E` se usan
fuera de un arrastre. Un error o fin de entrada suelta el botón; no
deshace acciones que el programa X11 ya observó, y la aplicación
puede reaccionar a esa liberación. El navegador solo activa este protocolo cuando el invitado anuncia
`APKC_LOCAL_JAR_POINTER_V1`; con una imagen antigua conserva el toque.

## Construir y probar

```sh
tool=laboratorio/openjdk-desktop/debian-i386
tmp=$(mktemp -d)
mkdir -p "$tmp/classes"
javac --release 17 -encoding UTF-8 -d "$tmp/classes" \
    laboratorio/openjdk-desktop/OpenJdkSwingDesktop.java \
    "$tool/SwingGuestSerialDisplay.java" "$tool/LocalJarGuard.java" "$tool/X11VisibleWindow.java" \
    "$tool/SwingGuestPointerHarness.java" "$tool"/local-fixtures/*.java
java -cp "$tmp/classes" SwingGuestPointerHarness
python "$tool/compile-bridge.py" "$tmp/bridge.jar"
jar cfe "$tmp/painter.jar" proof.painter.PaintToggle -C "$tmp/classes" proof/painter/PaintToggle.class
jar cfe "$tmp/gauge.jar" proof.controls.GaugePad -C "$tmp/classes" proof/controls/GaugePad.class
jar cf "$tmp/no-main.jar" -C "$tmp/classes" proof/painter/PaintToggle.class
jar cfe "$tmp/drag.jar" proof.drag.DragPad -C "$tmp/classes" proof/drag
python "$tool/extract-tinycore-kernel.py" "$PINNED/TinyCore-11.0.iso" "$tmp/vmlinuz"
python "$tool/stage.py" --offline --local-jar-loader "$CACHE_DEB" \
    "$tmp/bridge.jar" "$tmp/artifacts"
CHROME=/path/to/chromium node "$tool/probar-jar-local-chromium.cjs" \
    "$PINNED" "$tmp/vmlinuz" "$tmp/artifacts/boot.gz" "$tmp/artifacts/desktop.ext2" \
    "$tmp/painter.jar" "$tmp/gauge.jar" "$tmp/no-main.jar"
```

Para abrir la página manualmente, ejecuta el mismo comando Node con
`APKC_SERVE_ONLY=1` y omite los últimos tres JAR. Abre la URL local que
imprime en el mismo computador. El servidor escucha solo en loopback,
admite únicamente GET y sirve rutas fijas de código y disco. Los artefactos
son temporales, no se incluyen en Git.
Con ese mismo servidor exclusivo de loopback, la sonda de arrastre envía
el protocolo del invitado directamente para verificar movimiento,
cancelación y nueva pulsación con Swing real, sin depender del manejo
de gestos del navegador:

```sh
CHROME=/path/to/chromium node "$tool/probar-arrastre-local.cjs" \
    http://127.0.0.1:PUERTO "$tmp/drag.jar"
```

## Abrir desde la distribución del laboratorio

Usa `preparar-java-desktop.py` y `servir.py` como se describe en el
[README principal del laboratorio](../../README.md#java-de-escritorio-linux-y-openjdk-dentro-de-chromium).
El selector también se puede comprobar por su flujo integrado con una
distribución sin imágenes, otra con las imágenes instaladas y el
`painter.jar` de la receta:

```sh
CHROME=/path/to/chromium node "$tool/probar-modo-laboratorio.cjs" \
    "$DIST_BARE" "$DIST_READY" "$tmp/painter.jar"
```

`node "$tool/test-desktop-session.cjs"` comprueba fotogramas tempranos,
una ventana demorada, errores explícitos y que un fotograma pendiente
no sobreviva al cierre/reinicio.

## Seleccionar el ejecutable de prueba X11 i386

No es un cargador de ejecutables arbitrarios. Con el mismo JAR de puente
de la receta anterior, añade `--local-x11-fixture` a la preparación:

```sh
python3 "$tool/stage.py" --offline --local-jar-loader --local-x11-fixture \
    "$CACHE_DEB" "$tmp/bridge.jar" "$tmp/elf-artifacts"
python3 laboratorio/preparar-java-desktop.py "$DIST" "$PINNED" \
    "$tmp/vmlinuz" "$tmp/elf-artifacts"
python3 laboratorio/servir.py "$DIST"
```

Esto compila el cliente Xlib de prueba a partir del código del repositorio
y las bibliotecas i386 validadas. Guarda el ELF **fuera** de la distribución
en `$tmp/elf-artifacts/apkc-native-dialog.elf`. En **Java de escritorio**
elige **X11 i386 (prueba aprobada)** y selecciona ese archivo. El navegador
comprueba ELF32 i386 y SHA-256 antes de arrancar; una comprobación
independiente del huésped compara los bytes montados con su pin fijo.
Los archivos se entregan por el CD virtual de solo lectura y sin permisos
de ejecución. El huésped copia los bytes exactos a un directorio propio
de root sin permiso de escritura para la aplicación. Los ejecuta como
UID/GID 1000, sin capacidades y con `NoNewPrivs`, sin NIC. El navegador no
sube los bytes, no ejecuta el ELF en el anfitrión y no habilita este modo si
los artefactos normales no incluyen el perfil.

```sh
node "$tool/test-local-elf-iso.cjs"
CHROME=/path/to/chromium node "$tool/probar-elf-local.cjs" "$DIST" \
    "$tmp/elf-artifacts/apkc-native-dialog.elf"
```

El perfil anterior verifica que el cliente aprobado arranca y dibuja su
ventana. Para probar también el enfoque de teclado y el diálogo de
ese mismo ejecutable en el **mismo selector**, añade
`--local-x11-twm "$TWM_DEB"` al comando de preparación. El paquete se
comprueba con el mismo pin de Debian que usa el [arnés de twm](native-x11/twm/README.md);
no se ejecutan scripts instaladores. Solo el arranque de ELF inicia
twm. El perfil Java no cambia. El huésped no usa el servidor X del
ordenador anfitrión ni permite conexiones X11 remotas. El botón se
habilita cuando aparece la ventana X11 visible del cliente, no una
decoración de twm. Ejecuta `probar-elf-local.cjs` con `twm` como tercer
argumento para comprobar la entrada y cerrar el diálogo. Sigue siendo
solo el ejecutable aprobado, no un escritorio o cargador universal.

## Un JAR principal y bibliotecas locales

Si su manifiesto tiene, por ejemplo, `Class-Path: palette.jar tools.jar`,
elige el JAR principal y esos dos archivos en **Bibliotecas JAR
(opcional)**. El navegador conserva los nombres de las bibliotecas
sencillas y las coloca junto al principal en el mismo CD virtual, sin
enviar archivos al servidor. El huésped verifica que el conjunto
coincide con el manifiesto antes de iniciar el Java real. La JVM sigue
resolviendo el `Class-Path` y las variantes Multi-Release; el laboratorio
no reescribe el manifiesto ni mezcla bytecode.

Se admiten hasta 12 bibliotecas de 1 MiB cada una (por defecto 1 MiB para
el JAR principal). Los nombres deben estar en minúsculas, sin espacios
ni directorios, con hasta 23 caracteres antes de `.jar`. No se
buscan dependencias en Internet, no se aceptan rutas relativas con
subdirectorios, enlaces, dependencias transitivas declaradas, ni
archivos adjuntos que el manifiesto no pida. Dentro de la VM pueden
seguir faltando JVM más recientes, bibliotecas nativas, servicios,
memoria o APIs del sistema.

```sh
sh "$tool/classpath-fixtures/build.sh" "$tmp/classpath-fixtures"
CHROME=/path/to/chromium node "$tool/probar-classpath-chromium.cjs" "$DIST" \
    "$tmp/classpath-fixtures"
```

La prueba abre un JAR ejecutable sin la clase auxiliar, que viene en
una biblioteca Multi-Release aparte. La implementación Java 17 pinta
un color distinto al de la versión base; el clic comprueba que vuelve
a usar esa biblioteca real. Los casos negativos usan archivos de
prueba escritos para el arnés y no ejecutan su clase principal.

## Controles táctiles
En pantallas pequeñas la ventana se ajusta sin variar sus coordenadas X11.
Toca para hacer clic. Mueve el dedo más de 8 píxeles dentro de la ventana
para arrastrar con el botón primario de X11; los movimientos seguidos se
agrupan. Salir de la ventana, perder el foco o cancelar el toque libera el
botón sin emitir otro clic. El desplazamiento normal sigue disponible
**fuera** de la ventana.

Para escribir, toca primero el campo dentro de la ventana X11 y luego usa
**Escribir en la ventana** para abrir el teclado del navegador. **Enviar** pasa
hasta 12 letras ASCII o números por vez. Cuando el puente X11 anuncia
`APKC_LOCAL_JAR_CASE_TEXT_V1`, tanto el formulario táctil como el teclado sobre
el lienzo respetan mayúsculas y minúsculas; el puente suelta Mayús después de
cada letra mayúscula. Con un puente antiguo el formulario conserva su conversión
a minúsculas. **Enter** envía esa tecla a la ventana. Para un atajo, escribe
una letra y pulsa **Ctrl + letra**; por ejemplo, `m` envía Ctrl+M a la ventana
activa de X11. El botón solo aparece si el puente del invitado lo anuncia.
Con un puente compatible, **Tab**, **Mayús + Tab** y **Esc** envían esas
teclas a X11 desde botones separados. Pulsar Tab o Esc físicamente sigue
controlando el navegador, no el invitado. El puente no ofrece aún flechas
ni escritura Unicode/IME dentro de Swing.

Desde esta carpeta, `node test-desktop-ctrl.cjs` comprueba la negociación del
puente y el orden de texto/atajos con un UART simulado; no arranca X11.
`node test-desktop-special.cjs` verifica lo mismo para Tab, Mayús + Tab y Esc.

`CHROME=/ruta/a/chromium node probar-controles-moviles.cjs` comprueba el
selector real, escalado del lienzo, entradas táctiles de Chromium en vertical
y horizontal, desplazamiento exterior y comandos enviados a un invitado de
prueba. Para los dos JAR Swing reales, añade `APKC_MOBILE=1` al comando
de `probar-jar-local-chromium.cjs` anterior. Con `APKC_SINGLE_PAINTER=1` basta
el primer JAR y se arranca un único invitado. No es una prueba en teléfono.

Para verificar arrastre real, deja activo el servidor local anterior y usa
`APKC_MOBILE=1 CHROME=/ruta/a/chromium node probar-arrastre-local.cjs URL drag.jar`.
La prueba toca la interfaz de Chromium, no invoca comandos de entrada del
invitado directamente, y comprueba cuatro colores distintos de la ventana
Swing (arrastre, cancelación, nuevo arrastre y liberación).

## Un solo disco para escritorio y consola

En una imagen nueva de terminal aparece «Argumentos de consola». Escribe un
argumento por línea, sin sintaxis de shell: por ejemplo, una sola línea
`--help`. Se conservan los espacios y cada línea llega después del nombre
del JAR o del módulo. Los datos viajan solo en el CD virtual local en un
archivo fijo de hasta 1 KiB; nunca en la línea de arranque ni en la red.
Una imagen de terminal anterior sigue abriendo JAR sin argumentos. El modo
normal de consola y ventanas ofrece el mismo campo si el disco acredita
el perfil mixto de argumentos. Abrir una ventana después no reinicia Java
ni vuelve a preprocesar argumentos. Los discos mixtos anteriores conservan
su comportamiento sin argumentos.
Al preparar un disco nuevo, el almacén sin conexión necesita también
`libc-bin.deb` del registro fijado. Solo se copian los datos `C.utf8`
de Debian i386, no sus programas ni scripts de instalación. El lanzador
nativo de Java necesita esos datos para interpretar argumentos UTF-8;
`file.encoding` por sí solo no cambia la codificación de argv.

Compila el puente con `compile-bridge.py`; la lista del archivo incluye
el inspector de JAR y su clase interna, el visor X11 y todas las clases
del puntero. Con el mismo `bridge.jar` prepara el invitado combinado:

```sh
python "$tool/stage.py" --offline --local-jar-loader --local-tty \
    "$CACHE_DEB" "$tmp/bridge.jar" "$tmp/combined"
python laboratorio/preparar-java-desktop.py "$DIST" "$PINNED" \
    "$tmp/vmlinuz" "$tmp/combined"
```

Opcionalmente, para incluir el perfil X11 nativo aprobado, agrega a
`stage.py` los argumentos `--local-x11-fixture --local-x11-twm "$TWM_DEB"`
con el paquete Debian fijado y ya presente. No se añade otro escritorio
ni un proceso de shell del anfitrión. Al preparar la distribución se
verifica la huella del disco contra `terminal-profile.sha256`.

Con la distribución anterior servida localmente, ejecuta las sondas en
orden y sin cambiar el disco entre una y otra:

```sh
APKC_MOBILE=1 CHROME=/ruta/chromium node "$tool/probar-arrastre-local.cjs" \
    http://127.0.0.1:8765/java-desktop/ /ruta/drag.jar
CHROME=/ruta/chromium node laboratorio/terminal/probar-consola-real.cjs \
    http://127.0.0.1:8765 - /ruta/tui.jar
```

Usa los JAR de prueba compilados de las fuentes de este repositorio.
No se deben publicar las imágenes ni los binarios del invitado.

## JAR modular con clase principal del módulo

El mismo selector admite un JAR con `module-info.class` explícito y
`ModuleMainClass` (generado por `jar --main-class`), aunque el archivo no
tenga un manifiesto JAR. Selecciona **Java (.jar)** para Swing o **Java en
consola (.jar)** para línea de comandos. El huésped valida el descriptor
y la clase principal, y ejecuta OpenJDK con el JAR como única ruta de
módulos; no descompila ni empaqueta las clases. Para este caso no se
seleccionan bibliotecas: el módulo puede requerir solo módulos que ya
incluye el OpenJDK del huésped. No se admiten módulos automáticos,
opciones anónimas de Java ni rutas de módulos suministradas por la vista.
Si el JAR contiene `Main-Class`, conserva el arranque anterior
mediante `java -jar` y su regla de bibliotecas explícitas.

Usa `compile-bridge.py` para construir el puente del mismo commit. El
arnés abre dos módulos con clases principales no exportadas y sin
manifiesto; ambas confirman que se ejecutan en el módulo nombrado del
Boot Layer, no en el classpath sin nombre:

```sh
sh "$tool/module-fixtures/build.sh" "$tmp/modules"
CHROME=/path/to/chromium node "$tool/probar-modulos-chromium.cjs" "$DIST" \
    "$tmp/modules" "$tmp/painter.jar"
```

La distribución de esta prueba debe incluir `--local-tty` para el
fixture de consola. El arnés comprueba entrada/salida de ese módulo,
un clic del módulo Swing, el rechazo de un descriptor sin clase
principal y la regresión del JAR tradicional. No prueba grafos con
varios módulos, nuevas versiones de Java ni servicios nativos.

### Refresco sin pérdida con recibo de versión

Un puente antiguo anuncia `APKC_LOCAL_JAR_FRAME_REUSE_V1` después del mapa
válido. El panel envía `S2 <versión visible>` si recibió ese anuncio; antes
usa `S` como siempre. El puente compara los
307200 píxeles RGB antes de repetir el PNG: si son iguales al cuadro que
el navegador dice haber mostrado, responde `SWING_FRAME_SAME <versión>`.
Si cambió algún píxel, el navegador solicita versión 0 o ya se olvidó
esa versión, entrega `SWING_FRAME_PNG_V2 <versión> <PNG>` íntegro.
El puente conserva sólo las dos últimas capturas negociadas en esa
sesión, porque un PNG puede seguir en tránsito cuando llega la solicitud
del cuadro anterior. Una comparación de hash no
sustituye la igualdad de píxeles. No se modifica la compresión, el límite
del PNG ni el formato de las respuestas a C, T, E y demás entradas.

El panel sólo acepta el recibo si corresponde al cuadro realmente pintado
en la sesión actual y no hay otro PNG aún en decodificación. Un cuadro
de entrada con formato anterior invalida esa referencia. Un recibo válido
indica progreso sin repintar; un recibo antiguo, inválido o previo a la
decodificación no lo hace. En el puente antiguo el temporizador de
recuperación permite pedir un PNG entero de nuevo.

El puente nuevo negocia `APKC_LOCAL_JAR_REFRESH_RECEIPT_V1` al arrancar,
antes de comprobar si la ventana ya está disponible. El panel manda
`S3 <recibo> <versión visible>` y conserva solo una solicitud sin responder
más una petición posterior agrupada. Solo `SWING_FRAME_REFRESH_DONE <recibo>`
libera esa solicitud; la respuesta puede traer antes un PNG o SAME con el
mismo recibo, o solo DONE si todavía no hay ventana. Un cuadro de entrada,
un recibo anterior, un PNG sin etiqueta o una espera larga no autorizan
otro refresco. Se mantiene el límite de arranque y el cierre de sesión;
una conexión que deja de responder no se inunda con reintentos. No retira
los comandos compatibles enviados antes de negociar.
`node test-desktop-refresh-receipt.cjs` prueba esta carrera en las tres
resoluciones sin iniciar v86.

Pruebas locales: `node test-desktop-session.cjs` cubre los controles del
protocolo, incluyendo disco antiguo, recibo inválido y sesión cerrada;
`SwingGuestCaptureHarness` comprueba una ráfaga repetida, un píxel alterado,
recuperación tras una versión obsoleta y una sesión nueva. Son pruebas
unitarias con Node y OpenJDK anfitrión.

Prueba real del transporte: `probar-rune-pestanas.cjs --verify-static-refresh`
comprueba que el menú de Rune no cambie ni un píxel dentro de cada pasada
y mide siete refrescos en Chromium/OpenJDK 17 i386, sin NIC. Con el mismo
navegador, invitado y versión sin modificar de Rune, el caché de una
entrada envió 7 PNG (51346 B); el de dos, un PNG que seguía en cola y
7 recibos (7475 B en total). Son bytes de respuesta UART, no una medición
de velocidad ni una garantía para pantallas cambiantes. En ambas pruebas
se comprobó el cierre de sesión.

Regresión adicional con los dos IDs y el mismo Rune original: se abrió
una segunda pestaña, se ingresó `apkcproof` en un solo envío, la
primera siguió vacía y al regresar a la segunda volvió a aparecer el
texto. La sesión cerró con código cero. Durante la interacción se
observaron 24 PNG negociados y sólo un recibo de repetición, así que
no se extrapola el ahorro del menú estático a la edición activa.

### Abrir XCalc de Debian en X11

Como alternativa al cliente de prueba, prepara una imagen que sólo
admita el XCalc i386 original de Debian Bookworm. Consigue
[`x11-apps_7.7+9_i386.deb`](https://deb.debian.org/debian/pool/main/x/x11-apps/x11-apps_7.7+9_i386.deb)
y comprueba su origen contra el índice firmado de Debian. El constructor
verifica el paquete y el ejecutable contra hashes fijos antes de copiar
los recursos; no instala ni ejecuta nada en el anfitrión.

```sh
python3 "$tool/stage.py" --offline --local-jar-loader \
    --local-x11-xcalc "$XCALC_DEB" "$CACHE_DEB" "$tmp/bridge.jar" "$tmp/xcalc-artifacts"
python3 laboratorio/preparar-java-desktop.py "$DIST" "$PINNED" \
    "$tmp/vmlinuz" "$tmp/xcalc-artifacts"
python3 laboratorio/servir.py "$DIST"
```

En **Java de escritorio**, pulsa **Abrir XCalc**. El navegador no necesita
un archivo seleccionado: el constructor guardó únicamente ese binario
aprobado dentro de la imagen (no ejecutable en ese lugar). La preparación
comprueba el hash de la imagen contra el perfil generado y Linux verifica
el SHA-256 fijo antes de ejecutar su copia sin privilegios. No hay subida,
descarga externa ni ejecución en el anfitrión.

Como alternativa, el selector **X11 i386 · XCalc (Debian)** todavía acepta
el archivo local `$tmp/xcalc-artifacts/xcalc.elf` con sus verificaciones
anteriores. Una imagen admite un perfil ELF a la vez; sigue abriendo JAR
de escritorio y admite la consola si también fue preparada con
`--local-tty`. Las imágenes antiguas no muestran el botón nuevo y no se
publica la imagen ni el ejecutable con este código.

Con la distribución servida, `probar-xcalc-preflight.cjs URL_LOCAL`
prueba cuándo se muestra el botón y la configuración de arranque mediante
un v86 simulado. La prueba real del botón usa `APKC_XCALC_BUILTIN=1` con
el arnés `keyboard-fixtures/xcalc-reference/probar-xcalc.cjs`.

### Preparar y abrir XCalc sin construir APKC Web

Con la caché Debian existente, el paquete firmado de XCalc y los recursos
v86 ya descargados, prepara y sirve la distribución con un solo comando:

```sh
python3 laboratorio/preparar-xcalc-local.py /ruta/nueva/xcalc-local \
  --debs "$CACHE_DEB" --xcalc-deb "$XCALC_DEB" \
  --v86 "$PINNED" --tinycore-iso "$PINNED/TinyCore-11.0.iso" --serve
```

También puedes indicar `--kernel "$tmp/vmlinuz"` si ya lo extrajiste.
Requiere Python 3.11+, un JDK 17+, `dpkg-deb` y `mke2fs`. No descarga
ningún recurso, no usa APKC Web ni compila el prototipo Java/Wasm y no
abre el navegador solo. Abre la URL que imprime el servidor, disponible
en `127.0.0.1`, y pulsa **Abrir XCalc**. Los datos temporales de
construcción se borran; deja sitio para dos imágenes de unos 450 MiB
durante el proceso.

Después puedes volver a servir la misma carpeta, sin reconstruir la
imagen: `python3 laboratorio/servir.py --java-desktop-only /ruta/nueva/xcalc-local`.

Para revisar la caché antes de construir:

```sh
python3 laboratorio/preparar-xcalc-local.py --check \
  --debs "$CACHE_DEB" --xcalc-deb "$XCALC_DEB" \
  --v86 "$PINNED" --tinycore-iso "$PINNED/TinyCore-11.0.iso"
```

La revisión lista juntos los archivos ausentes, de tamaño incorrecto o
con SHA-256 distinto, y muestra las fuentes Debian fijadas cuando
corresponde. Usa los nombres de caché de `packages.lock.json`:
`<Package>.deb`. No descarga nada, no crea una imagen ni arranca un
servidor. La preparación normal ejecuta la misma revisión antes de
invocar el compilador.

## Principal de 2 MiB (perfil optativo)

Reconstruye el puente con `compile-bridge.py`, prepara el disco habitual
con `stage.py ... --local-jar-loader --local-jar-v2` e instálalo con
`preparar-java-desktop.py`. El servidor anuncia la capacidad sólo si el
sello `jar-intake-v2.sha256` coincide con el disco servido. Sin ese sello
se conserva 1 MiB. No se combina con el perfil dedicado JavaFX y no cambia
el límite del ELF aprobado. La misma ruta es compatible con la consola
si el disco también se prepara con su perfil correspondiente.

El perfil permite **2 MiB comprimidos para el JAR principal**, hasta 12
bibliotecas declaradas de hasta 1 MiB cada una, y **13 MiB comprimidos
sumados**. Se conservan 512 entradas por JAR, 2.048 por lote,
4 MiB por entrada expandida, 8 MiB expandidos por JAR y 32.000.000 bytes
expandidos por lote. El navegador aplica los límites antes de leer
archivos y al crear el ISO; el invitado verifica antes de leer/hash,
repite los límites de admisión y no lanza el JAR si faltan los marcadores
del perfil y puente. No se extraen los archivos ni se cambian permisos,
rutas, orígenes permitidos o requisitos de aislamiento.

Para reproducir el caso de frontera sin descargar una aplicación, compila
`intake-fixtures/LargePainter.java` como Java 8 en `classes/` y empaquétalo:

```sh
python3 intake-fixtures/build-swing-fixture.py \
  classes/proof/intake/LargePainter.class painter-2m.jar 2
CHROME=/ruta/chromium node intake-fixtures/probar-v2-swing-real.cjs \
  http://127.0.0.1:8765 painter-2m.jar
```

El JAR de prueba contiene exactamente 2 MiB y coloca un recurso cerca del
final. El botón Swing debe cambiar de azul a verde únicamente si la JVM
puede leer ese recurso. Pasar `1` al empaquetador genera el control de
1 MiB, también válido para una imagen sin v2. No uses el JAR de prueba
en la JVM del host; el arnés lo abre mediante el selector en Chromium.


Con `APKC_LOCAL_JAR_NAVIGATION_KEYS_V1`, las cuatro flechas sin
modificadores del Canvas y los botones táctiles rotulados envían una sola
pulsación X11 por acción (`N up/down/left/right`). No se envían al PTY,
no se repiten al mantenerlas pulsadas y un invitado anterior no las
recibe. La consola, una ventana oculta o los cuadros no aceptados
conservan sus reglas actuales de entrada.

Para la prueba mixta real, compila `mixed-x11/MixedArgvWitness.java` con
OpenJDK 17 (o `javac --release 17 -encoding UTF-8`), crea un JAR cuyo Main-Class es
`MixedArgvWitness` y usa el servidor local con el disco nuevo:
`node mixed-x11/test-argv-chromium.cjs http://127.0.0.1:PUERTO /ruta/witness.jar`.
Comprueba siete argumentos exactos (espacios, UTF-8, vacío, un literal
`@archivo` y uno con forma de opción JVM), una ventana Swing real y el
mismo proceso al volver a la consola.

### Foco de teclado inicial opcional (prototipo)

En la vista mixta la opción empieza apagada en cada sesión. No manda
nada al activarla ni al mostrar una ventana. Solo una flecha sin
modificadores o Enter, mientras se ve el Canvas, puede ofrecer el foco
de teclado a la única ventana elegible del Xvfb privado. Si ya existe
foco en una ventana real, se conserva y la tecla sigue la ruta normal.
Varias ventanas, una ventana no utilizable o un diálogo reconocido
impiden una oferta. Para escoger el destino manualmente, toca
dentro de la ventana en lugar de activar la opción.

El puente usa `GetInputFocus` y vuelve a comprobar la ausencia de
foco real y la ventana única en una sección acotada de
`GrabServer` y `UngrabServer`. Si la ventana declara
`WM_TAKE_FOCUS` en `WM_PROTOCOLS`, envía un `ClientMessage`
con la hora real del servidor a su cliente. No asigna por sí mismo
el foco al marco de la aplicación. Sondea la aceptación con un plazo de 400 ms y verifica el parentesco del destino
real; si la oferta no se puede confirmar, no se entrega la tecla optativa
a un destino incierto. No hay mecanismo comparable para una ventana
sin ese protocolo en este prototipo. Véanse las [reglas de foco ICCCM](https://xorg.freedesktop.org/archive/X11R7.7/doc/xorg-docs/icccm/icccm.html#input_focus_)
y el [proxy de OpenJDK 17](https://github.com/openjdk/jdk17u/blob/master/src/java.desktop/unix/classes/sun/awt/X11/XFocusProxyWindow.java).

`X11VisibleWindowHarness` prueba las solicitudes exactas, la hora del
servidor, la aceptación por un hijo del destino y los casos negativos.
Compila el testigo junto a `X11VisibleWindow.java` y empaqueta su clase
principal. El JAR de prueba, no el runtime, confirma el preestado `None`
en el Xvfb privado y no se debe ejecutar en el anfitrión:

```sh
javac --release 17 -d classes X11VisibleWindow.java mixed-x11/ExplicitKeyFocusWitness.java
jar cfe witness.jar ExplicitKeyFocusWitness -C classes .
node mixed-x11/test-explicit-focus-chromium.cjs http://127.0.0.1:8765 witness.jar
```

### Refresco de una ventana activa

En el modo mixto, una vez que la ventana se muestra con acuses de
refresco, se pide como máximo una captura cada 1,2 segundos (1,8 segundos
en 1024 × 768) además de los refrescos de interacción. Un sondeo no
reintenta ni encola otra captura si el puerto está ocupado. Un cuadro
sin cambios no redibuja; esta cadencia no es vídeo en tiempo real.
Al volver a la consola, ocultar la pestaña o cerrar la sesión se cancela
el sondeo. Al volver de la consola a la ventana, el primer cuadro se solicita sin usar
la caché de la vista anterior.

`node test-desktop-live-refresh.cjs` verifica los límites y la propiedad
del puerto con reloj simulado. `node test-mixed-view-browser.cjs --live`
(y `--wide --live`) usa Chromium táctil con doble de UART, muestra el
cuarto cuadro y comprueba que pasar a consola detiene las solicitudes.

### Snake publicado (contraejemplo de entrada)

El JAR original de [TiboStr/snake](https://github.com/TiboStr/snake/blob/e66294b72a407d3c4d882fb9670a8327b9baa7ca/snake.jar)
tiene clases Java 11, 15 607 bytes y SHA-256
`4768e9e108f8dbf32e053ec6a73438d21b1b04ae0278d92f8b34378cac18d803`.
`probar-snake-publicado.cjs` exige el perfil mixto 1024 × 768, confirma
una ventana real con la cabeza verde de 10 × 10 píxeles y verifica que
el botón táctil envía `N up` al UART de pantalla. Al validar este archivo,
la cabeza visible no cambió tras el clic en el juego ni la flecha.
La prueba queda roja de forma intencionada hasta explicar el punto
entre la entrega al invitado, el foco de Java y el nuevo cuadro.
No constituye una prueba positiva de juego ni limita las demás apps.

Para aislar el foco sin clic previo y reducir el riesgo de que la cabeza
esté fuera de la captura, `probar-snake-foco-explicito.cjs` espera un
cuadrado verde de 10 × 10 en el centro vertical y a la izquierda de
x=751 antes de tocar Arriba una vez. Exige dos posiciones posteriores con
la misma x y distinto y para aceptar un giro. La ejecución con Chromium
táctil vio (420, 360), envió `F N up` y el invitado confirmó el foco;
hubo nuevas solicitudes S3, pero no se observó un segundo cuadrado verde
completo dentro del plazo. Sigue siendo un diagnóstico no aprobado, no una
prueba de giro ni una confirmación de que el juego recibió la tecla.

### Prueba del punto de entrada en el invitado real

Con el disco mixto preparado localmente, compila el archivo propio
`intake-fixtures/Inicio.java` con `javac -encoding UTF-8 --release 17` y
empácalo con clase de inicio `méxico.Inicio`. Ejecuta
`node intake-fixtures/test-entry-guest.cjs http://127.0.0.1:8765 inicio.jar unicode`
desde este directorio con Playwright instalado. La prueba verifica la
línea exacta de salida, el cierre con código 0 y la ausencia de ventana
gráfica. Una copia de esa clase con versión de bytecode 65 puede usarse
con la opción `too-new` para comprobar el aviso sin ejecutar la clase.
Se observaron ambos resultados en Chromium táctil con v86/OpenJDK 17
sin red. No se prueban así requisitos de versión en dependencias que
todavía no hayan sido cargadas.

### Snake original con el C1 directo

`probar-snake-c1-directo.cjs` selecciona C1 explícitamente en la
distribución preparada de digest
`962893b57526e5d35693f020709812b40c77e19172cc6f84a9bacea38e9e79ed`.
Usa el JAR original sin auxiliar y exige una cabeza completa de
10 × 10 en un cuadro nuevo, y=360 y x≤550, antes de un único toque.
El resultado positivo requiere el recibo de foco real y dos
cuadros posteriores con la misma x y y decreciente. No basta ver
la tecla en el UART.

En el ensayo de Chromium táctil se vio (440,360) en el cuadro 3.
El toque ocurrió 122 ms después de presentar ese cuadro y produjo
exactamente un `F N up`. El invitado confirmó el foco unos 716 ms
después del envío. Los cinco cuadros observados tras el toque no
contenían el color verde de la cabeza en el área de 1024 × 768.
No se confirmó el giro ni se repitió el arranque. La ubicación al
momento de enviar la tecla no puede deducirse de un PNG recibido
antes: el juego se mueve mientras los cuadros cruzan el puente y
el tablero original es más ancho que la captura. Tampoco se midió
si el `KeyListener` de Snake recibió esa tecla.

### Rueda del ratón de la ventana X11 (bridge actualizado)

El puente invitado anuncia `APKC_LOCAL_JAR_WHEEL_V1` después de detectar
una ventana mapeada y también debe anunciar el protocolo de recibos
`APKC_LOCAL_JAR_CLICK_RECEIPT_V1`. Sólo entonces una rueda vertical
real sobre el Canvas visible y enfocado puede llegar al invitado; la
vista de consola, los puentes anteriores, los eventos sintéticos,
los modificadores (incluido Ctrl para zoom) y el desplazamiento
horizontal conservan su comportamiento previo. No se convierte un gesto
táctil en rueda ni se capturan eventos de la página fuera del Canvas.

El comando `W2 id x y pasos` usa la posición dentro de los píxeles de la
pantalla invitada y entre uno y tres pasos por evento, negativos hacia
arriba y positivos hacia abajo. El puente valida todos los campos
antes de mover el puntero e invocar `Robot.mouseWheel` dentro de X11
del invitado. Usa el recibo de captura de entrada ya existente.
No se encolan ráfagas de rueda mientras hay un recibo pendiente:
se descartan y nunca se reproducen más tarde al cambiar de ventana.

Pruebas de fuente: `SwingGuestPointerHarness` con un dispositivo falso
comprueba límites y ausencia de acción en entradas inválidas; en
`test-desktop-wheel-browser.cjs` se prueban eventos reales de Chromium
en escritorio y viewport táctil, con UART/PNG de prueba, recibos válidos
y obsoletos. No se realiza inyección en el X11 anfitrión. Hace falta
reconstruir el disco invitado con el bridge y verificar una aplicación
real con rueda para considerar comprobada la ruta completa en v86;
un disco antiguo no recibe este comando.

Una receta de prueba para ese próximo arranque: compilar el fixture
`local-fixtures/SwingWheelProbe.java` con JDK 17 y empaquetar su clase
principal `SwingWheelProbe` en un JAR. Incluye un `JScrollPane` de 120
filas numeradas y una etiqueta con el índice de la primera fila visible.
Abrirlo en el perfil estándar, enfocar su ventana, mover la rueda
sobre la lista (primero abajo y luego arriba), esperar los recibos y
comparar el índice y las capturas. Verificar el mismo proceso al volver
de la consola, y que los gestos sobre la página fuera de la ventana no
mueven el contenido invitado. No usar un JAR externo ni el X11 del
anfitrión para dar por válida esta prueba.

### Teclas de edición y página en la interfaz de ventana

En un bridge que anuncie `APKC_LOCAL_JAR_PAGE_KEYS_V1`, PageUp/PageDown
del teclado físico con el Canvas enfocado se convierten en
`D pageup` y `D pagedown`, con sus códigos AWT exactos (una pulsación
por evento, sin repetir automáticamente). No se capturan combinaciones
con Ctrl/Alt/Meta/Mayús, composición, Tab y Escape, ni eventos sintéticos.
El texto físico pendiente se entrega antes de la tecla, como en
Backspace/Delete/Home/End, y no se envía si hay un arrastre o un Enter
pendiente. No se toma el portapapeles del anfitrión.

Para el teclado táctil o el acceso explícito, la sección plegable
**Edición y páginas** de la ventana expone únicamente las teclas anunciadas
por el invitado: Retroceso y Suprimir (`EDIT_KEYS_V1`), Inicio y Fin
(`LINE_EDGE_KEYS_V1`), Re Pág y Av Pág (`PAGE_KEYS_V1`).
Está cerrada inicialmente; cada botón tiene al menos 44 px de alto y ancho.
La consola no muestra estos controles y un disco antiguo no recibe comandos
de página. Cerrar la sesión restablece la sección.

`SwingGuestTextHarness` verifica los códigos AWT y rechazos exactos
sin enviar teclas al anfitrión. `test-desktop-editing-browser.cjs`
usa la interfaz de producción con transporte UART/PNG de prueba en
Chromium de escritorio y táctil a 320 px. Comprueba los tres niveles
de negociación, pulsaciones reales, orden con texto, ausencia de repetición,
modificadores y eventos sintéticos, navegación existente, tamaño táctil,
cambio a consola y vuelta a la ventana. No arranca v86. Para comprobar
los efectos reales sobre Swing/X11, reconstruir el bridge y el disco
invitado con la receta en `JAVA-DESKTOP-READY.md`; luego usar, por ejemplo,
`local-fixtures/SwingWheelProbe.java` y enfocar su lista. Pulsar Av Pág,
Re Pág y comprobar que el índice visible varía correctamente, tanto
por teclado físico como por los botones táctiles. No usar un JAR externo.
