package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// #61: POST /api/device takes custom_vendor, and the CSV export shows it.
func TestAPICustomVendor(t *testing.T) {
	h, store := newTestAPI(t)
	ip := "192.168.1.50"
	if err := store.MergeDevices([]types.Device{{IP: ip, MAC: "aa:bb:cc:00:00:50", Vendor: "Espressif Inc."}}); err != nil {
		t.Fatal(err)
	}
	rec := apiPost(h, "/api/device", "application/json", "same-origin", `{"ip":"`+ip+`","custom_vendor":" Shelly "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body.String())
	}
	if got := store.GetDevice(ip).CustomVendor; got != "Shelly" {
		t.Fatalf("stored vendor = %q", got)
	}

	req := httptestGet("/api/devices?format=csv")
	out := serve(h, req).Body.String()
	if !strings.Contains(out, "Shelly") || strings.Contains(out, "Espressif") {
		t.Fatalf("CSV should show the user's vendor:\n%s", out)
	}

	// A bad value is refused with a code the page can translate.
	rec = apiPost(h, "/api/device", "application/json", "same-origin", `{"ip":"`+ip+`","custom_vendor":"`+strings.Repeat("a", 101)+`"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"vendor.tooLong"`) {
		t.Fatalf("too long = %d %s", rec.Code, rec.Body.String())
	}
}

// #61: POST /api/networks/name names a network, and GET /api/networks shows it.
func TestAPINetworkName(t *testing.T) {
	h, store := newTestAPI(t)
	rec := apiPost(h, "/api/networks/name", "application/json", "same-origin", `{"cidr":"192.168.0.9/24","name":"Home Network"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data["cidr"] != "192.168.0.0/24" || resp.Data["name"] != "Home Network" {
		t.Fatalf("response = %v", resp.Data)
	}
	if got := store.NetworkNames()["192.168.0.0/24"]; got != "Home Network" {
		t.Fatalf("stored = %q", got)
	}

	for _, body := range []string{`{"cidr":"nope","name":"x"}`, `{"cidr":"10.0.0.0/8","name":"bad\nname"}`} {
		if rec := apiPost(h, "/api/networks/name", "application/json", "same-origin", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", body, rec.Code)
		}
	}
	// Changing a name is a state change like any other: cross-site is refused.
	if rec := apiPost(h, "/api/networks/name", "application/json", "cross-site", `{"cidr":"192.168.0.0/24","name":"Owned"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site = %d, want 403", rec.Code)
	}
	if rec := serve(h, httptestGet("/api/networks/name")); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %d, want 405", rec.Code)
	}
}

func httptestGet(path string) *http.Request { return httptest.NewRequest(http.MethodGet, path, nil) }

func serve(h *Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
