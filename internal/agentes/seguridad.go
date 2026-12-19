package agentes

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/notify"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/ruta"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- The platform's security agent (encargo 170, Seguridad 5) ----
//
// It watches the advisories (OSV, or its mirror at home in the mode
// «nothing external») and crosses each one with what every app runs (its
// lockfiles' versions and its runtimes, read from its default branch's
// newest review): the apps an advisory affects are marked, with what fixing
// them all would cost. An agent may suggest one through the MCP
// (seguridad_sugerir): the platform crosses it the same way, and a person
// decides. «Send an agent» opens one encargo per app, first in the coding
// agent's queue and past Al día's waits; the agent follows each one, and
// one that fails its tests or its verification after deploying passes by
// itself to another agent, with what the first tried and why it failed.
// «Deploy to all now» is a person's only: it integrates at once every
// branch that passed.

// SeguridadName is who opens the encargos the security agent opens by
// itself (the ones that hand a failed fix to another agent).
const SeguridadName = "agente de seguridad"

// How often the agent looks: at the advisories, and at the fixes it
// follows; and how many times an app's fix passes to another agent before a
// person looks at it.
const (
	SeguridadCada  = 6 * time.Hour
	seguirCada     = 2 * time.Minute
	SeguridadPases = 2
)

// dificultadSeguridad is how hard a fix is on the estimator's 1 to 10: a
// dependency's version is a small change; a runtime moves the image and
// wherever its version is named.
func dificultadSeguridad(ecosistema string) int {
	if ecosistema == revision.Runtime {
		return 3
	}
	return 2
}

// SeguridadStore is what the security agent reads and keeps.
type SeguridadStore interface {
	Inventarios(ctx context.Context, orgID int64) ([]store.Inventario, error)
	GuardarAvisoSeguridad(ctx context.Context, a store.SegAviso) (store.SegAviso, bool, error)
	PonerAfectadas(ctx context.Context, avisoID int64, apps []store.SegApp) error
	CerrarAvisosSin(ctx context.Context, orgID int64, vistos []int64) error
	AvisoSeguridad(ctx context.Context, orgID, id int64) (store.SegAviso, error)
	AvisosSeguridad(ctx context.Context, orgID int64, todos bool) ([]store.SegAviso, error)
	CostoAviso(ctx context.Context, id, costo int64) error
	MandarAviso(ctx context.Context, id int64, who string, costo int64) error
	DesplegarAviso(ctx context.Context, id int64, who string) error
	PonerSegApp(ctx context.Context, avisoID, appID int64, estado string, encargoID, runID *int64, nota string, intento bool) error
	SegAppsEnCurso(ctx context.Context) ([]store.SegAppEnCurso, error)
	RetencionesDe(ctx context.Context, appID int64, lifted bool) ([]store.Retencion, error)
	AISettingsOf(ctx context.Context, orgID int64) (store.AISettings, error)
	AlDiaAjustesDe(ctx context.Context, orgID int64) (store.AlDiaAjustes, error)
	CreateEncargo(ctx context.Context, e store.Encargo) (store.Encargo, error)
	Encargo(ctx context.Context, id int64) (store.Encargo, error)
	DoEncargos(ctx context.Context, orgID int64, ids []int64, who string) (int, error)
	RouteEncargo(ctx context.Context, id int64, who, route string) (store.Encargo, error)
	CancelEncargo(ctx context.Context, id int64, who, note string) (store.Encargo, error)
	ReviewEncargo(ctx context.Context, id int64, who string, accept bool, comment string) (store.Encargo, error)
	GetAppByID(ctx context.Context, id int64) (*store.App, error)
	LastRunOf(ctx context.Context, appID int64, branch string) (*store.Run, error)
	ListReleases(ctx context.Context, appID int64, limit int) ([]*store.Release, error)
}

