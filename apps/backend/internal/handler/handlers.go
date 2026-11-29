package handler

import (
	"github.com/Sameer16536/go-boilerplate/internal/server"
	"github.com/Sameer16536/go-boilerplate/internal/service"
)

// Handlers aggregates all HTTP route handlers registered on the Echo router.
type Handlers struct {
	Health      *HealthHandler
	OpenAPI     *OpenAPIHandler
	Maintenance *MaintenanceHandler
}

// NewHandlers constructs all HTTP handlers from the server and domain services.
func NewHandlers(s *server.Server, services *service.Services) *Handlers {
	return &Handlers{
		Health:      NewHealthHandler(s),
		OpenAPI:     NewOpenAPIHandler(s),
		Maintenance: NewMaintenanceHandler(s, services),
	}
}
