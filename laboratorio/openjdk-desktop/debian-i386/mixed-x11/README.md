# Prueba local Java: consola y una ventana en el mismo proceso

El lanzamiento normal de Java empieza en consola y cambia a la ventana
cuando la aplicación muestra la primera imagen. Prepara la imagen estándar
con `stage.py --offline --local-jar-loader`; se incluye el puente PTY
(requiere Go al construir). Usa `--legacy-java-views` para preparar una
imagen con los modos separados (añade `--local-tty` si quieres ambos). Los perfiles especiales de JavaFX, D8 y ELF
no se convierten automáticamente. El recibo `mixed-x11-profile.sha256` identifica el
disco; no permite activar el modo en otro disco. Instala los recursos con
`laboratorio/preparar-java-desktop.py` y arranca `laboratorio/servir.py`.
En la distribución estándar, el modo combinado ya está seleccionado;
abre el JAR sin cambiar de modo. En el invitado hay que arrancar con `apkc.mixed=1 8250.share_irqs=1`, sin combinar opciones de terminal independiente,
ELF, D8, JavaFX ni argumentos. Para 1024 × 768 prepara la imagen con
`--local-x11-wide` y verifica también `mixed-x11-wide-profile.sha256`; solo
ese disco permite combinarlo con `apkc.x11-screen=1024x768`. No se admiten
otros tamaños en el modo combinado.

| Canal | Navegador → invitado | Invitado → navegador |
|---|---|---|
| UART0 | Ninguno | Marcadores verificados de inicio y salida del puente X11 |
| UART1 | Comandos de puntero, teclado y captura X11 | Ninguno |
| UART2 / COM3 | Protocolo de entrada PTY local | Protocolo PTY `READY`, `DATA`, `EXIT` |

El navegador debe configurar `uart1:true,uart2:true`; COM1 y COM3 comparten
IRQ4 en el v86 fijado. El invitado devuelve
`APKC_LOCAL_JAR_MIXED_X11_V1` por UART0. Los datos del JAR se encapsulan por
UART2 como datos de la PTY y no pueden anunciar una ventana. Como para el
modo gráfico existente, la detección requiere un marcador de ventana
visible **y** un frame actual descodificado. La geometría por defecto es
640 × 480; cuando se pide el perfil de 1024 × 768, el detector confirma
que la raíz X11 autenticada tenga ese tamaño antes de buscar la ventana.

Compila el JAR de prueba con Java 17 (`jar cfe console-window.jar
ConsoleWindow ConsoleWindow.class`). Primero debe aparecer `MIXED_START
<PID>` en la consola. Envía `window` y Enter: el botón Swing aparece y
un clic lo vuelve verde; la cola PTY original recibe `MIXED_CLICK <PID> 1`.
En el perfil ancho, envía `wide` en vez de `window` para ubicar el botón
íntegramente fuera del rectángulo de 640 × 480.
Al volver a consola, envía por ejemplo `México` y Enter; aparece
`MIXED_END <PID> 1 México`, con el mismo PID, antes de salir. En otro
arranque con `cli` no debe aparecer ninguna ventana y la terminal debe
seguir activa hasta terminar el segundo comando. Los dos programas Java
observables son la única JVM de la aplicación y el puente de captura de
confianza; el puente no carga ni relanza el JAR.

El arranque combinado mantiene la admisión JAR, el entorno de red sin NIC
y el socket X11 local con cookie, sin TCP. La consola nunca comparte
descriptor de entrada con el puente X11; el proceso de la aplicación solo
hereda la PTY esclava. Tras salir el broker, se cierran el servidor X11
y su puente. Las pruebas Go comprueban los argumentos y el entorno fijo,
no sustituyen la prueba de arranque en Chromium/v86.

## Comprobación automática con el invitado real

Compila `MixedModeProbe.java` con Java 17 y empaquétalo con
`jar cfe mixed.jar MixedModeProbe MixedModeProbe.class`. Desde este
directorio, con Playwright y Chromium disponibles:

    CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO mixed.jar gui
    CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO mixed.jar rotation
    CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO mixed.jar cli
    CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO mixed.jar clipboard

