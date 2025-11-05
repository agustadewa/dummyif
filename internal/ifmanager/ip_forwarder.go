package ifmanager

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/songgao/water"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

// IPForwarder implements IP-level packet forwarding using gVisor netstack
// It provides a complete TCP/IP stack for TUN interfaces
type IPForwarder struct {
	intf                *Interface
	tunDevice           *water.Interface
	running             bool
	mu                  sync.Mutex
	defaultNetInterface string // Default network interface for internet access

	// gVisor network stack
	stack  *stack.Stack
	linkEP *channel.Endpoint
	nicID  tcpip.NICID

	// Shutdown coordination
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewIPForwarder(intf *Interface, defaultNetInterface string) *IPForwarder {
	ctx, cancel := context.WithCancel(context.Background())
	return &IPForwarder{
		intf:                intf,
		nicID:               1,
		ctx:                 ctx,
		cancel:              cancel,
		defaultNetInterface: defaultNetInterface,
	}
}

// CreateInterface creates the TUN device and configures it
// but does not start packet forwarding
func (f *IPForwarder) CreateInterface() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.tunDevice != nil {
		return fmt.Errorf("interface already created")
	}

	// Create TUN device
	config := water.Config{
		DeviceType: water.TUN,
	}

	var err error
	f.tunDevice, err = water.New(config)
	if err != nil {
		return fmt.Errorf("failed to create TUN device: %w", err)
	}

	ifname := f.tunDevice.Name()
	log.Printf("Created TUN interface: %s", ifname)

	// Configure the interface
	if err := f.configureInterface(ifname); err != nil {
		f.tunDevice.Close()
		return fmt.Errorf("failed to configure interface: %w", err)
	}

	// Create gVisor network stack
	if err := f.createStack(); err != nil {
		f.tunDevice.Close()
		return fmt.Errorf("failed to create network stack: %w", err)
	}

	log.Printf("Interface %s created and configured (not forwarding packets yet)", ifname)
	return nil
}

// StartForwarding starts packet forwarding on an already-created interface
func (f *IPForwarder) StartForwarding() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.running {
		return fmt.Errorf("forwarder already running")
	}

	if f.tunDevice == nil {
		return fmt.Errorf("interface not created")
	}

	f.running = true

	// Start packet forwarding loops
	f.wg.Add(2)
	go f.tunToStack()
	go f.stackToTun()

	ifname := f.tunDevice.Name()
	log.Printf("Started packet forwarding for %s", ifname)
	return nil
}

func (f *IPForwarder) configureInterface(ifname string) error {
	ip := f.intf.config.IP
	netmask := f.intf.config.Netmask

	// Configure interface using platform-specific method
	if err := ConfigureInterface(ifname, ip, netmask); err != nil {
		return fmt.Errorf("failed to configure interface: %w", err)
	}

	// Add default route using platform-specific method
	if err := AddRoute(ifname); err != nil {
		log.Printf("Warning: failed to add route: %v", err)
	}

	return nil
}

