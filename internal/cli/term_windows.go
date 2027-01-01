//go:build windows

package cli

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

const enableVirtualTerminalProcessing = 0x0004

// terminalSize returns the size of the console stdout is, or false when it is
// not one. It also turns on the console's support for escape sequences, which
// older Windows consoles leave off; without it there is nothing to draw with.
func terminalSize() (width, height int, ok bool) {
	h := syscall.Handle(os.Stdout.Fd())
	var mode uint32
	if err := syscall.GetConsoleMode(h, &mode); err != nil {
		return 0, 0, false
	}
	if mode&enableVirtualTerminalProcessing == 0 {
		if r, _, _ := procSetConsoleMode.Call(uintptr(h), uintptr(mode|enableVirtualTerminalProcessing)); r == 0 {
			return 0, 0, false
		}
	}
	// CONSOLE_SCREEN_BUFFER_INFO
	var info struct {
		sizeX, sizeY, cursorX, cursorY int16
		attributes                     uint16
		left, top, right, bottom       int16
		maxX, maxY                     int16
	}
	if r, _, _ := procGetConsoleScreenBufferInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&info))); r == 0 {
		return 80, 24, true
	}
	return int(info.right-info.left) + 1, int(info.bottom-info.top) + 1, true
}
