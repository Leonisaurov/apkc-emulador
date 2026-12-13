# Aplicación externa: FractalGenerator

Este cliente Swing real y autónomo es de Robert Witkowski, no una
muestra compilada por APKC. [Proyecto MIT y JAR original del autor](https://github.com/witek1902/fractal-generator/tree/32d0eec7241f966ee34a9d882c9ff87e99090e6b).
Preparación de la prueba (descarga solo antes de arrancar el navegador):

```sh
curl -fL --proto '=https' --max-time 30 \
  https://raw.githubusercontent.com/witek1902/fractal-generator/32d0eec7241f966ee34a9d882c9ff87e99090e6b/FractalGenerator.jar \
  -o FractalGenerator.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 FractalGenerator.jar
```

El verificador exige SHA-256
`8136f4da83cfb300d176ec94c820be86c3552484a12aedd1273bbf2501695012`,
16 519 bytes, y el mismo hash anunciado por el invitado. El blob
Git original tiene SHA-1 `5ce11df0821d723d4390ff5741a1076841c34170`.
El JAR tiene 21 entradas, bytecode Java 8 (52), Main-Class de
Swing y no requiere Class-Path. No se distribuyen el JAR ni imágenes.

La prueba usa el modo JAR local del laboratorio, Debian i386/OpenJDK
17 dentro de Chromium móvil (425 × 825), sin red del invitado ni
escritura en el CD. Se esperó a ver el fractal de Mandelbrot, se
arrastró un rectángulo con entrada táctil real y el dibujo se
amplió al soltar: cambiaron 13 144 de 14 976 muestras interiores
(209 799 de 239 616 píxeles al contrastar manualmente ambos recortes).
La región RGB (0,10,20) pasó de 29 808 a 164 800 píxeles; fue un
cambio de contenido, no el borde del rectángulo. Los comandos
observados fueron P 270,170; M 345,230; R 470,325. El navegador
cerró la VM sin peticiones externas, WebSockets ni errores.
Marcador: `APKC_AUTHOR_FRACTAL_JAR_TOUCH_X11_REDRAW_OK`.

No se probaron los controles fuera del recorte X11 de 640 × 480,
la vista completa ni un móvil físico.
