package platform

import (
	"context"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Peldaños 3 (encargo 174, decision 306): what the steps' history says.
//
//   - Suggestions: a slow step that hardly fails runs, on a branch, from
//     «Every push» on every push; from «Ready to integrate» it would run
//     about once per branch and still catch its failures before merging.
//     A step that fails often at «Ready» is better run from the first push.
//   - Olfato: the folders branches had changed when a step broke. When a
//     branch touches them, that step runs from «Every push» on it, and the
//     run says why. It can be turned off for an app.
//   - Simulator: which steps a change to some folders would run at a rung,
//     and how many minutes they take.
//   - Savings: what each run took against running all of it.

const (
	// historialDias is how far back the history goes, as decision 306
	// counted it.
	historialDias = 14
	// historialVigencia is how long a history read is kept.
	historialVigencia = 10 * time.Minute

	// A step is suggested «Ready to integrate» when it ran at least
	// subirMinCorridas times on branches, its median is at least subirMinSeg,
	// at most subirMaxTasa of those runs failed, and it ran more than
	// subirEnviosPorRama times per branch.
	subirMinCorridas   = 10
	subirMinSeg        = 300
	subirMaxTasa       = 0.05
	subirEnviosPorRama = 1.5
	// A step at «Ready» is suggested «Every push» when it ran at least
	// bajarMinCorridas times and at least bajarMinTasa of them failed.
	bajarMinCorridas = 5
	bajarMinTasa     = 0.2

	// A folder is olfato for a step when at least olfatoMinFallas of the
	// step's failures had changed it, and the step failed in at least
	// olfatoMinTasa (and twice the step's own rate) of the runs that
	// changed it. Folders count up to olfatoProfundidad levels deep, and a
	// step keeps at most olfatoMaxRutas of them.
	olfatoMinFallas   = 2
	olfatoMinTasa     = 0.25
	olfatoProfundidad = 3
	olfatoMaxRutas    = 5

	// rellenarPorVez is how many old runs' files are read from the forja
	// at a time, for the olfato to learn from runs before Peldaños 3.
	rellenarPorVez = 40
)

// HistPaso is what a step's history says.
type HistPaso struct {
	Paso string `json:"paso"`
	// Corridas, Fallas and Ramas count its runs on branches (not the
	// default branch), its failures among them and the branches.
	Corridas int `json:"corridas"`
	Fallas   int `json:"fallas"`
	Ramas    int `json:"ramas"`
	// MedianaSeg is how long it takes, the median of the runs that passed
	// (of every run, when none passed), branches and default branch alike.
	MedianaSeg int `json:"medianaSeg"`
	// ConArchivos is how many of its branch runs have their files known:
	// what the olfato learned from.
	ConArchivos int `json:"conArchivos"`
	// Rutas are its olfato: the folders that preceded its failures.
	Rutas []store.RutaOlfato `json:"rutas,omitempty"`
}

// Historial is the steps' history of an app over the last historialDias.
type Historial struct {
	Dias  int                  `json:"dias"`
	Pasos map[string]*HistPaso `json:"pasos"`
	// Ejecuciones and Ramas count the app's branch runs and branches;
	// SinArchivos those runs whose files are not known yet (being read).
	Ejecuciones int `json:"ejecuciones"`
	Ramas       int `json:"ramas"`
	SinArchivos int `json:"sinArchivos"`
}

// enviosPorRama is how many runs a branch had, on average.
func (h Historial) enviosPorRama() float64 {
	if h.Ramas == 0 {
		return 1
	}
	return float64(h.Ejecuciones) / float64(h.Ramas)
}

// mediana is a step's median in seconds, 0 when the history has none.
func (h Historial) mediana(paso string) int {
	if hp := h.Pasos[paso]; hp != nil {
		return hp.MedianaSeg
	}
	return 0
}

// calcularHistorial adds up the steps' history (store.HistorialPasos).
func calcularHistorial(rows []store.PasoHist) Historial {
	h := Historial{Dias: historialDias, Pasos: map[string]*HistPaso{}}
	type corrida struct {
		fallo bool
		rutas []string
	}
	pasados, todos := map[string][]int{}, map[string][]int{}
	ramas := map[string]map[string]bool{}
	conArchivos := map[string][]corrida{}
	runs, runsSin, todasRamas := map[int64]bool{}, map[int64]bool{}, map[string]bool{}
	for _, r := range rows {
		hp := h.Pasos[r.Paso]
		if hp == nil {
			hp = &HistPaso{Paso: r.Paso}
			h.Pasos[r.Paso] = hp
		}
		todos[r.Paso] = append(todos[r.Paso], r.Seg)
		if !r.Fallo {
			pasados[r.Paso] = append(pasados[r.Paso], r.Seg)
		}
		if r.Deploy {
			continue
		}
		runs[r.RunID] = true
		todasRamas[r.Branch] = true
		hp.Corridas++
		if r.Fallo {
			hp.Fallas++
		}
		if ramas[r.Paso] == nil {
			ramas[r.Paso] = map[string]bool{}
		}
		ramas[r.Paso][r.Branch] = true
		if r.ConArchivos {
			conArchivos[r.Paso] = append(conArchivos[r.Paso], corrida{fallo: r.Fallo, rutas: rutasDe(r.Archivos)})
		} else if !r.Leido {
			runsSin[r.RunID] = true
		}
	}
	h.Ejecuciones, h.Ramas, h.SinArchivos = len(runs), len(todasRamas), len(runsSin)
	for id, hp := range h.Pasos {
		hp.Ramas = len(ramas[id])
		if len(pasados[id]) > 0 {
			hp.MedianaSeg = mediana(pasados[id])
		} else {
			hp.MedianaSeg = mediana(todos[id])
		}
		cs := conArchivos[id]
		hp.ConArchivos = len(cs)
		fallas := 0
		porRuta := map[string]*store.RutaOlfato{}
		for _, c := range cs {
			if c.fallo {
				fallas++
			}
			for _, ruta := range c.rutas {
				ro := porRuta[ruta]
				if ro == nil {
					ro = &store.RutaOlfato{Ruta: ruta}
					porRuta[ruta] = ro
				}
				ro.Corridas++
				if c.fallo {
					ro.Fallas++
				}
			}
		}
		hp.Rutas = olfatoDe(porRuta, fallas, len(cs))
	}
	return h
}

// olfatoDe chooses a step's olfato among the folders its runs changed:
// those that preceded enough of its failures, and failed it far more often
// than its other runs did. A folder is left out when a deeper one inside it
// explains the same failures, and when every run changed it (it tells
// nothing apart).
func olfatoDe(porRuta map[string]*store.RutaOlfato, fallas, corridas int) []store.RutaOlfato {
	if fallas < olfatoMinFallas || corridas == 0 {
		return nil
	}
	min := max(olfatoMinTasa, 2*float64(fallas)/float64(corridas))
	var keep []store.RutaOlfato
	for _, ro := range porRuta {
		if ro.Fallas >= olfatoMinFallas && ro.Corridas < corridas && float64(ro.Fallas)/float64(ro.Corridas) >= min {
			keep = append(keep, *ro)
		}
	}
	var out []store.RutaOlfato
	for _, a := range keep {
		deeper := false
		for _, b := range keep {
			if b.Ruta != a.Ruta && strings.HasSuffix(a.Ruta, "/") && strings.HasPrefix(b.Ruta, a.Ruta) && b.Fallas == a.Fallas {
				deeper = true
				break
			}
		}
		if !deeper {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fallas != out[j].Fallas {
			return out[i].Fallas > out[j].Fallas
		}
		ti := float64(out[i].Fallas) / float64(out[i].Corridas)
		tj := float64(out[j].Fallas) / float64(out[j].Corridas)
		if ti != tj {
			return ti > tj
		}
		return out[i].Ruta < out[j].Ruta
	})
	if len(out) > olfatoMaxRutas {
		out = out[:olfatoMaxRutas]
	}
	return out
}

// rutasDe are the folders files are in, each up to olfatoProfundidad
// levels ("web/", "web/src/", "web/src/i18n/"), and a file at the top of
// the repository as itself ("go.mod"), once each.
func rutasDe(files []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(r string) {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, f := range files {
		f = strings.TrimPrefix(path.Clean("/"+f), "/")
		parts := strings.Split(f, "/")
		if len(parts) == 1 {
			add(f)
			continue
		}
		for i := 1; i < len(parts) && i <= olfatoProfundidad; i++ {
			add(strings.Join(parts[:i], "/") + "/")
		}
	}
	return out
}

// mediana is the median of xs (the lower middle when even), 0 when empty.
func mediana(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[(len(s)-1)/2]
}

// tocaRuta reports whether a changed file, or a folder (the simulator's),
// falls in an olfato folder ("web/src/i18n/") or is that top file.
func tocaRuta(cambios []string, ruta string) bool {
	for _, c := range cambios {
		c = strings.Trim(c, "/")
		if !strings.HasSuffix(ruta, "/") {
			if c == ruta {
				return true
			}
			continue
		}
		if strings.HasPrefix(c+"/", ruta) || strings.HasPrefix(ruta, c+"/") {
			return true
		}
	}
	return false
}

// aplicarOlfato brings down to «Every push» each step whose olfato the
// change touches, and the steps it waits for: a step from «In review» or
// «Ready to integrate» that broke before when branches changed those
// folders runs from the first push on this branch. Steps on request, and
// those of «On main» (deploys), are left as they are. It returns the steps
// (a copy) and what it brought down, and why.
func aplicarOlfato(steps []pipeline.Step, h Historial, cambios []string) ([]pipeline.Step, []store.OlfatoPaso) {
	out := slices.Clone(steps)
	at := make(map[string]int, len(out))
	for i := range out {
		at[out[i].ID] = i
	}
	var bajan []store.OlfatoPaso
	bajo := map[string]bool{}
	for _, st := range out {
		if st.APedido || st.Desde <= spec.RungPush || st.Desde >= spec.RungMain {
			continue
		}
		hp := h.Pasos[st.ID]
		if hp == nil {
			continue
		}
		var toca []store.RutaOlfato
		for _, r := range hp.Rutas {
			if tocaRuta(cambios, r.Ruta) {
				toca = append(toca, r)
			}
		}
		if len(toca) > 0 {
			bajan = append(bajan, store.OlfatoPaso{Paso: st.ID, Desde: st.Desde, Rutas: toca})
			bajo[st.ID] = true
		}
	}
	// What they wait for comes down with them, or they could not run.
	for i := 0; i < len(bajan); i++ {
		st := out[at[bajan[i].Paso]]
		for _, d := range st.DependsOn {
			j, ok := at[d]
			if !ok || bajo[d] || out[j].Desde <= spec.RungPush {
				continue
			}
			bajo[d] = true
			por := bajan[i].Por
			if por == "" {
				por = bajan[i].Paso
			}
			bajan = append(bajan, store.OlfatoPaso{Paso: d, Desde: out[j].Desde, Por: por})
		}
	}
	for _, b := range bajan {
		out[at[b.Paso]].Desde = spec.RungPush
	}
	sort.Slice(bajan, func(i, j int) bool { return bajan[i].Paso < bajan[j].Paso })
	return out, bajan
}

// Sugerencia is a change of rung the history suggests for a step:
// subir (up to «Ready to integrate», with the machine time it saves over
// the history's days) or bajar (down to «Every push», with what it costs).
type Sugerencia struct {
	Tipo       string `json:"tipo"`
	Paso       string `json:"paso"`
	Desde      int    `json:"desde"`
	Hacia      int    `json:"hacia"`
	Corridas   int    `json:"corridas"`
	Fallas     int    `json:"fallas"`
	Ramas      int    `json:"ramas"`
	MedianaSeg int    `json:"medianaSeg"`
	// AhorroSeg is what it saves in seconds over the history's days
	// (negative: what it costs).
	AhorroSeg int `json:"ahorroSeg"`
	// Rutas are the step's olfato: with it on, those branches still run
	// it from the first push.
	Rutas []store.RutaOlfato `json:"rutas,omitempty"`
}

const (
	SugerenciaSubir = "subir"
	SugerenciaBajar = "bajar"
)

// sugerencias are the changes of rung the history suggests for the steps
// of the app's plan, the most machine time first. Builds are left out: a
// branch's preview needs its images.
func sugerencias(steps []pipeline.Step, h Historial) []Sugerencia {
	var out []Sugerencia
	for _, st := range steps {
		hp := h.Pasos[st.ID]
		if hp == nil || st.APedido || st.Kind == pipeline.KindBuild || hp.Corridas == 0 {
			continue
		}
		tasa := float64(hp.Fallas) / float64(hp.Corridas)
		base := Sugerencia{Paso: st.ID, Desde: st.Desde, Corridas: hp.Corridas, Fallas: hp.Fallas, Ramas: hp.Ramas, MedianaSeg: hp.MedianaSeg, Rutas: hp.Rutas}
		switch {
		case st.Desde < spec.RungReady && hp.Corridas >= subirMinCorridas && hp.MedianaSeg >= subirMinSeg &&
			tasa <= subirMaxTasa && hp.Ramas > 0 && float64(hp.Corridas)/float64(hp.Ramas) > subirEnviosPorRama:
			base.Tipo, base.Hacia = SugerenciaSubir, spec.RungReady
			base.AhorroSeg = (hp.Corridas - hp.Ramas) * hp.MedianaSeg
		case st.Desde == spec.RungReady && hp.Corridas >= bajarMinCorridas && tasa >= bajarMinTasa:
			base.Tipo, base.Hacia = SugerenciaBajar, spec.RungPush
			base.AhorroSeg = -int(max(h.enviosPorRama()-1, 0) * float64(hp.Ramas*hp.MedianaSeg))
		default:
			continue
		}
		out = append(out, base)
	}
	sort.Slice(out, func(i, j int) bool {
		ai, aj := abs(out[i].AhorroSeg), abs(out[j].AhorroSeg)
		if ai != aj {
			return ai > aj
		}
		return out[i].Paso < out[j].Paso
	})
	return out
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// ahorroDe is a run's machine time: what its steps took, and what running
// every step would have taken, with the median of each that did not run
// (waited, was on request, reused or skipped).
func ahorroDe(steps []store.Step, h Historial) store.Ahorro {
	var a store.Ahorro
	for _, st := range steps {
		ran := (st.Status == string(pipeline.StatusSucceeded) || st.Status == string(pipeline.StatusFailed)) &&
			st.StartedAt != nil && st.FinishedAt != nil
		if ran {
			seg := int(max(st.FinishedAt.Sub(*st.StartedAt), 0) / time.Second)
			a.Corridos += seg
			a.Todo += seg
			continue
		}
		a.Todo += h.mediana(st.ID)
	}
	return a
}

// Estados of a step in the simulator.
const (
	SimCorre      = "corre"       // it runs
	SimEspera     = "espera"      // waits for a higher rung
	SimAPedido    = "a_pedido"    // on request: only when someone asks
	SimSinCambios = "sin_cambios" // its folder did not change: skipped
	SimSeReusa    = "se_reusa"    // on main, its image is reused
)

// FilaSimulada is one step in the simulator.
type FilaSimulada struct {
	Paso   string             `json:"paso"`
	Estado string             `json:"estado"`
	Desde  int                `json:"desde"`
	Olfato []store.RutaOlfato `json:"olfato,omitempty"`
	Por    string             `json:"por,omitempty"`
	Seg    int                `json:"seg"`
}

// Simulacion is what a change would run at a rung.
type Simulacion struct {
	Peldano  int            `json:"peldano"`
	Carpetas []string       `json:"carpetas"`
	Filas    []FilaSimulada `json:"filas"`
	SegCorre int            `json:"segCorre"`
	SegTodo  int            `json:"segTodo"`
	// SinDatos are steps with no history: their minutes are not known.
	SinDatos []string `json:"sinDatos,omitempty"`
}

// limpiarCarpetas are the simulator's folders as paths of the repository
// ("web/src", "go.mod"), once each; "." or "/" means everything.
func limpiarCarpetas(in []string) []string {
	var out []string
	for _, c := range in {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		c = strings.Trim(path.Clean("/"+c), "/")
		if c == "" {
			c = "."
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// tocaCarpetas reports whether a change to folders touches a step's folder
// or a watched path: a folder inside it, or one that holds it. No folders,
// or ".", touch everything.
func tocaCarpetas(carpetas []string, dir string, watch []string) bool {
	if len(carpetas) == 0 {
		return true
	}
	for _, c := range carpetas {
		if c == "." {
			return true
		}
		for _, p := range append([]string{dir}, watch...) {
			p = strings.Trim(path.Clean("/"+p), "/")
			if p == "" || c == p || strings.HasPrefix(c, p+"/") || strings.HasPrefix(p, c+"/") {
				return true
			}
		}
	}
	return false
}

// carpetaPaso is a step's folder and watch paths, as the spec says.
func carpetaPaso(sp spec.Spec, st pipeline.Step) (string, []string) {
	if st.Kind == pipeline.KindTask {
		for _, t := range sp.Tasks {
			if pipeline.TaskStepID(t.Name) == st.ID {
				return t.Path, t.Watch
			}
		}
		return st.Path, nil
	}
	for _, j := range sp.Jobs {
		if j.ImageKey() == st.Service {
			return j.Path, j.Watch
		}
	}
	return carpetaDe(sp, st.Service)
}

// simular says which steps of sp (planned: steps) a change to carpetas
// would run at rung peldano, with the olfato when on, and the minutes of
// each from the history. Like a run: a step on request waits for someone,
// one above the rung waits; on a branch a task (or a test with mode:
// changes) whose folder did not change is skipped; on main what did not
// change since the last release reuses its image or is skipped.
func simular(sp spec.Spec, steps []pipeline.Step, h Historial, olfato bool, carpetas []string, peldano int) Simulacion {
	carpetas = limpiarCarpetas(carpetas)
	sim := Simulacion{Peldano: peldano, Carpetas: carpetas, Filas: []FilaSimulada{}}
	if sim.Carpetas == nil {
		sim.Carpetas = []string{}
	}
	var ol []store.OlfatoPaso
	if olfato && peldano < spec.RungMain && len(carpetas) > 0 {
		steps, ol = aplicarOlfato(steps, h, carpetas)
	}
	porOlfato := map[string]store.OlfatoPaso{}
	for _, o := range ol {
		porOlfato[o.Paso] = o
	}
	reusado := map[string]bool{} // image keys whose build is reused on main
	if peldano >= spec.RungMain {
		for _, st := range steps {
			if st.Kind == pipeline.KindBuild {
				dir, watch := carpetaPaso(sp, st)
				if !tocaCarpetas(carpetas, dir, watch) {
					reusado[st.Service] = true
				}
			}
		}
	}
	for _, st := range steps {
		f := FilaSimulada{Paso: st.ID, Desde: st.Desde, Seg: h.mediana(st.ID), Estado: SimCorre}
		if o, ok := porOlfato[st.ID]; ok {
			f.Desde, f.Olfato, f.Por = o.Desde, o.Rutas, o.Por
		}
		dir, watch := carpetaPaso(sp, st)
		toca := tocaCarpetas(carpetas, dir, watch)
		_, olf := porOlfato[st.ID]
		switch {
		case st.APedido:
			f.Estado = SimAPedido
		case st.Desde > peldano:
			f.Estado = SimEspera
		case peldano >= spec.RungMain && reusado[st.Service] && (st.Kind == pipeline.KindBuild || (st.Kind == pipeline.KindTest && st.Modo != spec.ModeAlways)):
			f.Estado = SimSeReusa
		case !olf && !toca && st.Kind == pipeline.KindTask && st.Modo != spec.ModeAlways:
			f.Estado = SimSinCambios
		case !olf && !toca && st.Kind == pipeline.KindTest && st.Modo == spec.ModeChanges:
			f.Estado = SimSinCambios
		}
		if f.Seg == 0 {
			sim.SinDatos = append(sim.SinDatos, st.ID)
		}
		sim.SegTodo += f.Seg
		if f.Estado == SimCorre {
			sim.SegCorre += f.Seg
		}
		sim.Filas = append(sim.Filas, f)
	}
	return sim
}

// ---- the platform's side ----

// historiales keeps each app's history for historialVigencia, and whether
// its old runs' files are being read.
type historiales struct {
	mu         sync.Mutex
	porApp     map[int64]historialLeido
	rellenando map[int64]bool
}

type historialLeido struct {
	h  Historial
	at time.Time
}

// Historial is the app's steps' history over the last historialDias. Runs
// from before Peldaños 3 have no files: they are read from the forja in
// the background, a few at a time, and the olfato learns from them as
// they come.
func (p *Platform) Historial(ctx context.Context, app *store.App) (Historial, error) {
	p.historiales.mu.Lock()
	if c, ok := p.historiales.porApp[app.ID]; ok && time.Since(c.at) < historialVigencia {
		p.historiales.mu.Unlock()
		return c.h, nil
	}
	p.historiales.mu.Unlock()
	rows, err := p.Store.HistorialPasos(ctx, app.ID, time.Now().AddDate(0, 0, -historialDias))
	if err != nil {
		return Historial{Dias: historialDias, Pasos: map[string]*HistPaso{}}, err
	}
	h := calcularHistorial(rows)
	p.historiales.mu.Lock()
	if p.historiales.porApp == nil {
		p.historiales.porApp = map[int64]historialLeido{}
		p.historiales.rellenando = map[int64]bool{}
	}
	p.historiales.porApp[app.ID] = historialLeido{h: h, at: time.Now()}
	rellenar := h.SinArchivos > 0 && !p.historiales.rellenando[app.ID]
	if rellenar {
		p.historiales.rellenando[app.ID] = true
	}
	p.historiales.mu.Unlock()
	if rellenar {
		go p.rellenarArchivos(app)
	}
	return h, nil
}

// olvidarHistorial drops the app's kept history: the next read is fresh.
func (p *Platform) olvidarHistorial(appID int64) {
	p.historiales.mu.Lock()
	delete(p.historiales.porApp, appID)
	p.historiales.mu.Unlock()
}

// rellenarArchivos reads from the forja the files of the app's branch runs
// from before Peldaños 3 (those with failures first), rellenarPorVez of
// them, against the default branch as it was when each ran (its latest
// deploy run before it). A run whose files cannot be read is recorded as
// unknown, so it is not asked for again.
func (p *Platform) rellenarArchivos(app *store.App) {
	defer func() {
		p.historiales.mu.Lock()
		delete(p.historiales.rellenando, app.ID)
		p.historiales.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	runs, err := p.Store.RunsSinArchivos(ctx, app.ID, time.Now().AddDate(0, 0, -historialDias), rellenarPorVez)
	if err != nil {
		p.Log.Warn("olfato: the runs whose files are not known", "app", app.Name, "err", err)
		return
	}
	leidos := 0
	for _, r := range runs {
		var files []string
		complete := false
		if base, err := p.Store.ShaPrincipalAntes(ctx, app.ID, r.CreatedAt); err == nil && fullSHA.MatchString(base) && fullSHA.MatchString(r.SHA) {
			if f, c, err := p.repos(app).ChangedFiles(ctx, app.InstallationID, app.Repo, base, r.SHA); err == nil {
				files, complete = f, c
			}
		}
		if err := p.Store.GuardarArchivos(ctx, r.ID, files, complete); err != nil {
			p.Log.Warn("olfato: record a run's files", "app", app.Name, "run", r.ID, "err", err)
			return
		}
		leidos++
	}
	if leidos > 0 {
		p.Log.Info("olfato: read the files of earlier runs", "app", app.Name, "runs", leidos)
		p.olvidarHistorial(app.ID)
	}
}

// conAjustes is sp with the rungs set in the app's Settings.
func (p *Platform) conAjustes(ctx context.Context, app *store.App, sp spec.Spec) (spec.Spec, store.PeldanosApp) {
	pa, err := p.Store.LeerPeldanosApp(ctx, app.ID)
	if err != nil {
		p.Log.Warn("rungs: the app's settings", "app", app.Name, "err", err)
		return sp, store.PeldanosApp{Olfato: true, Ajustes: map[string]string{}}
	}
	return spec.AjustarPeldanos(sp, pa.Ajustes), pa
}

// olfatear records the files a branch's run changed and, when the app's
// olfato is on, brings down to «Every push» the steps whose olfato they
// touch (aplicarOlfato), saying why on the run. It returns the steps and
// the ids it brought down.
func (p *Platform) olfatear(ctx context.Context, app *store.App, run *store.Run, steps []pipeline.Step, olfato bool) ([]pipeline.Step, map[string]bool) {
	if run.Deploy {
		return steps, nil
	}
	files, complete, ok := p.branchFiles(ctx, app, run)
	if !ok {
		return steps, nil
	}
	if err := p.Store.GuardarArchivos(ctx, run.ID, files, complete); err != nil {
		p.Log.Warn("olfato: record the run's files", "app", app.Name, "run", run.ID, "err", err)
	}
	if !olfato {
		return steps, nil
	}
	h, err := p.Historial(ctx, app)
	if err != nil {
		p.Log.Warn("olfato: the steps' history", "app", app.Name, "err", err)
		return steps, nil
	}
	steps, bajan := aplicarOlfato(steps, h, files)
	if err := p.Store.GuardarOlfato(ctx, run.ID, bajan); err != nil {
		p.Log.Warn("olfato: record why steps came down", "app", app.Name, "run", run.ID, "err", err)
	}
	ids := map[string]bool{}
	for _, b := range bajan {
		ids[b.Paso] = true
	}
	return steps, ids
}

// anotarAhorro records what a finished run took against running all of it.
func (p *Platform) anotarAhorro(ctx context.Context, app *store.App, runID int64) {
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return
	}
	h, err := p.Historial(ctx, app)
	if err != nil {
		return
	}
	a := ahorroDe(run.Steps, h)
	if a.Todo == 0 {
		return
	}
	if err := p.Store.GuardarAhorro(ctx, runID, a); err != nil {
		p.Log.Warn("rungs: record the run's savings", "app", app.Name, "run", runID, "err", err)
	}
}

// PeldanosVista is what the app's Settings show of its rungs: its
// settings, the history and its suggestions.
type PeldanosVista struct {
	Ajustes     store.PeldanosApp `json:"ajustes"`
	Historial   Historial         `json:"historial"`
	Sugerencias []Sugerencia      `json:"sugerencias"`
	// Desde is the rung each step of the default branch's plan runs from,
	// with the settings.
	Desde map[string]int `json:"desde"`
}

// Peldanos is the app's rungs as its Settings show them.
func (p *Platform) Peldanos(ctx context.Context, app *store.App) (PeldanosVista, error) {
	sp, pa := p.conAjustes(ctx, app, app.Spec)
	h, err := p.Historial(ctx, app)
	if err != nil {
		return PeldanosVista{}, err
	}
	steps := pipeline.Plan(app.Name, p.Config.Registry, sp)
	desde := map[string]int{}
	for _, st := range steps {
		desde[st.ID] = st.Desde
	}
	s := sugerencias(steps, h)
	if s == nil {
		s = []Sugerencia{}
	}
	return PeldanosVista{Ajustes: pa, Historial: h, Sugerencias: s, Desde: desde}, nil
}

// Simular is what a change to carpetas would run at rung peldano, with the
// app's settings and olfato.
func (p *Platform) Simular(ctx context.Context, app *store.App, carpetas []string, peldano int) (Simulacion, error) {
	sp, pa := p.conAjustes(ctx, app, app.Spec)
	h, err := p.Historial(ctx, app)
	if err != nil {
		return Simulacion{}, err
	}
	return simular(sp, pipeline.Plan(app.Name, p.Config.Registry, sp), h, pa.Olfato, carpetas, peldano), nil
}

// PasoDelPlan reports whether step is one of the app's steps (default
// branch's rendimiento.yaml): only those take a rung setting.
func (p *Platform) PasoDelPlan(app *store.App, step string) bool {
	for _, st := range pipeline.Plan(app.Name, p.Config.Registry, app.Spec) {
		if st.ID == step {
			return true
		}
	}
	return false
}
