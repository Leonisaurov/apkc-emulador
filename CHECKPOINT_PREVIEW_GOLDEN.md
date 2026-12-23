# Auditoría del golden XML: dos metadatos canónicos de manifiesto

No se modifica el contrato de producción ni las fuentes Web ignoradas.
El golden de `previewcoloca_test.go` era anterior a dos cambios
del productor canónico. Se verifica en el host del compilador Web,
porque el emulador no es un módulo Go autónomo: el host comparte
estructuras no exportadas con el motor.

## Procedencia exacta

- Web original remoto 3d78 y recuperación 144eb12 tienen el mismo blob
  de `apkc/axmlwriter_test.go` e3cba841ef2423cb1a3f05a1a38438cee53e97e4.
  `manifiestoDelStudio()` declara aplicación con android:label literal
  «Hola apkc», no declara supportsRtl. `apkConLayout` y `layoutHola`
  crean memoria APK de prueba, sin classes.dex. Sin ejecución externa.
- El gitlink Web de Studio en ambos árboles apunta a 7333393a6403f2f892d7e98b2c530a37aef1ddbe,
  el pin de emulador allí b3456a93d93017c60fc581d5456fe18ab90e57a6
  (50 archivos preview*.go). El materializador histórico pide ese
  número. No se altera ni se confunde ese pin con la prueba reciente.
- La materialización anterior del host Web144eb12 contenía 71 archivos;
  su mapa completo de blobs coincide exactamente con el árbol de 5660cbe6c5f62269e6a0464751563be17b585487.
  La prueba independiente nueva usa HEAD canónico
  7c11663f4106f4c5ea18ff2a29acd04c1d8fcfd5 (72 archivos), los mismos
  71 más un test `previewestilotexto_test.go`. No se declara
  equivalencia de batería entre 71 y 72.
- El blob de `previewcoloca_test.go` dce363d8ed55440f7bdb295202b6bb4605fbefaa
  es idéntico desde b619efd hasta HEAD7c11663. El golden hace
  referencia al antiguo pin a8f184ad: no se perdió un golden en
  la recuperación, quedó desactualizado por cambios posteriores.
- 29afc28c5929a8c005cc6bbcd411c3cae35fc643 añade deliberadamente
  `modeloVista.Nombre` con JSON `nombre,omitempty`, etiqueta de
  aplicación limitada y resuelta desde el manifiesto.
  `TestModeloPublicaEtiquetaDeLaAplicacion` exige presencia/ausencia,
  política de referencia y límite Unicode.
- 1a8661a748115494c0efedefd4d6c11090c6f184 añade
  `SoporteRTL *bool` con JSON `soporteRTL,omitempty`, y asigna
  un puntero incluso si false: valor por defecto false salvo
  supportsRtl declarado y target/min SDK >=17.
  `TestDireccionTextoModelo` introducido en ese cambio exige
  no nil/false para el caso legacy y true para app compatible.
  No son cambios específicos a Compose.

## Baseline reproducido antes de la modificación

Host Web144eb12 independiente, 72 ficheros copiados de HEAD7c11663
y comprobados uno a uno cmp. Go1.24.2 con GOMAXPROCS=2,
`go test -buildvcs=false -p 1 -c`. Binario baseline SHA256
7fd44a1bf62d536d8b1e05b918b3d958f4373f1db5c14f373cf743a4c2855025.
Pruebas independientes, no se alteran logs ni shard originales
del host 71:

- TestComposeNoCambiaModeloNoCompose: FAIL
- TestRectosBarraFdroidNoComposeGoldenByteIgual: FAIL
- TestFidelidadCelNoComposeGoldenByteIgual: FAIL
- TestModeloPublicaEtiquetaDeLaAplicacion y TestDireccionTextoModelo: PASS
- TestEstiloGeometriaAPK: SKIP (fixtures AAPT2 no presentes; no se da por validado).

Los tres FAIL muestran exactamente los mismos dos campos añadidos.
Se comparó la cadena antigua y la actual: 680→720 bytes; quitar
sólo `,"nombre":"Hola apkc"` y `,"soporteRTL":false` de la
segunda devuelve la primera byte a byte. Las tres cadenas «ahora»
de los logs coinciden con el golden propuesto, SHA256
7f29675c4474d02d94bb2392ae8c5e9b2ade6f1feb01de8338b432170483bdd5.
Logs baseline SHA 2a94fe24d694e4d166f03e780d675084b4512e8679dc201e83f674c0e97588f0
y baseline-third SHA 52d676920521c47a86fddbfd21725eb00fdfe5d10bcb3ea2e590af562e576347.

## Cambio únicamente de pruebas

El golden compartido conserva todos los otros bytes, añade ambos
metadatos en su orden de serialización. El esquema permitido de la
prueba de fidelidad incluye ahora la clave soporteRTL con su
procedencia explícita. El test de no Compose también verifica la
etiqueta y bool real no nil y compara la selección automática
y explícita del layout XML `main` con el mismo golden byte a byte.
Ambas llamadas permiten ejecución por defecto pero el fixture no
tiene DEX ni usa Compose. No se confunde esa equivalencia con
`--sin-ejecutar`, que tiene otro contrato de permisos simulados.

La verificación candidata usa el mismo host Web144eb12 aislado,
72 archivos exactos salvo este test, y los mismos ajustes Go.
Se mantienen los logs y binarios originales independientes.

Resultado candidato real: exit 0, **6/6 pruebas dirigidas**:

- TestComposeNoCambiaModeloNoCompose (incluye selección XML explícita
  y metadatos label/RTL)
- TestRectosBarraFdroidNoComposeGoldenByteIgual
- TestFidelidadCelNoComposeGoldenByteIgual
- TestModeloPublicaEtiquetaDeLaAplicacion (7 subcasos)
- TestDireccionTextoModelo (legacy false y compatible true)
- TestFilaRTLModelo

Binario candidato SHA256
ef3745bff8073e39f048ef1e13392dc54ad575026f179d172753447adf05a1e6;
log candidato SHA256
88daedfddba2f35e75795e839e098d314a653e30ea412096e45301561999f5bb.
Los manifiestos SHA de materialización baseline/candidato, ambos
72 archivos, muestran exactamente un archivo cambiado:
previewcoloca_test.go. No se vuelve a declarar verde el conjunto
anterior de shards (71 fuentes y sus tres fallos siguen registrados).
No se ejecuta otra batería completa ni se publica la compilación.
