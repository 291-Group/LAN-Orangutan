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
// offline entry is recorded for every device that is offline now (not seen for
// OnlineWindow), stamped when it crossed the threshold. The store ignores an
// offline entry when the device's newest log entry is already offline, so
// repeating it on every scan fills in devices that were already offline
// without piling up duplicates.
func DetectLogs(before, after map[string]*types.Device, beforeAt, afterAt time.Time) []types.DeviceLog {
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

		if !cur.LastSeen.IsZero() && !onlineAt(cur, afterAt) {
			logs = append(logs, types.DeviceLog{
				IP:    cur.IP,
				MAC:   cur.MAC,
				Event: types.DeviceLogOffline,
				Time:  cur.LastSeen.Add(offlineAfter),
			})
		}
	}
	return logs
}
