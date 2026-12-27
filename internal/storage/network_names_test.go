package storage

import (
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// #61: a network can be given the user's own name, kept by CIDR.
func TestNetworkNames_SetShowAndClear(t *testing.T) {
	s := newTestStorage(t)
	// A host address inside the network names the network itself.
	cidr, name, err := s.SetNetworkName("192.168.0.17/24", "  Home Network  ")
	if err != nil {
		t.Fatal(err)
	}
	if cidr != "192.168.0.0/24" || name != "Home Network" {
		t.Fatalf("got %q %q", cidr, name)
	}
	nets := s.NameNetworks([]types.Network{
		{CIDR: "192.168.0.0/24", FriendlyName: "Wi-Fi"},
		{CIDR: "10.0.5.0/24", FriendlyName: "Ethernet"},
	})
	if nets[0].Name != "Home Network" || nets[1].Name != "" {
		t.Fatalf("names = %q, %q", nets[0].Name, nets[1].Name)
	}

	// Survives reopening the data directory.
	reopened := reopenTestStorage(t, s)
	if got := reopened.NetworkNames()["192.168.0.0/24"]; got != "Home Network" {
		t.Fatalf("after reopen: %q", got)
	}

	if _, _, err := reopened.SetNetworkName("192.168.0.0/24", ""); err != nil {
		t.Fatal(err)
	}
	if len(reopened.NetworkNames()) != 0 {
		t.Fatalf("name not removed: %v", reopened.NetworkNames())
	}
}

func TestNetworkNames_Rejected(t *testing.T) {
	s := newTestStorage(t)
	for name, c := range map[string][2]string{
		"bad network":       {"not-a-network", "Home"},
		"control character": {"192.168.0.0/24", "bad\x00name"},
		"too long":          {"192.168.0.0/24", strings.Repeat("a", MaxNetworkNameLen+1)},
	} {
		if _, _, err := s.SetNetworkName(c[0], c[1]); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if len(s.NetworkNames()) != 0 {
		t.Fatalf("a rejected name was stored: %v", s.NetworkNames())
	}
}

func TestNetworkNames_InBackup(t *testing.T) {
	s := newTestStorage(t)
	if _, _, err := s.SetNetworkName("10.0.5.0/24", "Garage VLAN"); err != nil {
		t.Fatal(err)
	}
	b := s.ExportBackup()
	if b.State.NetworkNames["10.0.5.0/24"] != "Garage VLAN" {
		t.Fatalf("backup is missing the name: %v", b.State.NetworkNames)
	}

	other := newTestStorage(t)
	if err := other.ImportBackup(b); err != nil {
		t.Fatal(err)
	}
	if got := other.NetworkNames()["10.0.5.0/24"]; got != "Garage VLAN" {
		t.Fatalf("restored name = %q", got)
	}

	// A crafted backup goes through the same checks as the API.
	bad := other.ExportBackup()
	bad.State.NetworkNames = map[string]string{"10.0.5.0/24": "bad\nname"}
	if err := other.ImportBackup(bad); err == nil {
		t.Fatal("a backup with a bad network name should be refused")
	}
	bad.State.NetworkNames = map[string]string{"nonsense": "Home"}
	if err := other.ImportBackup(bad); err == nil {
		t.Fatal("a backup naming something that is not a network should be refused")
	}
}

// reopenTestStorage opens the same files as s afresh, the way a restart would.
func reopenTestStorage(t *testing.T, s *Storage) *Storage {
	t.Helper()
	r, err := New(s.devicesFile, s.stateFile)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return r
}
