package imagen

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// vidaTiene is how long an image that has an architecture is not asked
// about again: a published one does not lose it. One that lacks it is asked
// again after vidaEtiqueta: it may be on its way (maven 3.10.0 took some
// 15 hours to get its arm64).
const vidaTiene = 24 * time.Hour

type vista struct {
	tiene bool
	err   error
	hasta time.Time // zero: for good
}

// Tiene says whether a build for linux/arch can start FROM image. It is
// false only when the registry lists the image's architectures and none
// serves arch, which is when BuildKit stops with «no match for platform in
// manifest». An image with a single manifest is taken to serve: BuildKit
// uses it whatever it was built for. An error means it cannot tell.
//
// The registry asked is the image mirror's when Espejos has one for it, as
// BuildKit does.
func (l *Lector) Tiene(ctx context.Context, image, arch string) (bool, error) {
	now := time.Now
	if l.ahora != nil {
		now = l.ahora
	}
	clave := arch + " " + image
	l.mu.Lock()
	if v, ok := l.archs[clave]; ok && (v.hasta.IsZero() || now().Before(v.hasta)) {
		l.mu.Unlock()
		return v.tiene, v.err
	}
	l.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, esperaLectura)
	defer cancel()
	tiene, err := l.tiene(ctx, image, arch)
	v := vista{tiene: tiene, err: err}
	switch {
	case err != nil:
		v.hasta = now().Add(vidaFalla)
	case strings.Contains(image, "@"): // a digest never changes
	case tiene:
		v.hasta = now().Add(vidaTiene)
	default:
		v.hasta = now().Add(vidaEtiqueta)
	}
	l.mu.Lock()
	if l.archs == nil {
		l.archs = map[string]vista{}
	}
	l.archs[clave] = v
	l.mu.Unlock()
	return tiene, err
}

func (l *Lector) tiene(ctx context.Context, image, arch string) (bool, error) {
	host, repo, ref, err := partir(image)
	if err != nil {
		return false, err
	}
	var mt string
	var body []byte
	for _, base := range l.direcciones(host) {
		if l.Permite != nil {
			if err = l.Permite(ctx, base); err != nil {
				return false, err
			}
		}
		if mt, body, err = l.get(ctx, base+repo+"/manifests/"+ref, aceptaTodos); err == nil {
			break
		}
	}
	if err != nil {
		return false, err
	}
	if mt != mtOCIIndex && mt != mtDockerList {
		return true, nil
	}
	var ix struct {
		Manifests []struct {
			Platform *struct {
				Architecture string `json:"architecture"`
				OS           string `json:"os"`
			} `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(body, &ix); err != nil {
		return false, fmt.Errorf("%s: its index: %w", image, err)
	}
	conocidas := 0
	for _, m := range ix.Manifests {
		if m.Platform == nil || m.Platform.Architecture == "" {
			return true, nil // one that does not say what it is for
		}
		if m.Platform.OS != "linux" {
			continue // attestations say "unknown"
		}
		conocidas++
		if sirve(m.Platform.Architecture, arch) {
			return true, nil
		}
	}
	if conocidas == 0 {
		return false, fmt.Errorf("%s: no linux manifest in the index", image)
	}
	return false, nil
}

// sirve says whether an image of architecture de runs where arch does:
// the same one, or the 32-bit one BuildKit falls back to.
func sirve(de, arch string) bool {
	return de == arch || arch == "arm64" && de == "arm" || arch == "amd64" && de == "386"
}

// direcciones are the addresses to ask about an image of host, each up to
// its repository: its mirror's when it has one (over TLS, or without it
// where the mirror in the cluster has none), else the registry itself.
func (l *Lector) direcciones(host string) []string {
	nombre := host
	if host == "registry-1.docker.io" {
		nombre = "docker.io"
	}
	espejo := strings.TrimSuffix(l.Espejos[nombre], "/")
	if espejo == "" {
		return []string{"https://" + host + "/v2/"}
	}
	esquemas := []string{"https://", "http://"}
	if e, resto, ok := strings.Cut(espejo, "://"); ok {
		esquemas, espejo = []string{e + "://"}, resto
	}
	donde, prefijo, _ := strings.Cut(espejo, "/")
	if prefijo != "" {
		prefijo += "/"
	}
	var out []string
	for _, e := range esquemas {
		out = append(out, e+donde+"/v2/"+prefijo)
	}
	return out
}
