# Sesión Android compartida: contrato v1 (solo fuente)

`android-session.mjs` no está montado en Pages ni Studio todavía. El
controlador no importa la UI, el Worker, el almacenamiento ni el SDK. Un
anfitrión crea una instancia con `crearSesionAndroid({clave, transporte})`
y pasa la misma versión del contrato junto con su implementación del
transporte. La clave de montaje debe ser única entre las instancias que
compartan un mismo Worker; los identificadores generados distinguen
reaperturas. El anfitrión sigue validando origen, permisos y bytes de la APK.

## Obligaciones del adaptador

- `abrir({sesion, referencia, signal})`: abre un APK validado bajo **ese** ID
  y devuelve su primer modelo real; comprueba la señal antes de registrar
  recursos que pudieran sobrevivir al aborto. Si comienza a abrir, debe
  tolerar que llegue `cerrar` para el mismo ID antes de completar.
- `orden({sesion, accion, datos, signal})`: valida la acción/payload de su
  lista admitida y la ejecuta únicamente sobre ese ID. No reenvía un evento a
  un APK sustituto. La referencia puede ser un hash comprobado o una ficha
  privada de Studio, pero módulo no la lee ni la persiste.
- `cerrar({sesion})`: libera solo ese ID, nunca reinicia el compilador/Worker
  compartido ni borra el registro o Saved State. Devuelve un resultado
  únicamente al liberar ese ID. Si falla, esta instancia no abre otra APK:
  primero el anfitrión debe resolver el cierre.
- El modelo se trata como instantánea de solo lectura. El anfitrión conserva
  trazas, persistencia de permisos, reloj pendiente, límites y opt-in de
  recursos; este módulo no los inventa ni añade comandos.

`ordenar` siempre recibe el ID que vio el botón o el canvas. Una orden de un
ID anterior se rechaza. Solo hay una orden simultánea; ocultar bloquea órdenes
nuevas pero conserva el proceso y su último modelo, incluso si una operación
ya enviada termina mientras se encuentra oculto. La vista decide si repinta
al volver. `destruir` aborta la petición propia, desuscribe y usa el mismo
cierre por ID; no desmonta ninguna otra instancia.

## Pruebas y siguiente integración

`node --test laboratorio/test-android-session.mjs` controla un reloj de
transporte simulado, superpone cierres y aperturas, y entrega una respuesta
tardía que no sustituye el nuevo modelo. Esto no certifica el navegador.

Antes de sustituir un montaje real, probar transporte WASM, OPFS y puntero
real con el mismo APK, módulo fijado y rutas actuales; ver que un callback
Android, sus píxeles y su contador son idénticos tras ocultar/mostrar o
alternar con Java, y que desprender Android no cierra el Worker del editor
ni el Worker Java. Verificar SHA y registro intactos, retorno del foco y
medidas en Chromium de escritorio y táctil bajo aislamiento COOP/COEP.
Ninguna ruta Pages ni iframe se modifica en este primer paso.
