package storage

import (
	"path/filepath"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestScanTimeLimit(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "scan_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.ScanTimeLimitOrDefault(5); got != 5 || s.ScanTimeLimitOverridden() {
		t.Fatalf("no override: got %d", got)
	}
	for in, want := range map[int]int{30: 30, 0: 1, -4: 1, 9999: 240} {
		if err := s.SetScanTimeLimit(&in); err != nil {
			t.Fatal(err)
		}
		if got := s.ScanTimeLimitOrDefault(5); got != want {
			t.Errorf("SetScanTimeLimit(%d) gave %d, want %d", in, got, want)
		}
	}
	if err := s.SetScanTimeLimit(nil); err != nil {
		t.Fatal(err)
	}
	if got := s.ScanTimeLimitOrDefault(5); got != 5 || s.ScanTimeLimitOverridden() {
		t.Errorf("after reset: got %d", got)
	}
	huge := 1 << 30
	st := &types.ScanState{ScanTimeLimit: &huge}
	if err := checkBackupState(st); err != nil || *st.ScanTimeLimit != MaxScanTimeLimit {
		t.Errorf("a backup's limit should be clamped, got %d, %v", *st.ScanTimeLimit, err)
	}
}
