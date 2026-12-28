package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// Device log bounds. maxDeviceLogs caps the file even when log retention is
// switched off, so a device that flaps every minute cannot grow it forever.
const (
	maxDeviceLogs            = 100000
	defaultDeviceLogPageSize = 20
	maxDeviceLogPageSize     = 100
	// logDedupeWindow suppresses the same event for the same device recorded
	// twice in quick succession, which happens when two scans overlap.
	logDedupeWindow = 2 * time.Minute
)

// loadLogs reads the device logs from the JSON file.
func (s *Storage) loadLogs() error {
	data, err := os.ReadFile(s.logsFile)
	if err != nil {
		return err
	}
	if st, ok := statStamp(s.logsFile); ok {
		s.logsStamp = st
	}
	if len(data) == 0 {
		return nil
	}
	var logs []types.DeviceLog
	if err := json.Unmarshal(data, &logs); err != nil {
		return err
	}
	s.logs = logs
	return nil
}

// refreshLogsLocked reloads the device logs if another process has changed
// the file since this one last read or wrote it. Callers hold s.mu for writing.
func (s *Storage) refreshLogsLocked() {
	st, ok := statStamp(s.logsFile)
	if !ok || st == s.logsStamp {
		return
	}
	data, err := os.ReadFile(s.logsFile)
	if err != nil {
		return
	}
	var fresh []types.DeviceLog
	if len(data) > 0 {
		if err := json.Unmarshal(data, &fresh); err != nil {
			return
		}
	}
	s.logs = fresh
	s.logsStamp = st
}

// saveLogs writes the device logs to the JSON file atomically.
func (s *Storage) saveLogs() error {
	data, err := json.MarshalIndent(s.logs, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal device logs: %w", err)
	}
	st, err := atomicWrite(s.logsFile, data)
	if err != nil {
		return err
	}
	s.logsStamp = st
	return nil
}

// sameLogDevice reports whether a log entry belongs to the device identified
// by mac and ip: by MAC when both sides have one, by IP otherwise.
func sameLogDevice(logMAC, logIP, mac, ip string) bool {
	if mac != "" && logMAC != "" {
		return sameMAC(mac, logMAC)
	}
	return ip != "" && logIP == ip
}

// AppendDeviceLogs records online/offline transitions. Entries without a
// usable IP, event or time are ignored, as is a repeat of an event already
// recorded for the same device within logDedupeWindow. An offline entry is
// also ignored when the device's newest entry is already offline, since a
// device stays offline until it comes online again. Older entries are then
// trimmed to the retention window and the entry cap.
func (s *Storage) AppendDeviceLogs(entries []types.DeviceLog) error {
	if len(entries) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()

	now := time.Now()
	added := false
	for _, e := range entries {
		if e.IP == "" || !types.ValidDeviceLogEvent(e.Event) {
			continue
		}
		if e.Time.IsZero() {
			e.Time = now
		}
		if e.Event == types.DeviceLogOffline && s.latestEventLocked(e) == types.DeviceLogOffline {
			continue
		}
		if s.duplicateLogLocked(e) {
			continue
		}
		s.logs = append(s.logs, e)
		added = true
	}
	if !added {
		return nil
	}

	// Keep the file in time order so trimming the oldest is a prefix cut.
	sort.SliceStable(s.logs, func(i, j int) bool {
		return s.logs[i].Time.Before(s.logs[j].Time)
	})
	s.pruneLogsLocked(now)
	return s.saveLogs()
}

// latestEventLocked returns the event of the device's newest log entry, or ""
// when the device has no entries yet. Callers hold s.mu.
func (s *Storage) latestEventLocked(e types.DeviceLog) string {
	for i := len(s.logs) - 1; i >= 0; i-- {
		prev := s.logs[i]
		if sameLogDevice(prev.MAC, prev.IP, e.MAC, e.IP) {
			return prev.Event
		}
	}
	return ""
}

