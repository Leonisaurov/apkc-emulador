# Oferta de archivos del invitado Android

`panel-archivo-compartido.mjs` pertenece a APKC Emulador. Studio debe fijar la misma
revisión del módulo, copiarla sin cambios y montar una instancia exterior al
lienzo por sesión. La vista no habla con OPFS ni con WASM directamente.

- `ofrecer(oferta)` presenta los metadatos de la **oferta validada por el anfitrión**.
  Le corresponde al adaptador comprobar la sesión propietaria y permitir solo
  su capacidad de lectura. El panel no busca archivos por nombre, URI o ruta.
- `materializar(oferta,{signal})` debe entregar un Blob verificado de la revisión
  exacta, con el tamaño declarado. Se invoca por primera vez solo al pulsar
  **Descargar** o **Compartir…**. Una oferta nueva o retirada aborta la lectura.
  Ocultar la pestaña o superar 30 segundos desde la primera oferta también
  aborta la lectura y revoca la capacidad, aunque el archivo ya esté listo.
  Los snapshots repetidos nunca renuevan el plazo; si falla la preparación,
  vuelve a compartir desde Android.
- Solo un segundo clic/tecla real en **Guardar archivo** o **Abrir selector para
  compartir** entrega los bytes explícitamente elegidos. Web Share necesita
  [activación transitoria](https://www.w3.org/TR/web-share/#share-method), por lo
  que no se espera al worker dentro del clic final. El navegador puede rechazar
  un MIME incluso si ofrece Web Share. No hay descarga alternativa automática.
- `retirar(oferta)` permite al anfitrión revocar la capacidad tras Cancelar,
  Cerrar o la entrega explícita. Usa `limpiar()` si se cierra o sustituye la
  sesión (sin mandar una orden nueva a la que está cerrándose).
- Activa `desmontar()` al destruir el panel; invalida las respuestas pendientes
  y suelta URLs locales. La ubicación y estilo exterior pertenecen a cada shell.

Prueba autónoma (no depende de APKs privados ni un worker real):
`node laboratorio/pages/test-panel-archivo-compartido.cjs`. Playwright prueba
descarga real de bytes sintéticos, activación/transporte Web Share simulado
(con cancelación), toque, teclado, sustitución y ausencia de peticiones externas.
