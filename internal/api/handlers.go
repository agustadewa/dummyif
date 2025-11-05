package api

import (
	"net/http"

	"github.com/agustadewa/dummyif/internal/ifmanager"
	"github.com/gin-gonic/gin"
)

// Handler contains the API handlers
type Handler struct {
	ifManager *ifmanager.InterfaceManager
}

// NewHandler creates a new API handler
func NewHandler(ifManager *ifmanager.InterfaceManager) *Handler {
	return &Handler{
		ifManager: ifManager,
	}
}

// InstallInterface handles POST /api/interface/install
func (h *Handler) InstallInterface(c *gin.Context) {
	var req struct {
		Name           string `json:"name" binding:"required"`
		IPAddress      string `json:"ip_address" binding:"required"`
		Netmask        string `json:"netmask"`         // Optional, defaults to 255.255.255.0
		RouteInterface string `json:"route_interface"` // Optional, defaults to default interface
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid request: " + err.Error(),
		})
		return
	}

	if err := h.ifManager.Install(req.Name, req.IPAddress, req.Netmask, req.RouteInterface); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "Interface installed successfully",
		"interfaces": h.ifManager.GetAllInterfaces(),
	})
}

// UninstallInterface handles POST /api/interface/uninstall
func (h *Handler) UninstallInterface(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid request: " + err.Error(),
		})
		return
	}

	if err := h.ifManager.Uninstall(req.Name); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "Interface uninstalled successfully",
		"interfaces": h.ifManager.GetAllInterfaces(),
	})
}

// OpenInterface handles POST /api/interface/open
func (h *Handler) OpenInterface(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid request: " + err.Error(),
		})
		return
	}

	if err := h.ifManager.Open(req.Name); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "Interface opened successfully",
		"interfaces": h.ifManager.GetAllInterfaces(),
	})
}

// CloseInterface handles POST /api/interface/close
func (h *Handler) CloseInterface(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid request: " + err.Error(),
		})
		return
	}

	if err := h.ifManager.Close(req.Name); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "Interface closed successfully",
		"interfaces": h.ifManager.GetAllInterfaces(),
	})
}

// GetStatus handles GET /api/interface/status
func (h *Handler) GetStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"interfaces": h.ifManager.GetAllInterfaces(),
	})
}

// GetLogs handles GET /api/interface/logs/:name
func (h *Handler) GetLogs(c *gin.Context) {
	name := c.Param("name")
	limit := 100 // Default limit

	logs, err := h.ifManager.GetLogs(name, limit)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"logs":    logs,
	})
}

// GetAvailableInterfaces handles GET /api/settings/available-interfaces
func (h *Handler) GetAvailableInterfaces(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"interfaces": h.ifManager.GetAvailableNetworkInterfaces(),
	})
}
