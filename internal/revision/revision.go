// Package revision is the security review of an app's code in each run
// (encargo 167, Seguridad 2; decision 303): its dependencies against OSV's
// advisories (every lockfile, not only what a branch changes), its base
// image and runtime, secrets in the code, insecure configuration in the
// code and in rendimiento.yaml, and what rendimiento renders for it
// (ingress, TLS).
//
// Each finding says its OWASP Top 10 (2021) category, its severity, why,
// its evidence (file and line, or package and version) and how to fix it.
// A critical advisory or a secret stops the deploy (Detiene); a person may
// let one pass with its reason (a pass, kept like a retention). The rest
// only warns. Nothing is run: the review reads files.
//
// A secret is never kept or shown whole: its evidence is its first
// characters and its length.
package revision

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// Gravedad is how serious a finding is.
type Gravedad string

const (
	Critica Gravedad = "critica"
	Alta    Gravedad = "alta"
	Media   Gravedad = "media"
	Baja    Gravedad = "baja"
)

// rango orders severities, the most serious first.
func (g Gravedad) rango() int {
	switch g {
	case Critica:
		return 0
	case Alta:
		return 1
	case Media:
		return 2
	}
	return 3
}

// Clase is what a finding is about.
type Clase string

const (
	Dependencia   Clase = "dependencia"
	Imagen        Clase = "imagen"
	Secreto       Clase = "secreto"
	Configuracion Clase = "configuracion"
	Plataforma    Clase = "plataforma"
)

// The OWASP Top 10 (2021) categories the review uses.
const (
	A02 = "A02:2021" // Cryptographic Failures
	A05 = "A05:2021" // Security Misconfiguration
	A06 = "A06:2021" // Vulnerable and Outdated Components
	A07 = "A07:2021" // Identification and Authentication Failures
)

// OWASPNombre is a category's name.
func OWASPNombre(id string) string {
	switch id {
	case "A01:2021":
		return "Broken Access Control"
	case A02:
		return "Cryptographic Failures"
	case "A03:2021":
		return "Injection"
	case "A04:2021":
		return "Insecure Design"
	case A05:
		return "Security Misconfiguration"
	case A06:
		return "Vulnerable and Outdated Components"
	case A07:
		return "Identification and Authentication Failures"
	case "A08:2021":
		return "Software and Data Integrity Failures"
	case "A09:2021":
		return "Security Logging and Monitoring Failures"
	case "A10:2021":
		return "Server-Side Request Forgery"
	}
	return ""
}

// Evidencia is where a finding was seen: a file and its line, or a
// package and its version (with the advisory), or a masked secret; on a
// running copy, the request and its answer.
type Evidencia struct {
	Archivo string `json:"archivo,omitempty"`
	Linea   int    `json:"linea,omitempty"`
	Paquete string `json:"paquete,omitempty"`
	Version string `json:"version,omitempty"`
	// Aviso is the advisory's id (GHSA-…, CVE-…).
	Aviso string `json:"aviso,omitempty"`
	// Espejo is the date of the dump of the mirror of OSV at home the
	// advisory was found in (2026-12-01; encargo 169), empty against osv.dev.
	Espejo string `json:"espejo,omitempty"`
	// Muestra is what was seen: a secret masked (its first characters and
	// its length), or the line's insecure setting.
	Muestra string `json:"muestra,omitempty"`
	// Peticion and Respuesta are, on a running copy, the request the review
	// made and what came back (status, type, size, what it showed: never a
	// secret's value).
	Peticion  string `json:"peticion,omitempty"`
	Respuesta string `json:"respuesta,omitempty"`
}

// Donde is where a finding was seen, in a few characters: file:line, or
// package@version (its advisory, when it has one).
func (e Evidencia) Donde() string {
	switch {
	case e.Peticion != "":
		return e.Peticion
	case e.Archivo != "" && e.Linea > 0:
		return e.Archivo + ":" + strconv.Itoa(e.Linea)
	case e.Paquete != "" && e.Aviso != "":
		return e.Paquete + "@" + e.Version + ", " + e.Aviso
	case e.Paquete != "":
		return e.Paquete + "@" + e.Version
	}
	return e.Archivo
}

