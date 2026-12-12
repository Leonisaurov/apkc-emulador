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
