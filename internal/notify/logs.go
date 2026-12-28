package notify

import (
	"sort"
	"strings"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// DetectLogs returns the online/offline transitions to record in the device
// log. It compares the device list from before a scan (at beforeAt) with the
// list after it (at afterAt), the same way Detect does for webhooks.
//
// An online entry is recorded when a device is seen online now but was not
// online before the scan, including the first time a device is discovered. An
// offline entry is recorded when a device crossed the offline threshold in the
// window (offlineSince, afterAt]: a device goes offline by time passing, not by
// a scan seeing something, so the window is what makes it fire once per
// disappearance. A zero offlineSince is a baseline and records no offline
// events.
func DetectLogs(before, after map[string]*types.Device, beforeAt, afterAt, offlineSince time.Time) []types.DeviceLog {
	ips := make([]string, 0, len(after))
	for ip := range after {
		ips = append(ips, ip)
	}
	sort.Strings(ips)

	var logs []types.DeviceLog
	for _, ip := range ips {
		cur := after[ip]
		if ephemeral(cur) {
			continue
		}
		prior := before[ip]
		// A different MAC at a known address is a different device.
		if prior != nil && cur.MAC != "" && prior.MAC != "" && !strings.EqualFold(prior.MAC, cur.MAC) {
			prior = nil
		}
		if prior == nil {
			if old := movedFrom(cur, before, beforeAt); old != "" {
				if p := before[old]; p != nil && strings.EqualFold(p.MAC, cur.MAC) {
					prior = p
				}
			}
		}

		if onlineAt(cur, afterAt) && (prior == nil || !onlineAt(prior, beforeAt)) {
			logs = append(logs, types.DeviceLog{
				IP:    cur.IP,
				MAC:   cur.MAC,
				Event: types.DeviceLogOnline,
				Time:  afterAt,
			})
		}

		if !offlineSince.IsZero() && !cur.LastSeen.IsZero() {
			crossed := cur.LastSeen.Add(offlineAfter)
			if crossed.After(offlineSince) && !crossed.After(afterAt) {
				logs = append(logs, types.DeviceLog{
					IP:    cur.IP,
					MAC:   cur.MAC,
					Event: types.DeviceLogOffline,
					Time:  crossed,
				})
			}
		}
	}
	return logs
}
