package types

import (
	"testing"
	"time"
)

// The second character of a MAC decides it: 2, 6, A or E means the device
// chose the address itself (locally administered) instead of using its
// maker's. Separators and case do not matter; anything unparseable is not
// private.
func TestPrivateMAC(t *testing.T) {
	cases := map[string]bool{
		"a2:b4:c6:d8:e0:f2": true,
		"06:11:22:33:44:55": true,
		"1A:2B:3C:4D:5E:6F": true,
		"fe-dc-ba-98-76-54": true,
		"d2:00:00:00:00:01": true,
		"00:11:22:33:44:55": false,
		"a4:83:e7:12:34:56": false,
		"01:00:5e:00:00:fb": false,
		"f0:9f:c2:aa:bb:cc": false,
		"":                  false,
		"not a mac":         false,
	}
	for mac, want := range cases {
		if got := PrivateMAC(mac); got != want {
			t.Errorf("PrivateMAC(%q) = %v, want %v", mac, got, want)
		}
	}
	if !(&Device{MAC: "a2:b4:c6:d8:e0:f2"}).HasPrivateMAC() {
		t.Error("HasPrivateMAC should follow PrivateMAC")
	}
}

func TestIsOnlineUsesOnlineWindow(t *testing.T) {
	fresh := &Device{LastSeen: time.Now().Add(-2 * time.Minute)}
	if !fresh.IsOnline() {
		t.Error("device seen 2 minutes ago should be online")
	}
	stale := &Device{LastSeen: time.Now().Add(-OnlineWindow - time.Minute)}
	if stale.IsOnline() {
		t.Error("device not seen within OnlineWindow should be offline")
	}
}
