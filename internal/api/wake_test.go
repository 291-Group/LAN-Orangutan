package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestAPIDeviceCheck(t *testing.T) {
	h, store := newTestAPI(t)
	old := time.Now().Add(-3 * time.Hour)
	if err := store.UpdateDevice(&types.Device{IP: "10.0.0.5", MAC: "D8:5E:D3:43:15:9C", LastSeen: old}); err != nil {
		t.Fatal(err)
	}
	on := false
	before := answering
	answering = func(context.Context, string) bool { return on }
	defer func() { answering = before }()

	call := func(method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	const known = `{"ip":"10.0.0.5"}`
	if code, body := call("POST", "/api/device/check", known); code != 200 || !strings.Contains(body, `"answering":false`) {
		t.Errorf("no answer: %d %s", code, body)
	}
	if store.GetDevice("10.0.0.5").IsOnline() {
		t.Error("a device that did not answer was marked as seen")
	}
	on = true
	if code, body := call("POST", "/api/device/check", known); code != 200 || !strings.Contains(body, `"answering":true`) {
		t.Errorf("answer: %d %s", code, body)
	}
	if !store.GetDevice("10.0.0.5").IsRecent() {
		t.Error("a device that answered should be marked as seen")
	}
	for _, path := range []string{"/api/device/check", "/api/device/wake"} {
		for _, c := range []struct {
			method, body string
			code         int
		}{
			{"GET", "", 405},
			{"POST", "nonsense", 400},
			{"POST", "{}", 400},
			{"POST", `{"ip":"8.8.8.8"}`, 404}, // only devices in the list
		} {
			if code, body := call(c.method, path, c.body); code != c.code {
				t.Errorf("%s %s %s = %d %s, want %d", c.method, path, c.body, code, body, c.code)
			}
		}
	}
}
