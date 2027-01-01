package storage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestMarkSeen(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-3 * time.Hour)
	if err := s.UpdateDevice(&types.Device{IP: "10.0.0.2", Label: "NAS", LastSeen: old}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkSeen("10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if d := s.GetDevice("10.0.0.2"); !d.IsRecent() || d.Label != "NAS" {
		t.Errorf("device = %+v, want it seen just now with its label kept", d)
	}
	if err := s.MarkSeen("10.0.0.99"); err == nil {
		t.Error("marking an unknown device should fail")
	}
}

// One device that a scan, the ARP table and mDNS all report is one device.
func TestCountSeenSince(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateDevice(&types.Device{IP: "10.0.0.9", LastSeen: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	found := []types.Device{{IP: "10.0.0.2", MAC: "B8:27:EB:00:00:02"}, {IP: "10.0.0.3"}}
	if err := s.MergeScan("10.0.0.0/24", found); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeSupplemental([]types.Device{{IP: "10.0.0.2", Hostname: "nas"}, {IP: "10.0.0.4"}}); err != nil {
		t.Fatal(err)
	}
	if n := s.CountSeenSince(start); n != 3 {
		t.Errorf("found %d devices, want 3: the one from before is not part of it", n)
	}
}
