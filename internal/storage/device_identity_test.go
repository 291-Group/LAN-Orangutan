package storage

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// These cover issue #67: what the user sets on a device follows the device by
// its MAC when DHCP moves it, instead of staying with the address.

const (
	macTV      = "08:1B:2C:00:00:01"
	macPrinter = "08:1B:2C:00:00:02"
	macLaptop  = "08:1B:2C:00:00:03"
	macPhone   = "08:1B:2C:00:00:04"
)

func dev(ip, mac string) types.Device { return types.Device{IP: ip, MAC: mac} }

func setLabel(t *testing.T, s *Storage, ip, label string) {
	t.Helper()
	if err := s.EditDevice(ip, DeviceEdit{Label: &label}); err != nil {
		t.Fatalf("label %s: %v", ip, err)
	}
}

func merge(t *testing.T, s *Storage, ds ...types.Device) {
	t.Helper()
	if err := s.MergeDevices(ds); err != nil {
		t.Fatalf("MergeDevices: %v", err)
	}
}

// labelsByMAC returns MAC -> label for every stored device, failing if any
// MAC is stored twice.
func labelsByMAC(t *testing.T, s *Storage) map[string]string {
	t.Helper()
	out := map[string]string{}
	for ip, d := range s.GetDevices() {
		if d.MAC == "" {
			continue
		}
		if _, dup := out[d.MAC]; dup {
			t.Fatalf("MAC %s is stored twice (again at %s)", d.MAC, ip)
		}
		out[d.MAC] = d.Label
	}
	return out
}

func TestMoveOntoAnotherDevicesOldAddress(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", macTV), dev("192.168.1.20", macLaptop))
	setLabel(t, s, "192.168.1.10", "TV")
	setLabel(t, s, "192.168.1.20", "Old laptop")

	// The laptop is off; the TV gets the laptop's old address.
	merge(t, s, dev("192.168.1.20", macTV))

	got := s.GetDevices()
	if len(got) != 1 {
		t.Fatalf("want only the TV stored, got %d devices", len(got))
	}
	tv := got["192.168.1.20"]
	if tv == nil || tv.MAC != macTV || tv.Label != "TV" {
		t.Fatalf("TV at its new address = %+v, want its own label", tv)
	}
	if len(tv.AddressHistory) != 1 || tv.AddressHistory[0].IP != "192.168.1.10" {
		t.Errorf("address history = %+v, want the move from .10", tv.AddressHistory)
	}

	// The laptop's label waits for it, and comes back at whatever address it
	// gets next.
	merge(t, s, dev("192.168.1.20", macTV), dev("192.168.1.40", macLaptop))
	laptop := s.GetDevice("192.168.1.40")
	if laptop == nil || laptop.Label != "Old laptop" {
		t.Fatalf("returning laptop = %+v, want its label back", laptop)
	}
	if len(laptop.AddressHistory) != 1 || laptop.AddressHistory[0].IP != "192.168.1.20" {
		t.Errorf("laptop history = %+v, want its old address .20", laptop.AddressHistory)
	}
}

func TestSwappedAddressesKeepTheirLabels(t *testing.T) {
	// Both orders, since a scan's results come in any order.
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		s := newTestStorage(t)
		merge(t, s, dev("192.168.1.10", macTV), dev("192.168.1.20", macPrinter))
		setLabel(t, s, "192.168.1.10", "TV")
		setLabel(t, s, "192.168.1.20", "Printer")

		swapped := []types.Device{dev("192.168.1.10", macPrinter), dev("192.168.1.20", macTV)}
		merge(t, s, swapped[order[0]], swapped[order[1]])

		got := labelsByMAC(t, s)
		if got[macTV] != "TV" || got[macPrinter] != "Printer" || len(got) != 2 {
			t.Errorf("order %v: labels by MAC = %v", order, got)
		}
		if d := s.GetDevice("192.168.1.10"); d == nil || d.Label != "Printer" {
			t.Errorf("order %v: .10 = %+v, want the printer", order, d)
		}
	}
}

func TestMoveToFreshAddressStillCarriesEverything(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", macTV))
	group, notes, expected := "Media", "living room", true
	label := "TV"
	if err := s.EditDevice("192.168.1.10", DeviceEdit{Label: &label, Group: &group, Notes: &notes, Expected: &expected}); err != nil {
		t.Fatal(err)
	}
	first := s.GetDevice("192.168.1.10").FirstSeen

	merge(t, s, dev("192.168.1.30", macTV))

	if s.GetDevice("192.168.1.10") != nil {
		t.Error("the old address should be gone")
	}
	d := s.GetDevice("192.168.1.30")
	if d == nil || d.Label != "TV" || d.Group != "Media" || d.Notes != "living room" || !d.Expected {
		t.Fatalf("moved device = %+v", d)
	}
	if !d.FirstSeen.Equal(first) {
		t.Errorf("FirstSeen = %v, want the original %v", d.FirstSeen, first)
	}
}

