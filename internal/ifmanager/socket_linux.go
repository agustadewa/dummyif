//go:build linux
// +build linux

package ifmanager

import (
	"fmt"
	"syscall"
)

// BindSocketToInterface binds a socket to a specific network interface (Linux)
func BindSocketToInterface(fd uintptr, interfaceName string) error {
	// SO_BINDTODEVICE binds socket to specific interface on Linux
	return syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, interfaceName)
}
