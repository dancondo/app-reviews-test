package app

import (
	"net/http"

	"runway/backend/internal/modules/apps"
	appsApi "runway/backend/internal/modules/apps/api"
	"runway/backend/internal/modules/health"
	healthApi "runway/backend/internal/modules/health/api"
	"runway/backend/internal/modules/reviews"
	reviewsApi "runway/backend/internal/modules/reviews/api"
)

func NewRouter(
	healthService health.HealthService,
	appsService apps.AppsService,
	reviewsService reviews.ReviewsService,
) http.Handler {
	mux := http.NewServeMux()

	// Handlers initialization
	healthHandler := healthApi.NewHandler(healthService)
	appsHandler := appsApi.NewHandler(appsService)
	reviewsHandler := reviewsApi.NewHandler(reviewsService, appsService)

	// Health Endpoints
	mux.HandleFunc("GET /api/health", healthHandler.GetHealthStatus)

	// Apps Endpoints
	mux.HandleFunc("GET /api/apps", appsHandler.List)
	mux.HandleFunc("GET /api/apps/lookup", appsHandler.LookupByExternalID)
	mux.HandleFunc("GET /api/apps/{slug}", appsHandler.GetBySlug)
	mux.HandleFunc("POST /api/apps", appsHandler.Create)

	// Reviews Endpoints
	mux.HandleFunc("POST /api/apps/{slug}/reviews/job", reviewsHandler.EnqueueScan)
	mux.HandleFunc("GET /api/apps/{slug}/reviews/jobs", reviewsHandler.StreamAppJobsSummary)
	mux.HandleFunc("GET /api/apps/{slug}/reviews", reviewsHandler.ListReviews)

	return mux
}