func TestMACCaseDoesNotMatter(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", "08:1b:2c:00:00:01"))
	setLabel(t, s, "192.168.1.10", "TV")
	merge(t, s, dev("192.168.1.30", macTV))
	if d := s.GetDevice("192.168.1.30"); d == nil || d.Label != "TV" {
		t.Fatalf("moved device = %+v, want the label despite MAC case", d)
	}
}

// Behind a Wi-Fi extender that rewrites MACs, several devices answer with the
// extender's MAC. Seen at two addresses in one scan, that MAC identifies
// nothing, so no device is merged into another or relabelled by it.
func TestSharedMACIsNotUsedToMatch(t *testing.T) {
	s := newTestStorage(t)
	ext := "08:1B:2C:00:00:05"
	merge(t, s, dev("192.168.1.50", ext), dev("192.168.1.51", ext))
	setLabel(t, s, "192.168.1.50", "Kitchen speaker")
	setLabel(t, s, "192.168.1.51", "Bedroom speaker")

	// Both still there, plus a third behind the same extender.
	merge(t, s, dev("192.168.1.50", ext), dev("192.168.1.51", ext), dev("192.168.1.52", ext))

	if d := s.GetDevice("192.168.1.50"); d == nil || d.Label != "Kitchen speaker" {
		t.Errorf(".50 = %+v", d)
	}
	if d := s.GetDevice("192.168.1.51"); d == nil || d.Label != "Bedroom speaker" {
		t.Errorf(".51 = %+v", d)
	}
	if d := s.GetDevice("192.168.1.52"); d == nil || d.Label != "" {
		t.Errorf(".52 = %+v, want a new unlabelled device", d)
	}

	// Restarting must not fold them together either.
	r := reopenTestStorage(t, s)
	if n := len(r.GetDevices()); n != 3 {
		t.Errorf("after restart %d devices, want 3", n)
	}
}

// A scan without the rights to read MACs knows only addresses. That must not
// lift, move or relabel anything.
func TestScanWithoutMACsChangesNoIdentity(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", macTV), dev("192.168.1.20", macPrinter))
	setLabel(t, s, "192.168.1.10", "TV")
	setLabel(t, s, "192.168.1.20", "Printer")

	merge(t, s, dev("192.168.1.10", ""), dev("192.168.1.20", ""))

	got := labelsByMAC(t, s)
	if got[macTV] != "TV" || got[macPrinter] != "Printer" {
		t.Errorf("labels by MAC = %v", got)
	}
}

func TestUnlabelledDisplacedDeviceIsNotKept(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", macTV))
	merge(t, s, dev("192.168.1.10", macPhone))

	s.mu.Lock()
	away := len(s.state.Away)
	s.mu.Unlock()
	if away != 0 {
		t.Errorf("%d devices kept aside, want none for a device never labelled", away)
	}
	if d := s.GetDevice("192.168.1.10"); d == nil || d.MAC != macPhone || d.Label != "" {
		t.Errorf(".10 = %+v, want the phone, unlabelled", d)
	}
}

func TestAwayDeviceSurvivesRestartAndBackup(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", macLaptop))
	setLabel(t, s, "192.168.1.10", "Old laptop")
	merge(t, s, dev("192.168.1.10", macPhone))

	// Restart: still kept aside.
	r := reopenTestStorage(t, s)
	backup := r.ExportBackup()
	if backup.State == nil || backup.State.Away[macLaptop] == nil {
		t.Fatalf("backup is missing the device kept aside: %+v", backup.State)
	}

	// Restore into a fresh store, through JSON as a real backup file would go.
	raw, err := json.Marshal(backup)
	if err != nil {
		t.Fatal(err)
	}
	var b types.Backup
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	fresh := newTestStorage(t)
	if err := fresh.ImportBackup(b); err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}
	merge(t, fresh, dev("192.168.1.10", macPhone), dev("192.168.1.60", macLaptop))
	if d := fresh.GetDevice("192.168.1.60"); d == nil || d.Label != "Old laptop" {
		t.Fatalf("laptop after restore = %+v, want its label back", d)
	}
}

