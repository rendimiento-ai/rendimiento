package pipeline

import (
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/espejos"
)

// Each step gets the mirrors its own way; what it sets itself wins, and the
// spec's maps are not changed.
func TestConEspejos(t *testing.T) {
	e := espejos.Espejos{NPM: "http://npm.example.lan", Maven: "http://maven.example.lan"}
	own := map[string]string{"NPM_CONFIG_REGISTRY": "http://mio.example.lan"}
	test := conEspejos(Step{ID: "web:test", Kind: KindTest, Command: "mvn test", Env: own}, e)
	if test.Env["NPM_CONFIG_REGISTRY"] != "http://mio.example.lan" || test.Env["YARN_REGISTRY"] != "http://npm.example.lan" {
		t.Errorf("test env: %v", test.Env)
	}
	if !strings.HasPrefix(test.Command, "printf") || !strings.HasSuffix(test.Command, "; mvn test") {
		t.Errorf("test command: %q", test.Command)
	}
	if len(own) != 1 {
		t.Errorf("the spec's map changed: %v", own)
	}
	mine := conEspejos(Step{ID: "t:task", Kind: KindTask, Command: "mvn test", Env: map[string]string{"MAVEN_ARGS": "-s mio.xml"}}, e)
	if mine.Command != "mvn test" {
		t.Errorf("a task with its own MAVEN_ARGS: %q", mine.Command)
	}
	build := conEspejos(Step{ID: "web:build", Kind: KindBuild, BuildArgs: map[string]string{"NODE_ENV": "production"}}, e)
	if build.BuildArgs["NPM_CONFIG_REGISTRY"] != "http://npm.example.lan" || build.BuildArgs["RENDIMIENTO_MAVEN_MIRROR"] != "http://maven.example.lan" ||
		build.BuildArgs["NODE_ENV"] != "production" || build.BuildArgs["MAVEN_ARGS"] != "" {
		t.Errorf("build args: %v", build.BuildArgs)
	}
	if s := conEspejos(Step{ID: "x:test", Kind: KindTest, Command: "go test"}, espejos.Espejos{}); s.Env != nil || s.Command != "go test" {
		t.Errorf("no mirrors: %+v", s)
	}
}
