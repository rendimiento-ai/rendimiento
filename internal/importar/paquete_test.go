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
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/firma"
)

// llaves is a release key pair for the tests (the real one lives only in
// GitHub's secrets).
func llaves(t *testing.T) (privada, publica string) {
	t.Helper()
	privada, publica, err := firma.Nueva()
	if err != nil {
		t.Fatal(err)
	}
	return privada, publica
}

func sumaDe(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// imagenOCI is a small image of two processors, as buildx writes it with
// --output type=oci: each blob by its sum, and index.json naming the index.
func imagenOCI(t *testing.T) (fuentes []Fuente, indice string) {
	t.Helper()
	blob := func(b []byte) (string, int) {
		d := sumaDe(b)
		fuentes = append(fuentes, DeBytes("imagen/blobs/sha256/"+d, b))
		return "sha256:" + d, len(b)
	}
	capa, capaN := blob([]byte("a layer of rendimiento, compressed"))
	var manifiestos []map[string]any
	for _, arch := range []string{"amd64", "arm64"} {
		cfg, cfgN := blob([]byte(`{"architecture":"` + arch + `","os":"linux"}`))
		m, _ := json.Marshal(map[string]any{
			"schemaVersion": 2, "mediaType": mtManifiestoOCI,
			"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": cfg, "size": cfgN},
			"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar+gzip", "digest": capa, "size": capaN}},
		})
		d, n := blob(m)
		manifiestos = append(manifiestos, map[string]any{"mediaType": mtManifiestoOCI, "digest": d, "size": n,
			"platform": map[string]string{"os": "linux", "architecture": arch}})
	}
	idx, _ := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": mtIndiceOCI, "manifests": manifiestos})
	indice, idxN := blob(idx)
	layout, _ := json.Marshal(map[string]any{"schemaVersion": 2, "manifests": []any{map[string]any{"mediaType": mtIndiceOCI, "digest": indice, "size": idxN}}})
	fuentes = append(fuentes, DeBytes("imagen/index.json", layout), DeBytes("imagen/oci-layout", []byte(`{"imageLayoutVersion":"1.0.0"}`)))
	return fuentes, indice
}

func versionDoc(v string) Fuente {
	b, _ := json.Marshal(Version{Version: v, SHA: "abc1234", Fecha: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)})
	return DeBytes(VersionDoc, b)
}

// paquete is a whole package of version 0.3.0.
func paquete(t *testing.T, privada string, mas ...Fuente) (*bytes.Buffer, string) {
	t.Helper()
	fuentes, indice := imagenOCI(t)
	fuentes = append(fuentes, versionDoc("0.3.0"), DeBytes(NotasDoc, []byte("- **Updates:** a version imports without internet.\n")),
		DeBytes("deploy/base/rendimiento.yaml", []byte("kind: Deployment\n")), DeBytes("migraciones/0111_importar.sql", []byte("SELECT 1;\n")))
	fuentes = append(fuentes, mas...)
	var buf bytes.Buffer
	if err := Escribir(&buf, privada, fuentes); err != nil {
		t.Fatal(err)
	}
	return &buf, indice
}

// registroFalso is the distribution API, enough of it to take an image.
type registroFalso struct {
	mu         sync.Mutex
	blobs      map[string][]byte
	manifestos map[string][]byte // by digest and by tag
	subidas    int
}

func nuevoRegistro(t *testing.T) (*registroFalso, *Registro) {
	t.Helper()
	f := &registroFalso{blobs: map[string][]byte{}, manifestos: map[string][]byte{}}
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "https://")
	return f, &Registro{Host: host, Repo: "rendimiento", HTTP: srv.Client()}
}

