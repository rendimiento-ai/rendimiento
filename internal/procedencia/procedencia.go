// Package procedencia signs the images rendimiento builds and checks them
// before they run (encargo 117, decision 268). Each image gets a cosign
// signature, next to it in the registry (tag sha256-<digest>.sig), made
// with the platform's own ECDSA key (never a service outside: decision
// 269), and its payload carries the image's provenance: app, commit,
// branch, run, encargo, agent and, for a release, the policy that let it
// out. `cosign verify --key` checks them with the platform's public key.
//
// The cluster's admission (Admision) then looks at every pod in an app's
// namespace: an image runs when the platform signed it or released it;
// any other is warned about or refused, as set.
package procedencia

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

// Constancia is what the platform vouches for with a signature: where an
// image came from, and for a release what let it out.
type Constancia struct {
	App       string    `json:"app"`
	Commit    string    `json:"commit"`
	Branch    string    `json:"branch,omitempty"`
	Run       int64     `json:"run"`
	Release   int64     `json:"release,omitempty"`
	Encargos  []Encargo `json:"encargos,omitempty"`
	Policies  []string  `json:"policies,omitempty"`
	Outside   bool      `json:"outsidePolicies,omitempty"`
	Approved  []string  `json:"approvedBy,omitempty"`
	Platform  string    `json:"platform,omitempty"`
	Signed    string    `json:"signed,omitempty"` // RFC 3339
	Service   string    `json:"service,omitempty"`
	Reference string    `json:"reference,omitempty"` // host/repo@sha256:…, filled when read
}

// Encargo is an encargo behind a change, and the agent that did it.
type Encargo struct {
	ID    int64  `json:"id"`
	Title string `json:"title,omitempty"`
	Agent string `json:"agent,omitempty"`
}

// Keys of the signature format cosign reads (its "simple signing").
const (
	tipoFirma       = "cosign container image signature"
	mtFirma         = "application/vnd.dev.cosign.simplesigning.v1+json"
	anotacionFirma  = "dev.cosignproject.cosign/signature"
	claveConstancia = "rendimiento.ai/procedencia"
)

// carga is cosign's simple-signing payload: what is signed.
type carga struct {
	Critical struct {
		Identity struct {
			DockerReference string `json:"docker-reference"`
		} `json:"identity"`
		Image struct {
			DockerManifestDigest string `json:"docker-manifest-digest"`
		} `json:"image"`
		Type string `json:"type"`
	} `json:"critical"`
	Optional map[string]any `json:"optional,omitempty"`
}

// Payload is what is signed for the image repo@digest (repo with its
// host, no tag) and its provenance.
func Payload(repo, digest string, c Constancia) ([]byte, error) {
	var p carga
	p.Critical.Identity.DockerReference = repo
	p.Critical.Image.DockerManifestDigest = digest
	p.Critical.Type = tipoFirma
	p.Optional = map[string]any{claveConstancia: c}
	return json.Marshal(p)
}

// Firmar signs a payload: the base64 ASN.1 ECDSA signature of its SHA-256,
// as cosign writes it.
func Firmar(k *ecdsa.PrivateKey, payload []byte) (string, error) {
	sum := sha256.Sum256(payload)
	sig, err := ecdsa.SignASN1(rand.Reader, k, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// ErrNoFirmada: an image has no signature of the platform's.
var ErrNoFirmada = errors.New("no signature of this platform")

// Revisar checks a signature of a payload with the public key, and that
// the payload is about repo@digest; it returns the provenance it carries.
func Revisar(pub *ecdsa.PublicKey, payload []byte, firma, repo, digest string) (Constancia, error) {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(firma))
	if err != nil {
		return Constancia{}, fmt.Errorf("the signature is not base64: %w", err)
	}
	sum := sha256.Sum256(payload)
	if !ecdsa.VerifyASN1(pub, sum[:], sig) {
		return Constancia{}, ErrNoFirmada
	}
	var p struct {
		Critical struct {
			Identity struct {
				DockerReference string `json:"docker-reference"`
			} `json:"identity"`
			Image struct {
				DockerManifestDigest string `json:"docker-manifest-digest"`
			} `json:"image"`
			Type string `json:"type"`
		} `json:"critical"`
		Optional map[string]json.RawMessage `json:"optional"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return Constancia{}, fmt.Errorf("the signed payload is not JSON: %w", err)
	}
	if p.Critical.Type != tipoFirma {
		return Constancia{}, fmt.Errorf("the signed payload is not an image signature (%q)", p.Critical.Type)
	}
	if p.Critical.Image.DockerManifestDigest != digest {
		return Constancia{}, fmt.Errorf("the signature is of %s, not %s", p.Critical.Image.DockerManifestDigest, digest)
	}
	if p.Critical.Identity.DockerReference != repo {
		return Constancia{}, fmt.Errorf("the signature is of %s, not %s", p.Critical.Identity.DockerReference, repo)
	}
	var c Constancia
	if raw, ok := p.Optional[claveConstancia]; ok {
		_ = json.Unmarshal(raw, &c)
	}
	c.Reference = repo + "@" + digest
	return c, nil
}

// NuevaLlave makes a signing key: ECDSA P-256, what cosign uses.
func NuevaLlave() (*ecdsa.PrivateKey, error) {
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

// PEMs writes a key as PEM: the private half (PKCS #8) and the public half
// (PKIX), which `cosign verify --key` reads.
func PEMs(k *ecdsa.PrivateKey) (privada, publica []byte, err error) {
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, nil, err
	}
	pub, err := PublicaPEM(&k.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), pub, nil
}

// PublicaPEM is a public key as PEM (PKIX).
func PublicaPEM(pub *ecdsa.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

// LeerLlave reads a private key PEMs wrote.
func LeerLlave(privada []byte) (*ecdsa.PrivateKey, error) {
	b, _ := pem.Decode(privada)
	if b == nil {
		return nil, errors.New("the signing key is not PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return nil, err
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("the signing key is not an ECDSA key")
	}
	return ec, nil
}

// partir splits an image reference into its registry host, repository and
// tag or digest: registry.example.lan:5000/app/web@sha256:… gives
// registry.example.lan:5000, app/web, sha256:…. A name with no host is
// Docker Hub's (docker.io, library/ for one word).
func partir(ref string) (host, repo, tag, digest string) {
	rest := ref
	if i := strings.Index(rest, "@"); i >= 0 {
		rest, digest = rest[:i], rest[i+1:]
	}
	if i := strings.LastIndex(rest, ":"); i > strings.LastIndex(rest, "/") {
		rest, tag = rest[:i], rest[i+1:]
	}
	host = "docker.io"
	if i := strings.Index(rest, "/"); i >= 0 && strings.ContainsAny(rest[:i], ".:") || strings.HasPrefix(rest, "localhost/") {
		host, rest = rest[:i], rest[i+1:]
	} else if !strings.Contains(rest, "/") {
		rest = "library/" + rest
	}
	if tag == "" && digest == "" {
		tag = "latest"
	}
	return host, rest, tag, digest
}
