package storage

import (
	"path/filepath"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestNotifyLanguage(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "scan_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.NotifyLanguage(); got != "en" {
		t.Errorf("default = %q, want en", got)
	}
	if err := s.SetNotifyLanguage(" FR "); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "xx", "english"} {
		if err := s.SetNotifyLanguage(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	again, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "scan_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := again.NotifyLanguage(); got != "fr" {
		t.Errorf("after reopening = %q, want fr", got)
	}
	for in, want := range map[string]string{"xx": "", "ja": "ja", "": ""} {
		st := &types.ScanState{NotifyLanguage: in}
		if err := checkBackupState(st); err != nil || st.NotifyLanguage != want {
			t.Errorf("backup %q became %q (%v), want %q", in, st.NotifyLanguage, err, want)
		}
	}
}
