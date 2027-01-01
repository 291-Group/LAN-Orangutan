package storage

import (
	"net"
	"strings"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// How many days of online history each device keeps. 0 keeps none.
const (
	DefaultHistoryDays = 30
	MaxHistoryDays     = 365
)

// HistoryDays returns how many days of online history are kept.
func (s *Storage) HistoryDays() int {
	defer s.readLock()()
	return s.historyDaysLocked()
}

func (s *Storage) historyDaysLocked() int {
	if s.state.HistoryDays != nil {
		return min(max(*s.state.HistoryDays, 0), MaxHistoryDays)
	}
	return DefaultHistoryDays
}

// SetHistoryDays changes how many days are kept, or with nil goes back to the
// default. History older than that is dropped at once.
func (s *Storage) SetHistoryDays(days *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	if days == nil {
		s.state.HistoryDays = nil
	} else {
		v := min(max(*days, 0), MaxHistoryDays)
		s.state.HistoryDays = &v
	}
	if err := s.saveState(); err != nil {
		return err
	}
	now := time.Now()
	for _, d := range s.devices {
		s.trimHistoryLocked(d, now)
	}
	return s.saveDevices()
}

// trimHistoryLocked drops the history that is too old to keep. Callers hold
// s.mu.
func (s *Storage) trimHistoryLocked(d *types.Device, now time.Time) {
	days := s.historyDaysLocked()
	if days == 0 {
		d.OnlineHistory = nil
		return
	}
	d.OnlineHistory = d.OnlineHistory.Since(now.AddDate(0, 0, -days))
}

// sightedLocked records that a device was seen now. When it had been away long
// enough to count as offline, the online period that ended is added to its
// history and a new one starts. Every path that marks a device as seen goes
// through here, with LastSeen still holding the previous sighting. Callers
// hold s.mu.
//
// A gap only counts when a scan of the device's network ran and did not find
// it. If none ran, because the app was stopped or scans are hours apart,
// nothing is known about the gap and the period carries on: otherwise every
// restart would read as the whole network going down.
func (s *Storage) sightedLocked(d *types.Device, now time.Time) {
	last := d.LastSeen
	d.LastSeen = now
	switch {
	case d.OnlineSince.IsZero() || last.IsZero():
		// New, or recorded before history was kept.
		d.OnlineSince = now
	case now.Sub(last) >= types.OfflineAfter && s.scannedAfterLocked(d.IP, last.Add(sameSightingWindow)):
		d.OnlineHistory = d.OnlineHistory.Add(types.OnlineSpan{From: d.OnlineSince, To: last})
		d.OnlineSince = now
	}
	s.trimHistoryLocked(d, now)
}

// scannedAfterLocked reports whether a network holding ip was last scanned
// after t. Scans save their devices before their time, so during a merge this
// is the scan before the one being saved. Callers hold s.mu.
func (s *Storage) scannedAfterLocked(ip string, t time.Time) bool {
	addr := net.ParseIP(ip)
	for cidr, at := range s.state.LastScan {
		if !at.After(t) {
			continue
		}
		if _, n, err := net.ParseCIDR(cidr); err == nil && n.Contains(addr) {
			return true
		}
	}
	return false
}

// MarkSeen records that the device at ip answered just now, outside a scan.
func (s *Storage) MarkSeen(ip string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	d, ok := s.devices[ip]
	if !ok {
		return uerr.Newf("device.notFound", "no device at %s", "ip", ip)
	}
	s.sightedLocked(d, time.Now())
	return s.saveDevices()
}

// carryOnline gives d the online history of old, the same device seen earlier
// at another address, along with when it was last seen there, for
// sightedLocked to compare with.
func carryOnline(d, old *types.Device) {
	d.OnlineSince, d.OnlineHistory, d.LastSeen = old.OnlineSince, old.OnlineHistory, old.LastSeen
}

// joinOnline folds the online history of stale, an older record of the same
// device, into keep.
func joinOnline(keep, stale *types.Device) {
	if stale.OnlineSince.IsZero() {
		return
	}
	if keep.OnlineSince.IsZero() {
		keep.OnlineSince = keep.LastSeen
	}
	all := keep.OnlineHistory.Add(stale.OnlineHistory...).Add(
		types.OnlineSpan{From: stale.OnlineSince, To: stale.LastSeen},
		types.OnlineSpan{From: keep.OnlineSince, To: keep.LastSeen})
	// The newest period is the one keep is in, or was last in.
	current := all[len(all)-1]
	keep.OnlineSince = current.From
	keep.OnlineHistory = all[:len(all)-1]
}

// MACFormat returns how MAC addresses are written on screen.
func (s *Storage) MACFormat() string {
	defer s.readLock()()
	if types.ValidMACFormat(s.state.MACFormat) {
		return s.state.MACFormat
	}
	return types.MACFormats[0].ID
}

// SetMACFormat changes how MAC addresses are written on screen.
func (s *Storage) SetMACFormat(format string) error {
	format = strings.ToLower(strings.TrimSpace(format))
	if !types.ValidMACFormat(format) {
		return uerr.Newf("macFormat.unknown", "%q is not a MAC address format", "value", format)
	}
	if format == types.MACFormats[0].ID {
		format = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	s.state.MACFormat = format
	return s.saveState()
}
