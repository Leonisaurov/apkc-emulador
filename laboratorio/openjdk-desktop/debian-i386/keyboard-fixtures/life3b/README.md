# Life3b: una generación de Conway en Java AWT

Se usó el JAR original de [Keith Fenske](https://kwfenske.github.io/#java-programs),
6 148 bytes, cuatro entradas, Java class major 45 y sin Class-Path.
La propia aplicación trae un `main` que abre su interfaz Applet en un
Frame AWT, como programa de escritorio. No es el antiguo complemento Java
del navegador.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://kwfenske.github.io/life-game-java.zip -o life-game-java.zip
echo 'e6061c42e4a90fdd3086f4465d882fec7c0af922e494ef63b529248a80c33c6e  life-game-java.zip' | sha256sum -c
unzip -p life-game-java.zip life3b.jar > life3b.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 life3b.jar
```

Con el [perfil X11 amplio](../tall-x11/README.md) ya existente se vio
la cuadrícula en Chromium táctil (425 × 825) y OpenJDK 17 Debian i386
en v86. Tres toques armaron un *blinker* horizontal en el tablero vacío.
Tras tocar Update apareció su primera generación vertical: sobrevivió
la celda central, murieron ambos extremos horizontales y nacieron las
dos celdas verticales vecinas. El Canvas pasó de 2 658 píxeles cyan
a 886 cyan, 1 772 verdes y 1 772 azules en la cuadrícula.
Se comprobó también que una vecina que no cambiaba siguió vacía.

La presentación por el puente se demoró; durante el piloto se repitió
una pulsación de Update antes de que llegara el cuadro vertical. Lo
comprobado es el cuadro de la primera generación y no la latencia o
exactitud de una sola pulsación. El guion abreviado espera y verifica
los mismos colores y recuentos del piloto; pasó `node --check` sin
arrancar otra VM. No se probó el temporizador Run ni la carga de un
archivo externo.

No hubo cambios de perfil o admisión, tráfico externo del navegador
ni red en el invitado. Se cerró la VM. Este recibo no incluye JAR,
ZIP, capturas ni salida publicada.
