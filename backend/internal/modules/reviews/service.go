package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"runway/backend/internal/modules/apps"
	"runway/backend/internal/shared/providers/itunes"
)

// RecentRange names a supported reviews window.
type RecentRange string

const (
	Range1H  RecentRange = "1h"
	Range12H RecentRange = "12h"
	Range24H RecentRange = "24h"
	Range48H RecentRange = "48h"
	Range1W  RecentRange = "1w"
	Range1M  RecentRange = "1m"
)

// ErrInvalidRange is returned when a caller passes a RecentRange the
// service does not recognise.
var ErrInvalidRange = errors.New("reviews: invalid range")

// ErrProviderNotImplemented is returned by FetchReviewsFromProvider when the caller
// asks for a provider the service can't fetch from yet (currently anything
// other than apps.ProviderApple).
var ErrProviderNotImplemented = errors.New("reviews: provider not implemented")

// ErrAppNotFound is returned by ProcessJob when the job's app row has been
// deleted out from under an in-flight job — the worker translates this into
// MarkJobFailed so the job doesn't loop forever.
var ErrAppNotFound = errors.New("reviews: app not found for job")

// rangeDurations is the single source of truth for supported windows.
// "1m" is 30 days flat — calendar arithmetic is overkill for a reviews feed.
var rangeDurations = map[RecentRange]time.Duration{
	Range1H:  1 * time.Hour,
	Range12H: 12 * time.Hour,
	Range24H: 24 * time.Hour,
	Range48H: 48 * time.Hour,
	Range1W:  7 * 24 * time.Hour,
	Range1M:  30 * 24 * time.Hour,
}

// ReviewsService is the reviews business-logic boundary.
type ReviewsService interface {
	GetRecentReviewsByAppID(ctx context.Context, appID int64, count, offset int, rng RecentRange) ([]Review, error)
	CreateReview(ctx context.Context, in CreateReviewInput) (*Review, error)
	FetchReviewsFromProvider(ctx context.Context, provider apps.Provider, externalAppID string, page int) ([]Review, int, int, error)
	EnqueueScan(ctx context.Context, appID int64, startAt time.Time) (*IngestionJob, bool, error)
	GetAppJobsSummary(ctx context.Context, appID int64) (*AppJobsSummary, error)
	CountReviewsByAppID(ctx context.Context, appID int64) (int64, error)
	ProcessJob(ctx context.Context, job *IngestionJob) error
}

type reviewsService struct {
	repository   ReviewsRepository
	itunesClient itunes.Client
	jobs         IngestionJobsRepository
	apps         apps.AppsService
	now          func() time.Time
}

// NewService instantiates the reviews service with required infrastructure dependencies
func NewService(
	repository ReviewsRepository,
	itunesClient itunes.Client,
	jobs IngestionJobsRepository,
	appsService apps.AppsService,
) ReviewsService {
	return &reviewsService{
		repository:   repository,
		itunesClient: itunesClient,
		jobs:         jobs,
		apps:         appsService,
		now:          time.Now,
	}
}

// GetRecentReviewsByAppID returns reviews within the window defined by rng,
// anchored at the service clock.
func (s *reviewsService) GetRecentReviewsByAppID(
	ctx context.Context,
	appID int64,
	count, offset int,
	rng RecentRange,
) ([]Review, error) {
	d, ok := rangeDurations[rng]
	if !ok {
		return nil, ErrInvalidRange
	}
	until := s.now()
	from := until.Add(-d)
	return s.repository.GetAppReviewsByDateRange(ctx, appID, count, offset, from, until)
}

// CreateReview is a passthrough to the repository. Validation is the
// caller's responsibility.
func (s *reviewsService) CreateReview(ctx context.Context, in CreateReviewInput) (*Review, error) {
	return s.repository.CreateReview(ctx, in)
}

