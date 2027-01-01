package storage

// Bounds for the scan time limit, in minutes. A /16 swept at the pace measured
// on a real network takes about twenty minutes, and several times that without
// root, so the ceiling leaves room for one and still stops a scan that hangs.
const (
	MinScanTimeLimit = 1
	MaxScanTimeLimit = 240
)

// ScanTimeLimitOrDefault resolves how many minutes the scan of one network may
// take: the override if one has been saved, otherwise the config default.
func (s *Storage) ScanTimeLimitOrDefault(configDefault int) int {
	defer s.readLock()()
	if s.state.ScanTimeLimit != nil {
		return *s.state.ScanTimeLimit
	}
	return configDefault
}

// ScanTimeLimitOverridden reports whether an override has been saved.
func (s *Storage) ScanTimeLimitOverridden() bool {
	defer s.readLock()()
	return s.state.ScanTimeLimit != nil
}

// SetScanTimeLimit saves the override, or with nil removes it so the config
// file applies again.
func (s *Storage) SetScanTimeLimit(minutes *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	if minutes == nil {
		s.state.ScanTimeLimit = nil
	} else {
		v := min(max(*minutes, MinScanTimeLimit), MaxScanTimeLimit)
		s.state.ScanTimeLimit = &v
	}
	return s.saveState()
}
