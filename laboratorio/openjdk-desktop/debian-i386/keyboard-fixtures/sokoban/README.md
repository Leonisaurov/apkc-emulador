# Sondeo de compatibilidad: Sokoban.Java

[Publicación oficial v1.0.0](https://github.com/Gimligili/Sokoban.Java/releases/tag/v1.0.0):
94 026 bytes, SHA-256
`6df4cd8585c79e2276fa11baae3c884699692db12367a7657c6fc2887c2fd2aa`.
No se intentó ejecutar ese archivo: sus clases requieren Java 20 y su
manifiesto añade el directorio `./src/` a Class-Path, fuera del perfil
local ya existente. No se cambiaron esos límites.

Sólo para investigar, `build-source.sh` compila el código oficial del
commit `b2747abca7b2ae6e88739c4bb7c06f9bbd39dab7` a clase Java 17.
Omite únicamente las anotaciones de documentación Modelio ausentes,
sin reescribir lógica de juego. Arranca `main_game`, de las fuentes,
sin Class-Path. El resultado fue reproducible byte por byte con
OpenJDK anfitrión 21.0.13.1 y Python 3. El JAR recompilado mide 40 209 bytes.
Los activos del mismo checkout permanecen separados; no se publica ninguno.

```sh
git clone --branch v1.0.0 --depth 1 https://github.com/Gimligili/Sokoban.Java
bash build-source.sh Sokoban.Java /ruta/nueva/rebuild.jar
cp --sparse=always /ruta/original/guest-disk /ruta/nueva/guest.sokoban-test.img
python3 prepare-disposable-disk.py Sokoban.Java /ruta/nueva/guest.sokoban-test.img
```

El disco fuente debe ser el [X11 amplio](../tall-x11/README.md).
Actualiza el archivo `x11-tall-profile.sha256` con la copia de prueba.
El init del laboratorio sólo copia datos de recursos a la carpeta privada
del invitado cuando coincide el SHA exacto del JAR; no se abre acceso al
anfitrión. El navegador sólo permite GET de la distribución de loopback;
el invitado sigue sin NIC, el medio ISO de sólo lectura y el proceso
con UID 1000 sin capacidades.

```sh
CHROME=/ruta/chromium node verify-intake-exit.cjs http://127.0.0.1:8765 /ruta/nueva/rebuild.jar
```

Resultado del piloto real de Chromium/v86: activos preparados, hash
exacto, admisión, UID y servidor Xvfb confirmados; después
`APKC_LOCAL_JAR_EXITED 0`, sin `APKC_LOCAL_JAR_WINDOW_MAPPED`.
Se registró una advertencia GTK del locale, no una causa confirmada.
El registro privado de la aplicación no se sacó del invitado.
El guion abreviado codifica los marcadores registrados y pasó
`node --check`; no se relanzó la VM para ese guion. Ni siquiera se
demostró la ventana inicial, mucho menos jugar o empujar una caja.

Pista estática, no diagnóstico de la corrida: el
[`main_game.run()` original](https://github.com/Gimligili/Sokoban.Java/blob/b2747abca7b2ae6e88739c4bb7c06f9bbd39dab7/src/main_game.java)
captura `FontFormatException` y `IOException` e imprime la traza en
stderr sin propagar el error. El constructor carga `font/Lostar.ttf`
antes de mostrar la ventana, por lo que un fallo al cargar ese recurso
puede concluir sin ventana y devolver cero. El piloto no determina
si se produjo una de esas excepciones.
