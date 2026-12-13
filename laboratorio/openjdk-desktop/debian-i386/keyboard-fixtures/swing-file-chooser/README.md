# Selector de archivos de Swing en el invitado X11

Esta muestra usa el `JFileChooser` de OpenJDK. Crea dos archivos de
prueba dentro de un directorio temporal del invitado. No pide acceso
al sistema de archivos del dispositivo: el único archivo aportado
desde el navegador es el JAR de prueba.

Genera el JAR con `bash build-fixture.sh /ruta/nueva/chooser-probe.jar`.
Usa el perfil JAR habitual, con los scripts de esta revisión y una
imagen invitada actualizada con el puente de `compile-bridge.py`.
Sirve el laboratorio desde 127.0.0.1 y ejecuta:

```sh
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/chooser-probe.jar
```

El invitado anuncia `APKC_LOCAL_JAR_PATH_TEXT_V1` antes de habilitar
`.`, `/` y `-` en el campo móvil y al escribir sobre el lienzo.
Solo envía pulsaciones al servidor X11 existente: no hay integración
con archivos del anfitrión ni con un intérprete de comandos. El
fragmento conserva el límite de 12 caracteres y la normalización a
minúsculas anterior; no se admiten espacios, Unicode ni controles.
Un invitado antiguo conserva sus controles y protocolo de texto
anteriores.

La prueba con Chromium móvil de 425 × 825 y el invitado Debian
i386/OpenJDK 17 tocó los controles reales del cuadro. El modal
ocultó la mayor parte de la referencia azul (20 400 → 680 píxeles).
Cancelar sin aprobar produjo 20 400 píxeles naranja. Volver a abrir,
escribir `d/a-b.txt` en el cuadro y tocar Open produjo 20 400 píxeles
verdes, únicamente tras verificar la ruta y todos los bytes del
archivo. Cerró la VM, sin solicitudes externas, WebSockets ni errores
del navegador. Marcador:
`APKC_REAL_SWING_X11_LOCAL_CHOOSER_CANCEL_AND_TYPED_PATH_OK`.

Los tiempos del arranque y del primer cuadro todavía varían. Esto no
demuestra acceso a archivos del dispositivo, Android físico ni todos
los selectores o JAR.
