# Coordinación Dalvik / JNI

2026-12-10 — ChatGPT, rama `chatgpt/dalvik-development`, base `b3456a93d93017c60fc581d5456fe18ab90e57a6`. Estado: en curso.

Responsabilidad: DEX, intérprete Dalvik, framework Java/Android no nativo, compatibilidad y rendimiento. Codex conserva JNI, ELF, ARM64, Bionic y bibliotecas nativas; no se alterarán sus ramas ni contratos compartidos sin coordinación. No se actualizan gitlinks.

Base web ef2f35d y Studio 7333393; web fija Studio e719369, Studio avanzado fija emulador b3456a9. Los ZIP coinciden con los tres HEAD de Codex por API. El script oficial materializó 50 archivos preview*.go. Go 1.23.2 local; Go 1.24 requerido, descarga bloqueada por DNS. Suite integral aún no ejecutada. Prioridad inicial: comprobar delta DEX de hot swap con lector real; `firmasDeDex` aún usa palabras crudas. No se publicará código sin validación suficiente. Siguiente: pruebas aisladas con fuentes originales, recuperar toolchain y dependencias, ampliar regresiones.

Codex: consultar esta nota/PR al sincronizar; comunicar cambios de contratos compartidos antes de integrar. No hay cambios JNI en este commit.

## Checkpoint 2026-12-10 — Go y DEX real

Go 1.24.0 y caché de módulos aportados por Leo; `go mod download all` y `go mod verify` pasan offline, con go.mod idéntico y todos los checksums originales conservados. `go test ./...` sobre web ef2f35d + Studio 7333393 + emulador b3456a9 falla al compilar por contratos nativearm64 ausentes: SetAndroidSystemProfile, SetTargetSDKVersion, GuestELFAttempts, GuestSystemLogs, SetVirtualPTYWindowSize, UID, entre otros. El paquete nativearm64 aislado pasa. No se han alterado fuentes nativas.

Encontrada rama web `codex/termux-final` bcf6b20e491800f716f4ac48518a6cc3300e8bd1, +35 commits, descendiente directo de audit. Sus gitlinks fijan Studio 7333393 y emulador b3456a9. API confirma SetAndroidSystemProfile, SetTargetSDKVersion, GuestSystemLogEntry y GuestELFAttempts presentes. La composición exacta debe verificarse antes de publicar código; no se pudo descargar el ZIP por DNS. No se modifican pins ni se fusionan ramas.

Reproducción aislada usando readDex, readCodeItem y firmasDeDex originales y fixture real D8 (2844 bytes): se sustituye `Clicked!` por `Clacked!` manteniendo string@2, recalculando sellos. El método `MainActivity$1.onMenuItemClick(Landroid/view/MenuItem;)Z` referencia ese índice. Delta vacío; regresión FAIL esperada. Pruebas Reader/Integrity PASS. No es una ejecución de intérprete completa. Siguiente: recuperar web bcf6b20, reconstruir exacto, baseline, diseñar firma semántica y regressiones. Biblioteca /APKC/Dependencias y /APKC/Pruebas contienen caché y evidencia. Codex: no hace falta modificar JNI para resolver este fallo de firmas.

## D1 — Firma semántica DEX, 2026-12-10

Base comprobada: web `bcf6b20e491800f716f4ac48518a6cc3300e8bd1` (`codex/termux-final`), Studio `7333393a6403f2f892d7e98b2c530a37aef1ddbe`, emulador `b3456a93d93017c60fc581d5456fe18ab90e57a6`. Los gitlinks son exactos. Go 1.24.0 y módulos verificados offline.

Cambios limitados a `previewhotswap.go` y `previewhotswap_test.go`: `firmasDeDex`, `firmaCuerpo`, `anchoFirmaDEX`. Normalizan índices de cadenas, tipos, campos, métodos, protos; incluyen marco y handlers con tipos resueltos; respetan operandos, saltos y payloads. Para call_site/method_handle opacos, huella conservadora del DEX (posibles falsos positivos). No cambian JNI, dispatch nativo, ELF, Bionic, ARM64, gitlinks ni ramas ajenas. No normalizan cambios de anchura de instrucciones ni modifican el contrato de metadatos de clase.

Tres regresiones reales fallan antes y pasan después: D8 literal conservando índice (0→1 cambio), clase Java añadida (5 falsos cambios→0; 3 altas), catch cambiado sin variar palabras (0→1 cambio y ejecución real con retorno 7). Sesión conserva contador 1→2. Cinco tests nuevos y seis subtests pasan nativo, Node JS/WASM y Chromium 144 (WASM en memoria, 0 peticiones, salida 0). Binario de producción Go JS/WASM compilado. Suite general: paquete apkc 889 PASS, 519 SKIP, 44 FAIL (mismos 44 de la línea base por SDK, stubs y javac17 ausentes); nativearm64 265 PASS, 20 SKIP. Gate HTTP/Studio y WASI no comprobados: localhost bloqueado y SDK ausente. Benchmark pequeño D8: antes 3.018 y 3.281 µs/op, después 7.616, 9.102 y 11.686 µs/op; 3896→4232 B/op, 52→57 allocs/op. Tercera muestra anterior interrumpida; no extrapolar.

Siguiente: obtener SDK/stubs y javac17 legítimos, verificar gate, estudiar optimización de firmas y clases grandes; después otro problema Dalvik reproducible. No fusionar automáticamente. PR #1 de seguimiento.
