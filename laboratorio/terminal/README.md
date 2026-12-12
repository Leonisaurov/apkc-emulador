# Terminal Java de APKC: prototipo independiente

Parser ANSI, rejilla, vista, teclado y adaptador de protocolo propios,
sin xterm.js ni una terminal empaquetada. En la demostración independiente
se usan bytes sintéticos; el selector «Java en consola (.jar)» conecta la
misma vista a una JVM en el invitado preparado con PTY.

- `mountTerminal(target, {cols, rows, onInput, onResize})` monta la vista;
  `output(bytes)` consume trozos UTF‑8 (`Uint8Array`, máximo 64 KiB por
  llamada), conservando caracteres y secuencias partidos. `finish()`
  drena el decodificador; `destroy()` retira la vista y el teclado.
- `onInput(bytes)` entrega pulsaciones; `resize(cols, rows)` ajusta ambas
  pantallas y emite `onResize({cols, rows})` dentro de 16–240 columnas y
  8–80 filas. Teclas de flecha, desplazamiento, Enter, Tab, Backspace,
  Ctrl+A–Z y un carácter sencillo. Mayúsculas + Escape libera el foco.
- CSI básico: posición y desplazamiento del cursor, borrado de línea y
  pantalla, 16 colores, texto brillante/inverso, cursor visible/oculto
  y pantalla alterna. OSC, DCS, APC, PM y SOS se descartan; no activan
  enlaces, portapapeles ni scripts. No hay HTML interpretado.
- No es un emulador VT completo: cada escalar Unicode ocupa una celda
  lógica; el ancho doble, los grafemas compuestos, la región de scroll,
  la composición IME directa en la rejilla, el ratón y el historial quedan pendientes.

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
CHROME=/ruta/a/chromium node laboratorio/terminal/test-terminal-browser.mjs
```

La segunda prueba usa un servidor local de rutas fijas; verifica colores,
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
