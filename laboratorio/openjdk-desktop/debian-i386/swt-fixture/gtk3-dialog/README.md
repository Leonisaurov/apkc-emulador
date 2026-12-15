# Diálogo SWT nativo sobre GTK3

Ensayo local con el perfil de laboratorio de SWT 4.9 (build 4919) y
GTK3 i386. Reutiliza sus JAR y disco fijados; no modifica la selección
normal de JAR ni admite otros ejecutables. Véase
[SWT](../README.md) y [GTK3](../gtk3-preflight/README.md).

## Preparación local sin red

Necesitas el ZIP original de SWT 4.9 Linux x86 de Eclipse, los once
DEB fijados en [el manifiesto GTK3](../gtk3-preflight/manifest.json),
JDK 21.0.13.1 (para reproducir el JAR exacto), `debugfs`,
`dpkg-deb` y `glib-compile-schemas`. No instales SWT en el host.
El preparador es offline: reúne previamente el
[ZIP oficial de Eclipse 4.9 Linux x86](https://archive.eclipse.org/eclipse/downloads/drops4/R-4.9-201809060745/swt-4.9-gtk-linux-x86.zip)
(3 944 854 bytes) y los once paquetes `addon` del manifiesto,
guardados como `<package>.deb`. Verifica el SHA-512 del ZIP y el
SHA-256 de su `swt.jar` contra la sección `eclipse` del manifiesto;
el preparador repite ambas verificaciones y rechaza sustitutos por
nombre. Una descarga de otra arquitectura o un JAR suelto no sirven.

### Un comando

Con la caché base de APKC y los insumos SWT ya descargados, guarda el
ZIP con su nombre exacto `swt-4.9-gtk-linux-x86.zip` y los once DEB en
`addons/` dentro de `CACHE_SWT`. Añade el JDK y las herramientas de
compilación habituales al `PATH`. El directorio de salida debe ser nuevo:

```sh
python3 laboratorio/build-java-desktop-local.py DIST_SWT \
    --cache CACHE_APKC --swt-cache CACHE_SWT --swt-jdk JDK21 --offline --serve
```

Abre el enlace local y elige `DIST_SWT/swt-probe.jar` en **JAR local**.
Ese JAR es el fixture de APKC, no el JAR de Eclipse. Permanece en el
disco y no se descarga desde el servidor. Solo el fixture exacto
recibe SWT/GTK3; el comando no añade esa capacidad a otros JAR.
Para volver a servir el mismo directorio, usa `--reuse --serve`
sin repetir las opciones de compilación.

### Preparación manual

La distribución estándar mixta no sirve como base. Reutiliza los
[insumos fijados del escritorio Java](../../../../JAVA-DESKTOP-READY.md):
define `V86` como el directorio con v86, BIOS y TinyCore 11.0, `DEBS`
como la caché Debian base, `GTK3_DEBS` como los once extras,
`ECLIPSE_ZIP` como el archivo descargado y `JDK21` como el JDK fijado.
Usa rutas absolutas sin espacios. Desde la raíz del repositorio:

```sh
work=$(mktemp -d)
tool=laboratorio/openjdk-desktop/debian-i386
proof="$tool/swt-fixture/gtk3-dialog"
base="$work/base"
profile="$work/profile"
dist="$work/dist"
export PATH="$JDK21/bin:$PATH"

python3 "$proof/test-prepare-local.py"
python3 "$tool/extract-tinycore-kernel.py" "$V86/TinyCore-11.0.iso" "$work/vmlinuz"
python3 "$tool/compile-bridge.py" "$work/bridge.jar"
python3 "$tool/stage.py" --offline --local-jar-loader --legacy-java-views \
    "$DEBS" "$work/bridge.jar" "$base"
base_sha256=$(sha256sum "$base/desktop.ext2" | cut -d' ' -f1)

python3 "$proof/prepare-local.py" "$ECLIPSE_ZIP" "$GTK3_DEBS" \
    "$base/desktop.ext2" "$JDK21" "$profile" --base-sha256 "$base_sha256"
cp "$base/boot.gz" "$profile/boot.gz"
sh laboratorio/preparar-java-desktop-ui.sh "$dist"
python3 laboratorio/preparar-java-desktop.py "$dist" "$V86" "$work/vmlinuz" "$profile"
printf 'JAR de prueba: %s\n' "$profile/swt-probe.jar"
python3 laboratorio/servir.py --java-desktop-only "$dist"
```

Abre `http://127.0.0.1:8765/java-desktop/` en Chromium, en el mismo equipo
que sirve la distribución. En **JAR local**, selecciona el `swt-probe.jar`
que se imprimió y pulsa **Abrir JAR**. No abras ni ejecutes el JAR en
el sistema anfitrión. El preparador solo compila el fixture, usando el JAR
oficial como dependencia, y comprueba la copia del disco; no ejecuta SWT.

`profile` y `dist` deben ser rutas nuevas. Calcula aproximadamente 1.5 GiB libres mientras están las tres copias del disco. La salida de preparación
contiene solo `desktop.ext2` y `swt-probe.jar`; si falla SHA, compilación
o lectura de la copia, no publica nada. Es una **copia local privada**.
Se comprueban el ZIP oficial, el JAR de Eclipse, el fixture compilado y
bytes de GTK3/GDK/esquemas después de escrituras al ext2. El perfil no
se anuncia como capacidad de un cargador normal. Se activa únicamente
con el fixture exacto después de validarlo, no por extensión o nombre.
No subas ni publiques el runtime, el disco, el ZIP ni binarios de Eclipse.

```sh
CHROME=/ruta/chromium node "$proof/verify.cjs" http://127.0.0.1:8765 "$profile/swt-probe.jar"
```

La prueba Python no arranca una VM; prueba el límite de preparación,
incluido rechazo de archivos con SHA incorrecto bajo Python `-O`.
El resultado Chromium descrito abajo es el de la receta manual anterior,
no una ejecución nueva de este preparador.

Chromium emula 425 × 825 con pantalla táctil. El ensayo comprueba el
hash exacto, JNI GTK3 mapeado (no GTK2), invitado sin NIC, CD de solo
lectura y UID/capacidades. Toca el campo nativo y envía `apkc42` con
el control normal. Escribir no abre el diálogo; Enter dispara
`SWT.DefaultSelection`, abre un `Shell` con `SWT.APPLICATION_MODAL`
y dibuja un testigo rojo. Un toque en Aceptar cierra el diálogo y
cambia el área principal de azul a verde. El arnés verifica tanto
eventos SWT como los píxeles dibujados, cierra el huésped y exige
cero errores de página, peticiones externas y WebSockets.

No demuestra soporte de SWT moderno, hardware móvil, accesibilidad,
WebKit, composición Unicode ni aplicaciones arbitrarias.

Resultado comprobado: (azul, rojo, verde) pasó de (18 900, 0, 0)
a (18 900, 10 240, 0) y luego a (0, 0, 18 900). El verificador
terminó con `APKC_REAL_SWT49_GTK3_I386_MODAL_ENTER_TOUCH_AND_CLOSE_OK`
y cerró el huésped antes de salir.
