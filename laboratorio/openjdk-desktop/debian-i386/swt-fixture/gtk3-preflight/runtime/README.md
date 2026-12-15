# SWT GTK3 i386 en el invitado de laboratorio

Base: fixture y puente instrumentado de ../../pointer-case (no sus
archivos de salida). La compilación del fixture SWT se enlaza sin
ejecutarlo en el host. Aplica fixture-only.patch a la fuente obtenida
según pointer-case y guest-only.patch a su init privado. El SHA256
esperado del JAR con el JDK 21.0.13.1 es
86fa055ed65cfeafde187a84a73d244a8e4aad01de6c4b8f28335d9196e489e7.
Conserva el puente privado que registra la posición realmente observada
por Robot, la validación normal y las comprobaciones de aislamiento.

En la copia del ext2 preparada con el puente y SWT:

    python3 overlay.py ../manifest.json /ruta/11-debs /ruta/overlay-nuevo /ruta/init-gtk3 > debug.cmd
    debugfs -w -f debug.cmd /ruta/copia-privada.ext2

El init externo debe ser ejecutable (0755). La prueba original usó
`glib-compile-schemas` 2.84.4.
`overlay.py` comprueba los once SHA y tamaños antes de extraer, prepara
los esquemas en un directorio temporal y solo publica el overlay si
está completo. Un fallo de verificación o compilación no deja un
overlay incompleto que tengas que borrar para reintentar. El primer
comando no altera ningún disco; el segundo debe apuntar siempre a una
copia privada. En la prueba sin arrancar puedes comprobar los paquetes,
los comandos y los bytes escritos sin tocar el original:

    python3 test-overlay.py /ruta/11-debs /ruta/desktop.ext2

Prueba los once paquetes oficiales exactos y corrompe temporalmente
el último en su propia copia para verificar que ni siquiera `python -O`
acepta el cambio. No inicia Java, no comprueba SWT y no usa el JAR de
Eclipse. Después de preparar el fixture real, sirve la UI solo en
loopback con `servir.py DIST --java-desktop-only`, con `guest-disk`
apuntando a la copia privada. En el selector abre `swt-probe.jar` usando
«Abrir JAR». Para comprobarlo automáticamente:

    SWT_DIR=/ruta/capturas CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/swt-probe.jar

Las posiciones proceden de ambos widgets GTK3 en X11; no se usan
coordenadas del tema GTK2. La prueba exige los ficheros mapeados de
libgtk-3, libgdk-3 y el JNI SWT pi3 en el proceso exacto, y rechaza GTK2.
Después comprueba eventos nativos de clic y texto, y píxeles exactos
en fotogramas frescos. Sus cambios de inspección al JS de navegador
solo se aplican en la respuesta de la prueba, nunca en la app.

## Resultado

Un ensayo Chromium/v86 (servidor loopback y front original)
comprobó SWT 4.9 build 4919 sobre Bookworm i686/OpenJDK 17. El proceso
exacto tenía mapeados libgtk-3.so.0.2406.32, libgdk-3.so.0.2406.32 y
libswt-pi3-gtk-4919.so, sin el soname GTK2. Continuaron pasando las
guardias de NIC, CD de solo lectura, UID/capacidades, SHA y admisión.

Click normal nativo Text (76,53), cuatro cambios consecutivos de longitud
1–4 hasta el texto exacto apkc, y click normal en Button (65,89) con
selección exacta. El frame inicial tenía 18 900 píxeles azules. Los
primeros dos frames tras Apply aún eran azules; frame nuevo #8 tras
una segunda solicitud mostró 18 900 verdes y cero azules. No demuestra
que los frames lleguen sin demora, ni GTK moderno para JAR arbitrarios.
Marcador: APKC_REAL_SWT49_GTK3_I386_X11_EXACT_KEYBOARD_CANVAS_OK.
