package scanner

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func mustCIDR(t *testing.T, s string) *net.IPNet {
	t.Helper()
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTooLargeToSweep(t *testing.T) {
	for cidr, want := range map[string]bool{
		"10.0.0.0/8": true, "172.16.0.0/12": true, "10.0.0.0/15": true,
		"10.0.0.0/16": false, "192.168.1.0/24": false,
		"100.64.0.0/10": false, // Tailscale is asked, never swept
		"fd00::/8":      false,
		"nonsense":      false,
	} {
		if got := TooLargeToSweep(cidr); got != want {
			t.Errorf("TooLargeToSweep(%q) = %v, want %v", cidr, got, want)
		}
	}
}

func TestSelectLargeTargets(t *testing.T) {
	ifaces := []ifaceNet{
		{broadcast: true, ip: net.ParseIP("10.1.2.3")},
		{broadcast: true, ip: net.ParseIP("10.1.2.4")},     // same /24, listed once
		{broadcast: false, ip: net.ParseIP("10.8.0.2")},    // a tunnel
		{broadcast: true, ip: net.ParseIP("192.168.1.20")}, // another network
	}
	addresses := []string{
		"10.9.9.9", "10.1.2.77", // inside the /24 already
		"192.168.1.5", "fd00::1", "junk", "10.9.9.9", "10.200.0.1",
	}
	got := selectLargeTargets(mustCIDR(t, "10.0.0.0/8"), addresses, ifaces)
	want := []string{"10.1.2.0/24", "10.9.9.9", "10.200.0.1"}
	if !slices.Equal(got, want) {
		t.Errorf("targets = %v, want %v", got, want)
	}

	var many []string
	for i := range maxLargeTargets + 50 {
		many = append(many, net.IPv4(10, 5, byte(i>>8), byte(i)).String())
	}
	if got := selectLargeTargets(mustCIDR(t, "10.0.0.0/8"), many, nil); len(got) != maxLargeTargets {
		t.Errorf("%d targets, want the cap of %d", len(got), maxLargeTargets)
	}
}

func TestNeighStateWorthProbing(t *testing.T) {
	out := `10.0.0.1 dev eth0 lladdr 08:1b:2c:00:00:01 REACHABLE
10.0.0.2 dev eth0 lladdr 08:1b:2c:00:00:02 STALE
10.0.0.3 dev eth0 lladdr 08:1b:2c:00:00:03 PERMANENT
10.0.0.4 dev eth0  FAILED
10.0.0.5 dev eth0 lladdr 08:1b:2c:00:00:05 INCOMPLETE`
	var got []string
	for _, d := range parseIPNeigh4States(out, neighStateWorthProbing) {
		got = append(got, d.IP)
	}
	if want := []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"}; !slices.Equal(got, want) {
		t.Errorf("worth probing = %v, want %v", got, want)
	}
}

// #69: a /8 is never handed to nmap. The addresses worth checking are, and
// only the ones that answer are reported.
func TestScanLargeNetworkChecksKnownAddresses(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("needs shell script stand-ins")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	for name, script := range map[string]string{
		"nmap": `echo "args: $*" >> ` + log + `
case "$*" in *"-iL -"*) while read -r l; do echo "target: $l" >> ` + log + `; done;; esac
echo '<nmaprun><host><status state="up"/><address addr="10.99.0.2" addrtype="ipv4"/><hostnames><hostname name="two"/></hostnames></host></nmaprun>'`,
		"arp-scan": `echo "arp-scan ran" >> ` + log + `; exit 1`,
		"ip": `[ "$1" = "-4" ] || exit 1
echo "10.99.0.1 dev eth0 lladdr 08:1b:2c:00:00:01 REACHABLE"
echo "10.99.0.2 dev eth0 lladdr 08:1b:2c:00:00:02 STALE"`,
		"arp": `echo "? (10.99.0.1) at 8:1b:2c:0:0:1 on en0 ifscope [ethernet]"
echo "? (10.99.0.2) at 8:1b:2c:0:0:2 on en0 ifscope [ethernet]"`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)

	s := New(0, false)
	s.SetKnownAddresses(func() []string { return []string{"10.99.0.3", "192.168.1.9"} })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := s.Scan(ctx, "10.0.0.0/8")
	if err != nil || !result.Success {
		t.Fatalf("scan failed: %v %+v", err, result)
	}
	if len(result.Devices) != 1 || result.Devices[0].IP != "10.99.0.2" {
		t.Errorf("devices = %+v, want only the one that answered", result.Devices)
	}

	b, _ := os.ReadFile(log)
	got := string(b)
	for _, want := range []string{"target: 10.99.0.1\n", "target: 10.99.0.2\n", "target: 10.99.0.3\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("nmap was not given %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"10.0.0.0/8", "192.168.1.9", "arp-scan"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q should not have been used:\n%s", bad, got)
		}
	}
}

// With nmap missing or failing there is no other sweep to try: arp-scan would
// take on the whole network.
func TestScanLargeNetworkSkipsArpScan(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("needs shell script stand-ins")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	for name, script := range map[string]string{"nmap": "exit 1", "arp-scan": ": > " + marker} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	s := New(0, false)
	s.SetKnownAddresses(func() []string { return []string{"10.99.0.3"} })
	result, err := s.Scan(context.Background(), "10.0.0.0/8")
	if err != nil || result.Success {
		t.Fatalf("want a failed scan, got %v %+v", err, result)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("arp-scan was run on a network too large to sweep")
	}
}
