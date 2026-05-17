package reviews

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/lib/pq"
)

var (
	ErrActiveJobExists = errors.New("reviews: jobs: active job already exists for app")
	ErrJobNotFound     = errors.New("reviews: jobs: not found")
)

const (
	queryCreateJob = `INSERT INTO ingestion_jobs (app_id, mode, job_start_time, last_processed_review_external_id)
     VALUES ($1, $2, $3, NULLIF($4, ''))
  RETURNING id, app_id, mode, status,
            last_processed_page, last_processed_review_external_id, error,
            job_start_time, created_at, updated_at, started_at, completed_at`

	queryGetJobByID = `SELECT id, app_id, mode, status, last_processed_page,
       last_processed_review_external_id, error, job_start_time,
       created_at, updated_at, started_at, completed_at
  FROM ingestion_jobs
 WHERE id = $1`

	queryGetActiveJobByAppID = `SELECT id, app_id, mode, status, last_processed_page,
       last_processed_review_external_id, error, job_start_time,
       created_at, updated_at, started_at, completed_at
  FROM ingestion_jobs
 WHERE app_id = $1 AND status IN ('queued', 'processing')
 LIMIT 1`

	queryGetMostRecentInactiveJobByAppID = `SELECT id, app_id, mode, status, last_processed_page,
       last_processed_review_external_id, error, job_start_time,
       created_at, updated_at, started_at, completed_at
  FROM ingestion_jobs
 WHERE app_id = $1 AND status IN ('completed', 'failed', 'canceled')
 ORDER BY id DESC
 LIMIT 1`

	queryHasCompletedJob = `SELECT EXISTS (
    SELECT 1 FROM ingestion_jobs
     WHERE app_id = $1 AND status = 'completed'
)`

	queryClaimNextQueuedJob = `UPDATE ingestion_jobs
   SET status = 'processing',
       started_at = COALESCE(started_at, now()),
       updated_at = now()
 WHERE id = (
       SELECT id FROM ingestion_jobs
        WHERE status = 'queued'
          AND job_start_time <= now()
        ORDER BY job_start_time, id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
 )
RETURNING id, app_id, mode, status, last_processed_page,
          last_processed_review_external_id, error, job_start_time,
          created_at, updated_at, started_at, completed_at`

	queryReclaimOrphanedJobs = `UPDATE ingestion_jobs
   SET status = 'queued',
       updated_at = now(),
       error = CASE
                 WHEN error IS NULL OR error = '' THEN 'reclaimed at boot'
                 ELSE error || '; reclaimed at boot'
               END
 WHERE status = 'processing'
RETURNING id`

	queryApplyPageInsertReviews = `INSERT INTO reviews
    (external_id, app_id, author, score, title, body, version, raw_payload, reviewed_at)
SELECT * FROM UNNEST(
    $1::text[], $2::bigint[], $3::text[], $4::int[],
    $5::text[], $6::text[], $7::text[], $8::text[], $9::timestamptz[]
)
ON CONFLICT (app_id, external_id) DO NOTHING
RETURNING id, external_id, app_id, author, score, title, body, version,
          raw_payload, created_at, reviewed_at`

	queryApplyPageUpdateWatermark = `UPDATE ingestion_jobs
   SET last_processed_page = $1,
       last_processed_review_external_id = $2,
       updated_at = now()
 WHERE id = $3`

	queryMarkJobCompleted = `UPDATE ingestion_jobs
   SET status = 'completed', completed_at = now(), updated_at = now(), error = NULL
 WHERE id = $1`

	queryMarkJobFailed = `UPDATE ingestion_jobs
   SET status = 'failed', completed_at = now(), updated_at = now(), error = $2
 WHERE id = $1`
)

