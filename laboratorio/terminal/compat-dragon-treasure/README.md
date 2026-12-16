# Dragon Treasure en el PTY de APKC

[Repositorio oficial de tonsih, commit 240026e](https://github.com/tonsih/d0019n-dragon_treasure/tree/240026ef23fdd01eb4e5b71f8ff68b04258db18d).
Se usó su archivo precompilado intacto: 49 643 bytes, 46 entradas,
clases Java 11 y `Main-Class: game.general.Main`, sin Class-Path.
SHA-256 `bf19ea6fa688166604362a6daae4e03f869c0087e1864f9dc73bce920d900318`.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://raw.githubusercontent.com/tonsih/d0019n-dragon_treasure/240026ef23fdd01eb4e5b71f8ff68b04258db18d/out/artifacts/d0019n_exuppg3_jar/d0019n-exuppg3.jar \
  -o dragon.jar
CHROME=/ruta/chromium node probar.cjs http://127.0.0.1:8765 dragon.jar ide
# Control negativo, en otra sesión después de cerrar la anterior:
CHROME=/ruta/chromium node probar.cjs http://127.0.0.1:8765 dragon.jar unix
```

Con el [perfil habitual de terminal](../README.md) en Chromium móvil
emulado a 425 × 825 y Debian i386/v86/OpenJDK17, el piloto en modo IDE
recibió los comandos por PTY: `1`, el nombre sintético `DotProbe`, dos
`o` para entrar y moverse al este, y `p` para recoger la llave en
el cuarto 2. Las vistas del terminal mostraron los dos números de
cuarto, el mensaje de llave recogida y que abre el cuarto 6.
Se pulsó `x`, se imprimieron las estadísticas del jugador y el
proceso salió con código 0. No se afirma haber terminado la aventura.

El modo Unix (`2`) en una sesión previa salió con código 1 porque la
app intenta ejecutar el programa externo `clear`, ausente del invitado
minimalista. No se instaló ni se sustituyó ese programa. No es evidencia
de que el terminal falle al interpretar ANSI. Ninguna VM tuvo NIC,
extensiones, solicitudes externas ni acceso de escritura al medio de
entrada. Ambas se cerraron. El guion reproduce las acciones observadas,
pero se condensó después de las corridas y sólo se volvió a comprobar
su sintaxis. No se publica JAR ni capturas.
