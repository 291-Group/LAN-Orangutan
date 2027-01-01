package scanner

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func reverseReply(ip, name string) []byte {
	msg := []byte{0, 0, 0x84, 0, 0, 0, 0, 1, 0, 0, 0, 0}
	return append(msg, record(reverseName(ip), typePTR, dnsName(name))...)
}

func TestReverseAnswer(t *testing.T) {
	const ip = "192.168.1.220"
	question := reverseReply(ip, "deb-220.local")
	question[2] = 0
	tests := []struct {
		what string
		msg  []byte
		want string
	}{
		{"its own name", reverseReply(ip, "deb-220.local"), "deb-220"},
		{"a name for another address", reverseReply("192.168.1.1", "deb-220.local"), ""},
		{"a question, not an answer", question, ""},
		{"localhost", reverseReply(ip, "localhost.local"), ""},
		{"a control character", reverseReply(ip, "deb\x1b[31m.local"), ""},
		{"broken text", reverseReply(ip, "deb\xff.local"), ""},
		{"cut short", reverseReply(ip, "deb-220.local")[:30], ""},
		{"empty", nil, ""},
	}
	for _, tt := range tests {
		if got := reverseAnswer(tt.msg, ip); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.what, got, tt.want)
		}
	}
}

func TestGroupUnnamed(t *testing.T) {
	mk := func(s string) localNet {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		return localNet{ip: ip.To4(), net: n}
	}
	groups := groupUnnamed([]types.Device{
		{IP: "192.168.1.220"},
		{IP: "192.168.1.5", Hostname: "named"},
		{IP: "10.0.5.9"},
		{IP: "172.20.0.4"}, // reached through a router
		{IP: "fd00::1"},
		{IP: "192.168.1.240"},
	}, []localNet{mk("192.168.1.90/24"), mk("10.0.5.1/24")})

	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2", len(groups))
	}
	if g := groups[0]; g.from.String() != "192.168.1.90" || len(g.ips) != 2 || g.ips[0] != "192.168.1.220" || g.ips[1] != "192.168.1.240" {
		t.Errorf("first group = %+v", g)
	}
	if g := groups[1]; g.from.String() != "10.0.5.1" || len(g.ips) != 1 || g.ips[0] != "10.0.5.9" {
		t.Errorf("second group = %+v", g)
	}
}

func TestApplyNamesKeepsExisting(t *testing.T) {
	devices := []types.Device{{IP: "192.168.1.2", Hostname: "router"}, {IP: "192.168.1.3"}, {IP: "192.168.1.4", Type: TypeServer}}
	applyNames(devices, map[string]string{"192.168.1.2": "other", "192.168.1.3": "deb-240"})
	if devices[0].Hostname != "router" || devices[1].Hostname != "deb-240" || devices[2].Hostname != "" || devices[2].Type != TypeServer {
		t.Errorf("got %+v", devices)
	}
}

// The whole exchange over real sockets. The first question is dropped, as
// Wi-Fi may do, and the reply only comes to the second.
func TestCollectReverseAsksAgain(t *testing.T) {
	listen := func() *net.UDPConn {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	device, conn := listen(), listen()
	defer device.Close()
	defer conn.Close()

	var asked atomic.Int32
	go func() {
		buf := make([]byte, 1500)
		for {
			n, src, err := device.ReadFromUDP(buf)
			if err != nil {
				return
			}
			name, _, err := decodeDNSName(buf[:n], 12)
			if asked.Add(1) > 1 && err == nil && name == "1.0.0.127.in-addr.arpa" {
				_, _ = device.WriteToUDP(reverseReply("127.0.0.1", "deb-220.local"), src)
			}
		}
	}()

	start := time.Now()
	names := collectReverse(context.Background(), conn, device.LocalAddr().(*net.UDPAddr), []string{"127.0.0.1"}, 300*time.Millisecond)
	if names["127.0.0.1"] != "deb-220" {
		t.Errorf("names = %v", names)
	}
	if got := asked.Load(); got != 2 {
		t.Errorf("asked %d times, want 2", got)
	}
	if d := time.Since(start); d > 590*time.Millisecond {
		t.Errorf("took %v: it should stop once everything is named", d)
	}
}