func (f *registroFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/v2/rendimiento/")
	switch {
	case r.Method == http.MethodHead && strings.HasPrefix(p, "blobs/"):
		if _, ok := f.blobs[strings.TrimPrefix(p, "blobs/")]; ok {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodPost && p == "blobs/uploads/":
		f.subidas++
		w.Header().Set("Location", fmt.Sprintf("/v2/rendimiento/blobs/uploads/%d?_state=x", f.subidas))
		w.WriteHeader(http.StatusAccepted)
	case r.Method == http.MethodPut && strings.HasPrefix(p, "blobs/uploads/"):
		b, err := io.ReadAll(r.Body)
		d := r.URL.Query().Get("digest")
		if err != nil || "sha256:"+sumaDe(b) != d {
			http.Error(w, "digest invalid", http.StatusBadRequest)
			return
		}
		f.blobs[d] = b
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodPut && strings.HasPrefix(p, "manifests/"):
		b, _ := io.ReadAll(r.Body)
		ref := strings.TrimPrefix(p, "manifests/")
		var doc documento
		_ = json.Unmarshal(b, &doc)
		// Like distribution: a manifest's blobs, and an index's manifests, must be in.
		if doc.Config != nil {
			if _, ok := f.blobs[doc.Config.Digest]; !ok {
				http.Error(w, "blob unknown", http.StatusBadRequest)
				return
			}
		}
		for _, m := range doc.Manifests {
			if _, ok := f.manifestos[m.Digest]; !ok {
				http.Error(w, "manifest unknown", http.StatusBadRequest)
				return
			}
		}
		f.manifestos[ref] = b
		w.Header().Set("Docker-Content-Digest", "sha256:"+sumaDe(b))
		w.WriteHeader(http.StatusCreated)
	default:
		http.NotFound(w, r)
	}
}

// osvFalso takes dumps: it reads each whole, as the mirror does.
type destinoPrueba struct {
	*Registro
	osv map[string]int
}

func (d *destinoPrueba) OSV(_ context.Context, eco string, r io.Reader) (int, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	if d.osv == nil {
		d.osv = map[string]int{}
	}
	d.osv[eco] = len(b)
	return strings.Count(string(b), "aviso"), nil
}

func TestPaqueteEntero(t *testing.T) {
	priv, pub := llaves(t)
	reg, cli := nuevoRegistro(t)
	buf, indice := paquete(t, priv, DeBytes("osv/Go.zip", []byte("aviso aviso aviso")))
	d := &destinoPrueba{Registro: cli}
	res, err := Leer(context.Background(), buf, pub, d)
	if err != nil {
		t.Fatal(err)
	}
	if res.Version.Version != "0.3.0" || res.SHA != "abc1234" || res.Digest != indice {
		t.Errorf("resumen = %+v, want 0.3.0 abc1234 %s", res, indice)
	}
	if !slices.Equal(res.Plataformas, []string{"linux/amd64", "linux/arm64"}) {
		t.Errorf("plataformas = %v", res.Plataformas)
	}
	if !slices.Equal(res.Deploy, []string{"deploy/base/rendimiento.yaml"}) || !slices.Equal(res.Migraciones, []string{"0111_importar.sql"}) {
		t.Errorf("deploy %v, migraciones %v", res.Deploy, res.Migraciones)
	}
	if !strings.Contains(res.Notas, "imports without internet") {
		t.Errorf("notas = %q", res.Notas)
	}
	if len(res.OSV) != 1 || res.OSV[0] != (VolcadoOSV{Ecosistema: "Go", Avisos: 3}) {
		t.Errorf("osv = %+v", res.OSV)
	}
	if _, ok := reg.manifestos[indice]; !ok {
		t.Error("the index is not in the registry by its digest")
	}
	if _, ok := reg.manifestos["importada-0.3.0"]; !ok {
		t.Error("the index is not in the registry under importada-0.3.0")
	}
	if len(reg.blobs) != 6 { // a layer, two configs, two manifests, the index
		t.Errorf("registry has %d blobs, want 6", len(reg.blobs))
	}
	if got := cli.Imagen(res.Digest); got != cli.Host+"/rendimiento@"+indice {
		t.Errorf("Imagen = %s", got)
	}

	// Imported again: the registry has every blob, and nothing is uploaded twice.
	antes := reg.subidas
	buf2, _ := paquete(t, priv)
	if _, err := Leer(context.Background(), buf2, pub, &destinoPrueba{Registro: cli}); err != nil {
		t.Fatal(err)
	}
	if reg.subidas != antes {
		t.Errorf("imported again it uploaded %d blobs, want none", reg.subidas-antes)
	}
}

// entradas reads a package's files, to change one in a test.
type entrada struct {
	nombre string
	datos  []byte
}

func entradasDe(t *testing.T, b []byte) []entrada {
	t.Helper()
	tr := tar.NewReader(bytes.NewReader(b))
	var out []entrada
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		d, _ := io.ReadAll(tr)
		out = append(out, entrada{h.Name, d})
	}
}

