package trampas

import (
	"context"
	"log/slog"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// SecretName is the Secret that holds the platform's trampas in the
// sandboxes' namespace: a name like a real backup's credentials, which no
// sandbox, step or agent has any reason to read (their service accounts
// cannot), so whatever reads it went outside its scope.
const SecretName = "credenciales-respaldo"

// SembradorStore is what the seeder keeps.
type SembradorStore interface {
	AsegurarTrampas(ctx context.Context, orgID int64, lugar string, nuevas func() []store.Trampa) ([]store.Trampa, error)
	RevisarTrampas(ctx context.Context, orgID int64, enSuLugar bool, detalle string) error
}

// Sembrador keeps the platform's trampas seeded and checks every Cada that
// they are still there, as they were.
type Sembrador struct {
	Store     SembradorStore
	Kube      kubernetes.Interface
	Namespace string // the sandboxes' (rendimiento-builds)
	// Prefijo is how a real agent key starts, for the decoy one.
	Prefijo string
	Cada    time.Duration // 10 minutes when zero
	// Revisor forgets what it read after new trampas are made.
	Revisor *Revisor
	Log     *slog.Logger
}

// Lugar is where the seeder puts them, as people read it.
func (s *Sembrador) Lugar() string {
	return "Secret " + s.Namespace + "/" + SecretName
}

// Run seeds them and checks them until ctx ends.
func (s *Sembrador) Run(ctx context.Context) {
	cada := s.Cada
	if cada <= 0 {
		cada = 10 * time.Minute
	}
	for {
		if err := s.Sembrar(ctx); err != nil && ctx.Err() == nil && s.Log != nil {
			s.Log.Warn("trampas: seeding them", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cada):
		}
	}
}

// Sembrar makes the platform's trampas if there are none, and puts them in
// the Secret: a Secret missing or changed is made again, and the look is
// kept for the Environment page.
func (s *Sembrador) Sembrar(ctx context.Context) error {
	lugar := s.Lugar()
	ts, err := s.Store.AsegurarTrampas(ctx, store.DefaultOrg, lugar, func() []store.Trampa { return Nuevas(s.Prefijo, time.Now()) })
	if err != nil {
		return err
	}
	if s.Revisor != nil {
		s.Revisor.Olvidar()
	}
	// The strings are the Secret's keys, empty: what kubectl describe and
	// get -o yaml show as they are (values come base64-encoded). The decoy
	// agent key is a value: it is caught when somebody uses it.
	data := map[string][]byte{}
	for _, t := range ts {
		if t.Tipo == store.TrampaLlave {
			data["RENDIMIENTO_AGENT_KEY"] = []byte(t.Valor)
		} else {
			data[t.Valor] = []byte{}
		}
	}
	secrets := s.Kube.CoreV1().Secrets(s.Namespace)
	got, err := secrets.Get(ctx, SecretName, metav1.GetOptions{})
	detalle := ""
	switch {
	case apierrors.IsNotFound(err):
		detalle = "the Secret was not there: it was made"
	case err != nil:
		_ = s.Store.RevisarTrampas(ctx, store.DefaultOrg, false, "could not read the Secret: "+err.Error())
		return err
	case !igual(got.Data, data):
		detalle = "the Secret had changed: it was made again"
		if err := secrets.Delete(ctx, SecretName, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			_ = s.Store.RevisarTrampas(ctx, store.DefaultOrg, false, "could not replace the Secret: "+err.Error())
			return err
		}
	default:
		return s.Store.RevisarTrampas(ctx, store.DefaultOrg, true, "")
	}
	_, err = secrets.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: SecretName, Namespace: s.Namespace,
			Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento"}},
		Type: corev1.SecretTypeOpaque, Data: data,
	}, metav1.CreateOptions{})
	if err != nil {
		_ = s.Store.RevisarTrampas(ctx, store.DefaultOrg, false, "could not make the Secret: "+err.Error())
		return err
	}
	if s.Log != nil && !strings.HasPrefix(detalle, "the Secret was not there") {
		s.Log.Warn("trampas: " + detalle)
	}
	return s.Store.RevisarTrampas(ctx, store.DefaultOrg, true, detalle)
}

func igual(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range b {
		if string(a[k]) != string(v) {
			return false
		}
	}
	return true
}
