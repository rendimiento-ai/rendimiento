package spec

import (
	"strings"
	"testing"
)

const conAmbientes = `
services:
  - name: web
    port: 3000
    domain: tienda.example.com
    aliases: [api.example.com]
    replicas: 3
    routes: [api.example.com/v1]
    size: medium
  - name: worker
    size: small
jobs:
  - name: limpieza
    schedule: "0 3 * * *"
    command: [./limpiar]
    service: worker
environments:
  - pruebas
  - name: ensayo
    domain: ensayo.example.com
    replicas: 2
    size: large
`

func TestEnvironmentsInOrder(t *testing.T) {
	s, err := Parse([]byte(conAmbientes))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.EnvironmentNames(), ","); got != "pruebas,ensayo,produccion" {
		t.Fatalf("EnvironmentNames = %s", got)
	}
	if s.FirstEnvironment() != "pruebas" {
		t.Fatalf("FirstEnvironment = %q", s.FirstEnvironment())
	}
	for from, to := range map[string]string{"pruebas": "ensayo", "ensayo": Production, Production: "", "otro": ""} {
		if got := s.NextEnvironment(from); got != to {
			t.Errorf("NextEnvironment(%s) = %q, want %q", from, got, to)
		}
	}
	plain, err := Parse([]byte("services:\n  - name: web\n    port: 3000\n"))
	if err != nil {
		t.Fatal(err)
	}
	if plain.FirstEnvironment() != "" || strings.Join(plain.EnvironmentNames(), ",") != Production {
		t.Fatalf("an app without environments deploys to production: %q %v", plain.FirstEnvironment(), plain.EnvironmentNames())
	}
}

// An environment runs as a lasting copy at its own hosts, with its settings
// on top; production's spec is left as it was.
func TestEnvironmentOf(t *testing.T) {
	s, err := Parse([]byte(conAmbientes))
	if err != nil {
		t.Fatal(err)
	}
	pruebas, _ := s.EnvironmentNamed("pruebas")
	p := EnvironmentOf(*s, pruebas)
	web := p.Services[0]
	if web.Domain != "tienda-pruebas.example.com" || web.Routes[0] != "api-pruebas.example.com/v1" {
		t.Fatalf("pruebas hosts: %s %v", web.Domain, web.Routes)
	}
	if web.Replicas != 1 || len(p.Jobs) != 0 || len(p.Environments) != 0 || p.Previews != nil {
		t.Fatalf("pruebas is a lasting copy: replicas %d, jobs %d, environments %d", web.Replicas, len(p.Jobs), len(p.Environments))
	}
	if web.Resources == nil || web.Resources.CPU != "25m" {
		t.Fatalf("pruebas asks for a quarter of medium's requests: %+v", web.Resources)
	}

	ensayo, _ := s.EnvironmentNamed("ensayo")
	e := EnvironmentOf(*s, ensayo)
	web = e.Services[0]
	if web.Domain != "ensayo.example.com" || web.Routes[0] != "api-ensayo.example.com/v1" {
		t.Fatalf("ensayo hosts: %s %v", web.Domain, web.Routes)
	}
	if web.Replicas != 2 || web.Size != SizeLarge || web.Resources != nil {
		t.Fatalf("ensayo's settings: replicas %d size %s resources %+v", web.Replicas, web.Size, web.Resources)
	}
	if s.Services[0].Domain != "tienda.example.com" || s.Services[0].Replicas != 3 || len(s.Jobs) != 1 {
		t.Fatal("production's spec changed")
	}
}

func TestEnvironmentsRefused(t *testing.T) {
	for yaml, want := range map[string]string{
		"environments: [pruebas, pruebas]":                              "is duplicated",
		"environments: [a, b, c, d]":                                    "up to 3 before production",
		"environments: [{name: pruebas, domain: tienda.example.com}]":   "is production's",
		"environments: [{name: pruebas, domain: http://x.example.com}]": "must be a host name",
		"environments: [{name: pruebas, size: huge}]":                   "must be small, medium or large",
		"environments: [{name: produccion, replicas: 2}]":               "its settings go on them",
		"environments: [Pruebas]":                                       "lowercase DNS label",
	} {
		_, err := Parse([]byte("services:\n  - name: web\n    port: 3000\n    domain: tienda.example.com\n" + yaml + "\n"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", yaml, err, want)
		}
	}
}
