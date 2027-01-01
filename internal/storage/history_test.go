package storage

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

const histNet = "10.0.0.0/24"

func newHistoryStore(t *testing.T) (*Storage, string) {
	t.Helper()
	dir := t.TempDir()
	return openHistoryStore(t, dir), dir
}

func openHistoryStore(t *testing.T, dir string) *Storage {
	t.Helper()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "scan_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// scanAt plays one scan of histNet that found the given devices at a time.
func scanAt(s *Storage, at time.Time, found ...types.Device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mergeDiscoveredLocked(found, at)
	s.state.LastScan[histNet] = at.Add(time.Second)
}

// story writes a history as "on 0h, off 1h, ..." in hours since start, oldest
// first.
func story(d *types.Device, start time.Time) string {
	var parts []string
	for _, e := range d.History() {
		word := "off"
		if e.Online {
			word = "on"
		}
		parts = append([]string{word + " " + e.Time.Sub(start).Round(time.Minute).String()}, parts...)
	}
	return strings.Join(parts, ", ")
}

func TestHistoryRecordsRealAbsences(t *testing.T) {
	s, dir := newHistoryStore(t)
	const mac, router = "AA:BB:CC:00:00:01", "AA:BB:CC:00:00:02"
	start := time.Now().Add(-20 * time.Hour).Truncate(time.Second)
	at := func(h float64) time.Time { return start.Add(time.Duration(h * float64(time.Hour))) }
	r := dev("10.0.0.1", router)

	scanAt(s, at(0), dev("10.0.0.5", mac), r)
	scanAt(s, at(0.5), dev("10.0.0.5", mac), r)
	scanAt(s, at(1), r) // missed once, back within the hour: still online
	scanAt(s, at(1.25), dev("10.0.0.5", mac), r)
	scanAt(s, at(2), r)
	scanAt(s, at(4), r)
	scanAt(s, at(5), dev("10.0.0.5", mac), r) // away from 1.25 to 5
	// The app is stopped from 5 to 9: nothing is known, so nothing is claimed.
	scanAt(s, at(9), dev("10.0.0.5", mac), r)
	scanAt(s, at(10), r)
	// Comes back at another address: the history follows it.
	scanAt(s, at(12), dev("10.0.0.9", mac), r)

	d := s.devices["10.0.0.9"]
	if got, want := story(d, start), "on 0s, off 1h15m0s, on 5h0m0s, off 9h0m0s, on 12h0m0s, off 12h0m0s"; got != want {
		t.Errorf("history = %s\nwant      %s", got, want)
	}
	if got := s.devices["10.0.0.1"].OnlineHistory; len(got) != 0 {
		t.Errorf("a device in every scan has gaps: %v", got)
	}

	// It survives a restart, a backup and a restore, and stays out of snapshots.
	if err := s.saveDevices(); err != nil {
		t.Fatal(err)
	}
	want := story(d, start)
	if got := story(openHistoryStore(t, dir).GetDevice("10.0.0.9"), start); got != want {
		t.Errorf("after reopening: %s", got)
	}
	data, _ := json.Marshal(s.ExportBackup())
	var b types.Backup
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	other, _ := newHistoryStore(t)
	if err := other.ImportBackup(b); err != nil {
		t.Fatal(err)
	}
	if got := story(other.GetDevice("10.0.0.9"), start); got != want {
		t.Errorf("after restoring: %s", got)
	}
	meta, err := s.SaveSnapshot("x")
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := s.GetSnapshot(meta.ID)
	for _, d := range snap.Devices {
		if d.OnlineHistory != nil {
			t.Error("a snapshot carries history")
		}
	}
}

func TestHistoryFollowsLabelledDeviceThatLostItsAddress(t *testing.T) {
	s, _ := newHistoryStore(t)
	start := time.Now().Add(-10 * time.Hour).Truncate(time.Second)
	a, b := "AA:BB:CC:00:00:01", "AA:BB:CC:00:00:02"
	scanAt(s, start, dev("10.0.0.5", a))
	s.devices["10.0.0.5"].Label = "NAS"
	scanAt(s, start.Add(3*time.Hour), dev("10.0.0.5", b)) // b takes its address
	scanAt(s, start.Add(6*time.Hour), dev("10.0.0.7", a), dev("10.0.0.5", b))
	if got := story(s.devices["10.0.0.7"], start); got != "on 0s, off 0s, on 6h0m0s, off 6h0m0s" {
		t.Errorf("the returning device: %s", got)
	}
	if got := story(s.devices["10.0.0.5"], start); !strings.HasPrefix(got, "on 3h0m0s") {
		t.Errorf("the new device inherited history: %s", got)
	}
}

func TestHistoryUpgradeLimitsAndOff(t *testing.T) {
	s, _ := newHistoryStore(t)
	now := time.Now().Truncate(time.Second)
	// A device from an older version has no OnlineSince: history starts now.
	s.devices["10.0.0.5"] = &types.Device{IP: "10.0.0.5", MAC: "AA:BB:CC:00:00:01", LastSeen: now.Add(-9 * time.Hour)}
	if n := len(s.devices["10.0.0.5"].History()); n != 0 {
		t.Errorf("%d events before any scan", n)
	}
	scanAt(s, now, dev("10.0.0.5", "AA:BB:CC:00:00:01"))
	d := s.devices["10.0.0.5"]
	if !d.OnlineSince.Equal(now) || len(d.OnlineHistory) != 0 || len(d.History()) != 1 {
		t.Errorf("after the upgrade: %+v", d.History())
	}

	// However often a device comes and goes, the number kept is bounded.
	var spans []types.OnlineSpan
	for i := range 3 * types.MaxOnlineHistory {
		from := now.Add(-time.Duration(i+1) * 3 * time.Hour)
		spans = append(spans, types.OnlineSpan{From: from, To: from.Add(time.Hour)})
	}
	d.OnlineHistory = d.OnlineHistory.Add(spans...)
	if len(d.OnlineHistory) != types.MaxOnlineHistory {
		t.Errorf("kept %d periods", len(d.OnlineHistory))
	}
	if data, _ := json.Marshal(d.OnlineHistory); len(data) > 12000 {
		t.Errorf("a full history takes %d bytes", len(data))
	}

	days := 10
	if err := s.SetHistoryDays(&days); err != nil {
		t.Fatal(err)
	}
	if n := len(s.GetDevice("10.0.0.5").OnlineHistory); n != 80 {
		t.Errorf("%d periods in 10 days of one every 3 hours", n)
	}
	off, tooMany := 0, 9999
	if err := s.SetHistoryDays(&off); err != nil || s.GetDevice("10.0.0.5").OnlineHistory != nil {
		t.Errorf("turning it off kept history (%v)", err)
	}
	_ = s.SetHistoryDays(&tooMany)
	if s.HistoryDays() != MaxHistoryDays {
		t.Errorf("days = %d", s.HistoryDays())
	}
	_ = s.SetHistoryDays(nil)
	if s.HistoryDays() != DefaultHistoryDays {
		t.Errorf("default = %d", s.HistoryDays())
	}
}

func TestDuplicateRecordsJoinHistory(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	h := func(n int) time.Time { return now.Add(time.Duration(n) * time.Hour) }
	keep := &types.Device{OnlineSince: h(-2), LastSeen: h(0)}
	joinOnline(keep, &types.Device{OnlineSince: h(-20), LastSeen: h(-10), OnlineHistory: types.OnlineHistory{{From: h(-40), To: h(-30)}}})
	if !keep.OnlineSince.Equal(h(-2)) || len(keep.OnlineHistory) != 2 || !keep.OnlineHistory[1].To.Equal(h(-10)) {
		t.Errorf("joined = %v since %v", keep.OnlineHistory, keep.OnlineSince)
	}
	// Seen at the old address until just before the new one: one period.
	keep = &types.Device{OnlineSince: h(-2), LastSeen: h(0)}
	joinOnline(keep, &types.Device{OnlineSince: h(-9), LastSeen: h(-2).Add(-time.Minute)})
	if !keep.OnlineSince.Equal(h(-9)) || len(keep.OnlineHistory) != 0 {
		t.Errorf("adjoining = %v since %v", keep.OnlineHistory, keep.OnlineSince)
	}
}

func TestMACFormatSetting(t *testing.T) {
	s, _ := newHistoryStore(t)
	if s.MACFormat() != "colon" {
		t.Errorf("default = %q", s.MACFormat())
	}
	if err := s.SetMACFormat(" HYPHEN4 "); err != nil || s.MACFormat() != "hyphen4" {
		t.Errorf("set = %q (%v)", s.MACFormat(), err)
	}
	if err := s.SetMACFormat("spaces"); err == nil || s.MACFormat() != "hyphen4" {
		t.Error("a bad format was accepted")
	}
	st := &types.ScanState{MACFormat: "spaces"}
	if err := checkBackupState(st); err != nil || st.MACFormat != "" {
		t.Errorf("backup kept %q (%v)", st.MACFormat, err)
	}
}
