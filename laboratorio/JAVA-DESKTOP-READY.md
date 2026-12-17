# APKC Java de escritorio: abrir y comprobar la vista previa

**Este es el modo de OpenJDK 17 dentro de Chromium, no «Consola Java
(vista previa)» de Wasm, APKC Web ni APKC Studio.** Se inicia en la consola
y pasa a X11 al detectar la primera ventana. Usa **Ver consola** o **Ver
ventana** para cambiar de vista sin reiniciar el JAR.

En una distribución
estándar reconstruida con la receta de abajo, Chromium táctil abrió
una única instancia de Java: leyó una orden en la PTY, cambió
automáticamente a Swing/X11, confirmó el clic por los píxeles del botón
y volvió a la misma consola sin perder el estado. Fue una prueba con
un JAR propio y sin adaptador de red, no con todos los JAR.

## Si ya tienes la distribución

Desde la raíz del repositorio, en el mismo equipo donde abrirás Chromium:

```sh
python3 laboratorio/build-java-desktop-local.py /ruta/dist-java --reuse --serve
```

Abre la URL que imprime (por defecto, `http://127.0.0.1:8765/java-desktop/`).
Elige un JAR **de confianza** y pulsa **Abrir JAR**. El proceso se ejecuta
en Linux i386 sin adaptador de red ni directorios compartidos del
anfitrión. Los archivos elegidos no se suben. Si el navegador presenta un mando
estándar, puedes marcar **Usar mando** durante una sesión: flechas, A para
Enter y B para Esc. Empareja el mando en el sistema antes de abrirlo. El
control solo llega a la vista activa, no tiene repetición al mantener
pulsado y vuelve a desactivarse al cerrar. Espera a que arranque el
invitado antes de intentar otro inicio; en equipos lentos puede tardar
minutos. No se guardan cambios entre sesiones.

El enlace de loopback solo funciona en el equipo que ejecuta el servidor;
no se puede abrir el loopback de otro equipo desde el móvil. En esta rama
no hay flujo de publicación de la distribución de escritorio. Un enlace al
código no sustituye el disco de arranque, y un ZIP de GitHub no lo incluye.

## Si aún no tienes la distribución

En un equipo Linux con Python ≥3.11, JDK 17, Go, curl, dpkg-deb y las
herramientas de ext2 indicadas en la receta, un comando verifica la caché,
descarga solo archivos fijados que falten y prepara la distribución:

```sh
python3 laboratorio/build-java-desktop-local.py /ruta/dist-java --cache /ruta/cache-apkc --serve
```

