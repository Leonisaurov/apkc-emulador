# Prueba local Java: consola y una ventana en el mismo proceso

El selector muestra **Java: consola y ventanas (.jar)** únicamente
para una imagen local preparada con este perfil. Prepara una imagen
local revisada con `stage.py --offline --local-jar-loader --local-tty
--local-mixed-x11` (además de los argumentos posicionales y la herramienta
de imagen habituales). El recibo `mixed-x11-profile.sha256` identifica el
disco; no permite activar el modo en otro disco. Instala los recursos con
`laboratorio/preparar-java-desktop.py` y arranca `laboratorio/servir.py`.
Selecciona el modo experimental y abre el JAR. En el invitado hay que
arrancar con `apkc.mixed=1 8250.share_irqs=1`, sin combinar opciones de terminal independiente,
ELF, D8, JavaFX, argumentos o geometría alternativa.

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
visible **y** un frame actual descodificado. La prueba queda en 640 × 480.

Compila el JAR de prueba con Java 17 (`jar cfe console-window.jar
ConsoleWindow ConsoleWindow.class`). Primero debe aparecer `MIXED_START
<PID>` en la consola. Envía `window` y Enter: el botón Swing aparece y
un clic lo vuelve verde; la cola PTY original recibe `MIXED_CLICK <PID> 1`.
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
    CHROME=/ruta/a/chromium node verify-chromium.cjs http://127.0.0.1:PUERTO mixed.jar cli

La primera prueba pulsa un botón Swing que incrementa un contador,
regresa a la consola original y comprueba el PID y el contador allí. La
segunda nunca abre ventana. En ambos casos el navegador bloquea tráfico
saliente y comprueba que las entradas PTY se enviaron por el canal
separado. No se incluyen el disco, el JAR ni capturas.
