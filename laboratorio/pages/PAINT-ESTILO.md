# Paint.Style en rectángulos y círculos de una vista Android

Las operaciones de una vista normal conservan por separado el estilo y el
ancho de su Paint. Un Paint en FILL rellena incluso si se configuró el ancho.
En STROKE el ancho cero da una línea de un píxel del lienzo, independiente de
la densidad. FILL_AND_STROKE dibuja una unión plana, sin mezclar dos veces el
color translúcido. Los modelos anteriores que no publiquen el estilo
conservan su regla por ancho.

Es una aproximación de Canvas 2D para estas dos primitivas, no un Skia
completo. No cubre uniones y terminaciones configurables, efectos de trazado
ni estilos de texto. El contrato de referencia está en
[Paint.java](https://android.googlesource.com/platform/frameworks/base/+/633326e/graphics/java/android/graphics/Paint.java)
y [SkPaint.cpp](https://skia.googlesource.com/skia/+/586d61dd7aa3fe2f6ddb379ead91a13b29e3b144/src/core/SkPaint.cpp).

La prueba Go compila una Activity y View originales con un Android JAR de
API 34 (se verificó con el JAR propio de APKC). En el árbol materializado:

```sh
APKC_ANDROID_JAR=/ruta/android-stub-34.jar APKC_PAINT_ESTILO_FIXTURE=/ruta/paint.apk \
  go test -run '^TestPreviewPaintEstiloEnLienzoDeVista$' .
python3 laboratorio/pages/smoke-paint-estilo.py /ruta/apkc-emulador /ruta/paint.apk \
  --chromium /ruta/chromium --dpr 2
```

El APK se sube localmente a Chromium: el arnés lee los píxeles del visor
pintado por el intérprete WASM. No requiere teléfono ni publica el APK.

El workflow de Pages compila el mismo código de prueba sin un SDK externo,
con un ABI Java de prueba y seis IDs del framework usados por el XML.
Las dos escalas de pantalla (DPR 1 y 2) se prueban antes de publicar Pages;
el APK de prueba no forma parte del sitio.
