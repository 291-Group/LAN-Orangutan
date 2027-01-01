package scanner

import (
	"bytes"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

func mustNet(t *testing.T, cidr string) localNet {
	t.Helper()
	ip, n, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return localNet{ip: ip.To4(), net: n}
}

func TestBroadcastAddr(t *testing.T) {
	for cidr, want := range map[string]string{
		"192.168.1.20/24": "192.168.1.255",
		"192.168.4.20/22": "192.168.7.255",
		"10.0.0.1/8":      "10.255.255.255",
	} {
		if got := broadcastAddr(mustNet(t, cidr).net).String(); got != want {
			t.Errorf("broadcastAddr(%s) = %s, want %s", cidr, got, want)
		}
	}
}

func TestWakeSendsMagicPacket(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	port := conn.LocalAddr().(*net.UDPAddr).Port

	// A /32 on loopback "broadcasts" to itself, so the test stays on this machine.
	err = wake(&types.Device{IP: "127.0.0.1", MAC: "aa:bb:cc:dd:ee:0f"}, []localNet{mustNet(t, "127.0.0.1/32")}, port)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 200)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	want := append(bytes.Repeat([]byte{0xFF}, 6), bytes.Repeat([]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x0f}, 16)...)
	if n != 102 || !bytes.Equal(buf[:n], want) {
		t.Fatalf("got %d bytes %x", n, buf[:n])
	}
}

func TestWakeRefusals(t *testing.T) {
	nets := []localNet{mustNet(t, "192.168.1.5/24")}
	for _, mac := range []string{"", "nonsense", "00:00:00:00:00:00", "02:00:5e:10:00:00:00:01"} {
		if err := wake(&types.Device{IP: "192.168.1.9", MAC: mac}, nets, 9); !errors.Is(err, ErrWakeNoMAC) {
			t.Errorf("MAC %q: got %v, want ErrWakeNoMAC", mac, err)
		}
	}
	err := wake(&types.Device{IP: "10.9.9.9", MAC: "aa:bb:cc:dd:ee:ff"}, nets, 9)
	if err == nil || !strings.Contains(err.Error(), "10.9.9.9 is not on a network") {
		t.Errorf("a device on another network should be refused, got %v", err)
	}
}
