package reviews

import (
	"context"
	"errors"
	"time"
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
}

type reviewsService struct {
	repository ReviewsRepository
	now        func() time.Time
}

// NewService instantiates the reviews service with required infrastructure dependencies
func NewService(repository ReviewsRepository) ReviewsService {
	return &reviewsService{
		repository: repository,
		now:        time.Now,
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