// IngestionJobsRepository persists ingestion job rows and the per-page
// atomic write that advances a job's watermark while inserting reviews.
type IngestionJobsRepository interface {
	CreateJob(ctx context.Context, appID int64, mode IngestionJobMode, startAt time.Time, lastProcessedReviewExternalID string) (*IngestionJob, error)
	GetJobByID(ctx context.Context, id int64) (*IngestionJob, error)
	GetActiveJobByAppID(ctx context.Context, appID int64) (*IngestionJob, error)
	GetMostRecentInactiveJobByAppID(ctx context.Context, appID int64) (*IngestionJob, error)
	HasCompletedJob(ctx context.Context, appID int64) (bool, error)
	ClaimNextQueuedJob(ctx context.Context) (*IngestionJob, error)
	ReclaimOrphanedJobs(ctx context.Context) ([]int64, error)
	ApplyPageResult(ctx context.Context, jobID int64, page int, lastExternalID string, inputs []CreateReviewInput) ([]Review, error)
	MarkJobCompleted(ctx context.Context, id int64) error
	MarkJobFailed(ctx context.Context, id int64, errMsg string) error
}

type ingestionJobsRepository struct {
	db *sql.DB
}

func NewIngestionJobsRepository(db *sql.DB) IngestionJobsRepository {
	return &ingestionJobsRepository{db: db}
}

// rowScanner abstracts *sql.Row and *sql.Rows for the shared scan helper.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanJob(row rowScanner) (*IngestionJob, error) {
	var (
		j           IngestionJob
		page        sql.NullInt32
		lastExtID   sql.NullString
		errMsg      sql.NullString
		startedAt   sql.NullTime
		completedAt sql.NullTime
	)
	if err := row.Scan(
		&j.ID,
		&j.AppID,
		&j.Mode,
		&j.Status,
		&page,
		&lastExtID,
		&errMsg,
		&j.JobStartTime,
		&j.CreatedAt,
		&j.UpdatedAt,
		&startedAt,
		&completedAt,
	); err != nil {
		return nil, err
	}
	j.LastProcessedPage = int(page.Int32)
	j.LastProcessedReviewExternalID = lastExtID.String
	j.Error = errMsg.String
	if startedAt.Valid {
		t := startedAt.Time
		j.StartedAt = &t
	}
	if completedAt.Valid {
		t := completedAt.Time
		j.CompletedAt = &t
	}
	return &j, nil
}

func (r *ingestionJobsRepository) CreateJob(ctx context.Context, appID int64, mode IngestionJobMode, startAt time.Time, lastProcessedReviewExternalID string) (*IngestionJob, error) {
	job, err := scanJob(r.db.QueryRowContext(ctx, queryCreateJob, appID, mode, startAt, lastProcessedReviewExternalID))
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uq_ingestion_jobs_active_per_app" {
			return nil, ErrActiveJobExists
		}
		return nil, fmt.Errorf("reviews: jobs: create: %w", err)
	}
	return job, nil
}

func (r *ingestionJobsRepository) GetJobByID(ctx context.Context, id int64) (*IngestionJob, error) {
	job, err := scanJob(r.db.QueryRowContext(ctx, queryGetJobByID, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("reviews: jobs: get by id: %w", ErrJobNotFound)
		}
		return nil, fmt.Errorf("reviews: jobs: get by id: %w", err)
	}
	return job, nil
}

func (r *ingestionJobsRepository) GetActiveJobByAppID(ctx context.Context, appID int64) (*IngestionJob, error) {
	job, err := scanJob(r.db.QueryRowContext(ctx, queryGetActiveJobByAppID, appID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("reviews: jobs: get active by app: %w", err)
	}
	return job, nil
}

func (r *ingestionJobsRepository) GetMostRecentInactiveJobByAppID(ctx context.Context, appID int64) (*IngestionJob, error) {
	job, err := scanJob(r.db.QueryRowContext(ctx, queryGetMostRecentInactiveJobByAppID, appID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("reviews: jobs: get most recent inactive by app: %w", err)
	}
	return job, nil
}

func (r *ingestionJobsRepository) HasCompletedJob(ctx context.Context, appID int64) (bool, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, queryHasCompletedJob, appID).Scan(&exists); err != nil {
		return false, fmt.Errorf("reviews: jobs: has completed: %w", err)
	}
	return exists, nil
}

func (r *ingestionJobsRepository) ClaimNextQueuedJob(ctx context.Context) (*IngestionJob, error) {
	job, err := scanJob(r.db.QueryRowContext(ctx, queryClaimNextQueuedJob))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("reviews: jobs: claim next: %w", err)
	}
	return job, nil
}

