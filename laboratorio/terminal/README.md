# Terminal Java de APKC: prototipo independiente

Parser ANSI, rejilla, vista, teclado y adaptador de protocolo propios,
sin xterm.js ni una terminal empaquetada. La demostración usa bytes
sintéticos, no una JVM ni un dispositivo invitado.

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
  el teclado emergente/IME, el ratón y el historial quedan pendientes.

## Cable para la futura sesión invitada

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

La segunda prueba usa un servidor local de rutas fijas, muestra la
misma vista que se integrará y verifica colores, teclado, cambio de
tamaño, pantalla alterna y texto inerte, sin probar Java o el huésped.
