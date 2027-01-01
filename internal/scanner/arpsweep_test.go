package scanner

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func mustPrefix(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func ips(devices []types.Device) []string {
	var out []string
	for _, d := range devices {
		out = append(out, d.IP)
	}
	slices.Sort(out)
	return out
}

func TestParseARPReach(t *testing.T) {
	out := `Neighbor                Linklayer Address Expire(O) Expire(I)          Netif Refs Prbs
169.254.169.254         (incomplete)      (none)    (none)         en0
192.168.4.0             ff:ff:ff:ff:ff:ff (none)    (none)         en0
192.168.4.1             c8:b8:2f:7c:3:8d  2m5s      1m53s          en0    1
192.168.4.20            9a:b:31:3:8a:59   (none)    (none)         en0
192.168.4.24            20:f1:b2:5a:f6:e7 expired   expired        en0    1
192.168.4.40            40:ed:0:27:cf:78  1m35s     expired        en0    1
192.168.4.41            40:ed:0:27:cf:79  expired   31s            en0    1
224.0.0.251             1:0:5e:0:0:fb     (none)    (none)         en0
`
	got := parseARPReach(out, map[string]string{"192.168.4.20": "9a:0b:31:03:8a:59"})
	if want := []string{"192.168.4.1", "192.168.4.20", "192.168.4.40", "192.168.4.41"}; !slices.Equal(ips(got), want) {
		t.Errorf("present = %v, want %v", ips(got), want)
	}
	if got[0].MAC != "C8:B8:2F:7C:03:8D" {
		t.Errorf("MAC = %q", got[0].MAC)
	}
	// A system whose arp ignores -l still gets its table read.
	if got := parseARPReach("? (10.0.0.5) at 8:1b:2c:0:0:5 on en0 ifscope [ethernet]\n", nil); len(got) != 1 {
		t.Errorf("plain table gave %v", got)
	}
}

// A device turned off days ago sits in Linux's table as STALE, and a packet
// sent to it moves it to DELAY. That must not count as an answer.
func TestParseSweepNeigh4(t *testing.T) {
	present, waiting := parseSweepNeigh4(`10.0.0.1 dev eth0 lladdr 08:1b:2c:00:00:01 REACHABLE
10.0.0.2 dev eth0 lladdr 08:1b:2c:00:00:02 DELAY
10.0.0.3 dev eth0  FAILED`)
	if !slices.Equal(ips(present), []string{"10.0.0.1"}) || !waiting {
		t.Errorf("got %v, waiting %v; want only 10.0.0.1, still waiting", ips(present), waiting)
	}
	if _, waiting := parseSweepNeigh4("10.0.0.1 dev eth0 lladdr 08:1b:2c:00:00:01 REACHABLE\n10.0.0.3 dev eth0  FAILED\n"); waiting {
		t.Error("nothing is open, so there is nothing to wait for")
	}
}

func TestHostRange(t *testing.T) {
	for _, c := range []struct {
		cidr, first, last string
	}{
		{"192.168.4.0/22", "192.168.4.1", "192.168.7.254"},
		{"10.0.0.0/16", "10.0.0.1", "10.0.255.254"},
		{"255.255.255.0/24", "255.255.255.1", "255.255.255.254"},
		{"10.0.0.4/31", "10.0.0.4", "10.0.0.5"},
		{"10.0.0.4/32", "10.0.0.4", "10.0.0.4"},
	} {
		first, last, ok := hostRange(mustPrefix(t, c.cidr))
		if !ok || ipFromUint(first).String() != c.first || ipFromUint(last).String() != c.last {
			t.Errorf("%s = %v to %v, %v", c.cidr, ipFromUint(first), ipFromUint(last), ok)
		}
	}
	for _, cidr := range []string{"10.0.0.0/8", "fd00::/64"} {
		if _, _, ok := hostRange(mustPrefix(t, cidr)); ok {
			t.Errorf("%s should not be swept", cidr)
		}
	}
}

func TestARPSweepRun(t *testing.T) {
	prefix := mustPrefix(t, "10.0.0.0/22")
	sent := map[string]int{}
	base := arpSweep{
		send: func(ip net.IP) error { sent[ip.String()]++; return nil },
		read: func(context.Context) ([]types.Device, bool) {
			return []types.Device{{IP: "10.0.1.7", MAC: "A"}, {IP: "172.17.0.1", MAC: "B"}}, false
		},
		batch: 256, rounds: 2, settle: time.Second, poll: time.Millisecond,
	}
	got, ok := base.run(context.Background(), prefix)
	if !ok || !slices.Equal(ips(got), []string{"10.0.1.7"}) {
		t.Errorf("found %v, %v; want only the device on the network", ips(got), ok)
	}
	if len(sent) != 1022 || sent["10.0.0.1"] != 2 || sent["10.0.3.254"] != 2 || sent["10.0.3.255"] != 0 {
		t.Errorf("sent to %d addresses, want each of the 1,022 twice", len(sent))
	}

	// A device that answered early and dropped out of the table still counts.
	reads := 0
	early := base
	early.read = func(context.Context) ([]types.Device, bool) {
		if reads++; reads == 1 {
			return []types.Device{{IP: "10.0.0.9", MAC: "A"}}, false
		}
		return nil, false
	}
	if got, _ := early.run(context.Background(), prefix); !slices.Equal(ips(got), []string{"10.0.0.9"}) {
		t.Errorf("found %v, want the early answer kept", ips(got))
	}

	// Not allowed onto the network: say so, even though the table has entries.
	blocked := base
	blocked.send = func(net.IP) error { return errors.New("no route to host") }
	if _, ok := blocked.run(context.Background(), prefix); ok {
		t.Error("a sweep that could send nothing should not count")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := base.run(ctx, prefix); ok {
		t.Error("a cancelled sweep should not count")
	}
}

// fakeNmap logs what nmap is asked and has it find only 10.0.0.2.
func fakeNmap(t *testing.T) (log string) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("needs shell script stand-ins")
	}
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	script := `#!/bin/sh
echo "args: $*" >> ` + log + `
case "$*" in *"-iL -"*) while read -r l; do echo "target: $l" >> ` + log + `; done;; esac
echo '<nmaprun><host><status state="up"/><address addr="10.0.0.2" addrtype="ipv4"/><hostnames><hostname name="two"/></hostnames><times srtt="1500"/></host></nmaprun>'
`
	if err := os.WriteFile(filepath.Join(dir, "nmap"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return log
}

func TestScanLocalUnprivilegedGivesNmapOnlyWhatAnswered(t *testing.T) {
	log := fakeNmap(t)
	s := New(0, false)
	s.sweepARP = func(context.Context, *net.IPNet) ([]types.Device, bool) {
		return []types.Device{{IP: "10.0.0.2", MAC: "B8:27:EB:00:00:02"}, {IP: "10.0.0.3", MAC: "B8:27:EB:00:00:03"}}, true
	}
	devices, _, ok, err := s.scanLocalUnprivileged(context.Background(), "10.0.0.0/22", mustPrefix(t, "10.0.0.0/22"))
	if err != nil || !ok || !slices.Equal(ips(devices), []string{"10.0.0.2", "10.0.0.3"}) {
		t.Fatalf("devices = %+v, ok %v, err %v", devices, ok, err)
	}
	for _, d := range devices {
		if d.MAC == "" || d.Vendor == "" {
			t.Errorf("%s has MAC %q and vendor %q, want both", d.IP, d.MAC, d.Vendor)
		}
	}
	if devices[0].Hostname != "two" || devices[0].ResponseTime == nil {
		t.Errorf("lost what nmap found: %+v", devices[0])
	}
	b, _ := os.ReadFile(log)
	if got := string(b); strings.Contains(got, "10.0.0.0/22") || !strings.Contains(got, "target: 10.0.0.3\n") {
		t.Errorf("nmap should get the two addresses, not the network:\n%s", got)
	}
}

func TestScanFallsBackToNmapWhenSweepFails(t *testing.T) {
	log := fakeNmap(t)
	s := New(0, false)
	s.sweepARP = func(context.Context, *net.IPNet) ([]types.Device, bool) { return nil, false }
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := s.Scan(ctx, "10.0.0.0/22")
	if err != nil || !result.Success || result.DeviceCount != 1 {
		t.Fatalf("result = %+v, err %v", result, err)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "10.0.0.0/22") {
		t.Errorf("nmap should have swept the network:\n%s", b)
	}
}
