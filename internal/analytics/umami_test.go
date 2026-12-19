package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeUmami answers like Umami v3 for one view-only user in one team.
func fakeUmami(t *testing.T, logins *atomic.Int32) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["username"] != "rendimiento" || in["password"] != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		n := logins.Add(1)
		reply(w, map[string]any{"token": "tok" + string(rune('0'+n))})
	})
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			// The first token "expires" so the client must sign in again.
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer tok") || r.Header.Get("Authorization") == "Bearer tok1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /api/me/websites", authed(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"data": []any{}, "count": 0})
	}))
	mux.HandleFunc("GET /api/me/teams", authed(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"data": []any{map[string]any{"id": "team1", "name": "rendimiento"}}})
	}))
	mux.HandleFunc("GET /api/teams/team1/websites", authed(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"data": []any{
			map[string]any{"id": "w2", "name": "Shop", "domain": "https://www.shop.example.com/"},
			map[string]any{"id": "w1", "name": "Blog", "domain": "blog.example.com"},
		}})
	}))
	mux.HandleFunc("GET /api/websites/w1/stats", authed(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("startAt") == "" || r.URL.Query().Get("timezone") != "America/Mexico_City" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// bigint columns may come as strings
		reply(w, map[string]any{"pageviews": "120", "visitors": 40, "visits": 50, "bounces": 20, "totaltime": 3000,
			"comparison": map[string]any{"pageviews": 60, "visitors": 30, "visits": 35, "bounces": 10, "totaltime": 1000}})
	}))
	mux.HandleFunc("GET /api/websites/w1/pageviews", authed(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("unit") != "day" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply(w, map[string]any{
			"pageviews": []any{map[string]any{"x": "2026-10-05 00:00:00", "y": 70}, map[string]any{"x": "2026-10-06 00:00:00", "y": 50}},
			"sessions":  []any{map[string]any{"x": "2026-10-06 00:00:00", "y": 40}},
		})
	}))
	mux.HandleFunc("GET /api/websites/w1/metrics", authed(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("type") {
		case "path":
			reply(w, []any{map[string]any{"x": "/", "y": 90}, map[string]any{"x": "/about", "y": 30}})
		case "referrer":
			reply(w, []any{map[string]any{"x": "google.com", "y": 12}})
		case "country":
			reply(w, []any{map[string]any{"x": "MX", "y": 30}})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	mux.HandleFunc("GET /api/websites/w1/sessions", authed(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pageSize") == "" || r.URL.Query().Get("startAt") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply(w, map[string]any{"count": 2, "page": 1, "pageSize": 50, "data": []any{
			map[string]any{"id": "s1", "country": "MX", "city": "Cotija", "browser": "firefox", "os": "Linux", "device": "desktop",
				"firstAt": "2026-10-06T10:00:00Z", "lastAt": "2026-10-06T10:05:00Z", "visits": 1, "views": "3"},
			map[string]any{"id": "s2", "country": "US", "city": "Austin", "browser": "safari", "os": "iOS", "device": "mobile",
				"firstAt": "2026-10-06 12:00:00.000", "lastAt": "2026-10-06 12:01:30.000", "visits": 1, "views": 1},
		}})
	}))
	mux.HandleFunc("GET /api/websites/w1/sessions/s1/activity", authed(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("endAt") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply(w, []any{ // newest first, like Umami
			map[string]any{"createdAt": "2026-10-06T10:05:00Z", "urlPath": "/pedido", "eventType": 2, "eventName": "comprar"},
			map[string]any{"createdAt": "2026-10-06T10:02:00Z", "urlPath": "/pasteles", "eventType": 1},
			map[string]any{"createdAt": "2026-10-06T10:00:00Z", "urlPath": "/", "referrerDomain": "google.com", "eventType": 1},
		})
	}))
	mux.HandleFunc("GET /api/websites/w1/active", authed(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"visitors": 3})
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestUmamiReport(t *testing.T) {
	var logins atomic.Int32
	srv := fakeUmami(t, &logins)
	u := &Umami{URL: srv.URL, Username: "rendimiento", Password: "pw"}
	ctx := context.Background()

	sites, err := u.Websites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 2 || sites[0].Name != "Blog" || logins.Load() != 2 {
		t.Fatalf("websites %+v after %d logins; want Blog first and a second login after the expired token", sites, logins.Load())
	}
	m := Match(sites, []string{"shop.example.com", "Blog.Example.com", "other.example.com"})
	if len(m) != 2 {
		t.Fatalf("match = %+v, want both sites (www., scheme and case ignored)", m)
	}

	tz, _ := time.LoadLocation("America/Mexico_City")
	to := time.Date(2026, 10, 6, 15, 0, 0, 0, tz)
	r, err := u.Report(ctx, sites[0], Period{From: to.AddDate(0, 0, -2), To: to, Unit: "day", TZ: tz})
	if err != nil {
		t.Fatal(err)
	}
	if r.Current.Pageviews != 120 || r.Previous.Visitors != 30 || r.Active != 3 {
		t.Errorf("stats %+v / %+v active %d", r.Current, r.Previous, r.Active)
	}
	if len(r.Pageviews) != 3 || r.Pageviews[0].N != 0 || r.Pageviews[1].N != 70 || r.Pageviews[2].N != 50 {
		t.Errorf("pageviews %+v, want 3 days with the gap filled", r.Pageviews)
	}
	if len(r.Visitors) != 3 || r.Visitors[2].N != 40 {
		t.Errorf("visitors %+v", r.Visitors)
	}
	if len(r.Paths) != 2 || r.Paths[0].Value != "/" || r.Referrers[0].N != 12 || r.Countries[0].Value != "MX" {
		t.Errorf("tops %+v %+v %+v", r.Paths, r.Referrers, r.Countries)
	}
	if len(r.Sessions) != 2 || r.Sessions[0].ID != "s2" || r.Sessions[1].Views != 3 || r.Sessions[1].City != "Cotija" ||
		!r.Sessions[0].LastAt.Equal(time.Date(2026, 10, 6, 12, 1, 30, 0, time.UTC)) {
		t.Errorf("sessions %+v, want the newest first, times read in both formats", r.Sessions)
	}
	steps, err := u.Activity(ctx, sites[0], "s1", to.AddDate(0, 0, -1), to)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 3 || steps[0].Path != "/" || steps[0].Referrer != "google.com" || steps[2].Event != "comprar" || steps[1].Event != "" {
		t.Errorf("activity %+v, want oldest first, the event named", steps)
	}

	bad := &Umami{URL: srv.URL, Username: "rendimiento", Password: "wrong"}
	if _, err := bad.Websites(ctx); !errors.Is(err, ErrAuth) {
		t.Errorf("wrong password: err = %v, want ErrAuth", err)
	}
	// A user changed on the Environment page: the same client signs in
	// with it from then on.
	if err := bad.SignIn(ctx); !errors.Is(err, ErrAuth) {
		t.Errorf("SignIn with a wrong password: %v", err)
	}
	bad.SetLogin("rendimiento", "pw")
	if err := bad.SignIn(ctx); err != nil {
		t.Errorf("SignIn after SetLogin: %v", err)
	}
}

