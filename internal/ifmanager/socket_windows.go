//go:build windows
// +build windows

package ifmanager

import (
	"fmt"
)

// BindSocketToInterface binds a socket to a specific network interface (Windows)
func BindSocketToInterface(fd uintptr, interfaceName string) error {
	// Windows socket binding is more complex and requires different approach
	// For now, return a warning
	return fmt.Errorf("socket binding to interface not yet implemented for Windows")
}
