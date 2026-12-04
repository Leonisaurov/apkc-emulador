package main

import (
	"fmt"
	"io/fs"
)

// filesystemVirtualDalvik exposes only the active guest ROM to Go-native APIs. It never falls back
// to the host filesystem, so a shell opened by an app cannot read the developer machine.
type filesystemVirtualDalvik struct {
	maquina *maquinaDalvik
}

func (f filesystemVirtualDalvik) ReadFile(ruta string) ([]byte, error) {
	if f.maquina == nil {
		return nil, fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	_, nodo, err := f.maquina.nodoRom(ruta, true)
	if err != nil {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, err)
	}
	if nodo == nil {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrNotExist)
	}
	if nodo.directorio {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrInvalid)
	}
	contenido := []byte(nodo.contenido)
	if nodo.binario {
		contenido = nodo.bytes
	}
	return append([]byte(nil), contenido...), nil
}
