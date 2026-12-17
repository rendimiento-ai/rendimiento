package revision

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- Secrets in the code ----
//
// Known shapes (cloud keys, forge tokens, private keys) and assignments of
// a password, token or key to a literal that looks random enough (its
// entropy). A secret stops the deploy: it is already in the repository's
// history, and whoever reads the code has it.
//
// What is not a secret: a value that says it is a placeholder (example,
// changeme, ${VAR}…) or is made up by hand (abcdefgh…), code where a
// language would quote a literal (map[…]{}, &corev1.Secret{…}), and, in a test file (a _test, test_, .spec. or
// .test. file, or one under test/, tests/, testdata/ or fixtures/), a line
// that says example: a test needs a key's shape, never a real one.

// conocido is a secret's known shape.
type conocido struct {
	nombre string
	re     *regexp.Regexp
}

var conocidos = []conocido{
	{"AWS access key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"GitHub token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`)},
	{"GitHub token", regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{50,}\b`)},
	{"GitLab token", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}\b`)},
	{"Slack token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}\b`)},
	{"Stripe secret key", regexp.MustCompile(`\b[sr]k_live_[0-9A-Za-z]{20,}\b`)},
	{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"Anthropic API key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}\b`)},
	{"OpenAI API key", regexp.MustCompile(`\bsk-(?:proj-)?[A-Za-z0-9_-]{32,}\b`)},
	{"SendGrid API key", regexp.MustCompile(`\bSG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}\b`)},
	{"Resend API key", regexp.MustCompile(`\bre_[A-Za-z0-9]{8,}_[A-Za-z0-9]{16,}\b`)},
	{"private key", regexp.MustCompile(`-----BEGIN (?:RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?-----`)},
}

// asignado is a password, token or key given a literal value: NAME = "…",
// NAME: "…", NAME=… (an .env file).
var asignado = regexp.MustCompile(`(?i)\b([A-Za-z0-9_.-]*(?:password|passwd|pwd|secret|token|api[_-]?key|apikey|access[_-]?key|private[_-]?key|client[_-]?secret|auth[_-]?key)[A-Za-z0-9_]*)["']?\s*(?::=|=>|[:=])\s*(["'\x60]?)([^\s"'\x60,;)]{12,})["'\x60]?`)

// conComillas are the languages where a literal value always has quotes:
// there, NAME = map[…]{}, &corev1.Secret{…} or min(…) is code, not a
// value, and the assignment rule only counts a quoted one.
var conComillas = []string{".go", ".py", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".rb", ".php", ".java", ".kt", ".cs", ".rs", ".swift", ".scala", ".dart", ".c", ".cc", ".cpp", ".h"}

// inventado says whether a value is made up by hand: a run of 8 characters
// one after the other (abcdefgh, 23456789, ABCDEFGH), which a generated
// secret practically never has, and a test's fake token always does.
func inventado(v string) bool {
	run := 1
	for i := 1; i < len(v); i++ {
		if v[i] == v[i-1]+1 && alfanumerico(v[i-1]) && alfanumerico(v[i]) {
			run++
		} else {
			run = 1
		}
		if run >= 8 {
			return true
		}
	}
	return false
}

