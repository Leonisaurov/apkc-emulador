import assert from "node:assert/strict";
import {perfilInvitadoValido,argumentosPerfilInvitado,modeloConfirmaPerfil} from "../perfil-invitado.mjs";
assert.deepEqual(argumentosPerfilInvitado(""),[]);
assert.deepEqual(argumentosPerfilInvitado("960x600"),["--pantalla-dp","960x600","--variantes-pantalla"]);
for(const bad of [null,undefined,123,{}, "0x600","960X600","960x600 --permiso","fr-CA","2000x1600"]){
 assert.equal(perfilInvitadoValido(bad),false);assert.throws(()=>argumentosPerfilInvitado(bad));assert.equal(modeloConfirmaPerfil({},bad),false);
}
const m={configuracion:{locale:"default",densidadDpi:160,nivelApi:null,pantallaDp:{ancho:960,alto:600}},pantalla:{ancho:960,alto:600}};
assert(modeloConfirmaPerfil(m,"960x600"));assert(!modeloConfirmaPerfil(m,"600x960"));
for(const c of [{locale:"es"},{densidadDpi:240},{nivelApi:35}])assert(!modeloConfirmaPerfil({...m,configuracion:{...m.configuracion,...c}},"960x600"));
console.log("Perfil invitado acotado: argumentos y medición declarada comprobados.");
