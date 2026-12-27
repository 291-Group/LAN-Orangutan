package network

import "testing"

func TestIsLocalScanTarget(t *testing.T) {
	known := []string{"203.0.113.0/24"} // a public LAN this machine is on
	cases := map[string]bool{
		"192.168.1.0/24":  true,
		"10.20.0.0/16":    true,
		"172.16.5.0/24":   true,
		"100.64.0.0/16":   true,
		"10.0.0.0/8":      false, // too large
		"8.8.8.0/24":      false, // the internet
		"0.0.0.0/0":       false,
		"203.0.113.0/25":  true, // inside a network this machine is on
		"203.0.112.0/23":  false,
		"fd00:1:2:3::/64": true,
		"2001:db8::/32":   false,
		"not a network":   false,
	}
	for cidr, want := range cases {
		if got := IsLocalScanTarget(cidr, known); got != want {
			t.Errorf("IsLocalScanTarget(%q) = %v, want %v", cidr, got, want)
		}
	}
}