Las pruebas comprueban que el modo combinado viene seleccionado; no lo
activan para eludir un fallo del modo predeterminado.
La primera prueba pulsa un botón Swing que incrementa un contador,
regresa a la consola original y comprueba el PID y el contador allí. La
segunda nunca abre ventana. En ambos casos el navegador bloquea tráfico
saliente y comprueba que las entradas PTY se enviaron por el canal
separado. No se incluyen el disco, el JAR ni capturas.
El modo `rotation` redimensiona el viewport táctil de Chromium de vertical
a horizontal con Swing abierto, pulsa el botón en horizontal y vuelve a
vertical. Exige que el lienzo cambie de tamaño, que la ventana conserve
el resultado de una sola pulsación y que la consola retome el mismo PID.
Prueba el tamaño de viewport simulado, no la rotación de un teléfono real.
El modo `clipboard` amplía la terminal y verifica el portapapeles real de
Chromium: copiar no transmite bytes y pegar envía el texto una sola vez
por la PTY, sin Enter implícito. El mismo proceso responde al pulsar Enter
y sale con código cero. No prueba un teclado físico de Android.

Para comprobar el pegado multilínea en la PTY real, compila el segundo
fixture y arranca la distribución estándar en loopback:

    javac --release 17 -encoding UTF-8 BracketedPasteProbe.java
    jar cfe multiline.jar BracketedPasteProbe BracketedPasteProbe.class
    CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO multiline.jar multiline

El proceso Linux invitado lee exactamente el paquete negociado
(`CSI ? 2004 h`) con LF normalizados, sin un Enter implícito. Verifica
los bytes individuales de Enter y Ctrl+C, y que no llega nada al
intentar pegar fuera del modo o con un delimitador inyectado. El
fixture restaura los atributos de la PTY antes de salir. El permiso de
portapapeles de la prueba solo se concede a su navegador de loopback.

## Aplicación de terminal en pantalla alternativa

    javac --release 17 ApplicationCursorTuiProbe.java
    jar cfe tui.jar ApplicationCursorTuiProbe ApplicationCursorTuiProbe.class
    CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO tui.jar tui

`tui` arranca Java en una PTY Linux real. La aplicación selecciona
pantalla alternativa y modo de teclas de cursor y verifica los bytes SS3
de las flechas que llegan desde los botones táctiles. La selección cambia
en su pantalla; al salir, el contenido previo vuelve y la flecha envía
CSI al mismo PID. El arnés exige que se restauren los atributos de la
PTY antes de salir con cero, que no se abra X11 y que no haya tráfico
externo. Solo prueba esta combinación, en viewport móvil emulado.

## Guardar y restaurar tabuladores desde la PTY real

```sh
javac --release 17 TabStopReportProbe.java
jar cfe tabstops.jar TabStopReportProbe TabStopReportProbe.class
CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO tabstops.jar tabstops
```

La aplicación Java pide el informe DEC de tabuladores, comprueba los bytes
de la respuesta en su entrada PTY, borra los tabuladores y restaura el
informe recibido. Luego el botón táctil Tab envía un HT al mismo proceso.
La aplicación lo imprime y comprueba con CPR que el cursor pasó a la
columna 4 restaurada. El arnés comprueba también todos los paquetes
UART2, los atributos de la PTY y la salida con código cero, sin abrir X11.
No es una prueba en un teléfono ni de todos los informes DEC.

## Presentación de la vista oculta

Cuando la ventana ya se mostró, volver a la consola detiene las capturas
X11. Volver a la ventana pide una captura nueva antes de admitir entrada.
La terminal oculta conserva un modelo acotado del texto y el estado del
terminal, pero no redibuja su DOM ni sube imágenes al canvas. Las
respuestas del protocolo necesarias para que el proceso no se bloquee
siguen limitadas. Nada pausa el proceso huésped.

Si el puente X11 informa un fallo después de admitir el modo combinado,
la vista gráfica se cierra y la consola conserva la sesión y su entrada.
Antes de validar el arranque aislado o en el modo solo gráfico, el mismo
fallo sigue cerrando la sesión. Esto no recupera el puente X11 ni relanza
el JAR.

