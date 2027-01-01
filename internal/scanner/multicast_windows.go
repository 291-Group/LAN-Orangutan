//go:build windows

package scanner

import (
	"net"
	"syscall"
)

// setMulticastInterface sends conn's multicast out of the interface that has
// the address from.
func setMulticastInterface(conn *net.UDPConn, from net.IP) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var addr [4]byte
	copy(addr[:], from.To4())
	var setErr error
	if err := raw.Control(func(fd uintptr) {
		setErr = syscall.SetsockoptInet4Addr(syscall.Handle(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, addr)
	}); err != nil {
		return err
	}
	return setErr
}
