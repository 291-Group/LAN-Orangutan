package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// GET /api/scan starts a scan. A browser sends the session cookie with a
// top-level GET from another site (SameSite=Lax), so the route must pass the
// same CSRF check as POST /api/scan/start: a plain link must be refused before
// any scan starts.
func TestGetScanNeedsCSRFHeader(t *testing.T) {
	h, _ := newTestAPI(t)

	// What a link on another site sends: no X-Requested-With, no JSON type.
	for _, path := range []string{"/api/scan?network=all", "/api/scan/?network=192.168.1.0/24"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "CSRF") {
			t.Errorf("GET %s without the header = %d %s, want 403 CSRF", path, rec.Code, rec.Body.String())
		}
	}

	// With the header the request gets past the CSRF check to the handler,
	// which then rejects the bad network on its own terms.
	req := httptest.NewRequest(http.MethodGet, "/api/scan?network=nonsense", nil)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("GET /api/scan with the header = %d %s, want 400 from the handler", rec.Code, rec.Body.String())
	}
}

// Read-only GET routes stay open to a plain GET, as before.
func TestReadOnlyGetsSkipCSRF(t *testing.T) {
	h, _ := newTestAPI(t)
	for _, path := range []string{"/api/devices", "/api/scan/progress", "/api/status", "/api/stats"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusForbidden {
			t.Errorf("GET %s = 403, want it served without the CSRF header", path)
		}
	}
}

func apiPost(h *Handler, path, contentType, site, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// A page can send text/plain;charset=application/json cross-site without
// asking first. It contains the words but is not JSON, so it is refused.
func TestCSRFParsesContentType(t *testing.T) {
	h, _ := newTestAPI(t)
	for _, ct := range []string{"text/plain;charset=application/json", "text/plain; application/json", "text/plain"} {
		rec := apiPost(h, "/api/groups", ct, "", `{"action":"add","name":"Den"}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("Content-Type %q = %d, want 403", ct, rec.Code)
		}
	}
	if rec := apiPost(h, "/api/groups", "application/json; charset=utf-8", "same-origin", `{"action":"add","name":"Den"}`); rec.Code != http.StatusOK {
		t.Errorf("real JSON from our own page = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// Whatever it sends, a request the browser marks as started by another site
// cannot change anything.
func TestCSRFRefusesCrossSite(t *testing.T) {
	h, _ := newTestAPI(t)
	for _, site := range []string{"cross-site", "same-site"} {
		rec := apiPost(h, "/api/groups", "application/json", site, `{"action":"add","name":"Den"}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("Sec-Fetch-Site %s = %d, want 403", site, rec.Code)
		}
	}
}

// Over plain HTTP to anything but localhost a browser sends no Sec-Fetch-Site.
// The dashboard's own calls are still identified by Origin and Content-Type
// (GitHub #72).
func TestCSRFAcceptsSameOriginOverPlainHTTP(t *testing.T) {
	h, _ := newTestAPI(t)
	req := httptest.NewRequest(http.MethodPost, "/api/groups", strings.NewReader(`{"action":"add","name":"Den"}`))
	req.Host = "192.168.1.10:291"
	req.Header.Set("Origin", "http://192.168.1.10:291")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("same-origin plain HTTP POST = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestRequestBodyIsCapped(t *testing.T) {
	h, _ := newTestAPI(t)
	// A valid request padded past the limit: without the cap it would succeed.
	big := `{"action":"add","name":"Den"` + strings.Repeat(" ", maxBodyBytes) + `}`
	if rec := apiPost(h, "/api/groups", "application/json", "", big); rec.Code != http.StatusBadRequest {
		t.Errorf("oversized body = %d, want 400", rec.Code)
	}
	small := `{"action":"add","name":"Den"}`
	if rec := apiPost(h, "/api/groups", "application/json", "", small); rec.Code != http.StatusOK {
		t.Errorf("normal body = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// A scan started from the dashboard or API must be a local network, not the
// internet.
func TestScanRefusesNonLocalRanges(t *testing.T) {
	h, _ := newTestAPI(t)
	for _, cidr := range []string{"8.8.8.0/24", "0.0.0.0/0", "10.0.0.0/8"} {
		req := httptest.NewRequest(http.MethodPost, "/api/scan/start?network="+cidr, nil)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "network.notLocal") {
			t.Errorf("scan %s = %d %s, want 400 network.notLocal", cidr, rec.Code, rec.Body.String())
		}
	}
	rec := apiPost(h, "/api/scan/networks", "application/json", "", `{"networks":["8.8.8.0/24"]}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "network.notLocal") {
		t.Errorf("saving 8.8.8.0/24 as a network = %d %s, want 400 network.notLocal", rec.Code, rec.Body.String())
	}
	if rec := apiPost(h, "/api/scan/networks", "application/json", "", `{"networks":["192.168.77.0/24"]}`); rec.Code != http.StatusOK {
		t.Errorf("saving a private /24 = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// A backup is checked like the same settings entered one by one.
func TestRestoreChecksContents(t *testing.T) {
	h, _ := newTestAPI(t)
	bad := `{"created_at":"2026-12-01T00:00:00Z","devices":{},"snapshots":[],
	  "state":{"webhooks":[{"id":"abcdefabcdef","url":"ftp://x","events":["device.new"],"enabled":true}]}}`
	rec := apiPost(h, "/api/backup/restore", "application/json", "", bad)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("backup with a bad webhook URL = %d %s, want 400", rec.Code, rec.Body.String())
	}
	public := `{"created_at":"2026-12-01T00:00:00Z","devices":{},"snapshots":[],"state":{"networks":["8.8.8.0/24"]}}`
	if rec := apiPost(h, "/api/backup/restore", "application/json", "", public); rec.Code != http.StatusBadRequest {
		t.Errorf("backup with a public network = %d %s, want 400", rec.Code, rec.Body.String())
	}
}
