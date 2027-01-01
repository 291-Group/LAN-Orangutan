package scanner

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// Reverse mDNS: ask the network which name belongs to an address.
//
// DiscoverMDNS asks who offers a service, so a machine that offers none, such
// as a plain Debian install running Avahi, never answers it and stays unnamed.
// It does answer the reverse question for its own address, the one
// avahi-resolve-address asks (#70).

const (
	// mdnsReverseRounds is how often a question is asked. Multicast is not
	// acknowledged and Wi-Fi loses some of it, so silence gets a second try.
	mdnsReverseRounds = 2
	mdnsReverseWindow = time.Second // wait for answers after each round

	// mdnsReverseGap spaces the questions out, so a network full of unnamed
	// devices is not sent one burst.
	mdnsReverseGap = 2 * time.Millisecond

	// maxMDNSReverse caps the questions asked on one network per scan.
	maxMDNSReverse = 1024
)

// localNet is one IPv4 network this machine is directly on.
type localNet struct {
	ip  net.IP // this machine's address on it
	net *net.IPNet
}

// multicastNets lists the networks a multicast question can be asked on. mDNS
// does not cross routers, and tunnels have no broadcast domain to ask.
func multicastNets() []localNet {
	return localNets(net.FlagMulticast | net.FlagBroadcast)
}

// broadcastNets lists the networks a broadcast can be sent on.
func broadcastNets() []localNet {
	return localNets(net.FlagBroadcast)
}

// localNets lists the IPv4 networks on interfaces that are up and have every
// flag in need.
func localNets(need net.Flags) []localNet {
	need |= net.FlagUp
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []localNet
	for _, iface := range ifaces {
		if iface.Flags&need != need || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				out = append(out, localNet{ip: n.IP.To4(), net: n})
			}
		}
	}
	return out
}

// fillMDNSNames asks, over mDNS, for the name of every device a scan left
// without one. Like the reverse DNS lookup it is name resolution, so it always
// runs, and it returns at once when there is nothing to ask.
func fillMDNSNames(ctx context.Context, devices []types.Device) {
	groups := groupUnnamed(devices, multicastNets())

	var mu sync.Mutex
	names := map[string]string{}
	var wg sync.WaitGroup
	for _, g := range groups {
		wg.Add(1)
		go func() {
			defer wg.Done()
			found := queryMDNSReverse(ctx, g.from, g.ips)
			mu.Lock()
			defer mu.Unlock()
			for ip, name := range found {
				names[ip] = name
			}
		}()
	}
	wg.Wait()

	applyNames(devices, names)
}

type unnamedGroup struct {
	from net.IP // the local address to ask from
	ips  []string
}

// groupUnnamed sorts the devices with no name by the network they are on, so
// each is asked for on the right interface. A device on no local network is
// left out.
func groupUnnamed(devices []types.Device, nets []localNet) []*unnamedGroup {
	var groups []*unnamedGroup
	byFrom := map[string]*unnamedGroup{}
	for _, d := range devices {
		ip := net.ParseIP(d.IP).To4()
		if d.Hostname != "" || ip == nil {
			continue
		}
		for _, n := range nets {
			if !n.net.Contains(ip) {
				continue
			}
			g := byFrom[n.ip.String()]
			if g == nil {
				g = &unnamedGroup{from: n.ip}
				byFrom[n.ip.String()] = g
				groups = append(groups, g)
			}
			if len(g.ips) < maxMDNSReverse {
				g.ips = append(g.ips, ip.String())
			}
			break
		}
	}
	return groups
}

// applyNames gives each unnamed device the name found for its address, which
// may also say more about its type than the vendor alone.
func applyNames(devices []types.Device, names map[string]string) {
	for i := range devices {
		d := &devices[i]
		name := names[d.IP]
		if d.Hostname != "" || name == "" {
			continue
		}
		d.Hostname = name
		if t := Classify(d.Vendor, d.Hostname, nil); t != "" {
			d.Type = t
		}
	}
}

// queryMDNSReverse asks for the names of ips on the network that from is on.
// Best effort: it returns whatever was answered in time.
func queryMDNSReverse(ctx context.Context, from net.IP, ips []string) map[string]string {
	names := map[string]string{}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: from, Port: 0})
	if err != nil {
		return names
	}
	defer conn.Close()

	// Without this the question goes out of the default interface, whichever
	// network it is about. On failure that is still worth trying.
	_ = setMulticastInterface(conn, from)

	dst := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	return collectReverse(ctx, conn, dst, ips, mdnsReverseWindow)
}

// collectReverse sends the questions to dst and gathers the answers, asking
// again for the addresses still silent after a round and stopping as soon as
// every one has a name.
func collectReverse(ctx context.Context, conn *net.UDPConn, dst *net.UDPAddr, ips []string, window time.Duration) map[string]string {
	names := map[string]string{}
	buf := make([]byte, 9000)
	for round := 0; round < mdnsReverseRounds; round++ {
		for _, ip := range ips {
			if ctx.Err() != nil {
				return names
			}
			if names[ip] != "" {
				continue
			}
			_, _ = conn.WriteToUDP(buildMDNSQuery(reverseName(ip), typePTR), dst)
			time.Sleep(mdnsReverseGap)
		}

		_ = conn.SetReadDeadline(time.Now().Add(window))
		for len(names) < len(ips) && ctx.Err() == nil {
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				break // deadline reached
			}
			ip := src.IP.String()
			if name := reverseAnswer(buf[:n], ip); name != "" {
				names[ip] = name
			}
		}
		if len(names) >= len(ips) {
			break
		}
	}
	return names
}

// reverseName is the name an IPv4 address is looked up under.
func reverseName(ip string) string {
	p := strings.Split(ip, ".")
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
	return strings.Join(p, ".") + ".in-addr.arpa"
}

// reverseAnswer returns the name msg gives for ip, the address it came from. A
// device is only believed about itself, so one cannot name another.
func reverseAnswer(msg []byte, ip string) string {
	if len(msg) < 12 || msg[2]&0x80 == 0 { // not a response
		return ""
	}
	var ptrs []ptrEntry
	parseMDNSInto(msg, map[string]string{}, map[string]string{}, &ptrs)
	want := reverseName(ip)
	for _, p := range ptrs {
		if strings.EqualFold(p.service, want) {
			if name := cleanReverseName(p.instance); name != "" {
				return name
			}
		}
	}
	return ""
}

// cleanReverseName drops the .local ending and refuses anything that is not a
// usable name.
func cleanReverseName(host string) string {
	name := cleanMDNSName(host)
	if name == "" || len(name) > 253 || strings.EqualFold(name, "localhost") {
		return ""
	}
	for _, r := range name {
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return ""
		}
	}
	return name
}
