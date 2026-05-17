package apps

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
)

func newTestRepo(t *testing.T) (AppsRepository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	return NewAppsRepository(db), mock, func() { _ = db.Close() }
}

func assertExpectations(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}

func TestAppsRepository(t *testing.T) {
	ctx := context.Background()

	t.Run("GetAllApps_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"id", "slug", "name", "provider", "external_id"}).
			AddRow(int64(1), "acme-ios", "Acme", "apple", "123").
			AddRow(int64(2), "beta-android", "Beta", "google", "abc")
		mock.ExpectQuery(queryGetAllApps).WithArgs(25, 0).WillReturnRows(rows)

		got, err := repo.GetAllApps(ctx, 25, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len = %d, want 2", len(got))
		}
		want := []App{
			{ID: 1, Slug: "acme-ios", Name: "Acme", Provider: ProviderApple, ExternalID: "123"},
			{ID: 2, Slug: "beta-android", Name: "Beta", Provider: ProviderGoogle, ExternalID: "abc"},
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
			}
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAllApps_empty", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"id", "slug", "name", "provider", "external_id"})
		mock.ExpectQuery(queryGetAllApps).WithArgs(10, 5).WillReturnRows(rows)

		got, err := repo.GetAllApps(ctx, 10, 5)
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

	t.Run("GetAllApps_dbError", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		boom := errors.New("boom")
		mock.ExpectQuery(queryGetAllApps).WithArgs(25, 0).WillReturnError(boom)

		_, err := repo.GetAllApps(ctx, 25, 0)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "apps: get all") {
			t.Errorf("err message %q missing 'apps: get all'", err.Error())
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppByID_found", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"id", "slug", "name", "provider", "external_id"}).
			AddRow(int64(7), "acme-ios", "Acme", "apple", "ext-123")
		mock.ExpectQuery(queryGetAppByID).
			WithArgs(int64(7)).
			WillReturnRows(rows)

		got, err := repo.GetAppByID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("expected non-nil app")
		}
		want := App{ID: 7, Slug: "acme-ios", Name: "Acme", Provider: ProviderApple, ExternalID: "ext-123"}
		if *got != want {
			t.Errorf("got %+v, want %+v", *got, want)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppByID_notFound", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryGetAppByID).
			WithArgs(int64(404)).
			WillReturnError(sql.ErrNoRows)

		got, err := repo.GetAppByID(ctx, 404)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppByExternalID_found", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"id", "slug", "name", "provider", "external_id"}).
			AddRow(int64(7), "acme-ios", "Acme", "apple", "ext-123")
		mock.ExpectQuery(queryGetAppByExternalID).
			WithArgs(ProviderApple, "ext-123").
			WillReturnRows(rows)

		got, err := repo.GetAppByExternalID(ctx, ProviderApple, "ext-123")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("expected non-nil app")
		}
		want := App{ID: 7, Slug: "acme-ios", Name: "Acme", Provider: ProviderApple, ExternalID: "ext-123"}
		if *got != want {
			t.Errorf("got %+v, want %+v", *got, want)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppByExternalID_notFound", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryGetAppByExternalID).
			WithArgs(ProviderApple, "missing").
			WillReturnError(sql.ErrNoRows)

		got, err := repo.GetAppByExternalID(ctx, ProviderApple, "missing")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppBySlug_found", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"id", "slug", "name", "provider", "external_id"}).
			AddRow(int64(9), "gamma", "Gamma", "google", "g-ext")
		mock.ExpectQuery(queryGetAppBySlug).
			WithArgs("gamma").
			WillReturnRows(rows)

		got, err := repo.GetAppBySlug(ctx, "gamma")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("expected non-nil app")
		}
		want := App{ID: 9, Slug: "gamma", Name: "Gamma", Provider: ProviderGoogle, ExternalID: "g-ext"}
		if *got != want {
			t.Errorf("got %+v, want %+v", *got, want)
		}
		assertExpectations(t, mock)
	})

	t.Run("GetAppBySlug_notFound", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		mock.ExpectQuery(queryGetAppBySlug).
			WithArgs("nope").
			WillReturnError(sql.ErrNoRows)

		got, err := repo.GetAppBySlug(ctx, "nope")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateApp_happy", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		rows := sqlmock.NewRows([]string{"id"}).AddRow(int64(42))
		mock.ExpectQuery(queryCreateApp).
			WithArgs("acme-ios", "Acme", ProviderApple, "ext-1").
			WillReturnRows(rows)

		got, err := repo.CreateApp(ctx, "Acme", "ext-1", ProviderApple, "acme-ios")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("expected non-nil app")
		}
		want := App{ID: 42, Slug: "acme-ios", Name: "Acme", Provider: ProviderApple, ExternalID: "ext-1"}
		if *got != want {
			t.Errorf("got %+v, want %+v", *got, want)
		}
		assertExpectations(t, mock)
	})

	t.Run("CreateApp_uniqueViolation", func(t *testing.T) {
		repo, mock, cleanup := newTestRepo(t)
		defer cleanup()

		pqErr := &pq.Error{Code: "23505"}
		mock.ExpectQuery(queryCreateApp).
			WithArgs("dup-slug", "Dup", ProviderApple, "ext-dup").
			WillReturnError(pqErr)

		_, err := repo.CreateApp(ctx, "Dup", "ext-dup", ProviderApple, "dup-slug")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		var got *pq.Error
		if !errors.As(err, &got) {
			t.Fatalf("err %v does not wrap *pq.Error", err)
		}
		if got.Code != "23505" {
			t.Errorf("pq code = %q, want 23505", got.Code)
		}
		if !strings.Contains(err.Error(), "apps: create") {
			t.Errorf("err message %q missing 'apps: create'", err.Error())
		}
		assertExpectations(t, mock)
	})
}
