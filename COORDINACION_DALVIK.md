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

## D2 — Laboratorio APK independiente y rendimiento (2026-12-10)

Misma composición Web/Studio/Emulador base D1; rama propia sobre `020df4b32ad17ffb2077020b79ad004255c94929`. SDK34, Build Tools 34.0.0, JDK17 y stubs propios recuperados y guardados en Biblioteca. UTF-8 corrige los tres fallos de entorno de javac. Suite final Go `-count=1 -json ./...` pasa ambos paquetes: 2139 PASS (incluye subtests), 85 SKIP, 0 FAIL. Sin cambios nativos ni gitlinks.

Optimización de `firmasDeDex`: elimina copia de listas y reserva capacidad de métodos; comprueba rango sin truncamiento WASM. Algoritmo D1 intacto, golden D8 y golden DEX grande iguales. DEX generado D8 real, 365344 bytes/2080 métodos: mediana 2.880→2.796 ms/op, 860474→611301 B/op, 11386→11054 allocs/op. DEX pequeño: mediana 5.366→4.648 µs/op, 4232→2704 B/op. Cuatro muestras por versión; no confundir con aceleración de ejecución general. Dos variantes más lentas descartadas.

Por indicación expresa de Leo, `laboratorio/` contiene SOLO marco/canvas de Studio: negro sin APK, sin launcher, reloj o apps ficticias. Copia exacta de cuatro módulos y licencia de Studio 7333393; añade interfaz, transporte al worker, OPFS aislada, preparación y servidor local. Fuente del emulador permanece independiente; no se modifica Studio ni Web. WASM construido con script oficial de materialización y Go 1.24. APK contador real sin firmar (javac17, AAPT2, D8) ejecutada en Node WASM: siete órdenes, una sesión, contador 0→1→2, entrada Unicode/copia/borrado. Chromium pinta modelos reales de esa sesión y verifica estado inicial negro, rechazo de APK inválida, hit-test de botón y campo. HTTP/OPFS/worker extremo a extremo NO validado: navegador bloquea localhost. Interacciones avanzadas, APK de terceros y paridad visual completa pendientes. No anunciar emulación de SO Android. No fusionar PR ni tocar código nativo.

## D3 — 2026-12-10 — continuación de eb34a34

- Composición conservada: Web bcf6b20, Studio 7333393, rama nativa b3456a9. No se modifican JNI, ARM64, ELF, Bionic ni contratos nativos. Las modificaciones se limitan a Dalvik, framework Java/Android y laboratorio independiente.
- Se corrigieron excepciones Java de instrucciones de arrays, campos, throw y monitores nulos; D8/JVM 17: 1/11 antes, 11/11 después. Monitores siguen siendo de un hilo. Intent de lanzamiento conserva identidad y extras String/int/long/boolean; Bundle y defaults tipados, sin IPC/Parcelable general. Diálogos dirigidos a la sesión activa.
- Laboratorio: prueba integrada con Worker clásico auténtico, WASM real y adaptador de raíz volátil exclusivo de tests. Producción conserva OPFS y worker de módulos. No se eluden políticas de seguridad. Gate HTTP/OPFS nativo y persistencia tras recarga sigue sin ejecutarse por restricción del entorno; arnés admite `--url` en origen permitido.
- Nuevo metadato opcional `ejecucion.relojPendiente` para la cola lógica de la sesión; frontend del laboratorio avanza 50 ms lógicos de forma serializada, sin inferir reloj a partir del texto de apps. No es reloj de tiempo real. Cronómetro del banco pasa inicio/vuelta/pausa/reinicio en navegador.
- Suite general con SDK 34 y JDK17: 2154 PASS, 0 FAIL, 85 SKIP (incluye subtests). Banco original: 5 APK construidas, 4 secuencias CLI comprobadas; Lienzo aún requiere soporte de `setContentView(View)` programático, no se simula su salida. Próximo foco: vistas programáticas, lifecycle más amplio y corpus público externo; no afirmar compatibilidad universal ni persistencia OPFS.


## D4 — 2026-12-10/11

Composición validada: Web `6773c1c79fb3a299a04b500bc4a63c34ab1e8889` (`chatgpt/dalvik-resources`), Studio `7333393a6403f2f892d7e98b2c530a37aef1ddbe`, Emulador rama `chatgpt/dalvik-development`. Sin cambios en gitlinks ni en ramas nativas de Codex. Web aporta exclusivamente lectura de arrays posicionales de recursos; no fusionar sin coordinación.

OPFS auténtico: GitHub Actions run 48677410966, commit 9f5111d, Chromium con worker de módulos, COOP/COEP y perfil persistente; APK intacta tras recarga y cierre/reapertura, SHA256 verificado. Local ChatGPT: arnés volátil explícito; no se altera política del navegador. D4 local: 2154 PASS, 92 SKIP, 0 FAIL; build WASM 24534519 bytes, SHA256 e0dcdfc1f7ba33c18f31bd33d547516bbd3b2eca1923d0142f3d5ccb150e55ed. Lienzo programático: misma vista, dos pulsaciones y dibujo real. Little File Explorer APK original: inicio y menú real por listener, almacenamiento no concedido. F-Droid, Solitaire y Godot avanzan hasta nuevos puntos de bloqueo; Termux inicia actividad pero no se certifica terminal. No declarar compatibilidad total.

