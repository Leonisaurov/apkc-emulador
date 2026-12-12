# Vista X11 nativa de Java SE

Con un servidor X autorizado escuchando en **IPv4 loopback** (no abra el
puerto X a la red), ejecute:

```sh
cd javase
go run ./cmd/jar-x11 -display 174 -xauthority /ruta/autoridad -duration 15s juego.jar
```

El número de ejemplo corresponde a `127.0.0.1:6174`. Este comando no
inicia ni modifica el servidor, no guarda la cookie y no permite un
host remoto. Requiere una entrada MIT-MAGIC-COOKIE-1 exacta para ese
display y una pantalla TrueColor BGRX de 24 bits. No use `xhost +` ni una
autoridad pública. Use un servidor de prueba aislado; el protocolo X11
habitual no aísla mutuamente a sus clientes autorizados.

It runs the same bounded Java software image as the browser preview,
creates a native X11 window, and uploads the pixels with X11 PutImage.
In image mode there is no JVM socket access, Swing event support, browser transport,
headful OpenJDK, or JNI in this command. The server frees the window
when the short-lived connection closes. A larger compatibility target
requires another backend, not broadening cookie or server exposure.

To test by reading the live server rather than its input, run a preview
JAR with known pixels, use `xwininfo -id 0x…` on its reported window and
`import -silent -window 0x… -depth 8 rgb:actual.rgb`; compare that file
against the reference OpenJDK pixels. Verify missing/wrong authority is
rejected, and that the window no longer exists after the process exits.
The unit tests also check malformed server setup and prevent mapping a
window after a server error during image upload.

## Swing en una ventana X11 real

```sh
go run ./cmd/jar-x11 -swing -display 174 -xauthority /ruta/autoridad Swing.jar
```

Emplea la misma sesión de Java acotada del laboratorio web. La ventana y
el botón se dibujan con solicitudes X11, y un clic dentro del botón o
Enter/Espacio en la ventana enfocada ejecuta el ActionListener Java.
El título y texto deben ser ASCII. Este backend usa la fuente X11
`6x13` e implementa un único JFrame con un JButton, no toda la
biblioteca Swing ni la capa JNI de OpenJDK. X11 se ejecuta aquí en el
host; la vista web todavía usa su propia superficie, sin transporte X11.

Prueba end-to-end (solo contra un display aislado con XTEST, nunca un
escritorio compartido; requiere Python, xwininfo, ImageMagick y javac/JAR):

```sh
cd javase
work=$(mktemp -d)
javac --release 8 -d "$work" ../laboratorio/fixtures/JavaPreviewSwing.java
jar cfe "$work/example.jar" JavaPreviewSwing -C "$work" JavaPreviewSwing.class
go build -o "$work/jar-x11" ./cmd/jar-x11
DISPLAY=127.0.0.1:174 XAUTHORITY=/ruta/autoridad \
  python3 cmd/jar-x11/probe_swing_x11.py "$work/jar-x11" "$work/example.jar"
```

La prueba hace clic dentro y fuera del botón, simula arrastrar fuera,
presiona Enter, compara los píxeles leídos del servidor y verifica que
la ventana se libere al salir.
