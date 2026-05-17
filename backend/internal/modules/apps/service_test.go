package apps

import (
	"context"
	"errors"
	"testing"
)

type mockAppsRepository struct {
	t *testing.T

	getAllFn    func(ctx context.Context, limit, offset int) ([]App, error)
	getByIDFn   func(ctx context.Context, id int64) (*App, error)
	getByExtFn  func(ctx context.Context, provider Provider, externalID string) (*App, error)
	getBySlugFn func(ctx context.Context, slug string) (*App, error)
	createFn    func(ctx context.Context, name, externalID string, provider Provider, slug string) (*App, error)

	getAllCalled   bool
	getAllCall     struct{ limit, offset int }
	getByIDCalled  bool
	getByIDCall    struct{ id int64 }
	getByExtCalled bool
	getByExtCall   struct {
		provider   Provider
		externalID string
	}
	getBySlugCalled bool
	getBySlugCall   struct{ slug string }
	createCalled    bool
	createCall      struct {
		name, externalID, slug string
		provider               Provider
	}
}

func (m *mockAppsRepository) GetAllApps(ctx context.Context, limit, offset int) ([]App, error) {
	m.getAllCalled = true
	m.getAllCall.limit = limit
	m.getAllCall.offset = offset
	if m.getAllFn == nil {
		m.t.Fatalf("unexpected GetAllApps call")
	}
	return m.getAllFn(ctx, limit, offset)
}

func (m *mockAppsRepository) GetAppByID(ctx context.Context, id int64) (*App, error) {
	m.getByIDCalled = true
	m.getByIDCall.id = id
	if m.getByIDFn == nil {
		m.t.Fatalf("unexpected GetAppByID call")
	}
	return m.getByIDFn(ctx, id)
}

func (m *mockAppsRepository) GetAppByExternalID(ctx context.Context, provider Provider, externalID string) (*App, error) {
	m.getByExtCalled = true
	m.getByExtCall.provider = provider
	m.getByExtCall.externalID = externalID
	if m.getByExtFn == nil {
		m.t.Fatalf("unexpected GetAppByExternalID call")
	}
	return m.getByExtFn(ctx, provider, externalID)
}

func (m *mockAppsRepository) GetAppBySlug(ctx context.Context, slug string) (*App, error) {
	m.getBySlugCalled = true
	m.getBySlugCall.slug = slug
	if m.getBySlugFn == nil {
		m.t.Fatalf("unexpected GetAppBySlug call")
	}
	return m.getBySlugFn(ctx, slug)
}

func (m *mockAppsRepository) CreateApp(ctx context.Context, name, externalID string, provider Provider, slug string) (*App, error) {
	m.createCalled = true
	m.createCall.name = name
	m.createCall.externalID = externalID
	m.createCall.provider = provider
	m.createCall.slug = slug
	if m.createFn == nil {
		m.t.Fatalf("unexpected CreateApp call")
	}
	return m.createFn(ctx, name, externalID, provider, slug)
}

func newTestService(t *testing.T) (AppsService, *mockAppsRepository) {
	t.Helper()
	m := &mockAppsRepository{t: t}
	return NewService(m), m
}