// FetchReviewsFromProvider pulls one page of reviews from the upstream provider and
// normalizes them into the Review domain shape. It does not persist
// anything — the caller decides what to do with the page (e.g. resolve
// the internal AppID and write rows via CreateReview). nextPage and
// previousPage are 0 when the provider doesn't expose that link.
func (s *reviewsService) FetchReviewsFromProvider(
	ctx context.Context,
	provider apps.Provider,
	externalAppID string,
	page int,
) ([]Review, int, int, error) {
	if provider != apps.ProviderApple {
		return nil, 0, 0, fmt.Errorf("reviews: fetch: provider %q: %w", provider, ErrProviderNotImplemented)
	}

	feed, err := s.itunesClient.GetReviews(ctx, itunes.GetReviewsParams{
		AppID:  externalAppID,
		SortBy: itunes.ReviewSortByMostRecent,
		Page:   page,
	})
	if err != nil {
		return nil, 0, 0, fmt.Errorf("reviews: fetch: %w", err)
	}

	normalized := make([]Review, 0, len(feed.Reviews))
	for _, raw := range feed.Reviews {
		score, err := strconv.Atoi(raw.Rating.Label)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("reviews: fetch: parse rating %q: %w", raw.Rating.Label, err)
		}
		reviewedAt, err := time.Parse(time.RFC3339, raw.Updated.Label)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("reviews: fetch: parse updated %q: %w", raw.Updated.Label, err)
		}
		payload, err := json.Marshal(raw)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("reviews: fetch: marshal raw payload: %w", err)
		}
		normalized = append(normalized, Review{
			ExternalID: raw.ID.Label,
			Author:     raw.Author.Name.Label,
			Score:      score,
			Title:      raw.Title.Label,
			Body:       raw.Content.Label,
			Version:    raw.Version.Label,
			RawPayload: string(payload),
			ReviewedAt: reviewedAt,
		})
	}

	return normalized, derefPage(feed.NextPage), derefPage(feed.PreviousPage), nil
}

// EnqueueScan schedules a new ingestion job for appID at startAt. Mode is
// auto-selected: full_scan on the app's first ever ingestion, most_recent
// once any prior run has completed. startAt becomes the job_start_time the
// worker gates on — pass time.Now() for "run as soon as a worker picks it
// up", or a future timestamp to defer. When the partial unique index
// rejects the insert (a concurrent enqueue won the race), the existing
// in-flight job is returned with alreadyActive=true so the handler can
// no-op on the duplicate POST.
func (s *reviewsService) EnqueueScan(ctx context.Context, appID int64, startAt time.Time) (*IngestionJob, bool, error) {
	hasCompleted, err := s.jobs.HasCompletedJob(ctx, appID)
	if err != nil {
		return nil, false, fmt.Errorf("reviews: enqueue scan: %w", err)
	}
	mode := IngestionJobModeFullScan
	watermark := ""
	if hasCompleted {
		mode = IngestionJobModeMostRecent
		latestExternalID, err := s.repository.GetMostRecentReviewExternalIDByAppID(ctx, appID)
		if err != nil {
			return nil, false, fmt.Errorf("reviews: enqueue scan: %w", err)
		}
		watermark = latestExternalID
	}

	job, err := s.jobs.CreateJob(ctx, appID, mode, startAt, watermark)
	if err == nil {
		return job, false, nil
	}

	if errors.Is(err, ErrActiveJobExists) {
		existing, lookupErr := s.jobs.GetActiveJobByAppID(ctx, appID)
		if lookupErr != nil {
			return nil, false, fmt.Errorf("reviews: enqueue scan: resolve active: %w", lookupErr)
		}
		if existing == nil {
			// Race window: the active job completed between the failed
			// INSERT and the lookup. Bubble the sentinel up so the caller
			// can retry the POST.
			return nil, true, ErrActiveJobExists
		}
		return existing, true, nil
	}
	return nil, false, fmt.Errorf("reviews: enqueue scan: %w", err)
}

// GetAppJobsSummary returns the per-app pipeline rollup the UI renders:
// the currently active job (if any), the most recent finished job (if any),
// and a coarse status that classifies the pair. The four status values are:
//
//   - "job-scheduled":         active job in queued state.
//   - "processing":             active job in processing state.
//   - "error":                  no active job and the last finished job failed.
//   - "available-to-schedule":  otherwise (no jobs ever, or last finished
//     job completed / was canceled cleanly).
func (s *reviewsService) GetAppJobsSummary(ctx context.Context, appID int64) (*AppJobsSummary, error) {
	current, err := s.jobs.GetActiveJobByAppID(ctx, appID)
	if err != nil {
		return nil, fmt.Errorf("reviews: get app jobs summary: %w", err)
	}
	previous, err := s.jobs.GetMostRecentInactiveJobByAppID(ctx, appID)
	if err != nil {
		return nil, fmt.Errorf("reviews: get app jobs summary: %w", err)
	}
	return &AppJobsSummary{
		Status:      classifyJobsSummary(current, previous),
		CurrentJob:  current,
		PreviousJob: previous,
	}, nil
}

// CountReviewsByAppID is a thin passthrough to the repository. The SSE
// jobs-summary handler uses it to anchor a per-connection baseline and
// detect when the live count has moved past it.
func (s *reviewsService) CountReviewsByAppID(ctx context.Context, appID int64) (int64, error) {
	return s.repository.CountReviewsByAppID(ctx, appID)
}

