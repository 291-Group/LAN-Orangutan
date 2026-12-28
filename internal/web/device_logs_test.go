package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestDashboardShowsMACInChosenFormat(t *testing.T) {
	h, _ := newTestHandler(t, "")
	if err := h.store.MergeDevices([]types.Device{{
		IP: "192.168.1.10", MAC: "74:E9:BF:9E:FE:C0", Hostname: "phone",
	}}); err != nil {
		t.Fatal(err)
	}

	render := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.handleIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("index status = %d", rec.Code)
		}
		return rec.Body.String()
	}

	body := render()
	if !strings.Contains(body, "74:E9:BF:9E:FE:C0") {
		t.Error("default dashboard should show the colon MAC format")
	}
	if !strings.Contains(body, "openDeviceLogs('192.168.1.10')") || !strings.Contains(body, `id="logs-modal"`) {
		t.Error("dashboard should render the logs button and log pop-up")
	}

	format := types.MACFormatHyphen
	if err := h.store.SetMACFormatOverride(&format); err != nil {
		t.Fatal(err)
	}
	body = render()
	if !strings.Contains(body, "74e9-bf9e-fec0") {
		t.Error("dashboard should show the hyphen MAC format when selected")
	}
	if strings.Contains(body, "74:E9:BF:9E:FE:C0") {
		t.Error("dashboard should not also show the colon MAC format")
	}
}

func TestDashboardShowsLastChangeAsDateTime(t *testing.T) {
	h, _ := newTestHandler(t, "")
	loc := time.Local
	seen := time.Date(2026, 12, 28, 10, 0, 0, 0, loc)
	if err := h.store.MergeDevices([]types.Device{
		{IP: "192.168.1.10", MAC: "74:E9:BF:9E:FE:C0", Hostname: "phone"},
		{IP: "192.168.1.11", MAC: "74:E9:BF:9E:FE:C1", Hostname: "tablet"},
	}); err != nil {
		t.Fatal(err)
	}
	// MergeDevices stamps FirstSeen and LastSeen with now, so pin both devices
	// to known times: phone's last sighting is before its offline log (the log
	// wins), tablet has no logs and is seen after it was added (last seen wins,
	// not first added).
	tablet := h.store.GetDevice("192.168.1.11")
	tablet.FirstSeen = time.Date(2026, 12, 28, 9, 5, 0, 0, loc)
	tablet.LastSeen = time.Date(2026, 12, 28, 14, 10, 0, 0, loc)
	if err := h.store.UpdateDevice(tablet); err != nil {
		t.Fatal(err)
	}
	phone := h.store.GetDevice("192.168.1.10")
	phone.FirstSeen = time.Date(2026, 12, 28, 8, 0, 0, 0, loc)
	phone.LastSeen = seen
	if err := h.store.UpdateDevice(phone); err != nil {
		t.Fatal(err)
	}
	change := time.Date(2026, 12, 28, 13, 52, 0, 0, loc)
	if err := h.store.AppendDeviceLogs([]types.DeviceLog{{
		IP: "192.168.1.10", MAC: "74:E9:BF:9E:FE:C0", Event: types.DeviceLogOffline, Time: change,
	}}); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	h.handleIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Last Change") {
		t.Error("table header should be labelled Last Change")
	}
	if strings.Contains(body, "Last Seen") {
		t.Error("table header should no longer say Last Seen")
	}
	if !strings.Contains(body, "2026-12-28 13:52") {
		t.Error("dashboard should show the latest online/offline time as YYYY-MM-DD HH:MM")
	}
	// A device with no log entries shows when it was last seen.
	if !strings.Contains(body, "2026-12-28 14:10") {
		t.Error("dashboard should fall back to the last-seen time when no log entry exists")
	}
}

func TestDashboardOnlyShowsOnlineAndOffline(t *testing.T) {
	h, _ := newTestHandler(t, "")
	if err := h.store.MergeDevices([]types.Device{
		{IP: "192.168.1.10", MAC: "74:E9:BF:9E:FE:C0", Hostname: "phone"},
		{IP: "192.168.1.11", MAC: "74:E9:BF:9E:FE:C1", Hostname: "tablet"},
	}); err != nil {
		t.Fatal(err)
	}
	// Seen half an hour ago: under the old one-hour rule this was the yellow
	// "seen recently" state, but there are only two states now.
	stale := h.store.GetDevice("192.168.1.10")
	stale.LastSeen = time.Now().Add(-30 * time.Minute)
	if err := h.store.UpdateDevice(stale); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	h.handleIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-status="online"`) {
		t.Error("dashboard should mark the freshly seen device online")
	}
	if !strings.Contains(body, `data-status="offline"`) {
		t.Error("dashboard should mark the device not seen for 30 minutes offline")
	}
	if strings.Contains(body, "status-seen") || strings.Contains(body, `data-status="seen"`) {
		t.Error("dashboard should not have a third yellow status state")
	}
	if strings.Contains(body, "legend-dot seen") {
		t.Error("status legend should only list online and offline")
	}
}
