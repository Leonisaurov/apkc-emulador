# Experimento local: Swing con C1 dentro del invitado

El perfil Java habitual lanza aplicaciones con `-Xint`. Esta
prueba deja el disco íntegro e intenta sólo dentro del mismo
invitado arrancar un segundo proceso Java de laboratorio con
`-Xmixed -XX:TieredStopAtLevel=1`, sin shell ni órdenes de
entrada. El proceso sigue bajo el UID y restricciones heredadas,
sin red, con los mismos 96 MiB de heap y un procesador visible.
No modifica la política ni cambia el runtime de la aplicación
distribuida. La configuración es experimental.

La única dependencia es el JAR original e intacto de
[CharMap4 de Keith Fenske](https://kwfenske.github.io/#java-programs),
con identidad fija. El experimento reutiliza la calibración de EDT
y las insignias en el X11 de la prueba anterior. La segunda JVM
solo muestra una insignia si el servicio de compilación está
presente y los argumentos concretos están activos. Los dos JAR
se proveen por el selector normal, sin ampliar admisión.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://kwfenske.github.io/character-map-java.zip -o /ruta/charmap.zip
unzip -p /ruta/charmap.zip CharMap4.jar >/ruta/charmap.jar
bash build-fixture.sh /ruta/c1.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/c1.jar /ruta/charmap.jar
```

El guion consulta el rectángulo real de CharMap4 y la señal EDT
del mismo fotograma. Cuenta colores y muestra el tiempo transcurrido
desde que se observó por primera vez esa ventana junto con una
calibración positiva. No mide precisión de CPU ni la latencia
completa desde carga del navegador. Una ejecución no basta
para recomendar el modo C1 de forma general.

## Corrida real

Se abrió una VM Chromium/v86 sobre el disco inmutable, con
Debian i386/OpenJDK 17 y X11 de 800×600. Las seis primeras
muestras tenían 350 000 píxeles grises y un único color en el
rectángulo de CharMap4. La señal EDT fue 2 (fuente/pintado en
ejecución, sin latido reciente). En la séptima muestra pasó
a 58 colores, 30 295 píxeles grises y señal EDT 1 (latido
restablecido). El Canvas mostró el cuadro auténtico con rejilla,
campo de muestra y recuento de 5 918 caracteres y 6 253 glifos.
Se mantuvo hasta el final (77 507 ms desde primera muestra).

Pruebas anteriores con el JVM habitual en modo interpretado
habían mostrado solo gris en su ventana acotada. Las corridas
no fueron simultáneas ni un A/B emparejado; no permiten atribuir
un factor de velocidad fiable a C1 ni afirmar que otras apps
vayan a pintar igual. La prueba tampoco seleccionó glifos ni
tocó portapapeles. Usó los archivos HTML/JS del mismo checkout
para no confundir fallos de staging con fallos del invitado.
VM `CLOSED`, exit 0. JAR auxiliar y captura se mantienen fuera
del repositorio.
