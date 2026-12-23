# Terminal Java de APKC: prototipo independiente

Parser ANSI, rejilla, vista, teclado y adaptador de protocolo propios,
sin xterm.js ni una terminal empaquetada. En la demostración independiente
se usan bytes sintéticos; el selector «Java en consola (.jar)» conecta la
misma vista a una JVM en el invitado preparado con PTY.

- `mountTerminal(target, {cols, rows, onInput, onResize})` monta la vista;
  `output(bytes)` consume trozos UTF‑8 (`Uint8Array`, máximo 64 KiB por
  llamada), conservando caracteres y secuencias partidos. `finish()`
  drena el decodificador; `destroy()` retira la vista y el teclado.
  `suspend()` oculta la rejilla y el historial, cancela el redibujo y
  desconecta la entrada local; termina una pulsación de ratón ya enviada.
  No pausa el parser, el historial ni las respuestas acotadas del PTY:
  una aplicación gráfica puede seguir escribiendo o consultando la terminal.
  `resume()` muestra el último estado en un solo redibujo, sin robar el foco.
- `onInput(bytes)` entrega pulsaciones y las respuestas DSR acotadas; `resize(cols, rows)` ajusta ambas
  pantallas y emite `onResize({cols, rows})` dentro de 16–240 columnas y
  8–80 filas. En una pantalla estrecha, **Ajustar al ancho** cambia solo
  las columnas de la terminal visible y conserva las filas. No redimensiona
  al rotar ni reinicia el JAR; como en los tamaños fijos, es la aplicación
  invitada la que redibuja el contenido recortado o ampliado.
  Teclas de flecha, desplazamiento, Enter, Tab, Backspace,
  Ctrl+A–Z y un carácter sencillo. Flechas, Inicio y Fin respetan el
  modo de cursor que activa la aplicación (DEC DECCKM), también en el
  teclado en pantalla para las cuatro flechas. Retroceso envía DEL por defecto;
  con DECBKM envía BS, tanto en teclado físico como con el botón ⌫.
  Ctrl/Mayúsculas con flechas, Inicio, Fin, AvPág, RePág, Insert o Supr
  conserva el modificador con los códigos de xterm/terminfo (incluso en
  modo de cursor de aplicación). Alt y Meta siguen siendo del navegador.
  Mayúsculas + Escape libera el foco. En la vista Java local devuelve el foco
  al control visible de consola/ventana o ampliación de terminal, sin enviar
  Escape al invitado. La terminal independiente conserva la salida de foco. Si un programa activa
  [FocusIn/FocusOut](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h3-FocusIn-FocusOut)
  (terminfo extendido `fe`/`fd`, modo 1004), el PTY recibe `CSI I` al
  entrar a la superficie de entrada y `CSI O` al salir. No notifica el
  foco/visibilidad de la ventana o pestaña del navegador, ni informa del
  foco inicial al habilitar el modo.
