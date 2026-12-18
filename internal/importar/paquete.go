// Package importar brings a version of rendimiento in without internet
// (encargo 122, decision 271 point 3): each release also publishes a
// package, one file signed with the project's release key (internal/firma),
// that a person carries to the platform and imports from the Environment
// page or a folder. The platform checks the signature and every file's sum
// while it reads the package, loads its image into the cluster's registry
// and offers the update as it does for its own builds.
//
// A package is an uncompressed tar (the images in it are compressed
// already):
//
//	SHA256SUMS            first: the sum of every other file
//	SHA256SUMS.sig        second: its Ed25519 signature
//	version.json          the version, its commit and its date
//	NOTAS.md              its notes (the release's cambios/)
//	imagen/               the image of both processors, as an OCI layout
//	deploy/…              the platform's manifests of that version
//	migraciones/…         the database migrations it applies
//	osv/<ecosystem>.zip   dumps of OSV for the mirror at home (encargo 169)
//
// The two first files come before the rest so that a package is checked as
// it streams, without keeping a copy: nothing is used until its own sum
// matches the signed list, and a file the list does not name stops the
// import. A package may carry only some of these: the one with the dumps of
// OSV has no image.
package importar

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/firma"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
)

var M = i18n.M

// The names inside a package.
const (
	Sumas      = "SHA256SUMS"
	Firma      = "SHA256SUMS.sig"
	VersionDoc = "version.json"
	NotasDoc   = "NOTAS.md"
	dirImagen  = "imagen/"
	dirBlobs   = "imagen/blobs/sha256/"
	dirDeploy  = "deploy/"
	dirMigra   = "migraciones/"
	dirOSV     = "osv/"
)

// Extension is how a package's file is named: rendimiento-0.3.0.paquete.
const Extension = ".paquete"

// Bounds on what a package holds besides its image's layers and its dumps.
const (
	maxPequeno  = 1 << 20   // version.json, an OCI index or manifest, an image's config
	maxNotas    = 256 << 10 // NOTAS.md
	maxTexto    = 8 << 20   // deploy/ and migraciones/ together
	maxGuardado = 64 << 20  // small blobs kept to read the image's manifests
	maxArchivos = 20000
)

// Version is version.json: which rendimiento the package brings.
type Version struct {
	Version string    `json:"version"` // 0.3.0, without the v
	SHA     string    `json:"sha"`     // the commit it was built from
	Fecha   time.Time `json:"fecha"`   // when it was built
}

// VolcadoOSV is one dump of OSV the package loaded into the mirror.
type VolcadoOSV struct {
	Ecosistema string `json:"ecosistema"`
	Avisos     int    `json:"avisos"`
}

// Resumen is what a package brought, once it was checked and loaded.
type Resumen struct {
	Version
	Notas string `json:"notas,omitempty"`
	// Digest is the image's index (or manifest) as loaded into the registry;
	// empty when the package has no image.
	Digest      string       `json:"digest,omitempty"`
	Plataformas []string     `json:"plataformas,omitempty"` // linux/amd64, linux/arm64
	Deploy      []string     `json:"deploy,omitempty"`      // the manifests it carries
	Migraciones []string     `json:"migraciones,omitempty"`
	OSV         []VolcadoOSV `json:"osv,omitempty"`
	Archivos    int          `json:"archivos"`
	Bytes       int64        `json:"bytes"`
}

// Destino is where a package's contents go: the cluster's registry and the
// mirror of OSV.
type Destino interface {
	// Blob puts one blob of the image in the registry. r yields exactly size
	// bytes and fails at its end when they do not match digest.
	Blob(ctx context.Context, digest string, size int64, r io.Reader) error
	// Manifiesto puts a manifest or an index, by its digest and, when tag
	// is not empty, under that tag too.
	Manifiesto(ctx context.Context, digest, mediaType string, body []byte, tag string) error
	// OSV loads an ecosystem's dump into the mirror and says how many
	// advisories it has. It must read r to its end before keeping anything:
	// a dump whose sum does not match fails there, at its last read.
	OSV(ctx context.Context, eco string, r io.Reader) (int, error)
}

