package cli

import (
	"net"
	"strings"
	"testing"
)

func TestPingCommand(t *testing.T) {
	for _, c := range []struct {
		goos, ip string
		count    int
		want     string
	}{
		{"linux", "192.168.1.2", 4, "ping -c 4 192.168.1.2"},
		{"linux", "fd00::1", 0, "ping fd00::1"},
		{"darwin", "192.168.1.2", 1, "ping -c 1 192.168.1.2"},
		{"darwin", "fd00::1", 4, "ping6 -c 4 fd00::1"},
		{"windows", "192.168.1.2", 4, "ping -n 4 192.168.1.2"},
		{"windows", "192.168.1.2", 0, "ping -t 192.168.1.2"},
	} {
		name, args := pingCommand(c.goos, net.ParseIP(c.ip), c.count)
		if got := name + " " + strings.Join(args, " "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.goos, got, c.want)
		}
	}
}
