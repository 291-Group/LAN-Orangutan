package cli

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/storage"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestFindDevice(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "scan_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := store.MergeScan("192.168.1.0/24", []types.Device{
		{IP: "192.168.1.2", MAC: "AA:BB:CC:00:00:02", Hostname: "nas", LastSeen: now},
		{IP: "192.168.1.3", MAC: "AA:BB:CC:00:00:03", Hostname: "printer", LastSeen: now},
		{IP: "192.168.1.4", MAC: "AA:BB:CC:00:00:04", Hostname: "twin", LastSeen: now},
		{IP: "192.168.1.5", MAC: "AA:BB:CC:00:00:05", Hostname: "twin", LastSeen: now},
	}); err != nil {
		t.Fatal(err)
	}
	// A label that is also another device's hostname: the label wins.
	label := "Printer"
	if err := store.EditDevice("192.168.1.2", storage.DeviceEdit{Label: &label}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"192.168.1.3":       "192.168.1.3",
		"aa-bb-cc-00-00-03": "192.168.1.3",
		"printer":           "192.168.1.2",
		"NAS":               "192.168.1.2",
	} {
		if d, err := findDevice(store, name); err != nil || d.IP != want {
			t.Errorf("findDevice(%q) = %v, %v; want %s", name, d, err, want)
		}
	}
	if _, err := findDevice(store, "twin"); err == nil || !strings.Contains(err.Error(), "192.168.1.4, 192.168.1.5") {
		t.Errorf("a shared name should list its devices, got %v", err)
	}
	for _, name := range []string{"", "nope"} {
		if _, err := findDevice(store, name); err == nil {
			t.Errorf("findDevice(%q) should fail", name)
		}
	}
}

func TestWaitUntil(t *testing.T) {
	calls := 0
	third := func(context.Context) bool { calls++; return calls == 3 }
	if !waitUntil(context.Background(), time.Millisecond, third) || calls != 3 {
		t.Errorf("should stop at the first yes, after %d calls", calls)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if waitUntil(ctx, time.Millisecond, func(context.Context) bool { return false }) {
		t.Error("should give up when time is up")
	}
}