// duplicateLogLocked reports whether the same event for the same device is
// already recorded within logDedupeWindow of e. Callers hold s.mu.
func (s *Storage) duplicateLogLocked(e types.DeviceLog) bool {
	for i := len(s.logs) - 1; i >= 0; i-- {
		prev := s.logs[i]
		if e.Time.Sub(prev.Time) > logDedupeWindow {
			break
		}
		if prev.Event == e.Event && sameLogDevice(prev.MAC, prev.IP, e.MAC, e.IP) {
			diff := e.Time.Sub(prev.Time)
			if diff < 0 {
				diff = -diff
			}
			if diff <= logDedupeWindow {
				return true
			}
		}
	}
	return false
}

// pruneLogsLocked drops entries older than the log retention window and keeps
// the newest maxDeviceLogs entries. A zero retention keeps logs forever (up to
// the entry cap). It reports whether anything was removed. Callers hold s.mu.
func (s *Storage) pruneLogsLocked(now time.Time) bool {
	removed := false
	if s.logRetentionDays > 0 && len(s.logs) > 0 {
		cutoff := now.Add(-time.Duration(s.logRetentionDays) * 24 * time.Hour)
		keep := s.logs[:0]
		for _, e := range s.logs {
			if e.Time.Before(cutoff) {
				removed = true
				continue
			}
			keep = append(keep, e)
		}
		s.logs = keep
	}
	if len(s.logs) > maxDeviceLogs {
		s.logs = s.logs[len(s.logs)-maxDeviceLogs:]
		removed = true
	}
	return removed
}

// SetLogRetention sets how many days of device logs to keep (zero keeps them
// forever) and trims what is already stored straight away.
func (s *Storage) SetLogRetention(days int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	s.logRetentionDays = days
	if s.pruneLogsLocked(time.Now()) {
		return s.saveLogs()
	}
	return nil
}

// LogRetentionDaysOrDefault resolves how many days of device logs to keep: the
// UI override if one has been saved, otherwise the configured default.
func (s *Storage) LogRetentionDaysOrDefault(configDefault int) int {
	defer s.readLock()()
	if s.state.LogRetentionDays != nil {
		return *s.state.LogRetentionDays
	}
	return configDefault
}

// GetLogRetentionOverride returns the saved log retention override, or nil
// when the setting follows the config default. The pointer is a copy.
func (s *Storage) GetLogRetentionOverride() *int {
	defer s.readLock()()
	if s.state.LogRetentionDays == nil {
		return nil
	}
	v := *s.state.LogRetentionDays
	return &v
}

// SetLogRetentionOverride saves the log retention override so it survives a
// restart. A nil pointer clears it, falling back to the config default. The
// caller applies it with SetLogRetention.
func (s *Storage) SetLogRetentionOverride(days *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	if days == nil {
		s.state.LogRetentionDays = nil
	} else {
		v := *days
		s.state.LogRetentionDays = &v
	}
	return s.saveState()
}

// MACFormatOrDefault resolves how MAC addresses are shown: the UI override if
// one has been saved, otherwise the configured default, falling back to the
// standard colon form if neither is usable.
func (s *Storage) MACFormatOrDefault(configDefault string) string {
	defer s.readLock()()
	if s.state.MACFormat != nil && types.ValidMACFormat(*s.state.MACFormat) {
		return *s.state.MACFormat
	}
	if types.ValidMACFormat(configDefault) {
		return configDefault
	}
	return types.MACFormatColon
}

// GetMACFormatOverride returns the saved MAC format override, or nil when the
// setting follows the config default. The pointer is a copy.
func (s *Storage) GetMACFormatOverride() *string {
	defer s.readLock()()
	if s.state.MACFormat == nil {
		return nil
	}
	v := *s.state.MACFormat
	return &v
}

