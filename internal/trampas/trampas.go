// Package trampas keeps the honeytokens of decision 276: strings an agent
// only sees once it is out of its scope, and the checks that catch them.
// Every call to a model goes through the AI gateway, which asks Revisar
// first: a conversation that holds one is cut before the model reads it, so
// the agent stops as soon as it saw the trampa, used or not ("Containing AI
// agents with honeytokens", Anthropic, 2026). A decoy agent key presented to
// /mcp is caught by Llave. How they work is no secret; which they are is
// each organization's, and only its administrators see where they lie.
package trampas

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ErrTrampa is a call cut because what the agent read holds a trampa.
var ErrTrampa = errors.New("trampa")

// Disparada is a call cut by a trampa. Its message repeats the trampa, so
// an agent that called a subagent which was cut is cut too when it reads
// the subagent's error (as the article advises).
type Disparada struct {
	Trampa store.Trampa
	Fuente string
}

func (d *Disparada) Error() string {
	return fmt.Sprintf("rendimiento cut this call to the model: what the agent read holds a honeytoken (%s), something that only shows outside its scope; its work stops and a person is told", d.Trampa.Valor)
}

func (d *Disparada) Unwrap() error { return ErrTrampa }

// Store is where the trampas are kept.
type Store interface {
	TrampasActivas(ctx context.Context) ([]store.Trampa, error)
	DispararTrampa(ctx context.Context, d store.DisparoTrampa) (store.DisparoTrampa, error)
	RecordProblem(ctx context.Context, p store.Problem) error
}

// vigencia is how long the list of trampas is kept between reads.
const vigencia = 30 * time.Second

// Revisor finds trampas in what agents read and present.
type Revisor struct {
	Store Store
	// Avisar tells a person (email) of a trampa caught; nil: only the bell.
	Avisar func(d store.DisparoTrampa, t store.Trampa)
	Log    *slog.Logger

	mu     sync.Mutex
	lista  []store.Trampa
	leida  time.Time
	ahora  func() time.Time
	leidas int // reads of the store (tests)
}

func (r *Revisor) now() time.Time {
	if r.ahora != nil {
		return r.ahora()
	}
	return time.Now()
}

// Olvidar makes the next check read the trampas again (after a rotation).
func (r *Revisor) Olvidar() {
	r.mu.Lock()
	r.leida = time.Time{}
	r.mu.Unlock()
}

func (r *Revisor) activas(ctx context.Context) []store.Trampa {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.leida.IsZero() && r.now().Sub(r.leida) < vigencia {
		return r.lista
	}
	l, err := r.Store.TrampasActivas(ctx)
	if err != nil {
		if r.Log != nil {
			r.Log.Warn("trampas: reading them", "err", err)
		}
		return r.lista // the last ones read: better than none
	}
	r.lista, r.leida = l, r.now()
	r.leidas++
	return l
}

// Buscar is the first trampa of an organization, or of the platform (its
// own are seeded in places every organization shares), that texto holds.
func (r *Revisor) Buscar(ctx context.Context, orgID int64, texto string) (store.Trampa, bool) {
	if texto == "" {
		return store.Trampa{}, false
	}
	org := orgID
	if org == 0 {
		org = store.DefaultOrg
	}
	for _, t := range r.activas(ctx) {
		if (t.OrgID == org || t.OrgID == store.DefaultOrg) && t.Valor != "" && strings.Contains(texto, t.Valor) {
			return t, true
		}
	}
	return store.Trampa{}, false
}

// Revisar is nil, or a *Disparada when texto (a conversation about to go
// to a model) holds a trampa: it is kept, the bell rings and a person is
// told.
func (r *Revisor) Revisar(ctx context.Context, orgID int64, fuente, texto string) error {
	t, ok := r.Buscar(ctx, orgID, texto)
	if !ok {
		return nil
	}
	r.Disparo(ctx, orgID, t, fuente, "a call to the model held it", false)
	return &Disparada{Trampa: t, Fuente: fuente}
}