// Seguridad is the platform's security agent.
type Seguridad struct {
	Store SeguridadStore
	// OSV answers which advisories each version has (nil: OSV is off, and
	// only agents' suggestions are crossed).
	OSV revision.Consultor
	// Est prices the fixes (nil: they are not priced).
	Est *Estimator
	// Notify tells a person of a new advisory on their apps, and of a fix
	// that failed every time (nil: nobody is told).
	Notify interface{ Notify(notify.Message) bool }
	// BaseURL is the platform's address, for the notices' links.
	BaseURL string
	// Lang is the language of the encargos it opens: es or en.
	Lang string
	Log  *slog.Logger
	// mu keeps one look at a time.
	mu sync.Mutex
}

func (s *Seguridad) say(spanish, english string, args ...any) string {
	if s.Lang == "es" {
		return fmt.Sprintf(spanish, args...)
	}
	return fmt.Sprintf(english, args...)
}

func (s *Seguridad) warn(msg string, args ...any) {
	if s.Log != nil {
		s.Log.Warn(msg, args...)
	}
}

// Run looks at the advisories every SeguridadCada, and follows the fixes
// every few minutes, until ctx ends.
func (s *Seguridad) Run(ctx context.Context) {
	vigilar := time.NewTimer(3 * time.Minute) // let the platform start first
	seguir := time.NewTicker(seguirCada)
	defer vigilar.Stop()
	defer seguir.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-vigilar.C:
			rctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			if _, err := s.Vigilar(rctx); err != nil {
				s.warn("security agent: looking at the advisories", "err", err)
			}
			cancel()
			vigilar.Reset(SeguridadCada)
		case <-seguir.C:
			rctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
			if err := s.Seguir(rctx); err != nil {
				s.warn("security agent: following the fixes", "err", err)
			}
			cancel()
		}
	}
}

// afectada is an app an advisory affects, while the advisories are worked
// out.
type afectada struct {
	org    int64
	aviso  store.SegAviso
	apps   []store.SegApp
	vistas map[int64]bool
}

// Vigilar crosses every app's inventory with OSV and with the agents'
// suggestions still open, keeps the advisories and the apps they affect,
// closes the ones no app runs any more, and tells a person of the new
// ones. It says how many are new.
func (s *Seguridad) Vigilar(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	invs, err := s.Store.Inventarios(ctx, 0)
	if err != nil {
		return 0, err
	}
	orgs := map[int64]bool{}
	for _, inv := range invs {
		orgs[inv.OrgID] = true
	}
	grupos := map[string]*afectada{}
	var orden []string
	poner := func(org int64, a store.SegAviso, inv store.Inventario, d revision.Dep) {
		k := fmt.Sprintf("%d %s %s %s", org, a.Aviso, a.Ecosistema, a.Paquete)
		g := grupos[k]
		if g == nil {
			g = &afectada{org: org, aviso: a, vistas: map[int64]bool{}}
			grupos[k] = g
			orden = append(orden, k)
		}
		if g.vistas[inv.AppID] {
			return
		}
		g.vistas[inv.AppID] = true
		g.apps = append(g.apps, store.SegApp{AppID: inv.AppID, App: inv.App, Version: d.Version, Archivo: d.Archivo})
		if a.Arreglo != "" && (g.aviso.Arreglo == "" || revisionMayor(a.Arreglo, g.aviso.Arreglo)) {
			g.aviso.Arreglo = a.Arreglo
		}
	}
	if s.OSV != nil {
		type donde struct {
			inv int
			dep revision.Dep
		}
		var qs []osv.Consulta
		var dondes [][]donde
		idx := map[string]int{}
		for i, inv := range invs {
			for _, d := range inv.Deps {
				if d.Ecosistema == revision.Runtime || d.Version == "" {
					continue // OSV has no advisories on runtimes: agents suggest them
				}
				k := d.Ecosistema + " " + d.Paquete + " " + d.Version
				j, ok := idx[k]
				if !ok {
					j = len(qs)
					idx[k] = j
					qs = append(qs, osv.Consulta{Ecosistema: d.Ecosistema, Paquete: d.Paquete, Version: d.Version})
					dondes = append(dondes, nil)
				}
				dondes[j] = append(dondes[j], donde{inv: i, dep: d})
			}
		}
		if len(qs) > 0 {
			res, err := s.OSV.Lote(ctx, qs)
			if err != nil {
				return 0, err
			}
			for j, avisos := range res {
				if j >= len(dondes) {
					break
				}
				for _, av := range avisos {
					for _, w := range dondes[j] {
						inv := invs[w.inv]
						a := store.SegAviso{OrgID: inv.OrgID, Aviso: av.ID, Alias: av.Alias, Ecosistema: qs[j].Ecosistema, Paquete: qs[j].Paquete,
							Gravedad: string(revision.GravedadOSV(av.Severidad)), Resumen: av.Resumen, Arreglo: revision.Arreglo(qs[j].Version, av.Arreglos),
							Fuente: store.SegFuenteOSV}
						poner(inv.OrgID, a, inv, w.dep)
					}
				}
			}
		}
	}
	// The agents' suggestions still open are crossed again: an app that
	// took the version since is no longer affected, a new one that runs it
	// is.
	for org := range orgs {
		abiertos, err := s.Store.AvisosSeguridad(ctx, org, false)
		if err != nil {
			return 0, err
		}
		for _, a := range abiertos {
			if a.Fuente != store.SegFuenteAgente {
				continue
			}
			apps := cruzar(invs, org, a.Ecosistema, a.Paquete, a.Rango, nil)
			if err := s.guardarAfectadas(ctx, a, apps); err != nil {
				return 0, err
			}
		}
	}
	nuevos := 0
	vistos := map[int64][]int64{}
	for _, k := range orden {
		g := grupos[k]
		a, nuevo, err := s.Store.GuardarAvisoSeguridad(ctx, g.aviso)
		if err != nil {
			return nuevos, err
		}
		vistos[g.org] = append(vistos[g.org], a.ID)
		if err := s.guardarAfectadas(ctx, a, g.apps); err != nil {
			return nuevos, err
		}
		if nuevo && a.Estado == store.SegAbierto {
			nuevos++
			s.avisar(a, g.apps)
		}
	}
	for org := range orgs {
		if err := s.Store.CerrarAvisosSin(ctx, org, append(vistos[org], 0)); err != nil {
			return nuevos, err
		}
	}
	return nuevos, nil
}