func (f *IPForwarder) createStack() error {
	// Create gVisor network stack
	f.stack = stack.New(stack.Options{
		NetworkProtocols: []stack.NetworkProtocolFactory{
			ipv4.NewProtocol,
		},
		TransportProtocols: []stack.TransportProtocolFactory{
			tcp.NewProtocol,
			udp.NewProtocol,
			icmp.NewProtocol4,
		},
	})

	// Create link endpoint (channel between TUN and stack)
	f.linkEP = channel.New(512, 1500, "")

	// Create NIC in the stack
	if err := f.stack.CreateNIC(f.nicID, f.linkEP); err != nil {
		return fmt.Errorf("failed to create NIC: %v", err)
	}

	// Enable promiscuous mode to accept all packets
	if err := f.stack.SetPromiscuousMode(f.nicID, true); err != nil {
		return fmt.Errorf("failed to set promiscuous mode: %v", err)
	}

	// Enable spoofing to allow sending from any address
	if err := f.stack.SetSpoofing(f.nicID, true); err != nil {
		return fmt.Errorf("failed to set spoofing: %v", err)
	}

	// Parse IP address
	ipAddr := net.ParseIP(f.intf.config.IP).To4()
	if ipAddr == nil {
		return fmt.Errorf("invalid IP address: %s", f.intf.config.IP)
	}

	// Add IP address to NIC
	addr := tcpip.AddrFromSlice(ipAddr)
	protoAddr := tcpip.ProtocolAddress{
		Protocol:          ipv4.ProtocolNumber,
		AddressWithPrefix: addr.WithPrefix(),
	}
	if err := f.stack.AddProtocolAddress(f.nicID, protoAddr, stack.AddressProperties{}); err != nil {
		return fmt.Errorf("failed to add address: %v", err)
	}

	// Set up routing table (route all traffic through this NIC)
	f.stack.SetRouteTable([]tcpip.Route{
		{
			Destination: header.IPv4EmptySubnet,
			NIC:         f.nicID,
		},
	})

	// Set up TCP forwarder
	tcpForwarder := tcp.NewForwarder(f.stack, 0, 1024, f.handleTCP)
	f.stack.SetTransportProtocolHandler(tcp.ProtocolNumber, tcpForwarder.HandlePacket)

	// Set up UDP forwarder
	udpForwarder := udp.NewForwarder(f.stack, func(r *udp.ForwarderRequest) bool {
		go f.handleUDP(r)
		return true
	})
	f.stack.SetTransportProtocolHandler(udp.ProtocolNumber, udpForwarder.HandlePacket)

	// Set up ICMP forwarder
	icmpForwarder := icmp.NewProtocol4(f.stack)
	f.stack.SetTransportProtocolHandler(icmp.ProtocolNumber4, func(id stack.TransportEndpointID, pkt *stack.PacketBuffer) bool {
		go f.handleICMP(id, pkt)
		return true
	})
	_ = icmpForwarder // Suppress unused warning

	log.Printf("gVisor network stack created")
	return nil
}

// tunToStack reads packets from TUN and injects them into gVisor stack
func (f *IPForwarder) tunToStack() {
	defer f.wg.Done()

	buf := make([]byte, 1500)
	for {
		select {
		case <-f.ctx.Done():
			return
		default:
		}

		// Check if TUN device is still valid
		f.mu.Lock()
		tunDev := f.tunDevice
		f.mu.Unlock()

		if tunDev == nil {
			return
		}

		n, err := tunDev.Read(buf)
		if err != nil {
			// Check if we're shutting down
			select {
			case <-f.ctx.Done():
				return
			default:
				log.Printf("Error reading from TUN: %v", err)
				continue
			}
		}

		log.Printf("Read %d bytes from TUN", n)

		// Check if this is an ICMP packet (protocol = 1)
		if n >= 20 && buf[9] == 1 {
			// Handle ICMP directly
			go f.handleICMPPacket(buf[:n])
			continue
		}

		// Create packet buffer and inject into stack for TCP/UDP
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
			Payload: buffer.MakeWithData(buf[:n]),
		})
		f.linkEP.InjectInbound(ipv4.ProtocolNumber, pkt)
		pkt.DecRef()
	}
}

// stackToTun reads packets from gVisor stack and writes them to TUN
func (f *IPForwarder) stackToTun() {
	defer f.wg.Done()

	for {
		select {
		case <-f.ctx.Done():
			return
		default:
		}

		pkt := f.linkEP.ReadContext(f.ctx)
		if pkt == nil {
			continue
		}

		// Check if TUN device is still valid
		f.mu.Lock()
		tunDev := f.tunDevice
		f.mu.Unlock()

		if tunDev == nil {
			pkt.DecRef()
			return
		}

		// Write packet to TUN
		view := pkt.ToView()
		data := view.AsSlice()
		if _, err := tunDev.Write(data); err != nil {
			if f.running {
				log.Printf("Error writing to TUN: %v", err)
			}
		}
		pkt.DecRef()
	}
}

