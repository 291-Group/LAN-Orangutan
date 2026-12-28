package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

type deviceLogsResponse struct {
	Success bool `json:"success"`
	Data    struct {
		IP       string            `json:"ip"`
		Logs     []types.DeviceLog `json:"logs"`
		Total    int               `json:"total"`
		Page     int               `json:"page"`
		PageSize int               `json:"page_size"`
		Pages    int               `json:"pages"`
	} `json:"data"`
}

func TestAPIDeviceLogsPagination(t *testing.T) {
	h, store := newTestAPI(t)
	const ip = "192.168.1.100"
	if err := store.MergeDevices([]types.Device{{IP: ip, Hostname: "test-dev", MAC: "74:E9:BF:9E:FE:C0"}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	entries := make([]types.DeviceLog, 0, 25)
	for i := 0; i < 25; i++ {
		ev := types.DeviceLogOnline
		if i%2 == 1 {
			ev = types.DeviceLogOffline
		}
		entries = append(entries, types.DeviceLog{
			IP: ip, MAC: "74:E9:BF:9E:FE:C0", Event: ev,
			Time: now.Add(-time.Duration(i) * 5 * time.Minute),
		})
	}
	if err := store.AppendDeviceLogs(entries); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/device/logs?ip="+ip+"&page=1&page_size=20", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	var resp deviceLogsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Fatalf("success = false")
	}
	if resp.Data.Total != 25 || resp.Data.Pages != 2 || resp.Data.Page != 1 || resp.Data.PageSize != 20 {
		t.Errorf("pagination = total %d pages %d page %d size %d, want 25/2/1/20",
			resp.Data.Total, resp.Data.Pages, resp.Data.Page, resp.Data.PageSize)
	}
	if len(resp.Data.Logs) != 20 {
		t.Fatalf("page 1 logs = %d, want 20", len(resp.Data.Logs))
	}
	if !resp.Data.Logs[0].Time.Equal(now) || resp.Data.Logs[0].Event != types.DeviceLogOnline {
		t.Errorf("newest entry = %+v, want newest online entry", resp.Data.Logs[0])
	}

	req = httptest.NewRequest(http.MethodGet, "/api/device/logs?ip="+ip+"&page=2", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	resp = deviceLogsResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data.Logs) != 5 || resp.Data.Page != 2 {
		t.Errorf("page 2 = %d logs on page %d, want 5 on page 2", len(resp.Data.Logs), resp.Data.Page)
	}
}

func TestAPIDeviceLogsValidation(t *testing.T) {
	h, _ := newTestAPI(t)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/device/logs", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("missing ip status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/device/logs?ip=10.9.9.9", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown device status = %d, want 404", rec.Code)
	}
}

func TestAPISettingsLogRetentionAndMACFormat(t *testing.T) {
	h, store := newTestAPI(t)

	get := func() map[string]interface{} {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/settings status = %d", rec.Code)
		}
		var resp struct {
			Success bool                   `json:"success"`
			Data    map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Data
	}
	post := func(body string) (*httptest.ResponseRecorder, types.APIResponse) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var resp types.APIResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec, resp
	}
	value := func(data map[string]interface{}, key string) interface{} {
		m, _ := data[key].(map[string]interface{})
		return m["value"]
	}

	data := get()
	if got := value(data, "log_retention_days"); got != float64(90) {
		t.Errorf("default log_retention_days = %v, want 90", got)
	}
	if got := value(data, "mac_format"); got != types.MACFormatColon {
		t.Errorf("default mac_format = %v, want colon", got)
	}

	// Partial updates change only the field sent.
	if rec, resp := post(`{"mac_format":"hyphen"}`); rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("set mac_format: status %d, body %s", rec.Code, rec.Body.String())
	}
	data = get()
	if got := value(data, "mac_format"); got != types.MACFormatHyphen {
		t.Errorf("mac_format = %v, want hyphen", got)
	}
	if got := value(data, "log_retention_days"); got != float64(90) {
		t.Errorf("log_retention_days changed to %v by a mac_format-only update", got)
	}

	// Lowering log retention prunes stored logs immediately.
	now := time.Now()
	if err := store.AppendDeviceLogs([]types.DeviceLog{
		{IP: "10.0.0.5", Event: types.DeviceLogOnline, Time: now.Add(-10 * 24 * time.Hour)},
		{IP: "10.0.0.5", Event: types.DeviceLogOffline, Time: now.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	if rec, resp := post(`{"log_retention_days":1}`); rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("set log_retention_days: status %d, body %s", rec.Code, rec.Body.String())
	}
	if _, total := store.DeviceLogs("10.0.0.5", 1, 20); total != 1 {
		t.Errorf("logs after retention 1 day = %d, want 1", total)
	}
	data = get()
	if got := value(data, "log_retention_days"); got != float64(1) {
		t.Errorf("log_retention_days = %v, want 1", got)
	}
	if got := value(data, "mac_format"); got != types.MACFormatHyphen {
		t.Errorf("mac_format changed to %v by a log_retention_days-only update", got)
	}

	// null clears an override back to the default.
	if rec, resp := post(`{"log_retention_days":null}`); rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("clear log_retention_days: status %d, body %s", rec.Code, rec.Body.String())
	}
	data = get()
	if got := value(data, "log_retention_days"); got != float64(90) {
		t.Errorf("cleared log_retention_days = %v, want 90", got)
	}

	// An unknown MAC format is refused with a translatable code.
	if rec, resp := post(`{"mac_format":"bogus"}`); rec.Code != http.StatusBadRequest || resp.Code != "macFormat.invalid" {
		t.Errorf("invalid mac_format: status %d code %q, want 400 macFormat.invalid", rec.Code, resp.Code)
	}
}
