package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// Each device says whether its MAC is a private (locally administered) one,
// so a script can tell which labels may not stick without decoding the MAC.
func TestDevicesIncludePrivateMAC(t *testing.T) {
	h, store := newTestAPI(t)
	if err := store.MergeDevices([]types.Device{
		{IP: "192.168.1.61", MAC: "a2:b4:c6:d8:e0:f2"},
		{IP: "192.168.1.62", MAC: "a4:83:e7:12:34:56"},
	}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/devices", nil))
	var resp struct {
		Data map[string]map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]bool{"192.168.1.61": true, "192.168.1.62": false} {
		got, ok := resp.Data[ip]["private_mac"].(bool)
		if !ok || got != want {
			t.Errorf("%s private_mac = %v (present %v), want %v", ip, resp.Data[ip]["private_mac"], ok, want)
		}
	}
}
