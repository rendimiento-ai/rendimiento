// Package problems keeps the platform's own warnings and errors for the
// Problems page: a slog handler passes every record on to the real log and
// also queues warnings and errors; a Recorder stores them, folding repeats
// of the same problem into one row with a count.
package problems

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Keep is how long a problem is kept after it last happened.
const Keep = 30 * 24 * time.Hour

// Retried are the problems of work that rendimiento tries again by itself
// (the list it comes with; the Problems page adds to it and takes out, see
// Lista):
// an App the controller reconciles again, a lease it renews, a loop that
// runs again. Such a failure that has not happened for Quiet was retried
// and worked, so it is resolved; if it fails again it opens again. Events
// that happen once (a release rolled back, a login that failed) and those
// a person must fix are not here: they stay open until fixed or dismissed.
var Retried = []string{
	"sync failed", "Reconciler error", "list network policies", // the App controller retries with backoff, at most ~17 minutes apart
	"Error retrieving lease lock", "error retrieving resource lock", // leader election renews every few seconds
	"Failed to watch", // an informer lists and watches again by itself, with backoff (the API server restarting: «apiserver not ready»)
	"Failed to watch",                                          // an informer lists and watches again by itself, with backoff (the API server restarting: «apiserver not ready»)
	"merge: list pull requests", "branch kinds: pull requests", // GitHub is asked again on the next pass
	"addons: sync failed", "claim run", "coder: looking for encargos",
	"live events: listening stopped; retrying", "live events: pruning stored events",
	"could not read the platform's settings; keeping the last ones",
}

// Lista is the list in use: Retried, less the messages taken out on the
// Problems page, plus those added there.
func Lista(sr store.SeReparan) []string {
	fuera := map[string]bool{}
	for _, q := range sr.Quitados {
		fuera[q.Mensaje] = true
	}
	out := []string{}
	visto := map[string]bool{}
	for _, m := range Retried {
		if !fuera[m] && !visto[m] {
			out, visto[m] = append(out, m), true
		}
	}
	for _, a := range sr.Agregados {
		if !visto[a.Mensaje] {
			out, visto[a.Mensaje] = append(out, a.Mensaje), true
		}
	}
	return out
}

// DeSiempre says whether a message is in the list rendimiento comes with.
func DeSiempre(m string) bool { return slices.Contains(Retried, m) }

// ResolverCallados resolves the open problems of the list in use that have
// not happened for Quiet. The list is read each time: a change on the
// Problems page counts from the next pass. If it cannot be read, the
// built-in list is used.
func ResolverCallados(ctx context.Context, st *store.Store) (int64, error) {
	sr, err := st.GetSeReparan(ctx)
	lista := Retried
	if err == nil {
		lista = Lista(sr)
	}
	n, err2 := st.ResolveQuietProblems(ctx, lista, time.Now().Add(-Quiet), ResolvedQuiet)
	if err2 != nil {
		return n, err2
	}
	return n, err
}

// Quiet is how long a retried problem must not happen to count as fixed:
// longer than the controller's longest backoff between retries.
const Quiet = 30 * time.Minute

// ResolvedQuiet is the resolution of a retried problem that went quiet.
const ResolvedQuiet = "it was tried again and has not failed for 30 minutes"

// LogOnly is the key of an attribute that keeps a warning out of the
// Problems page: it stays in the platform's log only. Its value does not
// matter; the log leaves the attribute out.
const LogOnly = "log_only"

// Recorder queues problems from its Handler and stores them in Run.
type Recorder struct {
	ch      chan store.Problem
	dropped atomic.Int64
}

// NewRecorder returns a Recorder that buffers up to 256 problems until Run
// starts storing them; beyond that, problems are counted and dropped rather
// than ever slowing the logging caller.
func NewRecorder() *Recorder { return &Recorder{ch: make(chan store.Problem, 256)} }

// Handler wraps h: every record still goes to h, and warnings and errors
// are also queued for the Problems page.
func (r *Recorder) Handler(h slog.Handler) slog.Handler { return &handler{inner: h, rec: r} }

// Run stores queued problems until ctx ends, and deletes the ones older
// than Keep every hour. log must not be built on Handler, so a failure to
// store a problem is never itself recorded as one.
func (r *Recorder) Run(ctx context.Context, st *store.Store, log *slog.Logger) {
	prune := func() {
		if _, err := st.PruneProblems(ctx, time.Now().Add(-Keep)); err != nil && ctx.Err() == nil {
			log.Warn("problems: could not delete old problems", "err", err)
		}
		// The interface's use is kept 90 days too, pruned on the same hour.
		if err := st.PruneUso(ctx, time.Now().AddDate(0, 0, -store.UsoDias)); err != nil && ctx.Err() == nil {
			log.Warn("problems: could not delete old use of the interface", "err", err)
		}
		// What was seen of failed releases, kept 30 days (store.EvidenceDays).
		if _, err := st.PruneReleaseEvidence(ctx, time.Now().AddDate(0, 0, -store.EvidenceDays)); err != nil && ctx.Err() == nil {
			log.Warn("problems: could not delete old evidence of failed releases", "err", err)
		}
	}
	resolve := func() {
		if _, err := ResolverCallados(ctx, st); err != nil && ctx.Err() == nil {
			log.Warn("problems: could not resolve the quiet ones", "err", err)
		}
	}
	prune()
	resolve()
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	quiet := time.NewTicker(5 * time.Minute)
	defer quiet.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-quiet.C:
			resolve()
		case <-tick.C:
			prune()
			if n := r.dropped.Swap(0); n > 0 {
				log.Warn("problems: some were not recorded (too many at once)", "dropped", n)
			}
		case p := <-r.ch:
			sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := st.RecordProblem(sctx, p); err != nil && ctx.Err() == nil {
				log.Warn("problems: could not record", "message", p.Message, "err", err)
			}
			cancel()
		}
	}
}

