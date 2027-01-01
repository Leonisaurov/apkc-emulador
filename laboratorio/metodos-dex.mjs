// Read only bounded declarations in a local DEX. No guest instructions are
// interpreted or mounted here; the runtime still validates an exact method.
export function listarMetodosDex(bytes, paquete) {
  if (!(bytes instanceof Uint8Array) || bytes.length < 112 || bytes.length > 2*1024*1024 ||
      !/^[A-Za-z][A-Za-z0-9_.]{0,255}$/.test(paquete)) throw Error('DEX no válido.');
  const d=new DataView(bytes.buffer,bytes.byteOffset,bytes.byteLength);
  const invalid=()=>{throw Error('No se pudieron leer las declaraciones del DEX.');};
  const rango=(off,n)=>Number.isSafeInteger(off)&&Number.isSafeInteger(n)&&off>=0&&n>=0&&off+n<=bytes.length;
  const u16=(off)=>rango(off,2)?d.getUint16(off,true):invalid();
  const u32=(off)=>rango(off,4)?d.getUint32(off,true):invalid();
  const magic=String.fromCharCode(...bytes.subarray(0,8));
  if(!/^dex\n03[5-9]\0$|^dex\n040\0$/.test(magic) || u32(32)!==bytes.length ||
     u32(36)!==112 || u32(40)!==0x12345678) invalid();
  const tabla=(off,paso)=>{
    const n=u32(off), inicio=u32(off+4);
    if(n && (inicio<112 || inicio%4 || !rango(inicio,n*paso))) invalid();
    return {n, pos:i=>Number.isInteger(i)&&i>=0&&i<n?inicio+i*paso:invalid()};
  };
  const strings=tabla(56,4), tipos=tabla(64,4), protos=tabla(72,12), metodos=tabla(88,8), clases=tabla(96,32);
  const dataOff=u32(108), dataLen=u32(104), dataFin=dataOff+dataLen;
  if (dataOff<112 || dataOff%4 || !rango(dataOff,dataLen)) invalid();
  const disponible=(p,n=1)=>rango(p,n)&&p>=dataOff&&p+n<=dataFin;
  function uleb(p) {
    let n=0;
    for(let i=0;i<5;i++) {
      if(!disponible(p.pos)) invalid();
      const b=bytes[p.pos++];
      if(i===4&&b>15)invalid();
      n+=(b&127)*2**(i*7);
      if(!(b&128))return n;
    }
    return invalid();
  }
  const cache=new Map();
  function texto(id) {
    if(cache.has(id))return cache.get(id);
    const p={pos:u32(strings.pos(id))};
    const unidades=uleb(p);
    if(unidades>1600) invalid();
    let s='';
    const b=()=>disponible(p.pos)?bytes[p.pos++]:invalid();
    const cont=()=>{const x=b();return (x&192)===128?(x&63):invalid();};
    for(let i=0;i<unidades;i++) {
      const x=b(); let cp;
      if(x>0&&x<128) cp=x;
      else if(x>=192&&x<=223){cp=((x&31)<<6)|cont();if(cp!==0&&cp<128)invalid();}
      else if(x>=224&&x<=239){cp=((x&15)<<12)|(cont()<<6)|cont();if(cp<2048)invalid();}
      else invalid();
      s+=String.fromCharCode(cp);
    }
    if(b()!==0)invalid();
    cache.set(id,s);
    return s;
  }
  const tipo=id=>texto(u32(tipos.pos(id)));
  const prefijo='L'+paquete.replaceAll('.','/')+'/';
  const lista=new Set();
  let pasos=0;
  for(let i=0;i<clases.n;i++) {
    const off=clases.pos(i), idClase=u32(off), clase=tipo(idClase);
    if(!clase.startsWith(prefijo)||!clase.endsWith(';'))continue;
    const ini=u32(off+24);
    if(!ini)continue;
    const p={pos:ini};
    const est=uleb(p), instancia=uleb(p), directos=uleb(p), virtuales=uleb(p);
    if(est+instancia>bytes.length/2 || directos+virtuales>metodos.n)invalid();
    for(let k=0;k<est+instancia;k++) {if(++pasos>bytes.length)invalid();uleb(p);uleb(p);}
    for(const cuenta of [directos,virtuales]){
      let id=0;
      for(let k=0;k<cuenta;k++){
        if(++pasos>bytes.length)invalid();
        const delta=uleb(p);
        if(k>0&&!delta)invalid();
        id+=delta; const acceso=uleb(p);
        const codigo=uleb(p), idx=metodos.pos(id);
        if(u16(idx)!==idClase)invalid();
        if(!codigo || (acceso & (0x100|0x400|0x10000)))continue;
        if(codigo%4||!disponible(codigo,16))invalid();
        const nombre=texto(u32(idx+4)), proto=protos.pos(u16(idx+2));
        if(nombre.startsWith('<'))continue;
        const parametros=u32(proto+8);
        let args='';
        if(parametros) {
          if(parametros%4||!disponible(parametros,4))invalid();
          const n=u32(parametros);
          if(n>255||!disponible(parametros+4,n*2))invalid();
          for(let j=0;j<n;j++){
            if(++pasos>bytes.length)invalid();
            args+=tipo(u16(parametros+4+j*2));
            if(args.length>1600)invalid();
          }
        }
        const firma=clase+'/'+nombre+'('+args+')'+tipo(u32(proto+4));
        if(firma.length<=1600 && /^L[^;]+;\/[^(/]+\([^)]*\).+$/.test(firma)) {
          if(lista.has(firma)) invalid();
          lista.add(firma);
        }
        if(lista.size>20000)invalid();
      }
    }
  }
  return [...lista].sort();
}

// Escoge el DEX del método propio sin aceptar cambios en los demás fragmentos
// del APK vivo. El intérprete vuelve a validar la pertenencia y el único cuerpo.
export function dexDeMetodoEnBuild(entradas, paquete, firma, anterior, actual) {
  const esDex = e => !e.dir && /^classes(?:[2-9]|[1-9][0-9]+)?\.dex$/.test(e.ruta);
  const fragmentos=entradas.filter(esDex);
  if (!fragmentos.length || fragmentos.length>32 ||
      !fragmentos.some(e=>e.ruta==='classes.dex') ||
      new Set(fragmentos.map(e=>e.ruta)).size!==fragmentos.length)
    throw Error('No se pudo identificar la estructura DEX de este build.');
  if (fragmentos.some(e=>!e.datos?.length || e.datos.length>2*1024*1024))
    throw Error('No se pueden verificar todos los DEX del build dentro del límite de 2 MiB por fragmento.');
  const candidatos=fragmentos;
  if (candidatos.reduce((total,e)=>total+e.datos.length,0)>16*1024*1024)
    throw Error('Los DEX que se deben inspeccionar superan 16 MiB.');
  const coincidencias=candidatos.filter(e=>
    listarMetodosDex(Uint8Array.from(e.datos),paquete).includes(firma));
  if (coincidencias.length!==1)
    throw Error('Selecciona un método que aparezca en un único DEX del build, de hasta 2 MiB.');
  const elegido=coincidencias[0];
  const otros=huella=>String(huella||'').split('|').filter(f=>f && !f.startsWith(elegido.ruta+':')).sort().join('|');
  if (!anterior || !actual || !anterior.split('|').some(f=>f.startsWith(elegido.ruta+':')) ||
      !actual.split('|').some(f=>f.startsWith(elegido.ruta+':')) || otros(anterior)!==otros(actual))
    throw Error('Cambió otro DEX o el manifiesto de la aplicación abierta.');
  return Uint8Array.from(elegido.datos);
}
