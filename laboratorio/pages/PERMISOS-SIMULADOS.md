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

La [superficie compartida](../SHARED-EMULATOR.md) ofrece el mismo panel de
permisos para la APK activa, sin afectar al almacenamiento del navegador.
La decisión se pierde al reiniciar, igual que en el emulador habitual. La
opción de preparación para el arranque solo está en el emulador habitual.

La CI construye la página y el APK sintético fuera de ella. Para ejecutar
ambos tests localmente en un clon desechable de APKC Web ya materializado:

```sh
bash laboratorio/pages/hosted-menu-fixture.sh /clon/apkc-web /salida/fixtures-privados
python3 laboratorio/pages/smoke-permisos.py /salida/apkc-emulador /salida/fixtures-privados
python3 laboratorio/pages/smoke-permisos-compartidos.py /salida/apkc-emulador /salida/fixtures-privados
```

El APK es sintético y se conserva fuera del sitio. Esta prueba usa el intérprete
WASM de la página; no afirma paridad con Android físico ni con su gestor de
permisos.
