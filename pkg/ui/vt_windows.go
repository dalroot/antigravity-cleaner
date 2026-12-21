//go:build windows

package ui

import (
	"os"
	"syscall"
	"unsafe"
)

const enableVirtualTerminalProcessing = 0x0004

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode = kernel32.NewProc("SetConsoleMode")
)

// EnableVirtualTerminal enables ANSI/VT escape sequence processing on Windows consoles.
// Returns true if stdout supports VT processing.
func EnableVirtualTerminal() bool {
	okOut := enableVTOnHandle(os.Stdout.Fd())
	_ = enableVTOnHandle(os.Stderr.Fd())
	return okOut
}

func enableVTOnHandle(fd uintptr) bool {
	var mode uint32
	r1, _, _ := procGetConsoleMode.Call(fd, uintptr(unsafe.Pointer(&mode)))
	if r1 == 0 {
		return false
	}
	if mode&enableVirtualTerminalProcessing != 0 {
		return true
	}
	r2, _, _ := procSetConsoleMode.Call(fd, uintptr(mode|enableVirtualTerminalProcessing))
	return r2 != 0
}
