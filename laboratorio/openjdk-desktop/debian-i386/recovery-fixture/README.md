# Prueba descartable: termina la captura, no el proceso Java

Se prueba el perfil mixto real con Chromium táctil y Debian/OpenJDK invitado
en v86. El JAR pequeño de este directorio comienza en la PTY, abre una ventana
Swing al escribir `abrir` y se queda esperando una segunda orden.

1. Compila `RecoveryWindow.java` para Java 17 y empaqueta un JAR con
   `RecoveryWindow` como clase de inicio.
2. Ejecuta `python3 -B recovery-fixture/compile-bridge-failure.py /ruta/qa-bridge.jar`
   desde `debian-i386`. Usa ese puente QA con `stage.py --offline --local-jar-loader`,
   los paquetes fijados y un directorio de salida nuevo. Instala el invitado
   de prueba en una copia descartable de la página normal con
   `preparar-java-desktop.py`. No publiques este invitado QA.
3. Sirve esa copia solo por loopback. Con Playwright/Chromium ejecuta
   `node recovery-fixture/probar-recuperacion-real.cjs http://127.0.0.1:PUERTO /ruta/recovery.jar`.

La prueba espera un píxel del Swing real antes de tocar el canvas. Solo en
el invitado QA, el primer clic termina el proceso privilegiado que captura
la pantalla. El supervisor normal detecta esa salida; la página deja de
mostrar X11, vuelve a la PTY y conserva el texto anterior. Una segunda
entrada por los controles táctiles confirma el mismo PID y salida 0.
El JAR de prueba no controla el proceso de captura; el puente alterado se
construye en una copia temporal. No se cambia la aplicación ni el invitado
que se distribuye. La prueba no simula la caída del servidor Xvfb.
