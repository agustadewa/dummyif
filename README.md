# Dummy Interface for Testing Network Protocols
This tool is designed to help you test network protocols by creating a dummy network interface that can be used to
capture and inspect network traffic. It is particularly useful for testing and debugging network applications.

It has built-in UI for managing the interface and viewing logs (use wireshark to see more details).

![UI Screenshot](/docs/assets/i1.png)

## Features:
1. Create a dummy network interface with a specified IP address
2. Forward traffic from the dummy interface to the real internet
3. Log all traffic passing through the dummy interface
4. UI for managing the interface and viewing logs
5. Detects and logs protocol (HTTP, HTTPS, TCP, UDP, ICMP)
6. Supports multiple interfaces

## Platform:
1. macOS
2. Linux

## Prerequisites:
1. Go 1.25+
2. Node.js 18+
3. Yarn
4. Root privileges (for interface management)

## Installation:
```bash
make install
```

## Building:
```bash
make build
```

## Running:
```bash
sudo ./bin/dummyif # 8080

# OR
# sudo ./bin/dummyif -p 8910
```

## Development:
```bash
make dev-ui
make dev-backend
```

![UI Screenshot](/docs/assets/i2.png)
![UI Screenshot](/docs/assets/i3.png)
