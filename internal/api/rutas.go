package api

import "net/http"

// route is a route as it was registered: an authenticated one says the
// least role it takes, and whether that role counts in the platform's
// organization rather than the person's current one.
type route struct {
	pattern, role string
	platform      bool
	// sinBitacora, when set, is why a change is kept out of the bitácora
	// on purpose (registered with anonima): a row would say who did it.
	sinBitacora string
	// tema is the topic that registers it (rutas_<topic>.go).
	tema string
}

// rutas is how a topic registers its routes. Each topic has a function of
// its own (rutas_<topic>.go) that Handler calls, so branches that add
// routes of different topics touch different files; TestRutas holds every
// route to the list in testdata/rutas.
//
// A route that is not publica requires a session, and says the least role
// it takes in the organization (guest reads; collaborator also acts; admin
// also deploys and administers). Server.routes is what the tests walk to
// check no route is open to less than it should be.
type rutas struct {
	s    *Server
	mux  *http.ServeMux
	tema string
}

// de is r registering for a topic.
func (r *rutas) de(tema string) *rutas {
	return &rutas{s: r.s, mux: r.mux, tema: tema}
}

// publica is a route that needs no session: anyone reaches it, and the
// handler checks what it must (a signature, a key, nothing).
func (r *rutas) publica(pattern string, h http.HandlerFunc) {
	r.s.publicas = append(r.s.publicas, route{pattern: pattern, tema: r.tema})
	r.mux.Handle(pattern, h)
}

// auth is a route of the person's current organization.
func (r *rutas) auth(role, pattern string, h func(http.ResponseWriter, *http.Request, string)) {
	r.s.routes = append(r.s.routes, route{pattern: pattern, role: role, tema: r.tema})
	r.mux.Handle(pattern, r.s.requireRole(false, role, r.s.anotando(pattern, false, h)))
}

// plat is a platform route: the cluster, add-ons, the platform itself.
// It takes the role in the platform's own (default) organization, so
// people of other organizations never see the cluster's insides.
func (r *rutas) plat(role, pattern string, h func(http.ResponseWriter, *http.Request, string)) {
	r.s.routes = append(r.s.routes, route{pattern: pattern, role: role, platform: true, tema: r.tema})
	if r.s.Kube == nil && clusterOnly(pattern) {
		h = func(w http.ResponseWriter, _ *http.Request, _ string) {
			httpError(w, http.StatusServiceUnavailable, "this computer has no cluster: this page is for rendimiento on Kubernetes")
		}
	}
	r.mux.Handle(pattern, r.s.requireRole(true, role, r.s.anotando(pattern, true, h)))
}

// anonima is the one way to keep a change out of the bitácora: a route
// whose row would say who did something that is kept without a name.
// porque says why; TestRoutesOutOfTheBitacora lists every such route.
func (r *rutas) anonima(role, pattern, porque string, h func(http.ResponseWriter, *http.Request, string)) {
	r.s.routes = append(r.s.routes, route{pattern: pattern, role: role, sinBitacora: porque, tema: r.tema})
	r.mux.Handle(pattern, r.s.requireRole(false, role, h))
}
