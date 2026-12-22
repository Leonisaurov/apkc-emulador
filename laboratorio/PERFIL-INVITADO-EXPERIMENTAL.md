# Perfil invitado: comprobación antes del reinicio

El perfil lógico no es el marco visual. Se ofrecen exclusivamente las medidas
mdpi probadas por el motor (400×700, 700×400, 600×960, 960×600) y regresar al
perfil predeterminado. No cambia Android real, idioma, densidad, permisos ni
el tamaño del marco. La entrada experimental no admite idioma activo distinto
del predeterminado ni configuraciones no admitidas por el resolutor. El
selector no pretende compatibilidad general de Android.

El flujo tiene dos acciones explícitas: **Comprobar perfil** y después
**Reiniciar APK con perfil**. La primera ejecuta únicamente
`preview --sin-ejecutar --pantalla-dp ... --variantes-pantalla` en un Worker
disposable con raíz OPFS propia, sobre una instantánea exacta del APK activo
verificada por SHA-256. La comprobación no ejecuta DEX, no utiliza ROM,
permisos ni el Worker de la sesión y no asegura que todo el DEX funcione.
Si falla, se cancela o cambia el modelo entre comprobación y reinicio, el
control no abre otra sesión. La confirmación informa que perderá el estado
en memoria; el arranque explícito usa la misma instantánea, no vuelve a
consultar la selección del listado. La reversión al perfil predeterminado
también comprueba antes de reiniciar. Cancelar una prueba en vuelo invalida
su resultado, termina su Worker y retira exclusivamente su directorio propio.
El desmontaje explícito espera esta limpieza; no garantiza recolección si
el navegador o el proceso terminan abruptamente durante una operación OPFS.

## Interfaz del adaptador compartido

`montarSuperficieAndroid(...,{prepararPerfil})` es opt-in y requiere
`referenciaReinicio`. La función huésped recibe
`{referencia,perfil,sesion,modelo,signal}` y devuelve una referencia opaca y
estable con `perfil` exacto. Se exige que sus bytes sean los de esa sesión,
que no se modifique el Worker activo en el preflight, y que el token
de arranque autorice exclusivamente esos bytes y medida. Es responsabilidad
del host confirmar identidad, SHA y configuración de la revisión inspeccionada,
no confiar en rutas proporcionadas por el invitado ni reinterpretar la
selección posterior. El host debe rechazar el arranque profiled sin una
comprobación válida. El control común compara sesión/modelo y referencia
actuales justo antes de confirmar. Este adaptador está implementado únicamente
en Emulator; Studio puede implementarlo usando una comprobación disposable
equivalente sin duplicar la vista.

## Prueba de navegador

`laboratorio/pages/verify-guest-profile.cjs` recibe sitio empaquetado, APK
sintética AAPT2/D8 válida y la misma fixture con un calificador night no admitido
(`APKC_PREFLIGHT_NEGATIVO=1` al generar la segunda). Ejecutar también con
`APKC_PRUEBA_TACTIL=1`. Verifica datos de la sesión de verdad, preflight
en Worker separado, rechazo, cancelación en vuelo y desmontaje explícito
de otro control sin alterar la sesión existente (Worker terminado y cero
directorios temporales propios), confirmación obsoleta, reinicio
a los mismos bytes aun cambiando la selección del registro, clic después
de cambiar perfil, reversión al predeterminado y bloqueo por idioma no
predeterminado. Las peticiones fuera del origen se bloquean.
