# Picocli AutoComplete: argumentos CLI, no solo entrada de terminal

Este es el ejecutable Java original de [Picocli 4.7.7](https://picocli.info/man/picocli.AutoComplete.html),
distribuido como [info.picocli:picocli:4.7.7](https://central.sonatype.com/artifact/info.picocli/picocli/4.7.7).
No se incluye en APKC. El archivo tiene 417640 bytes y 234 entradas,
el SHA-1 de Central es `82bcae3dc45ddeb08b4954e2f596772a42219715`, y el
manifest declara `picocli.AutoComplete` y `Multi-Release: true`, sin Class-Path.

Con OpenJDK instalado, después de obtener ese artefacto exacto de Maven Central:

```sh
node laboratorio/terminal/compat-picocli/check.cjs /ruta/picocli-4.7.7.jar
```

Oráculo del anfitrión (no prueba del navegador): sin argumentos, el programa
informa en stderr que falta `<commandLineFQCN>`; con `--help` imprime usage
por stdout; un argumento literal `--help extra` no equivale a `--help`.
Los tres finalizan con código 0, por lo que solo comprobar el código
de salida daría un falso positivo. El arnés fija el hash antes de ejecutar,
usa directorio temporal y no genera ni ejecuta scripts.

## Invitado local con argumentos

Prepara una imagen del perfil de terminal con argumentos y arranca el
servidor de loopback. Con Chromium y Playwright, usa el mismo JAR:

```sh
node laboratorio/terminal/compat-picocli/browser.cjs http://127.0.0.1:8765 /ruta/picocli-4.7.7.jar help
```

Las opciones de prueba son `help`, `empty` y `literal`. El arnés comprueba
la salida real del PTY, el código y los marcadores de credenciales reducidas,
CD de solo lectura y NIC ausente. Ninguno ejecuta un script de completado.

## Comparación de arranque dentro del mismo invitado

Compila el pequeño fixture `CliModeBench.java` (Java 17), con un manifiesto
que declare `Main-Class: CliModeBench` y `Class-Path: picocli.jar`. Conserva
la copia del JAR oficial como `picocli.jar` y ejecuta:

```sh
bash laboratorio/terminal/compat-picocli/build-fixture.sh bench /ruta/bench.jar
node laboratorio/terminal/compat-picocli/browser.cjs http://127.0.0.1:8765 /ruta/bench.jar bench /ruta/picocli.jar
```

Son seis procesos de Java nuevos dentro de la misma VM i386, tres
en modo interpretado y tres con C1, en orden alternado por pares. El
fixture exige salida idéntica byte por byte al pedir la ayuda de Picocli.
El tiempo incluye arrancar el proceso hijo: no es una medida general
de la velocidad de Java, ni de aplicaciones gráficas.

Corrida de laboratorio: modo interpretado 25 541 / 14 740 / 14 384 ms;
C1 40 842 / 27 577 / 25 416 ms. Para esta CLI breve no se recomienda
cambiar el modo por defecto a partir de esta corrida.
