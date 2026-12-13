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