// alfanumerico says whether a byte is an ASCII letter or digit.
func alfanumerico(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// relleno are words a placeholder says itself with.
var relleno = []string{"example", "changeme", "change_me", "change-me", "placeholder", "dummy", "fake", "xxxx", "****", "redacted",
	"your_", "your-", "<", "${", "{{", "process.env", "os.environ", "os.getenv", "getenv", "env(", "env.", "secretkeyref", "valuefrom", "none", "null", "undefined", "todo"}

// noSeLee are paths the review does not read for secrets: what is not the
// app's own code (vendored and installed dependencies, lockfiles).
func noSeLee(p string) bool {
	b := path.Base(p)
	switch {
	case strings.Contains("/"+p, "/node_modules/"), strings.Contains("/"+p, "/vendor/"), strings.Contains("/"+p, "/.git/"),
		strings.HasSuffix(b, ".lock"), b == "package-lock.json", b == "go.sum", b == "pnpm-lock.yaml", b == "yarn.lock",
		strings.HasSuffix(b, ".min.js"), strings.HasSuffix(b, ".map"), strings.HasSuffix(b, ".svg"):
		return true
	}
	return false
}

// dePruebas says whether a file is a test's.
func dePruebas(p string) bool {
	b := strings.ToLower(path.Base(p))
	q := "/" + strings.ToLower(p)
	return strings.Contains(b, "_test.") || strings.HasPrefix(b, "test_") || strings.Contains(b, ".spec.") || strings.Contains(b, ".test.") ||
		strings.HasSuffix(b, "_test.py") || strings.Contains(q, "/test/") || strings.Contains(q, "/tests/") || strings.Contains(q, "/testdata/") ||
		strings.Contains(q, "/fixtures/") || strings.Contains(q, "/__tests__/") || strings.Contains(q, "/spec/")
}

// esRelleno says whether a value says it is a placeholder.
func esRelleno(v string) bool {
	l := strings.ToLower(v)
	for _, w := range relleno {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// entropia is a value's Shannon entropy, in bits per character.
func entropia(s string) float64 {
	if s == "" {
		return 0
	}
	n := map[rune]int{}
	total := 0
	for _, r := range s {
		n[r]++
		total++
	}
	var h float64
	for _, c := range n {
		p := float64(c) / float64(total)
		h -= p * math.Log2(p)
	}
	return h
}

// aleatorio says whether a value looks like a generated secret rather than
// a word, a name or a path.
func aleatorio(v string) bool {
	if len(v) < 12 || strings.ContainsAny(v, "/\\") && !strings.ContainsAny(v, "+=") {
		return false
	}
	var digitos, letras int
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			digitos++
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letras++
		}
	}
	return digitos > 0 && letras > 0 && entropia(v) >= 3.5
}

// Enmascarar shows a secret's first four characters and its length, never
// the rest.
func Enmascarar(s string) string {
	r := []rune(s)
	if len(r) <= 4 {
		return fmt.Sprintf("… (%d)", len(r))
	}
	return fmt.Sprintf("%s… (%d)", string(r[:4]), len(r))
}

// secretos are the secrets in the files.
func secretos(files map[string][]byte) []Hallazgo {
	var out []Hallazgo
	for _, p := range ordenados(files) {
		raw := files[p]
		if noSeLee(p) || p == spec.FileName || bytes.IndexByte(raw, 0) >= 0 { // rendimiento.yaml: plataforma.go
			continue
		}
		prueba := dePruebas(p)
		comillas := slices.Contains(conComillas, strings.ToLower(path.Ext(p)))
		for i, line := range strings.Split(string(raw), "\n") {
			if len(line) > 4000 {
				continue // minified or data, not code
			}
			lower := strings.ToLower(line)
			if prueba && strings.Contains(lower, "example") {
				continue
			}
			hallado := false
			for _, k := range conocidos {
				for _, v := range k.re.FindAllString(line, 3) {
					if k.nombre != "private key" && (esRelleno(v) || inventado(v)) {
						continue
					}
					if k.nombre == "private key" && prueba {
						continue // a test's key pair
					}
					out = append(out, hallazgoSecreto(p, i+1, k.nombre, v))
					hallado = true
				}
			}
			if hallado {
				continue
			}
			for _, m := range asignado.FindAllStringSubmatch(line, 3) {
				nombre, comilla, v := m[1], m[2], m[3]
				if comilla == "" && comillas || esRelleno(v) || esRelleno(nombre) || inventado(v) || !aleatorio(v) || prueba {
					continue
				}
				out = append(out, hallazgoSecreto(p, i+1, nombre, v))
			}
		}
	}
	return out
}

func hallazgoSecreto(file string, line int, que, valor string) Hallazgo {
	sum := sha256.Sum256([]byte(valor))
	return Hallazgo{
		Huella: huella("secreto", file, hex.EncodeToString(sum[:])), Clase: Secreto, OWASP: A07, Gravedad: Critica, Detiene: true,
		Title:     M("A secret in the code: %s", que),
		Reason:    M("Whoever reads the repository has it, and it stays in its history even after the line is taken out."),
		Fix:       M("Revoke it and make a new one, then take it out of the code and load it from a secret (rendimiento.yaml: secrets or secretEnv)."),
		Evidencia: Evidencia{Archivo: file, Linea: line, Muestra: Enmascarar(valor)},
	}
}
