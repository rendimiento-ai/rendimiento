package store

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// ARatosNodo is what a node «a ratos» does while it is on, as its drawer on
// the Environment page sets it (Ruta pendiente 199). The zero value is the
// default: it builds the other half of images, runs tests and moves a step
// it shut down under to another node; with it off, images are of one
// architecture without waiting.
type ARatosNodo struct {
	// SinOtraMitad: it builds no half of images.
	SinOtraMitad bool `json:"sinOtraMitad,omitempty"`
	// SinPruebas: no test steps go to it.
	SinPruebas bool `json:"sinPruebas,omitempty"`
	// SinReintento: a step it shut down under fails instead of running again
	// on another node.
	SinReintento bool `json:"sinReintento,omitempty"`
	// Esperar: while it is off, a build waits for it up to EsperaARatos, so
	// its image has both architectures.
	Esperar bool `json:"esperar,omitempty"`
}

// EsperaARatos is the longest a build waits for an off node «a ratos».
const EsperaARatos = 30 * time.Minute

// MarcarEncendido notes whether a node «a ratos» is on now: a stretch opens
// when it comes on and closes when it goes off. Calling it again with the
// same state changes nothing, from any number of processes.
func (s *Store) MarcarEncendido(ctx context.Context, nodo string, on bool) error {
	if on {
		_, err := s.pool.Exec(ctx, `INSERT INTO nodos_encendidos (nodo) VALUES ($1) ON CONFLICT (nodo) WHERE hasta IS NULL DO NOTHING`, nodo)
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE nodos_encendidos SET hasta = now() WHERE nodo = $1 AND hasta IS NULL`, nodo)
	return err
}

// CifrasNodo is what a node did, for its drawer on the Environment page and
// the data by node (Ruta pendiente 201).
type CifrasNodo struct {
	Nodo string `json:"nodo"`
	// PrendidaDesde is when its stretch on began (nodes «a ratos» only).
	PrendidaDesde *time.Time `json:"prendidaDesde,omitempty"`
	// HorasSemana are the hours it was on in the last 7 days (nodes «a
	// ratos» only).
	HorasSemana float64 `json:"horasSemana"`
	// Today: the steps that ran on it since midnight (UTC), and of them the
	// builds (an image, or one of its halves).
	PasosHoy    int `json:"pasosHoy"`
	ImagenesHoy int `json:"imagenesHoy"`
	// The last 7 days: its steps, how many failed, and the minutes they took.
	PasosSemana   int         `json:"pasosSemana"`
	FallasSemana  int         `json:"fallasSemana"`
	MinutosSemana float64     `json:"minutosSemana"`
	Apps          []CifrasApp `json:"apps"`
	// Nodos are every node's last 7 days, this one included, to compare.
	Nodos []NodoSemana `json:"nodos"`
}

// NodoSemana is one node's steps in the last 7 days.
type NodoSemana struct {
	Nodo    string  `json:"nodo"`
	Pasos   int     `json:"pasos"`
	Fallas  int     `json:"fallas"`
	Minutos float64 `json:"minutos"`
}

// CifrasApp is one app's steps on a node in the last 7 days.
type CifrasApp struct {
	App     string  `json:"app"`
	Pasos   int     `json:"pasos"`
	Fallas  int     `json:"fallas"`
	Minutos float64 `json:"minutos"`
}

// CifrasDeNodo counts what ran on a node: today, and the last 7 days by app.
func (s *Store) CifrasDeNodo(ctx context.Context, nodo string, now time.Time) (CifrasNodo, error) {
	c := CifrasNodo{Nodo: nodo, Apps: []CifrasApp{}, Nodos: []NodoSemana{}}
	semana, hoy := now.Add(-7*24*time.Hour), now.UTC().Truncate(24*time.Hour)
	b, _ := json.Marshal([]map[string]string{{"nodo": nodo}})
	donde := string(b)
	err := s.pool.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE st.started_at >= $3),
			count(*) FILTER (WHERE st.started_at >= $3 AND st.kind = 'build'),
			count(*),
			count(*) FILTER (WHERE st.status = 'failed'),
			coalesce(sum(extract(epoch FROM st.finished_at - st.started_at)) FILTER (WHERE st.finished_at IS NOT NULL), 0) / 60
		FROM steps st WHERE st.lugares @> $1::jsonb AND st.started_at >= $2`, donde, semana, hoy).
		Scan(&c.PasosHoy, &c.ImagenesHoy, &c.PasosSemana, &c.FallasSemana, &c.MinutosSemana)
	if err != nil {
		return c, err
	}
	rows, err := s.pool.Query(ctx, `SELECT a.name, count(*), count(*) FILTER (WHERE st.status = 'failed'),
			coalesce(sum(extract(epoch FROM st.finished_at - st.started_at)) FILTER (WHERE st.finished_at IS NOT NULL), 0) / 60
		FROM steps st JOIN runs r ON r.id = st.run_id JOIN apps a ON a.id = r.app_id
		WHERE st.lugares @> $1::jsonb AND st.started_at >= $2
		GROUP BY a.name ORDER BY count(*) DESC, a.name LIMIT 10`, donde, semana)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var a CifrasApp
		if err := rows.Scan(&a.App, &a.Pasos, &a.Fallas, &a.Minutos); err != nil {
			rows.Close()
			return c, err
		}
		c.Apps = append(c.Apps, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c, err
	}
	if c.Nodos, err = s.NodosSemana(ctx, now); err != nil {
		return c, err
	}
	var desde time.Time
	err = s.pool.QueryRow(ctx, `SELECT desde FROM nodos_encendidos WHERE nodo = $1 AND hasta IS NULL`, nodo).Scan(&desde)
	switch {
	case err == nil:
		c.PrendidaDesde = &desde
	case !errors.Is(err, pgx.ErrNoRows):
		return c, err
	}
	err = s.pool.QueryRow(ctx, `SELECT coalesce(sum(extract(epoch FROM least(coalesce(hasta, $3), $3) - greatest(desde, $2))), 0) / 3600
		FROM nodos_encendidos WHERE nodo = $1 AND coalesce(hasta, $3) > $2`, nodo, semana, now).Scan(&c.HorasSemana)
	return c, err
}

