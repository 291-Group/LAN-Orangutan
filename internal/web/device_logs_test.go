package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
