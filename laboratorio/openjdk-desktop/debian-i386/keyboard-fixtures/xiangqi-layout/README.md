# Oráculo X11 del tablero Xiangqi

El JAR de diagnóstico se construye por separado. Usa como dependencia
el [JAR publicado por el autor](https://github.com/andyjiang3/chinese-chess/blob/459ae25ed7d30227bbf1326d9ea8cf1037eb2103/hwx.jar)
sin modificaciones. El arnés comprueba su SHA-256 antes de abrirlo.
No se incluye ni ejecuta en el anfitrión.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://raw.githubusercontent.com/andyjiang3/chinese-chess/459ae25ed7d30227bbf1326d9ea8cf1037eb2103/hwx.jar \
  -o /ruta/xiangqi.jar
bash build-fixture.sh /ruta/oracle.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/oracle.jar /ruta/xiangqi.jar
```

El JAR propio invoca el botón de inicio del juego, busca los JLabel
comprobando las coordenadas del tablero dibujado, y ejecuta dos clics
de Robot/XTEST en los puntos de pantalla (206,457) y (206,390).
Solo si no hubo jugada compara con despacho directo al componente
Swing, y lee si el objeto soldado original ya no está en (2,6)
y es el mismo objeto ahora en (2,5). No altera las reglas ni invoca
el método que mueve figuras; la lógica original decide con sus
MouseListener. Los siete testigos de color distinguen posición
inicial, acierto del hit-test de origen y destino, dos eventos
`mouseClicked` dentro del tablero, dos en sus JLabel, movimiento
por Robot y movimiento por despacho directo. No depende del stdout
privado del juego.

Usa el perfil existente 800×600, biblioteca hermana local y una
sola VM Chromium/v86/OpenJDK17 i386, sin interfaz de red. Esta prueba
no se interpreta como una jugada a través del navegador: el origen
de su gesto es Robot nativo del huésped, con un comparador Swing
directo opcional. No se elevan límites, no hay acceso al anfitrión.

## Prueba real observada

La versión fijada del juego aceptó el avance. Las dos hitboxes
fueron JLabel de casilla, Robot entregó los dos clics en sus
MouseListener y el soldado original pasó de (2,6) a (2,5).
No hizo falta ejecutar el despacho artificial de respaldo, por
lo que `directMoved:false` significa que ese control se omitió,
no que falló. El guion publicado aquí fue el que ejecutó la VM:

```text
XIANGQI_LAYOUT_ORACLE {"initial":true,"hitFrom":true,"hitTo":true,"nativeClicks":true,"nativeLabelClicks":true,"nativeMoved":true,"directMoved":false}
CLOSED
```

Esto confirma que las coordenadas visibles alcanzan las casillas
correctas y que la partida original sí admite esa jugada con clics
nativos. No explica aún por qué la corrida anterior no la observó
con toque de Chromium, y no demuestra que el juego entero funcione.

## Comparador posterior: dos clics reales del navegador

```sh
bash build-chrome-fixture.sh /ruta/browser.jar
CHROME=/ruta/chromium node verify-chrome.cjs http://127.0.0.1:8765 /ruta/browser.jar /ruta/xiangqi.jar mouse
```

El nuevo JAR auxiliar no crea Robot, no llama a
`dispatchEvent` y no toca la posición de las piezas. Abre el
tablero con su botón y sólo observa los eventos. El arnés espera
una pieza inicial visible, hace dos clics externos en las mismas
coordenadas, y separa una posible selección amarilla (celda
completa 65 × 65) del cambio de modelo. El resultado distingue
si el orden de los destinatarios fue exactamente el JLabel
origen seguido por el JLabel destino. El modo opcional `touch`
debe comenzar en un huésped limpio; sus resultados no se deducen
del modo `mouse`.

En la corrida real de `mouse`, el origen tenía 257 píxeles rojos,
el destino 0 y no se observó el aro amarillo en ocho muestras
tras la primera pulsación. La salida exacta fue:

```text
FIRST_CHROMIUM_CLICK mouse {"initial":[{"red":257,"yellow":0},{"red":0,"yellow":0}],"selected":null}
XIANGQI_CHROMIUM_ORACLE mouse {"initial":true,"hitFrom":true,"hitTo":true,"browserClicks":false,"browserLabelClicks":false,"browserMoved":false,"exactOrderedLabels":false}
CLOSED
```

El resultado no dice si llegó uno de los clics o ninguno. No se
registró el par exacto de `mouseClicked` y el soldado no cambió de
casilla. El oráculo Robot anterior sí movió esa misma pieza.
No se ha demostrado si la diferencia se origina en el navegador,
el foco X11, el puente o una interacción con el programa.
No se ejecutó el modo toque en esta tanda. El arnés publicado se
ejecutó de principio a fin; no se incluye captura ni binario.

## Trazar entrada DOM → UART → Swing

```sh
bash build-trace-fixture.sh /ruta/trace.jar
CHROME=/ruta/chromium node verify-trace.cjs http://127.0.0.1:8765 /ruta/trace.jar /ruta/xiangqi.jar mouse
```

El arnés intercepta únicamente en esta página de prueba el registro
de eventos del puntero y la llamada saliente del puerto 1 al
emulador. Registra el elemento hit por coordenadas DOM y el punto
del Canvas usado para el gesto; no reinyecta ni modifica comandos.
Un testigo separado en Swing registra si alguna ventana Java vio
pressed, released o clicked. El testigo de modelo sigue siendo el
objeto de la pieza original. Registrar `serial_send_bytes(1)`
demuestra que salió una orden del cliente, no que Linux la consumió.

El ratón produjo dos pares primarios `pointerdown/up` sobre
`openjdk`; ambos destinos DOM eran ese mismo Canvas. Los pares
mapearon a (206,457) y (206,390), y las únicas dos llamadas
observadas a UART1 para el puntero fueron `C 206 457` y
`C 206 390`. Los puntos son los mismos del oráculo Robot.
En la aplicación, las hitboxes volvieron a coincidir, pero los
observadores AWT no vieron ningún pressed, released o clicked;
el objeto soldado permaneció en su origen. La VM se cerró sin
errores ni solicitudes externas; se ejecutó el arnés publicado.
La traza deja pendiente si el lector de UART del invitado procesó
C y si el Robot del puente llamó al servidor X11: no identifica
todavía el punto preciso de la pérdida.

## Recibo en el lector del invitado (preparado, no ejecutado en X11)

El puente preparado para laboratorio admite la propiedad de JVM
`-Dapkc.fixture.pointerTrace=true`, puesta por un operador al
reconstruir **una imagen descartable**. Se aplica sólo al proceso
confiable que abre `/opt/swing-frame.jar` en el invitado, no al
JAR de usuario ni al proceso navegador. No añadir un selector
en el sitio, ni exponer la consola de una aplicación.

El lector emite en UART0 hasta cuatro series
`APKC_POINTER_C N RX X Y` y `MOVE_RETURNED`, `PRESS_RETURNED`,
`RELEASE_RETURNED` tras el retorno de la operación concreta del
Robot. Un `RX` no confirma admisión geométrica: la posición se
valida antes de llamar a Robot. Ninguno de esos marcadores
confirma por sí solo la recepción X11 o Swing. Sin la propiedad
no se producen recibos y no cambia el protocolo existente.

La prueba de anfitrión `SwingGuestPointerHarness` usa el lector
real de líneas y el mismo callback de puntero, con Robot
sustituido por un grabador que no genera eventos en el anfitrión.
Confirma los dos comandos Xiangqi con refrescos entre ellos,
rechazo de coordenada fuera, CR y línea larga, EOF parcial sin
evento, tope de cuatro recibos y que un fallo de press no se
anuncia como éxito. También pasó `SwingGuestCaptureHarness`.
Para completar la prueba Xiangqi en Chromium, sirve una copia
privada del disco con el puente construido por `compile-bridge.py`
y la propiedad en su JVM, repite `verify-trace.cjs` y contrasta
los cuatro marcadores por comando con el testigo de eventos AWT.
No se reconstruyó ni arrancó la VM en esta tanda.
