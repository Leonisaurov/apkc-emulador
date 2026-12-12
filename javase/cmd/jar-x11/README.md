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
There is no JVM socket access, Swing event support, browser transport,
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
