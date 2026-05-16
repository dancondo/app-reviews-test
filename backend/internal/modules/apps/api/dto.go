package api

import "runway/backend/internal/modules/apps"

// AppResponse is the public projection of apps.App. The internal numeric ID
// is intentionally omitted; slug is the public identifier.
type AppResponse struct {
	Slug       string        `json:"slug"`
	Name       string        `json:"name"`
	Provider   apps.Provider `json:"provider"`
	ExternalID string        `json:"externalId"`
}

type ListAppsResponse struct {
	Apps []AppResponse `json:"apps"`
}

type CreateAppRequest struct {
	Name       string        `json:"name"`
	ExternalID string        `json:"externalId"`
	Provider   apps.Provider `json:"provider"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func toAppResponse(a *apps.App) AppResponse {
	return AppResponse{
		Slug:       a.Slug,
		Name:       a.Name,
		Provider:   a.Provider,
		ExternalID: a.ExternalID,
	}
}

func toAppResponses(in []apps.App) []AppResponse {
	out := make([]AppResponse, len(in))
	for i := range in {
		out[i] = toAppResponse(&in[i])
	}
	return out
}
