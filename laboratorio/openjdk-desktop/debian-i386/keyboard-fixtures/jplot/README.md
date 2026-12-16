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

## Segundo piloto: importar sin depender del campo de texto

Prepara sólo un disco descartable del perfil amplio, no el disco habitual.
Con `curve.dat` de este directorio (seis pares X, X² propios), agrega:

```sh
cp --sparse=always /ruta/guest-disk /ruta/nueva/guest-disk
printf 'mkdir /tmp/apkc-user\nwrite %s /tmp/apkc-user/curve.dat\nset_inode_field /tmp/apkc-user/curve.dat mode 0100444\n' \
  "$(realpath curve.dat)" > /ruta/nueva/fixture.cmd
debugfs -w -f /ruta/nueva/fixture.cmd /ruta/nueva/guest-disk
sha256sum /ruta/nueva/guest-disk | cut -d' ' -f1 > /ruta/nueva/x11-tall-profile.sha256
CHROME=/ruta/chromium node verify-import.cjs http://127.0.0.1:8765 JPlot.jar
```

El selector muestra el archivo de ese directorio del invitado. Se tocó
`curve.dat` y se confirmó `Select`; apareció la pestaña `data(1)`
con la ruta exacta y dos columnas, X = columna 1 e Y = columna 2.
La prueba evita el campo de texto del piloto anterior; no afirma
haberlo corregido. El JAR, su configuración de arranque y la admisión
se mantuvieron intactos.

También se tocó el botón de gráfica con ambas columnas seleccionadas,
pero durante la observación no apareció un gráfico verificable. El
reproductor afirma sólo la importación y la asignación de columnas:
captura por recortes RGB la fila, su selección y el panel de datos.
Pasó `node --check`; no se reinició la VM para ese guion abreviado.

## Botón de gráfica en 1024 × 768

Usa una copia descartable del perfil mixto de 1024 × 768, con soporte
de argumentos de arranque y el mismo archivo de prueba `curve.dat` de
arriba en `/tmp/apkc-user/curve.dat`. Para este disco descartable,
regenera las huellas `*.sha256` de los perfiles **ya habilitados**
después de agregar el archivo. No habilites perfiles no preparados.
No se cambia la aplicación, su JAR, ni la admisión de ejecutables.

```sh
CHROME=/ruta/chromium node verify-manual-wide.cjs http://127.0.0.1:8765 JPlot.jar
```

El JAR oficial arranca con sólo la ruta del archivo hospedado dentro
del invitado, sin `-s` ni envoltorio. Se cotejan los píxeles exactos
del botón y de las columnas seleccionadas, y se comprueba la ausencia
de la curva. Un toque en el botón real de gráfica precede al cotejo
de cinco regiones azules de la curva (X, X²): 12, 14, 15, 18 y 7
píxeles en el piloto. El último grupo está alrededor de x=859, fuera
del ancho anterior de 800; una región fuera de la curva exige cero.
El arranque y los redibujados pueden tardar en este invitado. El
refresco manual de la vista, si hace falta mientras se espera, sólo
solicita capturas a X11, no entrada al programa. El cierre y las
peticiones exclusivamente de lectura a loopback se comprueban.

Piloto: Chromium táctil emulado 425 × 825, Debian i386/OpenJDK 17
en v86 sin NIC, medio de entrada de sólo lectura y UID 1000.
No cubre todos los gráficos o ventanas de JPlot, el selector de
archivos, teléfonos físicos ni movimiento de ventanas. Opcionalmente
pasa un directorio privado **existente** como tercer argumento para
guardar capturas nuevas. No se incluyen capturas ni binarios.
