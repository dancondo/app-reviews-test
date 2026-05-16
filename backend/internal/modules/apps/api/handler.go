package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"runway/backend/internal/modules/apps"
)

type appsService interface {
	GetAllApps(ctx context.Context, limit, offset int) ([]apps.App, error)
	GetAppByExternalID(ctx context.Context, provider apps.Provider, externalID string) (*apps.App, error)
	GetAppBySlug(ctx context.Context, slug string) (*apps.App, error)
	CreateApp(ctx context.Context, name, externalID string, provider apps.Provider) (*apps.App, error)
}

type Handler struct {
	svc appsService
}

func NewHandler(svc appsService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	limit := clampInt(queryInt(r, "limit", 25), 1, 100)
	offset := maxInt(queryInt(r, "offset", 0), 0)

	list, err := h.svc.GetAllApps(r.Context(), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, ListAppsResponse{Apps: toAppResponses(list)})
}

func (h *Handler) LookupByExternalID(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	externalID := r.URL.Query().Get("externalId")
	if provider == "" || externalID == "" {
		writeError(w, http.StatusBadRequest, "provider and externalId are required")
		return
	}

	app, err := h.svc.GetAppByExternalID(r.Context(), apps.Provider(provider), externalID)
	if err != nil {
		if errors.Is(err, apps.ErrInvalidProvider) {
			writeError(w, http.StatusBadRequest, "invalid provider")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if app == nil {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	writeJSON(w, http.StatusOK, toAppResponse(app))
}

func (h *Handler) GetBySlug(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		writeError(w, http.StatusBadRequest, "slug is required")
		return
	}

	app, err := h.svc.GetAppBySlug(r.Context(), slug)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if app == nil {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	writeJSON(w, http.StatusOK, toAppResponse(app))
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var body CreateAppRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Name == "" || body.ExternalID == "" || body.Provider == "" {
		writeError(w, http.StatusBadRequest, "name, externalId, and provider are required")
		return
	}

	app, err := h.svc.CreateApp(r.Context(), body.Name, body.ExternalID, body.Provider)
	if err != nil {
		if errors.Is(err, apps.ErrInvalidProvider) {
			writeError(w, http.StatusBadRequest, "invalid provider")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusCreated, toAppResponse(app))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}

func queryInt(r *http.Request, key string, def int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
