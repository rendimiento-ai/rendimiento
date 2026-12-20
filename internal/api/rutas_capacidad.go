package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasCapacidad registers the routes of capacidad: nodes and capacity.
func (s *Server) rutasCapacidad(r *rutas) {
	r.plat(store.MemberGuest, "GET /api/environment/capacity", s.getCapacity)
	r.plat(store.MemberAdmin, "PUT /api/environment/capacity", s.putCapacity)
	// «Sugerir»: what the last two weeks say of the capacity (encargo 128).
	r.plat(store.MemberAdmin, "GET /api/environment/capacity/sugerir", s.sugerirCapacidad)
	// A node's drawer: what it did, and what a node «a ratos» does (nodos.go).
	r.plat(store.MemberGuest, "GET /api/environment/nodes/{node}/cifras", s.cifrasNodo)
	r.plat(store.MemberAdmin, "PUT /api/environment/a-ratos/{node}", s.putARatos)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/nodos", s.appNodos)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/medida", s.appMedida)
}
