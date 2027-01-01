package storage

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func TestFooter(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "devices.json"), filepath.Join(dir, "scan_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.VisibleFooter() != "" {
		t.Error("there should be no footer line by default")
	}
	yes, no := true, false
	text := "  Questions? Ask Sam <b>  "
	if err := s.SetFooter(&text, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.VisibleFooter(); got != "Questions? Ask Sam <b>" {
		t.Errorf("got %q", got)
	}
	if err := s.SetFooter(nil, &no); err != nil || s.VisibleFooter() != "" {
		t.Errorf("hidden footer still shows (%v)", err)
	}
	if text, visible := s.Footer(); text == "" || visible {
		t.Error("hiding should keep the text")
	}
	if err := s.SetFooter(nil, &yes); err != nil || s.VisibleFooter() == "" {
		t.Errorf("showing it again should bring it back (%v)", err)
	}
	for _, bad := range []string{"two\nlines", "tab\there", "evil\u202etxt", strings.Repeat("é", MaxFooterLen+1)} {
		if err := s.SetFooter(&bad, nil); err == nil {
			t.Errorf("%q should be refused", bad)
		}
		if err := checkBackupState(&types.ScanState{FooterText: bad}); err == nil {
			t.Errorf("a backup with %q should be refused", bad)
		}
	}
	long := strings.Repeat("é", MaxFooterLen)
	if err := s.SetFooter(&long, nil); err != nil {
		t.Errorf("%d characters should fit: %v", MaxFooterLen, err)
	}
}
