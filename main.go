package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/agustadewa/dummyif/internal/api"
	"github.com/agustadewa/dummyif/internal/ifmanager"
	mcpserver "github.com/agustadewa/dummyif/internal/mcp"
	"github.com/gin-gonic/gin"
	"github.com/mark3labs/mcp-go/server"
)

//go:embed all:ui/dist
var embeddedUI embed.FS

func main() {
	// Parse command-line flags
	port := flag.Int("p", 8080, "Port to run the server on")
	flag.Parse()

	// Check for root privileges
	if err := ifmanager.CheckPrivileges(); err != nil {
		log.Fatalf("Error: %v\n", err)
	}

	// Create interface manager
	ifManager := ifmanager.NewInterfaceManager()

	// Create API handler
	handler := api.NewHandler(ifManager)

	// Create MCP server for SSE endpoint
	mcpServer := mcpserver.NewDummyIFMCPServer(ifManager)

	// Set Gin to release mode in production
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Create Gin router
	router := gin.Default()

	// MCP SSE endpoint
	baseURL := fmt.Sprintf("http://localhost:%d", *port)
	sseServer := server.NewSSEServer(mcpServer,
		server.WithBaseURL(baseURL),
		server.WithSSEEndpoint("/sse"),
		server.WithMessageEndpoint("/message"),
	)

	// Mount SSE server - it implements http.Handler
	router.GET("/sse", gin.WrapH(sseServer.SSEHandler()))
	router.POST("/message", gin.WrapH(sseServer.MessageHandler()))

	// API routes
	apiGroup := router.Group("/api")
	{
		ifaceGroup := apiGroup.Group("/interface")
		{
			ifaceGroup.POST("/install", handler.InstallInterface)
			ifaceGroup.POST("/uninstall", handler.UninstallInterface)
			ifaceGroup.POST("/open", handler.OpenInterface)
			ifaceGroup.POST("/close", handler.CloseInterface)
			ifaceGroup.GET("/status", handler.GetStatus)
			ifaceGroup.GET("/logs/:name", handler.GetLogs)
		}

		settingsGroup := apiGroup.Group("/settings")
		{
			settingsGroup.GET("/available-interfaces", handler.GetAvailableInterfaces)
		}
	}

	// Serve embedded UI or proxy to dev server at /ui
	uiGroup := router.Group("/ui")
	{
		if os.Getenv("DEV_MODE") == "true" {
			// Development mode: proxy to Vite dev server
			log.Println("Running in development mode - proxying UI to Vite dev server at http://localhost:5173")
			uiGroup.GET("/*path", func(c *gin.Context) {
				c.Redirect(http.StatusTemporaryRedirect, "http://localhost:5173"+c.Request.URL.Path)
			})
		} else {
			// Production mode: serve embedded UI
			uiFS, err := fs.Sub(embeddedUI, "ui/dist")
			if err != nil {
				log.Fatalf("Failed to load embedded UI: %v", err)
			}

			// Serve all static files and SPA routes under /ui
			uiGroup.GET("/*path", func(c *gin.Context) {
				path := c.Param("path")

				// Default to index.html for root
				if path == "" || path == "/" {
					path = "/index.html"
				}

				// Remove leading slash for file system
				filePath := path[1:]

				// Try to read and serve the file
				data, err := fs.ReadFile(uiFS, filePath)
				if err == nil {
					// Determine content type
					contentType := "text/html"
					if len(filePath) > 3 {
						ext := filePath[len(filePath)-3:]
						switch ext {
						case ".js":
							contentType = "application/javascript"
						case "css":
							contentType = "text/css"
						case "svg":
							contentType = "image/svg+xml"
						case "png":
							contentType = "image/png"
						case "jpg", "peg":
							contentType = "image/jpeg"
						}
					}
					c.Data(http.StatusOK, contentType, data)
					return
				}

				// If file not found, serve index.html for SPA routing
				data, err = fs.ReadFile(uiFS, "index.html")
				if err != nil {
					c.String(http.StatusNotFound, "404 page not found")
					return
				}
				c.Data(http.StatusOK, "text/html", data)
			})
		}
	}

	// Root redirect to UI
	router.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/ui/")
	})

	// Start server
	// Allow PORT environment variable to override flag
	portStr := os.Getenv("PORT")
	if portStr == "" {
		portStr = fmt.Sprintf("%d", *port)
	}

	fmt.Printf("\n🚀 DummyIF Server starting on http://localhost:%s\n", portStr)
	fmt.Println("📡 Make sure to run with sudo for interface management")
	fmt.Println("\nAvailable endpoints:")
	fmt.Printf("  UI:      http://localhost:%s/ui\n", portStr)
	fmt.Printf("  API:     http://localhost:%s/api\n", portStr)
	fmt.Printf("  MCP SSE: http://localhost:%s/sse\n", portStr)
	fmt.Println("\nMCP Tools available:")
	fmt.Println("  install_interface         - Install a new dummy network interface")
	fmt.Println("  uninstall_interface       - Uninstall and remove an interface")
	fmt.Println("  open_interface            - Open an interface and start packet forwarding")
	fmt.Println("  close_interface           - Close an interface and stop packet forwarding")
	fmt.Println("  get_status                - Get the status of all interfaces")
	fmt.Println("  get_logs                  - Get packet logs for a specific interface")
	fmt.Println("  get_available_interfaces  - Get available network interfaces for routing")
	fmt.Println("\nPress CTRL+C to stop the server")
	fmt.Println()

	// Create HTTP server
	srv := &http.Server{
		Addr:    ":" + portStr,
		Handler: router,
	}

	// Start server in a goroutine
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shutdown the server
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("\n🛑 Shutting down server...")

	// Cleanup interfaces
	if err := ifManager.Cleanup(); err != nil {
		log.Printf("Error cleaning up interfaces: %v", err)
	}

	// Shutdown server with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("Server forced to shutdown: %v", err)
	}

	fmt.Println("✅ Server stopped gracefully")
}
