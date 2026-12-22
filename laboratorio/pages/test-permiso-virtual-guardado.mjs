import assert from "node:assert/strict";
import {ordenPermisoVirtualGuardado} from "../permisos-simulados.mjs";
const paquete="com.hola.navega";
const lectura="android.permission.READ_EXTERNAL_STORAGE";
const escritura="android.permission.WRITE_EXTERNAL_STORAGE";
const camara="android.permission.CAMERA";
const fila=(nombre,editable,explicito,efectivo=explicito)=>({nombre,editable,explicito,efectivo});
const m=(...declarados)=>({paquete,ejecucion:{permisosSimulados:{paquete,declarados}}});
const p={paquete,nombre:lectura,conceder:true,esperado:false};
assert.deepEqual(ordenPermisoVirtualGuardado(m(fila(lectura,true,false)),p),["--permiso-virtual",paquete+":"+lectura+"=1"]);
assert.deepEqual(ordenPermisoVirtualGuardado(m(fila(lectura,true,true)),{...p,conceder:false,esperado:true}),["--permiso-virtual",paquete+":"+lectura+"=0"]);
assert.deepEqual(ordenPermisoVirtualGuardado(m(fila(lectura,true,false,true),fila(escritura,true,true)),p),["--permiso-virtual",paquete+":"+lectura+"=1"],"lectura implícita no equivale a decisión explícita");
for(const [modelo,entrada] of [
 [m(),p],
 [m(fila(lectura,false,false)),p],
 [m(fila(lectura,true,true)),p],
 [m(fila(lectura,true,false),fila(lectura,true,false)),p],
 [m(fila(camara,true,false)),{...p,nombre:camara}],
 [m(fila(escritura,false,false)),{...p,nombre:escritura}],
 [m(fila(lectura,true,false)),{...p,conceder:"true"}],
 [m(fila(lectura,true,false)),{...p,esperado:undefined}],
 [m(fila(lectura,true,false)),{...p,conceder:false}],
 [m(fila(lectura,true,false)),{...p,paquete:"com.otra"}],
 [{paquete,ejecucion:{permisosSimulados:{paquete:"com.otra",declarados:[fila(lectura,true,false)]}}},p],
 [m(fila(lectura+"=1",true,false)),{...p,nombre:lectura+"=1"}],
])assert.equal(ordenPermisoVirtualGuardado(modelo,entrada),null,JSON.stringify(entrada));
console.log("Permisos guardados: concede/revoca almacenamiento virtual declarado; rechaza ajenos, no editables, obsoletos, duplicados y cámara.");
