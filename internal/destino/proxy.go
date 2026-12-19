package destino

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// Proxy sends each request to the app running at its host on this computer
// (<app>.localhost, <service>.<app>.localhost, or a service's domain), as
// the cluster's ingress does. While rendimiento sleeps it answers «Volvemos
// pronto» (Back soon) instead.
//
// It also does what the cluster's ingress does for security (encargo 166):
// a limit of requests per IP, and the security headers on each response.
// Here a header the app sends itself is kept, unless the app's
// rendimiento.yaml gives the header a value of its own.
func (l *Local) Proxy() http.Handler {
	var tr http.RoundTripper
	if l.Dial != nil {
		// The containers run on a server: its 127.0.0.1 is reached over SSH.
		tr = &http.Transport{DialContext: l.Dial, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.Dormido() {
			volvemosPronto(w, r) // rendimiento sleeps: the apps are resting, not gone
			return
		}
		addr, sp := l.rutaYSpec(r.Host)
		if addr == "" {
			http.Error(w, "nothing runs at "+r.Host+" on this computer", http.StatusNotFound)
			return
		}
		if sp != nil {
			if rps := sp.RateLimit(); rps > 0 && !l.limite.permite(addr, clienteIP(r), rps, time.Now()) {
				w.Header().Set("Retry-After", "1")
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
		}
		p := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: addr})
		p.FlushInterval = -1 // streams (server-sent events) go through as they come
		if tr != nil {
			p.Transport = tr
		}
		if sp != nil {
			https := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
			p.ModifyResponse = func(res *http.Response) error {
				ponerEncabezados(res.Header, sp, https)
				return nil
			}
		}
		p.ServeHTTP(w, r)
	})
}

// ponerEncabezados adds the app's security headers to a response: those the
// app did not send, and those its rendimiento.yaml gives a value of its own.
func ponerEncabezados(h http.Header, sp *spec.Spec, https bool) {
	for k, v := range sp.SecurityHeaders(https) {
		if h.Get(k) == "" || valorPropio(sp, k) {
			h.Set(k, v)
		}
	}
}

// valorPropio says whether the app's rendimiento.yaml gives the header a value.
func valorPropio(sp *spec.Spec, name string) bool {
	if sp.Security == nil {
		return false
	}
	for k, r := range sp.Security.Headers {
		if http.CanonicalHeaderKey(k) == name && !r.Remove {
			return true
		}
	}
	return false
}

func (l *Local) rutaYSpec(host string) (string, *spec.Spec) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(host)
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rutas[host], l.specs[host]
}

// clienteIP is who made the request: the connection's address. Forwarded
// headers are not believed: anyone can write them.
func clienteIP(r *http.Request) string {
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

// limitador is a bucket of requests per service and IP: rps a second, and
// bursts of up to five times as many, as ingress-nginx does.
type limitador struct {
	mu      sync.Mutex
	cubetas map[string]*cubeta
	limpio  time.Time
}

type cubeta struct {
	fichas float64
	visto  time.Time
}

func (l *limitador) permite(servicio, ip string, rps int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cubetas == nil {
		l.cubetas = map[string]*cubeta{}
	}
	// Buckets idle for a minute are full again: forget them.
	if now.Sub(l.limpio) > time.Minute {
		for k, c := range l.cubetas {
			if now.Sub(c.visto) > time.Minute {
				delete(l.cubetas, k)
			}
		}
		l.limpio = now
	}
	tope := float64(rps * 5)
	k := servicio + " " + ip
	c := l.cubetas[k]
	if c == nil {
		c = &cubeta{fichas: tope, visto: now}
		l.cubetas[k] = c
	}
	c.fichas = min(tope, c.fichas+now.Sub(c.visto).Seconds()*float64(rps))
	c.visto = now
	if c.fichas < 1 {
		return false
	}
	c.fichas--
	return true
}
