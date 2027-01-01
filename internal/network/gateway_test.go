package network

import "testing"

func TestParseNetstatGateway(t *testing.T) {
	windows := `Network Destination        Netmask          Gateway       Interface  Metric
          0.0.0.0          0.0.0.0     192.168.9.1     192.168.9.40   2000
          0.0.0.0          0.0.0.0     192.168.8.1    192.168.8.231   1000
          0.0.0.0          0.0.0.0  100.100.100.100   100.124.165.42      0
        127.0.0.0        255.0.0.0         On-link         127.0.0.1    331`
	mac := `Destination        Gateway            Flags               Netif Expire
default            192.168.4.1        UGScg                 en0
default            link#22            UCSIg               utun4`
	for name, c := range map[string]struct{ in, want string }{
		"windows":        {windows, "192.168.8.1"},
		"mac":            {mac, "192.168.4.1"},
		"linux fallback": {"0.0.0.0         10.0.0.1        0.0.0.0         UG        0 0          0 eth0", "10.0.0.1"},
		"on-link only":   {"0.0.0.0  0.0.0.0  On-link  10.0.0.2  25", ""},
		"none":           {"", ""},
	} {
		if got := parseNetstatGateway(c.in); got != c.want {
			t.Errorf("%s: gateway = %q, want %q", name, got, c.want)
		}
	}
}