// detectProtocol inspects the first bytes of TCP data to determine the actual protocol
func detectProtocol(data []byte) string {
	if len(data) == 0 {
		return "TCP"
	}

	// HTTP detection - starts with HTTP methods
	if len(data) >= 3 {
		prefix := string(data[:min(len(data), 8)])
		if strings.HasPrefix(prefix, "GET ") ||
			strings.HasPrefix(prefix, "POST ") ||
			strings.HasPrefix(prefix, "PUT ") ||
			strings.HasPrefix(prefix, "DELETE ") ||
			strings.HasPrefix(prefix, "HEAD ") ||
			strings.HasPrefix(prefix, "OPTIONS ") ||
			strings.HasPrefix(prefix, "PATCH ") ||
			strings.HasPrefix(prefix, "CONNECT ") {
			return "HTTP"
		}
	}

	// HTTPS/TLS detection - starts with TLS handshake (0x16 0x03)
	if len(data) >= 2 && data[0] == 0x16 && data[1] == 0x03 {
		return "HTTPS"
	}

	// SSH detection - starts with "SSH-"
	if len(data) >= 4 && string(data[:4]) == "SSH-" {
		return "SSH"
	}

	// FTP detection - starts with "USER " or response codes
	if len(data) >= 4 && string(data[:4]) == "USER" {
		return "FTP"
	}

	// SMTP detection - starts with "HELO", "EHLO", or "MAIL"
	if len(data) >= 4 {
		prefix := string(data[:4])
		if prefix == "HELO" || prefix == "EHLO" || prefix == "MAIL" {
			return "SMTP"
		}
	}

	// Telnet detection - contains telnet IAC commands (0xFF) or is plain text
	// Telnet is essentially raw TCP, often with IAC (Interpret As Command) bytes
	if len(data) >= 1 {
		// Check for telnet IAC byte (0xFF)
		for _, b := range data[:min(len(data), 20)] {
			if b == 0xFF {
				return "TELNET"
			}
		}

		// If it's printable ASCII and not HTTP/HTTPS, likely TELNET
		isPrintable := true
		for i := 0; i < min(len(data), 20); i++ {
			b := data[i]
			if b < 32 && b != 9 && b != 10 && b != 13 { // Not printable (except tab, LF, CR)
				isPrintable = false
				break
			}
		}
		if isPrintable {
			return "TELNET"
		}
	}

	// Default to TCP
	return "TCP"
}

