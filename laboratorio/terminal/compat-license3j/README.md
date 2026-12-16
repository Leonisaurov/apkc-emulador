# License3jRepl 3.1.5 en la terminal de APKC

Se probó el [JAR original de la publicación de Verhas](https://github.com/verhas/License3jRepl/releases/tag/3.1.5)
sin envolverlo ni reempaquetarlo: 809 991 bytes, 463 entradas, punto de
entrada `javax0.license3jrepl.App`, sin Class-Path y clase máxima Java 13.
El archivo incluye JLine. No se instalaron dependencias adicionales.

```sh
curl --fail --location --proto '=https' --max-time 45 \
  https://github.com/verhas/License3jRepl/releases/download/3.1.5/License3jrepl-3.1.5-jar-with-dependencies.jar \
  -o license.jar
CHROME=/ruta/chromium node probar.cjs http://127.0.0.1:8765 license.jar
```

Sirve la distribución indicando el perfil normal de [terminal](../README.md).
El arnés verifica el SHA-256
`cde9f637c75ef9fb5327b600388722860801b108c80646e6d2a24081a9f880ef`
antes de cargarlo. En Chromium táctil (425 × 825), Debian i386/OpenJDK17
y PTY real en v86, apareció `L3j>`. La entrada `help` mostró
`Available commands:` y `No license in memory`. Se pidió
`dumpLicense` sin ninguna licencia cargada (sin afirmar un valor
de salida propio de ese comando). `exit` cerró la consola con código 0;
el arnés verificó que no quedó VM.

No se generaron claves, no se firmaron licencias ni se invocó el shell.
Invitado sin NIC, medio óptico de solo lectura, UID 1000 sin capacidades;
sólo GET al servidor local de pruebas y sin WebSocket. No se probó
autocompletado ni portapapeles, y no se publica el JAR ni datos de salida.
