package api

import "net/http"

func (s *Server) restoreDrills(w http.ResponseWriter, r *http.Request, _ string) {
	out, err := s.Store.RestoreDrillStatuses(r.Context())
	if err != nil {
		s.Log.Error("read restore drill history", "err", err)
		httpError(w, http.StatusInternalServerError, "could not read restore drill history")
		return
	}
	writeJSON(w, out)
}