func tarDe(t *testing.T, es []entrada) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range es {
		if err := tw.WriteHeader(&tar.Header{Name: e.nombre, Mode: 0o644, Size: int64(len(e.datos)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write(e.datos)
	}
	tw.Close()
	return &buf
}

func TestPaqueteFirmaMala(t *testing.T) {
	priv, _ := llaves(t)
	_, otra := llaves(t)
	reg, cli := nuevoRegistro(t)
	buf, _ := paquete(t, priv)
	_, err := Leer(context.Background(), buf, otra, &destinoPrueba{Registro: cli})
	if !errors.Is(err, ErrFirma) {
		t.Fatalf("err = %v, want ErrFirma", err)
	}
	if len(reg.blobs) != 0 || reg.subidas != 0 {
		t.Errorf("a package with a bad signature uploaded %d blobs", len(reg.blobs))
	}
}

func TestPaqueteCambiado(t *testing.T) {
	priv, pub := llaves(t)
	cases := map[string]struct {
		cambiar func([]entrada) []entrada
		quiere  string
	}{
		"notes changed after signing": {func(es []entrada) []entrada {
			for i := range es {
				if es[i].nombre == NotasDoc {
					es[i].datos = []byte("- something else\n")
				}
			}
			return es
		}, "does not match its sum"},
		"a layer changed after signing": {func(es []entrada) []entrada {
			for i := range es {
				if strings.HasPrefix(es[i].nombre, dirBlobs) && strings.Contains(string(es[i].datos), "a layer") {
					es[i].datos = []byte("a layer of something else!!!!!!!!!!")
				}
			}
			return es
		}, "loading sha256:"},
		"a file the list does not name": {func(es []entrada) []entrada {
			return append(es, entrada{"deploy/extra.yaml", []byte("kind: Secret\n")})
		}, "does not list"},
		"a file the list names is missing": {func(es []entrada) []entrada {
			return slices.DeleteFunc(es, func(e entrada) bool { return e.nombre == "deploy/base/rendimiento.yaml" })
		}, "lacks files"},
		"the list after the files": {func(es []entrada) []entrada {
			return append(es[2:], es[0], es[1])
		}, "not a package of rendimiento"},
		"a dump changed after signing": {func(es []entrada) []entrada {
			return append(es, entrada{"osv/npm.zip", []byte("aviso")})
		}, "does not list"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, cli := nuevoRegistro(t)
			buf, _ := paquete(t, priv)
			cambiado := tarDe(t, c.cambiar(entradasDe(t, buf.Bytes())))
			_, err := Leer(context.Background(), cambiado, pub, &destinoPrueba{Registro: cli})
			if err == nil || !strings.Contains(err.Error(), c.quiere) {
				t.Fatalf("err = %v, want one with %q", err, c.quiere)
			}
		})
	}
}

// A dump whose bytes were changed fails at its last read, before the mirror
// keeps it.
func TestPaqueteVolcadoCambiado(t *testing.T) {
	priv, pub := llaves(t)
	_, cli := nuevoRegistro(t)
	buf, _ := paquete(t, priv, DeBytes("osv/PyPI.zip", []byte("aviso aviso")))
	es := entradasDe(t, buf.Bytes())
	for i := range es {
		if es[i].nombre == "osv/PyPI.zip" {
			es[i].datos = []byte("aviso avisO")
		}
	}
	d := &destinoPrueba{Registro: cli}
	_, err := Leer(context.Background(), tarDe(t, es), pub, d)
	if err == nil || !strings.Contains(err.Error(), "osv/PyPI.zip does not match its sum") {
		t.Fatalf("err = %v", err)
	}
	if _, ok := d.osv["PyPI"]; ok {
		t.Error("the mirror kept a dump whose sum did not match")
	}
}

func TestSumasNombres(t *testing.T) {
	s := strings.Repeat("a", 64)
	for _, nombre := range []string{"../etc/passwd", "/etc/passwd", "deploy/../../x", "otra/cosa", "osv/a/b.zip", "osv/npm.tar", SumAsBad()} {
		if _, err := LeerSumas([]byte(s + "  " + nombre + "\n")); err == nil {
			t.Errorf("SHA256SUMS naming %q was taken", nombre)
		}
	}
	if _, err := LeerSumas([]byte(s + "  deploy/a.yaml\n" + s + "  deploy/a.yaml\n")); err == nil {
		t.Error("a file named twice was taken")
	}
	if got, err := LeerSumas([]byte(s + " *osv/Go.zip\n")); err != nil || got["osv/Go.zip"] != s {
		t.Errorf("LeerSumas = %v, %v", got, err)
	}
}

func SumAsBad() string { return Sumas }

func TestNoEsPaquete(t *testing.T) {
	_, cli := nuevoRegistro(t)
	for name, b := range map[string][]byte{
		"empty":       nil,
		"not a tar":   []byte("PK\x03\x04 a zip"),
		"another tar": tarDe(t, []entrada{{"README", []byte("hi")}}).Bytes(),
	} {
		if _, err := Leer(context.Background(), bytes.NewReader(b), "", &destinoPrueba{Registro: cli}); !errors.Is(err, ErrNoEsPaquete) {
			t.Errorf("%s: err = %v, want ErrNoEsPaquete", name, err)
		}
	}
}

func TestEtiqueta(t *testing.T) {
	for v, want := range map[string]string{"0.3.0": "importada-0.3.0", "0.3.0+build/1": "importada-0.3.0-build-1", "": "importada-sin-version"} {
		if got := Etiqueta(v); got != want {
			t.Errorf("Etiqueta(%q) = %q, want %q", v, got, want)
		}
	}
}

// storeFalso keeps imports in memory.
type storeFalso struct {
	mu      sync.Mutex
	imps    []*Importacion
	carpeta map[string]bool
	partes  []byte
}

func (s *storeFalso) TomarImportacion(context.Context) (*Importacion, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, i := range s.imps {
		if i.Estado == Pendiente {
			i.Estado = Importando
			c := *i
			return &c, true, nil
		}
	}
	return nil, false, nil
}
func (s *storeFalso) PartesImportacion(context.Context) io.Reader { return bytes.NewReader(s.partes) }
func (s *storeFalso) TerminarImportacion(_ context.Context, id int64, imagen string, r *Resumen) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.imps[id-1]
	i.Estado, i.Imagen, i.Resumen = Lista, imagen, r
	return nil
}
func (s *storeFalso) FalloImportacion(_ context.Context, id int64, porque string, r *Resumen) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.imps[id-1]
	i.Estado, i.Error, i.Resumen = Fallo, porque, r
	return nil
}
func (s *storeFalso) ImportacionDeCarpeta(_ context.Context, archivo string, tam int64, mod time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := fmt.Sprint(archivo, tam, mod.UnixNano())
	if s.carpeta[k] {
		return false, nil
	}
	if s.carpeta == nil {
		s.carpeta = map[string]bool{}
	}
	s.carpeta[k] = true
	s.imps = append(s.imps, &Importacion{ID: int64(len(s.imps) + 1), Origen: Carpeta, Archivo: archivo, Estado: Pendiente})
	return true, nil
}

