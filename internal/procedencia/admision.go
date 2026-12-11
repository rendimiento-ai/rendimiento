package procedencia

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	admissionv1 "k8s.io/api/admission/v1"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// Modes of the admission (ADMISION_IMAGENES).
const (
	ModoApagado  = ""         // no webhook
	ModoAvisar   = "avisar"   // an image the platform did not sign or release runs, with a warning
	ModoRechazar = "rechazar" // it does not run
)

// ModoDe reads ADMISION_IMAGENES: avisar (also warn, on), rechazar (also
// refuse, enforce), anything else off.
func ModoDe(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "avisar", "warn", "on", "1", "true":
		return ModoAvisar
	case "rechazar", "refuse", "enforce", "deny":
		return ModoRechazar
	}
	return ModoApagado
}

// Webhook is the name of the ValidatingWebhookConfiguration the platform
// keeps, and RutaWebhook the path it answers on.
const (
	Webhook     = "rendimiento-imagenes"
	RutaWebhook = "/admision/pods"
	// LabelApp marks an app's namespace (render.LabelApp): only those are
	// looked at.
	LabelApp = "rendimiento.ai/app"
)

// Aviso is an image the admission found neither signed nor released.
type Aviso struct {
	Namespace string `json:"namespace"`
	Objeto    string `json:"object"`
	Imagen    string `json:"image"`
	Motivo    string `json:"reason"`
	Rechazada bool   `json:"refused"`
}

// Admision answers the API server for every pod made in an app's
// namespace: each of its images must be one the platform signed (an image
// of its registry), one a release of the namespace's app carries (a
// ready-made image, a database's), or one of Confiables. Otherwise it is
// warned about or refused, by Modo, and Anotar writes it down.
type Admision struct {
	Modo         string
	Revisor      Revisor
	RegistroHost string
	// Liberadas are the image references the releases of the app of a
	// namespace carry.
	Liberadas func(ctx context.Context, namespace string) (map[string]bool, error)
	// Confiables are prefixes of images the platform itself puts in apps'
	// namespaces (its telemetry agents, say), and ADMISION_IMAGENES_CONFIABLES.
	Confiables []string
	Anotar     func(ctx context.Context, a Aviso)
	Log        *slog.Logger

	mu       sync.Mutex
	firmadas map[string]time.Time // image digests found signed, and when
}

// firmadaHace is how long a signature found stays known: a digest's
// signature does not go away, but the key may change.
const firmadaHace = 30 * time.Minute

func (a *Admision) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var review admissionv1.AdmissionReview
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err == nil {
		err = json.Unmarshal(body, &review)
	}
	if err != nil || review.Request == nil {
		http.Error(w, "not an AdmissionReview", http.StatusBadRequest)
		return
	}
	review.Response = a.Revisar(r.Context(), review.Request)
	review.Request = nil
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(&review)
}

// Revisar decides on one request.
func (a *Admision) Revisar(ctx context.Context, req *admissionv1.AdmissionRequest) *admissionv1.AdmissionResponse {
	resp := &admissionv1.AdmissionResponse{UID: req.UID, Allowed: true}
	if req.Kind.Kind != "Pod" || a.Modo == ModoApagado {
		return resp
	}
	var pod corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
		return resp
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	objeto := "pod/" + pod.Name
	if pod.Name == "" {
		objeto = "pod/" + pod.GenerateName + "…"
	}
	for _, o := range pod.OwnerReferences {
		if o.Controller != nil && *o.Controller {
			objeto = strings.ToLower(o.Kind) + "/" + o.Name
		}
	}
	var motivos []string
	visto := map[string]bool{}
	for _, img := range imagenesDe(pod.Spec) {
		if visto[img] {
			continue
		}
		visto[img] = true
		if motivo := a.revisarImagen(ctx, req.Namespace, img); motivo != "" {
			motivos = append(motivos, motivo)
			if a.Anotar != nil {
				a.Anotar(context.WithoutCancel(ctx), Aviso{Namespace: req.Namespace, Objeto: objeto, Imagen: img, Motivo: motivo, Rechazada: a.Modo == ModoRechazar})
			}
		}
	}
	if len(motivos) == 0 {
		return resp
	}
	msg := "rendimiento: " + strings.Join(motivos, "; ")
	if a.Modo == ModoRechazar {
		resp.Allowed = false
		resp.Result = &metav1.Status{Status: metav1.StatusFailure, Code: http.StatusForbidden, Reason: metav1.StatusReasonForbidden,
			Message: msg + " (ADMISION_IMAGENES=rechazar: only images the platform built or released run here)"}
		return resp
	}
	resp.Warnings = []string{msg + " (it runs: ADMISION_IMAGENES=avisar)"}
	return resp
}

func imagenesDe(s corev1.PodSpec) []string {
	var out []string
	for _, c := range s.InitContainers {
		out = append(out, c.Image)
	}
	for _, c := range s.Containers {
		out = append(out, c.Image)
	}
	for _, c := range s.EphemeralContainers {
		out = append(out, c.Image)
	}
	return out
}

