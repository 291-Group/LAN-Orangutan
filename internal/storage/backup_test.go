package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// A restored backup is user input. Its snapshot ids must never decide where a
// file is written: ImportBackup gives every snapshot a fresh numeric id, and
// snapshotPath refuses anything that is not digits only. Code scanning flags
// this path (go/path-injection) without seeing either guard, so this test is
// what proves it stays inside the data directory.
func TestRestoreWithHostileSnapshotIDsStaysInDataDir(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dataDir, "devices.json"), filepath.Join(dataDir, "state.json"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	hostile := []string{
		"../../escaped",
		"../escaped",
		filepath.Join(root, "escaped-absolute"),
		`..\escaped`,
		"1/../../escaped",
		"",
	}
	var snaps []types.Snapshot
	for _, id := range hostile {
		snaps = append(snaps, types.Snapshot{ID: id, Name: "hostile", CreatedAt: time.Now()})
	}

	if err := s.ImportBackup(types.Backup{CreatedAt: time.Now(), Snapshots: snaps}); err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}

	written := 0
	err = filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dataDir, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Errorf("file written outside the data directory: %s", p)
		}
		if strings.HasPrefix(rel, "snapshots"+string(filepath.Separator)) {
			written++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if written != len(hostile) {
		t.Errorf("restored %d snapshots, want %d (each under a fresh id)", written, len(hostile))
	}

	for _, id := range hostile {
		if _, err := s.snapshotPath(id); err == nil {
			t.Errorf("snapshotPath(%q) was accepted, want it rejected", id)
		}
	}
}
