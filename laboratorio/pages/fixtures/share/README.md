# Prueba del puente de archivos Android

Esta app de prueba escrita para el proyecto genera un fichero determinista de
12 bytes en su directorio externo propio. Declara un FileProvider no exportado
y ofrece ese fichero, con permiso de lectura, mediante un selector estándar
Android o un ACTION_SEND directo. El tercer botón intenta el mismo envío sin
dicho permiso (debe rechazarse). No necesita ninguna app o dato privado.

El generador no descarga nada ni copia herramientas al repositorio. Se ejecuta
con herramientas locales autorizadas: AAPT2, `android.jar`, D8/R8, el
`classes.jar` de Support Compat 28.0.0 (provee `android.support.v4.content.FileProvider`)
y JDK 17+ o ECJ. El APK sin firma se usa solo dentro del emulador; no se publica.

```sh
AAPT2=/ruta/aapt2 ANDROID_JAR=/ruta/android.jar \
FILE_PROVIDER_JAR=/ruta/support-compat-classes.jar R8_JAR=/ruta/r8.jar \
bash laboratorio/pages/crea-fixture-share.sh /tmp/apkc-share-fixture

python laboratorio/pages/smoke-share-bridge.py /ruta/apkc-emulador \
  /tmp/apkc-share-fixture/share-fixture.apk /tmp/apkc-share-fixture/expected.txt \
  --chromium /ruta/chromium

python laboratorio/pages/smoke-share-bridge.py /ruta/apkc-studio \
  /tmp/apkc-share-fixture/share-fixture.apk /tmp/apkc-share-fixture/expected.txt \
  --chromium /ruta/chromium
```

El test interactúa con la app en escritorio y modo táctil, comprueba el nombre,
MIME, tamaño y huella de la oferta, que Cancelar no descargue nada y que la
elección explícita Guardar archivo produzca exactamente los bytes esperados.
Simula la ausencia de Web Share para validar su respaldo sin abrir ningún
selector nativo real. El servidor y la transferencia se limitan a localhost;
la prueba falla si se intenta pedir un URL externo.

La opción `--max-size` ejerce el límite de 16 MiB: el APK invitado escribe
el binario en su propio almacenamiento virtual, lo ofrece con FileProvider y
el anfitrión lo coteja y descarga en 64 bloques tras las dos confirmaciones.
La prueba exige que la oferta inicial no tenga hash ni provoque lecturas; Go
calcula la huella del archivo virtual al confirmar, y el navegador verifica por
separado que coincida. No se guarda una copia intermedia del lado anfitrión.
