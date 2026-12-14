# CharMap4, selección de caracteres en Chromium/X11

[Keith Fenske, Character Map](https://kwfenske.github.io/#java-programs)
publica este programa Swing. La prueba abre directamente el JAR
original de 31 405 bytes incluido en su ZIP, sin añadir clases,
archivos de nombres ni dependencias. SHA-256:
`df7ea9c0d9b53afc2d3c2474276011c744b7fa5c776adc1f65e745b5c59dff65`.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://kwfenske.github.io/character-map-java.zip -o charmap.zip
unzip -p charmap.zip CharMap4.jar > CharMap4.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 CharMap4.jar
```

Usa un disco 800×600 existente en modo de sólo lectura, sin arrancar
el JAR en el anfitrión. La vista emulada tiene 425×825 con puntero
táctil. No implica portapapeles compartido con el navegador ni con el
anfitrión.

## Resultado acotado

El huésped admitió el JAR exacto y X11 mapeó una ventana de
700×500 en (50,50), pero el rectángulo quedó en RGB 238,238,238
durante la observación. No se vio una cuadrícula utilizable ni
se intentó adivinar dónde seleccionaba una celda. El fuente del
propio ZIP crea la ventana antes del primer pintado y contiene un
recorrido de todo Unicode (U+0000 a U+10FFFF) con `Font.canDisplay`;
eso es sólo una pista, no una causa de la ventana gris comprobada.
La reproducción abre una sola VM, observa un máximo de 14 refrescos,
reporta el número de colores reales del rectángulo y se cierra.
El piloto usó una cola de refrescos y capturas temporales. El guion
reducido pasó `node --check`; no fue motivo para otro arranque.
No se incluye JAR, disco ni capturas.
