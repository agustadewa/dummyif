package ifmanager

import (
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"
)

// InterfaceState represents the state of an interface
type InterfaceState string

const (
	StateClosed InterfaceState = "closed"
	StateOpen   InterfaceState = "open"
)

// LogEntry represents a packet log entry
type LogEntry struct {
	Timestamp   time.Time `json:"timestamp"`
	Type        string    `json:"type"`
	Source      string    `json:"source"`
	Destination string    `json:"destination"`
	Protocol    string    `json:"protocol"`
	Message     string    `json:"message"`
}

// InterfaceConfig holds the configuration for an interface
type InterfaceConfig struct {
	IP             string
	Netmask        string
	RouteInterface string // Network interface to route traffic through (e.g., "en0", "en1")
}

// Interface represents a single network interface
type Interface struct {
	mu        sync.RWMutex
	state     InterfaceState
	name      string // User-defined name
	config    InterfaceConfig
	logs      []LogEntry
	forwarder *IPForwarder
}

// InterfaceManager manages multiple utun interfaces
type InterfaceManager struct {
	mu         sync.RWMutex
	interfaces map[string]*Interface
}

// NewInterfaceManager creates a new interface manager
func NewInterfaceManager() *InterfaceManager {
	return &InterfaceManager{
		interfaces: make(map[string]*Interface),
	}
}

// CheckPrivileges checks if the program has root privileges
func CheckPrivileges() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("this program must be run as root (use sudo)")
	}
	return nil
}

// GetAvailableNetworkInterfaces returns a list of all available network interfaces on the system
func (im *InterfaceManager) GetAvailableNetworkInterfaces() []map[string]interface{} {
	interfaces, err := net.Interfaces()
	if err != nil {
		log.Printf("Failed to get network interfaces: %v", err)
		return []map[string]interface{}{}
	}

	result := make([]map[string]interface{}, 0)
	for _, iface := range interfaces {
		// Skip loopback and down interfaces
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}

		// Get IP addresses
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		// Only include interfaces with IP addresses
		if len(addrs) == 0 {
			continue
		}

		// Get first IP address for display
		ipAddr := ""
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
				ipAddr = ipNet.IP.String()
				break
			}
		}

		result = append(result, map[string]interface{}{
			"name":  iface.Name,
			"ip":    ipAddr,
			"flags": iface.Flags.String(),
		})
	}

	return result
}

// Install creates and configures a new interface
// The interface is created in the system but packet forwarding is not started
func (im *InterfaceManager) Install(name, ipAddress, netmask, routeInterface string) error {
	im.mu.Lock()
	defer im.mu.Unlock()

	if _, exists := im.interfaces[name]; exists {
		return fmt.Errorf("interface '%s' already exists", name)
	}

	// Use default netmask if not provided
	if netmask == "" {
		netmask = "255.255.255.0"
	}

	// Use default route interface if not provided
	if routeInterface == "" {
		// Auto-detect the first active non-loopback interface with an IP
		interfaces, err := net.Interfaces()
		if err != nil {
			return fmt.Errorf("failed to get network interfaces: %w", err)
		}

		for _, iface := range interfaces {
			// Skip loopback and down interfaces
			if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
				continue
			}

			// Check if it has an IP address
			addrs, err := iface.Addrs()
			if err != nil || len(addrs) == 0 {
				continue
			}

			// Use the first valid interface
			routeInterface = iface.Name
			break
		}

		if routeInterface == "" {
			return fmt.Errorf("no suitable network interface found for routing")
		}
	}

	// Validate route interface exists
	if _, err := net.InterfaceByName(routeInterface); err != nil {
		return fmt.Errorf("route interface '%s' not found: %w", routeInterface, err)
	}

	// Create interface object
	intf := &Interface{
		state: StateClosed,
		name:  name,
		config: InterfaceConfig{
			IP:             ipAddress,
			Netmask:        netmask,
			RouteInterface: routeInterface,
		},
		logs: make([]LogEntry, 0),
	}

	// Create the IP forwarder (which creates the TUN interface)
	// but don't start packet forwarding yet
	intf.forwarder = NewIPForwarder(intf, routeInterface)
	if err := intf.forwarder.CreateInterface(); err != nil {
		return fmt.Errorf("failed to create interface: %w", err)
	}

	im.interfaces[name] = intf
	actualName := intf.forwarder.GetInterfaceName()
	log.Printf("Interface '%s' (%s) installed with IP %s/%s via %s (not delivering packets yet)",
		name, actualName, ipAddress, netmask, routeInterface)
	return nil
}

// Uninstall removes an interface completely from the system
func (im *InterfaceManager) Uninstall(name string) error {
	im.mu.Lock()
	intf, exists := im.interfaces[name]
	im.mu.Unlock()

	if !exists {
		return fmt.Errorf("interface '%s' not found", name)
	}

	// Stop forwarding if running
	if intf.state == StateOpen {
		if err := im.Close(name); err != nil {
			return err
		}
	}

	intf.mu.Lock()
	defer intf.mu.Unlock()

	// Destroy the TUN interface
	actualName := ""
	if intf.forwarder != nil {
		actualName = intf.forwarder.GetInterfaceName()
		intf.forwarder.DestroyInterface()
		intf.forwarder = nil
	}

	im.mu.Lock()
	delete(im.interfaces, name)
	im.mu.Unlock()

	log.Printf("Interface '%s' (%s) uninstalled and removed from system", name, actualName)
	return nil
}

