package importar

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The states of an import.
const (
	Pendiente  = "pendiente"  // waiting for the control service
	Importando = "importando" // being read
	Lista      = "lista"      // checked and loaded: offered to update
	Fallo      = "fallo"      // refused or failed, with why
)

// Where a package came from.
const (
	Subida  = "subida"  // uploaded in pieces from the Environment page
	Carpeta = "carpeta" // put in IMPORTAR_DIR
)

// Importacion is one package, imported or being imported.
type Importacion struct {
	ID      int64     `json:"id"`
	Origen  string    `json:"origen"`
	Archivo string    `json:"archivo,omitempty"` // its name in the folder
	Por     string    `json:"por,omitempty"`     // who uploaded it
	Estado  string    `json:"estado"`
	Error   string    `json:"error,omitempty"`
	Imagen  string    `json:"imagen,omitempty"` // <registry>/<repo>@sha256:…
	Creada  time.Time `json:"creada"`
	Hecha   time.Time `json:"hecha,omitzero"`
	// Resumen is what it brought, once it is Lista.
	Resumen *Resumen `json:"resumen,omitempty"`
}

// Store is what importing needs of the platform's database.
type Store interface {
	// TomarImportacion takes the oldest import waiting (ok false when none
	// waits), marking an import left Importando too long as failed first.
	TomarImportacion(ctx context.Context) (*Importacion, bool, error)
	// PartesImportacion reads the uploaded package, its pieces in order.
	PartesImportacion(ctx context.Context) io.Reader
	TerminarImportacion(ctx context.Context, id int64, imagen string, r *Resumen) error
	FalloImportacion(ctx context.Context, id int64, porque string, r *Resumen) error
	// ImportacionDeCarpeta records a file found in the folder, once for each
	// name, size and time: true when it is new and now waits.
	ImportacionDeCarpeta(ctx context.Context, archivo string, tam int64, mod time.Time) (bool, error)
}

// Importador reads the packages people upload or put in the folder, one at
// a time: the control service runs it.
type Importador struct {
	Store Store
	// Registro is where images go; nil refuses a package with an image.
	Registro *Registro
	// CargarOSV loads a dump into the mirror of OSV (nil refuses a package
	// with dumps). It reads r to its end before keeping anything.
	CargarOSV func(ctx context.Context, eco, por string, r io.Reader) (int, error)
	// Dir is IMPORTAR_DIR: the folder whose packages import by themselves.
	Dir string
	// Publica is the key packages are checked with ("": firma.Publica).
	Publica string
	Log     *slog.Logger
}

// Run looks for packages every 15 seconds until ctx ends.
func (im *Importador) Run(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		im.Buscar(ctx)
		im.ImportarPendientes(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Buscar records the packages in the folder that are new: a file of the
// same name changed (another size or time) is imported again.
func (im *Importador) Buscar(ctx context.Context) {
	if im.Dir == "" {
		return
	}
	entradas, err := os.ReadDir(im.Dir)
	if err != nil {
		im.Log.Warn("importing versions: reading the folder", "dir", im.Dir, "err", err)
		return
	}
	sort.Slice(entradas, func(i, j int) bool { return entradas[i].Name() < entradas[j].Name() })
	for _, e := range entradas {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), Extension) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		// A file still being copied changes size: wait until it rests.
		if time.Since(info.ModTime()) < 30*time.Second {
			continue
		}
		nueva, err := im.Store.ImportacionDeCarpeta(ctx, e.Name(), info.Size(), info.ModTime())
		if err != nil {
			im.Log.Warn("importing versions: recording a package of the folder", "file", e.Name(), "err", err)
			return
		}
		if nueva {
			im.Log.Info("importing versions: a package in the folder", "file", e.Name(), "bytes", info.Size())
		}
	}
}

// ImportarPendientes imports every package that waits.
func (im *Importador) ImportarPendientes(ctx context.Context) {
	for ctx.Err() == nil {
		imp, ok, err := im.Store.TomarImportacion(ctx)
		if err != nil {
			im.Log.Warn("importing versions: looking for packages", "err", err)
			return
		}
		if !ok {
			return
		}
		inicio := time.Now()
		res, imagen, err := im.Importar(ctx, imp)
		if err != nil {
			im.Log.Warn("importing versions: a package was not imported", "id", imp.ID, "from", imp.Origen, "file", imp.Archivo, "err", err)
			if err := im.Store.FalloImportacion(context.WithoutCancel(ctx), imp.ID, err.Error(), res); err != nil {
				im.Log.Warn("importing versions: recording a failed import", "id", imp.ID, "err", err)
			}
			continue
		}
		if err := im.Store.TerminarImportacion(ctx, imp.ID, imagen, res); err != nil {
			im.Log.Warn("importing versions: recording an import", "id", imp.ID, "err", err)
			continue
		}
		im.Log.Info("importing versions: package imported", "id", imp.ID, "version", res.Version.Version, "image", imagen,
			"platforms", strings.Join(res.Plataformas, ","), "osv", len(res.OSV), "by", imp.Por, "took", time.Since(inicio).Round(time.Second))
	}
}

// Importar reads one package: its image's reference when it has one.
func (im *Importador) Importar(ctx context.Context, imp *Importacion) (*Resumen, string, error) {
	var r io.Reader
	switch imp.Origen {
	case Subida:
		r = im.Store.PartesImportacion(ctx)
	case Carpeta:
		if im.Dir == "" || imp.Archivo != filepath.Base(imp.Archivo) {
			return nil, "", errors.New(M("the folder of packages (IMPORTAR_DIR) is not set on the control service"))
		}
		f, err := os.Open(filepath.Join(im.Dir, imp.Archivo))
		if err != nil {
			return nil, "", fmt.Errorf(M("the package is no longer in the folder: %v"), err)
		}
		defer f.Close()
		r = f
	default:
		return nil, "", fmt.Errorf("unknown origin %q", imp.Origen)
	}
	d := &destino{im: im, por: imp.Por}
	res, err := Leer(ctx, r, im.Publica, d)
	if err != nil {
		return res, "", err
	}
	var imagen string
	if res.Digest != "" {
		imagen = im.Registro.Imagen(res.Digest)
	}
	return res, imagen, nil
}

// destino sends a package's contents where they go.
type destino struct {
	im  *Importador
	por string
}

func (d *destino) Blob(ctx context.Context, digest string, size int64, r io.Reader) error {
	if d.im.Registro == nil {
		return errors.New(M("this platform has no registry to load images into (REGISTRY)"))
	}
	return d.im.Registro.Blob(ctx, digest, size, r)
}

func (d *destino) Manifiesto(ctx context.Context, digest, mediaType string, body []byte, tag string) error {
	if d.im.Registro == nil {
		return errors.New(M("this platform has no registry to load images into (REGISTRY)"))
	}
	return d.im.Registro.Manifiesto(ctx, digest, mediaType, body, tag)
}

func (d *destino) OSV(ctx context.Context, eco string, r io.Reader) (int, error) {
	if d.im.CargarOSV == nil {
		return 0, errors.New(M("this platform has no mirror of OSV to load dumps into"))
	}
	por := d.por
	if por == "" {
		por = M("a package")
	}
	return d.im.CargarOSV(ctx, eco, por, r)
}
