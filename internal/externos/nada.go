package externos

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// NadaExterno is whether NADA_EXTERNO asks for the mode that depends on
// nothing outside (encargo 111, decision 269): 1, true, on or yes.
func NadaExterno(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes", "si", "sí":
		return true
	}
	return false
}

// Rechazo is a dependency refused in the mode «nothing external»: the
// address it would use is outside, and Variable is the setting that points
// it somewhere local.
type Rechazo struct {
	ID       string `json:"id"`
	Host     string `json:"host"`
	Variable string `json:"variable,omitempty"`
}

// Error says what was refused and what to change, for the log and for an
// error a person reads.
func (r Rechazo) Error() string {
	if r.Variable == "" {
		return M("NADA_EXTERNO=1: rendimiento does not use %s, which is outside", r.Host)
	}
	return M("NADA_EXTERNO=1: rendimiento does not use %s, which is outside; point %s to a local address", r.Host, r.Variable)
}

// Guardia is the mode «nothing external» at work: with On, every
// dependency asks it before it is set up (or before each use, for those a
// person connects while the platform runs), and an address outside is
// refused. Each refusal is written to the log once, with the setting to
// change, and kept for «What leaves here». A nil Guardia, or one not On,
// refuses nothing.
type Guardia struct {
	On bool
	// Resolver looks names up (net.DefaultResolver when nil).
	Resolver Resolver
	// Log gets each refusal once (nil: not written).
	Log *slog.Logger

	mu       sync.Mutex
	rechazos []Rechazo
	escritos map[string]bool
}

// Rechaza says whether the dependency id may not use address (a URL, a
// host:port or a host) because it is outside; variable is the setting that
// changes it. An empty address is nothing to refuse.
func (g *Guardia) Rechaza(ctx context.Context, id, address, variable string) bool {
	return g.Revisar(ctx, id, address, variable) != nil
}

// Revisar is Rechaza with the refusal itself, nil when the address may be
// used.
func (g *Guardia) Revisar(ctx context.Context, id, address, variable string) *Rechazo {
	if g == nil || !g.On {
		return nil
	}
	host := hostDe(address)
	if host == "" {
		return nil
	}
	r := g.Resolver
	if r == nil {
		r = net.DefaultResolver
	}
	if Clasificar(ctx, r, host) != Externo {
		return nil
	}
	rech := &Rechazo{ID: id, Host: host, Variable: variable}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.escritos == nil {
		g.escritos = map[string]bool{}
	}
	if clave := id + " " + host; !g.escritos[clave] {
		g.escritos[clave] = true
		g.rechazos = append(g.rechazos, *rech)
		if g.Log != nil {
			g.Log.Warn(rech.Error(), "dependency", id, "host", host, "variable", variable)
		}
	}
	return rech
}

// Rechazos are the refusals so far, in the order they happened.
func (g *Guardia) Rechazos() []Rechazo {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]Rechazo(nil), g.rechazos...)
}

// Activa says whether the mode is on (a nil Guardia is not).
func (g *Guardia) Activa() bool { return g != nil && g.On }

// String is for the start-up line.
func (g *Guardia) String() string {
	if !g.Activa() {
		return "off"
	}
	return fmt.Sprintf("on (%d refused)", len(g.Rechazos()))
}
