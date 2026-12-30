package platform

import (
	"context"
	"math"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v1alpha1 "github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- a copy that runs and has no certificate yet ----
//
// A copy has an address of its own, and a certificate for it. Its issuer can
// fail once (Let's Encrypt answered 404 for one it had just validated), and
// cert-manager then waits an hour to ask again. The copy's pods are ready
// all that time: it is said, and its tests wait for the certificate instead
// of being left out.

// certMax is how long a copy's tests wait for its certificate: past
// cert-manager's first two tries again (one hour, and two more).
// certParada is when that step counts as left halfway.
const (
	certMax    = 3*time.Hour + 30*time.Minute
	certParada = certMax + 30*time.Minute
)

// certPausa is how often it is looked at (tests shorten it).
var certPausa = 10 * time.Second

// CopiaCertificado is what is known of the certificate a copy waits for.
type CopiaCertificado struct {
	// FailedAt is its last failed try, RetryAt when it is tried again by
	// itself, and Why what its issuer answered (nil and "": none failed).
	FailedAt *time.Time `json:"failedAt,omitempty"`
	RetryAt  *time.Time `json:"retryAt,omitempty"`
	Why      string     `json:"why,omitempty"`
}

// conCertificado is implemented by the copies that have certificates (the
// cluster's; those on this computer have none).
type conCertificado interface {
	// Certificado says whether the certificate is all copy name lacks.
	Certificado(ctx context.Context, name string) (*CopiaCertificado, bool)
}

var certificadosGVK = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "CertificateList"}

func (k kubeCopias) Certificado(ctx context.Context, name string) (*CopiaCertificado, bool) {
	var cr v1alpha1.App
	if err := k.kube.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil || !soloCertificado(&cr) {
		return nil, false
	}
	out := &CopiaCertificado{}
	l := &unstructured.UnstructuredList{}
	l.SetGroupVersionKind(certificadosGVK)
	if err := k.kube.List(ctx, l, client.InNamespace(name)); err != nil {
		return out, true // it waits all the same: only the details are missing
	}
	for i := range l.Items {
		if c := intentoDe(&l.Items[i]); c != nil && (out.RetryAt == nil || c.RetryAt.After(*out.RetryAt)) {
			out = c // the last of them to be tried again
		}
	}
	return out, true
}

// soloCertificado: every pod of the copy is ready, and a certificate is not.
func soloCertificado(cr *v1alpha1.App) bool {
	if cr.Status.Phase != v1alpha1.PhaseProgressing || cr.Status.Release != cr.Spec.Release || cr.Status.ObservedGeneration < cr.Generation {
		return false
	}
	falta := false
	for _, s := range cr.Status.Services {
		if s.ReadyReplicas < s.Replicas || !s.DNSReady {
			return false
		}
		falta = falta || !s.CertReady
	}
	return falta
}

// intentoDe is a certificate's last failed try and its next one (nil: it is
// issued, or none failed). cert-manager waits an hour after the first, and
// twice as much after each one, up to 32 hours.
func intentoDe(u *unstructured.Unstructured) *CopiaCertificado {
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	why := ""
	for _, c := range conds {
		m, _ := c.(map[string]any)
		if m["type"] == "Ready" && m["status"] == "True" {
			return nil
		}
		if m["type"] == "Issuing" && m["status"] == "False" {
			why, _ = m["message"].(string)
		}
	}
	last, _, _ := unstructured.NestedString(u.Object, "status", "lastFailureTime")
	at, err := time.Parse(time.RFC3339, last)
	if err != nil {
		return nil
	}
	n, _, _ := unstructured.NestedInt64(u.Object, "status", "failedIssuanceAttempts")
	horas := math.Min(32, math.Pow(2, float64(max(n, 1)-1)))
	retry := at.Add(time.Duration(horas * float64(time.Hour)))
	return &CopiaCertificado{FailedAt: &at, RetryAt: &retry, Why: why}
}

// waitCopia is waitRollout for pull request number's copy of run, and goes
// on waiting when all it lacks is its certificate.
func (p *Platform) waitCopia(ctx context.Context, app *store.App, number int, run int64) (bool, string) {
	name := PreviewName(app.Name, number)
	ok, why := p.waitRollout(ctx, name, run)
	cc, tiene := p.copias().(conCertificado)
	if ok || !tiene {
		return ok, why
	}
	state := p.Verify.Rollout
	if state == nil {
		state = p.Target().Estado
	}
	dicho := false
	for hasta := time.Now().Add(certMax); time.Now().Before(hasta); {
		// Read before the certificate: it can arrive between the two.
		st, _, err := state(ctx, name, run)
		switch {
		case apierrors.IsNotFound(err):
			return false, errGone.Error()
		case err != nil: // it is read again
		case st == RolloutHealthy:
			return true, ""
		case st == RolloutSuperseded:
			return false, errSuperseded.Error()
		default:
			if _, falta := cc.Certificado(ctx, name); !falta {
				// It arrived just now, or something else is wrong too.
				if st, _, err = state(ctx, name, run); err == nil && st == RolloutHealthy {
					return true, ""
				}
				return false, why
			}
			if !dicho {
				dicho = true
				p.Log.Info("preview: it waits for its certificate", "copy", name, "run", run)
				p.pasoCopia(ctx, app.ID, number, run, PasoCertificado)
			}
		}
		select {
		case <-ctx.Done():
			return false, ""
		case <-time.After(certPausa):
		}
	}
	return false, why
}
