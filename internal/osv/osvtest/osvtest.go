// Package osvtest is a mirror of OSV at home for tests (encargo 169): the
// dumps given are read as the control service reads them and answered by
// osv.EnCasa, so a test sees what the review and Al día see in the mode
// «nothing external», with no connection anywhere.
package osvtest

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/osv"
)

// Memoria is the database's part of the mirror, in memory.
type Memoria struct {
	volcados []osv.Volcado
	filas    map[string][]osv.Fila
}

func (m *Memoria) VolcadosOSV(context.Context) ([]osv.Volcado, error) { return m.volcados, nil }

func (m *Memoria) RegistrosOSV(_ context.Context, eco string, claves []string) (map[string][]osv.Registro, error) {
	out := map[string][]osv.Registro{}
	for _, f := range m.filas[eco] {
		if slices.Contains(claves, f.Clave) {
			out[f.Clave] = append(out[f.Clave], f.Registro)
		}
	}
	return out, nil
}

func (m *Memoria) RegistroOSV(_ context.Context, id string) ([]osv.Fila, error) {
	var out []osv.Fila
	for _, fs := range m.filas {
		for _, f := range fs {
			if f.Registro.ID == id {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

// Zip is a dump as osv.dev publishes it: one JSON per advisory, by name.
func Zip(t testing.TB, avisos map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	nombres := make([]string, 0, len(avisos))
	for n := range avisos {
		nombres = append(nombres, n)
	}
	slices.Sort(nombres)
	for _, n := range nombres {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(avisos[n])); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Espejo is the mirror at home with a dump of each ecosystem given
// (ecosystem → advisory file → its JSON), and its client. While the test
// runs, http.DefaultTransport refuses every request, so a lookup that
// tried to go outside fails it.
func Espejo(t testing.TB, volcados map[string]map[string]string) *osv.Client {
	t.Helper()
	m := &Memoria{filas: map[string][]osv.Fila{}}
	for eco, avisos := range volcados {
		fecha, n, err := osv.LeerVolcado(bytes.NewReader(Zip(t, avisos)), eco, func(f osv.Fila) error {
			m.filas[eco] = append(m.filas[eco], f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		m.volcados = append(m.volcados, osv.Volcado{Ecosistema: eco, Fecha: fecha, Avisos: n, Estado: "listo"})
	}
	antes := http.DefaultTransport
	http.DefaultTransport = afuera{t}
	t.Cleanup(func() { http.DefaultTransport = antes })
	return osv.EnCasa(&osv.Espejo{Store: m})
}

// afuera fails the test on any request that would leave.
type afuera struct{ t testing.TB }

func (a afuera) RoundTrip(r *http.Request) (*http.Response, error) {
	a.t.Errorf("a request went outside: %s %s", r.Method, r.URL)
	return nil, http.ErrHandlerTimeout
}
