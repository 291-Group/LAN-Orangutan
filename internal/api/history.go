package api

import (
	"encoding/json"
	"net/http"

	"github.com/291-Group/LAN-Orangutan/internal/storage"
	"github.com/291-Group/LAN-Orangutan/internal/types"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// handleDeviceHistory handles GET /api/device/history?ip=, when a device came
// online and went offline, newest first.
func (h *Handler) handleDeviceHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.error(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ip := r.URL.Query().Get("ip")
	if ip == "" {
		h.fail(w, http.StatusBadRequest, errIPRequired)
		return
	}
	d := h.store.GetDevice(ip)
	if d == nil {
		h.fail(w, http.StatusNotFound, uerr.Newf("device.notFound", "no device at %s", "ip", ip))
		return
	}
	h.success(w, map[string]any{
		"ip":     d.IP,
		"online": d.IsOnline(),
		"days":   h.store.HistoryDays(),
		"events": d.History(),
	})
}

// handleHistoryDays handles GET/POST /api/settings/history, how many days of
// online history each device keeps. 0 keeps none; null goes back to the
// default.
func (h *Handler) handleHistoryDays(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var body map[string]*int
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			h.fail(w, http.StatusBadRequest, errInvalidBody)
			return
		}
		days, ok := body["days"]
		if !ok {
			h.fail(w, http.StatusBadRequest, uerr.New("days.required", "days is required"))
			return
		}
		if err := h.store.SetHistoryDays(days); err != nil {
			h.error(w, http.StatusInternalServerError, "could not save setting: "+err.Error())
			return
		}
	default:
		h.error(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	h.success(w, map[string]int{"days": h.store.HistoryDays(), "default": storage.DefaultHistoryDays})
}

// handleMACFormat handles GET/POST /api/settings/mac-format, how MAC addresses
// are written on screen.
func (h *Handler) handleMACFormat(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var body struct {
			Format string `json:"format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			h.fail(w, http.StatusBadRequest, errInvalidBody)
			return
		}
		if err := h.store.SetMACFormat(body.Format); err != nil {
			h.fail(w, inputStatus(err), err)
			return
		}
	default:
		h.error(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	formats := make([]string, len(types.MACFormats))
	for i, f := range types.MACFormats {
		formats[i] = f.ID
	}
	h.success(w, map[string]any{"format": h.store.MACFormat(), "formats": formats})
}
