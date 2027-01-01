package scanner

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// Without root, nmap cannot send ARP requests. It tries to connect to ports 80
// and 443 on every address instead, a few at a time, which takes minutes on a
// /22, looks like the port scan it is, and misses every device with neither
// port open. Any program may send an ordinary packet, though, and the system
// then has to find the device with ARP before it can deliver it. So one small
// packet goes to every address, and the system's own table says who answered.

// arpSweepPort receives the packets: 9, "discard", meant for data to ignore.
const arpSweepPort = 9

// arpSweep is one sweep. Its parts are fields so a test can run one without a
// network.
type arpSweep struct {
	send func(ip net.IP) error
	// read returns the devices known to be there right now, and whether any
	// address is still being asked for.
	read func(ctx context.Context) (present []types.Device, waiting bool)

	batch  int           // addresses to send to before pausing
	pause  time.Duration // how long that pause is
	rounds int           // how many times to go over the network
	settle time.Duration // the longest wait for the last answers
	poll   time.Duration // how often to look during that wait
}

// canSweepARP reports whether this machine should find the devices on a local
// network by an ARP sweep of its own. Root has a better way: nmap then speaks
// ARP itself. On Windows nmap does so through Npcap.
func canSweepARP() bool {
	return (runtime.GOOS == "linux" || runtime.GOOS == "darwin") && os.Geteuid() != 0
}

// sweepARP finds the devices on prefix, a network this machine is on. ok is
// false when it could not be done, and the caller should let nmap sweep.
func sweepARP(ctx context.Context, prefix *net.IPNet) (devices []types.Device, ok bool) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, false
	}
	defer conn.Close()

	sweep := arpSweep{
		send: func(ip net.IP) error {
			_, err := conn.WriteToUDP([]byte{0}, &net.UDPAddr{IP: ip, Port: arpSweepPort})
			return err
		},
		read: readARPSweep,
		poll: 250 * time.Millisecond,
	}
	if runtime.GOOS == "linux" {
		// The table holds 1,024 addresses by default, and an address with no
		// device stays in it for 3 seconds. Linux repeats each question itself.
		// For a device it already knew, it waits 5 seconds before asking again.
		sweep.batch, sweep.pause = 256, time.Second
		sweep.rounds, sweep.settle = 1, 10*time.Second
	} else {
		// macOS repeats a question only when there is something new to deliver.
		sweep.batch, sweep.pause = 16, 15*time.Millisecond
		sweep.rounds, sweep.settle = 3, time.Second
		if ones, _ := prefix.Mask.Size(); ones < 20 {
			sweep.rounds = 1 // a /16 takes over a minute as it is
		}
	}
	return sweep.run(ctx, prefix)
}

func (a arpSweep) run(ctx context.Context, prefix *net.IPNet) ([]types.Device, bool) {
	first, last, ok := hostRange(prefix)
	if !ok {
		return nil, false
	}

	found := map[string]types.Device{}
	look := func() (waiting bool) {
		present, waiting := a.read(ctx)
		for _, d := range present {
			if ip := net.ParseIP(d.IP); ip != nil && prefix.Contains(ip) {
				found[d.IP] = d
			}
		}
		return waiting
	}

	for round := range a.rounds {
		sent, inBatch := 0, 0
		for n := first; ; n++ {
			// An address that was just asked for and did not answer refuses
			// the next packet for a while, which is no reason to stop.
			if a.send(ipFromUint(n)) == nil {
				sent++
			}
			if inBatch++; inBatch == a.batch && n != last {
				inBatch = 0
				if !sleep(ctx, a.pause) {
					return nil, false
				}
				// On a large network the first answers would be forgotten by
				// the end, so they are collected on the way.
				if (n-first+1)%256 == 0 {
					look()
				}
			}
			if n == last {
				break
			}
		}
		// Nearly everything refused means this program may not reach the
		// network, not that the network is empty.
		if round == 0 && sent*10 < int(last-first+1) {
			return nil, false
		}
		for waited := time.Duration(0); waited < a.settle; waited += a.poll {
			if !sleep(ctx, a.poll) {
				return nil, false
			}
			if !look() {
				break
			}
		}
	}

	devices := make([]types.Device, 0, len(found))
	for _, d := range found {
		devices = append(devices, d)
	}
	return devices, len(devices) > 0
}

