# BeanShell 3.0.0 de consola

El [proyecto BeanShell](https://github.com/beanshell/beanshell#maven)
publica `io.github.beanshell:bsh:3.0.0` para Java 8 o superior. El JAR original
incluye GUI (su `Main-Class` es `bsh.Console`) y un intérprete de consola
(`bsh.Interpreter`). Esta prueba selecciona el segundo sin modificar el JAR
del autor: `app.jar` es un lanzador propio y `beanshell.jar` una biblioteca
hermana del `Class-Path`. No cambia la política de dependencias del invitado.

Descarga el [JAR de Maven Central](https://repo.maven.apache.org/maven2/io/github/beanshell/bsh/3.0.0/bsh-3.0.0.jar)
y, opcionalmente, su archivo de verificación publicado con sufijo `.sha1`. El
script exige SHA-256
`f6f9495bfc8ce9217d7e7c43cb669edc4d16e9837c9a1e0d9997d6aa8760f202`.
El JAR ocupa 749 243 bytes, tiene 339 entradas ZIP y no se incluye en Git.

Desde el árbol del código ejecuta:

```sh
p=laboratorio/terminal/compat-beanshell
"$p/check.sh" /ruta/bsh-3.0.0.jar /ruta/nueva/guest-input
CHROME=/ruta/chromium node "$p/probar.cjs" http://127.0.0.1:PUERTO /ruta/nueva/guest-input
```

El primer paso prueba admisión y ejercicio interactivo en el JVM anfitrión,
no en APKC. El segundo requiere una distribución del laboratorio con el
perfil de consola preparada y servida por loopback (ver
[terminal](../README.md)). Selecciona la aplicación y la biblioteca por
separado y verifica en Chromium táctil el diálogo con la PTY, el Unicode y
una salida normal. Con el parser de gráficos presente, ejecuta además el
mismo arnés con `APKC_BEANSHELL_SIXEL=1` para verificar un píxel rojo
emitido por BeanShell, vía la PTY real y el Canvas. No pide credenciales
ni abre servicios de red. Como
BeanShell puede ejecutar código Java, usa solo entradas de confianza.

Junie CLI no es candidato comparable: el [instalador oficial de
JetBrains](https://github.com/JetBrains/junie/blob/main/install.sh#L2486-L2512)
selecciona paquetes Linux amd64 o aarch64, no i386, y elige el lanzador de la
distribución en vez de un JAR portable para `java -jar`. El modo cloud de la
[CLI](https://junie.jetbrains.com/docs/junie-cli.html) también requiere
autenticación y llamadas a un proveedor de modelos. Como ejemplo,
[la publicación 4100.11](https://github.com/JetBrains/junie/releases/tag/4100.11)
ofrece ZIP separados de unos 129–130 MB para las dos arquitecturas Linux,
según [el índice oficial](https://github.com/JetBrains/junie/blob/main/update-info.jsonl#L1748-L1749).
No se instaló ni ejecutó
Junie para esta prueba.

## Resultado reproducido

Chromium de 425 × 825 en modo táctil, Debian i386/OpenJDK 17 dentro de
v86, con perfil PTY verificado de SHA-256
`67c694c11cf02128936fda10d460c7677441b5e9729729bd7f701070c1a1580a`.
Se seleccionaron el lanzador y el JAR oficial, se enviaron comandos con
el teclado de la página y se comprobaron los resultados del intérprete:
suma `28`, método definido en la sesión `56`, texto `México`,
SIXEL 2 × 2 con primer píxel rojo `[255,0,0,255]` y cierre con código
`0`. Se observó el sistema invitado sin NIC, medio de solo lectura y
UID sin privilegios. No hubo solicitudes fuera del servidor local de
solo lectura, errores de página ni conexiones WebSocket.
No demuestra compatibilidad universal con JAR, con protocolos gráficos
completos ni con un teléfono físico.