// revisarImagen is why an image may not run here ("" when it may).
func (a *Admision) revisarImagen(ctx context.Context, ns, img string) string {
	for _, p := range a.Confiables {
		if p != "" && strings.HasPrefix(img, p) {
			return ""
		}
	}
	if a.Liberadas != nil {
		lib, err := a.Liberadas(ctx, ns)
		if err != nil {
			a.log().Warn("admission: the releases of a namespace", "namespace", ns, "err", err)
			return "" // the platform could not tell: like the webhook being down, it lets it run
		}
		if lib[img] {
			return ""
		}
	}
	if !EnRegistro(img, a.RegistroHost) {
		return M("%s is not an image of the platform's registry, and no release of this app carries it", img)
	}
	if a.firmadaYa(img) {
		return ""
	}
	digest, _, err := a.Revisor.Constancias(ctx, img)
	switch {
	case err == nil:
		a.recordar(img, digest)
		return ""
	case errors.Is(err, ErrNoFirmada):
		return M("%s has no signature of this platform, and no release of this app carries it", img)
	default:
		a.log().Warn("admission: read an image's signatures", "image", img, "err", err)
		return "" // the registry did not answer: it lets it run, like the webhook being down
	}
}

func (a *Admision) firmadaYa(img string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.firmadas[img]
	return ok && time.Since(t) < firmadaHace
}

func (a *Admision) recordar(img, digest string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.firmadas == nil {
		a.firmadas = map[string]time.Time{}
	}
	if len(a.firmadas) > 5000 {
		a.firmadas = map[string]time.Time{}
	}
	now := time.Now()
	a.firmadas[img] = now
	_, _, _, d := partir(img)
	if d == "" {
		h, r, _, _ := partir(img)
		a.firmadas[h+"/"+r+"@"+digest] = now
	}
}

func (a *Admision) log() *slog.Logger {
	if a.Log != nil {
		return a.Log
	}
	return slog.Default()
}

// Configurar keeps the ValidatingWebhookConfiguration that sends the pods
// of apps' namespaces to the platform's Service (service:443 of ns), with
// ca as the certificate it is checked with; with ModoApagado it removes
// it. Pods are let in when the platform does not answer (failurePolicy
// Ignore), so apps still start when it is down.
func Configurar(ctx context.Context, c client.Client, modo, ns, service string, ca []byte) error {
	var wh admissionregistrationv1.ValidatingWebhookConfiguration
	err := c.Get(ctx, client.ObjectKey{Name: Webhook}, &wh)
	if modo == ModoApagado {
		if err == nil {
			return client.IgnoreNotFound(c.Delete(ctx, &wh))
		}
		return client.IgnoreNotFound(err)
	}
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	ignore := admissionregistrationv1.Ignore
	none := admissionregistrationv1.SideEffectClassNone
	equiv := admissionregistrationv1.Equivalent
	port := int32(443)
	path := RutaWebhook
	timeout := int32(5)
	todos := admissionregistrationv1.AllScopes
	wh.Name = Webhook
	if wh.Labels == nil {
		wh.Labels = map[string]string{}
	}
	wh.Labels["app.kubernetes.io/managed-by"] = "rendimiento"
	wh.Webhooks = []admissionregistrationv1.ValidatingWebhook{{
		Name: "imagenes.rendimiento.ai",
		ClientConfig: admissionregistrationv1.WebhookClientConfig{
			Service:  &admissionregistrationv1.ServiceReference{Namespace: ns, Name: service, Path: &path, Port: &port},
			CABundle: ca,
		},
		Rules: []admissionregistrationv1.RuleWithOperations{{
			Operations: []admissionregistrationv1.OperationType{admissionregistrationv1.Create},
			Rule:       admissionregistrationv1.Rule{APIGroups: []string{""}, APIVersions: []string{"v1"}, Resources: []string{"pods"}, Scope: &todos},
		}, {
			Operations: []admissionregistrationv1.OperationType{admissionregistrationv1.Update},
			Rule:       admissionregistrationv1.Rule{APIGroups: []string{""}, APIVersions: []string{"v1"}, Resources: []string{"pods/ephemeralcontainers"}, Scope: &todos},
		}},
		NamespaceSelector: &metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
			{Key: LabelApp, Operator: metav1.LabelSelectorOpExists},
		}},
		FailurePolicy:           &ignore,
		SideEffects:             &none,
		MatchPolicy:             &equiv,
		TimeoutSeconds:          &timeout,
		AdmissionReviewVersions: []string{"v1"},
	}}
	if apierrors.IsNotFound(err) {
		return c.Create(ctx, &wh)
	}
	return c.Update(ctx, &wh)
}

// Activa says how the admission stands in the cluster: whether the
// webhook is there and points at service of ns.
func Activa(ctx context.Context, c client.Client, ns, service string) (bool, error) {
	var wh admissionregistrationv1.ValidatingWebhookConfiguration
	if err := c.Get(ctx, client.ObjectKey{Name: Webhook}, &wh); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	for _, h := range wh.Webhooks {
		if s := h.ClientConfig.Service; s != nil && s.Namespace == ns && s.Name == service && len(h.ClientConfig.CABundle) > 0 {
			return true, nil
		}
	}
	return false, nil
}
