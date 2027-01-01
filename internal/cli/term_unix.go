//go:build !windows

package cli

import (
	"os"
	"syscall"
	"unsafe"
)

// terminalSize returns the size of the terminal stdout is, or false when it is
// not one.
func terminalSize() (width, height int, ok bool) {
	var size struct{ rows, cols, x, y uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdout.Fd(), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&size)))
	if errno != 0 {
		return 0, 0, false
	}
	// Some terminals, such as a serial console, do not know their size.
	if size.rows == 0 || size.cols == 0 {
		return 80, 24, true
	}
	return int(size.cols), int(size.rows), true
}
