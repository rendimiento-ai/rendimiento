package osv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- The mirror at home (encargo 169, Seguridad 4) ----
//
// In the mode «nothing external» the platform cannot ask osv.dev, so it
// keeps OSV's own dumps (one zip per ecosystem, all.zip) in its database
// and answers the same API from them: /v1/query, /v1/querybatch and
// /v1/vulns/{id}. The clients of «Al día» and of the security review talk
// to it as they would to osv.dev, without a single connection outside. A
// person uploads the dumps (or a platform update brings them, decision
// 271); each one keeps its date, and every answer says which mirror and of
// what day it looked at. An ecosystem with no dump is never answered as
// clean: the answer says it was not looked at.

// EspejoURL is OSV_URL's value that asks for the mirror at home even when
// the mode «nothing external» is off.
const EspejoURL = "espejo"

// Ecosistemas are the dumps the mirror takes: the ecosystems the platform
// reads lockfiles of, as OSV names them (and its zips are named).
var Ecosistemas = []string{"npm", "PyPI", "Go", "crates.io", "Maven", "RubyGems", "NuGet", "Packagist"}

// EcosistemaValido says whether the mirror takes a dump of eco.
func EcosistemaValido(eco string) bool { return slices.Contains(Ecosistemas, eco) }

// Volcado is one ecosystem's dump in the mirror.
type Volcado struct {
	Ecosistema string `json:"ecosistema"`
	// Fecha is the dump's date: the newest change of any advisory in it.
	// It is what «checked against the mirror of …» says.
	Fecha time.Time `json:"fecha"`
	// Cargado is when it was loaded, and Por who uploaded it.
	Cargado time.Time `json:"cargado"`
	Por     string    `json:"por,omitempty"`
	Avisos  int       `json:"avisos"`
	// Estado is listo (in use), pendiente (uploaded, waiting to be read),
	// cargando, or fallo with Error. A dump that failed keeps the previous
	// one of its ecosystem in use, when there was one.
	Estado string `json:"estado"`
	Error  string `json:"error,omitempty"`
}

// The states of a dump.
const (
	VolcadoListo     = "listo"
	VolcadoPendiente = "pendiente"
	VolcadoCargando  = "cargando"
	VolcadoFallo     = "fallo"
)

// Rango is one range of versions an advisory touches (SEMVER or
// ECOSYSTEM; GIT ranges name commits and are left out).
type Rango struct {
	Tipo    string              `json:"type"`
	Eventos []map[string]string `json:"events"`
}

// Registro is what the mirror keeps of an advisory for one package: what
// the API answers with, and what decides which versions it touches.
type Registro struct {
	ID         string    `json:"id"`
	Modificado time.Time `json:"modified"`
	Resumen    string    `json:"summary,omitempty"`
	Alias      []string  `json:"aliases,omitempty"`
	Severidad  string    `json:"severity,omitempty"`
	Paquete    string    `json:"package"`
	Rangos     []Rango   `json:"ranges,omitempty"`
	Versiones  []string  `json:"versions,omitempty"`
}

// Fila is a Registro as the store keeps it: by ecosystem and package.
type Fila struct {
	Ecosistema string
	// Clave is the package's name as looked up (NombreClave).
	Clave    string
	Registro Registro
}

// NombreClave is how a package's name is looked up: PyPI's normalized
// (PEP 503), every name in lower case.
func NombreClave(eco, name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if eco == "PyPI" {
		n = separadoresPyPI.ReplaceAllString(n, "-")
	}
	return n
}

var separadoresPyPI = regexp.MustCompile(`[-_.]+`)