func TestBackupDropsMalformedAwayEntries(t *testing.T) {
	st := &types.ScanState{Away: map[string]*types.Device{
		"08:1b:2c:00:00:01": {IP: "192.168.1.10", MAC: macTV, Label: "TV"},
		"not-a-mac":         {IP: "192.168.1.11", MAC: "not-a-mac", Label: "x"},
		macPrinter:          {IP: "192.168.1.12", MAC: macLaptop, Label: "wrong key"},
		macPhone:            nil,
	}}
	if err := checkBackupState(st); err != nil {
		t.Fatal(err)
	}
	if len(st.Away) != 1 || st.Away[macTV] == nil {
		t.Errorf("away after check = %v, want only the TV under its upper-case MAC", st.Away)
	}
}

// writeDevices puts a device list on disk the way an older version left it,
// and opens it.
func writeDevices(t *testing.T, devices map[string]*types.Device) *Storage {
	t.Helper()
	s := newTestStorage(t)
	raw, err := json.Marshal(devices)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.devicesFile, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return reopenTestStorage(t, s)
}

func TestLoadFoldsOldDuplicatesWhenNothingIsLost(t *testing.T) {
	now := time.Now()
	old := now.Add(-48 * time.Hour)

	t.Run("stale copy has no settings", func(t *testing.T) {
		s := writeDevices(t, map[string]*types.Device{
			"192.168.1.10": {IP: "192.168.1.10", MAC: macTV, FirstSeen: old, LastSeen: old},
			"192.168.1.20": {IP: "192.168.1.20", MAC: macTV, Label: "TV", FirstSeen: now, LastSeen: now},
		})
		got := s.GetDevices()
		if len(got) != 1 || got["192.168.1.20"].Label != "TV" {
			t.Fatalf("devices = %v", got)
		}
		if !got["192.168.1.20"].FirstSeen.Equal(old) {
			t.Errorf("FirstSeen should go back to the older record")
		}
	})

	t.Run("labels move to the current copy when it has none", func(t *testing.T) {
		s := writeDevices(t, map[string]*types.Device{
			"192.168.1.10": {IP: "192.168.1.10", MAC: macTV, Label: "TV", Group: "Media", FirstSeen: old, LastSeen: old},
			"192.168.1.20": {IP: "192.168.1.20", MAC: macTV, Hostname: "tv.local", FirstSeen: now, LastSeen: now},
		})
		got := s.GetDevices()
		d := got["192.168.1.20"]
		if len(got) != 1 || d == nil || d.Label != "TV" || d.Group != "Media" || d.Hostname != "tv.local" {
			t.Fatalf("devices = %v", got)
		}
	})

	t.Run("two different labels are both kept", func(t *testing.T) {
		s := writeDevices(t, map[string]*types.Device{
			"192.168.1.10": {IP: "192.168.1.10", MAC: macTV, Label: "TV", FirstSeen: old, LastSeen: old},
			"192.168.1.20": {IP: "192.168.1.20", MAC: macTV, Label: "Old laptop", FirstSeen: now, LastSeen: now},
		})
		if n := len(s.GetDevices()); n != 2 {
			t.Fatalf("%d devices, want both kept: no way to tell which label is right", n)
		}
	})

	t.Run("seen together means two devices", func(t *testing.T) {
		s := writeDevices(t, map[string]*types.Device{
			"192.168.1.50": {IP: "192.168.1.50", MAC: macTV, FirstSeen: old, LastSeen: now},
			"192.168.1.51": {IP: "192.168.1.51", MAC: macTV, FirstSeen: old, LastSeen: now.Add(-30 * time.Second)},
		})
		if n := len(s.GetDevices()); n != 2 {
			t.Fatalf("%d devices, want 2 sharing a MAC", n)
		}
	})

	t.Run("IPv4 and IPv6 of one device are not duplicates", func(t *testing.T) {
		s := writeDevices(t, map[string]*types.Device{
			"192.168.1.10":   {IP: "192.168.1.10", MAC: macTV, LastSeen: now},
			"2001:db8::1234": {IP: "2001:db8::1234", MAC: macTV, LastSeen: old},
		})
		if n := len(s.GetDevices()); n != 2 {
			t.Fatalf("%d devices, want both families kept", n)
		}
	})
}

