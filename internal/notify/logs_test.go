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

	logs := DetectLogs(before, after, now, now, now.Add(-time.Minute))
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

func TestDetectLogsBaselineRecordsNoOffline(t *testing.T) {
	now := time.Now()
	seen := now.Add(-time.Hour - 30*time.Second)
	before := map[string]*types.Device{
		"10.0.0.6": {IP: "10.0.0.6", LastSeen: seen},
	}
	after := map[string]*types.Device{
		"10.0.0.6": {IP: "10.0.0.6", LastSeen: seen},
	}
	if logs := DetectLogs(before, after, now, now, time.Time{}); len(logs) != 0 {
		t.Errorf("baseline logged %+v, want nothing", logs)
	}
}

func TestDetectLogsNewDeviceComesOnline(t *testing.T) {
	now := time.Now()
	after := map[string]*types.Device{
		"10.0.0.9": {IP: "10.0.0.9", MAC: "AA:BB:CC:DD:EE:09", LastSeen: now},
	}
	logs := DetectLogs(nil, after, now, now, now.Add(-time.Minute))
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