// ErrNoEsPaquete: the file is not a package of rendimiento.
var ErrNoEsPaquete = errors.New(M("this file is not a package of rendimiento: it does not start with a signed SHA256SUMS"))

// ErrFirma: the package's list of sums was not signed with rendimiento's key.
var ErrFirma = errors.New(M("the package's signature does not check out: it was not signed with rendimiento's release key, and nothing in it was used"))

// errSuma is a file whose bytes do not match the signed list.
type errSuma struct{ nombre string }

func (e errSuma) Error() string {
	return M("%s does not match its sum in the signed SHA256SUMS: the package was changed after it was signed", e.nombre)
}

// Etiqueta is the tag an imported version's image keeps in the registry
// (the nightly cleanup keeps tags that are not a build's).
func Etiqueta(version string) string {
	v := regexp.MustCompile(`[^A-Za-z0-9_.-]`).ReplaceAllString(version, "-")
	if v == "" {
		v = "sin-version"
	}
	if len(v) > 100 {
		v = v[:100]
	}
	return "importada-" + v
}

// Leer checks a package as it streams and passes its contents to d: first
// the signature of SHA256SUMS (publica, or firma.Publica when empty), then
// each file against its sum. The image's manifests go last, once every
// blob they name is in. When it fails, what was already loaded stays (a
// registry's blobs, a dump whose own sum matched), but the version is not
// offered.
func Leer(ctx context.Context, r io.Reader, publica string, d Destino) (*Resumen, error) {
	tr := tar.NewReader(r)
	sumas, err := leerPrimero(tr, Sumas, maxPequeno)
	if err != nil {
		return nil, err
	}
	sig, err := leerPrimero(tr, Firma, 4<<10)
	if err != nil {
		return nil, err
	}
	if err := firma.Revisar(publica, sumas, string(sig)); err != nil {
		if errors.Is(err, firma.ErrSinLlave) {
			return nil, err
		}
		return nil, ErrFirma
	}
	lista, err := LeerSumas(sumas)
	if err != nil {
		return nil, err
	}
	l := &lector{ctx: ctx, d: d, lista: lista, vistos: map[string]bool{}, guardados: map[string][]byte{}}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf(M("the package could not be read: %v"), err)
		}
		if err := l.archivo(h, tr); err != nil {
			return nil, err
		}
	}
	return l.terminar()
}

// leerPrimero reads the next entry, which must be nombre.
func leerPrimero(tr *tar.Reader, nombre string, max int64) ([]byte, error) {
	h, err := tr.Next()
	if err != nil || h.Typeflag != tar.TypeReg || path.Clean(h.Name) != nombre || h.Size > max {
		return nil, ErrNoEsPaquete
	}
	b, err := io.ReadAll(io.LimitReader(tr, max))
	if err != nil {
		return nil, ErrNoEsPaquete
	}
	return b, nil
}

// LeerSumas reads a SHA256SUMS: each file's name and its sum, in hex.
func LeerSumas(b []byte) (map[string]string, error) {
	out := map[string]string{}
	for _, linea := range strings.Split(string(b), "\n") {
		linea = strings.TrimSpace(linea)
		if linea == "" {
			continue
		}
		campos := strings.Fields(linea)
		if len(campos) != 2 || len(campos[0]) != 64 {
			return nil, fmt.Errorf(M("SHA256SUMS has a line that is not a sum and a name: %q"), linea)
		}
		nombre := strings.TrimPrefix(campos[1], "*")
		if !nombreValido(nombre) || nombre == Sumas || nombre == Firma {
			return nil, fmt.Errorf(M("SHA256SUMS names a file a package cannot hold: %q"), nombre)
		}
		if _, err := hex.DecodeString(campos[0]); err != nil {
			return nil, fmt.Errorf(M("SHA256SUMS has a line that is not a sum and a name: %q"), linea)
		}
		if _, ok := out[nombre]; ok {
			return nil, fmt.Errorf(M("SHA256SUMS names %s twice"), nombre)
		}
		out[nombre] = strings.ToLower(campos[0])
	}
	if len(out) == 0 {
		return nil, errors.New(M("SHA256SUMS lists no file"))
	}
	if len(out) > maxArchivos {
		return nil, fmt.Errorf(M("a package holds up to %d files"), maxArchivos)
	}
	return out, nil
}

