package api

import (
	"encoding/json"
	"net/http"
	"runway/backend/internal/modules/health"
)

type HealthHandler struct {
	healthService *health.HealthService
}

// NewHandler instantiates the health service with required infrastructure dependencies
func NewHandler(healthService *health.HealthService) *HealthHandler {
	return &HealthHandler{
		healthService: healthService,
	}
}

type GetHealthResponse struct {
	DBHealth health.DependencyHealth `json:"database"`
}

// GetHealthStatus gets the health status from all dependencies
func (h *HealthHandler) GetHealthStatus(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)

	dbHealth := h.healthService.GetDBHealth(r.Context())

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(&GetHealthResponse{
		DBHealth: dbHealth,
	})
}
