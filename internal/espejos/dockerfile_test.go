package espejos

import (
	"os"
	"strings"
	"testing"
)

// rendimiento's own images (the platform's and the book's) use the mirrors:
// a stage that downloads packages declares its mirror's build arg first.
// Without the ARG the build works all the same, from the internet, and
// nobody notices.
func TestDockerfileUsaLosEspejos(t *testing.T) {
	for _, archivo := range []string{"Dockerfile", "docs/Dockerfile"} {
		t.Run(archivo, func(t *testing.T) { dockerfileUsaLosEspejos(t, archivo) })
	}
}

func dockerfileUsaLosEspejos(t *testing.T, archivo string) {
	b, err := os.ReadFile("../../" + archivo)
	if err != nil {
		t.Fatal(err)
	}
	args := Espejos{NPM: "http://npm", Go: "http://go", Maven: "http://maven", PIP: "http://pip"}.ArgumentosBuild()
	vistos := 0
	for _, etapa := range strings.Split("\n"+string(b), "\nFROM ")[1:] {
		for _, c := range []struct{ orden, arg string }{
			{"npm ci", "NPM_CONFIG_REGISTRY"},
			{"npm install", "NPM_CONFIG_REGISTRY"},
			{"go mod download", "GOPROXY"},
			{"pip install", "PIP_INDEX_URL"},
			{"pip install", "PIP_TRUSTED_HOST"},
			{"/mergiraf.sh \"", "RENDIMIENTO_MAVEN_MIRROR"},
			{"mvn ", "RENDIMIENTO_MAVEN_MIRROR"},
		} {
			if args[c.arg] == "" {
				t.Fatalf("a build no longer gets %s", c.arg)
			}
			antes, _, hay := strings.Cut(etapa, c.orden)
			if !hay {
				continue
			}
			vistos++
			if !strings.Contains(antes, "\nARG "+c.arg+"\n") {
				nombre, _, _ := strings.Cut(etapa, "\n")
				t.Errorf(archivo+", FROM %s: %q without «ARG %s» before it: it would download from the internet", nombre, c.orden, c.arg)
			}
		}
	}
	if vistos == 0 {
		t.Errorf("no stage of %s downloads packages: this test looks at nothing", archivo)
	}
}
