package environment

import (
	"context"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// The date is read from the API server's certificate with a TLS greeting
// that trusts the cluster's CA, as the platform's own client does.
func TestCertificadoAPILeeLaFecha(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	got, err := CertificadoAPI(&rest.Config{Host: srv.URL, TLSClientConfig: rest.TLSClientConfig{CAData: ca}})(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(srv.Certificate().NotAfter) {
		t.Fatalf("read %v, the certificate says %v", got, srv.Certificate().NotAfter)
	}

	// A server it does not trust is not read.
	if _, err := CertificadoAPI(&rest.Config{Host: srv.URL})(context.Background()); err == nil {
		t.Fatal("a certificate the cluster's CA does not sign was trusted")
	}
	if _, err := CertificadoAPI(&rest.Config{Host: "http://127.0.0.1:1"})(context.Background()); err == nil {
		t.Fatal("an API server without TLS gave a date")
	}
}

func avisoK3s(node, msg string, when time.Time) corev1.Event {
	return corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Namespace: "default", Name: node + "." + msg[:4]},
		InvolvedObject: corev1.ObjectReference{Kind: "Node", Name: node},
		Reason:         razonK3sCertificado, Type: corev1.EventTypeWarning, Message: msg,
		LastTimestamp: metav1.NewTime(when),
	}
}

func TestCertificadosCluster(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	dias := func(n int) time.Time { return now.Add(time.Duration(n)*24*time.Hour + time.Hour) }
	for _, c := range []struct {
		nombre  string
		dist    string
		vence   time.Time
		err     error
		avisos  []corev1.Event
		status  Status
		summary string
		pasos   bool
	}{
		{"far off", "k3s", dias(210), nil, nil, OK, "they expire on 2027-07-18, in 210 days", false},
		{"inside k3s's 120 days: a restart renews them", "k3s", dias(100), nil, nil, Warning, "in 100 days", true},
		{"elsewhere 100 days is still fine", "rke2", dias(100), nil, nil, OK, "in 100 days", false},
		{"elsewhere at 89 days", "kubernetes", dias(89), nil, nil, Warning, "in 89 days", true},
		{"less than 30 days is urgent", "k3s", dias(12), nil, nil, Error, "in 12 days", true},
		{"expired", "k3s", now.Add(-time.Hour), nil, nil, Error, "they expired on 2026-12-20", true},
		{"k3s warns of another certificate", "k3s", dias(300), nil,
			[]corev1.Event{avisoK3s("main", "Node certificates require attention - restart k3s on this node to trigger automatic rotation: kube-apiserver/client-admin.crt: Certificate CN=system:admin will expire within 120 days at 2027-03-01", now)},
			Warning, "k3s warns that a certificate expires soon", true},
		{"not read", "k3s", time.Time{}, errors.New("connection refused"), nil, Warning, "could not read when they expire: connection refused", true},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			ch := certificadosCluster(c.dist, c.vence, c.err, c.avisos, now)
			if ch.Status != c.status || !strings.Contains(ch.Summary, c.summary) {
				t.Fatalf("got %s %q, want %s with %q", ch.Status, ch.Summary, c.status, c.summary)
			}
			if ch.Guide != guiaCertificados {
				t.Errorf("guide %q", ch.Guide)
			}
			if c.pasos != (ch.Fix != "") {
				t.Errorf("fix %q, want steps: %v", ch.Fix, c.pasos)
			}
			if c.pasos && c.dist == "k3s" && !strings.Contains(ch.Fix, "k3s certificate rotate") {
				t.Errorf("k3s's steps are missing: %q", ch.Fix)
			}
			if c.pasos && c.dist != "k3s" && strings.Contains(ch.Fix, "k3s") {
				t.Errorf("k3s's steps on %s: %q", c.dist, ch.Fix)
			}
		})
	}
}

// k3s's warning names the node, once per node and message, newest first.
func TestCertificadosClusterAvisosUnaVez(t *testing.T) {
	now := time.Now()
	msg := "kube-apiserver/client-admin.crt will expire within 120 days"
	ch := certificadosCluster("k3s", now.Add(200*24*time.Hour), nil, []corev1.Event{
		avisoK3s("main", msg, now.Add(-2*time.Hour)),
		avisoK3s("main", msg, now.Add(-time.Hour)),
		avisoK3s("colorpi", msg+" (kubelet)", now),
	}, now)
	if len(ch.Details) != 2 || !strings.HasPrefix(ch.Details[0], "colorpi: ") || !strings.HasPrefix(ch.Details[1], "main: ") {
		t.Fatalf("details %q", ch.Details)
	}
}

// The check is on the page only where the platform reads the date, after
// the nodes, and it reads k3s's warnings from the events in default.
func TestCheckCertificadosEnLaPagina(t *testing.T) {
	kube := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(
		&corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "a"}, Reason: razonK3sCertificado, Message: "kubelet.crt will expire within 120 days",
			InvolvedObject: corev1.ObjectReference{Kind: "Node", Name: "main"}, LastTimestamp: metav1.Now()},
		&corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "b"}, Reason: "Starting", Message: "unrelated"},
	).Build()
	c := &Checker{Kube: kube}
	s := &snapshot{cluster: ClusterInfo{Distribution: "k3s"}}
	sin := len(c.checks(s))
	c.Config.CertificadoAPI = func(context.Context) (time.Time, error) { return time.Now().Add(300 * 24 * time.Hour), nil }
	checks := c.checks(s)
	if len(checks) != sin+1 {
		t.Fatalf("%d checks without a way to read the date, %d with it", sin, len(checks))
	}
	ch := checks[2](context.Background())
	if ch.ID != "cluster-certificates" {
		t.Fatalf("third check is %q", ch.ID)
	}
	if ch.Status != Warning || len(ch.Details) != 1 || ch.Details[0] != "main: kubelet.crt will expire within 120 days" {
		t.Fatalf("got %s %q %q", ch.Status, ch.Summary, ch.Details)
	}
}
