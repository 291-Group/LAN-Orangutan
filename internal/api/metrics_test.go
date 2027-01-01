package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/auth"
	"github.com/291-Group/LAN-Orangutan/internal/config"
	"github.com/291-Group/LAN-Orangutan/internal/storage"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func metricsServer(t *testing.T, password string) (*Handler, *auth.Authenticator, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "scan_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := store.MergeScan("192.168.1.0/24", []types.Device{
		{IP: "192.168.1.2", MAC: "AA:BB:CC:00:00:02", LastSeen: now},
		{IP: "192.168.1.3", MAC: "AA:BB:CC:00:00:03", LastSeen: now},
	}); err != nil {
		t.Fatal(err)
	}
	group := "Server"
	if err := store.EditDevice("192.168.1.2", storage.DeviceEdit{Group: &group}); err != nil {
		t.Fatal(err)
	}
	store.SetLastScan("192.168.1.0/24", time.Unix(1700000000, 0))
	store.SetLastDuration("192.168.1.0/24", 3.5)
	authn, err := auth.New(password, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(store, config.Default(), authn)
	h.SetVersion("9.9.9")
	return h, authn, authn.Middleware(http.HandlerFunc(h.Metrics))
}

func TestMetrics(t *testing.T) {
	_, _, srv := metricsServer(t, "")
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Fatalf("status %d, type %q", w.Code, w.Header().Get("Content-Type"))
	}
	for _, line := range []string{
		`lan_orangutan_info{version="9.9.9"} 1`,
		`lan_orangutan_devices 2`,
		`lan_orangutan_devices_online 2`,
		`lan_orangutan_devices_unexpected 2`,
		`lan_orangutan_devices_missing 0`,
		`lan_orangutan_group_devices{group="Server"} 1`,
		`lan_orangutan_last_scan_timestamp_seconds{network="192.168.1.0/24"} 1700000000`,
		`lan_orangutan_last_scan_duration_seconds{network="192.168.1.0/24"} 3.500`,
	} {
		if !strings.Contains(w.Body.String(), "\n"+line+"\n") {
			t.Errorf("missing %q in:\n%s", line, w.Body.String())
		}
	}
	if strings.Contains(w.Body.String(), "192.168.1.2") {
		t.Error("metrics should not name devices")
	}
	if got := metricLabel("a\"b\\c\nd"); got != `a\"b\\c\nd` {
		t.Errorf("label escaping: %q", got)
	}
}

func TestMetricsNeedsCredentials(t *testing.T) {
	_, _, srv := metricsServer(t, "correct horse battery")
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer lano_wrong")
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	// 401, not a redirect to the login page, which a scraper would follow and
	// then fail to parse.
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", w.Code)
	}
	if strings.Contains(w.Body.String(), "lan_orangutan_devices") {
		t.Error("numbers leaked without credentials")
	}
}
