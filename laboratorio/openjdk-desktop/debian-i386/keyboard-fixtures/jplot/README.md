# JPlot 1.2.2: selector de datos Swing/X11

Fuente primaria: [Jan van der Lee, JPlot](https://jplot.sourceforge.net/).
El JAR original completo tiene 321 084 bytes y 327 entradas, con
`Main-Class: jplot.JPlot` y sin Class-Path. El arnés comprueba su
SHA-256 `a6a955380b42d198993b67c4e5e58728669339340951828b00e5424416274a74`.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://jplot.sourceforge.net/download/JPlot.jar -o JPlot.jar
CHROME=/ruta/chromium node verify-chooser.cjs http://127.0.0.1:8765 JPlot.jar
```

Sirve el [perfil X11 amplio](../tall-x11/README.md) ya existente.
El piloto real usó Chromium táctil 425 × 825 y Debian i386/OpenJDK 17
en v86, sin NIC, sin solicitudes externas y con el medio del JAR
de solo lectura. Abrió JPlot, desplegó `Data` y pulsó `Load datafile`.
Se vio el selector Swing con filtro `data files (*.res, *.dat)`
y la ubicación privada `apkc-user`. Se verificaron dos recortes
RGB del Canvas, uno para el menú y otro para el selector.

El piloto llevaba una copia de `curve.dat` de solo lectura en
`/opt/curve.dat`, agregada a un disco descartable mediante debugfs;
no cambió su init, permisos, admisión ni capacidades. El guion para
reproducir hasta el selector no necesita modificar el disco.
La ruta propuesta, enviada en dos tramos de tamaño permitido,
no llegó a mostrarse en el campo durante el límite de observación.
No se confirmó la selección/importación del archivo ni un gráfico.
La presentación del cuadro también estuvo demorada, así que no se
atribuyó el fallo de entrada a una causa concreta.

El guion abreviado codifica el tramo observado y pasó `node --check`
sin un segundo arranque. VM y Chromium se cerraron; no se incluye el
JAR original, disco, imágenes o archivos del invitado.
