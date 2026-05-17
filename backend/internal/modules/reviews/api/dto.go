package api

import (
	"time"

	"runway/backend/internal/modules/reviews"
)

// ReviewResponse is the public projection of reviews.Review. raw_payload is
// intentionally omitted — it's the full provider XML, not useful to UI
// callers.
type ReviewResponse struct {
	ID         int64     `json:"id"`
	ExternalID string    `json:"externalId"`
	AppID      int64     `json:"appId"`
	Author     string    `json:"author"`
	Score      int       `json:"score"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Version    string    `json:"version"`
	ReviewedAt time.Time `json:"reviewedAt"`
	CreatedAt  time.Time `json:"createdAt"`
}

type ListReviewsResponse struct {
	Reviews []ReviewResponse `json:"reviews"`
}

// JobResponse is the public projection of reviews.IngestionJob. StartedAt
// and CompletedAt are pointers so they marshal as null while the job is in
// flight.
type JobResponse struct {
	ID                            int64      `json:"id"`
	AppID                         int64      `json:"appId"`
	Mode                          string     `json:"mode"`
	Status                        string     `json:"status"`
	LastProcessedPage             int        `json:"lastProcessedPage"`
	LastProcessedReviewExternalID string     `json:"lastProcessedReviewExternalId,omitempty"`
	Error                         string     `json:"error,omitempty"`
	JobStartTime                  time.Time  `json:"jobStartTime"`
	CreatedAt                     time.Time  `json:"createdAt"`
	UpdatedAt                     time.Time  `json:"updatedAt"`
	StartedAt                     *time.Time `json:"startedAt,omitempty"`
	CompletedAt                   *time.Time `json:"completedAt,omitempty"`
}

// SummaryJobResponse is the trimmed shape returned inside an
// AppJobsSummaryResponse. Only the fields the UI renders for status pills
// are included.
type SummaryJobResponse struct {
	ID          int64      `json:"id"`
	Status      string     `json:"status"`
	StartTime   time.Time  `json:"startTime"`
	CompletedAt *time.Time `json:"completedAt"`
}

type AppJobsSummaryResponse struct {
	Status        string              `json:"status"`
	CurrentJob    *SummaryJobResponse `json:"currentJob"`
	PreviousJob   *SummaryJobResponse `json:"previousJob"`
	HasNewReviews bool                `json:"hasNewReviews"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func toReviewResponse(r reviews.Review) ReviewResponse {
	return ReviewResponse{
		ID:         r.ID,
		ExternalID: r.ExternalID,
		AppID:      r.AppID,
		Author:     r.Author,
		Score:      r.Score,
		Title:      r.Title,
		Body:       r.Body,
		Version:    r.Version,
		ReviewedAt: r.ReviewedAt,
		CreatedAt:  r.CreatedAt,
	}
}

func toReviewResponses(in []reviews.Review) []ReviewResponse {
	out := make([]ReviewResponse, len(in))
	for i := range in {
		out[i] = toReviewResponse(in[i])
	}
	return out
}

func toJobResponse(j *reviews.IngestionJob) JobResponse {
	return JobResponse{
		ID:                            j.ID,
		AppID:                         j.AppID,
		Mode:                          string(j.Mode),
		Status:                        string(j.Status),
		LastProcessedPage:             j.LastProcessedPage,
		LastProcessedReviewExternalID: j.LastProcessedReviewExternalID,
		Error:                         j.Error,
		JobStartTime:                  j.JobStartTime,
		CreatedAt:                     j.CreatedAt,
		UpdatedAt:                     j.UpdatedAt,
		StartedAt:                     j.StartedAt,
		CompletedAt:                   j.CompletedAt,
	}
}

func toSummaryJobResponse(j *reviews.IngestionJob) *SummaryJobResponse {
	if j == nil {
		return nil
	}
	return &SummaryJobResponse{
		ID:          j.ID,
		Status:      string(j.Status),
		StartTime:   j.JobStartTime,
		CompletedAt: j.CompletedAt,
	}
}

func toAppJobsSummaryResponse(s *reviews.AppJobsSummary) AppJobsSummaryResponse {
	return AppJobsSummaryResponse{
		Status:      string(s.Status),
		CurrentJob:  toSummaryJobResponse(s.CurrentJob),
		PreviousJob: toSummaryJobResponse(s.PreviousJob),
	}
}

// hasNewReviewsFromCounts is true only when the most recent inactive job
// completed cleanly and the live review count has grown past the baseline
// captured at SSE stream open. Any missing piece — no previous job, not
// completed, or caller signaling a count-fetch failure by passing
// current == baseline — collapses to false.
func hasNewReviewsFromCounts(s *reviews.AppJobsSummary, baseline, current int64) bool {
	if s == nil || s.PreviousJob == nil {
		return false
	}
	if s.PreviousJob.Status != reviews.IngestionJobStatusCompleted {
		return false
	}
	return current > baseline
}
