package store

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/firma"
	"github.com/rendimiento-ai/rendimiento/internal/importar"
)

// paqueteImportar is a signed package with no image: its version and a
// manifest.
func paqueteImportar(t *testing.T, privada, version string) []byte {
	t.Helper()
	var b bytes.Buffer
	err := importar.Escribir(&b, privada, []importar.Fuente{
		importar.DeBytes(importar.VersionDoc, []byte(`{"version": "`+version+`", "sha": "c9", "fecha": "2026-12-18T00:00:00Z"}`)),
		importar.DeBytes("deploy/base/rendimiento.yaml", []byte("kind: Deployment\n")),
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Updating without internet (encargo 122): a package uploaded in pieces is
// read back whole and imported by the control service; one signed with
// another key fails and says why; a second upload waits while one is being
// read; a package in the folder is recorded once.
func TestImportarVersion(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	privada, publica, err := firma.Nueva()
	if err != nil {
		t.Fatal(err)
	}
	otra, _, err := firma.Nueva()
	if err != nil {
		t.Fatal(err)
	}
	im := &importar.Importador{Store: s, Publica: publica, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	// A package signed with another key.
	mala := paqueteImportar(t, otra, "0.3.0")
	if err := s.GuardarParteImportacion(ctx, 0, mala); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PedirImportacion(ctx, "ana", 1); err != nil {
		t.Fatal(err)
	}
	im.ImportarPendientes(ctx)
	imps, err := s.Importaciones(ctx)
	if err != nil || len(imps) != 1 || imps[0].Estado != importar.Fallo || imps[0].Error == "" {
		t.Fatalf("bad signature: %+v %v", imps, err)
	}
	if vs, _ := s.VersionesImportadas(ctx); len(vs) != 0 {
		t.Fatalf("a refused package is offered: %+v", vs)
	}

	// The right one, in two pieces.
	bien := paqueteImportar(t, privada, "0.3.0")
	mitad := len(bien) / 2
	if err := s.GuardarParteImportacion(ctx, 0, bien[:mitad]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PedirImportacion(ctx, "ana", 2); !errors.Is(err, ErrPartesImportar) {
		t.Fatalf("a piece missing: %v", err)
	}
	if err := s.GuardarParteImportacion(ctx, 1, bien[mitad:]); err != nil {
		t.Fatal(err)
	}
	id, err := s.PedirImportacion(ctx, "ana", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.GuardarParteImportacion(ctx, 0, bien); !errors.Is(err, ErrImportacionEnCurso) {
		t.Fatalf("an upload while one waits: %v", err)
	}
	leido, _ := io.ReadAll(s.PartesImportacion(ctx))
	if !bytes.Equal(leido, bien) {
		t.Fatalf("the pieces read back: %d bytes of %d", len(leido), len(bien))
	}
	im.ImportarPendientes(ctx)
	imp, err := s.Importacion(ctx, id)
	if err != nil || imp.Estado != importar.Lista || imp.Resumen == nil || imp.Resumen.Version.Version != "0.3.0" || imp.Por != "ana" {
		t.Fatalf("imported: %+v %v", imp, err)
	}
	if leido, _ := io.ReadAll(s.PartesImportacion(ctx)); len(leido) != 0 {
		t.Fatalf("the pieces stayed: %d bytes", len(leido))
	}
	// With no image it updates nothing: it is not offered.
	if vs, _ := s.VersionesImportadas(ctx); len(vs) != 0 {
		t.Fatalf("a package with no image is offered: %+v", vs)
	}
	if err := s.TerminarImportacion(ctx, id, "registry.example.lan:5000/rendimiento@sha256:cccc", imp.Resumen); err != nil {
		t.Fatal(err)
	}
	if vs, _ := s.VersionesImportadas(ctx); len(vs) != 1 || vs[0].ID != id {
		t.Fatalf("offered: %+v", vs)
	}

	// The folder: once for each name, size and time.
	mod := time.Date(2026, 12, 18, 1, 2, 3, 456789000, time.UTC)
	for i, want := range []bool{true, false} {
		nueva, err := s.ImportacionDeCarpeta(ctx, "rendimiento-0.3.1.paquete", 10, mod)
		if err != nil || nueva != want {
			t.Fatalf("folder %d: %v %v", i, nueva, err)
		}
	}
	if nueva, _ := s.ImportacionDeCarpeta(ctx, "rendimiento-0.3.1.paquete", 10, mod.Add(time.Second)); !nueva {
		t.Fatal("the same name with another time is new")
	}
	imp, ok, err := s.TomarImportacion(ctx)
	if err != nil || !ok || imp.Origen != importar.Carpeta || imp.Archivo != "rendimiento-0.3.1.paquete" {
		t.Fatalf("take: %+v %v %v", imp, ok, err)
	}
}
