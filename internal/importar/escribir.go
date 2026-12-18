package importar

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/firma"
)

// Fuente is one file to put in a package.
type Fuente struct {
	Nombre string // its name inside the package
	Abrir  func() (io.ReadCloser, error)
}

// DeBytes is a file given whole.
func DeBytes(nombre string, b []byte) Fuente {
	return Fuente{Nombre: nombre, Abrir: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(string(b))), nil }}
}

// DeArchivo is a file on disk.
func DeArchivo(nombre, ruta string) Fuente {
	return Fuente{Nombre: nombre, Abrir: func() (io.ReadCloser, error) { return os.Open(ruta) }}
}

// DeCarpeta is every plain file under dir, named under prefijo.
func DeCarpeta(prefijo, dir string) ([]Fuente, error) {
	var out []Fuente
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			if d.IsDir() {
				return nil
			}
			return fmt.Errorf("%s is not a plain file", p)
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out = append(out, DeArchivo(path.Join(prefijo, filepath.ToSlash(rel)), p))
		return nil
	})
	return out, err
}

// Escribir writes a package of fuentes to w, signed with privada (the
// release key, base64): it reads each file twice, once for SHA256SUMS and
// once to write it, so the list and its signature go first.
func Escribir(w io.Writer, privada string, fuentes []Fuente) error {
	sort.Slice(fuentes, func(i, j int) bool { return fuentes[i].Nombre < fuentes[j].Nombre })
	type hecho struct {
		suma string
		tam  int64
	}
	hechos := make([]hecho, len(fuentes))
	var sumas strings.Builder
	for i, f := range fuentes {
		if !nombreValido(f.Nombre) {
			return fmt.Errorf("a package cannot hold %q", f.Nombre)
		}
		if i > 0 && fuentes[i-1].Nombre == f.Nombre {
			return fmt.Errorf("%s is given twice", f.Nombre)
		}
		rc, err := f.Abrir()
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(h, rc)
		rc.Close()
		if err != nil {
			return err
		}
		hechos[i] = hecho{hex.EncodeToString(h.Sum(nil)), n}
		if strings.HasPrefix(f.Nombre, dirBlobs) && strings.TrimPrefix(f.Nombre, dirBlobs) != hechos[i].suma {
			return fmt.Errorf("%s is not named for its sum", f.Nombre)
		}
		fmt.Fprintf(&sumas, "%s  %s\n", hechos[i].suma, f.Nombre)
	}
	if len(fuentes) == 0 {
		return errors.New("a package needs at least version.json")
	}
	sig, err := firma.Firmar(privada, []byte(sumas.String()))
	if err != nil {
		return err
	}
	tw := tar.NewWriter(w)
	escribir := func(nombre string, tam int64, r io.Reader) error {
		if err := tw.WriteHeader(&tar.Header{Name: nombre, Mode: 0o644, Size: tam, Typeflag: tar.TypeReg, ModTime: time.Unix(0, 0), Format: tar.FormatPAX}); err != nil {
			return err
		}
		n, err := io.Copy(tw, r)
		if err == nil && n != tam {
			err = fmt.Errorf("%s changed while it was written", nombre)
		}
		return err
	}
	if err := escribir(Sumas, int64(sumas.Len()), strings.NewReader(sumas.String())); err != nil {
		return err
	}
	if err := escribir(Firma, int64(len(sig)+1), strings.NewReader(sig+"\n")); err != nil {
		return err
	}
	for i, f := range fuentes {
		rc, err := f.Abrir()
		if err != nil {
			return err
		}
		h := sha256.New()
		err = escribir(f.Nombre, hechos[i].tam, io.TeeReader(rc, h))
		rc.Close()
		if err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != hechos[i].suma {
			return fmt.Errorf("%s changed while it was written", f.Nombre)
		}
	}
	return tw.Close()
}