// handleTCP handles incoming TCP connections from the gVisor stack
func (f *IPForwarder) handleTCP(r *tcp.ForwarderRequest) {
	// Check if we're shutting down
	select {
	case <-f.ctx.Done():
		r.Complete(true) // Send RST
		return
	default:
	}

	f.wg.Add(1)
	defer f.wg.Done()

	id := r.ID()

	// Create endpoint for this connection
	var wq waiter.Queue
	ep, err := r.CreateEndpoint(&wq)
	if err != nil {
		log.Printf("Failed to create endpoint: %v", err)
		r.Complete(true) // Send RST
		return
	}
	r.Complete(false)

	// Convert to net.Conn
	conn := gonet.NewTCPConn(&wq, ep)
	defer conn.Close()

	// Get destination (LocalAddress is the destination in gVisor's perspective)
	dstAddr := fmt.Sprintf("%s:%d", net.IP(id.LocalAddress.AsSlice()), id.LocalPort)
	srcAddr := fmt.Sprintf("%s:%d", net.IP(id.RemoteAddress.AsSlice()), id.RemotePort)

	log.Printf("TCP connection: %s -> %s", srcAddr, dstAddr)

	// Log the connection
	f.intf.AddLog("outbound", srcAddr, dstAddr, "TCP", 0)

	// Dial real internet (bound to default interface to avoid routing loop)
	dialer := &net.Dialer{
		Timeout: 10 * 1000000000, // 10 seconds
		Control: func(network, address string, c syscall.RawConn) error {
			var sockOptErr error
			err := c.Control(func(fd uintptr) {
				sockOptErr = BindSocketToInterface(fd, f.defaultNetInterface)
			})
			if err != nil {
				return err
			}
			return sockOptErr
		},
	}

	realConn, dialErr := dialer.Dial("tcp", dstAddr)
	if dialErr != nil {
		log.Printf("Failed to dial %s: %v", dstAddr, dialErr)
		return
	}
	defer realConn.Close()

	log.Printf("Connected to %s", dstAddr)

	// Bidirectional copy with protocol detection
	done := make(chan struct{}, 2)
	protocolDetected := make(chan string, 1)

	// Outbound: TUN -> Internet (with protocol detection)
	go func() {
		defer func() { done <- struct{}{} }()

		buf := make([]byte, 32768)
		firstPacket := true
		totalWritten := int64(0)

		for {
			select {
			case <-f.ctx.Done():
				return
			default:
			}

			// Set read deadline to allow checking context
			conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, err := conn.Read(buf)

			if n > 0 {
				// Detect protocol from first packet
				if firstPacket {
					protocol := detectProtocol(buf[:n])
					protocolDetected <- protocol
					f.intf.AddLog("outbound", srcAddr, dstAddr, protocol, n)
					firstPacket = false
				}

				if _, writeErr := realConn.Write(buf[:n]); writeErr != nil {
					return
				}
				totalWritten += int64(n)
			}

			if err != nil {
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					continue // Timeout is expected, check context and continue
				}
				return
			}
		}
	}()

	// Inbound: Internet -> TUN
	go func() {
		defer func() { done <- struct{}{} }()

		// Wait for protocol detection or timeout
		var detectedProtocol string
		select {
		case detectedProtocol = <-protocolDetected:
		case <-time.After(100 * time.Millisecond):
			detectedProtocol = "TCP"
		case <-f.ctx.Done():
			return
		}

		buf := make([]byte, 32768)
		totalWritten := int64(0)

		// Log inbound traffic when we receive data
		defer func() {
			if totalWritten > 0 {
				log.Printf("Received %d bytes from %s", totalWritten, dstAddr)
				f.intf.AddLog("inbound", dstAddr, srcAddr, detectedProtocol, int(totalWritten))
			}
		}()

		for {
			select {
			case <-f.ctx.Done():
				return
			default:
			}

			// Set read deadline to allow checking context
			realConn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, err := realConn.Read(buf)

			if n > 0 {
				if _, writeErr := conn.Write(buf[:n]); writeErr != nil {
					return
				}
				totalWritten += int64(n)
			}

			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue // Timeout is expected, check context and continue
				}
				return
			}
		}
	}()

	<-done
	// Close connections to unblock the other goroutine
	conn.Close()
	realConn.Close()
	<-done
}

// handleUDP handles incoming UDP packets from the gVisor stack
func (f *IPForwarder) handleUDP(r *udp.ForwarderRequest) {
	// Check if we're shutting down
	select {
	case <-f.ctx.Done():
		return
	default:
	}

	f.wg.Add(1)
	defer f.wg.Done()

	id := r.ID()

	// Create endpoint for this connection
	var wq waiter.Queue
	ep, err := r.CreateEndpoint(&wq)
	if err != nil {
		log.Printf("Failed to create UDP endpoint: %v", err)
		return
	}

	// Convert to net.PacketConn
	conn := gonet.NewUDPConn(&wq, ep)
	defer conn.Close()

	// Get destination (LocalAddress is the destination in gVisor's perspective)
	dstAddr := &net.UDPAddr{
		IP:   net.IP(id.LocalAddress.AsSlice()),
		Port: int(id.LocalPort),
	}
	srcAddr := &net.UDPAddr{
		IP:   net.IP(id.RemoteAddress.AsSlice()),
		Port: int(id.RemotePort),
	}

	log.Printf("UDP packet: %s -> %s", srcAddr, dstAddr)

	// Log the packet
	f.intf.AddLog("outbound", srcAddr.String(), dstAddr.String(), "UDP", 0)

	// Create UDP socket bound to default interface
	lc := &net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var sockOptErr error
			err := c.Control(func(fd uintptr) {
				sockOptErr = BindSocketToInterface(fd, f.defaultNetInterface)
			})
			if err != nil {
				return err
			}
			return sockOptErr
		},
	}

	packetConn, listenErr := lc.ListenPacket(context.Background(), "udp4", ":0")
	if listenErr != nil {
		log.Printf("Failed to create UDP socket: %v", listenErr)
		return
	}
	defer packetConn.Close()

	realConn := packetConn.(*net.UDPConn)

	// Forward packets bidirectionally
	done := make(chan struct{}, 2)

	// TUN -> Internet
	go func() {
		buf := make([]byte, 1500)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				done <- struct{}{}
				return
			}
			if _, err := realConn.WriteTo(buf[:n], dstAddr); err != nil {
				log.Printf("Failed to write UDP to internet: %v", err)
				done <- struct{}{}
				return
			}
		}
	}()

	// Internet -> TUN
	go func() {
		buf := make([]byte, 1500)
		for {
			n, _, err := realConn.ReadFrom(buf)
			if err != nil {
				done <- struct{}{}
				return
			}
			if _, err := conn.Write(buf[:n]); err != nil {
				log.Printf("Failed to write UDP to TUN: %v", err)
				done <- struct{}{}
				return
			}
			// Log inbound UDP traffic
			log.Printf("Received %d bytes UDP from %s", n, dstAddr)
			f.intf.AddLog("inbound", dstAddr.String(), srcAddr.String(), "UDP", n)
		}
	}()

	<-done
}

