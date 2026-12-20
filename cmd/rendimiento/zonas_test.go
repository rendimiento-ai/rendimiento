package main

import (
	"go/parser"
	"go/token"
	"testing"
	"time"
)

// The image (alpine/git) has no /usr/share/zoneinfo: without the zones inside
// the binary, the deliveries of Numbers answer «unknown time zone», and the
// hours of a permission rule count in UTC. A machine that runs the tests has
// zones of its own, so the import is looked for too.
func TestLasZonasHorariasVanEnElBinario(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	esta := false
	for _, i := range f.Imports {
		esta = esta || i.Path.Value == `"time/tzdata"`
	}
	if !esta {
		t.Error(`main.go must import _ "time/tzdata"`)
	}
	if _, err := time.LoadLocation("America/Mexico_City"); err != nil {
		t.Error(err)
	}
}
