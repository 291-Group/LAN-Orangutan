package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// "list --format json" (and "export x.json") carry private_mac, so a script
// can tell which devices use a self-chosen MAC address that may change.
func TestDeviceJSONCarriesPrivateMAC(t *testing.T) {
	var buf bytes.Buffer
	err := writeDevicesJSON(&buf, []*types.Device{
		{IP: "192.168.1.61", MAC: "a2:b4:c6:d8:e0:f2"},
		{IP: "192.168.1.62", MAC: "a4:83:e7:12:34:56"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0]["private_mac"] != true || got[1]["private_mac"] != false {
		t.Fatalf("private_mac = %v, %v; want true, false", got[0]["private_mac"], got[1]["private_mac"])
	}
}

// #61: the JSON list shows the vendor as displayed, plus both halves, so a
// script can tell a corrected vendor from a detected one.
func TestDeviceJSONCarriesCustomVendor(t *testing.T) {
	var buf bytes.Buffer
	err := writeDevicesJSON(&buf, []*types.Device{
		{IP: "192.168.1.63", MAC: "a4:83:e7:12:34:56", Vendor: "Espressif Inc.", CustomVendor: "Shelly"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got[0]["vendor"] != "Shelly" || got[0]["custom_vendor"] != "Shelly" || got[0]["detected_vendor"] != "Espressif Inc." {
		t.Fatalf("vendor fields = %v / %v / %v", got[0]["vendor"], got[0]["custom_vendor"], got[0]["detected_vendor"])
	}
}
