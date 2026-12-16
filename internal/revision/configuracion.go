package revision

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- Insecure configuration in the code ----
//
// What a line says plainly: cookies without Secure or HttpOnly, CORS open
// to every origin with credentials, debugging on, TLS certificates not
// checked. Each only warns: the review cannot see whether the line runs in
// production, so a person or an agent decides.

// regla is one insecure setting a line can show.
type regla struct {
	id       string
	re       *regexp.Regexp
	owasp    string
	gravedad Gravedad
	title    string
	reason   string
	fix      string
	// en limits the rule to files of these extensions (empty: any code).
	en []string
	// con is a word the file must hold for the rule to count (cookie
	// settings in a file that handles cookies).
	con string
}

var reglas = []regla{
	{id: "cookie-secure", re: regexp.MustCompile(`(?i)(?:\bsecure\b["']?\s*[:=]\s*(?:false|False)\b|SESSION_COOKIE_SECURE["'\]]*\s*=\s*False|CSRF_COOKIE_SECURE["'\]]*\s*=\s*False)`),
		owasp: A05, gravedad: Media, con: "cookie",
		title:  M("A cookie without Secure"),
		reason: M("Without Secure the browser also sends the cookie over plain HTTP, where anyone on the way can read it."),
		fix:    M("Set Secure on the cookie (in production at least): secure: true, or SESSION_COOKIE_SECURE = True.")},
	{id: "cookie-httponly", re: regexp.MustCompile(`(?i)(?:\bhttp_?only\b["']?\s*[:=]\s*(?:false|False)\b|SESSION_COOKIE_HTTPONLY["'\]]*\s*=\s*False)`),
		owasp: A05, gravedad: Media, con: "cookie",
		title:  M("A cookie without HttpOnly"),
		reason: M("Without HttpOnly the page's scripts can read the cookie, and a script injected into the page can steal the session."),
		fix:    M("Set HttpOnly on session cookies: httpOnly: true, or SESSION_COOKIE_HTTPONLY = True.")},
	{id: "cookie-samesite", re: regexp.MustCompile(`(?i)\bsame_?site\b["']?\s*[:=]\s*["']?none\b`),
		owasp: A05, gravedad: Baja, con: "cookie",
		title:  M("A cookie with SameSite=None"),
		reason: M("SameSite=None sends the cookie with requests other sites make, which opens the door to cross-site request forgery."),
		fix:    M("Use SameSite=Lax (or Strict) unless another site must send it; with None, Secure is required.")},
	{id: "debug", re: regexp.MustCompile(`(?:^\s*DEBUG\s*=\s*True\b|\.run\([^)]*\bdebug\s*=\s*True|FLASK_DEBUG\s*[:=]\s*["']?1\b|gin\.SetMode\(gin\.DebugMode\))`),
		owasp: A05, gravedad: Media, en: []string{".py", ".go", ".env", ".cfg", ".ini", ".toml", ".yaml", ".yml"},
		title:  M("Debugging on"),
		reason: M("With debugging on, an error shows the code, its variables and sometimes a console to whoever caused it."),
		fix:    M("Turn debugging off in production, from a variable that defaults to off (DEBUG = os.environ.get(\"DEBUG\") == \"1\").")},
	{id: "tls-sin-verificar", re: regexp.MustCompile(`(?:InsecureSkipVerify\s*:\s*true|\bverify\s*=\s*False\b|rejectUnauthorized\s*:\s*false|NODE_TLS_REJECT_UNAUTHORIZED["']?\s*[:=]\s*["']?0|ssl\._create_unverified_context|CURLOPT_SSL_VERIFYPEER\s*,\s*(?:false|0))`),
		owasp: A02, gravedad: Alta,
		title:  M("TLS certificates not checked"),
		reason: M("A connection that does not check the server's certificate can be read and changed by anyone in the middle."),
		fix:    M("Check the certificate; for a server with its own CA, give that CA to the client rather than turning the check off.")},
}

// corsTodos and corsCredenciales: a file that opens CORS to every origin
// and also sends credentials.
var (
	corsTodos        = regexp.MustCompile(`(?i)(?:access-control-allow-origin["']?\s*[:,]\s*["']\*["']|\borigins?["']?\s*[:=]\s*(?:\[\s*)?["']\*["']|AllowedOrigins\s*:\s*\[\]string\{\s*"\*"|allow_origins\s*=\s*\[\s*["']\*["']|CORS_ORIGIN_ALLOW_ALL\s*=\s*True|CORS_ALLOW_ALL_ORIGINS\s*=\s*True)`)
	corsCredenciales = regexp.MustCompile(`(?i)(?:access-control-allow-credentials["']?\s*[:,]\s*["']?true|\bcredentials["']?\s*[:=]\s*true|AllowCredentials\s*:\s*true|allow_credentials\s*=\s*True|supports_credentials\s*=\s*True|CORS_ALLOW_CREDENTIALS\s*=\s*True)`)
)

