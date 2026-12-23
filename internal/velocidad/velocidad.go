// Package velocidad measures how long some paths of an app's copy take, with
// a short and light load, and says whether that is slower than the default
// branch's copies measured the same way (previews.speed, Ruta 294). It only
// informs: nothing here stops a run or a merge.
package velocidad

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"
)

// The load is fixed: an app chooses its paths, never how much is asked.
const (
	Parallel = 2                // requests at once
	PerPath  = 30               // counted requests of each path
	warmup   = 3                // of each path before them, which do not count
	Total    = time.Minute      // the most all of it takes
	each     = 10 * time.Second // the most one request takes
	maxBody  = 8 << 20          // what is read of an answer
)

// What it takes to say something.
const (
	// MinAnswers is how many good answers a path's times need to be used.
	MinAnswers = 10
	// MinMain is how many times the default branch must have been measured
	// before a branch is called slower: with fewer, how much the cluster
	// varies by itself is not known.
	MinMain = 5
	// minMargin (ms) keeps a cluster that hardly varied from calling a
	// millisecond slower.
	minMargin = 5.0
)

// Destino is a path to measure: Base is the copy's address inside the
// cluster, Host the name it answers at.
type Destino struct {
	Path, Base, Host string
}

// Medida is what a path took, in milliseconds.
type Medida struct {
	Path    string  `json:"path"`
	P50     float64 `json:"p50"`
	P95     float64 `json:"p95"`
	Errors  int     `json:"errors"`
	Samples int     `json:"samples"`         // counted requests, the errors too
	Error   string  `json:"error,omitempty"` // the last one
}

// Good is how many of its requests were answered well.
func (m Medida) Good() int { return m.Samples - m.Errors }

// Medir asks for each path a few times, all of them in turns, so that a
// moment when the cluster is busy falls on all. Only GET, and a redirect is
// not followed: it counts as an error, since it is not the page asked for.
func Medir(ctx context.Context, destinos []Destino) []Medida {
	ctx, cancel := context.WithTimeout(ctx, Total)
	defer cancel()
	tr := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: each}).DialContext, MaxIdleConnsPerHost: Parallel}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: each,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	out := make([]Medida, len(destinos))
	times := make([][]float64, len(destinos))
	for i, d := range destinos {
		out[i].Path = d.Path
	}
	var mu sync.Mutex
	next, all := 0, (warmup+PerPath)*len(destinos)
	take := func() int {
		mu.Lock()
		defer mu.Unlock()
		if next >= all || ctx.Err() != nil {
			return -1
		}
		next++
		return next - 1
	}
	var wg sync.WaitGroup
	for range Parallel {
		wg.Go(func() {
			for n := take(); n >= 0; n = take() {
				i := n % len(destinos)
				ms, err := pedir(ctx, client, destinos[i])
				if ctx.Err() != nil {
					return // cut by the end of the measurement, not by the app
				}
				if n < warmup*len(destinos) {
					continue
				}
				mu.Lock()
				out[i].Samples++
				if err != nil {
					out[i].Errors++
					out[i].Error = err.Error()
				} else {
					times[i] = append(times[i], ms)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	for i := range out {
		slices.Sort(times[i])
		out[i].P50, out[i].P95 = percentil(times[i], 50), percentil(times[i], 95)
	}
	return out
}

func pedir(ctx context.Context, c *http.Client, d Destino) (float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.Base+d.Path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "rendimiento-velocidad/1")
	if d.Host != "" {
		// As the ingress sends it, so the app does not answer with a
		// redirect to https or refuse the name.
		req.Host = d.Host
		req.Header.Set("X-Forwarded-Proto", "https")
	}
	start := time.Now()
	resp, err := c.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return 0, errors.New("timed out")
		}
		return 0, errors.New("no answer")
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody)); err != nil {
		return 0, errors.New("the answer was cut")
	}
	ms := float64(time.Since(start).Microseconds()) / 1000
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return ms, nil
}

// percentil is the pth percentile of sorted (0 with none), to a tenth.
func percentil(sorted []float64, p int) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(math.Ceil(float64(p)/100*float64(len(sorted)))) - 1
	return math.Round(sorted[max(i, 0)]*10) / 10
}

// What a path's time says beside the default branch's (Comparacion.State).
const (
	Lenta  = "slower"  // past what the default branch varies by itself
	Igual  = "same"    // not past it
	NoSabe = "unknown" // the default branch was measured too few times
	Pocas  = "few"     // the copy answered well too few times
	Fallo  = "failed"  // the copy never answered well
	Nueva  = "new"     // the default branch does not answer this path
)

// Comparacion is a path's time in a copy beside the default branch's: From
// and To are the least and the most its typical time (the median) was in
// Main measurements.
type Comparacion struct {
	Medida
	State string  `json:"state"`
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Main  int     `json:"main"`
}

// Comparar says how m is beside the default branch's measurements of the
// same path. The branch is slower only when it is past the slowest of them
// by more than they differ among themselves: just past it happens by chance
// one time in six with five measurements.
func Comparar(m Medida, principal []Medida) Comparacion {
	c := Comparacion{Medida: m}
	for _, p := range principal {
		if p.Good() < MinAnswers {
			continue
		}
		if c.Main == 0 || p.P50 < c.From {
			c.From = p.P50
		}
		c.To = max(c.To, p.P50)
		c.Main++
	}
	switch {
	case m.Good() == 0:
		c.State = Fallo
	case m.Good() < MinAnswers:
		c.State = Pocas
	case c.Main == 0 && len(principal) > 0:
		c.State = Nueva
	case c.Main < MinMain:
		c.State = NoSabe
	case m.P50 > c.To+max(c.To-c.From, minMargin):
		c.State = Lenta
	default:
		c.State = Igual
	}
	return c
}