// nombreValido is a relative path inside the package, with no way out of
// it, under one of the places a package has.
func nombreValido(n string) bool {
	if n == "" || strings.HasPrefix(n, "/") || strings.Contains(n, "\\") || path.Clean(n) != n || strings.HasPrefix(n, "../") || n == ".." {
		return false
	}
	switch {
	case n == VersionDoc, n == NotasDoc:
		return true
	case strings.HasPrefix(n, dirImagen), strings.HasPrefix(n, dirDeploy), strings.HasPrefix(n, dirMigra):
		return true
	case strings.HasPrefix(n, dirOSV):
		_, ok := ecosistemaDe(n)
		return ok
	}
	return false
}

// ecosistemaDe is the ecosystem of osv/<ecosystem>.zip.
func ecosistemaDe(n string) (string, bool) {
	eco, ok := strings.CutSuffix(strings.TrimPrefix(n, dirOSV), ".zip")
	if !ok || eco == "" || strings.Contains(eco, "/") {
		return "", false
	}
	return eco, true
}

// lector keeps what was read of a package.
type lector struct {
	ctx       context.Context
	d         Destino
	lista     map[string]string
	vistos    map[string]bool
	guardados map[string][]byte // small blobs, by digest, for the manifests
	guardado  int
	texto     int
	res       Resumen
	version   *Version
	indice    []byte
	layout    bool
	blobs     map[string]bool
}

