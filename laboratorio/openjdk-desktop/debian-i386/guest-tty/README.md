# Terminal Java: puente PTY del huésped

El puente propio usa la PTY de Linux dentro de Debian i386/OpenJDK 17.
No empaqueta una terminal, un servidor de terminales, shell ni
multiplexor adicionales. No usa X11. La consola visual del navegador
se mantiene separada. El valor `TERM=xterm` es un convenio de
secuencias, no una dependencia de la aplicación xterm.

Para preparar recursos locales, añade `--local-tty` a
`stage.py --offline --local-jar-loader …`. Compila `main.go` como
ejecutable Go estático i386, sin módulos externos. Empieza cadena de
arranque con `apkc.terminal=1` y el mismo disco óptico de JAR usado
en el modo gráfico. El huésped vuelve a verificar JAR y bibliotecas
Class-Path, modo de solo lectura, sin NIC y UID/GID 1000 sin
capacidades y con NoNewPrivs. El puente de PTY no admite el ELF.
Ejecuta únicamente OpenJDK 17 con el JAR validado y modo headless.
El JAR solo hereda el lado esclavo de la PTY, no descriptores del
transporte de control.

## Protocolo propio

Transporte por líneas ASCII delimitadas con LF:

| UART | Dirección | Trama |
| --- | --- | --- |
| 0 | huésped → vista | `APKC_TTY_READY 24 80` |
| 0 | huésped → vista | `APKC_TTY_DATA BASE64` (1–256 bytes) |
| 0 | huésped → vista | `APKC_TTY_EXIT N` o `APKC_TTY_ERROR token` |
| 1 | vista → huésped | `I BASE64` (1–192 bytes de entrada) |
| 1 | vista → huésped | `R FILAS COLUMNAS` (8–80 filas, 16–240 columnas) |
| 1 | vista → huésped | `C` (cierra la sesión, código 130) |

El terminal decide eco, modo canónico y señales. Por ejemplo, Ctrl+C
es el byte `03`; Ctrl+D es `04`; flecha arriba es `1b 5b 41`.
Los datos de salida de Java no se interpretan como comandos del
transporte ni como HTML. La vista debe decodificar UTF-8 de forma
incremental y tratar el resultado solo como datos del terminal. La
resolución de escapes y el renderizado tienen sus propios límites
en la vista, no en el huésped.

El puente limita la sesión a 10 minutos, 64 KiB de entrada, 256 KiB
de salida y 1024 cambios de tamaño. Comandos inválidos terminan
la sesión. El relevo de salida ordena datos antes de terminar; una
línea que aparenta un marcador se transmite en base64 como dato.
No se garantiza compatibilidad con aplicaciones que requieren
todas las extensiones de un terminal específico.

## Pruebas

Con JDK 17 o posterior y Go, prueba ambos JAR escritos para el arnés
sobre una PTY Linux nativa:

```sh
mkdir -p "$WORK/tty-classes"
javac --release 17 -encoding UTF-8 -d "$WORK/tty-classes" "$TOOL"/fixtures/*.java
jar cfe "$WORK/line.jar" ReadLine -C "$WORK/tty-classes" ReadLine.class
jar cfe "$WORK/tui.jar" Tui -C "$WORK/tty-classes" Tui.class
APKC_TTY_TEST_JAVA="$(command -v java)" APKC_TTY_TEST_LINE="$WORK/line.jar" \
    APKC_TTY_TEST_TUI="$WORK/tui.jar" go test -v "$TOOL"/*.go
```

`TOOL=laboratorio/openjdk-desktop/debian-i386/guest-tty`. Con una
distribución preparada que incluya `--local-tty`:

```sh
CHROME=/path/to/chromium node "$TOOL/probar-tty-chromium.cjs" "$DIST" \
    "$WORK/line.jar" "$WORK/tui.jar"
```

El arnés inicia el huésped real con la misma imagen, validación y
transporte UART de la vista, pero comprueba los bytes sin renderizar
el emulador visual de terminal. Arranca una máquina a la vez.
