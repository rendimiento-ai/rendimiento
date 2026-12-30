package osv

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

// volcadoDePrueba is a small all.zip as osv.dev publishes it: one JSON per
// advisory. Deflated by archive/zip, so its sizes come after each file
// (the data descriptor); a file stored with no size before it (guardado)
// cannot be read streaming, and is refused with a reason.
func volcadoDePrueba(t *testing.T, archivos map[string]string, guardado string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	nombres := make([]string, 0, len(archivos))
	for n := range archivos {
		nombres = append(nombres, n)
	}
	slices.Sort(nombres)
	for _, n := range nombres {
		metodo := zip.Deflate
		if n == guardado {
			metodo = zip.Store
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: n, Method: metodo})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, archivos[n]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var avisosNpm = map[string]string{
	"GHSA-aaaa.json": `{"id": "GHSA-aaaa", "modified": "2026-12-01T10:00:00Z", "summary": "Prototype pollution in lodash",
		"aliases": ["CVE-2026-1"], "database_specific": {"severity": "HIGH"},
		"affected": [{"package": {"name": "lodash", "ecosystem": "npm"},
			"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "4.17.21"}]}]}]}`,
	"GHSA-bbbb.json": `{"id": "GHSA-bbbb", "modified": "2026-11-20T10:00:00Z", "summary": "ReDoS in minimist",
		"affected": [{"package": {"name": "minimist", "ecosystem": "npm"},
			"ranges": [{"type": "SEMVER", "events": [{"introduced": "1.0.0"}, {"last_affected": "1.2.5"}]}]}]}`,
	"GHSA-cccc.json": `{"id": "GHSA-cccc", "modified": "2026-12-05T10:00:00Z", "withdrawn": "2026-12-05T10:00:00Z",
		"affected": [{"package": {"name": "lodash", "ecosystem": "npm"}, "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}]}]}]}`,
}

var avisosPyPI = map[string]string{
	"PYSEC-1.json": `{"id": "PYSEC-1", "modified": "2026-10-01T00:00:00Z", "summary": "SQL injection",
		"affected": [{"package": {"name": "Django_Extra", "ecosystem": "PyPI"}, "versions": ["3.1", "3.2"],
			"ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "0"}]}]}]}`,
}

// LeerVolcado reads a dump: one row per package and advisory, the
// withdrawn ones left out, and the newest change as its date.
func TestLeerVolcado(t *testing.T) {
	var filas []Fila
	fecha, n, err := LeerVolcado(bytes.NewReader(volcadoDePrueba(t, avisosNpm, "")), "npm", func(f Fila) error {
		filas = append(filas, f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || len(filas) != 2 {
		t.Fatalf("advisories %d, rows %+v", n, filas)
	}
	if want := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC); !fecha.Equal(want) {
		t.Errorf("date %v, want %v (the withdrawn one does not count)", fecha, want)
	}
	if filas[0].Clave != "lodash" || !strings.EqualFold(filas[0].Registro.Severidad, "high") || filas[0].Registro.ID != "GHSA-aaaa" {
		t.Errorf("first row %+v", filas[0])
	}
	// A file that is not a zip, a zip of another ecosystem, or one with a
	// stored file whose size comes after it, is refused.
	if _, _, err := LeerVolcado(bytes.NewReader(volcadoDePrueba(t, avisosNpm, "GHSA-bbbb.json")), "npm", func(Fila) error { return nil }); err == nil {
		t.Error("stored file with no size: no error")
	}
	if _, _, err := LeerVolcado(strings.NewReader("not a zip"), "npm", func(Fila) error { return nil }); err == nil {
		t.Error("not a zip: no error")
	}
	if _, _, err := LeerVolcado(bytes.NewReader(volcadoDePrueba(t, avisosPyPI, "")), "npm", func(Fila) error { return nil }); err == nil {
		t.Error("PyPI's dump as npm: no error")
	}
}

// The ranges and versions of an advisory, as osv.dev evaluates them.
func TestAfecta(t *testing.T) {
	r := Registro{Rangos: []Rango{{Tipo: "SEMVER", Eventos: []map[string]string{{"introduced": "0"}, {"fixed": "4.17.21"}}}}}
	for v, want := range map[string]bool{"4.17.20": true, "^4.17.20": true, "4.17.21": false, "5.0.0": false, "4.17.21-beta.1": true} {
		if got := r.Afecta("npm", v); got != want {
			t.Errorf("%s: %v, want %v", v, got, want)
		}
	}
	last := Registro{Rangos: []Rango{{Tipo: "SEMVER", Eventos: []map[string]string{{"introduced": "1.0.0"}, {"last_affected": "1.2.5"}}}}}
	if !last.Afecta("npm", "1.2.5") || last.Afecta("npm", "1.2.6") || last.Afecta("npm", "0.9.0") {
		t.Error("last_affected")
	}
	// The list of versions decides; 3.2.0 is 3.2.
	vs := Registro{Versiones: []string{"3.1", "3.2"}, Rangos: []Rango{{Tipo: "ECOSYSTEM", Eventos: []map[string]string{{"introduced": "0"}}}}}
	if !vs.Afecta("PyPI", "==3.2.0") || vs.Afecta("PyPI", "3.3") {
		t.Error("versions list")
	}
	if NombreClave("PyPI", "Django_Extra") != "django-extra" || NombreClave("npm", "Lodash") != "lodash" {
		t.Error("NombreClave")
	}
}

// memoria is the database's part of the mirror, in memory.
type memoria struct {
	volcados map[string]Volcado
	filas    map[string][]Fila
	partes   map[string][]byte
	pedido   string
	fallo    string
}

func (m *memoria) VolcadosOSV(context.Context) ([]Volcado, error) {
	var out []Volcado
	for _, v := range m.volcados {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b Volcado) int { return strings.Compare(a.Ecosistema, b.Ecosistema) })
	return out, nil
}

func (m *memoria) RegistrosOSV(_ context.Context, eco string, claves []string) (map[string][]Registro, error) {
	out := map[string][]Registro{}
	for _, f := range m.filas[eco] {
		if slices.Contains(claves, f.Clave) {
			out[f.Clave] = append(out[f.Clave], f.Registro)
		}
	}
	return out, nil
}

func (m *memoria) RegistroOSV(_ context.Context, id string) ([]Fila, error) {
	var out []Fila
	for _, fs := range m.filas {
		for _, f := range fs {
			if f.Registro.ID == id {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

func (m *memoria) TomarCargaOSV(context.Context) (string, string, bool, error) {
	eco := m.pedido
	m.pedido = ""
	return eco, "ana", eco != "", nil
}

func (m *memoria) PartesOSV(_ context.Context, eco string) io.Reader {
	return bytes.NewReader(m.partes[eco])
}

func (m *memoria) CargarVolcadoOSV(_ context.Context, eco, por string, leer func(fila func(Fila) error) (time.Time, int, error)) (Volcado, error) {
	var filas []Fila
	fecha, n, err := leer(func(f Fila) error { filas = append(filas, f); return nil })
	if err != nil {
		return Volcado{}, err
	}
	m.filas[eco] = filas
	v := Volcado{Ecosistema: eco, Fecha: fecha, Avisos: n, Por: por, Estado: "listo"}
	m.volcados[eco] = v
	return v, nil
}

func (m *memoria) FalloCargaOSV(_ context.Context, eco, porque string) error {
	m.fallo = eco + ": " + porque
	return nil
}

func cargar(t *testing.T, m *memoria, eco string, zip []byte) {
	t.Helper()
	m.partes[eco], m.pedido = zip, eco
	(&Cargador{Store: m, Log: slog.New(slog.DiscardHandler)}).CargarPendientes(context.Background())
	if m.fallo != "" {
		t.Fatal(m.fallo)
	}
}

// The mirror at home answers as osv.dev does, with nothing going out: the
// client the review and Al día use reads advisories, their severity and
// fix, the date of each dump, and the ecosystems with no dump, which are
// not looked at (never clean).
func TestEspejoEnCasa(t *testing.T) {
	m := &memoria{volcados: map[string]Volcado{}, filas: map[string][]Fila{}, partes: map[string][]byte{}}
	cargar(t, m, "npm", volcadoDePrueba(t, avisosNpm, ""))
	cargar(t, m, "PyPI", volcadoDePrueba(t, avisosPyPI, ""))
	c := EnCasa(&Espejo{Store: m})
	if _, ok := c.HTTP.Transport.(transporteLocal); !ok || !c.Casa || !strings.HasSuffix(c.URL, ".invalid") {
		t.Fatalf("client %+v: the mirror at home must not have a real address", c)
	}
	ctx := context.Background()
	res, f, err := c.LoteFuente(ctx, []Consulta{
		{Ecosistema: "npm", Paquete: "lodash", Version: "4.17.20"},
		{Ecosistema: "npm", Paquete: "lodash", Version: "4.17.21"},
		{Ecosistema: "PyPI", Paquete: "django-extra", Version: "==3.2.0"},
		{Ecosistema: "Go", Paquete: "github.com/gin-gonic/gin", Version: "v1.7.0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 4 || len(res[0]) != 1 || res[0][0].ID != "GHSA-aaaa" || !strings.EqualFold(res[0][0].Severidad, "high") || !slices.Equal(res[0][0].Arreglos, []string{"4.17.21"}) {
		t.Fatalf("lodash 4.17.20: %+v", res)
	}
	if len(res[1]) != 0 || len(res[2]) != 1 || res[2][0].ID != "PYSEC-1" || len(res[3]) != 0 {
		t.Errorf("results %+v", res)
	}
	if !f.Espejo || f.Fecha("npm") != "2026-12-01" || f.Fecha("PyPI") != "2026-10-01" || !slices.Equal(f.Faltan, []string{"Go"}) {
		t.Errorf("fuente %+v", f)
	}
	// One version, as Al día asks.
	avisos, f, err := c.AvisosFuente(ctx, "npm", "minimist", "1.2.5")
	if err != nil || len(avisos) != 1 || avisos[0].ID != "GHSA-bbbb" || f.Fecha("npm") != "2026-12-01" {
		t.Errorf("minimist: %+v %+v %v", avisos, f, err)
	}
	if _, err := c.Avisos(ctx, "Go", "github.com/gin-gonic/gin", "v1.7.0"); !errors.Is(err, ErrSinVolcado) {
		t.Errorf("Go with no dump: %v, want ErrSinVolcado", err)
	}
	// osv.dev's answers carry no date of a mirror.
	if (Fuente{}).Fecha("npm") != "" {
		t.Error("Fecha without a mirror")
	}
}

// A dump older than the days allowed is old; one with no advisories (being
// read, or failed with none before) is not counted.
func TestViejos(t *testing.T) {
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	vs := []Volcado{
		{Ecosistema: "npm", Fecha: now.AddDate(0, 0, -3), Avisos: 10},
		{Ecosistema: "PyPI", Fecha: now.AddDate(0, 0, -9), Avisos: 10},
		{Ecosistema: "Go", Estado: "pendiente"},
	}
	if v := Viejos(vs, 0, now); len(v) != 1 || v[0].Ecosistema != "PyPI" {
		t.Errorf("7 days: %+v", v)
	}
	if v := Viejos(vs, 2, now); len(v) != 2 {
		t.Errorf("2 days: %+v", v)
	}
}

// An old dump warns only while the mirror answers: with osv.dev answering,
// nobody reads it (encargo 207). What no longer holds closes the warning,
// and so does a newer dump, as soon as it is read.
func TestAvisarViejosSoloEnUso(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	m := &memoria{filas: map[string][]Fila{}, partes: map[string][]byte{}, volcados: map[string]Volcado{
		"npm": {Ecosistema: "npm", Fecha: now.AddDate(0, 0, -11), Avisos: 10, Estado: "listo"},
	}}
	var log bytes.Buffer
	cerrado := 0
	c := &Cargador{Store: m, Log: slog.New(slog.NewTextHandler(&log, nil)), Ahora: func() time.Time { return now },
		AlDia: func(context.Context, string) { cerrado++ }}
	c.AvisarViejos(ctx)
	if log.Len() != 0 || cerrado != 1 {
		t.Errorf("not in use: closed %d times, log %q", cerrado, log.String())
	}
	c.EnUso, cerrado = true, 0
	c.AvisarViejos(ctx)
	if !strings.Contains(log.String(), MsgVolcadoViejo) || !strings.Contains(log.String(), "days=11") || cerrado != 0 {
		t.Errorf("in use: closed %d times, log %q", cerrado, log.String())
	}
	// The test's npm dump is of 2026-12-01: three days later it is new.
	now = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	m.partes["npm"], m.pedido = volcadoDePrueba(t, avisosNpm, ""), "npm"
	c.CargarPendientes(ctx)
	if m.fallo != "" || cerrado != 1 {
		t.Errorf("a newer dump: closed %d times, failure %q", cerrado, m.fallo)
	}
}
