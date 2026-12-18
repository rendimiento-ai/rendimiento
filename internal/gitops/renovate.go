package gitops

// Renovate in the configuration repository (encargo 161, GitOps 5/7). With
// the app's switch on, rendimiento writes a renovate.json there that has
// Renovate update the third-party images of the first environment's
// terceros.yaml, and nothing else: the images rendimiento builds are not in
// that file, and production's terceros.yaml changes only when a version is
// promoted to it. Renovate's pull requests are never merged by themselves.

import (
	"encoding/json"
	"fmt"
	"path"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// RenovateArchivo is the configuration file rendimiento writes, at the root
// of the repository Renovate reads it from.
const RenovateArchivo = "renovate.json"

// HogarRenovate is where renovate.json lives for g, whose first
// environment is primero (production when the app has none before it):
// production's repository and branch in carpetas and ramas, the first
// environment's in repos. File is the file Renovate updates, and Rama the
// branch its pull requests go to.
type HogarRenovate struct {
	Sitio
	Ambiente string `json:"ambiente"`
	Archivo  string `json:"archivo"`
	Base     string `json:"base"`
}

// HogarDe is g's HogarRenovate when its first environment is primero.
func HogarDe(g store.AppGitOps, primero string) HogarRenovate {
	if primero == "" {
		primero = Ambiente
	}
	s := SitioDe(g, primero)
	hogar := SitioDe(g, Ambiente)
	if s.Forma == store.FormaRepos {
		hogar = s
	}
	hogar.Dir = ""
	return HogarRenovate{Sitio: hogar, Ambiente: primero, Archivo: s.Terceros(primero), Base: s.Rama}
}

// PrimerAmbiente is where Renovate's updates go first for sp: its first
// environment before production, or production.
func PrimerAmbiente(sp spec.Spec) string {
	if f := sp.FirstEnvironment(); f != "" {
		return f
	}
	return Ambiente
}

// regexTerceros finds each image of a terceros.yaml: the name, its tag and
// its digest when it is pinned to one. Renovate runs it on the whole file.
const regexTerceros = `:\s+"?(?<depName>[^\s"'@#]+):(?<currentValue>[A-Za-z0-9_][A-Za-z0-9_.-]*)(?:@(?<currentDigest>sha256:[a-f0-9]{64}))?"?\s*(?:\n|$)`

// ConfigRenovate is the renovate.json rendimiento writes for h.
func ConfigRenovate(app string, h HogarRenovate) ([]byte, error) {
	cfg := map[string]any{
		"$schema":     "https://docs.renovatebot.com/renovate-schema.json",
		"description": fmt.Sprintf("Escrito por rendimiento para %s: Renovate actualiza las imágenes de terceros de %s; los demás ambientes las reciben al promover.", app, h.Ambiente),
		"extends":     []string{"config:recommended"},
		// Only the third-party images: nothing else in this repository is
		// Renovate's (version.yaml moves by promotion).
		"enabledManagers":    []string{"custom.regex"},
		"baseBranchPatterns": []string{h.Base},
		"customManagers": []map[string]any{{
			"customType":          "regex",
			"description":         "Imágenes de terceros de " + h.Ambiente + " (" + TercerosArchivo + ")",
			"managerFilePatterns": []string{h.Archivo},
			"matchStrings":        []string{regexTerceros},
			"datasourceTemplate":  "docker",
		}},
		"packageRules": []map[string]any{
			{
				"description":         "rendimiento: una actualización se prueba primero en " + h.Ambiente + "; nunca se integra sola.",
				"matchManagers":       []string{"custom.regex"},
				"automerge":           false,
				"commitMessageSuffix": "(" + h.Ambiente + ")",
			},
			{
				"description":       "rendimiento: un cambio mayor de postgres necesita migrar sus datos.",
				"matchPackageNames": []string{spec.NeedPostgres},
				"matchUpdateTypes":  []string{"major"},
				"prBodyNotes":       []string{"Un cambio mayor de postgres no lee los datos de la versión anterior: hay que migrarlos (pg_upgrade o una copia y su restauración) antes de integrar."},
			},
		},
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// RenovatePath is renovate.json's path in h's repository.
func (h HogarRenovate) RenovatePath() string { return path.Join(h.Dir, RenovateArchivo) }
