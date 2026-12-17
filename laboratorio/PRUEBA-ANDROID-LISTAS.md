# Regresión del reproductor Android: filas y diálogos

La prueba rápida del contrato compartido no necesita navegador ni APK:

```sh
node laboratorio/prueba-gestos-android.mjs
node laboratorio/prueba-texto-filas-android.mjs
```

Para probar la integración con Chromium, usar la misma revisión del runtime
y de `vendor/vista-previa.js` en el Emulador y Studio. Preparar un perfil limpio
con una APK de lista autorizada y al menos 14 APK sintéticas, con paquetes y
nombres distintos, instaladas en el almacén de cada anfitrión. No copiar APK
privadas al repositorio. Ejecutar el mismo recorrido en dos anfitriones:

1. Abrir la APK de lista y comprobar que las primeras filas muestran sus
   nombres propios aunque todos los TextView usen el mismo ID de recurso.
2. Mover la rueda sobre el lienzo; comprobar que aparecen nombres antes
   ocultos. Volver arriba y repetir mediante un arrastre táctil real (CDP
   `Input.dispatchTouchEvent`, no sucesos DOM fabricados).
3. Pulsar una fila recién visible. Comprobar el comando `--pulsar id/<lista>:N`
   con el índice absoluto, y el nombre/paquete de esa misma fila en el
   diálogo dibujado. Activar su botón desde el lienzo; verificar que el
   runtime recibe el comando `dialogo/vista-…`. No debe llegar ningún toque
   a la actividad del fondo mientras ese diálogo esté abierto.
4. Si la acción prepara una exportación, comparar paquete, tamaño y SHA‑256
   del recibo con los bytes locales de la APK seleccionada. No invocar
   reparto real; la prueba debe abortar toda petición fuera del servidor local.

Registrar por separado cualquier límite del runtime o de un anfitrión.
Pintar un botón no demuestra que se ejecutó su callback, y un callback no
demuestra por sí solo que se prepararon los bytes correctos.