// handleICMP handles ICMP packets (ping)
// Note: ICMP is handled separately from TCP/UDP because gVisor's ICMP API is complex
// We log it but don't forward it through gVisor - instead we handle it at the raw packet level
func (f *IPForwarder) handleICMP(id stack.TransportEndpointID, pkt *stack.PacketBuffer) {
	srcAddr := net.IP(id.RemoteAddress.AsSlice())
	dstAddr := net.IP(id.LocalAddress.AsSlice())

	log.Printf("ICMP packet: %s -> %s", srcAddr, dstAddr)

	// Log the packet
	f.intf.AddLog("outbound", srcAddr.String(), dstAddr.String(), "ICMP", pkt.Size())

	// ICMP is handled at the raw packet level in tunToStack
	// This handler just logs the packet
}

// handleICMPPacket handles raw ICMP packets from TUN
func (f *IPForwarder) handleICMPPacket(ipPacket []byte) {
	// Parse IP header
	if len(ipPacket) < 20 {
		return
	}

	srcIP := net.IP(ipPacket[12:16])
	dstIP := net.IP(ipPacket[16:20])
	headerLen := int(ipPacket[0]&0x0f) * 4

	if len(ipPacket) < headerLen {
		return
	}

	icmpData := ipPacket[headerLen:]

	log.Printf("ICMP packet: %s -> %s (%d bytes)", srcIP, dstIP, len(icmpData))
	f.intf.AddLog("outbound", srcIP.String(), dstIP.String(), "ICMP", len(icmpData))

	// Create raw ICMP socket
	conn, err := net.DialIP("ip4:icmp", nil, &net.IPAddr{IP: dstIP})
	if err != nil {
		log.Printf("Failed to create ICMP socket: %v", err)
		return
	}
	defer conn.Close()

	// Bind to default interface
	rawConn, err := conn.SyscallConn()
	if err != nil {
		log.Printf("Failed to get raw conn: %v", err)
		return
	}

	var sockOptErr error
	err = rawConn.Control(func(fd uintptr) {
		sockOptErr = BindSocketToInterface(fd, f.defaultNetInterface)
	})
	if err != nil || sockOptErr != nil {
		log.Printf("Failed to bind ICMP socket to %s: %v %v", f.defaultNetInterface, err, sockOptErr)
		return
	}

	// Send ICMP packet
	_, err = conn.Write(icmpData)
	if err != nil {
		log.Printf("Failed to send ICMP: %v", err)
		return
	}

	log.Printf("Forwarded ICMP echo request to %s", dstIP)

	// Wait for reply
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	replyBuf := make([]byte, 1500)
	n, err := conn.Read(replyBuf)
	if err != nil {
		log.Printf("Failed to read ICMP reply: %v", err)
		return
	}

	log.Printf("Received ICMP reply (%d bytes)", n)

	// The reply from raw ICMP socket includes the IP header
	// We need to extract just the ICMP part
	if n < 20 {
		log.Printf("Reply too short: %d bytes", n)
		return
	}

	// Parse IP header to get header length
	replyIPHeaderLen := int(replyBuf[0]&0x0f) * 4
	if n < replyIPHeaderLen {
		log.Printf("Reply IP header incomplete: %d bytes", n)
		return
	}

	// Extract ICMP data (skip IP header)
	icmpReply := replyBuf[replyIPHeaderLen:n]

	log.Printf("Extracted ICMP reply: %d bytes (IP header: %d bytes)", len(icmpReply), replyIPHeaderLen)

	// Build IP packet for reply
	replyPacket := make([]byte, 20+len(icmpReply))

	// IP Header
	replyPacket[0] = 0x45                                                   // Version 4, Header length 5
	replyPacket[1] = 0x00                                                   // DSCP/ECN
	binary.BigEndian.PutUint16(replyPacket[2:4], uint16(20+len(icmpReply))) // Total length
	binary.BigEndian.PutUint16(replyPacket[4:6], 0)                         // ID
	binary.BigEndian.PutUint16(replyPacket[6:8], 0)                         // Flags/Fragment
	replyPacket[8] = 64                                                     // TTL
	replyPacket[9] = 1                                                      // Protocol: ICMP
	copy(replyPacket[12:16], dstIP.To4())                                   // Source: destination of request
	copy(replyPacket[16:20], srcIP.To4())                                   // Dest: source of request

	// Calculate IP checksum
	ipChecksum := uint32(0)
	for i := 0; i < 20; i += 2 {
		ipChecksum += uint32(replyPacket[i])<<8 | uint32(replyPacket[i+1])
	}
	ipChecksum = (ipChecksum >> 16) + (ipChecksum & 0xffff)
	ipChecksum = ipChecksum + (ipChecksum >> 16)
	binary.BigEndian.PutUint16(replyPacket[10:12], uint16(^ipChecksum))

	// Copy ICMP data
	copy(replyPacket[20:], icmpReply)

	// Write back to TUN
	_, err = f.tunDevice.Write(replyPacket)
	if err != nil {
		log.Printf("Failed to write ICMP reply to TUN: %v", err)
		return
	}

	log.Printf("Sent ICMP echo reply back to %s", srcIP)

	// Log inbound ICMP traffic
	f.intf.AddLog("inbound", dstIP.String(), srcIP.String(), "ICMP", len(icmpReply))
}

