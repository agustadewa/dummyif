//go:build darwin
// +build darwin

package ifmanager

import (
	"fmt"
	"net"
	"syscall"
)

// BindSocketToInterface binds a socket to a specific network interface (macOS)
func BindSocketToInterface(fd uintptr, interfaceName string) error {
	iface, err := net.InterfaceByName(interfaceName)
	if err != nil {
		return fmt.Errorf("failed to get %s interface: %w", interfaceName, err)
	}
	// IP_BOUND_IF (25) binds socket to specific interface on macOS
	return syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, 25, iface.Index)
}
