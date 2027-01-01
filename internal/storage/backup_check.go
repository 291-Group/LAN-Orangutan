package storage

import (
	"net"
	"strings"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/i18n"
	"github.com/291-Group/LAN-Orangutan/internal/notify"
	"github.com/291-Group/LAN-Orangutan/internal/types"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// Bounds for the numeric settings a backup can carry. They match what the
// Settings page and the API accept when the same values are entered there.
const (
	backupMaxRetentionDays = 36500
	backupMaxDevices       = 1000000
	backupMinScanInterval  = 10
	backupMaxScanInterval  = 86400
)

// checkBackupState validates and cleans the settings in a backup before they
// replace the current ones. Webhooks go through the same URL, event and name
// checks as one added on the Settings page; numbers are kept to the same
// ranges; networks must be CIDRs; group, location and network names must be
// valid.
func checkBackupState(st *types.ScanState) error {
	if st == nil {
		return nil
	}

	// What the update check found is looked up again, never taken from a file.
	st.LatestVersion = ""
	st.UpdateCheckedAt = time.Time{}

	footer, err := validateFooter(st.FooterText)
	if err != nil {
		return err
	}
	st.FooterText = footer

	// A language this version does not have goes back to English.
	if !i18n.Supported(st.NotifyLanguage) {
		st.NotifyLanguage = ""
	}

	if len(st.Webhooks) > MaxWebhooks {
		return uerr.Newf("webhook.tooMany", "there can be at most %d webhooks", "max", MaxWebhooks)
	}
	seenURL := map[string]bool{}
	for i, w := range st.Webhooks {
		name, err := validateWebhookName(w.Name)
		if err != nil {
			return err
		}
		url, err := notify.ValidateURL(w.URL)
		if err != nil {
			return err
		}
		if seenURL[url] {
			return errDuplicateWebhookURL()
		}
		seenURL[url] = true
		events, err := notify.NormalizeEvents(w.Events)
		if err != nil {
			return err
		}
		id := w.ID
		if !isWebhookID(id) {
			if id, err = newWebhookID(); err != nil {
				return err
			}
		}
		st.Webhooks[i] = types.Webhook{ID: id, Name: name, URL: url, Events: events, Enabled: w.Enabled}
	}

	clamp := func(p *int, lo, hi int) {
		if p == nil {
			return
		}
		if *p < lo {
			*p = lo
		}
		if *p > hi {
			*p = hi
		}
	}
	clamp(st.RetentionDays, 0, backupMaxRetentionDays)
	clamp(st.MaxDevices, 0, backupMaxDevices)
	clamp(st.ScanInterval, backupMinScanInterval, backupMaxScanInterval)
	clamp(st.ScanTimeLimit, MinScanTimeLimit, MaxScanTimeLimit)
	clamp(st.HistoryDays, 0, MaxHistoryDays)
	if !types.ValidMACFormat(st.MACFormat) {
		st.MACFormat = ""
	}

	for _, list := range []*[]string{st.Networks, st.ExcludeNetworks} {
		if list == nil {
			continue
		}
		for _, c := range *list {
			if _, _, err := net.ParseCIDR(strings.TrimSpace(c)); err != nil {
				return uerr.Newf("network.invalid", "%q is not a valid network (use CIDR form, e.g. 192.168.1.0/24)", "value", c)
			}
		}
	}

	if st.Groups != nil {
		cleaned, err := validateGroupNames(*st.Groups)
		if err != nil {
			return err
		}
		st.Groups = &cleaned
	}
	for i, l := range st.Locations {
		clean, err := validateLocationName(l)
		if err != nil {
			return err
		}
		st.Locations[i] = clean
	}
	// Devices kept aside while away: drop anything malformed, then keep the
	// most recently seen if there are more than the store would ever hold.
	for k, d := range st.Away {
		key := normMAC(k)
		if d == nil || !validMACKey(key) || !sameMAC(d.MAC, key) || net.ParseIP(d.IP) == nil {
			delete(st.Away, k)
			continue
		}
		if key != k {
			delete(st.Away, k)
			st.Away[key] = d
		}
	}
	trimAway(st.Away)
	for k, at := range st.SharedMACs {
		key := normMAC(k)
		if !validMACKey(key) {
			delete(st.SharedMACs, k)
			continue
		}
		if key != k {
			delete(st.SharedMACs, k)
			st.SharedMACs[key] = at
		}
	}
	trimShared(st.SharedMACs)
	names, err := checkNetworkNames(st.NetworkNames)
	if err != nil {
		return err
	}
	st.NetworkNames = names
	return nil
}

// isWebhookID reports whether id has the form newWebhookID makes: 12 hex
// characters.
func isWebhookID(id string) bool {
	if len(id) != 12 {
		return false
	}
	for _, r := range id {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

func copyWebhooks(ws []types.Webhook) []types.Webhook {
	if ws == nil {
		return nil
	}
	out := make([]types.Webhook, len(ws))
	for i, w := range ws {
		out[i] = copyWebhook(w)
	}
	return out
}
