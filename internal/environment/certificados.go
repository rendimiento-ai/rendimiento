package environment

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// The cluster's own certificates (Ruta 299, encargo 191). k3s issues the
// API server's certificate and the administrator's client certificate (the
// one in the kubeconfig) for 365 days; when they expire, kubectl answers
// «You must be logged in to the server». From inside the cluster only the
// server's can be read, with a TLS greeting; k3s issues and renews them
// together, and it leaves a Warning event on the node
// (CertificateExpirationWarning) when any of its certificates, the
// kubeconfig's included, is close to expiring.

// razonK3sCertificado is the reason of k3s's own warning about one of its
// certificates (k3s v1.29 and later).
const razonK3sCertificado = "CertificateExpirationWarning"

// guiaCertificados is the book's section on renewing them, from the book's
// root (the UI adds the address of the reader's language).
const guiaCertificados = "environment/deploy/#cluster-certificates"

// diasUrgente is when a soon expiry becomes an error; diasAviso when it
// becomes a notice: k3s renews at its start the certificates with less
// than 120 days left (90 before its May 2025 releases), so a restart from
// then on is enough. Other distributions are warned at 90.
const (
	diasUrgente  = 30
	diasAvisoK3s = 120
	diasAviso    = 90
)

// CertificadoAPI reads when the certificate of the API server at cfg
// expires, with a TLS greeting that trusts what cfg trusts (the cluster's
// CA, in the cluster). Nothing is sent after the greeting.
func CertificadoAPI(cfg *rest.Config) func(context.Context) (time.Time, error) {
	return func(ctx context.Context) (time.Time, error) {
		tlsCfg, err := rest.TLSConfigFor(cfg)
		if err != nil {
			return time.Time{}, err
		}
		u, err := url.Parse(cfg.Host)
		if err != nil || u.Host == "" {
			// A bare host:port, as client-go also takes it.
			u = &url.URL{Scheme: "https", Host: cfg.Host}
		}
		if u.Scheme != "https" {
			return time.Time{}, errors.New(M("the API server does not use TLS here"))
		}
		host := u.Host
		if u.Port() == "" {
			host = net.JoinHostPort(u.Hostname(), "443")
		}
		if tlsCfg == nil {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		tlsCfg = tlsCfg.Clone()
		if tlsCfg.ServerName == "" {
			tlsCfg.ServerName = u.Hostname()
		}
		d := tls.Dialer{Config: tlsCfg}
		conn, err := d.DialContext(ctx, "tcp", host)
		if err != nil {
			return time.Time{}, err
		}
		defer conn.Close()
		tc, ok := conn.(*tls.Conn)
		if !ok {
			return time.Time{}, fmt.Errorf("not a TLS connection")
		}
		certs := tc.ConnectionState().PeerCertificates
		if len(certs) == 0 {
			return time.Time{}, errors.New(M("the API server showed no certificate"))
		}
		return certs[0].NotAfter, nil
	}
}

// k3sAvisos are the warnings k3s left on the nodes about its certificates
// that Kubernetes still keeps (events of cluster objects are in default).
func (c *Checker) k3sAvisos(ctx context.Context) []corev1.Event {
	var list corev1.EventList
	if err := c.Kube.List(ctx, &list, client.InNamespace(corev1.NamespaceDefault)); err != nil {
		return nil // the date alone still says when
	}
	var out []corev1.Event
	for _, e := range list.Items {
		if e.Reason == razonK3sCertificado {
			out = append(out, e)
		}
	}
	return out
}

// checkCertificadosCluster: when the cluster's own certificates expire, and
// how to renew them (only when Config.CertificadoAPI is set).
func (c *Checker) checkCertificadosCluster(ctx context.Context, s *snapshot) Check {
	vence, err := c.Config.CertificadoAPI(ctx)
	var avisos []corev1.Event
	if s.cluster.Distribution == "k3s" {
		avisos = c.k3sAvisos(ctx)
	}
	return certificadosCluster(s.cluster.Distribution, vence, err, avisos, time.Now())
}

// certificadosCluster makes the check from what was read: the distribution,
// when the API server's certificate expires (or why it was not read), and
// k3s's warnings.
func certificadosCluster(dist string, vence time.Time, err error, avisos []corev1.Event, now time.Time) Check {
	ch := Check{ID: "cluster-certificates", Name: M("Cluster certificates"), Category: CatCluster, Status: OK, Guide: guiaCertificados}
	k3s := dist == "k3s"
	aviso := diasAviso
	if k3s {
		aviso = diasAvisoK3s
	}
	pasos := M("Renew them with your distribution's own tool, then copy the administrator's kubeconfig again.")
	if k3s {
		pasos = M("On the control-plane node:\n1. See the dates: sudo k3s certificate check --output table\n2. Renew: k3s renews those with less than 120 days left (90 before its May 2025 releases) when it starts: sudo systemctl restart k3s\n   To renew them all now: sudo systemctl stop k3s && sudo k3s certificate rotate && sudo systemctl start k3s\n3. Copy the kubeconfig again: sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config && chmod 600 ~/.kube/config\n4. On another computer, copy that file and change 127.0.0.1 to the control-plane node's address.")
	}

	// k3s's own warnings, newest first, one per node and certificate.
	sort.SliceStable(avisos, func(i, j int) bool { return eventoCuando(avisos[i]).After(eventoCuando(avisos[j])) })
	vistos := map[string]bool{}
	for _, e := range avisos {
		linea := e.InvolvedObject.Name + ": " + e.Message
		if vistos[linea] {
			continue
		}
		vistos[linea] = true
		ch.Details = append(ch.Details, linea)
	}

	if err != nil {
		ch.Status, ch.Summary = Warning, M("could not read when they expire: %s", err.Error())
		if k3s {
			ch.Fix = pasos
		}
		return ch
	}

	fecha := vence.UTC().Format("2006-01-02")
	dias := int(vence.Sub(now).Hours() / 24)
	switch {
	case !vence.After(now):
		ch.Status, ch.Summary = Error, M("they expired on %s: kubectl and the platform's own clients may be refused", fecha)
	case dias < diasUrgente:
		ch.Status, ch.Summary = Error, M("they expire on %s, in %d days", fecha, dias)
	case dias < aviso:
		ch.Status, ch.Summary = Warning, M("they expire on %s, in %d days", fecha, dias)
	default:
		ch.Summary = M("they expire on %s, in %d days", fecha, dias)
	}
	if len(avisos) > 0 {
		// One of k3s's certificates is close, though the server's may not be.
		ch.Status = worst(ch.Status, Warning)
		if ch.Status == Warning && dias >= aviso {
			ch.Summary = M("k3s warns that a certificate expires soon; the API server's expires on %s", fecha)
		}
	}
	if ch.Status != OK {
		ch.Fix = pasos
		return ch
	}
	if k3s {
		ch.Details = append(ch.Details, M("k3s renews them when it restarts with less than 120 days left (90 before its May 2025 releases), and warns on the node before then; the kubeconfig's certificate expires with them."))
	}
	return ch
}

// eventoCuando is when an event last happened, whichever field says it.
func eventoCuando(e corev1.Event) time.Time {
	switch {
	case !e.LastTimestamp.IsZero():
		return e.LastTimestamp.Time
	case !e.EventTime.IsZero():
		return e.EventTime.Time
	}
	return e.CreationTimestamp.Time
}
