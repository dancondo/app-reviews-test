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

func newTestRepo(t *testing.T) (ReviewsRepository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	return NewReviewsRepository(db), mock, func() { _ = db.Close() }
}

func assertExpectations(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}

func TestReviewsRepository(t *testing.T) {
	ctx := context.Background()
	from := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 5, 16, 0, 0, 0, 0, time.UTC)
	reviewedAt := time.Date(2026, 5, 10, 12, 30, 0, 0, time.UTC)
	createdAt := time.Date(2026, 5, 10, 12, 31, 0, 0, time.UTC)

	reviewCols := []string{
		"id", "external_id", "app_id", "author", "score",
		"title", "body", "version", "raw_payload",
		"created_at", "reviewed_at",
	}

	t.Run("GetAppReviewsByDateRange_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows(reviewCols).
			AddRow(int64(1), "ext-1", int64(7), "Alice", 5,
				"Nice", "Loved it", "1.2.3", `{"raw":1}`,
				createdAt, reviewedAt).
			AddRow(int64(2), "ext-2", int64(7), "Bob", 3,
				nil, nil, nil, nil,
				createdAt, reviewedAt)
		mock.ExpectQuery(queryGetAppReviewsByDateRange).
			WithArgs(int64(7), from, until, 25, 0).
			WillReturnRows(rows)

		got, err := repo.GetAppReviewsByDateRange(ctx, 7, 25, 0, from, until)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len = %d, want 2", len(got))
		}
		want := []Review{
			{
				ID: 1, ExternalID: "ext-1", AppID: 7, Author: "Alice", Score: 5,
				Title: "Nice", Body: "Loved it", Version: "1.2.3", RawPayload: `{"raw":1}`,
				CreatedAt: createdAt, ReviewedAt: reviewedAt,
			},
			{
				ID: 2, ExternalID: "ext-2", AppID: 7, Author: "Bob", Score: 3,
				Title: "", Body: "", Version: "", RawPayload: "",
				CreatedAt: createdAt, ReviewedAt: reviewedAt,
			},
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
			}
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppReviewsByDateRange_empty", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows(reviewCols)
		mock.ExpectQuery(queryGetAppReviewsByDateRange).
			WithArgs(int64(7), from, until, 10, 5).
			WillReturnRows(rows)

		got, err := repo.GetAppReviewsByDateRange(ctx, 7, 10, 5, from, until)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("got nil slice, want non-nil empty slice")
		}
		if len(got) != 0 {
			t.Fatalf("len = %d, want 0", len(got))
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppReviewsByDateRange_dbError", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		boom := errors.New("boom")
		mock.ExpectQuery(queryGetAppReviewsByDateRange).
			WithArgs(int64(7), from, until, 25, 0).
			WillReturnError(boom)

		_, err := repo.GetAppReviewsByDateRange(ctx, 7, 25, 0, from, until)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: get by date range") {
			t.Errorf("err message %q missing 'reviews: get by date range'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("GetMostRecentReviewExternalIDByAppID_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"external_id"}).AddRow("ext-newest")
		mock.ExpectQuery(queryGetMostRecentReviewExternalIDByAppID).
			WithArgs(int64(7)).
			WillReturnRows(rows)

		got, err := repo.GetMostRecentReviewExternalIDByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "ext-newest" {
			t.Errorf("got = %q, want %q", got, "ext-newest")
		}
		assertExpectations(t, mock)
	})

	t.Run("GetMostRecentReviewExternalIDByAppID_noRows", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryGetMostRecentReviewExternalIDByAppID).
			WithArgs(int64(7)).
			WillReturnError(sql.ErrNoRows)

		got, err := repo.GetMostRecentReviewExternalIDByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "" {
			t.Errorf("got = %q, want empty", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetMostRecentReviewExternalIDByAppID_dbError", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		boom := errors.New("boom")
		mock.ExpectQuery(queryGetMostRecentReviewExternalIDByAppID).
			WithArgs(int64(7)).
			WillReturnError(boom)

		_, err := repo.GetMostRecentReviewExternalIDByAppID(ctx, 7)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: get most recent external id") {
			t.Errorf("err message %q missing 'reviews: get most recent external id'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("CountReviewsByAppID_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"count"}).AddRow(int64(17))
		mock.ExpectQuery(queryCountReviewsByAppID).
			WithArgs(int64(7)).
			WillReturnRows(rows)

		got, err := repo.CountReviewsByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != 17 {
			t.Errorf("count = %d, want 17", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("CountReviewsByAppID_dbError", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		boom := errors.New("boom")
		mock.ExpectQuery(queryCountReviewsByAppID).
			WithArgs(int64(7)).
			WillReturnError(boom)

		_, err := repo.CountReviewsByAppID(ctx, 7)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: count by app") {
			t.Errorf("err message %q missing 'reviews: count by app'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateReview_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		in := CreateReviewInput{
			AppID:      7,
			Score:      5,
			ExternalID: "ext-1",
			Author:     "Alice",
			Title:      "Nice",
			Body:       "Loved it",
			Version:    "1.2.3",
			RawPayload: `{"raw":1}`,
			ReviewedAt: reviewedAt,
		}

		rows := sqlmock.NewRows([]string{"id", "created_at"}).
			AddRow(int64(42), createdAt)
		mock.ExpectQuery(queryCreateReview).
			WithArgs(
				in.ExternalID, in.AppID, in.Author, in.Score,
				in.Title, in.Body, in.Version, in.RawPayload,
				in.ReviewedAt,
			).
			WillReturnRows(rows)

		got, err := repo.CreateReview(ctx, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("expected non-nil review")
		}
		want := Review{
			ID:         42,
			ExternalID: "ext-1",
			AppID:      7,
			Author:     "Alice",
			Score:      5,
			Title:      "Nice",
			Body:       "Loved it",
			Version:    "1.2.3",
			RawPayload: `{"raw":1}`,
			CreatedAt:  createdAt,
			ReviewedAt: reviewedAt,
		}
		if *got != want {
			t.Errorf("got %+v, want %+v", *got, want)
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateReview_nullableFieldsBecomeNull", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		in := CreateReviewInput{
			AppID:      7,
			Score:      4,
			ExternalID: "ext-2",
			Author:     "Bob",
			Title:      "",
			Body:       "",
			Version:    "",
			RawPayload: "",
			ReviewedAt: reviewedAt,
		}

		rows := sqlmock.NewRows([]string{"id", "created_at"}).
			AddRow(int64(43), createdAt)
		// NULLIF lives server-side, so the driver still sees "" for those positions.
		mock.ExpectQuery(queryCreateReview).
			WithArgs(
				"ext-2", int64(7), "Bob", 4,
				"", "", "", "",
				reviewedAt,
			).
			WillReturnRows(rows)

		got, err := repo.CreateReview(ctx, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("expected non-nil review")
		}
		if got.Title != "" || got.Body != "" || got.Version != "" || got.RawPayload != "" {
			t.Errorf("nullable fields should round-trip as \"\"; got %+v", got)
		}
		if got.ID != 43 || got.CreatedAt != createdAt {
			t.Errorf("RETURNING fields not populated: got %+v", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateReview_duplicate", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		in := CreateReviewInput{
			AppID:      7,
			Score:      5,
			ExternalID: "ext-dup",
			Author:     "Alice",
			ReviewedAt: reviewedAt,
		}

		mock.ExpectQuery(queryCreateReview).
			WithArgs(
				in.ExternalID, in.AppID, in.Author, in.Score,
				"", "", "", "",
				in.ReviewedAt,
			).
			WillReturnError(&pq.Error{Code: "23505", Constraint: "uq_reviews_app_external"})

		_, err := repo.CreateReview(ctx, in)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, ErrDuplicateReview) {
			t.Errorf("err = %v, want errors.Is ErrDuplicateReview", err)
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateReview_otherDBError", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		boom := errors.New("boom")
		in := CreateReviewInput{
			AppID:      7,
			Score:      5,
			ExternalID: "ext-err",
			Author:     "Alice",
			ReviewedAt: reviewedAt,
		}

		mock.ExpectQuery(queryCreateReview).
			WithArgs(
				in.ExternalID, in.AppID, in.Author, in.Score,
				"", "", "", "",
				in.ReviewedAt,
			).
			WillReturnError(boom)

		_, err := repo.CreateReview(ctx, in)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if errors.Is(err, ErrDuplicateReview) {
			t.Errorf("err = %v, should NOT be ErrDuplicateReview", err)
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: create") {
			t.Errorf("err message %q missing 'reviews: create'", err.Error())
		}
		assertExpectations(t, mock)
	})
}
