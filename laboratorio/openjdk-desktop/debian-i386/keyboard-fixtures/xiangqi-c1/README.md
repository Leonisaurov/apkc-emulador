# Xiangqi: ratón de Chromium con C1 de laboratorio

Misma [prueba de trayecto y modelo de Xiangqi](../xiangqi-layout/README.md)
y mismo [JAR oficial original](https://github.com/andyjiang3/chinese-chess/blob/459ae25ed7d30227bbf1326d9ea8cf1037eb2103/hwx.jar),
sin instrumentar su bytecode. La única diferencia de este
comparador es lanzar la sonda en el modo C1 de laboratorio,
como en el [experimento Swing](../swing-c1/README.md). El
arranque habitual no cambia. El auxiliar usa una orden fija
y el runtime invitado ya existente, sin shell ni ajustes
de capacidad, NIC o permisos.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://raw.githubusercontent.com/andyjiang3/chinese-chess/459ae25ed7d30227bbf1326d9ea8cf1037eb2103/hwx.jar \
  -o /ruta/xiangqi.jar
bash build-fixture.sh /ruta/xiang-c1.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/xiang-c1.jar /ruta/xiangqi.jar mouse
```

No se inyecta el movimiento mediante Robot de la aplicación.
Los destinos se verifican en la traza DOM y el cliente UART;
la ventana del juego registra eventos AWT y el modelo debe
mostrar el objeto soldado original en la casilla de destino.
La prueba usa el perfil X11 800×600 sin escribir su disco.

## Corrida observada

Se ejecutó Chromium/v86 con OpenJDK 17 i386. Los clics
(206,457) y (206,390) siguieron llegando al Canvas y el
cliente emitió `C 206 457` y `C 206 390`. Ambas hitboxes
Swing fueron correctas. No apareció selección amarilla.
La salida exacta del observador fue:

```
XIANGQI_C1_CHROMIUM_ORACLE mouse {"initial":true,"hitFrom":true,"hitTo":true,"browserClicks":false,"browserLabelClicks":false,"browserMoved":false,"exactOrderedLabels":false,"anySwingPressed":false,"anySwingReleased":false,"anySwingClicked":false}
CLOSED
```

El guion salió 1 por la aserción de que la jugada debía
ocurrir, ejecutada **después** de comprobar cierre y ausencia
de solicitudes externas. C1 no fue suficiente en esta
corrida. El siguiente paso sigue siendo leer el recibo de
parser/Robot del puente del invitado, no repetir la prueba
del Canvas ni atribuir la causa al compilador o a X11.