// revisionMayor says whether version a is above b.
func revisionMayor(a, b string) bool {
	return revision.Afecta(">"+b, a)
}

// cruzar are the apps of an organization that run a package (or a runtime)
// in rango, among solo when it names some.
func cruzar(invs []store.Inventario, org int64, ecosistema, paquete, rango string, solo []string) []store.SegApp {
	var out []store.SegApp
	for _, inv := range invs {
		if inv.OrgID != org || len(solo) > 0 && !slices.Contains(solo, inv.App) {
			continue
		}
		for _, d := range inv.Deps {
			if strings.EqualFold(d.Ecosistema, ecosistema) && strings.EqualFold(d.Paquete, paquete) && revision.Afecta(rango, d.Version) {
				out = append(out, store.SegApp{AppID: inv.AppID, App: inv.App, Version: d.Version, Archivo: d.Archivo})
				break
			}
		}
	}
	return out
}

// guardarAfectadas keeps the apps an advisory affects, each with the live
// retention that holds its package back (a retention does not hide a
// vulnerability: it is said), and prices fixing them all while nobody has
// sent agents yet.
func (s *Seguridad) guardarAfectadas(ctx context.Context, a store.SegAviso, apps []store.SegApp) error {
	for i := range apps {
		rets, err := s.Store.RetencionesDe(ctx, apps[i].AppID, false)
		if err != nil {
			return err
		}
		for _, r := range rets {
			if r.LevantadaAt == nil && strings.EqualFold(r.Dependencia, a.Paquete) {
				id := r.ID
				apps[i].RetencionID = &id
				break
			}
		}
	}
	if err := s.Store.PonerAfectadas(ctx, a.ID, apps); err != nil {
		return err
	}
	if a.Estado != store.SegMandado {
		return s.Store.CostoAviso(ctx, a.ID, s.costo(ctx, a.OrgID, a.Ecosistema, len(apps)))
	}
	return nil
}

