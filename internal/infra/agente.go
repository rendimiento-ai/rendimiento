package infra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Cada is how often the agent looks by itself.
const Cada = time.Hour

// NoAhora is how long «Not now» sets an action aside.
const NoAhora = 24 * time.Hour

// Store is what the agent keeps and reads.
type Store interface {
	GetAjusteInfra(ctx context.Context) (store.AjusteInfra, error)
	MarcarMiradaInfra(ctx context.Context, at time.Time, problema string) error
	GuardarMiradaInfra(ctx context.Context, vistos []store.HallazgoInfra, now time.Time) error
	HallazgosInfra(ctx context.Context) ([]store.HallazgoInfra, error)
	HallazgoInfraDe(ctx context.Context, id int64) (store.HallazgoInfra, error)
	CerrarHallazgoInfra(ctx context.Context, id int64) error
	AnotarHechoInfra(ctx context.Context, h store.HechoInfra) (store.HechoInfra, error)
}

// Agente looks every Cada and keeps what it saw; in «fix what is safe» it
// also does the safe actions. A person's yes to an action goes through Hacer.
type Agente struct {
	Fuentes Fuentes
	Store   Store
	Log     *slog.Logger
	Now     func() time.Time // time.Now when nil

	mu sync.Mutex // one look or action at a time in this process
}

// ErrSinAccion is a finding with no action, or one set aside, or gone.
var ErrSinAccion = errors.New("this finding has no action to take now")

func (a *Agente) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *Agente) log() *slog.Logger {
	if a.Log != nil {
		return a.Log
	}
	return slog.Default()
}

// Run looks a minute after starting, then every Cada, until ctx ends.
func (a *Agente) Run(ctx context.Context) {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := a.Mirar(ctx); err != nil && ctx.Err() == nil {
			a.log().Warn("the infrastructure agent could not see everything", "err", err)
		}
		t.Reset(Cada)
	}
}

// Mirar looks once: it reads the signals, keeps what the rules see and,
// in «fix what is safe», does the safe actions nobody set aside.
func (a *Agente) Mirar(ctx context.Context) error {
	a.mu.Lock()
	now := a.now()
	s, errRecoger := a.Fuentes.Recoger(ctx, now)
	if s.Nodos == nil && errRecoger != nil {
		a.mu.Unlock()
		_ = a.Store.MarcarMiradaInfra(ctx, now, errRecoger.Error())
		return errRecoger // without the nodes it saw nothing: keep what it had
	}
	antes, err := a.Store.HallazgosInfra(ctx)
	if err != nil {
		a.mu.Unlock()
		return err
	}
	s.ConAvisoDisco = map[string]bool{}
	for _, h := range antes {
		if h.Tipo == TipoDisco {
			s.ConAvisoDisco[h.Nodo] = true
		}
	}
	vistos := Revisar(s)
	if err := a.Store.GuardarMiradaInfra(ctx, vistos, now); err != nil {
		a.mu.Unlock()
		return err
	}
	problema := ""
	if errRecoger != nil {
		problema = errRecoger.Error()
	}
	if err := a.Store.MarcarMiradaInfra(ctx, now, problema); err != nil {
		a.mu.Unlock()
		return err
	}
	for _, h := range vistos {
		a.log().Info("the infrastructure agent sees", "finding", Describir(h))
	}
	aj, err := a.Store.GetAjusteInfra(ctx)
	a.mu.Unlock()
	if err != nil || aj.Modo != store.InfraSolo {
		return errors.Join(errRecoger, err)
	}
	abiertos, err := a.Store.HallazgosInfra(ctx)
	if err != nil {
		return errors.Join(errRecoger, err)
	}
	for _, h := range abiertos {
		if !h.Segura || h.Accion == "" || (h.NoAhoraHasta != nil && h.NoAhoraHasta.After(now)) {
			continue
		}
		if _, err := a.Hacer(ctx, h.ID, ""); err != nil {
			a.log().Warn("the infrastructure agent could not fix it", "finding", Describir(h), "err", err)
		}
	}
	return errRecoger
}

// Hacer takes a finding's action, with por's yes ("" when it does it by
// itself), keeps how it went and, done, closes the finding. It checks
// again that the action still fits what is there: a daemon's pod still
// one of the pool's, a node still in the cluster.
func (a *Agente) Hacer(ctx context.Context, id int64, por string) (store.HechoInfra, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	h, err := a.Store.HallazgoInfraDe(ctx, id)
	if err != nil {
		return store.HechoInfra{}, err
	}
	now := a.now()
	if h.Accion == "" || (por == "" && !h.Segura) || (por == "" && h.NoAhoraHasta != nil && h.NoAhoraHasta.After(now)) {
		return store.HechoInfra{}, ErrSinAccion
	}
	hecho := store.HechoInfra{HallazgoID: &h.ID, Tipo: h.Tipo, Nodo: h.Nodo, Accion: h.Accion, Objetivo: h.Objetivo, Datos: h.Datos, Por: por, OK: true}
	if err := a.hacer(ctx, h); err != nil {
		hecho.OK, hecho.Error = false, err.Error()
	}
	hecho, errAnotar := a.Store.AnotarHechoInfra(ctx, hecho)
	if errAnotar != nil {
		return hecho, errAnotar
	}
	if !hecho.OK {
		return hecho, errors.New(hecho.Error)
	}
	a.log().Info("the infrastructure agent fixed it", "finding", Describir(h), "by", por)
	return hecho, a.Store.CerrarHallazgoInfra(ctx, h.ID)
}

func (a *Agente) hacer(ctx context.Context, h store.HallazgoInfra) error {
	kube := a.Fuentes.Kube
	switch h.Accion {
	case AccionReiniciarDemonio:
		ns, pod, ok := strings.Cut(h.Objetivo, "/")
		if !ok {
			return fmt.Errorf("not a pod: %q", h.Objetivo)
		}
		ds, err := a.Fuentes.demonios(ctx)
		if !slices.ContainsFunc(ds, func(d Demonio) bool { return d.Namespace == ns && d.Pod == pod }) {
			if err != nil {
				return err
			}
			return fmt.Errorf("%s is no longer a BuildKit daemon of the pool", h.Objetivo)
		}
		return kube.CoreV1().Pods(ns).Delete(ctx, pod, metav1.DeleteOptions{})
	case AccionSinCI:
		if _, err := kube.CoreV1().Nodes().Get(ctx, h.Objetivo, metav1.GetOptions{}); err != nil {
			return err
		}
		patch, _ := json.Marshal(map[string]any{"metadata": map[string]any{"labels": map[string]string{LabelConstruye: SinCI}}})
		_, err := kube.CoreV1().Nodes().Patch(ctx, h.Objetivo, types.MergePatchType, patch, metav1.PatchOptions{})
		return err
	}
	return fmt.Errorf("unknown action %q", h.Accion)
}