- CSI básico: posición y desplazamiento del cursor (incluidas las variantes HPA,
  HPR, VPR, [HPB y VPB](https://ecma-international.org/wp-content/uploads/ECMA-48_5th_edition_june_1991.pdf)), reinicio de tabulaciones cada ocho columnas con DECST8C,
  borrado de línea y
  pantalla, inserción/eliminación/borrado de caracteres en una fila,
  región de desplazamiento vertical con posición relativa del cursor (DEC DECOM),
  inserción y eliminación de líneas, y desplazamiento de la región sin mover el cursor
  (SU: `CSI S`; SD: `CSI T` o `CSI ^`; no activa seguimiento del ratón).
  Al llegar al fin de la pantalla principal completa, LF, VT, FF y los
  comandos de ncurses `ind` (VT220) y `nel` (xterm) conservan la línea
  saliente en **Salida anterior**. El desplazamiento explícito, las regiones
  parciales y la pantalla alternativa no agregan historial.
  También hay [desplazamiento horizontal ECMA-48 SL/SR](https://ecma-international.org/wp-content/uploads/ECMA-48_5th_edition_june_1991.pdf)
  (`CSI Ps SP @` / `CSI Ps SP A`) dentro de la región vertical y en
  todo el ancho, sin mover el cursor ni añadir historial; conserva las
  imágenes que caben completas y descarta las parcialmente recortadas.
  Las celdas vacías conservan el fondo activo como xterm BCE.
  [DECIC y DECDC](https://vt100.net/mirror/mds-199909/cd3/term/vt510rmb.pdf#page=182)
  (`CSI Pn ' }` y `CSI Pn ' ~`) insertan o eliminan columnas desde el cursor
  hasta el borde derecho de la región vertical, sin moverlo ni crear historial.
  No actúan con el cursor fuera de la región. Las columnas nuevas no llevan
  atributos; el trabajo comparte el límite del desplazamiento explícito.
  No se implementan márgenes horizontales independientes.
  256 colores indexados (SGR con punto y coma), texto brillante, inverso, cursiva y subrayado (SGR),
  cursor visible/oculto y repetición del último carácter gráfico (CSI REP), hasta 240 copias por
  comando. Dibujo DEC ACS para bordes de aplicaciones curses (G0/G1, SI/SO),
  y pantalla alterna. [DECALN](https://vt100.net/dec/ek-vt520-rm.pdf#page=171)
  (`ESC # 8`) llena de «E» solo la pantalla activa, amplía sus márgenes
  verticales al área completa y devuelve el cursor al inicio. Igual que
  xterm, desactiva origen relativo y restablece el estilo de texto. No
  borra historial ni altera el tamaño de la terminal. Consume el mismo
  presupuesto de dibujo acotado que las operaciones rectangulares.
  La alerta BEL de ncurses muestra «Aviso de terminal»
  durante un segundo; no reproduce audio, no parpadea ni se anuncia fuera
  de la consola visible. Como máximo aparece una vez cada tres segundos;
  el BEL que cierra OSC no cuenta como alerta. Si las dos órdenes consecutivas
  de `tput -T xterm-256color flash` llegan en el mismo bloque, la inversión
  desaparecería antes de dibujarse. En ese caso se muestra el mismo aviso
  sin parpadear y sin modificar los colores permanentes. El mismo aviso
  acotado sirve para `ESC g`, la secuencia real de ncurses `TERM=screen`
  (`flash` de terminfo). Funciona incluso con ESC fragmentado; no
  invierte la pantalla, no altera el cursor ni la apariencia, y no
  se ejecuta dentro de OSC/DCS/APC ni en modo VT52.
  [DECSTR](https://invisible-island.net/xterm/manpage/xterm.html)
  restablece los modos VT admitidos sin vaciar el búfer actual; conserva
  los tabuladores y sigue el valor inicial de autowrap de la vista.
  El modo DEC DECAWM activa o desactiva el salto
  automático al final de una fila. OSC, DCS, APC, PM y SOS se descartan; no activan
  enlaces, portapapeles ni scripts. No hay HTML interpretado.
- [ECMA-48 DSR](https://ecma-international.org/wp-content/uploads/ECMA-48_5th_edition_june_1991.pdf#page=53):
  `CSI 5 n` devuelve listo y `CSI 6 n` devuelve la posición actual,
  relativa al margen superior con DECOM. Las respuestas conservan orden
  y reutilizan el canal del PTY; no esperan a un redibujo ni necesitan foco.
  Se permiten ocho respuestas de ráfaga y luego una cada 125 ms; el excedente
  se descarta sin cola. No se responde a consultas privadas, de portapapeles o datos del anfitrión.
- Los escalares asignados W/F de [Unicode 15.0](https://www.unicode.org/reports/tr11/)
  ocupan dos celdas; el ancho ambiguo se mantiene en una. Hasta cuatro marcas
  no espaciadoras o envolventes contiguas se adjuntan sin avanzar. No se
  combinan todos los grafemas complejos; la ruta acotada de emoji de dos celdas
  se describe al final.
  En el selector Java, un toque en la rejilla abre el teclado móvil. La
  composición IME no se envía hasta confirmarse; si cambia el foco, el
  texto confirmado llega antes del aviso de salida de foco (modo 1004).
  Lo que se ve en la rejilla es el eco del invitado. Si la aplicación capturó el ratón, usa ⌨ para abrir
  el teclado sin cambiar el gesto. «Pegar o enviar texto» queda plegado. La terminal
  admite pulsar y soltar dentro de la rejilla con el
  [protocolo SGR](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h3-Extended-coordinates)
  cuando el programa habilita 1000 y 1006 (`XM` de terminfo).
  Con 1000 sin una codificación extendida, también admite los informes
  clásicos de seis bytes `ESC [ M Cb Cx Cy` (botón, suelta y rueda como
  pulsación) que ncurses solicita con `TERM=screen`, cuyo `kmous` es
  `ESC[M`. Las coordenadas son bytes (no UTF-8), con columnas 1–223;
  una pulsación fuera del rango no se envía, y una suelta tras salir del
  rango usa la celda de la pulsación. El modo
  [UTF-8 1005 de XTerm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h3-Extended-coordinates)
  conserva el prefijo y los códigos de botón clásicos, pero convierte
  cada coordenada +32 en un escalar UTF-8. Así se admiten todas las
  240 × 80 celdas virtuales, sin bytes crudos inválidos, con pulsación,
  suelta y rueda en 1000, arrastre en 1002 y movimiento en 1003. La
  selección de codificación es exclusiva (1005, 1006 o clásica);
  el cambio invalida eventos pendientes. Los modos 1015 (urxvt)
  y 1016 (píxeles) siguen sin implementarse; su selección suspende
  informes hasta cambiar a otra codificación admitida. La prueba
  `test-utf8-mouse-browser.mjs` entrega los bytes Chromium de la columna
  230 al analizador y al manejador reales de
  [Prompt Toolkit](https://github.com/prompt-toolkit/python-prompt-toolkit)
  en escritorio y móvil emulado. Requiere `python3-prompt-toolkit`
  instalado en el Python de prueba (se puede especificar con
  `APKC_MOUSE_ORACLE_PYTHON`). No afirma que ncurses negocie 1005. La prueba
  `test-classic-mouse-browser.mjs` usa una negociación real de ncurses
  y devuelve los bytes del navegador a `getmouse()` en escritorio y
  móvil emulado. No inicia el invitado v86 ni lee el ratón físico del equipo.
  Con
  [1002 y 1006](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h3-Button-event-tracking)
  o con 1002 y 1005, también envía eventos de arrastre con un botón ya pulsado, al cambiar de celda y
  separados al menos 25 ms durante el mismo gesto. El modo 1002 no envía
  movimiento sin pulsación. No se envían coordenadas de pantalla ni
  posiciones fuera de la rejilla.
  Un toque envía una pulsación izquierda completa; desplazar con el dedo
  sigue siendo un gesto del navegador. Mayúsculas deja el ratón a la página
  para seleccionar texto. La rueda vertical envía pulsos SGR 64/65 dentro de
  la rejilla; Ctrl/Mayúsculas y la rueda horizontal quedan en el navegador.
- **Ampliar terminal** usa el espacio visible de la pestaña y mantiene
  una fila de teclas abajo, incluso al reducirse la pantalla por el teclado.
  **Más** abre el historial y las opciones; si ya hay una ventana X11,
  **Ventana** vuelve a ella sin reiniciar el JAR. La vista ampliada no cambia
  ni las filas ni las columnas del invitado salvo que pulses **Ancho**.
- Con foco en la consola o en «Salida anterior», **Ctrl+Mayús+C**
  copia el texto seleccionado en ese panel si Chromium entrega el atajo
  y permite escribir en el portapapeles. Sin selección no copia nada;
  **Ctrl+C** en la consola sigue siendo interrupción. **Ctrl+Mayús+V**
  pega texto plano cuando el navegador entrega el evento de pegado:
  no añade Enter. Admite una línea de hasta 192 bytes UTF-8, o hasta
  180 bytes de varias líneas si la aplicación habilita el pegado
  entre corchetes. Los demás caracteres de control se rechazan.
  El invitado no puede leer ni escribir el portapapeles por su cuenta.
- «Salida anterior» conserva en memoria hasta 160 líneas desplazadas por salto de
  línea o ajuste automático de la pantalla principal completa. No captura la
  pantalla alterna, el contenido oculto, imágenes ni desplazamientos de una
  región. Sigue disponible cuando termina la consola y se borra por botón,
  reinicio (RIS) o `CSI 3 J` en la pantalla principal. No hay persistencia.

## Ejecutar desde el selector

Prepara una distribución de APKC y un disco de Java con
`stage.py --offline --local-jar-loader --local-tty` según
[las instrucciones del invitado](../openjdk-desktop/debian-i386/guest-tty/README.md).
`preparar-java-desktop.py` instala los archivos locales y comprueba que
`terminal-profile.sha256` corresponde al disco; sin ese perfil, el
selector conserva los modos existentes sin ofrecer consola.
En «Java en consola (.jar)» el mismo medio óptico de solo lectura monta
tu JAR de confianza. No se activa la NIC ni se sube el archivo.
La consola muestra texto, no la pantalla X11. Escribe o usa el teclado
con IME en el campo; confirmar una sugerencia no la envía. Toca
«Enviar texto» (o presiona una tecla Enter fuera de composición) para
pasar el texto a la consola. Si el programa espera una línea, toca el
botón «Enter» para enviar un retorno separado. El límite es de 192
bytes UTF‑8 por envío, no de 192 letras; si te pasas, se conserva lo
escrito para editarlo. Esc, Tab, flechas y Ctrl+C tienen botones con
nombre accesible; el teclado físico y los tamaños siguen disponibles.
El resultado final queda visible al salir la JVM,
pero ya no acepta texto. «Cerrar sesión» descarta la vista.

## Cable de la sesión invitada

`createTerminalWire({sendLine, onReady, onData, onExit, onError})`
recibe bytes uno a uno desde UART0 por `byte()`. Admite
`APKC_TTY_READY filas columnas`, `APKC_TTY_DATA base64` (1–256 bytes)
y `APKC_TTY_EXIT código` (0–255) tras READY; `APKC_TTY_ERROR token`
termina la sesión. Los mensajes de arranque ajenos se ignoran. Una línea
de terminal inválida o desordenada cierra el adaptador. `input(bytes)`
(1–192 bytes), `resize({cols,rows})` y `close()` producen líneas ASCII
terminadas en LF para UART1. `sendLine` debe codificarlas y emitirlas
por UART1 sin duplicarlas. No conecta a ningún shell por sí mismo.

```sh
node laboratorio/terminal/test-terminal.mjs
node laboratorio/terminal/test-ncurses-acs.mjs # Python 3 curses y terminfo xterm
node laboratorio/terminal/test-ncurses-colors.mjs # terminfo xterm-256color real
CHROME=/ruta/a/chromium node laboratorio/terminal/test-terminal-browser.mjs
```

La prueba de Chromium usa un servidor local de rutas fijas; verifica colores,
teclado, tamaño, pantalla alterna y texto inerte. La prueba
`test-chooser.cjs` conserva el selector real y simula el UART; comprueba
composición CDP en Chromium móvil emulado, bytes UTF‑8 exactos, controles
táctiles, teclado físico simulado y la ausencia de envío antes de confirmar
el campo. No instala un teclado de Android ni prueba un teléfono. Para verificar
la ruta completa con los JAR propios de fixtures, inicia `servir.py` y ejecuta:

```sh
CHROME=/ruta/a/chromium node laboratorio/terminal/probar-consola-real.cjs \
    http://127.0.0.1:8765 /ruta/line.jar /ruta/tui.jar
```

No hace una prueba de un shell de anfitrión, pegado, ratón ni sesiones
remotas. CLI y TUI se ejecutan en dos sesiones v86 consecutivas.

### Prueba manual con una publicación oficial

Opcionalmente prueba el [Rhino 1.7R2 de Mozilla](https://rhino.github.io/releases/new_in_rhino_1.7r2.html).
Usa sin cambios el JAR de Maven Central `rhino:js:1.7R2`:
871260 bytes, SHA‑1 de Central `b95d5212ff4cea92cee1c3c6fa50aa82c9d4905b`,
SHA‑256 fijado `27bd29f36b9b483b64bc7e113c7990f3561d117206e25eac17aa00fb8ceb3551`.
No está incluido en este repositorio. Es una versión histórica de
compatibilidad, no una recomendación para desplegar Rhino actualmente.
El perfil con límite de 256 entradas rechaza el JAR antes de ejecutarlo:
contiene 344 entradas. Si ese es el perfil que quieres comprobar, usa
`APKC_EXPECT_RHINO_LIMIT=1` y el arnés exige el rechazo de la VM.
La prueba positiva necesita un perfil que admita al menos 344 entradas.

```sh
CHROME=/ruta/a/chromium node laboratorio/terminal/probar-rhino-publicado.cjs \
  http://127.0.0.1:8765 /ruta/js-1.7R2.jar
```

El arnés solo inicia el JAR dentro del OpenJDK invitado; comprueba su hash,
el medio de solo lectura, la NIC ausente y el usuario sin privilegios.
Usa la entrada visible para evaluar una expresión, enviar texto UTF‑8
y salir. No sustituye la prueba de ANSI/TUI ni comprueba un teléfono físico.

### TUI con terminal de control Linux

El perfil `--local-tty` enlaza `/bin/stty` al applet del BusyBox
fijado. Solo en modo consola, `/dev/tty` (5:0) se configura para
UID 1000 con modo 0600. Linux resuelve ese nodo al terminal de control
de quien lo abre; no da a la aplicación una ruta al UART ni a un
terminal ajeno. El proceso Java sigue en su propia sesión/PTY con el
medio de solo lectura y sin privilegios.

La prueba opcional del [2048 publicado por su autor](https://github.com/celioggr/2048/tree/eb4d5c9e07753b77240439524d492d1d041390e4)
usa su JAR sin cambios. La edición indicada contiene Lanterna como
dependencia del **programa probado**, no de nuestra terminal. El arnés
fija su SHA‑256; no incluye el archivo en APKC. En el perfil inicial
el tablero aparecía, pero las flechas se imprimían como secuencias de
escape y no movían fichas.

```sh
CHROME=/ruta/a/chromium node laboratorio/terminal/probar-2048-publicado.cjs \
  http://127.0.0.1:8765 /ruta/2048.jar
```

Con una imagen estándar de consola + ventana, añade `--mixed`. Se escribe
`1` directamente en la terminal táctil. El JAR original detecta X11 y abre
su ventana Swing automáticamente. La prueba verifica que una flecha
táctil cambia el tablero, que la consola todavía muestra el saludo
original y que al volver a X11 se conserva el tablero cambiado sin
arrancar otra máquina. También comprueba que la sesión se cierra y que
no hay solicitudes fuera del origen local. No certifica que todas las
aplicaciones Lanterna elijan el mismo backend ni prueba un teléfono físico.

`--mixed-rotate` añade una regresión opcional: tras la ida y vuelta
entre ventana y consola, gira el viewport de 425×825 a 825×425. La
prueba observa que el tablero se mantiene quieto sin entrada en vertical,
en horizontal y al volver a vertical; cada toque de flecha debe llegar
al botón visible como un clic de confianza y la prueba exige un cambio
visible en cada orientación. No verifica cómo adquirió el foco X11.

En una corrida histórica del diagnóstico anterior, el JAR sin modificar arrancó en el invitado
sin NIC (UID 1000 y medio de solo lectura), abrió la ventana automáticamente
y recibió una flecha en vertical que cambió el tablero. La consola conservó
el saludo y, al volver a X11, apareció el mismo tablero cambiado.
Tras confirmar las dimensiones horizontales, el tablero previo también se
conservó exactamente. Playwright completó los cuatro toques en los
botones de flecha, pero ninguno produjo un cambio de tablero en el plazo
del arnés. Eso no comprueba que el frontend enviara las teclas al invitado. Por ello no se verificó otro movimiento al
girar ni el regreso a vertical. El navegador se cerró tras el fallo, no
hubo errores de página ni solicitudes fuera del origen y la imagen
del invitado quedó intacta (SHA-256 antes y después). La prueba no
diagnostica si el fallo es de entrada, foco o refresco de pantalla.

El diagnóstico adicional `APKC_2048_ROTATE_TRACE=1` registra únicamente
metadatos: clics de confianza, solicitudes de navegación/captura por
UART1, identificadores de respuestas de captura por UART0 y dibujos.
Espera un dibujo nuevo después de volver de consola a X11 antes de
probar el giro. En la corrida instrumentada el primer fallo sucedió
antes, todavía en vertical: cuatro clics emitieron `N left`, `N right`,
`N up` y `N down`. Llegaron cuadros etiquetados 15/3 y 16/4; se
registraron siete dibujos en total, pero el tablero de colores no cambió.
No se observaron respuestas `DONE` ni `TOO_LARGE` en esta corrida.
La recepción de imágenes no certifica que el invitado entregara cada tecla a
la aplicación. No se alcanzó la vuelta de la consola ni el giro; no
atribuye el resultado en horizontal al mismo mecanismo. Sin solicitudes
fuera del origen y con el disco del invitado intacto.

En una corrida posterior de la regresión, con Chromium táctil y la
imagen estándar aislada, 2048 cambió visiblemente el tablero tras los
toques tanto en vertical como en horizontal. Las tres observaciones
sin entrada conservaron las mismas fichas y el tablero sobrevivió a
Consola ↔ X11 y al retorno a vertical sin reiniciar el invitado.
Se cerró la sesión; no se registraron errores ni solicitudes a otro
origen, y las huellas SHA‑256 del disco y del JAR no cambiaron.
Es un resultado de una corrida: no identifica la causa de los fallos
anteriores ni confirma compatibilidad en hardware móvil.

### Aventura de texto con dependencias vacías

El JAR original de [Mike’s Text Adventure](https://github.com/kaledev/MikesTextAdventure/tree/dcbc1b433b1576516d0362eedefbc1fc369a8f0b)
declara un `Class-Path` vacío. La prueba selecciona el JAR sin modificar
en Chromium con tacto emulado, abre una partida, ejecuta `EXAMINE ROOM`,
comprueba la descripción y sale con código cero. Verifica el hash en el
invitado sin red y no permite solicitudes externas.

```sh
CHROME=/ruta/a/chromium node laboratorio/terminal/probar-mike-publicado.cjs \
  http://127.0.0.1:8765 /ruta/MikesTextAdventure.jar
```


El renderizador propio admite márgenes verticales `DECSTBM`, avance
`IND`, retroceso `RI` e inserción/borrado de líneas dentro de la región.
La cabecera y el pie quedan quietos al desplazar el cuerpo. La pantalla
alternativa conserva márgenes separados. Cambiar el número de filas
restablece los márgenes; no se anuncia soporte completo de VT100.
Referencias: [secuencias de control de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html).

### ACS en el selector real

Con la distribución Java y el disco de terminal ya preparados, compila
`TerminalAcs.java` con `javac --release 8 -d /ruta/proof`. Crea un JAR
propio con `jar cfe /ruta/acs.jar TerminalAcs -C /ruta/proof TerminalAcs.class`.
Contra el servidor local, ejecuta:

```sh
CHROME=/ruta/a/chromium node laboratorio/terminal/probar-acs-real.cjs \
  http://127.0.0.1:8765 /ruta/acs.jar
```

El JAR escribe secuencias DEC ACS de prueba por el PTY del invitado
(no ejecuta ncurses). Comprueba los bordes G0/G1 en el DOM, ASCII fuera
del juego, bloqueo de OSC/DCS y cierre natural por entrada del usuario.
La prueba separada `test-ncurses-acs.mjs` comprueba la salida de ncurses
real en el host.

### Flechas en modo de aplicación con PTY real

En la misma distribución con terminal, compila `TerminalCursorKeys.java`
con `javac --release 8 -d /ruta/proof`. Crea un JAR de prueba con
`jar cfe /ruta/cursor.jar TerminalCursorKeys -C /ruta/proof TerminalCursorKeys.class`:

```sh
CHROME=/ruta/a/chromium node laboratorio/terminal/probar-cursor-keys-real.cjs \
  http://127.0.0.1:8765 /ruta/cursor.jar
```

El JAR propio exige bytes exactos en la entrada del PTY y sale con error
si recibe una tecla incorrecta. Alterna entre cursor de aplicación
(`ESC O`) y cursor normal (`ESC [`), comprueba el reinicio RIS y combina
botones táctiles y teclado en vista vertical y horizontal de Chromium.

La terminal mantiene sus propias tabulaciones: comienza con un salto cada ocho
columnas, y las TUI pueden establecer (HTS), borrar (TBC) y recorrer (HT,
CHT/CBT) sus paradas sin imprimir espacios ni mover otras filas. Cambiar de
pantalla o ajustar el ancho no recrea paradas eliminadas; el reinicio sí.

Para comprobar REP con una aplicación de terminal nativa, ejecuta
`node laboratorio/terminal/test-ncurses-rep.mjs` desde la raíz. Captura la
salida de Python/ncurses con el terminfo xterm, exige que la aplicación
emita la secuencia y compara toda la fila que dibuja la terminal APKC.
Esta prueba no abre un huésped v86 ni usa la red. Véase
[la documentación de XTerm sobre CSI](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html).

`node laboratorio/terminal/test-ncurses-emphasis.mjs` lee del terminfo
xterm-256color las secuencias que emite ncurses y coteja texto en cursiva,
subrayado, combinado y normal. Requiere Python/ncurses con soporte de
cursiva y ese terminfo. El fondo aplicado al borrar no hereda subrayado.

### Gráficos en la terminal experimental

La terminal propia interpreta estos subconjuntos sin usar un emulador de
terminal externo ni convertir la salida invitada en HTML o URLs:

| Secuencia | Ruta probada |
| --- | --- |
| DEC SIXEL (DCS) | Imágenes raster RGB/HLS con transparencias, repetición, bandas y repintado. Hasta 512 × 512 píxeles. |
| iTerm2 OSC 1337 | PNG estático o JPEG baseline inline de hasta 128 KiB, tanto `imgcat` actual (multipartes acotado) como `imgcat --legacy`. |
| Kitty APC | Imagen directa `a=T,t=d` de 1 o varios bloques, RGB24/RGBA32 o PNG estático (`f=100`). Hasta 4096 caracteres base64 por bloque y 128 KiB agregados. No equivale a todos los modos de `kitty +kitten icat`. |

Las imágenes se anclan a la celda actual sin mover el cursor. iTerm2 acepta
tamaño en píxeles, celdas o porcentaje de la sesión y la opción de estirar;
SIXEL aplica la proporción vertical/horizontal del raster. Cuando un borrado de
texto alcanza solo la mitad de un carácter de dos columnas, desaparecen las
imágenes SIXEL o iTerm2 ancladas sobre cualquiera de las dos mitades. Esto no
cambia el borrado independiente de las imágenes Kitty. La geometría no cambia
los píxeles decodificados. Quedan fuera recorte parcial, consultas de imágenes,
IDs, imagen persistente entre
sesiones, animaciones ni transferencia de archivos. Se guardan hasta cuatro
imágenes y 262,144 píxeles por pantalla; al llegar al límite se descartan las
más antiguas. El modo alternativo no pisa imágenes de la pantalla principal.
No se abren archivos del anfitrión, enlaces, portapapeles, PNG en red ni
rutas de archivos enviadas por una secuencia. La terminal sigue sin prometer
compatibilidad total con DEC VT, xterm, iTerm2 o Kitty.

```sh
node laboratorio/terminal/test-graphics-model.mjs
node laboratorio/terminal/test-sixel.mjs --imagemagick
node laboratorio/terminal/test-iterm-image.mjs
node laboratorio/terminal/test-iterm-jpeg.mjs
node laboratorio/terminal/test-iterm-multipart.mjs
node laboratorio/terminal/test-kitty-image.mjs
node laboratorio/terminal/test-kitty-multipart.mjs
node laboratorio/terminal/test-kitty-png.mjs
node laboratorio/terminal/test-image-geometry.mjs
CHROME=/path/to/chromium node laboratorio/terminal/test-terminal-browser.mjs --graphics
```

La última prueba usa Chromium en modo táctil emulado comparando píxeles
exactos de dos imágenes generadas con ImageMagick y tramas Kitty locales.
También acepta una captura real OSC por `APKC_REAL_IMGCAT_MULTIPART` para la sonda opcional de PNG 2 × 1 de referencia.
Con `APKC_IMGCAT=/ruta/al/imgcat` una prueba adicional pasa el mismo JPEG
por el `imgcat` de iTerm2 con ambos protocolos. El decodificador acepta JPEG
baseline RGB/gris de una sola pasada sin reinicios y elimina metadatos antes
de crear el bitmap; no admite progresivos ni Adobe APP14.
No arranca Java, el invitado ni un teléfono real en esa prueba.

El cursor sigue las formas [DECSCUSR de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)
(bloque, subrayado y barra; parpadeo o fijo). El navegador respeta
«reducir movimiento». Las pruebas verifican divisiones entre fragmentos UART,
reinicio, parámetros inválidos y secuencias reales de `tput -T xterm-256color Ss`
sobre Chromium con viewport táctil (sin arrancar el invitado).

El teclado numérico físico tiene modo de aplicación VT100 (`ESC =` / `ESC >`),
independiente del modo de flechas. El Enter principal y los botones táctiles
no se convierten en teclas numéricas; si el navegador informa Num Lock,
se conserva el texto normal. La prueba de Chromium usa las secuencias
`smkx`/`rmkx` y verifica `ka1`/`kent` con el terminfo de xterm real.

El modelo admite intensidad tenue (SGR 2 y 22) y texto tachado (SGR 9 y
29), de forma independiente a cursiva y subrayado. La vista mezcla solo el
color del texto con su fondo visible, después de invertir colores si
corresponde; el fondo y el cursor conservan su tratamiento. Se verifica
con la salida de `tput -T xterm-256color`, secuencias fragmentadas y la
vista táctil de Chromium. No implica implementar todos los códigos SGR.

La vista oculta las celdas marcadas con SGR 8 (terminfo `invis`) y vuelve
a mostrar las celdas nuevas desde SGR 28 o reset. Conserva ancho, fondo
y cursor, pero no pinta subrayado, tachado ni el glifo oculto. La prueba
táctil de Chromium verifica que ese glifo no está en el DOM. Es sólo
una presentación visual: el texto original permanece en el modelo
y no se trata como secreto cifrado.

Las aplicaciones también pueden consultar SIXEL con
[XTSMGRAPHICS de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html):
el emulador devuelve 256 registros y la geometría disponible sin superar
512 × 512 píxeles. No acepta cambios de esos límites ni promete ReGIS.
Los informes comparten el límite de ráfaga con las respuestas del cursor.

Las consultas XTWINOPS 14, 16 y 18 de
[xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html) devuelven
el área virtual del texto (píxeles y caracteres) y el tamaño de celda.
La ventana, la pantalla física y sus operaciones no se consultan ni se
modifican. El canal del invitado limita estas respuestas junto con DSR
y las consultas SIXEL.

El modo de pegado de [xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)
(CSI ? 2004 h/l) delimita el texto pegado o enviado desde el campo táctil
cuando la aplicación lo pide. No cambia las teclas normales ni lee el
portapapeles en segundo plano. Sin negociación solo se admite una
línea. Con ella, al pegar sobre la consola, se conservan LF y CRLF se
normaliza a LF; CR aislado, tabuladores y demás controles se rechazan.
El paquete es atómico: hasta 192 bytes UTF-8 en modo normal o 180 de
contenido más los delimitadores. El campo táctil alternativo sigue
siendo de una línea y avisa sin unir las líneas pegadas.

### Consulta de modos

[DECRQM de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html):
`CSI ? Ps $ p` devuelve el estado de los modos implementados (cursores de
aplicación, origen, ajuste de línea, visibilidad, pantalla alternativa 1049
foco de la terminal (1004) y pegado delimitado). También devuelve los modos ANSI de inserción (4) y salto de línea (20), sin
`?`; los modos que la terminal no implementa responden 0 (no reconocido). Consultar no cambia el estado ni accede al
anfitrión. Comparte el mismo presupuesto de respuestas que DSR y SIXEL.


El modo ANSI IRM (`CSI 4 h` / `CSI 4 l`) desplaza las celdas con sus
atributos al escribir y vuelve a sobrescribir cuando se desactiva.
La variante privada DEC `CSI ? 4 h/l` no modifica este modo.

El modo ANSI [LNM](https://vt100.net/dec/ek-vt3xx-tp-002.pdf#page=185)
(`CSI 20 h/l`) hace que LF, VT y FF vuelvan a la primera columna y que
Enter envíe CR+LF, tanto desde el teclado como desde el botón táctil.
Desactivado, esos saltos conservan la columna y Enter envía solo CR.
No altera IND ni las teclas del teclado numérico en modo aplicación.

CAN (Ctrl+X) y SUB (Ctrl+Z) enviados **por la aplicación** cancelan una
secuencia en curso sin comerse el texto siguiente. Un SIXEL interrumpido
no dibuja. Al cancelar un registro iTerm o Kitty se descartan también las
partes pendientes de ese protocolo, sin afectar imágenes ya dibujadas.
No se emite el glifo de sustitución histórico de DEC para SUB.

IND, NEL, HTS y RI también aceptan sus equivalentes C1 (U+0084,
U+0085, U+0088, U+008D) al llegar en UTF-8, incluso si un envío
se divide a mitad de carácter. Comparten la misma lógica que
[ESC D/E/H/M](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-C1-_8-Bit_-Control-Characters).
No se admite un modo Latin-1 de bytes C1 crudos.
Esta terminal admite el introductor CSI codificado como U+009B en UTF-8. Si
la aplicación empieza otro CSI antes de terminar una secuencia ESC/CSI, abandona la
secuencia anterior incluso si sus parámetros excedieron el límite. Dentro
de OSC, DCS, APC, PM o SOS no abre un comando nuevo ni sale de la cadena.


Los paneles de texto pueden rellenar (DECFRA) y borrar (DECERA) rectángulos
sin mover el cursor. Se conserva el origen DEC, se recorta a la página
virtual y el relleno toma el color actual y el conjunto GL disponible.
El borrado quita atributos de las celdas; no es borrado selectivo DEC.
Se limita el trabajo por envío a cuatro pantallas virtuales máximas.
Referencia: [manual VT520](https://vt100.net/dec/ek-vt520-rm.pdf#page=206).

DECCRA copia texto y atributos entre rectángulos de la pantalla actual,
incluido el solapamiento. Recorta el destino al borde, respeta DECOM y no
mueve el cursor. No copia imágenes ni permite acceder a la otra pantalla.
Comparte el presupuesto acotado de las demás operaciones rectangulares.
Referencia: [manual VT420](https://vt100.net/mirror/mds-199909/cd3/term/vt420rm2.pdf#page=184).

Los controles C0 admitidos (por ejemplo CR, LF, TAB, BS y SO/SI) se aplican
en el orden de recepción incluso dentro de ESC y CSI; el análisis continúa
después del control. NUL y DEL no consumen la secuencia. CAN y SUB siguen
cancelándola. No se ejecutan controles de cursor incrustados en los datos
de OSC, DCS o APC. Referencia: [guía VT100 de Digital, capítulos 3 y
apéndice A](https://oldmanprogrammer.net/webapps/vt100/doc/vt100-ug/chapter3.html).

Las pantallas de texto pueden proteger etiquetas fijas con DECSCA y borrar
sólo celdas no protegidas con DECSEL, DECSED o DECSERA. El borrado selectivo
conserva los atributos visuales de las celdas borradas, y no borra imágenes.
El borrado ANSI corriente aún puede borrar el texto protegido. La terminal
no anuncia un modelo VT específico ni implementa protección ISO SPA/EPA.
Referencia: [manual VT520 de DEC](https://vt100.net/dec/ek-vt520-rm.pdf#page=275).

Se pueden designar ASCII o gráficos DEC también en G2/G3. SS2/SS3
aplican ese juego de caracteres por una sola posición y LS2/LS3 lo
mantienen hasta otro cambio. No se cambia el alfabeto Unicode ni se
emulan los juegos GR o las fuentes descargables del terminal.
Referencia: [guía VT240 de Digital](https://vt100.net/dec/ek-vt240-hr-002.pdf#page=33).

La pila de atributos XTerm permite guardar y restaurar el estilo del texto
en menús anidados (XTPUSHSGR/XTPOPSGR y sus alias), con un límite de diez
entradas. Se pueden guardar sólo los atributos que ya admite este modelo
o todos a la vez. No guarda el cursor, la pantalla, la paleta ni las imágenes.
Referencia: [secuencias de control de XTerm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html).

DECSCNM (modo DEC privado 5) cambia fondo y texto predeterminados sin
reescribir las celdas. Como XTerm, intercambia las entradas neutras de
la paleta (0/7 y 8/15), conserva las demás y sigue respetando la inversión
SGR de cada celda. No recolorea las imágenes. DECSTR no desconecta el modo;
RIS lo restablece.
Referencia: [modo de pantalla del VT520](https://vt100.net/dec/ek-vt520-rm.pdf#page=277).

### Teclas de función

La vista de consola acepta F1–F12 con teclado físico, también con
Mayús, Ctrl y Mayús+Ctrl, mientras la terminal tiene el foco. En equipos
táctiles se pueden pulsar las teclas sin modificadores desde «Teclas
F1–F12», cerrado al inicio. Los 48 resultados se comparan con
`tput -T xterm-256color kf1`…`kf48`; la prueba Chromium móvil valida el
selector real y los bytes que entrega a un sustituto de UART. No es una
prueba de teclado físico ni del invitado v86. Si Chromium informa
F13–F24 sin modificadores, se envían como los alias xterm de Mayús+F1–F12;
las combinaciones con esas teclas superiores no se interceptan.
La prueba de navegador entrega los bytes a ncurses y confirma
`KEY_F(13)`…`KEY_F(24)`.

La pantalla alternativa `CSI ?1047 h/l` reutiliza el búfer alternativo si
existe y lo descarta al salir, sin borrar la salida de la pantalla principal.
`CSI ?6n` devuelve la posición del cursor de la pantalla virtual (relativa
al margen en modo origen), con el mismo límite de respuestas que el DSR
normal. No consulta la ventana, dispositivos ni estado del anfitrión.
[Referencia de XTerm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html).

La consulta [DECRQSS de XTerm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Device-Control-functions)
puede leer la forma de cursor (DECSCUSR), la protección de texto (DECSCA),
los márgenes verticales (DECSTBM) y la apariencia del texto (SGR) del
terminal virtual. La respuesta SGR sirve para restaurar sus colores y
estilos locales, sin leer el tema del equipo. Las demás consultas breves
reciben `DCS 0 $ r ST` sin reflejar la petición. Una consulta cancelada o demasiado larga se descarta. Las
respuestas comparten el límite de las demás consultas y no consultan
el navegador, el anfitrión ni su portapapeles. La prueba en Chromium táctil
usa `csr`, `Ss`, `bold`, `setaf` y `setab` de ncurses para configurar el estado
antes de pedirlo. No prueba el transporte v86.

- [Xterm Alternate Scroll](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Mouse-Tracking):
  con `CSI ? 1007 h` y la pantalla alternativa activa, un evento vertical
  confiable de rueda envía una flecha de cursor. La pantalla principal,
  el paneo táctil y los informes SGR conservan su comportamiento.

- El teclado físico conserva caracteres como `@` y `€` si el navegador
  informa [AltGraph](https://w3c.github.io/uievents-key/#keys-modifier).
  No se convierte Ctrl+Alt en texto por inferencia, ni se capturan teclas
  muertas o en composición antes de la confirmación.

- [Borrado de imágenes Kitty](https://sw.kovidgoyal.net/kitty/graphics-protocol/#deleting-images):
  `a=d` borra todas las imágenes Kitty visibles en la pantalla activa;
  `d=c` usa la celda del cursor y `d=p,x=…,y=…` una celda explícita.
  Las variantes mayúsculas son equivalentes porque aquí no hay almacén de
  imágenes Kitty ni identificadores reutilizables. No toca SIXEL, iTerm2,
  otra pantalla o el historial; no emite respuestas.

- Con [1003 y 1006](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h3-Any-event-tracking)
  o con 1003 y 1005, la consola envía movimiento sin pulsar al cambiar de celda, solo para ratón
  o lápiz reales sobre una terminal enfocada y visible, con un máximo de un
  informe cada 25 ms. Los gestos táctiles siguen desplazando la página.

- [Salida sincronizada DEC 2026](https://contour-terminal.org/vt-extensions/synchronized-output/):
  la vista mantiene el cuadro anterior hasta cerrar el lote mientras el
  modelo sigue procesando bytes y contestando consultas. Cada espera dura
  como máximo 200 ms desde el primer inicio (reiniciar el lote no amplía
  ese plazo). Volver desde la GUI o terminar el proceso muestra el último
  estado sin esperar otro comando del programa.

- [Consultas de colores predeterminados de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Operating-System-Commands):
  `OSC 10;?` y `OSC 11;?` devuelven los colores RGB del panel virtual,
  también en vídeo inverso. Sirven para que una TUI pueda elegir contraste.
  No leen el tema, el portapapeles ni otros datos del anfitrión.
  También se permite cambiarlos/restablecerlos únicamente dentro del panel
  virtual (véase la sección de colores predeterminados).

- La designación `ESC ( A` del [juego británico de DEC](https://vt100.net/visual/v220-ug.pdf#page=172)
  convierte `#` en `£` y conserva el resto de ASCII. Sustituye el juego
  ACS en ese banco sin cambiar otros bancos ni caracteres Unicode.

- El [movimiento vertical relativo de DEC](https://vt100.net/dec/ek-vt101-ug-002.pdf#page=84)
  (CUU y CUD) respeta el margen de desplazamiento que encuentra en su
  dirección, incluso cuando DECOM está apagado. El posicionamiento
  absoluto y VPR conservan sus propios límites.

- Las consultas [OSC 4 de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Operating-System-Commands)
  devuelven los colores 0–255 tal como los dibuja la terminal virtual, incluso
  en vídeo inverso. Aceptan hasta ocho pares índice/especificación y las
  respuestas conservan el terminador BEL o ST. Las mutaciones se aplican
  exclusivamente a una paleta virtual por sesión (véase la sección siguiente);
  no leen ni modifican el tema del navegador.

- El [control de tabulación CTC de ECMA-48, §8.3.17](https://ecma-international.org/wp-content/uploads/ECMA-48_5th_edition_june_1991.pdf#page=50)
  permite fijar, quitar o borrar las paradas horizontales (CSI W, parámetros
  0, 2 y 5). Las operaciones pueden combinarse y se aplican en orden sin
  mover el cursor; las listas con parámetros de tabulación por línea no se
  aplican parcialmente. Se conserva el reinicio DEC de ocho columnas.

- El [guardado de modos privados de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)
  (`CSI ? Ps s` / `CSI ? Ps r`) permite guardar y recuperar de forma
  independiente cursor de aplicación, vídeo inverso, ajuste de línea,
  visibilidad del cursor, teclado numérico de aplicación, retroceso BS y
  pegado delimitado. Solo hay una copia por modo, borrada en un reinicio
  completo. No guarda la pantalla alternativa ni habilita informes de
  ratón, foco o acciones sobre ventanas.

### Consultas de la página y de las tabulaciones

Según la [referencia de controles de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html),
`CSI " v` (DECRQDE) informa el tamaño lógico de la página activa, desde
la fila y columna 1. `CSI 2 $ w` (DECRQPSR para DECTABSR) responde con
las columnas de tabulación visibles, separadas por `/`, sin cambiar el
cursor ni las tabulaciones. Si el informe completo no cabe en el transporte
no se envía. Ambas respuestas comparten el presupuesto de consultas y
no exponen el tamaño físico del dispositivo.

Para restaurar un informe de tabulaciones, cambia `2 $ u` por `2 $ t` y
envía el mismo resto del DCS, según el
[manual DEC VT520](https://vt100.net/dec/ek-vt520-rm.pdf#page=270).
La lista reemplaza las tabulaciones, sin mover el cursor. Este subconjunto
acepta columnas crecientes de la página activa y aplica toda la lista
o ninguna, incluso cuando la secuencia llega fragmentada. No se incluye
el informe ni la restauración de los atributos del cursor.


### Cursor con `TERM=linux`

Los comandos de ncurses `cnorm`, `civis`, y `cvvis` combinan
DECTCEM con la [forma VGA de Linux](https://docs.kernel.org/admin-guide/vga-softcursor.html).
APKC representa `CSI ? 0 c` como subrayado, `CSI ? 1 c` como forma oculta
y `CSI ? 8 c` como bloque. La forma oculta no modifica el estado DECTCEM.
No se interpretan los demás parámetros VGA ni se modifica el cursor del
anfitrión.

### Cursor con `TERM=screen-256color`

`tput cvvis` usa `CSI 34 l` para pedir un cursor más visible y `tput cnorm`
devuelve el énfasis normal con `CSI 34 h`. El cursor virtual destacado
mantiene el contorno dentro de su celda sin cambiar tamaño ni posición.
El énfasis no cambia la visibilidad DECTCEM ni la forma o el parpadeo de
DECSCUSR, tal como el modo no privado está separado de la visibilidad en
[GNU Screen](https://sources.debian.org/src/screen/5.0.1-3/ansi.c/#L4073).
Node y Chromium táctil comprueban los bytes reales de ambos comandos.

La terminal también reconoce Back Index (`ESC 6`) y Forward Index (`ESC 9`),
según [el manual de VT420](https://vaxhaven.com/images/5/55/EK-VT420-RM-002.pdf#page=199).
Mueven el cursor una columna; en el borde, si el cursor está dentro de la
región activa, desplazan sus columnas sin agregar historial. Con los márgenes
horizontales habilitados, el desplazamiento se limita a su rectángulo.

### Cambio de atributos de un área (VT420/VT520)

La [referencia de controles de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)
y el [manual DEC VT520](https://vt100.net/dec/ek-vt520-rm.pdf) describen
DECSACE (`CSI Ps * x`), DECCARA (`CSI Pt;Pl;Pb;Pr;Ps $ r`) y
DECRARA (`CSI Pt;Pl;Pb;Pr;Ps $ t`). Este subconjunto permite modificar o
invertir los cuatro atributos clásicos DEC (negrita, subrayado, parpadeo
e inversión), sin volver a escribir el texto. Los valores 0 y 1 de DECSACE
seleccionan el flujo entre dos posiciones; 2 selecciona un rectángulo.
DECCARA acepta 0 (desactivar los cuatro), 1, 4, 5, 7 y sus desactivaciones
22, 24, 25, 27. DECRARA acepta 0 (invertir los cuatro) y 1, 4, 5, 7.
No implementa colores ni otros atributos mediante estas secuencias;
una lista con parámetros no admitidos se ignora íntegramente.

Se conservan el cursor, la escritura futura (SGR), los colores, los demás
atributos, la protección del texto, las imágenes y el contenido de cada
celda. Si el área cruza un carácter de doble ancho, se aplica el atributo
a las dos mitades para mantener su representación indivisible. El área
respeta la pantalla activa y los márgenes de origen, sin afectar al
historial ni a otras pantallas. Las operaciones comparten el límite de
trabajo rectangular por fragmento; una operación que exceda el límite
no se aplica parcialmente. No se anuncian capacidades DEC adicionales.

`node laboratorio/terminal/test-terminal.mjs` comprueba el modelo y
`node laboratorio/terminal/test-area-attributes-browser.mjs` (Playwright,
Chromium, `CHROME` opcional) prueba los estilos realmente renderizados
y su reversión mediante clic y toque, sin JVM ni servicios externos.

### Consulta acotada de terminfo (XTGETTCAP)

La [referencia primaria de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Device-Control-functions)
define XTGETTCAP como `DCS + q` seguido por nombres codificados en
hexadecimal y separados por punto y coma; termina con ST. El modelo
responde por nombre con `DCS 1 + r nombre=valor ST` para una capacidad
virtual conocida o `DCS 0 + r nombre ST` para una desconocida. Sólo
anuncia un subconjunto fijo de nuestra descripción
[apkc-256color.ti](terminfo/apkc-256color.ti): colores/pares y teclas en modo
de aplicación (cursores, inicio/fin, páginas, inserción/borrado, retroceso,
retroceso de tabulación, Enter del teclado numérico, F1–F12).
Acepta los nombres terminfo y sus aliases termcap, con valores codificados
en hexadecimal; no declara identidad de xterm, RGB por terminfo,
portapapeles, enlaces, ratón ni capacidades no incluidas. No se implementa
XTSETTCAP ni se consultan el entorno, las herramientas o los datos del
anfitrión. La prueba nativa compila exclusivamente nuestra propia entrada
y contrasta los valores con ella, no con la configuración del sistema.

Se rechazan listas malformadas íntegramente: hasta ocho nombres ASCII
imprimibles de 32 bytes, hexadecimal estricto, con soporte de fragmentación
y cancelación CAN/SUB. Las respuestas consumen el presupuesto habitual de
consultas y sólo atraviesan el canal de entrada del proceso invitado;
no se interpretan como salida ni alteran la pantalla.

Pruebas:
- `node laboratorio/terminal/test-terminal.mjs`
- `node laboratorio/terminal/terminfo/test-terminfo.mjs`
- `node laboratorio/terminal/test-xtgettcap-browser.mjs` (Chromium, escritorio
  y táctil, fixture local, captura del canal de entrada).

### Márgenes horizontales para paneles (VT420)

La [referencia de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)
y el [manual de referencia VT420](https://vaxhaven.com/images/5/55/EK-VT420-RM-002.pdf)
definen DECLRMM (modo privado 69) y DECSLRM (`CSI Pl;Pr s`). No cambian
la geometría del navegador ni el tamaño lógico de la terminal. Sin el
modo 69, `CSI s` continúa siendo guardar cursor y el ancho sigue completo.
Al habilitarlo, `CSI Pl;Pr s` establece límites válidos y lleva el cursor
a inicio; DECOM lo sitúa en el origen relativo de ambos márgenes.
DECRQM y DECRQSS consultan exclusivamente ese estado virtual.

Los márgenes de cada pantalla activa se aplican al desplazamiento
vertical/horizontal, al ajuste de línea, IND/RI, inserción y eliminación
de líneas/caracteres/columnas, y movimiento relativo. No se cambia el
borrado de página/línea ED/EL para que no adquiera silenciosamente una
semántica distinta; las operaciones rectangulares directas conservan
sus límites de página y el origen relativo. Los desplazamientos dentro
del rectángulo no cambian los paneles de fuera ni añaden filas completas
al historial. Los caracteres dobles que cruzan un límite se reparan
como una unidad y las imágenes contenidas se trasladan; se conservan
las no intersectadas y se descartan las que resultarían recortadas.
El presupuesto compartido limita el trabajo de desplazamiento incluso
en saltos automáticos dentro de una región parcial.

Una pantalla alternativa nueva comienza con ancho completo; al cerrar
el modo se restablecen todos los márgenes horizontales. Un cambio del
ancho, RIS o DECSTR también restablece los límites. Este subconjunto
no modifica la descripción terminfo publicada: se comprueba con los
bytes reales que emiten `tput -T xterm-256color smglr 2 7` y
`tput -T xterm-256color mgc`, además de secuencias fragmentadas.

Pruebas: `node laboratorio/terminal/test-terminal.mjs`,
`node laboratorio/terminal/test-graphics-model.mjs` y
`node laboratorio/terminal/test-horizontal-margins-browser.mjs`.
La última verifica la vista de paneles contiguos en Chromium de escritorio
y táctil con clic/toque real, sin JVM ni servicios externos.

### Compatibilidad explícita VT52

El [manual de usuario DEC VT100, controles VT52](https://vt100.net/docs/vt100-ug/chapter3.html)
describe el cambio de modo DECANM (`CSI ? 2 l`) y el regreso a ANSI
(`ESC <`), los movimientos `ESC A/B/C/D/H/I`, borrados `ESC J/K`,
direccionamiento directo `ESC Y` seguido de dos bytes de posición
(fila y columna, cada uno con desplazamiento 32), gráficos `ESC F/G`
y teclado numérico `ESC =/>`. En modo VT52, esas órdenes no pasan por
el intérprete ANSI; los bytes del posicionamiento se acumulan sólo
hasta completar dos coordenadas y aceptan fragmentación, cancelación
CAN/SUB y reinicio por ESC. Se mantiene la geometría virtual acotada.

Este es un perfil de compatibilidad con el subconjunto que usa la entrada
nativa `vt52` de ncurses: texto, cursor, borrado, desplazamiento,
tabulaciones de ocho columnas, gráficos ACS descritos por dicha entrada,
teclas de cursor, PF1–PF3, retroceso y teclado numérico de aplicación.
El salto automático de línea está desactivado durante el modo VT52.
La consulta `ESC Z` devuelve la identificación local `ESC / K` de
un VT52 sin copiadora; no identifica el dispositivo real. No se cambia
`TERM` por defecto ni se declara compatibilidad con todo el hardware
original, modo Hold Screen, copiadora, juego gráfico completo o teclas
modificadas inexistentes en esa entrada.

El cambio explícito no borra el texto existente. Se usa la página completa
y se recuperan los márgenes, SGR y modos de edición/teclado ANSI guardados
al regresar. No se mantienen informes negociados de ratón/foco,
desplazamiento alternativo, pegado delimitado ni salida sincronizada a
través del cambio de protocolo: no deben producir secuencias ANSI en
una aplicación VT52 ni reaparecer sin negociación. Las consultas y
respuestas permanecen limitadas por los mismos presupuestos.

`node laboratorio/terminal/test-terminal.mjs` contrasta contra los bytes
reales de `tput -T vt52`; `node laboratorio/terminal/test-vt52-browser.mjs`
prueba la pantalla renderizada y las teclas físicas con el foco en el
teclado integrado de Chromium de escritorio y táctil (flecha, PF1, retroceso, teclado numérico,
Enter), y vuelta a ANSI sin perder el texto. No ejecuta JAR ni descarga
binarios.

### Paleta indexada de sesión (OSC 4/104)

Según la [especificación de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Operating-System-Commands),
`OSC 4 ; índice ; especificación ST` consulta (`?`) o cambia un color
indexado y `OSC 104 ; índice ST` recupera su valor inicial; sin índice,
restablece toda la paleta. El control de curses `init_color` puede utilizar
esta capacidad sin volver a imprimir el texto. La variante de ncurses
`tput -T xterm-256color initc 42 1000 500 0` emite
`OSC 4;42;rgb:FF/7F/00 ST`; `tput -T xterm-256color oc` envía
`OSC 104 BEL`.

Se admiten componentes X11 `rgb:r/g/b` de 1–4 dígitos hexadecimales,
convertidos a canales virtuales de 8 bits, y `#RRGGBB`. No se resuelven
nombres X11, URL, valores CSS u otros formatos. Las consultas devuelven
los valores cuantizados que realmente se dibujan. Se validan listas completas
de hasta ocho operaciones; no se aplica ni responde una lista malformada
o una mutación que exceda el límite de 32 cambios por fragmento. OSC 104
admite hasta ocho índices válidos o reset total. El presupuesto de respuestas
continúa siendo el compartido por las otras consultas.

Los colores de texto, fondo y subrayado con índices se actualizan también
en celdas ya escritas, sin cambiar sus índices, caracteres ni colores RGB
directos. Los índices efectivos en vídeo inverso se resuelven con la misma
regla de consulta, pintura, cambio y reset. El mapa de 256 colores es privado
de la sesión virtual y compartido por sus pantallas principal y alternativa.
DECSTR conserva la paleta; RIS y reset del modelo recuperan los valores
iniciales. No se recolorean imágenes ráster. OSC 104 no modifica los colores
predeterminados OSC 10/11; los controles específicos de Linux OSC P/R
siguen inertes. No se consulta el tema del sistema y no se altera CSS fuera
del panel.

`node laboratorio/terminal/test-terminal.mjs` coteja contra los bytes de
terminfo y las reglas de fragmentación, reset, aislamiento y límites.
`node laboratorio/terminal/test-osc-palette-browser.mjs` comprueba el
repintado de celdas antiguas, consultas, reset selectivo/total, otra sesión
y el documento anfitrión intactos, con clic y toque en Chromium.

### Colores predeterminados de sesión (OSC 10/11/12/110/111/112)

La [referencia de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Operating-System-Commands)
define OSC 10 para el primer plano, OSC 11 para el fondo del texto y
OSC 12 para el color del cursor.
Con `?` se consultan; con una especificación RGB se cambian. Se puede
enviar hasta tres posiciones consecutivas desde OSC 10, o dos desde
OSC 11, incluyendo una mezcla de consulta y cambio. OSC 110, OSC 111
y OSC 112, sin argumentos, restablecen respectivamente el primer plano,
el fondo y el cursor. Los demás colores dinámicos no se admiten.

Se utiliza el mismo formato RGB acotado que en OSC 4, sin resolver
nombres o valores CSS, y el mismo presupuesto de 32 mutaciones por
fragmento y de respuestas limitadas. La lista se valida entera antes
de alterar una posición o responder. No se consulta ni escribe tema,
portapapeles o valores externos. El estado pertenece sólo a una sesión
virtual, incluidas sus pantallas principal/alternativa. Los cambios
recolorean las celdas que usan valores predeterminados, áreas vacías,
subrayado/cursor y fondo del panel; respetan los índices explícitos y
RGB directo. En vídeo inverso, consulta/cambio/reset usan las mismas
posiciones efectivas que el render. El cursor sin override sigue el
primer plano virtual efectivo, también en vídeo inverso; un color
explícito del cursor no se intercambia al invertir el texto.
OSC 112 retira ese override. En el cursor de bloque sólo cambia
el relleno del cursor; en los de subrayado y barra el color de la
línea se pinta por separado, sin recolorear el glifo ni su fondo.

OSC 104 sigue restableciendo únicamente colores indexados. El `op` de
ncurses (`tput -T xterm-256color op`, es decir SGR 39/49) vuelve a
seleccionar esos dos colores, no los restablece. DECSTR conserva los
valores; RIS y reset del modelo recuperan ambos colores iniciales
y retiran el override del cursor.

`node laboratorio/terminal/test-terminal.mjs` comprueba secuencias,
fragmentación, rechazo, límites, consulta y reset, incluido `op` real
de terminfo. `node laboratorio/terminal/test-default-colors-browser.mjs`
valida el repintado en Chromium de escritorio y táctil, incluido vídeo
inverso, cursor, colores explícitos y otra sesión/documento intactos.
La prueba `test-cursor-color-browser.mjs` usa `Cs` y `Cr` reales de
`tput -T xterm-256color` y las formas de cursor `Ss`, verificando
el color de bloque, subrayado, barra y énfasis, el texto original,
las respuestas y otra sesión intacta en ambas modalidades.

### Retroceso sobre líneas envueltas (modo privado 45)

La [referencia de controles de xterm](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)
y su [manual de usuario, reverseWrap](https://invisible-island.net/xterm/manpage/xterm.html)
describen el modo privado 45 de retroceso entre líneas. Este subconjunto
acotado mantiene un vínculo de continuación sólo cuando una escritura
se envuelve automáticamente (DECAWM), no al ejecutar CR/LF/IND
explícitos. Con `CSI ? 45 h`, BS y CUB pueden pasar al último
carácter de la línea anterior si esa continuación sigue siendo válida.
Un retroceso con autowrap pendiente cancela primero la posición virtual
después del último carácter. El modo puede consultarse por DECRQM,
guardarse/restaurarse con los modos privados de xterm y desactivarse
mediante `CSI ? 45 l`. No afecta al comportamiento por defecto.

Los vínculos se guardan con identidad de filas y límites horizontales;
una traslación de filas contiguas conserva sus vínculos y un cambio
destructivo de área, reemplazo de la celda límite o resize los invalida.
No se cruza al historial, a otra pantalla, a una región con límites
distintos ni de arriba hacia abajo. No se anuncia el modo extendido
`?1045` ni la capacidad terminfo `bw` como comportamiento incondicional.
Las celdas dobles siguen siendo indivisibles al reparar sus bordes.
El modelo no retiene filas retiradas mediante estos vínculos (claves
débiles e identidades numéricas).

`node laboratorio/terminal/test-terminal.mjs` comprueba los bytes reales
de `tput -T xterm-256color cub1` y `cub`, los saltos explícitos, el
desplazamiento, las páginas y los límites. La prueba
`node laboratorio/terminal/test-reverse-wrap-browser.mjs` verifica el
cursor realmente dibujado y la posición reportada, con clic y toque en
Chromium, además de la edición de una línea larga y un panel dividido.

### Negociación progresiva de teclado Kitty (desambiguación)

La [especificación primaria del protocolo de teclado Kitty](https://sw.kovidgoyal.net/kitty/keyboard-protocol/)
define la consulta `CSI ? u`, el apilado `CSI > flags u`, el
desapilado `CSI < count u` y el ajuste de bits
`CSI = flags;mode u` (modos 1 reemplazar, 2 añadir, 3 quitar).
La terminal implementa únicamente el bit 1, desambiguar secuencias de
teclado, y comunica por consulta únicamente los bits realmente activos.
Los otros bits se descartan, sin anunciar eventos de pulsación/liberación,
teclas alternas, codificar todas las teclas ni texto asociado. Cada pantalla
mantiene su propia pila, acotada a 16 entradas: un nuevo apilado lleno
descarta la entrada más antigua y un desapilado que excede las entradas
restablece el protocolo clásico. Una pantalla alternativa nueva empieza
en modo clásico; RIS y reset también vuelven al modo clásico. DECSTR no
borra esta negociación. En VT52 no se aplica el protocolo ANSI.

Con el bit 1, Escape se envía como `CSI 27 u`; Ctrl+I/Ctrl+M ya no
se confunden con Tab/Enter (se codifican como `CSI 105;5 u` y
`CSI 109;5 u`). Se codifican el texto modificado por Ctrl/Alt y las
variaciones modificadas de Tab, Enter, Retroceso y Escape. Las teclas
sin modificar y las teclas de cursor/función/keypad conservan su
compatibilidad de terminfo. El frontend usa el carácter que comunica
el navegador, normalizando las letras ASCII a minúscula en teclas
modificadas; no deduce distribuciones de teclado ni accede al mapa de
teclado del sistema. AltGraph y las composiciones IME confirmadas
siguen enviando texto; Meta y Alt+navegación/función mantienen su
comportamiento local. Ctrl+Mayús+C/V siguen siendo copiar/pegar,
y Mayús+Escape sigue permitiendo salir del foco. Sólo el panel que
tiene el foco envía teclas al proceso; no hay captura global de teclas
ni acceso a datos del equipo anfitrión mediante este protocolo.

Pruebas: `node laboratorio/terminal/test-terminal.mjs` contrasta con la
entrada de ncurses `xterm-256color` y valida consulta, modificadores,
pila, límites, reset y páginas. `node laboratorio/terminal/terminfo/test-terminfo.mjs`
mantiene las pruebas reales de teclado ncurses sin negociación.
`node laboratorio/terminal/test-kitty-keyboard-browser.mjs` comprueba
Chromium escritorio/táctil, teclas reales con foco, IME confirmado y
cancelado, pantalla alternativa, salida de foco y las acciones de copiar
y pegar sobre contenido sintético de la prueba (sin leer ni escribir
el portapapeles real en este fixture).

### Tamaño de colocación Kitty en celdas

El [protocolo gráfico Kitty](https://sw.kovidgoyal.net/kitty/graphics-protocol/#controlling-displayed-image-layout)
permite indicar columnas (`c`) y filas (`r`) ocupadas por una imagen.
La colocación directa anónima `a=T,t=d` admite ahora estos parámetros
(1–512 celdas por lado) tanto en el envío único RGB/RGBA/PNG como
en la primera trama de un envío multipartito. Si se indica un lado,
la proporción del raster determina el otro; si se indican ambos,
la caja usa los dos tamaños solicitados. El lienzo interno conserva
sus píxeles originales; continúa acotado por las dimensiones de la
pantalla y los límites del raster y del tamaño CSS. Esto no implementa
desplazamientos de origen, recorte parcial de pixeles, IDs, reposicionamiento
por identificador ni movimiento automático del cursor.

El borrado por celda Kitty usa el área colocada, no el tamaño del raster.
El desplazamiento de un panel mueve únicamente imágenes completamente
contenidas; comprueba también la geometría de destino para que una
imagen ajustada anteriormente a un borde no crezca dentro de otro panel.
Si cruza el límite se descarta, en lugar de recortar parcialmente.
La prueba en Chromium usa las secuencias de márgenes y desplazamiento
que genera `tput` de ncurses para xterm-256color, comprueba las dimensiones
medidas de las celdas, los dos píxeles originales, el desplazamiento,
borrado por esquina y aislamiento del panel, en escritorio y táctil.
No hay cambios en el transporte directo, el acceso al anfitrión, ni
los límites de bytes, cantidad de imágenes o píxeles.

```sh
node laboratorio/terminal/test-kitty-placement-browser.mjs
```

### Agrupación de emoji que ya ocupan dos celdas

La [regla GB11 de Unicode UAX #29](https://www.unicode.org/reports/tr29/#Grapheme_Cluster_Boundaries)
y las [secuencias emoji de UTS #51](https://www.unicode.org/reports/tr51/)
indican uniones mediante ZWJ y modificadores de piel. Este subconjunto
sólo combina pictogramas que la tabla de ancho existente ya clasifica
como dos celdas: por ejemplo `👍🏽`, `👩‍💻` y `👨‍👩‍👧‍👦`.
Se admite VS16 después de un pictograma ya ancho y un modificador
con una base compatible. El ancho no cambia durante la composición:
se conserva el par de celdas, el estilo, posición del cursor, salto
pendiente y texto adyacente. El máximo total de la celda es 16 escalares;
los combinantes ordinarios conservan también su límite de cuatro.

Un ZWJ incompleto no ocupa una celda ni se publica solo: se descarta
si la continuación no está admitida o si una orden, un cambio de
pantalla o un cambio de tamaño cancela la unión. Los modificadores
sin una base ancha compatible conservan su tratamiento como escalares
independientes. No se ensanchan bases estrechas ni se promete
segmentación completa de indicadores regionales, teclas emoji,
selectores de variación arbitrarios o secuencias de otras escrituras.
El navegador presenta el glifo compuesto dentro del mismo ancho
de dos celdas; el diseño gráfico concreto depende de su fuente.
No se accede al portapapeles ni al sistema anfitrión.

La prueba Node comprueba UTF-8 fragmentado byte por byte, límite de
longitud, REP, edición de ambas mitades, cursor, texto adyacente,
salto pendiente, cambio de pantalla y tamaño. El test de Chromium
usa posicionamiento y borrado de `tput -T xterm-256color` de ncurses
y texto UTF-8 de un fixture propio de salida local; verifica dos
celdas CSS por clúster, informes de cursor y edición en escritorio
y vista táctil. No se afirma que la implementación de ncurses
misma agrupe esos emoji.

```sh
node laboratorio/terminal/test-emoji-clusters-browser.mjs
```
