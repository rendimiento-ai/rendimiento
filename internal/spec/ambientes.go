package spec

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Environments (encargo 158, GitOps 2/7) are where a version goes before
// production, in order: a push to the default branch deploys to the first
// one, and promoting takes that same version (its images, by digest, never
// built again) to the next. Production is the last one and always exists;
// without environments a push deploys to production, as it always has.
//
// An environment runs like a lasting copy of the app: in a namespace of its
// own, <app>-<name>, with a database and cache of its own, reading its
// app's variant of each secret (X-<name> for X, never production's X), at
// its own hosts (each host's first label gets -<name>).

// Production is the name of the last environment, which is always there.
const Production = "produccion"

// MaxEnvironments is how many environments an app may have before
// production.
const MaxEnvironments = 3

// Environment is one environment before production. In rendimiento.yaml it
// is its name alone ("pruebas") or a block with the settings it changes.
type Environment struct {
	// Name is a lowercase DNS label, up to 20 characters: the
	// environment's namespace is <app>-<name>.
	Name string `json:"name"`
	// Domain, when set, is the first service's host here, in place of
	// <its first label>-<name>.<the rest>.
	Domain string `json:"domain,omitempty"`
	// Replicas runs each service with this many replicas (default 1).
	Replicas int `json:"replicas,omitempty"`
	// Size runs each service at this size, with its whole requests
	// (default: the service's own size, asking for a quarter of its
	// requests, as a copy does).
	Size Size `json:"size,omitempty"`
	// Server runs the environment on a server of one's own, over SSH, as
	// containers of its Docker (encargo 163): the name it has on the
	// Environment page's servers. "" runs it where the platform runs its
	// apps. Its destino.yaml says `servidor: <name>`.
	Server string `json:"server,omitempty"`
}

// UnmarshalJSON reads an environment written as its name alone, or as a
// block.
func (e *Environment) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err == nil {
		*e = Environment{Name: name}
		return nil
	}
	type plain Environment
	var p plain
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return err
	}
	*e = Environment(p)
	return nil
}

// isProduction says whether name is production's (in Spanish or English).
func isProduction(name string) bool { return name == Production || name == "production" }

// Before are the environments before production, in order (none: a push
// deploys to production).
func (s Spec) Before() []Environment {
	var out []Environment
	for _, e := range s.Environments {
		if !isProduction(e.Name) {
			out = append(out, e)
		}
	}
	return out
}

// EnvironmentNames are the app's environments in order, production last.
func (s Spec) EnvironmentNames() []string {
	var out []string
	for _, e := range s.Before() {
		out = append(out, e.Name)
	}
	return append(out, Production)
}

// FirstEnvironment is where a push to the default branch deploys: the first
// environment before production ("" when there is none: production).
func (s Spec) FirstEnvironment() string {
	if b := s.Before(); len(b) > 0 {
		return b[0].Name
	}
	return ""
}

// NextEnvironment is where a version in environment name goes when it is
// promoted (Production after the last one; "" for production, or a name the
// app does not have).
func (s Spec) NextEnvironment(name string) string {
	names := s.EnvironmentNames()
	for i, n := range names[:len(names)-1] {
		if n == name {
			return names[i+1]
		}
	}
	return ""
}

// EnvironmentNamed is the environment before production called name.
func (s Spec) EnvironmentNamed(name string) (Environment, bool) {
	for _, e := range s.Before() {
		if e.Name == name {
			return e, true
		}
	}
	return Environment{}, false
}

// EnvironmentHost is host in environment name (a route's path is kept): its
// first label gets -<name>, as a copy's gets -pr-<number> (PreviewHost).
func EnvironmentHost(name, host string) string { return copyHost(name, host) }