func classifyJobsSummary(current, previous *IngestionJob) JobsSummaryStatus {
	if current != nil {
		switch current.Status {
		case IngestionJobStatusQueued:
			return JobsSummaryStatusJobScheduled
		case IngestionJobStatusProcessing:
			return JobsSummaryStatusProcessing
		}
	}
	if previous != nil && previous.Status == IngestionJobStatusFailed {
		return JobsSummaryStatusError
	}
	return JobsSummaryStatusAvailableToSchedule
}

// ProcessJob drains the upstream pages for a claimed job, persisting each
// page atomically via ApplyPageResult. Mode controls termination:
//
//   - most_recent stops the first time the last-processed external ID is
//     seen again on a page, inserting only the pre-watermark slice.
//   - full_scan walks until the provider stops handing back nextPage.
//
// Returns nil on clean exit (worker calls MarkJobCompleted) or an error
// for the worker to translate into MarkJobFailed.
func (s *reviewsService) ProcessJob(ctx context.Context, job *IngestionJob) error {
	app, err := s.apps.GetAppByID(ctx, job.AppID)
	if err != nil {
		return fmt.Errorf("reviews: process job %d: %w", job.ID, err)
	}
	if app == nil {
		return fmt.Errorf("reviews: process job %d: app %d: %w", job.ID, job.AppID, ErrAppNotFound)
	}

	log.Printf("reviews: processing job for app %d (job id: %d)", app.ID, job.ID)
	page := job.LastProcessedPage
	if page == 0 {
		page = 1
	}
	// watermark is the comparison anchor — for most_recent mode it pins
	// to the high-water mark from the previous completed run and stays
	// fixed for the duration of this call. The per-page lastExternalID
	// we hand to ApplyPageResult is what gets persisted for resume; the
	// comparison anchor is a separate concept.
	watermark := job.LastProcessedReviewExternalID

	for {
		log.Printf("reviews: start processing page %d for app %d (job id: %d)", page, app.ID, job.ID)
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("reviews: process job %d: %w", job.ID, err)
		}

		pageReviews, nextPage, _, err := s.FetchReviewsFromProvider(ctx, app.Provider, app.ExternalID, page)
		if err != nil {
			return fmt.Errorf("reviews: process job %d: fetch page %d: %w", job.ID, page, err)
		}
		if len(pageReviews) == 0 {
			log.Printf("reviews: no reviews returned from provider for app %d (job id: %d)", app.ID, job.ID)
			return nil
		}

		watermarkIdx := -1
		if watermark != "" {
			for i, r := range pageReviews {
				if r.ExternalID == watermark {
					watermarkIdx = i
					break
				}
			}
		}

		var toInsert []Review
		terminate := false
		switch job.Mode {
		case IngestionJobModeMostRecent:
			if watermarkIdx >= 0 {
				toInsert = pageReviews[:watermarkIdx]
				terminate = true
			} else {
				toInsert = pageReviews
			}
		case IngestionJobModeFullScan:
			// A watermark match in full_scan means the page window
			// shifted because new reviews landed mid-run. Keep walking.
			toInsert = pageReviews
		default:
			return fmt.Errorf("reviews: process job %d: unknown mode %q", job.ID, job.Mode)
		}

		if len(toInsert) > 0 {
			lastExternalID := toInsert[len(toInsert)-1].ExternalID
			inputs := buildCreateReviewInputs(app.ID, toInsert)
			if _, err := s.jobs.ApplyPageResult(ctx, job.ID, page, lastExternalID, inputs); err != nil {
				return fmt.Errorf("reviews: process job %d: apply page %d: %w", job.ID, page, err)
			}
		}

		if terminate {
			log.Printf("reviews: terminating process - no new reviews passed checkpoint for app %d (job id: %d)", app.ID, job.ID)
			return nil
		}
		// Pagination invariant: page numbers must monotonically increase.
		// Apple's RSS feed has been observed returning a `next` link that
		// points back at the current page past the ~10-page cap, which
		// would otherwise spin this loop forever.
		if nextPage <= page {
			log.Printf("reviews: terminating process - provider next page %d did not advance from %d for app %d (job id: %d)", nextPage, page, app.ID, job.ID)
			return nil
		}
		page = nextPage
	}
}

// buildCreateReviewInputs maps provider-normalized Reviews to insertable
// rows, stamping each with the internal appID.
func buildCreateReviewInputs(appID int64, reviews []Review) []CreateReviewInput {
	inputs := make([]CreateReviewInput, 0, len(reviews))
	for _, r := range reviews {
		inputs = append(inputs, CreateReviewInput{
			AppID:      appID,
			Score:      r.Score,
			ExternalID: r.ExternalID,
			Author:     r.Author,
			Title:      r.Title,
			Body:       r.Body,
			Version:    r.Version,
			RawPayload: r.RawPayload,
			ReviewedAt: r.ReviewedAt,
		})
	}
	return inputs
}

func derefPage(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