Compila `IdleViewsProbe.java` y empaquétalo con
`jar cfe idle-views.jar IdleViewsProbe IdleViewsProbe.class`. Ejecuta:

    CHROME=/ruta/a/chromium node verify-idle-views.cjs http://127.0.0.1:PUERTO idle-views.jar
    CHROME=/ruta/a/chromium node verify-idle-views.cjs http://127.0.0.1:PUERTO idle-views.jar --wide

El perfil estándar debe elegir este modo sin cambiar el selector. Esta
prueba comprueba que no se modifica el DOM de la terminal tapada, que
no se solicitan ni dibujan capturas con X11 tapado y que ambos estados
se recuperan en un mismo PID.


Con `--wide` la prueba abre una ventana completamente fuera de los
primeros 640 × 480 píxeles, comprueba su color real y repite el cambio
entre consola y ventana sin reiniciar Java.

### Foco X11 al girar después de volver de la consola

Este test usa una ventana Swing propia, no 2048. Compila el fixture y el
cliente X11 ya presente en el repositorio, y ejecuta con la distribución
estándar mixta en loopback:

```sh
d=laboratorio/openjdk-desktop/debian-i386/mixed-x11
mkdir -p "$WORK/classes"
javac --release 17 -d "$WORK/classes" "$d/OrientedKeyFocusWitness.java" "$d/../X11VisibleWindow.java"
jar --create --file "$WORK/oriented.jar" --main-class OrientedKeyFocusWitness -C "$WORK/classes" .
python3 laboratorio/servir.py "$DIST" --java-desktop-only --port 8765
# En otra terminal:
CHROME=/ruta/a/chromium node "$d/test-oriented-focus-chromium.cjs" http://127.0.0.1:8765 "$WORK/oriented.jar"
```

El fixture confirma `GetInputFocus=None` en su X11 local. Tras pasar por
consola y girar a 825×425, Chromium espera un dibujo nuevo antes de tocar las
flechas. El comando normal `N left` sale por UART pero Java no recibe
Left. Activar la opción de foco no envía nada por sí solo; el siguiente
toque emite `F N up`. El puente reporta que aplicó foco, el fixture
confirma un dueño X11 no nulo mediante `GetInputFocus` y Java recibe una
sola tecla Up (código 38). La ventana cambia a verde y el color se conserva
al volver a 425×825. No se tocó la ventana ni se redujo ninguna protección.

La corrida aislada en Chromium/v86 registró dibujo 1→2 al volver a X11,
dueño 4194334, cierre normal con `vm=null`, ninguna solicitud externa y
disco con SHA-256 intacto. La opción de foco del puente es explícita,
probada con un único fixture escrito para este diagnóstico; no demuestra
la entrega en 2048, otras apps, otros gestores de ventanas ni teléfonos
físicos.

### Dos ventanas visibles y foco seleccionado

El test abre dos ventanas Swing propias. Despeja el foco nativo inicial y
comprueba que una flecha optativa con dos candidatas no elige ninguna. Después
toca cada panel; es el **fixture**, no la política del navegador, el que envía
la petición ICCCM de foco a la ventana que el usuario seleccionó. Las flechas
deben llegar a la ventana enfocada por X11 y por AWT. El segundo toque y la
segunda flecha se envían en horizontal tras cambiar de consola a ventana;
al volver a vertical se comprueban ambos resultados.

```sh
d=laboratorio/openjdk-desktop/debian-i386/mixed-x11
mkdir -p "$WORK/classes"
javac --release 17 -d "$WORK/classes" "$d/TwoWindowFocusWitness.java" "$d/../X11VisibleWindow.java"
jar --create --file "$WORK/two.jar" --main-class TwoWindowFocusWitness -C "$WORK/classes" .
CHROME=/ruta/a/chromium node "$d/test-two-window-focus-chromium.cjs" http://127.0.0.1:8765 "$WORK/two.jar"
```

Usa el servidor local de la distribución estándar como en la comprobación
anterior. No prueba qué hará una aplicación de terceros que no acepte foco
desde su propia interfaz ni mide un teléfono físico.
