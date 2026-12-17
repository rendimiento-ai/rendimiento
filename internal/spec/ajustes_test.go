package spec

import "testing"

func TestAjustarPeldanos(t *testing.T) {
	sp := Spec{
		Services: []Service{{Name: "web", Test: &Test{Command: "npm test"}}},
		Tasks:    []Task{{Name: "interfaz-es", From: FromReview}},
	}
	got := AjustarPeldanos(sp, map[string]string{
		"web:test":         FromReady,
		"web:build":        "nowhere", // not a rung: ignored
		"interfaz-es:task": FromPush,
		"otro:task":        FromReady, // no such step: ignored
	})
	if got.Services[0].Test.From != FromReady || got.Services[0].Build.From != "" {
		t.Errorf("web = %+v / %+v", got.Services[0].Build, got.Services[0].Test)
	}
	if got.Tasks[0].From != FromPush {
		t.Errorf("interfaz-es from = %q", got.Tasks[0].From)
	}
	// The spec it was given is left as it was.
	if sp.Services[0].Test.From != "" || sp.Tasks[0].From != FromReview {
		t.Errorf("original cambió: %+v %+v", sp.Services[0].Test, sp.Tasks[0])
	}
	if same := AjustarPeldanos(sp, nil); same.Tasks[0].From != FromReview {
		t.Error("sin ajustes cambió")
	}
}
