package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// scanTimeLimit is how long the scan of one network may take.
func (h *Handler) scanTimeLimit() time.Duration {
	return time.Duration(h.store.ScanTimeLimitOrDefault(h.cfg.Scanning.ScanTimeLimit)) * time.Minute
}

// handleScanTimeLimit handles GET/POST /api/scan/time-limit, the most minutes
// the scan of one network may take. It applies from the next scan.
func (h *Handler) handleScanTimeLimit(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		// A pointer, so a body without "minutes" is refused, not read as 0.
		var body struct {
			Minutes *int `json:"minutes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			h.fail(w, http.StatusBadRequest, errInvalidBody)
			return
		}
		if body.Minutes == nil {
			h.fail(w, http.StatusBadRequest, uerr.New("minutes.required", "minutes is required"))
			return
		}
		if err := h.store.SetScanTimeLimit(body.Minutes); err != nil {
			h.error(w, http.StatusInternalServerError, "could not save setting: "+err.Error())
			return
		}
	default:
		h.error(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	h.success(w, map[string]int{
		"minutes": h.store.ScanTimeLimitOrDefault(h.cfg.Scanning.ScanTimeLimit),
		"default": h.cfg.Scanning.ScanTimeLimit,
	})
}

// allowLongResponse lifts the server's write timeout for a request that waits
// for a scan of n networks. Without this the scan finished and was saved, but
// after 30 seconds there was nobody left to tell.
func (h *Handler) allowLongResponse(w http.ResponseWriter, n int) {
	limit := time.Duration(n)*h.scanTimeLimit() + time.Minute
	// Not every ResponseWriter supports this (the tests' does not), and the
	// scan is worth running either way.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(limit))
}
