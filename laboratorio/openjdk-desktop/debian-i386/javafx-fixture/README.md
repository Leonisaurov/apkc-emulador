# Prueba aislada: OpenJFX 11 sobre GTK2 en el escritorio Java

Este laboratorio usa OpenJFX, no Swing para los controles probados.
El puente de captura existente sigue utilizando su propia infraestructura
X11. No es un modo público ni un sustituto de la JVM o de Android.
No cubre JavaFX WebView, multimedia, Prism GPU, SWT ni JAR arbitrario.

1. Comprueba `debs.lock` contra `main/binary-i386/Packages.xz` de Debian
   Bookworm, verificando el SHA256 del índice contra `InRelease` firmado
   con el llavero de Debian. Descarga **solo** esos dos archivos del
   [pool oficial](https://deb.debian.org/debian/pool/main/o/openjfx/) y
   verifica tamaños y SHA256 antes de extraer con `dpkg-deb -x`.
   Bookworm no ofrece los binarios SWT GTK i386, pero sí [OpenJFX JNI i386](https://packages.debian.org/bookworm/i386/libopenjfx-jni).
2. Compila el propio `FxColor.java` con JDK 17 y las tres bibliotecas
   modulares (ruta de clases del compilador únicamente), destino Java 11:
   `javac --release 11 -cp "$BASE:$GRAPHICS:$CONTROLS" -d classes FxColor.java`.
   Empaqueta solo sus clases, con `jar cfe fxcolor.jar FxColor -C classes .`.
   No empaquetes componentes nativos, JAR oficiales ni dependencias en el
   medio del usuario. No ejecutes el fixture ni los JAR oficiales en el host.
3. Clona el disco de invitado Bookworm/OpenJDK17 del laboratorio.
   En la copia privada, instala `javafx-{base,graphics,controls}-11.jar`
   bajo `/opt/apkc-fx/jars` y las bibliotecas i386
   `lib{decora_sse,glass,glassgtk2,javafx_font,javafx_font_freetype,javafx_font_pango,javafx_iio,prism_common,prism_sw}.so`
   bajo `/opt/apkc-fx/jni`. No uses GTK3, GLX, medios ni WebKit para este perfil.
   El resto de dependencias GTK2/X11 ya viene del disco Bookworm.
4. Solo en la copia, después de las comprobaciones normales de admisión
   y antes de la invocación Java GUI existente, añade el siguiente bloque
   a `/init`. Sustituye PIN por el SHA256 exacto del fixture revisado:
   ```sh
   if [ "${digest%% *}" = "PIN" ]; then
     set -- --module-path /opt/apkc-fx/jars --add-modules javafx.controls \
       -Djava.library.path=/opt/apkc-fx/jni -Dprism.order=sw -Djdk.gtk.version=2 "$@"
     echo APKC_OPENJFX_PINNED_FIXTURE_SOFTWARE
   fi
   ```
   Conserva `as_user`, UID 1000, NIC deshabilitada, Xauthority privado y
   medio óptico sin escritura ni ejecución. No cambies LocalJarGuard.
5. Prepara el selector normal con este disco; sirve solo en localhost.
   `CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 fxcolor.jar`
   exige un píxel azul, toca el Button real JavaFX una sola vez y exige
   un píxel verde. El navegador no accede a ninguna URL externa.

Prueba de referencia sobre `3e045fda9af0fcb0af619b3676ce7e1f1632f602`:
selector real, Chromium con viewport táctil, v86 y el disco privado
preparado. La muestra (300,235) fue RGBA (21,71,181,255) antes del toque
y (71,181,21,255) después. El invitado registró ventana X11 mapeada,
UID 1000 y los controles de aislamiento. GTK2 reportó fallback al
locale C sin impedir el resultado visual. El marcador completo fue
`APKC_REAL_OPENJFX11_GTK2_I386_SOFTWARE_TOUCH_CHANGES_PIXEL_OK`.
