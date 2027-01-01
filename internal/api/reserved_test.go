package api

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// #76: POST /api/device takes reserved, and the CSV export has a column for
// it, last so the columns that were there before keep their places.
func TestAPIReserved(t *testing.T) {
	h, store := newTestAPI(t)
	if err := store.MergeDevices([]types.Device{
		{IP: "192.168.1.50", MAC: "aa:bb:cc:00:00:50"},
		{IP: "192.168.1.51", MAC: "aa:bb:cc:00:00:51"},
	}); err != nil {
		t.Fatal(err)
	}
	rec := apiPost(h, "/api/device", "application/json", "same-origin", `{"ip":"192.168.1.50","reserved":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body.String())
	}

	rows, err := csv.NewReader(strings.NewReader(serve(h, httptestGet("/api/devices?format=csv")).Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	last := len(rows[0]) - 1
	if len(rows) != 3 || rows[0][last] != "Reserved" || rows[1][last] != "yes" || rows[2][last] != "no" {
		t.Fatalf("CSV = %v", rows)
	}
}
