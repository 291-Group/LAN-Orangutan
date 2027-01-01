package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/scanner"
	"github.com/291-Group/LAN-Orangutan/internal/types"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

const (
	// beforeWakeWait is how long a device gets to show that it is already on
	// before a wake-up packet is sent, and checkWait how long one check takes.
	beforeWakeWait = 1500 * time.Millisecond
	checkWait      = 3 * time.Second
)

// answering is a variable so tests do not have to reach real devices.
var answering = scanner.Answering

// postedDevice reads the device named in a POST body. Only listed devices can
// be named, so these requests cannot send anything to an address of the
// caller's choosing. It answers the request itself and returns nil when there
// is no such device.
func (h *Handler) postedDevice(w http.ResponseWriter, r *http.Request) *types.Device {
	if r.Method != http.MethodPost {
		h.error(w, http.StatusMethodNotAllowed, "method not allowed")
		return nil
	}
	var body struct {
		IP string `json:"ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.fail(w, http.StatusBadRequest, errInvalidBody)
		return nil
	}
	if body.IP == "" {
		h.fail(w, http.StatusBadRequest, errIPRequired)
		return nil
	}
	d := h.store.GetDevice(body.IP)
	if d == nil {
		h.fail(w, http.StatusNotFound, uerr.Newf("device.notFound", "no device at %s", "ip", body.IP))
	}
	return d
}

// handleDeviceWake handles POST /api/device/wake: send a Wake-on-LAN packet to
// a device in the list. "answering" says whether the device already answered
// before that, in which case nobody can tell later whether the packet did
// anything.
func (h *Handler) handleDeviceWake(w http.ResponseWriter, r *http.Request) {
	d := h.postedDevice(w, r)
	if d == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), beforeWakeWait)
	already := answering(ctx, d.IP)
	cancel()
	if err := scanner.Wake(d); err != nil {
		status := http.StatusInternalServerError
		if _, ok := uerr.Of(err); ok {
			status = http.StatusBadRequest
		}
		h.fail(w, status, err)
		return
	}
	h.success(w, map[string]any{"ip": d.IP, "sent": true, "answering": already})
}

// handleDeviceCheck handles POST /api/device/check: ask a device in the list
// whether it is there right now, and record that it was seen if so.
func (h *Handler) handleDeviceCheck(w http.ResponseWriter, r *http.Request) {
	d := h.postedDevice(w, r)
	if d == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), checkWait)
	defer cancel()
	yes := answering(ctx, d.IP)
	if yes {
		if err := h.store.MarkSeen(d.IP); err != nil {
			h.fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	h.success(w, map[string]any{"ip": d.IP, "answering": yes})
}
