package scanner

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// Wake-on-LAN: a sleeping computer's network card listens for a "magic packet"
// holding its own MAC address, and turns the computer on when it sees one. A
// sleeping machine has no IP address to send to, so the packet is broadcast to
// its whole network. Nothing answers it: sending is all that can be confirmed.

const (
	wakePort = 9 // "discard", the usual port; the card only looks at the contents

	// wakeCopies is how many times the packet is sent. Broadcasts are not
	// acknowledged, and a second copy of a lost one costs nothing.
	wakeCopies = 3
	wakeGap    = 100 * time.Millisecond
)

// ErrWakeNoMAC reports a device whose MAC address is not known, usually one on
// another network, where the MAC never reaches this machine.
var ErrWakeNoMAC = uerr.New("wake.noMac", "this device has no MAC address on record, and waking a device needs one")

// errWakeNotLocal reports a device on a network this machine is not on.
// Routers do not pass broadcasts on, so the packet could not arrive.
func errWakeNotLocal(ip string) error {
	return uerr.New("wake.notLocal",
		fmt.Sprintf("%s is not on a network this machine is directly connected to, so it cannot be woken from here", ip), "ip", ip)
}

// magicPacket is six 0xFF bytes and then the MAC address sixteen times.
func magicPacket(mac net.HardwareAddr) []byte {
	return append(bytes.Repeat([]byte{0xFF}, 6), bytes.Repeat(mac, 16)...)
}

// broadcastAddr is the last address of an IPv4 network, which reaches every
// machine on it.
func broadcastAddr(n *net.IPNet) net.IP {
	ip, mask := n.IP.To4(), n.Mask
	if ip == nil {
		return nil
	}
	if len(mask) == net.IPv6len {
		mask = mask[12:]
	}
	out := make(net.IP, net.IPv4len)
	for i := range out {
		out[i] = ip[i] | ^mask[i]
	}
	return out
}

// Wake sends a wake-up packet for d on every network of this machine that d's
// address belongs to. No error means the packet was sent, not that the device
// woke: it never replies.
func Wake(d *types.Device) error {
	return wake(d, broadcastNets(), wakePort)
}

func wake(d *types.Device, nets []localNet, port int) error {
	mac, err := net.ParseMAC(d.MAC)
	if err != nil || len(mac) != 6 || bytes.Equal(mac, make([]byte, 6)) {
		return ErrWakeNoMAC
	}
	ip := net.ParseIP(d.IP)
	packet := magicPacket(mac)
	local, sent := false, false
	var errs []error
	for _, n := range nets {
		// A device known only by its IPv6 address does not say which of this
		// machine's IPv4 networks it is on, so all of them are tried.
		if ip != nil && ip.To4() != nil && !n.net.Contains(ip) {
			continue
		}
		local = true
		if err := sendWake(n, packet, port); err != nil {
			errs = append(errs, err)
			continue
		}
		sent = true
	}
	switch {
	case !local:
		return errWakeNotLocal(d.IP)
	case !sent:
		return fmt.Errorf("could not send the wake-up packet: %w", errors.Join(errs...))
	}
	return nil
}

// sendWake broadcasts packet on one network. Sending from this machine's own
// address there picks the right interface when it has several. Go allows
// broadcasts on every UDP socket, so no extra option is needed.
func sendWake(n localNet, packet []byte, port int) error {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: n.ip})
	if err != nil {
		return err
	}
	defer conn.Close()
	to := &net.UDPAddr{IP: broadcastAddr(n.net), Port: port}
	for i := 0; i < wakeCopies; i++ {
		if i > 0 {
			time.Sleep(wakeGap)
		}
		if _, err := conn.WriteToUDP(packet, to); err != nil {
			return err
		}
	}
	return nil
}
