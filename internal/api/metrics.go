package api

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// Metrics serves GET /metrics in the Prometheus text format: the numbers the
// dashboard already shows, for the monitoring people already run. It names
// groups and networks but no devices, and works nothing out that needs a scan.
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var b bytes.Buffer
	metric := func(name, help string) {
		fmt.Fprintf(&b, "# HELP lan_orangutan_%s %s\n# TYPE lan_orangutan_%s gauge\n", name, help, name)
	}
	single := func(name, help string, value any) {
		metric(name, help)
		fmt.Fprintf(&b, "lan_orangutan_%s %v\n", name, value)
	}

	metric("info", "The running version.")
	fmt.Fprintf(&b, "lan_orangutan_info{version=\"%s\"} 1\n", metricLabel(h.version))

	stats := h.store.GetStats()
	single("devices", "Devices in the list.", stats.Total)
	single("devices_online", "Devices seen within the last hour.", stats.Online)
	single("devices_offline", "Devices not seen within the last hour.", stats.Offline)
	single("devices_unexpected", "Devices online but not marked as expected.", stats.Unexpected)
	single("devices_missing", "Expected devices that are offline.", stats.Missing)

	metric("group_devices", "Devices in each group.")
	for _, g := range sortedKeys(stats.Groups) {
		fmt.Fprintf(&b, "lan_orangutan_group_devices{group=\"%s\"} %d\n", metricLabel(g), stats.Groups[g])
	}

	scans := h.store.ScanTimes()
	metric("last_scan_timestamp_seconds", "When each network was last scanned, in Unix time.")
	for _, n := range sortedKeys(scans) {
		fmt.Fprintf(&b, "lan_orangutan_last_scan_timestamp_seconds{network=\"%s\"} %d\n", metricLabel(n), scans[n].At.Unix())
	}
	metric("last_scan_duration_seconds", "How long the last scan of each network took.")
	for _, n := range sortedKeys(scans) {
		if d := scans[n].Seconds; d > 0 {
			fmt.Fprintf(&b, "lan_orangutan_last_scan_duration_seconds{network=\"%s\"} %.3f\n", metricLabel(n), d)
		}
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	b.WriteTo(w)
}

// metricLabel escapes a label value the way the text format asks for.
func metricLabel(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
