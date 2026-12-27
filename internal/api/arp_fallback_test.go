package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// fakeNetworkTools puts stand-ins first and only on PATH: an nmap that fails,
// as it does when a sweep outlasts the timeout, and an ARP table holding
// 10.0.0.5, 10.9.9.9 and 192.168.77.7. 10.0.0.6 is an unresolved entry.
func fakeNetworkTools(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("needs shell script stand-ins")
	}
	dir := t.TempDir()
	for name, script := range map[string]string{
		"nmap": "exit 1",
		"ip": `[ "$1" = "-4" ] || exit 1
echo "10.0.0.5 dev eth0 lladdr 08:1b:2c:00:00:05 REACHABLE"
echo "10.0.0.6 dev eth0  FAILED"
echo "10.9.9.9 dev eth0 lladdr 08:1b:2c:00:00:09 REACHABLE"
echo "192.168.77.7 dev br0 lladdr 08:1b:2c:00:00:07 REACHABLE"`,
		"arp": `echo "? (10.0.0.5) at 8:1b:2c:0:0:5 on en0 ifscope [ethernet]"
echo "? (10.0.0.6) at (incomplete) on en0 ifscope [ethernet]"
echo "? (10.9.9.9) at 8:1b:2c:0:0:9 on en0 ifscope [ethernet]"
echo "? (192.168.77.7) at 8:1b:2c:0:0:7 on bridge0 ifscope [ethernet]"`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

// #69: when a sweep fails, the devices this machine already knows on that
// network are saved and counted as found. A network that was not part of the
// scan stays out.
func TestMergeARPCoversFailedNetworks(t *testing.T) {
	fakeNetworkTools(t)
	h, store := newTestAPI(t)

	known, fallback := h.mergeARP(context.Background(), nil, []string{"10.0.0.0/8"})
	if known != 2 || fallback != 2 {
		t.Errorf("known, fallback = %d, %d, want 2, 2", known, fallback)
	}
	devices := store.GetDevices()
	if len(devices) != 2 || devices["10.0.0.5"] == nil || devices["10.9.9.9"] == nil {
		t.Errorf("saved devices = %v, want 10.0.0.5 and 10.9.9.9 only", devices)
	}
}

// Where a failed network contains one that was scanned, a device in both is
// counted once, under the scan that worked.
func TestMergeARPCountsOverlapOnce(t *testing.T) {
	fakeNetworkTools(t)
	h, _ := newTestAPI(t)

	known, fallback := h.mergeARP(context.Background(), []string{"10.0.0.0/24"}, []string{"10.0.0.0/8"})
	if known != 2 || fallback != 1 {
		t.Errorf("known, fallback = %d, %d, want 2, 1", known, fallback)
	}
	if known, fallback := h.mergeARP(context.Background(), []string{"10.0.0.0/8"}, nil); known != 2 || fallback != 0 {
		t.Errorf("scanned only: known, fallback = %d, %d, want 2, 0", known, fallback)
	}
	if known, _ := h.mergeARP(context.Background(), nil, nil); known != 0 {
		t.Errorf("no networks: known = %d, want 0", known)
	}
}

// A single-network GET /api/scan that fails still says so, and keeps the
// devices that were already known.
func TestFailedScanRequestKeepsKnownDevices(t *testing.T) {
	fakeNetworkTools(t)
	h, store := newTestAPI(t)

	req := httptest.NewRequest(http.MethodGet, "/api/scan?network=10.0.0.0/16", nil)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if devices := store.GetDevices(); len(devices) != 1 || devices["10.0.0.5"] == nil {
		t.Errorf("saved devices = %v, want 10.0.0.5 only", devices)
	}
}
