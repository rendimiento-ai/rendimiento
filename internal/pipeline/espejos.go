package pipeline

import "github.com/rendimiento-ai/rendimiento/internal/espejos"

// conEspejos is a step with the cluster's mirrors (encargo 114): a test or
// task gets its tools' variables (and, with a Maven mirror, the line that
// writes its settings first), a build its build args. What the step sets
// itself wins; the spec's maps are copied, never changed.
func conEspejos(s Step, e espejos.Espejos) Step {
	if !e.Alguno() {
		return s
	}
	merge := func(own, add map[string]string) map[string]string {
		if len(add) == 0 {
			return own
		}
		out := make(map[string]string, len(own)+len(add))
		for k, v := range add {
			out[k] = v
		}
		for k, v := range own {
			out[k] = v
		}
		return out
	}
	switch s.Kind {
	case KindTest, KindTask:
		vars := e.Variables()
		s.Env = merge(s.Env, vars)
		if pre := e.Prefijo(); pre != "" && s.Env["MAVEN_ARGS"] == vars["MAVEN_ARGS"] {
			s.Command = pre + s.Command
		}
	case KindBuild:
		s.BuildArgs = merge(s.BuildArgs, e.ArgumentosBuild())
	}
	return s
}
