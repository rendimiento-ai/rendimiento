package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

// What an agent working on an encargo tells as it goes (its «avances»), so
// the queue shows what every agent works on, the platform's and those
// outside it alike, and when nothing was heard from one for a while.

// AvanceMax is the longest an avance may be.
const AvanceMax = 1000

// SinNoticiasTras is how long an encargo taken may go without news (an
// avance, a wait on a run, a run of its branch) before the queue marks it;
// after SinNoticiasParaUsted it shows on the person's front page too.
const (
	SinNoticiasTras      = 30 * time.Minute
	SinNoticiasParaUsted = 60 * time.Minute
)

// AvanceEncargo notes what the agent that has the encargo did and does
// next, and the branch it works on (if any). Only the agent that has it.
func (s *Store) AvanceEncargo(ctx context.Context, id, keyID int64, who, note, rama string) (Encargo, error) {
	return s.changeCause(ctx, id, who, "avance", strings.TrimSpace(note), strings.TrimSpace(rama),
		`UPDATE encargos SET updated_at = now() WHERE id = $1 AND key_id = $2 AND status IN ('taken', 'waiting')`, id, keyID)
}

// Avances are the log's avances by who since it last took the encargo.
func (e Encargo) Avances(who string) []EncargoLog {
	var out []EncargoLog
	for _, l := range e.Log {
		switch {
		case l.What == "taken" && l.Who == who:
			out = nil // a new turn of the same agent starts again
		case l.What == "avance" && l.Who == who:
			out = append(out, l)
		}
	}
	return out
}

// RamaDeTrabajo is the branch the encargo is worked on: the last one its
// agent said, or the one the encargo gives.
func (e Encargo) RamaDeTrabajo() string {
	for i := len(e.Log) - 1; i >= 0; i-- {
		if l := e.Log[i]; l.What == "avance" && l.Rama != "" {
			return l.Rama
		}
	}
	return RamaDeEncargo(e)
}

// EncargoTrabajo is an encargo an agent works on, as the queue shows it:
// its last avance, its branch's last run and when there was news last.
type EncargoTrabajo struct {
	Encargo
	Avances      int         `json:"avances"`
	UltimoAvance *EncargoLog `json:"ultimoAvance,omitempty"`
	Rama         string      `json:"rama"`
	Ejecucion    *RunBrief   `json:"ejecucion,omitempty"`
	// UltimaNoticia: the last thing heard (an avance, a wait, taking it, a
	// run of its branch starting or ending); SinNoticias past SinNoticiasTras.
	UltimaNoticia time.Time `json:"ultimaNoticia"`
	SinNoticias   bool      `json:"sinNoticias"`
}

// RunBrief is a run in one line.
type RunBrief struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

// TrabajoDe makes an encargo's EncargoTrabajo: e with its log (Encargo).
func (s *Store) TrabajoDe(ctx context.Context, e Encargo, now time.Time) (EncargoTrabajo, error) {
	t := EncargoTrabajo{Encargo: e, Rama: e.RamaDeTrabajo(), UltimaNoticia: e.UpdatedAt}
	av := e.Avances(e.KeyName)
	t.Avances = len(av)
	if len(av) > 0 {
		t.UltimoAvance = &av[len(av)-1]
	}
	for _, l := range e.Log {
		if l.At.After(t.UltimaNoticia) {
			t.UltimaNoticia = l.At
		}
	}
	if e.App != "" && t.Rama != "" {
		app, err := s.GetApp(ctx, e.App)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return t, err
		}
		if err == nil {
			r, err := s.LastRunOf(ctx, app.ID, t.Rama)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return t, err
			}
			if err == nil && r != nil && r.CreatedAt.After(takenAt(e)) {
				t.Ejecucion = &RunBrief{ID: r.ID, Status: r.Status}
				for _, at := range []*time.Time{&r.CreatedAt, r.StartedAt, r.FinishedAt} {
					if at != nil && at.After(t.UltimaNoticia) {
						t.UltimaNoticia = *at
					}
				}
				if r.Status == RunQueued || r.Status == RunRunning {
					t.UltimaNoticia = now // a run going on is news
				}
			}
		}
	}
	t.SinNoticias = now.Sub(t.UltimaNoticia) > SinNoticiasTras
	return t, nil
}

// takenAt is when the agent that has it took it last.
func takenAt(e Encargo) time.Time {
	var at time.Time
	for _, l := range e.Log {
		if l.What == "taken" {
			at = l.At
		}
	}
	return at
}

// TrabajoDeFuera are the encargos agents other than skip (the platform's
// coding agent, shown apart) have taken and work on now, with their news.
func (s *Store) TrabajoDeFuera(ctx context.Context, orgID int64, skip string, now time.Time) ([]EncargoTrabajo, error) {
	open, err := s.ListEncargos(ctx, orgID, true, 200)
	if err != nil {
		return nil, err
	}
	out := []EncargoTrabajo{}
	for _, e := range open {
		if (e.Status != EncargoTaken && e.Status != EncargoWaiting) || e.KeyName == skip {
			continue
		}
		full, err := s.Encargo(ctx, e.ID)
		if err != nil {
			return nil, err
		}
		t, err := s.TrabajoDe(ctx, full, now)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// SoltarPorPersona is a person letting go of an encargo an agent took
// (one with no news, say), pending again for any agent; note says why.
func (s *Store) SoltarPorPersona(ctx context.Context, id int64, who, note string) (Encargo, error) {
	return s.change(ctx, id, who, "released", note,
		`UPDATE encargos SET status = 'pending', key_id = NULL, cargo_id = NULL, waiting_run = NULL, doing = '', stop_asked = false, updated_at = now()
		 WHERE id = $1 AND status IN ('taken', 'waiting')`, id)
}