// LeerVolcado reads an ecosystem's dump (OSV's all.zip, as it arrives)
// and passes each package an advisory touches to fila. It answers the
// dump's date and how many advisories it had. A file that is not an
// advisory of eco is skipped; a dump with no advisory of eco is an error,
// so a wrong file never empties the mirror.
func LeerVolcado(r io.Reader, eco string, fila func(Fila) error) (time.Time, int, error) {
	var fecha time.Time
	avisos := 0
	err := recorrerZip(r, func(nombre string, cont io.Reader) error {
		if path.Ext(nombre) != ".json" {
			return nil
		}
		var v struct {
			ID               string    `json:"id"`
			Modified         time.Time `json:"modified"`
			Withdrawn        string    `json:"withdrawn"`
			Summary          string    `json:"summary"`
			Aliases          []string  `json:"aliases"`
			DatabaseSpecific struct {
				Severity any `json:"severity"`
			} `json:"database_specific"`
			Affected []struct {
				Package struct {
					Name      string `json:"name"`
					Ecosystem string `json:"ecosystem"`
				} `json:"package"`
				Ranges   []Rango  `json:"ranges"`
				Versions []string `json:"versions"`
			} `json:"affected"`
		}
		if err := json.NewDecoder(cont).Decode(&v); err != nil {
			return fmt.Errorf("%s: %w", nombre, err)
		}
		if v.ID == "" || v.Withdrawn != "" {
			return nil // withdrawn: osv.dev does not answer with it either
		}
		sev, _ := v.DatabaseSpecific.Severity.(string)
		// One row per package, with every range and version of it.
		porPaquete := map[string]*Registro{}
		var orden []string
		for _, a := range v.Affected {
			if a.Package.Ecosystem != eco || a.Package.Name == "" {
				continue
			}
			clave := NombreClave(eco, a.Package.Name)
			reg := porPaquete[clave]
			if reg == nil {
				reg = &Registro{ID: v.ID, Modificado: v.Modified, Resumen: recortar(v.Summary), Alias: v.Aliases,
					Severidad: strings.ToLower(sev), Paquete: a.Package.Name}
				porPaquete[clave] = reg
				orden = append(orden, clave)
			}
			for _, rg := range a.Ranges {
				if rg.Tipo == "SEMVER" || rg.Tipo == "ECOSYSTEM" {
					reg.Rangos = append(reg.Rangos, rg)
				}
			}
			reg.Versiones = append(reg.Versiones, a.Versions...)
		}
		if len(orden) == 0 {
			return nil
		}
		avisos++
		if v.Modified.After(fecha) {
			fecha = v.Modified
		}
		for _, clave := range orden {
			if err := fila(Fila{Ecosistema: eco, Clave: clave, Registro: *porPaquete[clave]}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fecha, avisos, err
	}
	if avisos == 0 {
		return fecha, 0, fmt.Errorf("the file has no advisories of %s: is it OSV's %s/all.zip?", eco, eco)
	}
	return fecha, avisos, nil
}

// Afecta says whether the advisory touches version, as osv.dev decides:
// a version it lists, or one inside a range. When the advisory lists its
// versions and has no SEMVER range, the list decides (it is the
// ecosystem's own, and the mirror's comparison is only an approximation of
// each ecosystem's rules).
func (r Registro) Afecta(eco, version string) bool {
	v := limpiar(version)
	if v == "" {
		return false
	}
	for _, x := range r.Versiones {
		// 3.2 and 3.2.0 are one version (PEP 440 and most ecosystems).
		if x = limpiar(x); x == v || comparar(x, v) == 0 {
			return true
		}
	}
	for _, rg := range r.Rangos {
		if rg.Tipo == "ECOSYSTEM" && len(r.Versiones) > 0 {
			continue
		}
		if enRango(v, rg.Eventos) {
			return true
		}
	}
	return false
}

// limpiar is a version without its specifier and Go's v.
func limpiar(v string) string {
	return strings.TrimLeft(strings.TrimSpace(v), "=^~v")
}

// enRango is OSV's evaluation of a range's events
// (ossf.github.io/osv-schema/#evaluation): sorted by version, introduced
// opens, fixed closes at that version, last_affected closes after it.
func enRango(v string, eventos []map[string]string) bool {
	type ev struct{ tipo, ver string }
	var evs []ev
	for _, e := range eventos {
		for _, t := range []string{"introduced", "fixed", "last_affected"} {
			if x, ok := e[t]; ok && x != "" {
				evs = append(evs, ev{t, limpiar(x)})
			}
		}
	}
	sort.SliceStable(evs, func(i, j int) bool {
		a, b := evs[i], evs[j]
		if a.ver == "0" || b.ver == "0" {
			return a.ver == "0" && b.ver != "0"
		}
		return comparar(a.ver, b.ver) < 0
	})
	afectada := false
	for _, e := range evs {
		switch e.tipo {
		case "introduced":
			if e.ver == "0" || comparar(v, e.ver) >= 0 {
				afectada = true
			}
		case "fixed":
			if comparar(v, e.ver) >= 0 {
				afectada = false
			}
		case "last_affected":
			if comparar(v, e.ver) > 0 {
				afectada = false
			}
		}
	}
	return afectada
}

// comparar orders two versions the way semver and most ecosystems do: the
// release numbers one by one, then a pre-release (1.0.0-rc.1, 1.0.0rc1)
// before the release, pre-releases by their text and numbers; build
// metadata (+build) does not count.
func comparar(a, b string) int {
	ra, pa := partirVersion(a)
	rb, pb := partirVersion(b)
	for i := 0; i < len(ra) || i < len(rb); i++ {
		x, y := 0, 0
		if i < len(ra) {
			x = ra[i]
		}
		if i < len(rb) {
			y = rb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case pa == "" && pb != "":
		return 1
	case pa != "" && pb == "":
		return -1
	}
	return compararPre(pa, pb)
}

var numerosVersion = regexp.MustCompile(`^\d+(\.\d+)*`)

// partirVersion is a version's release numbers and its pre-release part.
func partirVersion(v string) ([]int, string) {
	v, _, _ = strings.Cut(limpiar(v), "+")
	m := numerosVersion.FindString(v)
	var nums []int
	for _, p := range strings.Split(m, ".") {
		if p == "" {
			continue
		}
		n, _ := strconv.Atoi(p)
		nums = append(nums, n)
	}
	pre := strings.TrimLeft(v[len(m):], ".-_")
	// A Python post-release (1.0.post1) or a Maven qualifier like .Final /
	// .RELEASE is the release itself or after it, not a pre-release.
	l := strings.ToLower(pre)
	if strings.HasPrefix(l, "post") || l == "final" || l == "release" || l == "ga" {
		return append(nums, 0, 1), ""
	}
	return nums, pre
}

var trozos = regexp.MustCompile(`\d+|[^\d.\-_]+`)

// compararPre orders two pre-releases: piece by piece, numbers as numbers.
func compararPre(a, b string) int {
	ta, tb := trozos.FindAllString(a, -1), trozos.FindAllString(b, -1)
	for i := 0; i < len(ta) && i < len(tb); i++ {
		na, ea := strconv.Atoi(ta[i])
		nb, eb := strconv.Atoi(tb[i])
		switch {
		case ea == nil && eb == nil:
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
		case ea == nil:
			return -1
		case eb == nil:
			return 1
		default:
			if c := strings.Compare(strings.ToLower(ta[i]), strings.ToLower(tb[i])); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(ta) < len(tb):
		return -1
	case len(ta) > len(tb):
		return 1
	}
	return 0
}

// EspejoStore is where the mirror keeps its dumps (the platform's
// database).
type EspejoStore interface {
	// VolcadosOSV are the mirror's dumps, in any state.
	VolcadosOSV(ctx context.Context) ([]Volcado, error)
	// RegistrosOSV are the advisories of each package asked (by NombreClave)
	// of one ecosystem.
	RegistrosOSV(ctx context.Context, eco string, claves []string) (map[string][]Registro, error)
	// RegistroOSV is every package's row of one advisory.
	RegistroOSV(ctx context.Context, id string) ([]Fila, error)
}

// Espejo answers OSV's API from the dumps in the store.
type Espejo struct {
	Store EspejoStore
}

// Encabezados the mirror answers with, read by its Client: the dump of
// each ecosystem looked at (ecosystem=RFC 3339 date, comma-separated), and
// the ecosystems asked that have no dump.
const (
	EncabezadoEspejo = "Osv-Espejo"
	EncabezadoFalta  = "Osv-Espejo-Falta"
)

// listos are the dumps in use, by ecosystem.
func (e *Espejo) listos(ctx context.Context) (map[string]Volcado, error) {
	vs, err := e.Store.VolcadosOSV(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]Volcado{}
	for _, v := range vs {
		if v.Avisos > 0 && !v.Fecha.IsZero() {
			out[v.Ecosistema] = v
		}
	}
	return out, nil
}

// ServeHTTP answers /v1/query, /v1/querybatch and /v1/vulns/{id}.
func (e *Espejo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := r.URL.Path
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/v1/query"):
		e.query(ctx, w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/v1/querybatch"):
		e.querybatch(ctx, w, r)
	case r.Method == http.MethodGet && strings.Contains(p, "/v1/vulns/"):
		_, id, _ := strings.Cut(p, "/v1/vulns/")
		if u, err := url.PathUnescape(id); err == nil {
			id = u
		}
		e.vuln(ctx, w, id)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

type consultaAPI struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Version string `json:"version"`
}

// buscar are the advisories on each query (in order), and the dumps it
// looked at and the ecosystems with none.
func (e *Espejo) buscar(ctx context.Context, qs []consultaAPI) ([][]Registro, map[string]Volcado, []string, error) {
	listos, err := e.listos(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	claves := map[string][]string{}
	for _, q := range qs {
		eco := q.Package.Ecosystem
		if _, ok := listos[eco]; ok {
			claves[eco] = append(claves[eco], NombreClave(eco, q.Package.Name))
		}
	}
	regs := map[string]map[string][]Registro{}
	for eco, cs := range claves {
		slices.Sort(cs)
		m, err := e.Store.RegistrosOSV(ctx, eco, slices.Compact(cs))
		if err != nil {
			return nil, nil, nil, err
		}
		regs[eco] = m
	}
	vistos := map[string]Volcado{}
	var faltan []string
	out := make([][]Registro, len(qs))
	for i, q := range qs {
		eco := q.Package.Ecosystem
		v, ok := listos[eco]
		if !ok {
			if eco != "" && !slices.Contains(faltan, eco) {
				faltan = append(faltan, eco)
			}
			continue
		}
		vistos[eco] = v
		for _, r := range regs[eco][NombreClave(eco, q.Package.Name)] {
			if r.Afecta(eco, q.Version) {
				out[i] = append(out[i], r)
			}
		}
	}
	return out, vistos, faltan, nil
}

// encabezados says which dumps answered and which ecosystems have none.
func encabezados(w http.ResponseWriter, vistos map[string]Volcado, faltan []string) {
	var partes []string
	for eco, v := range vistos {
		partes = append(partes, eco+"="+v.Fecha.UTC().Format(time.RFC3339))
	}
	slices.Sort(partes)
	if len(partes) > 0 {
		w.Header().Set(EncabezadoEspejo, strings.Join(partes, ","))
	}
	if len(faltan) > 0 {
		w.Header().Set(EncabezadoFalta, strings.Join(faltan, ","))
	}
}

// vulnAPI is an advisory as osv.dev answers it (the part the clients read).
type vulnAPI struct {
	ID               string   `json:"id"`
	Modified         string   `json:"modified,omitempty"`
	Summary          string   `json:"summary,omitempty"`
	Aliases          []string `json:"aliases,omitempty"`
	DatabaseSpecific struct {
		Severity string `json:"severity,omitempty"`
	} `json:"database_specific"`
	Affected []afectadoAPI `json:"affected,omitempty"`
}

type afectadoAPI struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Ranges   []Rango  `json:"ranges,omitempty"`
	Versions []string `json:"versions,omitempty"`
}

func (r Registro) api(eco string) vulnAPI {
	v := vulnAPI{ID: r.ID, Summary: r.Resumen, Aliases: r.Alias}
	if !r.Modificado.IsZero() {
		v.Modified = r.Modificado.UTC().Format(time.RFC3339)
	}
	v.DatabaseSpecific.Severity = strings.ToUpper(r.Severidad)
	a := afectadoAPI{Ranges: r.Rangos, Versions: r.Versiones}
	a.Package.Name, a.Package.Ecosystem = r.Paquete, eco
	v.Affected = []afectadoAPI{a}
	return v
}

const maxConsulta = 4 << 20

func (e *Espejo) query(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	var q consultaAPI
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxConsulta)).Decode(&q); err != nil {
		http.Error(w, "invalid query", http.StatusBadRequest)
		return
	}
	res, vistos, faltan, err := e.buscar(ctx, []consultaAPI{q})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	encabezados(w, vistos, faltan)
	if len(faltan) > 0 {
		// One query of an ecosystem with no dump: no answer is better than
		// an empty one, which would read as clean.
		http.Error(w, "the mirror at home has no dump of "+faltan[0], http.StatusNotFound)
		return
	}
	out := struct {
		Vulns []vulnAPI `json:"vulns"`
	}{Vulns: []vulnAPI{}}
	for _, reg := range res[0] {
		out.Vulns = append(out.Vulns, reg.api(q.Package.Ecosystem))
	}
	escribirJSON(w, out)
}

func (e *Espejo) querybatch(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	var body struct {
		Queries []consultaAPI `json:"queries"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxConsulta)).Decode(&body); err != nil {
		http.Error(w, "invalid query", http.StatusBadRequest)
		return
	}
	if len(body.Queries) > porLote {
		http.Error(w, "too many queries", http.StatusBadRequest)
		return
	}
	res, vistos, faltan, err := e.buscar(ctx, body.Queries)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// A batch answers what it could: the header says which ecosystems were
	// not looked at, and the Client says so to whoever asked.
	encabezados(w, vistos, faltan)
	type idAPI struct {
		ID       string `json:"id"`
		Modified string `json:"modified,omitempty"`
	}
	type resAPI struct {
		Vulns []idAPI `json:"vulns,omitempty"`
	}
	out := struct {
		Results []resAPI `json:"results"`
	}{Results: make([]resAPI, len(body.Queries))}
	for i, regs := range res {
		for _, reg := range regs {
			out.Results[i].Vulns = append(out.Results[i].Vulns, idAPI{ID: reg.ID, Modified: reg.Modificado.UTC().Format(time.RFC3339)})
		}
	}
	escribirJSON(w, out)
}

func (e *Espejo) vuln(ctx context.Context, w http.ResponseWriter, id string) {
	filas, err := e.Store.RegistroOSV(ctx, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if len(filas) == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	v := filas[0].Registro.api(filas[0].Ecosistema)
	v.Affected = nil
	for _, f := range filas {
		v.Affected = append(v.Affected, f.Registro.api(f.Ecosistema).Affected...)
	}
	escribirJSON(w, v)
}

func escribirJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// ---- The Client of the mirror ----

// EnCasa is a Client that asks the mirror in this same process: the same
// API, through no network at all.
func EnCasa(e *Espejo) *Client {
	return &Client{URL: "http://espejo.osv.invalid", HTTP: &http.Client{Transport: transporteLocal{e}}, Casa: true}
}

// transporteLocal hands each request to the mirror's handler.
type transporteLocal struct{ h http.Handler }

func (t transporteLocal) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := &grabadora{header: http.Header{}, code: http.StatusOK}
	t.h.ServeHTTP(rec, req)
	return &http.Response{StatusCode: rec.code, Status: fmt.Sprintf("%d %s", rec.code, http.StatusText(rec.code)),
		Header: rec.header, Body: io.NopCloser(strings.NewReader(rec.body.String())), Request: req,
		ProtoMajor: 1, ProtoMinor: 1, ContentLength: int64(rec.body.Len())}, nil
}

type grabadora struct {
	header http.Header
	code   int
	body   strings.Builder
	wrote  bool
}

func (g *grabadora) Header() http.Header { return g.header }
func (g *grabadora) WriteHeader(c int) {
	if !g.wrote {
		g.code, g.wrote = c, true
	}
}
func (g *grabadora) Write(b []byte) (int, error) {
	g.wrote = true
	return g.body.Write(b)
}

// Fuente says what a lookup looked at: osv.dev (or the OSV_URL set), or a
// mirror, with the date of each ecosystem's dump and the ecosystems it
// has none of (those were not looked at).
type Fuente struct {
	Espejo bool                 `json:"espejo,omitempty"`
	Fechas map[string]time.Time `json:"fechas,omitempty"`
	Faltan []string             `json:"faltan,omitempty"`
}

// Fecha is the dump's date of eco ("" when the lookup was not a mirror's
// or eco had none), as «checked against the mirror of 2026-12-01» says it.
func (f Fuente) Fecha(eco string) string {
	if !f.Espejo {
		return ""
	}
	if t, ok := f.Fechas[eco]; ok {
		return t.UTC().Format("2006-01-02")
	}
	return ""
}

// leerFuente adds what a mirror's answer says to f.
func (f *Fuente) leer(h http.Header) {
	if v := h.Get(EncabezadoEspejo); v != "" {
		f.Espejo = true
		if f.Fechas == nil {
			f.Fechas = map[string]time.Time{}
		}
		for _, p := range strings.Split(v, ",") {
			eco, fecha, ok := strings.Cut(p, "=")
			if t, err := time.Parse(time.RFC3339, fecha); ok && err == nil {
				f.Fechas[eco] = t
			}
		}
	}
	if v := h.Get(EncabezadoFalta); v != "" {
		f.Espejo = true
		for _, eco := range strings.Split(v, ",") {
			if eco != "" && !slices.Contains(f.Faltan, eco) {
				f.Faltan = append(f.Faltan, eco)
			}
		}
	}
}

// ErrSinVolcado is a lookup of an ecosystem the mirror has no dump of.
var ErrSinVolcado = errors.New("the mirror at home has no dump of this ecosystem")
