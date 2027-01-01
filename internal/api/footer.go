package api

import (
	"encoding/json"
	"net/http"

	"github.com/291-Group/LAN-Orangutan/internal/storage"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// handleFooter handles GET/POST /api/footer, the user's own line in the page
// footer. POST changes "text", "visible" or both.
func (h *Handler) handleFooter(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var body struct {
			Text    *string `json:"text"`
			Visible *bool   `json:"visible"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Text == nil && body.Visible == nil) {
			h.fail(w, http.StatusBadRequest, errInvalidBody)
			return
		}
		if err := h.store.SetFooter(body.Text, body.Visible); err != nil {
			if _, ok := uerr.Of(err); ok {
				h.fail(w, http.StatusBadRequest, err)
				return
			}
			h.error(w, http.StatusInternalServerError, "could not save setting: "+err.Error())
			return
		}
	default:
		h.error(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	text, visible := h.store.Footer()
	h.success(w, map[string]any{"text": text, "visible": visible, "max": storage.MaxFooterLen})
}
