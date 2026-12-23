package addon

import (
	"encoding/json"
	"testing"

	"sigs.k8s.io/yaml"
)

// The Reposilite chart reads its init containers under deployment: at the
// top level it ignores them without a word, and the mirror starts without
// Maven Central, answering 404 to everything.
func TestReposiliteValuesReachTheChart(t *testing.T) {
	var v struct {
		Env        []struct{ Name, Value string }
		Deployment struct {
			InitContainers []struct {
				Env          []struct{ Name, Value string }
				VolumeMounts []struct{ Name, MountPath string }
			}
		}
	}
	if err := yaml.Unmarshal([]byte(reposiliteValues), &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Deployment.InitContainers) != 1 {
		t.Fatalf("deployment.initContainers: %d, want the one that writes Reposilite's settings", len(v.Deployment.InitContainers))
	}
	ic := v.Deployment.InitContainers[0]
	if len(ic.Env) != 1 || len(ic.VolumeMounts) != 1 || ic.VolumeMounts[0].Name != "data" {
		t.Fatalf("init container: %+v", ic)
	}
	var s struct {
		Maven struct {
			Repositories []struct {
				ID      string
				Proxied []struct{ Reference string }
			}
		}
	}
	if err := json.Unmarshal([]byte(ic.Env[0].Value), &s); err != nil {
		t.Fatal(err)
	}
	r := s.Maven.Repositories
	if len(r) == 0 || r[0].ID != "releases" || len(r[0].Proxied) != 1 || r[0].Proxied[0].Reference != "https://repo.maven.apache.org/maven2/" {
		t.Fatalf("releases does not proxy Maven Central: %+v", r)
	}
}
