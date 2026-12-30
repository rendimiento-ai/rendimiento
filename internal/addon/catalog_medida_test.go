package addon

import (
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"
)

// Every mirror says what it needs, and it is little: one that asks for
// nothing starves on a busy node and is restarted in the middle of a
// download; one that asks for a whole core, as Reposilite's chart does,
// keeps the steps of two out of a node of four. A new mirror has to say it.
func TestMirrorsAskForLittleAndForSomething(t *testing.T) {
	type recursos struct {
		Requests, Limits map[string]string
	}
	n := 0
	for _, e := range Catalog {
		if e.Category != "mirrors" {
			continue
		}
		n++
		var v struct {
			Resources   recursos
			Controllers map[string]struct {
				Containers map[string]struct{ Resources recursos }
			}
		}
		if err := yaml.Unmarshal([]byte(e.Values), &v); err != nil {
			t.Fatalf("%s: %v", e.ID, err)
		}
		r := v.Resources
		if c, ok := v.Controllers["main"].Containers["main"]; ok {
			r = c.Resources
		}
		cpu, err := resource.ParseQuantity(r.Requests["cpu"])
		if err != nil || cpu.IsZero() || cpu.MilliValue() > 100 {
			t.Errorf("%s asks for cpu %q: want something, and at most 100m", e.ID, r.Requests["cpu"])
		}
		mem, err := resource.ParseQuantity(r.Requests["memory"])
		if err != nil || mem.IsZero() || mem.Cmp(resource.MustParse("512Mi")) > 0 {
			t.Errorf("%s asks for memory %q: want something, and at most 512Mi", e.ID, r.Requests["memory"])
		}
		if l, ok := r.Limits["memory"]; ok {
			if q, err := resource.ParseQuantity(l); err != nil || q.Cmp(mem) < 0 {
				t.Errorf("%s: memory limit %q under what it asks for (%s)", e.ID, l, mem.String())
			}
		}
	}
	if n < 5 {
		t.Errorf("%d mirrors in the catalog, want the five", n)
	}
}
