package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"runway/backend/internal/modules/apps"
	"runway/backend/internal/modules/reviews"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
	defaultRange     = reviews.Range48H
)

type Handler struct {
	reviewsService reviews.ReviewsService
	appsService    apps.AppsService
	now            func() time.Time
}

func NewHandler(reviewsService reviews.ReviewsService, appsService apps.AppsService) *Handler {
	return &Handler{reviewsService: reviewsService, appsService: appsService, now: time.Now}
}

// EnqueueScan handles POST /api/apps/{slug}/reviews/job.
func (h *Handler) EnqueueScan(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	app, err := h.appsService.GetAppBySlug(r.Context(), slug)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "lookup app")
		return
	}
	if app == nil {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}

	job, alreadyActive, err := h.reviewsService.EnqueueScan(r.Context(), app.ID, h.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "enqueue scan")
		return
	}

	status := http.StatusCreated
	if alreadyActive {
		status = http.StatusOK
	}
	writeJSON(w, status, toJobResponse(job))
}

// GetAppJobsSummary handles GET /api/apps/{slug}/reviews/jobs. The response
// folds the most recent active job and the most recent finished job into a
// single status the UI renders directly.
func (h *Handler) GetAppJobsSummary(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")

	app, err := h.appsService.GetAppBySlug(r.Context(), slug)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "lookup app")
		return
	}
	if app == nil {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}

	summary, err := h.reviewsService.GetAppJobsSummary(r.Context(), app.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get jobs summary")
		return
	}
	writeJSON(w, http.StatusOK, toAppJobsSummaryResponse(summary))
}

// ListReviews handles GET /api/apps/{slug}/reviews?limit=&offset=&range=.
// `range` is one of 1h / 12h / 24h / 48h / 1w / 1m; default 48h matches the
// product goal of surfacing recent reviews.
func (h *Handler) ListReviews(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	q := r.URL.Query()

	limit := defaultListLimit
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		if n > maxListLimit {
			n = maxListLimit
		}
		limit = n
	}

	offset := 0
	if raw := q.Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "invalid offset")
			return
		}
		offset = n
	}

	rng := defaultRange
	if raw := q.Get("range"); raw != "" {
		rng = reviews.RecentRange(raw)
	}

	app, err := h.appsService.GetAppBySlug(r.Context(), slug)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "lookup app")
		return
	}
	if app == nil {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}

	items, err := h.reviewsService.GetRecentReviewsByAppID(r.Context(), app.ID, limit, offset, rng)
	if err != nil {
		if errors.Is(err, reviews.ErrInvalidRange) {
			writeError(w, http.StatusBadRequest, "invalid range")
			return
		}
		writeError(w, http.StatusInternalServerError, "list reviews")
		return
	}

	writeJSON(w, http.StatusOK, ListReviewsResponse{Reviews: toReviewResponses(items)})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}