func (r *ingestionJobsRepository) ReclaimOrphanedJobs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, queryReclaimOrphanedJobs)
	if err != nil {
		return nil, fmt.Errorf("reviews: jobs: reclaim orphaned: %w", err)
	}
	defer rows.Close()

	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reviews: jobs: reclaim orphaned: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reviews: jobs: reclaim orphaned: %w", err)
	}
	return ids, nil
}

func (r *ingestionJobsRepository) ApplyPageResult(
	ctx context.Context,
	jobID int64,
	page int,
	lastExternalID string,
	inputs []CreateReviewInput,
) ([]Review, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("reviews: jobs: apply page: begin: %w", err)
	}
	defer tx.Rollback()

	inserted := make([]Review, 0, len(inputs))
	if len(inputs) > 0 {
		extIDs := make([]string, len(inputs))
		appIDs := make([]int64, len(inputs))
		authors := make([]string, len(inputs))
		scores := make([]int32, len(inputs))
		titles := make([]string, len(inputs))
		bodies := make([]string, len(inputs))
		versions := make([]string, len(inputs))
		rawPayloads := make([]string, len(inputs))
		reviewedAts := make([]time.Time, len(inputs))
		for i, in := range inputs {
			extIDs[i] = in.ExternalID
			appIDs[i] = in.AppID
			authors[i] = in.Author
			scores[i] = int32(in.Score)
			titles[i] = in.Title
			bodies[i] = in.Body
			versions[i] = in.Version
			rawPayloads[i] = in.RawPayload
			reviewedAts[i] = in.ReviewedAt
		}

		rows, err := tx.QueryContext(ctx, queryApplyPageInsertReviews,
			pq.Array(extIDs), pq.Array(appIDs), pq.Array(authors), pq.Array(scores),
			pq.Array(titles), pq.Array(bodies), pq.Array(versions), pq.Array(rawPayloads),
			pq.Array(reviewedAts),
		)
		if err != nil {
			return nil, fmt.Errorf("reviews: jobs: apply page: insert reviews: %w", err)
		}
		defer rows.Close()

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
				return nil, fmt.Errorf("reviews: jobs: apply page: scan review: %w", err)
			}
			rv.Title = title.String
			rv.Body = body.String
			rv.Version = version.String
			rv.RawPayload = rawLoaded.String
			inserted = append(inserted, rv)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("reviews: jobs: apply page: insert reviews: %w", err)
		}
		rows.Close()
	}

	if _, err := tx.ExecContext(ctx, queryApplyPageUpdateWatermark, page, lastExternalID, jobID); err != nil {
		return nil, fmt.Errorf("reviews: jobs: apply page: update watermark: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("reviews: jobs: apply page: commit: %w", err)
	}
	return inserted, nil
}

func (r *ingestionJobsRepository) MarkJobCompleted(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, queryMarkJobCompleted, id)
	if err != nil {
		return fmt.Errorf("reviews: jobs: mark completed: %w", err)
	}
	warnIfNoRows(res, "mark completed", id)
	return nil
}

func (r *ingestionJobsRepository) MarkJobFailed(ctx context.Context, id int64, errMsg string) error {
	res, err := r.db.ExecContext(ctx, queryMarkJobFailed, id, errMsg)
	if err != nil {
		return fmt.Errorf("reviews: jobs: mark failed: %w", err)
	}
	warnIfNoRows(res, "mark failed", id)
	return nil
}

func warnIfNoRows(res sql.Result, op string, id int64) {
	rows, err := res.RowsAffected()
	if err != nil {
		log.Printf("reviews: jobs: %s: rows affected check failed for id=%d: %v", op, id, err)
		return
	}
	if rows == 0 {
		log.Printf("reviews: jobs: %s: no rows updated for id=%d", op, id)
	}
}
