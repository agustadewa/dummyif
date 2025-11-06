package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/agustadewa/dummyif/internal/ifmanager"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewDummyIFMCPServer creates a new MCP server for DummyIF
func NewDummyIFMCPServer(ifManager *ifmanager.InterfaceManager) *server.MCPServer {
	s := server.NewMCPServer(
		"DummyIF",
		"1.0.0",
		server.WithToolCapabilities(false),
		server.WithRecovery(),
	)

	// Add install interface tool
	installTool := mcp.NewTool("install_interface",
		mcp.WithDescription("Install a new dummy network interface"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("Name for the interface (e.g., 'test1')"),
		),
		mcp.WithString("ip_address",
			mcp.Required(),
			mcp.Description("IP address for the interface (e.g., '10.0.99.1')"),
		),
		mcp.WithString("netmask",
			mcp.Description("Netmask for the interface (default: '255.255.255.0')"),
		),
		mcp.WithString("route_interface",
			mcp.Description("Network interface to route traffic through (e.g., 'en0'). If not specified, auto-detects the first active interface"),
		),
	)

	s.AddTool(installTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		ipAddress, err := request.RequireString("ip_address")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		netmask := request.GetString("netmask", "")
		routeInterface := request.GetString("route_interface", "")

		if err := ifManager.Install(name, ipAddress, netmask, routeInterface); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to install interface: %v", err)), nil
		}

		interfaces := ifManager.GetAllInterfaces()
		data, _ := json.MarshalIndent(interfaces, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Interface '%s' installed successfully.\n\nCurrent interfaces:\n%s", name, string(data))), nil
	})

	// Add uninstall interface tool
	uninstallTool := mcp.NewTool("uninstall_interface",
		mcp.WithDescription("Uninstall and remove a dummy network interface from the system"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("Name of the interface to uninstall"),
		),
	)

	s.AddTool(uninstallTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		if err := ifManager.Uninstall(name); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to uninstall interface: %v", err)), nil
		}

		interfaces := ifManager.GetAllInterfaces()
		data, _ := json.MarshalIndent(interfaces, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Interface '%s' uninstalled successfully.\n\nCurrent interfaces:\n%s", name, string(data))), nil
	})

	// Add open interface tool
	openTool := mcp.NewTool("open_interface",
		mcp.WithDescription("Open an interface and start packet forwarding"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("Name of the interface to open"),
		),
	)

	s.AddTool(openTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		if err := ifManager.Open(name); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to open interface: %v", err)), nil
		}

		interfaces := ifManager.GetAllInterfaces()
		data, _ := json.MarshalIndent(interfaces, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Interface '%s' opened successfully and is now delivering packets.\n\nCurrent interfaces:\n%s", name, string(data))), nil
	})

	// Add close interface tool
	closeTool := mcp.NewTool("close_interface",
		mcp.WithDescription("Close an interface and stop packet forwarding (interface remains in system)"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("Name of the interface to close"),
		),
	)

	s.AddTool(closeTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		if err := ifManager.Close(name); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to close interface: %v", err)), nil
		}

		interfaces := ifManager.GetAllInterfaces()
		data, _ := json.MarshalIndent(interfaces, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Interface '%s' closed successfully and stopped delivering packets.\n\nCurrent interfaces:\n%s", name, string(data))), nil
	})

	// Add get status tool
	statusTool := mcp.NewTool("get_status",
		mcp.WithDescription("Get the status of all dummy network interfaces"),
	)

	s.AddTool(statusTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		interfaces := ifManager.GetAllInterfaces()
		data, err := json.MarshalIndent(interfaces, "", "  ")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to marshal interfaces: %v", err)), nil
		}

		if len(interfaces) == 0 {
			return mcp.NewToolResultText("No interfaces installed."), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Current interfaces:\n%s", string(data))), nil
	})

	// Add get logs tool
	logsTool := mcp.NewTool("get_logs",
		mcp.WithDescription("Get packet logs for a specific interface"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("Name of the interface to get logs for"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum number of log entries to return (default: 100)"),
		),
	)

	s.AddTool(logsTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		limit := 100
		limitFloat := request.GetFloat("limit", 100.0)
		if limitFloat > 0 {
			limit = int(limitFloat)
		}

		logs, err := ifManager.GetLogs(name, limit)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to get logs: %v", err)), nil
		}

		data, err := json.MarshalIndent(logs, "", "  ")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to marshal logs: %v", err)), nil
		}

		if len(logs) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No logs for interface '%s'.", name)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Logs for interface '%s' (last %d entries):\n%s", name, len(logs), string(data))), nil
	})

	// Add get available interfaces tool
	availableInterfacesTool := mcp.NewTool("get_available_interfaces",
		mcp.WithDescription("Get a list of all available network interfaces on the system that can be used for routing"),
	)

	s.AddTool(availableInterfacesTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		interfaces := ifManager.GetAvailableNetworkInterfaces()
		data, err := json.MarshalIndent(interfaces, "", "  ")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to marshal interfaces: %v", err)), nil
		}

		if len(interfaces) == 0 {
			return mcp.NewToolResultText("No available network interfaces found."), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Available network interfaces:\n%s", string(data))), nil
	})

	return s
}
