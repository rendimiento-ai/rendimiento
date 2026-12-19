package api

import (
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/procedencia"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// rutasSeguridad registers the routes of seguridad: the security review
// and its agent, the OSV mirror, honeytokens, provenance, branch
// protection and the bitácora.
func (s *Server) rutasSeguridad(r *rutas) {
	// The public half of the key the platform signs images with (encargo
	// 117), for `cosign verify --key`: public, like any public key.
	r.publica("GET /api/firma/cosign.pub", func(w http.ResponseWriter, r *http.Request) {
		if s.Platform == nil || s.Platform.Firmas == nil {
			http.Error(w, "this platform signs no images", http.StatusNotFound)
			return
		}
		pub, err := procedencia.PublicaPEM(&s.Platform.Firmas.Llave.PublicKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/x-pem-file")
		_, _ = w.Write(pub)
	})
	r.plat(store.MemberAdmin, "GET /api/environment/trampas", s.getTrampas)
	r.plat(store.MemberAdmin, "POST /api/environment/trampas/probar", s.probarTrampas)
	r.plat(store.MemberAdmin, "POST /api/environment/trampas/rotar", s.rotarTrampas)
	// The mirror of OSV at home (encargo 169): one computer has it too.
	r.plat(store.MemberAdmin, "GET /api/osv/volcados", s.getVolcadosOSV)
	r.plat(store.MemberAdmin, "PUT /api/osv/volcados/{eco}/partes/{n}", s.putParteOSV)
	r.plat(store.MemberAdmin, "POST /api/osv/volcados/{eco}/cargar", s.cargarVolcadoOSV)
	r.plat(store.MemberAdmin, "DELETE /api/osv/volcados/{eco}", s.borrarVolcadoOSV)
	// The bitácora: every action, by people and agents (collaborators and
	// administrators: arguments can show more than guests should see).
	r.auth(store.MemberCollaborator, "GET /api/bitacora", s.listBitacora)
	r.auth(store.MemberCollaborator, "GET /api/bitacora/verificar", s.verifyBitacora)
	// How the app's default branch is protected on its forja (encargo 141).
	r.auth(store.MemberGuest, "GET /api/apps/{app}/proteccion", s.getProteccion)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/proteccion", s.revisarProteccion)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/proteccion/regla", s.reglaProteccion)
	// The security review of each run, and its passes (seguridad.go, encargo 167).
	s.seguridadRoutes(r)
	s.seguridadAgenteRoutes(r)
}
