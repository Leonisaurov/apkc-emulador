# Generar un GIF de Palenque en X11 amplio

Se usa el [JAR original de PalenqueAniGifMaker](https://github.com/akusius/palenque-anigifmaker/releases/tag/201510071713)
sin añadirle clases ni cambiar su punto de entrada. SHA-256
`9f12ee258faba76efe54ce1ca0247d3c4ec91e28084f85375c1f8528502ad48a`.
Este es un ensayo independiente del perfil habitual de producción.

Parte de una copia descartable del disco de [800 × 600](../tall-x11/README.md).
Compila el testigo y prepara el `/init` de esa copia; deja intacto el
disco general y no ejecutes el JAR de Palenque en el anfitrión:

```sh
bash build-witness.sh /ruta/nueva/witness.jar
python3 prepare-init.py ../../guest-init-local-jar.sh /ruta/nueva/init
```

Instala dicho `/init` ejecutable en la copia del invitado.
Instala `witness.jar` y `state.json` de solo lectura como
`/opt/apkc-gif-witness.jar` y `/opt/apkc-palenque-authored-state.pqg`.
El último solo contiene parámetros de animación; no es un GIF.
Conserva la
configuración X11 amplia y actualiza `x11-tall-profile.sha256` para
la nueva copia. El `/init` de ensayo crea un tmpfs de 16 MiB privado
del UID invitado. Solo con el JAR exacto copia los parámetros al
directorio recién creado y arma el testigo. Éste debe constatar
explícitamente que no existe el destino antes del clic.

```sh
curl -fL --proto '=https' --max-time 30 \
  https://github.com/akusius/palenque-anigifmaker/releases/download/201510071713/PalenqueAniGifMaker.jar \
  -o PalenqueAniGifMaker.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 PalenqueAniGifMaker.jar
```

El arnés usa el campo de destino y el botón Generate que quedaban
fuera de la altura anterior. Se carga una muestra configurada a
128 × 128, pasos 0 a 1 y 2 cuadros/s mediante la restauración
documentada de estado de Palenque. Solo se crea `movie.gif` en el tmpfs invitado.
El testigo independiente, con el mismo UID no privilegiado, abre
ese destino fijo en lectura (sin seguir enlaces) y comprueba límites,
GIF89a y finalización. Usa ImageIO para decodificar cada fotograma
sin escribir ni devolver los bytes al anfitrión. Exige que no todos
los fotogramas sean iguales. Solo tamaño, dimensiones y recuento
van al registro. No se deja un GIF descargable ni se publica un disco,
JAR, imagen o salida de la aplicación. La VM no tiene red.

Comprobado en Chromium táctil emulado, 425 × 825, con el X11 del
invitado a 800 × 600. El destino no existía al arrancar. Se escribió
`movie.gif` y se tocó Generate en (548, 575), debajo del límite
anterior. ImageIO abrió 13 fotogramas de 128 × 128 de un GIF válido
de 137 371 bytes y detectó cambios entre ellos. El navegador cerró
la VM sin errores, solicitudes externas ni WebSockets. Esto no
prueba exportación al dispositivo, Preview ni un teléfono físico.

La primera corrida, editando todos los campos por UART, se agotó
antes de recibir el testigo (los parámetros y el botón habilitado
sí quedaron visibles). La corrida verificada preconfiguró únicamente
los valores de ensayo; la creación del GIF se ejecutó de cero.
