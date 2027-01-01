package storage

import (
	"net"
	"sort"
	"strings"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// A device is stored under the address it was last seen at, but it is the MAC
// that says which device it is. On a home network DHCP hands addresses out
// again, so the device found at an address is not always the one that had it
// before. The helpers here keep what the user set on a device (its label,
// group, notes and the rest) with the device, by MAC, rather than with the
// address.

// maxAwayDevices bounds the devices kept aside while away. Only curated
// devices are kept, so this is far more than a home network needs; the oldest
// go first if it is ever reached.
const maxAwayDevices = 256

// maxSharedMACs bounds the remembered shared MACs; the longest unseen go
// first if it is ever reached.
const maxSharedMACs = 256

// sameSightingWindow is how close two LastSeen times must be to count as the
// same scan. Two records with one MAC seen that close together are two
// devices sharing a MAC (behind a Wi-Fi extender that rewrites MACs, say),
// not one device that moved.
const sameSightingWindow = 2 * time.Minute

func normMAC(mac string) string {
	return strings.ToUpper(strings.TrimSpace(mac))
}

func sameMAC(a, b string) bool {
	return a != "" && b != "" && normMAC(a) == normMAC(b)
}

// sharedMACs returns the MACs that answered at more than one address of the
// same family in one scan. Such a MAC belongs to something that answers for
// other devices (an extender, a bridge, a router doing proxy ARP), so it cannot
// tell those devices apart and is never used to match one.
func sharedMACs(discovered []types.Device) map[string]bool {
	type key struct {
		mac string
		v4  bool
	}
	ips := map[key]map[string]bool{}
	for _, d := range discovered {
		if d.MAC == "" {
			continue
		}
		k := key{normMAC(d.MAC), isIPv4(d.IP)}
		if ips[k] == nil {
			ips[k] = map[string]bool{}
		}
		ips[k][d.IP] = true
	}
	shared := map[string]bool{}
	for k, set := range ips {
		if len(set) > 1 {
			shared[k.mac] = true
		}
	}
	return shared
}

// carryIdentity gives d, newly placed at its address, everything the user set
// on old, which is the same device seen earlier at oldIP.
func carryIdentity(d, old *types.Device, oldIP string, now time.Time) {
	d.Label = old.Label
	d.Notes = old.Notes
	d.Group = old.Group
	d.CustomHostname = old.CustomHostname
	d.CustomVendor = old.CustomVendor
	d.Location = old.Location
	d.Expected = old.Expected
	d.Reserved = old.Reserved
	d.FirstSeen = old.FirstSeen
	if old.CustomType || d.Type == "" {
		d.Type = old.Type
		d.CustomType = old.CustomType
	}
	if d.Hostname == "" {
		d.Hostname = old.Hostname
	}
	d.AddressHistory = old.AddressHistory
	if oldIP != "" && oldIP != d.IP {
		d.AddressHistory = appendAddressChange(old.AddressHistory, oldIP, now)
	}
}

// sameUserData reports whether two records carry the same user settings, so
// that dropping either loses nothing.
func sameUserData(a, b *types.Device) bool {
	return a.Label == b.Label && a.Notes == b.Notes && a.Group == b.Group &&
		a.Expected == b.Expected && a.Reserved == b.Reserved && a.CustomHostname == b.CustomHostname &&
		a.CustomVendor == b.CustomVendor && a.Location == b.Location &&
		a.CustomType == b.CustomType && (!a.CustomType || a.Type == b.Type)
}

// absorbDuplicateLocked folds stale, an older record of the same device kept
// at another address, into keep, and removes it, but only when nothing the
// user set is lost: stale has no user settings, or the same ones as keep, or
// keep has none and takes them over. When both carry different settings there
// is no way to tell which are right, so both stay for the user to sort out.
// Reports whether stale was removed. Callers hold s.mu.
func (s *Storage) absorbDuplicateLocked(keep *types.Device, staleIP string, stale *types.Device, now time.Time) bool {
	switch {
	case !isCurated(stale), sameUserData(keep, stale):
	case !isCurated(keep):
		hostname, typ, custom := keep.Hostname, keep.Type, keep.CustomType
		history := keep.AddressHistory
		carryIdentity(keep, stale, "", now)
		if hostname != "" {
			keep.Hostname = hostname
		}
		if !stale.CustomType {
			keep.Type, keep.CustomType = typ, custom
		}
		keep.AddressHistory = history
	default:
		return false
	}
	if stale.FirstSeen.Before(keep.FirstSeen) && !stale.FirstSeen.IsZero() {
		keep.FirstSeen = stale.FirstSeen
	}
	keep.AddressHistory = appendAddressChange(keep.AddressHistory, staleIP, stale.LastSeen)
	joinOnline(keep, stale)
	delete(s.devices, staleIP)
	return true
}

// parkLocked keeps a curated device aside, by MAC, after a different device
// took its address. A device the user never touched has nothing worth keeping
// and is simply dropped; it is found again like any new device. Callers hold
// s.mu.
func (s *Storage) parkLocked(d *types.Device) {
	if d.MAC == "" || !isCurated(d) {
		return
	}
	if s.state.Away == nil {
		s.state.Away = map[string]*types.Device{}
	}
	s.state.Away[normMAC(d.MAC)] = d
	trimAway(s.state.Away)
}

// trimAway drops the longest-unseen devices until at most maxAwayDevices
// remain.
func trimAway(away map[string]*types.Device) {
	for len(away) > maxAwayDevices {
		var oldest string
		for mac, a := range away {
			if oldest == "" || a.LastSeen.Before(away[oldest].LastSeen) {
				oldest = mac
			}
		}
		delete(away, oldest)
	}
}

// unparkLocked returns and forgets the device kept aside under mac, if there
// is one of the wanted address family. Callers hold s.mu.
func (s *Storage) unparkLocked(mac string, wantV4 bool) *types.Device {
	key := normMAC(mac)
	d, ok := s.state.Away[key]
	if !ok || d == nil || isIPv4(d.IP) != wantV4 {
		return nil
	}
	delete(s.state.Away, key)
	return d
}

// mergeDiscoveredLocked folds the devices one scan found into the list, and
// reports whether the devices kept aside changed, in which case the state file
// needs saving too. Callers hold s.mu.
//
// It goes in two passes so that the order of the results never matters. First
// every stored record whose address now answers with a different MAC is lifted
// out: that address belongs to another device now. Then each device found is
// placed. At an address whose record is still there (same MAC, or none known)
// it updates that record. Anywhere else it takes over the record of the same
// MAC: one lifted in the first pass (two devices swapped addresses), one at an
// address this scan did not see (it moved), or one kept aside while away. A
// lifted record that no device claimed was a device that has gone; if the user
// had labelled it, it is kept aside until it comes back.
func (s *Storage) mergeDiscoveredLocked(discovered []types.Device, now time.Time) bool {
	shared := sharedMACs(discovered)
	awayChanged := s.rememberSharedLocked(shared, now)
	usable := func(mac string) bool { return mac != "" && !shared[normMAC(mac)] && !s.knownSharedLocked(mac) }

	seen := make(map[string]bool, len(discovered))
	for _, d := range discovered {
		seen[d.IP] = true
	}

	lifted := map[string]*types.Device{}
	for _, d := range discovered {
		rec, ok := s.devices[d.IP]
		if !ok || rec.MAC == "" || d.MAC == "" || sameMAC(rec.MAC, d.MAC) {
			continue
		}
		delete(s.devices, d.IP)
		key := normMAC(rec.MAC)
		if prev, dup := lifted[key]; !dup || prev.LastSeen.Before(rec.LastSeen) {
			lifted[key] = rec
		}
	}

	for _, d := range discovered {
		if existing, ok := s.devices[d.IP]; ok {
			// A primary scan is authoritative. It replaces the probe fields
			// (WebUI and Risks reflect the latest probe, so a fixed risk stops
			// showing), but it does not wipe an identity field it happened to
			// gather less of this time: a scan without sudo has no MAC, and a
			// device that did not resolve this time keeps its known name.
			if d.MAC != "" {
				if existing.MAC == "" && usable(d.MAC) {
					// The first MAC this record has learned. If the same device
					// is also stored at an address this scan did not see, that
					// is an older record of it: fold it in when nothing is lost.
					if ip, stale := s.findByMACLocked(d.MAC, d.IP, seen); stale != nil {
						s.absorbDuplicateLocked(existing, ip, stale, now)
					}
				}
				existing.MAC = d.MAC
			}
			if d.Hostname != "" {
				existing.Hostname = d.Hostname
			}
			if d.Vendor != "" {
				existing.Vendor = d.Vendor
			}
			if !existing.CustomType && d.Type != "" {
				existing.Type = d.Type
			}
			if d.ResponseTime != nil {
				existing.ResponseTime = d.ResponseTime
			}
			existing.WebUI = d.WebUI
			existing.Risks = d.Risks
			s.sightedLocked(existing, now)
			continue
		}

		dev := d
		if usable(d.MAC) {
			key := normMAC(d.MAC)
			if old, ok := lifted[key]; ok {
				delete(lifted, key)
				carryIdentity(&dev, old, old.IP, now)
				carryOnline(&dev, old)
				s.storeNewLocked(&dev, now)
				continue
			}
		}
		if s.placeNewLocked(&dev, now, seen, usable(d.MAC)) {
			awayChanged = true
		}
	}

	for _, rec := range lifted {
		if isCurated(rec) {
			s.parkLocked(rec)
			awayChanged = true
		}
	}
	return awayChanged
}

// rememberSharedLocked records MACs found answering at more than one address
// at once, as of when, and reports whether the list changed. Callers hold s.mu.
func (s *Storage) rememberSharedLocked(macs map[string]bool, when time.Time) bool {
	changed := false
	for mac := range macs {
		key := normMAC(mac)
		if key == "" {
			continue
		}
		if s.state.SharedMACs == nil {
			s.state.SharedMACs = map[string]time.Time{}
		}
		if prev, ok := s.state.SharedMACs[key]; !ok || when.After(prev) {
			s.state.SharedMACs[key] = when
			changed = true
		}
	}
	trimShared(s.state.SharedMACs)
	return changed
}

// knownSharedLocked reports whether mac has been seen answering at more than
// one address at once. Callers hold s.mu.
func (s *Storage) knownSharedLocked(mac string) bool {
	_, ok := s.state.SharedMACs[normMAC(mac)]
	return ok
}

// trimShared drops the longest-unseen shared MACs until at most
// maxSharedMACs remain.
func trimShared(shared map[string]time.Time) {
	for len(shared) > maxSharedMACs {
		var oldest string
		for mac, at := range shared {
			if oldest == "" || at.Before(shared[oldest]) {
				oldest = mac
			}
		}
		delete(shared, oldest)
	}
}

// placeNewLocked stores a device newly seen at its address. When matchByMAC is
// set and the same MAC is known, it is that device: stored at an address the
// current scan did not see (it moved), or kept aside while away. Its identity
// and user data carry across and the move is recorded. seen lists the
// addresses the current scan found; nil means none are known, as for a
// supplemental source such as mDNS. Reports whether it took a device back
// from the away list, which the caller must then save. Callers hold s.mu.
func (s *Storage) placeNewLocked(d *types.Device, now time.Time, seen map[string]bool, matchByMAC bool) bool {
	unparked := false
	if matchByMAC && d.MAC != "" {
		if oldIP, old := s.findByMACLocked(d.MAC, d.IP, seen); old != nil {
			carryIdentity(d, old, oldIP, now)
			carryOnline(d, old)
			delete(s.devices, oldIP)
		} else if away := s.unparkLocked(d.MAC, isIPv4(d.IP)); away != nil {
			carryIdentity(d, away, away.IP, now)
			carryOnline(d, away)
			unparked = true
		}
	}
	s.storeNewLocked(d, now)
	return unparked
}

func (s *Storage) storeNewLocked(d *types.Device, now time.Time) {
	if d.FirstSeen.IsZero() {
		d.FirstSeen = now
	}
	s.sightedLocked(d, now)
	s.devices[d.IP] = d
}

// dedupeByMACLocked heals lists saved before devices were matched by MAC on
// every scan, which could hold two records of one device: the old one at its
// previous address and a new one where it is now. Records with one MAC that
// were seen in the same scan are separate devices sharing a MAC and are left
// alone. Otherwise the newest record stays and each older one is folded into
// it when no user setting is lost (absorbDuplicateLocked). Reports whether
// anything changed. Callers hold s.mu.
func (s *Storage) dedupeByMACLocked(now time.Time) bool {
	type key struct {
		mac string
		v4  bool
	}
	groups := map[key][]string{}
	for ip, d := range s.devices {
		if d.MAC == "" {
			continue
		}
		k := key{normMAC(d.MAC), isIPv4(ip)}
		groups[k] = append(groups[k], ip)
	}

	changed := false
	for _, ips := range groups {
		if len(ips) < 2 {
			continue
		}
		sort.Slice(ips, func(i, j int) bool {
			return s.devices[ips[i]].LastSeen.After(s.devices[ips[j]].LastSeen)
		})
		together := false
		for i := 1; i < len(ips) && !together; i++ {
			gap := s.devices[ips[i-1]].LastSeen.Sub(s.devices[ips[i]].LastSeen)
			together = gap < sameSightingWindow
		}
		if together {
			if s.rememberSharedLocked(map[string]bool{s.devices[ips[0]].MAC: true}, s.devices[ips[0]].LastSeen) {
				changed = true
			}
			continue
		}
		if s.knownSharedLocked(s.devices[ips[0]].MAC) {
			continue
		}
		keep := s.devices[ips[0]]
		for _, ip := range ips[1:] {
			if s.absorbDuplicateLocked(keep, ip, s.devices[ip], now) {
				changed = true
			}
		}
	}
	return changed
}

// validMACKey reports whether k is a MAC in the form the away list keys by.
func validMACKey(k string) bool {
	hw, err := net.ParseMAC(k)
	return err == nil && len(hw) > 0 && k == normMAC(k)
}