// StopForwarding stops packet forwarding but keeps the interface alive
func (f *IPForwarder) StopForwarding() error {
	f.mu.Lock()
	if !f.running {
		f.mu.Unlock()
		return nil
	}
	f.running = false
	f.mu.Unlock()

	log.Printf("Stopping packet forwarding...")

	// Cancel context to signal all goroutines to stop
	f.cancel()

	// Wait for all goroutines to finish (with timeout)
	done := make(chan struct{})
	go func() {
		f.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		log.Printf("Packet forwarding stopped gracefully")
	case <-time.After(2 * time.Second):
		log.Printf("Packet forwarding stopped (some goroutines may still be running)")
	}

	// Recreate context for next start
	f.ctx, f.cancel = context.WithCancel(context.Background())

	return nil
}

// DestroyInterface completely destroys the TUN interface and cleans up resources
func (f *IPForwarder) DestroyInterface() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	// Stop forwarding if running
	if f.running {
		f.mu.Unlock()
		f.StopForwarding()
		f.mu.Lock()
	}

	log.Printf("Destroying interface...")

	// Delete the default route using platform-specific method
	if f.tunDevice != nil {
		ifname := f.tunDevice.Name()
		if err := DeleteRoute(ifname); err != nil {
			log.Printf("Warning: failed to delete route: %v", err)
		}

		// Close TUN device
		f.tunDevice.Close()
		f.tunDevice = nil
	}

	// Close gVisor stack
	if f.stack != nil {
		f.stack.Close()
		f.stack = nil
	}

	log.Printf("Interface destroyed")
	return nil
}

func (f *IPForwarder) GetInterfaceName() string {
	if f.tunDevice != nil {
		return f.tunDevice.Name()
	}
	return ""
}
