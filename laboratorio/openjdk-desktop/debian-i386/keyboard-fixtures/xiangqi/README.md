# Xiangqi: tablero y reloj en Chromium/X11

[Juego original de andyjiang3](https://github.com/andyjiang3/chinese-chess/tree/459ae25ed7d30227bbf1326d9ea8cf1037eb2103).
El JAR oficial `hwx.jar` sin cambios mide 338 245 bytes, tiene 106
entradas, clases Java 8 y manifiesto sin Class-Path.
SHA-256 `3b6fddf9b3d179b64f97b2263e5c0fbe9c08eec408f35a87c942f03cc940c56e`.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://raw.githubusercontent.com/andyjiang3/chinese-chess/459ae25ed7d30227bbf1326d9ea8cf1037eb2103/hwx.jar \
  -o hwx.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 hwx.jar
```

En el [perfil X11 amplio](../tall-x11/README.md) habitual de 800 × 600,
el piloto real de Chromium táctil (425 × 825) y Debian i386/OpenJDK17
en v86 abrió la pantalla de configuración. Un toque a `Start New Game`
abrió el tablero. El tablero permaneció fijo mientras el recorte
visible del reloj rojo cambió de 09 a 08. El arnés distingue estas dos
regiones por recortes RGB.

La aplicación crea una ventana de 900 × 700: el borde derecho y la
parte inferior quedan fuera del perfil. Se tocaron un soldado y su
destino visible, pero no se observó que la pieza se moviera; no se
afirma que la partida completa sea jugable. No se cambió el JAR ni el
perfil, no se habilitó red, no hubo tráfico externo y la VM se cerró.
El guion abreviado codifica el tramo observado y pasó `node --check`;
no se relanzó una VM. No se incluye JAR ni capturas.

## Sonda separada de jugada

Añadir `--probe-move` al arnés imprime tres muestras RGB (antes,
selección y después). La sonda usa recortes de 60 × 60 para cubrir el
aro de selección. La salida del juego se guarda dentro del invitado,
no sale por el puerto serie; la sonda no interpreta la ausencia de un
registro de jugada como evidencia de fallo.
Busca el soldado rojo visible en (206,457) y toca (206,390), ambas
posiciones dentro del perfil amplio. Corresponden a (2,6)→(2,5),
el avance recto de una casilla del bando inicial según el código
`GameLogic/Pieces/Soldier.java` del mismo commit de upstream. La
selección se reconoce por el borde amarillo de `GUI/BoardPanel.java`;
la confirmación requeriría ver la pieza roja en destino, que desaparezca
del origen, idealmente con el cambio de turno corroborado por el reloj.
No se infiere de un clic y esta sonda no afirma validar el turno.

En el piloto no se observó el borde amarillo de selección ni el
traslado. Esta prueba no decide si la selección no llegó a Swing
o no produjo el repintado esperado. Tampoco atribuye el fallo al
recorte de la ventana: ambos puntos eran visibles. No se modificó
el programa ni se arrancó una segunda VM para confirmar el arnés,
que pasó únicamente la comprobación de sintaxis.
