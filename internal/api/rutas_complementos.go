package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasComplementos registers the routes of complementos: add-ons.
func (s *Server) rutasComplementos(r *rutas) {
	r.plat(store.MemberGuest, "GET /api/addon-catalog", s.addonCatalog)
	r.plat(store.MemberGuest, "GET /api/installed", s.listInstalled)
	r.plat(store.MemberGuest, "GET /api/installed/{name}", s.getInstalled)
	r.plat(store.MemberAdmin, "PUT /api/installed/{name}", s.putInstalled)
	r.plat(store.MemberAdmin, "POST /api/installed/{name}/sync", s.syncInstalled)
	r.plat(store.MemberAdmin, "PATCH /api/installed/{name}", s.patchInstalled)
	r.plat(store.MemberAdmin, "DELETE /api/installed/{name}", s.deleteInstalled)
	r.plat(store.MemberGuest, "GET /api/addons", s.listAddons)
	r.plat(store.MemberGuest, "GET /api/addons/{addon}", s.getAddon)
	r.plat(store.MemberAdmin, "PUT /api/addons/{addon}", s.putAddon)
	r.plat(store.MemberGuest, "GET /api/addons/{addon}/runs", s.listAddonRuns)
	r.plat(store.MemberCollaborator, "POST /api/addons/{addon}/runs", s.startAddonRun)
	r.plat(store.MemberGuest, "GET /api/addons/{addon}/runs/{id}", s.getAddonRun)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/addons", s.appAddons)
	r.auth(store.MemberCollaborator, "PUT /api/apps/{app}/addons/{addon}", s.putAppAddon)
}
