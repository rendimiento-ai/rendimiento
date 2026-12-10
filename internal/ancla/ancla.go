// Package ancla anchors the bitácora outside the database (encargo 119).
//
// Each organization's bitácora is a chain of hashes (store.Bitacora): a row
// changed or removed breaks it from there. But whoever can write the
// database can also rewrite the whole chain consistently, or remove its
// last rows. So every hour the platform signs the chain's tip (its last
// row's id and hash) with its own key (the one that signs images, encargo
// 117) and keeps it in the archive's S3 bucket, outside the database. A
// check then holds the chain against that signed tip: the row it names must
// still be there, with the same hash.
package ancla

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/logarchive"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Punta is an organization's chain's tip at a time: its last row.
type Punta struct {
	Org    int64     `json:"org"`
	ID     int64     `json:"id"`
	Huella string    `json:"huella"`
	Cuando time.Time `json:"cuando"`
}

// Ancla is a tip with the platform's signature: ECDSA (ASN.1, base64) over
// the SHA-256 of the tip's JSON, kept as it was signed.
type Ancla struct {
	Punta json.RawMessage `json:"punta"`
	Firma string          `json:"firma"`
}

// Firmar signs a tip.
func Firmar(k *ecdsa.PrivateKey, p Punta) (Ancla, error) {
	p.Cuando = p.Cuando.UTC().Truncate(time.Second)
	b, err := json.Marshal(p)
	if err != nil {
		return Ancla{}, err
	}
	sum := sha256.Sum256(b)
	sig, err := ecdsa.SignASN1(rand.Reader, k, sum[:])
	if err != nil {
		return Ancla{}, err
	}
	return Ancla{Punta: b, Firma: base64.StdEncoding.EncodeToString(sig)}, nil
}

// ErrFirma means an anchor's signature is not the platform key's.
var ErrFirma = errors.New("the anchor's signature is not the platform's")

// Revisar checks an anchor's signature and gives its tip.
func (a Ancla) Revisar(pub *ecdsa.PublicKey) (Punta, error) {
	var p Punta
	sig, err := base64.StdEncoding.DecodeString(a.Firma)
	if err != nil {
		return p, ErrFirma
	}
	sum := sha256.Sum256(a.Punta)
	if !ecdsa.VerifyASN1(pub, sum[:], sig) {
		return p, ErrFirma
	}
	if err := json.Unmarshal(a.Punta, &p); err != nil {
		return p, ErrFirma
	}
	return p, nil
}

// Clave is where an organization's last anchor is kept; ClaveDia, one per
// day (the day's last). Both are outside runs/, so the bucket's retention
// of step logs does not delete them.
func Clave(org int64) string { return fmt.Sprintf("bitacora/%d/punta.json", org) }

func ClaveDia(org int64, t time.Time) string {
	return fmt.Sprintf("bitacora/%d/%s.json", org, t.UTC().Format("2006-01-02"))
}

// Store is what the anchor reads of the bitácora.
type Store interface {
	OrgsConBitacora(ctx context.Context) ([]int64, error)
	PuntaBitacora(ctx context.Context, orgID int64) (int64, string, error)
	HuellaBitacora(ctx context.Context, orgID, id int64) (string, error)
	VerificarBitacora(ctx context.Context, orgID int64) (store.VerificacionBitacora, error)
}

// Anclador signs each organization's tip, and checks the chain against it.
type Anclador struct {
	Store   Store
	Objects logarchive.Objects
	Llave   *ecdsa.PrivateKey
	Log     *slog.Logger
	// Cada is how often it signs (default: every hour, when the tip moved).
	Cada  time.Duration
	Ahora func() time.Time
}

func (a *Anclador) ahora() time.Time {
	if a.Ahora != nil {
		return a.Ahora()
	}
	return time.Now()
}

