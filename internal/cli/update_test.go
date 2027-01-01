package cli

import (
	"strings"
	"testing"
)

func TestUpdateCheckSetting(t *testing.T) {
	store := testStore(t)
	if store.UpdateCheckEnabled() {
		t.Fatal("on by default")
	}
	if err := setSetting(store, "update_check", "yes"); err != nil || !store.UpdateCheckEnabled() {
		t.Fatalf("set: %v, on = %v", err, store.UpdateCheckEnabled())
	}
	if err := resetSetting(store, "update_check"); err != nil || store.UpdateCheckEnabled() {
		t.Fatalf("reset: %v, on = %v", err, store.UpdateCheckEnabled())
	}
	if len(settingRows(store)) != len(settingKeys) {
		t.Error("settings list and settingKeys disagree")
	}
}

func TestUpdateMessage(t *testing.T) {
	if m := updateMessage("4.2.0", "4.1.0", "brew upgrade lan-orangutan"); !strings.Contains(m, "4.2.0 is available") || !strings.Contains(m, "To update: brew upgrade") {
		t.Errorf("newer: %q", m)
	}
	if m := updateMessage("4.2.0", "4.1.0", ""); strings.Contains(m, "To update") {
		t.Errorf("no command: %q", m)
	}
	if m := updateMessage("4.1.0", "4.1.0", "x"); !strings.Contains(m, "Nothing to update") {
		t.Errorf("same: %q", m)
	}
}