func (l *lector) archivo(h *tar.Header, tr *tar.Reader) error {
	switch h.Typeflag {
	case tar.TypeDir:
		return nil
	case tar.TypeReg:
	default:
		return fmt.Errorf(M("the package holds %s, which is not a plain file"), h.Name)
	}
	nombre := path.Clean(h.Name)
	suma, ok := l.lista[nombre]
	if !ok {
		return fmt.Errorf(M("the package holds %s, which its signed SHA256SUMS does not list"), nombre)
	}
	if l.vistos[nombre] {
		return fmt.Errorf(M("the package holds %s twice"), nombre)
	}
	l.vistos[nombre] = true
	l.res.Archivos++
	l.res.Bytes += h.Size
	v := &verificado{r: io.LimitReader(tr, h.Size), h: sha256.New(), suma: suma, nombre: nombre, falta: h.Size}

	switch {
	case strings.HasPrefix(nombre, dirBlobs):
		digest := strings.TrimPrefix(nombre, dirBlobs)
		if digest != suma {
			return fmt.Errorf(M("%s is not named for its sum"), nombre)
		}
		digest = "sha256:" + digest
		var copia *bytes.Buffer
		var r io.Reader = v
		if h.Size <= maxPequeno && l.guardado+int(h.Size) <= maxGuardado {
			copia = &bytes.Buffer{}
			r = io.TeeReader(v, copia)
		}
		if err := l.d.Blob(l.ctx, digest, h.Size, r); err != nil {
			return fmt.Errorf(M("loading %s into the registry: %v"), digest, err)
		}
		// What the registry did not read (it had the blob) is read here,
		// for the copy and the sum.
		if _, err := io.Copy(io.Discard, r); err != nil {
			return err
		}
		if err := v.terminar(); err != nil {
			return err
		}
		if copia != nil {
			l.guardados[digest] = copia.Bytes()
			l.guardado += copia.Len()
		}
		if l.blobs == nil {
			l.blobs = map[string]bool{}
		}
		l.blobs[digest] = true
		return nil
	case strings.HasPrefix(nombre, dirOSV):
		eco, _ := ecosistemaDe(nombre)
		n, err := l.d.OSV(l.ctx, eco, v)
		if err != nil {
			return fmt.Errorf(M("loading the dump of OSV for %s: %v"), eco, err)
		}
		if err := v.terminar(); err != nil {
			return err
		}
		l.res.OSV = append(l.res.OSV, VolcadoOSV{Ecosistema: eco, Avisos: n})
		return nil
	}

	// The rest is small: read whole, then checked.
	max := int64(maxPequeno)
	switch {
	case nombre == NotasDoc:
		max = maxNotas
	case strings.HasPrefix(nombre, dirDeploy), strings.HasPrefix(nombre, dirMigra):
		max = maxTexto - int64(l.texto)
	}
	if h.Size > max {
		return fmt.Errorf(M("%s is larger than a package allows"), nombre)
	}
	b, err := io.ReadAll(v)
	if err != nil {
		return err
	}
	if err := v.terminar(); err != nil {
		return err
	}
	switch {
	case nombre == VersionDoc:
		var ver Version
		if err := json.Unmarshal(b, &ver); err != nil || strings.TrimSpace(ver.Version) == "" {
			return errors.New(M("the package's version.json does not say which version it brings"))
		}
		l.version = &ver
	case nombre == NotasDoc:
		l.res.Notas = string(b)
	case nombre == dirImagen+"index.json":
		l.indice = b
	case nombre == dirImagen+"oci-layout":
		l.layout = true
	case strings.HasPrefix(nombre, dirDeploy):
		l.texto += len(b)
		l.res.Deploy = append(l.res.Deploy, nombre)
	case strings.HasPrefix(nombre, dirMigra):
		l.texto += len(b)
		l.res.Migraciones = append(l.res.Migraciones, strings.TrimPrefix(nombre, dirMigra))
	}
	return nil
}

// terminar checks nothing listed is missing, then puts the image's
// manifests in the registry.
func (l *lector) terminar() (*Resumen, error) {
	var faltan []string
	for n := range l.lista {
		if !l.vistos[n] {
			faltan = append(faltan, n)
		}
	}
	if len(faltan) > 0 {
		sort.Strings(faltan)
		if len(faltan) > 3 {
			faltan = append(faltan[:3], "…")
		}
		return nil, fmt.Errorf(M("the package lacks files its signed SHA256SUMS lists: %s"), strings.Join(faltan, ", "))
	}
	if l.version == nil {
		return nil, errors.New(M("the package's version.json does not say which version it brings"))
	}
	l.res.Version = *l.version
	if l.indice != nil || l.blobs != nil {
		if l.indice == nil || !l.layout {
			return nil, errors.New(M("the package's image is not a whole OCI layout (oci-layout and index.json)"))
		}
		if err := l.imagen(); err != nil {
			return nil, err
		}
	}
	slices.Sort(l.res.Deploy)
	slices.Sort(l.res.Migraciones)
	return &l.res, nil
}

// The media types of an image.
const (
	mtIndiceOCI     = "application/vnd.oci.image.index.v1+json"
	mtManifiestoOCI = "application/vnd.oci.image.manifest.v1+json"
	mtListaDocker   = "application/vnd.docker.distribution.manifest.list.v2+json"
	mtManifDocker   = "application/vnd.docker.distribution.manifest.v2+json"
)

type descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
	Platform  *struct {
		OS           string `json:"os"`
		Architecture string `json:"architecture"`
		Variant      string `json:"variant,omitempty"`
	} `json:"platform,omitempty"`
}

type documento struct {
	MediaType string       `json:"mediaType"`
	Manifests []descriptor `json:"manifests"`
	Config    *descriptor  `json:"config"`
	Layers    []descriptor `json:"layers"`
}

