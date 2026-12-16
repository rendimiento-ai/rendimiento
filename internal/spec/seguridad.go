package spec

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// Security changes what the platform puts in front of every app with an
// address (encargo 166, decision 303): security headers on each response,
// and a limit of requests per visitor's IP. Nothing here is needed: an app
// gets them all by default, and each change says why, like a hold.
type Security struct {
	// Headers changes or removes a header the platform adds, by its name
	// (Content-Security-Policy, Strict-Transport-Security, ...).
	Headers map[string]HeaderRule `json:"headers,omitempty"`
	// RateLimit changes or turns off the limit of requests per IP.
	RateLimit *RateLimitRule `json:"rateLimit,omitempty"`
}

// HeaderRule is the app's own value of a header, or removed: the platform does
// not add it. Why is required.
type HeaderRule struct {
	Value  string `json:"value,omitempty"`
	Remove bool   `json:"remove,omitempty"`
	Why    string `json:"why"`
}

// RateLimitRule is the app's own limit, in requests per second from one
// IP, or off. Why is required.
type RateLimitRule struct {
	RPS    int    `json:"rps,omitempty"`
	Remove bool   `json:"remove,omitempty"`
	Why    string `json:"why"`
}

// DefaultHeaders are the security headers every app gets: conservative
// enough not to break an app. A full Content-Security-Policy (script-src
// and the rest) is the app's own: the base one only keeps others from
// framing it and closes plugins and <base> tricks.
var DefaultHeaders = map[string]string{
	"Strict-Transport-Security": "max-age=31536000; includeSubDomains",
	"X-Content-Type-Options":    "nosniff",
	"X-Frame-Options":           "SAMEORIGIN",
	"Referrer-Policy":           "strict-origin-when-cross-origin",
	"Permissions-Policy":        "camera=(self), microphone=(self), geolocation=(self), payment=(self), usb=()",
	"Content-Security-Policy":   "frame-ancestors 'self'; object-src 'none'; base-uri 'self'",
}

// HSTS is the one header only sent over HTTPS.
const HSTS = "Strict-Transport-Security"

// DefaultRateLimit is the requests per second one IP may make to an app
// (bursts up to five times as many): generous, it stops a flood, not a
// person.
const DefaultRateLimit = 50

// SecurityHeaders are the headers the platform adds to the app's responses,
// with the app's changes; HSTS only with https.
func (s *Spec) SecurityHeaders(https bool) map[string]string {
	out := map[string]string{}
	for k, v := range DefaultHeaders {
		out[k] = v
	}
	if s.Security != nil {
		for k, r := range s.Security.Headers {
			k = http.CanonicalHeaderKey(k)
			if r.Remove {
				delete(out, k)
			} else {
				out[k] = r.Value
			}
		}
	}
	if !https {
		delete(out, HSTS)
	}
	return out
}

// HeaderRemoved says whether the app turned the platform's header off.
func (s *Spec) HeaderRemoved(name string) bool {
	if s.Security == nil {
		return false
	}
	for k, r := range s.Security.Headers {
		if http.CanonicalHeaderKey(k) == http.CanonicalHeaderKey(name) {
			return r.Remove
		}
	}
	return false
}

// RateLimit is the requests per second one IP may make, 0 when off.
func (s *Spec) RateLimit() int {
	if s.Security == nil || s.Security.RateLimit == nil {
		return DefaultRateLimit
	}
	if s.Security.RateLimit.Remove {
		return 0
	}
	return s.Security.RateLimit.RPS
}

func (s *Spec) validateSecurity() []error {
	if s.Security == nil {
		return nil
	}
	var errs []error
	seen := map[string]bool{}
	for k, r := range s.Security.Headers {
		name := http.CanonicalHeaderKey(k)
		p := fmt.Sprintf("security.headers[%q]", k)
		if _, ok := DefaultHeaders[name]; !ok {
			errs = append(errs, fmt.Errorf("%s: only the headers the platform adds can be changed (%s)", p, strings.Join(headerNames(), ", ")))
		}
		if seen[name] {
			errs = append(errs, fmt.Errorf("%s is repeated", p))
		}
		seen[name] = true
		if strings.TrimSpace(r.Why) == "" {
			errs = append(errs, fmt.Errorf("%s.why: say why it changes", p))
		}
		if r.Remove == (strings.TrimSpace(r.Value) != "") {
			errs = append(errs, fmt.Errorf("%s: give either a value or remove: true", p))
		}
		if strings.ContainsAny(r.Value, "\r\n") || len(r.Value) > 2048 {
			errs = append(errs, fmt.Errorf("%s.value must be one line of up to 2048 characters", p))
		}
	}
	if r := s.Security.RateLimit; r != nil {
		if strings.TrimSpace(r.Why) == "" {
			errs = append(errs, fmt.Errorf("security.rateLimit.why: say why it changes"))
		}
		if r.Remove == (r.RPS != 0) || r.RPS < 0 || r.RPS > 100000 {
			errs = append(errs, fmt.Errorf("security.rateLimit: give either rps (1 to 100000) or remove: true"))
		}
	}
	return errs
}

func headerNames() []string {
	var out []string
	for k := range DefaultHeaders {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
