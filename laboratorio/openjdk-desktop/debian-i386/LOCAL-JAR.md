# Selector experimental de JAR de escritorio

La página toma un archivo elegido mediante el selector del navegador,
hasta 1 MiB. Crea en memoria un CD ISO-9660 con una sola entrada y nombre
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
`Main-Class`, manifiestos con `Class-Path` externo, metadatos de agentes,
nombres de entradas no admitidos y expansiones declaradas mayores de 8 MiB.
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
de texto ASCII y Enter y no demuestra compatibilidad universal, arranque
rápido, OpenGL, audio, impresoras o portapapeles.

## Construir y probar

```sh
tool=laboratorio/openjdk-desktop/debian-i386
tmp=$(mktemp -d)
mkdir -p "$tmp/classes"
javac --release 17 -encoding UTF-8 -d "$tmp/classes" \
    laboratorio/openjdk-desktop/OpenJdkSwingDesktop.java \
    "$tool/SwingGuestSerialDisplay.java" "$tool/LocalJarGuard.java" "$tool/X11VisibleWindow.java" \
    "$tool"/local-fixtures/*.java
jar cfe "$tmp/bridge.jar" SwingGuestSerialDisplay \
    -C "$tmp/classes" OpenJdkSwingDesktop.class \
    -C "$tmp/classes" SwingGuestSerialDisplay.class -C "$tmp/classes" LocalJarGuard.class \
    -C "$tmp/classes" X11VisibleWindow.class
jar cfe "$tmp/painter.jar" proof.painter.PaintToggle -C "$tmp/classes" proof/painter/PaintToggle.class
jar cfe "$tmp/gauge.jar" proof.controls.GaugePad -C "$tmp/classes" proof/controls/GaugePad.class
jar cf "$tmp/no-main.jar" -C "$tmp/classes" proof/painter/PaintToggle.class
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
