package reviews

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

const (
	queryGetAppReviewsByDateRange = `SELECT id, external_id, app_id, author, score, title, body, version,
       raw_payload, created_at, reviewed_at
  FROM reviews
 WHERE app_id = $1 AND reviewed_at >= $2 AND reviewed_at < $3
 ORDER BY reviewed_at DESC
 LIMIT $4 OFFSET $5`

	queryGetMostRecentReviewExternalIDByAppID = `SELECT external_id
  FROM reviews
 WHERE app_id = $1
 ORDER BY reviewed_at DESC
 LIMIT 1`

	queryCountReviewsByAppID = `SELECT COUNT(*) FROM reviews WHERE app_id = $1`

	queryCreateReview = `INSERT INTO reviews
    (external_id, app_id, author, score, title, body, version,
     raw_payload, reviewed_at)
VALUES
    ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''),
     NULLIF($7, ''), NULLIF($8, ''), $9)
RETURNING id, created_at`
)

// ReviewsRepository persists Review rows in Postgres.
type ReviewsRepository interface {
	GetAppReviewsByDateRange(ctx context.Context, appID int64, count, offset int, from, until time.Time) ([]Review, error)
	GetMostRecentReviewExternalIDByAppID(ctx context.Context, appID int64) (string, error)
	CountReviewsByAppID(ctx context.Context, appID int64) (int64, error)
	CreateReview(ctx context.Context, in CreateReviewInput) (*Review, error)
}

type reviewsRepository struct {
	db *sql.DB
}

func NewReviewsRepository(db *sql.DB) ReviewsRepository {
	return &reviewsRepository{db: db}
}

// CreateReviewInput is the value object accepted by CreateReview.
// Title, Body, Version and RawPayload are optional; "" is stored as SQL NULL.
type CreateReviewInput struct {
	AppID      int64
	Score      int
	ExternalID string
	Author     string
	Title      string
	Body       string
	Version    string
	RawPayload string
	ReviewedAt time.Time
}

// ErrDuplicateReview is returned by CreateReview when (app_id, external_id)
// already exists. Callers can errors.Is(err, ErrDuplicateReview) to ignore
// re-ingested rows.
var ErrDuplicateReview = errors.New("reviews: duplicate (app_id, external_id)")

func (r *reviewsRepository) GetAppReviewsByDateRange(
	ctx context.Context,
	appID int64,
	count, offset int,
	from, until time.Time,
) ([]Review, error) {
	rows, err := r.db.QueryContext(ctx, queryGetAppReviewsByDateRange, appID, from, until, count, offset)
	if err != nil {
		return nil, fmt.Errorf("reviews: get by date range: %w", err)
	}
	defer rows.Close()

	reviews := []Review{}
	for rows.Next() {
		var (
			rv                              Review
			title, body, version, rawLoaded sql.NullString
		)
		if err := rows.Scan(
			&rv.ID,
			&rv.ExternalID,
			&rv.AppID,
			&rv.Author,
			&rv.Score,
			&title,
			&body,
			&version,
			&rawLoaded,
			&rv.CreatedAt,
			&rv.ReviewedAt,
		); err != nil {
			return nil, fmt.Errorf("reviews: get by date range: %w", err)
		}
		rv.Title = title.String
		rv.Body = body.String
		rv.Version = version.String
		rv.RawPayload = rawLoaded.String
		reviews = append(reviews, rv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reviews: get by date range: %w", err)
	}
	return reviews, nil
}

// GetMostRecentReviewExternalIDByAppID returns the external_id of the
// stored review for appID with the highest reviewed_at. Returns "" when
// the app has no stored reviews — callers treat that as "no watermark to
// seed".
func (r *reviewsRepository) GetMostRecentReviewExternalIDByAppID(ctx context.Context, appID int64) (string, error) {
	var externalID string
	err := r.db.QueryRowContext(ctx, queryGetMostRecentReviewExternalIDByAppID, appID).Scan(&externalID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("reviews: get most recent external id: %w", err)
	}
	return externalID, nil
}

// CountReviewsByAppID returns the total number of stored reviews for appID.
// Used by the SSE jobs-summary stream to detect "new reviews since this
// connection opened" by comparing the live count to a per-stream baseline.
func (r *reviewsRepository) CountReviewsByAppID(ctx context.Context, appID int64) (int64, error) {
	var count int64
	if err := r.db.QueryRowContext(ctx, queryCountReviewsByAppID, appID).Scan(&count); err != nil {
		return 0, fmt.Errorf("reviews: count by app: %w", err)
	}
	return count, nil
}

func (r *reviewsRepository) CreateReview(ctx context.Context, in CreateReviewInput) (*Review, error) {
	var (
		id        int64
		createdAt time.Time
	)
	err := r.db.QueryRowContext(
		ctx,
		queryCreateReview,
		in.ExternalID,
		in.AppID,
		in.Author,
		in.Score,
		in.Title,
		in.Body,
		in.Version,
		in.RawPayload,
		in.ReviewedAt,
	).Scan(&id, &createdAt)

	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateReview, err)
		}
		return nil, fmt.Errorf("reviews: create: %w", err)
	}

	return &Review{
		ID:         id,
		ExternalID: in.ExternalID,
		AppID:      in.AppID,
		Author:     in.Author,
		Score:      in.Score,
		Title:      in.Title,
		Body:       in.Body,
		Version:    in.Version,
		RawPayload: in.RawPayload,
		CreatedAt:  createdAt,
		ReviewedAt: in.ReviewedAt,
	}, nil
}
