# ImageJ 1.37v en el selector V2 de 2 MiB

El [archivo histórico oficial de ImageJ](https://imagej.net/ij/download/jars/)
incluye [ij137v.jar](https://imagej.net/ij/download/jars/ij137v.jar).
La copia publicada por upstream pesa 1,092,176 bytes, tiene 300 entradas
ZIP y declara `Main-Class: ij.ImageJ`. El arnés fija el SHA-256
`6c34c98f6c5166b06f075633d063a551071c168c09581da5010e71723924f50f`.
El JAR no incluye firma de editor; el hash identifica los bytes obtenidos
por HTTPS de la fuente oficial, no se presenta como firma.

Usa una distribución local preparada con
[`--local-jar-v2`](../../LOCAL-JAR.md). Con el servidor real ya activo:

```sh
APKC_IMAGEJ_V2_URL=http://127.0.0.1:8765/java-desktop/ CHROME=/ruta/chromium \
  node probar-imagej-v2.cjs "$WORK" "" /ruta/ij137v.jar
```

El arnés sólo ejecuta la aplicación dentro del huésped sin NIC, confirma
CD de sólo lectura, UID sin capacidades y hash leído por el invitado;
sólo permite GET al origen local. Antes de iniciar la prueba positiva,
oculta el anuncio V2 en una respuesta de prueba, y exige que el selector
rechace el mismo archivo por encima de 1 MiB sin crear una máquina. No es
un ensayo con un segundo disco legado.

En `$WORK`, proporciona archivos de texto `cmd-0`, `cmd-1`… con los
pasos (pueden escribirse a medida que aparecen las capturas):

- `screen`: captura el estado actual.
- `click X Y`: clic en coordenadas de lienzo 640 × 480 y nueva captura.
- `close`: cierra la sesión y comprueba cierre y ausencia de peticiones
  no autorizadas, errores de página y WebSocket.

## Resultado

Base probada: `e3227c7d36fdafdbff7960495aa67bfb2296f29c`.
Chromium/v86 mostró «Version 1.37v» y abrió **Analyze → Set Measurements**.
En el lienzo verificado, menús en (368,44) y (409,180), y la casilla
**Perimeter** en (332,108). Un clic cambió su estado visible de vacío
a marcado. El recorte (327,102)–(338,114), de 11 × 12 píxeles RGBA,
pasó de SHA-256 `c9aed12c93fc367d82192796a680b7ff4f528fd55266b3227f0c899f097b5f26`
a `4328684ff9f12c7683ef5430995537a7d885da0dddae25f9c472099d335281bd`.
La prueba no guardó la configuración, no midió una imagen y no prueba
complementos, rendimiento o compatibilidad universal.

Para reproducir la secuencia que toma los fotogramas, usa un `$WORK`
nuevo:

```sh
printf 'screen\n' > "$WORK/cmd-0"
printf 'click 368 44\n' > "$WORK/cmd-1"
for i in 2 3 4 5; do printf 'screen\n' > "$WORK/cmd-$i"; done
printf 'click 409 180\n' > "$WORK/cmd-6"
for i in 7 8 9 10 11; do printf 'screen\n' > "$WORK/cmd-$i"; done
printf 'click 332 108\n' > "$WORK/cmd-12"
for i in 13 14 15 16 17; do printf 'screen\n' > "$WORK/cmd-$i"; done
printf 'close\n' > "$WORK/cmd-18"
```

Si el huésped tarda, espera a observar cada estado antes de escribir el
clic siguiente. Los refrescos pueden devolver un fotograma previo a
la acción. El arnés guarda capturas, pero no compara el recorte por sí
solo.
