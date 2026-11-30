// Package pgprueba gives each test a Postgres database of its own, a copy
// of one migrated once for the whole package (CREATE DATABASE … TEMPLATE).
// Only tests import it.
//
// Dropping the schema and running every migration again for each test
// made internal/store six to eight minutes long in CI (runs 1697, 1706 and
// 1737), and internal/api, with 60 tests on the database, went from 5 to
// 12 minutes in a week (run 1786). A copy of the migrated template takes
// one statement, however many migrations there are.
package pgprueba

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrar applies every migration to the database dsn names.
type Migrar func(ctx context.Context, dsn string) error

// Base returns the DSN of a new database for this test: a copy of
// <db>_plantilla (the name of TEST_DATABASE_URL's database with a suffix),
// which the first test of the package makes with migrar, applied twice
// since migrating must be idempotent. The copy is dropped when the test
// ends; close what connects to it in a cleanup registered after Base (they
// run last first). Without TEST_DATABASE_URL the test is skipped.
//
// Packages that use it must not run at the same time on one server: each
// makes the template again. hack/ci-test.sh runs them one after another
// (-p 1), or each with its own Postgres.
func Base(t testing.TB, migrar Migrar) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	plantilla.once.Do(func() {
		plantilla.admin, plantilla.base, plantilla.err = hacerPlantilla(ctx, dsn, migrar)
	})
	if plantilla.err != nil {
		t.Fatal(plantilla.err)
	}
	admin, base := plantilla.admin, plantilla.base
	name := fmt.Sprintf("%s_prueba_%d", base, copias.Add(1))
	// One copy at a time: a template cannot be copied while another
	// session uses it, and the copies never connect to it, but nothing is
	// gained by racing.
	plantilla.mu.Lock()
	defer plantilla.mu.Unlock()
	if err := exec(ctx, admin, `DROP DATABASE IF EXISTS `+quoteIdent(name)+` WITH (FORCE)`); err != nil {
		t.Fatal(err)
	}
	if err := copiar(ctx, admin, name, base+"_plantilla"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec(context.Background(), admin, `DROP DATABASE IF EXISTS `+quoteIdent(name)+` WITH (FORCE)`)
	})
	copia, err := conBase(dsn, name)
	if err != nil {
		t.Fatal(err)
	}
	return copia
}

// copias numbers the tests' databases.
var copias atomic.Int64

// plantilla is the package's migrated database, made by the first test.
var plantilla struct {
	once  sync.Once
	mu    sync.Mutex
	admin *pgxpool.Pool // on TEST_DATABASE_URL's database, to create and drop the copies
	base  string
	err   error
}

func hacerPlantilla(ctx context.Context, dsn string, migrar Migrar) (*pgxpool.Pool, string, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, "", err
	}
	base := cfg.ConnConfig.Database
	cfg.MaxConns = 2
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, "", err
	}
	fail := func(err error) (*pgxpool.Pool, string, error) {
		admin.Close()
		return nil, "", err
	}
	name := base + "_plantilla"
	// A template left by an earlier run is closed to connections; open it
	// again so it can be dropped (it may not exist: that is no error).
	_ = exec(ctx, admin, `ALTER DATABASE `+quoteIdent(name)+` WITH ALLOW_CONNECTIONS true`)
	if err := exec(ctx, admin, `DROP DATABASE IF EXISTS `+quoteIdent(name)+` WITH (FORCE)`); err != nil {
		return fail(err)
	}
	if err := exec(ctx, admin, `CREATE DATABASE `+quoteIdent(name)); err != nil {
		return fail(err)
	}
	target, err := conBase(dsn, name)
	if err != nil {
		return fail(err)
	}
	// migrar closes its connections when it returns: a template cannot be
	// copied while anyone is connected to it.
	if err := migrar(ctx, target); err != nil {
		return fail(fmt.Errorf("migrate %s: %w", name, err))
	}
	if err := migrar(ctx, target); err != nil {
		return fail(fmt.Errorf("migrate must be idempotent: %w", err))
	}
	// Closed to connections from now on: autovacuum, or a migration's
	// connection the server has not finished closing on a busy node, kept
	// a session on it, and CREATE DATABASE … TEMPLATE gave up after 5 s
	// ("being accessed by other users"; runs 2135, 2142 and 2174). The
	// copies are made without connecting to it.
	if err := exec(ctx, admin, `ALTER DATABASE `+quoteIdent(name)+` WITH ALLOW_CONNECTIONS false`); err != nil {
		return fail(err)
	}
	return admin, base, nil
}

// esperaSQL bounds each statement on the admin connection: a statement
// waiting on a lock fails the test that asked, with its reason, instead of
// running out the whole package's time (run 2142 hung there until go test's
// 10 minutes).
const esperaSQL = 2 * time.Minute

func exec(ctx context.Context, admin *pgxpool.Pool, sql string) error {
	ctx, cancel := context.WithTimeout(ctx, esperaSQL)
	defer cancel()
	_, err := admin.Exec(ctx, sql)
	return err
}

// copiar makes the database name from the template, again a few times
// while another session still holds the template: with the template
// closed to connections that should not happen, but a session that was
// there before it closed may take a moment to leave.
func copiar(ctx context.Context, admin *pgxpool.Pool, name, template string) error {
	var err error
	for intento := 0; intento < 5; intento++ {
		err = exec(ctx, admin, `CREATE DATABASE `+quoteIdent(name)+` TEMPLATE `+quoteIdent(template))
		if !enUso(err) {
			return err
		}
		time.Sleep(time.Duration(intento+1) * time.Second)
	}
	return fmt.Errorf("copy %s: %w", template, err)
}

// enUso says the template had another session on it (SQLSTATE 55006).
func enUso(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "55006"
}

// conBase is dsn with another database of the same server.
func conBase(dsn, name string) (string, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", err
		}
		u.Path, u.RawPath = "/"+name, ""
		return u.String(), nil
	}
	// Keyword/value: the last dbname wins.
	return dsn + " dbname='" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(name) + "'", nil
}

// quoteIdent quotes a database name for SQL.
func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
