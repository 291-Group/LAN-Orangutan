package storage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestDeviceLogsPagination(t *testing.T) {
	s := newTestStorage(t)
	const mac = "74:E9:BF:9E:FE:C0"
	if err := s.MergeDevices([]types.Device{{IP: "192.168.1.10", MAC: mac}}); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Second)
	entries := make([]types.DeviceLog, 0, 26)
	for i := 0; i < 25; i++ {
		ev := types.DeviceLogOnline
		if i%2 == 1 {
			ev = types.DeviceLogOffline
		}
		entries = append(entries, types.DeviceLog{
			IP: "192.168.1.10", MAC: mac, Event: ev,
			Time: now.Add(-time.Duration(i) * 5 * time.Minute),
		})
	}
	entries = append(entries, types.DeviceLog{
		IP: "192.168.1.20", MAC: "AA:BB:CC:DD:EE:FF", Event: types.DeviceLogOnline, Time: now,
	})
	if err := s.AppendDeviceLogs(entries); err != nil {
		t.Fatal(err)
	}

	page1, total := s.DeviceLogs("192.168.1.10", 1, 20)
	if total != 25 {
		t.Fatalf("total = %d, want 25", total)
	}
	if len(page1) != 20 {
		t.Fatalf("page 1 length = %d, want 20", len(page1))
	}
	if !page1[0].Time.Equal(now) || page1[0].Event != types.DeviceLogOnline {
		t.Errorf("first entry = %+v, want newest online entry", page1[0])
	}
	if !page1[1].Time.Equal(now.Add(-5 * time.Minute)) {
		t.Errorf("second entry time = %v, want newest-first order", page1[1].Time)
	}

	page2, total := s.DeviceLogs("192.168.1.10", 2, 20)
	if total != 25 || len(page2) != 5 {
		t.Fatalf("page 2: total=%d len=%d, want 25 and 5", total, len(page2))
	}
	if !page2[4].Time.Equal(now.Add(-24 * 5 * time.Minute)) {
		t.Errorf("last entry time = %v, want the oldest", page2[4].Time)
	}

	page3, _ := s.DeviceLogs("192.168.1.10", 3, 20)
	if len(page3) != 0 {
		t.Errorf("out-of-range page returned %d entries, want 0", len(page3))
	}

	other, otherTotal := s.DeviceLogs("192.168.1.20", 1, 20)
	if otherTotal != 1 || len(other) != 1 || other[0].IP != "192.168.1.20" {
		t.Errorf("other device logs = %+v (total %d), want its own single entry", other, otherTotal)
	}
}