// Open enables the interface and starts packet forwarding
// The interface must already be installed
func (im *InterfaceManager) Open(name string) error {
	im.mu.RLock()
	intf, exists := im.interfaces[name]
	im.mu.RUnlock()

	if !exists {
		return fmt.Errorf("interface '%s' not found", name)
	}

	intf.mu.Lock()
	defer intf.mu.Unlock()

	if intf.state == StateOpen {
		return fmt.Errorf("interface already delivering packets")
	}

	if intf.forwarder == nil {
		return fmt.Errorf("interface not installed")
	}

	// Start packet forwarding (interface already exists)
	if err := intf.forwarder.StartForwarding(); err != nil {
		return fmt.Errorf("failed to start packet forwarding: %w", err)
	}

	intf.state = StateOpen
	actualName := intf.forwarder.GetInterfaceName()
	log.Printf("Interface '%s' (%s) started delivering packets", intf.name, actualName)
	return nil
}

// Close disables the interface and stops packet forwarding
// The interface remains in the system but stops delivering packets
func (im *InterfaceManager) Close(name string) error {
	im.mu.RLock()
	intf, exists := im.interfaces[name]
	im.mu.RUnlock()

	if !exists {
		return fmt.Errorf("interface '%s' not found", name)
	}

	intf.mu.Lock()
	defer intf.mu.Unlock()

	if intf.state == StateClosed {
		return fmt.Errorf("interface already stopped delivering packets")
	}

	// Stop packet forwarding but keep the TUN interface alive
	actualName := intf.forwarder.GetInterfaceName()
	if intf.forwarder != nil {
		intf.forwarder.StopForwarding()
	}

	intf.state = StateClosed
	log.Printf("Interface '%s' (%s) stopped delivering packets (interface still exists)", intf.name, actualName)
	return nil
}

// GetAllInterfaces returns information about all interfaces
func (im *InterfaceManager) GetAllInterfaces() []map[string]interface{} {
	im.mu.RLock()
	defer im.mu.RUnlock()

	result := make([]map[string]interface{}, 0, len(im.interfaces))
	for _, intf := range im.interfaces {
		intf.mu.RLock()

		ifaceName := ""
		if intf.forwarder != nil {
			ifaceName = intf.forwarder.GetInterfaceName()
		}

		info := map[string]interface{}{
			"name":            intf.name,
			"system_name":     ifaceName,
			"ip_address":      intf.config.IP,
			"netmask":         intf.config.Netmask,
			"route_interface": intf.config.RouteInterface,
			"state":           intf.state,
		}
		intf.mu.RUnlock()
		result = append(result, info)
	}

	return result
}

// AddLog adds a log entry to the interface
func (intf *Interface) AddLog(logType, source, dest, protocol string, length int) {
	intf.mu.Lock()
	defer intf.mu.Unlock()

	// Helper function to extract port from address
	extractPort := func(addr string) string {
		for i := len(addr) - 1; i >= 0; i-- {
			if addr[i] == ':' {
				return addr[i+1:]
			}
		}
		return ""
	}

	// Determine the category based on protocol
	// Protocol is now detected by inspecting actual data, not just port numbers
	category := protocol

	// Special cases for protocols that are still port-based
	if protocol == "ICMP" {
		category = "PING"
	} else if protocol == "UDP" {
		// For UDP, check if it's DNS (port 53)
		var port string
		if logType == "outbound" {
			port = extractPort(dest)
		} else {
			port = extractPort(source)
		}

		if port == "53" {
			category = "DNS"
		}
	}
	// For TCP-based protocols (HTTP, HTTPS, TELNET, SSH, FTP, SMTP),
	// the protocol is already detected by inspecting the data

	// Create a message from the length
	message := fmt.Sprintf("%d bytes", length)
	if length == 0 {
		message = "connection established"
	}

	entry := LogEntry{
		Timestamp:   time.Now(),
		Type:        logType,
		Source:      source,
		Destination: dest,
		Protocol:    category,
		Message:     message,
	}

	intf.logs = append(intf.logs, entry)

	// Keep only last 1000 entries
	if len(intf.logs) > 1000 {
		intf.logs = intf.logs[len(intf.logs)-1000:]
	}
}

// GetLogs returns packet logs for an interface
func (im *InterfaceManager) GetLogs(name string, limit int) ([]LogEntry, error) {
	im.mu.RLock()
	intf, exists := im.interfaces[name]
	im.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("interface '%s' not found", name)
	}

	intf.mu.RLock()
	defer intf.mu.RUnlock()

	logs := intf.logs
	if len(logs) > limit {
		logs = logs[len(logs)-limit:]
	}

	return logs, nil
}

// Cleanup stops all forwarding and destroys all interfaces
func (im *InterfaceManager) Cleanup() error {
	im.mu.Lock()
	defer im.mu.Unlock()

	for name, intf := range im.interfaces {
		// Stop forwarding if running
		if intf.state == StateOpen {
			im.mu.Unlock()
			im.Close(name)
			im.mu.Lock()
		}

		// Destroy the interface
		intf.mu.Lock()
		if intf.forwarder != nil {
			intf.forwarder.DestroyInterface()
			intf.forwarder = nil
		}
		intf.mu.Unlock()
	}

	im.interfaces = make(map[string]*Interface)

	log.Println("All interfaces cleaned up and destroyed")
	return nil
}
