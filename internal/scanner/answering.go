package scanner

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
)

// answeringPorts are tried because many computers, Windows ones above all,
// ignore a ping. A refused connection is as good as an accepted one: something
// was there to refuse it.
var answeringPorts = []int{22, 80, 135, 443, 445, 3389, 5900}

// Answering reports whether the device at ip answers right now. It asks in
// several ways at once and believes the first yes; a no takes until ctx ends
// at the latest. The system's table of neighbours is deliberately not asked:
// it goes on listing a computer for a while after it was turned off.
func Answering(ctx context.Context, ip string) bool {
	addr := net.ParseIP(ip)
	if addr == nil {
		return false
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	checks := []func() bool{
		func() bool { return answersPing(ctx, addr) },
		func() bool { return answersNmap(ctx, addr) },
	}
	for _, port := range answeringPorts {
		checks = append(checks, func() bool { return answersTCP(ctx, addr, port) })
	}
	answers := make(chan bool, len(checks))
	for _, check := range checks {
		go func() { answers <- check() }()
	}
	for range checks {
		select {
		case yes := <-answers:
			if yes {
				return true
			}
		case <-ctx.Done():
			return false
		}
	}
	return false
}

func answersTCP(ctx context.Context, ip net.IP, port int) bool {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err == nil {
		conn.Close()
		return true
	}
	return refused(err)
}

// refused reports whether err is a connection the other side turned down, as
// opposed to one that nobody answered.
func refused(err error) bool {
	const wsaeconnrefused = syscall.Errno(10061) // what Windows calls it
	return errors.Is(err, syscall.ECONNREFUSED) ||
		runtime.GOOS == "windows" && errors.Is(err, wsaeconnrefused)
}

func answersPing(ctx context.Context, ip net.IP) bool {
	name, args := onePing(runtime.GOOS, ip)
	if name == "" {
		return false
	}
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return err == nil && pingAnswered(runtime.GOOS, out)
}

// onePing is the system command that pings ip once and waits a second for the
// answer.
func onePing(goos string, ip net.IP) (string, []string) {
	switch v4 := ip.To4() != nil; {
	case goos == "windows" && v4:
		return "ping", []string{"-n", "1", "-w", "1000", ip.String()}
	case goos == "windows":
		return "", nil // an IPv6 answer cannot be told from an error there
	case goos == "darwin" && v4:
		return "ping", []string{"-c", "1", "-W", "1000", ip.String()}
	case goos == "darwin":
		return "ping6", []string{"-c", "1", ip.String()}
	}
	return "ping", []string{"-c", "1", "-W", "1", ip.String()}
}

// pingAnswered reads the output of a ping that ended well. On Windows that
// includes "Destination host unreachable"; only a real answer has a TTL, which
// is written the same in every language.
func pingAnswered(goos string, out []byte) bool {
	return goos != "windows" || bytes.Contains(out, []byte("TTL="))
}

// answersNmap asks nmap, which as root uses ARP on the local network. No
// firewall blocks that.
func answersNmap(ctx context.Context, ip net.IP) bool {
	bin, err := NmapPath()
	if err != nil {
		return false
	}
	args := []string{"-sn", "-n", "-T4", "-oX", "-"}
	if ip.To4() == nil {
		args = append(args, "-6")
	}
	out, err := exec.CommandContext(ctx, bin, append(args, ip.String())...).Output()
	if err != nil {
		return false
	}
	var run nmapRun
	if xml.Unmarshal(out, &run) != nil {
		return false
	}
	for _, host := range run.Hosts {
		if host.Status.State == "up" {
			return true
		}
	}
	return false
}
