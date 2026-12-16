# Xiangqi: medir la recepción de UART sin clonar el disco

Complementa [la traza de Canvas a Swing](../xiangqi-layout/README.md).
No cambia ni ejecuta en el anfitrión el JAR original de Xiangqi.
El servidor **sólo experimental en loopback** lee un disco X11
amplio existente. Comprueba su SHA-256, consulta con `debugfs`
sin escritura la ubicación de dos archivos y superpone menos
de 64 KiB en memoria durante las lecturas HTTP acotadas.
No copia ni modifica el disco base. No se despliega ese servidor.

La superposición conserva longitud exacta, inodos y metadatos.
Sustituye sólo los bytes de `/init` (activa los recibos ya
limitados de `ClickTrace`) y del JAR del puente. Dentro de éste
se reemplazan sólo clases `SwingGuestSerialDisplay*`; se
comprueban byte a byte las demás clases, incluido el validador.
El perfil de pantalla fija el SHA-256 del disco compuesto.
No se cambia la admisión del JAR, UID, permisos, NIC ni medio
óptico. No se admite ruta, disco o proceso suministrado por el
navegador.

Para reproducir: prepara una distribución descartable con
enlace simbólico `java-desktop/guest-disk` al disco X11 amplio
y una **copia** de su `x11-tall-profile.sha256`. Actualiza su
HTML y JS desde el mismo checkout. Compila el puente con
`debian-i386/compile-bridge.py` y usa el original de Xiangqi
fijado en el arnés principal, aquí nombrado `xiangqi.jar`.

```sh
bash build-fixture.sh /ruta/uart-probe.jar
python3 serve.py /ruta/dist /ruta/bridge.jar /ruta/debugfs /ruta/laboratorio/servir.py SHA_BASE
# En el mismo contexto loopback:
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:PUERTO /ruta/uart-probe.jar /ruta/xiangqi.jar
```

Confirma el punto calculado por el DOM, las órdenes del cliente
UART, el recibo real del lector invitado, y los retornos de
`Robot.move/press/release` por separado. Además consulta
`MouseInfo.getPointerInfo` en la app para saber si el puntero de
X11 terminó exactamente en destino, y muestra si la aplicación
vio eventos Swing o mutó la pieza. No usa Robot para actuar
desde el propio JAR de prueba. El resultado no prueba otro
transporte ni autoriza usar imágenes/servidor en producción.

## Resultados del invitado real

Chromium registró ambas órdenes `C 206 457` y `C 206 390`.
Sin embargo, antes del cierre el lector del invitado sólo
mostró esta primera serie:

```
APKC_POINTER_C 1 RX 206 457
APKC_POINTER_C 1 MOVE_RETURNED
APKC_POINTER_C 1 PRESS_RETURNED
APKC_POINTER_C 1 RELEASE_RETURNED
```

La aplicación vio al menos una pulsación, liberación y clic;
no el par de casillas esperado, ni movimiento del soldado.
El puntero de X11 no estaba en el destino cuando se tomó
el recibo. El segundo C quedó sin recibo **dentro de esa
observación**: no se demuestra un descarte permanente ni el
punto exacto de espera entre el cliente y el lector. El arnés
cerró Chromium/VM sin fallos ni red externa (`CLOSED`, exit 0).
Los próximos controles útiles son medir orden/latencia del
lector con menos peticiones de captura y comprobar que la
segunda orden llegue antes de volver a probar la jugada.

Datos de esta tanda: base
`e0893edf0e92a2dc9e92bf7320ebb7fb73b45b1f19216d9ca83f96127266572d`,
compuesto
`a65b4b863aa9bb7d5fa4d45a49ec65ac3855ca43e20ed72240fa51915b731cb6`,
57 956 bytes locales de superposición. El SHA del disco base
se comprobó otra vez al cerrar y fue idéntico.

Para la comparación siguiente, añade `mouse paced` al final de la orden
de `verify.cjs`. Sólo enviará el destino si el lector invitado confirma
en orden RX, movimiento, pulsación y liberación del primer gesto. Anota
si la UI mostró el aro y espera también el recibo del segundo gesto.
La política se probó con `node test-pace.cjs`; la variante con espera
aún no ha sido comprobada en el invitado.
