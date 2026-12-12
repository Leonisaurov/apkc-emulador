# Laboratorio SWT 4.9 / GTK2 / i386

Base: `3e045fda9af0fcb0af619b3676ce7e1f1632f602`, invitado Debian Bookworm i386/OpenJDK 17 con GTK2 y Xvfb ya presentes. No es un perfil público ni un cambio al cargador normal.

1. Descarga la [distribución SWT 4.9 Linux 32-bit de Eclipse](https://archive.eclipse.org/eclipse/downloads/drops4/R-4.9-201809060745/) y verifica la suma SHA-512 del ZIP publicada por Eclipse:
   `dac3b7199e15e1ee49df39fd0744ccffddfa13bf23cc0e6d0058481fb106b07e493b9d97b4158dcaeb8fffa2691cdb7c8f3a9a72683600724c9a28f847ab12f6`.
   Extrae únicamente `swt.jar` como `swt-runtime.jar` (SHA-256 `f1bc65241dbb0291d2e5da108943963e88d1e0765703573a5db5e7e368e1dfae`; 2 151 711 bytes, 657 entradas). Contiene JNI ELF i386. No ejecutes SWT ni el fixture en el host.
2. Compila únicamente el fixture con el JDK; deshabilita procesadores de anotaciones:
   `javac -source 8 -target 8 -Xlint:-options -proc:none -classpath swt-runtime.jar -d classes SwtProbe.java`.
   Empaqueta solo sus clases, con `jar --create --file swt-probe.jar --main-class SwtProbe --date=2020-01-01T00:00:00Z -C classes .`. SHA-256 de referencia producido por el JDK 21.0.13.1: `9625a0c677ee300b07a495021ae6f7c679cceca974f27fe0eb7e79e62c449a28`. Si otro compilador produce un JAR distinto, actualiza el pin de la copia privada solo después de comprobar el contenido del fixture.
3. Duplica el `desktop.ext2` base. En la copia, instala el JAR de Eclipse como `/opt/apkc-swt-runtime.jar`, dueño root y modo 0644. Extrae `/init`, aplica `guest-only.patch` a esa copia de texto (chmod 0755), y reemplaza `/init` en la copia del disco. No edites el instalador normal. La rama privada solo empieza este JAR por hash y después de la validación normal. Conserva UID 1000, Xauthority, invitado sin NIC y medio óptico de solo lectura. SWT extrae los JNI al HOME temporal privado del invitado. No se incluye WebKit, GLX ni acceso externo.
4. Prepara los recursos sin red con las herramientas normales y usa un servidor HTTP enlazado solo a 127.0.0.1, con soporte Range. `SWT_DIR=$PWD CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 swt-probe.jar` exige una ventana GTK2, relleno azul y, tras enviar `apkc` del navegador y presionar Apply en la ventana X11, un relleno verde y el marcador de recepción exacta.
5. GTK3 es una prueba distinta: aprovisiona GTK3 i386 desde índice firmado de Bookworm (por ejemplo `libgtk-3-0` 3.24.38-2~deb12u3 y el paquete de datos equivalente), audita el cierre ELF y exige `SWT_LIB_Gtk:3.` para descartar fallback a GTK2. Una prueba de SWT antiguo no justifica anunciar aplicaciones SWT actuales. Para soporte mantenido evalúa primero una JVM/invitado de 64 bits antes de mantener un port SWT i386 sin soporte.

No publicar imágenes, JAR ni binarios de Eclipse desde este laboratorio.

## Resultado medido y siguiente prueba

Sobre Chromium/v86, OpenJDK 17 i686 y Xvfb: el selector validó el
SHA exacto del fixture; quedaron registrados el aislamiento, CD de solo
lectura, UID 1000, guardia de capacidades y X11 mapeado. La captura previa
muestra el campo de texto, Apply y un rectángulo RGBA azul puro en el
frame de 640×480. El proceso exacto cargó
`/usr/lib/i386-linux-gnu/libgtk-x11-2.0.so.0.2400.33` (GTK 2.24.33);
el fixture informó SWT build `4919`. Esto verifica arranque y render.

La secuencia probó foco en el campo, teclas `apkc` y clic en el botón
nativo según coordenadas geométricas (campo 70,51; Apply 70,81 sobre
la imagen invitada). El verificador agotó 45 segundos esperando el
marcador de recepción exacta. No se capturó un frame posterior: la
prueba esperaba ese marcador antes de medir verde. El puente tampoco
registra confirmación por cada comando `C` o `T`. Con esta evidencia
no se puede distinguir si faltó foco X11, si el texto llegó, si el
clic se ejecutó o si falló la observación. No se declara interacción
funcional ni compatibilidad general.

Siguiente prueba: guardar un frame después de cada paso aun si falta
el marcador; instrumentar en el fixture por separado eventos de
foco, cambios de texto y selección del botón (solo conteo y si coincide
con la cadena sintética). Comparar esos eventos con la emisión de
`C`/`T` del puente y comprobar el verde independientemente. No hay
que cambiar la admisión ni las rutas normales.

## Prueba diagnóstica separada

Usa el fixture instrumentado y su pin actual. Ejecuta
`SWT_DIR=$PWD CHROME=/ruta/chromium node input-diagnostic.cjs http://127.0.0.1:8765 swt-probe.jar`.
El navegador captura cinco PNG (antes, después del foco, después de
teclas, primer frame tras Apply, y frame revisado) sin esperar ningún
marcador del invitado para tomar cada captura. La inyección local y
acotada modifica solamente la respuesta al navegador de
`desktop-panel.js` para contar frames y registrar `C`/`T` entregados
a la API UART de v86. Eso prueba emisión, no recepción invitada.
En paralelo el fixture reporta foco, MouseDown, tecla prevista,
longitud/correspondencia del texto y selección. Las marcas no imprimen
contenido arbitrario y solo se usan con el JAR sintético fijado por hash.
La admisión normal y el frontend original no se modifican.

### Resultado diagnóstico: teclado confirmado

Con el JAR instrumentado (SHA256 del paso 2), Chromium entregó a v86
`C 70 51`, `T apkc` y `C 70 81`. El invitado registró cuatro teclas y
cuatro cambios de longitud consecutiva 1–4; el texto de longitud 4
coincidió exactamente. La captura final mostró `apkc` en el campo
nativo. Los frames 1–5 conservaron 18 900 píxeles azules, cero verdes.
No apareció evento de Apply. Los dos eventos MouseDown del campo
constan antes de las teclas, así que no se pueden atribuir al clic
posterior. Una captura inmediatamente posterior a las teclas todavía
mostró el campo vacío: contar frames sin ACK de comando no equivale
a saber dónde se ejecutó el clic.