// costo is what fixing n apps of an advisory would cost in all.
func (s *Seguridad) costo(ctx context.Context, org int64, ecosistema string, n int) int64 {
	if s.Est == nil || n == 0 {
		return 0
	}
	set, err := s.Store.AISettingsOf(ctx, org)
	if err != nil {
		return 0
	}
	c, _ := s.Est.Precio(ctx, set, dificultadSeguridad(ecosistema))
	return c * int64(n)
}

// avisar tells a person of a new advisory on their apps.
func (s *Seguridad) avisar(a store.SegAviso, apps []store.SegApp) {
	if s.Notify == nil || len(apps) == 0 {
		return
	}
	nombres := make([]string, 0, len(apps))
	for _, x := range apps {
		nombres = append(nombres, x.App)
	}
	tone := notify.Warning
	if a.Gravedad == string(revision.Critica) {
		tone = notify.Critical
	}
	s.Notify.Notify(notify.Message{Tone: tone, Key: fmt.Sprintf("seguridad:%d", a.ID),
		Subject: i18n.M("A vulnerability affects %d apps", len(apps)),
		Title:   i18n.M("%s in %s affects %d apps", a.Aviso, a.Paquete, len(apps)),
		Summary: i18n.M("One button sends an agent to fix them all, each on its own branch; you decide when to deploy."),
		Facts:   []notify.Fact{{Label: i18n.M("Severity"), Value: a.Gravedad}, {Label: i18n.M("Apps"), Value: strings.Join(nombres, ", ")}},
		Details: a.Resumen, ActionURL: s.BaseURL + "/seguridad", ActionLabel: i18n.M("See the vulnerability")})
}

// Sugerencia is what an agent suggests through the MCP: which package (or
// runtime) to update, which versions are affected, to what, in which apps
// (none: wherever it runs), why and how urgently.
type Sugerencia struct {
	Aviso       string   `json:"aviso,omitempty"`
	Ecosistema  string   `json:"ecosistema"`
	Paquete     string   `json:"paquete"`
	Afectadas   string   `json:"afectadas,omitempty"`
	ActualizarA string   `json:"actualizarA,omitempty"`
	Apps        []string `json:"apps,omitempty"`
	Razon       string   `json:"razon"`
	Urgencia    string   `json:"urgencia,omitempty"`
}

// ErrSugerencia is a suggestion that says too little to cross.
var ErrSugerencia = errors.New("a suggestion needs the ecosystem, the package and why")

