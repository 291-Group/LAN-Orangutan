package notify

import (
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// logStore is a fakeStore that also captures device logs, so Finish can be
// tested without a data directory.
type logStore struct {
	*fakeStore
	logs []types.DeviceLog
}

func (l *logStore) AppendDeviceLogs(entries []types.DeviceLog) error {
	l.logs = append(l.logs, entries...)
	return nil
}

func TestDetectLogsOnlineAndOffline(t *testing.T) {
	now := time.Now()
	offlineSeen := now.Add(-time.Hour - 30*time.Second)
	before := map[string]*types.Device{
		"10.0.0.5": {IP: "10.0.0.5", MAC: "AA:BB:CC:DD:EE:01", LastSeen: now.Add(-2 * time.Hour)},
		"10.0.0.6": {IP: "10.0.0.6", MAC: "AA:BB:CC:DD:EE:02", LastSeen: offlineSeen},
	}
	after := map[string]*types.Device{
		"10.0.0.5": {IP: "10.0.0.5", MAC: "AA:BB:CC:DD:EE:01", LastSeen: now},
		"10.0.0.6": {IP: "10.0.0.6", MAC: "AA:BB:CC:DD:EE:02", LastSeen: offlineSeen},
	}

	logs := DetectLogs(before, after, now, now)
	if len(logs) != 2 {
		t.Fatalf("got %d log entries, want 2: %+v", len(logs), logs)
	}
	var online, offline *types.DeviceLog
	for i := range logs {
		switch logs[i].Event {
		case types.DeviceLogOnline:
			online = &logs[i]
		case types.DeviceLogOffline:
			offline = &logs[i]
		}
	}
	if online == nil || online.IP != "10.0.0.5" || !online.Time.Equal(now) {
		t.Errorf("online entry = %+v, want 10.0.0.5 at now", online)
	}
	if offline == nil || offline.IP != "10.0.0.6" || !offline.Time.Equal(offlineSeen.Add(offlineAfter)) {
		t.Errorf("offline entry = %+v, want 10.0.0.6 at %v", offline, offlineSeen.Add(offlineAfter))
	}
}

// A device that was already offline when logs started being recorded still
// gets its offline entry, stamped when it crossed the threshold.
func TestDetectLogsRecordsAlreadyOfflineDevice(t *testing.T) {
	now := time.Now()
	seen := now.Add(-time.Hour - 30*time.Second)
	before := map[string]*types.Device{
		"10.0.0.6": {IP: "10.0.0.6", LastSeen: seen},
	}
	after := map[string]*types.Device{
		"10.0.0.6": {IP: "10.0.0.6", LastSeen: seen},
	}
	logs := DetectLogs(before, after, now, now)
	if len(logs) != 1 || logs[0].Event != types.DeviceLogOffline || logs[0].IP != "10.0.0.6" {
		t.Fatalf("logs = %+v, want one offline entry filling in the already offline device", logs)
	}
	if !logs[0].Time.Equal(seen.Add(offlineAfter)) {
		t.Errorf("offline time = %v, want %v", logs[0].Time, seen.Add(offlineAfter))
	}
}

func TestDetectLogsNewDeviceComesOnline(t *testing.T) {
	now := time.Now()
	after := map[string]*types.Device{
		"10.0.0.9": {IP: "10.0.0.9", MAC: "AA:BB:CC:DD:EE:09", LastSeen: now},
	}
	logs := DetectLogs(nil, after, now, now)
	if len(logs) != 1 || logs[0].Event != types.DeviceLogOnline || logs[0].IP != "10.0.0.9" {
		t.Errorf("new device logs = %+v, want one online entry", logs)
	}
}

func TestFinishRecordsDeviceLogs(t *testing.T) {
	store := &logStore{fakeStore: newFakeStore()}
	store.setDevice(types.Device{IP: "10.0.0.5", MAC: "AA:BB:CC:DD:EE:01", LastSeen: time.Now().Add(-2 * time.Hour)})

	scan := fastNotifier().Begin(store)
	store.setDevice(types.Device{IP: "10.0.0.5", MAC: "AA:BB:CC:DD:EE:01", LastSeen: time.Now()})
	scan.Finish()

	if len(store.logs) != 1 || store.logs[0].Event != types.DeviceLogOnline || store.logs[0].IP != "10.0.0.5" {
		t.Errorf("logs = %+v, want one online entry for 10.0.0.5", store.logs)
	}
}

func TestFinishRecordsOfflineForAlreadyOfflineDevice(t *testing.T) {
	store := &logStore{fakeStore: newFakeStore()}
	seen := time.Now().Add(-2 * time.Hour)
	dev := types.Device{IP: "10.0.0.6", MAC: "AA:BB:CC:DD:EE:02", LastSeen: seen}
	store.setDevice(dev)

	scan := fastNotifier().Begin(store)
	scan.Finish()

	if len(store.logs) != 1 || store.logs[0].Event != types.DeviceLogOffline || store.logs[0].IP != "10.0.0.6" {
		t.Fatalf("logs = %+v, want one offline entry for the already offline device", store.logs)
	}
	if !store.logs[0].Time.Equal(seen.Add(offlineAfter)) {
		t.Errorf("offline entry time = %v, want %v", store.logs[0].Time, seen.Add(offlineAfter))
	}
}