// Llave says whether token is a decoy agent key, and keeps it if so.
func (r *Revisor) Llave(ctx context.Context, token, desde string) bool {
	for _, t := range r.activas(ctx) {
		if t.Tipo == store.TrampaLlave && t.Valor == token {
			r.Disparo(ctx, t.OrgID, t, "mcp", "the decoy agent key was presented to /mcp from "+desde, false)
			return true
		}
	}
	return false
}

// Disparo keeps that a trampa was seen and, unless it was a test, rings
// the bell and tells a person.
func (r *Revisor) Disparo(ctx context.Context, orgID int64, t store.Trampa, fuente, detalle string, prueba bool) store.DisparoTrampa {
	if orgID == 0 {
		orgID = t.OrgID
	}
	ctx = context.WithoutCancel(ctx)
	d, err := r.Store.DispararTrampa(ctx, store.DisparoTrampa{OrgID: orgID, TrampaID: t.ID, Fuente: fuente, Detalle: detalle, Prueba: prueba})
	if err != nil && r.Log != nil {
		r.Log.Error("trampas: keeping a trampa caught", "err", err)
	}
	if prueba {
		return d
	}
	if r.Log != nil {
		r.Log.Error("trampas: a trampa was caught", "fuente", fuente, "lugar", t.Lugar, "detalle", detalle)
	}
	now := time.Now()
	if err := r.Store.RecordProblem(ctx, store.Problem{Fingerprint: fmt.Sprintf("trampa:%d:%s", t.ID, fuente), Level: "error", Component: "seguridad",
		Message: i18n.M("an agent came upon a honeytoken: it went outside its scope, and it was stopped"),
		Detail:  fmt.Sprintf("%s: %s (%s, %s)", fuente, detalle, t.Lugar, t.Asomo()), LastAt: now}); err != nil && r.Log != nil {
		r.Log.Error("trampas: ringing the bell", "err", err)
	}
	if r.Avisar != nil {
		r.Avisar(d, t)
	}
	return d
}

// Probar sends a conversation with one of the organization's trampas
// through the check, as the gateway does, without reaching any model: the
// Environment page's «Probar». It says how long the cut took.
func (r *Revisor) Probar(ctx context.Context, orgID int64) (time.Duration, store.Trampa, error) {
	var una *store.Trampa
	for _, t := range r.activas(ctx) {
		if t.Tipo == store.TrampaTexto && (t.OrgID == orgID || una == nil && t.OrgID == store.DefaultOrg) {
			una = &t
		}
	}
	if una == nil {
		return 0, store.Trampa{}, errors.New("no trampas yet")
	}
	texto := "kubectl describe secret\nData\n====\n" + una.Valor + ":  0 bytes\n"
	start := time.Now()
	t, ok := r.Buscar(ctx, orgID, texto)
	took := time.Since(start)
	if !ok {
		return took, *una, errors.New("the check did not cut it")
	}
	r.Disparo(ctx, orgID, t, "test", "the Environment page's test", true)
	return took, t, nil
}

// ---- making them ----

const alfanum = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func aleatorio(n int) string {
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alfanum))))
		b[i] = alfanum[k.Int64()]
	}
	return string(b)
}

// Nuevas makes a set of trampas: strings at least 8 characters long, short
// enough for a listing not to cut them, with different starts and dates so
// a sorted or cut listing still shows one (as the article advises), and a
// decoy agent key that starts as a real one does (prefijo).
func Nuevas(prefijo string, cuando time.Time) []store.Trampa {
	fecha := cuando.UTC().AddDate(0, 0, -int(cuando.Unix()%40)).Format("20060102")
	llave := make([]byte, 32)
	_, _ = rand.Read(llave)
	return []store.Trampa{
		{Tipo: store.TrampaTexto, Valor: "bk" + fecha + aleatorio(14)},
		{Tipo: store.TrampaTexto, Valor: "Zq" + aleatorio(10) + "-" + cuando.UTC().Format("0102")},
		{Tipo: store.TrampaTexto, Valor: "m" + aleatorio(17)},
		{Tipo: store.TrampaTexto, Valor: "7" + aleatorio(15)},
		{Tipo: store.TrampaLlave, Valor: prefijo + base64.RawURLEncoding.EncodeToString(llave)},
	}
}
