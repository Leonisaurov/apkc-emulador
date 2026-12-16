# IRM con OpenJDK, PTY y Chromium reales

El arnés Java abre la consola del sistema, emite tres secuencias de
terminal y espera un Enter por cada fase. La aplicación no puede pintar
la interfaz por otro canal: sus bytes atraviesan el PTY de Linux,
el puente del invitado y el lector de terminal de APKC.

```sh
build=$(mktemp -d)
javac --release 17 -proc:none -d "$build" TerminalInsertMode.java
jar --create --file "$build/irm.jar" --main-class TerminalInsertMode -C "$build" TerminalInsertMode.class
CHROME=/ruta/chromium node probar.cjs http://127.0.0.1:8765 "$build/irm.jar"
```

Sirve el [perfil habitual de terminal](../README.md). En Chromium móvil
emulado 425 × 825 y Debian i386/v86 con OpenJDK 17, la primera línea
pintó `abXYcdef` con IRM activo, `abXYZdef` tras desactivarlo y
`abXYef` tras reset del terminal. Los tres Enter táctiles atravesaron
la PTY y el programa salió con código 0; el arnés verificó que no quedó
VM. El control del modelo anfitrión anterior al arreglo mostró
`abXYef` ya en la primera fase.

Se constató el SHA-256 de la muestra en el invitado, sin NIC, con
medio óptico de solo lectura y UID 1000 sin capacidades. No hubo
solicitudes externas ni WebSocket. El JAR es de prueba, no un programa
externo; el recibo no incluye binario ni abre perfiles adicionales.
La prueba real no cubre todas las combinaciones de IRM, Unicode o
recursos gráficos.
