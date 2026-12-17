package store

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/osv/osvtest"
)

// The mirror of OSV at home (encargo 169): a dump uploaded in pieces is
// read back whole, loaded in one go, answered by package, and its pieces
// are dropped; a second upload waits while one is being read, an upload
// with pieces missing is refused, and a failed one keeps the dump in use.
func TestEspejoOSV(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	zip := osvtest.Zip(t, map[string]string{
		"GHSA-1.json": `{"id": "GHSA-1", "modified": "2026-12-01T00:00:00Z", "summary": "bad",
			"affected": [{"package": {"name": "Lodash", "ecosystem": "npm"}, "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "4.17.21"}]}]}]}`,
	})
	mitad := len(zip) / 2
	if err := s.GuardarParteOSV(ctx, "npm", 0, zip[:mitad]); err != nil {
		t.Fatal(err)
	}
	if err := s.PedirCargaOSV(ctx, "npm", "ana", 2); !errors.Is(err, ErrPartesOSV) {
		t.Fatalf("a piece missing: %v", err)
	}
	if err := s.GuardarParteOSV(ctx, "npm", 1, zip[mitad:]); err != nil {
		t.Fatal(err)
	}
	if err := s.PedirCargaOSV(ctx, "npm", "ana", 2); err != nil {
		t.Fatal(err)
	}
	if err := s.GuardarParteOSV(ctx, "npm", 0, zip); !errors.Is(err, ErrCargaOSVEnCurso) {
		t.Fatalf("an upload while one waits: %v", err)
	}
	eco, por, ok, err := s.TomarCargaOSV(ctx)
	if err != nil || !ok || eco != "npm" || por != "ana" {
		t.Fatalf("take: %q %q %v %v", eco, por, ok, err)
	}
	if _, _, ok, _ := s.TomarCargaOSV(ctx); ok {
		t.Fatal("taken twice")
	}
	leido, _ := io.ReadAll(s.PartesOSV(ctx, "npm"))
	if !bytes.Equal(leido, zip) {
		t.Fatalf("the pieces read back: %d bytes of %d", len(leido), len(zip))
	}
	v, err := s.CargarVolcadoOSV(ctx, "npm", por, func(fila func(osv.Fila) error) (time.Time, int, error) {
		return osv.LeerVolcado(s.PartesOSV(ctx, "npm"), "npm", fila)
	})
	if err != nil || v.Avisos != 1 || v.Fecha.Format(time.DateOnly) != "2026-12-01" {
		t.Fatalf("load: %+v %v", v, err)
	}
	regs, err := s.RegistrosOSV(ctx, "npm", []string{"lodash", "express"})
	if err != nil || len(regs["lodash"]) != 1 || regs["lodash"][0].ID != "GHSA-1" || len(regs["express"]) != 0 {
		t.Fatalf("by package: %+v %v", regs, err)
	}
	if fs, err := s.RegistroOSV(ctx, "GHSA-1"); err != nil || len(fs) != 1 || fs[0].Ecosistema != "npm" {
		t.Fatalf("by id: %+v %v", fs, err)
	}
	var partes int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM osv_partes`).Scan(&partes); err != nil || partes != 0 {
		t.Fatalf("pieces left: %d %v", partes, err)
	}
	// A second upload that is not a dump fails, and the first stays in use.
	if err := s.GuardarParteOSV(ctx, "npm", 0, []byte("not a zip")); err != nil {
		t.Fatal(err)
	}
	if err := s.PedirCargaOSV(ctx, "npm", "ana", 1); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := s.TomarCargaOSV(ctx); !ok {
		t.Fatal("not taken")
	}
	if _, err := s.CargarVolcadoOSV(ctx, "npm", "ana", func(fila func(osv.Fila) error) (time.Time, int, error) {
		return osv.LeerVolcado(s.PartesOSV(ctx, "npm"), "npm", fila)
	}); err == nil {
		t.Fatal("not a zip: loaded")
	} else if err := s.FalloCargaOSV(ctx, "npm", err.Error()); err != nil {
		t.Fatal(err)
	}
	vs, err := s.VolcadosOSV(ctx)
	if err != nil || len(vs) != 1 || vs[0].Estado != osv.VolcadoFallo || vs[0].Avisos != 1 || vs[0].Error == "" {
		t.Fatalf("after a failed upload: %+v %v", vs, err)
	}
	if regs, _ := s.RegistrosOSV(ctx, "npm", []string{"lodash"}); len(regs["lodash"]) != 1 {
		t.Fatal("the dump in use was lost")
	}
	if err := s.BorrarVolcadoOSV(ctx, "npm"); err != nil {
		t.Fatal(err)
	}
	if vs, _ := s.VolcadosOSV(ctx); len(vs) != 0 {
		t.Fatalf("after removing: %+v", vs)
	}
	if regs, _ := s.RegistrosOSV(ctx, "npm", []string{"lodash"}); len(regs) != 0 {
		t.Fatalf("advisories left: %+v", regs)
	}
}