func TestHost(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.Example.com:443/path": "example.com",
		"example.com.":                     "example.com",
		"  shop.example.com ":              "shop.example.com",
	} {
		if got := Host(in); got != want {
			t.Errorf("Host(%q) = %q, want %q", in, got, want)
		}
	}
}

// A period that ends now keeps its cache key as the clock moves ("today"
// grows, "the last 7 days" slides), and periods of other lengths differ.
func TestReportKey(t *testing.T) {
	tz := time.FixedZone("CST", -6*3600)
	w := Website{ID: "w1"}
	now := time.Date(2026, 11, 17, 10, 30, 0, 0, tz)
	midnight := time.Date(2026, 11, 17, 0, 0, 0, 0, tz)
	today := func(now time.Time) Period { return Period{From: midnight, To: now, Unit: "hour", TZ: tz} }
	rolling := func(now time.Time, d time.Duration, unit string) Period {
		return Period{From: now.Add(-d), To: now, Unit: unit, TZ: tz}
	}
	later := now.Add(7 * time.Minute)
	if a, b := reportKey(w, today(now), now), reportKey(w, today(later), later); a != b {
		t.Errorf("today moved: %s, %s", a, b)
	}
	if a, b := reportKey(w, rolling(now, 7*24*time.Hour, "day"), now), reportKey(w, rolling(later, 7*24*time.Hour, "day"), later); a != b {
		t.Errorf("7d moved: %s, %s", a, b)
	}
	keys := map[string]string{}
	for name, p := range map[string]Period{
		"today":     today(now),
		"24h":       rolling(now, 24*time.Hour, "hour"),
		"7d":        rolling(now, 7*24*time.Hour, "day"),
		"30d":       rolling(now, 30*24*time.Hour, "day"),
		"yesterday": {From: midnight.AddDate(0, 0, -1), To: midnight.Add(-time.Second), Unit: "hour", TZ: tz},
	} {
		k := reportKey(w, p, now)
		if other, ok := keys[k]; ok {
			t.Errorf("%s and %s share the key %s", name, other, k)
		}
		keys[k] = name
	}
}

