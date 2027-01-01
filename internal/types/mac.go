package types

import (
	"encoding/hex"
	"net"
	"strings"
)

// MACFormat is a way to write a MAC address on screen. Files, the API and
// notifications always use colons, so nothing that reads them depends on it.
type MACFormat struct {
	ID      string
	Example string
}

// MACFormats lists the choices, the default first. The two in groups of four
// are how Cisco and Huawei (and H3C) equipment write them.
var MACFormats = []MACFormat{
	{"colon", "D8:5E:D3:43:15:9C"},
	{"hyphen", "D8-5E-D3-43-15-9C"},
	{"dot4", "d85e.d343.159c"},
	{"hyphen4", "d85e-d343-159c"},
}

// ValidMACFormat reports whether id is one of MACFormats.
func ValidMACFormat(id string) bool {
	for _, f := range MACFormats {
		if f.ID == id {
			return true
		}
	}
	return false
}

// FormatMAC writes mac in the given format. Anything that is not a MAC
// address, and any unknown format, leaves it as it is.
func FormatMAC(mac, format string) string {
	if format == "" || format == "colon" {
		return mac
	}
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return mac
	}
	sep, size := "", 2
	switch format {
	case "hyphen":
		sep = "-"
	case "dot4":
		sep, size = ".", 4
	case "hyphen4":
		sep, size = "-", 4
	default:
		return mac
	}
	digits := hex.EncodeToString(hw)
	if size == 2 {
		digits = strings.ToUpper(digits)
	}
	var parts []string
	for i := 0; i < len(digits); i += size {
		parts = append(parts, digits[i:min(i+size, len(digits))])
	}
	return strings.Join(parts, sep)
}

// ParseMAC reads a MAC address in any of MACFormats and returns it with
// colons, in lower case.
func ParseMAC(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 14 && strings.Count(s, "-") == 2 {
		s = strings.ReplaceAll(s, "-", ".")
	}
	hw, err := net.ParseMAC(s)
	if err != nil {
		return "", false
	}
	return hw.String(), true
}
