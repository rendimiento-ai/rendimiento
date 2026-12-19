package api

import (
	"github.com/rendimiento-ai/rendimiento/internal/probados"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// rutasEntorno registers the routes of entorno: the Environment page:
// keys, settings, backups, updating the platform and sleeping.
func (s *Server) rutasEntorno(r *rutas) {
	// Who answers at this address: the test of a new BASE_URL.
	r.publica("GET "+probados.RutaIdentidad, s.identidad)
	r.plat(store.MemberGuest, "GET /api/environment", s.environment)
	r.plat(store.MemberAdmin, "GET /api/environment/restore-drills", s.restoreDrills)
	r.plat(store.MemberAdmin, "GET /api/environment/restore-drills/targets", s.restoreDrillTargets)
	r.plat(store.MemberAdmin, "GET /api/environment/restore-drills/{id}", s.restoreDrillResult)
	r.plat(store.MemberAdmin, "POST /api/environment/restore-drills", s.queueRestoreDrill)
	// «What leaves here» (encargo 110): the list, and the test from a pod.
	r.plat(store.MemberAdmin, "GET /api/environment/externos", s.getExternos)
	r.plat(store.MemberAdmin, "POST /api/environment/externos/probar", s.probarExternos)
	// The platform's live settings show how the cluster is laid out: its
	// administrators only, to read them too.
	r.plat(store.MemberAdmin, "GET /api/environment/settings", s.getSettings)
	r.plat(store.MemberAdmin, "GET /api/environment/settings/boundary-check", s.boundaryCheck)
	r.plat(store.MemberAdmin, "PUT /api/environment/settings/{key}", s.putSetting)
	r.plat(store.MemberAdmin, "DELETE /api/environment/settings/{key}", s.deleteSetting)
	// Keys and settings: the keys are tested before they are saved, and
	// never shown (internal/api/llaves.go).
	r.plat(store.MemberAdmin, "GET /api/llaves", s.getLlaves)
	r.plat(store.MemberAdmin, "POST /api/llaves/{llave}", s.postLlave)
	r.plat(store.MemberAdmin, "POST /api/ajustes-probados/{ajuste}/prueba", s.probarAjuste)
	r.plat(store.MemberAdmin, "POST /api/ajustes-probados/{ajuste}", s.cambiarAjuste)
	r.plat(store.MemberAdmin, "DELETE /api/ajustes-probados/{ajuste}", s.volverAjuste)
	r.plat(store.MemberGuest, "GET /api/platform/version", s.platformVersion)
	r.plat(store.MemberAdmin, "GET /api/platform/published", s.platformPublished)
	r.plat(store.MemberAdmin, "POST /api/platform/install", s.platformInstall)
	r.plat(store.MemberAdmin, "POST /api/platform/back", s.platformBack)
	r.plat(store.MemberAdmin, "PUT /api/platform/auto-update", s.platformAutoUpdate)
	r.plat(store.MemberAdmin, "POST /api/platform/update", s.updatePlatform)
	// Updating without internet (encargo 122): a signed package, uploaded
	// in pieces or put in IMPORTAR_DIR (importar.go).
	r.plat(store.MemberAdmin, "GET /api/platform/importar", s.getImportar)
	r.plat(store.MemberAdmin, "PUT /api/platform/importar/partes/{n}", s.putParteImportar)
	r.plat(store.MemberAdmin, "POST /api/platform/importar", s.pedirImportar)
	// Dormir and Despertar, on a computer (internal/api/dormir.go).
	r.plat(store.MemberGuest, "GET /api/dormir", s.getDormir)
	r.plat(store.MemberAdmin, "POST /api/dormir", s.postDormir)
	r.plat(store.MemberAdmin, "POST /api/despertar", s.postDespertar)
	r.plat(store.MemberAdmin, "PUT /api/dormir/opciones", s.putDormirOpciones)
	r.plat(store.MemberAdmin, "POST /api/dns/sync", s.dnsSync)
	r.plat(store.MemberAdmin, "POST /api/notifications/test", s.testNotification)
}
