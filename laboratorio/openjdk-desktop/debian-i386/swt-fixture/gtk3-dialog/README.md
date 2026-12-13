# Diálogo SWT nativo sobre GTK3

Ensayo local con el perfil de laboratorio de SWT 4.9 (build 4919) y
GTK3 i386. Reutiliza sus JAR y disco fijados; no modifica la selección
normal de JAR ni admite otros ejecutables. Véase
[SWT](../README.md) y [GTK3](../gtk3-preflight/README.md).

Compila este `SwtProbe.java` con el mismo `swt-runtime.jar` de Eclipse
(SHA-256 `f1bc65241dbb0291d2e5da108943963e88d1e0765703573a5db5e7e368e1dfae`),
sin ejecutar SWT en el anfitrión:

```sh
mkdir classes
javac -source 8 -target 8 -Xlint:-options -proc:none \
  -classpath swt-runtime.jar -d classes SwtProbe.java
jar --create --file swt-probe.jar --main-class SwtProbe \
  --date=2020-01-01T00:00:00Z -C classes .
```

Con JDK 21.0.13.1 el SHA-256 del fixture es
`4a442d0f0643c7f41146623aa535b74c3e049ed3b18ea27eb2044205fe258f5e`.
Cambia solo el hash del fixture SWT en la copia privada de `/init` del
disco de laboratorio GTK3, conservando clases, perfil, aislamiento,
telemetría del fixture, ejecutable original y validación por hash.
Sirve ese disco con los recursos del visor actuales y el servidor
normal en 127.0.0.1. No publiques el disco, JAR, capturas ni runtime.

```sh
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 swt-probe.jar
```

Chromium emula 425 × 825 con pantalla táctil. El ensayo comprueba el
hash exacto, JNI GTK3 mapeado (no GTK2), invitado sin NIC, CD de solo
lectura y UID/capacidades. Toca el campo nativo y envía `apkc42` con
el control normal. Escribir no abre el diálogo; Enter dispara
`SWT.DefaultSelection`, abre un `Shell` con `SWT.APPLICATION_MODAL`
y dibuja un testigo rojo. Un toque en Aceptar cierra el diálogo y
cambia el área principal de azul a verde. El arnés verifica tanto
eventos SWT como los píxeles dibujados, cierra el huésped y exige
cero errores de página, peticiones externas y WebSockets.

No demuestra soporte de SWT moderno, hardware móvil, accesibilidad,
WebKit, composición Unicode ni aplicaciones arbitrarias.

Resultado comprobado: (azul, rojo, verde) pasó de (18 900, 0, 0)
a (18 900, 10 240, 0) y luego a (0, 0, 18 900). El verificador
terminó con `APKC_REAL_SWT49_GTK3_I386_MODAL_ENTER_TOUCH_AND_CLOSE_OK`
y cerró el huésped antes de salir.
