# Piloto aislado C1: un proceso en consola y X11

Ensayo optativo. No agrega un control a la vista normal. `prepare.py` verifica el digest de un disco mixto ya fijado y los bytes de su `/init` estándar. Hace una copia independiente y cambia únicamente `/init`, el broker y el marcador root de modo 0444 para este ensayo. Comprueba los bytes y permisos finales y que la fuente no cambió.

El `/init` del ensayo requiere el token de arranque exacto `apkc.mixed-c1=1`, modo mixto y marca protegida; no admite combinarlo con argumentos de aplicación ni otros perfiles. Sin el token usa el broker mixto habitual. El broker vuelve a comprobar la marca. El código del navegador y v86 no se modifican: solo la pestaña de prueba envuelve el constructor real y añade el token tras comprobar el digest del disco. No cambia los parámetros de red o montajes ni expone un control al usuario.

## Reproducir

```sh
tool=laboratorio/openjdk-desktop/debian-i386/guest-tty
mkdir -p /ruta/ensayo/classes
CGO_ENABLED=0 GOOS=linux GOARCH=386 GO386=softfloat go build -trimpath -ldflags='-s -w' -o /ruta/ensayo/apkc-tty "$tool/main.go"
python3 "$tool/c1-probe/test-gate.py"
python3 "$tool/c1-probe/prepare.py" /ruta/base-dist DIGEST_BASE /ruta/ensayo/apkc-tty /ruta/ensayo/dist
javac -source 17 -target 17 -d /ruta/ensayo/classes "$tool/fixtures/BoundedC1.java" "$tool/c1-probe/GuestC1Witness.java"
jar --create --file /ruta/ensayo/witness.jar --main-class GuestC1Witness -C /ruta/ensayo/classes .
python3 laboratorio/servir.py /ruta/ensayo/dist --java-desktop-only
```

Usa una salida nueva en el mismo sistema de archivos que la base (se vinculan, sin escribirlos, los archivos pequeños de UI y de arranque). `--debugfs` permite indicar la ruta a esa herramienta ext2. Usa el puerto que imprimió el servidor:

```sh
disk=/ruta/ensayo/dist/java-desktop/guest-disk
pin=$(cat /ruta/ensayo/dist/java-desktop/mixed-c1-probe.sha256)
CHROME=/ruta/chromium node "$tool/c1-probe/verify.cjs" http://127.0.0.1:8765 "$disk" "$pin" /ruta/ensayo/witness.jar
```

## Evidencia

El 15 de diciembre el invitado Debian i386 real en Chromium táctil (425 × 825) comprobó los valores de HotSpot, PTY, UID 1000, NoNewPrivs, cero capacidades y CD de solo lectura. La entrada táctil «abrir» mostró Swing; al volver a consola, «cerrar» terminó con código 0, mismo PID 232 y una sola VM. Ninguna solicitud salió del laboratorio.

Disco base exacto `a1f39c67b9c7be5c786f9c1c8ea8901bdafee9a05e99cb9e02edf9c652ccc4cc`; copia probada `92620fe04db324a642afdd5928fa45481a8fa9ba3109e6a0b889270e2b321851`. Los metadatos de una construcción posterior pueden producir otro digest.

El arnés shell separado comprobó modo predeterminado, marca ausente/malformada/escribible, enlaces, FIFO, token inválido, duplicados y combinación de perfiles. No usó más VMs. No se midió el pico de memoria, no se valida hardware físico y no se habilita C1 por defecto.
