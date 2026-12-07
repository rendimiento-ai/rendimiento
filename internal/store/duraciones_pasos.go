package store

import (
	"context"
	"math"
	"slices"
	"time"
)

// pasosHistoria is how many of an app's last runs the Runner learns its
// steps' durations from.
const pasosHistoria = 50

// pasosAlfa is the weight of the newest duration in a step's moving
// average: the last few runs count most, without one slow run taking over.
const pasosAlfa = 0.3

// DuracionesDePasos is how long each step of an app is expected to take:
// the exponential moving average of the times it succeeded in the app's
// last runs (oldest first, so the newest counts most), and the median of
// all of those times, for a step with none. The time is from the step's
// start (when it got its slot) to its end, so a wait for room in the
// taquilla counts too. An app without history gives an empty map and 0.
func (s *Store) DuracionesDePasos(ctx context.Context, app string) (map[string]time.Duration, time.Duration, error) {
	rows, err := s.pool.Query(ctx, `SELECT st.step_id, EXTRACT(EPOCH FROM st.finished_at - st.started_at)::float8
		FROM (SELECT r.id FROM runs r JOIN apps a ON a.id = r.app_id
			WHERE a.name = $1 ORDER BY r.id DESC LIMIT $2) r
		JOIN steps st ON st.run_id = r.id
		WHERE st.status = 'succeeded' AND st.started_at IS NOT NULL AND st.finished_at > st.started_at
		ORDER BY r.id, st.step_id`, app, pasosHistoria)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	prom := map[string]float64{}
	var todas []float64
	for rows.Next() {
		var id string
		var seg float64
		if err := rows.Scan(&id, &seg); err != nil {
			return nil, 0, err
		}
		todas = append(todas, seg)
		if p, ok := prom[id]; ok {
			prom[id] = pasosAlfa*seg + (1-pasosAlfa)*p
		} else {
			prom[id] = seg
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	out := make(map[string]time.Duration, len(prom))
	for id, seg := range prom {
		out[id] = segundos(seg)
	}
	var mediana time.Duration
	if n := len(todas); n > 0 {
		slices.Sort(todas)
		if n%2 == 1 {
			mediana = segundos(todas[n/2])
		} else {
			mediana = segundos((todas[n/2-1] + todas[n/2]) / 2)
		}
	}
	return out, mediana, nil
}

// segundos is s seconds, to the millisecond.
func segundos(s float64) time.Duration {
	return time.Duration(math.Round(s*1000)) * time.Millisecond
}
