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
