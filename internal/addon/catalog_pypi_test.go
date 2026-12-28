package addon

import (
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// The PyPI mirror writes no password anywhere, lets nobody change it, and
// keeps its packages on a volume where the form's fields put them.
func TestDevpiValues(t *testing.T) {
	type contenedor struct {
		Args []string
		Env  map[string]string
	}
	var v struct {
		DefaultPodOptions struct {
			SecurityContext struct{ RunAsNonRoot bool }
		}
		Controllers map[string]struct{ Containers map[string]contenedor }
		Service     map[string]struct {
			Ports map[string]struct{ Port int }
		}
		Persistence map[string]struct {
			Type, Size   string
			GlobalMounts []struct{ Path string }
		}
	}
	if err := yaml.Unmarshal([]byte(devpiValues), &v); err != nil {
		t.Fatal(err)
	}
	c := v.Controllers["main"].Containers["main"]
	if len(c.Args) != 1 || !strings.Contains(c.Args[0], "/dev/urandom") || !strings.Contains(c.Args[0], "--restrict-modify=root") {
		t.Errorf("args %q: want a random administrator's password and no changes by others", c.Args)
	}
	if set, start := strings.Index(c.Args[0], "mirror_no_project_list=True"), strings.Index(c.Args[0], "exec devpi-server"); set < 0 || set > start {
		t.Errorf("args %q: want the mirror told not to read PyPI's whole list before it starts", c.Args)
	}
	if _, ok := c.Env["DEVPI_PASSWORD"]; ok {
		t.Error("a password is written in the values")
	}
	if !v.DefaultPodOptions.SecurityContext.RunAsNonRoot {
		t.Error("it runs as root")
	}
	d := v.Persistence["data"]
	if d.Type != "persistentVolumeClaim" || len(d.GlobalMounts) != 1 || d.GlobalMounts[0].Path != "/devpi/server" {
		t.Errorf("data %+v: want a volume at /devpi/server", d)
	}
	if v.Service["main"].Ports["http"].Port != 3141 {
		t.Errorf("service %+v: want port 3141, the one in the notes", v.Service)
	}
	for _, e := range Catalog {
		if e.ID != "espejo-pypi" {
			continue
		}
		if e.Fields[0].Default != d.Size {
			t.Errorf("the form says %v and the values %s", e.Fields[0].Default, d.Size)
		}
		return
	}
	t.Error("espejo-pypi is not in the catalog")
}
