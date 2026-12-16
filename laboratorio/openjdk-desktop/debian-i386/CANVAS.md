# Ventana Swing de prueba dibujada en Chromium

Este modo abre el **mismo Xvfb dentro del invitado Linux** y ejecuta la
prueba real con componentes de `java.desktop`. La interfaz no vuelve a
dibujar Swing con HTML: muestra los PNG que la propia JVM invitada
captura con AWT Robot. El mismo Robot inyecta las entradas en X11 con
XTST. Todo viaja por puertos serie virtuales de v86, sin socket de vídeo,
red del invitado ni JVM del anfitrión.

Es un arnés para una prueba de escritorio conocida, no un instalador o
un explorador de JAR arbitrarios. Actualiza tras cada evento admitido:
clic izquierdo, lote de hasta 12 caracteres ASCII alfanuméricos y
Enter. El teclado completo, refresco continuo, redimensionamiento,
archivos y compatibilidad con otras aplicaciones quedan fuera del
arnés; no son una limitación deliberada de Swing/OpenJDK.

```sh
tool=laboratorio/openjdk-desktop/debian-i386
tmp=$(mktemp -d)
mkdir -p "$tmp/classes"
javac --release 17 -encoding UTF-8 -d "$tmp/classes" \
    laboratorio/openjdk-desktop/OpenJdkSwingDesktop.java \
    "$tool/SwingGuestSerialDisplay.java" "$tool/X11VisibleWindow.java"
jar cfe "$tmp/demo.jar" SwingGuestSerialDisplay \
    -C "$tmp/classes" OpenJdkSwingDesktop.class \
    -C "$tmp/classes" SwingGuestSerialDisplay.class \
    -C "$tmp/classes" 'SwingGuestSerialDisplay$Pointer.class' \
    -C "$tmp/classes" 'SwingGuestSerialDisplay$PointerDevice.class' \
    -C "$tmp/classes" 'SwingGuestSerialDisplay$ReusableCapture.class' \
    -C "$tmp/classes" 'SwingGuestSerialDisplay$1.class' \
    -C "$tmp/classes" X11VisibleWindow.class
python "$tool/extract-tinycore-kernel.py" "$PINNED/TinyCore-11.0.iso" "$tmp/vmlinuz"
python "$tool/stage.py" --offline --visible-fixture "$CACHE_DEB" \
    "$tmp/demo.jar" "$tmp/artifacts"
CHROME=/path/to/chromium node "$tool/probar-canvas-en-chromium.cjs" \
    "$PINNED" "$tmp/vmlinuz" "$tmp/artifacts/boot.gz" "$tmp/artifacts/desktop.ext2"
```

Los PNG capturados por Playwright quedan junto a los artefactos
temporales, nunca en Git. El escenario solo se considera aceptado
si la página muestra la captura de la ventana inicial, el clic en el
Canvas abre el diálogo real, se escribe `swing42`, Enter agrega la fila y
la captura final cambia. El recibo debe decir
`V86_REAL_SWING_CANVAS_CLICK_TEXT_ENTER_OK`.

Comprobado con Chromium: cuatro capturas de escritorio sucesivas
(inicial, diálogo, texto, resultado). La serie del invitado mostró
`OPENJDK_SWING_READY sun.awt.X11.XToolkit` y
`OPENJDK_SWING_RECORD 1 swing42`. Se leyeron 78 652 928 bytes del disco con
2548 peticiones Range locales; no hubo WebSockets ni peticiones a otros
orígenes. En modo interactivo no se usa la rutina automatizada
`--robot-proof`: la entrada proviene de los eventos del navegador.
