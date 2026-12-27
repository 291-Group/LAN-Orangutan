package web

import (
	"math/rand"
	"slices"
	"sort"
	"testing"
)

// The device list must come out in the same order whatever order the store
// hands the devices over in, IPv6-only devices included.
func TestLessIPGivesOneOrder(t *testing.T) {
	want := []string{
		"9.0.0.1", "192.168.8.2", "192.168.8.10", "192.168.8.145",
		"2001:db8::1", "dd6c::1", "dd6c::2", "fe80::1",
		"", "not-an-ip",
	}
	for range 50 {
		got := slices.Clone(want)
		rand.Shuffle(len(got), func(i, j int) { got[i], got[j] = got[j], got[i] })
		sort.Slice(got, func(i, j int) bool { return lessIP(got[i], got[j]) })
		if !slices.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}
