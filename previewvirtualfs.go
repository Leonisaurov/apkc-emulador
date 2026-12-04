package main

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"syscall"

	"github.com/ajinasokan/apkc/nativearm64"
)

const (
	maxVirtualGuestPathBytes     = 4096
	maxVirtualSymlinkTargetBytes = 4096
	maxVirtualGuestGlobMatches   = 128
	maxVirtualGuestGlobBytes     = 64 << 10
)

// filesystemVirtualDalvik exposes only the active guest ROM to Go-native APIs. It never falls back
// to the host filesystem, so a shell opened by an app cannot read the developer machine.
type filesystemVirtualDalvik struct {
	maquina *maquinaDalvik
}

// Glob enumerates only direct children in the active guest ROM. Patterns are limited to one
// directory component so this cannot walk the host filesystem or traverse a guest tree recursively.
func (f filesystemVirtualDalvik) Glob(pattern string) ([]string, error) {
	if f.maquina == nil {
		return nil, fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	if pattern == "" || len(pattern) > maxVirtualGuestPathBytes || strings.IndexByte(pattern, 0) >= 0 || !path.IsAbs(pattern) {
		return nil, fmt.Errorf("glob guest path: %w", fs.ErrInvalid)
	}
	pattern = path.Clean(pattern)
	parentPath, basenamePattern := path.Dir(pattern), path.Base(pattern)
	if basenamePattern == "." || basenamePattern == "/" || strings.ContainsAny(parentPath, "*?[") {
		return nil, fmt.Errorf("glob guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	if !maquina.esRutaPrivadaPropia(parentPath) {
		return nil, fmt.Errorf("glob guest path %q: %w", pattern, fs.ErrPermission)
	}
	parentCanonico, parent, err := maquina.nodoRom(parentPath, true)
	if err != nil {
		return nil, fmt.Errorf("resolve guest glob parent %q: %w", parentPath, err)
	}
	if !maquina.esRutaPrivadaPropia(parentCanonico) {
		return nil, fmt.Errorf("glob guest path %q: %w", pattern, fs.ErrPermission)
	}
	isDirectory := maquina.existeDirectorioPrivado(parentCanonico)
	if parent != nil {
		isDirectory = parent.directorio
	}
	if !isDirectory {
		if parent == nil {
			return nil, fmt.Errorf("resolve guest glob parent %q: %w", parentPath, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("resolve guest glob parent %q: %w", parentPath, syscall.ENOTDIR)
	}
	rom := maquina.romActiva()
	if rom == nil {
		return nil, fmt.Errorf("glob guest path: %w", fs.ErrNotExist)
	}
	node := rom.arbol[rom.canonica(parentCanonico)]
	if node == nil {
		return nil, nil
	}
	matches := make([]string, 0, min(len(node.hijos), maxVirtualGuestGlobMatches))
	bytesUsed := 0
	for _, child := range node.hijos {
		if !maquina.esRutaPrivadaPropia(child) || path.Dir(child) != parentCanonico {
			continue
		}
		matched, matchErr := path.Match(basenamePattern, path.Base(child))
		if matchErr != nil {
			return nil, fmt.Errorf("glob guest path %q: %w", pattern, fs.ErrInvalid)
		}
		if !matched {
			continue
		}
		if len(matches) >= maxVirtualGuestGlobMatches || len(child) > maxVirtualGuestGlobBytes-bytesUsed {
			return nil, fmt.Errorf("glob guest path exceeds result limit: %w", fs.ErrInvalid)
		}
		matches = append(matches, child)
		bytesUsed += len(child)
	}
	sort.Strings(matches)
	return matches, nil
}

func (f filesystemVirtualDalvik) ReadFile(ruta string) ([]byte, error) {
	if f.maquina == nil {
		return nil, fmt.Errorf("guest filesystem is unavailable: %w", fs.ErrNotExist)
	}
	if len(ruta) == 0 || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 {
		return nil, fmt.Errorf("read guest file: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	if !maquina.esRutaPrivadaPropia(ruta) {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrPermission)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrNotExist)
	}
	if nodo.directorio {
		return nil, fmt.Errorf("read guest file %q: %w", ruta, fs.ErrInvalid)
	}
	if nodo.binario {
		if len(nodo.bytes) > nativearm64.MaxVirtualShellSourceBytes {
			return nil, fmt.Errorf("read guest file %q: exceeds %d-byte limit: %w", ruta,
				nativearm64.MaxVirtualShellSourceBytes, nativearm64.ErrVirtualShellSourceTooLarge)
		}
		return append([]byte(nil), nodo.bytes...), nil
	}
	if len(nodo.contenido) > nativearm64.MaxVirtualShellSourceBytes {
		return nil, fmt.Errorf("read guest file %q: exceeds %d-byte limit: %w", ruta,
			nativearm64.MaxVirtualShellSourceBytes, nativearm64.ErrVirtualShellSourceTooLarge)
	}
	return []byte(nodo.contenido), nil
}

// Stat follows the final symlink like shell tests and executable dispatch. Callers can inspect only
// paths inside the owning app package, including links whose resolved target remains in the package.
func (f filesystemVirtualDalvik) Stat(ruta string) (nativearm64.VirtualPathInfo, error) {
	if f.maquina == nil {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path: %w", fs.ErrNotExist)
	}
	if len(ruta) == 0 || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	// Android root is modeled as an empty directory so guest scripts may `cd /`. This metadata-only
	// sentinel does not grant reads, globbing, or mutations outside the app-private ROM.
	if ruta == "/" {
		return nativearm64.VirtualPathInfo{IsDir: true, IsExecutable: true}, nil
	}
	if !maquina.esRutaPrivadaPropia(ruta) {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, fs.ErrPermission)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil {
		if maquina.existeDirectorioPrivado(canonica) {
			return nativearm64.VirtualPathInfo{IsDir: true, IsExecutable: true}, nil
		}
		return nativearm64.VirtualPathInfo{}, fmt.Errorf("stat guest path %q: %w", ruta, fs.ErrNotExist)
	}
	return nativearm64.VirtualPathInfo{IsDir: nodo.directorio, IsExecutable: nodo.modo&0100 != 0}, nil
}

// ChmodOwnerExecute adds only S_IXUSR to an existing file in the active app's private ROM. chmod
// follows the final symlink, but refuses a link whose resolved target leaves the app package.
func (f filesystemVirtualDalvik) ChmodOwnerExecute(ruta string) error {
	if f.maquina == nil {
		return fmt.Errorf("chmod guest path: %w", fs.ErrNotExist)
	}
	if ruta == "" || len(ruta) > maxVirtualGuestPathBytes || strings.IndexByte(ruta, 0) >= 0 || !path.IsAbs(ruta) {
		return fmt.Errorf("chmod guest path: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	ruta = path.Clean(ruta)
	if !maquina.esRutaPrivadaPropia(ruta) {
		return fmt.Errorf("chmod guest path %q: %w", ruta, fs.ErrPermission)
	}
	canonica, nodo, err := maquina.nodoRom(ruta, true)
	if err != nil {
		return fmt.Errorf("resolve chmod guest path %q: %w", ruta, err)
	}
	if !maquina.esRutaPrivadaPropia(canonica) {
		return fmt.Errorf("chmod guest path %q: %w", ruta, fs.ErrPermission)
	}
	if nodo == nil {
		return fmt.Errorf("chmod guest path %q: %w", ruta, fs.ErrNotExist)
	}
	if nodo.directorio {
		return fmt.Errorf("chmod guest path %q: %w", ruta, syscall.EISDIR)
	}
	nodo.modo |= 0100
	if rom := maquina.romActiva(); rom != nil {
		rom.modificada = true
	}
	return nil
}

// Symlink creates a link only in the owning app's active virtual ROM. The parent must already
// exist, the final component is checked without following it, and the target remains verbatim so
// relative links are resolved later by nodoRom against the link's parent directory.
func (f filesystemVirtualDalvik) Symlink(target, linkpath string) error {
	if f.maquina == nil {
		return fmt.Errorf("create guest symlink: %w", fs.ErrNotExist)
	}
	if target == "" || len(target) > maxVirtualSymlinkTargetBytes || strings.IndexByte(target, 0) >= 0 ||
		linkpath == "" || len(linkpath) > maxVirtualGuestPathBytes || strings.IndexByte(linkpath, 0) >= 0 ||
		!path.IsAbs(linkpath) {
		return fmt.Errorf("create guest symlink: %w", fs.ErrInvalid)
	}
	maquina := f.maquina
	base := path.Clean(maquina.baseDatosPrivados())
	rom := maquina.romActiva()
	if rom == nil {
		return fmt.Errorf("create guest symlink: %w", fs.ErrNotExist)
	}
	linkpath = path.Clean(linkpath)
	if base == "." || base == "/" || !maquina.esRutaPrivadaPropia(linkpath) {
		return fmt.Errorf("create guest symlink %q: %w", linkpath, fs.ErrPermission)
	}

	parentPath := path.Dir(linkpath)
	parentCanonico, parent, err := maquina.nodoRom(parentPath, true)
	if err != nil {
		return fmt.Errorf("resolve guest symlink parent %q: %w", parentPath, err)
	}
	if !maquina.esRutaPrivadaPropia(parentCanonico) {
		return fmt.Errorf("create guest symlink %q: %w", linkpath, fs.ErrPermission)
	}
	parentDirectorio := maquina.existeDirectorioPrivado(parentCanonico)
	if parent != nil {
		parentDirectorio = parent.directorio
	}
	if !parentDirectorio {
		if parent == nil {
			return fmt.Errorf("create guest symlink parent %q: %w", parentPath, fs.ErrNotExist)
		}
		return fmt.Errorf("create guest symlink parent %q: %w", parentPath, syscall.ENOTDIR)
	}

	linkCanonico := path.Join(parentCanonico, path.Base(linkpath))
	if len(linkCanonico) > maxVirtualGuestPathBytes {
		return fmt.Errorf("create guest symlink: %w", fs.ErrInvalid)
	}
	if !maquina.esRutaPrivadaPropia(linkCanonico) {
		return fmt.Errorf("create guest symlink %q: %w", linkpath, fs.ErrPermission)
	}
	_, existente, err := maquina.nodoRom(linkCanonico, false)
	if err != nil {
		return fmt.Errorf("inspect guest symlink path %q: %w", linkCanonico, err)
	}
	if existente != nil || maquina.existeDirectorioPrivado(linkCanonico) {
		return fmt.Errorf("create guest symlink %q: %w", linkCanonico, fs.ErrExist)
	}

	rom.pone(linkCanonico, false, "")
	nodo := rom.arbol[rom.canonica(linkCanonico)]
	if nodo == nil {
		return fmt.Errorf("create guest symlink %q: %w", linkCanonico, fs.ErrInvalid)
	}
	nodo.enlace = target
	nodo.modo = 0777
	rom.modificada = true
	return nil
}