func TestAppendDeviceLogsDedupesRapidRepeats(t *testing.T) {
	s := newTestStorage(t)
	now := time.Now().Truncate(time.Second)
	entry := types.DeviceLog{IP: "10.0.0.5", Event: types.DeviceLogOnline, Time: now}
	if err := s.AppendDeviceLogs([]types.DeviceLog{entry}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendDeviceLogs([]types.DeviceLog{entry}); err != nil {
		t.Fatal(err)
	}
	if _, total := s.DeviceLogs("10.0.0.5", 1, 20); total != 1 {
		t.Errorf("total after duplicate append = %d, want 1", total)
	}

	later := types.DeviceLog{IP: "10.0.0.5", Event: types.DeviceLogOffline, Time: now.Add(time.Hour)}
	if err := s.AppendDeviceLogs([]types.DeviceLog{later}); err != nil {
		t.Fatal(err)
	}
	if _, total := s.DeviceLogs("10.0.0.5", 1, 20); total != 2 {
		t.Errorf("total after a later event = %d, want 2", total)
	}
}

func TestAppendDeviceLogsSkipsRepeatOfflineUntilOnline(t *testing.T) {
	s := newTestStorage(t)
	now := time.Now().Truncate(time.Second)
	appendOne := func(ev string, at time.Time) {
		t.Helper()
		if err := s.AppendDeviceLogs([]types.DeviceLog{{IP: "10.0.0.5", Event: ev, Time: at}}); err != nil {
			t.Fatal(err)
		}
	}

	appendOne(types.DeviceLogOffline, now.Add(-3*time.Hour))
	// Still offline on a later scan: the newest entry is already offline, so
	// this must not pile up another offline entry.
	appendOne(types.DeviceLogOffline, now.Add(-2*time.Hour))
	if _, total := s.DeviceLogs("10.0.0.5", 1, 20); total != 1 {
		t.Fatalf("total after repeated offline = %d, want 1", total)
	}

	appendOne(types.DeviceLogOnline, now.Add(-time.Hour))
	appendOne(types.DeviceLogOffline, now)
	logs, total := s.DeviceLogs("10.0.0.5", 1, 20)
	if total != 3 {
		t.Fatalf("total after offline/online/offline = %d, want 3", total)
	}
	if logs[0].Event != types.DeviceLogOffline || logs[1].Event != types.DeviceLogOnline || logs[2].Event != types.DeviceLogOffline {
		t.Errorf("entries = %+v, want newest-first offline, online, offline", logs)
	}
}

func TestLogRetentionPrunesOldEntries(t *testing.T) {
	s := newTestStorage(t)
	if err := s.SetLogRetention(90); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.AppendDeviceLogs([]types.DeviceLog{
		{IP: "10.0.0.5", Event: types.DeviceLogOnline, Time: now.Add(-100 * 24 * time.Hour)},
		{IP: "10.0.0.5", Event: types.DeviceLogOffline, Time: now.Add(-10 * 24 * time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, total := s.DeviceLogs("10.0.0.5", 1, 20); total != 1 {
		t.Fatalf("total = %d, want only the entry inside 90 days", total)
	}

	// Lowering the retention window prunes what is already stored right away.
	if err := s.SetLogRetention(5); err != nil {
		t.Fatal(err)
	}
	if _, total := s.DeviceLogs("10.0.0.5", 1, 20); total != 0 {
		t.Errorf("total after lowering retention = %d, want 0", total)
	}

	// Zero keeps logs forever.
	if err := s.SetLogRetention(0); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendDeviceLogs([]types.DeviceLog{
		{IP: "10.0.0.6", Event: types.DeviceLogOnline, Time: now.Add(-1000 * 24 * time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, total := s.DeviceLogs("10.0.0.6", 1, 20); total != 1 {
		t.Errorf("total with retention off = %d, want 1", total)
	}
}

func TestLogRetentionAndMACFormatOverridesPersist(t *testing.T) {
	dir := t.TempDir()
	devices := filepath.Join(dir, "devices.json")
	state := filepath.Join(dir, "state.json")
	s, err := New(devices, state)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.LogRetentionDaysOrDefault(90); got != 90 {
		t.Errorf("default log retention = %d, want 90", got)
	}
	if got := s.MACFormatOrDefault(types.MACFormatColon); got != types.MACFormatColon {
		t.Errorf("default MAC format = %q, want colon", got)
	}

	days := 30
	if err := s.SetLogRetentionOverride(&days); err != nil {
		t.Fatal(err)
	}
	format := types.MACFormatHyphen
	if err := s.SetMACFormatOverride(&format); err != nil {
		t.Fatal(err)
	}

	second, err := New(devices, state)
	if err != nil {
		t.Fatal(err)
	}
	if got := second.LogRetentionDaysOrDefault(90); got != 30 {
		t.Errorf("restored log retention = %d, want 30", got)
	}
	if got := second.MACFormatOrDefault(types.MACFormatColon); got != types.MACFormatHyphen {
		t.Errorf("restored MAC format = %q, want hyphen", got)
	}

	bad := "bogus"
	if err := second.SetMACFormatOverride(&bad); err == nil {
		t.Error("expected an error for an unknown MAC format")
	}
	if err := second.SetMACFormatOverride(nil); err != nil {
		t.Fatal(err)
	}
	if err := second.SetLogRetentionOverride(nil); err != nil {
		t.Fatal(err)
	}

	third, err := New(devices, state)
	if err != nil {
		t.Fatal(err)
	}
	if got := third.MACFormatOrDefault(types.MACFormatColon); got != types.MACFormatColon {
		t.Errorf("cleared MAC format = %q, want colon", got)
	}
	if got := third.LogRetentionDaysOrDefault(90); got != 90 {
		t.Errorf("cleared log retention = %d, want 90", got)
	}
}

func TestDeviceLogsFollowMACWhenAddressChanges(t *testing.T) {
	s := newTestStorage(t)
	const mac = "74:E9:BF:9E:FE:C0"
	if err := s.MergeDevices([]types.Device{{IP: "192.168.1.10", MAC: mac}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	if err := s.AppendDeviceLogs([]types.DeviceLog{
		{IP: "192.168.1.10", MAC: mac, Event: types.DeviceLogOnline, Time: now.Add(-2 * time.Hour)},
		{IP: "192.168.1.99", MAC: "AA:BB:CC:DD:EE:FF", Event: types.DeviceLogOnline, Time: now.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}

	if err := s.MergeDevices([]types.Device{{IP: "192.168.1.50", MAC: mac}}); err != nil {
		t.Fatal(err)
	}
	logs, total := s.DeviceLogs("192.168.1.50", 1, 20)
	if total != 1 || len(logs) != 1 {
		t.Fatalf("logs for moved device = %+v (total %d), want its one earlier entry", logs, total)
	}
	if logs[0].IP != "192.168.1.10" {
		t.Errorf("log IP = %q, want the earlier address 192.168.1.10", logs[0].IP)
	}
}

func TestBackupRoundTripIncludesDeviceLogs(t *testing.T) {
	s := newTestStorage(t)
	now := time.Now().Truncate(time.Second)
	if err := s.AppendDeviceLogs([]types.DeviceLog{
		{IP: "10.0.0.5", Event: types.DeviceLogOnline, Time: now.Add(-time.Hour)},
		{IP: "10.0.0.5", Event: types.DeviceLogOffline, Time: now.Add(-10 * time.Minute)},
	}); err != nil {
		t.Fatal(err)
	}
	backup := s.ExportBackup()
	if len(backup.Logs) != 2 {
		t.Fatalf("backup logs = %d, want 2", len(backup.Logs))
	}

	other := newTestStorage(t)
	if err := other.ImportBackup(backup); err != nil {
		t.Fatal(err)
	}
	logs, total := other.DeviceLogs("10.0.0.5", 1, 20)
	if total != 2 || len(logs) != 2 {
		t.Fatalf("restored logs = %+v (total %d), want 2", logs, total)
	}
	if logs[0].Event != types.DeviceLogOffline {
		t.Errorf("newest restored event = %q, want offline", logs[0].Event)
	}
}

func TestLastChangeTimesFollowsDeviceIdentity(t *testing.T) {
	s := newTestStorage(t)
	const mac = "74:E9:BF:9E:FE:C0"
	if err := s.MergeDevices([]types.Device{
		{IP: "192.168.1.50", MAC: mac},
		{IP: "192.168.1.60"},
		{IP: "192.168.1.70", MAC: "AA:BB:CC:DD:EE:01"},
	}); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Second)
	oldest := now.Add(-2 * time.Hour)
	newest := now.Add(-10 * time.Minute)
	// The device moved address after the first event; its newest event is the
	// offline one at the new address, so the MAC match must follow it.
	if err := s.AppendDeviceLogs([]types.DeviceLog{
		{IP: "192.168.1.10", MAC: mac, Event: types.DeviceLogOnline, Time: oldest},
		{IP: "192.168.1.50", MAC: mac, Event: types.DeviceLogOffline, Time: newest},
		{IP: "192.168.1.60", Event: types.DeviceLogOnline, Time: now.Add(-30 * time.Minute)},
	}); err != nil {
		t.Fatal(err)
	}

	devices := s.GetDevices()
	changes := s.LastChangeTimes(devices)
	if got := changes["192.168.1.50"]; !got.Equal(newest) {
		t.Errorf("last change for MAC device = %v, want %v", got, newest)
	}
	if got := changes["192.168.1.60"]; !got.Equal(now.Add(-30 * time.Minute)) {
		t.Errorf("last change for IP-only device = %v, want %v", got, now.Add(-30*time.Minute))
	}
	if _, ok := changes["192.168.1.70"]; ok {
		t.Error("device with no log entries should not have a last change")
	}
}