// A record found without a MAC (an earlier scan without the rights to read
// it) that now learns its MAC, while an older record of that MAC sits at
// another address, folds the older one in.
func TestFirstMACFoldsInOlderRecord(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", macTV))
	setLabel(t, s, "192.168.1.10", "TV")
	merge(t, s, dev("192.168.1.20", ""))

	merge(t, s, dev("192.168.1.20", macTV))

	got := labelsByMAC(t, s)
	if len(got) != 1 || got[macTV] != "TV" {
		t.Fatalf("labels by MAC = %v", got)
	}
	if s.GetDevice("192.168.1.20") == nil {
		t.Error("the device should be at its current address")
	}
}

// The case the shared-MAC rule exists for: a labelled device behind an
// extender is off, and two other devices behind it turn up at new addresses.
// Neither of them is the labelled one, so neither may take its label.
func TestSharedMACDoesNotHandOutAnAbsentDevicesLabel(t *testing.T) {
	s := newTestStorage(t)
	ext := "08:1B:2C:00:00:05"
	merge(t, s, dev("192.168.1.50", ext))
	setLabel(t, s, "192.168.1.50", "Kitchen speaker")

	merge(t, s, dev("192.168.1.51", ext), dev("192.168.1.52", ext))

	if d := s.GetDevice("192.168.1.50"); d == nil || d.Label != "Kitchen speaker" {
		t.Errorf(".50 = %+v, want it left as it was", d)
	}
	for _, ip := range []string{"192.168.1.51", "192.168.1.52"} {
		if d := s.GetDevice(ip); d == nil || d.Label != "" {
			t.Errorf("%s = %+v, want a new unlabelled device", ip, d)
		}
	}
}

// An address this scan found is never emptied by a move: here .10 answered
// without a MAC while its stored MAC turned up at .30. Which device is which
// is unclear, so .10 stays where it is and .30 starts as a new device.
func TestAddressSeenThisScanIsNotMovedAway(t *testing.T) {
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		s := newTestStorage(t)
		merge(t, s, dev("192.168.1.10", macTV))
		setLabel(t, s, "192.168.1.10", "TV")

		found := []types.Device{dev("192.168.1.10", ""), dev("192.168.1.30", macTV)}
		merge(t, s, found[order[0]], found[order[1]])

		if d := s.GetDevice("192.168.1.10"); d == nil || d.Label != "TV" {
			t.Errorf("order %v: .10 = %+v, want it kept", order, d)
		}
		if s.GetDevice("192.168.1.30") == nil {
			t.Errorf("order %v: .30 should be stored", order)
		}
	}
}

// Once a MAC has answered at two addresses at once, it is remembered as
// shared, so a later scan with only one device behind it online still does
// not hand that device another one's label. It holds across a restart and a
// backup restore.
func TestSharedMACIsRemembered(t *testing.T) {
	ext := "08:1B:2C:00:00:05"
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.50", ext), dev("192.168.1.51", ext))
	setLabel(t, s, "192.168.1.50", "Kitchen speaker")

	check := func(name string, st *Storage, newIP string) {
		t.Helper()
		merge(t, st, dev(newIP, ext))
		if d := st.GetDevice("192.168.1.50"); d == nil || d.Label != "Kitchen speaker" {
			t.Errorf("%s: .50 = %+v, want it left alone", name, d)
		}
		if d := st.GetDevice(newIP); d == nil || d.Label != "" {
			t.Errorf("%s: %s = %+v, want a new unlabelled device", name, newIP, d)
		}
	}
	check("later scan", s, "192.168.1.52")
	check("after restart", reopenTestStorage(t, s), "192.168.1.53")

	fresh := newTestStorage(t)
	raw, _ := json.Marshal(s.ExportBackup())
	var b types.Backup
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if err := fresh.ImportBackup(b); err != nil {
		t.Fatal(err)
	}
	check("after restore", fresh, "192.168.1.54")
}

// A list saved by an older version, with two records of one MAC seen in the
// same scan, teaches the store that the MAC is shared.
func TestSharedMACLearnedFromSavedList(t *testing.T) {
	ext := "08:1B:2C:00:00:05"
	now := time.Now()
	s := writeDevices(t, map[string]*types.Device{
		"192.168.1.50": {IP: "192.168.1.50", MAC: ext, Label: "Kitchen speaker", LastSeen: now.Add(-2*time.Hour + 30*time.Second)},
		"192.168.1.51": {IP: "192.168.1.51", MAC: ext, LastSeen: now.Add(-2 * time.Hour)},
	})
	merge(t, s, dev("192.168.1.52", ext))
	if d := s.GetDevice("192.168.1.50"); d == nil || d.Label != "Kitchen speaker" {
		t.Errorf(".50 = %+v, want it left alone", d)
	}
}