Artefactos y APK originales en Biblioteca /APKC/Pruebas; evidencia CI run 48677410966 y APK externas run 48676851556. No modificar trabajo de Codex.

## D5 — Explorador externo, permisos, diálogos y hot swap

Web 6773c1c79fb3a299a04b500bc4a63c34ab1e8889; Studio 7333393a6403f2f892d7e98b2c530a37aef1ddbe; rama propia de Emulador sobre e2543d2. No se modifican ramas ni fuentes nativas de Codex. D4 CI 48680259915 completado success.

ROM: normalización de rutas, rechazo de NUL y escape de permisos, File(String,String), isHidden, checkPermission para paquete propio; el laboratorio exige selección explícita para otorgar almacenamiento invitado. Diálogos XML personalizados conservan sus controles y callbacks; recreación de actividad preserva ROM y preferencias; filas y children mantienen identidad y orden. Iconos de fila respetan dimensiones solicitadas por APK; cabecera sigue la geometría del oráculo ART existente, no se certifica comparación pixel-perfect con Android. Hot swap de recursos actualiza APK y tabla viva sin cambiar código Dalvik; se mantienen vistas programáticas.

Prueba integrada local de APK Little File Explorer original, SHA256 fc6c9134fd714ef059305eef43ca093880bf0937eb8f3ed750c06899a7162fe0: listado, navegación, creación/cancelación, ocultos, dos temas y regreso PASS; worker real y raíz volátil. Gate CI con OPFS original y APK fijada por hash añadido; ejecución de CI D5 no certificada hasta concluir.

Experimento campos heredados: Solitaire 1924→2173 pasos, supera Context null, se detiene en Rect.set; rompe Termux (1232751→395 pasos, clinit Guava). Retirado del código estable y archivado con trazas en Biblioteca. No ocultar regresiones. F-Droid aún falla inicialización; ruta Compose gestionada = Kotlin/DEX y render declarativo propio, ruta nativa = JNI/ELF/ARM64/Bionic y bibliotecas .so, no sustituir Compose JVM por Bionic. Siguiente: resolver campos/Guava sin regresiones, Rect/AppCompat, arranque F-Droid y Compose real; coordinar Godot/Termux nativo.

## D6 — Explorador, orden y recursos APK (2026-12-11 UTC)

- Base Emulador D5 `14e3cd2e184bd772f88a370f23c16471df12879b`, Web `6773c1c79fb3a299a04b500bc4a63c34ab1e8889`, Studio `7333393a6403f2f892d7e98b2c530a37aef1ddbe`. Sin cambios en JNI/ARM64/Bionic/ELF ni gitlinks.
- Little File Explorer original: texto de capacidad sin icono inferido; escala de texto y dos líneas; `StatFs` devuelve geometría virtual del perfil (4096 bytes por bloque, 1048576 bloques, 524288 libres), no cuota real del host. Colas Java lógicas conservan orden de `Handler.post` y `runOnUiThread` desde worker; identidad de vistas en remove/add. `Arrays.sort(Object[],Comparator)` ejecuta el comparador Dalvik; `String.compareToIgnoreCase` compara UTF-16. El selector de unidad recibe eventos antes que las filas subyacentes. Ajuste visual específico del laboratorio basado en capturas oficiales upstream 1/2, botones laterales ~14% del ancho, no se declara paridad pixel-perfect.
- Browser local (worker real, almacenamiento volátil explícito): menú unidades, seis etiquetas de orden, orden alfabético asc/desc comprobado por coordenadas, navegación, crear/cancelar, ocultos, temas y apagado. No se certifica orden por fecha/tamaño solo por cambiar etiqueta. D5 CI 48686617757 success. D6 añade `--guardar-rom` con escritura por rename y restauración `--rom`; snapshot por SHA256 de APK en OPFS, no FS compartido entre APK ni checkpoint de toda la VM. Test nativo de reapertura preserva carpeta real y prueba CI de snapshot tras recarga. Sin persistir automáticamente cambios exclusivos de ticks lógicos.
- `AssetManager.open` lee bytes reales de assets ZIP de la APK y construye ByteArrayInputStream, con límite y validación de ruta. Godot avanza 3064→5750 pasos hasta AndroidX OnBackPressedDispatcher; no hay render Godot certificado. Termux mantiene 1232751 pasos en corpus anterior al último cambio AssetManager. No se reintroduce el experimento de campos heredados que rompió Termux en D5. Solitaire y F-Droid siguen parciales.
- Suite nativa intermedia 2160 PASS, 88 SKIP, 0 FAIL; regresiones dirigidas del código final para persistencia/AssetManager 2 PASS; pruebas browser local PASS. No confundir CI pendiente de D6 con resultado aprobado de D5.

### D6.1 — gate de producción
CI 48690801558: contador y persistencia OPFS de APK tras cerrar/reabrir Chromium PASS; el recorrido de Explorador falla al abrir menú antes de llegar al snapshot del árbol. La captura CI confirma cabecera y pie correctos. Se unifica hit-test con los rectángulos efectivamente pintados (evita divergencia por tema/medición) y se añade aserción con espera acotada y diagnóstico, sin repetir automáticamente el clic. El recorrido local completo vuelve a pasar con worker real volátil; la causa exacta del fallo CI no se da por confirmada hasta repetir gate. Corpus final nativo repite Termux 1232751, F-Droid 16805, Solitaire 1924, Godot 5750. 
