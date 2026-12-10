// Adaptador de memoria para pruebas; NO es OPFS ni persiste al cerrar el worker.
function crearRaizVolatil(limite = 256 * 1024 * 1024) {
  let total = 0;
  const error = (name, msg) => new DOMException(msg, name);
  const validar = n => { if (typeof n !== 'string' || !n || n === '.' || n === '..' || /[/\\\0]/.test(n)) throw new TypeError('Nombre inválido'); };
  function fichero(name) {
    let bytes = new Uint8Array(0), mtime = Date.now(), abierto = false;
    const resize = size => {
      if (!Number.isSafeInteger(size) || size < 0) throw new RangeError('Tamaño inválido');
      if (total - bytes.length + size > limite) throw error('QuotaExceededError','Cuota volátil');
      if (size !== bytes.length) { const next = new Uint8Array(size); next.set(bytes.subarray(0,size)); total += size - bytes.length; bytes = next; }
    };
    return {kind:'file',name, async getFile(){return new File([bytes],name,{lastModified:mtime});},
      async createSyncAccessHandle(){
        if(abierto)throw error('NoModificationAllowedError','Handle ocupado'); abierto=true; let cerrado=false;
        const check=()=>{if(cerrado)throw error('InvalidStateError','Handle cerrado');};
        const offset=at=>{if(!Number.isSafeInteger(at)||at<0)throw new RangeError('Offset inválido');return at;};
        return {getSize(){check();return bytes.length;},read(out,{at=0}={}){check();const b=bytes.subarray(offset(at),at+out.byteLength);out.set(b);return b.length;},
          write(input,{at=0}={}){check();offset(at);if(at+input.byteLength>bytes.length)resize(at+input.byteLength);bytes.set(input,at);mtime=Date.now();return input.byteLength;},
          truncate(n){check();resize(n);mtime=Date.now();},flush(){check();},close(){if(!cerrado){cerrado=true;abierto=false;}}};
      }, _busy:()=>abierto,_drop(){total-=bytes.length;bytes=new Uint8Array(0);}};
  }
  function directorio(name) {
    const entries=new Map();
    const obtener=(n,kind,create)=>{validar(n);let h=entries.get(n);if(!h){if(!create)throw error('NotFoundError',n);h=kind==='file'?fichero(n):directorio(n);entries.set(n,h);}if(h.kind!==kind)throw error('TypeMismatchError',n);return h;};
    return {kind:'directory',name,async getFileHandle(n,{create=false}={}){return obtener(n,'file',create);},async getDirectoryHandle(n,{create=false}={}){return obtener(n,'directory',create);},async *entries(){yield* entries;},
      async removeEntry(n,{recursive=false}={}){validar(n);const h=entries.get(n);if(!h)throw error('NotFoundError',n);if(h._busy())throw error('NoModificationAllowedError','Handle ocupado');if(h.kind==='directory'&&h._size()&&!recursive)throw error('InvalidModificationError','Directorio no vacío');h._drop();entries.delete(n);},
      _size:()=>entries.size,_busy:()=>[...entries.values()].some(h=>h._busy()),_drop(){for(const h of entries.values())h._drop();entries.clear();}};
  }
  return directorio('');
}
