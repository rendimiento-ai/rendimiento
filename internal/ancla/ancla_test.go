package ancla

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/logarchive"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type objetos map[string][]byte

func (o objetos) Put(_ context.Context, k string, b []byte) error { o[k] = b; return nil }
func (o objetos) Get(_ context.Context, k string) ([]byte, error) {
	if b, ok := o[k]; ok {
		return b, nil
	}
	return nil, logarchive.ErrExpired
}

// cadena is one organization's chain: row ids to hashes, in order.
type cadena struct {
	ids    []int64
	huella map[int64]string
	rota   int64
}

func (c *cadena) OrgsConBitacora(context.Context) ([]int64, error) { return []int64{1}, nil }
func (c *cadena) PuntaBitacora(context.Context, int64) (int64, string, error) {
	if len(c.ids) == 0 {
		return 0, "", nil
	}
	id := c.ids[len(c.ids)-1]
	return id, c.huella[id], nil
}
func (c *cadena) HuellaBitacora(_ context.Context, _, id int64) (string, error) {
	for _, i := range c.ids {
		if i == id {
			return c.huella[id], nil
		}
	}
	return "", store.ErrNotFound
}
func (c *cadena) VerificarBitacora(context.Context, int64) (store.VerificacionBitacora, error) {
	return store.VerificacionBitacora{Revisados: int64(len(c.ids)), RotaEn: c.rota}, nil
}

func (c *cadena) agregar(id int64, h string) { c.ids = append(c.ids, id); c.huella[id] = h }

// The tip is signed outside the database; removing the signed row, or
// rewriting the chain, shows against it; and a chain that no longer holds
// its anchor is never signed over.
func TestAncla(t *testing.T) {
	ctx := context.Background()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	c := &cadena{huella: map[int64]string{}}
	obj := objetos{}
	hoy := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	a := &Anclador{Store: c, Objects: obj, Llave: k, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Ahora: func() time.Time { return hoy }}

	if e, _ := a.Comprobar(ctx, c, 1); e.AnclaEstado != AnclaSin || e.Rota() {
		t.Fatalf("before any anchor: %+v", e)
	}
	c.agregar(1, "sha256:a")
	c.agregar(2, "sha256:b")
	if n, err := a.Anclar(ctx); n != 1 || err != nil {
		t.Fatalf("anchor: %d %v", n, err)
	}
	if _, ok := obj[ClaveDia(1, hoy)]; !ok {
		t.Error("no anchor of the day")
	}
	if n, _ := a.Anclar(ctx); n != 0 {
		t.Error("signed again a tip that did not move")
	}
	if e, _ := a.Comprobar(ctx, c, 1); e.AnclaEstado != AnclaBien || e.Ancla.ID != 2 {
		t.Fatalf("an intact chain: %+v", e)
	}
	var nada *Anclador
	if e, _ := nada.Comprobar(ctx, c, 1); e.AnclaEstado != AnclaApagada {
		t.Errorf("no archive: %+v", e)
	}

	// The last row removed: the chain still holds, the anchor does not.
	c.ids = c.ids[:1]
	if e, _ := a.Comprobar(ctx, c, 1); e.AnclaEstado != AnclaFalta || !e.Rota() {
		t.Fatalf("last row removed: %+v", e)
	}
	if n, err := a.Anclar(ctx); n != 0 || err == nil {
		t.Errorf("signed over a removed row: %d %v", n, err)
	}

	// The whole chain rewritten consistently.
	c.ids, c.huella = nil, map[int64]string{}
	c.agregar(1, "sha256:x")
	c.agregar(2, "sha256:y")
	if e, _ := a.Comprobar(ctx, c, 1); e.AnclaEstado != AnclaOtra || !e.Rota() {
		t.Fatalf("rewritten: %+v", e)
	}
	if n, _ := a.Anclar(ctx); n != 0 {
		t.Error("signed over a rewritten chain")
	}

	// A forged anchor (another key) does not pass.
	otra, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	falsa := &Anclador{Store: c, Objects: obj, Llave: otra, Log: a.Log, Ahora: a.Ahora}
	c2 := &cadena{huella: map[int64]string{}}
	c2.agregar(1, "sha256:x")
	if e, _ := falsa.Comprobar(ctx, c2, 1); e.AnclaEstado != AnclaFirma || !e.Rota() {
		t.Fatalf("another key's anchor: %+v", e)
	}

	// A broken chain is not signed.
	c3 := &cadena{huella: map[int64]string{}, rota: 1}
	c3.agregar(1, "sha256:z")
	nueva := &Anclador{Store: c3, Objects: objetos{}, Llave: k, Log: a.Log}
	if n, err := nueva.Anclar(ctx); n != 0 || err == nil {
		t.Errorf("signed a broken chain: %d %v", n, err)
	}
}