// An app's page asks only for its totals and its chart: two of Umami's
// queries, not a report's eight, kept apart from the Visits tab's report.
// What is kept stays as long as it may still be shown.
func TestUmamiSummary(t *testing.T) {
	var logins atomic.Int32
	inner := fakeUmami(t, &logins)
	var mu sync.Mutex
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path+" "+r.URL.Query().Get("type")]++
		mu.Unlock()
		inner.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	u := &Umami{URL: srv.URL, Username: "rendimiento", Password: "pw"}
	ctx := context.Background()
	tz, _ := time.LoadLocation("America/Mexico_City")
	to := time.Date(2026, 10, 6, 15, 0, 0, 0, tz)
	p := Period{From: to.AddDate(0, 0, -2), To: to, Unit: "day", TZ: tz}
	w := Website{ID: "w1", Name: "Blog", Domain: "blog.example.com"}
	asked := func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]int{}
		for k, v := range hits {
			if !strings.HasPrefix(k, "/api/auth/") {
				out[k] = v
			}
		}
		return out
	}

	// Signed in first (the fake's first token expires), so each query below
	// is asked once.
	if _, err := u.Websites(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	clear(hits)
	mu.Unlock()

	s, err := u.Summary(ctx, w, p)
	if err != nil {
		t.Fatal(err)
	}
	if s.Current.Pageviews != 120 || s.Previous.Visitors != 30 || len(s.Pageviews) != 3 || s.Pageviews[1].N != 70 || s.Visitors[2].N != 40 {
		t.Errorf("summary %+v, want the totals, the period before and the series", s)
	}
	if s.Paths == nil || len(s.Paths) != 0 || s.Sessions == nil || len(s.Sessions) != 0 || s.Active != 0 {
		t.Errorf("summary tops %v, sessions %v, active %d: want empty lists (never null) and nothing else read", s.Paths, s.Sessions, s.Active)
	}
	want := map[string]int{"/api/websites/w1/stats ": 1, "/api/websites/w1/pageviews ": 1}
	if got := asked(); len(got) != len(want) || got["/api/websites/w1/stats "] != 1 || got["/api/websites/w1/pageviews "] != 1 {
		t.Fatalf("a summary asked Umami %v, want only %v", got, want)
	}
	if _, err := u.Summary(ctx, w, p); err != nil {
		t.Fatal(err)
	}
	if got := asked(); got["/api/websites/w1/stats "] != 1 {
		t.Errorf("a second summary asked Umami again: %v", got)
	}
	// The Visits tab's report is the whole one, read on its own.
	r, err := u.Report(ctx, w, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Paths) != 2 || len(r.Sessions) != 2 || r.Active != 3 {
		t.Errorf("report after a summary %+v, want the whole report", r)
	}
	if got := asked(); got["/api/websites/w1/sessions "] != 1 || got["/api/websites/w1/metrics path"] != 1 || got["/api/websites/w1/active "] != 1 {
		t.Errorf("the report asked Umami %v", got)
	}
	if u.cache.Keep != staleFor {
		t.Errorf("kept answers are dropped after %v unused, want %v (as long as they may be shown)", u.cache.Keep, staleFor)
	}
}

func TestTotalsKeepDifferentCalendarDays(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int32{"visits": calls.Add(1)})
	}))
	defer s.Close()
	u := &Umami{URL: s.URL, token: "test"}
	for _, day := range []int{1, 2, 1} {
		from := time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC)
		got, _, err := u.Totals(context.Background(), Website{ID: "w"}, from, from.AddDate(0, 0, 1).Add(-time.Millisecond))
		if err != nil || got.Visits != int64(day) {
			t.Fatalf("day %d: %+v %v", day, got, err)
		}
	}
}
