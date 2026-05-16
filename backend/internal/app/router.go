package app

import (
	"net/http"
	"runway/backend/internal/modules/health"
	healthApi "runway/backend/internal/modules/health/api"
)

func NewRouter(healthService *health.HealthService) http.Handler {
	mux := http.NewServeMux()

	// Handlers initialization
	healthHandler := healthApi.NewHandler(healthService)

	// Health Endpoints
	mux.HandleFunc("GET /api/health", healthHandler.GetHealthStatus)

	return mux
}
