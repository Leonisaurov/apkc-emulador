# BinEd Basic: edición hexadecimal y aviso nativo

JARs del [editor oficial de ExBin](https://bined.exbin.org/basic-editor/?p=download).
`pin.json` identifica dos versiones; no se incluyen binarios ni capturas.
Solo se usó contenido sintético.

```sh
curl -fL --proto '=https' --max-time 30 \
  'https://bined.exbin.org/download/?f=bined-editor-basic-0.2.1.jar' \
  -o BinEd-0.2.1.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 BinEd-0.2.1.jar
```

Sirve la distribución habitual con el [perfil X11 amplio](../tall-x11/README.md).
En una sesión real de Chromium táctil 425 × 825, el JAR 0.2.1 intacto
arrancó en OpenJDK 17 Debian i386/v86, sin red y con ventana 800 × 600.
La entrada `41505a` se mostró como tres bytes `41 50 5A` y texto `APZ`.
El botón New abrió un aviso Swing de modificaciones sin guardar;
la vista detrás del aviso conservó ambos resultados. El arnés fija los
recortes RGB de los bytes, su representación ASCII y el aviso.
El guion concentra los gestos observados en el piloto; no se volvió a
arrancar otra VM para ensayar el guion final. No se afirma que Cancel,
Undo, guardado o exportación hayan pasado.

El JAR oficial 0.2.2 no abrió: el invitado registró el SHA esperado,
NIC deshabilitado, CD de solo lectura, UID/capacidades y el marcador
`APKC_LOCAL_JAR_REJECTED bundle archive` antes de crear una ventana.
El ZIP pasa CRC, pero incluye siete colisiones de nombre tras ignorar
mayúsculas, por ejemplo `org/exbin/bined/e/a/a.class` frente a
`org/exbin/bined/e/a/A.class`. 0.2.1 no contiene esas colisiones.
No se reempaquetó ningún JAR, no se relajó la admisión ni se habilitó
ejecución arbitraria. Estas pruebas no establecen compatibilidad
con las demás ediciones de BinEd ni con cualquier aplicación Swing.

## Diálogo AWT de guardado

El segundo piloto se hizo en el mismo entorno. `verify-save-dialog.cjs`
registra la secuencia para repetirlo; el guion se comprobó con `node --check`.
Después de introducir los tres bytes, pulsar Save abrió el selector
de archivos nativo AWT de X11, distinto del aviso Swing anterior.
Se verificaron las dos listas del selector por recorte RGB. El selector
apareció tras aproximadamente un minuto; la imagen seguía mostrando el
editor sin cambios en varias capturas intermedias. El directorio era el
privado del invitado, `/tmp/apkc-user`. La entrada del nombre `probe.dat`
no llegó a aparecer de forma verificable en las capturas, por lo que no se
confirmaron ni la escritura ni la reapertura. En particular, abrir el
diálogo no demuestra persistencia. No se copió nada al anfitrión.
