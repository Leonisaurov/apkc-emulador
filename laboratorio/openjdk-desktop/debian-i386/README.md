# OpenJDK de escritorio real en el invitado i386

Esta prueba ejecuta un JAR normal con OpenJDK 17 de Debian Bookworm i386
y un servidor Xvfb dentro del invitado Linux de v86. Chromium ejecuta la
CPU e IDE virtuales en Wasm; no usa Java ni un servidor X11 del anfitrión.
El JAR prueba en Nimbus un JFrame, JDialog modal, texto, Enter, JTable,
etiquetas y cambio de pestañas mediante Robot. **Xvfb no presenta aún la
ventana al usuario de la página**: los resultados se atestiguan en la
consola serie del invitado.

## Conjuntos fijados y alcance

- TinyCore 11.0 aporta solo el kernel de la prueba; SHA256 del ISO y de su
  kernel validados por `extract-tinycore-kernel.py`. Es un kernel antiguo
  para compatibilidad experimental, no un entorno destinado a producción.
- El root incluye 174 paquetes `i386`/`all` seleccionados con APT desde
  los índices firmados de Debian Bookworm y Bookworm Security. Todo archivo
  se comprueba por longitud y SHA256. No se ejecutan postinst ni se instala
  nada en el anfitrión. No se promete un sistema Debian completo.
- El snapshot se fijó el 12 de diciembre de 2026. Los SHA256 de
  `main/binary-i386/Packages.xz` en las publicaciones firmadas son
  `900739f3ad35b689d23f4a97ee2dc7943bebb3763c7c41f9a03072d639444e4d`
  (Bookworm) y
  `c7f6ae29d3a7dcedb733940c1c95e455b20947af1379393821ceb012f8fd2f32`
  (Bookworm Security). `verify-lock.py` revalida los firmantes oficiales,
  la fecha aplicable y todas las filas contra las cuatro copias originales
  `{bookworm,security}.{InRelease,Packages.xz}`. Usa archivos conservados
  de ese snapshot, no índices de una fecha diferente.
- El disco virtual ext2 se lee por peticiones HTTP Range al mismo origen.
  El initrd solo lleva el bootstrap BusyBox. Descomprimir el JDK entero
  como initramfs no resultó fiable con TinyCore, aunque el initrd pequeño
  sí arranca. El laboratorio no usa GLX, no conecta la red del invitado
  ni comparte un directorio del anfitrión. No inicia un JAR del usuario.

## Reproducir

Se necesitan JDK ≥17, Python ≥3.11, dpkg-deb, mke2fs, curl y Playwright.
Usa el mismo conjunto local de v86, SeaBIOS, VGA BIOS y TinyCore que la
prueba de arranque de escritorio del repositorio. No se incluyen binarios
en Git.

```sh
tool=laboratorio/openjdk-desktop/debian-i386
tmp=$(mktemp -d)
mkdir -p "$tmp/classes"
javac --release 17 -encoding UTF-8 -d "$tmp/classes" \
    laboratorio/openjdk-desktop/OpenJdkSwingDesktop.java
jar cfe "$tmp/demo.jar" OpenJdkSwingDesktop -C "$tmp/classes" OpenJdkSwingDesktop.class
python "$tool/extract-tinycore-kernel.py" "$PINNED/TinyCore-11.0.iso" "$tmp/vmlinuz"
python "$tool/stage.py" "$CACHE_DEB" "$tmp/demo.jar" "$tmp/artifacts"
CHROME=/path/to/chromium node "$tool/probar-en-chromium.cjs" \
    "$PINNED" "$tmp/vmlinuz" "$tmp/artifacts/boot.gz" "$tmp/artifacts/desktop.ext2"
```

Especifica `stage.py --offline` para exigir una caché completa y que no
realice ninguna descarga. Los mirrors pueden retirar paquetes antiguos:
no sustituyas silenciosamente una versión; usa la caché verificada de ese
snapshot o actualiza y verifica el lock por separado.

La prueba de 512 MiB del invitado emitió
`OPENJDK_DESKTOP_JAVA_SWING_X11_INPUT_LAYOUT_OK` y
`V86_DEBIAN_I386_OPENJDK_DESKTOP_XVFB_ACCEPTED` sin WebSockets ni peticiones a
otros orígenes. Es aceptación del backend real, no un cargador Swing
general de la app ni demostración de todo el software Java de escritorio.
