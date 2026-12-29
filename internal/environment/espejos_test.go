package environment

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/espejos"
)

func TestCheckEspejos(t *testing.T) {
	var falla error
	c := &Checker{Config: Config{Espejos: func(context.Context) []espejos.Resultado {
		return []espejos.Resultado{
			{Espejo: "npm", Donde: "http://npm.example.lan", Paquete: "is-number/7.0.0"},
			{Espejo: "Maven", Donde: "http://maven.example.lan", Paquete: "a.jar", Err: falla},
			{Espejo: "docker.io", Donde: "zot.example.lan:5000"},
		}
	}}}
	ch := c.checkEspejos(context.Background())
	if ch.Status != OK || ch.Fix != "" || len(ch.Details) != 3 || !strings.Contains(ch.Summary, "3 mirrors") {
		t.Errorf("all serve: %+v", ch)
	}
	falla = errors.New("HTTP 404")
	c.espejos.Forget()
	ch = c.checkEspejos(context.Background())
	if ch.Status != Error || ch.Fix == "" || !strings.Contains(ch.Summary, "1 of 3") || !strings.Contains(ch.Details[1], "HTTP 404") {
		t.Errorf("one does not: %+v", ch)
	}
	// The page has the check only where a mirror is set up.
	con, sin := len(c.checks(&snapshot{})), len((&Checker{}).checks(&snapshot{}))
	if con != sin+1 {
		t.Errorf("%d checks with mirrors, %d without", con, sin)
	}
}
