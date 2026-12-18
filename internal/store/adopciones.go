package store

import (
	"context"
	"time"
)

// Adopcion is a pull request that adds to an app's rendimiento.yaml an
// object that ran where it deploys and no file described (encargo 162).
// It is kept until the object is rendimiento's.
type Adopcion struct {
	ID       int64     `json:"id"`
	AppID    int64     `json:"appId"`
	Ambiente string    `json:"ambiente"`
	Tipo     string    `json:"tipo"`
	Nombre   string    `json:"nombre"`
	Entrada  string    `json:"entrada"`
	Numero   int       `json:"numero"`
	URL      string    `json:"url"`
	Por      string    `json:"por"`
	Creada   time.Time `json:"creada"`
}

// GuardarAdopcion keeps an adoption's pull request; a second one for the
// same object replaces the first.
func (s *Store) GuardarAdopcion(ctx context.Context, a *Adopcion) error {
	return s.pool.QueryRow(ctx, `INSERT INTO gitops_adopciones (app_id, ambiente, tipo, nombre, entrada, solicitud_numero, solicitud_url, por)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (app_id, ambiente, tipo, nombre) DO UPDATE SET entrada = $5, solicitud_numero = $6, solicitud_url = $7, por = $8, creada = now()
		RETURNING id, creada`,
		a.AppID, a.Ambiente, a.Tipo, a.Nombre, a.Entrada, a.Numero, a.URL, a.Por).Scan(&a.ID, &a.Creada)
}

// Adopciones are the app's adoptions still open, oldest first.
func (s *Store) Adopciones(ctx context.Context, appID int64) ([]Adopcion, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, app_id, ambiente, tipo, nombre, entrada, solicitud_numero, solicitud_url, por, creada
		FROM gitops_adopciones WHERE app_id = $1 ORDER BY creada, id`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Adopcion
	for rows.Next() {
		var a Adopcion
		if err := rows.Scan(&a.ID, &a.AppID, &a.Ambiente, &a.Tipo, &a.Nombre, &a.Entrada, &a.Numero, &a.URL, &a.Por, &a.Creada); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// TerminarAdopcion forgets an adoption: the object is rendimiento's now,
// or it is gone.
func (s *Store) TerminarAdopcion(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM gitops_adopciones WHERE id = $1`, id)
	return err
}
