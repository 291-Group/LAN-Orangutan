package scanner

import (
	"context"
	"net"
	"runtime"

	"github.com/291-Group/LAN-Orangutan/internal/network"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// maxSweepBits is the largest IPv4 network that is swept address by address: a
// /16, 65,536 addresses. Every size up from there doubles the work, and a /8 is
// 16.7 million, which no sweep finishes within the scan timeout (#69).
const maxSweepBits = 16

// maxLargeTargets caps how many single addresses one scan of a large network
// checks, so a crowded neighbour table cannot bring the timeout back.
const maxLargeTargets = 4096

func isLargeNetwork(n *net.IPNet) bool {
	ones, bits := n.Mask.Size()
	return bits == 32 && ones < maxSweepBits
}

// TooLargeToSweep reports whether a scan of cidr checks only its likely
// addresses, so the CLI can say so.
func TooLargeToSweep(cidr string) bool {
	_, n, err := net.ParseCIDR(cidr)
	return err == nil && isLargeNetwork(n) && !network.IsTailscaleNetwork(cidr)
}

// SetKnownAddresses tells the scanner where to find the devices already in the
// inventory. On a network too large to sweep they are checked again on every
// scan, so a device stays current after the system has forgotten it.
func (s *Scanner) SetKnownAddresses(f func() []string) {
	s.mu.Lock()
	s.knownAddresses = f
	s.mu.Unlock()
}

// largeNetworkTargets lists what to probe on a network too large to sweep.
func (s *Scanner) largeNetworkTargets(ctx context.Context, prefix *net.IPNet) []string {
	s.mu.RLock()
	known := s.knownAddresses
	s.mu.RUnlock()

	var addresses []string
	for _, d := range readARPCandidates(ctx) {
		addresses = append(addresses, d.IP)
	}
	if known != nil {
		addresses = append(addresses, known()...)
	}
	return selectLargeTargets(prefix, addresses, systemIfaceNets())
}

// selectLargeTargets returns the /24 around each address this machine has on
// prefix, which is where a new device is most likely to turn up, then every
// other address in prefix, each once.
func selectLargeTargets(prefix *net.IPNet, addresses []string, ifaces []ifaceNet) []string {
	var targets []string
	var nearby []*net.IPNet
	for _, in := range ifaces {
		if !in.broadcast || !prefix.Contains(in.ip) || ipInAny(in.ip, nearby) {
			continue
		}
		mask := net.CIDRMask(24, 32)
		n := &net.IPNet{IP: in.ip.Mask(mask), Mask: mask}
		nearby = append(nearby, n)
		targets = append(targets, n.String())
	}

	seen := map[string]bool{}
	for _, a := range addresses {
		if len(seen) == maxLargeTargets {
			break
		}
		ip := net.ParseIP(a)
		if ip == nil || !prefix.Contains(ip) || ipInAny(ip, nearby) || seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		targets = append(targets, ip.String())
	}
	return targets
}

// readARPCandidates is readARPTable for addresses that are about to be probed.
// It keeps Linux's STALE entries and the ones macOS has not heard from lately,
// which are no evidence that a device is there (see neighStatePresent) but are
// a good reason to ask.
func readARPCandidates(ctx context.Context) []types.Device {
	switch runtime.GOOS {
	case "darwin":
		if out, err := runNeighCommand(ctx, "arp", "-an"); err == nil {
			return parseARPBSD(string(out))
		}
	case "linux":
		if out, err := runNeighCommand(ctx, "ip", "-4", "neigh", "show"); err == nil {
			if devices := parseIPNeigh4States(string(out), neighStateWorthProbing); len(devices) > 0 {
				return devices
			}
		}
	}
	return readARPTable(ctx)
}

// neighStateWorthProbing reports whether a Linux neighbour state names an
// address that has answered at some point. FAILED and INCOMPLETE never did.
func neighStateWorthProbing(state string) bool {
	return neighStatePresent(state) || state == "STALE" || state == "PERMANENT"
}
