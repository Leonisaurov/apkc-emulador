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

La PTY esclava de Linux arranca en modo canónico, con eco y señales,
con los valores iniciales de `stty sane`. El JAR puede modificar su
propia PTY por `termios` o con el `/bin/stty` de BusyBox que ya incluye
el huésped. El puente no interpreta ni reescribe esos modos durante
la sesión. El UART de control es independiente y se mantiene raw.

El huésped decide eco, modo canónico y señales. Por ejemplo, Ctrl+C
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

Para comprobar también la vista móvil del navegador con la PTY del
huésped, prepara `TermiosModes.java` como JAR con esa clase principal,
sirve la distribución en localhost y ejecuta:

```sh
CHROME=/path/to/chromium node "$TOOL/fixtures/verify-termios-chromium.cjs" \
    http://127.0.0.1:18761 "$WORK/termios.jar" --require-sane-startup
```

La opción final exige que el estado capturado al arrancar coincida byte
por byte con `stty -g` tras `stty sane` de BusyBox. Omítela únicamente
para ensayar los cambios de modo en discos de laboratorio anteriores.

## Ensayo interno de JVM gráfica C1 (sin activar)

El broker reconoce internamente `--mixed-x11-c1` por separado del
modo mixto normal, pero solo con `/opt/apkc-mixed-x11-c1-v1` regular,
propiedad de root, modo 0444, contenido exacto `1\n`, y directorio
`/opt` de root no escribible por el usuario invitado. No admite
duplicados, enlaces, FIFO, bytes adicionales ni opciones JVM del
usuario. El perfil usa únicamente el lanzador OpenJDK fijado y el
JAR o módulo ya admitido. No combina este ensayo con argumentos de
aplicación, D8 ni el modo de consola sin X11.

Las opciones adicionales constantes son `-Xmixed`,
`-XX:TieredStopAtLevel=1`, `-XX:CICompilerCount=1` y
`-XX:ReservedCodeCacheSize=16m`. Conserva un procesador visible y
`-Xmx96m`, la lista cerrada de variables de entorno, el mismo PTY
y la misma identidad de invitado. Los 16 MiB limitan el espacio del
code cache, no la memoria total; no se midió el pico físico. Los
modos existentes conservan exactamente `-Xint`.

No se genera el marcador ni se añade opción de navegador en este
cambio. Una futura imagen piloto debe fijar su digest, emitir la
evidencia de perfil correcto en el invitado y autorizar este preset
solo después de la admisión estándar del JAR y del aislamiento
existente. Antes de integrarlo, probar la JVM i386 real, medir memoria
y estabilidad, y confirmar que terminal y X11 pertenecen al mismo
proceso y que no se comparte estado con el anfitrión.

```sh
APKC_TTY_TEST_JAVA=/ruta/openjdk/bin/java GO111MODULE=off go test -v -run OptionalC1
```

Las pruebas verifican tabla exacta de argumentos, casos negativos del
marcador y un JAR propio que comprueba los valores realmente activos
en OpenJDK a través del PTY. El JAR de prueba no abre AWT ni usa red.
Esto no acredita que las nuevas opciones funcionen en Debian i386 o
Android; solo valida el broker, una compilación i386 y el JVM anfitrión
de prueba. El piloto CharMap con un lanzador independiente no es la
prueba de este preset.

### Reproducción de modos con Chromium y OpenJDK

Con el perfil local `java-desktop` ya servido:

```sh
d=$(mktemp -d)
p=laboratorio/openjdk-desktop/debian-i386/guest-tty/fixtures
javac --release 17 -d "$d" "$p/TermiosModes.java"
jar --create --file "$d/termios.jar" --main-class TermiosModes -C "$d" TermiosModes.class
CHROME=/ruta/chromium node "$p/verify-termios-chromium.cjs" \
  http://127.0.0.1:8123 "$d/termios.jar"
```

El JAR de prueba ejecuta `stty` **dentro del invitado**. Comprueba edición
canónica y CR→LF, recepción inmediata de bytes en raw y cbreak, y
regreso a `stty sane` y restauración exacta de una configuración guardada
con `stty -g`. No agrega un intérprete de shell a la app.
El test Go cubre por separado los valores iniciales del puente y el eco.