// imagen puts the image's manifests in the registry: each image manifest
// first, then the index that names them, tagged with the version.
func (l *lector) imagen() error {
	var layout documento
	if err := json.Unmarshal(l.indice, &layout); err != nil || len(layout.Manifests) == 0 {
		return errors.New(M("the package's image is not a whole OCI layout (oci-layout and index.json)"))
	}
	if len(layout.Manifests) != 1 {
		return fmt.Errorf(M("the package's image has %d entries in its index.json; it should have one, the image of both processors"), len(layout.Manifests))
	}
	top := layout.Manifests[0]
	if err := l.subirDescriptor(top, Etiqueta(l.version.Version), 0); err != nil {
		return err
	}
	l.res.Digest = top.Digest
	slices.Sort(l.res.Plataformas)
	return nil
}

func (l *lector) subirDescriptor(d descriptor, tag string, hondo int) error {
	body, ok := l.guardados[d.Digest]
	if !ok {
		return fmt.Errorf(M("the package's image lacks %s"), d.Digest)
	}
	var doc documento
	if err := json.Unmarshal(body, &doc); err != nil {
		return fmt.Errorf(M("the package's image has a manifest that cannot be read: %s"), d.Digest)
	}
	mt := d.MediaType
	if mt == "" {
		mt = doc.MediaType
	}
	switch mt {
	case mtIndiceOCI, mtListaDocker:
		if hondo > 0 {
			return errors.New(M("the package's image nests one index in another"))
		}
		for _, m := range doc.Manifests {
			if m.Platform != nil {
				if m.Platform.OS == "unknown" {
					// buildx's attestations: kept, not a platform
				} else {
					p := m.Platform.OS + "/" + m.Platform.Architecture
					if m.Platform.Variant != "" {
						p += "/" + m.Platform.Variant
					}
					if !slices.Contains(l.res.Plataformas, p) {
						l.res.Plataformas = append(l.res.Plataformas, p)
					}
				}
			}
			if err := l.subirDescriptor(m, "", hondo+1); err != nil {
				return err
			}
		}
	case mtManifiestoOCI, mtManifDocker:
		if doc.Config == nil || !l.blobs[doc.Config.Digest] {
			return fmt.Errorf(M("the package's image lacks the config of %s"), d.Digest)
		}
		for _, c := range doc.Layers {
			if !l.blobs[c.Digest] {
				return fmt.Errorf(M("the package's image lacks a layer of %s"), d.Digest)
			}
		}
	default:
		return fmt.Errorf(M("the package's image has a manifest of a kind rendimiento does not load: %s"), mt)
	}
	return l.d.Manifiesto(l.ctx, d.Digest, mt, body, tag)
}

// verificado reads one file of the package and fails at its end when its
// bytes do not match the signed sum.
type verificado struct {
	r io.Reader
	h interface {
		io.Writer
		Sum([]byte) []byte
	}
	suma   string
	nombre string
	falta  int64
	listo  bool
	err    error
}

func (v *verificado) Read(p []byte) (int, error) {
	if v.err != nil {
		return 0, v.err
	}
	n, err := v.r.Read(p)
	v.h.Write(p[:n])
	v.falta -= int64(n)
	if errors.Is(err, io.EOF) {
		v.listo = true
		if v.falta != 0 {
			v.err = fmt.Errorf(M("%s ends before its size: the package is cut short"), v.nombre)
			return n, v.err
		}
		if hex.EncodeToString(v.h.Sum(nil)) != v.suma {
			v.err = errSuma{v.nombre}
			return n, v.err
		}
	}
	return n, err
}

// terminar reads what the destination left and says whether the file
// matched its sum.
func (v *verificado) terminar() error {
	if !v.listo && v.err == nil {
		if _, err := io.Copy(io.Discard, v); err != nil {
			return err
		}
	}
	return v.err
}
