package storage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestUpdateCheckIsOffUntilAsked(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.UpdateCheckEnabled() {
		t.Fatal("on by default")
	}
	// An answer that arrives while it is off is dropped.
	if err := s.SetLatestVersion("4.2.0", time.Now()); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.LatestVersion(); v != "" {
		t.Errorf("kept %q while off", v)
	}

	if err := s.SetUpdateCheck(true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLatestVersion("4.2.0", time.Now()); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.LatestVersion(); v != "4.2.0" || !s.UpdateCheckEnabled() {
		t.Errorf("v = %q, on = %v", v, s.UpdateCheckEnabled())
	}

	if err := s.SetUpdateCheck(false); err != nil {
		t.Fatal(err)
	}
	if v, at := s.LatestVersion(); v != "" || !at.IsZero() || s.UpdateCheckEnabled() {
		t.Errorf("turning it off left %q, %v", v, at)
	}
}

// A backup is input: it may carry the choice, but not a version to announce.
func TestRestoreDropsTheVersionFound(t *testing.T) {
	on := true
	st := &types.ScanState{UpdateCheck: &on, LatestVersion: "99.0.0", UpdateCheckedAt: time.Now()}
	if err := checkBackupState(st); err != nil {
		t.Fatal(err)
	}
	if st.LatestVersion != "" || !st.UpdateCheckedAt.IsZero() || st.UpdateCheck == nil {
		t.Errorf("got %+v", st)
	}
}
