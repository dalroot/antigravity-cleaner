//go:build !windows

package ui

// EnableVirtualTerminal is a no-op on non-Windows platforms where ANSI/VT is natively supported.
func EnableVirtualTerminal() bool {
	return true
}
