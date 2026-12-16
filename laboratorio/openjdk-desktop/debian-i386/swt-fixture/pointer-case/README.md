# Comparación causal del clic SWT

Aplica `fixture-only.patch` al fixture anterior y compílalo con el
mismo JDK y comandos. Para el JAR SHA256
`4d90a1947b466c3ca4973b8a1d81ece5ebf3580ed1842aec4170dda4cb82ada8`,
aplica `pin-only.patch` al init privado. No cambies el guard.

Extrae `/opt/swing-frame.jar` del ext2 base privado. En esta
reproducción su SHA256 es
`3b4442400dbacb8a7912fa29a9cc4a3ef15a227fab6c9dbbb5ce7666934cac90`.
Aplica `bridge-only.patch` a una copia de
`SwingGuestSerialDisplay.java` obtenida de `3e045fd`; compila con
`javac -source 17 -target 17 -proc:none -classpath bridge.jar -d bridge-classes SwingGuestSerialDisplay.java`.
Actualiza el JAR privado `jar --update --file bridge.jar -C bridge-classes .`
y reemplázalo solo en la copia ext2. Las validaciones, operaciones de
puntero y disparos X11 del puente quedan iguales; la única adición del
puente compara la coordenada solicitada con la observada por Robot
después de cada comando de puntero.

Con el mismo lanzador en loopback, usa el `verify.cjs` de esta carpeta.
Primero espera la modificación exacta y prueba el clic normal. Solo
si no selecciona, traza un movimiento con la secuencia existente
P/M/R desde el fondo al botón y después prueba un clic normal en esa
posición. No es una solución para usuarios ni una ruta alterna de
producción: sirve para distinguir la secuencia de eventos.

## Resultado confirmado

El clic ordinario bastó sin P/M/R. Chromium envió `C 70 51`,
`T apkc`, `C 70 81`. Robot informó las mismas coordenadas para ambos
clics. SWT registró MouseDown nativo en Text (70,51), foco, cuatro
modificaciones hasta `apkc`, MouseDown en Button (70,81), y Apply
con coincidencia exacta. GTK 2.24.33 seguía cargado y SWT informó 4919.

La captura posterior a la selección que llegó primero (#6) aún mostraba
18 900 píxeles azules; la captura solicitada después (#7) mostró 18 900
píxeles verdes y cero azules. Por tanto, una captura temprana sí puede
ser obsoleta aunque el evento ya ocurrió. No se midió un cambio general
de latencia ni se requiere preposicionar el puntero. Marcador:
`APKC_REAL_SWT49_GTK2_I386_X11_EXACT_KEYBOARD_CANVAS_OK`.
