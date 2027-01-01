package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/update"
)

func TestUpdateCheck(t *testing.T) {
	h, store := newTestAPI(t)
	h.SetVersion("4.1.0")
	var asked atomic.Int32
	down := false
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"v4.2.0"}`))
	}))
	defer gh.Close()
	h.updates = update.Client{URL: gh.URL}

	call := func(method, body string) updateView {
		t.Helper()
		req := httptest.NewRequest(method, "/api/update", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var resp struct {
			Success bool       `json:"success"`
			Data    updateView `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.Success {
			t.Fatalf("%s: %d %s", method, rec.Code, rec.Body)
		}
		return resp.Data
	}

	if v := call(http.MethodGet, ""); v.Enabled || v.Available || asked.Load() != 0 {
		t.Fatalf("before opting in: %+v, asked %d", v, asked.Load())
	}
	v := call(http.MethodPost, `{"enabled":true}`)
	if !v.Enabled || !v.Available || v.Latest != "4.2.0" || v.URL != update.Page("4.2.0") || asked.Load() != 1 {
		t.Fatalf("turned on: %+v, asked %d", v, asked.Load())
	}
	if v := call(http.MethodGet, ""); !v.Available || asked.Load() != 1 {
		t.Errorf("GET should only report: %+v, asked %d", v, asked.Load())
	}
	if v := call(http.MethodPost, `{"enabled":false}`); v.Enabled || v.Available || asked.Load() != 1 {
		t.Errorf("turned off: %+v, asked %d", v, asked.Load())
	}

	// GitHub being unreachable leaves the choice on and says so.
	down = true
	if v := call(http.MethodPost, `{"enabled":true}`); !v.Enabled || !v.Failed || v.Available {
		t.Errorf("unreachable: %+v", v)
	}
	if !store.UpdateCheckEnabled() {
		t.Error("the choice was lost")
	}
}

func TestUpdateCheckRefusesOtherSites(t *testing.T) {
	h, store := newTestAPI(t)
	req := httptest.NewRequest(http.MethodPost, "/api/update", strings.NewReader(`{"enabled":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || store.UpdateCheckEnabled() {
		t.Errorf("code %d, on = %v", rec.Code, store.UpdateCheckEnabled())
	}
}
