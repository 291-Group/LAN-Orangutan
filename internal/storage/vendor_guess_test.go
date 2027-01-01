package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func vendorGuessDevices() map[string]*types.Device {
	return map[string]*types.Device{
		"10.0.0.1": {IP: "10.0.0.1", Vendor: "Intelbras", Type: "Computer", Label: "Gate"},
		"10.0.0.2": {IP: "10.0.0.2", Vendor: "Intelbras", Type: "Computer", CustomType: true},
		"10.0.0.3": {IP: "10.0.0.3", Vendor: "Intel Corporate", Type: "Computer"},
		"10.0.0.4": {IP: "10.0.0.4", Vendor: "Intelbras", Hostname: "office-laptop", Type: "Computer"},
		"10.0.0.5": {IP: "10.0.0.5", Vendor: "Intelbras", Type: "Printer"}, // from an open port
		"10.0.0.6": {IP: "10.0.0.6", Vendor: "Unknown", Type: "Computer"},
		"10.0.0.7": {IP: "10.0.0.7", Vendor: "sonoscape", Type: "Media Player"},
	}
}

var vendorGuessWant = map[string]string{
	"10.0.0.1": "", "10.0.0.2": "Computer", "10.0.0.3": "Computer", "10.0.0.4": "Computer",
	"10.0.0.5": "Printer", "10.0.0.6": "Computer", "10.0.0.7": "",
}

func checkVendorGuesses(t *testing.T, devices map[string]*types.Device) {
	t.Helper()
	for ip, want := range vendorGuessWant {
		if d := devices[ip]; d == nil {
			t.Errorf("%s is missing", ip)
		} else if d.Type != want {
			t.Errorf("%s (%s, %q): type = %q, want %q", ip, d.Vendor, d.Hostname, d.Type, want)
		}
	}
	if d := devices["10.0.0.1"]; d != nil && d.Label != "Gate" {
		t.Errorf("label = %q, want it kept", d.Label)
	}
}

// Types guessed from part of a vendor's name are cleared on upgrade, on disk
// too, and nothing else is.
func TestPartialVendorGuessesClearedOnLoad(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "devices.json")
	data, err := json.Marshal(vendorGuessDevices())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(file, filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	checkVendorGuesses(t, s.devices)

	data, err = os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	saved := map[string]*types.Device{}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	checkVendorGuesses(t, saved)
}

func TestPartialVendorGuessesClearedOnRestore(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ImportBackup(types.Backup{Devices: vendorGuessDevices()}); err != nil {
		t.Fatal(err)
	}
	checkVendorGuesses(t, s.devices)
}
