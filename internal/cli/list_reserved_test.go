package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// #76: "list --reserved" keeps only the marked devices, and both export
// formats carry the mark.
func TestListReserved(t *testing.T) {
	marked := &types.Device{IP: "192.168.1.61", Reserved: true}
	devices := map[string]*types.Device{marked.IP: marked, "192.168.1.62": {IP: "192.168.1.62"}}
	listReserved = true
	defer func() { listReserved = false }()
	got := filterDevices(devices)
	if len(got) != 1 || got[0] != marked {
		t.Fatalf("filtered = %v", got)
	}

	var csvOut, jsonOut bytes.Buffer
	if err := writeDevicesCSV(&csvOut, got); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(csvOut.String(), "\n"); !strings.HasSuffix(lines[0], ",Reserved") || !strings.HasSuffix(lines[1], ",yes") {
		t.Errorf("CSV = %s", csvOut.String())
	}
	if err := writeDevicesJSON(&jsonOut, got); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(jsonOut.String(), `"reserved": true`) {
		t.Errorf("JSON = %s", jsonOut.String())
	}
}
