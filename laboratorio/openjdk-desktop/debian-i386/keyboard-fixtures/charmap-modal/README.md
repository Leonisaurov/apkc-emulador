# CharMap4: ventana, entrada y diálogo bajo C1

Estudio acotado, no cambia el modo normal de APKC. Usa el CharMap4.jar
original, de 31 405 bytes, publicado por
[Keith Fenske](https://kwfenske.github.io/#java-programs), SHA-256
`df7ea9c0d9b53afc2d3c2474276011c744b7fa5c776adc1f65e745b5c59dff65`.
El JAR del ensayo únicamente lanza su clase principal dentro del
huésped, con C1. No edita el JAR original, no instrumenta sus clases
ni toca el portapapeles, la red o el X11 del anfitrión.

Construcción y ensayo contra un sitio 1024 × 768 preparado y fijado,
servido localmente por `laboratorio/servir.py --java-desktop-only`:

```sh
mkdir -p /ruta/salida
./build-fixture.sh /ruta/salida/launcher.jar
# El artefacto original debe llamarse charmap.jar para su Class-Path.
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 \
  /ruta/salida/launcher.jar /ruta/original/charmap.jar /ruta/salida
```

Chromium táctil 425 × 825; OpenJDK 17 i386 invitado sin NIC, CD de
solo lectura, UID 1000 y capacidades comprobadas por el perfil.
El navegador permite únicamente GET al laboratorio local. Se espera
ver el valor 30, escribir un tamaño inválido, observar el diálogo de
error auténtico. El texto del diálogo confirma los límites y el valor
de recuperación propuesto por CharMap.

En el comparador interpretado, con el mismo disco, pantalla y sitio,
el JAR original se admitió y X11 mapeó su ventana. No mostró
controles en la observación acotada (dos cuadros uniformes antes del
límite de espera); no afirma que el intérprete nunca pueda pintarlos.
El comparador no produjo evidencia del diálogo.

Con C1 se observó la cuadrícula y el tamaño habitual 30. Un toque en
el campo y Ctrl+A, 0 y Enter hicieron aparecer un diálogo auténtico con
el aviso de tamaño inválido y el botón OK. El predicado final, recortado
para no confundir la cuadrícula con el texto, rechazó el cuadro anterior
y aceptó el cuadro real posterior. Se detuvo esa sesión tras capturar el
aviso: no se comprobó la pulsación de OK, el regreso a 30 ni el cierre
normal. No se hizo un segundo arranque para probar el nuevo recorte.

## Límite para un perfil general posterior

Este auxiliar no es un modo de producción. Si se ensaya uno, debe
estar ligado a un disco con digest fijado y a un marcador de versión,
desactivado inicialmente y aplicarse solo al JVM de la aplicación
gráfica, sin bits de argumentos arbitrarios. Mantener guardia de JAR,
usuario, límites de heap y aislamiento sin cambios. Dar un límite
explícito al code cache y medir el pico real del invitado por separado
cuando se pruebe ese perfil: `-Xmx96m` limita el heap, no la memoria
total. C1 añade compilación y code cache; este auxiliar también añade
un proceso Java que una implementación integrada no necesitaría. No
se midió RAM física ni se valida un teléfono o todos los JAR.

## JAR original, selector C1 preparado

`verify-direct.cjs` prueba la misma interacción con el JAR original
directamente: no carga el auxiliar ni bibliotecas adicionales. Usa la
distribución preparada con C1 descrita en `JAVA-DESKTOP-READY.md`,
y el digest del disco preparado. El checkbox debe estar sin marcar
antes de seleccionarlo para esta prueba.

```sh
mkdir -p /ruta/capturas
disk=/ruta/dist/java-desktop/guest-disk
pin=$(cat /ruta/dist/java-desktop/mixed-x11-c1-profile.sha256)
CHROME=/ruta/chromium node verify-direct.cjs http://127.0.0.1:8765 "$disk" "$pin" /ruta/charmap.jar /ruta/capturas
```

En Chromium táctil 425 × 825 y el invitado aislado, se vio el mensaje
del tamaño inválido y el botón OK en el mismo cuadro. Después del
toque, un cuadro todavía mostró el diálogo; otros dos ya no lo
mostraron, pero aún decían 0. El siguiente cuadro confirmó a la vez
tamaño 30 y ausencia del diálogo. Solo entonces se cerró normalmente
la sesión. El disco probado tiene SHA-256
`962893b57526e5d35693f020709812b40c77e19172cc6f84a9bacea38e9e79ed`.
No implica pruebas en un teléfono físico ni cambia la opción por defecto.
