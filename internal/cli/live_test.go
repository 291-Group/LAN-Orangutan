package cli

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestLiveViewNoticesChanges(t *testing.T) {
	now := time.Now()
	dev := func(ip, mac, label string, seen time.Time) *types.Device {
		return &types.Device{IP: ip, MAC: mac, Label: label, LastSeen: seen}
	}
	old := now.Add(-2 * time.Hour)
	var v liveView
	v.update([]*types.Device{dev("10.0.0.1", "aa", "A", now), dev("10.0.0.2", "bb", "B", old)}, now)
	if len(v.events) != 0 {
		t.Fatalf("the first look is not a change: %v", v.events)
	}
	// A goes offline, B comes online on a new address, C is new.
	v.update([]*types.Device{dev("10.0.0.1", "aa", "A", old), dev("10.0.0.9", "bb", "B", now), dev("10.0.0.3", "cc", "C", now)}, now)
	got := strings.Join(v.events, "\n")
	for _, want := range []string{"offline  A (10.0.0.1)", "online   B (10.0.0.9)", "new      C (10.0.0.3)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if len(v.events) != 3 {
		t.Errorf("got %d events, want 3", len(v.events))
	}
}

// One machine's IPv4 and IPv6 entries share a MAC address. With only one of
// them online, the order they came in must not make it flip back and forth.
func TestLiveViewSharedMAC(t *testing.T) {
	now := time.Now()
	on := &types.Device{IP: "10.0.0.1", MAC: "aa", LastSeen: now}
	off := &types.Device{IP: "fd00::1", MAC: "aa", LastSeen: now.Add(-3 * time.Hour)}
	var v liveView
	for _, devices := range [][]*types.Device{{on, off}, {off, on}, {on, off}} {
		v.update(devices, now)
	}
	if len(v.events) != 0 {
		t.Errorf("nothing changed, but got %v", v.events)
	}
}

func TestLiveViewFitsTheScreen(t *testing.T) {
	now := time.Now()
	var devices []*types.Device
	for i := range 60 {
		seen := now
		if i < 10 {
			seen = now.Add(-3 * time.Hour)
		}
		devices = append(devices, &types.Device{IP: fmt.Sprintf("10.0.0.%d", i+1), LastSeen: seen, Label: "x\x1b[2J"})
	}
	for _, height := range []int{1, 5, 10, 24, 100} {
		v := liveView{events: []string{"one", "two"}}
		var b bytes.Buffer
		if err := v.draw(&b, devices, now, now, height); err != nil {
			t.Fatal(err)
		}
		if lines := strings.Count(b.String(), "\r\n") + 1; lines > height {
			t.Errorf("height %d: drew %d lines", height, lines)
		}
		if strings.Contains(b.String(), "\x1b[2J") {
			t.Error("a control sequence in a label reached the terminal")
		}
	}
	if devices[0].IP != "10.0.0.11" {
		t.Errorf("online devices should come first, got %s", devices[0].IP)
	}
}