// add queues a problem to be saved; when the queue is full it is counted
// as dropped rather than holding up the code that logged it.
func (r *Recorder) add(p store.Problem) {
	select {
	case r.ch <- p:
	default:
		r.dropped.Add(1)
	}
}

type handler struct {
	inner  slog.Handler
	rec    *Recorder
	attrs  []slog.Attr // from WithAttrs, keys already prefixed with their group
	prefix string      // the current group, "a.b."
}

// Enabled is the wrapped handler's.
func (h *handler) Enabled(ctx context.Context, l slog.Level) bool { return h.inner.Enabled(ctx, l) }

// WithAttrs keeps the attributes for problems too.
func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.inner = h.inner.WithAttrs(as)
	c.attrs = append(append([]slog.Attr{}, h.attrs...), prefixed(h.prefix, as)...)
	return &c
}

// WithGroup prefixes later attributes with the group's name, as slog does.
func (h *handler) WithGroup(name string) slog.Handler {
	c := *h
	c.inner = h.inner.WithGroup(name)
	c.prefix = h.prefix + name + "."
	return &c
}

// Handle logs the record as usual and, for warnings and errors, records it
// as a problem on the Problems page.
func (h *handler) Handle(ctx context.Context, rec slog.Record) error {
	err := h.inner.Handle(ctx, rec)
	if rec.Level >= slog.LevelWarn {
		all := append([]slog.Attr{}, h.attrs...)
		rec.Attrs(func(a slog.Attr) bool {
			all = append(all, prefixed(h.prefix, []slog.Attr{a})...)
			return true
		})
		if p, ok := FromRecord(rec.Level, rec.Message, rec.Time, all); ok {
			h.rec.add(p)
		}
	}
	return err
}

// prefixed adds a group prefix to attribute keys.
func prefixed(prefix string, as []slog.Attr) []slog.Attr {
	if prefix == "" {
		return as
	}
	out := make([]slog.Attr, len(as))
	for i, a := range as {
		out[i] = slog.Attr{Key: prefix + a.Key, Value: a.Value}
	}
	return out
}

// FromRecord turns a warning or error into a Problem; ok is false for the
// routine ones that are not worth showing.
func FromRecord(level slog.Level, msg string, at time.Time, attrs []slog.Attr) (store.Problem, bool) {
	p := store.Problem{Level: "WARN", Message: msg, LastAt: at}
	if level >= slog.LevelError {
		p.Level = "ERROR"
	}
	if p.LastAt.IsZero() {
		p.LastAt = time.Now()
	}
	var rest []string
	for _, a := range attrs {
		v := a.Value.Resolve().String()
		switch a.Key {
		case LogOnly:
			return p, false
		case "app":
			p.App = v
		case "component", "controller":
			if p.Component == "" {
				p.Component = v
			}
		case "err", "error":
			p.Detail = v
		default:
			if a.Value.Kind() != slog.KindGroup && a.Value.Kind() != slog.KindAny {
				rest = append(rest, a.Key+"="+v)
			}
		}
	}
	p.Attrs = clip(strings.Join(rest, " "), 500)
	p.Detail = clip(p.Detail, 2000)
	if ignored(p) {
		return p, false
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{p.Level, p.Component, p.App, p.Message, normalize(p.Detail)}, "\x00")))
	p.Fingerprint = hex.EncodeToString(sum[:])
	return p, true
}

// ignored are warnings and errors that are routine or shown elsewhere:
//   - optimistic-concurrency conflicts, which the controllers retry at once;
//   - services going down, which the Reliability tab already tracks as outages;
//   - work stopped because the platform is shutting down.
func ignored(p store.Problem) bool {
	switch {
	case strings.Contains(p.Detail, "the object has been modified"):
		return true
	case p.Component == "uptime" && p.Message == "service down":
		return true
	case p.Detail == context.Canceled.Error():
		return true
	}
	return false
}

// Numbers, hashes and UUIDs differ between repeats of the same problem.
var variable = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|\b[0-9a-f]{7,}\b|\d+`)

// normalize replaces what changes between repeats of a problem (numbers,
// hashes, UUIDs) with #, so repeats count as one.
func normalize(s string) string { return variable.ReplaceAllString(s, "#") }

// clip cuts s to n bytes, saying how much was left out.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + fmt.Sprintf("… (%d more bytes)", len(s)-n)
}
