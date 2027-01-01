package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/update"
)

// SetVersion tells the handler which version is running, to compare with the
// latest release when the user has the update check on.
func (h *Handler) SetVersion(v string) { h.version = v }

type updateView struct {
	Enabled   bool       `json:"enabled"`
	Current   string     `json:"current"`
	Latest    string     `json:"latest,omitempty"`
	Available bool       `json:"available"`
	URL       string     `json:"url,omitempty"`
	Command   string     `json:"command,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
	// Failed is set when turning the check on asked GitHub and got no answer.
	Failed bool `json:"failed,omitempty"`
}

func (h *Handler) updateView() updateView {
	v := updateView{Enabled: h.store.UpdateCheckEnabled(), Current: h.version}
	latest, at := h.store.LatestVersion()
	if !v.Enabled || latest == "" {
		return v
	}
	v.Latest, v.CheckedAt = latest, &at
	if update.Newer(latest, h.version) {
		v.Available = true
		v.URL = update.Page(latest)
		v.Command = update.Command()
	}
	return v
}

// handleUpdate handles GET/POST /api/update, the opt-in check for a newer
// release. GET only reports what is already known. POST turns the check on or
// off, and turning it on asks once straight away so the user sees it work.
func (h *Handler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.success(w, h.updateView())
	case http.MethodPost:
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			h.fail(w, http.StatusBadRequest, errInvalidBody)
			return
		}
		if err := h.store.SetUpdateCheck(body.Enabled); err != nil {
			h.error(w, http.StatusInternalServerError, "could not save setting: "+err.Error())
			return
		}
		failed := body.Enabled && update.Check(r.Context(), h.updates, h.store) != nil
		view := h.updateView()
		view.Failed = failed
		h.success(w, view)
	default:
		h.error(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
