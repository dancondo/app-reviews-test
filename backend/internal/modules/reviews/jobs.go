package reviews

import "time"

// IngestionJobMode controls how ProcessJob walks the provider's pages.
type IngestionJobMode string

const (
	IngestionJobModeFullScan   IngestionJobMode = "full_scan"
	IngestionJobModeMostRecent IngestionJobMode = "most_recent"
)

// IngestionJobStatus mirrors the ingestion_job_status enum in schema.sql.
type IngestionJobStatus string

const (
	IngestionJobStatusQueued     IngestionJobStatus = "queued"
	IngestionJobStatusProcessing IngestionJobStatus = "processing"
	IngestionJobStatusCompleted  IngestionJobStatus = "completed"
	IngestionJobStatusFailed     IngestionJobStatus = "failed"
	IngestionJobStatusCanceled   IngestionJobStatus = "canceled"
)

// IngestionJob is one tracked run of the App Store review polling loop for
// a single app. The worker drains queued jobs FIFO; see jobs_repository.go
// for persistence and worker.go for the loop.
type IngestionJob struct {
	ID                            int64
	AppID                         int64
	Mode                          IngestionJobMode
	Status                        IngestionJobStatus
	LastProcessedPage             int
	LastProcessedReviewExternalID string
	Error                         string
	JobStartTime                  time.Time
	CreatedAt                     time.Time
	UpdatedAt                     time.Time
	StartedAt                     *time.Time
	CompletedAt                   *time.Time
}
