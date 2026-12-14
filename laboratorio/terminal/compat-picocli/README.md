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
