package platform

import (
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func TestReusableBuilds(t *testing.T) {
	sp := spec.Spec{Services: []spec.Service{{Name: "docs", Path: "docs"}},
		Builds: []spec.ImageBuild{{Name: "platform", Path: "cmd"}, {Name: "tool", Path: "tool"}}}
	prev := &store.Release{Number: 3, Images: map[string]string{
		"docs": "r/docs@sha256:1", "build:platform": "r/platform@sha256:2", "build:tool": "r/tool@sha256:3"}}
	reuse, _ := reusable(sp, []string{"cmd/main.go"}, prev)
	if reuse["build:platform"] != "" || reuse["build:tool"] != "r/tool@sha256:3" || reuse["docs"] != "r/docs@sha256:1" {
		t.Fatalf("reuse = %v", reuse)
	}
}

// A path written ./api (as a spec read before paths were tidied keeps it)
// is api: a change under it builds again instead of reusing the old image,
// and so does a change under a watch path written ./shared/.
func TestReusableDotPaths(t *testing.T) {
	sp := spec.Spec{
		Services: []spec.Service{{Name: "api", Path: "./api", Watch: []string{"./shared/"}}, {Name: "web", Path: "web/./"}},
		Tasks:    []spec.Task{{Name: "lint", Path: "./api/", Stage: spec.StageBuild, When: spec.TaskOnAlways}},
	}
	prev := &store.Release{Number: 7, Images: map[string]string{"api": "r/api@sha256:1", "web": "r/web@sha256:2"}}
	for _, c := range []struct {
		file           string
		api, web, lint bool // reused or skipped
	}{
		{"api/main.go", false, true, false},
		{"shared/util.go", false, true, true},
		{"web/index.html", true, false, true},
	} {
		reuse, _ := reusable(sp, []string{c.file}, prev)
		skip := skippedTasks(sp, true, []string{c.file}, prev)
		_, lint := skip[pipeline.TaskStepID("lint")]
		if (reuse["api"] != "") != c.api || (reuse["web"] != "") != c.web || lint != c.lint {
			t.Errorf("%s: reuse = %v, skip = %v", c.file, reuse, skip)
		}
	}
}