func TestImportadorCarpetaYSubida(t *testing.T) {
	priv, pub := llaves(t)
	_, cli := nuevoRegistro(t)
	dir := t.TempDir()
	buf, indice := paquete(t, priv)
	malo, _ := paquete(t, func() string { p, _ := llaves(t); return p }())
	viejo := time.Now().Add(-time.Minute)
	for name, b := range map[string][]byte{"rendimiento-0.3.0.paquete": buf.Bytes(), "otra.paquete": malo.Bytes(), "notas.txt": []byte("x")} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, viejo, viejo)
	}
	// One still being copied waits.
	if err := os.WriteFile(filepath.Join(dir, "copiando.paquete"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := &storeFalso{partes: buf.Bytes()}
	var osvs []string
	im := &Importador{Store: st, Registro: cli, Dir: dir, Publica: pub, Log: slogDiscard(),
		CargarOSV: func(_ context.Context, eco, _ string, r io.Reader) (int, error) {
			io.Copy(io.Discard, r)
			osvs = append(osvs, eco)
			return 1, nil
		}}
	im.Buscar(context.Background())
	im.Buscar(context.Background()) // twice: each file once
	st.imps = append(st.imps, &Importacion{ID: int64(len(st.imps) + 1), Origen: Subida, Por: "jose", Estado: Pendiente})
	im.ImportarPendientes(context.Background())
	if len(st.imps) != 3 {
		t.Fatalf("%d imports, want 3 (two in the folder, one uploaded)", len(st.imps))
	}
	porArchivo := map[string]*Importacion{}
	for _, i := range st.imps {
		porArchivo[i.Archivo] = i
	}
	if i := porArchivo["rendimiento-0.3.0.paquete"]; i.Estado != Lista || i.Imagen != cli.Host+"/rendimiento@"+indice {
		t.Errorf("the good package: %+v", i)
	}
	if i := porArchivo["otra.paquete"]; i.Estado != Fallo || !strings.Contains(i.Error, "signature does not check out") {
		t.Errorf("the package with another key: %+v", i)
	}
	if i := porArchivo[""]; i.Estado != Lista || i.Resumen.Version.Version != "0.3.0" {
		t.Errorf("the uploaded package: %+v", i)
	}
}

func slogDiscard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
