package storage

import "time"

// UpdateCheckEnabled reports whether the user has turned the daily check for a
// newer release on. It is off until they do.
func (s *Storage) UpdateCheckEnabled() bool {
	defer s.readLock()()
	return s.state.UpdateCheck != nil && *s.state.UpdateCheck
}

// SetUpdateCheck turns the check on or off. Turning it off also forgets what it
// found, so no notice lingers from a check the user no longer wants.
func (s *Storage) SetUpdateCheck(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	if on {
		s.state.UpdateCheck = &on
	} else {
		s.state.UpdateCheck = nil
		s.state.LatestVersion = ""
		s.state.UpdateCheckedAt = time.Time{}
	}
	return s.saveState()
}

// LatestVersion returns the newest release the check found, and when it looked.
func (s *Storage) LatestVersion() (string, time.Time) {
	defer s.readLock()()
	return s.state.LatestVersion, s.state.UpdateCheckedAt
}

// SetLatestVersion records what a check found. If the check was turned off
// while it was running, the answer is dropped.
func (s *Storage) SetLatestVersion(version string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	if s.state.UpdateCheck == nil || !*s.state.UpdateCheck {
		return nil
	}
	s.state.LatestVersion = version
	s.state.UpdateCheckedAt = at
	return s.saveState()
}
