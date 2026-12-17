# Aplicación externa: FractalGenerator

Este cliente Swing real y autónomo es de Robert Witkowski, no una
muestra compilada por APKC. [Proyecto MIT y JAR original del autor](https://github.com/witek1902/fractal-generator/tree/32d0eec7241f966ee34a9d882c9ff87e99090e6b).
Preparación de la prueba (descarga solo antes de arrancar el navegador):

```sh
curl -fL --proto '=https' --max-time 30 \
  https://raw.githubusercontent.com/witek1902/fractal-generator/32d0eec7241f966ee34a9d882c9ff87e99090e6b/FractalGenerator.jar \
  -o FractalGenerator.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 FractalGenerator.jar
```

El verificador exige SHA-256
`8136f4da83cfb300d176ec94c820be86c3552484a12aedd1273bbf2501695012`,
16 519 bytes, y el mismo hash anunciado por el invitado. El blob
Git original tiene SHA-1 `5ce11df0821d723d4390ff5741a1076841c34170`.
El JAR tiene 21 entradas, bytecode Java 8 (52), Main-Class de
Swing y no requiere Class-Path. No se distribuyen el JAR ni imágenes.

La prueba usa el modo JAR local del laboratorio, Debian i386/OpenJDK
17 dentro de Chromium móvil (425 × 825), sin red del invitado ni
escritura en el CD. Se esperó a ver el fractal de Mandelbrot, se
arrastró un rectángulo con entrada táctil real y el dibujo se
amplió al soltar: cambiaron 13 144 de 14 976 muestras interiores
(209 799 de 239 616 píxeles al contrastar manualmente ambos recortes).
La región RGB (0,10,20) pasó de 29 808 a 164 800 píxeles; fue un
cambio de contenido, no el borde del rectángulo. Los comandos
observados fueron P 270,170; M 345,230; R 470,325. El navegador
cerró la VM sin peticiones externas, WebSockets ni errores.
Marcador: `APKC_AUTHOR_FRACTAL_JAR_TOUCH_X11_REDRAW_OK`.

No se probaron los controles fuera del recorte X11 de 640 × 480,
la vista completa ni un móvil físico.

## Conservar la ampliación al cambiar de vista

Añade `--verify-resume` a la orden de ejecución. Tras ampliar por
arrastre, espera tres muestras iguales del dibujo ampliado. Abre la
consola, gira de 425 × 825 a 825 × 425, vuelve a la ventana y espera
otro cuadro aceptado por el puente. La muestra RGB debe coincidir con
la ampliación anterior y la VM debe ser la misma.

Esta prueba pasó en Chromium táctil con el JAR original:
13 144 de 14 976 muestras cambiaron tras el arrastre y la ampliación
se conservó al volver. El cierre normal liberó la VM y no hubo errores
de página ni solicitudes fuera del sitio de pruebas. No se probó
arrastrar en horizontal, un teléfono físico ni persistencia al
reiniciar.

## Diagnóstico optativo del foco nativo

En un **worktree descartable** aplica el parche de diagnóstico y recompila
un disco aparte, con la misma caché oficial fijada. No modifiques ni uses
para distribuir el disco con este parche; agrega un recibo a cada decisión
de foco, pero no cambia cómo se decide ni cómo se envía una tecla.

```sh
d=laboratorio/openjdk-desktop/debian-i386/keyboard-fixtures/fractal-generator
git apply "$d/focus-decision-diagnostic.patch"
python3 laboratorio/build-java-desktop-local.py "$DIST" --cache "$CACHE" --offline --serve
# En otra terminal, con el JAR original, no reempaquetado:
CHROME=/ruta/chromium node "$d/verify-focus-decision.cjs" http://127.0.0.1:8765 FractalGenerator.jar
```

El recibo distingue `already-owned` (X11 tenía un foco no vacío;
no identifica el dueño), `acquired` (el puente verificó el dueño esperado
tras solicitar foco) y `refused` (no confirmó que podía enviar la tecla;
no identifica por sí solo la razón). El arnés observa una flecha táctil en
vertical y otra en horizontal tras volver desde consola; en horizontal
requiere una captura nueva. Confirma una decisión por gesto, una sola VM y
cierre limpio, sin conexiones externas. No demuestra que la tecla cambie
el fractal: esta prueba observa el puente, no un efecto del juego o la app.

En la ejecución verificada del 16 de diciembre, ambas decisiones fueron
`already-owned`: una en vertical y otra en horizontal con una captura
nueva tras volver de consola. No hubo adquisición nueva en esta app. El
JAR exacto y ambos discos (normal y diagnóstico) quedaron intactos.

## Landscape gesture witness

With an **already running, loopback-only** Java desktop preview using the
pinned read-only profile, run
`node verify-landscape.cjs http://127.0.0.1:PORT /path/to/original.jar`.
This optional harness verifies the pinned author artifact before boot and
rejects browser requests outside the preview. It reports three separate
checkpoints: exact visible canvas hit testing, trusted touch events and
outbound UART command order, then a post-release refresh header observed
after its matching outbound request. An outbound UART command is not an
acknowledgment that the JAR handled it. Only later visual assertions can
claim a recognizable redraw or persistence after rotating back.

`node test-fractal-witness-browser.cjs` (from the Debian i386 lab directory)
checks the witness in tactile Chromium against the actual frontend panel
with a **stub UART**, including occlusion, cancellation and stale/before-
request refresh tags. It is not a desktop guest or application test.

A subsequent isolated v86 run mapped the original JAR, found a 66-color
portrait frame and preserved a recognizable landscape crop. All three hit
tests passed and Chromium delivered trusted canvas down/move/move/up with no
cancel, but no pointer command was observed on the actual outbound UART
method. No guest handling or zoom was proven. Artifact and backing disk
hashes remained unchanged. This does not identify which frontend guard
held input.

The diagnostic now also verifies that returning from Console produced a
new correlated PNG and a canvas paint before trying the drag. Retained
pixels alone are insufficient: a correlated panel intentionally gates input
pending a new paint. A Chromium stub checks stale headers, wrong request
IDs, old paints and matched paint order.

A second isolated v86 run with this diagnostic saw 66 frame colors,
a new tagged paint on returning from Console (request 13, picture 4),
and the trusted touch drag reached outbound UART as
`P 1 270 170`, `M 345 230`, `R 1 470 325`. The only additional tagged
PNG recorded (request 14, picture 5) was solicited **before** release;
it cannot attest a new capture after the release. No zoom or persistence
on returning to portrait was verified. The pinned JAR and backing disk
SHA-256 values were unchanged.

The witness now prints bounded post-release refresh requests plus the
guest's PNG tags, SAME, DONE, and TOO_LARGE receipts. Only a PNG for a
request sent after release advances the visual test; other receipts help
locate an incomplete capture without counting it as new pixels.

On a later isolated offline run, the 68-color app presented a correlated
post-Console paint for request 15 (picture 4), then the same trusted
touch drag reached outbound UART. The bounded post-release trace was
`[[16,5],"S3 17 0"]`: request 16's PNG was solicited earlier, and the
browser **did** send one new request 17 after release. The bridge did not
report PNG, SAME, DONE, or TOO_LARGE for 17 before the witness stopped.
This separates a missing fresh response from a missing request or an
explicit unchanged-frame response. It does not tell whether the guest
received request 17 or why it did not respond in time; no zoom or
persistence was verified. A synthetic Chromium control checks that
pending, unchanged, too large and new PNG remain distinguishable.

For a **single** subsequent landscape run, set
`APKC_FRACTAL_UART_DIAGNOSTIC=1` on the same verifier. This opt-in tap
requires the fixed v86 build's COM2 receive FIFO. It distinguishes an
outbound release or S3 request from all its bytes being consumed by guest
port reads; that is not proof that Java received or processed a command.
It also reports COM1 frame/receipt/failure kinds and wire line byte counts,
without payloads. An incomplete line's count is sampled in 1 KiB steps.
It sends no extra commands, does not change any freshness assertion, and
does not modify the guest disk or JAR. A missing diagnostic boundary is
not evidence against X11 or the application.
