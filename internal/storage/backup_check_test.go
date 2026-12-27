package storage

import (
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// A backup made with the API token has no webhook URLs in it. Restoring it
// keeps the webhooks already set up instead of deleting them.
func TestRestoreKeepsWebhooksWhenOmitted(t *testing.T) {
	s := newTestStorage(t)
	if _, err := s.AddWebhook("home", "https://ntfy.sh/abc", []string{"device.new"}); err != nil {
		t.Fatal(err)
	}
	b := s.ExportBackup()
	b.State.Webhooks = nil
	b.WebhooksOmitted = true
	if err := s.ImportBackup(b); err != nil {
		t.Fatal(err)
	}
	if got := s.ExportBackup().State.Webhooks; len(got) != 1 || got[0].URL != "https://ntfy.sh/abc" {
		t.Fatalf("webhooks after restore = %+v, want the existing one kept", got)
	}
}

func TestRestoreRejectsBadSettings(t *testing.T) {
	s := newTestStorage(t)
	bad := []*types.ScanState{
		{Webhooks: []types.Webhook{{URL: "javascript:alert(1)", Events: []string{"device.new"}}}},
		{Webhooks: []types.Webhook{{URL: "https://a.example/x", Events: []string{"no.such.event"}}}},
		{Networks: &[]string{"not-a-cidr"}},
		{Groups: &[]string{"Den", "den"}},
	}
	for i, st := range bad {
		if err := s.ImportBackup(types.Backup{CreatedAt: time.Now(), State: st}); err == nil {
			t.Errorf("case %d: a bad backup was restored", i)
		}
	}
}

func TestRestoreClampsNumbers(t *testing.T) {
	s := newTestStorage(t)
	neg, huge := -5, 1<<40
	st := &types.ScanState{RetentionDays: &neg, ScanInterval: &huge}
	if err := s.ImportBackup(types.Backup{CreatedAt: time.Now(), State: st}); err != nil {
		t.Fatal(err)
	}
	got := s.ExportBackup().State
	if *got.RetentionDays != 0 || *got.ScanInterval != backupMaxScanInterval {
		t.Errorf("retention %d, interval %d; want 0 and %d", *got.RetentionDays, *got.ScanInterval, backupMaxScanInterval)
	}
}