// Hallazgo is one finding. Title, Reason and Fix are messages for people
// (made with M, translated when shown).
type Hallazgo struct {
	// Huella identifies the finding from run to run (a pass names it).
	Huella    string    `json:"huella"`
	Clase     Clase     `json:"clase"`
	OWASP     string    `json:"owasp"`
	Gravedad  Gravedad  `json:"gravedad"`
	Title     string    `json:"title"`
	Reason    string    `json:"reason"`
	Fix       string    `json:"fix"`
	Evidencia Evidencia `json:"evidencia"`
	// Detiene: it stops the deploy unless a person lets it pass.
	Detiene bool `json:"detiene,omitempty"`
	// Pase is the pass that lets it through, when one does.
	Pase *Pase `json:"pase,omitempty"`
}

// Pase is a person letting a finding through, with why: who and when stay
// written, like a retention.
type Pase struct {
	ID     int64     `json:"id"`
	Huella string    `json:"huella"`
	Titulo string    `json:"titulo"`
	Reason string    `json:"reason"`
	Por    string    `json:"por"`
	Cuando time.Time `json:"cuando"`
}

// Revision is a run's review.
type Revision struct {
	Hallazgos []Hallazgo `json:"hallazgos"`
	// Revisado says what was looked at (each a message), NoRevisado what
	// could not be, and why: never a review that looks clean because it
	// did not look.
	Revisado   []string `json:"revisado"`
	NoRevisado []string `json:"noRevisado,omitempty"`
	// Detenida: a finding stops the deploy and no pass lets it through.
	Detenida bool      `json:"detenida"`
	Cuando   time.Time `json:"cuando"`
}

// Consultor looks up advisories on many versions at once (osv.Client); nil
// in the mode «nothing external» with no mirror.
type Consultor interface {
	Lote(ctx context.Context, qs []osv.Consulta) ([][]osv.AvisoLote, error)
}

// Entrada is what a review reads.
type Entrada struct {
	// Archivos are the repository's text files at the run's commit.
	Archivos map[string][]byte
	// Spec is the app's rendimiento.yaml at that commit.
	Spec spec.Spec
	// OSV looks up the advisories; nil: they are not looked at, and the
	// review says so.
	OSV Consultor
	// Pases are the app's live passes.
	Pases []Pase
	// Hoy is the review's date (for runtimes past their end of life).
	Hoy time.Time
}

// Revisar reviews the files and the spec.
func Revisar(ctx context.Context, in Entrada) Revision {
	if in.Hoy.IsZero() {
		in.Hoy = time.Now()
	}
	r := Revision{Cuando: in.Hoy, Revisado: []string{}}
	var out []Hallazgo
	out = append(out, secretos(in.Archivos)...)
	r.Revisado = append(r.Revisado, M("secrets in the code"))
	out = append(out, configuracion(in.Archivos)...)
	r.Revisado = append(r.Revisado, M("insecure configuration in the code"))
	out = append(out, plataforma(in.Spec)...)
	r.Revisado = append(r.Revisado, M("the configuration rendimiento renders (rendimiento.yaml: ingress, TLS, variables)"))
	img, nImg := imagenes(in.Archivos, in.Spec, in.Hoy)
	out = append(out, img...)
	if nImg > 0 {
		r.Revisado = append(r.Revisado, M("base images and runtimes (%d)", nImg))
	}
	deps := dependencias(ctx, in.Archivos, in.OSV)
	out = append(out, deps.hallazgos...)
	r.NoRevisado = append(r.NoRevisado, deps.notas...)
	switch {
	case deps.n > 0 && deps.espejo != "":
		r.Revisado = append(r.Revisado, M("dependencies against the mirror of OSV at home (%d versions; %s)", deps.n, deps.espejo))
	case deps.n > 0:
		r.Revisado = append(r.Revisado, M("dependencies against OSV's advisories (%d versions)", deps.n))
	}
	return cerrar(r, out, in.Pases)
}

// Detienen are the findings that stop the deploy and no pass lets through.
func (r Revision) Detienen() []Hallazgo {
	var out []Hallazgo
	for _, h := range r.Hallazgos {
		if h.Detiene && h.Pase == nil {
			out = append(out, h)
		}
	}
	return out
}

// Cuenta is how many findings of each severity a review has.
func (r Revision) Cuenta() map[Gravedad]int {
	out := map[Gravedad]int{}
	for _, h := range r.Hallazgos {
		out[h.Gravedad]++
	}
	return out
}

// huella is a finding's fingerprint: what it is and where, never a
// secret's value (its hash only).
func huella(partes ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(partes, "\x00")))
	return hex.EncodeToString(sum[:8])
}