// Sugerir keeps an agent's suggestion as an advisory of the organization,
// crossed with what its apps run: only the apps that run the package in
// the affected versions are marked, whatever the suggestion names. A person
// decides what to do with it.
func (s *Seguridad) Sugerir(ctx context.Context, org int64, sg Sugerencia, quien string) (store.SegAviso, error) {
	sg.Ecosistema, sg.Paquete, sg.Razon = strings.TrimSpace(sg.Ecosistema), strings.TrimSpace(sg.Paquete), strings.TrimSpace(sg.Razon)
	if sg.Ecosistema == "" || sg.Paquete == "" || sg.Razon == "" {
		return store.SegAviso{}, ErrSugerencia
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	invs, err := s.Store.Inventarios(ctx, org)
	if err != nil {
		return store.SegAviso{}, err
	}
	id := strings.TrimSpace(sg.Aviso)
	if id == "" {
		h := sha1.Sum([]byte(strings.ToLower(sg.Ecosistema + " " + sg.Paquete + " " + sg.Afectadas)))
		id = "SUG-" + hex.EncodeToString(h[:4])
	}
	grav := string(revision.Media)
	switch strings.ToLower(sg.Urgencia) {
	case "critica", "crítica", "critical", "inmediata", "now":
		grav = string(revision.Critica)
	case "alta", "high", "urgente":
		grav = string(revision.Alta)
	case "baja", "low":
		grav = string(revision.Baja)
	}
	a, _, err := s.Store.GuardarAvisoSeguridad(ctx, store.SegAviso{OrgID: org, Aviso: id, Ecosistema: sg.Ecosistema, Paquete: sg.Paquete,
		Rango: sg.Afectadas, Gravedad: grav, Arreglo: sg.ActualizarA, Fuente: store.SegFuenteAgente, SugeridoPor: quien, Razon: sg.Razon, Urgencia: sg.Urgencia})
	if err != nil {
		return a, err
	}
	apps := cruzar(invs, org, sg.Ecosistema, sg.Paquete, sg.Afectadas, sg.Apps)
	if err := s.guardarAfectadas(ctx, a, apps); err != nil {
		return a, err
	}
	if len(apps) > 0 && a.Estado == store.SegAbierto {
		s.avisar(a, apps)
	}
	return s.Store.AvisoSeguridad(ctx, org, a.ID)
}

// Mandado is what «Send an agent» did: the encargos it opened, one per
// app, and what they would cost in all.
type Mandado struct {
	Encargos    []int64 `json:"encargos"`
	CostoMicros int64   `json:"costoMicros"`
}

// Mandar opens one encargo per app an advisory affects that has none yet,
// each on its own branch, for the agent the organization chose for Al día
// (the platform's coding agent, sent now and first in its queue, or the
// person's own), and marks the advisory sent by who.
func (s *Seguridad) Mandar(ctx context.Context, org, avisoID int64, who string) (Mandado, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.Store.AvisoSeguridad(ctx, org, avisoID)
	if err != nil {
		return Mandado{}, err
	}
	if a.Estado != store.SegAbierto && a.Estado != store.SegMandado {
		return Mandado{}, store.ErrEncargoState
	}
	out := Mandado{Encargos: []int64{}}
	for _, x := range a.Apps {
		if x.Estado != store.SegAppAfectada {
			continue
		}
		app, err := s.Store.GetAppByID(ctx, x.AppID)
		if err != nil {
			return out, err
		}
		enc, err := s.Store.CreateEncargo(ctx, store.Encargo{
			Title: s.say("Seguridad: arreglar %s en %s (%s %s)", "Security: fix %s in %s (%s %s)", a.Aviso, app.Name, a.Paquete, x.Version),
			Body:  s.cuerpo(a, x, "", ""), App: app.Name, CreatedBy: who, OrgID: app.OrgID})
		if err != nil {
			return out, err
		}
		if err := s.enviar(ctx, app.OrgID, enc.ID, who); err != nil {
			return out, err
		}
		id := enc.ID
		if err := s.Store.PonerSegApp(ctx, a.ID, x.AppID, store.SegAppArreglando, &id, nil, "", true); err != nil {
			return out, err
		}
		out.Encargos = append(out.Encargos, enc.ID)
	}
	out.CostoMicros = s.costo(ctx, org, a.Ecosistema, len(out.Encargos))
	if a.Estado == store.SegMandado {
		out.CostoMicros += a.CostoMicros
	}
	return out, s.Store.MandarAviso(ctx, a.ID, who, out.CostoMicros)
}

// enviar sends an encargo to whoever the organization chose for Al día:
// the platform's coding agent now (past the waits for capacity), or the
// person's own agent.
func (s *Seguridad) enviar(ctx context.Context, org, id int64, who string) error {
	set, err := s.Store.AlDiaAjustesDe(ctx, org)
	if err != nil {
		return err
	}
	if set.Quien == store.AlDiaQuienPersona {
		_, err = s.Store.RouteEncargo(ctx, id, who, store.RouteLocal)
		return err
	}
	_, err = s.Store.DoEncargos(ctx, org, []int64{id}, who)
	return err
}

// cuerpo is the encargo's detail: the vulnerability, where the app runs it,
// what to update it to, the retention that holds it back, and, for another
// agent's try, what the first one tried and why it failed.
func (s *Seguridad) cuerpo(a store.SegAviso, x store.SegApp, intento, falla string) string {
	lines := []string{s.say("Una vulnerabilidad afecta a esta app: **%s** en %s %s (gravedad %s).", "A vulnerability affects this app: **%s** in %s %s (severity %s).",
		a.Aviso, a.Paquete, x.Version, a.Gravedad)}
	if a.Resumen != "" {
		lines = append(lines, a.Resumen)
	}
	if a.Razon != "" {
		lines = append(lines, s.say("Por qué (lo sugirió %s): %s", "Why (suggested by %s): %s", a.SugeridoPor, a.Razon))
	}
	if x.Archivo != "" {
		lines = append(lines, s.say("Dónde: %s.", "Where: %s.", x.Archivo))
	}
	if a.Arreglo != "" {
		lines = append(lines, s.say("Actualice %s a %s o posterior, en su rama; la ejecución la prueba en su copia corta y con la revisión de seguridad.",
			"Update %s to %s or later, on its branch; its run tests it on its short copy and with the security review.", a.Paquete, a.Arreglo))
	} else {
		lines = append(lines, s.say("Actualice %s a una versión sin la vulnerabilidad, en su rama; la ejecución la prueba en su copia corta y con la revisión de seguridad.",
			"Update %s to a version without the vulnerability, on its branch; its run tests it on its short copy and with the security review.", a.Paquete))
	}
	if x.RetencionID != nil {
		lines = append(lines, s.say("La retención #%d frena esta dependencia: una retención no esconde una vulnerabilidad. Levántela (retencion_levantar) con su porqué si la versión arreglada lo permite.",
			"Retention #%d holds this dependency back: a retention does not hide a vulnerability. Lift it (retencion_levantar) with its reason if the fixed version allows.", *x.RetencionID))
	}
	if intento != "" {
		lines = append(lines, s.say("Lo que intentó el agente anterior: %s", "What the previous agent tried: %s", intento))
	}
	if falla != "" {
		lines = append(lines, s.say("Por qué falló: %s", "Why it failed: %s", falla))
	}
	return strings.Join(lines, "\n\n")
}

// Seguir follows the fixes in the works: a branch that passed is ready for
// a person; one that failed its tests, an encargo given back, and a deploy
// that failed its verification pass to another agent; a verified deploy is
// done.
func (s *Seguridad) Seguir(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.Store.SegAppsEnCurso(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := s.seguirUna(ctx, r); err != nil {
			s.warn("security agent: following a fix", "aviso", r.Aviso.Aviso, "app", r.App, "err", err)
		}
	}
	return nil
}

func (s *Seguridad) seguirUna(ctx context.Context, r store.SegAppEnCurso) error {
	if r.Estado == store.SegAppIntegrando {
		return s.seguirDespliegue(ctx, r)
	}
	if r.EncargoID == nil {
		return nil
	}
	e, err := s.Store.Encargo(ctx, *r.EncargoID)
	if err != nil {
		return err
	}
	var run *store.Run
	if e.Status == store.EncargoDelivered || e.Status == store.EncargoReviewed {
		run, err = s.Store.LastRunOf(ctx, r.AppID, store.RamaDeEncargo(e))
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	switch {
	case (e.Status == store.EncargoDelivered || e.Status == store.EncargoReviewed) && run != nil && run.Status == store.RunSucceeded:
		if r.Estado != store.SegAppLista || r.RunID == nil || *r.RunID != run.ID {
			id := run.ID
			return s.Store.PonerSegApp(ctx, r.AvisoID, r.AppID, store.SegAppLista, nil, &id, "", false)
		}
	case e.Status == store.EncargoDelivered && run != nil && run.Status == store.RunFailed:
		return s.pasar(ctx, r, e, run, s.say("la ejecución #%d de su rama falló: %s", "run #%d of its branch failed: %s", run.ID, run.Message))
	case e.GivenBack:
		return s.pasar(ctx, r, e, nil, s.say("el agente lo devolvió: %s", "the agent gave it back: %s", ultimaNota(e)))
	case e.Status == store.EncargoCancelled:
		return s.Store.PonerSegApp(ctx, r.AvisoID, r.AppID, store.SegAppFallo, nil, nil, s.say("una persona canceló el encargo #%d", "a person cancelled encargo #%d", e.ID), false)
	case r.Estado == store.SegAppLista:
		// A person sent it back: it is in the works again.
		return s.Store.PonerSegApp(ctx, r.AvisoID, r.AppID, store.SegAppArreglando, nil, nil, "", false)
	}
	return nil
}

// ultimaNota is what the last change of an encargo said (an agent's reason
// for giving it back).
func ultimaNota(e store.Encargo) string {
	for i := len(e.Log) - 1; i >= 0; i-- {
		if e.Log[i].Note != "" {
			return e.Log[i].Note
		}
	}
	if e.Comment != "" {
		return e.Comment
	}
	return e.Result
}

// seguirDespliegue follows an app a person integrated: the first release
// after it that failed its verification passes the fix to another agent;
// one that passed is deployed.
func (s *Seguridad) seguirDespliegue(ctx context.Context, r store.SegAppEnCurso) error {
	rels, err := s.Store.ListReleases(ctx, r.AppID, 10)
	if err != nil {
		return err
	}
	var rel *store.Release
	for _, x := range rels {
		if x.RollbackOf == nil && x.CreatedAt.After(r.UpdatedAt) && (rel == nil || x.Number < rel.Number) {
			rel = x
		}
	}
	if rel == nil {
		return nil
	}
	switch rel.VerifyStatus {
	case store.VerifyPassed, store.VerifySkipped:
		return s.Store.PonerSegApp(ctx, r.AvisoID, r.AppID, store.SegAppDesplegada, nil, nil,
			s.say("desplegada en la versión #%d", "deployed in release #%d", rel.Number), false)
	case store.VerifyFailed, store.VerifyFailedKept, store.VerifyBlocked:
		var e store.Encargo
		if r.EncargoID != nil {
			e, _ = s.Store.Encargo(ctx, *r.EncargoID)
		}
		run := &store.Run{ID: 0}
		if rel.RunID != nil {
			run.ID = *rel.RunID
		}
		return s.pasar(ctx, r, e, run, s.say("la versión #%d no pasó su verificación después de desplegar: %s", "release #%d failed its verification after deploying: %s",
			rel.Number, rel.VerifyMessage))
	}
	return nil
}

// pasar hands an app's fix to another agent: a new encargo with the
// vulnerability, the branch, what the first agent tried and why it failed,
// worked on the failed run's branch; the first one is cancelled. After
// SeguridadPases hand-overs a person looks at it.
func (s *Seguridad) pasar(ctx context.Context, r store.SegAppEnCurso, e store.Encargo, run *store.Run, falla string) error {
	if e.ID != 0 && e.Status != store.EncargoReviewed && e.Status != store.EncargoCancelled {
		if _, err := s.Store.CancelEncargo(ctx, e.ID, SeguridadName, s.say("pasa a otro agente: %s", "passed to another agent: %s", falla)); err != nil {
			return err
		}
	}
	if r.Intentos > SeguridadPases {
		if err := s.Store.PonerSegApp(ctx, r.AvisoID, r.AppID, store.SegAppFallo, nil, nil, falla, false); err != nil {
			return err
		}
		if s.Notify != nil {
			s.Notify.Notify(notify.Message{Tone: notify.Warning, Key: fmt.Sprintf("seguridad-fallo:%d:%d", r.AvisoID, r.AppID),
				Subject: i18n.M("The fix of %s in %s failed every time", r.Aviso.Aviso, r.App),
				Title:   i18n.M("The fix of %s in %s failed every time", r.Aviso.Aviso, r.App),
				Summary: i18n.M("Three agents tried it and none passed: a person looks at it."),
				Details: falla, ActionURL: s.BaseURL + "/seguridad", ActionLabel: i18n.M("See the vulnerability")})
		}
		return nil
	}
	app, err := s.Store.GetAppByID(ctx, r.AppID)
	if err != nil {
		return err
	}
	rama := ""
	if e.ID != 0 {
		rama = store.RamaDeEncargo(e)
	}
	intento := s.say("(sin entrega)", "(nothing delivered)")
	if e.Result != "" {
		intento = e.Result
	}
	if rama != "" {
		intento = s.say("en la rama %s: %s", "on branch %s: %s", rama, intento)
	}
	nuevo := store.Encargo{
		Title: s.say("Seguridad (otro agente): arreglar %s en %s", "Security (another agent): fix %s in %s", r.Aviso.Aviso, app.Name),
		Body:  s.cuerpo(r.Aviso, r.SegApp, intento, falla), App: app.Name, CreatedBy: SeguridadName, ByAgent: true, OrgID: app.OrgID}
	if run != nil && run.ID != 0 {
		id := run.ID
		nuevo.RunID = &id // worked on the failed run's branch
	}
	enc, err := s.Store.CreateEncargo(ctx, nuevo)
	if err != nil {
		return err
	}
	if err := s.enviar(ctx, app.OrgID, enc.ID, SeguridadName); err != nil {
		return err
	}
	id := enc.ID
	return s.Store.PonerSegApp(ctx, r.AvisoID, r.AppID, store.SegAppConOtro, &id, nil, falla, true)
}

// Desplegada is what «Deploy to all now» did with one app.
type Desplegada struct {
	App   string `json:"app"`
	Rama  string `json:"rama,omitempty"`
	RunID int64  `json:"runId,omitempty"`
	Error string `json:"error,omitempty"`
}

// Integrar merges a branch of an app that passed (platform.Integrar).
type Integrar func(ctx context.Context, app *store.App, branch, who string) (*store.Run, error)

// Desplegar integrates at once, not in batches, every branch of an
// advisory's apps that passed: each one deploys as its default branch's
// run does. Only a person presses it (the API's route; no MCP tool does).
func (s *Seguridad) Desplegar(ctx context.Context, org, avisoID int64, who string, integrar Integrar) ([]Desplegada, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.Store.AvisoSeguridad(ctx, org, avisoID)
	if err != nil {
		return nil, err
	}
	var listas []store.SegApp
	for _, x := range a.Apps {
		if x.Estado == store.SegAppLista && x.EncargoID != nil {
			listas = append(listas, x)
		}
	}
	out := make([]Desplegada, len(listas))
	var wg sync.WaitGroup
	for i, x := range listas {
		wg.Add(1)
		go func(i int, x store.SegApp) {
			defer wg.Done()
			out[i] = s.desplegarUna(ctx, a, x, who, integrar)
		}(i, x)
	}
	wg.Wait()
	if len(listas) > 0 {
		if err := s.Store.DesplegarAviso(ctx, a.ID, who); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *Seguridad) desplegarUna(ctx context.Context, a store.SegAviso, x store.SegApp, who string, integrar Integrar) Desplegada {
	d := Desplegada{App: x.App}
	e, err := s.Store.Encargo(ctx, *x.EncargoID)
	if err != nil {
		d.Error = err.Error()
		return d
	}
	app, err := s.Store.GetAppByID(ctx, x.AppID)
	if err != nil {
		d.Error = err.Error()
		return d
	}
	d.Rama = store.RamaDeEncargo(e)
	run, err := integrar(ctx, app, d.Rama, who)
	if err != nil {
		d.Error = err.Error()
		return d
	}
	d.RunID = run.ID
	if e.Status == store.EncargoDelivered {
		if _, err := s.Store.ReviewEncargo(ctx, e.ID, who, true, ""); err != nil && !errors.Is(err, store.ErrEncargoState) {
			s.warn("security agent: mark the encargo reviewed", "encargo", e.ID, "err", err)
		}
	}
	id := run.ID
	if err := s.Store.PonerSegApp(ctx, a.ID, x.AppID, store.SegAppIntegrando, nil, &id, "", false); err != nil {
		d.Error = err.Error()
	}
	return d
}

// SugerirSeguridad is Sugerir for the MCP's seguridad_sugerir
// (ruta.Sugeridor).
func (s *Seguridad) SugerirSeguridad(ctx context.Context, org int64, sg ruta.SugerenciaSeguridad, quien string) (store.SegAviso, error) {
	return s.Sugerir(ctx, org, Sugerencia{Aviso: sg.Aviso, Ecosistema: sg.Ecosistema, Paquete: sg.Paquete, Afectadas: sg.Afectadas,
		ActualizarA: sg.ActualizarA, Apps: sg.Apps, Razon: sg.Razon, Urgencia: sg.Urgencia}, quien)
}

var _ ruta.Sugeridor = (*Seguridad)(nil)
