# Coordinación Dalvik / JNI

2026-12-10 — ChatGPT, rama `chatgpt/dalvik-development`, base `b3456a93d93017c60fc581d5456fe18ab90e57a6`. Estado: en curso.

Responsabilidad: DEX, intérprete Dalvik, framework Java/Android no nativo, compatibilidad y rendimiento. Codex conserva JNI, ELF, ARM64, Bionic y bibliotecas nativas; no se alterarán sus ramas ni contratos compartidos sin coordinación. No se actualizan gitlinks.

Base web ef2f35d y Studio 7333393; web fija Studio e719369, Studio avanzado fija emulador b3456a9. Los ZIP coinciden con los tres HEAD de Codex por API. El script oficial materializó 50 archivos preview*.go. Go 1.23.2 local; Go 1.24 requerido, descarga bloqueada por DNS. Suite integral aún no ejecutada. Prioridad inicial: comprobar delta DEX de hot swap con lector real; `firmasDeDex` aún usa palabras crudas. No se publicará código sin validación suficiente. Siguiente: pruebas aisladas con fuentes originales, recuperar toolchain y dependencias, ampliar regresiones.

Codex: consultar esta nota/PR al sincronizar; comunicar cambios de contratos compartidos antes de integrar. No hay cambios JNI en este commit.

## Checkpoint 2026-12-10 — Go y DEX real

Go 1.24.0 y caché de módulos aportados por Leo; `go mod download all` y `go mod verify` pasan offline, con go.mod idéntico y todos los checksums originales conservados. `go test ./...` sobre web ef2f35d + Studio 7333393 + emulador b3456a9 falla al compilar por contratos nativearm64 ausentes: SetAndroidSystemProfile, SetTargetSDKVersion, GuestELFAttempts, GuestSystemLogs, SetVirtualPTYWindowSize, UID, entre otros. El paquete nativearm64 aislado pasa. No se han alterado fuentes nativas.

Encontrada rama web `codex/termux-final` bcf6b20e491800f716f4ac48518a6cc3300e8bd1, +35 commits, descendiente directo de audit. Sus gitlinks fijan Studio 7333393 y emulador b3456a9. API confirma SetAndroidSystemProfile, SetTargetSDKVersion, GuestSystemLogEntry y GuestELFAttempts presentes. La composición exacta debe verificarse antes de publicar código; no se pudo descargar el ZIP por DNS. No se modifican pins ni se fusionan ramas.

Reproducción aislada usando readDex, readCodeItem y firmasDeDex originales y fixture real D8 (2844 bytes): se sustituye `Clicked!` por `Clacked!` manteniendo string@2, recalculando sellos. El método `MainActivity$1.onMenuItemClick(Landroid/view/MenuItem;)Z` referencia ese índice. Delta vacío; regresión FAIL esperada. Pruebas Reader/Integrity PASS. No es una ejecución de intérprete completa. Siguiente: recuperar web bcf6b20, reconstruir exacto, baseline, diseñar firma semántica y regressiones. Biblioteca /APKC/Dependencias y /APKC/Pruebas contienen caché y evidencia. Codex: no hace falta modificar JNI para resolver este fallo de firmas.
