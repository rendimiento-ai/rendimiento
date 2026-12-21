package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
)

const migracionCategorias = "migrations/20261220T1824_categorias.sql"

// The migration that added categories sorted the entries already there
// with the same tag → category pairs an entry written later takes its
// category from (Ruta 277): the two lists stay alike.
func TestEtiquetasDeLaMigracion(t *testing.T) {
	b, err := migrations.ReadFile(migracionCategorias)
	if err != nil {
		t.Fatal(err)
	}
	enSQL := map[string]string{}
	for _, m := range regexp.MustCompile(`\('([^']+)', '([a-z]+)'\)`).FindAllStringSubmatch(string(b), -1) {
		enSQL[m[1]] = m[2]
	}
	if len(enSQL) != len(etiquetasCategoria) {
		t.Errorf("the migration has %d tags, etiquetasCategoria %d", len(enSQL), len(etiquetasCategoria))
	}
	for tag, c := range etiquetasCategoria {
		if enSQL[tag] != c {
			t.Errorf("tag %q: %q in the migration, %q in etiquetasCategoria", tag, enSQL[tag], c)
		}
		if !CategoriaValida(c) || c == "" {
			t.Errorf("tag %q points to %q, not a category", tag, c)
		}
	}
	if CategoriaValida("producto") || !CategoriaValida("") || !CategoriaValida(CategoriaLibro) {
		t.Error("CategoriaValida")
	}
	if got := CategoriaDeEtiquetas([]string{"rendimiento-ai", "CI", "disco"}); got != CategoriaIntegracion {
		t.Errorf("the first tag that names one decides: got %q", got)
	}
}

// An entry keeps its category through edits (and its history keeps the
// one before); one written without one takes it from its tags; the old
// entries are sorted by the migration's first tag that names one.
func TestRutaCategorias(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	e, err := s.AddRuta(ctx, RutaEntry{Kind: KindPendiente, Title: "Pantalla", Tags: []string{"cotija"}, Author: "p0dxD"})
	if err != nil {
		t.Fatal(err)
	}
	if e.Categoria != CategoriaInterfaz {
		t.Errorf("from its tags: %q, want interfaz", e.Categoria)
	}
	e.Categoria = CategoriaLibro
	if e, err = s.UpdateRuta(ctx, e, "p0dxD"); err != nil || e.Categoria != CategoriaLibro {
		t.Fatalf("updated %q %v", e.Categoria, err)
	}
	var antes string
	if err := s.pool.QueryRow(ctx, `SELECT categoria FROM ruta_history WHERE entry_id = $1`, e.ID).Scan(&antes); err != nil || antes != CategoriaInterfaz {
		t.Errorf("history kept %q %v, want interfaz", antes, err)
	}
	sin, err := s.AddRuta(ctx, RutaEntry{Kind: KindNota, Title: "Nada", Tags: []string{"stockpulse"}, Author: "p0dxD"})
	if err != nil || sin.Categoria != "" {
		t.Fatalf("no tag that names one: %q %v", sin.Categoria, err)
	}

	// Entries from before the column: the migration's sorting, run again.
	var vieja, otra int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO ruta_entries (kind, title, tags, author, by_agent) VALUES ('nota', 'vieja', '{goconcalma,K3s,seguridad}', 'x', false) RETURNING id`).Scan(&vieja); err != nil {
		t.Fatal(err)
	}
	if err := s.pool.QueryRow(ctx, `INSERT INTO ruta_entries (kind, title, tags, author, by_agent) VALUES ('nota', 'otra', '{goconcalma}', 'x', false) RETURNING id`).Scan(&otra); err != nil {
		t.Fatal(err)
	}
	b, err := migrations.ReadFile(migracionCategorias)
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	sql = sql[strings.Index(sql, "WITH etiqueta"):]
	sql = sql[:strings.Index(sql, ";")]
	if _, err := s.pool.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]string{vieja: CategoriaInfraestructura, otra: "", e.ID: CategoriaLibro} {
		if got, _ := s.Ruta(ctx, id); got.Categoria != want {
			t.Errorf("entry %d: %q, want %q", id, got.Categoria, want)
		}
	}
}

// The estimator's category fills an encargo's only when it has none; a
// person changes it, and that is logged; an unknown one is refused.
func TestEncargoCategoria(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, err := s.CreateEncargo(ctx, Encargo{Title: "un secreto", CreatedBy: "p0dxD"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateEncargo(ctx, Encargo{Title: "el libro", CreatedBy: "p0dxD", Categoria: CategoriaLibro})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []Encargo{a, b} {
		if err := s.SaveEstimate(ctx, e.ID, 2, 1, "", RoutePlatform, CategoriaSeguridad); err != nil {
			t.Fatal(err)
		}
	}
	if a, _ = s.Encargo(ctx, a.ID); a.Categoria != CategoriaSeguridad {
		t.Errorf("estimated without one: %q, want seguridad", a.Categoria)
	}
	if b, _ = s.Encargo(ctx, b.ID); b.Categoria != CategoriaLibro {
		t.Errorf("the one it was created with: %q, want libro", b.Categoria)
	}
	if a, err = s.SetEncargoCategoria(ctx, a.ID, "p0dxD", CategoriaInterfaz); err != nil || a.Categoria != CategoriaInterfaz {
		t.Fatalf("a person's: %q %v", a.Categoria, err)
	}
	if l := a.Log[len(a.Log)-1]; l.What != "categoria" || l.Note != CategoriaInterfaz || l.Who != "p0dxD" {
		t.Errorf("logged %+v", l)
	}
	if _, err := s.SetEncargoCategoria(ctx, a.ID, "p0dxD", "producto"); !errors.Is(err, ErrCategoria) {
		t.Errorf("unknown: %v", err)
	}
	list, err := s.ListEncargos(ctx, DefaultOrg, true, 10)
	if err != nil || len(list) != 2 || list[0].Categoria == "" {
		t.Errorf("listed %+v %v", list, err)
	}
}