// EnvironmentOf is the spec an environment runs: the app's, as a lasting
// copy (copyOf: one replica, a quarter of the requests, no scheduled jobs,
// no previews, no watch after release, its own hosts), with the
// environment's settings on top.
func EnvironmentOf(s Spec, e Environment) Spec {
	first := ""
	for _, svc := range s.Services {
		if svc.Domain != "" {
			first = svc.Domain
			break
		}
	}
	host := func(h string) string {
		name, path, cut := strings.Cut(h, "/")
		if e.Domain != "" && name == first {
			if cut {
				return e.Domain + "/" + path
			}
			return e.Domain
		}
		return EnvironmentHost(e.Name, h)
	}
	out := copyOf(s, host)
	out.Environments = nil
	for i, svc := range out.Services {
		if e.Replicas > 0 {
			svc.Replicas = e.Replicas
		}
		if e.Size != "" {
			svc.Size, svc.Resources = e.Size, s.Services[i].Resources
		}
		out.Services[i] = svc
	}
	return out
}

// copyLabel is a copy's name in a namespace or host: pr-7, seco-1802.
var copyLabel = regexp.MustCompile(`^(pr|seco)-[0-9]+$`)

// validateEnvironments checks the environments block.
func (s *Spec) validateEnvironments() []error {
	if len(s.Environments) == 0 {
		return nil
	}
	var errs []error
	seen := map[string]bool{}
	before := 0
	first := ""
	for _, svc := range s.Services {
		if svc.Domain != "" {
			first = svc.Domain
			break
		}
	}
	for i, e := range s.Environments {
		p := fmt.Sprintf("environments[%d]", i)
		if isProduction(e.Name) {
			if i != len(s.Environments)-1 {
				errs = append(errs, fmt.Errorf("%s: %s is always the last environment", p, e.Name))
			}
			if e.Domain != "" || e.Replicas != 0 || e.Size != "" || e.Server != "" {
				errs = append(errs, fmt.Errorf("%s: production runs as its services say; its settings go on them", p))
			}
			continue
		}
		before++
		switch {
		case !dnsLabel.MatchString(e.Name) || len(e.Name) > 20:
			errs = append(errs, fmt.Errorf("%s.name %q must be a lowercase DNS label of up to 20 characters", p, e.Name))
		case copyLabel.MatchString(e.Name):
			errs = append(errs, fmt.Errorf("%s.name %q is how a copy is named (pr-<number>, seco-<run>): choose another", p, e.Name))
		case seen[e.Name]:
			errs = append(errs, fmt.Errorf("%s.name %q is duplicated", p, e.Name))
		}
		seen[e.Name] = true
		if e.Replicas < 0 || e.Replicas > 10 {
			errs = append(errs, fmt.Errorf("%s.replicas must be 0 (one) to 10", p))
		}
		if _, ok := sizes[e.Size]; e.Size != "" && !ok {
			errs = append(errs, fmt.Errorf("%s.size %q must be small, medium or large", p, e.Size))
		}
		if e.Server != "" && (!dnsLabel.MatchString(e.Server) || len(e.Server) > 40) {
			errs = append(errs, fmt.Errorf("%s.server %q must be the name of a server on the Environment page: a lowercase DNS label of up to 40 characters", p, e.Server))
		}
		if e.Domain != "" {
			switch {
			case strings.ContainsAny(e.Domain, "/: ") || !strings.Contains(e.Domain, "."):
				errs = append(errs, fmt.Errorf("%s.domain %q must be a host name, like pruebas.example.com", p, e.Domain))
			case first == "":
				errs = append(errs, fmt.Errorf("%s.domain needs a service with a domain to stand in for", p))
			case e.Domain == first:
				errs = append(errs, fmt.Errorf("%s.domain %q is production's", p, e.Domain))
			}
		}
	}
	if before > MaxEnvironments {
		errs = append(errs, fmt.Errorf("environments: up to %d before production", MaxEnvironments))
	}
	if before > 0 && len(s.Services) == 0 {
		errs = append(errs, fmt.Errorf("environments need a service to deploy: a library is only tested"))
	}
	return errs
}
