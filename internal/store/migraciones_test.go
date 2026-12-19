package store

import (
	"context"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// The numbered migrations are closed: how many there are and the last one.
// They are applied by name in every database, so they are never renamed.
const (
	numeradas      = 119
	ultimaNumerada = "0117_cola_integra_sola.sql"
)

var (
	conNumero = regexp.MustCompile(`^[0-9]{4}_`)
	conFecha  = regexp.MustCompile(`^(20[0-9]{6}T[0-9]{4})_[a-z0-9_]+\.sql$`)
)

// malNombradas says what is wrong with the names of a list of migrations.
func malNombradas(names []string) []string {
	var mal []string
	n := 0
	for _, name := range names {
		if conNumero.MatchString(name) {
			n++
			if name > ultimaNumerada {
				mal = append(mal, name+": new migrations start with their date and time (UTC), not a number: "+time.Now().UTC().Format("20060102T1504")+name[4:])
			}
			continue
		}
		m := conFecha.FindStringSubmatch(name)
		if m == nil {
			mal = append(mal, name+": not a migration's name, like 20261219T0315_servers.sql (lower case letters, digits and _)")
			continue
		}
		if _, err := time.Parse("20060102T1504", m[1]); err != nil {
			mal = append(mal, name+": "+m[1]+" is not a date and time")
		}
	}
	if n != numeradas && len(mal) == 0 {
		mal = append(mal, "the numbered migrations are closed: none is added, renamed or removed")
	}
	return mal
}

func nombresDeMigraciones(t *testing.T) []string {
	t.Helper()
	files, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	return names
}

// A new migration is named by its date and time: two branches that took the
// next number had to rename one of them (encargo 182).
func TestMigracionesConFecha(t *testing.T) {
	names := nombresDeMigraciones(t)
	for _, m := range malNombradas(names) {
		t.Error(m)
	}
	for _, name := range []string{"0118_x.sql", "0113_x.sql", "20261340T0315_x.sql", "20261219_x.sql", "20261219T0315_Con-Guion.sql", "x.sql"} {
		if len(malNombradas(append(slices.Clone(names), name))) == 0 {
			t.Errorf("%s is taken as a good name", name)
		}
	}
	if mal := malNombradas(append(slices.Clone(names), "20261219T0315_servidores.sql", "20261219T0315_otra.sql")); len(mal) > 0 {
		t.Errorf("two of the same minute: %v", mal)
	}
}

// conEstas is the platform's migrations plus some more.
func conEstas(t *testing.T, more map[string]string) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	for _, name := range nombresDeMigraciones(t) {
		b, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		out["migrations/"+name] = &fstest.MapFile{Data: b}
	}
	for name, sql := range more {
		out["migrations/"+name] = &fstest.MapFile{Data: []byte(sql)}
	}
	return out
}

// aplicadas are the migrations of 2099 in the order they were applied, and
// whether a numbered one came after any of them.
func aplicadas(t *testing.T, s *Store) string {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `SELECT name FROM schema_migrations ORDER BY applied_at, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		name = strings.TrimPrefix(name, "migrations/")
		if strings.HasPrefix(name, "2099") {
			out = append(out, name)
		} else if len(out) > 0 {
			t.Errorf("%s was applied after %s", name, out[len(out)-1])
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, " ")
}

// Two branches add a migration each and merge one after the other, the
// older date last: both run, in a database that has all of today's and in
// an empty one, where the numbered go first and then each by its date.
func TestMigracionesDeDosRamas(t *testing.T) {
	ctx := context.Background()
	const antes, despues = "20990101T0100_una.sql", "20990102T0100_otra.sql"
	una, otra := `CREATE TABLE prueba_una (id INT)`, `CREATE TABLE prueba_otra (id INT)`

	s := open(t) // every migration of today, applied
	for _, more := range []map[string]string{{despues: otra}, {despues: otra, antes: una}, {despues: otra, antes: una}} {
		if err := s.migrar(ctx, conEstas(t, more)); err != nil {
			t.Fatal(err)
		}
	}
	if got := aplicadas(t, s); got != despues+" "+antes {
		t.Errorf("in a database already in use: %s", got)
	}

	vacia := open(t)
	if _, err := vacia.pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if err := vacia.migrar(ctx, conEstas(t, map[string]string{despues: otra, antes: una})); err != nil {
		t.Fatal(err)
	}
	if got := aplicadas(t, vacia); got != antes+" "+despues {
		t.Errorf("in an empty database: %s", got)
	}
	for _, st := range []*Store{s, vacia} {
		if _, err := st.pool.Exec(ctx, `SELECT FROM prueba_una, prueba_otra`); err != nil {
			t.Error(err)
		}
	}
}