La caché contiene `v86/` y `debs/`; añade `--offline` para prohibir toda
descarga y reutilizar una caché completa. El asistente de compilación
comprueba longitud (cuando está fijada) y SHA-256, no sigue redirecciones y
no cambia las versiones. Si el mirror devuelve 404 o 410, solo intenta
el archivo exacto en [Debian Snapshot](https://snapshot.debian.org/);
mantiene la misma longitud y SHA-256. Si ambos fallan, restaura la caché
fijada. No se prueban versiones alternativas. El directorio de salida debe ser nuevo. Tras verificar el
resultado, `--serve` deja el servidor en primer plano y muestra el enlace
local, sin abrir Chromium automáticamente. Con `--port 0` elige un puerto
libre, o pasa uno concreto con `--port 9000`. Pulsa Ctrl+C para detenerlo;
el directorio preparado permanece. Para el siguiente arranque usa
`--reuse --serve`: no vuelve a compilar ni toca la caché. Omite `--serve`
si solo quieres construir.

### Capacidades de terminal optativas

El perfil estándar deja `TERM=xterm`. Para probar programas que consultan
terminfo, añade `--terminfo` a una **compilación nueva** con `tic` instalado
(`ncurses-bin` en Debian):

```sh
python3 laboratorio/build-java-desktop-local.py /ruta/dist-java-ti \
    --cache /ruta/cache-apkc --offline --terminfo --serve
```

La receta coloca la entrada `apkc-256color` verificada dentro del invitado;
no instala herramientas de ncurses ni modifica el terminfo del anfitrión.
El puente usa esa entrada solo tras comprobar su integridad y permisos,
y mantiene `TERM=xterm` si falta o no es válida. Se puede combinar con el
disco experimental `--c1`, pero no con el perfil dedicado JavaFX ni con
`--reuse` (una distribución ya preparada no se modifica). La misma opción
se llama `--local-tty-terminfo` en la receta de bajo nivel de `stage.py`.

Si prefieres preparar los pasos por separado, reúne los archivos fijados de [v86 y TinyCore](linux-guest/README.md) y
la [caché Debian validada](openjdk-desktop/debian-i386/README.md), además de
Python, JDK 17 y las herramientas de compilación indicadas en la receta.
No necesitas construir Android, APKC Web ni Studio.

```sh
tool=laboratorio/openjdk-desktop/debian-i386
work=$(mktemp -d)
python3 "$tool/extract-tinycore-kernel.py" "$PINNED/TinyCore-11.0.iso" "$work/vmlinuz"
python3 "$tool/compile-bridge.py" "$work/bridge.jar"
python3 "$tool/stage.py" --offline --local-jar-loader --local-x11-wide \
    "$CACHE_DEB" "$work/bridge.jar" "$work/guest"
sh laboratorio/preparar-java-desktop-ui.sh "$work/dist"
python3 laboratorio/preparar-java-desktop.py "$work/dist" \
    "$PINNED" "$work/vmlinuz" "$work/guest"
python3 laboratorio/servir.py "$work/dist" --java-desktop-only
```

La receta es *offline* respecto a los paquetes del invitado una vez
preparada la caché: si falta un paquete fijado, detente en vez de cambiar
la versión. La distribución completa utiliza varios cientos de MiB y
necesita un servidor con peticiones HTTP Range; no la abras mediante
`file://`. Si algún día se distribuyen binarios, la comprobación de licencia
y procedencia del conjunto completo, la integridad del disco y el
arranque con los artefactos exactos son parte de ese trabajo.

## Perfil JAR v2 (opcional)

El perfil estándar admite un JAR principal de hasta 1 MiB. Para un
principal más grande que cumpla los mismos controles de entrada, prepara
otra distribución mixta con el perfil revisado de hasta **2 MiB**:

```sh
python3 laboratorio/build-java-desktop-local.py /ruta/dist-java-v2 \
    --cache /ruta/cache-apkc --offline --jar-intake-v2 --serve
```

El límite por biblioteca sigue siendo 1 MiB y se mantienen las demás
reglas: hasta 12 bibliotecas locales directas declaradas en el manifiesto,
sin dependencias transitivas ni búsquedas en Internet. El verificador exige
que el servidor anuncie v2 con el pin del disco exacto. Se puede combinar
con `--terminfo`, pero no con `--c1`, el perfil dedicado JavaFX o
`--reuse`. Para volver a servir **un disco que ya se compiló** con v2,
usa `--reuse --serve` sin repetir la opción. El perfil no cambia la
versión de Java ni garantiza compatibilidad con todos los JAR.

## Perfil C1 experimental (opcional)

Si el modo estándar dibuja demasiado despacio una ventana, puedes
preparar un **disco separado** con `--c1`. Requiere también `debugfs`
(del paquete `e2fsprogs`). El disco conserva el arranque normal mientras
no marques **Probar perfil C1 (experimental)**. El perfil C1 usa opciones
fijas de OpenJDK, no acepta argumentos de la aplicación ni el perfil JAR
v2 y no sustituye las distribuciones JavaFX o SWT.

```sh
python3 laboratorio/build-java-desktop-local.py /ruta/dist-java-c1 \
    --cache /ruta/cache-apkc --c1 --serve
```

## Compatibilidad comprobada y límites

| Ruta | Evidencia | Límite que importa |
| --- | --- | --- |
| JAR Swing/AWT → X11 | ImageJ original: operaciones de imagen, histograma y medición con Ctrl+M táctil; JPlot: gráfica; CharMap: portapapeles dentro del invitado. | No es prueba de todos los JAR, gráficos acelerados ni portapapeles del anfitrión. El giro de Snake sigue sin confirmarse. |
| Consola y TUI | OpenJDK con PTY propio; casos reales de BeanShell, LuaJ y [una lista y un diálogo de Lanterna](terminal/compat-lanterna-list/README.md). | No expone la shell del anfitrión. Los protocolos gráficos SIXEL, iTerm2 y Kitty admiten subconjuntos acotados, no toda su especificación. |
| JavaFX y SWT/GTK3 | [JavaFX](openjdk-desktop/debian-i386/javafx-fixture/README.md) y [SWT](openjdk-desktop/debian-i386/swt-fixture/gtk3-dialog/README.md) demostraron controles reales. JavaFX tiene un comando de preparación offline; SWT tiene una receta separada con el ZIP oficial y los paquetes exactos. | Son perfiles independientes; no prometen que cualquier JAR de esos frameworks abra en el perfil estándar. |
| X11 nativo | [XCalc aprobado](openjdk-desktop/debian-i386/LOCAL-JAR.md#preparar-y-abrir-xcalc-sin-construir-apkc-web). | No ejecuta cualquier ELF ni abre una conexión al servidor X11 del anfitrión. |
| Móvil | Interfaz y gestos probados con viewport táctil simulado en Chromium. | El mando se probó con Gamepad simulado, no con Bluetooth físico ni Android/iOS reales. |

El perfil estándar admite el JAR principal de hasta 1 MiB; el [perfil
opcional v2](openjdk-desktop/debian-i386/LOCAL-JAR.md) admite hasta 2 MiB
con comprobaciones adicionales. Dependencias, manifiesto y punto de
entrada deben satisfacer las reglas documentadas. D8 está probado en su
perfil fijado independiente, no como JAR ordinario. El preflight no
certifica que un JAR sea seguro.

## Pruébalo sin buscar un JAR

Con la distribución abierta en Chromium, compila el ejemplo incluido desde
la raíz del repositorio con JDK 17:

```sh
demo=$(mktemp -d)
javac -source 17 -target 17 -d "$demo" \
    laboratorio/openjdk-desktop/debian-i386/mixed-x11/MixedModeProbe.java
jar --create --file "$demo/prueba-apkc.jar" --main-class MixedModeProbe \
    -C "$demo" MixedModeProbe.class
printf '%s\n' "$demo/prueba-apkc.jar"
```

1. Selecciona el archivo que imprime el comando y pulsa **Abrir JAR**.
2. En **Comando:** escribe `ventana` y pulsa Enter. APKC cambiará a Swing.
3. Pulsa **Sumar una vez**: el indicador pasa de azul a verde.
4. Pulsa **Ver consola** y escribe `volver`. La línea `MIXED_RESUMED`
   muestra el mismo PID y `count=2`, y luego termina la sesión.

Para comprobar solo la consola, escribe `solo` en el primer paso de
texto y luego `salir`. No se abre una ventana.

## Pruebas automatizadas

```sh
# Fuente: requiere Node y Python ≥3.11, sin Java invitado ni navegador.
bash laboratorio/verify-java-desktop.sh

# Añade Chromium real con Playwright instalado y valida la distribución.
CHROME=/ruta/chromium bash laboratorio/verify-java-desktop.sh \
    --browser --dist /ruta/dist-java
```

El primer control ejecuta pruebas de modelo, ISO, sesión y perfiles.
`--browser` comprueba interacción, Canvas y terminal en Chromium con un
transporte simulado; no arranca v86. `--dist` comprueba que el servidor real
de loopback anuncia escritorio mixto y lee correctamente el disco por
rangos, pero no garantiza el arranque. Las [pruebas con invitado
real](openjdk-desktop/debian-i386/LOCAL-JAR.md) son la comprobación final
para una imagen nueva.

La rama `java-se-preview` incluye el workflow **Java desktop readiness**
para ejecutar la comprobación de fuente y Chromium al cambiar el laboratorio.
No arranca la máquina invitada, no usa JAR externos ni publica una distribución.

### Comprobación desde una caché vacía

En la rama `java-se-preview`, el flujo **Java desktop readiness** puede
hacer una compilación limpia completa. Pide `clean_build` al ejecutarlo
manualmente (si GitHub ofrece el flujo en la rama por defecto), o incluye
`[java-clean]` en el mensaje del último commit de un push que active el
flujo. La prueba arranca dos veces el invitado real con Chromium/v86:
abre y vuelve de una ventana Swing en la misma sesión, y en el otro
arranque usa solo la consola. Solo pasa si termina ambas pruebas y el
disco conserva el mismo SHA-256. Los archivos de la prueba se eliminan;
esto no publica un disco ni prueba compatibilidad con cualquier JAR.
Este Chromium usa un viewport táctil simulado; no es una prueba en Android.

El mismo control se puede ejecutar con las dependencias de compilación,
Playwright y Chromium instalados:

    bash laboratorio/verify-java-desktop-clean.sh

## Prueba de preparación para un alojamiento estático (no publica)

El lanzador funciona con el `/sizes` del servidor local. Para un sitio
estático que no pueda ejecutar Python, prepara **solo** los metadatos
`java-desktop/sizes.json` a partir de una distribución mixta estándar
ya construida:

```sh
python3 laboratorio/preparar-java-desktop-estatico.py /ruta/dist-java
node laboratorio/test-java-desktop-estatico.cjs /ruta/dist-java
```

El segundo comando necesita Playwright y Chromium. Prueba una subruta
como la de GitHub Pages con Chromium táctil, sin iniciar un invitado.
Para probar el arranque real y el cambio PTY → Swing/X11 en ese mismo
servidor de prueba, compila el JAR propio `MixedModeProbe.java` como se
muestra en `verify-java-desktop-clean.sh` y pasa la ruta del JAR como
segundo argumento al comando Node. Nunca uses un JAR privado para una
prueba de publicación.
El lanzador usa `sizes.json` si `sizes` responde HTTP 404, y comprueba que
el servidor entregue un byte del disco con **HTTP 206**, longitud y rango
correctos. Si el sitio devuelve el disco completo o una longitud distinta,
no habilita el botón. No uses una regla que reescriba el 404 de `sizes` a HTML.

Este paso no copia ni aprueba binarios. Rechaza perfiles no estándar y
pines incompatibles. La ruta pública de escritorio aún requiere revisar
el derecho de redistribución, avisos y fuentes aplicables al kernel,
Debian/OpenJDK/X11, firmware v86 y todo el disco de arranque. No publiques
JAR de pruebas, ROM, cachés, discos privados ni artefactos huérfanos de
procedencia. La receta estándar usa un disco de 448 MiB; antes de ofrecer
un enlace público faltan una prueba de rangos en el host real y un arranque
con los bytes exactos de esa publicación. No lo incluyas en Git:
[GitHub bloquea los archivos que superan 100 MiB](https://docs.github.com/en/repositories/working-with-files/managing-large-files/about-large-files-on-github).
Si se autoriza la redistribución, una opción es construir desde fuentes
dentro del workflow y empaquetar la salida estática aprobada, sin enlaces
físicos o simbólicos, en el
[artefacto de Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages).
Comprueba el tamaño y el tráfico del sitio completo frente a los
[límites de Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/github-pages-limits);
no asumas que una prueba local garantiza cómo el CDN sirve el disco.
Esta página no habilita Java de escritorio en APKC Studio ni cambia el
emulador Android.


### Conservar los avisos de los paquetes Debian

La construcción recorta `/usr/share/doc` dentro del disco. Antes de
retirar la caché, genera y verifica un directorio **separado** junto al
invitado, sin modificar los binarios:

```sh
python3 laboratorio/collect-java-desktop-notices.py /ruta/cache-apkc/debs /ruta/dist-java
python3 laboratorio/collect-java-desktop-notices.py /ruta/cache-apkc/debs /ruta/dist-java --verify
```

El recolector no necesita red. Comprueba longitud, SHA-256 y metadatos
de cada archivo Debian fijado. Conserva su `copyright`, los avisos
encontrados y los textos de `legal/` de OpenJDK sin ejecutar scripts
del paquete. Resuelve enlaces entre paquetes dentro del conjunto fijado,
por ejemplo el aviso de `libgcc-s1` en `gcc-12-base`. Un paquete
ausente, un aviso obligatorio roto o una diferencia de bytes hacen fallar
la prueba. El inventario guarda tanto los hashes observados del invitado
mixto como los de los archivos Debian, sin inferir una reconstrucción
reproducible de un disco previo solo por sus hashes.

`inventory.json` identifica versión binaria, arquitectura, fuente y
versión leídas del control Debian, y enlaza una referencia de Debian
Snapshot. La fuente no se descarga ni se declara verificada. Los textos
idénticos se guardan una vez, con sus rutas y paquetes asociados.
`externalCommonLicenses` lista referencias a textos comunes de Debian
que no están en estos archivos fijados. No los toma del sistema anfitrión.
Este recuento corresponde a las entradas Debian de la receta, no a una
lista exhaustiva de todos los archivos presentes en el disco.

El resultado no autoriza publicación: siguen pendientes las fuentes
correspondientes y esos textos externos, y las obligaciones del kernel,
v86, BIOS y demás componentes ajenos a los .deb. El flujo de verificación
limpia genera el inventario solo de forma local; no lo sube.
