package api

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/selfupdate"
)

// platformVersion says which release of rendimiento runs and whether a newer
// one is ready (the Environment page's "Update" button).
func (s *Server) platformVersion(w http.ResponseWriter, r *http.Request, _ string) {
	if s.Update == nil {
		writeJSON(w, map[string]any{"enabled": false})
		return
	}
	st, err := s.Update.Status(r.Context())
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	// Without SELF_APP nor an imported version there is nothing to offer.
	if st.App == "" && st.Latest == nil && st.Current == nil {
		writeJSON(w, map[string]any{"enabled": false})
		return
	}
	writeJSON(w, map[string]any{"enabled": true, "status": st})
}

// updatePlatform switches rendimiento to a release's image; this process is
// replaced a few seconds after it answers.
func (s *Server) updatePlatform(w http.ResponseWriter, r *http.Request, login string) {
	if s.Update == nil {
		httpError(w, http.StatusNotFound, "updates from the platform's own releases are off (SELF_APP)")
		return
	}
	// A release of the platform's builds, or an imported package (encargo
	// 122).
	var body struct {
		Release   int64 `json:"release"`
		Importada int64 `json:"importada"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&body); err != nil || (body.Release <= 0) == (body.Importada <= 0) {
		httpError(w, http.StatusBadRequest, "release required")
		return
	}
	var v *selfupdate.Version
	var err error
	if body.Importada > 0 {
		v, err = s.Update.UpdateImportada(r.Context(), body.Importada, login)
	} else {
		v, err = s.Update.Update(r.Context(), body.Release, login)
	}
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Log.Info("updating rendimiento", "release", v.Release, "importada", v.Importada, "version", v.Version, "sha", v.SHA, "image", v.Image, "by", login)
	writeJSONStatus(w, http.StatusAccepted, v)
}