// SetMACFormatOverride saves the MAC display format override so it survives a
// restart. A nil pointer clears it, falling back to the config default.
func (s *Storage) SetMACFormatOverride(format *string) error {
	if format != nil && !types.ValidMACFormat(*format) {
		return uerr.Newf("macFormat.invalid", "unknown MAC format %q (choose colon or hyphen)", "value", *format)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	if format == nil {
		s.state.MACFormat = nil
	} else {
		v := *format
		s.state.MACFormat = &v
	}
	return s.saveState()
}

// DeviceLogs returns one page of logs for the device at ip (following the
// device by MAC when it has one), newest first, together with the total number
// of entries that match. Pages are one-based; an out-of-range page returns no
// entries.
func (s *Storage) DeviceLogs(ip string, page, pageSize int) ([]types.DeviceLog, int) {
	defer s.readLock()()

	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultDeviceLogPageSize
	}
	if pageSize > maxDeviceLogPageSize {
		pageSize = maxDeviceLogPageSize
	}

	var mac string
	if d := s.devices[ip]; d != nil {
		mac = d.MAC
	}

	type indexed struct {
		log types.DeviceLog
		idx int
	}
	matched := make([]indexed, 0, 32)
	for i, e := range s.logs {
		if sameLogDevice(e.MAC, e.IP, mac, ip) {
			matched = append(matched, indexed{log: e, idx: i})
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if !matched[i].log.Time.Equal(matched[j].log.Time) {
			return matched[i].log.Time.After(matched[j].log.Time)
		}
		return matched[i].idx > matched[j].idx
	})

	total := len(matched)
	start := (page - 1) * pageSize
	if start >= total {
		return []types.DeviceLog{}, total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	out := make([]types.DeviceLog, 0, end-start)
	for _, m := range matched[start:end] {
		out = append(out, m.log)
	}
	return out, total
}

// LastChangeTimes returns, for each device keyed by its IP, the time of the
// most recent online/offline log entry. Devices without a matching entry are
// omitted. Entries follow the same identity rule as DeviceLogs: by MAC when
// both the device and the entry carry one, by IP otherwise.
func (s *Storage) LastChangeTimes(devices map[string]*types.Device) map[string]time.Time {
	defer s.readLock()()

	latestByMAC := make(map[string]time.Time)
	latestByIP := make(map[string]time.Time)  // entries with no MAC
	latestAnyIP := make(map[string]time.Time) // entries with or without MAC
	for _, e := range s.logs {
		if e.MAC != "" {
			k := normMAC(e.MAC)
			if e.Time.After(latestByMAC[k]) {
				latestByMAC[k] = e.Time
			}
		} else if e.Time.After(latestByIP[e.IP]) {
			latestByIP[e.IP] = e.Time
		}
		if e.Time.After(latestAnyIP[e.IP]) {
			latestAnyIP[e.IP] = e.Time
		}
	}

	out := make(map[string]time.Time, len(devices))
	for ip, d := range devices {
		if d == nil {
			continue
		}
		var t time.Time
		if d.MAC != "" {
			t = latestByMAC[normMAC(d.MAC)]
			if lt := latestByIP[ip]; lt.After(t) {
				t = lt
			}
		} else {
			t = latestAnyIP[ip]
		}
		if !t.IsZero() {
			out[ip] = t
		}
	}
	return out
}

// cleanDeviceLogs keeps only well-formed log entries, sorted oldest first and
// capped at maxDeviceLogs. It is used when restoring a backup.
func cleanDeviceLogs(logs []types.DeviceLog) []types.DeviceLog {
	if len(logs) == 0 {
		return nil
	}
	out := make([]types.DeviceLog, 0, len(logs))
	for _, e := range logs {
		if e.IP == "" || !types.ValidDeviceLogEvent(e.Event) || e.Time.IsZero() {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Time.Before(out[j].Time)
	})
	if len(out) > maxDeviceLogs {
		out = out[len(out)-maxDeviceLogs:]
	}
	return out
}
