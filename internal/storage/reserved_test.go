package storage

import "testing"

// #76: a device can be marked as having a reserved IP. The mark survives
// scans, follows the device by MAC like the rest of the user's settings, and
// keeps the device from being cleaned up.
func TestReservedMark(t *testing.T) {
	s := newTestStorage(t)
	merge(t, s, dev("192.168.1.10", macTV))
	if err := s.EditDevice("192.168.1.10", DeviceEdit{Reserved: boolptr(true)}); err != nil {
		t.Fatal(err)
	}
	merge(t, s, dev("192.168.1.10", macTV))
	d := s.GetDevice("192.168.1.10")
	if d == nil || !d.Reserved {
		t.Fatalf("after a rescan = %+v, want it still reserved", d)
	}
	if !isCurated(d) {
		t.Error("a reserved device must not be cleaned up automatically")
	}

	// Another edit leaves the mark alone.
	label := "TV"
	if err := s.EditDevice("192.168.1.10", DeviceEdit{Label: &label}); err != nil {
		t.Fatal(err)
	}
	merge(t, s, dev("192.168.1.30", macTV))
	if d = s.GetDevice("192.168.1.30"); d == nil || !d.Reserved {
		t.Fatalf("moved device = %+v, want it still reserved", d)
	}

	if err := s.EditDevice("192.168.1.30", DeviceEdit{Reserved: boolptr(false)}); err != nil {
		t.Fatal(err)
	}
	if s.GetDevice("192.168.1.30").Reserved {
		t.Error("clearing the mark did nothing")
	}
}