// minutos is the SQL for the minutes a set of steps took.
const minutos = `coalesce(sum(extract(epoch FROM st.finished_at - st.started_at)) FILTER (WHERE st.finished_at IS NOT NULL), 0) / 60`

// NodosSemana counts every node's steps in the last 7 days. A step built on
// two nodes (an image's two halves) counts on each.
func (s *Store) NodosSemana(ctx context.Context, now time.Time) ([]NodoSemana, error) {
	rows, err := s.pool.Query(ctx, `SELECT l->>'nodo', count(*), count(*) FILTER (WHERE st.status = 'failed'), `+minutos+`
		FROM steps st CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(st.lugares) = 'array' THEN st.lugares ELSE '[]' END) l
		WHERE st.started_at >= $1 AND coalesce(l->>'nodo', '') <> ''
		GROUP BY 1 ORDER BY count(*) DESC, 1`, now.Add(-7*24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NodoSemana{}
	for rows.Next() {
		var n NodoSemana
		if err := rows.Scan(&n.Nodo, &n.Pasos, &n.Fallas, &n.Minutos); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// NodosDeApp is where an app's steps ran in the last 7 days, and what stands
// out when its nodes are compared (Ruta pendiente 201).
type NodosDeApp struct {
	Pasos int         `json:"pasos"`
	Nodos []NodoDeApp `json:"nodos"`
	Notas []NotaNodo  `json:"notas"`
}

// NodoDeApp is an app's steps on one node: how many, how many failed, and
// the minutes a test (or task) and a build take there on average (0: none).
type NodoDeApp struct {
	Nodo            string  `json:"nodo"`
	Arch            string  `json:"arch"`
	Pasos           int     `json:"pasos"`
	Fallas          int     `json:"fallas"`
	MinPrueba       float64 `json:"minPrueba"`
	MinConstruccion float64 `json:"minConstruccion"`
}

// NotaNodo is something that stands out, from the figures only:
//   - "falla": a step fails on one node and passes on others. Fallas of the
//     app's FallasApp were there, and Ejecuciones are those runs.
//   - "lento": a step takes Veces as long on Nodo as on Comparado.
//   - "sano": Pasos steps on Nodo, none failed.
type NotaNodo struct {
	Tipo        string  `json:"tipo"`
	Nodo        string  `json:"nodo"`
	Paso        string  `json:"paso,omitempty"`
	Fallas      int     `json:"fallas,omitempty"`
	FallasApp   int     `json:"fallasApp,omitempty"`
	Pasa        int     `json:"pasa,omitempty"`
	Veces       float64 `json:"veces,omitempty"`
	Comparado   string  `json:"comparado,omitempty"`
	Pasos       int     `json:"pasos,omitempty"`
	Ejecuciones []int64 `json:"ejecuciones,omitempty"`
}

// pasoEnNodo is one step of an app on one node: the unit the notes compare.
type pasoEnNodo struct {
	nodo, paso, kind string
	pasos, fallas    int
	minutos          float64 // on average, of those that finished
	corridas         []int64 // the runs where it failed, newest first
}

// NodosDeApp counts where an app's steps ran in the last 7 days.
func (s *Store) NodosDeApp(ctx context.Context, appID int64, now time.Time) (NodosDeApp, error) {
	out := NodosDeApp{Nodos: []NodoDeApp{}, Notas: []NotaNodo{}}
	rows, err := s.pool.Query(ctx, `SELECT l->>'nodo', coalesce(l->>'arch', ''), st.step_id, st.kind, count(*),
			count(*) FILTER (WHERE st.status = 'failed'),
			coalesce(avg(extract(epoch FROM st.finished_at - st.started_at)) FILTER (WHERE st.finished_at IS NOT NULL), 0) / 60,
			coalesce(array_agg(st.run_id ORDER BY st.run_id DESC) FILTER (WHERE st.status = 'failed'), '{}')
		FROM steps st JOIN runs r ON r.id = st.run_id
		CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(st.lugares) = 'array' THEN st.lugares ELSE '[]' END) l
		WHERE r.app_id = $1 AND st.started_at >= $2 AND coalesce(l->>'nodo', '') <> ''
		GROUP BY 1, 2, 3, 4`, appID, now.Add(-7*24*time.Hour))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var filas []pasoEnNodo
	nodos := map[string]*NodoDeApp{}
	type suma struct {
		min float64
		n   int
	}
	pruebas, builds := map[string]*suma{}, map[string]*suma{}
	for rows.Next() {
		var f pasoEnNodo
		var arch string
		if err := rows.Scan(&f.nodo, &arch, &f.paso, &f.kind, &f.pasos, &f.fallas, &f.minutos, &f.corridas); err != nil {
			return out, err
		}
		filas = append(filas, f)
		n := nodos[f.nodo]
		if n == nil {
			n = &NodoDeApp{Nodo: f.nodo, Arch: arch}
			nodos[f.nodo] = n
		}
		n.Pasos += f.pasos
		n.Fallas += f.fallas
		m := pruebas
		if f.kind == "build" {
			m = builds
		}
		if m[f.nodo] == nil {
			m[f.nodo] = &suma{}
		}
		m[f.nodo].min += f.minutos * float64(f.pasos)
		m[f.nodo].n += f.pasos
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, n := range nodos {
		if p := pruebas[n.Nodo]; p != nil && p.n > 0 {
			n.MinPrueba = p.min / float64(p.n)
		}
		if b := builds[n.Nodo]; b != nil && b.n > 0 {
			n.MinConstruccion = b.min / float64(b.n)
		}
		out.Nodos = append(out.Nodos, *n)
		out.Pasos += n.Pasos
	}
	sort.Slice(out.Nodos, func(i, j int) bool {
		if out.Nodos[i].Pasos != out.Nodos[j].Pasos {
			return out.Nodos[i].Pasos > out.Nodos[j].Pasos
		}
		return out.Nodos[i].Nodo < out.Nodos[j].Nodo
	})
	out.Notas = notasDeNodos(filas)
	return out, nil
}

// notasDeNodos says what stands out, comparing each step across the nodes it
// ran on: failures that stay on one node, steps much slower on one node, and
// a node where nothing failed. Four at most, failures first.
func notasDeNodos(filas []pasoEnNodo) []NotaNodo {
	notas := []NotaNodo{}
	fallasApp := 0
	porPaso := map[string][]pasoEnNodo{}
	porNodo := map[string][2]int{} // steps, failures
	for _, f := range filas {
		fallasApp += f.fallas
		porPaso[f.paso] = append(porPaso[f.paso], f)
		c := porNodo[f.nodo]
		porNodo[f.nodo] = [2]int{c[0] + f.pasos, c[1] + f.fallas}
	}
	pasos := make([]string, 0, len(porPaso))
	for p := range porPaso {
		pasos = append(pasos, p)
	}
	sort.Strings(pasos)
	var fallas, lentos []NotaNodo
	for _, p := range pasos {
		fs := porPaso[p]
		for _, f := range fs {
			if f.fallas < 2 {
				continue
			}
			// It fails here at least twice, and elsewhere it passes at least
			// as often as it fails, with a rate under half of this one's.
			pasa, fallaOtros, otros := 0, 0, 0
			for _, o := range fs {
				if o.nodo != f.nodo {
					pasa += o.pasos - o.fallas
					fallaOtros += o.fallas
					otros += o.pasos
				}
			}
			if otros == 0 || pasa < fallaOtros || float64(fallaOtros)/float64(otros) >= float64(f.fallas)/float64(f.pasos)/2 {
				continue
			}
			corridas := f.corridas
			if len(corridas) > 10 {
				corridas = corridas[:10]
			}
			fallas = append(fallas, NotaNodo{Tipo: "falla", Nodo: f.nodo, Paso: p, Fallas: f.fallas, FallasApp: fallasApp, Pasa: pasa, Ejecuciones: corridas})
		}
		// Much slower: at least 3 times the fastest node's average, each with
		// two steps or more, and a minute or more.
		var rapido *pasoEnNodo
		for i := range fs {
			if fs[i].pasos >= 2 && fs[i].minutos > 0 && (rapido == nil || fs[i].minutos < rapido.minutos) {
				rapido = &fs[i]
			}
		}
		if rapido == nil {
			continue
		}
		for _, f := range fs {
			if f.nodo != rapido.nodo && f.pasos >= 2 && f.minutos >= 1 && f.minutos >= 3*rapido.minutos {
				lentos = append(lentos, NotaNodo{Tipo: "lento", Nodo: f.nodo, Paso: p, Veces: math.Round(f.minutos/rapido.minutos*10) / 10, Comparado: rapido.nodo})
			}
		}
	}
	sort.SliceStable(fallas, func(i, j int) bool { return fallas[i].Fallas > fallas[j].Fallas })
	sort.SliceStable(lentos, func(i, j int) bool { return lentos[i].Veces > lentos[j].Veces })
	notas = append(append(notas, fallas...), lentos...)
	// The node with the most steps and none failed, when it had ten or more.
	sano := ""
	for n, c := range porNodo {
		if c[1] == 0 && c[0] >= 10 && (sano == "" || c[0] > porNodo[sano][0] || (c[0] == porNodo[sano][0] && n < sano)) {
			sano = n
		}
	}
	if sano != "" && fallasApp > 0 {
		notas = append(notas, NotaNodo{Tipo: "sano", Nodo: sano, Pasos: porNodo[sano][0]})
	}
	if len(notas) > 4 {
		notas = notas[:4]
	}
	return notas
}