func TestAppsService(t *testing.T) {
	ctx := context.Background()

	t.Run("CreateApp_generatesSlug", func(t *testing.T) {
		svc, mock := newTestService(t)

		want := &App{ID: 42, Slug: "apple-389801252-instagram", Name: "Instagram", Provider: ProviderApple, ExternalID: "389801252"}
		mock.createFn = func(ctx context.Context, name, externalID string, provider Provider, slug string) (*App, error) {
			return want, nil
		}

		got, err := svc.CreateApp(ctx, "Instagram", "389801252", ProviderApple)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
		if mock.createCall.slug != "apple-389801252-instagram" {
			t.Errorf("slug = %q, want %q", mock.createCall.slug, "apple-389801252-instagram")
		}
		if mock.createCall.name != "Instagram" {
			t.Errorf("name = %q, want %q", mock.createCall.name, "Instagram")
		}
		if mock.createCall.externalID != "389801252" {
			t.Errorf("externalID = %q, want %q", mock.createCall.externalID, "389801252")
		}
		if mock.createCall.provider != ProviderApple {
			t.Errorf("provider = %q, want %q", mock.createCall.provider, ProviderApple)
		}
	})

	slugCases := []struct {
		subtest string
		name    string
		want    string
	}{
		{"CreateApp_slugLowercasesAndDashesSpaces", "Hello World", "apple-1-hello-world"},
		{"CreateApp_slugStripsPunctuation", "Foo & Bar!", "apple-1-foo-bar"},
		{"CreateApp_slugCollapsesAndTrimsDashes", "  --Foo  --  Bar--  ", "apple-1-foo-bar"},
		{"CreateApp_slugFallsBackWhenNameUnslugifiable", "!!!", "apple-1"},
		{"CreateApp_slugStripsNonASCII", "Café 📱", "apple-1-caf"},
	}
	for _, tc := range slugCases {
		t.Run(tc.subtest, func(t *testing.T) {
			svc, mock := newTestService(t)
			mock.createFn = func(ctx context.Context, name, externalID string, provider Provider, slug string) (*App, error) {
				return &App{Slug: slug, Name: name, Provider: provider, ExternalID: externalID}, nil
			}

			if _, err := svc.CreateApp(ctx, tc.name, "1", ProviderApple); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if mock.createCall.slug != tc.want {
				t.Errorf("slug = %q, want %q", mock.createCall.slug, tc.want)
			}
		})
	}

	t.Run("CreateApp_invalidProvider", func(t *testing.T) {
		svc, mock := newTestService(t)

		_, err := svc.CreateApp(ctx, "x", "1", Provider("bogus"))
		if !errors.Is(err, ErrInvalidProvider) {
			t.Fatalf("err = %v, want ErrInvalidProvider", err)
		}
		if mock.createCalled {
			t.Errorf("repository.CreateApp should not have been called")
		}
	})

	t.Run("CreateApp_repoError", func(t *testing.T) {
		svc, mock := newTestService(t)

		boom := errors.New("db down")
		mock.createFn = func(ctx context.Context, name, externalID string, provider Provider, slug string) (*App, error) {
			return nil, boom
		}

		_, err := svc.CreateApp(ctx, "Instagram", "389801252", ProviderApple)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
	})

	t.Run("GetAppByExternalID_invalidProvider", func(t *testing.T) {
		svc, mock := newTestService(t)

		_, err := svc.GetAppByExternalID(ctx, Provider("bogus"), "1")
		if !errors.Is(err, ErrInvalidProvider) {
			t.Fatalf("err = %v, want ErrInvalidProvider", err)
		}
		if mock.getByExtCalled {
			t.Errorf("repository.GetAppByExternalID should not have been called")
		}
	})

	t.Run("GetAllApps_forwards", func(t *testing.T) {
		svc, mock := newTestService(t)

		want := []App{
			{ID: 1, Slug: "acme-ios", Name: "Acme", Provider: ProviderApple, ExternalID: "123"},
		}
		mock.getAllFn = func(ctx context.Context, limit, offset int) ([]App, error) {
			return want, nil
		}

		got, err := svc.GetAllApps(ctx, 25, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != len(want) || got[0] != want[0] {
			t.Errorf("got %+v, want %+v", got, want)
		}
		if mock.getAllCall.limit != 25 || mock.getAllCall.offset != 7 {
			t.Errorf("repo received (limit=%d, offset=%d), want (25, 7)", mock.getAllCall.limit, mock.getAllCall.offset)
		}
	})

	t.Run("GetAppByID_passthrough", func(t *testing.T) {
		svc, mock := newTestService(t)

		want := &App{ID: 7, Slug: "acme-ios", Name: "Acme", Provider: ProviderApple, ExternalID: "123"}
		mock.getByIDFn = func(ctx context.Context, id int64) (*App, error) {
			return want, nil
		}

		got, err := svc.GetAppByID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
		if mock.getByIDCall.id != 7 {
			t.Errorf("repo received id=%d, want 7", mock.getByIDCall.id)
		}
	})

	t.Run("GetAppByID_notFound", func(t *testing.T) {
		svc, mock := newTestService(t)

		mock.getByIDFn = func(ctx context.Context, id int64) (*App, error) {
			return nil, nil
		}

		got, err := svc.GetAppByID(ctx, 404)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
	})

	t.Run("GetAppBySlug_passthrough_notFound", func(t *testing.T) {
		svc, mock := newTestService(t)

		mock.getBySlugFn = func(ctx context.Context, slug string) (*App, error) {
			return nil, nil
		}

		got, err := svc.GetAppBySlug(ctx, "missing")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("got %+v, want nil", got)
		}
	})
}
