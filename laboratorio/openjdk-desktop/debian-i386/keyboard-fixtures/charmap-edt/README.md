# Diagnóstico de hilo Swing sin copiar el disco

Solo para un laboratorio con la ventana 800×600 y el JAR 31 405
bytes de [Keith Fenske](https://kwfenske.github.io/#java-programs),
cuyo SHA-256 comprueba el arnés. No se modifica CharMap4 ni
se ejecuta en el anfitrión. El JAR auxiliar invoca su `main`
normal y una sonda que puede reutilizarse con otro `main`
explícitamente autorizado.

El observador arranca con un `invokeAndWait` que comprueba un
latido positivo antes de abrir CharMap. La segunda insignia
permanece verde solo si se completó ese control. Después registra
el objeto Thread que ejecuta cada latido, descarta un hilo muerto
y vuelve a buscar una cola activa; toma sólo una muestra acotada
de la pila propia. La cola admite un latido pendiente por hilo. No arranca otra JVM, no usa Attach ni activa
un puerto. El testigo abre una ventana mínima en el Xvfb
privado mediante la misma autorización existente, sin
escribir archivos ni leer pilas de otros procesos. Solo publica
una de seis categorías por color, no tramas de pila ni datos de
la aplicación. Al no pintar el testigo con Swing, puede aparecer
aunque el EDT del programa esté ocupado. El lote está limitado
a 180 muestras, una por segundo.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://kwfenske.github.io/character-map-java.zip -o /ruta/charmap.zip
unzip -p /ruta/charmap.zip CharMap4.jar >/ruta/charmap.jar
bash build-fixture.sh /ruta/heartbeat.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/heartbeat.jar /ruta/charmap.jar
```

Categorías del testigo: 0 sin información para el identificador EDT, 1 latido reciente, 2 EDT
RUNNABLE en fuente/pintado, 3 RUNNABLE en otro pintado, 4 espera
o bloqueo, 5 otro estado. La sonda usa muestras, no afirma
causalidad sobre un solo stack. Permite contrastar si la ventana
mapeada no pinta mientras su hilo trabaja, con un control
independiente de composición visible en la misma captura.

## Primera corrida, antes de calibrar

Las siete muestras mostraron el testigo independiente de X11
en `badge:0` y `gray:350000` sobre la ventana completa de CharMap4.
Así se comprobó que otro cliente de X11 sí podía componer un
rectángulo visible por la misma captura y que el gris no era
de toda la pantalla. La VM se cerró (marcador `CLOSED`, exit 0)
después de ejecutar este arnés sin modificar el disco.

El estado del EDT queda **indeterminado**. Se había seleccionado
un identificador de hilo, pero `ThreadMXBean` no devolvió
información para él en el muestreo. El piloto conserva ese ID;
puede capturar un identificador AWT obsoleto. Antes de volver
a interpretar el color 0, conviene readquirir el ID cuando
desaparezca y obtener primero un control positivo de latido
con una aplicación simple. No se confirma el bloqueo por fuente
ni se descarta un problema de pintura específico de CharMap4.

## Corrida calibrada

Con el JAR original de CharMap4 y el disco invitado intactos,
el control positivo se dibujó primero en verde. Las siete
capturas posteriores mostraron al mismo tiempo el control
calibrado, el estado 2 (hilo Swing activo en fuente/pintado)
y los 350 000 píxeles grises de la ventana de CharMap4.
La sesión cerró con «CLOSED» y código cero.

Estas muestras sitúan la demora observada en el trabajo de
fuentes que ocurre durante el pintado; no prueban un bloqueo
permanente, ni cubren otras aplicaciones, la selección de
caracteres o el portapapeles.
