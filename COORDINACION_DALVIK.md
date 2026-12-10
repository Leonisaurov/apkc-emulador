# Coordinación Dalvik / JNI

2026-12-10 — ChatGPT, rama `chatgpt/dalvik-development`, base `b3456a93d93017c60fc581d5456fe18ab90e57a6`. Estado: en curso.

Responsabilidad: DEX, intérprete Dalvik, framework Java/Android no nativo, compatibilidad y rendimiento. Codex conserva JNI, ELF, ARM64, Bionic y bibliotecas nativas; no se alterarán sus ramas ni contratos compartidos sin coordinación. No se actualizan gitlinks.

Base web ef2f35d y Studio 7333393; web fija Studio e719369, Studio avanzado fija emulador b3456a9. Los ZIP coinciden con los tres HEAD de Codex por API. El script oficial materializó 50 archivos preview*.go. Go 1.23.2 local; Go 1.24 requerido, descarga bloqueada por DNS. Suite integral aún no ejecutada. Prioridad inicial: comprobar delta DEX de hot swap con lector real; `firmasDeDex` aún usa palabras crudas. No se publicará código sin validación suficiente. Siguiente: pruebas aisladas con fuentes originales, recuperar toolchain y dependencias, ampliar regresiones.

Codex: consultar esta nota/PR al sincronizar; comunicar cambios de contratos compartidos antes de integrar. No hay cambios JNI en este commit.
