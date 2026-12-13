# Dos clientes X11 nativos en un invitado de Chromium

Usa el Xvfb de Debian i386 que corre dentro de v86, no un servidor X11 en
el anfitrión ni los controles Swing del intérprete reducido. Desde un
Canvas de Chromium, la prueba muestra y controla dos clientes instalados
en el mismo invitado: `xmessage` y `xev` de Debian. Java AWT Robot se usa
solo como adaptador de captura de la pantalla raíz y de entrada XTEST;
no ejecuta ninguna interfaz Swing. Los píxeles y el clic viajan por
puertos serie virtuales. La configuración de v86 desactiva la NIC y el
servidor local solo entrega los artefactos de arranque.

## Repetir

Prepárese el ext2 y la cápsula de arranque mediante la [configuración
anterior](../CANVAS.md). Use el paquete oficial Debian bookworm i386
[`x11-utils_7.7+5_i386.deb`](https://deb.debian.org/debian/pool/main/x/x11-utils/x11-utils_7.7+5_i386.deb),
y [`libxcb-shape0_1.15-1_i386.deb`](https://deb.debian.org/debian/pool/main/libx/libxcb/libxcb-shape0_1.15-1_i386.deb).
Ambos se validan por SHA-256 y tamaño contra el registro de Packages. El
segundo solo añade la dependencia requerida por `xwininfo`.
No se ejecutan scripts de mantenimiento ni se usa la red en el invitado.
Se copian únicamente `xmessage`, `xev`, `xwininfo` y esa dependencia.

```sh
tool=laboratorio/openjdk-desktop/debian-i386/native-x11
mkdir -p "$WORK/x11-classes"
javac --release 17 -d "$WORK/x11-classes" "$tool/NativeX11SerialDisplay.java"
jar cfe "$WORK/native-x11-frame.jar" NativeX11SerialDisplay -C "$WORK/x11-classes" NativeX11SerialDisplay.class
python3 "$tool/stage-native-x11.py" "$BASE/desktop.ext2" "$X11_UTILS" "$XCB_SHAPE" \
    "$WORK/native-x11-frame.jar" "$WORK/native-x11.ext2"
CHROME=/path/to/chromium node "$tool/probar-native-x11.cjs" "$PINNED" \
    "$KERNEL" "$BASE/boot.gz" "$WORK/native-x11.ext2"
```

La sonda exige ver las dos ventanas reales en el árbol X11 y sus píxeles
en Canvas. Un clic en la segunda debe llegar a `xev` como presión y
liberación. El botón predeterminado de `xmessage` devuelve el código
exacto 17 y borra sus píxeles sin alterar los de `xev`. No se aceptan
WebSockets ni peticiones fuera de los artefactos de arranque. Esto
no prueba ventanas GLX, otras aplicaciones Linux, un escritorio completo
ni que puedan cargarse ejecutables arbitrarios.

Resultado comprobado en Chromium con v86 y Xvfb Debian i386:
`V86_GUEST_STOCK_X11_TWO_CLIENTS_CANVAS_AND_POINTER_OK`.
El servidor registró un ButtonPress y ButtonRelease no sintéticos
(`synthetic NO`) en la propia ventana de xev, ambos con la coordenada
raíz (410,225). Se leyeron 70 219 264 bytes del disco con 1960 peticiones
Range locales. El registro completo de ventanas de xwininfo y las dos
capturas se conservaron fuera del repositorio.


## Enfoque de teclado por puntero

La sonda ampliada también escribe `a` con el puntero en `xev` y exige que
esa ventana reciba sus eventos X11 de tecla presionada y liberada. Luego
pulsa en el **texto** de `xmessage`, no en el botón. Comprueba que `b` no
llega a `xev` y que Enter activa el botón predeterminado de `xmessage`:
el programa devuelve 17. Las dimensiones, posición, visibilidad y los
píxeles de la ventana de `xev` se comprueban antes y después. El entorno
no usa un gestor de ventanas; no prueba arrastre, redimensionamiento,
teclas globales ni políticas de enfoque del escritorio.


Chromium dio `V86_GUEST_X11_KEY_TARGET_SWITCH_AND_WINDOW_BOUNDS_OK`.
El `a` llegó a la ventana X11 de xev como KeyPress/KeyRelease reales.
Tras cambiar el puntero no se registraron `b` ni Return en xev; la
ventana quedó visible en (340,180) con 190×130 píxeles. La transición
consumió únicamente los artefactos locales de arranque.

## Selección no predeterminada en el diálogo real

Añade `--choice` al mismo comando de Chromium para abrir el diálogo con
**Cancel** (predeterminado, código 17) y **Approve** (código 37). No envía
Return: pulsa el centro del botón **Approve** en (126,129). Verifica la
selección devuelta por el proceso original de Debian, su código 37,
que no aparece el 17 y que la ventana se borra mientras `xev` conserva
posición, dimensiones, visibilidad y el píxel de control. `xev` también
debe haber recibido presión y liberación reales antes de la selección.

Prueba de referencia sobre el árbol publicado `432f51b`:
`V86_STOCK_XMESSAGE_NONDEFAULT_APPROVE_RETURN37_OK`. Se comprobó en el
invitado que no hay NIC adjunta ni ruta IPv4; Chromium sólo pidió los
recursos locales de arranque. No se añadió el ejecutable al selector
general ni se prueba el escritorio anfitrión.
