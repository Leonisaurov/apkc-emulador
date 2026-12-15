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
El ZIP de Eclipse se obtiene por separado; el preparador **no** lo
descarga ni acepta sustitutos por nombre. Reutiliza el
[invitado solo ventanas](../../../../JAVA-DESKTOP-READY.md) generado
desde este mismo checkout (`stage.py --offline --local-jar-loader --legacy-java-views`,
sin perfiles adicionales); conserva su SHA-256 al prepararlo.

Desde la raíz del repositorio, con rutas absolutas y sin espacios:

```sh
proof=laboratorio/openjdk-desktop/debian-i386/swt-fixture/gtk3-dialog
python3 "$proof/prepare-local.py" "$ECLIPSE_ZIP" "$GTK3_DEBS" \
    "$BASE/desktop.ext2" "$JDK21" "$PROFILE" --base-sha256 "$BASE_SHA256"
cp "$BASE/boot.gz" "$PROFILE/boot.gz"
sh laboratorio/preparar-java-desktop-ui.sh "$DIST"
python3 laboratorio/preparar-java-desktop.py "$DIST" "$V86" "$KERNEL" "$PROFILE"
python3 laboratorio/servir.py "$DIST" --java-desktop-only
```

`PROFILE` y `DIST` deben ser rutas nuevas. La salida de preparación
contiene solo `desktop.ext2` y `swt-probe.jar`; si falla SHA, compilación
o lectura de la copia, no publica nada. Es una **copia local privada**.
Se comprueban el ZIP oficial, el JAR de Eclipse, el fixture compilado y
bytes de GTK3/GDK/esquemas después de escrituras al ext2. El perfil no
se anuncia como capacidad de un cargador normal. Se activa únicamente
con el fixture exacto después de validarlo, no por extensión o nombre.
En el navegador abre `$PROFILE/swt-probe.jar` con **Abrir JAR**. No subas
ni publiques el runtime, el disco, el ZIP ni binarios de Eclipse.

```sh
python3 "$proof/test-prepare-local.py"
CHROME=/ruta/chromium node "$proof/verify.cjs" http://127.0.0.1:8765 "$PROFILE/swt-probe.jar"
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
