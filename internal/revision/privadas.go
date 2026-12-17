package revision

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// ---- The routes the code marks private ----
//
// A route the code registers to be read (GET, or with no method named)
// with a sign-in guard on its line or the two around it: Flask's
// @login_required, Express's requireAuth, Spring's @PreAuthorize, ASP.NET's
// [Authorize] and the like. The running copy's review asks for each one
// with no session: it must not answer with a page of its own. Routes with
// parameters, and ones whose name says they change something (logout,
// delete…), are left out: the review only reads.

var (
	rutaLiteral = regexp.MustCompile(`["'\x60](/[A-Za-z0-9_\-./]*)["'\x60]`)
	rutaLectura = regexp.MustCompile(`(?i)(?:@\w+\.route\(|\.get\(|@getmapping|@requestmapping|\bhandlefunc\(|\.handle\(|\bpath\(|\bre_path\(|\[httpget|\bget\s+["']/)`)
	rutaEscribe = regexp.MustCompile(`(?i)(?:"POST"|'POST'|"PUT"|'PUT'|"DELETE"|'DELETE'|"PATCH"|'PATCH'|@postmapping|@putmapping|@deletemapping|@patchmapping|\.post\(|\.put\(|\.delete\(|\.patch\()`)
	guardia     = regexp.MustCompile(`(?i)(?:login_required|loginrequired|requires?_?auth|require_?login|requireuser|ensure_?auth|ensureloggedin|ensureauthenticated|isauthenticated|jwt_required|auth_required|authmiddleware|withauth|@authenticated\b|@preauthorize|@secured|@rolesallowed|\[authorize)`)
	cambia      = regexp.MustCompile(`(?i)(?:logout|log-out|signout|sign-out|delete|remove|destroy|reset|unsubscribe|revoke|cancel)`)
)

// fuentes are the extensions the routes are read from.
var fuentes = []string{".py", ".js", ".mjs", ".cjs", ".ts", ".go", ".java", ".kt", ".rb", ".php", ".cs"}

// maxPrivadas is how many routes the review asks for.
const maxPrivadas = 20

// RutasPrivadas are the routes the code marks as needing a sign-in, sorted.
func RutasPrivadas(files map[string][]byte) []string {
	var out []string
	for _, p := range ordenados(files) {
		if noSeLee(p) || dePruebas(p) || !slices.Contains(fuentes, strings.ToLower(path.Ext(p))) {
			continue
		}
		lineas := strings.Split(string(files[p]), "\n")
		for i, l := range lineas {
			if !rutaLectura.MatchString(l) || rutaEscribe.MatchString(l) && !strings.Contains(strings.ToUpper(l), "GET") {
				continue
			}
			m := rutaLiteral.FindStringSubmatch(l)
			if m == nil || !rutaSimple(m[1]) {
				continue
			}
			ventana := strings.Join(lineas[max(0, i-2):min(len(lineas), i+3)], "\n")
			if guardia.MatchString(ventana) && !slices.Contains(out, m[1]) {
				out = append(out, m[1])
			}
		}
	}
	slices.Sort(out)
	if len(out) > maxPrivadas {
		out = out[:maxPrivadas]
	}
	return out
}

// rutaSimple says whether a route can be asked for as it is: no
// parameters, not the root, not a file, nothing that says it changes
// something.
func rutaSimple(r string) bool {
	if r == "/" || len(r) > 100 || strings.ContainsAny(r, ":{}<>*") || strings.Contains(r, "//") || cambia.MatchString(r) {
		return false
	}
	switch strings.ToLower(path.Ext(r)) {
	case "", ".html", ".php", ".aspx", ".jsp":
		return true
	}
	return false
}