// Run signs the tips now and then every Cada.
func (a *Anclador) Run(ctx context.Context) {
	cada := a.Cada
	if cada <= 0 {
		cada = time.Hour
	}
	t := time.NewTicker(cada)
	defer t.Stop()
	for {
		if n, err := a.Anclar(ctx); err != nil {
			a.Log.Warn("bitácora: signing its tip", "err", err)
		} else if n > 0 {
			a.Log.Info("bitácora: tips signed", "orgs", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// leer is an organization's last anchor (logarchive.ErrExpired: none).
func (a *Anclador) leer(ctx context.Context, org int64) (Ancla, error) {
	var an Ancla
	b, err := a.Objects.Get(ctx, Clave(org))
	if err != nil {
		return an, err
	}
	if err := json.Unmarshal(b, &an); err != nil {
		return an, fmt.Errorf("the anchor %s is not JSON: %w", Clave(org), err)
	}
	return an, nil
}

// Anclar signs the tip of each organization whose chain moved since its
// last anchor. It never signs over evidence: a chain that does not hold,
// or that no longer holds the row its last anchor names with the same
// hash, keeps its last anchor (and the check says why).
func (a *Anclador) Anclar(ctx context.Context) (int, error) {
	orgs, err := a.Store.OrgsConBitacora(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, org := range orgs {
		ok, err := a.anclar(ctx, org)
		if err != nil {
			errs = append(errs, fmt.Errorf("organization %d: %w", org, err))
		}
		if ok {
			n++
		}
	}
	return n, errors.Join(errs...)
}

func (a *Anclador) anclar(ctx context.Context, org int64) (bool, error) {
	id, huella, err := a.Store.PuntaBitacora(ctx, org)
	if err != nil || id == 0 {
		return false, err
	}
	switch prev, err := a.leer(ctx, org); {
	case errors.Is(err, logarchive.ErrExpired): // the first
	case err != nil:
		return false, err
	default:
		p, err := prev.Revisar(&a.Llave.PublicKey)
		if err != nil {
			return false, fmt.Errorf("its last anchor: %w; not signing over it", err)
		}
		if p.ID == id && p.Huella == huella {
			return false, nil // nothing new
		}
		if h, err := a.Store.HuellaBitacora(ctx, org, p.ID); err != nil || h != p.Huella {
			return false, fmt.Errorf("row #%d, signed on %s, is no longer the same; not signing over it", p.ID, p.Cuando.Format(time.RFC3339))
		}
	}
	if v, err := a.Store.VerificarBitacora(ctx, org); err != nil {
		return false, err
	} else if v.RotaEn != 0 {
		return false, fmt.Errorf("the chain is broken at row #%d; not signing it", v.RotaEn)
	}
	an, err := Firmar(a.Llave, Punta{Org: org, ID: id, Huella: huella, Cuando: a.ahora()})
	if err != nil {
		return false, err
	}
	b, err := json.Marshal(an)
	if err != nil {
		return false, err
	}
	if err := a.Objects.Put(ctx, ClaveDia(org, a.ahora()), b); err != nil {
		return false, err
	}
	return true, a.Objects.Put(ctx, Clave(org), b)
}

// What a check found of the anchor.
const (
	AnclaBien    = "ok"        // the signed row is there, with the same hash
	AnclaSin     = "sin"       // no anchor yet
	AnclaApagada = "apagada"   // no archive or no key: nothing is signed
	AnclaFirma   = "firma"     // the anchor's signature is not the platform's
	AnclaFalta   = "falta"     // the signed row is gone
	AnclaOtra    = "reescrita" // the signed row has another hash: the chain was rewritten
	AnclaError   = "error"     // the archive could not be read
)

// Estado is a chain's check: the chain itself, and against its anchor.
type Estado struct {
	store.VerificacionBitacora
	AnclaEstado string `json:"anclaEstado"`
	// Ancla is the signed tip it was held against.
	Ancla *Punta `json:"ancla,omitempty"`
	Error string `json:"error,omitempty"`
}

// Rota says whether the check found the bitácora tampered with.
func (e Estado) Rota() bool {
	return e.RotaEn != 0 || e.AnclaEstado == AnclaFirma || e.AnclaEstado == AnclaFalta || e.AnclaEstado == AnclaOtra
}

// Comprobar walks an organization's chain and holds it against its last
// signed tip. A nil Anclador checks only the chain.
func (a *Anclador) Comprobar(ctx context.Context, st Store, org int64) (Estado, error) {
	v, err := st.VerificarBitacora(ctx, org)
	if err != nil {
		return Estado{}, err
	}
	e := Estado{VerificacionBitacora: v, AnclaEstado: AnclaApagada}
	if a == nil {
		return e, nil
	}
	an, err := a.leer(ctx, org)
	switch {
	case errors.Is(err, logarchive.ErrExpired):
		e.AnclaEstado = AnclaSin
		return e, nil
	case err != nil:
		e.AnclaEstado, e.Error = AnclaError, err.Error()
		return e, nil
	}
	p, err := an.Revisar(&a.Llave.PublicKey)
	if err != nil || p.Org != org {
		e.AnclaEstado = AnclaFirma
		return e, nil
	}
	e.Ancla = &p
	switch h, err := st.HuellaBitacora(ctx, org, p.ID); {
	case errors.Is(err, store.ErrNotFound):
		e.AnclaEstado = AnclaFalta
	case err != nil:
		return e, err
	case h != p.Huella:
		e.AnclaEstado = AnclaOtra
	default:
		e.AnclaEstado = AnclaBien
	}
	return e, nil
}
