package ifmanager

import (
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"strings"
)

// Platform represents the operating system platform
type Platform string

const (
	PlatformMacOS   Platform = "darwin"
	PlatformLinux   Platform = "linux"
	PlatformWindows Platform = "windows"
)

// GetPlatform returns the current operating system platform
func GetPlatform() Platform {
	return Platform(runtime.GOOS)
}

// ConfigureInterface configures a network interface with IP address based on the platform
func ConfigureInterface(ifname, ip, netmask string) error {
	platform := GetPlatform()

	switch platform {
	case PlatformMacOS:
		return configureMacOS(ifname, ip, netmask)
	case PlatformLinux:
		return configureLinux(ifname, ip, netmask)
	case PlatformWindows:
		return configureWindows(ifname, ip, netmask)
	default:
		return fmt.Errorf("unsupported platform: %s", platform)
	}
}

// AddRoute adds a default route for the interface based on the platform
func AddRoute(ifname string) error {
	platform := GetPlatform()

	switch platform {
	case PlatformMacOS:
		return addRouteMacOS(ifname)
	case PlatformLinux:
		return addRouteLinux(ifname)
	case PlatformWindows:
		return addRouteWindows(ifname)
	default:
		return fmt.Errorf("unsupported platform: %s", platform)
	}
}

// DeleteRoute deletes the default route for the interface based on the platform
func DeleteRoute(ifname string) error {
	platform := GetPlatform()

	switch platform {
	case PlatformMacOS:
		return deleteRouteMacOS(ifname)
	case PlatformLinux:
		return deleteRouteLinux(ifname)
	case PlatformWindows:
		return deleteRouteWindows(ifname)
	default:
		return fmt.Errorf("unsupported platform: %s", platform)
	}
}

// macOS-specific implementations
func configureMacOS(ifname, ip, netmask string) error {
	cmdStr := fmt.Sprintf("ifconfig %s %s %s netmask %s up", ifname, ip, ip, netmask)
	cmd := exec.Command("sh", "-c", cmdStr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to configure interface: %w, output: %s", err, string(output))
	}
	log.Printf("Interface %s configured with IP %s", ifname, ip)
	return nil
}

func addRouteMacOS(ifname string) error {
	routeCmd := fmt.Sprintf("route add default -interface %s -ifscope %s", ifname, ifname)
	cmd := exec.Command("sh", "-c", routeCmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add route: %w, output: %s", err, string(output))
	}
	log.Printf("Added interface-scoped default route for %s", ifname)
	return nil
}

func deleteRouteMacOS(ifname string) error {
	routeCmd := fmt.Sprintf("route delete default -ifscope %s", ifname)
	cmd := exec.Command("sh", "-c", routeCmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("Warning: failed to delete route for %s: %v, output: %s", ifname, err, string(output))
	}
	return nil
}

// Linux-specific implementations
func configureLinux(ifname, ip, netmask string) error {
	// Calculate CIDR from netmask
	cidr := netmaskToCIDR(netmask)

	// ip addr add <ip>/<cidr> dev <ifname>
	cmdStr := fmt.Sprintf("ip addr add %s/%d dev %s", ip, cidr, ifname)
	cmd := exec.Command("sh", "-c", cmdStr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add IP address: %w, output: %s", err, string(output))
	}

	// ip link set <ifname> up
	cmdStr = fmt.Sprintf("ip link set %s up", ifname)
	cmd = exec.Command("sh", "-c", cmdStr)
	output, err = cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to bring interface up: %w, output: %s", err, string(output))
	}

	log.Printf("Interface %s configured with IP %s/%d", ifname, ip, cidr)
	return nil
}

func addRouteLinux(ifname string) error {
	// ip route add default dev <ifname> table <table_id>
	// For simplicity, we'll use a simple default route
	// In production, you might want to use policy routing
	cmdStr := fmt.Sprintf("ip route add default dev %s metric 100", ifname)
	cmd := exec.Command("sh", "-c", cmdStr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Route might already exist, log but don't fail
		log.Printf("Warning: failed to add route for %s: %v, output: %s", ifname, err, string(output))
	} else {
		log.Printf("Added default route for %s", ifname)
	}
	return nil
}

func deleteRouteLinux(ifname string) error {
	cmdStr := fmt.Sprintf("ip route del default dev %s", ifname)
	cmd := exec.Command("sh", "-c", cmdStr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("Warning: failed to delete route for %s: %v, output: %s", ifname, err, string(output))
	}
	return nil
}

// Windows-specific implementations
func configureWindows(ifname, ip, netmask string) error {
	// netsh interface ip set address name="<ifname>" static <ip> <netmask>
	cmdStr := fmt.Sprintf(`netsh interface ip set address name="%s" static %s %s`, ifname, ip, netmask)
	cmd := exec.Command("cmd", "/C", cmdStr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to configure interface: %w, output: %s", err, string(output))
	}
	log.Printf("Interface %s configured with IP %s", ifname, ip)
	return nil
}

func addRouteWindows(ifname string) error {
	// route add 0.0.0.0 mask 0.0.0.0 <gateway> if <interface_index>
	// This is simplified - in production you'd need to get the interface index
	log.Printf("Warning: Windows route configuration not fully implemented for %s", ifname)
	return nil
}

func deleteRouteWindows(ifname string) error {
	log.Printf("Warning: Windows route deletion not fully implemented for %s", ifname)
	return nil
}

// Helper function to convert netmask to CIDR notation
func netmaskToCIDR(netmask string) int {
	parts := strings.Split(netmask, ".")
	if len(parts) != 4 {
		return 24 // Default to /24
	}

	cidr := 0
	for _, part := range parts {
		var octet int
		fmt.Sscanf(part, "%d", &octet)
		for octet > 0 {
			if octet&1 == 1 {
				cidr++
			}
			octet >>= 1
		}
	}
	return cidr
}
