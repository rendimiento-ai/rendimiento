package renovate

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func TestConReglas(t *testing.T) {
	pandas := store.Retencion{ID: 7, Dependencia: "pandas", Permitidas: "<3", Decision: store.RetencionEsperar,
		Razon: "pandas 3 quita\n  DataFrame.append, que usa la app"}
	lifted := time.Now()
	vieja := store.Retencion{ID: 3, Dependencia: "fastapi", Permitidas: "<0.120", Decision: store.RetencionNoTomar, Razon: "x", LevantadaAt: &lifted}

	t.Run("a repository without configuration gets one", func(t *testing.T) {
		out, err := ConReglas("renovate.json", nil, []store.Retencion{pandas})
		if err != nil {
			t.Fatal(err)
		}
		want := `{
  "$schema": "https://docs.renovatebot.com/renovate-schema.json",
  "extends": ["config:recommended"],
  "packageRules": [
    {
      "description": "rendimiento: retención #7 (esperar): pandas 3 quita DataFrame.append, que usa la app",
      "matchPackageNames": [
        "pandas"
      ],
      "allowedVersions": "<3"
    }
  ]
}
`
		if string(out) != strings.Replace(want, `["config:recommended"]`, "[\n    \"config:recommended\"\n  ]", 1) {
			t.Fatalf("got\n%s", out)
		}
		if ids := Reglas(out); len(ids) != 1 || ids[0] != 7 {
			t.Fatalf("Reglas = %v", ids)
		}
	})

	t.Run("the person's rules and keys stay in their order", func(t *testing.T) {
		raw := []byte(`{"extends": ["config:recommended"], "packageRules": [{"matchPackageNames": ["react"], "allowedVersions": "<19"},
			{"description": "rendimiento: retención #3 (no_tomar): x", "matchPackageNames": ["fastapi"], "allowedVersions": "<0.120"}], "timezone": "America/Mexico_City"}`)
		out, err := ConReglas("renovate.json", raw, []store.Retencion{pandas, vieja})
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		if strings.Contains(s, "fastapi") || !strings.Contains(s, `"<19"`) || !strings.Contains(s, `"pandas"`) {
			t.Fatalf("got\n%s", s)
		}
		if i, j, k := strings.Index(s, "extends"), strings.Index(s, "packageRules"), strings.Index(s, "timezone"); !(i < j && j < k) {
			t.Fatalf("keys out of order:\n%s", s)
		}
		if strings.Index(s, "react") > strings.Index(s, "pandas") {
			t.Fatalf("the person's rule must stay first:\n%s", s)
		}
	})

	t.Run("lifting the last one takes packageRules out", func(t *testing.T) {
		raw := []byte(`{"extends": ["config:recommended"], "packageRules": [{"description": "rendimiento: retención #3 (no_tomar): x", "matchPackageNames": ["fastapi"], "allowedVersions": "<0.120"}]}`)
		out, err := ConReglas("renovate.json", raw, []store.Retencion{vieja})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), "packageRules") {
			t.Fatalf("got\n%s", out)
		}
	})

	t.Run("JSON5 and comments are left to a person", func(t *testing.T) {
		for path, raw := range map[string]string{"renovate.json5": `{extends: ['config:recommended']}`, "renovate.json": "{\n // hi\n \"extends\": []}"} {
			if _, err := ConReglas(path, []byte(raw), []store.Retencion{pandas}); !errors.Is(err, ErrNoJSON) {
				t.Errorf("%s: err = %v, want ErrNoJSON", path, err)
			}
		}
	})
}
