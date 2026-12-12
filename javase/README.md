# APKC Emulador: inspección inicial de Java SE

Primer paso aislado para el modo Java puro. No cambia el modo Android, el
laboratorio, APKC Web ni Studio. Usa solo la biblioteca estándar de Go.
Todavía no hay intérprete ni UI Java.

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
**no** equivale a afirmar que se puede ejecutar. El siguiente paso es un
ejecutor aislado, no un puente que convierta el JAR en una APK.
