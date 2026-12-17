package pipeline

import (
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// A step with mode: manual is on request, and so is one that waits for it
// (encargo 173); a build never depends on a test, so it never is.
func TestPlanAPedido(t *testing.T) {
	sp, err := spec.Parse([]byte(`services:
  - name: web
    path: web
    test: {image: node:20, command: npm test, mode: manual}
tasks:
  - {name: carga, image: node:20, command: npm run carga, mode: manual}
  - {name: informe, image: alpine:3, command: echo listo, after: [carga]}
  - {name: e2e, image: node:20, command: npm run e2e, after: [web]}
  - {name: lint, image: node:20, command: npm run lint}
`))
	if err != nil {
		t.Fatal(err)
	}
	var on []string
	for _, st := range Plan("app", "reg", *sp) {
		if st.APedido {
			on = append(on, st.ID)
		}
	}
	if got := strings.Join(on, ","); got != "web:test,carga:task,informe:task,e2e:task" {
		t.Fatalf("on request: %s", got)
	}
}