// codigo are the extensions of files the configuration rules read.
var codigo = []string{".go", ".py", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".rb", ".php", ".java", ".kt", ".cs", ".rs",
	".env", ".cfg", ".ini", ".toml", ".yaml", ".yml", ".json", ".conf"}

// configuracion is the insecure configuration the files show.
func configuracion(files map[string][]byte) []Hallazgo {
	var out []Hallazgo
	for _, p := range ordenados(files) {
		ext := strings.ToLower(path.Ext(p))
		if path.Base(p) == ".env" || strings.HasPrefix(path.Base(p), ".env.") {
			ext = ".env"
		}
		raw := files[p]
		if noSeLee(p) || p == spec.FileName || dePruebas(p) || !slices.Contains(codigo, ext) || bytes.IndexByte(raw, 0) >= 0 {
			continue
		}
		text := string(raw)
		lower := strings.ToLower(text)
		lines := strings.Split(text, "\n")
		for _, rg := range reglas {
			if len(rg.en) > 0 && !slices.Contains(rg.en, ext) || rg.con != "" && !strings.Contains(lower, rg.con) {
				continue
			}
			for i, line := range lines {
				if len(line) > 2000 || comentario(line) {
					continue
				}
				loc := rg.re.FindStringIndex(line)
				if loc == nil || conRazon(line) || rg.con != "" && enFrase(line, loc) {
					continue
				}
				out = append(out, Hallazgo{
					Huella: huella("config", rg.id, p, strings.TrimSpace(line)), Clase: Configuracion, OWASP: rg.owasp, Gravedad: rg.gravedad,
					Title: rg.title, Reason: rg.reason, Fix: rg.fix,
					Evidencia: Evidencia{Archivo: p, Linea: i + 1, Muestra: recorte(strings.TrimSpace(line[loc[0]:loc[1]]))},
				})
			}
		}
		if corsTodos.MatchString(text) && corsCredenciales.MatchString(text) {
			n, m := 0, ""
			for i, line := range lines {
				if s := corsTodos.FindString(line); s != "" && !comentario(line) {
					n, m = i+1, s
					break
				}
			}
			if n > 0 {
				out = append(out, Hallazgo{
					Huella: huella("config", "cors", p), Clase: Configuracion, OWASP: A05, Gravedad: Alta,
					Title:     M("CORS open to every origin, with credentials"),
					Reason:    M("Any site can call the app with the visitor's cookies or credentials and read the answer."),
					Fix:       M("List the origins that may call the app instead of *, or do not send credentials."),
					Evidencia: Evidencia{Archivo: p, Linea: n, Muestra: recorte(strings.TrimSpace(m))},
				})
			}
		}
	}
	return out
}

// ignorada is the mark a linter honors on a line it should not warn about,
// with the reason after it: //nolint:gosec // why, #nosec G402 -- why, or
// # nosec B501 -- why.
var ignorada = regexp.MustCompile(`(?:nolint:[\w,-]*\bgosec\b|#\s?nosec\b)[^/\n]*?(?://|--)\s*\S`)

// conRazon says whether the line carries that mark: whoever wrote the
// setting already said, in the code, why it is so; a bare mark with no
// reason does not count.
func conRazon(line string) bool {
	return ignorada.MatchString(line)
}

// enFrase says whether the match sits inside a sentence ("A cookie with
// SameSite=None", "SameSite=None sends…"): a word right before or right
// after it, with a space between. A setting has a quote, a semicolon or a
// comma there. Only for the rules about cookies, whose settings are also
// words people write about them.
func enFrase(line string, loc []int) bool {
	palabra := func(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
	antes := loc[0] >= 2 && line[loc[0]-1] == ' ' && palabra(line[loc[0]-2])
	despues := loc[1]+1 < len(line) && line[loc[1]] == ' ' && palabra(line[loc[1]+1])
	return antes || despues
}

// comentario says whether a line is only a comment.
func comentario(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*")
}

// recorte keeps a sample short.
func recorte(s string) string {
	if r := []rune(s); len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return s
}

// ordenados are the files' paths in order, so a review reads the same way
// each time.
func ordenados(files map[string][]byte) []string {
	out := make([]string, 0, len(files))
	for p := range files {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}
