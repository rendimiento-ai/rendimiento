package store

import (
	"context"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/medida"
)

// medidasPorPaso is how many measures of a step on one architecture are
// kept: weeks of them, to look at before deciding anything with them.
const medidasPorPaso = 200

// GuardarMedida keeps what one execution of a step used, and drops the
// oldest of that step past medidasPorPaso. A run that is gone keeps none.
func (s *Store) GuardarMedida(ctx context.Context, m medida.Medida) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO medidas_de_pasos (app_id, run_id, step_id, arch, nodo, tipo_nodo, nodo_cpu, nodo_memoria,
			cpu_tipica, cpu_alta, memoria, espera_cpu, tope_cpu, tope_memoria, pidio_cpu, pidio_memoria, limite_cpu, limite_memoria, acabo, dura_ms, cuando)
		SELECT app_id, id, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20 FROM runs WHERE id = $1`,
		m.RunID, m.Paso, m.Arch, m.Nodo, m.Tipo, m.NodoCPU, m.NodoMemoria,
		m.CPUTipica, m.CPUAlta, m.Memoria, m.EsperaCPU, m.TopeCPU, m.TopeMemoria, m.PidioCPU, m.PidioMemoria, m.LimiteCPU, m.LimiteMemoria, m.Acabo, m.Dura.Milliseconds(), m.Cuando)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM medidas_de_pasos WHERE id IN (
		SELECT id FROM medidas_de_pasos WHERE app_id = (SELECT app_id FROM runs WHERE id = $1) AND step_id = $2 AND arch = $3
		ORDER BY cuando DESC, id DESC OFFSET $4)`, m.RunID, m.Paso, m.Arch, medidasPorPaso)
	return err
}

// MedidasDeApp are the measures of an app's steps since `since`, oldest
// first.
func (s *Store) MedidasDeApp(ctx context.Context, appID int64, since time.Time) ([]medida.Medida, error) {
	rows, err := s.pool.Query(ctx, `SELECT COALESCE(run_id, 0), step_id, arch, nodo, tipo_nodo, nodo_cpu, nodo_memoria,
			cpu_tipica, cpu_alta, memoria, espera_cpu, tope_cpu, tope_memoria, pidio_cpu, pidio_memoria, limite_cpu, limite_memoria, acabo, dura_ms, cuando
		FROM medidas_de_pasos WHERE app_id = $1 AND cuando >= $2 ORDER BY cuando, id`, appID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []medida.Medida
	for rows.Next() {
		var m medida.Medida
		var ms int64
		if err := rows.Scan(&m.RunID, &m.Paso, &m.Arch, &m.Nodo, &m.Tipo, &m.NodoCPU, &m.NodoMemoria,
			&m.CPUTipica, &m.CPUAlta, &m.Memoria, &m.EsperaCPU, &m.TopeCPU, &m.TopeMemoria, &m.PidioCPU, &m.PidioMemoria, &m.LimiteCPU, &m.LimiteMemoria, &m.Acabo, &ms, &m.Cuando); err != nil {
			return nil, err
		}
		m.Dura = time.Duration(ms) * time.Millisecond
		out = append(out, m)
	}
	return out, rows.Err()
}
