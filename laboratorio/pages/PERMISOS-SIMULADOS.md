# Permisos simulados en el panel Android

En **⋮ → Permisos de la app** se muestran las declaraciones del APK abierto. Se
puede conceder o revocar la lectura y escritura **virtuales** que admite el
motor y que la APK declara. Las demás declaraciones son informativas: no hay
interruptores para cámara, micrófono, ubicación ni permisos del navegador o
del dispositivo. Las peticiones de la app no cambian la decisión por sí mismas.
Cada nueva petición ve el estado vigente; las respuestas ya entregadas no se
reemplazan.

**Permitir almacenamiento virtual al abrir una APK** sirve para apps que
consultan permisos desde el arranque. Debe seleccionarse expresamente, se
consume con la próxima apertura y solo se aplica a permisos modelados que
declare el manifiesto leído del APK que se abre. Nada se guarda para otra
apertura. En las apps antiguas, la escritura puede implicar lectura; se
muestra ese estado y no se permite conceder escritura si implicaría una
lectura no declarada.

Para verificar, materializar y construir Pages con `laboratorio/pages/build.sh`.
Desde el directorio `apkc/` del clon desechable de APKC Web:

```sh
APKC_ANDROID_JAR=/ruta/android.jar PERMISSION_FIXTURE_DIR=/directorio/privado \
  go test -run 'TestLiveVirtualPermission|TestEmitBrowserVirtualPermissionFixture' -v .
python3 /ruta/emulador/laboratorio/pages/smoke-permisos.py \
  /salida/apkc-emulador /directorio/privado
```

El APK es sintético y se conserva fuera del sitio. Esta prueba usa el intérprete
WASM de la página; no afirma paridad con Android físico ni con su gestor de
permisos.
