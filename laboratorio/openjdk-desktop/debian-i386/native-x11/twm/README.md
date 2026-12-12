# Gestor de ventanas X11 real dentro de Chromium

La prueba arranca **twm de Debian i386** en el mismo Xvfb invitado y
abre dos ejecutables nativos, `xev` y `xmessage`. El navegador no construye
las ventanas: solo muestra la captura de la pantalla raíz invitada y
envía la pulsación, posiciones de movimiento y liberación del puntero
por UART virtual. Robot (dentro del invitado) entrega esas entradas
al servidor X11 mediante XTEST. El invitado está sin tarjeta de red;
no usa X.Org del anfitrión ni un servidor remoto.

`twmrc` asigna el botón izquierdo del ratón a mover desde la barra de
título, y el derecho a dimensionar desde la barra. La sonda mide
independientemente ambos rectángulos con el `xwininfo` del invitado y
comprueba los cambios de píxeles, sin inferir la geometría del DOM. Solo
los dos programas del arnés pueden arrancar; este ejemplo no instala
aplicaciones, no constituye un escritorio completo y no cambia el
selector de JAR.

## Repetir

Parta del [ext2 Debian/OpenJDK y los paquetes X11](../README.md).
Consiga el paquete oficial
[`twm_1.0.10-1_i386.deb`](https://deb.debian.org/debian/pool/main/t/twm/twm_1.0.10-1_i386.deb);
se verifica tamaño/SHA-256 del índice firmado de Debian bookworm i386.
Solo se extrae el ejecutable `twm`: no se ejecutan scripts de paquetes.

```sh
tool=laboratorio/openjdk-desktop/debian-i386/native-x11
mkdir -p "$WORK/classes"
javac --release 17 -d "$WORK/classes" "$tool/twm/TwmSerialDisplay.java"
jar cfe "$WORK/fixture.jar" TwmSerialDisplay -C "$WORK/classes" TwmSerialDisplay.class
python3 "$tool/stage-native-x11.py" "$BASE/desktop.ext2" "$X11_UTILS" "$XCB_SHAPE" \
    "$WORK/fixture.jar" "$WORK/native-staging.ext2"
python3 "$tool/twm/stage-twm.py" "$WORK/native-staging.ext2" "$TWM_DEB" "$WORK/twm.ext2"
CHROME=/path/to/chromium node "$tool/twm/probar-twm.cjs" "$PINNED" \
    "$KERNEL" "$BASE/boot.gz" "$WORK/twm.ext2"
```

El programa de prueba invoca `xwininfo` solo con los títulos constantes
de las dos ventanas del arnés. El protocolo no acepta nombres de
procesos, rutas, comandos de shell ni conexiones de red.

## Resultado en Chromium

`V86_GUEST_STOCK_TWM_TWO_WINDOWS_MOVE_RESIZE_AND_KEY_OK`: la ventana
de xev pasó de (343,203) a (373,239) sin cambiar sus 190×130 píxeles.
Luego el borde real de twm la amplió a 236×169 sin mover su origen.
La ventana de xmessage conservó (38,58), 230×110 y su visibilidad en
cada captura. Después de dimensionar, xev recibió la pulsación y
liberación reales de `a`. La prueba hizo 2007 peticiones Range locales
(70 874 624 bytes de disco), en ocho rutas GET para los artefactos;
no abrió WebSockets ni peticiones externas.
