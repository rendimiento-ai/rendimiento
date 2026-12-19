package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasPlaza registers the routes of plaza: live activity, El Pregonero,
// and what people write to the team.
func (s *Server) rutasPlaza(r *rutas) {
	r.publica("POST /api/senales/comentarios", s.recibirOpinion)
	r.publica("GET /api/senales/comentarios/{id}/respuesta", s.respuestaOpinion)
	// Writing to the team from this installation, and its answers (decision 145).
	r.auth(store.MemberGuest, "GET /api/al-equipo", s.abrirMisComentarios)
	r.auth(store.MemberGuest, "POST /api/al-equipo", s.enviarMiComentario)
	r.auth(store.MemberGuest, "GET /api/al-equipo/sin-ver", s.respuestasEquipoSinVer)
	// The comments people write to the team, where they are received (decision 145).
	r.plat(store.MemberAdmin, "GET /api/opiniones", s.listarOpiniones)
	r.plat(store.MemberAdmin, "GET /api/opiniones/cuenta", s.cuentaOpiniones)
	r.plat(store.MemberAdmin, "GET /api/opiniones/{id}", s.verOpinion)
	r.plat(store.MemberAdmin, "PUT /api/opiniones/{id}", s.cambiarOpinion)
	r.plat(store.MemberAdmin, "POST /api/opiniones/{id}/reclasificar", s.reclasificarOpinion)
	r.plat(store.MemberAdmin, "POST /api/opiniones/{id}/respuesta", s.responderOpinion)
	r.plat(store.MemberAdmin, "POST /api/opiniones/{id}/ruta", s.pasarOpinionALaRuta)
	r.auth(store.MemberGuest, "GET /api/activity/stream", s.activityStream)
	// When El Pregonero's summary of the day goes out (encargo 127).
	r.auth(store.MemberGuest, "GET /api/bandeja/pregonero", s.getPregonero)
	r.auth(store.MemberAdmin, "PUT /api/bandeja/pregonero", s.putPregonero)
}
