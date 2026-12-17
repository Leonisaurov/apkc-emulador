# Descripción terminfo acotada para la terminal APKC

`apkc-256color.ti` es una descripción propia, no una terminal empaquetada.
No hereda de xterm: anuncia color indexado, posicionamiento y borrado,
pantalla alternativa, atributos básicos, líneas ACS y teclas concretas.
Las aplicaciones ncurses pueden combinar atributos con `sgr`, incluido
ocultar texto (se representa con espacios) y parpadeo (respeta movimiento reducido).
Cambiar de atributo no arrastra ocultación, parpadeo ni el juego ACS.
No se anuncia el atributo protegido de ncurses.
`flash` usa BEL para mostrar un aviso visual local que no parpadea;
ncurses usa esa misma alternativa si una aplicación solicita `beep()`.
El perfil no anuncia sonido. Un aviso recibido mientras la terminal
está suspendida no se vuelve a mostrar al regresar.
Incluye F1–F12 con Shift, Ctrl o ambos, y Shift+Tab, para que las aplicaciones que
consultan esta descripción distingan esas teclas de secuencias de Escape. También declara flechas,
Inicio/Fin, Insertar/Eliminar y página anterior/siguiente con Shift, Ctrl
o ambos, usando los nombres de terminfo de ncurses y los bytes que el
navegador ya envía. Anuncia también Alt, Alt+Shift y Alt+Ctrl con esas
mismas teclas de navegación. Alt con texto u otras teclas sigue sin
capturarse y tampoco se apropia de AltGraph. Anuncia los diez dígitos,
seis operadores y Enter del teclado numérico cuando la app solicita modo
de aplicación y Bloq Num está desactivado. No cambia los bytes de las
teclas normales ni se anuncia una secuencia para la tecla igual del teclado
numérico.
Un programa puede pedir o cancelar los informes de foco con `fe`/`fd`.
Solo se informa de cambios de foco reales en la terminal; activar el modo
no envía un informe por sí mismo y cambiar de vista no duplica la pérdida
de foco. Comprobado con esta descripción en Chromium táctil, no en un
invitado reconstruido.
Anuncia también REP para que ncurses pueda comprimir las tiras de
caracteres ASCII en vez de transmitir cada celda (verificado con
ncurses en locale C y Chromium táctil). No cambia el perfil xterm por defecto.
Declara desplazamiento de varias filas (`indn`/`rin`) dentro de la región
activa. Las secuencias compiladas con `tic` conservan la cabecera, el pie
y el cursor; Chromium táctil verifica además el fondo de las filas nuevas.
No declara ratón, título/ventanas, portapapeles, Bluetooth, imágenes,
color RGB directo, ni compatibilidad completa con ningún emulador.

Prueba del anfitrión, sin red ni navegador:

```sh
node laboratorio/terminal/terminfo/test-terminfo.mjs
```

Usa `tic` y `tput` nativos en un directorio temporal; una salida ncurses
de pantalla completa también pasa por el modelo APKC, incluidos color,
negrita, teclado de cursor y restauración de pantalla. La prueba comprueba
que el nombre no existía antes de compilarlo y que capacidades ajenas no
producen bytes. Un proceso ncurses en un PTY del anfitrión con `keypad` reconoce las combinaciones
de teclas a partir de los bytes del codificador de APKC.
No requiere instalar nada en el invitado.

## Perfil de invitado opcional de compilación

Una inspección de la imagen Debian inicial encontró `libtinfo.so.6` pero
ninguna de las bases `/lib/terminfo`, `/usr/share/terminfo` o
`/etc/terminfo`, ni `/usr/bin/tput`. El paquete oficial de datos Debian
Bookworm `ncurses-base_6.4-4_all.deb`, 261308 bytes, SHA‑256
`bfd1d89f833c09a28b062ee916495cf69649ca2bf529532476c7b69d75d24909`
desde el índice firmado, contiene `x/xterm` (3832 bytes) y
`x/xterm-256color` (3912 bytes). No es necesario incluirlos: sus entradas
declaran capacidades que esta terminal no expone. Las utilidades
`ncurses-bin` no son una dependencia del invitado para leer la base.

Para preparar una imagen de prueba añade `--local-tty-terminfo` al
comando de `stage.py --local-jar-loader --local-tty`. Se requiere `tic`
solo en el anfitrión; la imagen recibe la única entrada bajo
`/opt/apkc-terminfo/a/apkc-256color` y un recibo SHA‑256, no ejecutables
de ncurses. No se admite en los perfiles D8 o JavaFX. El arranque
normaliza el propietario porque ext2 conserva el dueño de los archivos
del anfitrión; el broker comprueba el propietario raíz, permisos de solo
lectura, tipo, tamaño, formato y hash antes de exportar el nombre fijo y
`TERMINFO`. Si falta o falla algo, o si se ejecuta D8, conserva
`TERM=xterm` sin `TERMINFO`. No se acepta ningún nombre de terminal,
ruta o variable del JAR o del navegador.

No lo habilites como perfil general por ahora. [JLine](https://github.com/jline/jline3/wiki/Terminals)
conoce nombres integrados como `xterm`; un nombre no integrado puede
requerir `infocmp` y caer a ANSI si este no existe. Este perfil no añade
esa utilidad y no afirma compatibilidad con JLine ni Lanterna.
Está pensado para pruebas optativas de aplicaciones que leen
directamente la base ncurses. La matriz Java sigue pendiente.

```sh
python3 laboratorio/openjdk-desktop/debian-i386/test-terminfo-stage.py
```

## Prueba real de datos dentro del invitado i386

La prueba de laboratorio usa una copia privada del disco de consola con
solo dos adiciones temporales, ambas fijadas antes de arrancar:

- `/opt/apkc-terminfo/a/apkc-256color`, compilada a partir de esta entrada
  (revisión anterior a las teclas nuevas: 1321 bytes, SHA-256 `c85bb96cdf0ede4cb938035b2416947a59f1375278ccc87d1d551ca67890d551`).
- `/opt/apkc-proof/tput`, extraído del paquete Debian Bookworm oficial
  `ncurses-bin_6.4-4_i386.deb`
  (SHA-256 del ejecutable `d44b5138bb0f91a8658f7b88b9e1730af0a36f48bd9d6d42be018473d03c09d6`).
  La imagen ya contiene el cargador, libc y libtinfo fijados.

Compila `TerminfoProof.java` a un JAR con `Main-Class: TerminfoProof`, sirve
esa imagen local por loopback y ejecuta:

```sh
bash laboratorio/terminal/compat-picocli/build-fixture.sh termdb /ruta/probe.jar
node laboratorio/terminal/compat-picocli/browser.cjs http://127.0.0.1:8765 /ruta/probe.jar termdb
```

Chromium táctil, v86, OpenJDK 17 e i386 reales: `tput` leyó 256 colores,
movió el cursor y produjo primer plano 196/fondo 25. La terminal dibujó
texto con los dos RGB exactos. La consulta usó variables fijas solo en el
proceso de prueba; no cambia el perfil de ninguna aplicación normal.
Ni el binario ni la imagen se distribuyen en este repositorio.
