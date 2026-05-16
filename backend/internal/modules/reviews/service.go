package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
}

type reviewsService struct {
	repository   ReviewsRepository
	itunesClient itunes.Client
	now          func() time.Time
}

// NewService instantiates the reviews service with required infrastructure dependencies
func NewService(repository ReviewsRepository, itunesClient itunes.Client) ReviewsService {
	return &reviewsService{
		repository:   repository,
		itunesClient: itunesClient,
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

func derefPage(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
