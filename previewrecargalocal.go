package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"path"
	"strings"
)

const limiteRecargaLocal = 16 << 20
const limiteInfladoRecargaLocal = 64 << 20

// Compare bytes, not just names, CRCs or signatures. Only compiled Android
// resources and APK signature files may differ; assets, native libraries,
// manifest and every DEX remain bound to the running code.
func huellasCodigoRecargaLocal(datos []byte) (map[string][32]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		return nil, fmt.Errorf("APK inválida")
	}
	res := map[string][32]byte{}
	vistos := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		if len(vistos) >= 16384 || f.UncompressedSize64 > limiteInfladoRecargaLocal-total {
			return nil, fmt.Errorf("APK demasiado grande para actualizar en caliente")
		}
		total += f.UncompressedSize64
		nombre := strings.TrimSuffix(f.Name, "/")
		if nombre == "." || nombre == ".." || strings.HasPrefix(nombre, "../") || strings.HasPrefix(nombre, "/") ||
			strings.ContainsAny(nombre, "\\:\x00") || path.Clean(nombre) != nombre || vistos[nombre] {
			return nil, fmt.Errorf("APK con rutas ambiguas")
		}
		vistos[nombre] = true
		if f.FileInfo().IsDir() {
			continue
		}
		sig := strings.HasPrefix(nombre, "META-INF/") && !strings.Contains(strings.TrimPrefix(nombre, "META-INF/"), "/") &&
			(nombre == "META-INF/MANIFEST.MF" || strings.HasSuffix(nombre, ".SF") ||
				strings.HasSuffix(nombre, ".RSA") || strings.HasSuffix(nombre, ".DSA") || strings.HasSuffix(nombre, ".EC"))
		h := sha256.New()
		if nombre != "resources.arsc" && !strings.HasPrefix(nombre, "res/") && !sig {
			r, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("APK ilegible")
			}
			n, err := io.Copy(h, io.LimitReader(r, int64(f.UncompressedSize64)+1))
			r.Close()
			if err != nil || uint64(n) != f.UncompressedSize64 {
				return nil, fmt.Errorf("APK con datos truncados o tamaño incorrecto")
			}
			res[nombre] = [32]byte(h.Sum(nil))
		}
	}
	if _, ok := res["AndroidManifest.xml"]; !ok {
		return nil, fmt.Errorf("APK sin manifiesto")
	}
	if _, ok := res["classes.dex"]; !ok {
		return nil, fmt.Errorf("APK sin classes.dex")
	}
	return res, nil
}

func validaRecargaLocal(actual, nueva []byte) error {
	if len(nueva) == 0 || len(nueva) > limiteRecargaLocal {
		return fmt.Errorf("selecciona una APK reconstruida de hasta 16 MiB")
	}
	a, err := huellasCodigoRecargaLocal(actual)
	if err != nil {
		return err
	}
	b, err := huellasCodigoRecargaLocal(nueva)
	if err != nil {
		return err
	}
	if len(a) != len(b) {
		return fmt.Errorf("cambió el código, el manifiesto o un archivo que no es de recursos")
	}
	for k, v := range a {
		if b[k] != v {
			return fmt.Errorf("cambió el código, el manifiesto o un archivo que no es de recursos")
		}
	}
	return nil
}
