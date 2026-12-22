# Resolutor de variantes de pantalla (A6.2, conexión experimental opt-in)

La selección de recursos no es el tamaño del canvas. Este componente puro
recibe `smallestScreenWidthDp`, ancho y alto **disponibles**, orientación y SDK
del invitado como hechos explícitos. No deduce estas medidas del navegador ni
de la resolución física. Necesita SDK para resolver también versiones mínimas
implícitas de recursos.

Se contrastó la precedencia con
[AOSP Android 13, ResourceTypes.cpp (match/isBetterThan)](https://android.googlesource.com/platform/frameworks/base/+/refs/heads/android13-release/libs/androidfw/ResourceTypes.cpp#2533).
En el subconjunto sin otros calificadores, descarta primero las dimensiones
mínimas mayores que las solicitadas, orientación distinta y SDK superior.
De las compatibles, elige mayor `sw`, después menor suma de diferencias
`w+h` (equivale a mayor suma de los mínimos compatibles), después orientación
explícita y finalmente SDK compatible más alto. En un empate no decide por
orden de bloques. Una configuración truncada, un campo no modelado (incluye
locale, densidad, screenLayout, tamaño físico, UI mode, etc.) o una ambigüedad
devuelve error. La decisión es por entrada de recurso, no por bloque de tipo:
un bloque disperso no oculta la entrada base.

## Pruebas y restricciones

- Test Go con tabla ARSC escrita por el propio compilador: prioridad, dimensiones
  incompatibles, valores ausentes, versión y rechazo de calificadores ajenos.
- Fixture local creado por **aapt2** con AXML real y ARSC real, sin DEX ni APK
  de terceros. Cinco perfiles por seis tipos (layout, string, dimen, drawable,
  style y array), contenido elegido y fallback base. No se afirma haber
  ejecutado Android físico ni implementado render de estilos/arrays por perfil.
- La guarda original de medida sigue exactamente igual. El selector está disponible
  únicamente con el nuevo opt-in CLI descrito abajo; **no hay UI**.

## Auditoría de consumidores y conexión limitada

Los consumidores originales eran divergentes:

1. `rutaDeLayoutPorId/rutaDelLayout` y LayoutInflater (incluye filas,
   includes y diálogos) resuelven ID/ruta con el bloque base y fallback zip.
2. Valores de `tabla.valorDeId` son localizados mediante bloque, no entrada
   general, y `entradaDeIdLocalizada` no conoce medidas.
3. Estilos/herencia (`contextoVista.valoresDeEstilo`) y atributos de tema
   (incluida cancelación de diálogo) leen `entradaDeId`; arrays utilizan el
   lector localizado.
4. Drawables/mipmaps eligen densidad en `entradaDeIdPorDensidad`, sin garantizar
   la precedencia de locale o pantalla. XML de drawable y referencias anidadas
   también deben consumir la misma configuración.
5. `nombreDeId/idDeNombre` no deben confundir identidad nominal con el valor
   particular; los recursos sin variante base necesitan auditoría. Si un
   recurso no declara la variante base o tiene paquetes/overlays múltiples,
   la decisión debe conservar la identidad y no elegir una ruta por accidente.

El opt-in `--variantes-pantalla --pantalla-dp 960x600` resuelve una única
tabla efectiva de arranque, sin modificar bytes APK, claves ni pools de recursos.
Las entradas seleccionadas (incluidos payloads complejos, referencias y rutas)
se colocan en un bloque efectivo por tipo para los lectores existentes; las
configuraciones originales se conservan aparte por ID. La máquina, inflación,
preparador de actividades y repintado de sesión comparten esa tabla. Si la tabla
se sustituye inesperadamente, el repintado falla. No se acepta paquete múltiple,
bibliotecas de tabla, rutas res/ sin entrada ARSC, ninguna entrada sin selección
compatible ni ningún calificador no modelado. Esto conserva el contrato de
todos los lectores de la APK dentro del subconjunto; cualquier API de recurso
que el emulador no implemente sigue siendo una limitación de emulación.

El SDK de selección es **35**, el mismo `sdkDelModelo` que lee Build.VERSION
del invitado; no describe Android físico ni altera `nivelApi` (sigue null).
Locale explícito, densidad cualificada, perfil nativo, iconos locales y otras
configuraciones no se combinan. La guarda de la modalidad anterior, arranque
predeterminado, recarga y UI quedan intactos. El emulador sigue siendo
aproximado; no es un motor general de configuraciones Android.

El compilador Web por separado debe emitir todos los campos compuestos.
Su antiguo escritor perdía sw al combinar calificadores; las pruebas de
esta integración usan AAPT2 y D8 auténticos locales y no dependen de ese
escritor para construir la APK. No afirman paridad frente a un teléfono.


## Reproducción

En un APKC Web desechable materializado con este checkout de Emulator:

```sh
bash laboratorio/pages/crea-fixture-variantes-pantalla.sh /ruta/aapt2 /ruta/android.jar /tmp/variantes.apk
# En materialización Web/apkc:
APKC_ANDROID_JAR=/ruta/android.jar APKC_VARIANTES_PANTALLA_APK=/tmp/variantes.apk \
  go test -count=1 -v -run '^Test(VariantesPantalla|PantallaPreview)' .
```

### Fixture de ejecución

`crea-fixture-pantalla-ejecucion.sh` compila AXML/ARSC con AAPT2, la
actividad Java con javac y DEX con D8. Sin firma, sin publicación y sin
artefactos externos. `APKC_PANTALLA_EJECUCION_APK` activa el test nativo
`TestPantallaVariantesEjecucionAAPT2`: cuatro medidas, layout/include, valores
Java de string/array, estilo/dimensión/drawable, Configuration, Resources
DisplayMetrics y WindowManager DisplayMetrics, SDK del modelo, clic y
recreación en una sesión. El test de Node `prueba-pantalla-variantes-wasm.cjs`
ejecuta el mismo WASM/fixture y sus órdenes reales de sesión.
