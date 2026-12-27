package storage

import (
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/scanner"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func vendorEdit(v string) DeviceEdit { return DeviceEdit{CustomVendor: &v} }

// #61: the user can correct a vendor; scans keep updating the detected one
// underneath, and clearing it goes back to what was detected.
func TestCustomVendor_SetAndClear(t *testing.T) {
	s := newTestStorage(t)
	ip := "192.168.1.40"
	if err := s.MergeDevices([]types.Device{{IP: ip, MAC: "aa:bb:cc:00:00:40", Vendor: "Espressif Inc."}}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditDevice(ip, vendorEdit("  Shelly  ")); err != nil {
		t.Fatalf("EditDevice: %v", err)
	}
	dev := s.GetDevice(ip)
	if dev.CustomVendor != "Shelly" {
		t.Fatalf("custom vendor = %q, want trimmed Shelly", dev.CustomVendor)
	}
	if dev.Vendor != "Espressif Inc." {
		t.Fatalf("detected vendor changed to %q", dev.Vendor)
	}
	if got := scanner.DeviceVendor(dev); got != "Shelly" {
		t.Fatalf("DeviceVendor = %q", got)
	}
	if !isCurated(dev) {
		t.Fatal("a device with a custom vendor should count as curated")
	}

	if err := s.EditDevice(ip, vendorEdit("")); err != nil {
		t.Fatal(err)
	}
	dev = s.GetDevice(ip)
	if dev.CustomVendor != "" || scanner.DeviceVendor(dev) != "Espressif Inc." {
		t.Fatalf("after clear: custom=%q shown=%q", dev.CustomVendor, scanner.DeviceVendor(dev))
	}
}

func TestCustomVendor_LeftAloneByOtherEdits(t *testing.T) {
	s := newTestStorage(t)
	ip := "192.168.1.41"
	if err := s.MergeDevices([]types.Device{{IP: ip}}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditDevice(ip, vendorEdit("Sonos")); err != nil {
		t.Fatal(err)
	}
	// The older call, used by everything that does not know about vendors.
	if err := s.UpdateDeviceFields(ip, strptr("Kitchen"), nil, nil, nil, nil, nil, strptr("Speaker"), nil); err != nil {
		t.Fatal(err)
	}
	if got := s.GetDevice(ip).CustomVendor; got != "Sonos" {
		t.Fatalf("custom vendor = %q, want Sonos", got)
	}
}

func TestCustomVendor_Rejected(t *testing.T) {
	s := newTestStorage(t)
	ip := "192.168.1.42"
	if err := s.MergeDevices([]types.Device{{IP: ip}}); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{
		"control character": "bad\x00name",
		"newline":           "two\nlines",
		"too long":          strings.Repeat("a", MaxCustomVendorLen+1),
	} {
		label := "should not stick"
		// A bad vendor must stop the whole edit, not just its own field.
		if err := s.EditDevice(ip, DeviceEdit{Label: &label, CustomVendor: &v}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	dev := s.GetDevice(ip)
	if dev.CustomVendor != "" || dev.Label != "" {
		t.Fatalf("a rejected edit changed the device: vendor=%q label=%q", dev.CustomVendor, dev.Label)
	}
	if err := s.EditDevice(ip, vendorEdit(strings.Repeat("a", MaxCustomVendorLen))); err != nil {
		t.Fatalf("a %d-character vendor should be accepted: %v", MaxCustomVendorLen, err)
	}
}

// Every scan path leaves the user's vendor alone, while the detected one
// still updates.
func TestCustomVendor_SurvivesScans(t *testing.T) {
	s := newTestStorage(t)
	ip, mac := "192.168.1.43", "aa:bb:cc:00:00:43"
	if err := s.MergeDevices([]types.Device{{IP: ip, MAC: mac}}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditDevice(ip, vendorEdit("Ubiquiti")); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeDevices([]types.Device{{IP: ip, MAC: mac, Vendor: "Detected Co."}}); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeSupplemental([]types.Device{{IP: ip, MAC: mac, Vendor: "Other Co."}}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateDevice(&types.Device{IP: ip, MAC: mac, Vendor: "Updated Co."}); err != nil {
		t.Fatal(err)
	}
	dev := s.GetDevice(ip)
	if dev.CustomVendor != "Ubiquiti" {
		t.Fatalf("custom vendor = %q after scans", dev.CustomVendor)
	}
	if dev.Vendor == "" {
		t.Fatal("the detected vendor should still update underneath the custom one")
	}
}

// A device that moves to a new IP (matched by MAC) keeps its vendor.
func TestCustomVendor_FollowsMovedDevice(t *testing.T) {
	s := newTestStorage(t)
	mac := "aa:bb:cc:00:00:44"
	if err := s.MergeDevices([]types.Device{{IP: "192.168.1.44", MAC: mac}}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditDevice("192.168.1.44", vendorEdit("Brother")); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeDevices([]types.Device{{IP: "192.168.1.45", MAC: mac}}); err != nil {
		t.Fatal(err)
	}
	dev := s.GetDevice("192.168.1.45")
	if dev == nil {
		t.Fatal("moved device not found at its new address")
	}
	if dev.CustomVendor != "Brother" {
		t.Fatalf("custom vendor = %q after the move", dev.CustomVendor)
	}
}
