package procedencia

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Firmante signs images with the platform's key.
type Firmante struct {
	Llave    *ecdsa.PrivateKey
	Registro Registro
}

// Firmar adds a signature of the platform's, carrying c, to the image ref
// (host/repo@sha256:… or a tag, read as the digest it points to now).
// Earlier signatures stay: a build's and then its release's.
func (f *Firmante) Firmar(ctx context.Context, ref string, c Constancia) (string, error) {
	host, repo, tag, digest := partir(ref)
	if digest == "" {
		d, err := f.Registro.Resolver(ctx, host, repo, tag)
		if err != nil {
			return "", err
		}
		digest = d
	}
	if c.Signed == "" {
		c.Signed = time.Now().UTC().Format(time.RFC3339)
	}
	payload, err := Payload(host+"/"+repo, digest, c)
	if err != nil {
		return "", err
	}
	sig, err := Firmar(f.Llave, payload)
	if err != nil {
		return "", err
	}
	m, err := f.Registro.leerFirmas(ctx, host, repo, digest)
	if err != nil {
		return "", err
	}
	if m == nil {
		m = &manifiesto{SchemaVersion: 2, MediaType: mtManifest}
	}
	pd, err := f.Registro.subirBlob(ctx, host, repo, payload)
	if err != nil {
		return "", err
	}
	m.Layers = append(m.Layers, capa{MediaType: mtFirma, Size: int64(len(payload)), Digest: pd, Annotations: map[string]string{anotacionFirma: sig}})
	// The config cosign writes: one diff ID per signature.
	diffs := make([]string, 0, len(m.Layers))
	for _, l := range m.Layers {
		diffs = append(diffs, l.Digest)
	}
	cfg, err := json.Marshal(map[string]any{
		"architecture": "", "os": "", "config": map[string]any{},
		"rootfs": map[string]any{"type": "layers", "diff_ids": diffs},
	})
	if err != nil {
		return "", err
	}
	cd, err := f.Registro.subirBlob(ctx, host, repo, cfg)
	if err != nil {
		return "", err
	}
	m.Config = capa{MediaType: mtConfig, Size: int64(len(cfg)), Digest: cd}
	body, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	res, msg, err := f.Registro.pedir(ctx, http.MethodPut, fmt.Sprintf("https://%s/v2/%s/manifests/%s", host, repo, etiquetaFirma(digest)), "", mtManifest, body)
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the registry refused the signature: %s %s", res.Status, string(msg))
	}
	return host + "/" + repo + "@" + digest, nil
}

// Revisor checks images against the platform's public key.
type Revisor struct {
	Publica  *ecdsa.PublicKey
	Registro Registro
}

// Constancias are the provenances of the platform's valid signatures of
// the image ref (a tag is read as the digest it points to now), oldest
// first, with the digest checked. ErrNoFirmada when it has none.
func (v Revisor) Constancias(ctx context.Context, ref string) (string, []Constancia, error) {
	host, repo, tag, digest := partir(ref)
	if digest == "" {
		d, err := v.Registro.Resolver(ctx, host, repo, tag)
		if err != nil {
			return "", nil, err
		}
		digest = d
	}
	m, err := v.Registro.leerFirmas(ctx, host, repo, digest)
	if err != nil {
		return digest, nil, err
	}
	if m == nil {
		return digest, nil, ErrNoFirmada
	}
	var out []Constancia
	var ultimo error
	for _, l := range m.Layers {
		if l.MediaType != mtFirma || l.Annotations[anotacionFirma] == "" {
			continue
		}
		payload, err := v.Registro.leerBlob(ctx, host, repo, l.Digest)
		if err != nil {
			ultimo = err
			continue
		}
		c, err := Revisar(v.Publica, payload, l.Annotations[anotacionFirma], host+"/"+repo, digest)
		if err != nil {
			ultimo = err
			continue
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		if ultimo != nil && !errors.Is(ultimo, ErrNoFirmada) {
			return digest, nil, fmt.Errorf("%w: %v", ErrNoFirmada, ultimo)
		}
		return digest, nil, ErrNoFirmada
	}
	return digest, out, nil
}

// EnRegistro says whether ref is an image of the registry host.
func EnRegistro(ref, host string) bool {
	h, _, _, _ := partir(ref)
	return host != "" && h == host
}
