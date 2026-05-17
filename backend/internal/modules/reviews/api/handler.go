package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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

	jobsStreamPollInterval = 1 * time.Second
	jobsStreamKeepalive    = 20 * time.Second
)

type Handler struct {
	reviewsService reviews.ReviewsService
	appsService    apps.AppsService
	now            func() time.Time

	// jobsStreamPoll is the cadence at which StreamAppJobsSummary re-checks
	// the summary; jobsStreamKeepalive is the cadence at which it writes a
	// comment frame to keep proxies from closing the connection. Both are
	// fields (not constants) so tests can inject sub-second intervals.
	jobsStreamPoll      time.Duration
	jobsStreamKeepalive time.Duration
}

func NewHandler(reviewsService reviews.ReviewsService, appsService apps.AppsService) *Handler {
	return &Handler{
		reviewsService:      reviewsService,
		appsService:         appsService,
		now:                 time.Now,
		jobsStreamPoll:      jobsStreamPollInterval,
		jobsStreamKeepalive: jobsStreamKeepalive,
	}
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

// StreamAppJobsSummary handles GET /api/apps/{slug}/reviews/jobs as a
// Server-Sent Events stream. The first event carries the current rollup;
// subsequent `data:` frames are emitted only when the payload changes, with
// `: keepalive` comment frames in between to keep proxies from closing the
// idle connection. The stream ends when the client disconnects
// (r.Context() is canceled).
//
// The response includes a `hasNewReviews` boolean that compares the live
// review count against a baseline captured when this SSE connection opened.
// The baseline is per-stream and in-memory: a fresh EventSource (including
// after a browser refresh or an auto-reconnect) starts with the current
// count, so the flag only flips true when reviews land *while the user is
// watching*.
func (h *Handler) StreamAppJobsSummary(w http.ResponseWriter, r *http.Request) {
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

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	// Clear per-connection deadlines: the server-wide WriteTimeout would
	// otherwise kill this long-lived SSE stream after cfg.HTTPTimeout.
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		log.Printf("reviews stream: clear write deadline: %v", err)
	}
	if err := rc.SetReadDeadline(time.Time{}); err != nil {
		log.Printf("reviews stream: clear read deadline: %v", err)
	}

	baselineCount, err := h.reviewsService.CountReviewsByAppID(r.Context(), app.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "count reviews")
		return
	}
	var previousJobId int64
	emit := func() ([]byte, error) {
		summary, err := h.reviewsService.GetAppJobsSummary(r.Context(), app.ID)
		if err != nil {
			return nil, err
		}
		current := baselineCount
		if summary.PreviousJob != nil && previousJobId != summary.PreviousJob.ID {
			previousJobId = summary.PreviousJob.ID
			current, err = h.reviewsService.CountReviewsByAppID(r.Context(), app.ID)
			if err != nil {
				log.Printf("reviews stream: count by app: %v", err)
				current = baselineCount // → hasNewReviews stays false
			}
		}
		resp := toAppJobsSummaryResponse(summary)
		resp.HasNewReviews = hasNewReviewsFromCounts(summary, baselineCount, current)
		baselineCount = current
		return json.Marshal(resp)
	}

	last, err := emit()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get jobs summary")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintf(w, "data: %s\n\n", last); err != nil {
		return
	}
	flusher.Flush()

	poll := time.NewTicker(h.jobsStreamPoll)
	defer poll.Stop()
	keepalive := time.NewTicker(h.jobsStreamKeepalive)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-poll.C:
			next, err := emit()
			if err != nil {
				if r.Context().Err() != nil {
					return
				}
				log.Printf("reviews stream: emit: %v", err)
				continue
			}
			if bytes.Equal(next, last) {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", next); err != nil {
				return
			}
			flusher.Flush()
			last = next
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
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
