// Package certificado says when the expiry of the cluster's own
// certificate (the API server's, which the administrator's kubeconfig
// expires with) asks for attention. Environment and «Lo que corre ahí»
// show the same certificate, so they ask here and say the same (Ruta 369).
// It is not about a site's certificate: cert-manager renews those.
package certificado

import "time"

// The levels, as the UI reads them.
const (
	Bien     = "ok"
	Atencion = "atencion"
	Urgente  = "urgente"
)

// Days left under which it asks for attention. k3s renews at its start the
// certificates with less than 120 days left (90 before its May 2025
// releases), so from then on a restart is enough; other distributions are
// warned at 90. Under 30 it is urgent everywhere.
const (
	diasUrgente  = 30
	diasAvisoK3s = 120
	diasAviso    = 90
)

// Dias are the whole days left until vence.
func Dias(vence, now time.Time) int { return int(vence.Sub(now).Hours() / 24) }

// Nivel is how much the certificate that expires at vence asks for
// attention; an expired one is urgent.
func Nivel(k3s bool, vence, now time.Time) string {
	aviso := diasAviso
	if k3s {
		aviso = diasAvisoK3s
	}
	switch dias := Dias(vence, now); {
	case dias < diasUrgente:
		return Urgente
	case dias < aviso:
		return Atencion
	}
	return Bien
}
