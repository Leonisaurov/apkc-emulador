# Visor local de un servidor X11 real

Alternativa experimental para Linux. El servidor X11 existente ejecuta las
aplicaciones como siempre; el navegador solo muestra su pantalla y envía
clics y algunas teclas. Funciona con más de una ventana y no reimplementa
las operaciones de X11. No es una máquina Linux ni un servidor X11 dentro
del navegador. No ejecuta JAR/APK/EXE subidos, comandos ni aplicaciones:
el operador inicia por su cuenta los programas Linux en el display.

Use un **Xvfb aislado**, nunca el escritorio habitual. Requiere Python 3,
libX11, libXtst/XTEST, xauth e ImageMagick import (/usr/bin/import). Ejemplo
para comprobarlo en la misma computadora que ejecuta el navegador:

```sh
work=$(mktemp -d)
chmod 700 "$work"
export DISPLAY=:174 XAUTHORITY="$work/auth"
touch "$XAUTHORITY"; chmod 600 "$XAUTHORITY"
xauth add "$DISPLAY" MIT-MAGIC-COOKIE-1 "$(openssl rand -hex 16)"
Xvfb "$DISPLAY" -screen 0 800x600x24 -auth "$XAUTHORITY" -nolisten tcp &
xpid=$!
# Espere a que xdpyinfo -display "$DISPLAY" funcione e inicie solo los clientes elegidos.
xmessage -geometry 230x110+35+35 "Prueba X11" &
python3 laboratorio/x11-host/serve.py --display "$DISPLAY" --xauthority "$XAUTHORITY" --dedicated-display
# Abra en un navegador local solo la dirección que imprimió el visor.
# Al terminar con Ctrl+C, cierre los clientes y luego: kill "$xpid"
```

El visor usa un puerto efímero de 127.0.0.1 y una credencial aleatoria,
distinta de la cookie X11 e incluida solo en el fragmento de la dirección
privada (no se transmite como URL HTTP). No comparta esa dirección, ni haga
túneles o redirecciones. No hay endpoint para lanzar programas ni proxy
del protocolo X11. El navegador no recibe la cookie X11. No lo use como
servicio remoto o aislamiento de programas Linux no confiables. El
operador debe habilitar un gestor de ventanas separado si quiere sus
funciones de foco, arrastre y tamaño; el visor de momento solo reenvía el
clic izquierdo y teclas seleccionadas, sin edición de portapapeles ni audio.

Prueba con X.Org real (dummy, puerto X restringido a loopback por el
entorno de pruebas), dos clientes `xmessage` y `xev`, y Chrome. El
[arnés](probe-chrome.cjs) comprueba la respuesta de ambos clientes,
pantalla cambiante, autenticación y ausencia de tráfico externo.

La [sonda Swing de escritorio](probe-openjdk-chrome.cjs) usa un proceso
OpenJDK auténtico ya iniciado por el host, no la JVM de APKC. Desde Chrome
abre un JDialog con el ratón, escribe en un JTextField y confirma con
Enter; el propio programa registra la fila añadida en JTable. Otro
cliente xmessage sigue visible en el mismo display. Esta sonda requiere
su fixture gráfico dedicado, un JRE completo y el display de pruebas sin
gestor de ventanas (hace un ajuste explícito de foco para la prueba).
