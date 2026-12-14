# Experimento: frecuencia de captura en el invitado X11

El arnés ejecuta el mismo ImageJ 1.36b original, disco local, Chromium, OpenJDK
y tres clics (cerrar aviso, abrir File, abrir New) en turnos consecutivos.
El modo `baseline` conserva el tráfico normal; `coalesced` reduce **sólo**
las órdenes de captura `S` a una por cada ocho segundos, en el arnés,
reteniendo a lo sumo una solicitud para después. No retrasa ni descarta otras
órdenes. El invitado, el producto y los binarios permanecen iguales.

```sh
node test-refresh-gate.cjs
CHROME=/ruta/al/chromium node medir-latencia-x11.cjs /ruta/privada /ruta/servir.py /ruta/privada/ij136b.jar coalesced
CHROME=/ruta/al/chromium node medir-latencia-x11.cjs /ruta/privada /ruta/servir.py /ruta/privada/ij136b.jar baseline
```

| Comprobación (clic al primer cuadro que la satisface) | Baseline | Capturas agrupadas |
| --- | ---: | ---: |
| Cerrar aviso | 26.530 s | 6.880 s |
| Abrir File | 32.369 s | 8.632 s |
| Abrir New | 47.982 s | 16.210 s |
| Solicitudes de captura `S` enviadas al monitor | 62 | 10 |
| Órdenes de clic `C` enviadas | 3 | 3 |

Ambas ejecuciones terminaron con código cero y cierre de sesión. La variante
agrupada recibió 35 solicitudes de captura del navegador, conservó 10 y
reenvió los tres clics una sola vez, de inmediato. La prueba unitaria comprueba
una ráfaga de 100 solicitudes y que no queda temporizador al cerrar.

El registro separa solicitud y envío del navegador, número de cuadros
descodificados y tiempo hasta la señal visual de ImageJ. No contiene marcas
de tiempo internas de Robot/X11 ni demuestra si la cola explica toda la
demora. En el invitado, el bucle procesa las órdenes en serie y genera un PNG
antes de leer la próxima, por lo que una captura repetida compite con la
entrada. La diferencia controlada respalda ese mecanismo como contribuyente,
no el intervalo de ocho segundos como recomendación de producto. No se
modificó el producto ni se usaron dos máquinas en paralelo.

## Política del frontend comprobada

El panel de escritorio conserva una captura pendiente y una solicitud de
seguimiento como máximo antes de que llegue un cuadro válido. Un temporizador
de recuperación de 12 s permite enviar el seguimiento si no llega un cuadro,
sin convertir ese plazo en el ritmo normal de refresco. El protocolo antiguo
no distingue aquí los cuadros de acción de los de captura: un cuadro válido
se toma como señal de progreso, no como recibo individual de una orden. Los
mandos de teclado, puntero y arrastre se transmiten por su ruta original.
Cerrar la sesión cancela el temporizador y las capturas pendientes.

En una nueva pasada real de las mismas tres acciones, con el producto
modificado y el arnés **sin limitador**, se enviaron 20 capturas `S` (control
anterior: 62), con tres clics idénticos y un solo envío de cada uno. Cerrar
aviso tomó 10.428 s, abrir File 15.423 s y abrir New 27.041 s. Chromium y el
huésped cerraron correctamente. Se conservan las condiciones de admisión
local e invitado sin NIC. Estos tiempos siguen siendo altos y no son una
garantía de rendimiento ni un nuevo ensayo de inversión completa.

## Regresión Rune con el frontend nuevo

En Chromium, OpenJDK 17 del invitado, Rune 1.0.5 original, mismo disco y sin
cambiar el arnés, la sesión llegó a una segunda pestaña, envió un único
`T apkcproof`, comprobó la primera pestaña vacía y volvió a encontrar el
mismo texto en la segunda, sin reenvío. Cerró limpiamente.

| Acción de Rune | Control histórico | Con capturas agrupadas |
| --- | ---: | ---: |
| Escribir en la segunda pestaña | 48.520 s | 20.323 s |
| Volver a la primera, vacía | 52.478 s | 19.533 s |
| Volver a la segunda con el texto | 62.902 s | 23.032 s |

La segunda pestaña se abrió en 13.686 s. Los PNG de la segunda pestaña tras
escribir y tras regresar fueron idénticos byte por byte. Esto no demuestra
que ambos intervalos de ejecución sean estadísticamente repetibles.

## Siguiente experimento de captura: compresión PNG sin pérdida

`MeasureLosslessCapture.java` sólo lee capturas que ya existen. No ejecuta
aplicaciones externas, no utiliza una VM y no modifica el puente. En
OpenJDK 21 anfitrión, con cuatro muestras de Rune/ImageJ y siete
codificaciones por combinación, todos los píxeles decodificados coincidieron
exactamente. El parámetro 0.75 tomó entre 3.86 y 4.47 ms de CPU mediana, frente
a 5.27–7.06 ms de la configuración sin parámetro, pero transmitió entre 1.69
y 1.87 veces más bytes que el PNG anterior. El parámetro 1 generó 922614 bytes,
fuera del límite de 140000. No se recomienda cambiar el nivel con esos
resultados: falta medir el equilibrio de CPU y tránsito en el invitado i386
interpretado, y más bytes pueden aumentar la demora.

```sh
java -Djava.awt.headless=true MeasureLosslessCapture.java /ruta/a/capturas/*.png
```

Un siguiente candidato es reconocer cuadros con los mismos píxeles antes de
comprimir y enviar un comprobante breve, conservando el PNG íntegro para
cualquier cambio. Requeriría un contrato explícito para distinguir ese
comprobante de un cuadro perdido y medición real de repetición.

## Primer dibujo con recibos S3

Un sondeo automático de arranque observa si hay ventana; no reserva otra
captura detrás de una orden ya enviada o de un PNG aún por descodificar.
Cuando llega el primer cuadro, el panel conserva hasta dos muestras de
calentamiento por si la aplicación sigue dibujando. La segunda espera el
recibo exacto y la descodificación de la primera y deja 1,9 s para la
entrada. Un clic o un refresco explícito cancela cualquier calentamiento
pendiente; no puede adelantar una captura que ya está en el invitado. Los
puentes sin S3 mantienen el comportamiento anterior.

El modelo reproducible comprueba la espera con una demora artificial de
60 s, recibos desfasados, recuperación tras un PNG inválido, expiración de
sondeos al dibujar la primera imagen y conservación del refresco explícito.
No mide el rendimiento en navegador ni presupone un tiempo máximo de
respuesta en el invitado.

En dos ejecuciones de la misma prueba WideEdge, con OpenJDK dentro de
Chromium/v86 (viewport táctil 425 × 825, escritorio 1024 × 768), el toque
se inyectó al detectar el píxel azul de la aplicación. Antes del cambio,
la captura automática S3 #6 ya estaba en curso: el acuse C2 tardó
27,535 ms. Con el cambio S3 #5 ya había terminado y #6 no se había enviado;
el acuse tardó 7,066 ms y el píxel cambió al verde previsto. Es el tiempo
del toque al acuse, no el arranque total, y no es una garantía para otras
aplicaciones ni para teléfonos físicos.