// hostRange returns the first and last address of prefix a device can have.
func hostRange(prefix *net.IPNet) (first, last uint32, ok bool) {
	base := prefix.IP.To4()
	ones, bits := prefix.Mask.Size()
	if base == nil || bits != 32 || ones < maxSweepBits {
		return 0, 0, false
	}
	first = binary.BigEndian.Uint32(base)
	last = first + (1<<(32-ones) - 1)
	if ones < 31 { // smaller networks have no network and broadcast address
		first, last = first+1, last-1
	}
	return first, last, true
}

func ipFromUint(n uint32) net.IP {
	ip := make(net.IP, 4)
	binary.BigEndian.PutUint32(ip, n)
	return ip
}

// sleep waits for d and reports whether ctx is still good.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// readARPSweep reads the table for a sweep in progress.
func readARPSweep(ctx context.Context) ([]types.Device, bool) {
	if runtime.GOOS != "linux" {
		// The table does not say which questions are still open, so the whole
		// wait is used.
		return readARPTable(ctx), true
	}
	out, err := runNeighCommand(ctx, "ip", "-4", "neigh", "show")
	if err != nil {
		return nil, true
	}
	return parseSweepNeigh4(string(out))
}

// parseSweepNeigh4 reads Linux's table for a sweep. Sending to a device that
// was turned off days ago moves its old entry to DELAY and then PROBE, which
// otherwise count as present, so only REACHABLE is an answer here.
func parseSweepNeigh4(output string) (present []types.Device, waiting bool) {
	for _, line := range strings.Split(output, "\n") {
		switch _, _, state, _ := parseIPNeighLine(line); state {
		case "DELAY", "PROBE", "INCOMPLETE":
			waiting = true
		}
	}
	reachable := func(state string) bool { return state == "REACHABLE" }
	return parseIPNeigh4States(output, reachable), waiting
}

// scanLocalUnprivileged sweeps prefix with ARP and has nmap look only at the
// addresses found, for their names and response times. ok is false when the
// sweep could not be done.
func (s *Scanner) scanLocalUnprivileged(ctx context.Context, cidr string, prefix *net.IPNet) (devices []types.Device, name string, ok bool, err error) {
	sweep := s.sweepARP
	if sweep == nil {
		if !canSweepARP() || !onLocalBroadcastNet(cidr, systemIfaceNets()) {
			return nil, "", false, nil
		}
		sweep = sweepARP
	}
	found, ok := sweep(ctx, prefix)
	if ctx.Err() != nil {
		return nil, "", true, ctx.Err()
	}
	if !ok {
		return nil, "", false, nil
	}

	// This machine is not in its own table.
	targets := make([]string, 0, len(found)+1)
	seen := map[string]bool{}
	for _, d := range found {
		seen[d.IP] = true
		targets = append(targets, d.IP)
	}
	for _, in := range systemIfaceNets() {
		if ip := in.ip.String(); prefix.Contains(in.ip) && !seen[ip] {
			seen[ip] = true
			targets = append(targets, ip)
		}
	}

	answered, name, err := s.scanWithNmap(ctx, cidr, targets)
	if err != nil {
		return nil, "", true, err
	}
	return combineSweep(found, answered), name, true, nil
}

// combineSweep adds what the ARP table knew to the devices nmap got an answer
// from, and the devices that answered ARP but not nmap.
func combineSweep(found, answered []types.Device) []types.Device {
	macs := make(map[string]string, len(found))
	for _, d := range found {
		macs[d.IP] = d.MAC
	}
	devices := make([]types.Device, 0, len(found)+1)
	seen := make(map[string]bool, len(answered))
	for _, d := range answered {
		seen[d.IP] = true
		if d.MAC == "" {
			d.MAC = macs[d.IP]
		}
		devices = append(devices, d)
	}

	quiet := len(devices)
	for _, d := range found {
		if !seen[d.IP] {
			devices = append(devices, types.Device{IP: d.IP, MAC: d.MAC})
		}
	}
	// Each name can take 2 seconds to not be found, so they are asked for
	// together.
	var wg sync.WaitGroup
	for i := quiet; i < len(devices); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			devices[i].Hostname = reverseDNS(devices[i].IP)
		}()
	}
	wg.Wait()

	for i := range devices {
		d := &devices[i]
		if d.Vendor == "" && d.MAC != "" {
			d.Vendor = GetMACVendor(d.MAC)
		}
		d.Type = Classify(d.Vendor, d.Hostname, nil)
	}
	return devices
}
