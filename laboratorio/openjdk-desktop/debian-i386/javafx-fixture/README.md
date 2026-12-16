# Prueba aislada: OpenJFX 11 sobre GTK2 en el escritorio Java

Este laboratorio usa OpenJFX, no Swing para los controles probados.
El puente de captura existente sigue utilizando su propia infraestructura
X11. No es un modo público ni un sustituto de la JVM o de Android.
No cubre JavaFX WebView, multimedia, Prism GPU, SWT ni JAR arbitrario.

## Preparar el perfil dedicado

Guarda las dos dependencias del paso 1 con sus nombres Debian originales.
Desde la raíz del repositorio, con la caché normal de Debian/v86 y los
dos DEB de OpenJFX en una carpeta aparte:

```sh
python3 laboratorio/build-java-desktop-local.py DIST_FX \
    --cache CACHE_APKC --javafx-cache DEBS_OPENJFX --offline --serve
```

`DIST_FX` debe ser nuevo. El constructor comprueba primero el nombre, el
tamaño y el SHA-256 de cada DEB de OpenJFX; no baja un reemplazo. Prepara
el disco y verifica por HTTP local el demo y los rangos del disco antes
de publicar la carpeta y abrir el servidor. Si falla, no inicia nada.
Para volver a servir lo ya preparado:

```sh
python3 laboratorio/build-java-desktop-local.py DIST_FX --reuse --serve
```

El preparador copia el demo a `DIST_FX/java-desktop/fxcolor.jar`. Aparece «JavaFX · demo FxColor». Pulsa
«Abrir demo JavaFX» para lanzar la copia incluida por el preparador;
no se descarga ni se arranca al abrir la página. El servidor de
loopback verifica su relación con el disco, y el navegador y el
invitado cotejan de nuevo el SHA del demo. Si el demo local no está
disponible o el disco se preparó con la herramienta anterior, selecciona
`DIST_FX/java-desktop/fxcolor.jar` en el campo JAR y pulsa el mismo botón. No se
aceptan otros JAR, dependencias, redes ni orígenes externos por este cambio.
El selector normal aparece en distribuciones sin perfil; el disco dedicado
no admite JAR arbitrarios, bibliotecas extra, ELF ni consola. El componente
activo se limita a `javafx.controls`, `javafx.fxml`, GTK2 y Prism por
software. El mismo demo exacto carga sus controles desde
`FxColor.fxml` dentro del JAR; no lee FXML elegido por el usuario ni
cambia el cargador general. Los discos anteriores sin el módulo FXML
siguen ejecutando el demo anterior por su propio pin.

Para verificar el disco dedicado, usa el servidor local y ejecuta:

```sh
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 \
    DIST_FX/java-desktop/fxcolor.jar --prepared --builtin --slider
```

La ruta del JAR en `--builtin` se usa para comparar el hash del invitado,
no para cargar un archivo desde el navegador. Omitir `--builtin` prueba
el selector manual.
La opción `--wrong-file` junto con `--prepared --builtin` comprueba
también la recuperación desde una copia local alterada. En Chromium
táctil/v86, el primer toque rechazó un JAR con un solo byte modificado
sin pedir el demo ni el motor; el segundo abrió el demo exacto. El
botón JavaFX cambió el píxel de azul a verde y «Cerrar sesión» liberó
la VM. Marcador: `APKC_REAL_OPENJFX_EXPLICIT_RETRY_TOUCH_BUTTON_AND_CLOSE_OK`.

El perfil vincula disco y demo y elimina el marcador y la copia
incluida al volver a instalar un disco normal.

`test-prepare.py` y `test-profile.py` prueban la copia/reinstalación y la
detección por HTTP con recursos sintéticos. `test-chooser.cjs` comprueba
el botón con Chromium táctil y un motor sustituido: no se carga el demo
hasta el toque; una copia ausente, modificada o de mayor tamaño no
arranca la VM y queda disponible el selector local. Si eliges un JAR que
no corresponde al disco, se limpia la selección para que el siguiente
toque pueda abrir el demo incluido; no se inicia automáticamente. Estas pruebas no
sustituyen la ejecución real de OpenJFX descrita abajo.

## Receta manual del primer ensayo (referencia histórica, anterior a FXML)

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

## Comprobar también el deslizador con dos toques

Si reconstruyes el perfil con el `FxColor.java` actual, conserva el
botón de la prueba anterior y añade un `Slider` JavaFX nativo de tres
valores. El arnés opcional comprueba dos toques en posiciones distintas
del deslizador: el primero debe mostrar naranja y el segundo morado.
Antes comprueba azul al arrancar y verde al tocar el botón. Usa el disco
y el JAR del mismo paso de preparación; cambiar el JAR no cambia el pin
del disco anterior.

```sh
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 \
    DIST_FX/java-desktop/fxcolor.jar --prepared --slider
```

El navegador emula un dispositivo táctil; esta receta no demuestra
multitáctil, arrastre, accesibilidad ni uso en un teléfono real.
