package render

import (
	"strconv"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// seguridad puts the platform's security on an app's ingress (encargo 166):
// a limit of requests per IP, and the app's security headers when the
// controller lets them through. The service's own ingress annotations,
// already on it, win.
func seguridad(ing *networkingv1.Ingress, svc spec.Service, ns string, sp *spec.Spec, opt Options) {
	own := func(k string) bool { return svc.Ingress != nil && svc.Ingress.Annotations[k] != "" }
	if rps := sp.RateLimit(); rps > 0 && !own(AnnotationLimitRPS) {
		ing.Annotations[AnnotationLimitRPS] = strconv.Itoa(rps)
	}
	if opt.Encabezados && len(headersOf(sp, opt)) > 0 && !own(AnnotationCustomHeaders) {
		ing.Annotations[AnnotationCustomHeaders] = ns + "/" + ConfigMapEncabezados
	}
}

// headersOf are the headers of the app's ConfigMap. ingress-nginx sends HSTS
// on every HTTPS host by itself: an app that turns it off gets max-age=0,
// which tells browsers to forget it.
func headersOf(sp *spec.Spec, opt Options) map[string]string {
	https := opt.ClusterIssuer != ""
	h := sp.SecurityHeaders(https)
	if https && sp.HeaderRemoved(spec.HSTS) {
		h[spec.HSTS] = "max-age=0"
	}
	return h
}

// encabezados is the ConfigMap of the app's security headers, nil when the
// controller does not take them or the app turned them all off.
func encabezados(ns, app string, sp *spec.Spec, opt Options) *corev1.ConfigMap {
	if !opt.Encabezados {
		return nil
	}
	h := headersOf(sp, opt)
	if len(h) == 0 {
		return nil
	}
	return &corev1.ConfigMap{
		TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{Name: ConfigMapEncabezados, Namespace: ns, Labels: appLabels(app)},
		Data:       h,
	}
}
