package reviews

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
)

func newTestJobsRepo(t *testing.T) (IngestionJobsRepository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	return NewIngestionJobsRepository(db), mock, func() { _ = db.Close() }
}

var jobCols = []string{
	"id", "app_id", "mode", "status",
	"last_processed_page", "last_processed_review_external_id", "error",
	"job_start_time", "created_at", "updated_at", "started_at", "completed_at",
}

func TestIngestionJobsRepository(t *testing.T) {
	ctx := context.Background()
	jobStart := time.Date(2026, 5, 17, 9, 0, 0, 0, time.UTC)
	createdAt := time.Date(2026, 5, 17, 9, 0, 1, 0, time.UTC)
	updatedAt := time.Date(2026, 5, 17, 9, 0, 2, 0, time.UTC)

	t.Run("CreateJob_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows(jobCols).AddRow(
			int64(11), int64(7),
			string(IngestionJobModeFullScan), string(IngestionJobStatusQueued),
			nil, nil, nil,
			jobStart, createdAt, updatedAt, nil, nil,
		)
		mock.ExpectQuery(queryCreateJob).
			WithArgs(int64(7), IngestionJobModeFullScan, jobStart, "").
			WillReturnRows(rows)

		got, err := repo.CreateJob(ctx, 7, IngestionJobModeFullScan, jobStart, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.ID != 11 || got.AppID != 7 {
			t.Errorf("ID/AppID = %d/%d, want 11/7", got.ID, got.AppID)
		}
		if got.Mode != IngestionJobModeFullScan {
			t.Errorf("Mode = %q, want %q", got.Mode, IngestionJobModeFullScan)
		}
		if got.Status != IngestionJobStatusQueued {
			t.Errorf("Status = %q, want %q", got.Status, IngestionJobStatusQueued)
		}
		if got.LastProcessedPage != 0 || got.LastProcessedReviewExternalID != "" || got.Error != "" {
			t.Errorf("nullable fields should be zero values; got %+v", got)
		}
		if got.StartedAt != nil || got.CompletedAt != nil {
			t.Errorf("StartedAt/CompletedAt should be nil; got %+v / %+v", got.StartedAt, got.CompletedAt)
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateJob_withWatermark", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows(jobCols).AddRow(
			int64(12), int64(7),
			string(IngestionJobModeMostRecent), string(IngestionJobStatusQueued),
			nil, "ext-99", nil,
			jobStart, createdAt, updatedAt, nil, nil,
		)
		// NULLIF lives server-side, so the driver still sees "ext-99" verbatim.
		mock.ExpectQuery(queryCreateJob).
			WithArgs(int64(7), IngestionJobModeMostRecent, jobStart, "ext-99").
			WillReturnRows(rows)

		got, err := repo.CreateJob(ctx, 7, IngestionJobModeMostRecent, jobStart, "ext-99")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.LastProcessedReviewExternalID != "ext-99" {
			t.Errorf("LastProcessedReviewExternalID = %q, want %q", got.LastProcessedReviewExternalID, "ext-99")
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateJob_activeJobExists", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryCreateJob).
			WithArgs(int64(7), IngestionJobModeMostRecent, jobStart, "ext-99").
			WillReturnError(&pq.Error{Code: "23505", Constraint: "uq_ingestion_jobs_active_per_app"})

		_, err := repo.CreateJob(ctx, 7, IngestionJobModeMostRecent, jobStart, "ext-99")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, ErrActiveJobExists) {
			t.Errorf("err = %v, want errors.Is ErrActiveJobExists", err)
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateJob_otherPqError_wraps", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryCreateJob).
			WithArgs(int64(7), IngestionJobModeFullScan, jobStart, "").
			WillReturnError(&pq.Error{Code: "23503", Constraint: "fk_ingestion_jobs_app"})

		_, err := repo.CreateJob(ctx, 7, IngestionJobModeFullScan, jobStart, "")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if errors.Is(err, ErrActiveJobExists) {
			t.Errorf("err = %v, should NOT be ErrActiveJobExists", err)
		}
		if !strings.Contains(err.Error(), "reviews: jobs: create") {
			t.Errorf("err message %q missing 'reviews: jobs: create'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("GetJobByID_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		started := createdAt.Add(time.Second)
		rows := sqlmock.NewRows(jobCols).AddRow(
			int64(11), int64(7),
			string(IngestionJobModeFullScan), string(IngestionJobStatusProcessing),
			int32(3), "ext-99", nil,
			jobStart, createdAt, updatedAt, started, nil,
		)
		mock.ExpectQuery(queryGetJobByID).
			WithArgs(int64(11)).
			WillReturnRows(rows)

		got, err := repo.GetJobByID(ctx, 11)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.ID != 11 || got.LastProcessedPage != 3 || got.LastProcessedReviewExternalID != "ext-99" {
			t.Errorf("got %+v", got)
		}
		if got.StartedAt == nil || !got.StartedAt.Equal(started) {
			t.Errorf("StartedAt = %v, want %v", got.StartedAt, started)
		}
		if got.CompletedAt != nil {
			t.Errorf("CompletedAt = %v, want nil", got.CompletedAt)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetJobByID_notFound", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryGetJobByID).
			WithArgs(int64(404)).
			WillReturnError(sql.ErrNoRows)

		_, err := repo.GetJobByID(ctx, 404)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, ErrJobNotFound) {
			t.Errorf("err = %v, want errors.Is ErrJobNotFound", err)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetActiveJobByAppID_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows(jobCols).AddRow(
			int64(11), int64(7),
			string(IngestionJobModeMostRecent), string(IngestionJobStatusQueued),
			nil, nil, nil,
			jobStart, createdAt, updatedAt, nil, nil,
		)
		mock.ExpectQuery(queryGetActiveJobByAppID).
			WithArgs(int64(7)).
			WillReturnRows(rows)

		got, err := repo.GetActiveJobByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil || got.ID != 11 {
			t.Fatalf("got %+v, want job with ID=11", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetActiveJobByAppID_none", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryGetActiveJobByAppID).
			WithArgs(int64(7)).
			WillReturnError(sql.ErrNoRows)

		got, err := repo.GetActiveJobByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetMostRecentInactiveJobByAppID_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		completed := updatedAt
		rows := sqlmock.NewRows(jobCols).AddRow(
			int64(22), int64(7),
			string(IngestionJobModeFullScan), string(IngestionJobStatusCompleted),
			int32(5), "ext-99", nil,
			jobStart, createdAt, updatedAt, updatedAt, completed,
		)
		mock.ExpectQuery(queryGetMostRecentInactiveJobByAppID).
			WithArgs(int64(7)).
			WillReturnRows(rows)

		got, err := repo.GetMostRecentInactiveJobByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil || got.ID != 22 || got.Status != IngestionJobStatusCompleted {
			t.Fatalf("got %+v, want job ID=22 status=completed", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetMostRecentInactiveJobByAppID_none", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryGetMostRecentInactiveJobByAppID).
			WithArgs(int64(7)).
			WillReturnError(sql.ErrNoRows)

		got, err := repo.GetMostRecentInactiveJobByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetMostRecentInactiveJobByAppID_dbError", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		boom := errors.New("boom")
		mock.ExpectQuery(queryGetMostRecentInactiveJobByAppID).
			WithArgs(int64(7)).
			WillReturnError(boom)

		_, err := repo.GetMostRecentInactiveJobByAppID(ctx, 7)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: jobs: get most recent inactive by app") {
			t.Errorf("err message %q missing 'reviews: jobs: get most recent inactive by app'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("HasCompletedJob_true", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryHasCompletedJob).
			WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		ok, err := repo.HasCompletedJob(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ok {
			t.Error("got false, want true")
		}
		assertExpectations(t, mock)
	})

	t.Run("HasCompletedJob_false", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryHasCompletedJob).
			WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

		ok, err := repo.HasCompletedJob(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ok {
			t.Error("got true, want false")
		}
		assertExpectations(t, mock)
	})

	t.Run("ClaimNextQueuedJob_none", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryClaimNextQueuedJob).
			WillReturnError(sql.ErrNoRows)

		got, err := repo.ClaimNextQueuedJob(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("ClaimNextQueuedJob_happy", func(t *testing.T) {
		// The SQL contains FOR UPDATE SKIP LOCKED and the deferred-start
		// gate (status = 'queued' AND job_start_time <= now()), making
		// the claim race-safe and respectful of scheduled start times.
		if !strings.Contains(queryClaimNextQueuedJob, "FOR UPDATE SKIP LOCKED") {
			t.Fatalf("queryClaimNextQueuedJob missing FOR UPDATE SKIP LOCKED")
		}
		if !strings.Contains(queryClaimNextQueuedJob, "status = 'queued'") ||
			!strings.Contains(queryClaimNextQueuedJob, "job_start_time <= now()") {
			t.Fatalf("queryClaimNextQueuedJob missing deferred-start gate")
		}

		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		started := createdAt.Add(time.Second)
		rows := sqlmock.NewRows(jobCols).AddRow(
			int64(11), int64(7),
			string(IngestionJobModeFullScan), string(IngestionJobStatusProcessing),
			nil, nil, nil,
			jobStart, createdAt, updatedAt, started, nil,
		)
		mock.ExpectQuery(queryClaimNextQueuedJob).WillReturnRows(rows)

		got, err := repo.ClaimNextQueuedJob(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil || got.Status != IngestionJobStatusProcessing {
			t.Fatalf("got %+v, want status=processing", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("ReclaimOrphanedJobs_resetsProcessingRows", func(t *testing.T) {
		if !strings.Contains(queryReclaimOrphanedJobs, "WHERE status = 'processing'") {
			t.Fatalf("queryReclaimOrphanedJobs missing 'WHERE status = ''processing'''")
		}

		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"id"}).
			AddRow(int64(1)).
			AddRow(int64(2)).
			AddRow(int64(3))
		mock.ExpectQuery(queryReclaimOrphanedJobs).WillReturnRows(rows)

		ids, err := repo.ReclaimOrphanedJobs(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []int64{1, 2, 3}
		if len(ids) != len(want) {
			t.Fatalf("len = %d, want %d", len(ids), len(want))
		}
		for i := range want {
			if ids[i] != want[i] {
				t.Errorf("ids[%d] = %d, want %d", i, ids[i], want[i])
			}
		}
		assertExpectations(t, mock)
	})

	t.Run("ReclaimOrphanedJobs_noProcessing_returnsEmpty", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryReclaimOrphanedJobs).
			WillReturnRows(sqlmock.NewRows([]string{"id"}))

		ids, err := repo.ReclaimOrphanedJobs(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ids == nil {
			t.Fatal("got nil slice, want non-nil empty slice")
		}
		if len(ids) != 0 {
			t.Errorf("len = %d, want 0", len(ids))
		}
		assertExpectations(t, mock)
	})

	t.Run("ApplyPageResult_insertsAndAdvances", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		reviewedAt := time.Date(2026, 5, 17, 8, 0, 0, 0, time.UTC)
		reviewCreatedAt := time.Date(2026, 5, 17, 8, 0, 1, 0, time.UTC)
		inputs := []CreateReviewInput{
			{
				AppID: 7, Score: 5, ExternalID: "ext-1", Author: "Alice",
				Title: "Nice", Body: "Loved it", Version: "1.2.3",
				RawPayload: `{"raw":1}`, ReviewedAt: reviewedAt,
			},
			{
				AppID: 7, Score: 4, ExternalID: "ext-2", Author: "Bob",
				Title: "", Body: "", Version: "", RawPayload: "",
				ReviewedAt: reviewedAt,
			},
		}

		mock.ExpectBegin()

		mock.ExpectQuery(queryApplyPageInsertReviews).
			WithArgs(
				pq.Array([]string{"ext-1", "ext-2"}),
				pq.Array([]int64{7, 7}),
				pq.Array([]string{"Alice", "Bob"}),
				pq.Array([]int32{5, 4}),
				pq.Array([]string{"Nice", ""}),
				pq.Array([]string{"Loved it", ""}),
				pq.Array([]string{"1.2.3", ""}),
				pq.Array([]string{`{"raw":1}`, ""}),
				pq.Array([]time.Time{reviewedAt, reviewedAt}),
			).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "external_id", "app_id", "author", "score",
				"title", "body", "version", "raw_payload",
				"created_at", "reviewed_at",
			}).AddRow(int64(101), "ext-1", int64(7), "Alice", 5,
				"Nice", "Loved it", "1.2.3", `{"raw":1}`,
				reviewCreatedAt, reviewedAt,
			).AddRow(int64(102), "ext-2", int64(7), "Bob", 4,
				nil, nil, nil, nil,
				reviewCreatedAt, reviewedAt))

		mock.ExpectExec(queryApplyPageUpdateWatermark).
			WithArgs(2, "ext-2", int64(11)).
			WillReturnResult(sqlmock.NewResult(0, 1))

		mock.ExpectCommit()

		got, err := repo.ApplyPageResult(ctx, 11, 2, "ext-2", inputs)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len = %d, want 2", len(got))
		}
		if got[0].ID != 101 || got[1].ID != 102 {
			t.Errorf("IDs = %d/%d, want 101/102", got[0].ID, got[1].ID)
		}
		if got[1].Title != "" || got[1].Body != "" || got[1].Version != "" || got[1].RawPayload != "" {
			t.Errorf("row 1 nullable round-trip failed: %+v", got[1])
		}
		assertExpectations(t, mock)
	})

	t.Run("ApplyPageResult_allDuplicates_advancesWatermark", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		reviewedAt := time.Date(2026, 5, 17, 8, 0, 0, 0, time.UTC)
		inputs := []CreateReviewInput{
			{AppID: 7, Score: 5, ExternalID: "ext-1", Author: "Alice", ReviewedAt: reviewedAt},
			{AppID: 7, Score: 4, ExternalID: "ext-2", Author: "Bob", ReviewedAt: reviewedAt},
		}

		mock.ExpectBegin()

		mock.ExpectQuery(queryApplyPageInsertReviews).
			WithArgs(
				pq.Array([]string{"ext-1", "ext-2"}),
				pq.Array([]int64{7, 7}),
				pq.Array([]string{"Alice", "Bob"}),
				pq.Array([]int32{5, 4}),
				pq.Array([]string{"", ""}),
				pq.Array([]string{"", ""}),
				pq.Array([]string{"", ""}),
				pq.Array([]string{"", ""}),
				pq.Array([]time.Time{reviewedAt, reviewedAt}),
			).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "external_id", "app_id", "author", "score",
				"title", "body", "version", "raw_payload",
				"created_at", "reviewed_at",
			}))

		mock.ExpectExec(queryApplyPageUpdateWatermark).
			WithArgs(5, "ext-2", int64(11)).
			WillReturnResult(sqlmock.NewResult(0, 1))

		mock.ExpectCommit()

		got, err := repo.ApplyPageResult(ctx, 11, 5, "ext-2", inputs)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("len = %d, want 0", len(got))
		}
		assertExpectations(t, mock)
	})

	t.Run("ApplyPageResult_insertError_rollsBack", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		reviewedAt := time.Date(2026, 5, 17, 8, 0, 0, 0, time.UTC)
		inputs := []CreateReviewInput{
			{AppID: 7, Score: 5, ExternalID: "ext-1", Author: "Alice", ReviewedAt: reviewedAt},
			{AppID: 7, Score: 4, ExternalID: "ext-2", Author: "Bob", ReviewedAt: reviewedAt},
		}

		mock.ExpectBegin()

		boom := errors.New("boom")
		mock.ExpectQuery(queryApplyPageInsertReviews).
			WithArgs(
				pq.Array([]string{"ext-1", "ext-2"}),
				pq.Array([]int64{7, 7}),
				pq.Array([]string{"Alice", "Bob"}),
				pq.Array([]int32{5, 4}),
				pq.Array([]string{"", ""}),
				pq.Array([]string{"", ""}),
				pq.Array([]string{"", ""}),
				pq.Array([]string{"", ""}),
				pq.Array([]time.Time{reviewedAt, reviewedAt}),
			).
			WillReturnError(boom)

		mock.ExpectRollback()

		_, err := repo.ApplyPageResult(ctx, 11, 5, "ext-2", inputs)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: jobs: apply page: insert reviews") {
			t.Errorf("err message %q missing 'reviews: jobs: apply page: insert reviews'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("ApplyPageResult_updateError_rollsBack", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		reviewedAt := time.Date(2026, 5, 17, 8, 0, 0, 0, time.UTC)
		reviewCreatedAt := time.Date(2026, 5, 17, 8, 0, 1, 0, time.UTC)
		inputs := []CreateReviewInput{
			{AppID: 7, Score: 5, ExternalID: "ext-1", Author: "Alice", ReviewedAt: reviewedAt},
		}

		mock.ExpectBegin()

		mock.ExpectQuery(queryApplyPageInsertReviews).
			WithArgs(
				pq.Array([]string{"ext-1"}),
				pq.Array([]int64{7}),
				pq.Array([]string{"Alice"}),
				pq.Array([]int32{5}),
				pq.Array([]string{""}),
				pq.Array([]string{""}),
				pq.Array([]string{""}),
				pq.Array([]string{""}),
				pq.Array([]time.Time{reviewedAt}),
			).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "external_id", "app_id", "author", "score",
				"title", "body", "version", "raw_payload",
				"created_at", "reviewed_at",
			}).AddRow(int64(101), "ext-1", int64(7), "Alice", 5,
				nil, nil, nil, nil,
				reviewCreatedAt, reviewedAt))

		boom := errors.New("watermark boom")
		mock.ExpectExec(queryApplyPageUpdateWatermark).
			WithArgs(5, "ext-1", int64(11)).
			WillReturnError(boom)

		mock.ExpectRollback()

		_, err := repo.ApplyPageResult(ctx, 11, 5, "ext-1", inputs)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: jobs: apply page: update watermark") {
			t.Errorf("err message %q missing 'reviews: jobs: apply page: update watermark'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("MarkJobCompleted_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectExec(queryMarkJobCompleted).
			WithArgs(int64(11)).
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := repo.MarkJobCompleted(ctx, 11); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertExpectations(t, mock)
	})

	t.Run("MarkJobFailed_setsError", func(t *testing.T) {
		if !strings.Contains(queryMarkJobFailed, "error = $2") {
			t.Fatalf("queryMarkJobFailed missing 'error = $2'")
		}

		repo, mock, cleanup := newTestJobsRepo(t)
		defer cleanup()

		mock.ExpectExec(queryMarkJobFailed).
			WithArgs(int64(11), "kaboom").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := repo.MarkJobFailed(ctx, 11, "kaboom"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertExpectations(t, mock)
	})
}

