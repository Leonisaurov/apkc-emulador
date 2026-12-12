# APKC Emulador: inspección inicial de Java SE

Primer paso aislado para el modo Java puro. No cambia el modo Android, el
laboratorio, APKC Web ni Studio. Usa solo la biblioteca estándar de Go.
Incluye un intérprete de consola experimental, sin UI Java.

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
un resultado parcial. El binario Wasm se verificó bajo Node, no como
interfaz integrada al navegador.

### Experimental browser image

`RunPreview` adds one exact `java.awt.image.BufferedImage(width, height, TYPE_INT_RGB)`
construction (1–128 pixels per side) and pixel `setRGB(int,int,int)` /
`getRGB(int,int)`. Alpha is discarded on writes; reads and the RGBA result are
opaque. The image starts black. Unsupported types, allocations, APIs and
out-of-bounds pixels fail the whole run without publishing text or image.
This is software rendering into the browser Canvas, not Swing/AWT windows,
Graphics2D, or JNI.

The same image can open one `createGraphics()` context. The only operations
are `setColor(new Color(int))`, `fillRect(int,int,int,int)` and `dispose()`.
An explicit opaque color is required before drawing (the high input byte is
ignored), and the context must be disposed before returning from main.
Rectangles clip to the image; non-positive dimensions draw nothing.
Arguments are limited to signed 16-bit values, with per-run limits on
colors and total pixels painted. Transforms, strokes, compositing/alpha,
text, windows and all other Graphics2D operations are outside the profile.
