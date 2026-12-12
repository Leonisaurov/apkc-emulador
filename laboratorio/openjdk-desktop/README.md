# Prueba de escritorio con el OpenJDK real

El laboratorio de navegador `javase` es un intérprete experimental; admite
solo un perfil pequeño de Swing. En cambio, esta prueba no interpreta ni
mapea los widgets: inicia un JAR de escritorio normal en el módulo
`java.desktop` del JDK anfitrión. Los botones y los píxeles los produce
OpenJDK bajo X11. No cambia el emulador Android.

En Linux, instala un **JDK de escritorio** (17 o posterior; el paquete
`headless` no trae el backend X11), `xvfb` y `xauth`. Si hay varios JDK, fija
`JAVA_HOME` al JDK de escritorio. Desde la raíz:

```sh
sh laboratorio/openjdk-desktop/probar-openjdk.sh
```

El programa usa Nimbus, un JFrame principal, pestañas, BorderLayout, JTable
y un JDialog modal. Robot abre el diálogo mediante el puntero, escribe
`swing42` con el teclado, pulsa Enter y comprueba que se guarda exactamente
una fila, cambia la etiqueta y se cierra el diálogo. Finalmente hace clic
en la segunda pestaña y comprueba su tamaño. El éxito termina con:

```text
OPENJDK_SWING_READY sun.awt.X11.XToolkit
OPENJDK_SWING_RECORD 1 swing42
OPENJDK_DESKTOP_JAVA_SWING_X11_INPUT_LAYOUT_OK
```

Validado con OpenJDK 21.0.13.1 de Debian y Xvfb 21.1.16. Si el ejecutor ya
tiene un X11 desechable y autenticado, se puede fijar
`APKC_ISOLATED_X11=1` con su `DISPLAY` y `XAUTHORITY`. No uses una sesión
gráfica personal: Robot mueve el puntero y escribe teclas.

## Cómo reutilizarlo para el navegador

Para Swing general, reutilizar un `java.desktop` completo dentro de un
invitado Linux sería distinto del visor Java actual: JVM, bibliotecas AWT,
fuentes y servidor gráfico deben arrancar en el invitado. La pantalla y el
teclado del navegador se conectan al invitado; no se reimplementa cada widget.
Esta prueba prepara un JAR repetible para validar esa ruta y no requiere
Android, APKC Web ni un cargador JNI de Android.

Una vista que transmite la pantalla de un **JDK en el anfitrión** es otra
opción, pero no es ejecución Java dentro del navegador. Un servidor
gráfico aislado tampoco aísla el sistema de archivos ni la red del proceso
Java. Por eso este script solo compila y ejecuta la prueba conocida de este
repositorio; no expone un endpoint ni ejecuta archivos que alguien suba.
Para JAR de terceros, mantener deshabilitado el acceso anfitrión a archivos
y red por defecto, y probar los límites del entorno aislado antes de
integrarlo en el cargador de archivos de la aplicación.
