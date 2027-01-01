package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestAPIHistoryAndMACFormat(t *testing.T) {
	h, store := newTestAPI(t)
	now := time.Now()
	hist := types.OnlineHistory{{From: now.Add(-9 * time.Hour), To: now.Add(-5 * time.Hour)}}
	if err := store.UpdateDevice(&types.Device{IP: "10.0.0.5", MAC: "D8:5E:D3:43:15:9C", LastSeen: now, OnlineSince: now.Add(-time.Hour), OnlineHistory: hist}); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	for _, c := range []struct {
		method, path, body string
		code               int
		has                string
	}{
		{"GET", "/api/device/history?ip=10.0.0.5", "", 200, `"events":[{"online":true`},
		{"GET", "/api/device/history?ip=10.0.0.6", "", 404, "device.notFound"},
		{"GET", "/api/device/history", "", 400, ""},
		{"POST", "/api/device/history?ip=10.0.0.5", "{}", 405, ""},
		{"POST", "/api/settings/history", `{"days":60}`, 200, `"days":60`},
		{"POST", "/api/settings/history", `{"days":-4}`, 200, `"days":0`},
		{"POST", "/api/settings/history", `{"days":null}`, 200, `"days":30`},
		{"POST", "/api/settings/history", `{}`, 400, "days.required"},
		{"POST", "/api/settings/mac-format", `{"format":"dot4"}`, 200, `"format":"dot4"`},
		{"POST", "/api/settings/mac-format", `{"format":"x"}`, 400, "macFormat.unknown"},
		{"GET", "/api/settings/mac-format", "", 200, `"format":"dot4"`},
		// Scripts keep reading colons, whatever is shown on screen.
		{"GET", "/api/device?ip=10.0.0.5", "", 200, `"mac":"D8:5E:D3:43:15:9C"`},
		{"GET", "/api/devices?format=csv", "", 200, "D8:5E:D3:43:15:9C"},
		{"GET", "/api/report", "", 200, "d85e.d343.159c"},
	} {
		code, body := call(c.method, c.path, c.body)
		if code != c.code || !strings.Contains(body, c.has) {
			t.Errorf("%s %s %s = %d %.300s", c.method, c.path, c.body, code, body)
		}
	}
	for _, p := range []string{"/api/devices", "/api/device?ip=10.0.0.5"} {
		if _, body := call(http.MethodGet, p, ""); strings.Contains(body, "online_history") {
			t.Errorf("%s carries the whole history", p)
		}
	}
}
