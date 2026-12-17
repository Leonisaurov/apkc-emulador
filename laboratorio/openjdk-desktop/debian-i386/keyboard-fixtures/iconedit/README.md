# IconEdit: pintar un icono en Java/X11

Se probó el [IconEdit de Keith Fenske](https://kwfenske.github.io/#java-programs)
en Chromium táctil (425 × 825), con OpenJDK 17 en Debian i386/v86,
perfil X11 de 800 × 600. Es el JAR original de la publicación, no una
recompilación: 25 301 bytes, siete entradas ZIP, manifiesto con
`Main-Class: IconEdit1` y sin Class-Path.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://kwfenske.github.io/icon-editor-java.zip -o icon-editor-java.zip
echo '23e62adccaeb0ba43f293dcf2e3f4b044c9c09196c726522bdadd56f0fb600bb  icon-editor-java.zip' | sha256sum -c
unzip -p icon-editor-java.zip IconEdit1.jar > IconEdit1.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 IconEdit1.jar
```

Sirve el [perfil X11 amplio](../tall-x11/README.md). El guion verifica
también el SHA del JAR y la sesión sin NIC. No hay cambios de perfil,
de confianza ni del programa de terceros.

El editor arrancó en su pestaña de 16 × 16. Con su pintura blanca
predeterminada, los toques (154,153) y (173,172) editaron dos celdas
distintas. La primera captura tras procesar el gesto tenía sólo la
primera celda blanca; la siguiente mostró ambas. La miniatura 1:1
cambió en el mismo orden exactamente de cero a uno y luego dos píxeles,
manteniendo la celda vecina intacta. El guion comprueba estos mismos
valores leídos del Canvas. Las capturas intermedias tardaron en llegar
por el puente. El guion abreviado concentra las acciones del piloto y
pasó `node --check`; no se volvió a arrancar una VM para ejecutarlo.

Se cerraron VM y Chromium. No se probó guardar, importar o exportar un
ICO; no se publica el JAR, el ZIP ni capturas.

## Perfil 1024 × 768

Añade `--wide` al mismo comando con el perfil X11 grande ya preparado.
En una ejecución del JAR original y Chromium táctil, los mismos dos
toques cambiaron las dos celdas y sus dos píxeles de vista previa. La
celda vecina quedó gris. El piloto continuó con una prueba de Copy y
Clear que no confirmó que se abriera el diálogo; no se verificaron
el portapapeles ni un cierre normal en esta ejecución. Este guion
de pintura se detiene antes de esas otras acciones y se revisó sin
arrancar otra VM.
