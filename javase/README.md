# APKC Emulador: Java SE experimental

Esta modalidad ejecuta JARs Java 8 sin Android en la [vista de navegador
del laboratorio](../laboratorio/README.md#consola-java-vista-previa) o
en una [ventana X11 nativa](cmd/jar-x11/README.md). Ambas son opciones
independientes. El modo Android, APKC Web y Studio no se modifican.

`InspectJar` valida la entrada declarada; no ejecuta el programa.
`RunConsole`, `RunPreview` y `StartSwing` ejecutan perfiles acotados,
no todas las API de una JVM de escritorio. Usa la biblioteca estándar de Go.

```sh
cd javase
go test ./...
go run -buildvcs=false ./cmd/jar-inspect ejemplo.jar
GOOS=js GOARCH=wasm go test -exec "$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./...
```

La salida describe la clase declarada en el manifiesto, la versión y la
longitud de su método de entrada. Se puede reutilizar `InspectJar` desde
un adaptador en el laboratorio sin conceder al invitado archivos, red ni JNI.

Perfil experimental: Java 8 exacto (52.0), nombres de entrada ASCII y
`public static void main(String[])` concreto declarado directamente en la
clase indicada. El lector valida límites de archivo, entradas, manifiesto
y clase; detecta rutas ambiguas y duplicadas; rechaza JAR modulares,
multiversión o con un Class-Path externo. La suma descomprimida que se
declara no puede superar 16 MiB, y solo se leen e inspeccionan los bytes
limitados del manifiesto y de la clase seleccionada.

No verifica firmas digitales, tipos, instrucciones, dependencias, flujo
del programa ni todas las referencias de la clase. Aceptar un JAR
**no** equivale a afirmar que se puede ejecutar.


## Ejecutar el subconjunto de consola

```sh
go run -buildvcs=false ./cmd/jar-run ejemplo.jar
```

`RunConsole` interpreta directamente las instrucciones de la clase; no hay
APK, DEX, invocaciones Java externas ni acceso del invitado a archivos, red o
JNI. El comando solo abre el JAR solicitado. El perfil ejecuta un `main` sin
inicialización ni campos de usuario, herencia distinta de Object, interfaces
ni manejadores de excepciones. Admite enteros JVM de 32 bits (constantes,
locales, suma, resta, multiplicación e incremento), saltos y comparaciones,
constantes de texto ASCII, y un conjunto explícito de métodos simulados:
`StringBuilder` vacío, `append(int|String)`, `toString()` y
`System.out.println(int|String)`. Los argumentos existen pero todavía no se
pueden leer. No se verifica todo el classfile al estilo de una JVM completa.

Los límites incluyen 8 KiB de código, 128 locales y operandos por separado,
100 000 instrucciones y 64 KiB de texto. La salida queda retenida hasta el
retorno correcto; una operación, referencia o forma no admitida no devuelve
un resultado parcial. El mismo motor funciona en un Worker del navegador, sin enviar el JAR al servidor.

### Experimental browser image

`RunPreview` adds one exact `java.awt.image.BufferedImage(width, height, TYPE_INT_RGB)`
construction (1–128 pixels per side) and pixel `setRGB(int,int,int)` /
`getRGB(int,int)`. Alpha is discarded on writes; reads and the RGBA result are
opaque. The image starts black. Unsupported types, allocations, APIs and
out-of-bounds pixels fail the whole run without publishing text or image.
This image profile renders to Canvas in the browser or to a native X11
window through `jar-x11`. It does not load JNI.

The same image can open one `createGraphics()` context. The only operations
are `setColor(new Color(int))`, `fillRect(int,int,int,int)` and `dispose()`.
An explicit opaque color is required before drawing (the high input byte is
ignored), and the context must be disposed before returning from main.
Rectangles clip to the image; non-positive dimensions draw nothing.
Arguments are limited to signed 16-bit values, with per-run limits on
colors and total pixels painted. Transforms, strokes, compositing/alpha,
text, windows and all other Graphics2D operations are outside the profile.

### Vista previa Swing

El laboratorio acepta un perfil pequeño de Java 8: un `JFrame` con título y
un `JButton`, usando `add` y `pack` o un `setSize` acotado. El botón puede
registrar un único `ActionListener` con una referencia a un método estático
de la misma clase (`ActionEvent → void`) sin capturas. El navegador dibuja
controles accesibles en HTML, y el intérprete ejecuta el bytecode invitado
al recibir el clic. El texto puede leerse y cambiar desde el método. Si falla
el callback, no se publica su estado parcial. Se conserva la instancia
entre clics; cerrar o ejecutar otro JAR termina el Worker anterior.
El único acceso del Worker es a los archivos de arranque del mismo origen;
los JAR y sus resultados no salen del navegador.

No es el Swing completo ni corre librerías Java de escritorio reales en
Wasm: sin EDT invitado, otros widgets, diálogos, layouts, acceso a
propiedades del sistema, JNI o X11. Los métodos y constantes no cubiertos
se rechazan al ejecutarse. El aspecto visual es del navegador, no del
Look & Feel instalado en otra máquina.

Prueba de navegador real, desde la raíz del repositorio (JDK con `javac` y
`jar`, Playwright instalado y ruta a Chrome/Chromium en `CHROME`):

```sh
lab=$(mktemp -d)
javac --release 8 -d "$lab" laboratorio/fixtures/JavaPreviewSwing*.java
(cd "$lab" && jar cfe swing.jar JavaPreviewSwing JavaPreviewSwing.class)
(cd "$lab" && jar cfe reject.jar JavaPreviewSwingReject JavaPreviewSwingReject.class)
java -Djava.awt.headless=true -cp "$lab" JavaPreviewSwingReference
sh laboratorio/preparar-java.sh "$lab/dist"
node laboratorio/fixtures/prueba-java-swing-chrome.cjs \
  "$lab/dist" "$CHROME" "$lab/swing.jar" "$lab/reject.jar"
```

El oráculo OpenJDK imprime `Pulsa!`, `Pulsa!!` y `Pulsa!!!`, el mismo texto
que el navegador muestra en los tres clics. Para probar el mismo JAR en una
ventana de X.Org con ratón y teclado, consulta [la prueba X11](cmd/jar-x11/README.md#swing-en-una-ventana-x11-real).
El caso negativo prueba un
callback que primero cambia el texto y después intenta leer una propiedad
no soportada: la ventana se cierra sin mostrar el estado incompleto.
